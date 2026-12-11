package generate

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// grit#321. One logical sequence had two counter rows: the model's BeforeCreate
// hook numbered from "<resource>_<field>" and the wrapper generated beside it
// in the same run numbered from "<resource>". sequence.Counter is keyed by
// (name, bucket), so both started at 1 and both issued TST-202612-0001.
//
// Read from the two emitted files in one test. A test per writer passes while
// the pair disagrees, which is how this shipped.

// counterNameRe picks the Name a sequence.Config is built with, and the
// `+ ":" + orgID` that makes it per organization.
var counterNameRe = regexp.MustCompile(`Name:\s*(?:"([^"]+)"|(\w+))(\s*\+\s*":"\s*\+\s*orgID)?`)

func counterIn(t *testing.T, label, src string) (name string, perOrg bool) {
	t.Helper()
	m := counterNameRe.FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("%s names no counter:\n%s", label, src)
	}
	return m[1], strings.TrimSpace(m[3]) != ""
}

func sequenceSources(t *testing.T, fields string, tenantOwned bool) (model, wrapper string) {
	t.Helper()
	const module = "shop/apps/api"
	root := setupMinimalProject(t, module)
	def, err := ParseInlineFields("SeqProbe", fields)
	if err != nil {
		t.Fatal(err)
	}
	def.TenantOwned = tenantOwned
	g := newTestGenerator(root, module, def)
	names := g.Names()

	if err := g.writeGoModel(names); err != nil {
		t.Fatal(err)
	}
	for _, f := range def.Fields {
		if !f.IsAuto() {
			continue
		}
		prefix := f.AutoPrefix
		if prefix == "" {
			prefix = defaultPrefix(names.Pascal)
		}
		if err := generateSequenceAt(root, module, "", SequenceOptions{
			Name:        names.Pascal,
			Prefix:      prefix,
			Counter:     SequenceCounterName(names.Pascal, f.Name),
			TenantOwned: def.TenantOwned,
		}); err != nil {
			t.Fatal(err)
		}
	}
	api := filepath.Join(root, "apps", "api", "internal")
	return readTestFile(t, filepath.Join(api, "models", "seq_probe.go")),
		readTestFile(t, filepath.Join(api, "services", "seq_probe_sequence.go"))
}

func TestTheHookAndTheWrapperNameOneCounter(t *testing.T) {
	model, wrapper := sequenceSources(t, "number:string:auto:TST,title:string", false)

	hookCounter, hookPerOrg := counterIn(t, "the model hook", hookBlock(t, model))
	wrapCounter, wrapPerOrg := counterIn(t, "the service wrapper", wrapper)

	if hookCounter != wrapCounter {
		t.Errorf("two counters for one sequence: the hook numbers from %q and the "+
			"wrapper from %q, so both issue the same number", hookCounter, wrapCounter)
	}
	if hookCounter != "seq_probe_number" {
		t.Errorf("counter %q, want seq_probe_number", hookCounter)
	}
	if hookPerOrg || wrapPerOrg {
		t.Error("a shared resource's counter is scoped to an organization")
	}
	// The wrapper of a shared resource keeps the documented signature.
	if !strings.Contains(wrapper, "func NextSeqProbeNumber(db *gorm.DB, t time.Time) (string, error)") {
		t.Errorf("the wrapper's signature changed for a resource with no tenant:\n%s", wrapper)
	}
}

// On a tenant-owned resource the hook refuses to number without an
// organization. The wrapper used to draw from a platform-wide counter instead,
// which is the leak the hook's own comment exists to prevent.
func TestTheTenantWrapperNumbersFromTheOrganizationsCounter(t *testing.T) {
	model, wrapper := sequenceSources(t, "number:string:auto:TST,title:string", true)

	hookCounter, hookPerOrg := counterIn(t, "the model hook", hookBlock(t, model))
	wrapCounter, wrapPerOrg := counterIn(t, "the service wrapper", wrapper)

	if hookCounter != wrapCounter {
		t.Errorf("the hook numbers from %q and the wrapper from %q", hookCounter, wrapCounter)
	}
	if !hookPerOrg {
		t.Fatal("the hook is not per organization, so this test proves nothing")
	}
	if !wrapPerOrg {
		t.Error("the wrapper draws from a platform-wide counter on a resource whose " +
			"rows belong to one organization")
	}
	for _, want := range []string{
		"func NextSeqProbeNumber(ctx context.Context, db *gorm.DB, t time.Time) (string, error)",
		"orgID, ok := tenant.FromContext(ctx)",
		"no organization on the context",
		`"shop/apps/api/internal/tenant"`,
		`"context"`,
	} {
		if !strings.Contains(wrapper, want) {
			t.Errorf("the tenant wrapper is missing:\n  %s", want)
		}
	}
	mustParse(t, "services/seq_probe_sequence.go", wrapper)
	importsMatchUse(t, "services/seq_probe_sequence.go", wrapper)
}

