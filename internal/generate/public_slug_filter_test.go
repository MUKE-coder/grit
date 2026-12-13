package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// A storefront category page is two requests today: fetch the category by its
// slug to learn the id, then fetch the products filtered on that id. The first
// response is data the page never shows. These tests are about removing it.

// slugFilterProject writes a project whose models directory holds the parents
// named, each with the slug field given (empty means no slug at all), and
// returns its root.
//
// The parent's model is read off disk rather than taken from the definition,
// because the resource manifest records files and a generator name and not
// field types: the parent's shape is only knowable from its source.
func slugFilterProject(t *testing.T, parents map[string]string) string {
	t.Helper()
	root := t.TempDir()
	models := filepath.Join(root, "apps", "api", "internal", "models")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	// go.mod, because APIRoot reads it to decide where the module lives.
	if err := os.WriteFile(filepath.Join(root, "apps", "api", "go.mod"),
		[]byte("module shopfront/apps/api\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for model, slug := range parents {
		names := MakeNames(model)
		body := "package models\n\ntype " + names.Pascal + " struct {\n\tID uint\n\tName string\n"
		if slug != "" {
			body += "\t" + slug + " string\n"
		}
		body += "}\n"
		if slug != "" {
			// The marker modelShape actually reads: the slugify call the model
			// generator writes into BeforeCreate, whatever the field is named.
			body += "\nfunc (m *" + names.Pascal + ") BeforeCreate(tx *gorm.DB) error {\n" +
				"\tm." + slug + " = slugify(m.Name)\n\treturn nil\n}\n"
		}
		path := filepath.Join(models, names.Snake+".go")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func slugFilterGenerator(t *testing.T, root string, fields []Field) *Generator {
	t.Helper()
	return &Generator{
		Root:         root,
		Module:       "shopfront/apps/api",
		Architecture: "triple",
		Definition: &ResourceDefinition{
			Name:   "Product",
			Public: true,
			Fields: fields,
		},
	}
}

// The whole point of the feature, on the shape every shop has.
func TestAParentWithASlugGetsASlugFilter(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Category": "Slug"})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "slug", Type: "slug"},
		{Name: "category", Type: "belongs_to", RelatedModel: "Category"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	for _, want := range []string{
		"SlugFilterable: map[string]paginate.SlugFilter{",
		`"category": {Column: "category_id", Table: "categories", Slug: "slug"},`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the public handler is missing %q", want)
		}
	}
	// The id filter is still there. The slug filter is a second way in, not a
	// replacement: a client that already has the id should not have to look the
	// slug up to use it.
	if !strings.Contains(src, `InFilterable: map[string]bool{"category_id": true}`) {
		t.Error("the id filter was dropped when the slug filter was added")
	}
}

// The bug this feature would have shipped with if the slug column were
// assumed: a shop's Product calls its slug "handle", and a generated filter
// naming a "slug" column queries a column that does not exist, which is a
// 500 on the category page rather than a wrong answer.
func TestTheParentDecidesWhatItsSlugIsCalled(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Collection": "Handle"})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "collection", Type: "belongs_to", RelatedModel: "Collection"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	want := `"collection": {Column: "collection_id", Table: "collections", Slug: "handle"},`
	if !strings.Contains(src, want) {
		t.Errorf("the public handler is missing %q\nIf it names \"slug\" instead, the filter queries a column the parent does not have.", want)
	}
	if strings.Contains(src, `Slug: "slug"`) {
		t.Error("the slug column was assumed rather than read from the parent's model")
	}
}

// A parent with no slug has nothing to filter by, and emitting an entry for it
// would be a query against a missing column. Silence is the correct output,
// not an error: the resource is still perfectly publishable by id.
func TestAParentWithNoSlugEmitsNothing(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Warehouse": ""})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "warehouse", Type: "belongs_to", RelatedModel: "Warehouse"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	if strings.Contains(src, "SlugFilterable") {
		t.Error("a parent with no slug got a slug filter")
	}
	if !strings.Contains(src, `InFilterable: map[string]bool{"warehouse_id": true}`) {
		t.Error("the id filter should still be there")
	}
}

// A parent whose model file is not on disk at all: a relation pointing at
// something generated outside this project, or named with a typo. Same answer
// as no slug, and no panic reading a file that is not there.
func TestAMissingParentModelEmitsNothing(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Category": "Slug"})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "supplier", Type: "belongs_to", RelatedModel: "Supplier"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	if strings.Contains(src, "SlugFilterable") {
		t.Error("a relation with no model on disk got a slug filter")
	}
}

// Several parents, so the map is built rather than a single entry special
// cased, and so a mixture of slugged and unslugged parents is handled.
func TestSeveralParentsEachGetTheirOwnEntry(t *testing.T) {
	root := slugFilterProject(t, map[string]string{
		"Category": "Slug",
		"Brand":    "Handle",
		"Supplier": "", // no slug: must not appear
	})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "category", Type: "belongs_to", RelatedModel: "Category"},
		{Name: "brand", Type: "belongs_to", RelatedModel: "Brand"},
		{Name: "supplier", Type: "belongs_to", RelatedModel: "Supplier"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	for _, want := range []string{
		`"category": {Column: "category_id", Table: "categories", Slug: "slug"},`,
		`"brand": {Column: "brand_id", Table: "brands", Slug: "handle"},`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the public handler is missing %q", want)
		}
	}
	if strings.Contains(src, `"supplier": {`) {
		t.Error("a parent with no slug got an entry")
	}
	// All three keep their id filter.
	for _, want := range []string{`"brand_id": true`, `"category_id": true`, `"supplier_id": true`} {
		if !strings.Contains(src, want) {
			t.Errorf("the id filter list is missing %q", want)
		}
	}
}

