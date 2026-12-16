package scaffold

import (
	"strings"
	"testing"
)

// Guards for grit#333's first slice: a provider's 429 is honoured rather than
// translated into English and handed to the end user as advice.
//
// Everything here reads the emitted sources. The behaviour itself is tested in
// the generated project, by the three 429 tests in internal/mail/mail_test.go,
// which drive a real httptest provider and measure the gap between attempts.
// Those tests do not run in this repo's suite, which is why the decisions they
// depend on are pinned here as well.

const retryAfterDecl = "func parseRetryAfter(h http.Header, now time.Time) (time.Duration, bool) {"

// retryAfterReader cuts the parseRetryAfter function out of an emitted source.
func retryAfterReader(t *testing.T, name, src string) string {
	t.Helper()
	at := strings.Index(src, retryAfterDecl)
	if at == -1 {
		t.Fatalf("%s emits no parseRetryAfter, so a 429's own Retry-After cannot be read there", name)
	}
	rest := src[at:]
	end := strings.Index(rest, "\n}\n")
	if end == -1 {
		t.Fatalf("%s: parseRetryAfter has no closing brace on a line of its own", name)
	}
	return rest[:end+3]
}

// internal/mail and internal/ai both need to read Retry-After and neither can
// import the other, so each carries its own copy. Fifteen lines of RFC 9110
// grammar in two places is cheaper than a shared package, which would need a
// directory in the tree, an entry in both delivery lists and an upgrade writer
// of its own. What it costs instead is this test: the two copies must be the
// same text, character for character, or one of them has drifted and a 429 is
// read correctly on one path and not the other.
func TestBothPackagesReadRetryAfterTheSameWay(t *testing.T) {
	inMail := retryAfterReader(t, "internal/mail/transport.go", mailTransportGo())
	inAI := retryAfterReader(t, "internal/ai/ai.go", aiServiceGo())

	if inMail != inAI {
		t.Errorf("internal/mail and internal/ai read Retry-After differently, so the same 429 "+
			"is honoured on one path and not the other.\n\nmail:\n%s\n\nai:\n%s", inMail, inAI)
	}

	// Both spellings of the header. RFC 9110 allows delta-seconds and an
	// HTTP-date, and a reader that handles only the first silently waits zero
	// on the second, which is indistinguishable from a provider saying nothing.
	for _, want := range []string{"strconv.Atoi(raw)", "http.ParseTime(raw)"} {
		if !strings.Contains(inMail, want) {
			t.Errorf("parseRetryAfter does not call %s, so it reads only one of Retry-After's "+
				"two spellings", want)
		}
	}
}

// The order of the two branches in postWithRetry is the whole fix. A 429 is a
// 4xx, so if the generic `< 500` return is reached first it returns the error
// and the 429 branch below it is dead code that still compiles, still passes
// vet, and still reads correctly to anybody scanning the function.
func TestA429IsDecidedBeforeTheOther4xxAreRefused(t *testing.T) {
	src := mailTransportGo()

	at429 := strings.Index(src, "if resp.StatusCode == http.StatusTooManyRequests {")
	if at429 == -1 {
		t.Fatal("postWithRetry has no 429 branch, so a rate-limited send is never retried")
	}
	atOther := strings.Index(src, "if resp.StatusCode < 500 {")
	if atOther == -1 {
		t.Fatal("postWithRetry no longer returns on a 4xx: every bad message would now be sent twice")
	}
	if at429 > atOther {
		t.Error("postWithRetry refuses every 4xx before it looks at 429, so the 429 branch is " +
			"dead code and a rate-limited send is never retried")
	}

	// The wait has to be a variable the 429 branch can set. A timer built on
	// retryDelay directly ignores whatever the provider asked for, and every
	// test of the parser still passes.
	if !strings.Contains(src, "wait := retryDelay") || !strings.Contains(src, "time.NewTimer(wait)") {
		t.Error("postWithRetry does not pause for a variable wait, so the provider's own " +
			"Retry-After cannot change when the retry happens")
	}

	// A provider asking for an hour must not hold a worker for an hour.
	if !strings.Contains(src, "if perr.RetryAfter > maxRetryAfter {") {
		t.Error("postWithRetry does not cap the wait, so a provider can hold this worker for " +
			"as long as it likes by naming a number")
	}
	if !strings.Contains(src, "RetryAfter time.Duration") {
		t.Error("ProviderError does not carry RetryAfter, so a wait handed back past the cap " +
			"tells the queue nothing about when to try again")
	}
}

