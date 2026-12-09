package scaffold

import (
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// ─── The blog tools pointed at a path nothing serves ────────────────────────
//
// v3.606.0 registered the built-in blogs resource at /api/v1/blogs. That path
// is real, which is what hid it: it is the published list, with a slug-keyed
// detail and no writes at all. The admin CRUD is under /api/v1/admin/blogs.
//
// So an agent was offered create_blog, update_blog and delete_blog, the
// catalogue told an operator which endpoints to tick, the key was granted
// them, and every call answered 404. describe_blogs worked, which made the
// whole thing look configured.
//
// The registration lives in routes.go, which upgrade never rewrites: it is the
// developer's file, injected into by every generated resource. So the fix has
// to arrive as a repair.

// mcpBlogPathOld is the registration as v3.606.0 wrote it.
//
// Matched on the Path line inside the blogs block rather than on the block as
// a whole, because the description has been reworded once already and a repair
// that depends on prose is a repair that stops firing.
const mcpBlogPathOld = "\t\t\tName:        \"blogs\",\n\t\t\tPath:        \"/api/\" + APIVersion + \"/blogs\",\n"

const mcpBlogPathNew = "\t\t\tName:        \"blogs\",\n\t\t\tPath:        \"/api/\" + APIVersion + \"/admin/blogs\",\n"

// repairMCPBlogPath points the built-in blog tools at the routes the project
// actually serves.
func repairMCPBlogPath(root string, opts Options) error {
	routes := filepath.Join(opts.APIRoot(root), "internal", "routes", "routes.go")
	if !fileExists(routes) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, routes, repairMCPBlogPathSource)
}

func repairMCPBlogPathSource(src string) (string, []string, []string) {
	// Nothing to do for a project with no MCP server, which is every project
	// older than v3.606.0 and any that has removed it.
	if !strings.Contains(src, "mcp.RegisterResource(mcp.Resource{") {
		return src, nil, nil
	}
	if strings.Contains(src, mcpBlogPathNew) {
		return src, nil, nil
	}
	if strings.Count(src, mcpBlogPathOld) != 1 {
		// Somebody has edited the registration, which is allowed: it is their
		// file. Said rather than silently skipped, because the symptom is a
		// tool that 404s and nothing explaining it.
		if strings.Contains(src, "Name:        \"blogs\",") {
			return src, nil, []string{
				"routes.go: the built-in blogs MCP resource is registered at a path this " +
					"repair did not recognise. Its write tools only work when the path is " +
					"where the router serves them, which for blogs is /api/<version>/admin/blogs.",
			}
		}
		return src, nil, nil
	}
	return strings.Replace(src, mcpBlogPathOld, mcpBlogPathNew, 1), []string{
		"the blog MCP tools point at /admin/blogs, where the router serves them: " +
			"create, update and delete answered 404 from the published path",
	}, nil
}
