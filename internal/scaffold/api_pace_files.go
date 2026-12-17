package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// writePaceFiles delivers internal/pace, the outbound shaping limiter.
//
// Its own writer rather than a couple of entries in writeMailFiles, because
// two packages use it and neither owns it: internal/mail waits on it from a
// queue worker and internal/ai refuses on it from a request path. Called from
// both scaffold shapes and from the upgrade, so an existing project gets the
// package before the rewritten internal/mail and internal/ai start importing
// it. Order matters there: those two are rewritten wholesale on upgrade, so a
// project that got them without this package would not compile.
func writePaceFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		filepath.Join(apiRoot, "internal", "pace", "pace.go"):      pacePackageGo(),
		filepath.Join(apiRoot, "internal", "pace", "pace_test.go"): pacePackageTestGo(),
	}
	for path, content := range files {
		content = strings.ReplaceAll(content, "{{MODULE}}", module)
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}

// pacePackageGo emits internal/pace/pace.go.
func pacePackageGo() string {
	return `// Package pace paces the work this application sends OUT.
//
// internal/ratelimit is the other half, and the two are not interchangeable
// (grit#333). Inbound, the thing being stopped is an automated client making
// hundreds of attempts, so that limiter REFUSES and a fixed window is the
// right shape for it. Outbound, the thing being stopped is us: there is no
// attacker to discourage, only a job that should have gone slightly slower.
// Refusing our own work achieves nothing, so this limiter WAITS.
//
// # Where the numbers come from
//
// The provider's own documentation, which is why they are read from the
// environment per provider rather than kept in internal/config beside the
// application's settings. MAIL_RPS is a fact about the mail plan somebody
// bought, not a decision this application made, and the two change for
// different reasons at different times. internal/ai does not import
// internal/config at all, deliberately, and threading a number through
// main.go for a value read once at construction buys nothing.
//
// # Per process, which makes it a floor and not a ceiling
//
// Three replicas each pacing to the provider's full limit send three times
// it, exactly the way internal/ratelimit is a floor rather than a ceiling.
// Divide the provider's number by the replica count if you run several.
// Sharing one budget would put Redis on the path of every outbound call, and
// a call that could not reach Redis would then have to choose between sending
// unpaced and not sending at all, which is a worse trade than the arithmetic.
//
// # Background work waits, a request path does not
//
// Wait holds the caller, which is right for a queue worker and a bulk send:
// nobody is watching, and a message that leaves a second later still arrives.
// Within refuses instead, which is right for a completion: somebody is
// watching their browser, and holding it open for twenty seconds is worse
// than telling them how long the wait would have been.
package pace

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// A Limiter paces calls to one provider.
//
// A nil *Limiter is a working unpaced limiter: every method on it succeeds
// immediately. That is what an unset MAIL_RPS produces, and it is not an
// error, so no call site needs a branch for "pacing is off".
type Limiter struct {
	name  string
	rps   float64
	burst int
	lim   *rate.Limiter

	// onPaced is swapped atomically because a bulk send sets it from the
	// handler that started the send while workers are already calling Wait.
	onPaced atomic.Pointer[func(Event)]
}

// Event is one call that was held, handed to OnPaced.
//
// It exists so that an admin watching a bulk send reads "paced" rather than
// "stuck", which is the whole difference between a limiter that works and a
// limiter that looks like a hang.
type Event struct {
	// Limiter names the provider, so a log line says which one.
	Limiter string
	// Waited is how long this call was held for.
	Waited time.Duration
}

// Delayed is this application's own limiter refusing a call, as distinct from
// a provider's 429. Only Within returns it.
//
// RetryAfter is how long the call would have had to wait. It is computed from
// the bucket rather than guessed, which is what makes it fit in a Retry-After
// header: "try again shortly" is advice, and this is a number.
type Delayed struct {
	Limiter    string
	RetryAfter time.Duration
}

func (e *Delayed) Error() string {
	return fmt.Sprintf("the %s limit this application keeps for itself would have held this call for %s",
		e.Limiter, e.RetryAfter.Round(time.Millisecond))
}

// reportAfter is how long a wait has to be before it is worth a line. Below
// it the limiter is doing its job invisibly, and saying so on every call would
// bury a bulk send's log in its own pacing. A variable so a test need not wait.
var reportAfter = 250 * time.Millisecond

// New returns a limiter at rps calls a second, allowing burst at once.
//
// An rps of zero or less returns nil, which is a working unpaced limiter: an
// unconfigured provider is the normal case, not a failure.
func New(name string, rps float64, burst int) *Limiter {
	if rps <= 0 || math.IsNaN(rps) {
		return nil
	}
	if burst < 1 {
		// A burst under one admits nothing: rate.Limiter built with a burst of
		// zero refuses every reservation, which would turn "paced" into
		// "nothing is ever sent". One is the smallest honest value.
		burst = 1
	}
	return &Limiter{
		name:  name,
		rps:   rps,
		burst: burst,
		lim:   rate.NewLimiter(rate.Limit(rps), burst),
	}
}

// FromEnv builds the limiter the environment asks for.
//
// An unset rpsKey means unpaced. A value that is not a number is LOGGED rather
// than quietly ignored, because the failure it would otherwise produce is
// silence: MAIL_RPS=ten would read as "no pacing", which is indistinguishable
// from never having set it, on exactly the setting somebody went to the
// trouble of writing down.
//
// burstKey is optional. Left unset, the burst is one second's worth of calls,
// which is the shape a provider's own limit usually has.
func FromEnv(name, rpsKey, burstKey string) *Limiter {
	raw := strings.TrimSpace(os.Getenv(rpsKey))
	if raw == "" {
		return nil
	}
	rps, err := strconv.ParseFloat(raw, 64)
	if err != nil || rps < 0 || math.IsNaN(rps) {
		log.Printf("pace: %s=%q is not a number of calls a second, so %s is not paced", rpsKey, raw, name)
		return nil
	}
	if rps == 0 {
		// Explicitly zero is somebody switching pacing off, which is a
		// decision rather than a mistake, so it says nothing.
		return nil
	}

	burst := int(math.Ceil(rps))
	if burstKey != "" {
		if rawBurst := strings.TrimSpace(os.Getenv(burstKey)); rawBurst != "" {
			n, err := strconv.Atoi(rawBurst)
			if err != nil || n < 1 {
				log.Printf("pace: %s=%q is not a whole number of calls, so %s bursts at %d",
					burstKey, rawBurst, name, burst)
			} else {
				burst = n
			}
		}
	}
	return New(name, rps, burst)
}

// SetOnPaced replaces what happens when a call is held for longer than
// reportAfter. Passing a function that does nothing silences it.
func (l *Limiter) SetOnPaced(fn func(Event)) {
	if l == nil {
		return
	}
	if fn == nil {
		l.onPaced.Store(nil)
		return
	}
	l.onPaced.Store(&fn)
}

// Describe says what this limiter is set to, for the line a process logs at
// startup. An unpaced limiter says so rather than saying nothing, because
// "mail is not paced" is the fact an operator wants on the day a provider
// starts answering 429.
func (l *Limiter) Describe() string {
	if l == nil || l.lim == nil {
		return "not paced"
	}
	return fmt.Sprintf("paced to %g a second, %d at once", l.rps, l.burst)
}

// Wait holds the caller until one more call is allowed.
//
// For background work: a queue worker, a bulk send, a cron job. It returns
// ctx's error when the context is cancelled while waiting, so a cancelled job
// stops waiting instead of finishing its pause first.
func (l *Limiter) Wait(ctx context.Context) error {
	if l == nil || l.lim == nil {
		return nil
	}
	start := time.Now()
	if err := l.lim.Wait(ctx); err != nil {
		return fmt.Errorf("pacing %s: %w", l.name, err)
	}
	l.report(time.Since(start))
	return nil
}

// Within allows one more call when it can be made inside budget, and refuses
// with *Delayed when it cannot.
//
// For a request path. A wait inside budget is simply taken, because a person
// does not notice two hundred milliseconds and routing that through an error
// path is noise. A wait past it is handed back with the number on it, so the
// handler can answer 429 with a Retry-After the caller can act on.
//
// A refused call gives its place back, so declining to wait does not consume
// the capacity it declined to wait for.
func (l *Limiter) Within(ctx context.Context, budget time.Duration) error {
	if l == nil || l.lim == nil {
		return nil
	}
	r := l.lim.Reserve()
	if !r.OK() {
		// Unreachable: New refuses to build a limiter whose burst is smaller
		// than one call. Handled rather than ignored, because an unreachable
		// branch that returns nil is an outbound call escaping the limiter.
		return &Delayed{Limiter: l.name, RetryAfter: time.Second}
	}
	wait := r.Delay()
	if wait > budget {
		r.Cancel()
		return &Delayed{Limiter: l.name, RetryAfter: wait}
	}
	if wait <= 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		r.Cancel()
		return ctx.Err()
	case <-timer.C:
	}
	l.report(wait)
	return nil
}

// report says a call was held, when it was held long enough to matter.
//
// With no handler installed it logs, rather than doing nothing. A limiter
// nobody can see is the version of this feature that gets reported as a hang.
func (l *Limiter) report(waited time.Duration) {
	if waited < reportAfter {
		return
	}
	if fn := l.onPaced.Load(); fn != nil {
		(*fn)(Event{Limiter: l.name, Waited: waited})
		return
	}
	log.Printf("pace: %s held this call for %s to stay inside its own limit",
		l.name, waited.Round(time.Millisecond))
}
`
}

