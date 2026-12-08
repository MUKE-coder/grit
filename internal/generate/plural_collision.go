package generate

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// checkPluralCollisions refuses a resource whose plural another resource
// already owns.
//
// The plural is not a cosmetic detail. It is the table, the route segment, the
// permission string and the stem of the identifiers the generator emits, so
// two resources with one plural declare CreateLeaves twice, registerLeaves
// twice and `case "leaves"` twice, and the project stops compiling in three
// files the developer has never opened:
//
//	internal/factory/leave.go:45:   CreateLeaves redeclared in this block
//	internal/policies/leave.go:17:  registerLeaves redeclared in this block
//	internal/services/resource_stats_dispatch.go:66: duplicate case "leaves"
//
// With a frontend it is worse, because PluralKebab is also the admin resource
// directory, the use-<plural>.ts hook filename and the Expo route directory,
// so the second resource writes over the first one's screens.
//
// Neither existing guard can see it. reservedModels keys on the singular, and
// checkFileCollisions keys on file paths, which are built from the singular
// and so stay distinct; it also skips another resource's files on purpose,
// saying that is "a different mistake with a different message". This is that
// message.
//
// Found by an oracle over MakeNames rather than by reading: of 139 realistic
// resource names, ten plurals are claimed by two names each, and seven of
// those pairs are ordinary English, including Leaf and Leave, Life and Live,
// and Belief and Believe. The -ves list and the default -s rule meet at
// stem+ves from three directions, so fixing the plurals does not remove the
// collision and this guard is needed either way.
func (g *Generator) checkPluralCollisions(names Names) error {
	m, err := manifest.Load(g.Root)
	if err != nil || len(m.Files) == 0 {
		// No manifest means a project from before v3.147.0. Nothing to check
		// against, and refusing to generate would be worse than the risk.
		return nil
	}

	mine := "resource:" + names.Pascal

	// One entry per resource, from the generator string the manifest already
	// records. Reading the models directory instead would miss a resource
	// whose model lives somewhere else and would need its own parser.
	existing := map[string]bool{}
	for _, entry := range m.Files {
		if !strings.HasPrefix(entry.Generator, "resource:") || entry.Generator == mine {
			continue
		}
		existing[strings.TrimPrefix(entry.Generator, "resource:")] = true
	}

	var clashes []string
	for pascal := range existing {
		if MakeNames(pascal).PluralSnake == names.PluralSnake {
			clashes = append(clashes, pascal)
		}
	}
	if len(clashes) == 0 {
		return nil
	}
	sort.Strings(clashes)

	quoted := make([]string, 0, len(clashes))
	for _, clash := range clashes {
		quoted = append(quoted, fmt.Sprintf("%q", clash))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%q and %s both become %q.\n\n",
		names.Pascal, humanList(quoted), names.PluralSnake)
	b.WriteString("The plural is the table name, the route segment, the permission string\n")
	b.WriteString("and the stem of the generated identifiers, so both resources would\n")
	b.WriteString("declare the same functions and the build would fail in files this\n")
	b.WriteString("command never mentions.\n\n")
	b.WriteString("Pick a name with a different plural:\n\n")
	fmt.Fprintf(&b, "  grit generate resource %s --fields \"...\"\n\n", suggestAlternative(names.Pascal))
	b.WriteString("Or rename the existing one first with `grit remove resource` and a new\n")
	b.WriteString("`grit generate resource`. --force generates anyway, and the build breaks.")
	return fmt.Errorf("%s", b.String())
}

// humanList is factory.go's, which already renders "A", "A and B" and
// "A, B and C". The quoting is added at the call site rather than there,
// because its other callers want names without quotes.
