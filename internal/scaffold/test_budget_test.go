package scaffold

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MUKE-coder/grit/v3/internal/ui"
)

// grit#335: this package is the slowest thing in the repo and had quietly gone
// past `go test`'s 600 second default, which nobody learned from a slow test.
// They learned it from a timeout panic, and a timeout panic names whichever
// test the alarm interrupted rather than the slow one, so the reader goes and
// looks at something innocent. Worse, the same suite was red on a Windows
// machine and green on CI's Linux runners: a suite that is red locally and
// green in CI teaches people to ignore a red suite, and that habit costs more
// than the minutes.
//
// Two things here. The package stops paying for work no test wants, and it
// reports its own margin while there is still time left to read the message.

// budgetShare is how much of go test's timeout this package may use before it
// says so. Eighty per cent is the number the report proposed, and it leaves
// enough room that the warning arrives before the panic would.
const budgetShare = 0.8

func TestMain(m *testing.M) {
	// No test in this package asserts anything about go.sum or a resolved
	// version, and seven full scaffolds happen across the suite: `go mod tidy`
	// was 381 seconds of a 1565 second run, between 35 and 84 seconds a time,
	// resolving the same dependency graph again and again.
	//
	// Stubbed for the whole package rather than per test, because the cost
	// arrives through Run, RunSingle and Upgrade, so every test that reaches
	// any of them pays it without mentioning dependencies at all.
	//
	// Safe because nothing here compiles a scaffolded project: the package's
	// one build check is driven against a directory that does not exist. If
	// that ever changes, the test that needs a real go.sum should restore this
	// for itself rather than make the whole package pay again.
	goModTidy = func(dir string, steps *ui.Stepper) error { return nil }

	start := time.Now()
	code := m.Run()

	// After m.Run, so the figure covers every test rather than this one.
	if over, msg := overTestBudget(time.Since(start)); over {
		fmt.Fprintln(os.Stderr, msg)

		// Printed everywhere, fatal only in CI, and the asymmetry is the whole
		// design. A developer machine is not a measuring instrument: this same
		// package was measured at 1320s, 1565s and 2028s in three consecutive
		// runs on one machine in one evening, in that order, with the code
		// getting FASTER between the second and third. Failing on a number
		// that moves 50 per cent with nothing but the hour would be a flake,
		// and a flaky red suite is the exact habit this is meant to break.
		//
		// CI runners are consistent, and the complaint in the report was the
		// divergence: red locally and green in CI. So CI is where this is
		// enforced, and locally it is a number to read (grit#335).
		if os.Getenv("CI") != "" && code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

// overTestBudget reads the timeout this run was actually given. flag.Lookup
// rather than a constant of our own, because the number varies by caller: CI
// passes 20m, a bare `go test` gets the 10m the tool injects, and a margin
// only means anything against the real one.
func overTestBudget(elapsed time.Duration) (bool, string) {
	f := flag.Lookup("test.timeout")
	if f == nil {
		return false, ""
	}
	getter, ok := f.Value.(flag.Getter)
	if !ok {
		return false, ""
	}
	limit, ok := getter.Get().(time.Duration)
	if !ok {
		return false, ""
	}
	return budgetMessage(elapsed, limit)
}

// budgetMessage is the decision on its own, with no flag and no clock in it, so
// it can be tested without depending on how long this machine takes.
func budgetMessage(elapsed, limit time.Duration) (bool, string) {
	// `-timeout 0` means no timeout at all, so there is no margin to report.
	if limit <= 0 {
		return false, ""
	}
	if elapsed < time.Duration(float64(limit)*budgetShare) {
		return false, ""
	}
	return true, fmt.Sprintf(
		"\ninternal/scaffold took %s of its %s timeout, which is %.0f%% and over the %.0f%% this\n"+
			"check allows. Nothing above failed: this is the margin running out, said now rather\n"+
			"than as a timeout panic later, which would name whichever test the alarm interrupted\n"+
			"instead of the slow one. To see where it goes:\n\n"+
			"  go test ./internal/scaffold/ -count=1 -timeout 60m -json > out.json\n\n"+
			"Then raise the timeout deliberately if the work really has grown (grit#335).\n",
		elapsed.Round(time.Second), limit, 100*float64(elapsed)/float64(limit), 100*budgetShare)
}

// The guard's own arithmetic, with no clock and no flag in it. Changing
// budgetShare or the comparison has to fail here.
func TestTheTestBudgetGuardFiresAtItsThreshold(t *testing.T) {
	for _, c := range []struct {
		name    string
		elapsed time.Duration
		limit   time.Duration
		want    bool
	}{
		{"well inside", 60 * time.Second, 20 * time.Minute, false},
		{"just inside 80%", 15*time.Minute + 59*time.Second, 20 * time.Minute, false},
		{"exactly 80%", 16 * time.Minute, 20 * time.Minute, true},
		{"past it", 19 * time.Minute, 20 * time.Minute, true},
		// The run that prompted the report: 601s against the 600s default.
		{"the run from the report", 601 * time.Second, 10 * time.Minute, true},
		{"no timeout at all", 48 * time.Hour, 0, false},
		{"a negative timeout", time.Hour, -1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			over, msg := budgetMessage(c.elapsed, c.limit)
			if over != c.want {
				t.Fatalf("budgetMessage(%s, %s) = %v, want %v", c.elapsed, c.limit, over, c.want)
			}
			if over && msg == "" {
				t.Error("the guard fired with nothing to read, which is the failure mode it replaces")
			}
			if !over && msg != "" {
				t.Errorf("the guard did not fire but produced %q", msg)
			}
		})
	}
}

// The saving above only happens if the scaffold resolves dependencies through
// the variable. Someone inlining exec.Command("go", "mod", "tidy") at a call
// site, or adding a fourth one that does, gets the 80 seconds back per scaffold
// and nothing would otherwise say so: the suite would simply be slow again,
// which is how this started.
func TestEveryScaffoldResolvesDepsThroughTheOneVariable(t *testing.T) {
	deps, err := os.ReadFile("go_deps.go")
	if err != nil {
		t.Fatal(err)
	}
	// Guarded on the declaration, not on prose about it: a Contains check for
	// the name alone matches the comment that explains the name.
	if !strings.Contains(string(deps), "var goModTidy = func(dir string, steps *ui.Stepper) error {") {
		t.Error("goModTidy is not a variable any more, so a test cannot scaffold without " +
			"resolving the whole dependency graph, and this package goes back to spending " +
			"a quarter of its run on a go.sum nothing reads")
	}

	body, err := os.ReadFile("scaffold.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(body)
	if n := strings.Count(src, "goModTidy("); n != 3 {
		t.Errorf("scaffold.go calls goModTidy %d times, want 3 (the API twice and the desktop "+
			"client once): a call that went missing means a project ships with no go.sum, and "+
			"a fourth means somewhere new is resolving dependencies", n)
	}
	// The whole point is that nothing bypasses it.
	if strings.Contains(src, `"mod", "tidy"`) {
		t.Error("scaffold.go runs go mod tidy directly instead of through goModTidy, " +
			"so a test cannot stub it")
	}
}
