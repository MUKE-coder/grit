package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// The localStorage key an app remembers its active organization under is
// written in two packages: the framework's module in internal/scaffold, and
// the TanStack copy this plugin supplies for the single architecture, which
// has no framework module to inject into.
//
// Two things that must agree. A test per side passes while the pair is
// broken, so these read both in one place.

func TestTheActiveOrgKeyIsScopedToTheProject(t *testing.T) {
	first := scaffold.ActiveOrgStorageKey("v-keep")
	second := scaffold.ActiveOrgStorageKey("plan595")

	if first == second {
		t.Fatalf("two projects share one key (%q): the collision this scoping exists to stop", first)
	}
	if !strings.Contains(first, "v-keep") {
		t.Errorf("key %q does not name its project, so nothing distinguishes it from the next project's", first)
	}
	// Scoped, but still recognisable in devtools as Grit's rather than the
	// application's own.
	if !strings.HasPrefix(first, "grit.") {
		t.Errorf("key %q lost the grit. prefix", first)
	}
}

// A directory renamed by hand after generation must still produce a usable
// key rather than one the browser silently refuses.
func TestTheActiveOrgKeySurvivesAnAwkwardProjectName(t *testing.T) {
	for _, name := range []string{"My Project", "", "....", "Keep/v2"} {
		key := scaffold.ActiveOrgStorageKey(name)
		if strings.ContainsAny(key, " /\\\"'") {
			t.Errorf("project %q produced key %q, which carries a character a key should not", name, key)
		}
		if !strings.HasSuffix(key, ".active_org") {
			t.Errorf("project %q produced key %q, which is not an active-org key at all", name, key)
		}
	}
}

func TestTheTanStackModuleDerivesTheSameKeyAsTheFramework(t *testing.T) {
	const project = "plan595"
	want := scaffold.ActiveOrgStorageKey(project)

	module := mtTanStackActiveOrg(Context{ProjectName: project, Frontend: "tanstack"})

	if !strings.Contains(module, `const KEY = "`+want+`";`) {
		t.Fatalf("the TanStack active-org module does not use the framework's key %q.\nIt emitted:\n%s", want, firstLines(module, 20))
	}
}

// The strongest guard: nobody anywhere still writes the unscoped literal.
// A second copy of the string is how the pair goes wrong, and it goes wrong
// silently, because a stale organization id produces a 404 rather than an
// error anybody reads.
func TestNobodyStillHardcodesTheUnscopedKey(t *testing.T) {
	const stale = `"grit.active_org"`

	for _, dir := range []string{".", filepath.Join("..", "scaffold")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("reading %s: %v", dir, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading %s: %v", path, err)
			}
			for number, line := range strings.Split(string(body), "\n") {
				// Prose explaining the key names it, and a guard that
				// matched its own explanation would fail on the comment
				// rather than on the code.
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*") || strings.HasPrefix(trimmed, "/*") {
					continue
				}
				if strings.Contains(line, stale) {
					t.Errorf("%s:%d hardcodes the unscoped key. Call scaffold.ActiveOrgStorageKey(project) instead:\n\t%s",
						path, number+1, trimmed)
				}
			}
		}
	}
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
