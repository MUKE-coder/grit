package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The dev script decides how long somebody waits every single time they start
// the project, which is the most repeated action in a Grit build. Two things
// used to be in it and both made that wait longer:
//
//	"dev": "rm -rf .next && next dev --webpack --port 3001"
//
// Measured on a generated admin, time from pnpm dev to a rendered /login:
// 36.3s with both, 5.6s with neither. 6.5x, and the two causes multiply.
//
// "rm -rf .next" deletes the incremental compilation cache on every start. It
// was added in commit 8b73b649 whose own message says it was "for faster
// startup on repeated runs", which is the opposite of what it does, and it
// survived twenty months because nothing measured it. This test is that
// measurement's permanent replacement.
func TestNextDevScriptsAreFast(t *testing.T) {
	opts := Options{ProjectName: "contacts", Architecture: ArchTriple, Frontend: FrontendNext, Theme: "emerald"}

	templates := map[string]string{
		"web":   webPackageJSON(opts),
		"admin": adminPackageJSON(opts),
		"docs":  docsPackageJSON(opts),
	}

	// The precondition: these really are Next apps with a dev script. Without
	// this, a renamed template would make every assertion below vacuous.
	checked := 0
	for name, pkg := range templates {
		dev := devScriptOf(t, name, pkg)
		if !strings.Contains(dev, "next dev") {
			t.Fatalf("%s: dev script %q does not run next dev, so this test is asserting nothing", name, dev)
		}
		checked++

		if strings.Contains(dev, "rm -rf .next") {
			t.Errorf("%s: dev deletes .next on every start, throwing away the incremental cache: %q", name, dev)
		}
		if strings.Contains(dev, "--webpack") {
			t.Errorf("%s: dev opts out of Turbopack. grit#77 closed on 2026-09-02: %q", name, dev)
		}
		// The note that explained the flag has to go with it, or the project
		// ships a comment describing a flag that is not there.
		if strings.Contains(pkg, "--webpack is a workaround") {
			t.Errorf("%s: the //dev note still explains a --webpack flag the script no longer has", name)
		}
	}
	if checked != 3 {
		t.Fatalf("checked %d package.json templates, expected 3", checked)
	}
}

// devScriptOf reads the dev script out of a package.json template, by parsing
// it rather than by matching a line, so the test cannot pass because the JSON
// stopped being valid.
func devScriptOf(t *testing.T, name, pkg string) string {
	t.Helper()
	var parsed struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(pkg), &parsed); err != nil {
		t.Fatalf("%s package.json does not parse: %v", name, err)
	}
	dev, ok := parsed.Scripts["dev"]
	if !ok {
		t.Fatalf("%s package.json has no dev script", name)
	}
	return dev
}

// An existing project gets the same fix on upgrade, because the template alone
// reaches new projects only.
func TestRepairDevScriptsFixesAnOldProject(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		// how many changes the repair should report
		fixes int
	}{
		{
			name:  "both, as shipped",
			in:    `"dev": "rm -rf .next && next dev --webpack --port 3001",`,
			want:  `"dev": "next dev --port 3001",`,
			fixes: 2,
		},
		{
			name:  "the cache wipe alone, as the docs app had it",
			in:    `"dev": "rm -rf .next && fumadocs-mdx && next dev --port 3002",`,
			want:  `"dev": "fumadocs-mdx && next dev --port 3002",`,
			fixes: 1,
		},
		{
			name:  "already repaired, left alone",
			in:    `"dev": "next dev --port 3000",`,
			want:  `"dev": "next dev --port 3000",`,
			fixes: 0,
		},
		{
			name:  "a port the project chose itself is kept",
			in:    `"dev": "rm -rf .next && next dev --webpack --port 4100",`,
			want:  `"dev": "next dev --port 4100",`,
			fixes: 2,
		},
		{
			name:  "a Vite app is not touched",
			in:    `"dev": "vite --port 3001",`,
			want:  `"dev": "vite --port 3001",`,
			fixes: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "{\n  \"scripts\": {\n    " + tc.in + "\n    \"build\": \"next build\"\n  }\n}\n"
			out, fixed, _ := devScriptSource(src)
			if !strings.Contains(out, tc.want) {
				t.Errorf("want %s\n got %s", tc.want, out)
			}
			if len(fixed) != tc.fixes {
				t.Errorf("reported %d changes, want %d: %v", len(fixed), tc.fixes, fixed)
			}
			if tc.fixes == 0 && out != src {
				t.Errorf("nothing to fix, but the file was rewritten")
			}
		})
	}
}

