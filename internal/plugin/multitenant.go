package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func init() { Register(multitenantPlugin()) }

// multitenantPlugin adds organizations, per-organization roles, and automatic
// query scoping.
//
// Deliberately a plugin rather than core: most apps are single-tenant, and
// putting org_id on every table is a schema decision no framework should make
// for you.
//
// Design notes:
//
//   - **No subdomains.** The active organization comes from a header
//     (X-Organization-ID) or the session. Subdomain routing forces DNS and TLS
//     decisions on every deployment and breaks local development.
//
//   - **Membership carries the role**, so a user is Editor in one organization
//     and Viewer in another. This reuses the existing roles table rather than
//     inventing a parallel permission system, and it's why user↔role was made
//     many-to-many in v3.66.0 — no breaking migration was needed here.
//
//   - **Scoping is automatic**, via a GORM callback. The reference
//     implementation this was modelled on hand-writes `Where("business_id = ?")`
//     447 times across 33 files; one missed call is a cross-tenant data leak.
//     Making it structural means a developer cannot forget it — they have to
//     opt OUT explicitly, which is visible in review.
func multitenantPlugin() Plugin {
	return Plugin{
		Name: "multitenant",
		// 2.1.0 adds the organization profile (identity, tax, address and a
		// stored logo) with an editable, availability-checked slug.
		Version: "2.1.0",
		Summary: "Organization onboarding, profile, invitations, members, and automatic query scoping",
		Description: `Adds multi-tenancy where one user belongs to many organizations, holding a
 different role in each, with invitation emails and organization management.

  • Organization + OrganizationMember models
  • Active organization resolved from a header or the session — no subdomains
  • Automatic org scoping on every query via a GORM callback, so a forgotten
    WHERE cannot leak data across tenants
  • Per-organization permissions, reusing the roles you already have
  • Expiring, revocable email invitations and verified-email acceptance
  • Fixed owner/admin/member roles with organization-specific display labels

Requires the roles system (Grit v3.66.0+).`,

		NextSteps: []string{
			"Run migrations:  cd apps/api && go run cmd/migrate/main.go",
			"Add `tenant.Owned` to every model that belongs to an organization",
			"Until you do, a model is shared: scoping only applies to models that have OrgID",
			"The API resolves the active organization itself: the only membership, or the one last worked in. A client sends X-Organization-ID only to override that",
			"The admin gets a switcher, which appears once somebody belongs to two organizations",
			"Invitation emails use the project's configured mail service; set GRIT_WEB_URL if the web app is on another origin",
			"Invitation expiry defaults to 7 days; GRIT_ORG_INVITATION_TTL accepts a duration from 1h to 720h",
			"Organization logos use the project's configured storage driver; the profile screen uploads through the API",
			"Read internal/tenant/tenant.go for how to opt a query OUT of scoping",
		},

		Files:      multitenantFiles,
		Injections: multitenantInjections,
		Preflight:  multitenantPreflight,
	}
}

// multitenantPreflight checks that cors.go can be told about a header.
//
// This plugin's middleware reads X-Organization-ID, and registers it from an
// init() so that removing the plugin removes the header too. That needs
// middleware.AllowRequestHeader, which projects scaffolded before v3.411.17 do
// not have: without it the install would write a tenant.go that does not
// compile, which is a worse outcome than not installing.
func multitenantPreflight(ctx Context) error {
	api := ctx.APIRoot
	if api == "" {
		api = ctx.Root
	}
	path := filepath.Join(api, "internal", "middleware", "cors.go")
	data, err := os.ReadFile(path)
	if err != nil {
		// No cors.go at all is not this plugin's business to diagnose. The
		// injections that follow will fail on their own targets with a clearer
		// message than anything invented here.
		return nil
	}
	if strings.Contains(string(data), "AllowRequestHeader") {
		return nil
	}
	return fmt.Errorf("this project's internal/middleware/cors.go writes its CORS allow list as a string literal, " +
		"and this plugin needs middleware.AllowRequestHeader to register X-Organization-ID.\n" +
		"Run `grit upgrade` first: it reshapes that list, keeping every header already in it")
}

