package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// ─── The SQLite read pool, on a project that already exists ─────────────────
//
// Its own pass with its own gate, because the API half of an upgrade is
// selective by subsystem and neither internal/database/replicas.go nor
// cmd/server/main.go is in any of those lists. Without this, the measured
// 2.43x on an authenticated list reaches newly generated projects only, which
// is every project except the ones people are actually running.
//
// Two halves that must agree, and the order between them is load bearing:
// main.go may not call UseSQLiteReadPool until replicas.go declares it. A
// project whose replicas.go carries local edits keeps them, the manifest guard
// declines the rewrite, and the boot call must then NOT be injected or the
// project stops compiling on a function that is not there.

const sqliteReadPoolBootAnchor = `	if _, err := database.UseReplicas(db); err != nil {
		log.Fatalf("Read replicas: %v", err)
	}
`

// Word for word what api_files.go writes, so a repaired project and a fresh
// one are the same file.
const sqliteReadPoolBootCall = `
	// A file-backed SQLite database gets a pool of readers while writes stay on
	// the one primary connection. Here for the same reason as the line above:
	// migrate and seed call Connect too, and neither may be routed to a reader.
	if _, err := database.UseSQLiteReadPool(db, cfg.DatabaseURL); err != nil {
		log.Fatalf("SQLite read pool: %v", err)
	}
`

func repairSQLiteReadPoolBootSource(src string) (string, []string, []string) {
	var changes []string
	var warnings []string
	out := src

	if strings.Contains(out, "database.UseSQLiteReadPool(") {
		return out, changes, warnings
	}

	switch strings.Count(out, sqliteReadPoolBootAnchor) {
	case 1:
		out = strings.Replace(out, sqliteReadPoolBootAnchor, sqliteReadPoolBootAnchor+sqliteReadPoolBootCall, 1)
		changes = append(changes, "a file-backed SQLite database serves reads from a pool of connections (DB_SQLITE_READ_CONNS)")
	default:
		warnings = append(warnings, "the database wiring in cmd/server/main.go is not the one Grit wrote: call database.UseSQLiteReadPool(db, cfg.DatabaseURL) after database.UseReplicas(db), or an authenticated list serialises every read behind the one write connection")
	}

	return out, changes, warnings
}

// repairSQLiteReadPool delivers both halves to an existing project.
func repairSQLiteReadPool(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	replicas := filepath.Join(apiRoot, "internal", "database", "replicas.go")

	// A project older than replica support has no replicas.go at all, and
	// writing one here would deliver a file whose siblings (for_request.go,
	// the dbresolver require in go.mod) that project has not got.
	if !fileExists(replicas) {
		return nil
	}

	// Framework-owned, so it is rewritten whole rather than patched: the two
	// functions arrive with the import they need and the file stays
	// byte-identical to a fresh project's. The manifest guard inside writeFile
	// declines a replicas.go somebody has edited, which is why the result is
	// read back off disk below instead of being assumed.
	if err := writeFile(replicas, apiReplicasGo()); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(apiRoot, "internal", "database", "replicas_test.go"), apiReplicasTestGo()); err != nil {
		return err
	}

	landed, err := os.ReadFile(replicas)
	if err != nil {
		return err
	}
	if !strings.Contains(string(landed), "func UseSQLiteReadPool(") {
		// Nothing is broken and nothing is faster. Said out loud because a
		// pass that changes nothing prints nothing, and "my upgrade ran" then
		// reads the same as "I already had this".
		shown := replicas
		if rel, relErr := filepath.Rel(root, replicas); relErr == nil {
			shown = filepath.ToSlash(rel)
		}
		fmt.Printf("  ⚠ %s: local edits, so the SQLite read pool was not added: copy UseSQLiteReadPool and sqliteFilePath from a freshly generated project, or an authenticated list keeps serialising every read behind the one write connection\n", shown)
		return nil
	}

	main := filepath.Join(apiRoot, "cmd", "server", "main.go")
	if !fileExists(main) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, main, repairSQLiteReadPoolBootSource)
}
