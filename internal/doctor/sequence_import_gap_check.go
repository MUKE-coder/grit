package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// A CSV importer that spends a reference on a row the database declines.
//
// The importer inserts in batches under ON CONFLICT DO NOTHING, which is how a
// re-import safely skips rows the table already has. But BeforeCreate runs
// before the insert reaches the database, so a model that numbers a column has
// already taken its number by the time the row is declined, and the number is
// gone. On a two-row file imported twice: the second import creates nothing,
// reports skipped 2, and moves the counter from 2 to 4. CHG-202612-0003 and
// -0004 belong to rows that do not exist, which on an invoice series is the
// gap an auditor asks about (grit#326).
//
// v3.624.0 fixed the generator and gave `grit upgrade` a repair. This check is
// for the importers neither reaches, and there are two kinds.
//
// A hand-written importer: the generator never wrote it, so no repair looks at
// it, and it is just as able to insert in batches under a numbering hook.
//
// And an importer whose repair did not fire. The gate reads the model to see
// whether it spends a number, and until grit#327 it matched `sequence.Next(`
// literally, so a project reaching its counters through a per-organisation
// wrapper upgraded, had nothing rewritten, and could not tell that from being
// already correct, because a pass that rewrites nothing prints nothing. The
// gate follows one level now. This check is the belt: doctor is where a
// project goes to ask what is wrong with it today, it needs no upgrade to be
// useful, and it says which file rather than leaving somebody to re-read a
// 746-file diff.
//
// Offline, like the rest: the batch insert and the numbering hook are both
// visible in the source, and asking the database would mean this check needs a
// connection and the other thirty-seven do not.

// importedModelRe reads the model an importer writes out of its own source.
var importedModelRe = regexp.MustCompile(`item := models\.(\w+)\{\}`)

func checkSequenceImportGap(p *project) []Finding {
	if p.apiRoot == "" {
		return nil
	}
	dir := filepath.Join(p.apiRoot, "internal", "services")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var out []Finding
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, "_import.go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		src := string(raw)

		// The shape that spends numbers: a batch insert that tolerates a
		// conflict. One without the other is not this bug. An importer that
		// already carries the sentinel has the fix.
		if !strings.Contains(src, "CreateInBatches(") || !strings.Contains(src, "OnConflict") {
			continue
		}
		if strings.Contains(src, "errRowExists") {
			continue
		}

		m := importedModelRe.FindStringSubmatch(src)
		if m == nil {
			continue
		}
		model := m[1]
		modelPath := filepath.Join(p.apiRoot, "internal", "models", snakeOf(model)+".go")
		if !scaffold.ModelNumbersAColumn(p.apiRoot, modelPath) {
			continue
		}

		out = append(out, Finding{
			Level:    "warning",
			Resource: model,
			Message: fmt.Sprintf("services/%s inserts with CreateInBatches under OnConflict DoNothing "+
				"while %s.BeforeCreate issues a number, so every row the database declines still "+
				"spends one and the series ends up with holes that belong to rows that do not exist "+
				"(grit#326)", name, model),
			Fix: "run grit upgrade, which swaps the batched flush for a per-row one whose rollback " +
				"gives the number back; if this importer is hand-written or edited, apply the same " +
				"shape by hand and return a sentinel error on RowsAffected == 0",
		})
	}
	return out
}

// snakeOf is the file-name spelling of a model name: Payment to payment,
// CartItem to cart_item.
func snakeOf(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r + 32)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