func multitenantFiles(ctx Context) map[string]string {
	api := "apps/api"
	if ctx.Architecture == "single" {
		api = "."
	}
	p := func(rel string) string {
		if api == "." {
			return rel
		}
		return api + "/" + rel
	}

	files := map[string]string{
		p("internal/models/organization.go"):              mtOrganizationModel(ctx),
		p("internal/models/organization_invitation.go"):   mtInvitationModel(ctx),
		p("internal/tenant/tenant.go"):                    mtTenantPackage(ctx),
		p("internal/tenant/tenant_test.go"):               mtTenantTests(ctx),
		p("internal/middleware/tenant.go"):                mtMiddleware(ctx),
		p("internal/middleware/tenant_resolve_test.go"):   mtMiddlewareTests(ctx),
		p("internal/handlers/organization.go"):            mtHandler(ctx),
		p("internal/handlers/organization_invitation.go"): mtInvitationHandler(ctx),
		// Without this, grit seed leaves a tenant project with no organization
		// in it, and every customer-facing screen answers 400.
		p("internal/database/organizations_seeder.go"): mtOrganizationsSeeder(ctx.Module),
	}

	// The switcher, for a project that has an admin to put it in.
	//
	// Without it the plugin is unusable by the reader it exists for: the API
	// resolves the active organization from a header, and nothing in a
	// generated client ever set one, so somebody who belongs to two
	// organizations could not choose between them (grit#141).
	//
	// The header itself is the framework's, in lib/active-org.ts and the
	// api-core interceptor, and is inert until something sets a value. Only
	// the part that is genuinely about organizations lives here.
	// The panel exists as its own app in a triple and embedded in the web app
	// in a double. It gets the selector and nothing else: choosing the active
	// organization is what a platform screen needs. Managing an organization
	// belongs to its members, in the account area of the web app, never in the
	// panel that also carries /system.
	if ctx.Architecture == "triple" || ctx.Architecture == "full" || ctx.Architecture == "double" {
		files[adminFile(ctx, "hooks/use-organizations.ts")] = adminSource(ctx, mtOrganizationsHook())
		files[adminFile(ctx, "components/chrome/OrganizationSwitcher.tsx")] = adminSource(ctx, mtOrganizationSwitcher())
	}
	if ctx.Architecture == "triple" || ctx.Architecture == "double" || ctx.Architecture == "full" {
		if ctx.Frontend == "next" {
			files["apps/web/hooks/use-organizations.ts"] = mtWebOrganizationHook()
			files["apps/web/components/OrganizationSwitcher.tsx"] = mtWebOrganizationSwitcher(mtOrganizationPath(ctx))
			files["apps/web/lib/organization-client.ts"] = mtOrganizationClient("apiClient", "(process.env.NEXT_PUBLIC_ADMIN_URL || \"http://localhost:3001\") + \"/login\"")
			files["apps/web/app/invitations/accept/page.tsx"] = mtWebInvitationPage(mtOrganizationPath(ctx))
			// Sign-up step two, and the file that routes people into it. A new
			// account in a tenant-scoped project cannot read anything until it
			// belongs somewhere, so the dashboard is not where it goes first.
			files["apps/web/app/onboarding/organization/page.tsx"] = mtWebOnboardingPage()
			files["apps/web/components/dashboard/TeamCard.tsx"] = mtWebDashboardCards()
			// Inside the signed-in customer area when the project has one.
			//
			// app/account/organization is a sibling of app/(app)/account, not
			// a child of it, so the organization screen rendered with no
			// sidebar, no header and none of the layout's guard: a page that
			// looked like it belonged to a different application.
			//
			// The two are also different URLs, which this comment used to
			// deny. A group in parentheses is stripped from the path, so
			// app/(app)/organization answers at /organization, while "account"
			// in the other branch is a real segment. Every link to the screen
			// has to be told which one, and until v3.594.0 none of them were:
			// the switcher and the invitation page both pointed at
			// /account/organization, so in a --saas project the navbar's
			// "Create or join an organization" and the link offered after
			// accepting an invitation were both 404s.
			if mtHasCustomerArea(ctx) {
				files["apps/web/app/(app)/organization/page.tsx"] = mtWebOrganizationPage()
			} else {
				files["apps/web/app/account/organization/page.tsx"] = mtWebOrganizationPage()
			}
		} else {
			// A Vite app keeps code under src/, exports `api` rather than
			// `apiClient`, and has no framework active-org module, so the client
			// half ships with the plugin here.
			files["apps/web/src/hooks/use-organizations.ts"] = mtTanStackWebOrganizationHook()
			files["apps/web/src/components/OrganizationSwitcher.tsx"] = mtWebOrganizationSwitcher(mtDefaultOrganizationPath)
			files["apps/web/src/lib/active-org.ts"] = mtTanStackActiveOrg(ctx)
			files["apps/web/src/lib/organization-client.ts"] = mtOrganizationClient("api", "(import.meta.env.VITE_ADMIN_URL || \"http://localhost:3001\") + \"/login\"")
			files["apps/web/src/pages/invitation-accept.tsx"] = mtWebInvitationPage(mtDefaultOrganizationPath)
			files["apps/web/src/pages/organization.tsx"] = mtWebOrganizationPage()
			files["apps/web/src/routes/invitations.accept.tsx"] = `import { createFileRoute } from "@tanstack/react-router";
import Page from "@/pages/invitation-accept";

export const Route = createFileRoute("/invitations/accept")({ component: Page });
`
			files["apps/web/src/routes/account.organization.tsx"] = `import { createFileRoute } from "@tanstack/react-router";
import Page from "@/pages/organization";

export const Route = createFileRoute("/account/organization")({ component: Page });
`
		}
	}
	if ctx.Root != "" {
		if _, err := os.Stat(filepath.Join(ctx.Root, "apps", "expo", "app", "_layout.tsx")); err == nil {
			files["apps/expo/components/organization-switcher.tsx"] = mtExpoSwitcher()
			files["apps/expo/app/invitations/accept.tsx"] = mtExpoInvitationPage()
		}
	}

	return files
}

