package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// SequenceCounterIncrement is the body of the transaction inside sequence.Next,
// from the comment that opens it down to the line that records the number.
//
// Its own constant because two writers need the identical text: the generator's
// sequencePackageGo, for a project that is about to be created, and
// repairSequenceRace, for the thousands of lines of internal/sequence already
// written. Keeping one copy is not tidiness here. The repair has to recognise
// what it is replacing AND produce what the generator produces, and a second
// transcription of a 40-line block is a drift nobody notices until an upgraded
// project and a new one number their invoices differently.
//
// internal/generate imports this package, so the generator reads the constant
// and TestSequenceTemplateUsesTheSharedBlock fails if it ever stops.
const SequenceCounterIncrement = `		// Make the row exist before locking it.
		//
		// SELECT ... FOR UPDATE locks ROWS, so on a counter nobody has used
		// yet there is nothing to lock and nothing to serialize on: every
		// concurrent caller read ErrRecordNotFound, all of them raced to
		// INSERT, and all but one died on the primary key. In a product that
		// numbers money records monthly that is the first invoice, payment or
		// receipt of every new month, and with a counter per organisation,
		// once per organisation per month. See grit#324.
		//
		// ON CONFLICT DO NOTHING rather than check-then-insert, because
		// check-then-insert is the same race one level up. A concurrent caller
		// either inserts the row or blocks on whoever is inserting it and then
		// does nothing; either way there is a row to lock by the next
		// statement. NextValue 0, so the first Next() still returns 1.
		//
		// It also makes the transaction write-first, which is what fixes this
		// on SQLite. A transaction that reads and then upgrades to a write is
		// refused immediately with "database is locked" rather than waiting
		// out busy_timeout, so the old shape failed there too: four of eight
		// concurrent callers, measured.
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&Counter{
				Name:      cfg.Name,
				Bucket:    bucket,
				NextValue: 0,
				UpdatedAt: time.Now(),
			}).Error; err != nil {
			return err
		}

		var c Counter
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("name = ? AND bucket = ?", cfg.Name, bucket).
			First(&c).Error; err != nil {
			return err
		}
		c.NextValue++
		next = c.NextValue
`

// SequenceConcurrencyNote is the package comment's paragraph on concurrency.
//
// Replaced as well as the code, because the old one asserted the opposite of
// what the code did ("concurrent callers serialize on the counter row"), and a
// comment that confidently describes a guarantee the code does not provide is
// worse than no comment. It is why this bug was trusted for as long as it was.
const SequenceConcurrencyNote = `// Concurrency note: Next() increments inside a transaction. The counter row
// is created with ON CONFLICT DO NOTHING before it is locked, because
// SELECT FOR UPDATE locks rows and the first caller of a new (name, bucket)
// pair has no row to lock: concurrent callers would all have raced to insert
// it and all but one would have failed (grit#324). After that the row-level
// lock serializes them on Postgres and MySQL, and SQLite serializes writers
// itself. For high-throughput numbering (>100 writes/sec on a single
// counter), consider a dedicated sequence service.`

// sequenceConcurrencyNoteOld is what the note said before grit#324. Matched so
// the repair can replace it, and only ever matched: never written.
const sequenceConcurrencyNoteOld = `// Concurrency note: Next() runs inside a transaction with a row-level
// SELECT FOR UPDATE on Postgres so concurrent callers serialize on the
// counter row. SQLite serializes writes globally. For high-throughput
// numbering (>100 writes/sec on a single counter), consider a dedicated
// sequence service.`