// The interactive path does not wait, it reports. A completion has a person at
// the other end of it, so the gateway's number goes out in the answer instead
// of holding their browser open, and it goes out as a Retry-After header too:
// AI_RATE_LIMITED answers 429, so that is the standard spelling of the same
// thing and a client need not read the prose.
func TestTheAIAnswerCarriesTheGatewaysOwnNumber(t *testing.T) {
	handler := aiHandlerGo()

	if !strings.Contains(handler, `c.Header("Retry-After", strconv.Itoa(secs))`) {
		t.Error("a rate-limited completion answers 429 with no Retry-After header, so a client " +
			"has to parse the sentence to find out how long to wait")
	}
	if !strings.Contains(handler, "It asked to be left for %d seconds.") {
		t.Error("a rate-limited completion does not say how long the gateway asked for")
	}

	// The fallback has to stay, and has to say that nobody said. "Try again
	// shortly" on its own is advice invented out of nothing; attached to "did
	// not say for how long" it is an honest description of what is known.
	if !strings.Contains(handler, "did not say for how long") {
		t.Error("a 429 with no Retry-After no longer admits that the gateway said nothing")
	}

	// Both readers go through one place, so the status screen and the error
	// envelope cannot disagree about what the gateway asked for.
	if n := strings.Count(handler, "retryAfterOf(err)"); n != 2 {
		t.Errorf("retryAfterOf is read %d times, want 2 (aiFailure and pingDetail): one of the "+
			"two ways a rate limit reaches a screen is not reading the number", n)
	}

	service := aiServiceGo()
	// The message keeps the spelling every classifier matches on. Changing it
	// would route a 429 to the default case, which says to go and read the log.
	if !strings.Contains(service, `fmt.Sprintf("%s error (429): %s", e.Provider, e.Body)`) {
		t.Error("ai.RateLimited no longer spells (429) in its message, so every caller that " +
			"classifies on the text now falls through to the generic failure")
	}
	if !strings.Contains(service, "return &RateLimited{Provider: a.Describe(), Body: string(respBody), RetryAfter: wait}") {
		t.Error("a 429 from the gateway is not given the typed error, so nothing downstream " +
			"can read what it asked for")
	}
	// Complete and Stream must both route through httpError, or one of the two
	// AI surfaces reports a 429 with no number.
	if n := strings.Count(service, "a.httpError(resp)"); n != 2 {
		t.Errorf("a.httpError is called %d times, want 2 (Complete and Stream): one of them "+
			"still builds its own error and loses the Retry-After", n)
	}
}

// pingDetail takes the error rather than its text, so it can read the duration
// off a typed 429. Its callers are spread across emitted files that do not
// know about each other, and this is the one that was missed: the repo's parse
// test type-checks nothing, so a caller still passing err.Error() parses
// perfectly and fails only when a real project is compiled.
func TestEveryPingDetailCallerPassesTheError(t *testing.T) {
	sources := map[string]string{
		"internal/handlers/ai.go":        aiHandlerGo(),
		"internal/handlers/assistant.go": apiAssistantHandlerGo("example.com/app"),
	}
	seen := 0
	for name, src := range sources {
		for _, bad := range []string{"pingDetail(err.Error())", "pingDetail(msg)"} {
			if strings.Contains(src, bad) {
				t.Errorf("%s calls %s: pingDetail takes the error now, and a string loses the "+
					"Retry-After the gateway sent. This does not fail to parse, so only "+
					"compiling a generated project finds it", name, bad)
			}
		}
		seen += strings.Count(src, "pingDetail(")
	}
	// Two calls and one declaration. A drop here means a caller moved to a
	// file this test does not read, which puts it back out of reach.
	if seen != 3 {
		t.Errorf("%d mentions of pingDetail across the sources this test reads, want 3 "+
			"(the declaration, the status check and the assistant): a caller has moved "+
			"somewhere unguarded", seen)
	}
}
