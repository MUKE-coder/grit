package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The outbound shaping limiter, grit#333.
//
// What these guard is not the limiter's behaviour: internal/pace ships with
// its own test suite into every project and that is where the arithmetic is
// checked. These guard the WIRING, which is the half that fails silently. An
// outbound call added next to an existing one, with no pace check in front of
// it, compiles, passes every test, and quietly escapes the limit the project
// configured.

// aiSources returns the emitted Go of the AI client and its tool-calling half.
func aiSources() map[string]string {
	return map[string]string{
		"internal/ai/ai.go":       aiServiceGo(),
		"internal/ai/tools.go":    apiAIToolsGo(),
		"internal/handlers/ai.go": aiHandlerGo(),
	}
}

// Every call that leaves the process has to be paced, and the way to check
// that without a classifier is positionally: each a.client.Do must have a
// paceOut above it with nothing but the request's own setup in between.
//
// This is the guard worth having. A fourth outbound call added beside Complete,
// Stream and Converse is the natural way this feature stops working, and it
// stops working without a single test going red anywhere else.
func TestEveryOutboundAICallIsPacedFirst(t *testing.T) {
	calls := 0
	for name, src := range aiSources() {
		for _, at := range regexp.MustCompile(`a\.client\.Do\(`).FindAllStringIndex(src, -1) {
			calls++
			// Look back over the function body, not the whole file: 600
			// characters covers the request build in all three call sites and
			// stops well short of the previous function.
			from := at[0] - 600
			if from < 0 {
				from = 0
			}
			if !strings.Contains(src[from:at[0]], "a.paceOut(ctx)") {
				t.Errorf("%s: an outbound call at offset %d has no a.paceOut(ctx) before it, "+
					"so it escapes the limit AI_GATEWAY_RPS sets (grit#333)", name, at[0])
			}
		}
	}
	// Assert the precondition: a regexp that stops matching would otherwise
	// report a clean pass over nothing at all.
	if calls < 3 {
		t.Fatalf("found %d outbound AI calls, want at least 3 (Complete, Stream, Converse): "+
			"the pattern has stopped matching and this test is checking nothing", calls)
	}
}

// A request path refuses and background work waits, and the two must not swap
// (grit#333). An AI completion that waited would hold somebody's browser open;
// a mail send that refused would turn a rate limit into a lost email.
func TestTheRequestPathRefusesAndMailWaits(t *testing.T) {
	for name, src := range aiSources() {
		if strings.Contains(src, "a.pace.Wait(") {
			t.Errorf("%s calls a.pace.Wait, which blocks. A completion has a person at the other "+
				"end of it: use Within, which refuses past pacingBudget (grit#333)", name)
		}
	}
	if !strings.Contains(aiServiceGo(), "a.pace.Within(ctx, pacingBudget)") {
		t.Error("internal/ai no longer refuses on its own limiter, so a paced completion would " +
			"hold the request open instead of answering")
	}

	mailer := mailerServiceGo()
	if !strings.Contains(mailer, "m.pace.Wait(ctx)") {
		t.Error("internal/mail/mailer.go no longer waits on its limiter, so a bulk send is unpaced")
	}
	if strings.Contains(mailer, "m.pace.Within(") {
		t.Error("internal/mail/mailer.go refuses on its limiter. Nobody is watching a queue " +
			"worker, and refusing our own send turns a rate limit into a lost email (grit#333)")
	}
}

