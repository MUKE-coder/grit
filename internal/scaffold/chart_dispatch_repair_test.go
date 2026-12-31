package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// generateSource reads a file from internal/generate as text.
//
// This package cannot import internal/generate: generate imports scaffold, so
// the dependency only goes one way. Reading the source is what is left, and it
// is enough for the one thing these guards need to know, which is which files
// each side names.
func generateSource(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "generate", name))
	if err != nil {
		t.Fatalf("reading internal/generate/%s: %v", name, err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

var dispatchFileRe = regexp.MustCompile(`"(\w+_dispatch\.go)"`)

func dispatchFilesNamedIn(src string) []string {
	seen := map[string]bool{}
	for _, m := range dispatchFileRe.FindAllStringSubmatch(src, -1) {
		seen[m[1]] = true
	}
	var out []string
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Generation and removal name the same dispatch files.
//
// This is the guard grit#348 needed and did not have. A test per side passes
// while the pair is broken: removal already took the chart case out, so a test
// of removal was green, and generation never put one in, so a test of
// generation was green about the file it did write. Only reading both sources
// in one test can see that one list is shorter than the other.
//
// It fails in both directions on purpose. An injection with no removal leaves a
// `case` arm referencing a deleted model, which does not compile. A removal
// with no injection leaves a feature that silently does nothing, which is
// worse, because it compiles and ships.
func TestGenerationAndRemovalNameTheSameDispatchFiles(t *testing.T) {
	inject := dispatchFilesNamedIn(generateSource(t, "inject.go"))
	remove := dispatchFilesNamedIn(generateSource(t, "remove.go"))

	if len(inject) < 3 {
		t.Fatalf("found %d dispatch files named in inject.go (%v), expected at least "+
			"form_share, resource_stats and chart: this test is reading the wrong "+
			"file or the paths are built differently now", len(inject), inject)
	}
	if strings.Join(inject, ",") != strings.Join(remove, ",") {
		t.Errorf("grit generate resource writes to %v and grit remove resource reads %v.\n"+
			"Every dispatch switch a resource is injected into has to be one it is "+
			"removed from, and the other way round: an injection with no removal "+
			"leaves a case arm for a deleted model, and a removal with no injection "+
			"is a feature that compiles and does nothing (grit#348).", inject, remove)
	}
}

// The chart case is injected at all, and against the marker that exists.
func TestTheGeneratorInjectsTheChartDispatchCase(t *testing.T) {
	src := generateSource(t, "inject.go")

	if !strings.Contains(src, `injectBefore(chartFile, "// grit:resource-stats:dispatch", chartCase)`) {
		t.Error("inject.go no longer injects a case into chart_dispatch.go, so every " +
			"generated resource's Insights panel answers CHART_FAILED (grit#348)")
	}
	if !strings.Contains(src, "return reflectiveChart(db, &models.%s{}, params)") {
		t.Error("the injected chart case no longer calls reflectiveChart, which is the " +
			"only function ComputeChart dispatches to")
	}

	// The marker the injection aims at has to be in the file it aims at.
	// Built rather than spelled, so this does not match the sentence above.
	marker := "// grit:resource-stats" + ":dispatch"
	if !strings.Contains(chartDispatchGo(), marker) {
		t.Error("the chart service template has no marker for the generator to inject above")
	}
}

// The repair reads exactly what the generator writes.
//
// The repair finds registered resources by matching the stats case as a
// two-line pair. If the generator ever emits that pair differently the repair
// matches nothing, finds no gap, and prints nothing: a pass that rewrites
// nothing looks identical to a project that was already correct.
func TestTheRepairReadsWhatTheGeneratorWrites(t *testing.T) {
	src := generateSource(t, "inject.go")

	const emitted = "	case %q:\n		return reflectiveResourceStats(db, resourceName, &models.%s{}, filter)\n"
	if !strings.Contains(src, emitted) {
		t.Fatal("inject.go no longer emits the stats case in the shape " +
			"statsDispatchCaseRe matches, so repairChartDispatch will silently find " +
			"nothing to backfill")
	}

	// And prove the regexp matches a rendered one, not just that the format
	// string is present.
	rendered := "\tcase \"invoices\":\n\t\treturn reflectiveResourceStats(db, resourceName, &models.Invoice{}, filter)\n"
	got := statsDispatchCaseRe.FindAllStringSubmatch(rendered, -1)
	if len(got) != 1 || got[0][1] != "invoices" || got[0][2] != "Invoice" {
		t.Fatalf("statsDispatchCaseRe read %v out of a real generated case, want invoices/Invoice", got)
	}
}

// statsWith returns the stats template with cases appended, the way
// injectBefore would leave it.
func statsWith(t *testing.T, resources map[string]string) string {
	t.Helper()
	src := chartOrStatsWithCases(t, resourceStatsDispatchGo(), resources,
		"\tcase %q:\n\t\treturn reflectiveResourceStats(db, resourceName, &models.%s{}, filter)\n")
	return src
}

func chartOrStatsWithCases(t *testing.T, src string, resources map[string]string, format string) string {
	t.Helper()
	marker := "// grit:resource-stats" + ":dispatch"
	at := strings.Index(src, marker)
	if at < 0 {
		t.Fatal("the template has no marker, so this helper cannot build a fixture")
	}
	lineStart := strings.LastIndex(src[:at], "\n") + 1
	var add strings.Builder
	keys := make([]string, 0, len(resources))
	for k := range resources {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, plural := range keys {
		add.WriteString(strings.ReplaceAll(
			strings.Replace(format, "%q", "\""+plural+"\"", 1),
			"%s", resources[plural]))
	}
	return src[:lineStart] + add.String() + src[lineStart:]
}

// The repair backfills a resource the stats switch knows about.
//
// Built from the real templates rather than a hand-written fixture, so it
// tests the shape a project actually has.
func TestTheRepairBackfillsAMissingChartCase(t *testing.T) {
	stats := statsWith(t, map[string]string{"invoices": "Invoice"})
	registered := statsDispatchCaseRe.FindAllStringSubmatch(stats, -1)

	// The precondition: users and blogs come from the template and invoices
	// from the fixture. Without all three the test proves nothing.
	if len(registered) != 3 {
		t.Fatalf("read %d registered resources out of the stats switch, want 3 "+
			"(users and blogs from the template, invoices from the fixture)", len(registered))
	}

	chart := chartDispatchGo()
	if strings.Contains(chart, "\tcase \"invoices\":\n") {
		t.Fatal("the chart template already has an invoices case, so this test cannot fail")
	}

	out, fixed, warnings := repairChartDispatchSource(chart, registered)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(fixed) != 1 || !strings.Contains(fixed[0], "invoices") {
		t.Fatalf("the repair reported %v, want one line naming invoices", fixed)
	}
	if !strings.Contains(out, "\tcase \"invoices\":\n\t\treturn reflectiveChart(db, &models.Invoice{}, params)\n") {
		t.Error("the invoices case is not in the repaired chart switch")
	}

	// It lands above the marker, inside ComputeChart, and not in the preset
	// switch further down.
	marker := "// grit:resource-stats" + ":dispatch"
	fn := strings.Index(out, "func ComputeChart(")
	added := strings.Index(out, "\tcase \"invoices\":")
	mk := strings.Index(out, marker)
	if !(fn < added && added < mk) {
		t.Errorf("the case landed outside ComputeChart's switch: ComputeChart at %d, "+
			"case at %d, marker at %d", fn, added, mk)
	}

	// users and blogs were already there and must not be duplicated.
	if n := strings.Count(out, "\tcase \"users\":"); n != 1 {
		t.Errorf("the users case appears %d times after the repair, want 1", n)
	}
}

// Running it twice changes nothing the second time.
func TestTheRepairIsIdempotent(t *testing.T) {
	stats := statsWith(t, map[string]string{"invoices": "Invoice", "tickets": "Ticket"})
	registered := statsDispatchCaseRe.FindAllStringSubmatch(stats, -1)

	once, fixed, _ := repairChartDispatchSource(chartDispatchGo(), registered)
	if len(fixed) == 0 {
		t.Fatal("the first pass reported nothing, so idempotence is not what is being tested")
	}
	twice, fixedAgain, warnings := repairChartDispatchSource(once, registered)
	if twice != once {
		t.Error("a second pass changed the file again")
	}
	if len(fixedAgain) != 0 || len(warnings) != 0 {
		t.Errorf("a second pass reported %v / %v, want silence", fixedAgain, warnings)
	}
}

// A preset arm is not a registered resource.
//
// reflectiveChart dispatches on the preset with its own switch, whose arms are
// `case "group_by":` at the same indentation. Reading the whole file for an
// existing case would let one of those answer for a resource of that name and
// leave the Insights panel dead, which is the exact failure this repair exists
// to end. The presence check reads the span between ComputeChart and the
// marker only.
func TestAPresetArmIsNotAResource(t *testing.T) {
	stats := statsWith(t, map[string]string{"group_by": "GroupBy"})
	registered := statsDispatchCaseRe.FindAllStringSubmatch(stats, -1)

	chart := chartDispatchGo()
	if !strings.Contains(chart, "\tcase \"group_by\":") {
		t.Fatal("the chart template has no group_by preset arm, so this test cannot fail")
	}

	out, fixed, _ := repairChartDispatchSource(chart, registered)
	if len(fixed) != 1 || !strings.Contains(fixed[0], "group_by") {
		t.Fatalf("the repair reported %v: a resource whose plural matches a preset name "+
			"was read as already registered", fixed)
	}
	if !strings.Contains(out, "return reflectiveChart(db, &models.GroupBy{}, params)") {
		t.Error("the resource case was not added")
	}
}

// An unrecognisable chart service is warned about, never rewritten.
func TestTheRepairLeavesAnUnrecognisableChartServiceAlone(t *testing.T) {
	stats := statsWith(t, map[string]string{"invoices": "Invoice"})
	registered := statsDispatchCaseRe.FindAllStringSubmatch(stats, -1)

	marker := "// grit:resource-stats" + ":dispatch"
	for name, src := range map[string]string{
		"no ComputeChart": strings.Replace(chartDispatchGo(), "func ComputeChart(", "func computeChartV2(", 1),
		"no marker":       strings.Replace(chartDispatchGo(), marker, "// charts go here", 1),
	} {
		out, fixed, warnings := repairChartDispatchSource(src, registered)
		if out != src {
			t.Errorf("%s: the repair rewrote a file it does not recognise", name)
		}
		if len(fixed) != 0 {
			t.Errorf("%s: the repair claimed %v", name, fixed)
		}
		if len(warnings) != 1 {
			t.Errorf("%s: got %d warnings, want exactly one saying why nothing was done",
				name, len(warnings))
		}
	}
}
