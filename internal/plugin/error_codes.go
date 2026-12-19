package plugin

import (
	"fmt"
	"os"

	"github.com/fatih/color"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// RefreshErrorCodes regenerates the project's error-code files after a plugin
// lands.
//
// A plugin can answer with a framework error code the project has never heard
// of. internal/respond/codes.go is generated from Grit's catalogue as it stood
// when the project was last scaffolded or synced, so a code added to the
// catalogue since then is not in it, and a plugin file referring to the
// constant does not compile.
//
// That is not hypothetical: the stripe plugin's entitlement gate answers with
// respond.CodePlanFeatureRequired, which arrived in v3.640.0. On a project made
// before that, `grit plugin update stripe` wrote internal/billing/gate.go and
// left the project unable to build, reporting success. The plugin was correct,
// the project was correct, and the pair was broken.
//
// Cheap and idempotent: both files are derived entirely from the catalogue plus
// the project's own .grit/error-codes.yaml, which is exactly what `grit sync`
// already writes. Quiet when nothing changed, which is the ordinary case.
//
// A warning rather than an error. A plugin that installed correctly should not
// be reported as having failed because a YAML file beside it is malformed, and
// the install has already happened by the time this runs.
func RefreshErrorCodes(root string) {
	before := readIfPresent(scaffold.ErrorCodesGoPath(root))

	if _, err := scaffold.WriteErrorCodeFiles(root); err != nil {
		fmt.Printf("  %s could not regenerate the error codes: %v\n", color.YellowString("⚠"), err)
		fmt.Println("    Run `grit sync` once that is fixed, or a plugin answering with a new")
		fmt.Println("    code will not compile.")
		return
	}

	if after := readIfPresent(scaffold.ErrorCodesGoPath(root)); after != before {
		fmt.Printf("  %s error codes regenerated: a plugin answers with one this project did not have\n",
			color.GreenString("✓"))
	}
}

func readIfPresent(path string) string {
	body, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(body)
}
