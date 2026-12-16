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
		if err := repairSourceFile(root, m, models, repairKnowledgeModelSource); err != nil {
			return err
		}
		if err := repairSourceFile(root, m, models, repairChatModelSource); err != nil {
			return err
		}
		if err := repairSourceFile(root, m, models, repairChatAttachmentModelSource); err != nil {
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
	// Order matters here and only here: the guard pass takes the four routes
	// out before the two after it put them back at the right depth, and the
	// knowledge writes anchor on a line the AI pass guarantees.
	if err := repairSourceFile(root, m, routes, repairAIRoutesOutOfTheGuardSource); err != nil {
		return err
	}
	if err := repairSourceFile(root, m, routes, repairAIAdminRoutesSource); err != nil {
		return err
	}
	if err := repairSourceFile(root, m, routes, repairKnowledgeReadsSource); err != nil {
		return err
	}
	if err := repairSourceFile(root, m, routes, repairKnowledgeWritesSource); err != nil {
		return err
	}
	if err := repairSourceFile(root, m, routes, repairChatRoutesSource); err != nil {
		return err
	}
	if err := repairSourceFile(root, m, routes, repairAssistantStoreSource); err != nil {
		return err
	}
	return repairSourceFile(root, m, routes, repairChatFilesSource)
}

// knowledgeModelRegistration is the pair of tables the knowledge base needs.
const knowledgeModelRegistration = `		// What the assistant has been told that is not in a table, and the
		// passages search returns.
		&KnowledgeDocument{},
		&KnowledgeChunk{},
`

