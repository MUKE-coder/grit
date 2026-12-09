package scaffold

import (
	"path/filepath"
)

// ─── The variants editor, on a project that already has it ──────────────────
//
// `grit add variants` writes five admin files and says, in its own comment,
// that rerunning the command after an upgrade is how you get the improved
// editor. Nobody reruns a command they have already run. So a fix to the
// matrix or the option library reached new installations of the add-on and
// no existing one, and examples/commerce still passed `refreshKeys` to a
// PageHeader that stopped accepting it: a type error in a committed example,
// invisible because nothing type-checked a generated admin.
//
// Refreshed on upgrade, like every other framework-owned admin file, and only
// where the add-on is already installed: the marker is the hooks file, which
// nothing else writes.

// refreshVariantsAdmin rewrites the variants editor in a project that has it.
func refreshVariantsAdmin(root string, opts Options) int {
	adminRoot := filepath.Join(root, "apps", "admin")
	if !dirExists(adminRoot) {
		adminRoot = filepath.Join(root, "admin")
	}

	// The add-on's own hooks file. Absent means the project never ran
	// `grit add variants`, and writing half an editor into it would be worse
	// than leaving it alone.
	if !fileExists(filepath.Join(adminRoot, "hooks", "use-variants.ts")) {
		return 0
	}

	files := map[string]string{
		filepath.Join(adminRoot, "hooks", "use-variants.ts"):                     AdminVariantHooksTS(),
		filepath.Join(adminRoot, "components", "variants", "variant-matrix.tsx"): AdminVariantMatrixTSX(),
		filepath.Join(adminRoot, "components", "variants", "option-library.tsx"): AdminOptionLibraryTSX(),
		filepath.Join(adminRoot, "resources", "options", "options.ts"):           AdminOptionsResourceTS(),
	}
	// The page only belongs to the Next admin; the TanStack one routes
	// differently and `grit add variants` says so rather than writing a file
	// that will never load.
	if dirExists(filepath.Join(adminRoot, "app")) {
		files[filepath.Join(adminRoot, "app", "(dashboard)", "resources", "options", "page.tsx")] = AdminOptionsPageTSX()
	}

	written := 0
	for path, body := range files {
		if !fileExists(path) {
			continue
		}
		// writeFile is manifest-guarded, so an editor somebody has changed is
		// reported as a conflict rather than overwritten.
		if err := writeFile(path, body); err == nil {
			written++
		}
	}
	return written
}
