package ui

import (
	"os"

	"github.com/mattn/go-isatty"
)

// StdinIsTerminal reports whether there is somebody at the keyboard.
//
// It exists because the obvious test is wrong on Windows. Two places asked
// `os.Stdin.Stat()` and read `ModeCharDevice`, which is the idiom everywhere
// else, and on Windows `/dev/null` IS a character device: Git Bash maps it to
// NUL. So
//
//	grit new myapp --triple --saas --saas-organizations --no-install < /dev/null
//
// looked to grit exactly like a terminal, the product prompt opened against a
// handle that returns EOF forever, and the command wrote nothing and never
// exited (grit#316). The redirect was there to say "nobody is answering", which
// is the one thing the check could not hear.
//
// isatty answers it properly in both shells that matter here: a real Windows
// console is a terminal, an MSYS pty (Git Bash, mintty) is a named pipe that
// IsCygwinTerminal recognises, and NUL, a pipe and a file are none of those.
func StdinIsTerminal() bool {
	return IsTerminal(os.Stdin)
}

// Interactive() in stepper.go deliberately still asks ModeCharDevice of
// STDOUT, and is a different question: whether this terminal will act on
// cursor codes. Moving it here would turn the stepper's animation on for
// every Git Bash session at once, which is a change to what the CLI looks
// like and does not belong in a fix for a hang.

// IsTerminal reports whether f is a terminal a person is watching.
//
// Both halves are needed. On Windows, IsTerminal covers a real console and
// IsCygwinTerminal covers the MSYS pty that Git Bash runs under, which is a
// named pipe and fails every other test. On Linux and macOS the first answers
// and the second is always false.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fd := f.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}
