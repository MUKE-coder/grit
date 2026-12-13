package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixtures are a REAL importer and a REAL model from a v3.623.0 run, copied
// byte for byte. The repair matches machine-written text exactly, so a
// hand-written approximation would pass here while every actual project was
// skipped. See the fixture-from-a-real-generator-run lesson.
func oldGapImporter(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "import_repair", "charge_import_3623.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// autoNumberedProject lays out just enough of a project for the repair to find
// the model: apps/api/internal/models/charge.go with the real BeforeCreate hook.
func autoNumberedProject(t *testing.T) string {
	t.Helper()
	apiRoot := filepath.Join(t.TempDir(), "apps", "api")
	models := filepath.Join(apiRoot, "internal", "models")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("testdata", "import_repair", "charge_model_3623.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(models, "charge.go"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return apiRoot
}

// TestTheFixtureIsTheFileWeThinkItIs fails loudly if the captured importer
// stops being an auto-numbered one with a batched flush, which is the only
// thing that makes the rest of this file a test.
func TestTheFixtureIsTheFileWeThinkItIs(t *testing.T) {
	src := oldGapImporter(t)
	if !strings.Contains(src, "CreateInBatches") {
		t.Fatal("the fixture has no batch insert, so it cannot carry the grit#326 bug")
	}
	if !strings.Contains(src, "item := models.Charge{}") {
		t.Fatal("the fixture does not name its model, so the repair cannot find the hook")
	}
	if strings.Contains(src, "errRowExists") {
		t.Fatal("the fixture is already repaired")
	}
	model, err := os.ReadFile(filepath.Join("testdata", "import_repair", "charge_model_3623.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(model), "sequence.Next(tx,") {
		t.Fatal("the fixture model does not number itself, which is half the bug")
	}
}

func TestGapRepairFixesARealAutoNumberedImporter(t *testing.T) {
	src := oldGapImporter(t)
	apiRoot := autoNumberedProject(t)

	out, fixed, warn := repairImportSequenceGap(src, apiRoot)
	if len(warn) > 0 {
		t.Fatalf("unexpected warnings: %v", warn)
	}
	if len(fixed) != 1 {
		t.Fatalf("expected one fix, got %v", fixed)
	}
	if !strings.Contains(fixed[0], "grit#326") {
		t.Errorf("the fix message should cite the issue, got %q", fixed[0])
	}

	// The batch is gone, including the comment that explained it. A file whose
	// prose contradicts its body is worse than one that is merely wrong.
	if strings.Contains(out, "CreateInBatches") {
		t.Error("the repaired importer still batches, or still says it does")
	}
	// Each row in its own transaction, and a skip returned as an error so the
	// rollback takes the sequence number back.
	for _, want := range []string{
		"db.Transaction(func(tx *gorm.DB) error {",
		"if res.RowsAffected == 0 {",
		"return errRowExistsCharge",
		"errors.Is(err, errRowExistsCharge)",
		"var errRowExistsCharge = errors.New(",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the repaired importer is missing %q", want)
		}
	}
	// The sentinel is declared at package level, not inside ImportCSV.
	decl := strings.Index(out, "var errRowExistsCharge = errors.New(")
	body := strings.Index(out, ") ImportCSV(ctx context.Context")
	if decl < 0 || body < 0 || decl > body {
		t.Error("the skip sentinel must be declared at package level, before ImportCSV")
	}
	// DoNothing is KEPT. It is what makes the INSERT succeed with no rows
	// rather than fail, which is why Postgres never marks the transaction
	// aborted and why there is no driver message to match.
	if !strings.Contains(out, "clause.OnConflict{DoNothing: true}") {
		t.Error("the repair should keep OnConflict DoNothing, not replace it with a driver error check")
	}
}

func TestGapRepairIsIdempotent(t *testing.T) {
	apiRoot := autoNumberedProject(t)
	out, _, _ := repairImportSequenceGap(oldGapImporter(t), apiRoot)

	again, fixed, warn := repairImportSequenceGap(out, apiRoot)
	if again != out {
		t.Error("a second run changed the file again")
	}
	if len(fixed) > 0 || len(warn) > 0 {
		t.Errorf("a second run reported work: fixed=%v warn=%v", fixed, warn)
	}
}

// TestGapRepairLeavesAPlainImporterAlone is the half that keeps the fast path.
// A resource that does not number itself loses nothing to DoNothing, so taking
// its batch insert away would be a cost with no benefit.
func TestGapRepairLeavesAPlainImporterAlone(t *testing.T) {
	src := oldGapImporter(t)
	// A project whose model has no sequence hook: same importer, model without
	// the hook.
	apiRoot := filepath.Join(t.TempDir(), "apps", "api")
	models := filepath.Join(apiRoot, "internal", "models")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	plain := "package models\n\ntype Charge struct{ ID string }\n"
	if err := os.WriteFile(filepath.Join(models, "charge.go"), []byte(plain), 0o600); err != nil {
		t.Fatal(err)
	}

	out, fixed, warn := repairImportSequenceGap(src, apiRoot)
	if out != src {
		t.Error("a plain importer was rewritten")
	}
	if len(fixed) > 0 || len(warn) > 0 {
		t.Errorf("a plain importer reported work: fixed=%v warn=%v", fixed, warn)
	}
	if !strings.Contains(out, "CreateInBatches") {
		t.Error("a plain importer must keep its batch insert")
	}
}

// TestGapRepairSaysSoWhenTheFlushWasEdited is the drift case. Rewriting
// somebody's edited flush silently is worse than leaving it and saying why.
func TestGapRepairSaysSoWhenTheFlushWasEdited(t *testing.T) {
	src := strings.Replace(oldGapImporter(t),
		"res := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(items, len(items))",
		"res := db.CreateInBatches(items, 100) // edited by hand", 1)
	apiRoot := autoNumberedProject(t)

	out, fixed, warn := repairImportSequenceGap(src, apiRoot)
	if out != src {
		t.Error("an edited flush was rewritten anyway")
	}
	if len(fixed) > 0 {
		t.Errorf("an edited flush reported a fix: %v", fixed)
	}
	if len(warn) != 1 {
		t.Fatalf("expected exactly one warning, got %v", warn)
	}
	if !strings.Contains(warn[0], "grit#326") {
		t.Errorf("the warning should cite the issue, got %q", warn[0])
	}
	// It has to say what to do, not only that something is wrong.
	if !strings.Contains(warn[0], "own transaction") {
		t.Errorf("the warning should say what the fix is, got %q", warn[0])
	}
}

// TestAutoNumberedReadsTheHookNotTheWord: a comment mentioning sequence.Next
// must not make a plain model look auto-numbered. This is the
// guard-matches-its-own-prose trap, which has bitten twice.
func TestAutoNumberedReadsTheHookNotTheWord(t *testing.T) {
	apiRoot := filepath.Join(t.TempDir(), "apps", "api")
	models := filepath.Join(apiRoot, "internal", "models")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	talkative := "package models\n\n" +
		"// Charge used to call sequence.Next in BeforeCreate and no longer does.\n" +
		"type Charge struct{ ID string }\n"
	if err := os.WriteFile(filepath.Join(models, "charge.go"), []byte(talkative), 0o600); err != nil {
		t.Fatal(err)
	}
	if importerIsAutoNumbered(oldGapImporter(t), apiRoot) {
		t.Error("a comment about sequence.Next was read as a call to it")
	}
}
