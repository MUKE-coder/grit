package generate

import (
	"path/filepath"
	"strings"
	"testing"
)

// --tenant-owned embeds tenant.Owned and imports the package.
//
// Without the flag the multitenant plugin's instruction ("embed tenant.Owned")
// had to be carried out by hand on every generated model, and again after any
// --force regeneration. Nothing warned when it was missed: scoping is per
// model, so a table without OrgID is simply never filtered. The endpoint works,
// returns rows, and returns everyone's. Found by building a CRM whose four
// generated resources were four shared tables.
func TestTenantOwnedEmbedsTheScopingMixin(t *testing.T) {
	const module = "crm/apps/api"
	root := setupMinimalProject(t, module)

	def, err := ParseInlineFields("Contact", "name:string,email:string")
	if err != nil {
		t.Fatalf("ParseInlineFields: %v", err)
	}
	def.TenantOwned = true
	g := newTestGenerator(root, module, def)
	if err := g.writeGoModel(g.Names()); err != nil {
		t.Fatalf("model: %v", err)
	}
	src := readTestFile(t, filepath.Join(root, "apps", "api", "internal", "models", "contact.go"))

	if !strings.Contains(src, `"crm/apps/api/internal/tenant"`) {
		t.Error("the tenant package is not imported, so the model will not compile")
	}
	if !strings.Contains(src, "\ttenant.Owned\n") {
		t.Errorf("tenant.Owned is not embedded, so this model is never scoped:\n%s", src)
	}
	// Directly under ID, where someone asking "which tenant owns this row"
	// looks first.
	idIdx := strings.Index(src, `json:"id"`)
	ownedIdx := strings.Index(src, "tenant.Owned")
	nameIdx := strings.Index(src, "Name ")
	if !(idIdx < ownedIdx && ownedIdx < nameIdx) {
		t.Error("tenant.Owned should sit between ID and the resource's own fields")
	}
}

// Without the flag, nothing changes. A shared reference table scoped by
// accident becomes invisible to every query, with no error to explain it.
func TestResourcesAreSharedUnlessAsked(t *testing.T) {
	const module = "crm/apps/api"
	root := setupMinimalProject(t, module)

	def, _ := ParseInlineFields("Country", "name:string,code:string")
	g := newTestGenerator(root, module, def)
	if err := g.writeGoModel(g.Names()); err != nil {
		t.Fatalf("model: %v", err)
	}
	src := readTestFile(t, filepath.Join(root, "apps", "api", "internal", "models", "country.go"))

	if strings.Contains(src, "tenant.Owned") || strings.Contains(src, "internal/tenant") {
		t.Error("a resource generated without --tenant-owned grew organization " +
			"scoping; a shared catalogue would become invisible to every query")
	}
}

// The flag composes with the other model-shaping flags.
func TestTenantOwnedComposesWithTreeAndOwnedBy(t *testing.T) {
	const module = "crm/apps/api"
	root := setupMinimalProject(t, module)

	def, _ := ParseInlineFields("Deal", "title:string,user:belongs_to:User")
	def.TenantOwned = true
	def.OwnedBy = "user"
	g := newTestGenerator(root, module, def)
	if err := g.writeGoModel(g.Names()); err != nil {
		t.Fatalf("model: %v", err)
	}
	src := readTestFile(t, filepath.Join(root, "apps", "api", "internal", "models", "deal.go"))

	// Organization scoping and per-user ownership are different questions and
	// a deal in a CRM needs both: the org decides which company's data it is,
	// the owner decides which rep may touch it.
	if !strings.Contains(src, "tenant.Owned") {
		t.Error("tenant scoping was dropped when combined with --owned-by")
	}
	if !strings.Contains(src, "func (m *Deal) GetOwnerID() string") {
		t.Error("ownership was dropped when combined with --tenant-owned")
	}
}

// The flag has a prerequisite, and until v3.590.0 nothing said so.
//
// tenant.Owned is declared in internal/tenant, which the multitenant plugin
// writes. Generated into a project without the plugin, the model imported a
// package that was not there and the project stopped building, with an error
// from the Go toolchain that mentions neither the flag nor the model:
// "package keep/internal/tenant is not in std". Reported from a real project
// whose only symptom was that grit migrate would not run.
func TestTenantOwnedNeedsThePluginThatSuppliesThePackage(t *testing.T) {
	const module = "keep/apps/api"
	root := setupMinimalProject(t, module)

	def, err := ParseInlineFields("Label", "name:string")
	if err != nil {
		t.Fatalf("ParseInlineFields: %v", err)
	}
	def.TenantOwned = true
	g := newTestGenerator(root, module, def)

	err = g.checkFlagCombinations()
	if err == nil {
		t.Fatal("--tenant-owned was accepted in a project with no internal/tenant, which " +
			"generates a model that cannot compile")
	}
	// The message has to name the thing to run. The Go error it replaces named
	// a path inside the toolchain's own source tree.
	for _, want := range []string{"multitenant", "internal/tenant", "tenant.Owned"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not mention %q:\n%s", want, err)
		}
	}

	// And with the plugin installed it is allowed, which is the whole point of
	// checking for the package rather than for a flag somewhere.
	writeTestFile(t, filepath.Join(root, "apps", "api", "internal", "tenant", "tenant.go"), "package tenant\n")
	if err := g.checkFlagCombinations(); err != nil {
		t.Errorf("--tenant-owned refused with the package present: %v", err)
	}
}