// mtDefaultOrganizationPath is the URL the organization screen answers at when
// there is no signed-in customer area, and the path spelled into the templates.
const mtDefaultOrganizationPath = "/account/organization"

// mtOrganizationPath is where the organization screen actually answers.
//
// With the customer area the page is app/(app)/organization, and a route group
// in parentheses is not part of the URL, so it is served at /organization.
// Without it the page is app/account/organization, where "account" is a real
// segment. A link that assumes one in a project built the other way is a 404.
func mtOrganizationPath(ctx Context) string {
	if ctx.Frontend == "next" && mtHasCustomerArea(ctx) {
		return "/organization"
	}
	return mtDefaultOrganizationPath
}

// mtLinkOrganization points a generated file's organization links at the URL
// this project serves. TestEveryOrganizationLinkMatchesThePage holds the result
// against the file map, because a link added later without this is a 404
// nobody meets until they accept an invitation.
func mtLinkOrganization(source, path string) string {
	if path == mtDefaultOrganizationPath {
		return source
	}
	return strings.ReplaceAll(source, mtDefaultOrganizationPath, path)
}

// mtHasCustomerArea reports whether this project has the signed-in customer
// area that grit add web-auth writes. The organization screens belong inside
// it: they are a customer's own settings, not an operator's.
func mtHasCustomerArea(ctx Context) bool {
	if ctx.Root == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(ctx.Root, "apps", "web", "app", "(app)"))
	return err == nil && info.IsDir()
}

