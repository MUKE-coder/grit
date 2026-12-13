package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// atTheFloors is the require block of a project that is up to date, built from
// the floors themselves rather than written out.
//
// Written out, it pinned whatever was current the day it was written, and the
// next floor bump made three tests here fail for a reason that had nothing to
// do with what they check: a clean project suddenly reported two findings, and
// the message was about Sentinel's NAT handling. Derived, a bump cannot break
// them, and the one test that wants a library behind its floor says which one.
func atTheFloors() string {
	var b strings.Builder
	for _, d := range scaffold.FrameworkDepFloors() {
		// Only the libraries the generated API mounts. The rest of the floors
		// are transitive pins that this fixture's go.mod does not list, and
		// listing them would make it a different project from the one the other
		// cases here start from.
		if !strings.HasPrefix(d.Path, "github.com/MUKE-coder/") {
			continue
		}
		fmt.Fprintf(&b, "\t%s %s\n", d.Path, d.Floor)
	}
	return b.String()
}

// behindItsFloor returns that block with one library dropped to an older
// version, named rather than matched on its current floor.
func behindItsFloor(path, version string) string {
	out := []string{}
	for _, line := range strings.Split(strings.TrimRight(atTheFloors(), "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), path+" ") {
			line = "\t" + path + " " + version
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n") + "\n"
}

// aGoMod is the fixture's go.mod around a require block.
func aGoMod(requires string) string {
	return "module shop/apps/api\n\ngo 1.25.0\n\nrequire (\n" + requires + ")\n"
}

// A project that is right must produce nothing at all. That is the half of a
// linter that decides whether anyone leaves it switched on, so it is the first
// test, and every case below starts from it and breaks exactly one thing.
func cleanProject() map[string]string {
	return map[string]string{
		".env": `APP_ENV=development
JWT_SECRET=4f8a1d9c2b7e6053f1a8c4d7b2e90563a1c8f4d7b2e905634f8a1d9c2b7e6053
FIELD_ENCRYPTION_KEY=7Gq0W0l5dQ9xT2bV8nK4mJ6pR1sY3zA5cE7hL9oQ2uI=
SENTINEL_PASSWORD=3f9c1a7d5b2e8046
SENTINEL_SECRET_KEY=8b1e4d7a2c9f6053b8e1d4a7c2f90563
SENTINEL_AUDIT_KEY=2c9f6053b8e1d4a78b1e4d7a2c9f6053
PULSE_PASSWORD=c4d7b2e905634f8a
GORM_STUDIO_USERNAME=admin
GORM_STUDIO_PASSWORD=9d2b7e6053f1a8c4
REDIS_HOST=localhost
`,
		"apps/api/go.mod": aGoMod(atTheFloors()),
		"apps/api/internal/models/invoice.go": "package models\n\n" +
			"type Invoice struct {\n" +
			"\tID     string                 `gorm:\"primaryKey\" json:\"id\"`\n" +
			"\tNumber string                 `gorm:\"size:80\" json:\"number\"`\n" +
			"\tSecret crypto.EncryptedString `gorm:\"type:text\" json:\"secret\"`\n" +
			"\tUserID string                 `gorm:\"size:36;index\" json:\"user_id\"`\n" +
			"\tUser   User                   `gorm:\"foreignKey:UserID\" json:\"user,omitempty\"`\n" +
			"}\n\n" +
			"func (m *Invoice) GetOwnerID() string { return m.UserID }\n\n" +
			// An owned resource with no window is a question the doctor asks
			// (grit#260), so the project with nothing to report has answered it.
			"func init() { retention.Register(&Invoice{}, 90*24*time.Hour) }\n",
		"apps/api/internal/services/invoice.go": `package services

var invoiceListConfig = paginate.Config{
	Searchable: []string{"number"},
	Sortable:   map[string]bool{"id": true, "number": true},
	Filterable: map[string]bool{"id": true, "number": true},
}

func (s *InvoiceService) List(ctx context.Context, p paginate.Params, archived string) (paginate.Result[models.Invoice], error) {
	query := s.db(ctx).Model(&models.Invoice{})
	query = authz.ScopeOwned(ctx, query, "user_id")
	return paginate.List[models.Invoice](query, p, invoiceListConfig)
}

func (s *InvoiceService) Export(ctx context.Context, search string, each func(rows []models.Invoice) error) error {
	query := s.db(ctx).Model(&models.Invoice{})
	query = authz.ScopeOwned(ctx, query, "user_id")
	return nil
}

func (s *InvoiceService) GetByID(ctx context.Context, id string) (*models.Invoice, error) {
	var item models.Invoice
	if !authz.Owns(ctx, &item) {
		return nil, gorm.ErrRecordNotFound
	}
	return &item, nil
}

func (s *InvoiceService) load(ctx context.Context, id string) (*models.Invoice, error) {
	var item models.Invoice
	if !authz.Owns(ctx, &item) {
		return nil, gorm.ErrRecordNotFound
	}
	return &item, nil
}

func (s *InvoiceService) Bulk(ctx context.Context, action string, ids []string, patch map[string]interface{}) (InvoiceBulkResult, error) {
	scope := s.db(ctx).Model(&models.Invoice{}).Where("id IN ?", ids)
	scope = authz.ScopeOwned(ctx, scope, "user_id")
	return InvoiceBulkResult{}, nil
}

func (s *InvoiceService) BulkEdit(ctx context.Context, edits []InvoiceGridEdit) ([]string, []InvoiceRowError, error) {
	var allowed []models.Invoice
	rows := s.db(ctx).Model(&models.Invoice{}).Where("id IN ?", ids)
	rows = authz.ScopeOwned(ctx, rows, "user_id")
	return nil, nil, rows.Find(&allowed).Error
}

func (s *InvoiceService) BulkCreate(ctx context.Context, rows []map[string]interface{}) ([]models.Invoice, []InvoiceRowError, error) {
	for i := range items {
		item.UserID = authz.UserIDFrom(ctx)
	}
	return nil, nil, nil
}
`,
		"apps/api/internal/handlers/invoice.go": "package handlers\n\n" +
			"type CreateInvoiceRequest struct {\n" +
			"\tNumber string `json:\"number\" binding:\"required\"`\n" +
			"}\n\n" +
			"type BulkInvoiceRequest struct {\n" +
			"\tAction string `json:\"action\" binding:\"required\"`\n" +
			"}\n",
		// A framework table, with the handler and service the scaffold ships for
		// it and none of the generator's marks. It references a user, as a
		// session does, and it must not be read as a user-owned resource: asked
		// the loose way, every project reported four of these.
		"apps/api/internal/models/session.go": "package models\n\n" +
			"type Session struct {\n" +
			"\tID     string `gorm:\"primaryKey\" json:\"id\"`\n" +
			"\tUserID string `gorm:\"size:36;index\" json:\"user_id\"`\n" +
			"\tUser   User   `gorm:\"foreignKey:UserID\" json:\"user,omitempty\"`\n" +
			"}\n",
		"apps/api/internal/handlers/session.go": "package handlers\n\n" +
			"func (h *SessionHandler) List(c *gin.Context) {}\n",
		"apps/api/internal/services/session.go": "package services\n\n" +
			"func (s *SessionService) Revoke(ctx context.Context, id string) error { return nil }\n",
		"apps/api/internal/routes/invoice_routes.go": `package routes

func init() {
	m.Protected.GET("/invoices", h.List)
	m.Protected.POST("/invoices", h.Create)
	m.Protected.PUT("/invoices/:id", h.Update)
	m.Staff.DELETE("/invoices/:id", h.Delete)
}
`,
		"apps/api/internal/routes/routes.go": `package routes

func Setup() {
	sentinel.MountE(r, db, sentinel.Config{
		Counters: redisstore.New(svc.Cache.Client()),
	})
}
`,
	}
}

func write(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// run audits a project built from the clean one with changes applied. A change
// with an empty body deletes the file.
//
// It pins the Go on PATH, because go-toolchain-vulnerable is the one check that
// reads the machine rather than the project. Without this, every test here that
// asserts a correct project reports nothing passes or fails on whichever Go the
// developer installed, and says "a correct project produced 1 finding" when it
// means "your own Go is behind". A test for the check itself pins the version
// deliberately instead: see TestTheToolchainCheckReadsThePinnedFloors.
func run(t *testing.T, changes map[string]string) *Report {
	t.Helper()
	if !goPinned {
		pinGo(t, "go version go"+scaffold.GoToolchainPin+" windows/amd64")
	}
	files := cleanProject()
	for name, body := range changes {
		if body == "" {
			delete(files, name)
			continue
		}
		files[name] = body
	}
	report, err := Run(write(t, files))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return report
}

// fired reports the findings of one check.
func fired(r *Report, check string) []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Check == check {
			out = append(out, f)
		}
	}
	return out
}

// goPinned says a test has pinned the Go version deliberately, so run() leaves
// it alone. Without it run()'s own safe default would overwrite the pin a
// subtest had just set, and every "below the floor" case would silently assert
// nothing.
var goPinned bool

// pinGo replaces what the toolchain check sees on PATH for one test.
func pinGo(t *testing.T, version string) {
	t.Helper()
	orig, wasPinned := localGoVersion, goPinned
	localGoVersion = func() (string, bool) { return version, true }
	goPinned = true
	t.Cleanup(func() { localGoVersion, goPinned = orig, wasPinned })
}

// The toolchain check had no test of its own, which is why nobody noticed that
// GoPatchFloors["1.26"] said 10 while GoToolchainPin said 11: a reader on the
// exact patch the scaffold had decided against got no warning.
func TestTheToolchainCheckReadsThePinnedFloors(t *testing.T) {
	pin := scaffold.GoToolchainPin

	t.Run("the pin itself is clean", func(t *testing.T) {
		pinGo(t, "go version go"+pin+" linux/amd64")
		if got := fired(run(t, nil), "go-toolchain-vulnerable"); len(got) != 0 {
			t.Errorf("go%s is the version a generated project asks for, and the check "+
				"warns about it: %+v", pin, got)
		}
	})

	t.Run("a patch below a known floor warns", func(t *testing.T) {
		for minor, floor := range scaffold.GoPatchFloors {
			if floor == 0 {
				continue
			}
			below := fmt.Sprintf("go version go%s.%d linux/amd64", minor, floor-1)
			pinGo(t, below)
			if got := fired(run(t, nil), "go-toolchain-vulnerable"); len(got) != 1 {
				t.Errorf("%s is below the %s floor of %d and produced %d finding(s)",
					below, minor, floor, len(got))
			}
		}
	})

	t.Run("a minor this release never heard of is left alone", func(t *testing.T) {
		// Warning here would be inventing a vulnerability in a Go that did not
		// exist when this shipped, and a check that guesses gets switched off.
		pinGo(t, "go version go1.99.0 linux/amd64")
		if got := fired(run(t, nil), "go-toolchain-vulnerable"); len(got) != 0 {
			t.Errorf("an unknown minor produced %+v", got)
		}
	})

	t.Run("no Go on PATH is not a finding", func(t *testing.T) {
		orig := localGoVersion
		localGoVersion = func() (string, bool) { return "", false }
		t.Cleanup(func() { localGoVersion = orig })
		if got := fired(run(t, nil), "go-toolchain-vulnerable"); len(got) != 0 {
			t.Errorf("somebody working on the frontend was asked about a toolchain: %+v", got)
		}
	})
}

func TestACorrectProjectHasNothingToReport(t *testing.T) {
	report := run(t, nil)
	if len(report.Findings) != 0 {
		for _, f := range report.Findings {
			t.Errorf("%s: %s %s %s", f.Check, f.Level, f.Resource, f.Message)
		}
		t.Fatalf("a correct project produced %d finding(s); a linter that cries wolf gets turned off", len(report.Findings))
	}
	if report.Checks != len(checks) || len(report.Resources) != 1 || report.Resources[0] != "Invoice" {
		t.Errorf("checks=%d resources=%v", report.Checks, report.Resources)
	}
}

// The bug this came from: the column was readable in Postgres and the API had
// answered 201.
func TestEncryptedFieldWithNoKey(t *testing.T) {
	report := run(t, map[string]string{".env": strings.Replace(cleanProject()[".env"],
		"FIELD_ENCRYPTION_KEY=7Gq0W0l5dQ9xT2bV8nK4mJ6pR1sY3zA5cE7hL9oQ2uI=", "FIELD_ENCRYPTION_KEY=", 1)})
	found := fired(report, "encryption-key-unset")
	if len(found) != 1 || found[0].Level != "error" || !strings.Contains(found[0].Resource, "Invoice") {
		t.Fatalf("want one error naming Invoice, got %+v", found)
	}
}

func TestEncryptedColumnInAWhitelist(t *testing.T) {
	src := cleanProject()["apps/api/internal/services/invoice.go"]
	report := run(t, map[string]string{"apps/api/internal/services/invoice.go": strings.Replace(src,
		`Searchable: []string{"number"}`, `Searchable: []string{"number", "secret"}`, 1)})
	found := fired(report, "encrypted-column-in-whitelist")
	if len(found) != 1 || found[0].Resource != "Invoice.secret" {
		t.Fatalf("want one finding for Invoice.secret, got %+v", found)
	}
}

// Owned and nothing scopes it: every signed-in caller reads every row.
func TestOwnedResourceWithNoScopingAtAll(t *testing.T) {
	// Still a generated resource, with its list config: only the scoping is gone.
	report := run(t, map[string]string{"apps/api/internal/services/invoice.go": `package services

var invoiceListConfig = paginate.Config{Searchable: []string{"number"}}

func (s *InvoiceService) List(ctx context.Context, p paginate.Params) error { return nil }
`})
	found := fired(report, "owned-resource-unscoped")
	if len(found) != 1 || found[0].Level != "error" || !strings.Contains(found[0].Message, "user_id") {
		t.Fatalf("want one error naming the owner column, got %+v", found)
	}
}

// The side door: one method loses its scoping and the rest keep theirs.
func TestOwnedResourceWithOneUnscopedMethod(t *testing.T) {
	src := cleanProject()["apps/api/internal/services/invoice.go"]
	src = strings.Replace(src, `	query = authz.ScopeOwned(ctx, query, "user_id")
	return nil
}`, "\treturn nil\n}", 1) // Export loses it
	report := run(t, map[string]string{"apps/api/internal/services/invoice.go": src})
	found := fired(report, "owned-resource-unscoped")
	if len(found) != 1 || found[0].Resource != "InvoiceService.Export" {
		t.Fatalf("want one finding for Export, got %+v", found)
	}
}

func TestOwnerAcceptedFromTheBody(t *testing.T) {
	report := run(t, map[string]string{"apps/api/internal/handlers/invoice.go": "package handlers\n\n" +
		"type CreateInvoiceRequest struct {\n" +
		"\tNumber string `json:\"number\"`\n" +
		"\tUserID string `json:\"user_id\"`\n" +
		"}\n\n" +
		"type BulkInvoiceRequest struct {\n" +
		"\tAction string `json:\"action\"`\n" +
		"}\n"})
	found := fired(report, "owner-settable-from-body")
	if len(found) != 1 || found[0].Level != "error" {
		t.Fatalf("want one error, got %+v", found)
	}
}

// A resource that points at a user and is scoped to nobody. A question, not an
// error: a shared catalogue with a created_by is fine.
func TestResourceThatReferencesAUserWithoutOwnership(t *testing.T) {
	model := strings.Replace(cleanProject()["apps/api/internal/models/invoice.go"],
		"func (m *Invoice) GetOwnerID() string { return m.UserID }\n", "", 1)
	report := run(t, map[string]string{
		"apps/api/internal/models/invoice.go": model,
		// Without the owner, the scoping calls are the thing out of place.
		"apps/api/internal/services/invoice.go": "package services\n\nvar invoiceListConfig = paginate.Config{}\n",
	})
	found := fired(report, "resource-could-be-owned")
	if len(found) != 1 || found[0].Level != "warning" {
		t.Fatalf("want one warning, got %+v", found)
	}
}

func TestTenantPluginWithAnUnscopedResource(t *testing.T) {
	report := run(t, map[string]string{"apps/api/internal/tenant/tenant.go": "package tenant\n"})
	found := fired(report, "tenant-shared-resource")
	if len(found) != 1 || found[0].Resource != "Invoice" {
		t.Fatalf("want one finding for Invoice, got %+v", found)
	}
	// With the embed, nothing to say.
	model := strings.Replace(cleanProject()["apps/api/internal/models/invoice.go"],
		"type Invoice struct {\n", "type Invoice struct {\n\ttenant.Owned\n", 1)
	report = run(t, map[string]string{
		"apps/api/internal/tenant/tenant.go":  "package tenant\n",
		"apps/api/internal/models/invoice.go": model,
	})
	if found := fired(report, "tenant-shared-resource"); len(found) != 0 {
		t.Fatalf("a tenant-owned model still reported: %+v", found)
	}
}

// tenant.Owned with no internal/tenant to declare it. The project does not
// build, and the Go error points at the toolchain's own source directory rather
// than at the model, so there is nothing in it to search for.
func TestTenantOwnedModelWithoutThePlugin(t *testing.T) {
	model := strings.Replace(cleanProject()["apps/api/internal/models/invoice.go"],
		"type Invoice struct {\n", "type Invoice struct {\n\ttenant.Owned\n", 1)
	report := run(t, map[string]string{"apps/api/internal/models/invoice.go": model})

	found := fired(report, "tenant-package-missing")
	if len(found) != 1 || found[0].Resource != "Invoice" || found[0].Level != "error" {
		t.Fatalf("want one error for Invoice, got %+v", found)
	}
	if !strings.Contains(found[0].Fix, "plugin add multitenant") {
		t.Errorf("the fix does not name the command that supplies the package: %q", found[0].Fix)
	}

	// With the package there, this is somebody else's problem.
	report = run(t, map[string]string{
		"apps/api/internal/models/invoice.go": model,
		"apps/api/internal/tenant/tenant.go":  "package tenant\n",
	})
	if found := fired(report, "tenant-package-missing"); len(found) != 0 {
		t.Fatalf("reported with internal/tenant present: %+v", found)
	}
	// And a project with neither says nothing at all.
	if found := fired(run(t, nil), "tenant-package-missing"); len(found) != 0 {
		t.Fatalf("reported in a project with no tenant-owned model: %+v", found)
	}
}

func TestPIIColumnLeftInTheClear(t *testing.T) {
	model := strings.Replace(cleanProject()["apps/api/internal/models/invoice.go"],
		"\tUserID string", "\tSSN    string                 `json:\"ssn\"`\n\tUserID string", 1)
	report := run(t, map[string]string{"apps/api/internal/models/invoice.go": model})
	found := fired(report, "pii-column-not-encrypted")
	if len(found) != 1 || found[0].Resource != "Invoice.ssn" {
		t.Fatalf("want one finding for Invoice.ssn, got %+v", found)
	}
}

func TestAppendOnlyResourceThatStillMountsAWrite(t *testing.T) {
	model := cleanProject()["apps/api/internal/models/invoice.go"] +
		"\nfunc init() { appendonly.Register(&Invoice{}) }\n"
	report := run(t, map[string]string{"apps/api/internal/models/invoice.go": model})
	found := fired(report, "append-only-mutable-routes")
	if len(found) != 1 || found[0].Level != "error" {
		t.Fatalf("want one error, got %+v", found)
	}
	// Read and create only: nothing to say.
	report = run(t, map[string]string{
		"apps/api/internal/models/invoice.go": model,
		"apps/api/internal/routes/invoice_routes.go": `package routes

func init() {
	m.Protected.GET("/invoices", h.List)
	m.Protected.POST("/invoices", h.Create)
}
`,
	})
	if found := fired(report, "append-only-mutable-routes"); len(found) != 0 {
		t.Fatalf("an append-only resource with only reads and creates reported: %+v", found)
	}
}

func TestStudioWithNoLoginAndWithTheDefaultPassword(t *testing.T) {
	env := cleanProject()[".env"]
	report := run(t, map[string]string{".env": strings.Replace(env, "GORM_STUDIO_PASSWORD=9d2b7e6053f1a8c4", "GORM_STUDIO_PASSWORD=", 1)})
	if found := fired(report, "studio-unprotected"); len(found) != 1 || found[0].Level != "error" {
		t.Fatalf("no login: want one error, got %+v", found)
	}

	// The default password is a warning in development and an error in production.
	withDefault := strings.Replace(env, "GORM_STUDIO_PASSWORD=9d2b7e6053f1a8c4", "GORM_STUDIO_PASSWORD=studio", 1)
	report = run(t, map[string]string{".env": withDefault})
	if found := fired(report, "studio-unprotected"); len(found) != 1 || found[0].Level != "warning" {
		t.Fatalf("default password in development: want one warning, got %+v", found)
	}
	report = run(t, map[string]string{".env": strings.Replace(withDefault, "APP_ENV=development", "APP_ENV=production", 1)})
	if found := fired(report, "studio-unprotected"); len(found) != 1 || found[0].Level != "error" {
		t.Fatalf("default password in production: want one error, got %+v", found)
	}

	// Switched off, nothing to guard.
	report = run(t, map[string]string{".env": env + "GORM_STUDIO_ENABLED=false\n"})
	if found := fired(report, "studio-unprotected"); len(found) != 0 {
		t.Fatalf("Studio disabled still reported: %+v", found)
	}
}

func TestDefaultCredentialsAndAWeakJWTSecret(t *testing.T) {
	env := cleanProject()[".env"]
	env = strings.Replace(env, "SENTINEL_PASSWORD=3f9c1a7d5b2e8046", "SENTINEL_PASSWORD=sentinel", 1)
	env = strings.Replace(env, "PULSE_PASSWORD=c4d7b2e905634f8a", "PULSE_PASSWORD=pulse", 1)
	env = strings.Replace(env, "JWT_SECRET=4f8a1d9c2b7e6053f1a8c4d7b2e90563a1c8f4d7b2e905634f8a1d9c2b7e6053", "JWT_SECRET=change-me", 1)
	env = strings.Replace(env, "SENTINEL_AUDIT_KEY=2c9f6053b8e1d4a78b1e4d7a2c9f6053", "", 1)
	report := run(t, map[string]string{".env": strings.Replace(env, "APP_ENV=development", "APP_ENV=production", 1)})

	found := fired(report, "default-credentials")
	var named []string
	for _, f := range found {
		named = append(named, f.Resource+":"+f.Level)
	}
	for _, want := range []string{"SENTINEL_PASSWORD:error", "PULSE_PASSWORD:error", "JWT_SECRET:error", "SENTINEL_AUDIT_KEY:warning"} {
		if !strings.Contains(strings.Join(named, " "), want) {
			t.Errorf("missing %s, got %v", want, named)
		}
	}
}

func TestFrameworkLibraryBehindItsFloor(t *testing.T) {
	report := run(t, map[string]string{
		"apps/api/go.mod": aGoMod(behindItsFloor("github.com/MUKE-coder/sentinel/v2", "v2.2.1")),
	})
	found := fired(report, "framework-library-behind")
	if len(found) != 1 || !strings.Contains(found[0].Fix, "grit upgrade") {
		t.Fatalf("want one finding pointing at grit upgrade, got %+v", found)
	}
}

func TestSentinelCountingPerProcess(t *testing.T) {
	report := run(t, map[string]string{"apps/api/internal/routes/routes.go": `package routes

func Setup() {
	sentinel.MountE(r, db, sentinel.Config{})
}
`})
	found := fired(report, "rate-limits-per-process")
	if len(found) != 1 || found[0].Level != "warning" {
		t.Fatalf("want one warning, got %+v", found)
	}

	// No Redis to share them with: nothing to say.
	report = run(t, map[string]string{
		"apps/api/internal/routes/routes.go": "package routes\n\nfunc Setup() {\n\tsentinel.MountE(r, db, sentinel.Config{})\n}\n",
		".env":                               strings.Replace(cleanProject()[".env"], "REDIS_HOST=localhost", "", 1),
	})
	if found := fired(report, "rate-limits-per-process"); len(found) != 0 {
		t.Fatalf("a project with no Redis reported: %+v", found)
	}
}

func TestPublicAllowlistPublishingAHeldBackColumn(t *testing.T) {
	report := run(t, map[string]string{"apps/api/internal/handlers/invoice_public.go": "package handlers\n\n" +
		"type publicInvoice struct {\n" +
		"\tID        string  `json:\"id\"`\n" +
		"\tNumber    string  `json:\"number\"`\n" +
		"\tCostPrice float64 `json:\"cost_price\"`\n" +
		"}\n"})
	found := fired(report, "public-allowlist-sensitive")
	if len(found) != 1 || !strings.Contains(found[0].Resource, "cost_price") {
		t.Fatalf("want one finding for cost_price, got %+v", found)
	}
}

func TestNotAGritProject(t *testing.T) {
	if _, err := Run(t.TempDir()); err == nil {
		t.Fatal("a directory with no API should be refused, not reported as clean")
	}
}

// A topic written to the outbox with no relay covering it is a queue that only
// grows: the write succeeds, the transaction commits, and the row sits at
// pending forever. Nothing at run time says so.
func TestOutboxTopicWithNoRelay(t *testing.T) {
	enqueues := "package services\n\n" +
		"func (s *LedgerService) transfer(tx *gorm.DB) error {\n" +
		"\treturn outbox.Enqueue(tx, \"ledger.transfer\", payload, outbox.Key(ref))\n" +
		"}\n"

	report := run(t, map[string]string{"apps/api/internal/services/ledger.go": enqueues})
	found := fired(report, "outbox-topic-undelivered")
	if len(found) != 1 {
		t.Fatalf("expected one finding, got %d", len(found))
	}
	if found[0].Resource != "ledger.transfer" {
		t.Errorf("the finding names %q", found[0].Resource)
	}

	// With a relay whose prefix covers it, there is nothing to say.
	relay := "package main\n\n" +
		"func main() {\n" +
		"\trelay := &outbox.Relay{DB: db, TopicPrefix: \"ledger.\", Deliver: send}\n" +
		"\trelay.Start(ctx)\n" +
		"}\n"
	report = run(t, map[string]string{
		"apps/api/internal/services/ledger.go": enqueues,
		"apps/api/cmd/ledgerrelay/main.go":     relay,
	})
	if f := fired(report, "outbox-topic-undelivered"); len(f) != 0 {
		t.Errorf("a covered topic was reported: %s", f[0].Message)
	}

	// A relay with no prefix drains everything.
	report = run(t, map[string]string{
		"apps/api/internal/services/ledger.go": enqueues,
		"apps/api/cmd/relay/main.go":           "package main\n\nvar r = &outbox.Relay{DB: db, Deliver: send}\n",
	})
	if f := fired(report, "outbox-topic-undelivered"); len(f) != 0 {
		t.Errorf("a relay with no prefix covers every topic: %s", f[0].Message)
	}

	// The event bus's own topics are covered by the relay the framework starts,
	// and that relay names its prefix through a constant.
	report = run(t, map[string]string{
		"apps/api/internal/events/durable.go": "package events\n\n" +
			"const durableTopicPrefix = \"event:\"\n\n" +
			"func start(db *gorm.DB) {\n" +
			"\trelay := &outbox.Relay{DB: db, Deliver: deliverDurable, TopicPrefix: durableTopicPrefix}\n" +
			"\trelay.Start(ctx)\n}\n",
		"apps/api/internal/events/bus.go": "package events\n\n" +
			"func publish(tx *gorm.DB) error {\n" +
			"\treturn outbox.Enqueue(tx, \"event:invoice.created\", payload)\n}\n",
	})
	if f := fired(report, "outbox-topic-undelivered"); len(f) != 0 {
		t.Errorf("the event bus runs its own relay: %s", f[0].Message)
	}
}

// The check reads code, not documentation. The outbox package's own comment
// shows an Enqueue call, and reporting a project for a line of prose is how a
// linter loses its audience.
func TestOutboxCheckIgnoresComments(t *testing.T) {
	report := run(t, map[string]string{
		"apps/api/internal/outbox/outbox.go": "package outbox\n\n" +
			"// Enqueue writes a message.\n" +
			"//\n" +
			"//\treturn outbox.Enqueue(tx, \"orders.created\", order, outbox.Key(order.ID))\n" +
			"func Enqueue() {}\n",
	})
	if f := fired(report, "outbox-topic-undelivered"); len(f) != 0 {
		t.Errorf("a doc comment was read as code: %s", f[0].Message)
	}
}

// The built-in users and ticket lists use paginate since v3.282.0, so their
// handlers declare a list config the way generated resources do. Counted as
// resources, they made grit doctor fail on a project fresh from grit new:
// "User has encrypted fields" and "Ticket references a user but is not scoped".
func TestABuiltInListConfigIsNotAResource(t *testing.T) {
	report := run(t, map[string]string{
		"apps/api/internal/models/ticket.go": "package models\n\n" +
			"type Ticket struct {\n" +
			"\tID     string `gorm:\"primaryKey\" json:\"id\"`\n" +
			"\tUserID string `gorm:\"size:36;index\" json:\"user_id\"`\n" +
			"\tUser   User   `gorm:\"foreignKey:UserID\" json:\"user,omitempty\"`\n" +
			"}\n",
		"apps/api/internal/handlers/ticket.go": "package handlers\n\n" +
			"var ticketListConfig = paginate.Config{Searchable: []string{\"subject\"}}\n",
	})
	for _, r := range report.Resources {
		if r == "Ticket" {
			t.Fatalf("a built-in with a list config and no bulk request was read as a resource: %v", report.Resources)
		}
	}
	if len(report.Findings) != 0 {
		t.Fatalf("a built-in list config produced findings: %+v", report.Findings)
	}
}

// The three conventions a machine can check.
//
// All three build cleanly, log nothing, and leave something quietly broken,
// which is the only kind of rule a check earns its place for.

func TestAWorkspaceWithoutTheNodeLinker(t *testing.T) {
	// A Next app, and a workspace file that forgets the setting.
	report := run(t, map[string]string{
		"pnpm-workspace.yaml":      "packages:\n  - \"apps/*\"\n",
		"apps/web/next.config.mjs": "export default {}\n",
	})

	found := fired(report, "pnpm-node-linker-missing")
	if len(found) != 1 {
		t.Fatalf("%d findings for a workspace with no nodeLinker", len(found))
	}
	if found[0].Level != "error" {
		t.Errorf("level is %q; without this every Next page throws", found[0].Level)
	}
	if !strings.Contains(found[0].Message, "_interop_require_wildcard") {
		t.Errorf("the message does not name the symptom: %s", found[0].Message)
	}
}

func TestAWorkspaceWithTheNodeLinkerIsFine(t *testing.T) {
	report := run(t, map[string]string{
		"pnpm-workspace.yaml":      "nodeLinker: hoisted\n\npackages:\n  - \"apps/*\"\n",
		"apps/web/next.config.mjs": "export default {}\n",
	})
	if found := fired(report, "pnpm-node-linker-missing"); len(found) != 0 {
		t.Fatalf("a correct workspace was reported: %s", found[0].Message)
	}
}

// No Next app means nothing to break, so saying nothing is right.
func TestAWorkspaceWithNoNextApp(t *testing.T) {
	report := run(t, map[string]string{
		"pnpm-workspace.yaml": "packages:\n  - \"apps/*\"\n",
	})
	if found := fired(report, "pnpm-node-linker-missing"); len(found) != 0 {
		t.Fatalf("a project with no Next app was reported: %s", found[0].Message)
	}
}

func TestAppURLPointingAtTheWrongPort(t *testing.T) {
	env := cleanProject()[".env"] + "\nAPP_PORT=9000\nAPP_URL=http://localhost:8080\n"
	report := run(t, map[string]string{".env": env})

	found := fired(report, "app-url-port-mismatch")
	if len(found) != 1 {
		t.Fatalf("%d findings for APP_URL on the wrong port", len(found))
	}
	if !strings.Contains(found[0].Message, "9000") || !strings.Contains(found[0].Message, "8080") {
		t.Errorf("the message does not name both ports: %s", found[0].Message)
	}
}

func TestAppURLMatchingAppPortIsFine(t *testing.T) {
	env := cleanProject()[".env"] + "\nAPP_PORT=9000\nAPP_URL=http://localhost:9000\n"
	report := run(t, map[string]string{".env": env})
	if found := fired(report, "app-url-port-mismatch"); len(found) != 0 {
		t.Fatalf("a matching pair was reported: %s", found[0].Message)
	}
}

// A deployed APP_URL is behind a proxy on 443 and has no business matching
// APP_PORT. Reporting it would be noise on every real deployment.
func TestADeployedAppURLIsNotCompared(t *testing.T) {
	env := cleanProject()[".env"] + "\nAPP_PORT=9000\nAPP_URL=https://app.example.com\n"
	report := run(t, map[string]string{".env": env})
	if found := fired(report, "app-url-port-mismatch"); len(found) != 0 {
		t.Fatalf("a deployed URL was compared to APP_PORT: %s", found[0].Message)
	}
}

func TestNextOnACaretRange(t *testing.T) {
	report := run(t, map[string]string{
		"apps/web/package.json": "{\n  \"dependencies\": {\n    \"next\": \"^16.1.6\"\n  }\n}\n",
	})

	found := fired(report, "next-not-pinned")
	if len(found) != 1 {
		t.Fatalf("%d findings for a caret on Next", len(found))
	}
	if found[0].Level != "warning" {
		t.Errorf("level is %q; a range is a risk and not yet a fault", found[0].Level)
	}
}

func TestNextPinnedExactlyIsFine(t *testing.T) {
	report := run(t, map[string]string{
		"apps/web/package.json": "{\n  \"dependencies\": {\n    \"next\": \"16.1.6\"\n  }\n}\n",
	})
	if found := fired(report, "next-not-pinned"); len(found) != 0 {
		t.Fatalf("an exact pin was reported: %s", found[0].Message)
	}
}

// Scout is opt-in, so a project that never added it must stay silent: a check
// that fires on every project is a check people learn to scroll past.
func TestScoutAbsentIsNotAFinding(t *testing.T) {
	report := run(t, nil)
	for _, f := range fired(report, "default-credentials") {
		if strings.Contains(f.Resource, "SCOUT") {
			t.Fatalf("a project without Scout reported %s: %s", f.Resource, f.Message)
		}
	}
}

// Enabled with no password is the quiet failure: Scout logs a line, does not
// mount, and whoever set SCOUT_ENABLED=true believes a scanner is running.
func TestScoutEnabledWithNoPasswordDoesNotMount(t *testing.T) {
	report := run(t, map[string]string{".env": cleanProject()[".env"] +
		"\nSCOUT_ENABLED=true\nSCOUT_PASSWORD=\n"})
	var found []Finding
	for _, f := range fired(report, "default-credentials") {
		if f.Resource == "SCOUT_PASSWORD" {
			found = append(found, f)
		}
	}
	if len(found) != 1 || !strings.Contains(found[0].Message, "does not mount") {
		t.Fatalf("want one finding saying Scout does not mount, got %+v", found)
	}
}

func TestScoutEnabledWithAGuessablePassword(t *testing.T) {
	report := run(t, map[string]string{".env": cleanProject()[".env"] +
		"\nSCOUT_ENABLED=true\nSCOUT_PASSWORD=scout\n"})
	var found []Finding
	for _, f := range fired(report, "default-credentials") {
		if f.Resource == "SCOUT_PASSWORD" {
			found = append(found, f)
		}
	}
	if len(found) != 1 || !strings.Contains(found[0].Message, "guessable") {
		t.Fatalf("want one finding about a guessable password, got %+v", found)
	}
}

// A real password is the configuration this check exists to allow.
func TestScoutProperlyConfiguredIsSilent(t *testing.T) {
	report := run(t, map[string]string{".env": cleanProject()[".env"] +
		"\nSCOUT_ENABLED=true\nSCOUT_PASSWORD=ac3f91b20d7e4a658cc1\n"})
	for _, f := range fired(report, "default-credentials") {
		if f.Resource == "SCOUT_PASSWORD" {
			t.Fatalf("a configured Scout still reported: %s", f.Message)
		}
	}
}

// grit#206, first half: --confidential generates the stricter scope, and the
// check only knew the plain one, so seven correctly scoped resources were
// reported as wide open. grit doctor exits non-zero and is documented as a CI
// gate, which made the quickest route to a green pipeline dropping the flag.
func TestAConfidentialResourceIsNotReportedAsUnscoped(t *testing.T) {
	src := cleanProject()["apps/api/internal/services/invoice.go"]
	src = strings.ReplaceAll(src, `authz.ScopeOwned(ctx, query, "user_id")`,
		`authz.ScopeConfidential(ctx, query, "user_id", "invoices.confidential")`)
	src = strings.ReplaceAll(src, `authz.ScopeOwned(ctx, scope, "user_id")`,
		`authz.ScopeConfidential(ctx, scope, "user_id", "invoices.confidential")`)
	src = strings.ReplaceAll(src, `authz.ScopeOwned(ctx, rows, "user_id")`,
		`authz.ScopeConfidential(ctx, rows, "user_id", "invoices.confidential")`)
	src = strings.ReplaceAll(src, "authz.Owns(ctx, &item)",
		`authz.OwnsConfidential(ctx, &item, "invoices.confidential")`)

	report := run(t, map[string]string{"apps/api/internal/services/invoice.go": src})
	if found := fired(report, "owned-resource-unscoped"); len(found) > 0 {
		for _, f := range found {
			t.Errorf("%s: %s", f.Resource, f.Message)
		}
		t.Fatalf("a --confidential resource was reported as unscoped %d time(s); it is scoped "+
			"more strictly, not less, and this check exits non-zero", len(found))
	}
}

// grit#206, second half: every per-resource check skipped every resource whose
// name is more than one word.
//
// The handler map dropped any file with an underscore in it, on the reasoning
// that those are the generator's extra handlers. CartItem lives in
// cart_item.go. A project reported "9 resource(s)" while having 19, and which
// nine depended on how they happened to be named.
func TestAResourceWhoseNameIsTwoWordsIsSeen(t *testing.T) {
	files := map[string]string{
		"apps/api/internal/models/cart_item.go": `package models

type CartItem struct {
	ID       string ` + "`" + `json:"id"` + "`" + `
	UserID   string ` + "`" + `json:"user_id" owner:"true"` + "`" + `
	Quantity int    ` + "`" + `json:"quantity"` + "`" + `
}

func (c *CartItem) GetOwnerID() string { return c.UserID }
`,
		"apps/api/internal/handlers/cart_item.go": `package handlers

type BulkCartItemRequest struct {
	IDs []string ` + "`" + `json:"ids"` + "`" + `
}
`,
		// Unscoped, so this also proves the resource is not merely counted but
		// actually checked.
		"apps/api/internal/services/cart_item.go": `package services

var cartItemListConfig = paginate.Config{Searchable: []string{"quantity"}}

func (s *CartItemService) List(ctx context.Context, p paginate.Params, archived string) error {
	return nil
}
`,
	}
	report := run(t, files)

	var seen bool
	for _, r := range report.Resources {
		if r == "CartItem" {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("CartItem is not in %v, so every check that walks the resources skipped it", report.Resources)
	}

	found := fired(report, "owned-resource-unscoped")
	var forCartItem int
	for _, f := range found {
		if strings.Contains(f.Resource, "CartItem") {
			forCartItem++
		}
	}
	if forCartItem == 0 {
		t.Errorf("CartItem is owned and nothing scopes it, and no check said so: %+v", found)
	}
}

// A sub-handler is still not mistaken for a resource's own. cart_item.go is
// the CartItem handler; product_import.go is not the ProductImport handler,
// because there is no such model.
func TestASubHandlerIsNotAResource(t *testing.T) {
	report := run(t, map[string]string{
		"apps/api/internal/handlers/invoice_import.go": `package handlers

type BulkInvoiceImportRequest struct{}
`,
	})
	for _, r := range report.Resources {
		if r == "InvoiceImport" {
			t.Error("an import handler was counted as a resource of its own")
		}
	}
	if len(report.Resources) != 1 || report.Resources[0] != "Invoice" {
		t.Errorf("resources=%v, want [Invoice]", report.Resources)
	}
}

// The grid, which was not checked at all and was the one way into an owned
// table that ignored ownership (grit#205).
func TestTheGridIsCheckedForOwnership(t *testing.T) {
	src := cleanProject()["apps/api/internal/services/invoice.go"]
	src = strings.Replace(src, `	rows = authz.ScopeOwned(ctx, rows, "user_id")
`, "", 1)

	report := run(t, map[string]string{"apps/api/internal/services/invoice.go": src})
	found := fired(report, "owned-resource-unscoped")
	if len(found) != 1 || found[0].Resource != "InvoiceService.BulkEdit" {
		t.Fatalf("want one finding for BulkEdit, got %+v", found)
	}
}

func TestBulkCreateIsCheckedForTheOwnerStamp(t *testing.T) {
	src := cleanProject()["apps/api/internal/services/invoice.go"]
	src = strings.Replace(src, `		item.UserID = authz.UserIDFrom(ctx)
`, "", 1)

	report := run(t, map[string]string{"apps/api/internal/services/invoice.go": src})
	found := fired(report, "owned-resource-unscoped")
	if len(found) != 1 || found[0].Resource != "InvoiceService.BulkCreate" {
		t.Fatalf("want one finding for BulkCreate, got %+v", found)
	}
}
