package scaffold

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// frameworkDeps are the libraries every generated API mounts, at the lowest
// version a project should run. grit upgrade raises a project below one and
// leaves one at or above it alone: it never downgrades.
//
// Nothing moved them before. grit upgrade rewrites framework files, not
// go.mod, so a project scaffolded on Sentinel v2.2.1 stayed there after the
// scaffold moved on, and v2.2.2 is a security release.
// FrameworkDep is one library every generated API mounts, with the lowest
// version a project should run and why that version.
type FrameworkDep struct {
	Path, Floor, Why string
}

// FrameworkDepFloors returns those libraries, for a caller that reports on
// them rather than changes them: grit doctor names a project left behind.
func FrameworkDepFloors() []FrameworkDep { return frameworkDeps }

var frameworkDeps = []FrameworkDep{
	{"github.com/MUKE-coder/sentinel/v2", "v2.8.0",
		"the env-file probes a scanner actually sends are detected again (/sendgrid.env and /laravel.env stopped matching in v2.4.0, and prefixed names are most of what a scanner asks for), and AutoBlock bars an address on what it has done to this application rather than on a reputation feed, which is what stops a scanner nobody has reported yet. Earlier, in v2.7.0: a sign-in lockout bars the (address, account) pair rather than the address, so one person's mistakes behind an office or carrier NAT no longer lock out everybody sharing that egress; the CAPTCHA tier is no longer configured when no provider exists; MySQL is a real storage driver rather than a silent fall-through"},
	{"github.com/MUKE-coder/gorm-studio", "v1.1.1",
		"a table in TablePolicy.Hidden is refused by the raw SQL editor too, and a crafted XLSX import returns an error instead of panicking the request"},
	{"github.com/MUKE-coder/pulse", "v1.5.1",
		"the N+1 table names the file and line that issued the query rather than hiding it in a CSV export, the flame graph defaults to real CPU time instead of goroutine stacks (where a parked connection counted on every tick and the hot code was a sliver), and a registered load-test run carries a CPU profile of its own window, which is what `grit generate perf` now records. Earlier, in v1.3.0: an idle process stopped carrying ~38MB of ring buffers reserved at startup, and per-route baselines tell a route that got slower from one that was always slow"},
	// Six advisories against the XLSX reader, all reachable from the import
	// endpoint. For months there was no tag carrying them, so this floor was a
	// pseudo-version; v2.11.1 was cut on 2 November and is the first release
	// above all six.
	//
	// The sixth is the reason the pseudo-version was not enough.
	// GHSA-fq3v-74gv-27gm (CVE-2026-107223) was published on 7 October, four
	// days after the commit this was pinned at, and it is NOT in the Go
	// vulnerability database, so govulncheck never said a word about it. Trivy
	// reads the GitHub advisory database and reported it every night. Two
	// scanners, two databases, and the second one is the only reason this was
	// found: check both before calling a dependency clean.
	//
	// They arrive in ones and twos, so this is worth re-checking rather than
	// assuming settled: the 30 September pin was correct for four of them, a
	// fifth was published against it three days later, and a sixth four days
	// after that.
	{"github.com/xuri/excelize/v2", "v2.11.1",
		"GO-2026-6684, 6685, 6688, 6689, 6695 and GHSA-fq3v-74gv-27gm: a crafted workbook panics the request or exhausts memory through unbounded CFB stream allocation or an unbounded <col max> attribute, and every one of them is reachable from the spreadsheet import"},
	{"golang.org/x/crypto", "v0.57.0", "govulncheck flags releases before v0.56.0"},
	// The toolchain half of GO-2026-7051 and -7052 is go1.26.12, which
	// repairGoToolchain raises. This is the other half: x/net vendors its own
	// x/net/idna and x/net/http2, so the standard library fix does not reach
	// them. The scaffold pin alone would have left every existing project on
	// v0.62.0, which is the gap that made this a floor rather than a template
	// edit.
	{"golang.org/x/net", XNetVersion,
		"GO-2026-7051 and GO-2026-7052: excessive CPU in IDNA processing and in ReverseProxy trailer forwarding, both reachable from a generated API's own server, and both carried by this module independently of the Go release"},
	{"filippo.io/edwards25519", "v1.2.0", "govulncheck flags releases before v1.1.1"},
	{"github.com/gorilla/mux", "v1.8.1", "goth's gothic links it in and still asks for v1.6.2, from 2018"},
	// Published on 2026-11-24, all four reachable from a generated project, and
	// none of them raised by anything that was already here. otel is in
	// frameworkRequires, which only ADDS a module a project lacks, so a project
	// that already had it stayed on v1.45.0; saml and websocket were in neither
	// list. The scaffold moving is half a fix: an existing project needs a floor.
	{"go.opentelemetry.io/otel", "v1.47.0",
		"GO-2026-6975: reachable from internal/tracing's middleware through trace.autoSpan.SetAttributes"},
	{"go.opentelemetry.io/otel/sdk", "v1.47.0", "GO-2026-6974, the same defect in the SDK's span implementation"},
	{"go.opentelemetry.io/otel/trace", "v1.47.0", "GO-2026-6974, the same defect in the span API"},
	{"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp", "v1.47.0",
		"moves with the other three: the otel modules are released as a set and mixing versions across it is not supported"},
	{"github.com/crewjam/saml", "v0.5.2",
		"GO-2026-6909: a nil-pointer panic in validateAssertion and a namespace-blind Subject.NameID, reachable from POST /auth/saml/:slug/acs. This is the advisory that was marked Fixed in: N/A for months and that MODULE_SSO defaulting to false was a mitigation for; v0.5.2 is the first release that fixes it"},
	// A pre-release floor, which versionLess handles in both directions: v1.5.3
	// is below it on the patch number, and a future tagged v1.5.4 sorts ABOVE a
	// pre-release of itself, so this never downgrades somebody who got there
	// first. Replace it with v1.5.4 when upstream cuts the tag.
	// Present indirectly on most projects already, at the 2019 pseudo-version
	// goth pulls in, so this needs a floor and not only a requirement:
	// addFrameworkRequires skips a module go.mod already names, indirect or
	// not, which would leave internal/pace compiling against x/time/rate as it
	// was seven years ago.
	{"golang.org/x/time", "v0.16.0",
		"golang.org/x/time/rate, which internal/pace uses to pace outbound calls to a provider's own limit (grit#333); goth's indirect requirement is from 2019"},
	{"github.com/gorilla/websocket", "v1.5.4-0.20240701034025-d67f41855da4",
		"GO-2026-6278: the WebSocket mask key came from math/rand, reintroduced in v1.5.3 and fixed upstream on master without a release, so the advisory's own fixed version is this commit"},
}

