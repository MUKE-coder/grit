package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A plugin whose files collide with one the project already has must write
// none of them.
//
// It used to check and write one file at a time, so a plugin whose fourth
// file collided had already written three. `grit plugin add mcp` did exactly
// that on any project built since v3.606.0, and what it left behind did not
// compile: internal/mcp/args.go referred to a Call type that lives in the
// call.go the install had just refused to write. The person was told the
// install failed, which read as "nothing happened".
func TestInstallWritesNothingWhenAnyDestinationIsTaken(t *testing.T) {
	ctx := newTestProject(t)

	p := testPlugin()
	p.Files = func(Context) map[string]string {
		return map[string]string{
			"apps/api/internal/demo/first.go":  "package demo\n",
			"apps/api/internal/demo/second.go": "package demo\n",
			"apps/api/internal/demo/third.go":  "package demo\n",
		}
	}

	// Sorted last, so a per-file loop reaches it only after writing the other
	// two. That ordering is the whole point of the test.
	taken := filepath.Join(ctx.Root, "apps", "api", "internal", "demo", "third.go")
	if err := os.MkdirAll(filepath.Dir(taken), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(taken, []byte("// mine\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := Install(ctx, p); err == nil {
		t.Fatal("expected the install to refuse")
	}

	for _, name := range []string{"first.go", "second.go"} {
		path := filepath.Join(ctx.Root, "apps", "api", "internal", "demo", name)
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s was written before the collision was found", name)
		}
	}
	if got := read(t, taken); got != "// mine\n" {
		t.Errorf("the existing file was changed: %q", got)
	}
}

// Every colliding path is named at once, because being told about them one
// per attempt means running the command four times to learn there were four.
func TestInstallNamesEveryCollision(t *testing.T) {
	ctx := newTestProject(t)

	p := testPlugin()
	p.Files = func(Context) map[string]string {
		return map[string]string{
			"apps/api/internal/demo/one.go": "package demo\n",
			"apps/api/internal/demo/two.go": "package demo\n",
		}
	}
	dir := filepath.Join(ctx.Root, "apps", "api", "internal", "demo")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.go", "two.go"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("// mine\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	_, err := Install(ctx, p)
	if err == nil {
		t.Fatal("expected the install to refuse")
	}
	for _, name := range []string{"one.go", "two.go"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the refusal does not name %s:\n%v", name, err)
		}
	}
}

// The mcp plugin is retired by the scaffold: since v3.606.0 every project has
// the server built in, and the plugin writes into the same package. It has to
// say so before the first write rather than collide file by file.
func TestMCPPluginRefusesAProjectThatAlreadyHasTheServer(t *testing.T) {
	ctx := newTestProject(t)

	server := filepath.Join(ctx.APIRoot, "internal", "mcp", "server.go")
	if err := os.MkdirAll(filepath.Dir(server), 0755); err != nil {
		t.Fatal(err)
	}
	body := "package mcp\n\nfunc New(engine *gin.Engine, name, version, instructions string, writes bool) *Server {\n\treturn nil\n}\n"
	if err := os.WriteFile(server, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}

	err := mcpPreflight(ctx)
	if err == nil {
		t.Fatal("expected the preflight to refuse")
	}
	// The refusal has to carry the way forward, or it reads as a dead end.
	if !strings.Contains(err.Error(), "MCP_ENABLED") {
		t.Errorf("the refusal does not say how to switch the built-in server on:\n%v", err)
	}
}

// And it still installs on a project old enough not to have one, which is the
// only project it was ever for.
func TestMCPPluginAllowsAProjectWithoutTheServer(t *testing.T) {
	ctx := newTestProject(t)

	for _, f := range []struct{ rel, body string }{
		{"internal/services/api_key.go", "package services\n\nfunc GenerateAPIKey() (string, error) { return \"\", nil }\n"},
		{"internal/models/api_key.go", "package models\n\nfunc (k *APIKey) AllowsEndpoint(method, path string) bool { return true }\n"},
	} {
		path := filepath.Join(ctx.APIRoot, filepath.FromSlash(f.rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f.body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if err := mcpPreflight(ctx); err != nil {
		t.Fatalf("refused a project the plugin is for: %v", err)
	}
}