// The wait is in SendMessage and nowhere else.
//
// A limiter per transport would pace resend and not smtp, and would count a
// failover transport's two attempts against two separate budgets. SendMessage
// is the one place Send, SendRaw, the queue worker and a failover's retry all
// pass through.
func TestMailIsPacedAtItsOneChokePoint(t *testing.T) {
	waits := 0
	for rel, src := range mailPackageFiles() {
		n := strings.Count(src, ".pace.Wait(")
		waits += n
		if n > 0 && rel != "mailer.go" {
			t.Errorf("internal/mail/%s paces a send. The one place to do it is SendMessage in "+
				"mailer.go, or a failover's two attempts are paced twice (grit#333)", rel)
		}
	}
	if waits != 1 {
		t.Fatalf("found %d pace waits in internal/mail, want exactly 1 in SendMessage", waits)
	}

	// After Validate, so a message that was never going to be sent does not
	// spend a place in the bucket.
	src := mailerServiceGo()
	validate := strings.Index(src, "if err := out.Validate(); err != nil {")
	wait := strings.Index(src, "m.pace.Wait(ctx)")
	send := strings.Index(src, "m.transport.Send(ctx, &out)")
	if validate < 0 || wait < 0 || send < 0 {
		t.Fatal("SendMessage no longer has the three steps this test reads")
	}
	if !(validate < wait && wait < send) {
		t.Errorf("the pace wait is out of order in SendMessage: Validate at %d, Wait at %d, "+
			"Send at %d. It belongs between them", validate, wait, send)
	}
}

// Our own limiter refusing must not be reported as the gateway's.
//
// The whole feature exists to stop a rate limit being handed to somebody as
// invented advice, and telling an operator "the gateway is rate limiting this
// key" about a limit they set themselves is the same fault wearing a number.
func TestOurOwnPacingIsNotReportedAsTheGateways(t *testing.T) {
	handler := aiHandlerGo()
	if !strings.Contains(handler, "case localWait(err):") {
		t.Fatal("aiFailure no longer tells this application's own pacing apart from the " +
			"gateway's 429 (grit#333)")
	}
	// Before the (429) case, or the generic one answers first and says the
	// gateway is rate limiting a key the gateway never saw.
	local := strings.Index(handler, "case localWait(err):")
	remote := strings.Index(handler, `case strings.Contains(msg, "(429)"):`)
	if local < 0 || remote < 0 {
		t.Fatal("aiFailure no longer has both rate-limit cases")
	}
	if local > remote {
		t.Error("the local pacing case is after the gateway's (429) case, so a call this " +
			"application refused is reported as the gateway refusing it")
	}
	if !strings.Contains(aiServiceGo(), "Local:      true,") {
		t.Error("paceOut no longer marks its refusal as local, so the handler cannot tell " +
			"the two apart whatever order the cases are in")
	}
}

// Both halves of grit#333's delivery. internal/pace is a new package, so a
// project that got the rewritten internal/mail and internal/ai without it does
// not compile: the writer has to be in the new-project path AND the upgrade,
// and in the upgrade it has to run before the two packages that import it.
func TestThePaceWriterIsInBothDeliveryLists(t *testing.T) {
	scaffoldSrc, err := os.ReadFile("scaffold.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(scaffoldSrc), "writePaceFiles(root, opts)"); n != 2 {
		t.Errorf("scaffold.go calls writePaceFiles %d times, want 2 (one per shape): a shape "+
			"without it writes an internal/mail that does not compile", n)
	}

	upgradeSrc, err := os.ReadFile("upgrade.go")
	if err != nil {
		t.Fatal(err)
	}
	up := string(upgradeSrc)
	pace := strings.Index(up, "writePaceFiles(root, opts)")
	ai := strings.Index(up, "writeAIFiles(root, opts)")
	if pace < 0 {
		t.Fatal("upgrade.go never writes internal/pace, so an existing project gets an " +
			"internal/ai that imports a package it does not have")
	}
	if ai > 0 && pace > ai {
		t.Errorf("upgrade.go writes internal/pace (offset %d) after internal/ai (offset %d). "+
			"The AI client imports it, so it has to be there first", pace, ai)
	}
	if !strings.Contains(up, "repairOutboundPace(root, opts)") {
		t.Error("upgrade.go never documents the pacing keys, so an upgraded project has the " +
			"feature and no way to know its names")
	}
}

