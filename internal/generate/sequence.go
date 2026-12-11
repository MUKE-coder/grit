package generate

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SequenceOptions describes a single sequence generation request.
//
// Name is the resource being numbered (e.g. "Invoice"). Prefix is the
// alphabetic prefix in the output (e.g. "INV"); when empty it defaults to
// the first three uppercase letters of Name. Reset is "monthly" / "yearly"
// / "never" — anything else is treated as "monthly". Width is the
// zero-padded width of the numeric portion (default 4 → INV-202605-0001).
type SequenceOptions struct {
	Name   string
	Prefix string
	Reset  string
	Width  int

	// Counter is the row in sequence.Counter this sequence draws from. Empty
	// means the resource's own name, which is right for a standalone
	// `grit generate sequence` and wrong for an auto field.
	//
	// It exists because there were two names for one logical sequence: the
	// model's BeforeCreate hook numbered from "<resource>_<field>" and the
	// wrapper generated beside it in the same run numbered from "<resource>".
	// sequence.Counter is keyed by (name, bucket), so those are two rows, both
	// starting at 1, and a handler calling the wrapper and a row created
	// through the hook were issued the SAME number. On a column with a unique
	// index the second insert fails; without one, two records carry the same
	// human-facing identifier and nothing says so (grit#321).
	Counter string

	// TenantOwned makes the wrapper take a context and draw from this
	// organization's counter, the way the hook already does. Without it the
	// wrapper handed out numbers from a platform-wide counter on a resource
	// whose rows belong to one organization, which is the leak the hook's own
	// comment exists to prevent.
	TenantOwned bool
}

// SequenceCounterName is the counter one logical sequence draws from.
//
// The single answer for the hook, the wrapper and the upgrade: field empty
// means the resource's own name.
func SequenceCounterName(resource, field string) string {
	snake := toSnakeCase(resource)
	if field == "" {
		return strings.ToLower(snake)
	}
	return strings.ToLower(snake + "_" + toSnakeCase(field))
}

// GenerateSequence runs the sequence generator. On the first invocation
// across the project it creates the shared internal/sequence package and
// registers the Counter model with AutoMigrate. Every invocation also
// writes a per-resource convenience wrapper at internal/services/<name>_sequence.go.
func GenerateSequence(opts SequenceOptions) error {
	root, err := findProjectRoot()
	if err != nil {
		return err
	}
	arch, _ := readGritJSON(root)
	module, err := readModulePath(root, arch)
	if err != nil {
		return err
	}
	return generateSequenceAt(root, module, arch, opts)
}