// A standalone `grit generate sequence` on a resource that already numbers
// itself must not write a second counter over the first.
func TestAStandaloneSequenceAgreesWithAnExistingHook(t *testing.T) {
	const module = "shop/apps/api"
	root := setupMinimalProject(t, module)
	def, err := ParseInlineFields("SeqProbe", "number:string:auto:TST")
	if err != nil {
		t.Fatal(err)
	}
	g := newTestGenerator(root, module, def)
	names := g.Names()
	if err := g.writeGoModel(names); err != nil {
		t.Fatal(err)
	}

	// No Counter: the shape the CLI passes.
	if err := generateSequenceAt(root, module, "", SequenceOptions{Name: "SeqProbe", Prefix: "TST"}); err != nil {
		t.Fatal(err)
	}
	wrapper := readTestFile(t, filepath.Join(root, "apps", "api", "internal", "services", "seq_probe_sequence.go"))
	name, _ := counterIn(t, "the service wrapper", wrapper)
	if name != "seq_probe_number" {
		t.Errorf("the standalone command wrote counter %q, overwriting the wrapper "+
			"with one that disagrees with the model's hook", name)
	}
}

// With no hook to agree with, the resource's own name is the counter.
func TestAStandaloneSequenceWithNoModelUsesTheResourceName(t *testing.T) {
	const module = "shop/apps/api"
	root := setupMinimalProject(t, module)
	if err := generateSequenceAt(root, module, "", SequenceOptions{Name: "Receipt", Prefix: "RCP"}); err != nil {
		t.Fatal(err)
	}
	wrapper := readTestFile(t, filepath.Join(root, "apps", "api", "internal", "services", "receipt_sequence.go"))
	if name, _ := counterIn(t, "the service wrapper", wrapper); name != "receipt" {
		t.Errorf("counter %q, want receipt", name)
	}
}

// The Counter model's registration left user.go unsorted, so a project failed
// gofmt on a file it had never edited.
func TestRegisteringTheCounterLeavesUserGoFormatted(t *testing.T) {
	const module = "shop/apps/api"
	root := setupMinimalProject(t, module)
	userGo := filepath.Join(root, "apps", "api", "internal", "models", "user.go")

	// The import list from the report: gorm, then gorm's logger, then a
	// package of the project's own. Inserting after "gorm.io/gorm" puts the
	// new line above both.
	src := readTestFile(t, userGo)
	src = strings.Replace(src, "\t\"gorm.io/gorm\"\n",
		"\t\"gorm.io/gorm\"\n\t\"gorm.io/gorm/logger\"\n\t\""+module+"/internal/ids\"\n", 1)
	if err := os.WriteFile(userGo, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := injectSequenceMigrate(filepath.Join(root, "apps", "api"), module); err != nil {
		t.Fatal(err)
	}
	out := readTestFile(t, userGo)
	if !strings.Contains(out, module+"/internal/sequence") {
		t.Fatal("the sequence import was not added")
	}
	if !strings.Contains(out, "&sequence.Counter{}") {
		t.Fatal("the Counter was not registered")
	}
	formatted := gofmtEquivalent(t, out)
	if out != formatted {
		t.Errorf("user.go is not gofmt-clean after registering the Counter:\n%s", diffFirstLines(out, formatted))
	}
}

// hookBlock returns the BeforeCreate hook, so a Name elsewhere in the model
// cannot be mistaken for the counter.
func hookBlock(t *testing.T, model string) string {
	t.Helper()
	i := strings.Index(model, "func (m *SeqProbe) BeforeCreate(")
	if i < 0 {
		t.Fatalf("the model has no BeforeCreate hook:\n%s", model)
	}
	rest := model[i:]
	if end := strings.Index(rest, "\n}\n"); end > 0 {
		return rest[:end]
	}
	return rest
}

// gofmtEquivalent is the source as gofmt would write it.
func gofmtEquivalent(t *testing.T, src string) string {
	t.Helper()
	out, err := format.Source([]byte(src))
	if err != nil {
		t.Fatalf("the file does not parse: %v", err)
	}
	return string(out)
}

// diffFirstLines names the first line that differs, which for a formatting
// problem is the whole story.
func diffFirstLines(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range g {
		if i >= len(w) {
			return fmt.Sprintf("line %d: got %q, want nothing", i+1, g[i])
		}
		if g[i] != w[i] {
			return fmt.Sprintf("line %d:\n  got  %q\n  want %q", i+1, g[i], w[i])
		}
	}
	return "the files differ only past the end of the shorter one"
}
