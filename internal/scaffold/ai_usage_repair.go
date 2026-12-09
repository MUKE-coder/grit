package scaffold

import (
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// ─── The usage table, on a project that already exists ──────────────────────
//
// Two files hold the registrations a new project gets for free, and neither
// is rewritten by an upgrade. models/user.go is where people add their own
// models, so Grit never touches it; routes.go is the developer's. A table
// missing from the first is a table `grit migrate` never creates, and a
// recorder never started in the second writes nothing at all.
//
// Both failures are silent in the worst way: the code compiles, the screen
// loads, every figure is zero, and zero is a plausible answer for an
// assistant nobody has used yet.

const aiUsageModelAnchor = "\t\t&ActivityLog{},\n"

const aiUsageModelRegistration = `		// What the assistant and connected agents did, which the AI
		// analytics screen counts.
		&AIUsage{},
`

const aiUsageInitAnchor = "\tsettings.Init(db)\n"

const aiUsageInitCall = `	// What the assistant and connected agents do is written down from here
	// on, through a buffer.
	aiusage.Init(db)
`

// repairAIUsage registers the table and starts the recorder.
func repairAIUsage(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)

	// Only once the package is actually on disk. writeAIUsageFiles runs
	// before the repairs, so it will be; a project whose upgrade was
	// interrupted should not get a call to a package it has not got.
	if !fileExists(filepath.Join(apiRoot, "internal", "aiusage", "recorder.go")) {
		return nil
	}

	m, err := manifest.Load(root)
	if err != nil {
		return err
	}

	models := filepath.Join(apiRoot, "internal", "models", "user.go")
	if fileExists(models) {
		if err := repairSourceFile(root, m, models, repairAIUsageModelSource); err != nil {
			return err
		}
	}

	routes := filepath.Join(apiRoot, "internal", "routes", "routes.go")
	if !fileExists(routes) {
		return nil
	}
	// Two passes over the same file, not one with two jobs in it.
	//
	// They were one, and the early return for "already initialised" meant a
	// project that got the first half on an earlier upgrade never got the
	// second: the recorder started, the screen had no endpoint, and nothing
	// said why. A gate inside a repair gates everything after it.
	if err := repairSourceFile(root, m, routes, repairAIUsageInitSource); err != nil {
		return err
	}
	return repairSourceFile(root, m, routes, repairAIAdminRoutesSource)
}

func repairAIUsageModelSource(src string) (string, []string, []string) {
	// Guarded on the registration, not on a comment about it.
	if strings.Contains(src, "&AIUsage{}") {
		return src, nil, nil
	}
	if strings.Count(src, aiUsageModelAnchor) != 1 {
		return src, nil, []string{
			"the model list has no &ActivityLog{} line to anchor on, so the ai_usage " +
				"table was not registered: add &AIUsage{} to Models(), or the AI " +
				"analytics screen reads a table grit migrate never created",
		}
	}
	// After ActivityLog rather than at the // grit:models marker, which two
	// other repairs already insert either side of. A third sharing it would
	// land on the far side of one of them depending on what a project already
	// had, and the two files would differ for ever after.
	out := strings.Replace(src, aiUsageModelAnchor, aiUsageModelAnchor+aiUsageModelRegistration, 1)
	return out, []string{
		"the ai_usage table is in the model list, so migrate creates it and the AI " +
			"analytics screen has something to count",
	}, nil
}

func repairAIUsageInitSource(src string) (string, []string, []string) {
	if strings.Contains(src, "aiusage.Init(db)") {
		return src, nil, nil
	}
	if strings.Count(src, aiUsageInitAnchor) != 1 {
		return src, nil, []string{
			"routes.go has no settings.Init(db) to anchor on, so the usage recorder " +
				"was not started: add aiusage.Init(db) beside it, or every figure on " +
				"the AI analytics screen stays zero",
		}
	}

	out := strings.Replace(src, aiUsageInitAnchor, aiUsageInitAnchor+aiUsageInitCall, 1)
	// The import, which the call needs and which no other repair adds.
	if !strings.Contains(out, "/internal/aiusage\"") {
		marker := "/internal/assistant\""
		at := strings.Index(out, marker)
		if at == -1 {
			return out, nil, []string{
				"routes.go imports no assistant package to anchor the aiusage import on: " +
					"add it by hand, or the project will not compile",
			}
		}
		lineStart := strings.LastIndex(out[:at], "\n") + 1
		line := out[lineStart : at+len(marker)]
		importLine := strings.Replace(line, "/internal/assistant\"", "/internal/aiusage\"", 1)
		out = out[:lineStart] + importLine + "\n" + out[lineStart:]
	}
	return out, []string{
		"the usage recorder is started at boot, so the AI analytics screen counts what " +
			"the assistant and the agents actually do",
	}, nil
}

// repairAIAdminRoutesSource adds the two admin routes the AI screens read.
//
// They are in the template for a new project and nowhere for an existing one,
// because routes.go is the developer's file. Without them both screens load
// and answer 404 against their own API.
func repairAIAdminRoutesSource(src string) (string, []string, []string) {
	out, fixed := addAIAdminRoutes(src)
	return out, fixed, nil
}

// aiAdminRouteAnchor is a line every project with an MCP server has.
const aiAdminRouteAnchor = "\t\t\tadmin.GET(\"/mcp/catalogue\", mcpServer.Catalogue)\n"

func addAIAdminRoutes(src string) (string, []string) {
	if !strings.Contains(src, aiAdminRouteAnchor) {
		return src, nil
	}

	var fixed []string
	insert := ""
	if !strings.Contains(src, "/ai/status") {
		insert += "\t\t\tadmin.GET(\"/ai/status\", aiHandler.Status)\n"
		fixed = append(fixed, "the AI and agents screen can test the model, instead of answering 404")
	}
	if !strings.Contains(src, "/ai/analytics") {
		insert += "\t\t\tadmin.GET(\"/ai/analytics\", aiUsageHandler.Report)\n"
		fixed = append(fixed, "the AI analytics screen has an endpoint to read")
	}
	if insert == "" {
		return src, nil
	}

	// The handler the analytics route needs, built beside the settings
	// handler: a one-line construction every project already has.
	if strings.Contains(insert, "aiUsageHandler") && !strings.Contains(src, "aiUsageHandler :=") {
		const settingsHandler = "\tsettingsHandler := &handlers.SettingsHandler{DB: db}\n"
		if !strings.Contains(src, settingsHandler) {
			return src, []string{
				"routes.go has no settings handler to build the AI usage handler beside, " +
					"so the analytics route was not added: add " +
					"aiUsageHandler := &handlers.AIUsageHandler{DB: db} and its route by hand",
			}
		}
		src = strings.Replace(src, settingsHandler,
			settingsHandler+"\taiUsageHandler := &handlers.AIUsageHandler{DB: db}\n", 1)
	}

	return strings.Replace(src, aiAdminRouteAnchor, aiAdminRouteAnchor+insert, 1), fixed
}