// A field spelled category_id and one spelled category give the same column, so
// they must give the same query parameter. Taking the field name would have
// published ?category_id=cameras, which is the id filter's own parameter
// holding a slug: two filters reading one parameter, and every request for a
// real category page answering with nothing.
func TestTheParameterComesFromTheColumnNotTheFieldName(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Category": "Slug"})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "category_id", Type: "belongs_to", RelatedModel: "Category"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	if !strings.Contains(src, `"category": {Column: "category_id",`) {
		t.Error("a category_id field should publish ?category, not ?category_id")
	}
	if strings.Contains(src, `"category_id": {Column:`) {
		t.Error("the slug filter took the id filter's own query parameter")
	}
}

// A query parameter can only mean one thing. A resource with a published
// "category" column AND a category relation would otherwise get an equality
// filter and a slug filter both reading ?category, and paginate ANDs them,
// which is a query nobody asked for and no result anybody expects.
func TestARelationDoesNotStealAPublishedColumnsParameter(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Category": "Slug"})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		// A plain string column that happens to be called category.
		{Name: "category", Type: "string"},
		// And a relation that would want the same parameter. Named so its
		// column is category_id either way.
		{Name: "category_id", Type: "belongs_to", RelatedModel: "Category"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	if !strings.Contains(src, `Filterable:      map[string]bool{`) {
		t.Fatal("no equality filter list at all")
	}
	if strings.Contains(src, "SlugFilterable") {
		t.Error("the relation took a parameter the published column already owns")
	}
	// And the reader must not promise it either. The handler skips it, so a
	// reader that names ?category sends somebody to debug a filter the server
	// deliberately did not publish. This is the case that made both halves
	// read one entry list rather than each deriving the parameter itself.
	reader := g.publicWebReadsSource(g.Names(), true)
	if strings.Contains(reader, "?category=<") {
		t.Error("the reader promises ?category while the handler publishes no such filter")
	}
}

// A resource with no relations at all must not grow an empty map literal: an
// empty SlugFilterable is noise in generated source somebody reads, and the
// handler without it is exactly what the resource had before this feature.
func TestAResourceWithNoParentsHasNoSlugFilterAtAll(t *testing.T) {
	root := slugFilterProject(t, nil)
	g := slugFilterGenerator(t, root, []Field{
		{Name: "title", Type: "string"},
		{Name: "slug", Type: "slug"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)

	if strings.Contains(src, "SlugFilterable") {
		t.Error("a resource with no relations got a slug filter")
	}
}

// The emitted handler has to compile against the paginate package the scaffold
// writes, and the one thing that cannot be caught by reading the handler is a
// field the config does not have. These two sources are generated by different
// packages, so a test on either one alone passes while the pair is broken.
func TestTheEmittedConfigFieldExistsInThePaginatePackage(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Category": "Slug"})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "category", Type: "belongs_to", RelatedModel: "Category"},
	})
	included, _ := PublicFields(g.Definition.Fields)
	src := g.publicHandlerSource(g.Names(), included)
	if !strings.Contains(src, "paginate.SlugFilter{") {
		t.Fatal("the handler does not reference paginate.SlugFilter")
	}

	pag := scaffold.APIPaginateGo()
	for _, want := range []string{
		"SlugFilterable map[string]SlugFilter",
		"type SlugFilter struct",
		"Column string",
		"Table string",
		"Slug string",
	} {
		if !strings.Contains(pag, want) {
			t.Errorf("internal/paginate is missing %q, so the generated handler will not compile", want)
		}
	}
}

// ensurePaginateSupport decides whether an older project's paginate.go has to
// be brought forward before the handler is written. Missing the new field here
// means regenerating in an older project reports success and leaves a build
// that fails on "unknown field SlugFilterable", which is the worst outcome a
// generator has.
func TestTheUpgradeCheckKnowsAboutTheNewField(t *testing.T) {
	found := false
	for _, symbol := range paginateRequirements {
		if symbol == "SlugFilterable" {
			found = true
		}
	}
	if !found {
		t.Fatalf("paginateRequirements is %v and does not mention SlugFilterable", paginateRequirements)
	}
	// And the field has to be in the template the check compares against, or
	// every project is declared out of date forever.
	if !strings.Contains(scaffold.APIPaginateGo(), "SlugFilterable") {
		t.Error("the paginate template has no SlugFilterable, so every project fails the check")
	}
}

// The two halves of the feature live in two files and are read by two people:
// a Go developer reads the handler and sees SlugFilterable, and whoever writes
// the category page reads the generated reader, which takes a map of strings
// and so documents nothing by itself. A note on one and a filter on the other
// is how a feature ships and stays unused.
func TestTheGeneratedReaderNamesTheSlugParameter(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Category": "Slug", "Supplier": ""})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "category", Type: "belongs_to", RelatedModel: "Category"},
		{Name: "supplier", Type: "belongs_to", RelatedModel: "Supplier"},
	})
	reader := g.publicWebReadsSource(g.Names(), true)

	if !strings.Contains(reader, "?category=<category slug>") {
		t.Error("the reader does not say that ?category=<slug> works, so nobody writing the page will know")
	}
	// A parent with no slug has no such parameter, and claiming it does sends
	// somebody to debug a filter the server ignores.
	if strings.Contains(reader, "?supplier=") {
		t.Error("the reader promises a slug parameter for a parent that has no slug")
	}
}

