package main

import (
	"os"
	"strings"
	"testing"
)

// There are two commands that update plugins, and the second one is the one
// people actually run.
//
// v3.641.0 taught `grit plugin update` where a repository plugin lives and left
// `grit upgrade` with its own loop calling plugin.Get, so it went on printing
// the refusal grit#344 was filed on over a project whose source it had just
// recorded. Reproduced on a real project before this was written.
//
// A test per command would have passed: each one was internally consistent.
// This reads both call sites, which is the only way the pair can be checked.
func TestBothUpdatePathsReloadFromTheRecordedSource(t *testing.T) {
	body := readSource(t, "main.go")
	loop := functionBody(t, body, "func upgradeInstalledPlugins()")

	if !strings.Contains(loop, "reloadInstalled(") {
		t.Error("grit upgrade does not go through reloadInstalled, so a plugin installed " +
			"from a repository is refused there even though the lockfile records where it is")
	}
	// The call form, not the word: "plugin.Get" also appears in prose and in
	// the name of anything else that gets something.
	if strings.Contains(loop, "plugin.Get(name)") {
		t.Error("grit upgrade still resolves plugins through the built-in registry only")
	}
	if strings.Contains(loop, "not one of Grit's own plugins") {
		t.Error("grit upgrade still prints the refusal grit#344 was filed on")
	}

	cmdBody := readSource(t, "plugin_cmd.go")
	if !strings.Contains(cmdBody, "reloadInstalled(record, ref, from)") {
		t.Error("grit plugin update does not go through reloadInstalled")
	}
	// One writer. If a second one appears, the two can disagree again, and
	// this file is the record of what that cost.
	if n := strings.Count(cmdBody+body, "plugin.Reload("); n != 1 {
		t.Errorf("plugin.Reload is called %d times; it should be called once, by reloadInstalled", n)
	}
}

func readSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// functionBody returns the text from a function's signature to the next
// top-level closing brace, which is enough to tell one loop from another.
func functionBody(t *testing.T, src, signature string) string {
	t.Helper()
	i := strings.Index(src, signature)
	if i < 0 {
		t.Fatalf("%s is not in the source any more, so this test is checking nothing", signature)
	}
	rest := src[i:]
	if end := strings.Index(rest, "\n}\n"); end >= 0 {
		return rest[:end]
	}
	return rest
}
