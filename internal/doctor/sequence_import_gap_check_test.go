package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixtures are real bytes. testdata/sequence_import_gap/memo_import.go.txt
// is a batched importer as `grit generate resource` wrote it, and
// charge_model.go.txt is a numbering model from the same project. A
// hand-written importer tests a shape no project has, and the thing this check
// matches on is the exact text the generator emits.
func loadFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "sequence_import_gap", name))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}
	return string(raw)
}

// writeProject lays out an api root and returns a project pointing at it.
func writeProject(t *testing.T, files map[string]string) *project {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module example.com/app\n\ngo 1.26.12\n"
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	return &project{root: root, apiRoot: root}
}

// renamed rewrites the fixture importer to write a different model, so one real
// batched importer can be paired with any model the case needs.
func renamed(src, from, to string) string {
	return strings.ReplaceAll(src, "models."+from+"{}", "models."+to+"{}")
}

// A batched importer over a numbering model is found. This is grit#326 as it
// survives in a project the upgrade never rewrote.
func TestABatchedImporterOverANumberingModelIsFound(t *testing.T) {
	importer := renamed(loadFixture(t, "memo_import.go.txt"), "Memo", "Charge")

	// Assert the precondition rather than trusting the fixture: a probe whose
	// setup does not create the condition passes vacuously, and this one has
	// two halves that both have to be there.
	if !strings.Contains(importer, "CreateInBatches(") || !strings.Contains(importer, "OnConflict") {
		t.Fatal("the fixture importer does not batch under OnConflict, so this test " +
			"cannot see the bug it is for")
	}
	if strings.Contains(importer, "errRowExists") {
		t.Fatal("the fixture importer already carries the sentinel, so it is the fixed shape")
	}

	p := writeProject(t, map[string]string{
		"internal/services/charge_import.go": importer,
		"internal/models/charge.go":          loadFixture(t, "charge_model.go.txt"),
	})

	findings := checkSequenceImportGap(p)
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1: %v", len(findings), findings)
	}
	f := findings[0]
	if f.Resource != "Charge" {
		t.Errorf("the finding names %q, not the model whose hook spends the number", f.Resource)
	}
	if !strings.Contains(f.Message, "charge_import.go") {
		t.Errorf("the message does not name the file to look at: %q", f.Message)
	}
	if !strings.Contains(f.Fix, "grit upgrade") {
		t.Errorf("the fix does not name the command that repairs it: %q", f.Fix)
	}
}

// The same importer over a model that numbers through a wrapper. This is
// grit#327: the project that upgraded, had nothing rewritten, and could not
// tell that from being already correct.
func TestAWrapperNumberedModelIsFound(t *testing.T) {
	p := writeProject(t, map[string]string{
		"internal/services/payment_import.go": renamed(loadFixture(t, "memo_import.go.txt"), "Memo", "Payment"),
		"internal/models/payment.go": `package models

import (
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/refs"
)

func (m *Payment) BeforeCreate(tx *gorm.DB) error {
	if m.Reference == "" {
		n, err := refs.Next(tx, refs.Payment, m.OrgID, time.Now())
		if err != nil {
			return err
		}
		m.Reference = n
	}
	return nil
}
`,
		"internal/refs/refs.go": `package refs

import (
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/sequence"
)

const Payment = "payment"

func Next(tx *gorm.DB, kind, orgID string, at time.Time) (string, error) {
	return sequence.Next(tx, sequence.Config{Name: kind + ":" + orgID}, at)
}
`,
	})

	findings := checkSequenceImportGap(p)
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1: %v", len(findings), findings)
	}
	if findings[0].Resource != "Payment" {
		t.Errorf("the finding names %q, not Payment", findings[0].Resource)
	}
}

// The shapes that must stay silent. A warning on a correct importer is a
// warning people switch the check off for, and two of these are what the
// generator writes on purpose.
func TestTheCorrectImportersAreNotFlagged(t *testing.T) {
	batched := loadFixture(t, "memo_import.go.txt")

	cases := map[string]map[string]string{
		// A model that does not number. Batching is the right choice here
		// and costs the project nothing.
		"a batched importer over a plain model": {
			"internal/services/memo_import.go": batched,
			"internal/models/memo.go": `package models

import "gorm.io/gorm"

func (m *Memo) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = "x"
	}
	return nil
}
`,
		},

		// The fixed shape: a numbering model whose importer already carries
		// the sentinel. This is what v3.624.0 emits.
		"an importer already carrying the sentinel": {
			"internal/services/charge_import.go": strings.Replace(
				renamed(batched, "Memo", "Charge"),
				"item := models.Charge{}",
				"item := models.Charge{}\n\t\t// errRowExists marks a skipped row",
				1,
			),
			"internal/models/charge.go": `package models

import (
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/sequence"
)

func (m *Charge) BeforeCreate(tx *gorm.DB) error {
	n, err := sequence.Next(tx, sequence.Config{Name: "charge_number"}, time.Now())
	m.Number = n
	return err
}
`,
		},

		// No importer at all, which is most resources.
		"a project with no importers": {
			"internal/models/charge.go": "package models\n\ntype Charge struct{ ID string }\n",
		},
	}

	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			p := writeProject(t, files)
			if findings := checkSequenceImportGap(p); len(findings) != 0 {
				t.Errorf("%s produced %d finding(s): %v", name, len(findings), findings)
			}
		})
	}
}

// No api root is not a finding. Doctor runs in places that are not a project,
// and a check that invents a warning there is noise in every one of them.
func TestNoAPIRootIsNotAFinding(t *testing.T) {
	if findings := checkSequenceImportGap(&project{}); len(findings) != 0 {
		t.Errorf("an empty project produced %d finding(s): %v", len(findings), findings)
	}
}
