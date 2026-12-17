package scaffold

import (
	"regexp"
	"strings"
	"testing"
)

// The three plain text tokens, on every surface their own theme paints.
//
// This is the third family of the same mistake and the widest one (grit#341).
// --text-muted was chosen against the PAGE in every theme that documented a
// number at all, and the admin puts muted captions on cards, on table headers
// and on hovered rows. Eight of ten themes failed: aurora 3.33:1 on
// --bg-tertiary, pulse 2.70:1, and pulse failed on the page too at 2.85:1.
// Dark mode was the same, 3.48:1 on a hovered row.
//
// Found by an axe pass at THEME=aurola, which is the default and the one no
// sweep had run against: the amber sweep that closed grit#330 saw none of it
// because amber's muted is 6.24:1 at worst. One theme in one mode tells you
// which ELEMENTS are real; arithmetic over every theme and surface tells you
// which VALUES fail.

// textTokens is every token the templates set as a plain text colour. The
// accent and the status roles have their own tests, because they also have a
// fill role and a wash to measure against.
var textTokens = []string{"text-primary", "text-secondary", "text-muted"}

// adminSurfaces is every opaque background the admin paints a text node on.
// bg-hover is the one that decides most of these: a muted caption inside a
// row that lifts on hover is the commonest placement in the whole panel, and
// it was the surface nobody measured.
var adminSurfaces = []string{
	"bg-primary", "bg-secondary", "bg-tertiary", "bg-elevated", "bg-hover",
}

// softWashRoles is every role whose `-soft` wash is painted as a CARD
// background with ordinary text inside it: a selected widget tile is
// `bg-accent-soft` and its description is a plain `text-text-muted`
// paragraph. The pairing is parent-and-child rather than one class list, so
// no sweep can find it and only the arithmetic can: `#6e747d` on
// `bg-accent-soft` over `--bg-secondary` is 3.94:1, which is the node axe
// reported on /settings/dashboard.
var softWashRoles = []string{"accent", "success", "danger", "warning", "info"}

// softWashAlpha is the strength of every `--<role>-soft` in the palette.
const softWashAlpha = 0.12

// textSurfaces is every background a plain text token lands on: the opaque
// surfaces, and a soft wash of each role over the two that a card sits on.
// Not over --bg-tertiary or --bg-hover, because a washed card replaces the
// surface rather than stacking on a row that is already raised.
func textSurfaces(t *testing.T, vals map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, s := range adminSurfaces {
		if v, ok := vals[s]; ok {
			out["--"+s] = v
		}
	}
	for _, base := range []string{"bg-primary", "bg-secondary"} {
		bg, ok := vals[base]
		if !ok {
			continue
		}
		for _, role := range softWashRoles {
			fill, ok := vals[role]
			if !ok {
				continue
			}
			out[role+"-soft over --"+base] = compositeOver(t, fill, bg, softWashAlpha)
		}
	}
	return out
}

func TestEveryTextTokenReadsOnEverySurfaceOfItsTheme(t *testing.T) {
	for _, th := range paletteThemes(t) {
		for _, token := range textTokens {
			fg, ok := th.vals[token]
			if !ok {
				t.Errorf("%s declares no --%s", th.name, token)
				continue
			}
			for surface, bg := range textSurfaces(t, th.vals) {
				if r := themeContrast(t, fg, bg); r < aaNormalText {
					t.Errorf("%s: --%s %s on %s (%s) measures %.2f:1, under AA",
						th.name, token, fg, surface, bg, r)
				}
			}
		}
	}
}

// The same tokens with dark mode on, resolved the way the cascade does it.
// Both dark surface sets are covered: the shared one every theme inherits and
// aurola's own, which is the only theme that declares its own dark canvas.
func TestEveryTextTokenReadsInDarkMode(t *testing.T) {
	addon := adminDarkModeCSSAddon()

	baseMatch := baseDarkBlockRe.FindStringSubmatch(addon)
	if baseMatch == nil {
		t.Fatal("the shared dark surface block is gone, so this test cannot say what is behind the text")
	}
	base := darkDeclarations(baseMatch[1])

	perTheme := map[string]map[string]string{}
	for _, m := range darkThemeBlockRe.FindAllStringSubmatch(addon, -1) {
		perTheme[m[1]] = darkDeclarations(m[2])
	}

	checked := 0
	for _, theme := range paletteThemes(t) {
		own := perTheme[theme.name]
		if own == nil {
			own = map[string]string{}
		}
		// Resolve the whole bag first, so the washes are built from the dark
		// surfaces and the dark fills rather than from the light block's.
		resolved := map[string]string{}
		for _, key := range append(append([]string{}, adminSurfaces...), softWashRoles...) {
			if v := resolveDark(key, own, base, theme.vals); v != "" {
				resolved[key] = v
			}
		}
		for _, token := range textTokens {
			fg := resolveDark(token, own, base, theme.vals)
			if fg == "" {
				t.Errorf("%s: dark mode resolves no --%s", theme.name, token)
				continue
			}
			for surface, bg := range textSurfaces(t, resolved) {
				checked++
				if r := themeContrast(t, fg, bg); r < aaNormalText {
					t.Errorf("%s dark: --%s %s on %s (%s) measures %.2f:1, under AA",
						theme.name, token, fg, surface, bg, r)
				}
			}
		}
	}
	if checked < len(textTokens)*len(adminSurfaces)*9 {
		t.Fatalf("measured %d token-and-surface pairs, which is fewer than nine themes' worth", checked)
	}
}

// The desktop app again, in both shapes, for the same reason as every other
// desktop guard here: it does not read the shared palette and the second copy
// is the one a change forgets. The monorepo shape's light --text-muted was
// 4.40:1 on its own --bg-tertiary.
func TestTheDesktopTextTokensReadOnItsOwnSurfaces(t *testing.T) {
	decl := regexp.MustCompile(`--([a-z-]+):\s*(#[0-9a-fA-F]{3,6})\s*;`)
	block := regexp.MustCompile(`(?s)\{(.*?)\n\}`)

	for shape, src := range map[string]string{
		"apps/desktop": desktopClientGlobalsCSS(),
		"standalone":   desktopIndexCSS(),
	} {
		checked := 0
		for _, b := range block.FindAllStringSubmatch(src, -1) {
			vals := map[string]string{}
			for _, d := range decl.FindAllStringSubmatch(b[1], -1) {
				vals[strings.ToLower(d[1])] = strings.ToLower(d[2])
			}
			if vals["text-muted"] == "" {
				continue
			}
			checked++
			for _, token := range []string{"text-secondary", "text-muted"} {
				fg := vals[token]
				if fg == "" {
					continue
				}
				// The standalone shape calls the page background --background,
				// so it is read under both names.
				surfaces := textSurfaces(t, vals)
				if bg, ok := vals["background"]; ok {
					surfaces["--background"] = bg
					for _, role := range softWashRoles {
						if fill, ok := vals[role]; ok {
							surfaces[role+"-soft over --background"] =
								compositeOver(t, fill, bg, softWashAlpha)
						}
					}
				}
				for surface, bg := range surfaces {
					if r := themeContrast(t, fg, bg); r < aaNormalText {
						t.Errorf("%s: --%s %s on %s (%s) measures %.2f:1, under AA",
							shape, token, fg, surface, bg, r)
					}
				}
			}
		}
		if checked < 2 {
			t.Fatalf("%s: measured %d block(s), expected the light one and the dark one", shape, checked)
		}
	}
}
