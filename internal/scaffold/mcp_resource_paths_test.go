package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/routeparser"
)

// Every resource the MCP server registers must sit at a path the router
// actually serves.
//
// The two live in the same file and did not agree. Blogs were registered at
// /api/v1/blogs, which is the published list: a different handler, a
// slug-keyed detail, and no writes at all. The admin CRUD is under
// /api/v1/admin/blogs. So an agent was offered create_blog, update_blog and
// delete_blog, was told in the catalogue which endpoints they needed, was
// granted them, and every call answered 404 from a route that does not exist.
// describe_blogs worked, which made it look configured.
//
// Nothing caught it because both halves are correct on their own: the
// registration names a plausible path and the router serves a real one. The
// check has to read both, which is what this does - the registrations out of
// the routes file, the routes out of the same file through the parser that
// `grit routes` uses.
func TestEveryRegisteredMCPResourceIsServed(t *testing.T) {
	routesSource := apiRoutesGo()

	registered := registeredMCPResources(t, routesSource)
	if len(registered) == 0 {
		t.Fatal("no mcp.RegisterResource calls found in routes.go, so either the " +
			"built-in resources are gone or this test is reading the wrong thing")
	}

	// The parser wants a project shape, so give it one. Reading the string
	// directly would mean reimplementing group prefixes here, which is the
	// part that was wrong in the first place.
	root := t.TempDir()
	dir := filepath.Join(root, "apps", "api", "internal", "routes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "routes.go")
	if err := os.WriteFile(path, []byte(routesSource), 0o644); err != nil {
		t.Fatal(err)
	}

	routes, err := routeparser.ParseProject(path)
	if err != nil {
		t.Fatalf("parsing the generated routes: %v", err)
	}

	served := map[string]bool{}
	for _, route := range routes {
		served[strings.ToUpper(route.Method)+" "+route.Path] = true
	}

	// resourceTools builds all six from the one path, unconditionally, so a
	// registered resource whose POST does not exist is a create tool that can
	// only ever 404. Checking the list route alone would have passed on the
	// bug this test exists for: /api/v1/blogs really is served, by the
	// published list, and only the writes were missing.
	for name, base := range registered {
		for _, want := range []struct{ method, path, tool string }{
			{"GET", base, "list_"},
			{"GET", base + "/:id", "get_"},
			{"POST", base, "create_"},
			{"PUT", base + "/:id", "update_"},
			{"DELETE", base + "/:id", "delete_"},
		} {
			if !served[want.method+" "+want.path] {
				t.Errorf("mcp resource %q is registered at %q, but the router serves no "+
					"%s %s, so its %s%s tool answers 404 for every call. An admin-mounted "+
					"resource lives under /admin; register it where it is served.",
					name, base, want.method, want.path, want.tool, name)
			}
		}
	}
}

// registeredMCPResources reads the built-in registrations out of routes.go.
//
// APIVersion is a constant in the generated code, so the path is written as a
// concatenation. Resolved here the same way the compiler would.
func registeredMCPResources(t *testing.T, source string) map[string]string {
	t.Helper()

	version := regexp.MustCompile(`APIVersion\s*=\s*"([^"]+)"`).FindStringSubmatch(source)
	apiVersion := "v1"
	if len(version) == 2 {
		apiVersion = version[1]
	}

	block := regexp.MustCompile(`(?s)mcp\.RegisterResource\(mcp\.Resource\{(.*?)\n\t*\}\)`)
	nameRe := regexp.MustCompile(`Name:\s*"([^"]+)"`)
	pathRe := regexp.MustCompile(`Path:\s*"([^"]*)"\s*\+\s*APIVersion\s*\+\s*"([^"]*)"`)
	plainRe := regexp.MustCompile(`Path:\s*"([^"]+)"\s*,`)

	out := map[string]string{}
	for _, match := range block.FindAllStringSubmatch(source, -1) {
		body := match[1]
		name := nameRe.FindStringSubmatch(body)
		if name == nil {
			continue
		}
		if parts := pathRe.FindStringSubmatch(body); parts != nil {
			out[name[1]] = parts[1] + apiVersion + parts[2]
			continue
		}
		if plain := plainRe.FindStringSubmatch(body); plain != nil {
			out[name[1]] = plain[1]
		}
	}
	return out
}
