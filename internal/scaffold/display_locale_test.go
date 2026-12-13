package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Money is never formatted in the reader's own locale by default.
//
// `locale?: string` passed straight to Intl.NumberFormat meant undefined, and
// Intl reads undefined as "use the runtime's locale". So the same stored
// amount rendered differently depending on the machine the page was open on:
// 50000 UGX is "USh 50,000" under en-UG and "UGX 50,000" under en-US. Both
// correct, which is why nobody notices until a tenant holds a printed receipt
// next to the screen (grit#328).
//
// The default is the project's locale now. This test is on the emitted source
// rather than on a running page, because the whole module is a Go string: a
// JSX or TS mistake in there compiles and ships, and `go build` is green on a
// file that cannot even be parsed.
func TestMoneyIsNotFormattedInTheReadersLocale(t *testing.T) {
	src := sharedMoneyTypes()

	// The PARAMETER, not the words. `locale?: string` also appears in the cast
	// that reads brand.config, and a guard matching that is a guard that can
	// never go green: the guard-matches-its-own-prose lesson, one step along.
	if strings.Contains(src, "m: Money | null | undefined,\n  locale?: string,") {
		t.Error("formatMoney still takes an optional locale with no default, which Intl " +
			"reads as the reader's own device")
	}
	if !strings.Contains(src, "locale: string = DISPLAY_LOCALE") {
		t.Error("formatMoney does not default its locale to DISPLAY_LOCALE")
	}
	if !strings.Contains(src, "export const DISPLAY_LOCALE") {
		t.Fatal("money.ts does not declare DISPLAY_LOCALE")
	}

	// The fallback is load-bearing, not decoration. A project upgraded from
	// before this existed has a brand.config.ts with no locale in it, and that
	// file is held back by the upgrade when it has been edited, which is the
	// normal case for a rebranded project. Without the fallback every app that
	// renders an amount fails its typecheck.
	if !strings.Contains(src, `|| "en-US"`) {
		t.Error("DISPLAY_LOCALE has no literal fallback, so a brand.config.ts with no " +
			"locale field breaks the typecheck of every app that renders money")
	}
	if !strings.Contains(src, `import { brand } from "../brand.config"`) {
		t.Error("money.ts does not read the locale from brand.config.ts, which is the " +
			"project's own file and therefore the one place pinning it takes no drift " +
			"warning from grit doctor")
	}
}

// The project's own identity file carries the locale, with a comment saying
// what it decides. Somebody looking for where to pin it looks here.
func TestBrandConfigCarriesTheLocale(t *testing.T) {
	src := sharedBrandConfig(Options{ProjectName: "acme"})

	if !strings.Contains(src, `locale: "en-US"`) {
		t.Fatal("brand.config.ts does not declare a locale")
	}
	for _, want := range []string{"BCP 47", "grit#328"} {
		if !strings.Contains(src, want) {
			t.Errorf("the locale comment does not mention %q, so a reader has no way to "+
				"find out why it is not the device's locale", want)
		}
	}
}

// Both writers of the types barrel export DISPLAY_LOCALE.
//
// There are two: the scaffold's own barrel for a new project, and the
// appendExport line the money upgrade adds to an existing one. A test per side
// passes while the pair is broken, so this reads both sources in one test.
func TestBothBarrelWritersExportTheLocale(t *testing.T) {
	// The emitted barrel, as a new project gets it.
	barrel := sharedTypesIndex()
	if !strings.Contains(barrel, "DISPLAY_LOCALE") {
		t.Error("the scaffolded types barrel does not re-export DISPLAY_LOCALE")
	}

	// And the line the upgrade appends. Read off the function that writes it
	// rather than restated here, which is the point: a restated copy agrees
	// with itself forever.
	if !strings.Contains(moneyBarrelExportLine(), "DISPLAY_LOCALE") {
		t.Error("the upgrade's barrel line does not re-export DISPLAY_LOCALE, so an " +
			"upgraded project cannot import the locale the admin formats in")
	}

	// The two lists must name the same symbols, or an upgraded project and a
	// fresh one export different things from the same module.
	for _, symbol := range []string{"currencyExponent", "toMajor", "fromMajor", "formatMoney", "zeroMoney", "DISPLAY_LOCALE"} {
		if !strings.Contains(barrel, symbol) {
			t.Errorf("the scaffolded barrel omits %s", symbol)
		}
		if !strings.Contains(moneyBarrelExportLine(), symbol) {
			t.Errorf("the upgrade's barrel line omits %s", symbol)
		}
	}
}

// The barrel on an existing project gets the new export.
//
// appendExport is gated on formatMoney being absent, and every project that
// has ever had a money field already has that line, so appendExport correctly
// did nothing and the new symbol never arrived. Verified on a real upgrade
// before this test was written: a fresh project exported DISPLAY_LOCALE and an
// upgraded one did not, from the same module.
func TestAnExistingBarrelGetsTheLocaleExport(t *testing.T) {
	const existing = `export type { User } from "./user";
export {
  type Money,
  currencyExponent,
  toMajor,
  fromMajor,
  formatMoney,
  zeroMoney,
} from "./money";
export type { APIKey } from "./api-key";
// grit:types
`
	dir := t.TempDir()
	path := filepath.Join(dir, "index.ts")
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureLocaleExport(path); err != nil {
		t.Fatalf("first pass: %v", err)
	}

	after := readFileString(t, path)
	if !strings.Contains(after, "  zeroMoney,\n  DISPLAY_LOCALE,\n} from \"./money\";") {
		t.Fatalf("DISPLAY_LOCALE was not added inside the money block:\n%s", after)
	}
	// Everything else is untouched: the anchor for a resource's own exports
	// has to survive, because the generator injects there.
	for _, want := range []string{`export type { User } from "./user";`, "// grit:types"} {
		if !strings.Contains(after, want) {
			t.Errorf("the edit lost %q", want)
		}
	}

	// Twice is once. An upgrade is run repeatedly.
	if err := ensureLocaleExport(path); err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if n := strings.Count(readFileString(t, path), "DISPLAY_LOCALE"); n != 1 {
		t.Errorf("DISPLAY_LOCALE appears %d times after two passes, want 1", n)
	}
}

// A barrel that is not the one the generator wrote is reported, not rewritten.
// Nothing in the framework imports DISPLAY_LOCALE from here, so guessing at a
// reformatted file would be taking a risk for no benefit.
func TestAReformattedBarrelIsLeftAlone(t *testing.T) {
	const reformatted = "export { type Money, formatMoney, zeroMoney } from './money';\n"
	dir := t.TempDir()
	path := filepath.Join(dir, "index.ts")
	if err := os.WriteFile(path, []byte(reformatted), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureLocaleExport(path); err != nil {
		t.Fatalf("ensureLocaleExport: %v", err)
	}
	if got := readFileString(t, path); got != reformatted {
		t.Errorf("a reformatted barrel was rewritten:\n%s", got)
	}
}
