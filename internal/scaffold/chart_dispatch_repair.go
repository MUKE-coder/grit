package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// statsDispatchCaseRe reads a registered resource out of the resource-stats
// switch: the plural key and the model it dispatches to.
//
// The stats switch is the RECORD of what the generator registered, which is
// what makes this repair possible at all. There is no manifest entry, no
// lockfile and no list of generated resources to read; but every resource that
// went through `grit generate resource` left a case in that file, because that
// injection is the one that always worked.
//
// Matched as a two-line pair rather than on `case "x":` alone, because both
// dispatch files contain other switches: the stats file has a `case "7d":`
// range switch and the chart file has a `case "group_by":` preset switch. The
// pair cannot match either of those.
var statsDispatchCaseRe = regexp.MustCompile(
	`\tcase "([a-z0-9_]+)":\n\t\treturn reflectiveResourceStats\(db, resourceName, &models\.(\w+)\{\}, filter\)\n`)

// repairChartDispatch writes the chart case for every resource the stats
// switch knows about and the chart switch does not (grit#348).
//
// Its own pass with its own gate, deliberately. Folding this into one of the
// repairs that already edits internal/services would have reached new projects
// only: a check inside an existing repair runs after that repair's own gate,
// and the projects with this gap are exactly the ones that have run every
// earlier repair already.
//
// Reads one file and writes another, which is why it does not use
// repairSourceFile for both halves: the stats file is evidence and is never
// touched.
func repairChartDispatch(root string, opts Options) error {
	services := filepath.Join(opts.APIRoot(root), "internal", "services")
	statsPath := filepath.Join(services, "resource_stats_dispatch.go")
	chartPath := filepath.Join(services, "chart_dispatch.go")

	// A project can have one and not the other: the chart builder arrived
	// three releases after the stats service. Nothing to do either way.
	if !fileExists(statsPath) || !fileExists(chartPath) {
		return nil
	}

	raw, err := os.ReadFile(statsPath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", statsPath, err)
	}
	registered := statsDispatchCaseRe.FindAllStringSubmatch(
		strings.ReplaceAll(string(raw), "\r\n", "\n"), -1)
	if len(registered) == 0 {
		// Either nothing is registered, or ComputeResourceStats has been
		// rewritten past recognition. Saying nothing is right for the first
		// and honest for the second: there is no gap this repair can prove.
		return nil
	}

	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, chartPath, func(src string) (string, []string, []string) {
		return repairChartDispatchSource(src, registered)
	})
}

// repairChartDispatchSource adds the missing cases above the marker.
func repairChartDispatchSource(src string, registered [][]string) (string, []string, []string) {
	// Built rather than written as a literal, so this function cannot match
	// the sentence in its own comments that names the marker. A
	// strings.Contains over the spelled-out token finds the explanation and
	// reports the file as fine.
	marker := "// grit:resource-stats" + ":dispatch"

	const fn = "func ComputeChart("
	at := strings.Index(src, fn)
	if at < 0 {
		return src, nil, []string{"there is no ComputeChart to dispatch from, so the " +
			"grit#348 chart cases were left alone: a generated resource's Insights panel " +
			"will answer CHART_FAILED until a case returning reflectiveChart is added for it"}
	}
	mk := strings.Index(src[at:], marker)
	if mk < 0 {
		return src, nil, []string{"ComputeChart has no grit marker to inject above, so the " +
			"grit#348 chart cases were left alone: add the marker comment inside the switch " +
			"and run grit upgrade again"}
	}
	mk += at

	// Only the switch's own arms count as "already registered". The preset
	// switch further down the file has `case "group_by":` arms of its own, and
	// reading the whole file would let one of those answer for a resource.
	existing := src[at:mk]

	var cases, added []string
	for _, r := range registered {
		plural, model := r[1], r[2]
		if strings.Contains(existing, "\tcase \""+plural+"\":\n") {
			continue
		}
		cases = append(cases, fmt.Sprintf("\tcase %q:\n\t\treturn reflectiveChart(db, &models.%s{}, params)\n", plural, model))
		added = append(added, plural)
	}
	if len(cases) == 0 {
		return src, nil, nil
	}

	// Insert at the marker's own line start, so the cases land above the
	// comment rather than between it and the default arm.
	lineStart := strings.LastIndex(src[:mk], "\n") + 1
	out := src[:lineStart] + strings.Join(cases, "") + src[lineStart:]

	return out, []string{fmt.Sprintf(
		"registered %d resource(s) with the chart builder that the stats dashboard "+
			"already knew about, so their Insights panel answers with data instead of "+
			"CHART_FAILED (grit#348): %s", len(added), strings.Join(added, ", "))}, nil
}
