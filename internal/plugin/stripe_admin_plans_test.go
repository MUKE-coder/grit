package plugin

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// The Plans screen is five files and two injections that have to agree with
// three things outside themselves: the routes the plugin mounts, the columns
// models.Plan actually has, and the two markers the admin's resource registry
// carries. A test per file passes while any of those pairs is broken.

// planScreen renders the plugin for a project that has a Next admin.
//
// The registry file is created because stripeAdminResourcesDir looks for it on
// disk: a fixture without it produces no screen at all, and every assertion
// below would then be about an empty map. TestTheScreenIsAbsentWithoutAnAdmin
// is the deliberate version of that case.
func planScreen(t *testing.T) (files map[string]string, injections []Injection, root string) {
	t.Helper()
	root = t.TempDir()
	for _, dir := range []string{
		filepath.Join("apps", "web", "app"),
		filepath.Join("apps", "admin", "resources"),
	} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	registry := filepath.Join(root, "apps", "admin", "resources", "index.ts")
	if err := os.WriteFile(registry, []byte(scaffold.AdminResourceRegistry()), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := Context{Root: root, Module: "example.com/app", Architecture: "triple", Frontend: "next"}
	return stripeFiles(ctx), stripeInjections(ctx), root
}

func TestTheScreenIsWiredIntoTheAdmin(t *testing.T) {
	files, injections, _ := planScreen(t)

	for _, want := range []string{
		"apps/admin/resources/plans/plans.ts",
		"apps/admin/resources/plans/plans.custom.tsx",
		"apps/admin/resources/plans/entitlements-editor.tsx",
		"apps/admin/app/(dashboard)/resources/plans/page.tsx",
		"apps/admin/app/(dashboard)/resources/plans/[id]/page.tsx",
	} {
		if _, ok := files[want]; !ok {
			t.Errorf("the plugin does not write %s", want)
		}
	}

	// Both halves of mounting it. The import alone compiles and shows nothing;
	// the list entry alone does not compile.
	var sawImport, sawListed bool
	for _, inj := range injections {
		if !strings.HasSuffix(inj.File, "resources/index.ts") {
			continue
		}
		if inj.Marker == "// grit:resources" && strings.Contains(inj.Code, "plansResource") {
			sawImport = true
		}
		if inj.Marker == "// grit:resource-list" && strings.Contains(inj.Code, "plansResource,") {
			sawListed = true
		}
	}
	if !sawImport {
		t.Error("plansResource is never imported into the admin resource registry")
	}
	if !sawListed {
		t.Error("plansResource is never added to the admin resource list")
	}
}

// Both markers the injections aim at have to exist in the registry the
// scaffold writes.
//
// An injection whose marker is absent fails the install, and it fails it on
// somebody else's project rather than here. The markers are read out of the
// scaffold's own template, so renaming one there fails this test rather than
// every stripe install.
func TestTheRegistryMarkersTheInjectionsAimAtExist(t *testing.T) {
	registry := scaffold.AdminResourceRegistry()
	_, injections, _ := planScreen(t)

	var checked int
	for _, inj := range injections {
		if !strings.HasSuffix(inj.File, "resources/index.ts") {
			continue
		}
		checked++
		// A whole trimmed line, which is what the injector matches on, and not
		// a substring. strings.Contains was the first version of this and a
		// mutation walked straight through it: renaming the marker to
		// grit:resource-listing still contains grit:resource-list, so the
		// guard passed on a registry the injection could no longer find.
		if !hasMarkerLine(registry, inj.Marker) {
			t.Errorf("the admin resource registry has no line that is exactly %q, so this injection fails at install time", inj.Marker)
		}
	}
	if checked != 2 {
		t.Fatalf("expected 2 registry injections, found %d: this test is not looking at what it thinks", checked)
	}
}

// Every form field has to name a key the API will actually bind, and every
// table column a key the API actually sends.
//
// A key that matches nothing is silent in both directions: the form posts
// something planRequest ignores, and the input shows blank forever. Read off
// the request struct and the model rather than written down here, because a
// list in a test is a third thing to keep in step.
//
// The two sides are not the same list on purpose. price is a key the request
// binds and the model sends, and it is not a column: models.Plan projects
// price_cents and currency into one money object, which is the shape a money
// input and a money cell both read.
func TestEveryPlanFieldNamesARealColumn(t *testing.T) {
	files, _, _ := planScreen(t)
	resource := mustFile(t, files, "apps/admin/resources/plans/plans.ts")
	model := mustFile(t, files, "apps/api/internal/models/plan.go")
	handler := mustFile(t, files, "apps/api/internal/handlers/plan.go")

	sent := map[string]bool{}
	for _, m := range regexp.MustCompile(`json:"([a-z_]+)`).FindAllStringSubmatch(model, -1) {
		sent[m[1]] = true
	}
	if len(sent) < 10 {
		t.Fatalf("read only %d json keys off models.Plan, so this test is not reading the model", len(sent))
	}

	req := handler[strings.Index(handler, "type planRequest struct {"):]
	req = req[:strings.Index(req, "\n}")]
	bound := map[string]bool{}
	for _, m := range regexp.MustCompile(`json:"([a-z_]+)"`).FindAllStringSubmatch(req, -1) {
		bound[m[1]] = true
	}
	if len(bound) < 10 {
		t.Fatalf("read only %d json keys off planRequest, so this test is not reading the request struct", len(bound))
	}

	form := resource[strings.Index(resource, "form: {"):]
	keys := regexp.MustCompile(`key: "([a-z_]+)"`).FindAllStringSubmatch(form, -1)
	if len(keys) < 10 {
		t.Fatalf("read only %d field keys off the resource definition", len(keys))
	}
	for _, m := range keys {
		if !bound[m[1]] {
			t.Errorf("the Plans form has a field %q and planRequest binds no such key, so typing in it writes nothing", m[1])
		}
	}

	table := resource[strings.Index(resource, "table: {"):strings.Index(resource, "form: {")]
	cols := regexp.MustCompile(`key: "([a-z_]+)"`).FindAllStringSubmatch(table, -1)
	if len(cols) < 6 {
		t.Fatalf("read only %d column keys off the resource definition", len(cols))
	}
	for _, m := range cols {
		if !sent[m[1]] {
			t.Errorf("the Plans table has a column %q and models.Plan sends no such key, so the cell is empty forever", m[1])
		}
	}
}

// Nothing an operator leaves blank may be read as a grant.
//
// The editor turns rows into the stored object, and unlimited is an absent
// limit, so every path that omits the limit is a path that grants everything.
// There is exactly one that should: the Unlimited checkbox, which somebody has
// to tick. The first version also omitted it for an empty ceiling box, so
// adding a key and pressing Update, without touching the ceiling, granted the
// tier unlimited of it. Found by doing that on a real screen, not by reading.
//
// Guarded on the shape rather than on behaviour, since the editor is a React
// component in a Go string. The three claims are: one absent-limit branch, the
// blank box is not what decides it, and the fallback is a number.
func TestABlankCeilingIsNotUnlimited(t *testing.T) {
	files, _, _ := planScreen(t)
	editor := mustFile(t, files, "apps/admin/resources/plans/entitlements-editor.tsx")

	start := strings.Index(editor, "function toValue(")
	if start < 0 {
		t.Fatal("the editor has no toValue, so this test is not reading what it thinks")
	}
	body := editor[start:]
	if end := strings.Index(body, "\n}\n"); end > 0 {
		body = body[:end]
	}

	if n := strings.Count(body, `{ type: "limit" }`); n != 1 {
		t.Errorf("toValue has %d ways to store a limit entitlement with no ceiling, want exactly 1: every one of them grants unlimited", n)
	}
	if !strings.Contains(body, "if (row.unlimited) {") {
		t.Error("the absent ceiling is no longer decided by the Unlimited checkbox alone")
	}
	if strings.Contains(body, `row.limit.trim() === ""`) {
		t.Error(`toValue still lets an empty ceiling box decide something: blank has two readings and the permissive one is the wrong default`)
	}
	if !strings.Contains(body, "Number.isInteger(n) && n >= 0 ? n : 0") {
		t.Error("a ceiling that is not a whole number no longer falls back to zero, so NaN is sent and read as unlimited")
	}

	// And the operator is told, rather than only protected.
	if !strings.Contains(editor, "Give a ceiling, or tick Unlimited") {
		t.Error("an empty ceiling is stored as zero and the row does not say so")
	}
}

// Registering a resource in the admin also signs it up for a dashboard tile,
// and the tile reads two switches the screen never touches.
//
// Both are whitelists, deliberately: only the resources named in them are
// reachable through the dashboard endpoints, so a compromised admin token
// cannot dump a table by guessing its name. The cost of that is a resource
// mounted anywhere else being invisible to them, and the failure is quiet in
// exactly the wrong direction. The Plans screen worked perfectly while the
// dashboard answered 500 for plans on every load and drew a tile reading
// "Total Plans 0" over a table of three, which is what looking at the
// dashboard found and no test of the screen could.
//
// Read from the scaffold's own sources, so renaming a marker fails here rather
// than at install time on somebody else's project.
func TestTheDashboardKnowsAboutPlans(t *testing.T) {
	_, injections, _ := planScreen(t)

	const marker = "// grit:resource-stats:dispatch"
	for name, src := range map[string]string{
		"resource_stats_dispatch.go": scaffold.ResourceStatsDispatch(),
		"chart_dispatch.go":          scaffold.ChartDispatch(),
	} {
		if !hasMarkerLine(src, marker) {
			t.Errorf("%s has no line that is exactly %q, so the plans case has nowhere to go", name, marker)
		}
	}

	wanted := map[string]string{
		"internal/services/resource_stats_dispatch.go": "reflectiveResourceStats(db, resourceName, &models.Plan{}, filter)",
		"internal/services/chart_dispatch.go":          "reflectiveChart(db, &models.Plan{}, params)",
	}
	found := 0
	for _, inj := range injections {
		for suffix, call := range wanted {
			if !strings.HasSuffix(inj.File, suffix) {
				continue
			}
			found++
			if inj.Marker != marker {
				t.Errorf("%s is injected at %q rather than %q", suffix, inj.Marker, marker)
			}
			if !strings.Contains(inj.Code, `case "plans":`) {
				t.Errorf("the case injected into %s does not key on the admin slug the dashboard asks for", suffix)
			}
			if !strings.Contains(inj.Code, call) {
				t.Errorf("the case injected into %s does not call %s", suffix, call)
			}
			if !inj.Optional {
				t.Errorf("the %s injection is not optional, so a project too old to have the marker fails the whole install over a dashboard tile", suffix)
			}
		}
	}
	if found != len(wanted) {
		t.Fatalf("expected %d dashboard dispatch injections, found %d: one switch registered and not the other is how the tile loads and Insights does not", len(wanted), found)
	}
}

// A badge value with nothing to say gets no chip, and both halves of that
// have to be true at once.
//
// Recommended is a sparse flag: one tier of three has it. The screen says so
// with an empty label, and the admin's cell renderer is what turns that into a
// muted dash instead of a chip. Neither half is any use alone, and both
// failures look like working code. Drop the renderer's branch and every other
// tier gets a blank grey pill; drop the screen's entry and the value falls
// through to the unconfigured path, which paints a chip reading "false".
//
// Both were shipped and looked at before either was noticed, which is why this
// reads the two sources together rather than asserting one of them.
func TestABlankBadgeGetsNoChip(t *testing.T) {
	files, _, _ := planScreen(t)
	resource := mustFile(t, files, "apps/admin/resources/plans/plans.ts")
	renderers := scaffold.AdminCellRenderers()

	if !strings.Contains(resource, `format: "badge"`) {
		t.Fatal("the Plans screen has no badge column, so this test is not looking at what it thinks")
	}
	if !strings.Contains(resource, `label: ""`) {
		t.Error(`the Plans screen declares no badge value as empty: a value with no entry at all renders a grey pill with the raw value in it, as in a chip reading "false"`)
	}
	if !strings.Contains(renderers, `if (badge.label === "") {`) {
		t.Error("the admin's cell renderer no longer treats an empty badge label as no chip, so every tier but the recommended one gets a blank pill")
	}
}

// A money control has to be pointed at a money object.
//
// This is the one agreement whose breakage looks like working code on both
// sides. The admin's money input and money cell take {amount, currency},
// because the currency decides the exponent and a column of prices in two
// currencies is otherwise unreadable. Point either at a bare integer of minor
// units and nothing errors: go vet is happy, the typecheck is happy, the admin
// builds, and the screen shows $NaN in the table and an empty box in the form,
// which is how it shipped past nine unit tests and a type-check (grit#343).
//
// So: every key the Plans screen declares as money has to be a money.Money on
// models.Plan.
func TestAMoneyControlNamesAMoneyField(t *testing.T) {
	files, _, _ := planScreen(t)
	resource := mustFile(t, files, "apps/admin/resources/plans/plans.ts")
	model := mustFile(t, files, "apps/api/internal/models/plan.go")

	// Which json keys models.Plan carries as a money object. Read off the
	// declaration rather than the tag, because the type is the thing that
	// decides the shape.
	moneyKeys := map[string]bool{}
	for _, m := range regexp.MustCompile(`money\.Money \x60gorm:"[^"]*" json:"([a-z_]+)"`).FindAllStringSubmatch(model, -1) {
		moneyKeys[m[1]] = true
	}
	if !moneyKeys["price"] {
		t.Fatal("models.Plan has no money.Money field tagged json:\"price\", so this test is not reading the model")
	}

	// Every declaration in the resource that asks for a money control, table
	// column or form field. Sliced from one key: to the next rather than
	// matched with one expression, because a lazy span between the two is
	// happy to run straight past an intervening key and report the wrong
	// field: the first version of this guard blamed "slug".
	keyAt := regexp.MustCompile(`key: "([a-z_]+)"`).FindAllStringSubmatchIndex(resource, -1)
	found := 0
	for i, at := range keyAt {
		end := len(resource)
		if i+1 < len(keyAt) {
			end = keyAt[i+1][0]
		}
		decl := resource[at[1]:end]
		if !strings.Contains(decl, `format: "money"`) && !strings.Contains(decl, `type: "money"`) {
			continue
		}
		key := resource[at[2]:at[3]]
		found++
		if !moneyKeys[key] {
			t.Errorf("the Plans screen declares %q as money and models.Plan does not send it as a money object: the cell renders $NaN and the input stays empty", key)
		}
	}
	if found != 2 {
		t.Fatalf("expected 2 money declarations on the Plans screen, the column and the field, found %d: this test is not looking at what it thinks", found)
	}

	// And the projection is actually filled on a write response, which
	// AfterFind cannot do: a create answers with a struct built from the
	// request, never read back, so without this the one response an operator
	// reads straight after typing a price carries a zero.
	handler := mustFile(t, files, "apps/api/internal/handlers/plan.go")
	if n := strings.Count(handler, "plan.SyncPrice()"); n != 2 {
		t.Errorf("expected both write paths to refresh the projected price before responding, found %d calls", n)
	}
	if !strings.Contains(model, "func (p *Plan) AfterFind(") {
		t.Error("models.Plan has no AfterFind, so every read sends a zero price")
	}
}

// The screen's endpoint and the routes the plugin mounts have to be the same
// path.
func TestTheScreenCallsTheRoutesThePluginMounts(t *testing.T) {
	files, injections, _ := planScreen(t)
	resource := mustFile(t, files, "apps/admin/resources/plans/plans.ts")

	const endpoint = "/api/admin/plans"
	if !strings.Contains(resource, `endpoint: "`+endpoint+`"`) {
		t.Fatalf("the Plans resource does not point at %s", endpoint)
	}

	// The admin group is mounted under /api, so the route is declared without
	// that prefix.
	route := strings.TrimPrefix(endpoint, "/api")
	var mounted []string
	for _, inj := range injections {
		if inj.Marker != "// grit:routes:admin" {
			continue
		}
		for _, verb := range []string{"GET", "POST", "PUT", "DELETE"} {
			if strings.Contains(inj.Code, verb+`("`+route+`"`) || strings.Contains(inj.Code, verb+`("`+route+`/:id"`) {
				mounted = append(mounted, verb)
			}
		}
	}
	// Read, create, change, remove: the four the table's actions offer. A
	// screen offering a button whose route does not exist teaches an operator
	// the admin is broken.
	if len(mounted) < 4 {
		t.Errorf("the screen offers create, view, edit and delete but only %v are mounted at %s", mounted, route)
	}
}

// The entitlements column gets the editor, through the hook the framework
// provides, and the hook exists.
//
// Three things in three packages: the field declares type json, the overlay
// supplies a component for it, and internal/scaffold's form builder honours
// FieldDefinition.component at all. Dropping any one leaves a JSON textarea
// over the column that decides what a customer can do, which is not a crash
// and not a test failure anywhere else.
func TestEntitlementsGetsAnEditorAndTheHookItNeeds(t *testing.T) {
	files, _, _ := planScreen(t)
	custom := mustFile(t, files, "apps/admin/resources/plans/plans.custom.tsx")
	editor := mustFile(t, files, "apps/admin/resources/plans/entitlements-editor.tsx")

	if !strings.Contains(custom, "entitlements: { component: EntitlementsEditor }") {
		t.Error("plans.custom.tsx does not give the entitlements column its editor")
	}
	if !strings.Contains(editor, "export function EntitlementsEditor") {
		t.Error("the editor does not export EntitlementsEditor")
	}
	// The two values the gate understands, and nothing else. The editor exists
	// to stop a third being typed.
	for _, want := range []string{`"on"`, `"limit"`} {
		if !strings.Contains(editor, want) {
			t.Errorf("the editor never mentions the %s entitlement type", want)
		}
	}

	// The framework half.
	types := scaffold.AdminResourceTypes()
	if !strings.Contains(types, "component?: ComponentType<CustomFieldProps>") {
		t.Error("FieldDefinition has no component hook, so the editor is never rendered")
	}
	if !strings.Contains(types, "export interface CustomFieldProps") {
		t.Error("CustomFieldProps is not exported, so a custom field cannot be typed")
	}
	builder := scaffold.AdminFormBuilder()
	if !strings.Contains(builder, "if (field.component)") {
		t.Error("the form builder ignores field.component")
	}
	// Before the type switch, not in its default branch: the column stays a
	// json column for validation, bulk edit and the table, and removing the
	// component falls back to the built-in input rather than to nothing.
	if strings.Index(builder, "if (field.component)") > strings.Index(builder, "switch (field.type)") {
		t.Error("field.component is checked after the type switch, so a typed column can never use it")
	}
}

// Both write paths validate the entitlements before storing them.
//
// This is the check the whole screen exists for. The column stores anything
// shaped like JSON, and the one mistake it invites grants nothing while
// reporting success.
func TestBothWritePathsValidateEntitlements(t *testing.T) {
	files, _, _ := planScreen(t)
	handler := mustFile(t, files, "apps/api/internal/handlers/plan.go")

	for _, fn := range []string{"AdminCreate", "AdminUpdate"} {
		start := strings.Index(handler, "func (h *PlanHandler) "+fn+"(")
		if start < 0 {
			t.Fatalf("the plan handler has no %s", fn)
		}
		body := handler[start:]
		if end := strings.Index(body[1:], "\nfunc "); end > 0 {
			body = body[:end]
		}
		if !strings.Contains(body, "validPlan(plan, ") {
			t.Errorf("%s stores a plan without validating it", fn)
		}
	}
	if !strings.Contains(handler, "p.Entitlements.Validate()") {
		t.Error("validPlan never runs Entitlements.Validate, so a mistyped type is stored and grants nothing")
	}

	// Deleting a tier people are paying for drops them to the free tier,
	// because a subscription pointing at a missing plan falls back. Refused,
	// and the refusal has to name retiring instead.
	del := handler[strings.Index(handler, "func (h *PlanHandler) AdminDelete("):]
	if !strings.Contains(del, "models.Subscription{}") {
		t.Error("AdminDelete does not check whether anybody is subscribed to the plan")
	}
	if !strings.Contains(del, "inactive") {
		t.Error("the refusal does not tell the operator to retire the plan instead")
	}

	// Every column AdminDelete names in a WHERE has to be a column the model
	// actually has. The first version matched on plan_id, which exists on no
	// table: subscriptions record the Stripe price they were bought at, and
	// billing finds the tier by matching plans.stripe_price_id against it. The
	// result was a 500 on every delete, and nothing in a unit test saw it,
	// because a query string with a wrong column name compiles.
	sub := mustFile(t, files, "apps/api/internal/models/subscription.go")
	subColumns := map[string]bool{}
	for _, m := range regexp.MustCompile(`json:"([a-z_]+)`).FindAllStringSubmatch(sub, -1) {
		subColumns[m[1]] = true
	}
	// json:"-" hides these from the API and they are still columns.
	subColumns["customer_id"] = true
	subColumns["subscription_id"] = true
	if !subColumns["price_id"] {
		t.Fatal("read no price_id off models.Subscription, so this test is not reading the model")
	}
	for _, m := range regexp.MustCompile(`Where\("([a-z_]+) `).FindAllStringSubmatch(del, -1) {
		if !subColumns[m[1]] {
			t.Errorf("AdminDelete filters subscriptions on %q and models.Subscription has no such column", m[1])
		}
	}
}

// A project with no admin panel gets no screen and no injections.
//
// An api or mobile project has no resources/index.ts, so the injections would
// aim at a file that is not there and fail the install.
func TestTheScreenIsAbsentWithoutAnAdmin(t *testing.T) {
	root := t.TempDir()
	ctx := Context{Root: root, Module: "example.com/app", Architecture: "api", Frontend: "next"}

	for path := range stripeFiles(ctx) {
		if strings.Contains(path, "resources/plans") || strings.Contains(path, "entitlements-editor") {
			t.Errorf("an api project got %s, which has no admin to mount it in", path)
		}
	}
	for _, inj := range stripeInjections(ctx) {
		if strings.HasSuffix(inj.File, "resources/index.ts") {
			t.Errorf("an api project gets an injection into %s, which does not exist", inj.File)
		}
	}
}

// The overlay is written once and never again.
//
// It is where somebody puts their own renderers, so an update that rewrote it
// would take their work with it. Every other resource's .custom file works this
// way and this one has to as well.
func TestTheOverlayIsNotOverwritten(t *testing.T) {
	files, _, root := planScreen(t)
	if _, ok := files["apps/admin/resources/plans/plans.custom.tsx"]; !ok {
		t.Fatal("a fresh install does not write the overlay at all")
	}

	// Now that it exists, a second render must leave it out.
	dir := filepath.Join(root, "apps", "admin", "resources", "plans")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plans.custom.tsx"), []byte("// mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	again := stripeFiles(Context{Root: root, Module: "example.com/app", Architecture: "triple", Frontend: "next"})
	if _, ok := again["apps/admin/resources/plans/plans.custom.tsx"]; ok {
		t.Error("an update rewrites plans.custom.tsx, which would delete the project's own renderers")
	}
	// The definition is still written: that file is the plugin's.
	if _, ok := again["apps/admin/resources/plans/plans.ts"]; !ok {
		t.Error("an update stops writing plans.ts, so the screen would never gain a new column")
	}

	// And leaving it out does not make an update call it abandoned. The two
	// halves live in different files, which is how "No longer part of the
	// plugin, and kept in case you use them: plans.custom.tsx" came to print on
	// every single update, about a file the plugin very much still ships.
	if !strings.Contains(updateSource(t), `strings.HasSuffix(rel, ".custom.tsx")`) {
		t.Error("the update path no longer skips an overlay when listing the files a plugin has dropped")
	}
}

// updateSource is internal/plugin/update.go, read off disk.
//
// Read rather than exercised because running an update needs an installed
// lockfile, a rendered plugin and a project on disk, and the claim here is one
// line of a loop. The test above it is what proves the render half.
func updateSource(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("update.go")
	if err != nil {
		t.Fatalf("reading update.go: %v", err)
	}
	return string(b)
}

// hasMarkerLine is how the injector finds a marker: a line that, trimmed, is
// exactly the marker. Not a substring of one.
func hasMarkerLine(src, marker string) bool {
	for _, line := range strings.Split(src, "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}
	return false
}

// No write path may call respond.DuplicateKey and return.
//
// It only DETECTS a duplicate: it reads the driver's message, works out which
// column it was, and returns the name. It writes nothing. Returning after it
// therefore answers 200 with an empty body, which is what the first version of
// AdminCreate did: a second plan with the same slug reported success and
// created nothing. respond.WriteError already calls it and writes the 409.
//
// Matched on the call form rather than on the name, because both comments
// explaining the fix mention respond.DuplicateKey, and a guard that matches its
// own prose passes on code it was meant to catch.
func TestNoPlanWritePathSwallowsADuplicate(t *testing.T) {
	files, _, _ := planScreen(t)
	handler := mustFile(t, files, "apps/api/internal/handlers/plan.go")

	if strings.Contains(handler, "respond.DuplicateKey(c,") {
		t.Error("a plan write path calls respond.DuplicateKey, which writes nothing: " +
			"returning after it answers 200 with an empty body. Let respond.WriteError do it")
	}

	// Each write path has to end its error branch in something that writes.
	for _, fn := range []string{"AdminCreate", "AdminUpdate", "AdminDelete"} {
		start := strings.Index(handler, "func (h *PlanHandler) "+fn+"(")
		if start < 0 {
			t.Fatalf("the plan handler has no %s", fn)
		}
		body := handler[start:]
		if end := strings.Index(body[1:], "\nfunc "); end > 0 {
			body = body[:end]
		}
		if !strings.Contains(body, "respond.WriteError(c, err,") {
			t.Errorf("%s has an error branch that does not write a response", fn)
		}
	}
}
