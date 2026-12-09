package scaffold

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// A project on the shape routes.go had three releases ago: the handler
// literal built in one statement, no inApp variable, no InstructionsFrom.
// The first draft of this repair anchored on "inApp := assistant.New(" and
// found nothing here, so the upgrade warned and the project got uploads that
// worked and an import that was simply absent.
const olderAssistantRoutes = `package routes

import (
	"context"

	"github.com/gin-gonic/gin"

	"app/internal/assistant"
	"app/internal/mcp"
)

func Setup(r *gin.Engine, db *gorm.DB, cfg *config.Config, svc *services.Services) {
	if cfg.MCPEnabled {
		if cfg.AssistantEnabled && svc.AI != nil {
			toolsForAssistant := mcp.New(r, cfg.AppName, APIVersion, cfg.MCPInstructions, cfg.AssistantWrites)
			assistantHandler = &handlers.AssistantHandler{
				DB:        db,
				Assistant: assistant.New(svc.AI, toolsForAssistant, cfg.AppName, cfg.MCPInstructions, 0),
			}
		}
	}
	{
		protected.GET("/ai/chats", chatHandler.List)
		protected.GET("/ai/chats/:id", chatHandler.Get)
		protected.PATCH("/ai/chats/:id", chatHandler.Rename)
		protected.DELETE("/ai/chats/:id", chatHandler.Delete)
	}
}
`