func multitenantInjections(ctx Context) []Injection {
	api := "apps/api"
	if ctx.Architecture == "single" {
		api = "."
	}
	p := func(rel string) string {
		if api == "." {
			return rel
		}
		return api + "/" + rel
	}

	injections := []Injection{
		{
			File:   p("internal/models/user.go"),
			Marker: "// grit:models",
			Code:   "\t\t&Organization{},\n\t\t&OrganizationMember{},\n\t\t&OrganizationInvitation{},",
		},
		{
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:handlers",
			Code: "\torgHandler := handlers.NewOrganizationHandler(db, svc.Storage)\n" +
				"\torgInvitationHandler := handlers.NewOrganizationInvitationHandler(db, svc.Mailer)",
		},
		{
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:imports",
			Code:   "\t\"" + ctx.Module + "/internal/tenant\"",
		},
		{
			// Turn the scoping on. Without this the callbacks that add the
			// org filter and stamp OrgID on insert are never installed, so
			// every tenant-owned model is read and written unscoped: the
			// package is present, correct, and doing nothing.
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:handlers",
			Code: "\t// Installs the GORM callbacks that scope every tenant-owned model.\n" +
				"\t// Without it tenant.Owned is just a column.\n" +
				"\tif err := tenant.RegisterScoping(db); err != nil {\n" +
				"\t\tlog.Fatalf(\"tenant scoping: %v\", err)\n" +
				"\t}",
		},
		{
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:imports",
			Code:   "\t\"" + ctx.Module + "/internal/notify\"",
		},
		{
			// Claim a notification per organization rather than globally.
			//
			// Without this the first organization a sweep reaches claims
			// "invoice-overdue:42" and no other organization is ever notified
			// about its own invoice 42. The failure is invisible: the log says
			// the notification was sent, and it was, to somebody else.
			//
			// Assigned here rather than from an init in the tenant package,
			// which cannot import notify: notify reads models, and in a
			// multitenant project models embeds tenant.Owned, so that import is
			// a cycle. routes.go already imports both.
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:handlers",
			Code: "\t// Notification claims are per organization: see internal/notify.\n" +
				"\tnotify.Scope = func(ctx context.Context) string {\n" +
				"\t\tid, _ := tenant.FromContext(ctx)\n" +
				"\t\treturn id\n" +
				"\t}",
		},
		{
			// And put the active organization on the request context for those
			// callbacks to read. Mounted after auth, because membership is
			// verified against the authenticated user.
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:middleware:protected",
			Code:   "\tprotected.Use(middleware.Tenant(db))",
		},
		{
			// The staff group carries every DELETE and every bulk route. With the
			// middleware only on the protected group, those requests never
			// resolved an organization, so the scoping callback failed closed and
			// deleting a tenant-owned row answered 500. Found by building a
			// project with the plugin and trying to delete something.
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:middleware:staff",
			Code:   "\tstaff.Use(middleware.Tenant(db))",
		},
		{
			// And the admin group, for the same reason: an admin-only endpoint
			// that reads a tenant-owned model needs to know which organization it
			// is reading.
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:middleware:admin",
			Code:   "\tadmin.Use(middleware.Tenant(db))",
		},
		{
			// Public, and outside the API-key group: the invitation page has to
			// ask what a link is before anybody can sign in. The token is the
			// credential; nothing but the invitation's own fields is returned.
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:routes:custom",
			Code:   "\tv1.GET(\"/organization-invitations/preview\", orgInvitationHandler.Preview)",
		},
		{
			File:   p("internal/routes/routes.go"),
			Marker: "// grit:routes:protected",
			Code: `		// Organizations. Listing and switching are available to any signed-in
		// user — they need to see the orgs they belong to before one is active.
		protected.GET("/organizations", orgHandler.MyOrganizations)
		protected.GET("/organizations/archived", orgHandler.MyArchivedOrganizations)
		protected.POST("/organizations", orgHandler.Create)
		protected.GET("/organizations/slug-availability", orgHandler.SlugAvailable)
		protected.GET("/organizations/:id", orgHandler.Get)
		protected.PATCH("/organizations/:id", orgHandler.Update)
		protected.POST("/organizations/:id/logo", orgHandler.UploadLogo)
		protected.DELETE("/organizations/:id/logo", orgHandler.RemoveLogo)
		protected.GET("/organizations/:id/members", orgHandler.Members)
		protected.POST("/organizations/:id/members", orgHandler.AddMember)
		protected.DELETE("/organizations/:id/members/:userId", orgHandler.RemoveMember)
		protected.DELETE("/organizations/:id/membership", orgHandler.Leave)
		protected.POST("/organizations/:id/invitations", orgInvitationHandler.Create)
		protected.GET("/organizations/:id/invitations", orgInvitationHandler.List)
		protected.DELETE("/organizations/:id/invitations/:invitationId", orgInvitationHandler.Revoke)
		protected.POST("/organizations/:id/invitations/:invitationId/resend", orgInvitationHandler.Resend)
		protected.POST("/organization-invitations/accept", orgInvitationHandler.Accept)
		protected.PATCH("/organizations/:id/role-labels", orgHandler.UpdateLabels)
		protected.POST("/organizations/:id/transfer-owner", orgHandler.TransferOwner)
		protected.POST("/organizations/:id/archive", orgHandler.Archive)
		protected.POST("/organizations/:id/restore", orgHandler.Restore)

		// An organization's own roles. Any member may read them; the owner, a
		// platform administrator, or a member holding orgroles.manage may
		// write them. See grit#130.
		protected.GET("/organizations/:id/roles", orgHandler.Roles)
		protected.POST("/organizations/:id/roles", orgHandler.CreateRole)
		protected.PUT("/organizations/:id/roles/:roleId", orgHandler.UpdateRole)
		protected.DELETE("/organizations/:id/roles/:roleId", orgHandler.DeleteRole)`,
		},
	}

	// And the bar the switcher sits in, where the admin layout has a marker
	// the upgrade respects. The navbar would be the obvious home and is the
	// wrong one: it is rewritten by every upgrade and has no marker, so the
	// switcher would vanish from a project that upgraded (grit#141).
	if ctx.Architecture == "triple" || ctx.Architecture == "full" || ctx.Architecture == "double" {
		layout := adminDir(ctx) + "/components/layout/admin-layout.tsx"
		// An embedded panel imports through @admin/, the standalone one
		// through @/. The wrong alias compiles to nothing the app uses.
		switcher := "@/components/chrome/OrganizationSwitcher"
		if ctx.Architecture == "double" {
			switcher = "@admin/components/chrome/OrganizationSwitcher"
		}
		injections = append(injections,
			Injection{
				File:   layout,
				Marker: "// grit:layout:imports",
				Code:   `import { OrganizationSwitcher } from "` + switcher + `";`,
			},
			Injection{
				File:   layout,
				Marker: "{/* grit:layout:banner */}",
				Code:   "        <OrganizationSwitcher />",
			},
		)
		if ctx.Frontend == "next" {
			injections = append(injections,
				// The signed-in shell, not the marketing navbar. Switching which
				// organisation you are working in is something you do inside the
				// product; on the landing page it is a control with nothing to act
				// on, and it asked the API for a list before anybody had signed in.
				Injection{File: "apps/web/app/(app)/layout.tsx", Marker: "// grit:app-imports", Optional: true, Code: `import { OrganizationSwitcher } from "@/components/OrganizationSwitcher";`},
				Injection{File: "apps/web/app/(app)/layout.tsx", Marker: "{/* grit:app-header */}", Optional: true, Code: `              <OrganizationSwitcher />`},
			)
		}
	}
	if (ctx.Architecture == "double" || ctx.Architecture == "triple" || ctx.Architecture == "full") && ctx.Frontend == "tanstack" {
		injections = append(injections,
			Injection{File: "apps/web/src/routes/__root.tsx", Marker: "// grit:web-org-imports", Optional: true, Code: `import { OrganizationSwitcher } from "@/components/OrganizationSwitcher";`},
			Injection{File: "apps/web/src/routes/__root.tsx", Marker: "{/* grit:web-org-switcher */}", Optional: true, Code: `      <OrganizationSwitcher />`},
		)
	}
	if ctx.Root != "" {
		if _, err := os.Stat(filepath.Join(ctx.Root, "apps", "expo", "app", "_layout.tsx")); err == nil {
			injections = append(injections,
				Injection{File: "apps/expo/app/_layout.tsx", Marker: "// grit:mobile-imports", Optional: true, Code: `import { OrganizationSwitcher } from "@/components/organization-switcher";`},
				Injection{File: "apps/expo/app/_layout.tsx", Marker: "{/* grit:mobile-tenant-switcher */}", Optional: true, Code: `      {isAuthenticated ? <OrganizationSwitcher /> : null}`},
				Injection{File: "apps/expo/lib/api.ts", Marker: "// grit:mobile-active-organization", Optional: true, Code: `    const activeOrganizationID = await SecureStore.getItemAsync("active_org_id");
    if (activeOrganizationID) headers["X-Organization-ID"] = activeOrganizationID;`},
			)
		}
	}

	// The customer sidebar, when there is one. Optional: a project with no
	// customer area has no marker, and that is not a failed install.
	//
	// Both halves together, because an entry naming an icon the layout does
	// not import does not compile, and that file is the one every signed-in
	// page renders through.
	if mtHasCustomerArea(ctx) {
		injections = append(injections,
			Injection{
				File:     "apps/web/app/(app)/layout.tsx",
				Marker:   "// grit:nav-icons",
				Code:     "import { Building2 } from \"lucide-react\";",
				Optional: true,
			},
			Injection{
				File:     "apps/web/app/(app)/layout.tsx",
				Marker:   "// grit:nav",
				Code:     "  { href: \"/organization\", label: \"Organization\", icon: Building2 },",
				Optional: true,
			},
		)
	}

	// The demo organization, after the users it attaches to. The core seeder
	// runs SeedUsers first, so Jane exists by the time this runs.
	injections = append(injections, Injection{
		File:   p("internal/database/seed.go"),
		Marker: "// grit:seeders",
		Code: "\tif err := SeedOrganizations(db); err != nil {\n" +
			"\t\treturn fmt.Errorf(\"seeding organizations: %w\", err)\n" +
			"\t}",
	})

	// Organization setup becomes the first thing a new account does. One
	// injected line rather than a replacement file: see webAfterSignupTS.
	injections = append(injections, Injection{
		File:   "apps/web/lib/after-signup.ts",
		Marker: "// grit:signup-steps",
		Code:   "  \"/onboarding/organization\",",
		// A project with no customer-facing web app has no such file.
		Optional: true,
	})

	// The team, on the dashboard: a headcount beside the other tiles and
	// the people themselves in a panel under them.
	injections = append(injections,
		Injection{File: "apps/web/app/(app)/dashboard/page.tsx", Marker: "// grit:dashboard-imports", Optional: true,
			Code: `import { TeamCard, TeamStat } from "@/components/dashboard/TeamCard";`},
		Injection{File: "apps/web/app/(app)/dashboard/page.tsx", Marker: "{/* grit:dashboard-stats */}", Optional: true,
			Code: `        <TeamStat />`},
		Injection{File: "apps/web/app/(app)/dashboard/page.tsx", Marker: "{/* grit:dashboard-panels */}", Optional: true,
			Code: `        <TeamCard />`},
	)

	return injections
}

