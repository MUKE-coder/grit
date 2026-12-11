package scaffold

import (
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// repairSettingsCurrency declares app.currency in a project that predates it.
//
// Its own pass rather than a line inside another one, because the gate has to
// be this check's own: a repair that has already run for its own reason skips
// everything added to it afterwards.
//
// Why it matters for an upgrade rather than only a new project: an undeclared
// key is not merely absent. settings.String answers "" for it, and
// Setting.EnvOverride is only consulted for a key something declared, so
// APP_CURRENCY did nothing either. Without this, an upgraded project had no way
// at all to say what it bills in, and its imports kept falling back to the
// literal (grit#322).
//
// defaults.go is the developer's file: they are invited to add their own
// settings beside the ones it ships with. So the declaration is INSERTED, the
// rest of the file is left exactly as it is, and a file whose RegisterDefaults
// cannot be found is skipped with a note rather than guessed at.
func repairSettingsCurrency(root string, opts Options) error {
	defaults := filepath.Join(opts.APIRoot(root), "internal", "settings", "defaults.go")
	if !fileExists(defaults) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, defaults, repairSettingsCurrencySource)
}

func repairSettingsCurrencySource(src string) (string, []string, []string) {
	if strings.Contains(src, `"app.currency"`) {
		return src, nil, nil
	}
	const anchor = "func RegisterDefaults() {\n"
	if strings.Count(src, anchor) != 1 {
		return src, nil, []string{"internal/settings/defaults.go does not declare app.currency, and " +
			"RegisterDefaults is not where it was: add the declaration by hand, or every CSV " +
			"import of an amount with no currency column will keep reading USD"}
	}
	out := strings.Replace(src, anchor, anchor+SettingsCurrencyDefine+"\n", 1)
	return out, []string{"app.currency is declared, so an amount with no currency column takes " +
		"the project's own (System > Settings > General, or APP_CURRENCY)"}, nil
}
