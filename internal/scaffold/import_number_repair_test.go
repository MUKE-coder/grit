package scaffold

import (
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// grit#322 reached a project through `grit generate resource`, so every
// importer already written has the fault and regenerating each resource is not
// a fix anybody should have to apply. The upgrade rewrites them.
//
// The fixture is a REAL importer from a real v3.620.0 run, copied byte for
// byte, not a hand-written approximation of one: the repair matches machine
// written text exactly, and a fixture that is close enough would pass while
// every actual project was skipped.
func oldPaymentImporter(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "import_repair", "payment_import_3620.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

func TestRepairRewritesEveryNumberColumn(t *testing.T) {
	src := oldPaymentImporter(t)
	// It is the file we think it is.
	for _, had := range []string{
		`cur := "USD"`,
		"major, _ := strconv.ParseFloat(v, 64)",
		"\t\t\tn, _ := strconv.Atoi(v)\n\t\t\titem.Qty = n\n",
		"\t\t\tn, _ := strconv.Atoi(v)\n\t\t\titem.Seats = uint(n)\n",
		"\t\t\tn, _ := strconv.ParseFloat(v, 64)\n\t\t\titem.Rate = n\n",
	} {
		if !strings.Contains(src, had) {
			t.Fatalf("the fixture is not a pre-fix importer, it has no:\n%s", had)
		}
	}

	api := t.TempDir()
	writeTestSettingsPackage(t, api)
	out, fixed, warn := repairImportServiceSource(src, "oldmoney/apps/api", api, false)
	if len(warn) > 0 {
		t.Fatalf("warned: %v", warn)
	}
	if len(fixed) == 0 {
		t.Fatal("the repair changed nothing")
	}

	// The money column, and the currency it falls back to.
	if strings.Contains(out, `cur := "USD"`) {
		t.Error("the hardcoded USD is still there")
	}
	for _, want := range []string{
		ImportCurrencySetup,
		ImportMoneyAssign("amount", "Amount"),
		ImportNumberAssign("qty", "Qty", ImportParseInt, "n", "a whole number"),
		ImportNumberAssign("seats", "Seats", ImportParseInt, "uint(n)", "a whole number"),
		ImportNumberAssign("rate", "Rate", ImportParseFloat, "n", "a number"),
		`"oldmoney/apps/api/internal/settings"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing:\n%s", want)
		}
	}

	// Not one parse in the repaired file throws its error away.
	if strings.Contains(out, ", _ := strconv.") {
		t.Error("a strconv call still drops its error")
	}

	// importCurrency is declared before the rows that read it.
	decl, use := strings.Index(out, "importCurrency :="), strings.Index(out, "cur := importCurrency")
	if decl < 0 || use < 0 || decl > use {
		t.Errorf("importCurrency is used before it is declared (decl=%d use=%d)", decl, use)
	}

	if _, err := format.Source([]byte(out)); err != nil {
		t.Fatalf("the repaired importer is not valid Go: %v", err)
	}
	if again, fixedAgain, _ := repairImportServiceSource(out, "oldmoney/apps/api", api, false); again != out || len(fixedAgain) > 0 {
		t.Error("a second upgrade changed the importer again")
	}
}

// What the generator writes and what the repair writes have to be the same
// text, which is the only reason both call the emitters in import_codegen.go.
// This is the half of that pair the scaffold package can see: an importer the
// repair has brought up carries no trace of the old shape.
func TestTheRepairedImporterMatchesWhatTheGeneratorWouldWrite(t *testing.T) {
	api := t.TempDir()
	writeTestSettingsPackage(t, api)
	out, _, _ := repairImportServiceSource(oldPaymentImporter(t), "oldmoney/apps/api", api, false)

	// Emitted blocks are compared whole, so a changed message or a lost
	// `continue` on either side fails here rather than in a project.
	for col, block := range map[string]string{
		"amount": ImportMoneyAssign("amount", "Amount"),
		"qty":    ImportNumberAssign("qty", "Qty", ImportParseInt, "n", "a whole number"),
	} {
		if !strings.Contains(out, block) {
			t.Errorf("%s: the repair wrote something other than the shared emitter", col)
		}
	}
}

// Without a settings package there is nothing to read, and importing one that
// is not there would leave the project unable to build.
func TestRepairOfAProjectWithNoSettingsPackageUsesTheLiteral(t *testing.T) {
	out, fixed, warn := repairImportServiceSource(oldPaymentImporter(t), "oldmoney/apps/api", t.TempDir(), false)
	if len(warn) > 0 || len(fixed) == 0 {
		t.Fatalf("fixed %v, warned %v", fixed, warn)
	}
	if strings.Contains(out, "/internal/settings") {
		t.Error("the repair imported a settings package the project does not have")
	}
	if !strings.Contains(out, ImportCurrencyFallback) {
		t.Error("the repair did not fall back to a literal currency")
	}
	if _, err := format.Source([]byte(out)); err != nil {
		t.Fatalf("not valid Go: %v", err)
	}
}

// An importer somebody has edited is left alone rather than guessed at: the
// warning names what is wrong and what to do, and nothing is half-rewritten.
func TestRepairLeavesAnEditedMoneyColumnAlone(t *testing.T) {
	src := strings.Replace(oldPaymentImporter(t),
		`			cur := "USD"`, `			cur := "UGX" // ours`, 1)
	api := t.TempDir()
	writeTestSettingsPackage(t, api)
	out, _, _ := repairImportServiceSource(src, "oldmoney/apps/api", api, false)

	if !strings.Contains(out, `cur := "UGX" // ours`) {
		t.Error("the edited money column was rewritten")
	}
	if strings.Contains(out, "importCurrency :=") {
		t.Error("importCurrency was declared for a money column that was not rewritten")
	}
	// The number columns beside it are untouched machine text and still fixed.
	if !strings.Contains(out, ImportNumberAssign("qty", "Qty", ImportParseInt, "n", "a whole number")) {
		t.Error("the number columns beside it were skipped too")
	}
	if _, err := format.Source([]byte(out)); err != nil {
		t.Fatalf("not valid Go: %v", err)
	}
}

func writeTestSettingsPackage(t *testing.T, apiRoot string) {
	t.Helper()
	dir := filepath.Join(apiRoot, "internal", "settings")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "defaults.go"), []byte(APISettingsDefaultsGo()), 0o600); err != nil {
		t.Fatal(err)
	}
}