// generateSequenceAt is the root/module-explicit core of GenerateSequence. The
// CLI path (GenerateSequence) discovers root/module from the CWD; the resource
// generator calls this directly with the values it already holds (g.Root,
// g.Module, g.Architecture) so it never depends on the process CWD.
func generateSequenceAt(root, module, arch string, opts SequenceOptions) error {
	if opts.Name == "" {
		return fmt.Errorf("sequence name is required (e.g. grit generate sequence Invoice)")
	}
	if opts.Width <= 0 {
		opts.Width = 4
	}
	if opts.Reset == "" {
		opts.Reset = "monthly"
	}
	switch opts.Reset {
	case "monthly", "yearly", "never":
	default:
		return fmt.Errorf("--reset must be monthly, yearly, or never (got %q)", opts.Reset)
	}
	if opts.Prefix == "" {
		opts.Prefix = defaultPrefix(opts.Name)
	}

	apiRoot := apiRootFor(root, arch)
	apiPrefix := displayPrefix(root, apiRoot)

	names := MakeNames(opts.Name)

	// `grit generate sequence Invoice` on a resource whose model already
	// numbers itself has to draw from the hook's counter, not from a second
	// one named after the resource. Read from the hook rather than guessed at:
	// the field it numbers is in that call, and nowhere else by then.
	if opts.Counter == "" {
		if counter, tenantOwned, ok := counterFromModelHook(apiRoot, names); ok {
			opts.Counter = counter
			opts.TenantOwned = tenantOwned
		}
	}

	fmt.Printf("\n  Generating sequence: %s (prefix=%s, reset=%s)\n\n", names.Pascal, opts.Prefix, opts.Reset)

	sequencePkgPath := filepath.Join(apiRoot, "internal", "sequence", "sequence.go")
	wrapperPath := filepath.Join(apiRoot, "internal", "services", strings.ToLower(names.Snake)+"_sequence.go")

	// Sequence package — write only on first invocation.
	if !fileExists(sequencePkgPath) {
		if err := writeFileWithDirs(sequencePkgPath, sequencePackageGo()); err != nil {
			return fmt.Errorf("writing sequence package: %w", err)
		}
		fmt.Printf("  ✓ %sinternal/sequence/sequence.go\n", apiPrefix)

		// Inject the Counter model into AutoMigrate.
		if err := injectSequenceMigrate(apiRoot, module); err != nil {
			return fmt.Errorf("injecting AutoMigrate: %w", err)
		}
		fmt.Printf("  ✓ Registered sequence.Counter with AutoMigrate\n")
	} else {
		fmt.Printf("  • internal/sequence/sequence.go already exists (skipped)\n")
	}

	// Per-resource convenience wrapper. Always overwrite — the wrapper is
	// derived purely from opts and is safe to regenerate if the user
	// changes prefix / reset / width.
	wrapper := sequenceWrapperGo(module, names, opts)
	if err := writeFileWithDirs(wrapperPath, wrapper); err != nil {
		return fmt.Errorf("writing wrapper: %w", err)
	}
	fmt.Printf("  ✓ %sinternal/services/%s_sequence.go\n", apiPrefix, names.Snake)

	fmt.Printf("\n  ✅ Sequence generated.\n\n")
	fmt.Printf("  Use it from a handler:\n\n")
	if opts.TenantOwned {
		fmt.Printf("      number, err := services.Next%sNumber(h.ctx(c), h.DB, time.Now())\n", names.Pascal)
	} else {
		fmt.Printf("      number, err := services.Next%sNumber(h.DB, time.Now())\n", names.Pascal)
	}
	fmt.Printf("      // → %s-202605-%s\n\n", opts.Prefix, strings.Repeat("0", opts.Width-1)+"1")
	counter := opts.Counter
	if counter == "" {
		counter = SequenceCounterName(names.Pascal, "")
	}
	fmt.Printf("  Counter row: %s", counter)
	if opts.TenantOwned {
		fmt.Printf(" per organization")
	}
	fmt.Printf("\n\n")

	return nil
}

// counterFromModelHook reads the counter a model's BeforeCreate hook numbers
// from, and whether it is per organization.
//
// The hook is the authority: it is what runs on every create, so anything else
// issuing numbers for that resource has to agree with it rather than the other
// way round.
func counterFromModelHook(apiRoot string, names Names) (counter string, tenantOwned bool, ok bool) {
	data, err := os.ReadFile(filepath.Join(apiRoot, "internal", "models", names.Snake+".go"))
	if err != nil {
		return "", false, false
	}
	m := hookCounterRe.FindStringSubmatch(string(data))
	if m == nil {
		return "", false, false
	}
	return m[1], strings.TrimSpace(m[2]) != "", true
}

// The Name a generated BeforeCreate hook passes to sequence.Next, and the
// `+ ":" + orgID` that makes it per organization.
var hookCounterRe = regexp.MustCompile(
	`sequence\.Next\(tx, sequence\.Config\{\s*\n\s*Name:\s*"([^"]+)"(\s*\+\s*":"\s*\+\s*orgID)?`)

func defaultPrefix(name string) string {
	upper := strings.ToUpper(name)
	if len(upper) >= 3 {
		return upper[:3]
	}
	return upper
}

