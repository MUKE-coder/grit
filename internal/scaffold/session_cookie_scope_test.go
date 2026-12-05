package scaffold

import (
	"path/filepath"
	"strings"
	"testing"
)

// The marker cookies, and the two ways they go wrong.
//
// One: the name is shared between projects, so the last project run on this
// machine decides whether the next one thinks you are signed in. Two: the
// gate that reads the cookie and the code that writes it hold separate copies
// of the name, so each file is right on its own and nobody can sign in.

func TestTheMarkerCookiesCarryTheProject(t *testing.T) {
	for _, surface := range []string{"web", "admin"} {
		name := SessionCookieName("v-keep", surface)
		if !strings.Contains(name, "v-keep") {
			t.Errorf("the %s marker %q does not name the project, so every project on this host shares it", surface, name)
		}
		if name == SessionCookieName("plan596", surface) {
			t.Errorf("two projects get the same %s marker", surface)
		}
	}
	// The two halves of one project are separate sessions on purpose.
	if SessionCookieName("keep", "web") == SessionCookieName("keep", "admin") {
		t.Error("the web and admin markers are the same cookie, so signing into one signs into the other")
	}
}

// A project renamed by hand after it was generated. A cookie name is a token:
// a space or a slash in it is not written at all, and the gate then never
// opens.
func TestAMarkerCookieIsAlwaysAUsableName(t *testing.T) {
	for _, project := range []string{"My Project", "", "....", "Keep/v2"} {
		name := SessionCookieName(project, "web")
		for _, bad := range []string{" ", "/", ";", ",", "=", "(", ")"} {
			if strings.Contains(name, bad) {
				t.Errorf("project %q produced the cookie name %q, which contains %q", project, name, bad)
			}
		}
	}
}

// Both sources read in one test. A test per file passes while the pair is
// broken, which is the failure this guards.
func TestTheWebGateReadsTheCookieTheWebAppWrites(t *testing.T) {
	opts := tripleOptions()

	lib := webSessionLib(opts)
	want := `WEB_SESSION_COOKIE = "` + SessionCookieName(opts.ProjectName, "web") + `"`
	if !strings.Contains(lib, want) {
		t.Fatalf("lib/web-session.ts does not declare %s", want)
	}
	if !strings.Contains(lib, "export const WEB_SESSION_COOKIE") {
		t.Error("WEB_SESSION_COOKIE is not exported, so the gate cannot import it and will hold its own copy")
	}

	gate := webProxyTS(opts)
	if !strings.Contains(gate, `import { WEB_SESSION_COOKIE } from "@/lib/web-session"`) {
		t.Error("proxy.ts does not import the cookie name, so it holds a second copy of it")
	}
	if !strings.Contains(gate, "request.cookies.has(WEB_SESSION_COOKIE)") {
		t.Error("proxy.ts does not read the imported name")
	}
	// Not a bare "grit_" sweep: the admin gate embedded in this same file
	// legitimately names the API's own cookies, which are not ours to scope.
	if strings.Contains(gate, `cookies.has("grit_web_session")`) {
		t.Error("proxy.ts still reads the unscoped marker, so every project on this host shares one gate")
	}
}

// The file the gate imports from has to be one this project actually writes.
func TestTheWebSessionLibIsWritten(t *testing.T) {
	opts := tripleOptions()
	root := t.TempDir()
	webRoot := filepath.Join(root, "apps", "web")

	var found bool
	for _, file := range webAuthFiles(webRoot, opts) {
		if file.path == filepath.Join(webRoot, "lib", "web-session.ts") {
			found = true
			if !strings.Contains(file.content, SessionCookieName(opts.ProjectName, "web")) {
				t.Error("the written lib does not carry the project-scoped name")
			}
		}
	}
	if !found {
		t.Fatal("apps/web/lib/web-session.ts is never written, so proxy.ts imports a file that does not exist")
	}
}