// repairKnowledgeModelSource registers the knowledge tables.
//
// Its own pass, not a branch inside the one above: a project that got the
// usage table on an earlier upgrade returns early there, and a gate inside a
// repair gates everything after it.
func repairKnowledgeModelSource(src string) (string, []string, []string) {
	if strings.Contains(src, "&KnowledgeDocument{}") {
		return src, nil, nil
	}
	if strings.Count(src, aiUsageModelAnchor) != 1 {
		return src, nil, []string{
			"the model list has no &ActivityLog{} line to anchor on, so the knowledge " +
				"tables were not registered: add &KnowledgeDocument{} and &KnowledgeChunk{} " +
				"to Models(), or the knowledge base reads tables grit migrate never created",
		}
	}
	out := strings.Replace(src, aiUsageModelAnchor, aiUsageModelAnchor+knowledgeModelRegistration, 1)
	return out, []string{
		"the knowledge tables are in the model list, so migrate creates them and the " +
			"assistant can be told things that are not in a table",
	}, nil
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

// addImportBeside copies the import line holding marker and writes a sibling
// of it, in the same group and with the same module prefix, immediately above.
//
// The prefix is read off the line rather than guessed, because it differs by
// architecture: a triple project's API is <name>/apps/api and a single one's
// is <name>. Returns false when the marker is absent, so a caller can decline
// to make any other change (grit#334).
func addImportBeside(src, marker, want string) (string, bool) {
	at := strings.Index(src, marker)
	if at == -1 {
		return src, false
	}
	lineStart := strings.LastIndex(src[:at], "\n") + 1
	line := src[lineStart : at+len(marker)]
	return src[:lineStart] + strings.Replace(line, marker, want, 1) + "\n" + src[lineStart:], true
}

func repairAIUsageInitSource(src string) (string, []string, []string) {
	hasCall := strings.Contains(src, "aiusage.Init(db)")
	hasImport := strings.Contains(src, "/internal/aiusage\"")
	if hasCall && hasImport {
		return src, nil, nil
	}

	// The call without the import is the wreckage the old repair left behind,
	// and every project that reported grit#334 is in exactly that state: it
	// ran the broken upgrade, so it has the call already.
	//
	// v3.632.0 fixed the bug and did not repair them, because it returned
	// early on the call alone. That is the half that matters to anybody who
	// has already upgraded, and it was missed here and caught in
	// byabasaija's PR #336, which had been open for hours when v3.632.0 went
	// out. Finishing a half-done repair is the point of a repair pass.
	if hasCall {
		out, ok := addImportBeside(src, "/internal/settings\"", "/internal/aiusage\"")
		if !ok {
			return src, nil, []string{
				"routes.go calls aiusage.Init(db) and imports neither aiusage nor settings, " +
					"so it cannot compile and this pass cannot repair it: add the " +
					"internal/aiusage import by hand",
			}
		}
		return out, []string{
			"the internal/aiusage import an older upgrade left out, so a project broken " +
				"by grit#334 compiles again without being edited by hand",
		}, nil
	}

	if strings.Count(src, aiUsageInitAnchor) != 1 {
		return src, nil, []string{
			"routes.go has no settings.Init(db) to anchor on, so the usage recorder " +
				"was not started: add aiusage.Init(db) beside it, or every figure on " +
				"the AI analytics screen stays zero",
		}
	}

	// The import first, and the call only once it is in place. The other
	// order is grit#334: the call went in, the import was anchored on a
	// package only a v3.607.0 project has, and every older project was left
	// with `undefined: aiusage` and a warning it could do nothing with.
	// Nothing else in the upgrade adds this import, so the call on its own is
	// never recoverable, and a repair that cannot finish must change nothing.
	out := src
	if !strings.Contains(out, "/internal/aiusage\"") {
		// Anchored on settings, which cannot be missing here: settings.Init(db)
		// is the anchor this pass has already matched one of, and a file that
		// calls it imports it. The assistant package was the wrong choice for
		// exactly the reason an anchor is chosen at all: it has to be the thing
		// that cannot be absent.
		next, ok := addImportBeside(out, "/internal/settings\"", "/internal/aiusage\"")
		if !ok {
			return src, nil, []string{
				"routes.go calls settings.Init(db) but imports no settings package to " +
					"anchor the aiusage import on, so the usage recorder was not started: " +
					"add the aiusage import and aiusage.Init(db) by hand, or every figure " +
					"on the AI analytics screen stays zero",
			}
		}
		out = next
	}

	out = strings.Replace(out, aiUsageInitAnchor, aiUsageInitAnchor+aiUsageInitCall, 1)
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

// ─── Routes that are not MCP routes, in the MCP guard ───────────────────────
//
// v3.611.0 through v3.613.0 anchored the AI admin routes on the one line every
// project with an MCP server has, the tool catalogue, and so wrote them inside
// `if mcpServer != nil`. The knowledge base followed them in.
//
// None of the four is an MCP route. The assistant reads the knowledge base
// whether or not an agent is ever connected, and the analytics screen counts
// what the assistant itself did. A project with AI switched on and MCP
// switched off got three screens that loaded, looked finished, and answered
// 404 on every button. This pass takes them out; the two after it put them
// back at the right depth.

// aiRoutesInsideTheGuard is the block a project generated at v3.611.0 or later
// has, comments and all. Removed whole, so no comment is orphaned.
const aiRoutesInsideTheGuard = "\t\t\t// Whether a model is configured, and on request whether it answers.\n\t\t\t// Admin-only: it names the provider and the model, and the check\n\t\t\t// spends a few tokens.\n\t\t\tadmin.GET(\"/ai/status\", aiHandler.Status)\n\t\t\t// What the assistant and the agents have been doing. Admin-only:\n\t\t\t// it names who asked what and what it cost.\n\t\t\tadmin.GET(\"/ai/analytics\", aiUsageHandler.Report)\n"

// aiRoutesAddedInsideTheGuard are the same routes as an upgrade of that era
// inserted them: bare, because a repair writes no comments.
var aiRoutesAddedInsideTheGuard = []string{
	"\t\t\tadmin.GET(\"/ai/status\", aiHandler.Status)\n",
	"\t\t\tadmin.GET(\"/ai/analytics\", aiUsageHandler.Report)\n",
	"\t\t\tadmin.POST(\"/knowledge\", knowledgeHandler.Create)\n",
	"\t\t\tadmin.DELETE(\"/knowledge/:id\", knowledgeHandler.Delete)\n",
}

func repairAIRoutesOutOfTheGuardSource(src string) (string, []string, []string) {
	out := strings.Replace(src, aiRoutesInsideTheGuard, "", 1)
	for _, line := range aiRoutesAddedInsideTheGuard {
		out = strings.Replace(out, line, "", 1)
	}
	if out == src {
		return src, nil, nil
	}
	return out, []string{
		"the AI and knowledge admin routes are out of the `if mcpServer != nil` " +
			"block they never belonged in, so they answer on a project that has " +
			"the assistant switched on and no agent connected",
	}, nil
}

// aiAdminRouteAnchor is the last admin route every project has had since long
// before any of this: settings, which is not optional anywhere.
const aiAdminRouteAnchor = "\t\tadmin.DELETE(\"/settings/:key\", settingsHandler.Reset)\n"

func addAIAdminRoutes(src string) (string, []string) {
	if !strings.Contains(src, aiAdminRouteAnchor) {
		return src, nil
	}

	var fixed []string
	insert := ""
	if !strings.Contains(src, "/ai/status") {
		insert += "\t\tadmin.GET(\"/ai/status\", aiHandler.Status)\n"
		fixed = append(fixed, "the AI and agents screen can test the model, instead of answering 404")
	}
	if !strings.Contains(src, "/ai/analytics") {
		insert += "\t\tadmin.GET(\"/ai/analytics\", aiUsageHandler.Report)\n"
		fixed = append(fixed, "the AI analytics screen has an endpoint to read")
	}
	if insert == "" {
		return src, nil
	}

	// The handler the analytics route needs, built beside the settings
	// handler: a one-line construction every project already has.
	if strings.Contains(insert, "aiUsageHandler") && !strings.Contains(src, "aiUsageHandler :=") {
		if !strings.Contains(src, "\tsettingsHandler := &handlers.SettingsHandler{DB: db}\n") {
			return src, []string{
				"routes.go has no settings handler to build the AI usage handler beside, " +
					"so the analytics route was not added: add " +
					"aiUsageHandler := &handlers.AIUsageHandler{DB: db} and its route by hand",
			}
		}
		src = strings.Replace(src, "\tsettingsHandler := &handlers.SettingsHandler{DB: db}\n", "\tsettingsHandler := &handlers.SettingsHandler{DB: db}\n"+"\taiUsageHandler := &handlers.AIUsageHandler{DB: db}\n", 1)
	}

	return strings.Replace(src, aiAdminRouteAnchor, aiAdminRouteAnchor+insert, 1), fixed
}

// knowledgeSettingsAnchor and knowledgeHandlerAnchor are the two lines in a
// generated routes.go the knowledge reads are mounted against. Package level
// so TestEveryRoutesRepairAnchorIsInTheTemplate can read them: an anchor
// nobody compares against the template is a repair that silently does
// nothing.
const knowledgeSettingsAnchor = "\t\tprotected.GET(\"/settings\", settingsHandler.List)\n"

const knowledgeHandlerAnchor = "\taiUsageHandler := &handlers.AIUsageHandler{DB: db}\n"

// repairKnowledgeReadsSource mounts the three read routes and builds the
// handler.
//
// Gated on the List route rather than on the handler, and separate from the
// writes below, because the two were one pass gated on the handler's name: a
// project that had the handler and no routes returned early and got neither.
func repairKnowledgeReadsSource(src string) (string, []string, []string) {
	if strings.Contains(src, "knowledgeHandler.List") {
		return src, nil, nil
	}
	if strings.Count(src, knowledgeSettingsAnchor) != 1 {
		return src, nil, []string{
			"routes.go has no /settings route to anchor on, so the knowledge base was " +
				"not mounted: add its five routes by hand, or its screen and the " +
				"assistant's two knowledge tools answer 404",
		}
	}
	if strings.Count(src, knowledgeHandlerAnchor) != 1 {
		return src, nil, []string{
			"routes.go has no aiUsageHandler line to build the knowledge handler " +
				"beside, so the knowledge base was not mounted",
		}
	}

	reads := knowledgeSettingsAnchor +
		"\t\tprotected.GET(\"/knowledge\", knowledgeHandler.List)\n" +
		"\t\tprotected.GET(\"/knowledge/search\", knowledgeHandler.Search)\n" +
		"\t\tprotected.GET(\"/knowledge/:id\", knowledgeHandler.Get)\n"
	out := strings.Replace(src, knowledgeSettingsAnchor, reads, 1)
	if !strings.Contains(out, "knowledgeHandler :=") {
		out = strings.Replace(out, knowledgeHandlerAnchor, knowledgeHandlerAnchor+"\tknowledgeHandler := &handlers.KnowledgeHandler{DB: db}\n", 1)
	}
	return out, []string{
		"the knowledge base is readable, so the assistant can search what it has " +
			"been told that is not in a table",
	}, nil
}

// knowledgeWriteAnchor is the analytics route, which the pass before this one
// guarantees. Its own anchor rather than the settings line the AI routes use:
// two repairs inserting either side of one marker put the file in an order
// that depends on what the project already had.
const knowledgeWriteAnchor = "\t\tadmin.GET(\"/ai/analytics\", aiUsageHandler.Report)\n"

// repairKnowledgeWritesSource mounts the two admin routes its screen needs to
// add and remove a document.
func repairKnowledgeWritesSource(src string) (string, []string, []string) {
	if strings.Contains(src, "knowledgeHandler.Create") {
		return src, nil, nil
	}
	if strings.Count(src, knowledgeWriteAnchor) != 1 {
		return src, nil, []string{
			"the knowledge base is readable but not writable: routes.go has no " +
				"/ai/analytics route to anchor on, so adding a document from its " +
				"screen answers 404",
		}
	}
	writes := knowledgeWriteAnchor +
		"\t\tadmin.POST(\"/knowledge\", knowledgeHandler.Create)\n" +
		"\t\tadmin.DELETE(\"/knowledge/:id\", knowledgeHandler.Delete)\n"
	return strings.Replace(src, knowledgeWriteAnchor, writes, 1), []string{
		"the knowledge base is writable, so its screen can save a document",
	}, nil
}

// ─── Saved conversations, on a project that already exists ──────────────────

// chatModelRegistration is the pair of tables a saved conversation needs.
const chatModelRegistration = `		// Conversations with the assistant, so one can be reopened and so the
		// next question in it is answered with the last one in view.
		&ChatSession{},
		&ChatMessage{},
`

// repairChatModelSource registers the conversation tables.
func repairChatModelSource(src string) (string, []string, []string) {
	if strings.Contains(src, "&ChatSession{}") {
		return src, nil, nil
	}
	if strings.Count(src, aiUsageModelAnchor) != 1 {
		return src, nil, []string{
			"the model list has no &ActivityLog{} line to anchor on, so the conversation " +
				"tables were not registered: add &ChatSession{} and &ChatMessage{} to " +
				"Models(), or the assistant page reads tables grit migrate never created",
		}
	}
	out := strings.Replace(src, aiUsageModelAnchor, aiUsageModelAnchor+chatModelRegistration, 1)
	return out, []string{
		"the conversation tables are in the model list, so migrate creates them and a " +
			"chat can be reopened",
	}, nil
}

// chatAttachmentRegistration is the table a kept attachment lives in. Its own
// pass, with its own gate: a project that got the conversation tables on an
// earlier upgrade would never see a gate keyed on &ChatSession{} open again,
// and the attachment table would be missing while every chat worked.
const chatAttachmentRegistration = `		// Files brought into a conversation, kept whole so the one the model
		// was shown a sample of can still be imported in full.
		&ChatAttachment{},
`

const chatMessageModelAnchor = "\t\t&ChatMessage{},\n"

// repairChatAttachmentModelSource registers the attachment table.
func repairChatAttachmentModelSource(src string) (string, []string, []string) {
	if strings.Contains(src, "&ChatAttachment{}") {
		return src, nil, nil
	}
	if strings.Count(src, chatMessageModelAnchor) != 1 {
		return src, nil, []string{
			"the model list has no &ChatMessage{} line to anchor on, so the attachment " +
				"table was not registered: add &ChatAttachment{} to Models(), or every " +
				"upload answers with a missing table",
		}
	}
	out := strings.Replace(src, chatMessageModelAnchor, chatMessageModelAnchor+chatAttachmentRegistration, 1)
	return out, []string{
		"the attachment table is in the model list, so migrate creates it and an " +
			"attached file survives the answer it came with",
	}, nil
}

// chatRoutesAnchor is the last knowledge read, which the pass before this one
// guarantees.
const chatRoutesAnchor = "		protected.GET(\"/knowledge/:id\", knowledgeHandler.Get)\n"

// repairChatRoutesSource mounts the four conversation routes and hands the
// assistant the store it saves through.
func repairChatRoutesSource(src string) (string, []string, []string) {
	if strings.Contains(src, "chatHandler") {
		return src, nil, nil
	}
	if strings.Count(src, chatRoutesAnchor) != 1 {
		return src, nil, []string{
			"routes.go has no /knowledge/:id route to anchor on, so saved conversations " +
				"were not mounted: the assistant answers, and the page that lists chats " +
				"finds nothing",
		}
	}
	if strings.Count(src, knowledgeHandlerLine) != 1 {
		return src, nil, []string{
			"routes.go has no knowledge handler to build the chat handler beside, so " +
				"saved conversations were not mounted",
		}
	}

	out := strings.Replace(src, knowledgeHandlerLine, knowledgeHandlerLine+chatHandlerLine, 1)
	out = strings.Replace(out, chatRoutesAnchor, chatRoutesAnchor+
		"		protected.GET(\"/ai/chats\", chatHandler.List)\n"+
		"		protected.GET(\"/ai/chats/:id\", chatHandler.Get)\n"+
		"		protected.PATCH(\"/ai/chats/:id\", chatHandler.Rename)\n"+
		"		protected.DELETE(\"/ai/chats/:id\", chatHandler.Delete)\n", 1)

	return out, []string{
		"saved conversations are mounted, so a chat can be listed, reopened and renamed",
	}, nil
}

// repairAssistantStoreSource is its own pass, and the reason is a bug it
// caused. It used to be the tail of repairChatRoutesSource, behind that
// function's "chatHandler is already here" gate. A project that got the routes
// from one upgrade and failed the store edit on the same run then had the gate
// shut in front of the one edit still outstanding: the second upgrade reported
// nothing at all, and every chat stayed empty while every question worked.
//
// Without the store the assistant answers and saves nothing, which is the
// worst shape of a half-applied upgrade, because nothing anywhere reports a
// fault.
func repairAssistantStoreSource(src string) (string, []string, []string) {
	out, added, found := addAssistantStore(src)
	switch {
	case added:
		return out, []string{
			"the assistant writes to the conversation store, so what it answers is kept",
		}, nil
	case !found:
		return src, nil, []string{
			"routes.go builds no handlers.AssistantHandler, so nothing will be saved: " +
				"every chat stays empty while every question still works",
		}
	}
	return src, nil, nil
}

const chatFilesAnchor = "\t\tprotected.DELETE(\"/ai/chats/:id\", chatHandler.Delete)\n"

const chatFilesRoutes = "\t\tprotected.POST(\"/ai/chat-files\", chatHandler.Upload)\n" +
	"\t\tprotected.GET(\"/ai/chat-files/:id\", chatHandler.Download)\n"

// repairChatFilesSource mounts the attachment routes and hands the
// assistant's tools a way to read what was attached.
//
// Without the hook import_rows is not offered at all, which is the right
// failure: a tool that cannot reach the file would answer "no such file" to
// every call, and an agent cannot tell that from a refusal. So a project that
// gets the routes and not the hook has uploads that work and an import that
// is simply absent, and nothing says why. Hence both in one pass, gated on
// the hook rather than on the routes: the routes are the easy half.
func repairChatFilesSource(src string) (string, []string, []string) {
	if strings.Contains(src, "WithFiles(") {
		return src, nil, nil
	}
	if !strings.Contains(src, "toolsForAssistant") {
		// No assistant in this project. Not a fault: ASSISTANT_ENABLED is
		// off, or the AI service is not configured, and there is nothing
		// here to repair.
		return src, nil, nil
	}
	if strings.Count(src, chatFilesAnchor) != 1 {
		return src, nil, []string{
			"routes.go has no /ai/chats/:id delete route to anchor on, so attached " +
				"files were not mounted: a file in a conversation cannot be downloaded " +
				"and import_rows is not offered",
		}
	}

	out := src
	if !strings.Contains(out, "/ai/chat-files") {
		out = strings.Replace(out, chatFilesAnchor, chatFilesAnchor+chatFilesRoutes, 1)
	}

	// Anchored on the line that builds the tools, because that is the one
	// line every shape of this block has had. An earlier draft anchored on
	// "inApp := assistant.New(", which a project three releases old does not
	// have: it builds the handler literal in one statement. The anchor has
	// to be the thing that cannot be written another way.
	const hookAnchor = "toolsForAssistant := mcp.New("
	at := strings.Index(out, hookAnchor)
	if at == -1 || strings.Count(out, hookAnchor) != 1 {
		return src, nil, []string{
			"routes.go does not build the assistant's tools the way this release " +
				"expects, so import_rows was not wired up: a spreadsheet attached to a " +
				"conversation can be read but not imported",
		}
	}
	lineStart := strings.LastIndex(out[:at], "\n") + 1
	indent := out[lineStart:at]
	lineEnd := strings.Index(out[at:], "\n")
	if lineEnd == -1 {
		return src, nil, []string{"routes.go ends mid-statement, so import_rows was not wired up"}
	}
	insertAt := at + lineEnd + 1

	hook := indent + "toolsForAssistant.WithFiles(func(c *gin.Context, id string) (*mcp.AttachedFile, error) {\n" +
		indent + "\tstore := &chat.Store{DB: db}\n" +
		indent + "\tfile, err := store.Attachment(c.Request.Context(), chat.Owner{\n" +
		indent + "\t\tUserID:         c.GetString(\"user_id\"),\n" +
		indent + "\t\tOrganizationID: c.GetString(\"organization_id\"),\n" +
		indent + "\t}, id)\n" +
		indent + "\tif err != nil {\n" +
		indent + "\t\treturn nil, err\n" +
		indent + "\t}\n" +
		indent + "\tvar headers []string\n" +
		indent + "\tif file.Headers != \"\" {\n" +
		indent + "\t\t_ = json.Unmarshal([]byte(file.Headers), &headers)\n" +
		indent + "\t}\n" +
		indent + "\treturn &mcp.AttachedFile{\n" +
		indent + "\t\tName:    file.Name,\n" +
		indent + "\t\tHeaders: headers,\n" +
		indent + "\t\tContent: file.Content,\n" +
		indent + "\t}, nil\n" +
		indent + "})\n"
	out = out[:insertAt] + hook + out[insertAt:]

	// Two imports the hook needs. An import already present is left alone:
	// json is likely there and chat is not, and adding either twice is a
	// file that does not compile.
	out = addRoutesImport(out, "\t\"encoding/json\"\n", "\t\"context\"\n")
	out = addChatImport(out)

	return out, []string{
		"attached files are kept and downloadable, and import_rows can read one: " +
			"a spreadsheet in a conversation is imported whole rather than by the " +
			"rows the model was shown",
	}, nil
}

// addRoutesImport inserts one stdlib import after another, when it is absent.
func addRoutesImport(src, line, after string) string {
	if strings.Contains(src, line) {
		return src
	}
	if !strings.Contains(src, after) {
		return src
	}
	return strings.Replace(src, after, after+line, 1)
}

// addChatImport adds the project's own chat package to routes.go.
//
// Anchored on the assistant import, which is beside it alphabetically and is
// guaranteed present: this pass has already returned if toolsForAssistant is
// absent, and that needs the assistant package.
func addChatImport(src string) string {
	if strings.Contains(src, "/internal/chat\"") {
		return src
	}
	marker := "/internal/assistant\"\n"
	at := strings.Index(src, marker)
	if at == -1 {
		return src
	}
	// The module path is whatever precedes it on that line, so the new
	// import is written with the same prefix rather than a guessed one.
	lineStart := strings.LastIndex(src[:at], "\n") + 1
	prefix := src[lineStart : at+len("/internal/")]
	insert := prefix + "chat\"\n"
	cut := at + len(marker)
	return src[:cut] + insert + src[cut:]
}

// addAssistantStore puts DB: db into the assistant handler, whichever way the
// literal happens to be written.
//
// Matching a spelling of it was the first attempt and it was wrong within a
// release: the template writes the fields on one line and every project
// generated before it has them on four. A repair that matches one layout
// warns on the other and leaves the project half upgraded, which is the
// failure this whole function exists to report.
//
// Returns the source, whether a field was added, and whether a handler was
// found at all. Those are three outcomes, not two: already correct is not the
// same as absent, and only one of them is worth a warning.
func addAssistantStore(src string) (string, bool, bool) {
	const literal = "&handlers.AssistantHandler{"
	start := strings.Index(src, literal)
	if start == -1 {
		return src, false, false
	}

	open := start + len(literal)
	depth, end := 1, open
	for end < len(src) && depth > 0 {
		switch src[end] {
		case '{':
			depth++
		case '}':
			depth--
		}
		end++
	}
	if depth != 0 {
		return src, false, true
	}
	if strings.Contains(src[open:end], "DB:") {
		return src, false, true
	}

	if strings.HasPrefix(src[open:], "\n") {
		// A field per line, so the new one goes on a line of its own, indented
		// one deeper than the line the literal opens on.
		line := strings.LastIndex(src[:start], "\n") + 1
		indent := src[line : line+len(src[line:start])-len(strings.TrimLeft(src[line:start], " \t"))]
		return src[:open] + "\n" + indent + "\tDB: db," + src[open:], true, true
	}
	return src[:open] + "DB: db, " + src[open:], true, true
}

const knowledgeHandlerLine = "	knowledgeHandler := &handlers.KnowledgeHandler{DB: db}\n"

const chatHandlerLine = "	chatHandler := &handlers.ChatHandler{DB: db}\n"
