package scaffold

import (
	"os"
	"strings"
	"testing"
)

// A project that got the chat routes from one upgrade and failed the store
// edit on the same run. This is the shape that went wrong: the gate in
// repairChatRoutesSource saw chatHandler, returned early, and the one edit
// still outstanding was never reached again.
const halfUpgradedRoutes = `package routes

func Setup(r *gin.Engine, db *gorm.DB, cfg *config.Config, svc *services.Services) {
	knowledgeHandler := &handlers.KnowledgeHandler{DB: db}
	chatHandler := &handlers.ChatHandler{DB: db}
	if svc.AI != nil {
		if mcpServer != nil {
			assistantHandler = &handlers.AssistantHandler{
				Assistant: assistant.New(svc.AI, toolsForAssistant, cfg.AppName, cfg.MCPInstructions, 0),
			}
		}
	}
	protected.GET("/ai/chats", chatHandler.List)
}
`

func TestTheStoreIsAddedToAProjectThatAlreadyHasTheChatRoutes(t *testing.T) {
	// The routes pass must stand aside: its work is done.
	out, fixed, warnings := repairChatRoutesSource(halfUpgradedRoutes)
	if out != halfUpgradedRoutes || len(fixed) != 0 || len(warnings) != 0 {
		t.Fatalf("the routes pass should have nothing to say: fixed=%v warnings=%v", fixed, warnings)
	}

	// The store pass must still act, which is the whole point of splitting it.
	out, fixed, warnings = repairAssistantStoreSource(out)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(fixed) != 1 {
		t.Fatalf("the store was not added to a half-upgraded project, which is the bug this test exists for: fixed=%v", fixed)
	}
	if !strings.Contains(out, "DB: db,") && !strings.Contains(out, "DB:        db,") {
		t.Fatalf("no DB field in the literal:"+"\n"+"%s", out)
	}
	if strings.Count(out, "handlers.AssistantHandler{") != 1 {
		t.Error("the literal was duplicated rather than edited")
	}

	// And a third pass must change nothing.
	again, fixed, warnings := repairAssistantStoreSource(out)
	if again != out || len(fixed) != 0 || len(warnings) != 0 {
		t.Errorf("not idempotent: fixed=%v warnings=%v", fixed, warnings)
	}
}

func TestTheStoreIsAddedToASingleLineLiteralToo(t *testing.T) {
	// The layout the function was first written against, and the only one it
	// used to handle. A repair that matches one spelling warns on the other
	// and leaves the project half upgraded.
	const oneLine = `			assistantHandler = &handlers.AssistantHandler{Assistant: inApp}
`
	out, fixed, warnings := repairAssistantStoreSource(oneLine)
	if len(warnings) != 0 || len(fixed) != 1 {
		t.Fatalf("single-line literal not handled: fixed=%v warnings=%v", fixed, warnings)
	}
	if !strings.Contains(out, "&handlers.AssistantHandler{DB: db, Assistant: inApp}") {
		t.Errorf("wrong edit: %s", out)
	}
}

func TestNoAssistantHandlerIsReportedRatherThanIgnored(t *testing.T) {
	_, fixed, warnings := repairAssistantStoreSource("package routes" + "\n")
	if len(fixed) != 0 || len(warnings) != 1 {
		t.Errorf("a project with no assistant handler should warn once: fixed=%v warnings=%v", fixed, warnings)
	}
}

// A pass that is not registered is a pass that never runs, and the tests above
// would still be green. Read the caller, not a list kept beside it.
func TestBothChatPassesAreRegisteredAndInOrder(t *testing.T) {
	src, err := os.ReadFile("ai_usage_repair.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := strings.Index(string(src), "repairSourceFile(root, m, routes, repairChatRoutesSource)")
	store := strings.Index(string(src), "repairSourceFile(root, m, routes, repairAssistantStoreSource)")
	if routes == -1 {
		t.Error("repairChatRoutesSource is not registered, so the chat routes never reach an existing project")
	}
	if store == -1 {
		t.Fatal("repairAssistantStoreSource is not registered, so every chat stays empty while every question works")
	}
	if routes > store {
		t.Error("the store pass runs before the routes pass: it would edit a handler the routes pass has not built yet")
	}
}
