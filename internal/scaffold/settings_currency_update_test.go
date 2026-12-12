package scaffold

import (
	"go/format"
	"strings"
	"testing"
)

// The declaration v3.622.0 wrote, which is what projects are carrying.
func currencyDefaultsFixture(t *testing.T) string {
	t.Helper()
	src := APISettingsDefaultsGo()
	if !strings.Contains(src, `"app.currency"`) {
		t.Fatal("defaults.go no longer declares app.currency")
	}
	// Put it back the way v3.622.0 had it: no EnvWins, NotEmpty, and the help
	// text that never mentioned conversion.
	src = strings.Replace(src,
		"\t\t// The environment owns this one. See the note on Setting.EnvWins.\n\t\tEnvWins:  true,\n", "", 1)
	src = strings.Replace(src, "Validate: CurrencyCode(),", "Validate: NotEmpty(),", 1)
	src = strings.Replace(src,
		`"is stored as 500000 under UGX and 50000000 under USD. Changing it " +
			"converts nothing: rows already written keep the scale they were " +
			"written at, so a table can end up holding two. Treat a change as a " +
			"migration, not a preference, which is why APP_CURRENCY wins over " +
			"anything saved here.",`,
		`"is stored as 500000 under UGX and 50000000 under USD.",`, 1)

	if strings.Contains(src, "EnvWins") || strings.Contains(src, "CurrencyCode()") {
		t.Fatal("the fixture still carries the fix, so it tests nothing: the shape of " +
			"SettingsCurrencyDefine has changed and this fixture has to be rebuilt")
	}
	return src
}

// grit#325: a project that had already adopted app.currency still had the bug,
// because what was wrong with the declaration was its validator and the
// missing EnvWins rather than its absence. The v3.622.0 repair returned early
// whenever the key was present at all.
func TestCurrencyRepairUpdatesAnExistingDeclaration(t *testing.T) {
	out, fixed, warnings := repairSettingsCurrencySource(currencyDefaultsFixture(t))

	if len(warnings) > 0 {
		t.Fatalf("the repair did not recognise a declaration Grit wrote: %v", warnings)
	}
	if len(fixed) != 3 {
		t.Errorf("want all three changes reported, got %d: %v", len(fixed), fixed)
	}
	if !strings.Contains(out, "EnvWins: true,") {
		t.Error("APP_CURRENCY still loses to a stored value in an upgraded project")
	}
	if !strings.Contains(out, "Validate: CurrencyCode(),") {
		t.Error(`an upgraded project still accepts "shillings" as its currency`)
	}
	if !strings.Contains(out, "converts nothing") {
		t.Error("the help text still does not say that changing the currency converts nothing")
	}
	if strings.Contains(out, "Validate: NotEmpty(),\n\t\tOrder:    4,") {
		t.Error("the currency declaration still validates with NotEmpty")
	}
	// app.name is validated with NotEmpty and must keep it: the edit has to
	// stay inside the app.currency block.
	if !strings.Contains(out, `Key:      "app.name"`) || strings.Count(out, "NotEmpty()") < 1 {
		t.Error("the repair reached outside the app.currency declaration and changed " +
			"another setting's validator")
	}
	if _, err := format.Source([]byte(out)); err != nil {
		t.Errorf("the repaired defaults.go does not parse: %v", err)
	}
}

func TestCurrencyRepairIsIdempotent(t *testing.T) {
	once, _, _ := repairSettingsCurrencySource(currencyDefaultsFixture(t))
	twice, fixed, warnings := repairSettingsCurrencySource(once)

	if twice != once {
		t.Error("a second run changed the declaration again")
	}
	if len(fixed) > 0 || len(warnings) > 0 {
		t.Errorf("a repaired project is not left silent: fixed=%v warnings=%v", fixed, warnings)
	}

	// And the file the generator writes today needs no repair at all.
	current, fixed, warnings := repairSettingsCurrencySource(APISettingsDefaultsGo())
	if current != APISettingsDefaultsGo() || len(fixed) > 0 || len(warnings) > 0 {
		t.Errorf("a new project's defaults.go is repaired: fixed=%v warnings=%v", fixed, warnings)
	}
}

