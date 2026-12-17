package scaffold

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// An `opacity` utility on a text node is a contrast change that no contrast
// guard can see (grit#340).
//
// Every other test in this file's family measures a TOKEN: it reads the hex
// out of the palette and does the arithmetic. `opacity` is applied after the
// token is chosen, by the browser, so the rendered colour is not in any
// source file. --text-muted was deliberately moved from #606078 to #7c7c96
// for measuring 3.1:1; `opacity-70` on it renders 3.42:1 and every test
// stayed green. Seven nodes on two admin routes, found by axe and not by
// anything in this repo.
//
// The honest uses outnumber the dishonest ones, which is why this is narrow
// rather than a ban. Dimming a whole disabled control, an icon, a decorative
// glyph or a row mid-drag is a statement about the control, and the WCAG
// contrast rules exempt disabled elements. Dimming a paragraph is a statement
// about nothing, and it is always replaceable by the token that means what
// the dimming was trying to say.

// dimOpacity matches the utilities that actually lower contrast. opacity-100
// and opacity-0 are excluded: one changes nothing and the other hides the
// element, and neither is a contrast question.
var dimOpacity = regexp.MustCompile(`(^|[^:a-z-])opacity-(5|10|20|25|30|40|50|60|70|75|80|90)\b`)

// textClass is the tell that the dimmed element is carrying words. A size, a
// family, or a decoration that only applies to text.
var textClass = regexp.MustCompile(`text-(xs|sm|base|lg|xl|2xl|3xl|4xl|5xl|6xl)\b|font-mono\b|line-through\b`)

// honestDimming is what the element says about itself. Each of these is a
// reason the dimming is about the control rather than about the text:
//
//   - disabled, cursor-not-allowed: WCAG exempts a disabled control, and a
//     browser dims a native one for the same reason.
//   - aria-hidden, pointer-events-none, blur: not read and not reached.
//   - isDragging, group-, hover:, transition-opacity: a transient state, where
//     the undimmed value is the one somebody reads.
var honestDimming = regexp.MustCompile(
	`disabled|cursor-not-allowed|cursor-no-drop|aria-hidden|pointer-events-none|blur|isDragging|group-|hover:opacity|transition-opacity`)

func TestNoOpacityUtilityDimsText(t *testing.T) {
	flagged := 0
	for _, path := range classListSources(t) {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(body), "\n") {
			if !dimOpacity.MatchString(line) {
				continue
			}
			if honestDimming.MatchString(line) {
				continue
			}
			if !textClass.MatchString(line) {
				continue
			}
			flagged++
			t.Errorf("%s:%d: an opacity utility is dimming text, and no contrast guard can "+
				"measure what it renders. Use the token that means what the opacity meant "+
				"(text-text-secondary, text-text-muted, or a theme's heroMuted).\n  %s",
				path, i+1, strings.TrimSpace(line))
		}
	}
	if flagged > 0 {
		t.Logf("%d dimmed text node(s). The seven axe found were on /system/security and "+
			"/system/routes; the arithmetic found four more themes failing on the auth hero.", flagged)
	}
}

// The hero panel's secondary copy, which is the half of grit#340 that axe
// could not have found: the admin's auth shells are chosen per theme, so a
// sweep of one project sees one shell. atlas's indigo panel rendered white at
// 60% as 3.29:1, emerald's 3.27 and aurora's 4.35, and the project the sweep
// ran against used none of those three.
func TestEveryHeroPanelHasMutedCopyThatReads(t *testing.T) {
	for name, cols := range authThemeColors(t) {
		bg, fg := cols["heroBg"], cols["heroFg"]
		muted := cols["heroMuted"]
		if bg == "" || fg == "" {
			t.Errorf("%s declares no hero panel colours", name)
			continue
		}
		if muted == "" {
			t.Errorf("%s declares no heroMuted, so its hero's secondary copy is heroFg under "+
				"an opacity utility and nothing measures it", name)
			continue
		}
		if r := themeContrast(t, muted, bg); r < aaNormalText {
			t.Errorf("%s: heroMuted %s on heroBg %s measures %.2f:1, under AA", name, muted, bg, r)
		}
		// And it has to be muted, or the field is a second name for heroFg and
		// the shells may as well not have it.
		if strings.EqualFold(muted, fg) {
			t.Errorf("%s: heroMuted is the same value as heroFg, which says nothing", name)
		}
	}
}

// The auth shells' own muted colour, on the two panels it is painted on.
//
// Same family, different table: `muted` in themes.ts is the subtitle under
// every auth heading and the bullet list beside the proof panel. aurora's was
// 3.51:1 on its own form panel and pulse's 2.85:1, which is every sign-in
// subtitle in those two themes. atlas's measured 1.32:1 where it was painted
// on the hero panel, which is what heroMuted is now for.
func TestTheAuthShellsMutedColourReadsOnBothPanels(t *testing.T) {
	for name, cols := range authThemeColors(t) {
		muted := cols["muted"]
		if muted == "" {
			t.Errorf("%s declares no muted colour", name)
			continue
		}
		for _, panel := range []string{"bg", "card"} {
			bg, ok := cols[panel]
			if !ok {
				continue
			}
			if r := themeContrast(t, muted, bg); r < aaNormalText {
				t.Errorf("%s: muted %s on %s %s measures %.2f:1, under AA. That is the "+
					"subtitle under every auth heading.", name, muted, panel, bg, r)
			}
		}
	}
}

// The shells have to USE it. A measured token nobody references is the shape
// of grit#330's first attempt: the value was right and 247 sites still read
// the old one.
func TestTheAuthShellsUseTheHeroMutedToken(t *testing.T) {
	admin := adminAtlasAuthShell() + adminAuroraAuthShell() + adminPulseAuthShell()
	for _, src := range authShellFiles() {
		admin += src
	}
	desktop := desktopAtlasAuthShell() + desktopAuroraAuthShell() + desktopPulseAuthShell()

	for what, src := range map[string]string{
		"the admin's auth shells":   admin,
		"the desktop's auth shells": desktop,
	} {
		if !strings.Contains(src, "heroMuted") {
			t.Errorf("%s never reference heroMuted, so their secondary copy is still dimmed "+
				"with an opacity utility", what)
		}
		for _, banned := range []string{
			`className="text-lg opacity-`,
			`className="text-sm opacity-`,
		} {
			if strings.Contains(src, banned) {
				t.Errorf("%s still dim a paragraph with %q", what, banned)
			}
		}
	}
}