// sequencePackageGo returns the source for the shared sequence package.
// The package is written once per project; subsequent generator calls
// only add per-resource wrappers in services/.
func sequencePackageGo() string {
	return `// Package sequence generates atomic, gap-free sequential numbers like
// INV-202605-0001 backed by a counter table. Each (name, bucket) pair
// gets its own row; "bucket" is the period key for resets — "202605"
// for monthly, "2026" for yearly, "" for no reset.
//
// Use it through a generated wrapper in services/, e.g.:
//
//	number, err := services.NextInvoiceNumber(db, time.Now())
//
// Concurrency note: Next() runs inside a transaction with a row-level
// SELECT FOR UPDATE on Postgres so concurrent callers serialize on the
// counter row. SQLite serializes writes globally. For high-throughput
// numbering (>100 writes/sec on a single counter), consider a dedicated
// sequence service.
package sequence

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Reset controls the bucket key used to scope a counter.
type Reset string

const (
	ResetMonthly Reset = "monthly"
	ResetYearly  Reset = "yearly"
	ResetNever   Reset = "never"
)

// Counter is the row backing a single (name, bucket) sequence. Add it
// to AutoMigrate once: db.AutoMigrate(&sequence.Counter{}).
type Counter struct {
	Name      string    ` + "`" + `gorm:"primaryKey;size:50"` + "`" + `
	Bucket    string    ` + "`" + `gorm:"primaryKey;size:20"` + "`" + `
	NextValue uint64    ` + "`" + `gorm:"not null;default:0"` + "`" + `
	UpdatedAt time.Time
}

// TableName pins the counter table to a stable name across resources
// that might have a model with the same default plural ("counters").
func (Counter) TableName() string {
	return "sequence_counters"
}

// Config describes how to format a sequence number.
type Config struct {
	Name   string // logical sequence name (e.g. "invoice")
	Prefix string // alphabetic prefix in the output (e.g. "INV")
	Reset  Reset  // monthly | yearly | never
	Width  int    // zero-padded width of the numeric portion (default 4)
}

// Next returns the next number for cfg, atomically incrementing the
// counter row inside a transaction. The bucket is derived from t and
// cfg.Reset.
func Next(db *gorm.DB, cfg Config, t time.Time) (string, error) {
	width := cfg.Width
	if width <= 0 {
		width = 4
	}
	bucket := bucketKey(t, cfg.Reset)

	var next uint64
	err := db.Transaction(func(tx *gorm.DB) error {
		// Lock or create the counter row, then increment in one go.
		// The row-level lock ensures concurrent callers serialize.
		var c Counter
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("name = ? AND bucket = ?", cfg.Name, bucket).
			First(&c).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c = Counter{Name: cfg.Name, Bucket: bucket, NextValue: 1}
			next = 1
			return tx.Create(&c).Error
		}
		if err != nil {
			return err
		}
		c.NextValue++
		next = c.NextValue
		// An explicit UPDATE, not Save. With Reset "never" the bucket is "",
		// which is the zero value of the string half of the primary key, and
		// Save treats a zero primary key as a new row: it INSERTed a second
		// ("name", "") and the second number of every such sequence failed on
		// the unique constraint. See grit#132.
		return tx.Model(&Counter{}).
			Where("name = ? AND bucket = ?", cfg.Name, bucket).
			Updates(map[string]any{
				"next_value": c.NextValue,
				"updated_at": time.Now(),
			}).Error
	})
	if err != nil {
		return "", err
	}
	return formatNumber(cfg.Prefix, bucket, width, next), nil
}

func bucketKey(t time.Time, reset Reset) string {
	switch reset {
	case ResetMonthly:
		return fmt.Sprintf("%04d%02d", t.Year(), int(t.Month()))
	case ResetYearly:
		return fmt.Sprintf("%04d", t.Year())
	default:
		return ""
	}
}

func formatNumber(prefix, bucket string, width int, n uint64) string {
	parts := []string{prefix}
	if bucket != "" {
		parts = append(parts, bucket)
	}
	parts = append(parts, fmt.Sprintf("%0*d", width, n))
	return strings.Join(parts, "-")
}
`
}

