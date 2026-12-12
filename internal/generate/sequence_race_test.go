package generate

import (
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// grit#324: the first number of every new counter failed under concurrency.
//
// SELECT ... FOR UPDATE locks rows. On a counter nobody has used yet there is
// no row, so there was nothing to lock and nothing to serialize on: every
// concurrent caller read ErrRecordNotFound, all of them raced to INSERT, and
// all but one died on the composite primary key. For a monthly counter that is
// the first invoice, payment or receipt of each month, and with a counter per
// organisation, once per organisation per month.
//
// Measured on SQLite with eight independent handles: four of eight callers
// failed before the fix, none after.
func TestSequenceCreatesTheCounterBeforeLockingIt(t *testing.T) {
	src := sequencePackageGo()

	insert := strings.Index(src, "clause.OnConflict{DoNothing: true}")
	if insert < 0 {
		t.Fatal("the counter row is not inserted with ON CONFLICT DO NOTHING, so the " +
			"first caller of a new (name, bucket) pair still wins and every other " +
			"concurrent caller fails on the primary key (grit#324)")
	}
	lock := strings.Index(src, `clause.Locking{Strength: "UPDATE"}`)
	if lock < 0 {
		t.Fatal("the counter row is no longer locked for update, so concurrent callers " +
			"after the first no longer serialize")
	}
	if insert > lock {
		t.Error("the counter row is locked before it is created, which is the grit#324 " +
			"race: the insert has to come first or there is no row to lock")
	}

	// The branch is gone rather than unreachable, which is what the issue
	// asked for: an unreachable branch invites somebody to restore the check
	// in front of it.
	// The code form, not the bare word: the block's own comment explains what
	// the branch used to do (guard-matches-its-own-prose).
	if strings.Contains(src, "errors.Is(err, gorm.ErrRecordNotFound)") {
		t.Error("Next still branches on ErrRecordNotFound; with the row created up " +
			"front that branch cannot be reached, and leaving it in suggests the " +
			"check-then-insert is still load-bearing")
	}
	// An unused import is a build failure, and the repair's format.Source
	// parses without type-checking, so nothing downstream would catch it.
	if strings.Contains(src, `"errors"`) {
		t.Error(`the emitted package still imports "errors", which nothing uses now ` +
			"that the ErrRecordNotFound branch is gone: that does not compile")
	}
	if strings.Contains(src, "NextValue: 1") {
		t.Error("the counter is still created with NextValue 1; it has to be 0 now, " +
			"because the row is inserted before anybody increments it and the " +
			"first Next() still has to return 1")
	}
}

// The generator and the upgrade repair must emit the same block.
//
// Two writers need this text: sequencePackageGo for a project about to be
// created, and repairSequenceRace for one that already exists. A second
// transcription would drift, and the drift would be invisible: both halves
// compile, both report success, and an upgraded project would number its
// invoices by different code than a new one.
func TestSequenceTemplateUsesTheSharedBlock(t *testing.T) {
	src := sequencePackageGo()

	if !strings.Contains(src, scaffold.SequenceCounterIncrement) {
		t.Error("the emitted sequence package no longer contains " +
			"scaffold.SequenceCounterIncrement verbatim, so the upgrade repair is " +
			"now writing something the generator does not")
	}
	if !strings.Contains(src, scaffold.SequenceConcurrencyNote) {
		t.Error("the emitted package comment no longer contains " +
			"scaffold.SequenceConcurrencyNote, so an upgraded project and a new one " +
			"describe their concurrency guarantees differently")
	}
	// The note the fix replaced promised the opposite of what the code did,
	// which is why this bug was trusted. It must never come back.
	if strings.Contains(src, "SELECT FOR UPDATE on Postgres so concurrent callers serialize") {
		t.Error("the package comment claims concurrent callers serialize on the counter " +
			"row, which is false for the first caller of every new bucket (grit#324)")
	}
}

// The regression test has to reach the project, and has to be the kind of test
// that could fail. testkit.DB caps its pool at one connection, so a test
// written against it cannot be concurrent at all.
func TestSequenceConcurrencyTestUsesIndependentHandles(t *testing.T) {
	src := scaffold.SequenceConcurrencyTestGo("example.com/app/apps/api")

	for _, want := range []string{
		"package sequence_test",
		"testkit.Handles(t, callers)",
		"example.com/app/apps/api/internal/sequence",
		"example.com/app/apps/api/internal/testkit",
		"sync.WaitGroup",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the generated concurrency test does not contain %q", want)
		}
	}
	if strings.Contains(src, "testkit.DB(") {
		t.Error("the generated concurrency test uses testkit.DB, whose pool is one " +
			"connection: its goroutines would queue instead of interleaving and the " +
			"test would pass against the bug it is named after (grit#324)")
	}
	// An in-package test cannot import testkit: testkit reaches models, and a
	// model with an auto field reaches internal/sequence. Only an external
	// test package may close that loop.
	if strings.Contains(src, "\npackage sequence\n") {
		t.Error("the generated test is in package sequence, which makes importing " +
			"testkit an import cycle")
	}
}
