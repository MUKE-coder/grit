package scaffold

import (
	"path/filepath"
	"regexp"
	"strings"
)

// The two flush bodies a generated CSV importer can have, and the sentinel the
// second one needs. They live here rather than in internal/generate because
// the upgrade repair below has to write the same text the generator does, and
// generate imports scaffold (not the other way round). Same arrangement as
// SequenceCounterIncrement.
//
// A resource that does not number itself keeps the batch insert:
// CreateInBatches under OnConflict DoNothing amortises the per-row fsync that
// makes a large SQLite import crawl, and a skipped row costs it nothing.
//
// A resource whose model calls sequence.Next in BeforeCreate cannot use that
// batch. The hook runs BEFORE the insert is attempted, so a row DoNothing then
// skips has already taken a number off the counter and never written it
// anywhere. Re-importing a spreadsheet, which is the thing DoNothing exists to
// make safe, puts a hole in the series for every duplicate row, silently.
// Gap-free numbering per business is a legal requirement in a good many
// places, Uganda's EFRIS among them (grit#326).
const (
	ImportFlushBatched = `	// flush inserts the accumulated batch. CreateInBatches (with OnConflict
	// DoNothing) amortises the per-row fsync that makes large SQLite imports
	// crawl. If the whole batch errors (a bad row can poison it), we fall back
	// to per-row inserts so created/skipped/failed stay accurate and only the
	// offending row is dropped.
	flush := func() {
		if len(batch) == 0 {
			return
		}
		items := make([]models.{{Pascal}}, len(batch))
		for i := range batch {
			items[i] = batch[i].item
		}
		res := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(items, len(items))
		if res.Error == nil {
			created += int(res.RowsAffected)
			skipped += len(items) - int(res.RowsAffected)
		} else {
			for i := range batch {
				one := batch[i].item
				r := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&one)
				switch {
				case r.Error != nil:
					failed++
					if len(rowErrors) < 50 {
						rowErrors = append(rowErrors, map[string]interface{}{"row": batch[i].rowNum, "message": r.Error.Error()})
					}
				case r.RowsAffected == 0:
					skipped++
				default:
					created++
				}
			}
		}
		batch = batch[:0]
	}`

	ImportFlushPerRow = `	// flush inserts the accumulated batch, one row per transaction.
	//
	// This model numbers a column for itself in BeforeCreate, which runs
	// before the insert is attempted. So a batch insert under OnConflict
	// DoNothing would spend a sequence number on every row it then skips, and
	// the number would never be written anywhere: re-importing a file would
	// put a hole in the series for each duplicate row, silently.
	//
	// errRowExists{{Pascal}} is returned from inside the transaction on
	// purpose. Nothing has gone wrong; the rollback is what takes the spent
	// number back. See grit#326.
	flush := func() {
		if len(batch) == 0 {
			return
		}
		for i := range batch {
			one := batch[i].item
			err := db.Transaction(func(tx *gorm.DB) error {
				res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&one)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected == 0 {
					return errRowExists{{Pascal}}
				}
				return nil
			})
			switch {
			case err == nil:
				created++
			case errors.Is(err, errRowExists{{Pascal}}):
				skipped++
			default:
				failed++
				if len(rowErrors) < 50 {
					rowErrors = append(rowErrors, map[string]interface{}{"row": batch[i].rowNum, "message": err.Error()})
				}
			}
		}
		batch = batch[:0]
	}`

	ImportSkipSentinel = `
// errRowExists{{Pascal}} marks a row that OnConflict DoNothing skipped because
// the table already had it. The importer returns it from inside the row's
// transaction so the rollback takes back the sequence number BeforeCreate
// spent on a row that was never written (grit#326).
var errRowExists{{Pascal}} = errors.New("row already present")
`
)

// importModelRe reads the resource's model name out of an importer's own
// source, so the repair can go and look at the model rather than being told.
var importModelRe = regexp.MustCompile(`item := models\.(\w+)\{\}`)

// importerIsAutoNumbered reports whether the model this importer writes numbers
// a column for itself in BeforeCreate.
//
// Read from the model on disk rather than from a flag, because that is the
// thing that decides it: the hook is what spends the number. A project whose
// model has been hand-edited to drop the hook correctly gets the batch path.
//
// ModelNumbersAColumn follows one level into a project-local wrapper, because
// a counter per organisation is written as a wrapper and the first version of
// this gate matched sequence.Next( literally and missed every one of them
// (grit#327).
func importerIsAutoNumbered(src, apiRoot string) bool {
	if apiRoot == "" {
		return false
	}
	m := importModelRe.FindStringSubmatch(src)
	if m == nil {
		return false
	}
	path := filepath.Join(apiRoot, "internal", "models", toSnake(m[1])+".go")
	return ModelNumbersAColumn(apiRoot, path)
}

// repairImportSequenceGap swaps the batched flush for the per-row one on an
// importer whose model numbers a column in BeforeCreate. Returns the new
// source, what it fixed, and what it could not.
//
// It matches ImportFlushBatched WHOLE, comment included, rather than finding
// the flush and replacing a span inside it. Two reasons. The comment explains
// a batch insert, so leaving it above the per-row code would put a file in the
// project whose prose contradicts its own body. And an exact match is the only
// honest test of "this is still what grit generate wrote": anything else is
// somebody's edit, and rewriting that silently is worse than saying so.
func repairImportSequenceGap(src, apiRoot string) (string, []string, []string) {
	if !importerIsAutoNumbered(src, apiRoot) {
		return src, nil, nil
	}
	if strings.Contains(src, "errRowExists") {
		return src, nil, nil // already repaired
	}

	model := importModelRe.FindStringSubmatch(src)
	if model == nil {
		return src, nil, nil
	}
	pascal := model[1]

	batched := strings.ReplaceAll(ImportFlushBatched, "{{Pascal}}", pascal)
	if strings.Count(src, batched) != 1 {
		return src, nil, []string{"this importer numbers a column in BeforeCreate, so every row it skips spends a sequence number and leaves a hole in the series (grit#326), but its flush is not the one grit generate wrote and was left alone: insert each row in its own transaction, and return an error for a row the table already had so the rollback gives the number back"}
	}

	// The sentinel is a package-level declaration. StartImport's comment is
	// the anchor the generator writes immediately after the import block.
	const anchor = "\n// StartImport records a CSV import of "
	if strings.Count(src, anchor) != 1 {
		return src, nil, []string{"this importer numbers a column in BeforeCreate (grit#326) but has no StartImport comment to declare the skip sentinel against, so it was left alone"}
	}

	out := strings.Replace(src, batched, strings.ReplaceAll(ImportFlushPerRow, "{{Pascal}}", pascal), 1)
	out = strings.Replace(out, anchor, strings.ReplaceAll(ImportSkipSentinel, "{{Pascal}}", pascal)+anchor, 1)

	return out, []string{"a row this import skips no longer spends a sequence number, so an auto-numbered series stops acquiring holes on a re-import (grit#326)"}, nil
}