// mtOrganizationModel emits the Organization + membership models.
func mtOrganizationModel(ctx Context) string {
	src := `package models

import (
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/ids"
)

// Organization is a tenant.
//
// Slug exists for human-readable URLs and API calls; it is NOT used for
// subdomain routing, which this plugin deliberately avoids.
type Organization struct {
	ID          string ~gorm:"primarykey;size:36" json:"id"~
	Name        string ~gorm:"size:160;not null" json:"name" binding:"required"~
	Slug        string ~gorm:"size:160;uniqueIndex;not null" json:"slug"~
	Description string ~gorm:"size:500" json:"description"~
	OwnerLabel   string ~gorm:"size:40;not null;default:Owner" json:"owner_label"~
	AdminLabel   string ~gorm:"size:40;not null;default:Admin" json:"admin_label"~
	MemberLabel  string ~gorm:"size:40;not null;default:Member" json:"member_label"~

	// Profile. Every field is optional except the name: a project that only
	// wants organizations, not invoices, should not be asked for a tax id.
	LogoURL     string  ~gorm:"size:500" json:"logo_url"~
	Website     string  ~gorm:"size:300" json:"website"~
	LegalName   string  ~gorm:"size:200" json:"legal_name"~
	// A pointer so "not provided" is NULL and not "". A unique index on a
	// string column makes the second organization with no tax id collide in
	// MySQL, which swallows NULL but not empty strings; every database allows
	// many NULLs.
	TaxID       *string ~gorm:"size:64;uniqueIndex" json:"tax_id,omitempty"~
	TaxCountry  string  ~gorm:"size:2" json:"tax_country"~
	AddressLine1 string ~gorm:"size:200" json:"address_line1"~
	AddressLine2 string ~gorm:"size:200" json:"address_line2"~
	City        string  ~gorm:"size:120" json:"city"~
	Region      string  ~gorm:"size:120" json:"region"~
	PostalCode  string  ~gorm:"size:32" json:"postal_code"~
	Country     string  ~gorm:"size:2" json:"country"~

	// OwnerID is the user who created the organization. Kept separate from
	// membership roles so an owner can't be locked out by a permission change.
	OwnerID string ~gorm:"size:36;index" json:"owner_id"~

	// not null, but no default: a column default makes Active:false unstorable
	// on create, because GORM omits zero-valued fields from the INSERT. An
	// organization created suspended would come back live.
	Active    bool           ~gorm:"not null" json:"active"~
	Version   int            ~gorm:"not null;default:1" json:"version"~
	CreatedAt time.Time      ~json:"created_at"~
	UpdatedAt time.Time      ~json:"updated_at"~
	DeletedAt gorm.DeletedAt ~gorm:"index" json:"-"~
}

func (o *Organization) BeforeCreate(tx *gorm.DB) error {
	if o.ID == "" {
		o.ID = ids.New()
	}
	return nil
}

func (o *Organization) BeforeUpdate(tx *gorm.DB) error {
	tx.Statement.SetColumn("version", gorm.Expr("version + 1"))
	return nil
}

// OrganizationMember links a user to an organization WITH a role.
//
// The role lives on the membership, not the user, which is what lets someone be
// an Editor in one organization and a Viewer in another. RoleID points at the
// existing roles table — this plugin adds no parallel permission system.
type OrganizationMember struct {
	UserID         string ~gorm:"primaryKey;size:36;index" json:"user_id"~
	OrganizationID string ~gorm:"primaryKey;size:36;index" json:"organization_id"~
	RoleID         string ~gorm:"size:36;index" json:"role_id"~
	Role           string ~gorm:"size:24;not null;default:member" json:"role"~

	// When this person last worked in this organization, so the server can
	// answer "which organization" for somebody who belongs to several and
	// named none. Before it existed that request resolved to no organization
	// at all, which is why every client had to remember a choice and send it
	// on every request. A remembered choice is the thing that goes stale.
	//
	// Nullable on purpose: nil means never used, which is not the same as
	// used at the zero time, and the resolver treats the two differently.
	LastUsedAt *time.Time ~gorm:"index" json:"last_used_at,omitempty"~

	// No DeletedAt: soft-delete tombstones collide with the composite primary
	// key when someone is re-invited, which surfaces as a unique-constraint
	// error on an operation that should be idempotent.
	CreatedAt time.Time ~json:"created_at"~
	UpdatedAt time.Time ~json:"updated_at"~
}

func (OrganizationMember) TableName() string { return "organization_members" }
`
	return strings.ReplaceAll(strings.ReplaceAll(src, "~", "`"), "{{MODULE}}", ctx.Module)
}

