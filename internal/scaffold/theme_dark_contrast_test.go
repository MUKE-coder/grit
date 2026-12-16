package scaffold

import (
	"regexp"
	"testing"
)

// The accent as TEXT in the admin's dark mode.
//
// v3.630.0 fixed grit#330 by giving the accent a second value for its text
// role, measured against a white page, and shipped the darker value into dark
// mode as well, where it is exactly the wrong direction. `.dark` replaces
// every surface token and no accent token, so a theme whose text accent had
// been darkened for a white page kept that value on a near-black one.
//
// Measured, on the 89 sites v3.630.0 had already converted: amber went from
// 9.20:1 to 2.79:1, coral 4.20 to 2.46, emerald 3.60 to 2.57, atlas 3.82 to
// 2.95, sky 3.33 to 2.61, aurola 3.22 to 2.52. Six of ten themes, and the
// worst of them was a theme that had been passing comfortably.
//
// The fallback chain is the thing this guards, because the regression was not
// a wrong value anywhere: it was an ABSENT one. A theme with no dark block
// inherits the light block's --accent-text, and inheriting across the mode
// boundary is what cannot be allowed. So this resolves the token the way the
// cascade does and measures whatever comes out.

// darkThemeBlockRe matches a per-theme override inside the dark addon. The
// `.dark[data-theme="x"]` form only, so the base block is not mistaken for a
// theme of its own.
var darkThemeBlockRe = regexp.MustCompile(`(?s)\.dark\[data-theme="([a-z]+)"\][^{]*\{(.*?)\n\}`)

// baseDarkBlockRe matches the shared surface block that opens the addon.
var baseDarkBlockRe = regexp.MustCompile(`(?s)\n\.dark,\n\[data-theme-mode="dark"\] \{(.*?)\n\}`)

func darkDeclarations(body string) map[string]string {
	decl := regexp.MustCompile(`--([a-z-]+):\s*(#[0-9a-fA-F]{3,6})\s*;`)
	vals := map[string]string{}
	for _, d := range decl.FindAllStringSubmatch(body, -1) {
		vals[d[1]] = d[2]
	}
	return vals
}

// resolveDark answers what a token is for one theme with dark mode on, in the
// order the cascade does it: the theme's own dark block, then the shared dark
// block, then the theme's light block.
func resolveDark(token string, own, base, light map[string]string) string {
	if v, ok := own[token]; ok {
		return v
	}
	if v, ok := base[token]; ok {
		return v
	}
	return light[token]
}

func TestEveryThemeReadsAsTextInDarkMode(t *testing.T) {
	addon := adminDarkModeCSSAddon()

	baseMatch := baseDarkBlockRe.FindStringSubmatch(addon)
	if baseMatch == nil {
		t.Fatal("the shared dark surface block is gone, so this test cannot say what is behind the text")
	}
	base := darkDeclarations(baseMatch[1])
	if base["bg-primary"] == "" {
		t.Fatal("the shared dark block declares no --bg-primary")
	}

	perTheme := map[string]map[string]string{}
	for _, m := range darkThemeBlockRe.FindAllStringSubmatch(addon, -1) {
		perTheme[m[1]] = darkDeclarations(m[2])
	}

	themes := paletteThemes(t)
	washes := accentWashAlphas(t)

	checked := 0
	for _, theme := range themes {
		own := perTheme[theme.name]
		if own == nil {
			own = map[string]string{}
		}

		text := resolveDark("accent-text", own, base, theme.vals)
		if text == "" {
			// No text role anywhere means text-accent-text falls back to the
			// fill, which is the pre-grit#330 state and measured separately.
			text = resolveDark("accent", own, base, theme.vals)
		}
		if text == "" {
			t.Errorf("%s: dark mode resolves no accent text colour at all", theme.name)
			continue
		}

		page := resolveDark("bg-primary", own, base, theme.vals)
		card := resolveDark("bg-tertiary", own, base, theme.vals)
		fill := resolveDark("accent", own, base, theme.vals)

		for _, surface := range []struct {
			what string
			hex  string
		}{{"the page", page}, {"a card", card}} {
			if got := themeContrast(t, text, surface.hex); got < 4.5 {
				t.Errorf("%s: accent text %s on %s (%s) is %.2f:1, under AA's 4.5:1 for normal text",
					theme.name, text, surface.what, surface.hex, got)
			}
			// And on the accent wash that sits on it, which is the surface
			// grit#330 was reported against: an active nav item and an avatar.
			for _, alpha := range washes {
				washed := compositeOver(t, fill, surface.hex, alpha)
				if got := themeContrast(t, text, washed); got < 4.5 {
					t.Errorf("%s: accent text %s on bg-accent/%d over %s (composites to %s) is %.2f:1, under AA",
						theme.name, text, int(alpha*100), surface.what, washed, got)
				}
			}
			checked++
		}
	}

	if checked < 18 {
		t.Errorf("only %d theme/surface pairs were checked, and ten themes on two surfaces is 20", checked)
	}
}

// The absent-value half, stated on its own so a failure says which it is.
//
// Every theme that darkens its accent for text on a white page must say what
// that role is on a dark one. Inheriting is the bug: the light value is not
// merely suboptimal there, it is further from readable than declaring nothing
// would have been.
func TestADarkenedTextAccentIsNeverInheritedIntoDarkMode(t *testing.T) {
	addon := adminDarkModeCSSAddon()

	perTheme := map[string]map[string]string{}
	for _, m := range darkThemeBlockRe.FindAllStringSubmatch(addon, -1) {
		perTheme[m[1]] = darkDeclarations(m[2])
	}

	baseMatch := baseDarkBlockRe.FindStringSubmatch(addon)
	if baseMatch == nil {
		t.Fatal("the shared dark surface block is gone")
	}
	base := darkDeclarations(baseMatch[1])

	for _, theme := range themes(t) {
		light, hasLight := theme.vals["accent-text"]
		if !hasLight {
			continue
		}
		// midnight ships dark surfaces in its own light block, so its text
		// accent was chosen against them already and is the one value that is
		// correct to carry through.
		if theme.name == "midnight" {
			continue
		}
		if _, ok := base["accent-text"]; ok {
			continue
		}
		own := perTheme[theme.name]
		if own == nil || own["accent-text"] == "" {
			t.Errorf("%s darkens its text accent to %s for a white page and declares nothing for "+
				"dark mode, so that value lands on a near-black canvas. Add an --accent-text to "+
				"a .dark[data-theme=%q] block.", theme.name, light, theme.name)
		}
	}
}

// themes is paletteThemes, named for the one place it reads oddly above.
func themes(t *testing.T) []themeTokens {
	t.Helper()
	return paletteThemes(t)
}
