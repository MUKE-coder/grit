package ui

import (
	"os"
	"testing"
)

// The redirect that says "nobody is answering" must read as nobody answering.
//
// On Windows it did not. /dev/null is NUL, NUL is a character device, and the
// check was `os.Stdin.Stat().Mode()&os.ModeCharDevice != 0`, so
//
//	grit new app --triple --saas --saas-organizations --no-install < /dev/null
//
// looked like a keyboard. The prompt opened against a handle that gives EOF
// forever and the command wrote nothing and never exited (grit#316).
//
// os.DevNull rather than the literal, because that is the point: the name
// differs per platform and the mistake was platform-specific.
func TestDevNullIsNotATerminal(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("opening %s: %v", os.DevNull, err)
	}
	defer f.Close()

	if IsTerminal(f) {
		t.Errorf("%s reads as a terminal, so a redirect cannot say that nobody is answering", os.DevNull)
	}

	// And the old test, to show this is a real difference rather than a
	// rewrite of the same thing. On Windows it is true for NUL; on Linux and
	// macOS it is false, and there the whole bug never existed.
	if info, err := f.Stat(); err == nil {
		t.Logf("%s: ModeCharDevice=%v (the check that was wrong)",
			os.DevNull, info.Mode()&os.ModeCharDevice != 0)
	}
}

// A file is not a terminal either, which is the case that always worked and
// must keep working: `grit new ... < answers.txt`.
func TestAFileIsNotATerminal(t *testing.T) {
	path := t.TempDir() + "/answers.txt"
	if err := os.WriteFile(path, []byte("n\n"), 0o600); err != nil {
		t.Fatalf("writing the file: %v", err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("opening the file: %v", err)
	}
	defer f.Close()

	if IsTerminal(f) {
		t.Error("a regular file reads as a terminal")
	}
}

func TestNoFileIsNotATerminal(t *testing.T) {
	if IsTerminal(nil) {
		t.Error("a nil file reads as a terminal, which would panic one call later")
	}
}