// frameworkRequires are modules a framework-owned file imports, which an
// upgrade therefore has to put in go.mod.
//
// Separate from frameworkDeps because the two answer different questions. A
// floor says "if you have this, do not run it below this version", and adding
// one a project never had would pull in a library it does not use. A
// requirement says "a file this upgrade just wrote imports this", and leaving
// it out produces a project that does not compile.
//
// NeededBy is the file, relative to the API root, whose presence means the
// module is wanted. Checked rather than assumed, so a shape that does not get
// that file does not get the dependency either.
var frameworkRequires = []struct {
	Path, Version, NeededBy, Why string
}{
	{"go.opentelemetry.io/otel", "v1.47.0", "internal/tracing/tracing.go",
		"internal/tracing imports it; inert until OTEL_EXPORTER_OTLP_ENDPOINT is set"},
	{"go.opentelemetry.io/otel/sdk", "v1.47.0", "internal/tracing/tracing.go", "the tracer provider"},
	{"go.opentelemetry.io/otel/trace", "v1.47.0", "internal/tracing/tracing.go", "the span API"},
	{"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp", "v1.47.0",
		"internal/tracing/tracing.go", "the OTLP/HTTP exporter"},
	{"golang.org/x/time", "v0.16.0", "internal/pace/pace.go",
		"golang.org/x/time/rate, which internal/pace paces outbound calls with"},
}

