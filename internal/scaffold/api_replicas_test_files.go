package scaffold

// The read pool's gate is the part worth testing, because every way of getting
// it wrong is silent. An in-memory database given a second connection answers
// "no such table" to every query against a schema the reader cannot see, and a
// Postgres DSN that slipped through would get a SQLite dialector.

// apiReplicasTestGo emits internal/database/replicas_test.go.
func apiReplicasTestGo() string {
	return `package database

import (
	"os"
	"strings"
	"testing"
)

// sqliteFilePath decides whether a read pool may be built at all, and every
// wrong answer it could give is silent at boot and wrong at the first query.
func TestSQLiteFilePathGate(t *testing.T) {
	cases := []struct {
		name string
		dsn  string
		ok   bool
		// a fragment the returned DSN must contain, when ok
		wants string
	}{
		{name: "a file database is the whole point", dsn: "sqlite://data/app.db", ok: true, wants: "data/app.db"},
		{name: "the short spelling too", dsn: "sqlite:data/app.db", ok: true, wants: "data/app.db"},
		{name: "WAL comes from the same helper the primary used", dsn: "sqlite:data/app.db", ok: true, wants: "journal_mode(WAL)"},
		{name: "busy_timeout likewise", dsn: "sqlite:data/app.db", ok: true, wants: "busy_timeout"},

		// The dangerous ones.
		{name: "in-memory: a second connection is a second empty database", dsn: "sqlite:file::memory:?cache=shared", ok: false},
		{name: "in-memory, spelled as a mode", dsn: "sqlite:file:x?mode=memory", ok: false},
		{name: "postgres is not ours and already has a pool", dsn: "postgres://user:pw@localhost:5432/app", ok: false},
		{name: "mysql likewise", dsn: "mysql://user:pw@localhost:3306/app", ok: false},
		{name: "an empty path is not a file", dsn: "sqlite:", ok: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := sqliteFilePath(tc.dsn)
			if ok != tc.ok {
				t.Fatalf("sqliteFilePath(%q) ok = %v, want %v (got %q)", tc.dsn, ok, tc.ok, got)
			}
			if !ok {
				if got != "" {
					t.Errorf("a refused DSN still returned a path: %q", got)
				}
				return
			}
			if tc.wants != "" && !strings.Contains(got, tc.wants) {
				t.Errorf("sqliteFilePath(%q) = %q, which does not contain %q", tc.dsn, got, tc.wants)
			}
		})
	}
}

// A project that sets both would have two dbresolver registrations fighting
// over the same hook, so the read pool stands down rather than racing.
func TestReadPoolStandsDownWhenReplicasAreConfigured(t *testing.T) {
	t.Setenv("DATABASE_REPLICA_URLS", "postgres://user:pw@replica:5432/app")
	// No database handle is needed: the function must refuse before it touches
	// one. A nil handle would panic if it got as far as db.Use.
	n, err := UseSQLiteReadPool(nil, "sqlite:data/app.db")
	if err != nil {
		t.Fatalf("expected a quiet stand-down, got %v", err)
	}
	if n != 0 {
		t.Fatalf("registered %d readers while replicas are configured", n)
	}
}

// Turning it off has to be possible, and has to be the documented spelling.
func TestReadPoolCanBeTurnedOff(t *testing.T) {
	for _, v := range []string{"1", "0"} {
		t.Run("DB_SQLITE_READ_CONNS="+v, func(t *testing.T) {
			os.Unsetenv("DATABASE_REPLICA_URLS")
			t.Setenv("DB_SQLITE_READ_CONNS", v)
			n, err := UseSQLiteReadPool(nil, "sqlite:data/app.db")
			if err != nil {
				t.Fatalf("expected a quiet stand-down, got %v", err)
			}
			if n != 0 {
				t.Fatalf("registered %d readers with DB_SQLITE_READ_CONNS=%s", n, v)
			}
		})
	}
}

// And a non-SQLite database must not reach the gate's env lookups at all.
func TestReadPoolIgnoresPostgres(t *testing.T) {
	os.Unsetenv("DATABASE_REPLICA_URLS")
	t.Setenv("DB_SQLITE_READ_CONNS", "8")
	n, err := UseSQLiteReadPool(nil, "postgres://user:pw@localhost:5432/app")
	if err != nil {
		t.Fatalf("expected a quiet stand-down, got %v", err)
	}
	if n != 0 {
		t.Fatalf("registered %d readers for a Postgres DSN", n)
	}
}
`
}
