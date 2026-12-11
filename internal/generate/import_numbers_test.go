package generate

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// grit#322. A generated importer stored an amount a hundred times too large and
// called it a success: `cur := "USD"` was hardcoded, and the fallback currency
// is not a label, it picks the SCALE. money.FromMajor multiplies by
// 10^Exponent(currency), which is 0 for UGX and 2 for USD. Beside it,
// `major, _ := strconv.ParseFloat` dropped the error, so a cell Excel wrote as
// "500,000" was stored as zero under a completed job.
//
// Both halves are asserted on the EMITTED source, because the generator's own
// package compiles either way: the importer is a string in this file.

// importerFor generates one resource into a throwaway project and returns its
// service-side importer.
func importerFor(t *testing.T, name, fields string) string {
	t.Helper()
	const module = "shop/apps/api"
	root := setupMinimalProject(t, module)
	def, err := ParseInlineFields(name, fields)
	if err != nil {
		t.Fatalf("ParseInlineFields: %v", err)
	}
	g := newTestGenerator(root, module, def)
	if err := g.writeGoImportHandler(g.Names()); err != nil {
		t.Fatalf("import handler: %v", err)
	}
	path := filepath.Join(root, "apps", "api", "internal", "services",
		MakeNames(name).Snake+"_import.go")
	src := readTestFile(t, path)
	mustParse(t, "services/"+MakeNames(name).Snake+"_import.go", src)
	importsMatchUse(t, "services/"+MakeNames(name).Snake+"_import.go", src)
	return src
}

func TestImportedMoneyTakesTheProjectCurrency(t *testing.T) {
	src := importerFor(t, "Payment", "payer_name:string,amount:money")

	if strings.Contains(src, `cur := "USD"`) {
		t.Error(`the importer still hardcodes cur := "USD"`)
	}
	for _, want := range []string{
		// Resolved once, before the rows, from the project's own setting.
		`importCurrency := strings.ToUpper(strings.TrimSpace(settings.String(ctx, "app.currency")))`,
		`"shop/apps/api/internal/settings"`,
		// The per-row default is that, not a literal.
		"cur := importCurrency",
		// A file that DOES carry the currency still wins.
		`if c, ok := get(rec, "amount_currency"); ok && c != "" {`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the importer is missing:\n  %s", want)
		}
	}

	// The fallback stays "USD" for a project that never declared the setting,
	// so an older project's imports do not change meaning under it.
	if !strings.Contains(src, "if importCurrency == \"\" {\n\t\timportCurrency = \"USD\"\n\t}") {
		t.Error("there is no fallback for a project that has not declared app.currency")
	}
}

// Every number column, not only money: the same two lines were everywhere, and
// a letter in an int column was stored as 0 under a completed job too.
func TestEveryNumberColumnFailsItsRowRatherThanStoringZero(t *testing.T) {
	src := importerFor(t, "Reading",
		"label:string,amount:money,qty:int,seats:uint,rate:float,share:percent,stars:rating")

	// The whole class of fault, in one assertion: no parse in a generated
	// importer may throw its error away.
	if m := regexp.MustCompile(`, _ :?= strconv\.\w+\(`).FindAllString(src, -1); len(m) > 0 {
		t.Errorf("a strconv call still drops its error: %v", m)
	}

	for _, col := range []string{"amount", "qty", "seats", "rate", "share", "stars"} {
		block := columnBlock(t, src, col)
		if !strings.Contains(block, "n, err :=") && !strings.Contains(block, "major, err :=") {
			t.Errorf("%s: the parse error is not bound:\n%s", col, block)
		}
		if !strings.Contains(block, "failed++") || !strings.Contains(block, "continue") {
			t.Errorf("%s: a bad cell does not fail the row:\n%s", col, block)
		}
		if !strings.Contains(block, `"row": rowNum`) {
			t.Errorf("%s: the row error does not say which row:\n%s", col, block)
		}
		if !strings.Contains(block, col+":") {
			t.Errorf("%s: the row error does not name the column:\n%s", col, block)
		}
		// An empty cell is "not provided", not a failure: a sparse export is
		// the normal case and must still import.
		if !strings.Contains(block, `ok && v != ""`) {
			t.Errorf("%s: an empty cell would fail its row:\n%s", col, block)
		}
	}
}

// columnBlock returns the emitted read of one CSV column: from its get() to the
// blank-line-free end of that if statement.
func columnBlock(t *testing.T, src, col string) string {
	t.Helper()
	start := strings.Index(src, `if v, ok := get(rec, "`+col+`")`)
	if start < 0 {
		t.Fatalf("the importer never reads the %s column", col)
	}
	rest := src[start:]
	if end := strings.Index(rest, "\n\t\tif v, ok := get(rec,"); end > 0 {
		return rest[:end]
	}
	return rest
}

// A project generated before internal/settings existed has nothing to read the
// currency from, and an import of a package that is not there is a file that
// does not compile. It keeps the literal instead, which is what that project's
// other importers already do.
func TestAnOlderProjectWithNoSettingsPackageStillCompiles(t *testing.T) {
	const module = "shop/apps/api"
	root := setupMinimalProject(t, module)
	if err := os.Remove(filepath.Join(root, "apps", "api", "internal", "settings", "defaults.go")); err != nil {
		t.Fatal(err)
	}
	def, err := ParseInlineFields("Payment", "amount:money")
	if err != nil {
		t.Fatal(err)
	}
	g := newTestGenerator(root, module, def)
	if err := g.writeGoImportHandler(g.Names()); err != nil {
		t.Fatalf("import handler: %v", err)
	}
	src := readTestFile(t, filepath.Join(root, "apps", "api", "internal", "services", "payment_import.go"))
	mustParse(t, "services/payment_import.go", src)
	importsMatchUse(t, "services/payment_import.go", src)

	if strings.Contains(src, "/internal/settings") {
		t.Error("the importer imports a settings package this project does not have")
	}
	if !strings.Contains(src, `importCurrency := "USD"`) {
		t.Error("the importer does not fall back to a literal currency")
	}
	// The row code is the same either way: only where the currency comes from
	// differs, so there is one money block to get right.
	if !strings.Contains(src, "cur := importCurrency") {
		t.Error("the money block differs from the one a current project gets")
	}
}