// The project that reported this had changed its declared Default to UGX,
// because that was the only way to configure anything with the override dead.
// A repair keyed on the exact text Grit wrote would have skipped it, which is
// every project that adopted the setting properly.
func TestCurrencyRepairUpdatesADeclarationWithAnEditedDefault(t *testing.T) {
	edited := strings.Replace(currencyDefaultsFixture(t),
		"\t\tDefault:  \"USD\",\n\t\tValidate: NotEmpty(),",
		"\t\tDefault:  \"UGX\",\n\t\tValidate: NotEmpty(),", 1)
	if edited == currencyDefaultsFixture(t) {
		t.Fatal("the fixture's Default is not where this test thinks it is")
	}

	out, fixed, _ := repairSettingsCurrencySource(edited)
	if !strings.Contains(out, "EnvWins: true,") || !strings.Contains(out, "Validate: CurrencyCode(),") {
		t.Error("a project that had edited its own Default was skipped (grit#325)")
	}
	if !strings.Contains(out, `Default:  "UGX",`) {
		t.Error("the repair overwrote the project's own currency")
	}
	if len(fixed) == 0 {
		t.Error("the repair reported nothing")
	}
}

// The help text is the developer's to rewrite. The other two changes are not.
func TestCurrencyRepairKeepsRewrittenHelp(t *testing.T) {
	own := strings.Replace(currencyDefaultsFixture(t),
		`"is stored as 500000 under UGX and 50000000 under USD.",`,
		`"See the finance handbook.",`, 1)

	out, fixed, _ := repairSettingsCurrencySource(own)
	if !strings.Contains(out, `"See the finance handbook.",`) {
		t.Error("the repair overwrote help text the project had written for itself")
	}
	if !strings.Contains(out, "Validate: CurrencyCode(),") {
		t.Error("the validator was not fixed in a project with its own help text")
	}
	if len(fixed) != 2 {
		t.Errorf("want the two changes it did make reported, got %d: %v", len(fixed), fixed)
	}
}

// grit#325 suggestion 2: the shape check takes UGS and USH, and those are what
// somebody types when they mean UGX. Exponent answers 2 for both.
func TestKnownCurrencyCodesCatchTheTypos(t *testing.T) {
	src := moneyGo()

	if !strings.Contains(src, "func Known(currency string) bool") {
		t.Fatal("money has no Known, so nothing can tell UGS from UGX (grit#325)")
	}

	// The list itself, not the file. Searching the whole source matched the
	// comment that explains why UGS is excluded, which is a guard reading its
	// own documentation and reporting it as the thing it warns about.
	accepted := acceptedCurrencyCodes(t, src)

	for _, code := range []string{"UGX", "USD", "EUR", "KES", "JPY", "BHD", "XOF", "GBP", "RWF", "TZS"} {
		if !accepted[code] {
			t.Errorf("%s is not in the accepted set, so a real ledger would be refused", code)
		}
	}
	// The typos the shape check lets through: three uppercase letters, and
	// Exponent answers 2 for every one of them.
	for _, typo := range []string{"UGS", "USH", "KSH", "TSH"} {
		if accepted[typo] {
			t.Errorf("%s is in the accepted set, and it is a typo for a real code: "+
				"Exponent would answer 2 for it", typo)
		}
	}
	// Withdrawn codes are kept on purpose: refusing a currency somebody's
	// ledger is already denominated in is the worse failure.
	for _, retired := range []string{"SLL", "ZWL", "CUC", "VEF"} {
		if !accepted[retired] {
			t.Errorf("%s was dropped; the list is deliberately generous, because "+
				"refusing a code a real ledger uses is worse than accepting a retired one", retired)
		}
	}
	// Every exception in the exponents table has to be an accepted code, or
	// the scale table carries entries the validator refuses.
	for _, exception := range []string{"BIF", "CLP", "DJF", "GNF", "ISK", "KMF", "KRW",
		"PYG", "UYI", "VND", "VUV", "XAF", "XPF", "IQD", "JOD", "KWD", "LYD", "OMR", "TND"} {
		if !accepted[exception] {
			t.Errorf("%s has an exponent entry but is not an accepted code", exception)
		}
	}
	if len(accepted) < 150 {
		t.Errorf("only %d codes are accepted; ISO 4217 has about 180 and this list is "+
			"meant to be generous", len(accepted))
	}
}

// acceptedCurrencyCodes reads the code list out of the emitted money package.
func acceptedCurrencyCodes(t *testing.T, src string) map[string]bool {
	t.Helper()

	const open = "strings.Fields("
	start := strings.Index(src, open)
	if start < 0 {
		t.Fatal("the accepted codes are no longer a strings.Fields list, so this test " +
			"cannot read them")
	}
	rest := src[start+len(open):]
	end := strings.Index(rest, ") {")
	if end < 0 {
		t.Fatal("the accepted code list does not end where this test expects")
	}

	out := map[string]bool{}
	for _, field := range strings.Fields(rest[:end]) {
		// The literal is assembled with backtick concatenation in the
		// template, so the delimiters arrive as fields of their own.
		if len(field) == 3 && strings.ToUpper(field) == field {
			out[field] = true
		}
	}
	if len(out) == 0 {
		t.Fatal("no codes were read out of the emitted money package")
	}
	return out
}
