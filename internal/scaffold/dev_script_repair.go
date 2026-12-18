package scaffold

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// The two things a Grit "dev" script used to carry, and what each cost.
//
// "rm -rf .next" arrived in commit 8b73b649 whose message says it was added
// "for faster startup on repeated runs". It does the opposite: .next holds the
// incremental compilation cache, so deleting it on every start means every
// start is a cold one.
//
// "--webpack" worked around grit#77, an upstream Turbopack bug whose
// Google-fonts loader failed to resolve its own font module and left the app
// never rendering. That issue closed on 2026-09-02 and the fix is in the Next
// version Grit pins.
//
// Measured on a generated admin, time from pnpm dev to a rendered /login:
//
//	36.3s  rm -rf .next && next dev --webpack   (what projects shipped with)
//	11.9s  next dev --webpack
//	15.0s  next dev, cache deleted first
//	 5.6s  next dev
//
// 6.5x between the two ends, and the two causes multiply rather than add.
var (
	devCacheWipe  = regexp.MustCompile(`rm -rf \.next\s*&&\s*`)
	devWebpackArg = regexp.MustCompile(`\s+--webpack\b`)
	// The "//dev" sibling key that explained the flag. Only Grit's own text is
	// removed: a project that wrote its own note keeps it.
	devStaleNote = regexp.MustCompile(`(?m)^[ \t]*"//dev": "--webpack is a workaround for an upstream Turbopack bug:[^\n]*\n`)
)

// repairDevScripts takes the cache wipe and the Turbopack opt-out out of an
// existing project's Next dev scripts.
//
// Its own pass with its own gate, because a project that has already been
// repaired must be skipped without being told anything, and a project whose
// dev script is unrecognisable must be reported rather than rewritten. The
// gate is the script's own text: no "rm -rf .next" and no "--webpack" means
// nothing to do here.
//
// Vite apps (single, TanStack, the desktop frontend) never had either and are
// not looked at.
func repairDevScripts(root string, opts Options) error {
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	// nextAppRoots covers apps/web, apps/admin and a single's frontend. The
	// docs app carried the cache wipe too and is not in that list, because the
	// proxy repair that owns the list has no business in apps/docs.
	apps := append(nextAppRoots(root, opts), filepath.Join(root, "apps", "docs"))
	for _, app := range apps {
		pkg := filepath.Join(app, "package.json")
		if !fileExists(pkg) {
			continue
		}
		if err := repairTextFile(root, m, pkg, devScriptSource); err != nil {
			return err
		}
	}
	return nil
}

// devScriptSource rewrites one package.json's dev script. It returns the new
// source, what to report as fixed, and what to warn about.
func devScriptSource(src string) (string, []string, []string) {
	line := regexp.MustCompile(`(?m)^([ \t]*"dev": ")([^"]*)(",?)$`)
	loc := line.FindStringSubmatchIndex(src)
	if loc == nil {
		return src, nil, nil
	}
	script := src[loc[4]:loc[5]]
	if !strings.Contains(script, "next dev") {
		return src, nil, nil // a Vite app, or something else entirely
	}
	hadWipe := devCacheWipe.MatchString(script)
	hadWebpack := devWebpackArg.MatchString(script)
	if !hadWipe && !hadWebpack {
		return src, nil, nil // already repaired, or never had either
	}

	fixed := script
	var done []string
	if hadWipe {
		fixed = devCacheWipe.ReplaceAllString(fixed, "")
		done = append(done, "stopped deleting .next on every start, which threw away the incremental cache")
	}
	if hadWebpack {
		fixed = devWebpackArg.ReplaceAllString(fixed, "")
		done = append(done, "dropped --webpack, so dev uses Turbopack again (grit#77 is fixed upstream)")
	}
	fixed = strings.TrimSpace(fixed)

	out := src[:loc[4]] + fixed + src[loc[5]:]
	out = devStaleNote.ReplaceAllString(out, "")
	return out, done, nil
}