// repairSequenceRace fixes the first-use race in an existing project's
// internal/sequence/sequence.go.
//
// Why this needs a repair at all, when almost nothing else in internal/
// sequence does: the package is written ONCE, by the first `grit generate
// sequence` or the first resource with an auto field, and every call after
// that prints "already exists (skipped)". It is not in writeFrameworkOwnedFiles
// either. So nothing in the normal course of upgrading a project would ever
// replace it, and a fix to the generator's template would have reached only
// projects created after today while every project that HAS the bug kept it.
//
// Its own pass with its own gate, because a repair that has already run for
// another reason skips whatever is added to it afterwards.
func repairSequenceRace(root string, opts Options) error {
	pkg := filepath.Join(opts.APIRoot(root), "internal", "sequence", "sequence.go")
	if !fileExists(pkg) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	if err := repairSourceFile(root, m, pkg, repairSequenceRaceSource); err != nil {
		return err
	}
	return writeSequenceConcurrencyTest(root, opts)
}

// repairSequenceRaceSource rewrites the transaction body.
//
// It replaces a SPAN rather than a known block of text, between the
// transaction's own opening line and the line that records the number. Two
// vintages of the old code are in the wild (grit#132 changed the tail, and the
// head was written two different ways before that), and a repair keyed on one
// of them would silently skip the other, which is the half of the fleet this
// exists for.
func repairSequenceRaceSource(src string) (string, []string, []string) {
	// Already fixed, by this repair on an earlier run or by hand. Checked
	// first and separately: a project that applied the fix locally, which is
	// what the report that found this did, must not be told anything is wrong.
	if strings.Contains(src, "clause.OnConflict{DoNothing: true}") {
		return src, nil, nil
	}

	const open = "db.Transaction(func(tx *gorm.DB) error {\n"
	if strings.Count(src, open) != 1 {
		return src, nil, []string{"the counter is not incremented in a single transaction " +
			"any more, so the grit#324 race was left alone: the first number of every new " +
			"month fails under concurrency until the body of Next creates the counter row " +
			"with ON CONFLICT DO NOTHING before locking it"}
	}
	start := strings.Index(src, open) + len(open)

	const tail = "\t\tnext = c.NextValue\n"
	rel := strings.Index(src[start:], tail)
	if rel < 0 {
		return src, nil, []string{"Next does not record the number as `next = c.NextValue`, " +
			"so the grit#324 race was left alone: see the issue for the three statements " +
			"the transaction needs"}
	}
	end := start + rel + len(tail)

	// Confirm this is the shape being replaced before replacing it. Without
	// the lock it is something else, and overwriting something else with a
	// counter increment is worse than leaving the bug in place.
	if !strings.Contains(src[start:end], "clause.Locking{Strength: \"UPDATE\"}") {
		return src, nil, []string{"the counter is not read with SELECT ... FOR UPDATE, so " +
			"this is not the body grit#324 describes and it was left alone"}
	}

	out := src[:start] + SequenceCounterIncrement + src[end:]

	// errors was imported for the ErrRecordNotFound branch, which is gone
	// rather than unreachable. gofmt does not remove an unused import, and an
	// unused import is a build failure, so the repair has to: format.Source
	// parses, it does not type-check, and would have written this out happily.
	if !strings.Contains(out, "errors.") {
		out = strings.Replace(out, "\t\"errors\"\n", "", 1)
	}

	fixed := []string{"the counter row is created before it is locked, so the first number " +
		"of a new month survives concurrent callers (grit#324)"}
	if strings.Contains(out, sequenceConcurrencyNoteOld) {
		out = strings.Replace(out, sequenceConcurrencyNoteOld, SequenceConcurrencyNote, 1)
		fixed = append(fixed, "and the package comment no longer promises a guarantee it did not provide")
	}
	return out, fixed, nil
}

