package scaffold

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The testkit's SQLite DSN has to be in the one form the driver reads, and has
// to stay deferred.
//
// grit#342: it asked for four pragmas in the mattn/go-sqlite3 spelling
// (_busy_timeout, _foreign_keys, _journal_mode, _synchronous) and the project
// uses glebarez/sqlite, which reads only _pragma=name(value) and drops anything
// else as an unknown query parameter without complaining. Measured on a
// generated project: the handles ran at the driver's default busy_timeout of
// 5000, on the rollback journal, with synchronous untouched and foreign keys
// off, while the function's own comment described all four as set.
//
// Nothing fails when this regresses. The DSN still parses, every handle still
// opens, and the tests still pass: they just pass against a configuration no
// Grit project runs. That is why it is a test on the string.
func TestTestkitSQLiteDSNUsesThePragmaFormTheDriverReads(t *testing.T) {
	src := apiTestKitGo()

	dsn := sqliteHandlesDSN(t, src)

	for _, pragma := range []string{
		"_pragma=busy_timeout(10000)",
		"_pragma=foreign_keys(on)",
		"_pragma=journal_mode(WAL)",
		"_pragma=synchronous(NORMAL)",
	} {
		if !strings.Contains(dsn, pragma) {
			t.Errorf("the testkit SQLite DSN does not set %s\nDSN: %s", pragma, dsn)
		}
	}

	// The mattn spellings, which parse and do nothing. Checked on the DSN
	// rather than the file, because the comment above it names them on purpose
	// so a reader knows what the old form looked like.
	for _, dead := range []string{
		"_busy_timeout=", "_foreign_keys=", "_journal_mode=", "_synchronous=",
	} {
		if strings.Contains(dsn, dead) {
			t.Errorf("the testkit SQLite DSN uses %s, which glebarez/sqlite ignores\nDSN: %s",
				dead, dsn)
		}
	}
}

// _txlock=immediate makes the broken code pass, which is worse than the bug.
//
// It takes the write lock at BEGIN, so every transaction serializes and a
// read-modify-write with no guard becomes correct by accident. Measured against
// the grit#324 shape on a generated project: under _txlock=immediate all 12 of
// 12 goroutines succeed and the counter ends correct, so testkit.Handles would
// report a clean pass on the exact bug it was written to catch. Left deferred,
// the same probe catches it (3 of 12 succeed, a mix of SQLITE_BUSY and 517),
// while the write-first shape the sequence package actually ships passes 12 of
// 12.
//
// grit#342 recommended adding it. The measurement said no.
func TestTestkitSQLiteDSNStaysDeferred(t *testing.T) {
	dsn := sqliteHandlesDSN(t, apiTestKitGo())
	if strings.Contains(dsn, "_txlock") {
		t.Fatalf("the testkit SQLite DSN sets _txlock, which serializes every "+
			"transaction and hides the read-modify-write races testkit.Handles "+
			"exists to catch\nDSN: %s", dsn)
	}
}

// sqliteHandlesDSN pulls the query string sqliteHandles builds out of the
// template.
//
// Read from the source rather than hardcoded, so the test is about the DSN the
// template ships and not about a copy of it in this file. Fails loudly when the
// shape of that assignment changes, because a matcher that quietly finds
// nothing would turn both tests above into a pass.
func sqliteHandlesDSN(tb testing.TB, src string) string {
	tb.Helper()

	const marker = `"concurrent.db")) +`
	i := strings.Index(src, marker)
	if i < 0 {
		tb.Fatalf("cannot find the sqliteHandles DSN assignment in the testkit template: "+
			"looked for %q", marker)
	}
	rest := src[i+len(marker):]
	end := strings.Index(rest, "\n\n")
	if end < 0 {
		tb.Fatal("cannot find the end of the sqliteHandles DSN assignment")
	}
	dsn := rest[:end]
	if !strings.Contains(dsn, "?") {
		tb.Fatalf("the sqliteHandles DSN has no query string at all: %s", dsn)
	}
	return dsn
}

// No emitted SQLite DSN anywhere may use the mattn parameter names.
//
// The testkit was not the only place. The same four names were in the passkey
// and recovery service tests (`?cache=shared&_foreign_keys=on`), asking for
// foreign keys and getting none, which is how grit#342 got written twice
// without anybody noticing the first one. Two guards on two files would have
// left the third.
//
// Checked for the name followed by "=", which is the mattn form. The _pragma
// form writes the value in brackets, so the two cannot be confused, and the
// prose above a DSN may still name the dead spelling to explain what it was.
func TestNoEmittedSQLiteDSNUsesMattnParameterNames(t *testing.T) {
	dead := []string{"_busy_timeout=", "_foreign_keys=", "_journal_mode=",
		"_synchronous=", "_cache_size=", "_case_sensitive_like="}

	// This file lists the names it bans, so it would report itself.
	const self = "testkit_dsn_test.go"

	var checked int
	for _, dir := range []string{".", "templates"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			ext := filepath.Ext(path)
			if ext != ".go" && ext != ".tmpl" {
				return nil
			}
			if filepath.Base(path) == self {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checked++
			for _, name := range dead {
				if strings.Contains(string(body), name) {
					t.Errorf("%s uses the mattn/go-sqlite3 parameter %q, which "+
						"glebarez/sqlite drops without complaining: write it as "+
						"_pragma=name(value)", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", dir, err)
		}
	}

	// A sweep that stopped finding files would pass while saying nothing.
	if checked < 200 {
		t.Fatalf("the sweep read only %d files, so it is not looking where it "+
			"thinks it is", checked)
	}
	t.Logf("read %d emitted and template sources", checked)
}
