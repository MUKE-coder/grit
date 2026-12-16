package main

import (
	"errors"
	"testing"
)

func TestFinishUpgradeFailsWhenTheBuildFails(t *testing.T) {
	err := finishUpgrade("/project", func(string) bool { return false })
	if !errors.Is(err, errUpgradeBuildFailed) {
		t.Fatalf("expected errUpgradeBuildFailed, got %v", err)
	}
	// main prints nothing for an empty message, so the build check's own
	// output is the only thing the user sees before the exit.
	if err.Error() != "" {
		t.Errorf("expected an empty message, got %q", err.Error())
	}
}

func TestFinishUpgradeSucceedsWhenTheBuildPasses(t *testing.T) {
	var checked string
	err := finishUpgrade("/project", func(root string) bool {
		checked = root
		return true
	})
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if checked != "/project" {
		t.Errorf("check was called with %q, want /project", checked)
	}
}
