package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// grit#323. server_set took a column out of the create and update schemas and
// left it in the admin form, so the API refused the value and the form still
// asked for it: somebody fills it in, saves, sees no error and believes the
// write happened.
//
// Four writers decide what a form asks for, and the mark was honoured by one.
// The ones here are the generator's; the sync pass that brings an existing
// project up is below.

// serverSetProject generates a resource with one server_set column and returns
// the project root.
func serverSetProject(t *testing.T) (root string, g *Generator) {
	t.Helper()
	const module = "shop/apps/api"
	root = setupMinimalProject(t, module)
	def, err := ParseInlineFields("Renter", "name:string,last_seen_at:datetime:server_set")
	if err != nil {
		t.Fatalf("ParseInlineFields: %v", err)
	}
	if !def.Fields[1].ServerSet {
		t.Fatal("the server_set modifier did not take")
	}
	return root, newTestGenerator(root, module, def)
}

func TestTheInlineModifierSaysServerSet(t *testing.T) {
	def, err := ParseInlineFields("Renter", "closed_at:datetime:server_set")
	if err != nil {
		t.Fatalf("ParseInlineFields: %v", err)
	}
	f := def.Fields[0]
	if !f.ServerSet || !f.ServerFilled() {
		t.Error("server_set did not mark the field")
	}
	// A column the server fills is not one a form may require.
	if f.Required {
		t.Error("a server_set column was left required")
	}

	// Spelled the other way round too, because both appear in the wild.
	if def, err := ParseInlineFields("Renter", "closed_at:datetime:server-set"); err != nil {
		t.Errorf("server-set was refused: %v", err)
	} else if !def.Fields[0].ServerSet {
		t.Error("server-set did not mark the field")
	}

	// And refused where it would mean nothing, rather than accepted and
	// ignored.
	for _, spec := range []string{
		"title:slug:title:server_set",
		"number:string:auto:INV:server_set",
	} {
		if _, err := ParseInlineFields("Renter", spec); err == nil {
			t.Errorf("%q was accepted", spec)
		} else if !strings.Contains(err.Error(), "already filled by the server") {
			t.Errorf("%q: the error does not say why: %v", spec, err)
		}
	}

	// The error message for a typo lists it, or nobody finds it.
	if _, err := ParseInlineFields("Renter", "closed_at:datetime:serverset"); err == nil {
		t.Error("a misspelled modifier was accepted")
	} else if !strings.Contains(err.Error(), "server_set") {
		t.Errorf("the modifier list does not mention server_set: %v", err)
	}
}

func TestAServerSetColumnIsAColumnAndNotAFormField(t *testing.T) {
	root, g := serverSetProject(t)
	if err := g.writeResourceDefinition(g.Names()); err != nil {
		t.Fatalf("resource definition: %v", err)
	}
	src := readTestFile(t, filepath.Join(root, "apps", "admin", "resources", "renters", "renters.ts"))

	cols := betweenMarkers(t, src, "grit:cols:auto-start", "grit:cols:auto-end")
	form := betweenMarkers(t, src, "grit:fields:auto-start", "grit:fields:auto-end")
	if !strings.Contains(cols, `key: "last_seen_at"`) {
		t.Error("the table lost the column: a server-filled value is still a read")
	}
	if strings.Contains(form, `key: "last_seen_at"`) {
		t.Error("the form still asks for a column the server fills")
	}
	// The ordinary column is untouched.
	if !strings.Contains(form, `key: "name"`) {
		t.Error("an ordinary field was dropped from the form")
	}
}

// The Expo form is the other form the generator writes, and it skipped a slug
// by type while asking for an auto number and a server_set column.
func TestTheExpoFormSkipsEveryServerFilledColumn(t *testing.T) {
	const module = "shop/apps/api"
	root := setupMinimalProject(t, module)
	// hasMobileApp looks for the Expo app; without it the source is not built.
	if err := os.MkdirAll(filepath.Join(root, "apps", "expo", "components", "resource-forms"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "apps", "expo", "package.json"), `{"name":"expo"}`)

	def, err := ParseInlineFields("Renter",
		"name:string,number:string:auto:RNT,last_seen_at:datetime:server_set")
	if err != nil {
		t.Fatal(err)
	}
	g := newTestGenerator(root, module, def)
	src := g.mobileFormSource(g.Names())

	for _, absent := range []string{"last_seen_at", "number"} {
		if strings.Contains(src, absent) {
			t.Errorf("the Expo form asks for %s, which the server fills", absent)
		}
	}
	if !strings.Contains(src, "name") {
		t.Error("the Expo form lost the ordinary field")
	}
}

// An agent is offered the same writable surface a form is, for the same reason.
func TestTheMCPToolsDoNotOfferAServerFilledColumn(t *testing.T) {
	_, g := serverSetProject(t)
	for _, f := range g.writableForMCP() {
		if f.Name == "last_seen_at" {
			t.Error("the MCP write tools offer a server_set column")
		}
	}
}
