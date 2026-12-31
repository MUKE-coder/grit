package plugin

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/errorcodes"
)

// The entitlement gate is three files that have to agree with each other and
// with two things outside this package: the error codes it answers with, and
// the SQLite pool setting its in-transaction check depends on. A test per file
// passes while any of those pairs is broken.

func TestThePlanCarriesWhatARouteCanActOn(t *testing.T) {
	files := entitlementFiles(t)
	plan := mustFile(t, files, "apps/api/internal/models/plan.go")
	model := mustFile(t, files, "apps/api/internal/models/entitlement.go")

	// The column, and the gorm type tag without which a Valuer/Scanner field
	// runs anyway and comes back unset.
	if !strings.Contains(plan, "Entitlements Entitlements `gorm:\"type:json\"") {
		t.Error("Plan has no entitlements column, or it has no json type tag")
	}
	// Features stays. The two are not derived from each other and the comment
	// on the column says why; losing the prose list would empty every pricing
	// card in every project.
	if !strings.Contains(plan, "Features datatypes.JSONSlice[string]") {
		t.Error("Plan lost its Features prose list")
	}
	for _, want := range []string{
		"func On() Entitlement",
		"func Limit(n int64) Entitlement",
		"func Unlimited() Entitlement",
		"func (e Entitlements) Value()",
		"func (e *Entitlements) Scan(",
	} {
		if !strings.Contains(model, want) {
			t.Errorf("the entitlement model is missing %s", want)
		}
	}
	// Limit is a pointer so that a ceiling of zero is a real answer and
	// unlimited is a different one. An int64 cannot say both.
	if !strings.Contains(model, "Limit *int64 `json:\"limit,omitempty\"`") {
		t.Error("Entitlement.Limit is not a pointer, so a ceiling of zero and unlimited are the same value")
	}
}

func TestTheGateAnswersWithDeclaredErrorCodes(t *testing.T) {
	files := entitlementFiles(t)
	gate := mustFile(t, files, "apps/api/internal/billing/gate.go")

	// Every respond.Code literal in a project has to be in the catalogue, and
	// the generated project has a test of its own that fails otherwise. These
	// two are the gate's whole vocabulary.
	for _, want := range []string{
		"respond.CodePlanFeatureRequired",
		"respond.CodePlanLimitReached",
	} {
		if !strings.Contains(gate, want) {
			t.Errorf("the gate does not use %s", want)
		}
	}
	for _, code := range []string{"PLAN_FEATURE_REQUIRED", "PLAN_LIMIT_REACHED"} {
		if !codeIsDeclared(code) {
			t.Errorf("%s is not in the error-code catalogue, so every project's own code test fails", code)
		}
	}
	// A plan that never had the feature and a plan that has run out are two
	// different screens, and answering both with one code makes them one.
	if strings.Count(gate, "respond.CodePlanFeatureRequired") == 0 ||
		strings.Count(gate, "respond.CodePlanLimitReached") == 0 {
		t.Error("the two refusals have collapsed into one code")
	}
}

func TestTheCeilingIsHeldInsideTheTransactionAndNotOnlyAtTheDoor(t *testing.T) {
	files := entitlementFiles(t)
	gate := mustFile(t, files, "apps/api/internal/billing/gate.go")

	if !strings.Contains(gate, "func CheckRoom(") {
		t.Fatal("CheckRoom is gone, so RequireRoom is the only check and two requests can both pass it")
	}
	// It locks before it reads. Reading first and locking after is the bug the
	// lock exists to prevent, and it is invisible in a sequential test.
	lock := strings.Index(gate, "if err := lockScope(ctx, tx, sc); err != nil {")
	resolve := strings.Index(gate, "set, err := Resolve(ctx, tx, sc)")
	if lock < 0 || resolve < 0 {
		t.Fatal("CheckRoom no longer locks and resolves")
	}
	if lock > resolve {
		t.Error("CheckRoom reads the plan before it takes the lock, so the lock protects nothing")
	}
	// The three dialects, each with the answer that is right for it.
	for _, want := range []string{"pg_advisory_xact_lock", "clause.Locking{Strength: \"UPDATE\"}"} {
		if !strings.Contains(gate, want) {
			t.Errorf("lockScope is missing %s", want)
		}
	}
}