// writeSequenceConcurrencyTest puts the regression test beside the package.
//
// Written by the repair as well as by the generator, because the project that
// reported grit#324 could only find it by deleting an unrelated row lock and
// noticing the test passed anyway. A fix delivered without the test that
// distinguishes it from the bug leaves the next person in the same position.
func writeSequenceConcurrencyTest(root string, opts Options) error {
	path := filepath.Join(opts.APIRoot(root), "internal", "sequence", "sequence_test.go")
	if fileExists(path) {
		return nil
	}
	if err := writeFile(path, SequenceConcurrencyTestGo(opts.Module())); err != nil {
		return err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	fmt.Printf("  ✓ %s: the first-use race has a test that would have caught it\n",
		filepath.ToSlash(rel))
	return nil
}

// SequenceConcurrencyTestGo emits internal/sequence/sequence_test.go.
//
// package sequence_test, not package sequence: testkit reaches models, a model
// with an auto field reaches internal/sequence, and an in-package test that
// imported testkit would be an import cycle. An external test package may
// close that loop.
func SequenceConcurrencyTestGo(module string) string {
	return fmt.Sprintf(`package sequence_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"%s/internal/sequence"
	"%s/internal/testkit"
)

// The first number of a new counter has to survive concurrent callers.
//
// SELECT ... FOR UPDATE locks rows, so on a counter nobody has used yet there
// is nothing to lock: the first version of this package read ErrRecordNotFound
// in every goroutine at once, raced to INSERT, and all but one call failed on
// the primary key. For a monthly counter that is the first invoice of every
// month, and per organisation, once per organisation per month (grit#324).
//
// testkit.Handles rather than testkit.DB, and this is the point of the test:
// DB caps its pool at one connection, so goroutines sharing it queue instead
// of interleaving and this test would pass against the bug it is named after.
func TestNextSurvivesConcurrentFirstUse(t *testing.T) {
	const callers = 8

	handles := testkit.Handles(t, callers)
	if err := handles[0].AutoMigrate(&sequence.Counter{}); err != nil {
		t.Fatalf("migrating the counter table: %%v", err)
	}

	cfg := sequence.Config{
		Name:   "concurrency_probe",
		Prefix: "CNP",
		Reset:  sequence.ResetMonthly,
		Width:  6,
	}
	// One instant for every caller, so they all land in the same bucket and
	// contend for the same counter row. A test that let each goroutine read
	// its own clock would pass across a month boundary for the wrong reason.
	at := time.Now()

	numbers := make([]string, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int, h *gorm.DB) {
			defer wg.Done()
			<-start
			numbers[i], errs[i] = sequence.Next(h, cfg, at)
		}(i, handles[i])
	}
	close(start)
	wg.Wait()

	seen := map[string]int{}
	for i, err := range errs {
		if err != nil {
			t.Errorf("caller %%d failed: %%v", i, err)
			continue
		}
		if first, dup := seen[numbers[i]]; dup {
			t.Errorf("callers %%d and %%d were both given %%s", first, i, numbers[i])
			continue
		}
		seen[numbers[i]] = i
	}
	if len(seen) != callers {
		t.Fatalf("expected %%d distinct numbers from %%d callers, got %%d",
			callers, callers, len(seen))
	}
}

// Gap-free, and in order, with no caller left out.
func TestNextIsGapFreeUnderConcurrency(t *testing.T) {
	const callers = 12

	handles := testkit.Handles(t, callers)
	if err := handles[0].AutoMigrate(&sequence.Counter{}); err != nil {
		t.Fatalf("migrating the counter table: %%v", err)
	}

	cfg := sequence.Config{Name: "gapfree_probe", Prefix: "GAP", Reset: sequence.ResetNever, Width: 4}

	numbers := make([]string, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int, h *gorm.DB) {
			defer wg.Done()
			<-start
			numbers[i], errs[i] = sequence.Next(h, cfg, time.Now())
		}(i, handles[i])
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %%d failed: %%v", i, err)
		}
	}
	// Reset "never" has an empty bucket, so the number is the prefix and the
	// count: GAP-0001 up to GAP-0012, every one of them exactly once.
	want := map[string]bool{}
	for n := 1; n <= callers; n++ {
		want[fmt.Sprintf("GAP-%%04d", n)] = true
	}
	for _, got := range numbers {
		if !want[got] {
			t.Errorf("%%s is not one of GAP-0001..GAP-%%04d, or was issued twice", got, callers)
			continue
		}
		delete(want, got)
	}
	for missing := range want {
		t.Errorf("%%s was never issued, so a number was lost", missing)
	}
}
`, module, module)
}
