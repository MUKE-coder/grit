package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The Go toolchain version was six literals and one constant, and only two of
// the six were coupled to a test: TestTemplatesBuildOnTheGoFloor checks the API
// go.mod and the two compose Dockerfiles. The desktop's two go.mod templates,
// the generated lint workflow's setup-go step, and sixteen setup-go steps in
// this repository's own workflows were each a copy nothing compared.
//
// So when GO-2026-7049, -7051 and -7052 landed and the pin moved to go1.26.12,
// the four uncoupled copies would have stayed on 1.26.11 with a green suite.
// That is not hypothetical: the Vulnerability scan job had been red for four
// releases on exactly this, and the thing that was wrong was a literal, not a
// decision.
//
// These three tests sweep instead of listing. A new template that emits a Go
// version is caught without anybody remembering to add it here.

// goVersionAnywhere matches a Go patch version in any of the three spellings
// the templates use: a go.mod directive, a setup-go input, and a golang image
// tag.
var goVersionAnywhere = regexp.MustCompile(
	`(?m)(?:^go |go-version:\s*["']?|golang:)(\d+\.\d+\.\d+)`)

// Every Go version any template emits is GoToolchainPin.
func TestEveryTemplateGoVersionIsThePin(t *testing.T) {
	opts := Options{ProjectName: "shop"}
	desktop := DesktopOptions{ProjectName: "shop"}

	// Named so a failure says which template, because the version itself is
	// the same string in all of them and tells you nothing about where.
	sources := map[string]string{
		"the API go.mod":            apiGoMod(opts),
		"the desktop go.mod":        desktopGoMod(desktop),
		"the desktop client go.mod": desktopClientGoMod("shop"),
		"the generated lint CI":     lintCIYAML(opts),
		"Dockerfile (single)":       dockerfileSingle(),
		"Dockerfile (API)":          dockerfileAPI(),
		"docker-compose.prod.yml":   dockerComposeProd(opts),
	}

	found := 0
	for name, src := range sources {
		for _, m := range goVersionAnywhere.FindAllStringSubmatch(src, -1) {
			found++
			if m[1] != GoToolchainPin {
				t.Errorf("%s emits Go %s, and GoToolchainPin is %s.\n"+
					"A generated project built on the older one carries the standard "+
					"library advisories the pin exists to move past. Raise it here too, "+
					"or read the constant instead of repeating it.",
					name, m[1], GoToolchainPin)
			}
		}
	}
	// A template that stops emitting a version, or a regexp that stops
	// matching, must not look like a pass.
	if found < 6 {
		t.Fatalf("matched only %d Go version(s) across %d templates, so this test "+
			"is asserting almost nothing: check goVersionAnywhere still matches "+
			"the spellings the templates use", found, len(sources))
	}
	t.Logf("%d Go version literal(s) across %d templates, all %s",
		found, len(sources), GoToolchainPin)
}

// This repository's own workflows install the Go that builds the binary and,
// in the Scan job, the Go that govulncheck reports the standard library of. A
// generated project pinned to go1.26.12 scanned by a runner holding 1.26.11
// reports the advisories anyway, which is what "the pin is in CI too" means.
func TestRepoWorkflowsInstallThePin(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) < 5 {
		t.Fatalf("found %d workflow file(s), expected the repository's set: this "+
			"test is reading the wrong directory", len(matches))
	}

	setupGo := regexp.MustCompile(`(?m)go-version:\s*["']?(\d+\.\d+\.\d+)`)
	pinned, offenders := 0, []string{}
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range setupGo.FindAllStringSubmatch(string(data), -1) {
			pinned++
			if m[1] != GoToolchainPin {
				offenders = append(offenders, filepath.Base(path)+" installs Go "+m[1])
			}
		}
	}
	sort.Strings(offenders)
	if len(offenders) > 0 {
		t.Errorf("GoToolchainPin is %s, and %d setup-go step(s) disagree:\n  %s\n"+
			"The Scan job's govulncheck reports the standard library of the Go the "+
			"runner installed, not the one go.mod asks for, so a stale pin here keeps "+
			"the job red after the real fix has shipped.",
			GoToolchainPin, len(offenders), strings.Join(offenders, "\n  "))
	}
	if pinned == 0 {
		t.Fatal("no workflow pins a Go patch version, so this test is asserting nothing")
	}
	t.Logf("%d setup-go step(s) across %d workflow(s), all %s",
		pinned, len(matches), GoToolchainPin)
}

// GoPatchFloors is what grit doctor warns a reader's own Go against, and the
// 1.26 entry had drifted BELOW GoToolchainPin: the pin said 1.26.11 and the
// floor said 10, so a project on the exact patch the scaffold had decided was
// unsafe got no warning. The floor for the pin's own minor is the pin.
func TestThePinsMinorFloorIsThePin(t *testing.T) {
	parts := strings.Split(GoToolchainPin, ".")
	if len(parts) != 3 {
		t.Fatalf("GoToolchainPin %q is not major.minor.patch", GoToolchainPin)
	}
	minor := parts[0] + "." + parts[1]
	floor, ok := GoPatchFloors[minor]
	if !ok {
		t.Fatalf("GoPatchFloors has no entry for %s, the minor GoToolchainPin "+
			"(%s) is on, so grit doctor says nothing to a reader running it",
			minor, GoToolchainPin)
	}
	want := parts[2]
	if got := itoa(floor); got != want {
		t.Errorf("GoToolchainPin is %s but GoPatchFloors[%q] is %s.\n"+
			"A generated project asks for patch %s, so anything below it is a Go "+
			"this release has already decided against: the floor cannot be lower "+
			"than the pin.", GoToolchainPin, minor, got, want)
	}
}

// itoa without importing strconv for one call in one test.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