// Nothing to say, so nothing said. A note on a resource with no slugged parent
// is a comment describing a parameter the handler does not read.
func TestTheReaderSaysNothingWhenThereIsNoSlugParameter(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Supplier": ""})
	g := slugFilterGenerator(t, root, []Field{
		{Name: "name", Type: "string"},
		{Name: "supplier", Type: "belongs_to", RelatedModel: "Supplier"},
	})
	reader := g.publicWebReadsSource(g.Names(), true)
	if strings.Contains(reader, "named by its slug") {
		t.Error("a resource with no slugged parent got the parent-slug note")
	}
}

// The handler and the reader derive the parameter separately, so they can
// disagree: a test on either one alone passes while the pair is broken, and a
// reader promising ?category while the handler publishes ?category_id sends
// every request to a filter nothing reads.
func TestTheHandlerAndTheReaderAgreeOnTheParameter(t *testing.T) {
	root := slugFilterProject(t, map[string]string{"Category": "Slug", "Brand": "Handle"})
	for _, field := range []string{"category", "category_id"} {
		g := slugFilterGenerator(t, root, []Field{
			{Name: "name", Type: "string"},
			{Name: field, Type: "belongs_to", RelatedModel: "Category"},
			{Name: "brand", Type: "belongs_to", RelatedModel: "Brand"},
		})
		included, _ := PublicFields(g.Definition.Fields)
		src := g.publicHandlerSource(g.Names(), included)
		reader := g.publicWebReadsSource(g.Names(), true)

		for _, param := range []string{"category", "brand"} {
			if !strings.Contains(src, strconvQuote(param)+": {Column: ") {
				t.Errorf("%s: the handler does not publish ?%s", field, param)
			}
			if !strings.Contains(reader, "?"+param+"=<") {
				t.Errorf("%s: the reader does not name ?%s", field, param)
			}
		}
	}
}
