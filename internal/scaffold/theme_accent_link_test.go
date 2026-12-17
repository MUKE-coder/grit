package scaffold

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The accent as the colour of a LINK, which is the half of grit#330 that was
// left open on purpose.
//
// v3.631.0 converted the 89 sites whose own class list named the accent wash
// underneath them, because there the line says out loud which surface the text
// sits on. It left 247 bare `text-accent` sites alone, and the reason it gave
// was sound: `text-accent` does three different jobs with three different
// rules, and the two classifiers written at the time each filed a decorative
// icon under "text" and a link under "icon".
//
// What settled it was not a better classifier. It was an axe run over all 39
// routes of a real generated admin at THEME=amber, the worst theme as text at
// 2.15:1. Every accent node axe flagged carried one of two classes:
//
//	hover:underline            an underline on hover is the link affordance,
//	                          and nothing but text is underlined
//	hover:text-accent-hover   a text colour changing to another text colour
//
// Both are decidable by reading one line, and all 65 sites in the templates
// that carry either are text. That is the classifier, and it comes from the
// nodes that actually failed rather than from a guess about intent.
//
// Measured on the real screens: 1.89:1 on a cron expression over --bg-tertiary,
// 2.14:1 on the dashboard's "View all", on "Back to Blogs", on "GDPR page", on
// the jobs tab and on the /system card's "Open".
func TestAccentTextOnALinkUsesTheTextToken(t *testing.T) {
	// Either hover spelling, including the group- prefix the marketing cards
	// use, which is the same question about the same two colours.
	hover := regexp.MustCompile(`hover:underline\b|hover:text-accent-hover\b`)
	bareText := regexp.MustCompile(`text-accent([^-\w/]|$)`)

	for _, path := range classListSources(t) {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(body), "\n") {
			if !hover.MatchString(line) {
				continue
			}
			if m := bareText.FindString(line); m != "" {
				t.Errorf("%s: this line colours a link with a bare text-accent, which measures "+
					"2.15:1 on a white page in amber and under AA in two more themes. "+
					"Use text-accent-text.\n  %s", path, strings.TrimSpace(line))
			}
		}
	}
}

// The hover has the same two-jobs problem as the resting colour, and it is
// easy to miss because converting the base reads as done.
//
// A FILL's hover goes towards the page so the button lifts under the cursor:
// amber's --accent #f59e0b hovers to #d97706, lighter. Used as the hover of a
// text link that is already #92400e, that is a jump to 3.19:1 on white, so the
// link would pass at rest and fail while somebody is pointing at it.
func TestTheAccentTextHoverTokenIsMappedForTailwind(t *testing.T) {
	for _, pair := range []struct {
		what string
		css  string
	}{
		{"the root map", themeTokenMapCSS()},
		{"the scoped map", themeScopedTokenCSS()},
	} {
		if !strings.Contains(pair.css, "--color-accent-text-hover:") {
			t.Errorf("%s has no --color-accent-text-hover, so hover:text-accent-text-hover "+
				"paints nothing: an unknown Tailwind colour renders no colour at all and "+
				"reports no error", pair.what)
		}
		// Falls back to the fill's hover, so every theme keeps the hover it
		// has today and only a theme that needs its own declares one. The
		// fallback is also what keeps a hand-written theme working after an
		// upgrade.
		if !strings.Contains(pair.css, "var(--accent-text-hover, var(--accent-hover))") {
			t.Errorf("%s does not fall back to --accent-hover: every theme that declares no "+
				"override would lose its hover entirely", pair.what)
		}
	}
}

