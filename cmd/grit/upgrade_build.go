package main

import (
	"errors"
	"fmt"

	"github.com/fatih/color"
)

// errUpgradeBuildFailed ends `grit upgrade` with a non-zero status and no
// extra output. The build check has already printed what failed.
var errUpgradeBuildFailed = errors.New("")

// finishUpgrade runs the build check that ends an upgrade and turns a failed
// build into a non-zero exit, so scripts and CI can tell the project no longer
// compiles (grit#337). check returns true when the build passed or could not
// be checked (no Go toolchain, go mod tidy failing, a timeout), so only a real
// build failure changes the exit code.
func finishUpgrade(root string, check func(string) bool) error {
	if check(root) {
		return nil
	}
	color.New(color.FgHiCyan).Printf("  Fix those first: nothing else will work until it compiles.\n")
	fmt.Println()
	return errUpgradeBuildFailed
}