// TestSQLiteStillRunsOneWriteConnection is the pair the gate depends on.
//
// lockScope deliberately does nothing on SQLite, and that is only correct
// because internal/database pins a SQLite pool to one connection: every
// transaction then queues inside the process. If that ever changes, CheckRoom
// silently stops holding the ceiling on every SQLite project, and nothing in
// the billing package would say so.
func TestSQLiteStillRunsOneWriteConnection(t *testing.T) {
	files := entitlementFiles(t)
	gate := mustFile(t, files, "apps/api/internal/billing/gate.go")
	if !strings.Contains(gate, "SQLite has one writer at a time") {
		t.Error("the SQLite branch of lockScope no longer says why it does nothing")
	}
	if !databasePinsSQLiteToOneConnection() {
		t.Error("internal/database no longer pins SQLite to one connection, " +
			"so billing.CheckRoom cannot hold a ceiling on SQLite: give lockScope a real SQLite branch")
	}
}

func TestTheFrontendHookIsMarkedAsDisplayOnly(t *testing.T) {
	files := entitlementFiles(t)
	hook := mustFile(t, files, "apps/web/hooks/use-entitlement.ts")
	lib := mustFile(t, files, "apps/web/lib/entitlements.ts")

	// A hook that looks authoritative is how a gate gets left off the route.
	// Whitespace is flattened first: the claim is that the comment says this,
	// and where a formatter wraps the line is not the claim.
	if !strings.Contains(flatten(hook), "the API decides whether the action happens") {
		t.Error("the hook no longer says the API makes the decision")
	}
	if !strings.Contains(lib, "/api/entitlements") {
		t.Error("the lib does not call the entitlements route")
	}
	// Loading must read as not allowed, or a page flashes a button and then
	// takes it away.
	if !strings.Contains(hook, "found?.allowed ?? false") {
		t.Error("the hook no longer defaults to not allowed while loading")
	}
}

// The plugin version has to be past the release the gate shipped in.
//
// Compared rather than pinned to a string. A test asserting the exact current
// version fails on the next feature that moves it, which teaches whoever is
// shipping that one to edit the number in the test, and a guard people edit
// to make a release go through is not a guard.
func TestTheStripePluginVersionMovedForTheGate(t *testing.T) {
	p := stripePlugin()
	const gate = "1.5.0" // entitlements
	if semverLess(p.Version, gate) {
		t.Errorf("version %q is below %s, so grit plugin update will not offer the entitlement files", p.Version, gate)
	}
}

// semverLess compares two plain MAJOR.MINOR.PATCH strings.
func semverLess(a, b string) bool {
	part := func(v string) [3]int {
		var out [3]int
		for i, piece := range strings.SplitN(v, ".", 3) {
			n, err := strconv.Atoi(piece)
			if err != nil {
				return [3]int{}
			}
			out[i] = n
		}
		return out
	}
	x, y := part(a), part(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

// entitlementFiles is what the plugin writes into a project with a Next.js web
// app, which is the shape that gets every file this gate has.
func entitlementFiles(t *testing.T) map[string]string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "apps", "web", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	return stripeFiles(Context{Root: root, Module: "example.com/app", Architecture: "triple", Frontend: "next"})
}

// codeIsDeclared reports whether the error catalogue carries a code.
//
// Every respond.Code literal in a generated project has to be declared, and
// the project's own codes_project_test.go fails when one is not. A gate
// answering with an undeclared code would therefore break the test suite of
// every project that installs this plugin, which is a long way from the gate.
func codeIsDeclared(code string) bool {
	for _, entry := range errorcodes.All() {
		if entry.Code == code {
			return true
		}
	}
	return false
}

// databasePinsSQLiteToOneConnection reads the scaffold for the setting
// billing.CheckRoom depends on, rather than the package that happens to hold
// it today: the pin has already moved between files once.
func databasePinsSQLiteToOneConnection() bool {
	matches, err := filepath.Glob(filepath.Join("..", "scaffold", "*.go"))
	if err != nil {
		return false
	}
	for _, path := range matches {
		if strings.Contains(filepath.Base(path), "_test") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.Contains(string(body), "maxOpen, maxIdle = 1, 1") {
			return true
		}
	}
	return false
}

// flatten turns a wrapped comment into one line, so a guard on what a file
// says is not also a guard on where the formatter broke it.
//
// The comment markers go too. A JSDoc block carries a * down the left margin,
// so joining the lines of one leaves the marker sitting in the middle of every
// sentence that wrapped, and the guard then fails on prose that is present.
func flatten(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimPrefix(strings.TrimSpace(line), "* ")
	}
	return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
}