// pacePackageTestGo emits internal/pace/pace_test.go.
func pacePackageTestGo() string {
	return `package pace

import (
	"context"
	"errors"
	"testing"
	"time"
)

// An unconfigured provider is the normal case, so a nil limiter has to be a
// working one. Every call site relies on this instead of branching.
func TestANilLimiterIsUnpacedAndNotAnError(t *testing.T) {
	var l *Limiter
	if err := l.Wait(context.Background()); err != nil {
		t.Fatalf("Wait on a nil limiter: %v", err)
	}
	if err := l.Within(context.Background(), 0); err != nil {
		t.Fatalf("Within on a nil limiter: %v", err)
	}
	l.SetOnPaced(func(Event) { t.Fatal("a nil limiter paced a call") })
	if got := l.Describe(); got != "not paced" {
		t.Fatalf("Describe() = %q, want %q", got, "not paced")
	}
}

func TestZeroOrNegativeRPSIsUnpaced(t *testing.T) {
	for _, rps := range []float64{0, -1} {
		if got := New("test", rps, 1); got != nil {
			t.Fatalf("New(%v) built a limiter; an unconfigured provider must be unpaced", rps)
		}
	}
}

// The second call has to wait, and the wait has to come from the rate rather
// than from anywhere else: at 10 a second with a burst of 1 it is 100ms.
func TestWaitHoldsTheSecondCall(t *testing.T) {
	l := New("test", 10, 1)
	ctx := context.Background()
	if err := l.Wait(ctx); err != nil {
		t.Fatalf("first Wait: %v", err)
	}
	start := time.Now()
	if err := l.Wait(ctx); err != nil {
		t.Fatalf("second Wait: %v", err)
	}
	if held := time.Since(start); held < 50*time.Millisecond {
		t.Fatalf("the second call was held for %s, want at least 50ms: the limiter did not pace it", held)
	}
}

// A cancelled job stops waiting rather than finishing its pause first.
func TestWaitStopsWhenTheContextIsCancelled(t *testing.T) {
	l := New("test", 0.5, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := l.Wait(ctx); err != nil {
		t.Fatalf("first Wait: %v", err)
	}
	start := time.Now()
	if err := l.Wait(ctx); err == nil {
		t.Fatal("the second Wait succeeded; a cancelled context must stop the wait")
	}
	if held := time.Since(start); held > time.Second {
		t.Fatalf("the cancelled call was held for %s; it should have given up at the deadline", held)
	}
}

// The request-path half: a wait past the budget is refused with the number on
// it, and the number is the one a Retry-After header needs.
func TestWithinRefusesPastTheBudgetAndSaysForHowLong(t *testing.T) {
	l := New("test", 1, 1)
	ctx := context.Background()
	if err := l.Within(ctx, time.Second); err != nil {
		t.Fatalf("first Within: %v", err)
	}
	start := time.Now()
	err := l.Within(ctx, 10*time.Millisecond)
	if err == nil {
		t.Fatal("Within allowed a call that needed a second, with a 10ms budget")
	}
	if held := time.Since(start); held > 200*time.Millisecond {
		t.Fatalf("Within blocked for %s; past the budget it must refuse rather than wait", held)
	}
	var d *Delayed
	if !errors.As(err, &d) {
		t.Fatalf("Within returned %T, want *Delayed", err)
	}
	if d.RetryAfter <= 0 {
		t.Fatal("Delayed.RetryAfter is zero; the whole point is that the number is computed")
	}
	if d.Limiter != "test" {
		t.Fatalf("Delayed.Limiter = %q, want %q", d.Limiter, "test")
	}
}

// Refusing gives the place back, so a refused call does not spend the capacity
// it declined to wait for.
func TestARefusedCallDoesNotSpendItsPlace(t *testing.T) {
	l := New("test", 100, 1)
	ctx := context.Background()
	if err := l.Within(ctx, time.Second); err != nil {
		t.Fatalf("first Within: %v", err)
	}
	// Budget of zero: the next call needs 10ms and is refused.
	if err := l.Within(ctx, 0); err == nil {
		t.Fatal("Within with no budget allowed a call that needed to wait")
	}
	// If the refusal had kept its place, this would need 20ms rather than 10.
	start := time.Now()
	if err := l.Within(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("Within after a refusal: %v", err)
	}
	if held := time.Since(start); held > 40*time.Millisecond {
		t.Fatalf("the call after a refusal waited %s; the refused call kept its place", held)
	}
}

// A held call is reported, which is what turns "stuck" into "paced".
func TestAHeldCallIsReported(t *testing.T) {
	old := reportAfter
	reportAfter = time.Millisecond
	defer func() { reportAfter = old }()

	l := New("test", 20, 1)
	seen := make(chan Event, 1)
	l.SetOnPaced(func(e Event) { seen <- e })

	ctx := context.Background()
	if err := l.Wait(ctx); err != nil {
		t.Fatalf("first Wait: %v", err)
	}
	if err := l.Wait(ctx); err != nil {
		t.Fatalf("second Wait: %v", err)
	}
	select {
	case e := <-seen:
		if e.Limiter != "test" || e.Waited <= 0 {
			t.Fatalf("Event = %+v, want the limiter's name and a real wait", e)
		}
	default:
		t.Fatal("a held call was not reported, so a bulk send would look stuck")
	}
}

// A call that was not held says nothing, or a bulk send buries its own log.
func TestACallThatWasNotHeldIsNotReported(t *testing.T) {
	l := New("test", 1000, 10)
	l.SetOnPaced(func(e Event) { t.Fatalf("an unheld call was reported: %+v", e) })
	if err := l.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

func TestFromEnvReadsTheRateAndTheBurst(t *testing.T) {
	t.Setenv("TEST_RPS", "4")
	t.Setenv("TEST_BURST", "2")
	l := FromEnv("test", "TEST_RPS", "TEST_BURST")
	if l == nil {
		t.Fatal("FromEnv returned nil for TEST_RPS=4")
	}
	if got := l.Describe(); got != "paced to 4 a second, 2 at once" {
		t.Fatalf("Describe() = %q", got)
	}
}

// A burst nobody set is a second's worth, which is the shape a provider's own
// limit usually has.
func TestFromEnvDefaultsTheBurstToOneSecondsWorth(t *testing.T) {
	t.Setenv("TEST_RPS", "3")
	l := FromEnv("test", "TEST_RPS", "TEST_BURST")
	if l == nil {
		t.Fatal("FromEnv returned nil for TEST_RPS=3")
	}
	if l.burst != 3 {
		t.Fatalf("burst = %d, want 3", l.burst)
	}
}

func TestFromEnvWithNothingSetIsUnpaced(t *testing.T) {
	if l := FromEnv("test", "TEST_RPS_UNSET", "TEST_BURST_UNSET"); l != nil {
		t.Fatal("FromEnv built a limiter from an unset variable")
	}
}

// A malformed value is unpaced, which is the only safe answer, but it must not
// be a silent one: silence here is indistinguishable from never having set it.
func TestFromEnvWithAMalformedRateIsUnpaced(t *testing.T) {
	t.Setenv("TEST_RPS", "ten")
	if l := FromEnv("test", "TEST_RPS", ""); l != nil {
		t.Fatal("FromEnv built a limiter from TEST_RPS=ten")
	}
}

// A malformed burst does not throw the rate away with it.
func TestFromEnvWithAMalformedBurstKeepsTheRate(t *testing.T) {
	t.Setenv("TEST_RPS", "5")
	t.Setenv("TEST_BURST", "none")
	l := FromEnv("test", "TEST_RPS", "TEST_BURST")
	if l == nil {
		t.Fatal("a malformed burst threw away a valid rate")
	}
	if l.burst != 5 {
		t.Fatalf("burst = %d, want the default 5", l.burst)
	}
}

// A burst under one would admit nothing at all.
func TestABurstUnderOneStillAdmitsCalls(t *testing.T) {
	l := New("test", 10, 0)
	if l == nil {
		t.Fatal("New returned nil for a valid rate")
	}
	if err := l.Within(context.Background(), 0); err != nil {
		t.Fatalf("a limiter with burst 0 refused its first call: %v", err)
	}
}
`
}