// The stale note goes with the flag it explained.
func TestRepairDevScriptsRemovesTheStaleNote(t *testing.T) {
	src := `{
  "scripts": {
    "//dev": "--webpack is a workaround for an upstream Turbopack bug: its Google-fonts loader fails to resolve its own @vercel/turbopack-next/internal/font/google/font module, and the app never renders (grit#77). It does not reproduce on every machine, which is why it survived so long. Remove the flag once Turbopack ships the fix and dev gets faster again.",
    "dev": "rm -rf .next && next dev --webpack --port 3001",
    "build": "next build"
  }
}
`
	out, fixed, _ := devScriptSource(src)
	if strings.Contains(out, "//dev") {
		t.Errorf("the note explaining --webpack survived the flag's removal:\n%s", out)
	}
	if len(fixed) != 2 {
		t.Errorf("reported %d changes, want 2: %v", len(fixed), fixed)
	}
	// It must still be valid JSON afterwards, which is the thing a line-based
	// deletion gets wrong: a trailing comma on the last entry.
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Errorf("the repaired package.json does not parse: %v\n%s", err, out)
	}
}

// A project that wrote its own //dev note keeps it: only Grit's text goes.
func TestRepairDevScriptsKeepsSomebodyElsesNote(t *testing.T) {
	src := `{
  "scripts": {
    "//dev": "we run on 3001 because 3000 is the staging tunnel",
    "dev": "rm -rf .next && next dev --webpack --port 3001",
    "build": "next build"
  }
}
`
	out, _, _ := devScriptSource(src)
	if !strings.Contains(out, "3000 is the staging tunnel") {
		t.Errorf("the project's own //dev note was removed:\n%s", out)
	}
}

// The repair on a real directory, not just on a string. This is the path an
// upgrade actually takes, and it is where the first version of this repair was
// found to be removing a note the project had written itself: the string-level
// test passed while the on-disk behaviour was wrong.
func TestRepairDevScriptsOnDisk(t *testing.T) {
	root := t.TempDir()
	admin := filepath.Join(root, "apps", "admin")
	if err := os.MkdirAll(admin, 0o755); err != nil {
		t.Fatal(err)
	}
	// nextAppRoots only returns an app that has a next.config, so without this
	// the repair looks at nothing and the test passes vacuously.
	if err := os.WriteFile(filepath.Join(admin, "next.config.ts"), []byte("export default {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(admin, "package.json")
	src := `{
  "name": "@x/admin",
  "scripts": {
    "//dev": "we run on 3001 because 3000 is the staging tunnel",
    "dev": "rm -rf .next && next dev --webpack --port 3001",
    "analyze": "ANALYZE=true next build"
  }
}
`
	if err := os.WriteFile(pkg, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := Options{ProjectName: "x", Architecture: ArchTriple, Frontend: FrontendNext}
	if err := repairDevScripts(root, opts); err != nil {
		t.Fatalf("repairDevScripts: %v", err)
	}

	out, err := os.ReadFile(pkg)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if strings.Contains(got, "rm -rf .next") || strings.Contains(got, "--webpack") {
		t.Errorf("the dev script was not repaired:\n%s", got)
	}
	if !strings.Contains(got, "3000 is the staging tunnel") {
		t.Errorf("the project's own //dev note was removed:\n%s", got)
	}
	if !strings.Contains(got, "ANALYZE=true") {
		t.Errorf("an unrelated script was lost:\n%s", got)
	}
}
