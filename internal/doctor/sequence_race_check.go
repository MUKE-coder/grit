package doctor

import (
	"os"
	"path/filepath"
	"strings"
)

// A counter whose first use cannot survive concurrent callers.
//
// internal/sequence/sequence.go used to lock the counter row and create it when
// the lock found nothing:
//
//	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
//	    Where("name = ? AND bucket = ?", cfg.Name, bucket).First(&c).Error
//	if errors.Is(err, gorm.ErrRecordNotFound) {
//	    return tx.Create(&Counter{...}).Error
//	}
//
// SELECT ... FOR UPDATE locks rows. On a counter nobody has used yet there is
// no row, so there is nothing to lock and nothing to serialize on: every
// concurrent caller reads ErrRecordNotFound, all of them race to INSERT, and
// all but one fails on the composite primary key. For a monthly counter that
// is the first invoice, payment or receipt of each month, and with a counter
// per organisation, once per organisation per month (grit#324).
//
// Why this is a doctor check as well as an upgrade repair: the sequence package
// is written ONCE, by the first sequence a project generates, and skipped by
// every call after that. It is not rewritten on upgrade either, so a project
// that has not run `grit upgrade` has no way to find out, and the symptom is a
// duplicate-key error on the busiest day of the month rather than anything a
// test would show.
//
// Read from the source, which is what keeps `grit doctor` offline.
func checkSequenceRace(p *project) []Finding {
	path := filepath.Join(p.apiRoot, "internal", "sequence", "sequence.go")
	raw, err := os.ReadFile(path)
	if err != nil {
		// No sequence package: nothing in this project numbers anything.
		return nil
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")

	// Already fixed, by the upgrade repair or by hand. Checked first, because
	// a project that fixed this itself must not be told it has the bug.
	if strings.Contains(src, "clause.OnConflict{DoNothing: true}") {
		return nil
	}
	// The code form, not the word: the fixed version's own comment explains
	// what the branch used to do, and a check that matched that would be
	// reading its own documentation back.
	if !strings.Contains(src, "errors.Is(err, gorm.ErrRecordNotFound)") {
		return nil
	}
	if !strings.Contains(src, `clause.Locking{Strength: "UPDATE"}`) {
		return nil
	}

	return []Finding{{
		Level:    "error",
		Resource: "internal/sequence/sequence.go",
		Message: "creates the counter row only when a row-level lock finds nothing, and " +
			"SELECT ... FOR UPDATE locks rows: the first caller of a new (name, bucket) " +
			"pair wins and every other concurrent caller fails on the primary key. For a " +
			"monthly counter that is the first number of every month, and per " +
			"organisation, once per organisation per month",
		Fix: "run grit upgrade, which rewrites this file to create the counter with " +
			"ON CONFLICT DO NOTHING before locking it, and writes the eight-caller test " +
			"that fails without it. This file is written once and never refreshed, so " +
			"nothing else will fix it",
	}}
}
