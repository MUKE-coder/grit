package scaffold

import (
	"regexp"
	"strings"
	"testing"
)

// The marketing page's structure, as rules rather than as a screenshot.
//
// The page was redesigned around one frame: a 1200px measure with a rule down
// each side, a top border on every section, and an accent square where the
// two cross. Nothing in a Go test can tell you it looks right. These check the
// things that would make it silently wrong instead: a utility that does not
// exist, a token nothing declares, a hardcoded colour that only works on one
// theme, or a tag left open in a string nobody compiles.

// landingSurfaces is every page this redesign touches, in the architectures
// that have them.
func landingSurfaces() map[string]string {
	next := Options{ProjectName: "contacts", Architecture: ArchTriple, Frontend: FrontendNext}
	saas := Options{ProjectName: "contacts", Architecture: ArchTriple, Frontend: FrontendNext,
		SaaS: true, SaaSOrganizations: true, SaaSBilling: true}
	vite := Options{ProjectName: "contacts", Architecture: ArchSingle, Frontend: FrontendTanStack}

	return map[string]string{
		"next home":     webLandingPage(next, true),
		"saas home":     webLandingPage(saas, true),
		"tanstack home": webTanStackIndexRoute(vite),
		"footer":        webFooter(next),
		"saas footer":   webFooter(saas),
		"dev links":     webDevLinks(),
		"navbar":        webNavbar(next),
		"navbar + auth": webNavbarWithAuth(next),
	}
}

// Every grit- utility a page uses has to be declared in the stylesheet.
//
// An unknown Tailwind class renders nothing and reports nothing, so a typo in
// grit-gridbg is an invisible section with no error anywhere. The stylesheet
// is the one place these are defined, and it is shared by both frontends.
func TestEveryLandingUtilityIsDeclared(t *testing.T) {
	used := regexp.MustCompile(`grit-[a-z-]+`)
	declared := map[string]bool{}
	for _, m := range regexp.MustCompile(`\.(grit-[a-z-]+)`).FindAllStringSubmatch(webLandingCSS, -1) {
		declared[m[1]] = true
	}
	// The hero preview's entrance lives in its own stylesheet.
	for _, m := range regexp.MustCompile(`\.(grit-[a-z-]+)`).FindAllStringSubmatch(webHeroPreviewCSS, -1) {
		declared[m[1]] = true
	}
	if len(declared) < 5 {
		t.Fatalf("only %d grit- utilities found in the stylesheet; this test is "+
			"no longer reading it", len(declared))
	}

	for name, src := range landingSurfaces() {
		for _, class := range used.FindAllString(src, -1) {
			if !declared[class] {
				t.Errorf("%s uses .%s, which the stylesheet does not declare, so it "+
					"renders nothing and says nothing", name, class)
			}
		}
	}
}

