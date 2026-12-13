package scaffold

import (
	"os"
	"path/filepath"
	"testing"
)

// A project whose numbering goes through a wrapper, which is the shape
// grit#327 was filed about.
//
// models must not import services (import cycle, and the docs say so), so a
// multi-tenant product wanting a counter per organisation puts the "which
// bucket" decision in a small package beside the model. The gate that matched
// sequence.Next( literally saw nothing, and the upgrade rewrote none of that
// project's four importers while reporting success.
const wrapperModel = `package models

import (
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/ids"
	"example.com/app/internal/refs"
)

type Payment struct {
	ID        string ` + "`" + `gorm:"primarykey;size:36" json:"id"` + "`" + `
	Reference string ` + "`" + `gorm:"size:255;uniqueIndex" json:"reference"` + "`" + `
	OrgID     string ` + "`" + `gorm:"size:36;index" json:"org_id"` + "`" + `
}

func (m *Payment) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = ids.New()
	}
	if m.Reference == "" {
		n, err := refs.Next(tx, refs.Payment, m.OrgID, time.Now())
		if err != nil {
			return err
		}
		m.Reference = n
	}
	return nil
}
`

// The wrapper itself: one level, and it exists only to pick a bucket.
const wrapperPackage = `package refs

import (
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/sequence"
)

const Payment = "payment"

func Next(tx *gorm.DB, kind, orgID string, at time.Time) (string, error) {
	return sequence.Next(tx, sequence.Config{Name: kind + ":" + orgID, Width: 4}, at)
}
`

// writeFixture lays out a minimal api root: go.mod, the model, and whatever
// packages the case needs beside it.
func writeFixture(t *testing.T, files map[string]string) string {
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
	return root
}

// The case the literal gate missed. This is the whole point of the change: if
// this passes and nothing else in this file does, the bug is still fixed.
func TestAWrapperAroundSequenceIsFollowedOneLevel(t *testing.T) {
	root := writeFixture(t, map[string]string{
		"internal/models/payment.go": wrapperModel,
		"internal/refs/refs.go":      wrapperPackage,
	})

	if !ModelNumbersAColumn(root, filepath.Join(root, "internal", "models", "payment.go")) {
		t.Error("a model numbering through internal/refs reads as not numbering, " +
			"which is exactly the gate grit#327 slipped through")
	}
}

// The direct call still reads as numbering, which is what every generated
// model does and what the gate did before this change.
func TestADirectSequenceCallStillCounts(t *testing.T) {
	model := `package models

import (
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/sequence"
)

func (m *Charge) BeforeCreate(tx *gorm.DB) error {
	if m.Number == "" {
		n, err := sequence.Next(tx, sequence.Config{Name: "charge_number"}, time.Now())
		if err != nil {
			return err
		}
		m.Number = n
	}
	return nil
}
`
	root := writeFixture(t, map[string]string{"internal/models/charge.go": model})
	if !ModelNumbersAColumn(root, filepath.Join(root, "internal", "models", "charge.go")) {
		t.Error("a model calling sequence.Next directly reads as not numbering")
	}
}

// The shapes that must stay false. A gate that over-matches rewrites an
// importer that was correct, which is worse than the bug: the batch insert is
// a real throughput decision and taking it away from a table that does not
// need per-row transactions costs every import on the project.
func TestTheShapesThatDoNotNumberAreNotFollowed(t *testing.T) {
	cases := map[string]map[string]string{
		// A comment naming the call is not the call. The
		// guard-matches-its-own-prose trap, in somebody else's file.
		"a comment naming sequence.Next": {
			"internal/models/note.go": `package models

func (m *Note) BeforeCreate(tx *gorm.DB) error {
	// Numbering deliberately omitted: see sequence.Next(tx, ...) on Charge
	// for the shape, which this table does not want.
	return nil
}
`,
		},

		// A wrapper that wraps something else. One level of following must
		// not become "any package this hook calls".
		"a wrapper that does not reach sequence": {
			"internal/models/tag.go": `package models

import "example.com/app/internal/slugs"

func (m *Tag) BeforeCreate(tx *gorm.DB) error {
	m.Slug = slugs.Make(m.Name)
	return nil
}
`,
			"internal/slugs/slugs.go": `package slugs

import "strings"

func Make(s string) string { return strings.ToLower(s) }
`,
		},

		// The call is in the file but not in BeforeCreate. Only the hook
		// spends a number per inserted row; a method somebody calls by hand
		// is not the importer's problem.
		"sequence called outside the hook": {
			"internal/models/invoice.go": `package models

import "example.com/app/internal/sequence"

func (m *Invoice) BeforeCreate(tx *gorm.DB) error {
	return nil
}

func (m *Invoice) Renumber(tx *gorm.DB) error {
	n, err := sequence.Next(tx, sequence.Config{Name: "invoice"}, time.Now())
	m.Number = n
	return err
}
`,
		},

		// No hook at all.
		"no BeforeCreate": {
			"internal/models/plain.go": "package models\n\ntype Plain struct{ ID string }\n",
		},
	}

	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			var model string
			for rel := range files {
				if filepath.Dir(filepath.FromSlash(rel)) == filepath.Join("internal", "models") {
					model = rel
				}
			}
			root := writeFixture(t, files)
			if ModelNumbersAColumn(root, filepath.Join(root, filepath.FromSlash(model))) {
				t.Errorf("%s reads as numbering a column, so its importer would be "+
					"rewritten to insert row by row for no reason", name)
			}
		})
	}
}

// A model that is not there, and an empty api root. Both are "no", because the
// question is whether this spends a number and an answer it cannot establish
// is not a yes.
func TestAnUnreadableModelDoesNotCount(t *testing.T) {
	root := writeFixture(t, map[string]string{"internal/models/payment.go": wrapperModel})

	if ModelNumbersAColumn(root, filepath.Join(root, "internal", "models", "absent.go")) {
		t.Error("a model that is not on disk reads as numbering")
	}
	if ModelNumbersAColumn("", filepath.Join(root, "internal", "models", "payment.go")) {
		t.Error("an empty api root followed a wrapper it has no way to locate")
	}
}

// The wrapper under an aliased import. A project that writes
// `refpkg "…/internal/refs"` is unusual and entirely legal, and the alias is
// the name the hook calls it by.
func TestAnAliasedWrapperImportIsResolved(t *testing.T) {
	model := `package models

import (
	"gorm.io/gorm"

	refpkg "example.com/app/internal/refs"
)

func (m *Payment) BeforeCreate(tx *gorm.DB) error {
	n, err := refpkg.Next(tx, refpkg.Payment, m.OrgID, time.Now())
	m.Reference = n
	return err
}
`
	root := writeFixture(t, map[string]string{
		"internal/models/payment.go": model,
		"internal/refs/refs.go":      wrapperPackage,
	})

	if !ModelNumbersAColumn(root, filepath.Join(root, "internal", "models", "payment.go")) {
		t.Error("an aliased import of the wrapper was not resolved")
	}
}