// mtTenantPackage emits the scoping engine — the security-critical part.
func mtTenantPackage(ctx Context) string {
	src := `// Package tenant provides organization scoping.
//
// The important piece here is RegisterScoping: it installs GORM callbacks that
// add "WHERE org_id = ?" to every query against a tenant-owned model, using the
// active organization on the request context.
//
// Why automatic rather than per-query: hand-written scoping fails open. A
// developer who forgets one WHERE clause creates a cross-tenant data leak that
// no test catches, because the query returns MORE rows rather than erroring.
// Making it structural inverts that — you must opt out explicitly, and the
// opt-out is visible in code review.
package tenant

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"

	"` + ctx.Module + `/internal/respond"
)

type ctxKey string

const orgKey ctxKey = "grit.org_id"

// ErrNoOrganization is returned when an operation needs an active organization
// and none is set.
//
// It carries its own response code, so a handler that simply returns it answers
// 400 NO_ORGANIZATION with a message the caller can act on. Before that it fell
// through respond.WriteError to an opaque 500: "Failed to fetch deals", for a
// request whose only problem was not naming an organization.
var ErrNoOrganization error = noOrganizationError{}

type noOrganizationError struct{}

func (noOrganizationError) Error() string {
	return "no active organization: the account is a member of none, or this context was built without one"
}

// ErrorCode makes this a respond.Coded error.
func (noOrganizationError) ErrorCode() respond.Code { return respond.CodeNoOrganization }

// ColumnName is the column that marks a row as belonging to an organization.
//
// One name, in one place, because three things have to agree about it: the
// struct tag on Owned, the WHERE clause the callbacks add, and anything that
// asks whether a table is tenant-owned at all (the per-organization role
// endpoints do, to decide what an owner may delegate). They were three
// separate literals.
const ColumnName = "org_id"

// Owned marks a model as belonging to an organization.
//
// Embed it in any model that holds tenant data:
//
//	type Invoice struct {
//	    ID string
//	    tenant.Owned
//	    ...
//	}
//
// The scoping callbacks look for the OrgID column, so embedding this is what
// opts a table into isolation.
type Owned struct {
	OrgID string ~gorm:"size:36;index;not null" json:"org_id"~
}

// WithOrg returns a context carrying the active organization.
func WithOrg(ctx context.Context, orgID string) context.Context {
	return context.WithValue(ctx, orgKey, orgID)
}

// FromContext reads the active organization.
func FromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(orgKey).(string)
	return id, ok && id != ""
}

// skipKey marks a *gorm.DB session as exempt from scoping.
const skipKey = "tenant:skip"

// Unscoped returns a session that bypasses organization scoping.
//
// For genuinely cross-tenant work: platform admin screens, background jobs
// that sweep every organization, migrations. Every call is a deliberate,
// greppable decision:
//
//	tenant.Unscoped(db).Find(&all)
//
// The Session call is what makes the returned handle safe to keep in a
// variable, and it is not optional. Set returns GORM's chainable instance,
// which shares one Statement across every call made on it, so a kept handle
// carries the previous call's WHERE clause and its error into the next one:
//
//	tx = tenant.Unscoped(tx)
//	tx.Where("slug = ?", slug).Take(&existing)  // ErrRecordNotFound
//	return tx.Create(&org).Error                // also "record not found"
//
// The Create inherits both. Two reads through one handle combine their
// conditions and match nothing. Nothing about the failure points at scoping,
// which is why this is worth a line of explanation rather than a line of
// code.
func Unscoped(db *gorm.DB) *gorm.DB {
	return db.Set(skipKey, true).Session(&gorm.Session{})
}

// RegisterScoping installs the callbacks. Call once at startup, after opening
// the database:
//
//	tenant.RegisterScoping(db)
func RegisterScoping(db *gorm.DB) error {
	if err := db.Callback().Query().Before("gorm:query").Register("tenant:query", scope); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register("tenant:update", scope); err != nil {
		return err
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register("tenant:delete", scope); err != nil {
		return err
	}
	// Row, and it is not optional.
	//
	// GORM's Scan does not go through the Query callback. It calls Rows(),
	// which executes the ROW processor:
	//
	//	func (db *DB) Scan(dest any) *DB { ... tx.Rows() ... }
	//	func (db *DB) Rows() (*sql.Rows, error) { tx.callbacks.Row().Execute(tx) }
	//
	// So without this line db.Model(&Order{}).Scan(&out) reads every
	// organization's rows while Find, First and Pluck are all scoped
	// correctly. The ordinary reads behaving is what hides it.
	//
	// It is the aggregate paths that use Scan, which is the worst case: the
	// generated insights (paginate/insights.go) build their series and their
	// breakdowns with it, so an org's own admin screen counted everybody's
	// rows.
	//
	// Raw SQL has no parsed schema, so hasOrgColumn is false and a
	// db.Raw(...).Scan(...) is still the caller's own responsibility.
	if err := db.Callback().Row().Before("gorm:row").Register("tenant:row", scope); err != nil {
		return err
	}
	// Create stamps the org id rather than filtering, so a new row can't be
	// written into the wrong tenant (or none).
	return db.Callback().Create().Before("gorm:create").Register("tenant:create", stamp)
}

// hasOrgColumn reports whether the statement's model is tenant-owned.
func hasOrgColumn(db *gorm.DB) bool {
	if db.Statement == nil || db.Statement.Schema == nil {
		return false
	}
	return db.Statement.Schema.LookUpField("OrgID") != nil
}

func skipped(db *gorm.DB) bool {
	if v, ok := db.Get(skipKey); ok {
		if b, ok := v.(bool); ok && b {
			return true
		}
	}
	return false
}

// scope adds the organization filter to reads and writes.
func scope(db *gorm.DB) {
	if db.Error != nil || skipped(db) || !hasOrgColumn(db) {
		return
	}
	orgID, ok := FromContext(db.Statement.Context)
	if !ok {
		// No active organization on a tenant-owned model. Fail CLOSED: erroring
		// is noisy, but returning every tenant's rows is a data breach.
		// Use tenant.Unscoped(db) where that's genuinely intended.
		db.AddError(ErrNoOrganization)
		return
	}
	db.Statement.AddClause(orgClause(db, orgID))
}

// stamp sets OrgID on insert.
//
// ReflectValue is a struct for db.Create(&row) and a SLICE for
// db.Create(&rows), which is the ordinary GORM way to insert several rows at
// once. Passing a slice to field.Set panics inside reflect rather than
// returning an error, so before this handled both kinds, a batch insert of
// any tenant-owned model took the process down: an import, a join table, any
// hand-written code doing the normal thing.
func stamp(db *gorm.DB) {
	if db.Error != nil || skipped(db) || !hasOrgColumn(db) {
		return
	}
	orgID, ok := FromContext(db.Statement.Context)
	if !ok {
		db.AddError(ErrNoOrganization)
		return
	}
	field := db.Statement.Schema.LookUpField("OrgID")
	if field == nil {
		return
	}

	switch db.Statement.ReflectValue.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < db.Statement.ReflectValue.Len(); i++ {
			stampOne(db, field, db.Statement.ReflectValue.Index(i), orgID)
		}
	case reflect.Struct:
		stampOne(db, field, db.Statement.ReflectValue, orgID)
	}
}

// stampOne fills OrgID on a single row.
//
// reflect.Indirect because a []*Widget yields pointer elements, and a pointer
// has no fields to set either.
func stampOne(db *gorm.DB, field *schema.Field, row reflect.Value, orgID string) {
	row = reflect.Indirect(row)
	if row.Kind() != reflect.Struct {
		return
	}
	// Only fill an empty value, so an explicit assignment still wins.
	if v, zero := field.ValueOf(db.Statement.Context, row); zero || v == "" {
		_ = field.Set(db.Statement.Context, row, orgID)
	}
}

// ForEach runs fn once per active organization, with the organization set on
// the context fn receives.
//
// The shape every scheduled sweep in a multitenant app needs, and the one a
// project reported writing by hand in a 278-line billing file (grit#179):
// loop the organizations, set the tenant, do the work. Four lines of
// boilerplate per job, and the third one is a cross-tenant data leak if it is
// forgotten.
//
//	func billingSweep(ctx context.Context, db *gorm.DB) error {
//		return tenant.ForEach(ctx, db, func(ctx context.Context, orgID string) error {
//			return sendOverdueReminders(ctx, db)
//		})
//	}
//
// Inside fn, db reads and writes scoped to that organization, because the
// scoping callbacks read the context fn was handed. Pass that ctx down: a
// query made with the outer context is either unscoped or refused, depending
// on the model.
//
// # One organization's failure does not stop the others
//
// fn is called for every organization even when an earlier one fails, and the
// errors come back joined. A sweep that stops at the first failure leaves
// every organization after it in the order unprocessed, and the symptom is one
// customer saying their invoices stopped arriving while everybody else's kept
// coming, which is not a bug anybody can read off a stack trace.
//
// # Which organizations, and why ids rather than rows
//
// Active, not soft-deleted, in a stable order, and the list is taken once:
// reading it per iteration makes a long sweep's behaviour depend on when a row
// changed.
//
// Read by table name and not through models.Organization, which this package
// cannot reference: models embeds tenant.Owned, so importing it here is an
// import cycle. That is also why fn is handed an id rather than a row. A job
// that needs the organization's name or its billing details reads it from its
// own package, where models is importable, and the ctx it was given scopes
// nothing it has to pass along by hand.
//
// Unscoped, because the organizations table is not itself tenant-owned, and
// the soft-delete condition is spelled out: a query made by table name does
// not get GORM's deleted_at scope, so without it a sweep would process every
// organization anybody had ever deleted.
func ForEach(ctx context.Context, db *gorm.DB, fn func(context.Context, string) error) error {
	var ids []string
	if err := Unscoped(db).WithContext(ctx).
		Table("organizations").
		Where("active = ? AND deleted_at IS NULL", true).
		Order("id").
		Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("listing organizations: %w", err)
	}

	var failures []error
	for _, id := range ids {
		// Cancellation is the one reason to stop early: the process is going
		// away, and the organizations left are swept by whoever runs next
		// rather than left out of a run that reported success.
		if err := ctx.Err(); err != nil {
			failures = append(failures, fmt.Errorf("stopped partway through %d organizations: %w", len(ids), err))
			break
		}
		if err := fn(WithOrg(ctx, id), id); err != nil {
			failures = append(failures, fmt.Errorf("organization %s: %w", id, err))
		}
	}
	return errors.Join(failures...)
}

// orgClause builds the WHERE fragment, qualified with the table name so it
// stays correct when the query joins.
func orgClause(db *gorm.DB, orgID string) clause.Where {
	table := db.Statement.Table
	if table == "" && db.Statement.Schema != nil {
		table = db.Statement.Schema.Table
	}
	return clause.Where{Exprs: []clause.Expression{
		clause.Eq{
			Column: clause.Column{Table: table, Name: ColumnName},
			Value:  orgID,
		},
	}}
}
`
	return strings.ReplaceAll(src, "~", "`")
}
