package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// A generated file must not tell somebody to go to an admin page that does not
// exist.
//
// The one this was written for: every generated CSV importer carried
//
//	// The currency for any amount column whose file has no <column>_currency
//	// beside it. System > Settings > General, or APP_CURRENCY.
//
// and there is no Settings page in the admin, General or otherwise. v3.623.0
// corrected that same sentence in the docs, the help text and a repair message
// and missed this copy, because the three it fixed were the three somebody had
// grepped for.
//
// Pointing at a page that is not there is worse than saying nothing: the reader
// goes looking, does not find it, and now distrusts the next instruction too.

// breadcrumbRe finds an admin path written as prose: "System > Settings".
// Three words at most, because "System > Settings > General" is the shape and
// anything longer is a sentence that happens to contain an angle bracket.
var breadcrumbRe = regexp.MustCompile(`System > ([A-Z][A-Za-z]*(?: [a-z]+)*)`)

// systemRouteRe finds the admin routes the templates actually emit.
var systemRouteRe = regexp.MustCompile(`/system/([a-z0-9-]+)`)

// scaffoldSources is every Go file in this package plus the plugin package,
// which between them emit the admin.
func scaffoldSources(t *testing.T) []string {
	t.Helper()
	var out []string
	skipped := 0
	for _, dir := range []string{".", filepath.Join("..", "plugin"), "templates"} {
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			name := info.Name()
			if strings.HasSuffix(name, "_test.go") {
				return nil
			}
			// A repair's match string IS the stale text, and its doc comment
			// explains the stale text, so a sweep that reads repair files
			// reports the fix as the bug. Same convention as the rest of this
			// package: a sweep skips *repair*.go. The cost is that a
			// breadcrumb inside text a repair INSERTS is not checked here,
			// which is why the counts below are asserted.
			if strings.Contains(name, "repair") {
				skipped++
				return nil
			}
			if strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".tmpl") {
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", dir, err)
		}
	}
	if len(out) < 100 {
		t.Fatalf("found only %d source file(s), so this test is reading the wrong place", len(out))
	}
	// If the skip ever swallowed most of the package, the pass would be
	// meaningless. There are a few dozen repair files, not hundreds.
	if skipped > len(out)/4 {
		t.Fatalf("skipped %d repair file(s) against %d read; the skip is too broad to leave "+
			"this test meaning anything", skipped, len(out))
	}
	return out
}

func TestNoTemplateNamesAnAdminPageThatDoesNotExist(t *testing.T) {
	files := scaffoldSources(t)

	// Every /system/<slug> the admin mounts, read from the same sources, so
	// the two halves cannot drift apart by being read from different places.
	routes := map[string]bool{}
	type crumb struct{ file, name, slug string }
	var crumbs []crumb

	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		for _, m := range systemRouteRe.FindAllStringSubmatch(src, -1) {
			routes[m[1]] = true
		}
		for _, m := range breadcrumbRe.FindAllStringSubmatch(src, -1) {
			name := m[1]
			// The first word is the page; anything after it is a section
			// within that page and is not its own route.
			first := strings.Fields(name)[0]
			crumbs = append(crumbs, crumb{path, name, strings.ToLower(first)})
		}
	}

	// A route set this small means the extractor broke, not that the admin
	// shrank. Without this the test passes by finding nothing on both sides.
	if len(routes) < 20 {
		t.Fatalf("found only %d /system/ route(s); systemRouteRe has stopped matching what "+
			"the templates emit, so this test is comparing nothing against nothing", len(routes))
	}

	var bad []string
	for _, c := range crumbs {
		if routes[c.slug] {
			continue
		}
		bad = append(bad, c.file+": \"System > "+c.name+"\", and there is no /system/"+c.slug+" page")
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		known := make([]string, 0, len(routes))
		for r := range routes {
			known = append(known, r)
		}
		sort.Strings(known)
		t.Errorf("%d generated file(s) name an admin page that is not mounted:\n  %s\n\n"+
			"The admin has: %s\n\n"+
			"Name the environment variable or the endpoint instead. A reader who goes looking "+
			"for a page that is not there stops trusting the next instruction too.",
			len(bad), strings.Join(bad, "\n  "), strings.Join(known, ", "))
	}
	t.Logf("%d breadcrumb(s) checked against %d mounted page(s)", len(crumbs), len(routes))
}
