package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSequencePackage puts a sequence.go in a throwaway project.
func writeSequencePackage(t *testing.T, body string) *project {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "internal", "sequence")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("making the sequence directory: %v", err)
	}
	if body != "" {
		if err := os.WriteFile(filepath.Join(dir, "sequence.go"), []byte(body), 0o600); err != nil {
			t.Fatalf("writing sequence.go: %v", err)
		}
	}
	return &project{root: root, apiRoot: root}
}

// The body grit#324 was filed about.
const racySequence = `func Next(db *gorm.DB, cfg Config, t time.Time) (string, error) {
	var next uint64
	err := db.Transaction(func(tx *gorm.DB) error {
		var c Counter
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("name = ? AND bucket = ?", cfg.Name, bucket).
			First(&c).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c = Counter{Name: cfg.Name, Bucket: bucket, NextValue: 1}
			next = 1
			return tx.Create(&c).Error
		}
		c.NextValue++
		next = c.NextValue
		return nil
	})
	return "", err
}
`

// The fixed body: the row is created before it is locked.
const fixedSequence = `func Next(db *gorm.DB, cfg Config, t time.Time) (string, error) {
	var next uint64
	err := db.Transaction(func(tx *gorm.DB) error {
		// Every concurrent caller read ErrRecordNotFound and raced to INSERT.
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&Counter{Name: cfg.Name, Bucket: bucket, NextValue: 0}).Error; err != nil {
			return err
		}
		var c Counter
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("name = ? AND bucket = ?", cfg.Name, bucket).
			First(&c).Error; err != nil {
			return err
		}
		c.NextValue++
		next = c.NextValue
		return nil
	})
	return "", err
}
`

func TestTheSequenceFirstUseRaceIsFound(t *testing.T) {
	findings := checkSequenceRace(writeSequencePackage(t, racySequence))

	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1: %v", len(findings), findings)
	}
	f := findings[0]
	if f.Resource != "internal/sequence/sequence.go" {
		t.Errorf("the finding names %q, not the file carrying the bug", f.Resource)
	}
	// An error, not a warning: inserts fail. That is not a cost, it is a
	// refusal, and it lands on the first record of every month.
	if f.Level != "error" {
		t.Errorf("level is %q; concurrent callers get a duplicate key, so this is not "+
			"a warning", f.Level)
	}
	if !strings.Contains(f.Fix, "grit upgrade") {
		t.Errorf("the fix does not say what to run: %q", f.Fix)
	}
	if !strings.Contains(f.Fix, "written once") {
		t.Errorf("the fix does not say why nothing else will fix it, which is the whole "+
			"reason this check exists: %q", f.Fix)
	}
}

// The shapes that must not fire. A check that cries wolf is one people turn
// off, and the first of these is every project that has already upgraded.
func TestTheSequenceCheckIsQuietWhenItShouldBe(t *testing.T) {
	cases := map[string]string{
		"already fixed":       fixedSequence,
		"no sequence package": "",
		"some other package":  "package widgets\n\nfunc Next() int { return 0 }\n",
		"not found, but no lock": strings.Replace(racySequence,
			`tx.Clauses(clause.Locking{Strength: "UPDATE"}).`, "tx.", 1),
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if findings := checkSequenceRace(writeSequencePackage(t, body)); len(findings) != 0 {
				t.Errorf("the check fired on %s: %v", name, findings)
			}
		})
	}
}

// The fixed version's own comment mentions ErrRecordNotFound, to explain what
// the branch used to do. A check keyed on the bare word would read that back
// and report the fix as the bug.
func TestTheSequenceCheckDoesNotMatchItsOwnExplanation(t *testing.T) {
	if !strings.Contains(fixedSequence, "ErrRecordNotFound") {
		t.Skip("the fixed body no longer mentions the old branch, so there is nothing to confuse")
	}
	if findings := checkSequenceRace(writeSequencePackage(t, fixedSequence)); len(findings) != 0 {
		t.Errorf("the check matched the comment explaining the fix: %v", findings)
	}
}