// And the value itself has to read, on every surface the resting colour was
// measured against, in light mode and in dark.
func TestTheAccentTextHoverReadsOnEverySurface(t *testing.T) {
	alphas := accentWashAlphas(t)

	checked := 0
	for _, th := range paletteThemes(t) {
		accent := th.vals["accent"]
		hover := th.vals["accent-text-hover"]
		if hover == "" {
			hover = th.vals["accent-hover"]
		}
		if hover == "" {
			t.Errorf("%s: no hover colour resolves for accent text at all", th.name)
			continue
		}
		for _, surface := range []string{"bg-primary", "bg-secondary", "bg-tertiary"} {
			bg, ok := th.vals[surface]
			if !ok {
				continue
			}
			checked++
			if r := themeContrast(t, hover, bg); r < aaNormalText {
				t.Errorf("%s: accent text hover %s on --%s %s measures %.2f:1, under AA. "+
					"A link that passes at rest and fails under the cursor is still a failure.",
					th.name, hover, surface, bg, r)
			}
			for _, a := range alphas {
				wash := compositeOver(t, accent, bg, a)
				if r := themeContrast(t, hover, wash); r < aaNormalText {
					t.Errorf("%s: accent text hover %s on bg-accent/%d over --%s measures %.2f:1, under AA",
						th.name, hover, int(a*100), surface, r)
				}
			}
		}
	}
	if checked < 27 {
		t.Errorf("measured %d theme/surface pairs, and ten themes on three surfaces is 30", checked)
	}
}

// The dark half, resolved the way the cascade does it. Same shape as
// TestEveryThemeReadsAsTextInDarkMode, and for the same reason: the regression
// that test exists for was an ABSENT value, not a wrong one, and a hover token
// that falls back twice can land on a light-mode value on a near-black page.
func TestTheAccentTextHoverReadsInDarkMode(t *testing.T) {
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

	washes := accentWashAlphas(t)
	checked := 0
	for _, theme := range paletteThemes(t) {
		own := perTheme[theme.name]
		if own == nil {
			own = map[string]string{}
		}

		hover := resolveDark("accent-text-hover", own, base, theme.vals)
		if hover == "" {
			hover = resolveDark("accent-hover", own, base, theme.vals)
		}
		if hover == "" {
			t.Errorf("%s: dark mode resolves no hover colour for accent text", theme.name)
			continue
		}

		fill := resolveDark("accent", own, base, theme.vals)
		for _, surface := range []struct {
			what string
			hex  string
		}{
			{"the page", resolveDark("bg-primary", own, base, theme.vals)},
			{"a card", resolveDark("bg-tertiary", own, base, theme.vals)},
		} {
			checked++
			if got := themeContrast(t, hover, surface.hex); got < aaNormalText {
				t.Errorf("%s: accent text hover %s on %s (%s) is %.2f:1, under AA",
					theme.name, hover, surface.what, surface.hex, got)
			}
			for _, alpha := range washes {
				washed := compositeOver(t, fill, surface.hex, alpha)
				if got := themeContrast(t, hover, washed); got < aaNormalText {
					t.Errorf("%s: accent text hover %s on bg-accent/%d over %s (composites to %s) is %.2f:1, under AA",
						theme.name, hover, int(alpha*100), surface.what, washed, got)
				}
			}
		}
	}
	if checked < 18 {
		t.Errorf("only %d theme/surface pairs were checked, and ten themes on two surfaces is 20", checked)
	}
}

// classListSources is every file that emits a class list, both trees, .go and
// .tmpl. Named here because two sweeps now need the same list, and the one
// thing that made the v3.630.0 sweep pass with nine violations in front of it
// was the directories it did not walk.
func classListSources(t *testing.T) []string {
	t.Helper()

	var sources []string
	// internal/generate writes the portal pages and the desktop resource
	// screens, and a sweep is blind to the directories it does not walk.
	for _, tree := range []string{".", filepath.Join("..", "plugin"), filepath.Join("..", "generate")} {
		err := filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			// Skipped because this file, and the sweep beside it, contain the
			// pattern in their own regexps and their own prose.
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
	if len(sources) < 450 {
		t.Fatalf("only read %d sources, so the sweep is looking in the wrong place", len(sources))
	}
	tmpl := 0
	for _, p := range sources {
		if strings.HasSuffix(p, ".tmpl") {
			tmpl++
		}
	}
	if tmpl < 50 {
		t.Fatalf("only read %d .tmpl files, and missing those is half of why the first "+
			"version of this sweep passed on nine violations", tmpl)
	}
	return sources
}
