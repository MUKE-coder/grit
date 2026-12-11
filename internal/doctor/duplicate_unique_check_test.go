package doctor

import (
	"strings"
	"testing"
)

// The exact tag grit#319 was filed about, copied from the report.
const duplicateUniqueModel = "type Payment struct {\n" +
	"\tID string `gorm:\"primarykey;size:36\" json:\"id\"`\n" +
	"\tReference string `gorm:\"size:255;uniqueIndex;uniqueIndex:idx_payment_unique,priority:1\" json:\"reference\"`\n" +
	"\tMethod string `gorm:\"size:255\" json:\"method\"`\n" +
	"}\n"

// One index declared twice is found, and the warning says which declaration
// to drop. The generator stopped emitting this in v3.621.0; the models that
// already have it are why the check exists, because AutoMigrate is additive
// and never drops an index.
func TestOneUniqueIndexDeclaredTwiceIsFound(t *testing.T) {
	p := &project{
		resources: []string{"Payment"},
		models:    map[string]*model{"Payment": {Name: "Payment", Source: duplicateUniqueModel}},
	}

	findings := checkDuplicateUniqueIndex(p)
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1: %v", len(findings), findings)
	}
	f := findings[0]
	if f.Resource != "Payment.Reference" {
		t.Errorf("the finding names %q, not the field carrying both declarations", f.Resource)
	}
	if f.Level != "warning" {
		t.Errorf("level is %q; nothing fails here, so an error would be overstating it", f.Level)
	}
	if !strings.Contains(f.Fix, "idx_payment_unique") {
		t.Errorf("the fix does not name the index to drop: %q", f.Fix)
	}
	if !strings.Contains(f.Fix, "migration") {
		t.Errorf("the fix does not say the stale index needs a migration, which is the "+
			"half a tag edit does not do: %q", f.Fix)
	}
}

// The shapes that are fine. A check that fires on these is one people switch
// off, and two of them are what the generator writes on purpose.
func TestTheLegitimateUniqueShapesAreNotFlagged(t *testing.T) {
	cases := map[string]string{
		// The field modifier alone: one index, one declaration.
		"only the modifier": "\tEmail string `gorm:\"size:255;uniqueIndex\" json:\"email\"`\n",

		// --unique over one column with no modifier: the composite is the
		// only declaration, and dropping it would leave the column unindexed.
		"only the composite": "\tNumber string `gorm:\"size:255;uniqueIndex:idx_receipt_unique,priority:1\" json:\"number\"`\n",

		// A real composite. The named index covers two columns, so it is a
		// different index from Code's own, and both are legitimate even
		// though the composite can never be violated: which one was meant is
		// the caller's decision, and generate warns about it at the time.
		"a real composite over two columns": "\tCode string `gorm:\"size:255;uniqueIndex;uniqueIndex:idx_tenancy_unique,priority:1\" json:\"code\"`\n" +
			"\tUnit string `gorm:\"size:255;uniqueIndex:idx_tenancy_unique,priority:2\" json:\"unit\"`\n",

		// An ordinary index is not a unique one.
		"a plain index": "\tName string `gorm:\"size:255;index\" json:\"name\"`\n",

		// A one-to-one relation gets uniqueIndex on its foreign key, with
		// nothing named beside it.
		"a one-to-one key": "\tUserID string `gorm:\"size:36;uniqueIndex\" json:\"user_id\"`\n",
	}
	for name, src := range cases {
		p := &project{
			resources: []string{"Thing"},
			models:    map[string]*model{"Thing": {Name: "Thing", Source: src}},
		}
		if findings := checkDuplicateUniqueIndex(p); len(findings) != 0 {
			t.Errorf("%s was flagged: %s %s", name, findings[0].Resource, findings[0].Message)
		}
	}
}

// And the generator does not write the shape this check looks for any more,
// which is the half that stops the list growing. Read from the real emitted
// model rather than asserted in prose, in the package that emits it: see
// cmd/grit's TestASingleColumnCompositeSeesTheFieldModifier.
func TestTheCheckAndTheGeneratorAgreeOnWhatIsWrong(t *testing.T) {
	// A sanity check on the regex itself, because a text scan over Go source
	// is exactly the kind of check that quietly matches nothing.
	if got := modelField.FindAllStringSubmatch(duplicateUniqueModel, -1); len(got) != 3 {
		t.Fatalf("the field regex found %d fields in a 3-field struct, so it has stopped "+
			"reading models", len(got))
	}
	if names := namedUniqueIndexes("gorm:\"size:255;uniqueIndex;uniqueIndex:idx_x,priority:1\""); len(names) != 1 || names[0] != "idx_x" {
		t.Errorf("the index name was read as %v", names)
	}
	if !hasBareUniqueIndex("size:255;uniqueIndex;uniqueIndex:idx_x,priority:1") {
		t.Error("the bare modifier was not seen beside a named index")
	}
	if hasBareUniqueIndex("size:255;uniqueIndex:idx_x,priority:1") {
		t.Error("a named index alone was read as the bare modifier")
	}
}
