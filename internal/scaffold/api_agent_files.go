package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// The agent layer: the MCP server, the in-app assistant, and the model client
// they share.
//
// One list, two callers. The scaffold writes these at creation and the upgrade
// refreshes them, which is the only reason a fix here reaches a project that
// already exists. Without the second caller they are scaffold-time files, and
// this release would have been invisible to every project built before it:
// the write tools would still have refused for the wrong reason, the blog
// tools would still have pointed at a path nothing serves, and the assistant
// would still have answered a dead gateway with a sentence about a key.
//
// That failure mode is quiet, which is why it is worth a file of its own
// rather than another entry in a long function: the code compiles, nothing
// errors, and the fix simply never arrives.
func agentFiles(root string, opts Options) map[string]string {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	// tools.go imports the project's own packages now, so it carries the
	// module placeholder like the rest of the generated Go in here.
	files := map[string]string{
		// The running app's MCP server: an agent reads this system's own data,
		// as whoever holds the credential. Every tool answers by calling the
		// real route, so there is no permission rule here to keep in step.
		filepath.Join(apiRoot, "internal", "mcp", "server.go"):          apiMCPServerGo(),
		filepath.Join(apiRoot, "internal", "mcp", "call.go"):            apiMCPCallGo(),
		filepath.Join(apiRoot, "internal", "mcp", "tools.go"):           apiMCPToolsGo(),
		filepath.Join(apiRoot, "internal", "mcp", "import.go"):          apiMCPImportGo(),
		filepath.Join(apiRoot, "internal", "mcp", "file_tools.go"):      apiMCPFileToolsGo(),
		filepath.Join(apiRoot, "internal", "mcp", "file_tools_test.go"): apiMCPFileToolsTestGo(),
		filepath.Join(apiRoot, "internal", "mcp", "match.go"):           apiMCPMatchGo(),
		filepath.Join(apiRoot, "internal", "mcp", "match_test.go"):      apiMCPMatchTestGo(),
		filepath.Join(apiRoot, "internal", "mcp", "import_test.go"):     apiMCPImportTestGo(),
		filepath.Join(apiRoot, "internal", "mcp", "resources.go"):       apiMCPResourcesGo(),
		filepath.Join(apiRoot, "internal", "mcp", "describe.go"):        apiMCPDescribeGo(),
		filepath.Join(apiRoot, "internal", "mcp", "skills.go"):          apiMCPSkillsGo(),
		filepath.Join(apiRoot, "internal", "mcp", "catalogue.go"):       apiMCPCatalogueGo(),
		filepath.Join(apiRoot, "internal", "mcp", "exports.go"):         apiMCPExportsGo(),

		// The in-app assistant, which shares the MCP tool layer rather than
		// growing one of its own.
		filepath.Join(apiRoot, "internal", "ai", "tools.go"):                       apiAIToolsGo(),
		filepath.Join(apiRoot, "internal", "assistant", "assistant.go"):            apiAssistantGo(module),
		filepath.Join(apiRoot, "internal", "handlers", "assistant.go"):             apiAssistantHandlerGo(module),
		filepath.Join(apiRoot, "internal", "handlers", "assistant_replay_test.go"): apiAssistantHandlerTestGo(module),
	}

	for path, content := range files {
		files[path] = strings.ReplaceAll(content, "{{MODULE}}", module)
	}
	return files
}

// writeAgentFiles delivers that list.
//
// writeFile is manifest-guarded, so a file somebody has edited is reported as
// a conflict rather than overwritten.
func writeAgentFiles(root string, opts Options) error {
	for path, content := range agentFiles(root, opts) {
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}