// The module has to be in go.mod, at one version, said in three places that
// cannot read each other: the template, the floor and the requirement.
//
// Separate lists answering separate questions, which is exactly how a version
// ends up moving in two of three. x/time is also already in most projects
// indirectly, at the 2019 pseudo-version goth asks for, so the floor is not
// optional: addFrameworkRequires skips a module go.mod already names.
func TestTheRateModuleIsPinnedConsistently(t *testing.T) {
	const module = "golang.org/x/time"

	tmpl := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(module) + ` (v[\w.\-]+)$`).
		FindStringSubmatch(apiGoMod(Options{ProjectName: "probe"}))
	if tmpl == nil {
		t.Fatalf("the generated go.mod does not require %s, so internal/pace does not compile", module)
	}

	var floor, require string
	for _, d := range frameworkDeps {
		if d.Path == module {
			floor = d.Floor
		}
	}
	for _, r := range frameworkRequires {
		if r.Path == module {
			require = r.Version
			if r.NeededBy != "internal/pace/pace.go" {
				t.Errorf("frameworkRequires says %s is needed by %q; it is internal/pace that "+
					"imports it", module, r.NeededBy)
			}
		}
	}
	if floor == "" {
		t.Errorf("%s has no frameworkDeps floor. goth requires it indirectly at a 2019 "+
			"pseudo-version, and addFrameworkRequires skips a module go.mod already names, "+
			"so without a floor an upgraded project compiles internal/pace against that", module)
	}
	if require == "" {
		t.Errorf("%s is not in frameworkRequires, so a project that never had it at all does "+
			"not get it", module)
	}
	if floor != tmpl[1] || require != tmpl[1] {
		t.Errorf("%s is %s in the go.mod template, %s as a floor and %s as a requirement: "+
			"one version, three places (grit#333)", module, tmpl[1], floor, require)
	}
}

// The four keys are in .env.example, and the block an upgrade inserts is the
// same block a new project gets.
//
// Two sources that must agree, read in one test: a test per side passes while
// the pair has drifted, and the symptom is a project upgraded into keys spelt
// differently from the ones the code reads.
func TestThePacingKeysAreDocumentedInBothPaths(t *testing.T) {
	keys := []string{"MAIL_RPS", "MAIL_BURST", "AI_GATEWAY_RPS", "AI_GATEWAY_BURST"}

	env := envExampleFile(Options{ProjectName: "probe"})
	for _, k := range keys {
		if !strings.Contains(env, k) {
			t.Errorf(".env.example does not mention %s, so a new project has the feature and "+
				"no way to know its name", k)
		}
		if !strings.Contains(envPaceBlock, k) {
			t.Errorf("the upgrade's pacing block does not mention %s", k)
		}
	}

	// The repair's block has to appear verbatim in what a new project gets, or
	// the two paths document different things.
	if !strings.Contains(env, strings.TrimRight(envPaceBlock, "\n")) {
		t.Error("the block repairOutboundPace inserts is not the block .env.example carries. " +
			"An upgraded project and a new one must read the same documentation")
	}

	// And every key the block names must be one the code actually reads.
	sources := strings.Join([]string{aiServiceGo(), mailFromConfigGo()}, "\n")
	for _, k := range keys {
		if !strings.Contains(sources, `"`+k+`"`) {
			t.Errorf("%s is documented and nothing reads it", k)
		}
	}
}

// The limiter reaches a real project, under the path both packages import it
// from.
func TestWritePaceFilesPutsThePackageWhereTheImportsPointAt(t *testing.T) {
	root := t.TempDir()
	opts := Options{ProjectName: "probe", Architecture: ArchTriple}
	if err := writePaceFiles(root, opts); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"pace.go", "pace_test.go"} {
		path := filepath.Join(opts.APIRoot(root), "internal", "pace", rel)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("internal/pace/%s was not written: %v", rel, err)
		}
	}

	// The import both packages write has to name this project's module, not
	// the placeholder.
	for _, src := range []string{mailerServiceGo(), mailFromConfigGo(), aiServiceGo()} {
		if !strings.Contains(src, `"{{MODULE}}/internal/pace"`) {
			t.Error("a package that uses the limiter does not import it through {{MODULE}}, " +
				"so the generated file will not compile")
		}
	}
}
