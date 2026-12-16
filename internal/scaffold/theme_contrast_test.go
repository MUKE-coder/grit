package scaffold

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The accent is asked to do two jobs with opposite contrast requirements, and
// until grit#330 the token set had one value for both.
//
// A FILL is judged against the label printed on top of it, so a mid-tone hue
// has to be dark enough for white to read. The same value as TEXT is judged
// against the surface underneath, so it has to be dark enough to read on white.
// Those pull the same way on a light theme and opposite ways on a dark one:
// sky needed darkening for exactly the reason midnight needed lightening.
//
// This replaces a guard that said "every accent needs a label colour that reads
// on it" and then checked two hard-coded hex values, neither of which was one
// of the ten shipped themes. It passed while five of them failed, which is the
// only kind of test worth deleting: one that reports on something other than
// what it claims.
//
// The arithmetic is here rather than in a fixture so that a new theme is
// covered the day it is added, without anybody remembering to measure it.

const aaNormalText = 4.5

func srgbChannel(v float64) float64 {
	v /= 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func hexChannels(t *testing.T, hex string) (r, g, b float64) {
	t.Helper()
	h := strings.TrimPrefix(hex, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		t.Fatalf("%q is not a six-digit hex colour", hex)
	}
	parse := func(s string) float64 {
		n, err := strconv.ParseUint(s, 16, 16)
		if err != nil {
			t.Fatalf("%q is not hex: %v", hex, err)
		}
		return float64(n)
	}
	return parse(h[0:2]), parse(h[2:4]), parse(h[4:6])
}

func themeLuminance(t *testing.T, hex string) float64 {
	t.Helper()
	r, g, b := hexChannels(t, hex)
	return 0.2126*srgbChannel(r) + 0.7152*srgbChannel(g) + 0.0722*srgbChannel(b)
}

func themeContrast(t *testing.T, a, b string) float64 {
	t.Helper()
	x, y := themeLuminance(t, a), themeLuminance(t, b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

// compositeOver is what bg-accent/10 actually paints: the accent at that alpha
// over whatever opaque surface is behind it. Measuring the text against the
// accent, or against the surface, both give a number that is not what the eye
// sees; the composite is the one axe reports on.
func compositeOver(t *testing.T, fg, bg string, alpha float64) string {
	t.Helper()
	fr, fg_, fb := hexChannels(t, fg)
	br, bg_, bb := hexChannels(t, bg)
	mix := func(f, b float64) int64 {
		return int64(math.Round(alpha*f + (1-alpha)*b))
	}
	return "#" +
		strconv.FormatInt(0x100+mix(fr, br), 16)[1:] +
		strconv.FormatInt(0x100+mix(fg_, bg_), 16)[1:] +
		strconv.FormatInt(0x100+mix(fb, bb), 16)[1:]
}

var themeBlockRe = regexp.MustCompile(`(?s)\[data-theme="([a-z]+)"\] \{(.*?)\n\}`)

type themeTokens struct {
	name string
	vals map[string]string
}

func paletteThemes(t *testing.T) []themeTokens {
	t.Helper()
	css := themePaletteCSS()
	decl := regexp.MustCompile(`--([a-z-]+):\s*(#[0-9a-fA-F]{3,6})\s*;`)

	var out []themeTokens
	for _, m := range themeBlockRe.FindAllStringSubmatch(css, -1) {
		vals := map[string]string{}
		for _, d := range decl.FindAllStringSubmatch(m[2], -1) {
			vals[d[1]] = d[2]
		}
		out = append(out, themeTokens{name: m[1], vals: vals})
	}
	if len(out) < 9 {
		t.Fatalf("found %d theme blocks, and the palette ships at least nine", len(out))
	}
	return out
}

// accentWashAlphas is every bg-accent/<n> strength the templates put ACCENT
// TEXT on, as a fraction. Read off disk for the same reason the sweep below
// is: the set belongs to the templates, not to this file.
//
// The pairing matters, not the mere presence of the class. bg-accent/90 is in
// the templates and carries text-white, which is a different contrast question
// with a different answer; counting it here asked whether a light violet reads
// on a near-solid violet, which nothing in the product does.
func accentWashAlphas(t *testing.T) []float64 {
	t.Helper()
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	// Either order, bounded to one line, and only where accent text is in the
	// same class list.
	wash := regexp.MustCompile(
		`bg-accent/(\d+)\b[^"'\n]*?text-accent-text|text-accent-text[^"'\n]*?bg-accent/(\d+)\b`)
	seen := map[int]bool{}
	for _, path := range sources {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range wash.FindAllStringSubmatch(string(body), -1) {
			// One group or the other matched, depending on the order.
			raw := m[1]
			if raw == "" {
				raw = m[2]
			}
			n, err := strconv.Atoi(raw)
			if err != nil || n <= 0 || n > 100 {
				continue
			}
			seen[n] = true
		}
	}
	if len(seen) == 0 {
		t.Fatal("found no accent text on an accent wash in the templates, so this test is measuring nothing")
	}
	var out []float64
	for n := range seen {
		out = append(out, float64(n)/100)
	}
	sort.Float64s(out)
	return out
}

// The label on a primary button. This is the one that shipped broken: white on
// emerald's #059669 measured 3.77:1 and white on sky's #0284c7 measured 4.10:1,
// so the primary button failed AA in two themes.
func TestEveryAccentCarriesALabelThatReadsOnIt(t *testing.T) {
	for _, th := range paletteThemes(t) {
		accent, ok := th.vals["accent"]
		if !ok {
			t.Errorf("%s declares no --accent", th.name)
			continue
		}
		fg, ok := th.vals["accent-fg"]
		if !ok {
			t.Errorf("%s declares no --accent-fg, so its button label is whatever it inherits", th.name)
			continue
		}
		if r := themeContrast(t, fg, accent); r < aaNormalText {
			t.Errorf("%s: --accent-fg %s on --accent %s measures %.2f:1, under AA. "+
				"Darken the accent or give the theme a dark label.",
				th.name, fg, accent, r)
		}
	}
}

// Accent as a text colour, on the three surfaces a project paints with and on
// the accent wash that sits on each of them. The wash is the case grit#330
// reported: bg-accent/10 lowers the contrast further, and an active nav item
// and an avatar both use it.
func TestTheAccentTextTokenReadsOnEverySurfaceItLandsOn(t *testing.T) {
	// The wash strengths are read out of the templates rather than listed
	// here. A darker wash is a worse case, so a list written by hand is a list
	// that stops covering the worst case the day somebody writes
	// bg-accent/30 and this test keeps passing.
	alphas := accentWashAlphas(t)

	for _, th := range paletteThemes(t) {
		accent := th.vals["accent"]
		// The point of the fallback: a theme whose accent already reads as
		// text declares no override, and gets --accent.
		text := th.vals["accent-text"]
		if text == "" {
			text = accent
		}

		for _, surface := range []string{"bg-primary", "bg-secondary", "bg-tertiary"} {
			bg, ok := th.vals[surface]
			if !ok {
				continue
			}
			if r := themeContrast(t, text, bg); r < aaNormalText {
				t.Errorf("%s: accent text %s on --%s %s measures %.2f:1, under AA",
					th.name, text, surface, bg, r)
			}
			for _, a := range alphas {
				wash := compositeOver(t, accent, bg, a)
				if r := themeContrast(t, text, wash); r < aaNormalText {
					t.Errorf("%s: accent text %s on bg-accent/%d over --%s measures %.2f:1, under AA. "+
						"That is the active nav item and the avatar initials.",
						th.name, text, int(a*100), surface, r)
				}
			}
		}
	}
}

// The token has to exist in the map or `text-accent-text` compiles to nothing,
// and a Tailwind utility that resolves to nothing renders no colour at all and
// reports no error, which is worse than the contrast bug it replaces.
func TestTheAccentTextTokenIsMappedForTailwind(t *testing.T) {
	css := themeTokenMapCSS()
	if !strings.Contains(css, "--color-accent-text:") {
		t.Fatal("--color-accent-text is not in the @theme map, so text-accent-text is not a utility")
	}
	// With the fallback, so a hand-written theme in an existing project keeps
	// working after an upgrade instead of losing its accent text entirely.
	if !strings.Contains(css, "var(--accent-text, var(--accent))") {
		t.Error("--color-accent-text does not fall back to --accent: a theme that declares " +
			"no override, including one in an older project, would resolve to nothing")
	}
	// Both emitted blocks, or a theme scoped to a surface keeps the root's
	// resolved value and the override silently does nothing (grit#98).
	if !strings.Contains(themeScopedTokenCSS(), "--color-accent-text:") {
		t.Error("the scoped block omits --color-accent-text, so a surface with its own data-theme keeps the root's")
	}
}

// Where the templates put accent text on an accent wash, it has to use the
// text token. This is the one case a sweep can decide: the class list names the
// surface the text sits on, so it says out loud that it is the failing case.
//
// Read off disk rather than by calling the emitters, because the pattern is
// spread over three dozen files and naming them here means the next file to
// get an accent wash is the one nobody adds to the list. _test.go files are
// skipped because this one contains the pattern in its own regexp.
//
// This passed in v3.630.0 with nine violations in front of it, which is worth
// writing down because both holes are the ordinary ones:
//
//   - It globbed internal/scaffold/*.go, so it never read the .tmpl files
//     under templates/ or anything in internal/plugin. Six of the nine were
//     there. A sweep is blind to the directories it does not walk, and the
//     files it does not walk are where nobody has looked.
//   - Its regexp required the wash and the text class to be reachable without
//     crossing a quote, and the commonest way to write the pair is a map:
//     `{ bg: "bg-accent/10", text: "text-accent" }`. Three more were there.
//
// So it now walks the trees and asks the plainer question: does one line name
// an accent wash and also set a bare accent text colour. text-accent/80 is not
// bare and does not count, which is what keeps the two comments in
// admin_form_files.go out of it.
func TestAccentTextOnAnAccentWashUsesTheTextToken(t *testing.T) {
	wash := regexp.MustCompile(`bg-accent/\d+\b|bg-accent-soft\b`)
	bareText := regexp.MustCompile(`text-accent([^-\w/]|$)`)

	var sources []string
	for _, tree := range []string{".", filepath.Join("..", "plugin")} {
		err := filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if strings.HasSuffix(path, "_test.go") {
				return nil
			}
			if strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".tmpl") {
				sources = append(sources, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	tmpl := 0
	for _, path := range sources {
		if strings.HasSuffix(path, ".tmpl") {
			tmpl++
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(body), "\n") {
			if !wash.MatchString(line) {
				continue
			}
			if m := bareText.FindString(line); m != "" {
				t.Errorf("%s: this line names an accent wash and sets a bare text-accent, which "+
					"fails AA in four of the ten themes on the wash and at 2.15:1 in amber. "+
					"Use text-accent-text.\n  %s", path, strings.TrimSpace(line))
			}
		}
	}
	if len(sources) < 400 {
		t.Fatalf("only read %d sources, so the sweep is looking in the wrong place", len(sources))
	}
	if tmpl < 50 {
		t.Fatalf("only read %d .tmpl files, and missing those is half of why this test "+
			"passed on nine violations", tmpl)
	}
}

// The admin's dark canvas lifts each accent a step so it reads on near-black,
// and a lifted accent is a lighter fill, which is the case where a white label
// stops reading. Those pairs live in the admin's own stylesheet rather than in
// the palette, so the test above does not see them.
//
// This is the measurement the guard in admin_a11y_test.go was reaching for when
// it checked two hex literals by hand.
func TestEveryDarkModeAccentCarriesALabelThatReadsOnIt(t *testing.T) {
	css := adminGlobalCSS() + adminDarkModeCSSAddon()

	// Any block, not just [data-theme="..."]: the dark overrides are keyed on
	// .dark[data-theme="..."] and on [data-theme-mode="dark"][...].
	block := regexp.MustCompile(`(?s)\{(.*?)\n\}`)
	decl := regexp.MustCompile(`--(accent|accent-fg):\s*(#[0-9a-fA-F]{3,6})\s*;`)

	pairs := 0
	for _, b := range block.FindAllStringSubmatch(css, -1) {
		vals := map[string]string{}
		for _, d := range decl.FindAllStringSubmatch(b[1], -1) {
			vals[d[1]] = d[2]
		}
		accent, fg := vals["accent"], vals["accent-fg"]
		if accent == "" || fg == "" {
			continue
		}
		pairs++
		if r := themeContrast(t, fg, accent); r < aaNormalText {
			t.Errorf("--accent-fg %s on --accent %s measures %.2f:1, under AA", fg, accent, r)
		}
	}
	if pairs < 3 {
		t.Fatalf("found %d accent/label pairs in the admin stylesheet, so this is measuring almost nothing", pairs)
	}
}

// The desktop app does not read the shared palette. It carries its own light
// and dark blocks and its own Tailwind colour map, so every token the templates
// use has to exist in BOTH or the utility compiles to nothing: an unknown
// Tailwind colour renders no colour at all and reports no error, which is how
// 34 pieces of accent text would have shipped invisible rather than low
// contrast. Found by reading, which is why it has a test now.
func TestTheDesktopAppDefinesTheAccentTextTokenItUses(t *testing.T) {
	// BOTH shapes. The monorepo app under apps/desktop and the standalone one
	// each carry their own stylesheet and their own Tailwind colour map, and
	// the second copy is the one a change forgets: --text-muted #606078 was
	// replaced in the admin for measuring 3.1:1 and sat in the standalone
	// desktop for as long, because the test that guards it reads the admin's
	// stylesheet and nothing else.
	for shape, pair := range map[string][2]string{
		"apps/desktop": {desktopClientGlobalsCSS(), desktopClientTailwindConfig()},
		"standalone":   {desktopIndexCSS(), desktopTailwindConfig()},
	} {
		assertAccentTextIsDefinedAndReadable(t, shape, pair[0], pair[1])
	}
}

func assertAccentTextIsDefinedAndReadable(t *testing.T, shape, src, cfg string) {
	t.Helper()

	if !strings.Contains(cfg, `"accent-text"`) {
		t.Errorf("%s: the Tailwind colours have no accent-text, so text-accent-text paints nothing", shape)
	}
	if n := strings.Count(src, "--accent-text:"); n < 2 {
		t.Errorf("%s: the stylesheet declares --accent-text %d time(s); it needs one in the light "+
			"block and one in the dark, because the two pull in opposite directions", shape, n)
	}

	// And it has to read on the surfaces this app actually paints.
	decl := regexp.MustCompile(`--([a-z-]+):\s*(#[0-9a-fA-F]{3,6})\s*;`)
	block := regexp.MustCompile(`(?s)\{(.*?)\n\}`)
	checked := 0
	for _, b := range block.FindAllStringSubmatch(src, -1) {
		vals := map[string]string{}
		for _, d := range decl.FindAllStringSubmatch(b[1], -1) {
			vals[strings.ToLower(d[1])] = strings.ToLower(d[2])
		}
		accent, text := vals["accent"], vals["accent-text"]
		if accent == "" || text == "" {
			continue
		}
		checked++
		for _, key := range []string{
			"bg-primary", "bg-secondary", "bg-tertiary", "bg-elevated", "bg-hover",
			// The standalone shape calls the page background --background.
			"background",
		} {
			bg, ok := vals[key]
			if !ok {
				continue
			}
			if r := themeContrast(t, text, bg); r < aaNormalText {
				t.Errorf("%s: accent text %s on --%s %s measures %.2f:1, under AA", shape, text, key, bg, r)
			}
			for _, a := range accentWashAlphas(t) {
				if r := themeContrast(t, text, compositeOver(t, accent, bg, a)); r < aaNormalText {
					t.Errorf("%s: accent text %s on bg-accent/%d over --%s measures %.2f:1, under AA",
						shape, text, int(a*100), key, r)
				}
			}
		}
	}
	if checked < 2 {
		t.Fatalf("%s: measured %d palette block(s), expected the light one and the dark one", shape, checked)
	}
}
