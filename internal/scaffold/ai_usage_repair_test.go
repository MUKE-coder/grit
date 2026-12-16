package scaffold

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// The aiusage init repair, against a routes.go from before the assistant.
//
// grit#334: the repair added `aiusage.Init(db)` and then anchored the import
// it needs on `/internal/assistant"`, which only a project from v3.607.0 on
// has. Every older project was upgraded into `undefined: aiusage`, with a
// warning telling the reader to add an import by hand on a file they had
// never touched. There was no test for this repair at all.
//
// The fixture is the real routes.go that `grit new app606 --triple --next`
// produced on v3.606.0, not a hand-written approximation of one: the bug was
// in what an old project actually looks like, and a fixture invented today
// looks like today.

func preAssistantRoutes(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/ai_usage_repair/routes_3606.go.txt")
	if err != nil {
		t.Fatalf("reading the v3.606.0 routes.go fixture: %v", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")

	// Assert the precondition, or the test passes on a fixture that no longer
	// has the shape the bug needed: a probe whose setup never creates the
	// condition it tests passes vacuously.
	if n := strings.Count(src, aiUsageInitAnchor); n != 1 {
		t.Fatalf("fixture has %d settings.Init(db) lines, want exactly 1: it cannot reach the repair", n)
	}
	if strings.Contains(src, "/internal/assistant\"") {
		t.Fatal("fixture imports the assistant package, so it is not a pre-v3.607.0 routes.go")
	}
	if strings.Contains(src, "aiusage") {
		t.Fatal("fixture already mentions aiusage, so the repair would decline it")
	}
	if !strings.Contains(src, "/internal/settings\"") {
		t.Fatal("fixture does not import settings, which is the anchor the repair now uses")
	}
	return src
}

func TestTheAIUsageRepairAddsTheImportAndTheCallTogether(t *testing.T) {
	src := preAssistantRoutes(t)

	out, fixed, warnings := repairAIUsageInitSource(src)

	if len(warnings) != 0 {
		t.Fatalf("a project the repair can fix produced warnings: %v", warnings)
	}
	if len(fixed) == 0 {
		t.Fatal("the repair reported nothing fixed")
	}
	if !strings.Contains(out, "aiusage.Init(db)") {
		t.Error("the call was not added")
	}
	if !strings.Contains(out, "/internal/aiusage\"") {
		t.Error("the import was not added, which is grit#334: the call alone is `undefined: aiusage`")
	}

	// The import has to carry the project's own module prefix, which differs
	// by architecture. A guessed one compiles nowhere.
	if !strings.Contains(out, "\"app606/apps/api/internal/aiusage\"") {
		t.Error("the import does not carry the fixture's module prefix, so it names a package that does not exist")
	}

	// And the result has to be Go. format.Source runs on it in the real
	// pipeline and silently declines the whole repair if it is not.
	if _, err := parser.ParseFile(token.NewFileSet(), "routes.go", out, parser.AllErrors); err != nil {
		t.Fatalf("the repaired routes.go does not parse: %v", err)
	}
}

func TestTheAIUsageRepairIsIdempotent(t *testing.T) {
	src := preAssistantRoutes(t)

	once, _, _ := repairAIUsageInitSource(src)
	twice, fixed, warnings := repairAIUsageInitSource(once)

	if twice != once {
		t.Error("the second run changed the file again: rule 8, a repair is idempotent or it is a bug")
	}
	if len(fixed) != 0 || len(warnings) != 0 {
		t.Errorf("the second run reported work: fixed=%v warnings=%v", fixed, warnings)
	}
}

// The decline path, which is the whole of grit#334.
//
// A routes.go that calls settings.Init(db) and imports no settings package is
// not a shape any generated project has. It stands for whatever the next
// missing anchor turns out to be: when the import cannot be written, the call
// must not be written either, because nothing else in the upgrade ever adds
// it and the project is then broken for good.
func TestTheAIUsageRepairChangesNothingWhenItCannotAddTheImport(t *testing.T) {
	src := strings.Replace(preAssistantRoutes(t), "/internal/settings\"", "/internal/nothinglikeit\"", -1)
	if strings.Contains(src, "/internal/settings\"") {
		t.Fatal("the anchor is still present, so this case does not test the decline path")
	}

	out, fixed, warnings := repairAIUsageInitSource(src)

	if out != src {
		t.Error("the repair edited a file it could not finish repairing")
	}
	if strings.Contains(out, "aiusage.Init(db)") {
		t.Error("the call was added without the import: that is grit#334 exactly")
	}
	if len(fixed) != 0 {
		t.Errorf("the repair claimed to have fixed something: %v", fixed)
	}
	if len(warnings) != 1 {
		t.Fatalf("want exactly one warning, got %d: %v", len(warnings), warnings)
	}
	// The warning has to name both halves. The old one asked the reader to
	// add an import and said nothing about the call that was already there.
	if !strings.Contains(warnings[0], "aiusage.Init(db)") {
		t.Errorf("the warning does not say the call is missing too: %q", warnings[0])
	}
}

// The anchor itself, guarded on the call rather than on the comment that
// explains it.
//
// A Contains check for the assistant package would match the sentence above
// the fix saying not to use it, which has already passed three times in this
// repo. This reads the argument the repair passes.
func TestTheAIUsageImportIsAnchoredOnSettings(t *testing.T) {
	raw, err := os.ReadFile("ai_usage_repair.go")
	if err != nil {
		t.Fatalf("reading the repair: %v", err)
	}
	src := string(raw)

	const call = `addImportBeside(out, "/internal/settings\"", "/internal/aiusage\"")`
	if !strings.Contains(src, call) {
		t.Errorf("the aiusage import is no longer anchored on the settings import.\n"+
			"Expected this call in repairAIUsageInitSource:\n  %s\n"+
			"The anchor has to be a package that cannot be absent. settings qualifies "+
			"because settings.Init(db) is the call anchor the pass has already matched. "+
			"An anchor only newer projects have is grit#334.", call)
	}
}

// The project that has already been broken, which is every project that
// reported grit#334: it ran the old upgrade, so it has the call and no
// import.
//
// v3.632.0 fixed the bug and did not fix them. It returned early on the call
// alone, so the repair looked at a file holding `aiusage.Init(db)` with
// nothing to resolve it and declared the work done. Caught in byabasaija's
// PR #336, which was open before v3.632.0 shipped, and this test is theirs in
// substance.
func TestTheAIUsageRepairFinishesAHalfDoneRepair(t *testing.T) {
	src := preAssistantRoutes(t)
	// Exactly what the old repair produced: the call, no import.
	broken := strings.Replace(src, aiUsageInitAnchor, aiUsageInitAnchor+aiUsageInitCall, 1)
	if broken == src {
		t.Fatal("the fixture did not take the call, so this test is checking nothing")
	}
	if strings.Contains(broken, "/internal/aiusage\"") {
		t.Fatal("the fixture already has the import, so it is not the broken state")
	}

	out, fixed, warnings := repairAIUsageInitSource(broken)

	if len(warnings) != 0 {
		t.Fatalf("a repairable project produced warnings: %v", warnings)
	}
	if !strings.Contains(out, "/internal/aiusage\"") {
		t.Error("the import was not added, so the project still does not compile")
	}
	if n := strings.Count(out, "aiusage.Init(db)"); n != 1 {
		t.Errorf("the call appears %d times, want 1: the repair added a second one", n)
	}
	if len(fixed) == 0 {
		t.Error("the repair said nothing, so a reader cannot tell it was broken and is now fixed")
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "routes.go", out, parser.AllErrors); err != nil {
		t.Fatalf("the repaired routes.go does not parse: %v", err)
	}

	// And it settles: a third upgrade changes nothing.
	again, fixed, warnings := repairAIUsageInitSource(out)
	if again != out || len(fixed) != 0 || len(warnings) != 0 {
		t.Errorf("running it again changed the file: fixed=%v warnings=%v", fixed, warnings)
	}
}
