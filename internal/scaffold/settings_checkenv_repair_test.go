package scaffold

import (
	"strings"
	"testing"
)

// A project generated before the boot-time check existed.
func routesWithoutCheckEnv(t *testing.T) string {
	t.Helper()
	src := strings.Replace(apiRoutesGo(), SettingsCheckEnvBlock, "", 1)
	if strings.Contains(src, "settings.CheckEnv()") {
		t.Fatal("the fixture still calls CheckEnv, so it tests nothing")
	}
	if !strings.Contains(src, "\tsettings.RegisterDefaults()\n") {
		t.Fatal("the fixture has no RegisterDefaults to anchor on")
	}
	return src
}

func TestCheckEnvRepairAddsTheBootCheck(t *testing.T) {
	out, fixed, warnings := repairSettingsCheckEnvSource(routesWithoutCheckEnv(t))

	if len(warnings) > 0 {
		t.Fatalf("the repair did not recognise a routes.go Grit wrote: %v", warnings)
	}
	if len(fixed) != 1 {
		t.Errorf("want one change reported, got %v", fixed)
	}
	if !strings.Contains(out, "settings.CheckEnv()") {
		t.Fatal("the repaired routes.go still never checks its environment overrides")
	}
	// Declarations first, or it walks an empty registry.
	declare := strings.Index(out, "settings.RegisterDefaults()")
	check := strings.Index(out, "settings.CheckEnv()")
	if check < declare {
		t.Error("the check was inserted before the declarations it validates")
	}
	// And the repaired file must match what the generator writes today.
	if out != apiRoutesGo() {
		t.Error("the repaired routes.go is not byte-identical to a freshly generated " +
			"one, so an upgraded project and a new one differ here")
	}
}

func TestCheckEnvRepairIsIdempotent(t *testing.T) {
	out, fixed, warnings := repairSettingsCheckEnvSource(apiRoutesGo())
	if out != apiRoutesGo() || len(fixed) > 0 || len(warnings) > 0 {
		t.Errorf("a current routes.go is repaired anyway: fixed=%v warnings=%v", fixed, warnings)
	}
}

// Two repairs cannot both insert at one marker. The AI usage recorder owns
// settings.Init(db), so this one anchors on RegisterDefaults and the two never
// compete for the same line (repairs-sharing-a-marker).
func TestCheckEnvRepairDoesNotShareTheAIUsageAnchor(t *testing.T) {
	src := readScaffoldSource(t, "settings_checkenv_repair.go")

	if strings.Contains(src, `const anchor = "\tsettings.Init(db)\n"`) {
		t.Error("this repair anchors on settings.Init(db), which the AI usage repair " +
			"already inserts after: whichever runs second would not find the line it " +
			"expects, or would nest its insertion inside the other's")
	}
	if !strings.Contains(src, `const anchor = "\tsettings.RegisterDefaults()\n"`) {
		t.Error("the anchor is no longer RegisterDefaults; check it does not collide " +
			"with another repair's marker")
	}
}

// A routes.go without the log import would not compile with the block added,
// and format.Source parses without type-checking, so nothing downstream would
// have caught it.
func TestCheckEnvRepairSkipsAFileThatCannotLogged(t *testing.T) {
	noLog := strings.Replace(routesWithoutCheckEnv(t), "\t\"log\"\n", "", 1)

	out, fixed, warnings := repairSettingsCheckEnvSource(noLog)
	if out != noLog {
		t.Error("the repair added a log.Printf to a file that does not import log")
	}
	if len(warnings) != 1 {
		t.Errorf("want one warning naming what was skipped, got %v", warnings)
	}
	if len(fixed) > 0 {
		t.Errorf("the repair claimed a fix it did not make: %v", fixed)
	}
}
