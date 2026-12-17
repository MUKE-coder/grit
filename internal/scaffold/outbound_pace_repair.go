package scaffold

import (
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// The outbound pace limiter, delivered to a project that already exists
// (grit#333).
//
// The package itself needs no repair: writePaceFiles creates internal/pace,
// and the two packages that use it, internal/mail and internal/ai, are
// rewritten wholesale by the upgrade. What is left is the one thing an upgrade
// cannot rewrite, because it is the project's own file: .env.example, where
// the four keys have to be written down or nobody knows the feature exists.
//
// Its own pass with its own gate rather than a branch inside the mail repair,
// because that repair returns early on several projects (an edited mailer.go,
// a config without MailConfig) and a check inside it would reach new projects
// only.
func repairOutboundPace(root string, opts Options) error {
	env := filepath.Join(root, ".env.example")
	if !fileExists(env) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairTextFile(root, m, env, repairEnvPaceSource)
}

// envPaceAnchor is the line the block goes before. The two-factor header is
// the first thing after the AI keys in both .env.example shapes, and it is
// also the anchor the AI block itself is written against, so a project whose
// AI block somebody rearranged still lands the pacing keys in a sensible
// place rather than nowhere.
const envPaceAnchor = "# ─── Two-factor authentication"

const envPaceBlock = `# ─── Outbound pacing ──────────────────────────────────────────────────
# MAIL_RPS=
# MAIL_BURST=
# AI_GATEWAY_RPS=
# AI_GATEWAY_BURST=

`

func repairEnvPaceSource(src string) (string, []string, []string) {
	if strings.Contains(src, "MAIL_RPS") {
		return src, nil, nil
	}
	// Anchored on a line of its own, counted rather than found, because a
	// header that appears twice means somebody has restructured the file and
	// inserting before the first of the two puts the block somewhere nobody
	// expects.
	if strings.Count(src, "\n"+envPaceAnchor) != 1 {
		return src, nil, []string{
			"the .env.example sections are not the ones Grit wrote, so the outbound pacing keys were not added: see a new project's .env.example for MAIL_RPS and AI_GATEWAY_RPS",
		}
	}
	out := strings.Replace(src, "\n"+envPaceAnchor, "\n"+envPaceBlock+envPaceAnchor, 1)
	return out, []string{"documents MAIL_RPS, MAIL_BURST, AI_GATEWAY_RPS and AI_GATEWAY_BURST"}, nil
}
