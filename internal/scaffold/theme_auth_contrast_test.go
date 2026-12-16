package scaffold

import (
	"regexp"
	"strings"
	"testing"
)

// The auth shells carry their own colour table.
//
// packages/shared/themes.ts holds a `primary` and a `primaryFg` per theme, and
// the auth pages are styled from those rather than from the CSS palette: the
// shells publish them as --auth-primary and --auth-primary-fg and every
// control on a sign-in page reads those. So it is a second copy of the accent,
// in a second language, and v3.631.0 darkened two accents in the palette and
// left this one alone.
//
// Measured on the table as v3.633.0 shipped it: white on sky's #0284c7 is
// 4.10:1 and on emerald's #059669 is 3.77:1, which are the exact two numbers
// v3.631.0's own commit message gives as the fill failures it fixed. Seven of
// the nine themes already matched the palette. The two that did not were
// exactly the two that failed, which is what a stale copy looks like.
//
// So this test asks the question that cannot be answered by reading either
// file alone (see the "two things that must agree" shape): does the auth
// table say what the palette says.
func TestTheAuthThemeTableAgreesWithThePalette(t *testing.T) {
	auth := authThemeColors(t)
	palette := map[string]map[string]string{}
	for _, th := range paletteThemes(t) {
		palette[th.name] = th.vals
	}

	compared := 0
	for name, colors := range auth {
		vals, ok := palette[name]
		if !ok {
			// A theme can exist in one and not the other: midnight is the dark
			// default and has no auth shell of its own.
			continue
		}
		compared++

		if got, want := colors["primary"], vals["accent"]; got != want {
			t.Errorf("%s: the auth table's primary is %s and the palette's --accent is %s. "+
				"They are the same colour in two files, so one of them is stale, and the "+
				"stale one is the auth page nobody re-measures.", name, got, want)
		}

		// And the text role, where the palette declares one. A theme whose
		// accent reads as text declares neither, which is the fallback both
		// sides already implement.
		wantText := vals["accent-text"]
		gotText := colors["primaryText"]
		if wantText == "" && gotText != "" {
			t.Errorf("%s: the auth table declares primaryText %s where the palette needs no "+
				"text override at all", name, gotText)
		}
		if wantText != "" && gotText != wantText {
			t.Errorf("%s: the palette's --accent-text is %s and the auth table's primaryText is %q. "+
				"The sign-in page's links are the same question as the admin's.",
				name, wantText, gotText)
		}
	}
	if compared < 8 {
		t.Fatalf("compared %d themes, and the auth table ships nine", compared)
	}
}

// And the arithmetic, so a value that agrees with a wrong palette still fails.
func TestEveryAuthThemeReadsAsAFillAndAsText(t *testing.T) {
	for name, c := range authThemeColors(t) {
		primary, fg, bg := c["primary"], c["primaryFg"], c["bg"]
		card := c["card"]
		if card == "" {
			card = bg
		}
		if primary == "" || fg == "" || bg == "" {
			t.Errorf("%s: the auth table is missing primary, primaryFg or bg", name)
			continue
		}

		// The label on the sign-in button, which is the one that shipped broken.
		if r := themeContrast(t, fg, primary); r < aaNormalText {
			t.Errorf("%s: the sign-in button's label %s on its fill %s measures %.2f:1, under AA",
				name, fg, primary, r)
		}

		// The text role, falling back the way the shells do.
		text := c["primaryText"]
		if text == "" {
			text = primary
		}
		for _, surface := range []struct{ what, hex string }{{"bg", bg}, {"card", card}} {
			if r := themeContrast(t, text, surface.hex); r < aaNormalText {
				t.Errorf("%s: auth link colour %s on %s (%s) measures %.2f:1, under AA. "+
					"That is \"Forgot password?\" and the switch to sign-up.",
					name, text, surface.what, surface.hex, r)
			}
		}
	}
}

// Both copies of the variable block publish the token, or a shell renders the
// link with no colour at all. PulseAuthShell writes its own list rather than
// using the shared const, and a second copy is the one a change forgets.
func TestEveryAuthShellPublishesTheTextToken(t *testing.T) {
	for what, src := range map[string]string{
		"the shared variable block": authShellVars,
		"PulseAuthShell":            adminPulseAuthShell(),
	} {
		if !strings.Contains(src, `["--auth-primary-text" as string]: t.primaryText ?? t.primary`) {
			t.Errorf("%s does not publish --auth-primary-text with its fallback, so a link "+
				"styled with it gets no colour", what)
		}
	}
}

// authThemeColors reads the emitted themes.ts rather than a fixture, so a
// theme added tomorrow is measured without anybody remembering to list it.
func authThemeColors(t *testing.T) map[string]map[string]string {
	t.Helper()

	src := sharedThemes()
	entry := regexp.MustCompile(`(?s)\n  ([a-z]+): \{(.*?)\n  \},`)
	colorBlock := regexp.MustCompile(`(?s)colors: \{(.*?)\n    \}`)
	decl := regexp.MustCompile(`(\w+): "(#[0-9a-fA-F]{3,6})"`)

	out := map[string]map[string]string{}
	for _, m := range entry.FindAllStringSubmatch(src, -1) {
		cols := colorBlock.FindStringSubmatch(m[2])
		if cols == nil {
			continue
		}
		vals := map[string]string{}
		for _, d := range decl.FindAllStringSubmatch(cols[1], -1) {
			vals[d[1]] = d[2]
		}
		if vals["primary"] != "" {
			out[m[1]] = vals
		}
	}
	if len(out) < 9 {
		t.Fatalf("read %d auth themes out of themes.ts, and it ships nine", len(out))
	}
	return out
}
