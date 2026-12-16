package scaffold

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// routesBeforeAssistant is a routes.go from a project created before v3.607.0:
// it calls settings.Init(db) but does not import internal/assistant (grit#334).
const routesBeforeAssistant = `package routes

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"app/apps/api/internal/config"
	"app/apps/api/internal/handlers"
	"app/apps/api/internal/settings"
	"app/apps/api/internal/webhooks"
)

func Setup(r *gin.Engine, db *gorm.DB, cfg *config.Config) {
	settings.RegisterDefaults()
	settings.Init(db)
	settingsHandler := &handlers.SettingsHandler{DB: db}
	_ = settingsHandler
	_ = webhooks.New
	fmt.Println("ready")
}
`

const aiusageImport = "\t\"app/apps/api/internal/aiusage\"\n"

func TestRepairAIUsageInitWithoutAssistantImport(t *testing.T) {
	out, fixed, warnings := repairAIUsageInitSource(routesBeforeAssistant, "app/apps/api")
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(fixed) != 1 {
		t.Fatalf("expected one fix, got %v", fixed)
	}
	if !strings.Contains(out, "aiusage.Init(db)") {
		t.Error("aiusage.Init(db) was not added")
	}
	// The import should be sorted into the project's own import group.
	if !strings.Contains(out, aiusageImport+"\t\"app/apps/api/internal/config\"\n") {
		t.Errorf("aiusage import missing or not sorted:\n%s", out)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "routes.go", out, parser.AllErrors); err != nil {
		t.Errorf("output does not parse: %v", err)
	}

	again, fixed, warnings := repairAIUsageInitSource(out, "app/apps/api")
	if again != out || len(fixed) != 0 || len(warnings) != 0 {
		t.Errorf("second run changed the file: fixed=%v warnings=%v", fixed, warnings)
	}
}

// Projects upgraded before this fix may have the call without the import.
// The repair must add the import rather than treat the file as done.
func TestRepairAIUsageInitAddsMissingImport(t *testing.T) {
	broken := strings.Replace(routesBeforeAssistant, aiUsageInitAnchor, aiUsageInitAnchor+aiUsageInitCall, 1)

	out, fixed, warnings := repairAIUsageInitSource(broken, "app/apps/api")
	if len(warnings) != 0 || len(fixed) != 1 {
		t.Fatalf("expected one fix and no warnings, got fixed=%v warnings=%v", fixed, warnings)
	}
	if !strings.Contains(out, aiusageImport) {
		t.Errorf("aiusage import was not added:\n%s", out)
	}
	if n := strings.Count(out, "aiusage.Init(db)"); n != 1 {
		t.Errorf("expected aiusage.Init(db) once, got %d", n)
	}

	again, fixed, warnings := repairAIUsageInitSource(out, "app/apps/api")
	if again != out || len(fixed) != 0 || len(warnings) != 0 {
		t.Errorf("second run changed the file: fixed=%v warnings=%v", fixed, warnings)
	}
}

// A module renamed to a URL: the import must use the full module path.
func TestRepairAIUsageInitWithURLModule(t *testing.T) {
	const module = "github.com/you/shop/apps/api"
	src := strings.ReplaceAll(routesBeforeAssistant, "\"app/apps/api/", "\""+module+"/")

	out, fixed, warnings := repairAIUsageInitSource(src, module)
	if len(warnings) != 0 || len(fixed) != 1 {
		t.Fatalf("expected one fix and no warnings, got fixed=%v warnings=%v", fixed, warnings)
	}
	want := "\t\"" + module + "/internal/aiusage\"\n\t\"" + module + "/internal/config\"\n"
	if !strings.Contains(out, want) {
		t.Errorf("aiusage import missing or not sorted:\n%s", out)
	}
}

// Without the settings.Init(db) anchor the file must be returned unchanged,
// since an unused import would also fail to compile.
func TestRepairAIUsageInitWithoutAnchor(t *testing.T) {
	src := strings.Replace(routesBeforeAssistant, aiUsageInitAnchor, "", 1)

	out, fixed, warnings := repairAIUsageInitSource(src, "app/apps/api")
	if out != src {
		t.Errorf("file was changed:\n%s", out)
	}
	if len(fixed) != 0 || len(warnings) != 1 {
		t.Errorf("expected one warning and no fix, got fixed=%v warnings=%v", fixed, warnings)
	}
}
