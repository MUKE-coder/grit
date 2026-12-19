package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Both fixtures are real bytes, not hand-written shapes. old_handler.go.txt is
// the handler as the stripe plugin shipped it up to v1.3.0, taken straight out
// of git; fixed_handler.go.txt is the one a freshly generated project gets
// today. A fixture somebody typed would test a file no project has.
func checkoutFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "checkout_trusts_body", name))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}
	return string(raw)
}

func TestTheOldCheckoutHandlerIsReported(t *testing.T) {
	old := checkoutFixture(t, "old_handler.go.txt")

	// The precondition. If the fixture ever stops carrying the vulnerable
	// struct, this test passes while proving nothing at all.
	if !strings.Contains(old, `json:"trial_days"`) {
		t.Fatal("the fixture no longer binds trial_days, so there is nothing here to find")
	}

	p := writeProject(t, map[string]string{
		"internal/handlers/subscription.go": old,
	})
	findings := checkCheckoutTrustsBody(p)
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1", len(findings))
	}
	f := findings[0]
	if f.Level != "error" {
		t.Errorf("level %q, want error: this one has a number attached to it in somebody's Stripe account", f.Level)
	}
	for _, want := range []string{"trial_days", "price_id"} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("the finding does not name %s: %s", want, f.Message)
		}
	}
	if !strings.Contains(f.Fix, "grit plugin update stripe") {
		t.Errorf("the fix does not say what to run: %s", f.Fix)
	}
}

func TestTheFixedCheckoutHandlerIsQuiet(t *testing.T) {
	fixed := checkoutFixture(t, "fixed_handler.go.txt")

	// Two preconditions, because "reports nothing" is the answer a check that
	// reads the wrong file also gives. The fixed handler must still mention
	// price_id, which it accepts and looks up, and must carry the new plan
	// field: a check that fired on price_id alone would report every fixed
	// project forever.
	if !strings.Contains(fixed, "price_id") || !strings.Contains(fixed, `json:"plan"`) {
		t.Fatal("the fixed fixture is not the fixed handler")
	}

	p := writeProject(t, map[string]string{
		"internal/handlers/subscription.go": fixed,
	})
	if findings := checkCheckoutTrustsBody(p); len(findings) != 0 {
		t.Errorf("a fixed project was reported: %+v", findings)
	}
}

// A project with no subscriptions at all has no file to read, and must not be
// told anything about Stripe.
func TestAProjectWithoutSubscriptionsIsQuiet(t *testing.T) {
	p := writeProject(t, map[string]string{
		"internal/handlers/user.go": "package handlers\n",
	})
	if findings := checkCheckoutTrustsBody(p); len(findings) != 0 {
		t.Errorf("a project with no subscriptions was reported: %+v", findings)
	}
}

// The half-fixed case: somebody took the new request struct but left
// trial_days on it. Worth its own case, because one guard answering for two
// independent fields is how half a fix gets reported as a whole one.
func TestAHalfFixedHandlerIsStillReported(t *testing.T) {
	half := strings.Replace(
		checkoutFixture(t, "fixed_handler.go.txt"),
		`	// SuccessPath and CancelPath are paths on this site, not URLs.`,
		"\tTrialDays int `json:\"trial_days\"`\n\t// SuccessPath and CancelPath are paths on this site, not URLs.",
		1,
	)
	if !strings.Contains(half, `json:"trial_days"`) {
		t.Fatal("the half-fixed source was not built, so this case tests nothing")
	}

	p := writeProject(t, map[string]string{
		"internal/handlers/subscription.go": half,
	})
	findings := checkCheckoutTrustsBody(p)
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1", len(findings))
	}
	if !strings.Contains(findings[0].Message, "trial_days") {
		t.Errorf("the finding does not name the field that is still there: %s", findings[0].Message)
	}
	// And it must NOT claim price_id is wrong, because that half is fixed.
	if strings.Contains(findings[0].Message, "price_id and") || strings.Contains(findings[0].Message, "and price_id") {
		t.Errorf("the finding reports price_id, which this handler resolves properly: %s", findings[0].Message)
	}
}
