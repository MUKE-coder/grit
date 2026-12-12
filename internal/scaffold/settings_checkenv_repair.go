package scaffold

import (
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// SettingsCheckEnvBlock is the boot-time validation of every environment
// override, as routes.go calls it.
//
// Shared between the routes template and the repair below, so an upgraded
// project and a new one check the same thing in the same words.
const SettingsCheckEnvBlock = `	// Every environment override, checked against its own declaration.
	//
	// Nothing else looks at these values. Parse runs when a setting is written
	// through the API, and an environment variable is never written, so
	// APP_CURRENCY=UGS used to reach money.Exponent, come back 2 because UGS
	// is not a code it knows, and store every amount a hundred times too
	// large with nothing in any log (grit#325).
	//
	// Reported, not fatal: the declaration may be stricter than the
	// operator's reality, and refusing to boot over a currency code is a
	// worse outage than a wrong one.
	for _, problem := range settings.CheckEnv() {
		log.Printf("settings: ignoring an environment override that its own declaration rejects: %v", problem)
	}
`

// repairSettingsCheckEnv makes an existing project check its environment
// overrides at boot.
//
// Its own pass with its own gate. The registry and the store travel on upgrade
// now, so an upgraded project HAS settings.CheckEnv the moment it is written;
// what it does not have is a call to it, because routes.go is the project's
// own file and is only ever edited surgically.
//
// Anchored after settings.RegisterDefaults rather than before settings.Init,
// which is where it would read just as correctly: two repairs cannot both
// insert at one marker, and the AI usage recorder already owns
// "settings.Init(db)". Separate markers, no ordering to get wrong.
func repairSettingsCheckEnv(root string, opts Options) error {
	routes := filepath.Join(opts.APIRoot(root), "internal", "routes", "routes.go")
	if !fileExists(routes) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, routes, repairSettingsCheckEnvSource)
}

func repairSettingsCheckEnvSource(src string) (string, []string, []string) {
	if strings.Contains(src, "settings.CheckEnv()") {
		return src, nil, nil
	}
	const anchor = "\tsettings.RegisterDefaults()\n"
	if strings.Count(src, anchor) != 1 {
		return src, nil, []string{"routes.go has no settings.RegisterDefaults() to anchor on, " +
			"so nothing checks the environment overrides at boot: a typo in APP_CURRENCY " +
			"stays a silent change of the scale money is stored at"}
	}
	// log.Printf is the house style in this file and the import is already
	// there for a dozen other warnings. Checked rather than assumed, because
	// adding a call to a package a file does not import is a build failure,
	// and this repair's own format.Source would not notice.
	if !strings.Contains(src, `"log"`) {
		return src, nil, []string{"routes.go does not import log, so the boot-time check of " +
			"environment overrides was left out rather than breaking the build"}
	}
	out := strings.Replace(src, anchor, anchor+SettingsCheckEnvBlock, 1)
	return out, []string{"every environment override is checked against its own declaration " +
		"at boot, so APP_CURRENCY=UGS is reported instead of silently meaning USD's scale"}, nil
}