// The stylesheet's own tokens have to exist in the palette.
//
// --rail is new, and a var() pointing at nothing resolves to nothing: the
// frame's rules and the grid behind the hero would both just not be there.
func TestLandingCSSOnlyUsesDeclaredTokens(t *testing.T) {
	palette := themePaletteCSS()
	declared := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*(--[a-z0-9-]+)\s*:`).FindAllStringSubmatch(palette, -1) {
		declared[m[1]] = true
	}

	refs := regexp.MustCompile(`var\((--[a-z0-9-]+)\)`).FindAllStringSubmatch(webLandingCSS, -1)
	if len(refs) < 3 {
		t.Fatalf("only %d tokens read by the landing stylesheet; it no longer "+
			"looks the way this test expects", len(refs))
	}
	for _, m := range refs {
		if !declared[m[1]] {
			t.Errorf("the landing stylesheet reads %s, which no theme and no "+
				"derivation declares", m[1])
		}
	}
}

// --rail has to be quieter than --border, or the frame draws a box.
//
// It is derived rather than declared per theme, so there is one place to get
// this wrong and nine places it would show.
func TestRailIsDerivedFromTheBorder(t *testing.T) {
	line := tokenLine(derivedTokenCSS(), "--rail")
	if line == "" {
		t.Fatal("--rail is not declared, so every rule on the marketing page is invisible")
	}
	if !strings.Contains(line, "var(--border)") || !strings.Contains(line, "var(--bg-primary)") {
		t.Errorf("--rail is not mixed from the border towards the page: %s", strings.TrimSpace(line))
	}
}

// The accent does three jobs on this page and being the button is not one.
//
// A primary button filled with --accent was the old design. The point of the
// new one is that the accent is spent on the heading word, the corner marks
// and the focus ring, so a page that fills a 48px button with it has lost the
// thing that makes the rest read.
func TestThePrimaryButtonIsNotTheAccent(t *testing.T) {
	for name, src := range landingSurfaces() {
		if strings.Contains(src, "bg-accent px-") || strings.Contains(src, "bg-accent text-accent-fg") {
			t.Errorf("%s fills a button with the accent; the primary button is "+
				"bg-foreground text-background", name)
		}
	}
}

// Nothing on these pages may carry a literal colour.
//
// The page has to work on all nine themes. One #hex or one text-white is a
// surface that is right on the theme it was written against and wrong on the
// other eight, and nobody opens the other eight.
func TestTheLandingPagesCarryNoLiteralColours(t *testing.T) {
	hex := regexp.MustCompile(`(?i)(text|bg|border|fill|stroke|from|via|to)-\[#[0-9a-f]{3,8}\]`)
	for name, src := range landingSurfaces() {
		if m := hex.FindString(src); m != "" {
			t.Errorf("%s hardcodes %s instead of using a theme token", name, m)
		}
		for _, literal := range []string{"text-white", "bg-white", "text-black", "bg-black"} {
			// The grid's mask uses #000 as a mask, not as a colour anybody
			// sees; that is in the stylesheet, not here.
			if strings.Contains(src, literal+" ") || strings.Contains(src, literal+`"`) {
				t.Errorf("%s uses %s, which is right on one theme and wrong on eight", name, literal)
			}
		}
	}
}

// A corner mark is decoration and has to be announced as such.
//
// Two empty squares read out as two unlabelled items by a screen reader, on
// every section, which is noise on a page that has eight of them.
func TestDecorationIsHiddenFromScreenReaders(t *testing.T) {
	for name, src := range landingSurfaces() {
		for _, decoration := range []string{"grit-corner grit-corner-l", "grit-gridbg"} {
			index := 0
			for {
				at := strings.Index(src[index:], decoration)
				if at < 0 {
					break
				}
				at += index
				// The attribute sits within the element's own tag, which
				// starts at the < before it.
				open := strings.LastIndex(src[:at], "<")
				if open < 0 || !strings.Contains(src[open:at], "aria-hidden") {
					t.Errorf("%s renders %s without aria-hidden", name, decoration)
				}
				index = at + len(decoration)
			}
		}
	}
}

// The emitted TSX has to parse.
//
// It is a Go string, so go build is green on a page the browser cannot read.
// A full parser is out of scope here; counting the tags catches the mistake
// this kind of edit actually makes, which is an element left open or closed
// twice after a block was moved.
func TestTheLandingMarkupIsBalanced(t *testing.T) {
	for name, src := range landingSurfaces() {
		for _, tag := range []string{"section", "div", "h1", "h2", "h3", "p", "span", "dl", "ul", "li", "footer", "nav"} {
			// A self-closing tag needs no partner, so it is counted and taken
			// off the opening total rather than matched.
			open := regexp.MustCompile(`<`+tag+`[\s>]`).FindAllString(src, -1)
			selfClosed := regexp.MustCompile(`(?s)<`+tag+`\b[^<>]*/>`).FindAllString(src, -1)
			closed := strings.Count(src, "</"+tag+">")
			if len(open)-len(selfClosed) != closed {
				t.Errorf("%s has %d <%s> (%d self-closing) and %d </%s>",
					name, len(open), tag, len(selfClosed), closed, tag)
			}
		}
	}
}

// grit remove resource Blog cuts between markers. Every link to /blog on
// these pages has to be inside a pair, or removing the resource leaves a 404
// in the footer and in the hero.
func TestEveryBlogLinkCanBeRemoved(t *testing.T) {
	footer := webFooter(Options{ProjectName: "contacts", Architecture: ArchTriple, Frontend: FrontendNext})
	for _, marker := range []string{"// grit:footer:blog-start", "// grit:footer:blog-end"} {
		if !strings.Contains(footer, marker) {
			t.Errorf("the footer's blog link is not wrapped in %s", marker)
		}
	}
	start := strings.Index(footer, "// grit:footer:blog-start")
	end := strings.Index(footer, "// grit:footer:blog-end")
	if start < 0 || end < start || !strings.Contains(footer[start:end], `"/blog"`) {
		t.Error("the footer's blog link is not between its own markers")
	}
}

// The footer must not post to nothing.
//
// The design it came from has a subscribe box. There is no endpoint behind
// one, and a field somebody types their address into that does nothing is
// worse than no field.
func TestTheFooterHasNoDeadForm(t *testing.T) {
	for _, src := range []string{
		webFooter(Options{ProjectName: "contacts", Architecture: ArchTriple, Frontend: FrontendNext}),
		webFooter(Options{ProjectName: "contacts", Architecture: ArchTriple, Frontend: FrontendNext, SaaS: true}),
	} {
		for _, dead := range []string{"<form", "<input", "Subscribe"} {
			if strings.Contains(src, dead) {
				t.Errorf("the footer carries %s with nothing behind it", dead)
			}
		}
	}
}
