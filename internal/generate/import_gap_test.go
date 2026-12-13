package generate

import (
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// TestAutoNumberedImporterInsertsPerRow: a model that numbers a column in
// BeforeCreate must not batch-insert under OnConflict DoNothing, because the
// hook spends a sequence number before the insert is attempted and a skipped
// row never gives it back (grit#326).
func TestAutoNumberedImporterInsertsPerRow(t *testing.T) {
	src := importerFor(t, "Charge", "code:string:unique,reference:string:auto:CHG")

	if strings.Contains(src, "CreateInBatches") {
		t.Error("an auto-numbered resource got the batch insert, so every skipped row leaves a hole in the series")
	}
	for _, want := range []string{
		"db.Transaction(func(tx *gorm.DB) error {",
		"clause.OnConflict{DoNothing: true}",
		"if res.RowsAffected == 0 {",
		"return errRowExistsCharge",
		"errors.Is(err, errRowExistsCharge)",
		"var errRowExistsCharge = errors.New(",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the emitted importer is missing %q", want)
		}
	}
	// Both imports the new flush needs, actually in the import block.
	head := src[:strings.Index(src, ") StartImport(")]
	for _, imp := range []string{"\t\"errors\"\n", "\"gorm.io/gorm\""} {
		if !strings.Contains(head, imp) {
			t.Errorf("the import block is missing %q", imp)
		}
	}
}

// TestPlainImporterKeepsItsBatch is the other half. A resource that does not
// number itself loses nothing to a skipped row, so it keeps the batch insert
// that makes a large SQLite import bearable.
func TestPlainImporterKeepsItsBatch(t *testing.T) {
	src := importerFor(t, "Charge", "code:string:unique,body:text")

	if !strings.Contains(src, "CreateInBatches") {
		t.Error("a resource with no auto field lost its batch insert for no reason")
	}
	if strings.Contains(src, "errRowExists") {
		t.Error("a resource with no auto field got the per-row flush")
	}
	// And no unused import: errors arrives only when something needs it.
	head := src[:strings.Index(src, ") StartImport(")]
	if strings.Contains(head, "\t\"errors\"\n") {
		t.Error("errors is imported into a plain importer that does not use it")
	}
}

// TestTheGeneratorAndTheRepairWriteTheSameFlush is the two-things-that-must-agree
// test. The generator emits one of these constants and grit upgrade rewrites an
// old importer to the same text; if they drift, a new project and an upgraded
// one behave differently and nothing says so.
func TestTheGeneratorAndTheRepairWriteTheSameFlush(t *testing.T) {
	src := importerFor(t, "Charge", "code:string:unique,reference:string:auto:CHG")

	want := strings.ReplaceAll(scaffold.ImportFlushPerRow, "{{Pascal}}", "Charge")
	if !strings.Contains(src, want) {
		t.Error("the emitted importer does not contain scaffold.ImportFlushPerRow verbatim, so the generator and the upgrade repair have drifted")
	}
	sentinel := strings.ReplaceAll(scaffold.ImportSkipSentinel, "{{Pascal}}", "Charge")
	if !strings.Contains(src, sentinel) {
		t.Error("the emitted importer does not contain scaffold.ImportSkipSentinel verbatim")
	}

	plain := importerFor(t, "Charge", "code:string:unique,body:text")
	batched := strings.ReplaceAll(scaffold.ImportFlushBatched, "{{Pascal}}", "Charge")
	if !strings.Contains(plain, batched) {
		t.Error("the emitted plain importer does not contain scaffold.ImportFlushBatched verbatim, so the repair's exact match would skip every real project")
	}
}

// TestNoPlaceholderSurvivesIntoTheOutput: strings.NewReplacer makes one pass,
// so a {{Pascal}} inside text the replacer inserts is never substituted. That
// shipped a file that would not compile until it was caught here.
func TestNoPlaceholderSurvivesIntoTheOutput(t *testing.T) {
	for _, fields := range []string{
		"code:string:unique,reference:string:auto:CHG",
		"code:string:unique,body:text",
	} {
		src := importerFor(t, "Charge", fields)
		if strings.Contains(src, "{{") {
			t.Errorf("an unsubstituted placeholder reached the output for %q", fields)
		}
	}
}
