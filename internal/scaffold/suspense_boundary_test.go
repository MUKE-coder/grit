package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Every emitted page that reads the URL has a Suspense boundary over it.
//
// A fresh --saas project did not build (grit#317). `pnpm build` stopped on
// apps/web with:
//
//	⨯ useSearchParams() should be wrapped in a suspense boundary at page "/register".
//	  Error occurred prerendering page "/register".
//
// `useSearchParams` reads the URL on the client, so a route that calls it with
// nothing suspending above it cannot be prerendered, and Next fails the whole
// build rather than skipping the page. Three sibling pages written by the same
// scaffold already did it correctly, login carrying the comment that explains
// why, so this was not an unknown pattern: it was two templates that were
// never brought in line with the other three. Two, and then a sweep found two
// more in the admin that nobody had built yet.
//
// A test per page would not have caught it, because the pages that were wrong
// were the pages with no test. This reads the template SOURCES instead: any
// function that emits a whole page (it has an `export default`) and reads the
// URL (it names `useSearchParams`) must also carry a boundary. A new page is
// then covered the moment it is written, which is the only version of this
// check worth having.
//
// The sources rather than a generated project, because the generated project
// that reproduces this needs --saas --saas-organizations and a plugin install,
// and a check that only runs under one flag combination is a check that was
// not running on the day it was needed.
func TestEveryPageThatReadsTheURLSuspends(t *testing.T) {
	var offenders []string

	for _, dir := range templateDirs() {
		for _, path := range goSourcesIn(t, dir) {
			for _, fn := range templateFuncs(t, path) {
				if !strings.Contains(fn.body, "useSearchParams") {
					continue
				}
				// Not a page: a helper, a hook, or the Vite converter,
				// which only names the symbol to rewrite its import.
				if !strings.Contains(fn.body, "export default") {
					continue
				}
				if strings.Contains(fn.body, "<Suspense") {
					continue
				}
				offenders = append(offenders,
					filepath.ToSlash(path)+":"+fn.name)
			}
		}
	}

	if len(offenders) > 0 {
		sort.Strings(offenders)
		t.Errorf("%d emitted page(s) read useSearchParams with no Suspense boundary, so "+
			"\"next build\" fails on the prerender:\n  %s\n\n"+
			"    Split the component in two, the way webThemedLoginPage does: rename the\n"+
			"    body to <Name>Form, import Suspense from react, and make the default\n"+
			"    export wrap it with fallback={null}.",
			len(offenders), strings.Join(offenders, "\n  "))
	}
}

// templateDirs are the packages that emit frontend pages. internal/plugin is
// in the list because the second half of grit#317 was a page the multitenant
// plugin writes, and a sweep that stopped at this package would have missed it.
func templateDirs() []string {
	return []string{".", filepath.Join("..", "plugin"), filepath.Join("..", "generate")}
}

func goSourcesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		out = append(out, filepath.Join(dir, name))
	}
	if len(out) == 0 {
		t.Fatalf("no Go sources in %s: the sweep would pass by reading nothing", dir)
	}
	return out
}

type templateFunc struct {
	name string
	body string
}

var funcHeader = regexp.MustCompile(`(?m)^func\s+(?:\([^)]*\)\s*)?([A-Za-z0-9_]+)\s*\(`)

// templateFuncs splits a file into its top-level functions. Text rather than
// go/ast: what is being searched is the contents of raw string literals, which
// the AST hands back already unquoted but without telling you which function
// they came from, and the function is the unit the question is about.
func templateFuncs(t *testing.T, path string) []templateFunc {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")

	marks := funcHeader.FindAllStringSubmatchIndex(text, -1)
	var out []templateFunc
	for i, m := range marks {
		end := len(text)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		out = append(out, templateFunc{
			name: text[m[2]:m[3]],
			body: text[m[0]:end],
		})
	}
	return out
}

// The sweep is only worth anything if it can fail, and a text scan over
// hand-written Go is exactly the kind of check that quietly matches nothing
// after a refactor. So: the pages it is meant to be looking at are there, and
// a page shaped like the bug is caught.
func TestTheSuspenseSweepCanSee(t *testing.T) {
	var pages int
	var sawRegister bool
	for _, dir := range templateDirs() {
		for _, path := range goSourcesIn(t, dir) {
			for _, fn := range templateFuncs(t, path) {
				if !strings.Contains(fn.body, "useSearchParams") ||
					!strings.Contains(fn.body, "export default") {
					continue
				}
				pages++
				if fn.name == "webThemedRegisterPage" {
					sawRegister = true
				}
			}
		}
	}
	if pages < 12 {
		t.Errorf("the sweep found %d page(s) reading useSearchParams; there were 16 when "+
			"it was written, so it has stopped matching the templates", pages)
	}
	if !sawRegister {
		t.Error("webThemedRegisterPage is not in the sweep, and it is the page grit#317 was about")
	}
}
