package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every marker a plugin injects into a core web file, against the file the
// scaffold actually writes.
//
// These injections are Optional, which is right: the target does not exist on
// a project shape with no web app, and refusing to install over that would be
// worse. The cost is that a marker which has drifted is skipped without a
// word, and the flow then quietly falls back to its defaults. A project whose
// "Sign up" stopped reaching the pricing page, or whose chosen tier stopped
// being charged for, looks precisely like a project nobody configured to do
// either, which is why this went unnoticed through a release.
//
// This reads the plugins' real Injection values rather than their source, so
// an injection written in any shape is covered, and holds each marker against
// the scaffold file that has to contain it.
func TestPluginMarkersExistInTheCoreWebFiles(t *testing.T) {
	root := t.TempDir()
	for _, dir := range [][]string{
		{"apps", "web", "app", "(app)"},
		{"apps", "web", "app", "(marketing)"},
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Join(dir...)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx := Context{
		Root:         root,
		Module:       "shop/apps/api",
		APIRoot:      "apps/api",
		Architecture: "triple",
		Frontend:     "next",
	}

	// Which scaffold source writes each injected file.
	sources := map[string]string{
		"apps/web/lib/after-signup.ts":          "../scaffold/web_onboarding_files.go",
		"apps/web/app/(app)/dashboard/page.tsx": "../scaffold/web_onboarding_files.go",
	}

	injections := append(stripeInjections(ctx), multitenantInjections(ctx)...)

	checked := 0
	for _, injection := range injections {
		source, ours := sources[injection.File]
		if !ours {
			continue
		}
		if !strings.Contains(readSource(t, source), injection.Marker) {
			t.Errorf("a plugin injects into %s at %q and %s writes no such marker",
				injection.File, injection.Marker, source)
		}
		checked++
	}

	// A floor, because the loop above is silent about an injection whose File
	// no longer matches anything in the map: the marker would never be read,
	// and a test that checked nothing would still pass.
	const want = 8
	if checked < want {
		t.Errorf("checked %d injections into the core web files, expected at least %d: "+
			"a File path has probably moved, which leaves its marker unverified", checked, want)
	}
}

// The three lists in after-signup.ts, which between them decide where sign-up
// starts, what it has to pass through, and where the chosen tier gets paid
// for. Named here so renaming one in the template fails loudly rather than
// turning its plugin's injection into a no-op.
func TestAfterSignupKeepsItsThreeLists(t *testing.T) {
	source := readSource(t, "../scaffold/web_onboarding_files.go")
	for _, marker := range []string{
		"// grit:signup-entry",
		"// grit:signup-steps",
		"// grit:plan-redeem",
	} {
		if !strings.Contains(source, marker) {
			t.Errorf("after-signup.ts no longer has %s", marker)
		}
	}
	// The functions the pages and the edge gate call. afterSetupPath is the
	// one that spends the plan: without it the tier rode all the way through
	// sign-up and was dropped at the end of it.
	for _, fn := range []string{
		"export function signupHref()",
		"export function afterSignupPath(",
		"export function afterSetupPath(",
		"export function afterSignInPath()",
	} {
		if !strings.Contains(source, fn) {
			t.Errorf("after-signup.ts no longer exports %s", fn)
		}
	}
}

// The error code the server sends for a stale organization header, and the
// code the API client watches for.
//
// Two files, two languages, one string, and no compiler checks it. If they
// drift the client stops clearing the dead organization id, which is not a
// visible failure: it is the app answering 404 to every request it makes,
// including /auth/me, with nothing logged and no way out but clearing the
// browser's site data. That is the shape of bug this pair exists to prevent,
// so the pair itself gets a test.
func TestTheStaleOrganizationCodeIsTheSameOnBothSides(t *testing.T) {
	const code = "ORGANIZATION_SCOPE_STALE"

	server := readSource(t, "multitenant_files.go")
	if !strings.Contains(server, `code = "`+code+`"`) {
		t.Errorf("the tenant middleware no longer answers %s for a header it rejects", code)
	}

	client := readSource(t, "../scaffold/frontend_api_core.go")
	if !strings.Contains(client, `=== "`+code+`"`) {
		t.Errorf("the API client no longer watches for %s, so a dead organization id is never cleared", code)
	}
	if !strings.Contains(client, "setActiveOrg(null)") {
		t.Error("the API client matches the code and does not clear the organization, which is the half that matters")
	}
}
