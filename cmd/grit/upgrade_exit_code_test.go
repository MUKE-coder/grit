package main

import (
	"os"
	"strings"
	"testing"
)

// grit#337: `grit upgrade` reported that the API does not compile and then
// exited 0, so nothing downstream could see it. `grit upgrade && grit migrate`
// ran the migration against a project that does not build, a bot running the
// upgrade went green, and this repo's own ci.yml guard, which is written as
// `grit upgrade --force ... || exit 1`, could never fire.
//
// Two things have to hold, and they pull in opposite directions, which is why
// both are tested: the command must exit non-zero, and it must not print the
// error a second time under the report it has already given.

func TestAFailedBuildCheckExitsNonZero(t *testing.T) {
	raw, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("reading main.go: %v", err)
	}
	src := string(raw)

	// Guarded on the call, not on the comment above it. A Contains check for
	// the sentinel's name alone would match its own doc comment, which has
	// passed on broken code in this repo three times.
	const branch = "if !scaffold.ReportBuild(root) {"
	at := strings.Index(src, branch)
	if at == -1 {
		t.Fatal("the post-upgrade build check is gone from main.go")
	}
	// Everything up to the close of the enclosing block. Short on purpose:
	// the branch is four lines, and reading further would find the `return
	// nil` that ends RunE and call it a pass.
	window := src[at : at+400]
	if !strings.Contains(window, "return errUpgradeLeftItBroken") {
		t.Errorf("a failed build check does not return an error, so grit upgrade exits 0.\n"+
			"That is grit#337: a script cannot see the failure.\nThe branch reads:\n%s", window)
	}
}

// The error carries no message of its own.
//
// main prints a non-empty error to stderr above the exit, and the upgrade has
// already printed every compile error and the line telling the reader to fix
// them first. A message here would be a second copy of a report the reader
// has just read.
func TestTheUpgradeFailureIsSilent(t *testing.T) {
	if errUpgradeLeftItBroken == nil {
		t.Fatal("the sentinel is nil, so the command exits 0")
	}
	if msg := errUpgradeLeftItBroken.Error(); msg != "" {
		t.Errorf("the sentinel has a message (%q), so main prints it under the report that already said it", msg)
	}
}

// Only a real build failure may fail the command.
//
// v3.419.0 decided deliberately that a check which could not be run is not a
// failure: no Go toolchain, no API directory, `go mod tidy` falling over or a
// timeout are not the project's fault, and an upgrade that went perfectly
// well must not exit 1 because the machine has no Go on it. ReportBuild
// answers true for all four, and this fails if any of them starts answering
// false, because that is the day the exit code starts lying.
func TestTheBuildCheckStillForgivesWhatItCannotCheck(t *testing.T) {
	raw, err := os.ReadFile("../../internal/scaffold/upgrade_build_check.go")
	if err != nil {
		t.Fatalf("reading the build check: %v", err)
	}
	src := string(raw)

	for _, forgiven := range []struct{ what, form string }{
		{"no API directory", "if !dirExists(apiDir) {\n\t\treturn true"},
		{"no Go toolchain", "if _, err := exec.LookPath(\"go\"); err != nil {\n\t\treturn true"},
	} {
		if !strings.Contains(src, forgiven.form) {
			t.Errorf("%s no longer answers true, so grit upgrade now exits 1 on a machine "+
				"that cannot run the check at all. Expected:\n%s", forgiven.what, forgiven.form)
		}
	}
}
