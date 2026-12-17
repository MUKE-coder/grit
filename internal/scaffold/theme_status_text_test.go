package scaffold

import (
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The four status roles have the accent's problem and had none of its fix
// (grit#339).
//
// success, danger, warning and info are each one value doing two jobs. As a
// FILL they carry a white label, which is what the toaster and a bg-danger/90
// destructive button paint. As TEXT on a /10 wash of themselves, which is what
// every status badge in the admin paints, the same value is judged against the
// surface underneath and the numbers collapse: 31 of 40 theme-and-role pairs
// measured under AA, and the DEFAULT theme shipped green status text at
// 2.54:1.
//
// Dark mode was worse for a reason worth writing down. Only aurola declared
// any dark status colours at all, so every other theme inherited its LIGHT
// ones onto a near-black page: amber's danger measured 2.40:1 and pulse's info
// 2.15:1. Inheriting a colour across the mode boundary is the same fault
// grit#330's dark half had, in a second place nobody had looked.
//
// The arithmetic lives here, not in a fixture, so a new theme or a new status
// role is measured the day it is added.

var statusRoles = []string{"success", "danger", "warning", "info"}

// softAlphaFromPalette reads the strength of --<role>-soft out of the palette
// rather than restating it. The templates paint status text on the soft wash,
// so the wash's alpha is part of the measurement, and a change from 12% to
// anything darker has to be measured and not assumed.
func softAlphaFromPalette(t *testing.T, role string) float64 {
	t.Helper()
	re := regexp.MustCompile(`--` + role + `-soft:\s*color-mix\(in srgb, var\(--` + role + `\) (\d+)%`)
	m := re.FindStringSubmatch(themePaletteCSS())
	if m == nil {
		t.Fatalf("the palette declares no --%s-soft as a color-mix, so this test cannot say "+
			"what is behind a status badge", role)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 || n > 100 {
		t.Fatalf("--%s-soft mixes %q%%, which is not a usable alpha", role, m[1])
	}
	return float64(n) / 100
}

// statusWashAlphas is every bg-<role>/<n> strength the templates put STATUS
// TEXT on, plus the soft wash, read off disk for the same reason
// accentWashAlphas is: the set belongs to the templates.
//
// Pairing, not presence. bg-danger/90 is all over the templates and carries
// text-white, which is the fill question with the opposite answer; counting it
// here would ask whether a light red reads on a near-solid red, which nothing
// in the product does.
func statusWashAlphas(t *testing.T, role string) []float64 {
	t.Helper()
	wash := regexp.MustCompile(
		`bg-` + role + `/(\d+)\b[^"'\n]*?text-` + role + `-text|text-` + role + `-text[^"'\n]*?bg-` + role + `/(\d+)\b`)

	seen := map[int]bool{}
	for _, path := range classListSources(t) {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range wash.FindAllStringSubmatch(string(body), -1) {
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

	out := []float64{softAlphaFromPalette(t, role)}
	for n := range seen {
		out = append(out, float64(n)/100)
	}
	sort.Float64s(out)
	return out
}

// Every status role, as text, on the three surfaces a project paints with and
// on the washes the templates put it on. This is the measurement grit#339
// reported: the badge is text-<role> on bg-<role>-soft.
func TestEveryStatusRoleHasATextTokenThatReads(t *testing.T) {
	alphas := map[string][]float64{}
	for _, role := range statusRoles {
		alphas[role] = statusWashAlphas(t, role)
	}

	for _, th := range paletteThemes(t) {
		for _, role := range statusRoles {
			fill, ok := th.vals[role]
			if !ok {
				t.Errorf("%s declares no --%s", th.name, role)
				continue
			}
			// The point of the fallback: a theme whose status colour already
			// reads as text declares no override and gets the fill.
			text := th.vals[role+"-text"]
			if text == "" {
				text = fill
			}

			for _, surface := range []string{"bg-primary", "bg-secondary", "bg-tertiary"} {
				bg, ok := th.vals[surface]
				if !ok {
					continue
				}
				if r := themeContrast(t, text, bg); r < aaNormalText {
					t.Errorf("%s: %s text %s on --%s %s measures %.2f:1, under AA",
						th.name, role, text, surface, bg, r)
				}
				for _, a := range alphas[role] {
					wash := compositeOver(t, fill, bg, a)
					if r := themeContrast(t, text, wash); r < aaNormalText {
						t.Errorf("%s: %s text %s on a %d%% %s wash over --%s measures %.2f:1, "+
							"under AA. That is every status badge in the admin.",
							th.name, role, text, int(a*100), role, surface, r)
					}
				}
			}
		}
	}
}

// The same four roles with dark mode on, resolved the way the cascade does it.
// The regression this guards is an ABSENT value rather than a wrong one: a
// theme with no dark status colour inherits the light block's, which is the
// 800-level value the light half of this fix introduces, on a near-black page.
func TestEveryStatusRoleReadsAsTextInDarkMode(t *testing.T) {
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

	alphas := map[string][]float64{}
	for _, role := range statusRoles {
		alphas[role] = statusWashAlphas(t, role)
	}

	checked := 0
	for _, theme := range paletteThemes(t) {
		own := perTheme[theme.name]
		if own == nil {
			own = map[string]string{}
		}

		page := resolveDark("bg-primary", own, base, theme.vals)
		card := resolveDark("bg-tertiary", own, base, theme.vals)

		for _, role := range statusRoles {
			fill := resolveDark(role, own, base, theme.vals)
			text := resolveDark(role+"-text", own, base, theme.vals)
			if text == "" {
				text = fill
			}
			if text == "" || fill == "" {
				t.Errorf("%s: dark mode resolves no %s colour at all", theme.name, role)
				continue
			}
			checked++

			for _, surface := range []struct{ what, bg string }{
				{"the page", page},
				{"a card", card},
			} {
				if surface.bg == "" {
					continue
				}
				if r := themeContrast(t, text, surface.bg); r < aaNormalText {
					t.Errorf("%s dark: %s text %s on %s %s measures %.2f:1, under AA",
						theme.name, role, text, surface.what, surface.bg, r)
				}
				for _, a := range alphas[role] {
					wash := compositeOver(t, fill, surface.bg, a)
					if r := themeContrast(t, text, wash); r < aaNormalText {
						t.Errorf("%s dark: %s text %s on a %d%% %s wash over %s measures %.2f:1, under AA",
							theme.name, role, text, int(a*100), role, surface.what, r)
					}
				}
			}
		}
	}
	if checked < len(statusRoles)*9 {
		t.Fatalf("measured %d theme-and-role pairs in dark mode, and the palette ships "+
			"at least nine themes with four status roles each", checked)
	}
}

// The tokens have to exist in the @theme map or text-<role>-text compiles to
// nothing, and a Tailwind utility that resolves to nothing renders no colour
// at all and reports no error, which is worse than the contrast bug it
// replaces.
func TestTheStatusTextTokensAreMappedForTailwind(t *testing.T) {
	root := themeTokenMapCSS()
	scoped := themeScopedTokenCSS()
	for _, role := range statusRoles {
		name := "--color-" + role + "-text:"
		if !strings.Contains(root, name) {
			t.Errorf("%s is not in the @theme map, so text-%s-text is not a utility", name, role)
		}
		// With the fallback, so a hand-written theme in an existing project
		// keeps its status colours after an upgrade instead of losing them.
		if !strings.Contains(root, "var(--"+role+"-text, var(--"+role+"))") {
			t.Errorf("%s does not fall back to --%s: a theme that declares no override, "+
				"including one in an older project, would resolve to nothing", name, role)
		}
		// Both emitted blocks, or a theme scoped to a surface keeps the root's
		// resolved value and the override silently does nothing (grit#98).
		if !strings.Contains(scoped, name) {
			t.Errorf("the scoped block omits %s, so a surface with its own data-theme keeps the root's", name)
		}
	}
}

// Where the templates put status text on a wash of the same status, it has to
// use the text token. This is the case a sweep can decide, for the same reason
// the accent one can: the class list names the surface the text sits on, so it
// says out loud that it is the failing case.
//
// Three trees, because internal/generate writes the portal and the desktop
// resource pages and a sweep is blind to the directories it does not walk.
func TestStatusTextOnAStatusWashUsesTheTextToken(t *testing.T) {
	type pair struct {
		wash *regexp.Regexp
		bare *regexp.Regexp
		role string
	}
	var checks []pair
	for _, role := range statusRoles {
		checks = append(checks, pair{
			wash: regexp.MustCompile(`bg-` + role + `/\d+\b|bg-` + role + `-soft\b`),
			bare: regexp.MustCompile(`text-` + role + `([^-\w/]|$)`),
			role: role,
		})
	}

	for _, path := range classListSources(t) {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(body), "\n") {
			for _, c := range checks {
				if !c.wash.MatchString(line) {
					continue
				}
				if c.bare.MatchString(line) {
					t.Errorf("%s: this line names a %s wash and sets a bare text-%s, which "+
						"fails AA in most themes on that wash. Use text-%s-text.\n  %s",
						path, c.role, c.role, c.role, strings.TrimSpace(line))
				}
			}
		}
	}
}

// A status colour set on a node that carries WORDS, with no wash under it.
//
// This is the half axe could not have found on its own: 94 of the 123 sites
// are form validation messages, which only render after a failed submit, so a
// sweep of a loaded page never sees the most important red text in the admin.
// The three it did find were enough to name the rule: a text SIZE class on
// the same element is the tell that the node carries words, because an icon
// gets `h-4 w-4` and no size. `#10b981` as "All clear" on the dashboard
// measured 2.53:1.
//
// Bare `text-<role>` with no size class is left alone deliberately: that is an
// icon, a border, or a hover on a control, where the 3:1 bar for a non-text
// component applies and every theme clears it.
func TestStatusTextOnATextNodeUsesTheTextToken(t *testing.T) {
	size := regexp.MustCompile(`text-(xs|sm|base|lg|xl|2xl|3xl|\[1[0-9](\.5)?px\])\b`)

	type check struct {
		role string
		wash *regexp.Regexp
		bare *regexp.Regexp
	}
	var checks []check
	for _, role := range statusRoles {
		checks = append(checks, check{
			role: role,
			wash: regexp.MustCompile(`bg-` + role + `/\d+\b|bg-` + role + `-soft\b`),
			bare: regexp.MustCompile(`text-` + role + `([^-\w/]|$)`),
		})
	}

	for _, path := range classListSources(t) {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(body), "\n") {
			if !size.MatchString(line) {
				continue
			}
			for _, c := range checks {
				// A line that also names a wash is the previous test's
				// business, and it reports it with the better message.
				if c.wash.MatchString(line) {
					continue
				}
				if c.bare.MatchString(line) {
					t.Errorf("%s:%d: a text node is painted with a bare text-%s, which measures "+
						"2.53:1 to 4.51:1 on the page depending on the theme. Use text-%s-text.\n  %s",
						path, i+1, c.role, c.role, strings.TrimSpace(line))
				}
			}
		}
	}
}

// A role colour chosen on one line and applied to a text node on another.
//
// This is the shape neither sweep above can see, because the class list the
// browser ends up with never exists in any single line of source: a tone map
// returns `"text-success"` and a `<p className={"... text-[13px] " + hint}>`
// forty lines away pastes it on. Seventeen nodes survived both sweeps for this
// reason and the post-fix axe run named every one of them.
//
// There is no general rule here and this guard does not pretend to one. The
// first version of it read whole emitters and immediately reported three
// false positives, all from `accentTextClass` and `iconClass`, which paint the
// stat tile's 14px inline ICON and are correctly left bare: a non-text
// component is judged at 3:1 and every theme clears it. A whole-literal
// `"text-danger"` is a text colour in one map and an icon tint in the next,
// and the only thing separating them is the name of what it is assigned to.
//
// So this is a regression test over the five that were actually wrong, each
// named with what it renders, and the next one gets found the way these were:
// by running axe over real screens.
func TestTheStatusToneMapsThatFeedTextUseTheTextToken(t *testing.T) {
	type site struct {
		what string
		src  string
		want string
	}
	for _, s := range []site{
		{"the dashboard stat strip's hint line", adminStatCards(),
			`? "text-success-text"`},
		{"the dashboard stat strip's trend figure", adminStatCards(),
			`stat.trend.direction === "up" ? "text-success-text" : "text-danger-text"`},
		{"the quick-access tile's sub-line", adminCaptivatingDashboard(),
			"success: \"text-success-text\",\n  danger: \"text-danger-text\","},
		{"the \"All clear\" hint on a zeroed tile", adminWalkieActivityPage(),
			`      ? "text-success-text"`},
		{"the desktop's quick-access tile", desktopClientDashboardRoute(),
			"success: \"text-success-text\",\n  danger: \"text-danger-text\","},
		{"the audit log's HTTP status column", adminAuditPage(),
			`if (status >= 500) return "text-danger-text";`},
		{"the operations table's p99 and error rate", adminPerformancePageV2(),
			`r.p99 > 500 ? "text-warning-text"`},
	} {
		if !strings.Contains(s.src, s.want) {
			t.Errorf("%s does not use the text token: expected to find %q. A bare role colour "+
				"pasted onto a text node measures 2.00:1 to 3.51:1 depending on the theme.",
				s.what, s.want)
		}
	}
}

// The desktop app does not read the shared palette: it carries its own light
// and dark blocks and its own Tailwind colour map, in BOTH shapes, and the
// second copy is the one a change forgets. The standalone shape's light block
// was still painting the dark-mode status set on a white page, which is how
// #fdcb6e as words measured 1.25:1 there.
func TestTheDesktopAppDefinesTheStatusTextTokensItUses(t *testing.T) {
	for shape, pair := range map[string][2]string{
		"apps/desktop": {desktopClientGlobalsCSS(), desktopClientTailwindConfig()},
		"standalone":   {desktopIndexCSS(), desktopTailwindConfig()},
	} {
		for _, role := range statusRoles {
			if !strings.Contains(pair[1], `"`+role+`-text"`) {
				t.Errorf("%s: the Tailwind colours have no %s-text, so text-%s-text paints nothing",
					shape, role, role)
			}
			if n := strings.Count(pair[0], "--"+role+"-text:"); n < 2 {
				t.Errorf("%s: the stylesheet declares --%s-text %d time(s); it needs one in the "+
					"light block and one in the dark, because the two pull in opposite directions",
					shape, role, n)
			}
		}
		assertDesktopStatusTextReads(t, shape, pair[0])
	}
}

func assertDesktopStatusTextReads(t *testing.T, shape, src string) {
	t.Helper()

	decl := regexp.MustCompile(`--([a-z-]+):\s*(#[0-9a-fA-F]{3,6})\s*;`)
	block := regexp.MustCompile(`(?s)\{(.*?)\n\}`)

	checked := 0
	for _, b := range block.FindAllStringSubmatch(src, -1) {
		vals := map[string]string{}
		for _, d := range decl.FindAllStringSubmatch(b[1], -1) {
			vals[strings.ToLower(d[1])] = strings.ToLower(d[2])
		}
		if vals["success-text"] == "" {
			continue
		}
		checked++
		for _, role := range statusRoles {
			text := vals[role+"-text"]
			if text == "" {
				continue
			}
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
					t.Errorf("%s: %s text %s on --%s %s measures %.2f:1, under AA",
						shape, role, text, key, bg, r)
				}
				// The desktop templates paint these on a /10 and /20 wash of
				// the fill, the same as the admin. The fill is declared in
				// the stylesheet in one shape and in the Tailwind map in the
				// other, so only measure it where the token is present.
				fill := vals[role]
				if fill == "" {
					continue
				}
				for _, a := range []float64{0.10, 0.20} {
					if r := themeContrast(t, text, compositeOver(t, fill, bg, a)); r < aaNormalText {
						t.Errorf("%s: %s text %s on bg-%s/%d over --%s measures %.2f:1, under AA",
							shape, role, text, role, int(a*100), key, r)
					}
				}
			}
		}
	}
	if checked < 2 {
		t.Fatalf("%s: measured %d block(s) carrying status text, expected the light one and the dark one", shape, checked)
	}
}