// addFrameworkRequires puts a module in go.mod when the framework file that
// imports it is present and the module is not.
func addFrameworkRequires(apiRoot string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(apiRoot, "go.mod"))
	if err != nil {
		return nil, nil // no go.mod, so no API to add to
	}

	var specs, added []string
	for _, r := range frameworkRequires {
		if _, err := os.Stat(filepath.Join(apiRoot, r.NeededBy)); err != nil {
			continue // this project does not have the file that needs it
		}
		if regexp.MustCompile(`(?m)^\s*(?:require\s+)?` + regexp.QuoteMeta(r.Path) + `\s+v`).Match(data) {
			continue // already required, and raiseFrameworkDeps owns the version
		}
		specs = append(specs, r.Path+"@"+r.Version)
		added = append(added, fmt.Sprintf("%s %s: %s", r.Path, r.Version, r.Why))
	}
	if len(specs) == 0 {
		return nil, nil
	}
	if err := goGet(apiRoot, specs...); err != nil {
		return nil, fmt.Errorf("could not add %s, so run `go get %s` in %s: %v",
			strings.Join(specs, ", "), strings.Join(specs, " "), apiRoot, err)
	}
	return added, nil
}

// goGet runs go get in dir. A variable, so a test can see what would be fetched
// without the network.
var goGet = func(dir string, specs ...string) error {
	cmd := exec.Command("go", append([]string{"get"}, specs...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// raiseFrameworkDeps raises every framework library in apiRoot's go.mod that
// is below its floor, and describes each one it raised.
func raiseFrameworkDeps(apiRoot string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(apiRoot, "go.mod"))
	if err != nil {
		return nil, nil // no go.mod, so no API to raise
	}
	var specs, raised []string
	for _, d := range frameworkDeps {
		m := regexp.MustCompile(`(?m)^\s*(?:require\s+)?` + regexp.QuoteMeta(d.Path) + `\s+(v\S+)`).FindSubmatch(data)
		if m == nil {
			continue // not a dependency of this project
		}
		current := string(m[1])
		if !versionLess(current, d.Floor) {
			continue
		}
		specs = append(specs, d.Path+"@"+d.Floor)
		raised = append(raised, fmt.Sprintf("%s %s → %s: %s", d.Path, current, d.Floor, d.Why))
	}
	if len(specs) == 0 {
		return nil, nil
	}
	if err := goGet(apiRoot, specs...); err != nil {
		// Name what is lost, not just what failed. The upgrade carries on after
		// this warning, and framework-owned files have already been written on
		// the assumption that the floor was reached: the Pulse mount stopped
		// disabling request-body capture once v1.2.0 made it safe, so a project
		// left on v1.0.0 by a failed raise truncates every upload again.
		return nil, fmt.Errorf("could not raise %s, so run `go get %s` in %s and do it before the next deploy, because this upgrade has already written code that expects those versions (%s): %v",
			strings.Join(specs, ", "), strings.Join(specs, " "), apiRoot, strings.Join(raised, "; "), err)
	}
	return raised, nil
}

// VersionBelow reports whether current is lower than floor, by the same rule
// grit upgrade raises a dependency by. Exported for grit doctor, which reports
// on the same floors without changing anything.
func VersionBelow(current, floor string) bool { return versionLess(current, floor) }

// versionLess reports whether semantic version a is lower than b. As much of
// semver as go.mod needs: numbers compare as numbers, and a pre-release sorts
// below its release, which puts a pseudo-version such as
// v0.0.0-20260529025319-478cdfa8ce5f below every tagged release.
func versionLess(a, b string) bool {
	an, ap := splitVersion(a)
	bn, bp := splitVersion(b)
	for i := range an {
		if an[i] != bn[i] {
			return an[i] < bn[i]
		}
	}
	switch {
	case ap != "" && bp == "":
		return true
	case ap == "" && bp != "":
		return false
	}
	return ap < bp
}

// splitVersion returns the three numbers of a version and its pre-release, if
// any. Build metadata such as +incompatible is dropped.
func splitVersion(v string) ([3]int, string) {
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	pre := ""
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v, pre = v[:i], v[i+1:]
	}
	var n [3]int
	for i, part := range strings.SplitN(v, ".", 3) {
		n[i], _ = strconv.Atoi(part)
	}
	return n, pre
}
