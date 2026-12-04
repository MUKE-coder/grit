package plugin

import (
	"os"
	"strings"
	"testing"
)

// The dashboard's markers and the plugins that inject into them.
//
// Two sides that have to agree, and a test on either one passes while the
// pair is broken: the scaffold can rename a marker and its own tests stay
// green, because nothing in that package injects into it. A plugin whose
// marker no longer matches is Optional, so it is skipped in silence and the
// dashboard simply arrives without the team on it.
//
// So this reads both sides. The markers come out of the scaffold's own source
// and the injections out of the plugins', and every injection has to name a
// marker that is really there.
func TestEveryDashboardCardHasAMarkerToLandOn(t *testing.T) {
	page := readSource(t, "../scaffold/web_onboarding_files.go")

	markers := []string{
		"// grit:dashboard-imports",
		"{/* grit:dashboard-stats */}",
		"{/* grit:dashboard-panels */}",
	}
	for _, marker := range markers {
		if !strings.Contains(page, marker) {
			t.Fatalf("the dashboard has no %s, so every card injected at it is skipped in silence", marker)
		}
	}

	for _, file := range []string{"multitenant.go", "stripe.go"} {
		source := readSource(t, file)
		for _, marker := range dashboardMarkersIn(source) {
			if !strings.Contains(page, marker) {
				t.Errorf("%s injects a dashboard card at %q and the dashboard has no such marker", file, marker)
			}
		}
	}
}

// dashboardMarkersIn pulls every dashboard marker a plugin injects at out of
// its source: the value of each Marker: "..." on a line that also names the
// dashboard page.
func dashboardMarkersIn(source string) []string {
	var found []string
	for _, line := range strings.Split(source, "\n") {
		if !strings.Contains(line, "dashboard/page.tsx") {
			continue
		}
		const key = `Marker: "`
		at := strings.Index(line, key)
		if at < 0 {
			continue
		}
		rest := line[at+len(key):]
		end := strings.Index(rest, `"`)
		if end < 0 {
			continue
		}
		found = append(found, rest[:end])
	}
	return found
}

func readSource(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(body)
}
