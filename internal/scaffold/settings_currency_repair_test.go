package scaffold

import (
	"go/format"
	"strings"
	"testing"
)

// A project generated before app.currency existed. The declaration is what
// makes both the admin field and the APP_CURRENCY override work, so an upgrade
// that only rewrote the importers would have left the reporter with no way to
// set a currency at all (grit#322).
func TestRepairDeclaresTheCurrencySetting(t *testing.T) {
	old := strings.Replace(APISettingsDefaultsGo(), SettingsCurrencyDefine+"\n", "", 1)
	if strings.Contains(old, `"app.currency"`) {
		t.Fatal("the fixture still declares app.currency")
	}

	out, fixed, warn := repairSettingsCurrencySource(old)
	if len(warn) > 0 || len(fixed) != 1 {
		t.Fatalf("fixed %v, warned %v", fixed, warn)
	}
	if !strings.Contains(out, SettingsCurrencyDefine) {
		t.Error("the declaration is not the shared one")
	}
	if _, err := format.Source([]byte(strings.ReplaceAll(out, "{{PROJECT}}", "demo"))); err != nil {
		t.Fatalf("the repaired file is not valid Go: %v", err)
	}
	// Everything the project already declared is still declared.
	for _, key := range []string{`"app.name"`, `"app.support_email"`, `"app.timezone"`} {
		if !strings.Contains(out, key) {
			t.Errorf("%s was lost", key)
		}
	}
	if again, fixedAgain, _ := repairSettingsCurrencySource(out); again != out || len(fixedAgain) > 0 {
		t.Error("a second upgrade declared it twice")
	}
}

// A current project is left alone.
func TestRepairLeavesADeclaredCurrencyAlone(t *testing.T) {
	out, fixed, warn := repairSettingsCurrencySource(APISettingsDefaultsGo())
	if out != APISettingsDefaultsGo() || len(fixed) > 0 || len(warn) > 0 {
		t.Errorf("a current defaults.go was changed: %v %v", fixed, warn)
	}
}

// A defaults.go somebody has restructured is not guessed at.
func TestRepairSaysSoWhenRegisterDefaultsHasMoved(t *testing.T) {
	src := strings.Replace(APISettingsDefaultsGo(), SettingsCurrencyDefine+"\n", "", 1)
	src = strings.Replace(src, "func RegisterDefaults() {\n", "func RegisterDefaults() { // ours\n", 1)
	out, fixed, warn := repairSettingsCurrencySource(src)
	if out != src || len(fixed) > 0 {
		t.Error("an edited RegisterDefaults was rewritten")
	}
	if len(warn) != 1 || !strings.Contains(warn[0], "app.currency") {
		t.Errorf("the warning does not name what to add: %v", warn)
	}
}
