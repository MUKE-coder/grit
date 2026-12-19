package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// A plugin that answers with a framework error code the project has never
// heard of writes a file that does not compile, and reports success. The
// stripe entitlement gate did exactly that on any project older than the code
// it answers with, so both entry points have to regenerate.

func TestBothInstallAndUpdateRegenerateTheErrorCodes(t *testing.T) {
	for _, file := range []string{"install.go", "update.go"} {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		if !strings.Contains(string(body), "RefreshErrorCodes(ctx.Root)") {
			t.Errorf("%s does not regenerate the error codes, so a plugin answering with a new "+
				"code leaves the project unable to build", file)
		}
	}
}

// And it must not be recorded as a file the plugin owns, or removing the
// plugin takes the project's error codes with it.
func TestTheRegeneratedCodesAreNotRecordedAsThePluginsFiles(t *testing.T) {
	body, err := os.ReadFile("install.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(body)
	lock := strings.Index(src, "lock.Add(record)")
	refresh := strings.Index(src, "RefreshErrorCodes(ctx.Root)")
	if lock < 0 || refresh < 0 {
		t.Fatal("install.go no longer adds the record and refreshes the codes")
	}
	if refresh < lock {
		t.Error("the codes are regenerated before the lockfile is written, which risks recording " +
			"internal/respond/codes.go as a file the plugin owns")
	}
}

func TestRefreshWritesACodeTheProjectDidNotHave(t *testing.T) {
	root := t.TempDir()
	// The path is the scaffold's answer and not a guess: an --api project
	// keeps its Go code at the root and a monorepo keeps it under apps/api,
	// and the first version of this test wrote its fixture to the wrong one of
	// those and then reported that nothing had been regenerated.
	codes := scaffold.ErrorCodesGoPath(root)
	if err := os.MkdirAll(filepath.Dir(codes), 0o755); err != nil {
		t.Fatal(err)
	}
	// A project generated before the code existed: the file is real, generated,
	// and simply out of date.
	stale := "package respond\n\n// generated, and older than the catalogue\n"
	if err := os.WriteFile(codes, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	// The precondition, asserted: without this the test would pass against a
	// file that already had the code.
	if strings.Contains(stale, "PLAN_FEATURE_REQUIRED") {
		t.Fatal("the fixture already carries the code, so this test proves nothing")
	}

	RefreshErrorCodes(root)

	body, err := os.ReadFile(codes)
	if err != nil {
		t.Fatalf("reading the regenerated codes: %v", err)
	}
	if !strings.Contains(string(body), "PLAN_FEATURE_REQUIRED") {
		t.Error("the regenerated codes do not carry PLAN_FEATURE_REQUIRED")
	}
	if !strings.Contains(string(body), "PLAN_LIMIT_REACHED") {
		t.Error("the regenerated codes lost PLAN_LIMIT_REACHED")
	}
}

// A project that has no such file at all must not be given one in the wrong
// place, and must not fail the install.
func TestRefreshOnSomethingThatIsNotAProjectDoesNotPanic(t *testing.T) {
	RefreshErrorCodes(t.TempDir())
}