// sequenceWrapperGo emits a tiny Next<Name>Number(db, t) helper that
// closes over the configured prefix/reset/width so handlers don't need
// to know any of that.
func sequenceWrapperGo(module string, names Names, opts SequenceOptions) string {
	counter := opts.Counter
	if counter == "" {
		counter = SequenceCounterName(names.Pascal, "")
	}
	example := opts.Prefix + "-202605-" + strings.Repeat("0", opts.Width-1) + "1"

	if opts.TenantOwned {
		// One counter per organization, and no number at all without one.
		//
		// The same rule, and the same refusal, as the model's BeforeCreate
		// hook: a fixed name means every organization draws from one counter,
		// so each sees gaps it cannot explain and can measure how many numbers
		// the others issue. Gap-free numbering per business is a legal
		// requirement in several countries, which is what auto is for.
		//
		// This wrapper takes a context where the one on a shared resource does
		// not, because there is no honest way to number without knowing whose
		// counter to use. A call site that has no context cannot be given a
		// correct number, and a compile error there is better than a number
		// from the wrong counter (grit#321).
		return fmt.Sprintf(`package services

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"%s/internal/sequence"
	"%s/internal/tenant"
)

// Next%sNumber returns the next %s identifier (e.g. %s) for the organization
// on ctx. The counter resets %s, is per organization, and is generated
// atomically.
//
// It draws from the same counter row as the model's BeforeCreate hook, so a
// number issued here and a number issued by a create are never the same.
func Next%sNumber(ctx context.Context, db *gorm.DB, t time.Time) (string, error) {
	orgID, ok := tenant.FromContext(ctx)
	if !ok {
		return "", fmt.Errorf("%s: no organization on the context, so there is no counter to number from")
	}
	return sequence.Next(db, sequence.Config{
		Name:   %q + ":" + orgID,
		Prefix: "%s",
		Reset:  sequence.Reset%s,
		Width:  %d,
	}, t)
}
`,
			module, module,
			names.Pascal, names.Lower, example,
			opts.Reset,
			names.Pascal,
			names.Lower,
			counter,
			opts.Prefix,
			titleReset(opts.Reset),
			opts.Width,
		)
	}

	return fmt.Sprintf(`package services

import (
	"time"

	"gorm.io/gorm"

	"%s/internal/sequence"
)

// Next%sNumber returns the next %s identifier (e.g. %s).
// The counter resets %s and is generated atomically.
//
// It draws from the same counter row as the model's BeforeCreate hook, so a
// number issued here and a number issued by a create are never the same.
func Next%sNumber(db *gorm.DB, t time.Time) (string, error) {
	return sequence.Next(db, sequence.Config{
		Name:   %q,
		Prefix: "%s",
		Reset:  sequence.Reset%s,
		Width:  %d,
	}, t)
}
`,
		module,
		names.Pascal,
		names.Lower,
		example,
		opts.Reset,
		names.Pascal,
		counter,
		opts.Prefix,
		titleReset(opts.Reset),
		opts.Width,
	)
}

func titleReset(r string) string {
	switch r {
	case "monthly":
		return "Monthly"
	case "yearly":
		return "Yearly"
	default:
		return "Never"
	}
}

// injectSequenceMigrate adds &sequence.Counter{} to the Models() slice
// in internal/models/user.go (where the // grit:models marker lives).
// Idempotent: skipped if Counter is already in the slice.
func injectSequenceMigrate(apiRoot, module string) error {
	modelFile := filepath.Join(apiRoot, "internal", "models", "user.go")
	data, err := os.ReadFile(modelFile)
	if err != nil {
		return fmt.Errorf("reading %s: %w", modelFile, err)
	}
	content := string(data)

	if strings.Contains(content, "sequence.Counter{}") {
		return nil
	}

	// Add the import if it's missing. user.go uses a single import block
	// with the standard imports first, then external. We slot the sequence
	// import after the existing module-internal imports if any, otherwise
	// after gorm.
	importLine := fmt.Sprintf("\t\"%s/internal/sequence\"", module)
	if !strings.Contains(content, importLine) {
		anchor := "\"gorm.io/gorm\""
		if idx := strings.Index(content, anchor); idx >= 0 {
			lineEnd := strings.IndexByte(content[idx:], '\n')
			if lineEnd > 0 {
				insertAt := idx + lineEnd + 1
				content = content[:insertAt] + "\n" + importLine + "\n" + content[insertAt:]
			}
		}
	}

	if err := os.WriteFile(modelFile, []byte(content), 0o644); err != nil {
		return err
	}

	if err := injectBefore(modelFile, "// grit:models", "\t\t&sequence.Counter{},"); err != nil {
		return err
	}
	// The import went in after "gorm.io/gorm", which is sorted only in a
	// project whose user.go has nothing between that and its own packages. In
	// one that imports gorm.io/gorm/logger and an internal package of its own,
	// the new line landed above both and left `gofmt -l` with something to say
	// about a file the project never edited (grit#321).
	//
	// Formatted rather than inserted more cleverly: gofmt knows where an import
	// belongs, and after the injection above there are no further string edits
	// to this file whose anchors a reformat could move.
	formatGoFile(modelFile)
	return nil
}

// formatGoFile rewrites one generated Go file the way gofmt would.
//
// A file that does not parse is left exactly as it is: the caller has just
// added something to it, and replacing a broken file with a reformat of
// itself would only hide which edit broke it.
//
// Never call this between two string edits to the same file. A reformat moves
// the anchor the second edit matches on, and the edit then does nothing and
// says nothing.
func formatGoFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	out, err := format.Source(data)
	if err != nil || bytes.Equal(out, data) {
		return
	}
	_ = os.WriteFile(path, out, 0o644)
}
