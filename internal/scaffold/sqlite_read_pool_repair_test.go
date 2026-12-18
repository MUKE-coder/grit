package scaffold

import (
	"strings"
	"testing"
)

// The boot call the repair inserts has to be the boot call the template
// writes, or a repaired project and a fresh one disagree and the next person
// to read both cannot tell which is right. A test per side passes while the
// pair is broken, so this reads both sources.
func TestSQLiteReadPoolBootCallMatchesTheTemplate(t *testing.T) {
	main := apiMainGo(Options{ProjectName: "probe", Style: "default"})

	if !strings.Contains(main, sqliteReadPoolBootAnchor) {
		t.Fatalf("cmd/server/main.go no longer contains the UseReplicas block the repair anchors on; the repair now matches nothing and reports a warning on every upgrade")
	}
	want := sqliteReadPoolBootAnchor + sqliteReadPoolBootCall
	if !strings.Contains(main, want) {
		t.Errorf("the template's boot block is not the anchor followed by exactly what the repair inserts: a repaired project would differ from a fresh one\nwant:\n%s", want)
	}
	if n := strings.Count(main, "database.UseSQLiteReadPool("); n != 1 {
		t.Errorf("want exactly 1 call to UseSQLiteReadPool in main.go, got %d", n)
	}
}

// The function the boot call names has to exist in the file the repair
// delivers. This is the pair that breaks the build when it is wrong, rather
// than merely being slow.
func TestSQLiteReadPoolTemplateDeclaresWhatMainCalls(t *testing.T) {
	replicas := apiReplicasGo()
	for _, decl := range []string{"func UseSQLiteReadPool(", "func sqliteFilePath("} {
		if !strings.Contains(replicas, decl) {
			t.Errorf("internal/database/replicas.go does not declare %q", decl)
		}
	}
	// The repair reads this exact string back off disk to decide whether it may
	// inject the boot call, so a rename here silently turns the repair off.
	if !strings.Contains(replicas, `"github.com/glebarez/sqlite"`) {
		t.Error("replicas.go opens a second SQLite handle but does not import the driver")
	}
}

func TestRepairSQLiteReadPoolBootSource(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		wantCall  bool
		wantWarn  bool
		wantFixed bool
	}{
		{
			name:      "the block Grit wrote gets the call",
			src:       "func main() {\n" + sqliteReadPoolBootAnchor + "\n\tr := routes.Setup()\n}\n",
			wantCall:  true,
			wantFixed: true,
		},
		{
			name:     "a project that already has it is left alone",
			src:      "func main() {\n" + sqliteReadPoolBootAnchor + sqliteReadPoolBootCall + "}\n",
			wantCall: true,
		},
		{
			name:     "a rewritten boot block is reported, not guessed at",
			src:      "func main() {\n\tdb := mustConnect()\n\tdatabase.UseReplicas(db)\n}\n",
			wantWarn: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, fixed, warnings := repairSQLiteReadPoolBootSource(tt.src)

			if got := strings.Contains(out, "database.UseSQLiteReadPool("); got != tt.wantCall {
				t.Errorf("call present = %v, want %v", got, tt.wantCall)
			}
			if n := strings.Count(out, "database.UseSQLiteReadPool("); tt.wantCall && n != 1 {
				t.Errorf("want exactly 1 call, got %d: the repair is not idempotent", n)
			}
			if got := len(warnings) > 0; got != tt.wantWarn {
				t.Errorf("warned = %v, want %v (%v)", got, tt.wantWarn, warnings)
			}
			if got := len(fixed) > 0; got != tt.wantFixed {
				t.Errorf("reported a change = %v, want %v", got, tt.wantFixed)
			}
			if !tt.wantFixed && out != tt.src {
				t.Error("the source was changed without saying so")
			}
		})
	}
}

// writeAPIFiles is where a new project gets both files. An upgrade reaches an
// existing one through the repair, and the two have to be delivering the same
// thing.
func TestSQLiteReadPoolFilesAreInTheNewProjectMap(t *testing.T) {
	root := t.TempDir()
	opts := Options{ProjectName: "shop", Architecture: ArchTriple, Frontend: FrontendNext}
	if err := createDirectories(root, opts); err != nil {
		t.Fatalf("createDirectories: %v", err)
	}
	if err := writeAPIFiles(root, opts); err != nil {
		t.Fatalf("writeAPIFiles: %v", err)
	}
	for _, path := range []string{
		"apps/api/internal/database/replicas.go",
		"apps/api/internal/database/replicas_test.go",
	} {
		if !fileExists(root + "/" + path) {
			t.Errorf("a new project does not get %s", path)
		}
	}
}
