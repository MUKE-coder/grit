package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The other half of grit#323: `grit sync` is the command the docs tell you to
// run after changing a model, and it was the command that put the input back.
//
// This reads BOTH sources in one test. A test per writer passes while the pair
// disagrees, which is exactly how this shipped: the Zod writer honoured the
// mark, the admin writer had never heard of it, and each had a green test.

// serverSetModel generates a resource, marks one column server-set in the Go
// model the way a developer would, and returns the project root plus the
// parsed struct sync works from.
func serverSetModel(t *testing.T) (root string, s GoStruct) {
	t.Helper()
	const module = "shop/apps/api"
	root = setupMinimalProject(t, module)
	def, err := ParseInlineFields("Renter", "name:string,user:belongs_to:User")
	if err != nil {
		t.Fatal(err)
	}
	g := newTestGenerator(root, module, def)
	names := g.Names()
	if err := g.writeGoModel(names); err != nil {
		t.Fatal(err)
	}
	if err := g.writeResourceDefinition(names); err != nil {
		t.Fatal(err)
	}

	// The one edit: nothing in a request body may set this column. A landlord
	// who can write renters.user_id can attach a renter record to any account
	// on the platform.
	modelPath := filepath.Join(root, "apps", "api", "internal", "models", "renter.go")
	model := readTestFile(t, modelPath)
	marked := strings.Replace(model, `json:"user_id"`, `json:"user_id" server:"true"`, 1)
	if marked == model {
		t.Fatalf("the model has no user_id tag to mark:\n%s", model)
	}
	if err := os.WriteFile(modelPath, []byte(marked), 0o644); err != nil {
		t.Fatal(err)
	}

	structs, err := ParseGoStructs(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range structs {
		if st.Name == "Renter" {
			for _, f := range st.Fields {
				if f.JSONName == "user_id" && !f.ServerSet {
					t.Fatal("sync does not read the server tag, so this test proves nothing")
				}
			}
			return root, st
		}
	}
	t.Fatal("no Renter struct in the generated model")
	return "", GoStruct{}
}

func TestSyncAddsTheColumnAndNotTheInput(t *testing.T) {
	root, s := serverSetModel(t)
	adminPath := filepath.Join(root, "apps", "admin", "resources", "renters", "renters.ts")

	// As if the field were new to the admin file: sync's auto-add is what
	// decides where a field the resource file has never seen goes.
	src := readTestFile(t, adminPath)
	var kept []string
	for _, line := range strings.Split(src, "\n") {
		if !strings.Contains(line, `key: "user_id"`) {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(adminPath, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	added, warnings, err := SyncAdminResource(root, s)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range warnings {
		if strings.Contains(w, "markers") {
			t.Fatalf("the fixture has no auto markers, so nothing was tested: %s", w)
		}
	}
	if added == 0 {
		t.Fatal("sync added nothing, so the assertions below prove nothing")
	}

	out := readTestFile(t, adminPath)
	cols := betweenMarkers(t, out, "grit:cols:auto-start", "grit:cols:auto-end")
	form := betweenMarkers(t, out, "grit:fields:auto-start", "grit:fields:auto-end")

	if !strings.Contains(cols, `key: "user_id"`) {
		t.Errorf("the column is gone: seeing who a row belongs to is a read\n%s", cols)
	}
	if strings.Contains(form, `key: "user_id"`) {
		t.Errorf("sync put back a form field for a column the API refuses to take "+
			"from a request. Somebody fills it in, saves, and sees no error.\n%s", form)
	}
}

// The generator and sync have to agree. Both are asked about the same model,
// and the answer has to be the same answer.
func TestTheGeneratorAndSyncAgreeOnAServerSetColumn(t *testing.T) {
	root, s := serverSetModel(t)

	// What the generator writes, from a definition rebuilt out of that model:
	// this is the path `grit generate resource --force` takes, so a rebuild
	// must not quietly restore the input either.
	def, err := definitionFromModelFileMode(filepath.Join(root, "apps", "api"), "Renter", modelForRebuild)
	if err != nil {
		t.Fatalf("rebuilding the definition from the model: %v", err)
	}
	var marked *Field
	for i := range def.Fields {
		if strings.TrimSuffix(def.Fields[i].Name, "_id") == "user" {
			marked = &def.Fields[i]
		}
	}
	if marked == nil {
		t.Fatal("the rebuilt definition lost the user column")
	}
	if !marked.ServerSet {
		t.Error("the rebuilt definition dropped server_set, so a --force rebuild " +
			"and an Expo form regenerated from the model ask for the column again")
	}
	if !marked.ServerFilled() {
		t.Error("the rebuilt field does not read as server-filled")
	}

	// And what sync says about the same column.
	for _, f := range s.Fields {
		if f.JSONName == "user_id" && !f.ServerFilled() {
			t.Error("sync does not read the same column as server-filled")
		}
	}
}
