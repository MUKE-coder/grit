package scaffold

import (
	"strings"
	"testing"
)

// The emitted module, not the helper. A helper that returns the right string
// while the template ignores it is the failure this guards: the key the
// browser actually uses is the one in the file.
func TestTheEmittedActiveOrgModuleCarriesTheProjectScopedKey(t *testing.T) {
	module := activeOrgTS(Options{ProjectName: "v-keep"})

	want := `const KEY = "` + ActiveOrgStorageKey("v-keep") + `";`
	if !strings.Contains(module, want) {
		t.Fatalf("lib/active-org.ts does not declare %s", want)
	}
	if strings.Contains(module, `const KEY = "grit.active_org"`) {
		t.Error("lib/active-org.ts still declares the unscoped key, so two projects on localhost:3000 share one organization id")
	}
}

// Two projects, two keys. Stated as a property rather than a fixed string so
// it keeps testing the thing that matters if the format changes.
func TestTwoProjectsGetTwoActiveOrgModules(t *testing.T) {
	keep := activeOrgTS(Options{ProjectName: "v-keep"})
	plan := activeOrgTS(Options{ProjectName: "plan595"})

	if keep == plan {
		t.Fatal("two projects emit the same active-org module, which is how the last project to run bricks the next one")
	}
}
