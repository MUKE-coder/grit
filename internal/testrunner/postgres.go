package testrunner

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

// DatabaseURLEnv is the variable a generated project's testkit reads to decide
// between SQLite and Postgres. It is spelled here rather than imported because
// internal/testrunner must not depend on the scaffold.
const DatabaseURLEnv = "GRIT_TEST_DATABASE_URL"

// Postgres is a throwaway database for one `grit test --postgres` run.
//
// Why a container per run rather than a shared one: a suite that leaves rows
// behind is a suite that passes on a clean machine and fails on yours, and the
// whole point of running on Postgres is to find what SQLite hides. A fresh
// server has no history to be confused by.
//
// It never touches a container it did not create. The name carries this
// process's pid so two runs on one machine cannot collide, and so a leaked
// container is traceable to the run that leaked it.
type Postgres struct {
	Name string
	Port int
	DSN  string

	out io.Writer
}

// dockerAvailable reports whether there is a daemon to talk to. `docker info`
// rather than `docker --version`: the binary exists on plenty of machines where
// the daemon is not running, and the difference is the whole question.
func dockerAvailable() bool {
	cmd := exec.Command("docker", "info")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	return cmd.Run() == nil
}

// freePort asks the kernel for a port nobody is using.
//
// Not a fixed port. A developer's machine already has Postgres containers on
// 5432 and whatever else their projects chose, and binding over one of those
// would break something that has nothing to do with the test run.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// StartPostgres brings up the throwaway server and waits for it to accept
// connections. The caller must call Stop, even on failure.
func StartPostgres(out io.Writer) (*Postgres, error) {
	if !dockerAvailable() {
		return nil, fmt.Errorf("no Docker daemon: start Docker Desktop, or set %s to a database you already have", DatabaseURLEnv)
	}

	port, err := freePort()
	if err != nil {
		return nil, fmt.Errorf("finding a free port: %w", err)
	}

	p := &Postgres{
		Name: fmt.Sprintf("grit-test-postgres-%d", os.Getpid()),
		Port: port,
		out:  out,
	}
	p.DSN = fmt.Sprintf(
		"host=127.0.0.1 port=%d user=postgres password=grit-test dbname=grit_test sslmode=disable",
		port,
	)

	fmt.Fprintf(out, "  Starting %s on port %d\n", p.Name, port)

	// --rm so a crashed run does not leave the container behind. The tmpfs
	// data directory and fsync=off are safe here and roughly halve the time:
	// nothing in a throwaway database needs to survive a power cut.
	args := []string{
		"run", "--rm", "-d",
		"--name", p.Name,
		"-e", "POSTGRES_PASSWORD=grit-test",
		"-e", "POSTGRES_DB=grit_test",
		"-p", fmt.Sprintf("127.0.0.1:%d:5432", port),
		"--tmpfs", "/var/lib/postgresql/data",
		"postgres:16-alpine",
		"-c", "fsync=off",
		"-c", "full_page_writes=off",
	}
	cmd := exec.Command("docker", args...)
	var stderr strings.Builder
	cmd.Stdout, cmd.Stderr = io.Discard, &stderr
	if err := cmd.Run(); err != nil {
		return p, fmt.Errorf("starting the test database: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	if err := p.waitReady(90 * time.Second); err != nil {
		return p, err
	}
	fmt.Fprintf(out, "  Database ready\n")
	return p, nil
}

// waitReady polls pg_isready inside the container.
//
// Inside rather than from here, because a TCP connect succeeds as soon as the
// port is forwarded, which is well before Postgres will answer a query. That
// gap is the classic flake: the first test connects and gets "the database
// system is starting up".
func (p *Postgres) waitReady(limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		cmd := exec.Command("docker", "exec", p.Name, "pg_isready", "-U", "postgres", "-d", "grit_test")
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
		if cmd.Run() == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("the test database did not become ready within %s", limit)
}

// Stop removes the container. It is safe to call on a half-started Postgres and
// safe to call twice.
//
// Errors are reported rather than returned: the tests have already run by the
// time this is called, and failing a green run because a container took an
// extra moment to go away would be its own bug. A leaked container is named
// here so it can be removed by hand.
func (p *Postgres) Stop() {
	if p == nil || p.Name == "" {
		return
	}
	cmd := exec.Command("docker", "rm", "-f", p.Name)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(p.out, "  ⚠ could not remove %s: %v\n     Remove it with: docker rm -f %s\n", p.Name, err, p.Name)
		return
	}
	p.Name = ""
}