func TestTheFilesRepairFindsAnOlderAssistantBlock(t *testing.T) {
	out, fixed, warnings := repairChatFilesSource(olderAssistantRoutes)
	if len(warnings) != 0 {
		t.Fatalf("warned on a shape it has to handle: %v", warnings)
	}
	if len(fixed) != 1 {
		t.Fatalf("nothing was repaired, so this project gets uploads with no import: fixed=%v", fixed)
	}

	for _, want := range []string{
		`protected.POST("/ai/chat-files", chatHandler.Upload)`,
		`protected.GET("/ai/chat-files/:id", chatHandler.Download)`,
		"toolsForAssistant.WithFiles(",
		`"app/internal/chat"`,
		`"encoding/json"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}

	// The whole reason this test parses rather than greps. The repair writes
	// Go source as a string, and the first version of it left the id
	// argument off store.Attachment: every assertion above passed and the
	// project did not compile. A string-matching test cannot see that, and
	// an upgrade that leaves a project unbuildable is the worst outcome
	// this repair can have.
	if _, err := parser.ParseFile(token.NewFileSet(), "routes.go", out, parser.AllErrors); err != nil {
		t.Errorf("the repair produced source that does not parse: %v", err)
	}

	again, fixed, warnings := repairChatFilesSource(out)
	if again != out || len(fixed) != 0 || len(warnings) != 0 {
		t.Errorf("not idempotent: fixed=%v warnings=%v", fixed, warnings)
	}
}

// The repair and the template write the same call, in two places, and a test
// per side passes while the pair is broken. Read both.
func TestTheRepairCallsAttachmentTheWayTheTemplateDoes(t *testing.T) {
	repaired, _, _ := repairChatFilesSource(olderAssistantRoutes)
	template := apiRoutesGo()

	for _, want := range []string{
		"store.Attachment(c.Request.Context(), chat.Owner{",
		"}, id)",
		"json.Unmarshal([]byte(file.Headers), &headers)",
		"return &mcp.AttachedFile{",
	} {
		if !strings.Contains(repaired, want) {
			t.Errorf("the repair does not write %q", want)
		}
		if !strings.Contains(template, want) {
			t.Errorf("the template does not write %q, so the two have drifted", want)
		}
	}
}

func TestTheFilesRepairSaysSoWhenItCannotFindTheTools(t *testing.T) {
	// The assistant is here, and the line that builds its tools is not the
	// one this repair knows. Warning rather than silence is the point: a
	// project that gets no import_rows and is told nothing looks like a
	// project where the feature was never released.
	const unrecognised = `package routes

func Setup() {
	toolsForAssistant := buildTheToolsSomeOtherWay()
	toolsForAssistant.Use()
	protected.DELETE("/ai/chats/:id", chatHandler.Delete)
}
`
	out, fixed, warnings := repairChatFilesSource(unrecognised)
	if len(fixed) != 0 || len(warnings) != 1 {
		t.Fatalf("an unrecognised assistant block must warn once and change nothing: fixed=%v warnings=%v", fixed, warnings)
	}
	if out != unrecognised {
		t.Error("it warned and edited the file anyway, which leaves half a repair behind")
	}
	if !strings.Contains(warnings[0], "import_rows") {
		t.Errorf("the warning does not name what is missing: %q", warnings[0])
	}
}

func TestAProjectWithNoAssistantIsLeftAlone(t *testing.T) {
	const plain = `package routes

func Setup() {
	protected.DELETE("/ai/chats/:id", chatHandler.Delete)
}
`
	out, fixed, warnings := repairChatFilesSource(plain)
	if out != plain || len(fixed) != 0 || len(warnings) != 0 {
		t.Errorf("a project with ASSISTANT_ENABLED off is not a project with a fault: fixed=%v warnings=%v", fixed, warnings)
	}
}

// A model list on the shape it has once the conversation tables are in it.
// The attachment registration gets its own pass precisely because this
// project's gate for those tables is already closed.
const modelsWithConversations = `package models

func Models() []interface{} {
	return []interface{}{
		&User{},
		&ActivityLog{},
		// Conversations with the assistant, so one can be reopened and so the
		// next question in it is answered with the last one in view.
		&ChatSession{},
		&ChatMessage{},
	}
}
`

func TestTheAttachmentTableIsRegisteredOnAProjectThatAlreadyHasTheChatTables(t *testing.T) {
	// The gate that matters: repairChatModelSource sees &ChatSession{} and
	// returns, so anything behind that gate never reaches this project.
	out, fixed, warnings := repairChatModelSource(modelsWithConversations)
	if len(fixed) != 0 || len(warnings) != 0 {
		t.Fatalf("the conversation pass should be done here: fixed=%v warnings=%v", fixed, warnings)
	}

	out, fixed, warnings = repairChatAttachmentModelSource(out)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(fixed) != 1 {
		t.Fatalf("expected one repair, got %v", fixed)
	}
	if !strings.Contains(out, "&ChatAttachment{},") {
		t.Fatal("the attachment table was not registered, so every upload answers with a missing table")
	}
	if strings.Index(out, "&ChatAttachment{},") < strings.Index(out, "&ChatMessage{},") {
		t.Error("the attachment line went in above &ChatMessage{}, not after it")
	}

	again, fixed, warnings := repairChatAttachmentModelSource(out)
	if again != out || len(fixed) != 0 || len(warnings) != 0 {
		t.Error("the pass is not idempotent: a second upgrade registers the table twice")
	}
}

func TestTheAttachmentPassSaysSoWhenTheListIsUnrecognised(t *testing.T) {
	_, fixed, warnings := repairChatAttachmentModelSource("package models" + "\n" + "func Models() []interface{} { return nil }" + "\n")
	if len(fixed) != 0 {
		t.Fatalf("nothing should have been repaired: %v", fixed)
	}
	if len(warnings) != 1 {
		t.Fatalf("a list with no anchor must warn, got %v", warnings)
	}
}

func TestTheAttachmentPassIsRegisteredAfterTheConversationOne(t *testing.T) {
	source, err := os.ReadFile("ai_usage_repair.go")
	if err != nil {
		t.Fatal(err)
	}
	conversations := strings.Index(string(source), "repairSourceFile(root, m, models, repairChatModelSource)")
	attachments := strings.Index(string(source), "repairSourceFile(root, m, models, repairChatAttachmentModelSource)")
	if attachments == -1 {
		t.Fatal("repairChatAttachmentModelSource is not registered, so grit migrate never creates chat_attachments")
	}
	if conversations == -1 || attachments < conversations {
		t.Error("the attachment pass must run after the conversation one: its anchor is a line that pass writes")
	}
}