// An upgrade refreshes the marker library and the gate separately, and
// refuses either one the reader has edited. Writing only the new name would
// leave an old gate reading a cookie nothing sets, which locks everybody out
// with no way back in. Both names are written; only the new one is read.
func TestTheMarkerIsWrittenUnderBothNamesSoAnOldGateStillOpens(t *testing.T) {
	opts := tripleOptions()

	for _, surface := range []struct {
		name   string
		lib    string
		legacy string
	}{
		{"admin", adminSessionLib(opts), "grit_admin_session"},
		{"web", webSessionLib(opts), "grit_web_session"},
	} {
		if !strings.Contains(surface.lib, `= "`+surface.legacy+`"`) {
			t.Errorf("the %s library no longer writes %s, so a gate it did not manage to upgrade opens for nobody",
				surface.name, surface.legacy)
		}
		if !strings.Contains(surface.lib, SessionCookieName(opts.ProjectName, surface.name)) {
			t.Errorf("the %s library does not write the project-scoped marker", surface.name)
		}
	}
}

// The gates read the scoped name only. Reading the legacy one as well would
// keep the leak open: that cookie is what another project on this host wrote.
func TestTheGatesReadTheScopedNameOnly(t *testing.T) {
	root := t.TempDir()
	opts := tripleOptions()

	adminGate := adminFileMap(root, opts)[filepath.Join(root, "apps", "admin", "proxy.ts")]
	if adminGate == "" {
		t.Fatal("apps/admin/proxy.ts is not written")
	}
	if strings.Contains(adminGate, "LEGACY_ADMIN_SESSION_COOKIE") {
		t.Error("the admin gate reads the unscoped marker, so another project's cookie opens this panel")
	}
	if strings.Contains(webProxyTS(opts), "LEGACY_WEB_SESSION_COOKIE") {
		t.Error("the web gate reads the unscoped marker, so another project's cookie opens this app")
	}
}

// The embedded panel's gate, which lives in the host web app's proxy.
//
// It used to read the API's grit_signed_in and grit_access as its only
// signal. Both are set on the API's origin and name no project, so another
// Grit project signed into on this machine opened this panel, and the gate
// also stood aside entirely whenever the API was on a different host, which
// is every real deployment.
func TestTheEmbeddedAdminGateReadsItsOwnProjectsMarker(t *testing.T) {
	opts := tripleOptions()
	marker := SessionCookieName(opts.ProjectName, "admin")

	for name, gate := range map[string]string{
		"the web app's proxy":  webProxyTS(opts),
		"the admin-only proxy": webAdminProxyTS(opts),
	} {
		if !strings.Contains(gate, `const ADMIN_SESSION_MARKER = "`+marker+`"`) {
			t.Errorf("%s does not name this project's admin marker", name)
		}
		if !strings.Contains(gate, "request.cookies.has(ADMIN_SESSION_MARKER)") {
			t.Errorf("%s does not read the marker", name)
		}
		for _, leaky := range []string{`"grit_signed_in"`, `"grit_access"`} {
			if strings.Contains(gate, leaky) {
				t.Errorf("%s still opens on %s, which belongs to the API's origin and names no project", name, leaky)
			}
		}
		// The hostname check existed only because the old cookies lived on
		// the API's origin. With a marker on this one it disabled the gate
		// for every deployment that splits the two.
		if strings.Contains(gate, "apiHostname()") {
			t.Errorf("%s still stands aside when the API is on another host", name)
		}
	}
}

// The standalone panel's gate, same rule.
func TestTheStandaloneAdminGateIgnoresTheAPIsCookie(t *testing.T) {
	root := t.TempDir()
	gate := adminFileMap(root, tripleOptions())[filepath.Join(root, "apps", "admin", "proxy.ts")]
	if gate == "" {
		t.Fatal("apps/admin/proxy.ts is not written")
	}
	if strings.Contains(gate, "API_SIGNED_IN_COOKIE") {
		t.Error("the panel still opens on the API's unscoped cookie, so another project's sign-in reaches it")
	}
	if !strings.Contains(gate, "request.cookies.has(ADMIN_SESSION_COOKIE)") {
		t.Error("the panel's gate no longer reads its own marker")
	}
}
