package scaffold

import (
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// realSequencePackage is internal/sequence/sequence.go exactly as v3.622.0
// emitted it, captured from the generator rather than typed out here.
//
// A hand-written fixture tests a shape no project has. This one is the bytes a
// real project is carrying, which is what the repair has to recognise.
func realSequencePackage(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "sequence_repair", "sequence_3622.go.txt"))
	if err != nil {
		t.Fatalf("reading the fixture: %v", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.Contains(src, "errors.Is(err, gorm.ErrRecordNotFound)") {
		t.Fatal("the fixture no longer has the check-then-insert this repair exists " +
			"to replace, so it is testing nothing")
	}
	return src
}

func TestSequenceRaceRepairFixesTheRealPackage(t *testing.T) {
	out, fixed, warnings := repairSequenceRaceSource(realSequencePackage(t))

	if len(warnings) > 0 {
		t.Fatalf("the repair did not recognise a package the generator wrote: %v", warnings)
	}
	if len(fixed) == 0 {
		t.Fatal("the repair reported no change to a package that has the bug")
	}

	insert := strings.Index(out, "clause.OnConflict{DoNothing: true}")
	lock := strings.Index(out, `clause.Locking{Strength: "UPDATE"}`)
	if insert < 0 || lock < 0 {
		t.Fatalf("the repaired source is missing the insert (%d) or the lock (%d)", insert, lock)
	}
	if insert > lock {
		t.Error("the repaired source still locks before it inserts")
	}
	// The code form, not the bare word: the replacement block's own comment
	// explains what ErrRecordNotFound used to do, and a guard that matched that
	// would be matching its own documentation.
	if strings.Contains(out, "errors.Is(err, gorm.ErrRecordNotFound)") {
		t.Error("the repaired source still branches on ErrRecordNotFound")
	}
	// The import has to go with the branch. format.Source parses without
	// type-checking, so it would have written an uncompilable file happily.
	if strings.Contains(out, `"errors"`) {
		t.Error(`the repaired source still imports "errors", which is now unused: ` +
			"that is a build failure in every project this runs on")
	}
	// grit#132's fix is downstream of the replaced span and must survive it.
	if !strings.Contains(out, "See grit#132.") {
		t.Error("the repair ate the explicit UPDATE and the comment explaining it, " +
			"so grit#132 is back: the second number of a Reset \"never\" sequence fails")
	}
	if !strings.Contains(out, SequenceConcurrencyNote) {
		t.Error("the package comment still promises a guarantee the code did not provide")
	}
	if _, err := format.Source([]byte(out)); err != nil {
		t.Errorf("the repaired source does not parse: %v", err)
	}
}

// The repaired file and a freshly generated one have to be the same.
//
// Not "equivalent": the same bytes in the part that matters. An upgraded
// project numbering money records by different code than a new one is the
// class of difference nobody finds until the numbers disagree.
func TestSequenceRaceRepairMatchesTheGenerator(t *testing.T) {
	out, _, _ := repairSequenceRaceSource(realSequencePackage(t))

	if !strings.Contains(out, SequenceCounterIncrement) {
		t.Error("the repaired source does not contain the shared block verbatim, so " +
			"the repair and the generator have drifted")
	}
}

func TestSequenceRaceRepairIsIdempotent(t *testing.T) {
	once, _, _ := repairSequenceRaceSource(realSequencePackage(t))
	twice, fixed, warnings := repairSequenceRaceSource(once)

	if twice != once {
		t.Error("a second run changed the file again")
	}
	if len(fixed) > 0 || len(warnings) > 0 {
		t.Errorf("a repaired project is not left silent: fixed=%v warnings=%v", fixed, warnings)
	}
}

// A project that applied the fix by hand, which is what the report that found
// this did, must be left alone and told nothing.
func TestSequenceRaceRepairLeavesAHandFixedProjectAlone(t *testing.T) {
	// The shape the issue suggested: the same idea, not the same text.
	hand := strings.Replace(realSequencePackage(t),
		"\t\tvar c Counter\n",
		"\t\tif err := tx.Clauses(clause.OnConflict{DoNothing: true}).\n"+
			"\t\t\tCreate(&Counter{Name: cfg.Name, Bucket: bucket}).Error; err != nil {\n"+
			"\t\t\treturn err\n"+
			"\t\t}\n\t\tvar c Counter\n", 1)

	out, fixed, warnings := repairSequenceRaceSource(hand)
	if out != hand {
		t.Error("the repair rewrote a project that had already fixed this itself")
	}
	if len(fixed) > 0 || len(warnings) > 0 {
		t.Errorf("a hand-fixed project is warned at: fixed=%v warnings=%v", fixed, warnings)
	}
}

// A file that is no longer the shape the repair knows is reported, not guessed
// at. Overwriting something else with a counter increment is worse than
// leaving the bug in place.
func TestSequenceRaceRepairRefusesAnUnfamiliarBody(t *testing.T) {
	cases := map[string]string{
		"no transaction": strings.Replace(realSequencePackage(t),
			"db.Transaction(func(tx *gorm.DB) error {", "runInTx(db, func(tx *gorm.DB) error {", 1),
		"no lock": strings.Replace(realSequencePackage(t),
			`clause.Locking{Strength: "UPDATE"}`, `clause.Locking{Strength: "SHARE"}`, 1),
		"records the number differently": strings.Replace(realSequencePackage(t),
			"\t\tnext = c.NextValue\n", "\t\tnext = c.NextValue + 0\n", 1),
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			out, fixed, warnings := repairSequenceRaceSource(src)
			if out != src {
				t.Error("the repair rewrote a body it does not recognise")
			}
			if len(warnings) != 1 {
				t.Errorf("want exactly one warning naming what was skipped, got %v", warnings)
			}
			if len(fixed) > 0 {
				t.Errorf("the repair claimed a fix it did not make: %v", fixed)
			}
		})
	}
}
