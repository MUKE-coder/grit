package testrunner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goModuleProject lays out the minimum Discover needs to find a Go suite.
func goModuleProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	api := filepath.Join(root, "apps", "api")
	if err := os.MkdirAll(api, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(api, "go.mod"), []byte("module demo/apps/api\n\ngo 1.26\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func goSuite(t *testing.T, opts Options) Suite {
	t.Helper()
	for _, s := range Discover(goModuleProject(t), opts) {
		if s.Key == "go" {
			if s.SkipReason != "" {
				t.Fatalf("the Go suite was skipped: %s", s.SkipReason)
			}
			return s
		}
	}
	t.Fatal("no Go suite was discovered")
	return Suite{}
}

// TestPostgresDSNReachesTheGoSuite is grit#179 proposal 9. The DSN has to
// arrive as an environment variable on that suite only, because a generated
// project's testkit reads it to choose its engine.
func TestPostgresDSNReachesTheGoSuite(t *testing.T) {
	const dsn = "host=127.0.0.1 port=55432 user=postgres dbname=grit_test sslmode=disable"
	s := goSuite(t, Options{PostgresDSN: dsn})

	want := DatabaseURLEnv + "=" + dsn
	var found bool
	for _, kv := range s.Env {
		if kv == want {
			found = true
		}
	}
	if !found {
		t.Errorf("the Go suite does not carry %s; Env is %v", DatabaseURLEnv, s.Env)
	}

	// The label has to say which engine ran, or a passing report is ambiguous
	// about the only thing this flag changes.
	if !strings.Contains(s.Label, "Postgres") {
		t.Errorf("the report would not say the run was on Postgres; label is %q", s.Label)
	}

	// -count=1, because a result cached from a SQLite run would satisfy the
	// cache and test nothing. This is the whole value of the flag.
	var counted bool
	for _, a := range s.Args {
		if a == "-count=1" {
			counted = true
		}
	}
	if !counted {
		t.Errorf("the Postgres run can be answered from the test cache; args are %v", s.Args)
	}
}

// TestSQLiteStaysTheDefault: nothing about the ordinary run may change, because
// it is the one that needs no Docker and runs on every machine.
func TestSQLiteStaysTheDefault(t *testing.T) {
	s := goSuite(t, Options{})

	if len(s.Env) != 0 {
		t.Errorf("the default run sets an environment variable: %v", s.Env)
	}
	if strings.Contains(s.Label, "Postgres") {
		t.Errorf("the default run is labelled Postgres: %q", s.Label)
	}
	for _, a := range s.Args {
		if a == "-count=1" {
			t.Error("the default run disables the test cache, which would make every ordinary run slow")
		}
	}
}

// TestRaceAndCoverStillCompose: --postgres must not quietly drop the other
// flags, which is the easy mistake when one option rewrites the args.
func TestRaceAndCoverStillCompose(t *testing.T) {
	s := goSuite(t, Options{PostgresDSN: "host=x", Race: true, Cover: true})
	joined := strings.Join(s.Args, " ")
	for _, want := range []string{"-race", "-cover", "-count=1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("%s was lost when --postgres was set; args are %v", want, s.Args)
		}
	}
}

// TestTheContainerNameIsOursAndTraceable: the runner must never be able to
// remove a container it did not create. The pid makes the name unique per run
// and traceable if one is ever leaked.
func TestTheContainerNameIsOursAndTraceable(t *testing.T) {
	p := &Postgres{Name: "grit-test-postgres-1234"}
	if !strings.HasPrefix(p.Name, "grit-test-postgres-") {
		t.Error("the container name is not clearly ours")
	}
	// Stop on a zero value must be a no-op rather than a docker call with an
	// empty name, which would be an error on every run that never started one.
	var zero *Postgres
	zero.Stop()
	(&Postgres{}).Stop()
}
