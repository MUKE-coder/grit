package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/codefmt"
	"github.com/MUKE-coder/grit/v3/internal/manifest"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// injectAll injects code into all existing files that have markers.
// apiVersion mirrors the APIVersion constant emitted into a scaffolded
// project's internal/routes/routes.go. It only affects the paths written into
// docs.Route(...) keys — gindocs matches overrides on the exact gin path, so a
// mismatch here silently produces an undocumented endpoint rather than an
// error. If you change APIVersion in internal/scaffold/api_files.go, change
// this with it.
const apiVersion = "v1"

func (g *Generator) injectAll(names Names) error {
	apiRoot := g.APIRoot()
	sharedRoot := g.SharedRoot()
	adminRoot := g.AdminRoot()

	// 1. Inject model into AutoMigrate
	modelFile := filepath.Join(apiRoot, "internal", "models", "user.go")
	if fileExists(modelFile) {
		if err := injectBefore(modelFile, "// grit:models",
			fmt.Sprintf("\t\t&%s{},", names.Pascal)); err != nil {
			return fmt.Errorf("injecting model: %w", err)
		}
		fmt.Println("  ✓ Injected model into AutoMigrate")
	}

	// 2. Inject model into GORM Studio (inline, before the marker)
	//
	// Except a --confidential resource. Studio browses tables directly, below
	// the service layer, so it would hand an administrator exactly the rows
	// the flag exists to withhold, through a URL the admin panel links to.
	//
	// In every environment, not only production: a development-only exemption
	// is the kind that reaches production by accident. The cost is that
	// debugging this table means psql, which is a fair price for a guarantee
	// somebody is relying on.
	routesFile := filepath.Join(apiRoot, "internal", "routes", "routes.go")
	if fileExists(routesFile) && !g.Definition.Confidential {
		if err := injectInline(routesFile, "/* grit:studio */",
			fmt.Sprintf("&models.%s{}, ", names.Pascal)); err != nil {
			return fmt.Errorf("injecting studio model: %w", err)
		}
		fmt.Println("  ✓ Injected model into GORM Studio")
	} else if g.Definition.Confidential {
		fmt.Println("  · GORM Studio skipped: --confidential keeps these rows out of the table browser")
	}

	// 2b. Register the model with the sync registry so desktop clients
	// can push/pull it via /api/sync. Tolerant of older projects that
	// don't have the // grit:sync marker yet.
	if fileExists(routesFile) {
		// A resource with no declared policy keeps the plain Register call it
		// has always had, so a project without policies produces byte-identical
		// routes.go to one generated before they existed.
		register := fmt.Sprintf("\tsyncRegistry.Register(\"%s\", &models.%s{})", names.PluralSnake, names.Pascal)
		if literal := g.Definition.Sync.GoLiteral(); literal != "" {
			register = fmt.Sprintf("\tsyncRegistry.RegisterWithPolicy(\"%s\", &models.%s{}, %s)",
				names.PluralSnake, names.Pascal, literal)
		}
		if err := injectBefore(routesFile, "// grit:sync", register); err == nil {
			fmt.Println("  ✓ Registered model with sync registry")
		}
	}

	// 3 and 4, when the project has a route registry: one file holding this
	// resource's handler and every route that reaches it.
	//
	// Everything below this branch is the older path, which edits routes.go in
	// four places. It stays for projects generated before the registry existed
	// and not yet upgraded; `grit upgrade` adds the registry, after which new
	// resources get their own file and the ones already inline keep working
	// where they are.
	splitRoutes, err := g.writeResourceRoutes(names)
	if err != nil {
		return err
	}
	if splitRoutes {
		fmt.Printf("  ✓ Routes in internal/routes/%s_routes.go\n", names.Snake)
	}

	// 3. Inject handler init
	if !splitRoutes && fileExists(routesFile) {
		// v3.31.33 -- if the resource has file fields, wire Storage so
		// the Create/Update flows can do immediate S3 cleanup on
		// replace and mark uploads as claimed.
		hasFileFields := false
		for _, f := range g.Definition.Fields {
			if f.IsFileField() {
				hasFileFields = true
				break
			}
		}
		what, err := ensureHandlerInit(routesFile, names.Camel, names.Pascal, hasFileFields)
		if err != nil {
			return err
		}
		fmt.Println("  " + what)
	}

	// 4. Inject routes (role-restricted or default split)
	//
	// Skipped entirely when this resource is already wired, however it was
	// written. Restoring routes somebody deliberately moved is not a favour:
	// the app stops booting, and the panic names Gin rather than the generator.
	if !splitRoutes && fileExists(routesFile) {
		wired := false
		if data, err := os.ReadFile(routesFile); err == nil {
			var where string
			wired, where = routesAlreadyWired(string(data), names.Camel+"Handler")
			if wired {
				fmt.Printf("  • Routes for %s already registered, leaving them alone\n", names.Plural)
				fmt.Printf("    found: %s\n", where)
				fmt.Printf("    Delete them from internal/routes/routes.go to have them regenerated.\n")
			}
		}
		if wired {
			// fall through to the rest of injectAll
		} else if len(g.Roles) > 0 {
			// Role-restricted: inject all routes into // grit:routes:custom as a group
			roleArgs := make([]string, len(g.Roles))
			for i, r := range g.Roles {
				roleArgs[i] = fmt.Sprintf("%q", r)
			}
			rolesStr := strings.Join(roleArgs, ", ")
			customRoutes := fmt.Sprintf(`	// %s routes (restricted to %s)
	%sGroup := protected.Group("/%s")
	%sGroup.Use(middleware.RequireRole(%s))
	{
		%sGroup.GET("", %sHandler.List)
		%sGroup.GET("/export", %sHandler.Export)
		%sGroup.GET("/:id", %sHandler.GetByID)
		%sGroup.GET("/:id/pdf", %sHandler.PDF)
		%sGroup.POST("", %sHandler.Create)
		%sGroup.PUT("/:id", %sHandler.Update)
		%sGroup.PATCH("/:id", %sHandler.Patch)
		%sGroup.DELETE("/:id", %sHandler.Delete)
		%sGroup.POST("/bulk", %sHandler.Bulk)
	}`,
				names.PluralPascal, strings.Join(g.Roles, ", "),
				names.Camel, names.Plural,
				names.Camel, rolesStr,
				names.Camel, names.Camel,
				names.Camel, names.Camel,
				names.Camel, names.Camel,
				names.Camel, names.Camel,
				names.Camel, names.Camel,
				names.Camel, names.Camel,
				names.Camel, names.Camel,
				names.Camel, names.Camel,
				names.Camel, names.Camel)
			if err := injectBefore(routesFile, "// grit:routes:custom", customRoutes); err != nil {
				return fmt.Errorf("injecting role-restricted routes: %w", err)
			}
			fmt.Printf("  ✓ Injected role-restricted routes (%s)\n", strings.Join(g.Roles, ", "))
		} else {
			// Default: CRUD in protected, DELETE in admin
			protectedRoutes := fmt.Sprintf(`		protected.GET("/%s", %sHandler.List)
		protected.GET("/%s/export", %sHandler.Export)
		protected.POST("/%s/import", %sHandler.Import)
		protected.GET("/%s/import/template", %sHandler.Template)
		protected.GET("/%s/:id", %sHandler.GetByID)
		protected.GET("/%s/:id/pdf", %sHandler.PDF)
		protected.POST("/%s", %sHandler.Create)
		protected.PUT("/%s/:id", %sHandler.Update)
		protected.PATCH("/%s/:id", %sHandler.Patch)`,
				names.Plural, names.Camel,
				names.Plural, names.Camel,
				names.Plural, names.Camel,
				names.Plural, names.Camel,
				names.Plural, names.Camel,
				names.Plural, names.Camel,
				names.Plural, names.Camel,
				names.Plural, names.Camel,
				names.Plural, names.Camel)
			if err := injectBefore(routesFile, "// grit:routes:protected", protectedRoutes); err != nil {
				return fmt.Errorf("injecting protected routes: %w", err)
			}
			fmt.Println("  ✓ Injected protected routes")

			// Bulk lives with DELETE rather than with PATCH: it can delete, and
			// a route is only as protected as its most destructive branch.
			adminRoutes := fmt.Sprintf(`		admin.DELETE("/%s/:id", %sHandler.Delete)
		admin.POST("/%s/bulk", %sHandler.Bulk)`,
				names.Plural, names.Camel,
				names.Plural, names.Camel)
			if err := injectBefore(routesFile, "// grit:routes:admin", adminRoutes); err != nil {
				return fmt.Errorf("injecting admin routes: %w", err)
			}
			fmt.Println("  ✓ Injected admin routes")
		}
	}

	// 4b. Step Sentinel's WAF aside for a richtext body, on both the public and
	// the /admin routes. Outside the splitRoutes branch: the exclusion list
	// lives in routes.go either way.
	if g.Definition.HasRichtext() {
		if injectWAFRichtext(routesFile, names) {
			fmt.Println("  ✓ Excluded the richtext routes from WAF body inspection")
		}
	}

	// 5a. Document the resource in the API reference.
	//
	// gindocs infers paths and status codes from the router but attaches a
	// schema only where an override hands it a concrete type — so without this
	// every endpoint renders as "No Body" at /docs. Paths use the gin form
	// (":id", not "{id}") because that is what applyRouteOverrides matches on.
	//
	// Tolerated silently on older projects: a scaffold from before v3.116 has
	// no grit:docs markers, and failing the whole generate over a missing
	// reference entry would be a poor trade.
	// The reference moved out of routes.go into apidocs.go in v3.154.0, taking
	// its markers with it. A project generated before that still has them in
	// routes.go, so try the new home and fall back to the old one rather than
	// silently documenting nothing.
	docsFile := filepath.Join(apiRoot, "internal", "routes", "apidocs.go")
	if !fileExists(docsFile) {
		docsFile = routesFile
	}

	if fileExists(docsFile) {
		if err := injectInline(docsFile, "/* grit:docs:models */",
			fmt.Sprintf("&models.%s{}, ", names.Pascal)); err == nil {
			fmt.Println("  ✓ Registered model with the API reference")
		}

		base := "/api/" + apiVersion + "/" + names.Plural

		// Which errors each route declares.
		//
		// A reader of the reference should not have to trigger an error to find
		// out it exists. Every route here says what it can answer and names the
		// code, because the code is what a client branches on: the status only
		// groups them. See /docs/backend/errors for the full catalogue.
		unauthorized := ".\n\t\tResponse(401, handlers.ErrorResponse{}, \"UNAUTHORIZED: the access token is missing, expired or rejected\")"
		validation := ".\n\t\tResponse(422, handlers.ErrorResponse{}, \"VALIDATION_ERROR: a field is missing or not acceptable; error.details maps each field to why\")"
		notFound := ".\n\t\tResponse(404, handlers.ErrorResponse{}, \"NOT_FOUND: no such row, or none this caller may see\")"
		conflict := ".\n\t\tResponse(409, handlers.ErrorResponse{}, \"VERSION_CONFLICT: the row changed since the version in If-Match; the body carries the current one\")"

		// 403 is only declared where it is reachable. On a resource nothing
		// scopes, every authenticated caller may write, so declaring a FORBIDDEN
		// would be documenting an answer that never comes.
		forbidden := ""
		if g.Definition.OwnedBy != "" || len(g.Roles) > 0 || g.Definition.TenantOwned {
			forbidden = ".\n\t\tResponse(403, handlers.ErrorResponse{}, \"FORBIDDEN: authenticated, and not allowed to do this\")"
		}
		// An owned resource answers 404 rather than 403 for somebody else's row,
		// on purpose: a wrong guess must not be distinguishable from a right one.
		ownedNote := ""
		if g.Definition.OwnedBy != "" {
			ownedNote = " (a row owned by somebody else answers 404, not 403, so a wrong guess cannot be told from a right one)"
		}

		docsRoutes := fmt.Sprintf(`	docs.Route("GET %s").
		Summary("List %s").
		Response(200, []models.%s{}, "A page of %s%s")%s%s
	docs.Route("POST %s").
		Summary("Create a %s").
		RequestBody(handlers.Create%sRequest{}).
		Response(201, models.%s{}, "Created")%s%s%s
	docs.Route("GET %s/:id").
		Summary("Get one %s").
		Response(200, models.%s{}, "The %s")%s%s%s
	docs.Route("PUT %s/:id").
		Summary("Update a %s").
		RequestBody(handlers.Update%sRequest{}).
		Response(200, models.%s{}, "Updated")%s%s%s%s%s
	docs.Route("DELETE %s/:id").
		Summary("Delete a %s").
		Response(204, nil, "Deleted")%s%s%s`,
			base, names.Plural, names.Pascal, names.Plural, ownedNote, unauthorized, forbidden,
			base, names.Lower, names.Pascal, names.Pascal, unauthorized, forbidden, validation,
			base, names.Lower, names.Pascal, names.Lower, unauthorized, forbidden, notFound,
			base, names.Lower, names.Pascal, names.Pascal, unauthorized, forbidden, notFound, validation, conflict,
			base, names.Lower, unauthorized, forbidden, notFound)

		docsRoutes = g.appendOnlyDocs(docsRoutes)
		if err := injectBefore(docsFile, "// grit:docs:routes:end", docsRoutes); err == nil {
			fmt.Println("  ✓ Documented the endpoints at /docs")
		}
	}

	// 5b. v3.31.20 — inject a dispatch case into the form-share submit
	// service so public submissions can create records of this resource.
	dispatchFile := filepath.Join(apiRoot, "internal", "services", "form_share_dispatch.go")
	if fileExists(dispatchFile) {
		labelExpr := pickLabelExpr(g.Definition.Fields)
		dispatchCase := fmt.Sprintf(`	case %q:
		item := &models.%s{}
		body, _ := json.Marshal(fields)
		if err := json.Unmarshal(body, item); err != nil {
			return nil, fmt.Errorf("decoding %s body: %%w", err)
		}
		if err := db.Create(item).Error; err != nil {
			return nil, fmt.Errorf("creating %s: %%w", err)
		}
		return &SharedResourceSubmission{ID: item.ID, Label: %s}, nil
`,
			names.Pascal,
			names.Pascal,
			names.Pascal,
			names.Pascal,
			labelExpr,
		)
		if err := injectBefore(dispatchFile, "// grit:form-share:dispatch", dispatchCase); err != nil {
			return fmt.Errorf("injecting form-share dispatch: %w", err)
		}
		// v3.31.43: inject a matching case into PublicFields so the
		// public form renders the right inputs. The reflection helper
		// PublicFields(...) takes a model pointer and walks its struct
		// tags -- no per-resource field list to maintain here.
		fieldsCase := fmt.Sprintf(`	case %q:
		return reflectPublicFields(&models.%s{})
`,
			names.Pascal,
			names.Pascal,
		)
		if err := injectBefore(dispatchFile, "// grit:form-share:fields", fieldsCase); err != nil {
			// Pre-v3.31.43 projects don't have the fields marker yet.
			// Surface a warning so the operator knows to add it but
			// don't fail the whole generate -- the dispatch case
			// landed fine.
			fmt.Println("  ⚠ form-share:fields marker missing; public form will fall back to no-fields. Add `// grit:form-share:fields` to services/form_share_dispatch.go inside PublicFields().")
		} else {
			fmt.Println("  ✓ Injected form-share fields case")
		}

		// v3.31.50: register the resource in the dropdown the admin's
		// New Share modal pulls from. Pre-v3.31.50 projects don't have
		// the marker yet -- warn instead of failing.
		registeredEntry := fmt.Sprintf("		%q,\n", names.Pascal)
		if err := injectBefore(dispatchFile, "// grit:form-share:registered", registeredEntry); err != nil {
			fmt.Println("  ⚠ form-share:registered marker missing; resource won't appear in the New Share dropdown. Add `// grit:form-share:registered` to RegisteredResources() in services/form_share_dispatch.go.")
		} else {
			fmt.Println("  ✓ Registered resource for New Share dropdown")
		}

		// Make sure the imports the case needs are present.
		if err := ensureDispatchImports(dispatchFile, g.Module); err != nil {
			return fmt.Errorf("updating dispatch imports: %w", err)
		}
		fmt.Println("  ✓ Injected form-share dispatch case")
	}

	// 5c. v3.31.44 — inject a dispatch case into the resource-stats
	// service so the per-resource dashboard widgets (Total + sparkline
	// + Latest N) can compute stats for this resource. The case key is
	// the plural snake name -- matches the slug the dashboard uses for
	// the URL.
	statsFile := filepath.Join(apiRoot, "internal", "services", "resource_stats_dispatch.go")
	if fileExists(statsFile) {
		statsCase := fmt.Sprintf(`	case %q:
		return reflectiveResourceStats(db, resourceName, &models.%s{}, filter)
`,
			names.Plural,
			names.Pascal,
		)
		if err := injectBefore(statsFile, "// grit:resource-stats:dispatch", statsCase); err != nil {
			// Pre-v3.31.44 projects don't have the marker yet.
			// Surface a warning so the operator knows to add it but
			// don't fail the whole generate -- the dashboard widget
			// will just render an error state for this resource until
			// the marker is added (or the project is re-scaffolded).
			fmt.Println("  ⚠ resource-stats:dispatch marker missing; dashboard widget for " + names.Plural + " will be unavailable. Add `// grit:resource-stats:dispatch` to services/resource_stats_dispatch.go inside ComputeResourceStats().")
		} else {
			fmt.Println("  ✓ Injected resource-stats dispatch case")
		}
	}

	// 5c-ii. The same case, in the chart service (grit#348).
	//
	// This is a SECOND injection and not a second beneficiary of the one
	// above. chart_dispatch.go carries the same marker name and its own doc
	// comment used to claim that "the chart service shares the v3.31.44 marker
	// so one generator injection covers both", which is not how injectBefore
	// works: one call, one file. So every resource generated since the chart
	// builder was split off had working stat tiles and a dead Insights panel,
	// answering CHART_FAILED, and the comment is the reason nobody looked.
	//
	// Its own fileExists gate and its own warning, because a project can have
	// one file and not the other: the chart builder arrived three releases
	// after the stats service.
	chartFile := filepath.Join(apiRoot, "internal", "services", "chart_dispatch.go")
	if fileExists(chartFile) {
		chartCase := fmt.Sprintf(`	case %q:
		return reflectiveChart(db, &models.%s{}, params)
`,
			names.Plural,
			names.Pascal,
		)
		if err := injectBefore(chartFile, "// grit:resource-stats:dispatch", chartCase); err != nil {
			fmt.Println("  ⚠ resource-stats:dispatch marker missing in the chart service; the Insights panel for " + names.Plural + " will answer CHART_FAILED. Add `// grit:resource-stats:dispatch` to services/chart_dispatch.go inside ComputeChart().")
		} else {
			fmt.Println("  ✓ Injected chart dispatch case")
		}
	}

	// 5d. Register the resource's permissions in the authz catalog, so a new
	// resource is immediately grantable in the roles UI instead of needing a
	// hand-edit. The block goes into generatedModules(), which exists purely to
	// hold machine-written entries — hand-written permissions live in
	// coreModules() where removal won't touch them.
	//
	// Roles that hold a wildcard ("*" or "<resource>.*") pick the new keys up
	// automatically, because grants are stored unexpanded.
	permsFile := filepath.Join(apiRoot, "internal", "authz", "permissions.go")
	if fileExists(permsFile) {
		// A confidential resource gains the one action that reads rows the
		// holder does not own, so it is grantable in the roles UI like any
		// other permission rather than needing a hand-edit.
		actions := "AllActions"
		if g.Definition.Confidential {
			actions = "AllActionsConfidential"
		}
		permBlock := fmt.Sprintf(`		{
			Key:  %q,
			Name: %q,
			Groups: []Group{
				{
					Key:  %q,
					Name: %q,
					Features: []Feature{
						{Key: %q, Name: %q, Actions: %s},
					},
				},
			},
		},
`,
			names.Plural, names.PluralPascal,
			names.Plural, names.PluralPascal,
			names.Plural, names.PluralPascal, actions,
		)
		// This resource's existing entry comes out first.
		//
		// injectBefore is idempotent on the text it is given, and the block
		// differs between flags only in its Actions line, so regenerating a
		// resource with a flag change appended a second entry rather than
		// replacing the first: `grit generate resource X --owned-by user
		// --confidential` over an existing X left X listed twice, with four
		// actions and then five. Harmless to Granted, which is a linear scan,
		// and it doubles the resource's rows in the admin's permission tree
		// and doubles what Keys() returns (grit#205). Fifteen resources
		// adopted the flag at once, so 75 duplicate keys.
		//
		// Inside the generated region only: a resource whose plural happens to
		// equal a hand-written module key ("content", "system") must not have
		// that module cut out from under it.
		removeGeneratedPermissionModule(permsFile, names.Plural)

		// Anchored on the END marker: injectBefore inserts above its anchor, so
		// using the start marker would place entries outside the machine-written
		// region and removal would not find them.
		if err := injectBefore(permsFile, "// grit:perms:auto-end", permBlock); err != nil {
			// Projects scaffolded before permissions shipped have no marker.
			// Don't fail the generate — the resource works, it just isn't
			// grantable until the catalog is updated.
			fmt.Println("  ⚠ perms:auto-start marker missing; " + names.Plural + " won't appear in the roles UI. Re-scaffold or add `// grit:perms:auto-start` to internal/authz/permissions.go inside generatedModules().")
		} else {
			fmt.Println("  ✓ Injected permissions into the authz catalog")
		}
	}

	// 6. Inject schema export
	schemaIndex := filepath.Join(sharedRoot, "schemas", "index.ts")
	if fileExists(schemaIndex) {
		schemaExport := fmt.Sprintf(`export {
  Create%sSchema,
  Update%sSchema,
  type Create%sInput,
  type Update%sInput,
} from "./%s";`, names.Pascal, names.Pascal, names.Pascal, names.Pascal, names.Kebab)
		if err := injectBefore(schemaIndex, "// grit:schemas", schemaExport); err != nil {
			return fmt.Errorf("injecting schema export: %w", err)
		}
		fmt.Println("  ✓ Injected schema export")
	}

	// 7. Inject type export
	typesIndex := filepath.Join(sharedRoot, "types", "index.ts")
	if fileExists(typesIndex) {
		typeExport := fmt.Sprintf(`export type { %s } from "./%s";`, names.Pascal, names.Kebab)
		if err := injectBefore(typesIndex, "// grit:types", typeExport); err != nil {
			return fmt.Errorf("injecting type export: %w", err)
		}
		fmt.Println("  ✓ Injected type export")
	}

	// 8. Inject API routes constant
	constantsIndex := filepath.Join(sharedRoot, "constants", "index.ts")
	if fileExists(constantsIndex) {
		upper := strings.ToUpper(names.Plural)
		routeConst := fmt.Sprintf(`  %s: {
    LIST: "/api/%s",
    GET: (id: number) => `+"`"+`/api/%s/${id}`+"`"+`,
    CREATE: "/api/%s",
    UPDATE: (id: number) => `+"`"+`/api/%s/${id}`+"`"+`,
    DELETE: (id: number) => `+"`"+`/api/%s/${id}`+"`"+`,
  },`, upper, names.Plural, names.Plural, names.Plural, names.Plural, names.Plural)
		if err := injectBefore(constantsIndex, "// grit:api-routes", routeConst); err != nil {
			return fmt.Errorf("injecting API routes: %w", err)
		}
		fmt.Println("  ✓ Injected API route constants")
	}

	// 9. Inject resource import into resource registry
	registryFile := filepath.Join(adminRoot, "resources", "index.ts")
	// TanStack admin: src/resources/index.ts
	if !fileExists(registryFile) {
		registryFile = filepath.Join(adminRoot, "src", "resources", "index.ts")
	}
	if fileExists(registryFile) {
		// The path depends on the layout this project is in: a flat project
		// imports "./products", a foldered one "./products/products". Reading
		// the disk rather than assuming keeps generate working on both.
		importFrom := scaffold.RegistryImportPath(names.PluralKebab)
		if fileExists(filepath.Join(filepath.Dir(registryFile), names.PluralKebab+".ts")) {
			importFrom = "./" + names.PluralKebab
		}
		resourceImport := fmt.Sprintf(`import { %sResource } from "%s";`,
			names.Camel, importFrom)
		if err := injectBefore(registryFile, "// grit:resources", resourceImport); err != nil {
			return fmt.Errorf("injecting resource import: %w", err)
		}
		fmt.Println("  ✓ Injected resource import into registry")
	}

	// 10. Inject resource into registry array
	if fileExists(registryFile) {
		resourceEntry := fmt.Sprintf(`  %sResource,`, names.Camel)
		if err := injectBefore(registryFile, "// grit:resource-list", resourceEntry); err != nil {
			return fmt.Errorf("injecting resource entry: %w", err)
		}
		fmt.Println("  ✓ Injected resource into registry list")
	}

	return nil
}

// alreadyInjected reports whether code is already present in content,
// ignoring differences in whitespace/indentation (so a gofmt'd or
// hand-reindented file still matches). This is what makes re-running
// `grit generate resource` on an existing resource idempotent: the second
// run finds each of its injections already in place and skips them, instead
// of appending duplicates that break the build (duplicate switch cases,
// routes, exports, …).
func alreadyInjected(content, code string) bool {
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	needle := norm(code)
	if needle == "" {
		return false
	}
	return strings.Contains(norm(content), needle)
}

// routesAlreadyWired reports whether this resource's handler is already
// registered on any route, in any form.
//
// alreadyInjected compares the emitted text, which makes a second
// `grit generate resource` a no-op as long as the routes still look the way the
// generator wrote them. They often do not. Moving a resource to a different
// group is a normal thing to do:
//
//	// generated
//	protected.GET("/products", productHandler.List)
//	// hand-moved, so a load test measures the request path and not JWT parsing
//	products := v1.Group("/products")
//	products.GET("", productHandler.List)
//
// The text no longer matches, so the generator re-injects, and Gin panics at
// startup with a duplicate-path error pointing at its own tree.go. The cause is
// nowhere in that stack trace.
//
// Matching on the handler instead of the text catches every rewriting of the
// same registration. It looks only at lines that register a route, so the
// handler's own construction line does not count as being wired.
func routesAlreadyWired(content, handlerVar string) (bool, string) {
	needle := handlerVar + "."
	for _, line := range strings.Split(content, "\n") {
		if !strings.Contains(line, needle) {
			continue
		}
		for _, verb := range []string{".GET(", ".POST(", ".PUT(", ".PATCH(", ".DELETE(", ".HEAD(", ".OPTIONS("} {
			if strings.Contains(line, verb) {
				return true, strings.TrimSpace(line)
			}
		}
	}
	return false, ""
}

// injectInline inserts code directly before a marker on the same line.
func injectInline(filePath, marker, code string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", filePath, err)
	}

	content := string(data)
	if alreadyInjected(content, code) {
		return nil
	}
	idx := strings.Index(content, marker)
	if idx == -1 {
		return fmt.Errorf("marker %q not found in %s", marker, filePath)
	}
	// The file is gofmt'd after the splice (below), and gofmt drops the comma
	// after the last element of a one-line list, so an element injected last
	// reads "&models.Post{} /* grit:studio */" with no comma for the check above
	// to find. Look for the bare element on the marker's own line too.
	lineStart := strings.LastIndex(content[:idx], "\n") + 1
	if elem := strings.TrimRight(code, ", "); elem != "" && strings.Contains(content[lineStart:idx], elem) {
		return nil
	}

	// Everything injected inline is one element of a comma-separated list —
	// studio models, Wails constructor params/args/assignments — so the element
	// before the marker has to be followed by a comma. It might not be: gofmt
	// drops the optional trailing comma in a single-line composite literal,
	// rewriting
	//   []interface{}{&models.User{}, /* grit:studio */}
	// as
	//   []interface{}{&models.User{} /* grit:studio */}
	// after which a naive splice yields "&models.User{} &models.Post{}", which
	// parses as a bitwise AND and fails with a mismatched-types error nowhere
	// near the real cause. Supply the separator instead of assuming it.
	// The comma goes immediately after the preceding element rather than at the
	// splice point, so the result reads "&models.User{}, &models.Post{}" and not
	// "&models.User{} , &models.Post{}".
	newContent := content[:idx] + code + content[idx:]
	for i := idx - 1; i >= 0; i-- {
		c := content[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			continue
		}
		// An empty list ends in its opening bracket; anything else is a
		// preceding element that needs separating.
		if c != ',' && c != '{' && c != '(' && c != '[' {
			newContent = content[:i+1] + "," + content[i+1:idx] + code + content[idx:]
		}
		break
	}
	// gofmt it, as the scaffold does everything it writes: the splice leaves a
	// comma before the marker comment, which gofmt removes on a one-line list,
	// so a project was not gofmt-clean after its first grit generate.
	newContent = codefmt.File(filePath, newContent)

	if err := os.WriteFile(filePath, []byte(newContent), 0644); err != nil {
		return err
	}
	manifest.Refresh(filePath)
	return nil
}

// ensureHandlerInit wires a resource's handler into routes.go, and is safe to
// run over a project that already has one.
//
// It exists because injectBefore's guard compares the whole block it is about
// to write. Regenerating a resource that has since gained a file field emits a
// block carrying "Storage: svc.Storage", which does not match the block already
// in the file, so a second "productHandler :=" was appended and the API stopped
// compiling with "no new variables on left side of :=" — a generator command
// leaving a project that does not build.
//
// So the guard is the declaration, not the body. A handler already declared is
// left as it is, because those few lines are somewhere a person may reasonably
// have added a field. The single exception is Storage: a resource that has just
// gained its first file field needs it, and without it the Create and Update
// flows skip the S3 cleanup on replace and never mark uploads claimed, silently.
//
// Returns a one-line description of what it did, for the caller to print.
func ensureHandlerInit(filePath, camel, pascal string, wantStorage bool) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", filePath, err)
	}
	content := string(data)

	decl := "\t" + camel + "Handler := &handlers." + pascal + "Handler{"
	at := strings.Index(content, decl)
	if at < 0 {
		extra := ""
		// The PDF export is branded with the app's name, from config rather
		// than read from the environment on every request.
		if strings.Contains(content, "cfg *config.Config") {
			extra += "\n\t\tAppName: cfg.AppName,"
		}
		if wantStorage {
			extra += "\n\t\tStorage: svc.Storage,"
		}
		block := fmt.Sprintf("\t%sHandler := &handlers.%sHandler{\n\t\tDB: db,%s\n\t}", camel, pascal, extra)
		if err := injectBefore(filePath, "// grit:handlers", block); err != nil {
			return "", fmt.Errorf("injecting handler: %w", err)
		}
		return "✓ Injected handler initialization", nil
	}

	// Already declared. The only edit worth making is adding Storage.
	end := strings.Index(content[at:], "\n\t}")
	if end < 0 {
		return "• Handler initialization already present, leaving it alone", nil
	}
	body := content[at : at+end]
	if !wantStorage || strings.Contains(body, "Storage:") {
		return "• Handler initialization already present, leaving it alone", nil
	}

	lineEnd := at + len(decl)
	updated := content[:lineEnd] + "\n\t\tStorage: svc.Storage," + content[lineEnd:]
	if err := os.WriteFile(filePath, []byte(updated), 0644); err != nil {
		return "", fmt.Errorf("writing %s: %w", filePath, err)
	}
	manifest.Refresh(filePath)
	return "✓ Wired Storage into the existing handler initialization", nil
}

// injectBefore finds a marker in a file and inserts code on the line before it.
func injectBefore(filePath, marker, code string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", filePath, err)
	}

	content := string(data)
	if alreadyInjected(content, code) {
		return nil
	}

	// v3.31.48 -- find the marker as a standalone line (whitespace
	// only before, whitespace or end of line after). Prior versions
	// used a raw substring match which could mis-fire when the
	// marker string appeared inside a docstring, e.g.
	// "// the // grit:form-share:fields marker." matched before the
	// actual marker line and injection landed in the comment.
	lineStart := -1
	cursor := 0
	for cursor < len(content) {
		lineEnd := strings.IndexByte(content[cursor:], '\n')
		var line string
		if lineEnd == -1 {
			line = content[cursor:]
		} else {
			line = content[cursor : cursor+lineEnd]
		}
		if strings.TrimSpace(line) == marker {
			lineStart = cursor
			break
		}
		if lineEnd == -1 {
			break
		}
		cursor += lineEnd + 1
	}
	if lineStart < 0 {
		return fmt.Errorf("marker %q not found in %s", marker, filePath)
	}

	// Insert the code before the marker line.
	newContent := content[:lineStart] + code + "\n" + content[lineStart:]

	if err := os.WriteFile(filePath, []byte(newContent), 0644); err != nil {
		return err
	}
	manifest.Refresh(filePath)
	return nil
}

// guessLucideIcon returns a Lucide icon name based on the resource name.
func guessLucideIcon(name string) string {
	lower := strings.ToLower(name)
	icons := map[string]string{
		"post":         "FileText",
		"article":      "Newspaper",
		"blog":         "Newspaper",
		"comment":      "MessageSquare",
		"category":     "FolderTree",
		"tag":          "Tag",
		"product":      "Package",
		"order":        "ShoppingCart",
		"invoice":      "Receipt",
		"payment":      "CreditCard",
		"customer":     "UserCircle",
		"user":         "Users",
		"project":      "Briefcase",
		"task":         "CheckSquare",
		"event":        "Calendar",
		"file":         "File",
		"image":        "Image",
		"media":        "Image",
		"message":      "Mail",
		"notification": "Bell",
		"setting":      "Settings",
		"role":         "Shield",
		"permission":   "Lock",
		"team":         "UsersRound",
		"company":      "Building2",
		"organization": "Building2",
		"report":       "BarChart3",
		"analytic":     "TrendingUp",
		"log":          "ScrollText",
		"page":         "FileText",
		"document":     "FileText",
		"review":       "Star",
		"subscription": "CreditCard",
		"plan":         "Gem",
		"coupon":       "Ticket",
		"discount":     "Percent",
		"shipping":     "Truck",
		"address":      "MapPin",
		"location":     "MapPin",
		"contact":      "Contact",
		"lead":         "Target",
		"deal":         "HeartHandshake",
		"pipeline":     "GitBranch",
		"workflow":     "Workflow",
		"template":     "LayoutTemplate",
		"email":        "Mail",
		"campaign":     "Megaphone",
		"survey":       "ClipboardList",
		"form":         "FormInput",
		"question":     "HelpCircle",
		"answer":       "MessageCircle",
		"ticket":       "Ticket",
		"issue":        "AlertCircle",
		"bug":          "Bug",
		"feature":      "Sparkles",
		"release":      "Rocket",
		"version":      "GitCommit",
		"deploy":       "UploadCloud",
	}

	for key, icon := range icons {
		if strings.Contains(lower, key) {
			return icon
		}
	}
	return "Database"
}

// removeGeneratedPermissionModule deletes one resource's entry from the
// machine-written region of internal/authz/permissions.go, leaving a
// hand-written entry with the same key alone.
//
// Between the two markers and nowhere else. coreModules() uses the same
// "Key:  %q," line for its own modules, so a resource pluralising to "content"
// or "system" would otherwise take a scaffold module with it.
func removeGeneratedPermissionModule(path, plural string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	src := string(raw)
	start := strings.Index(src, "// grit:perms:auto-start")
	end := strings.Index(src, "// grit:perms:auto-end")
	if start < 0 || end < 0 || end < start {
		return
	}

	region := src[start:end]
	// The block as the injection writes it: a module literal at two tabs,
	// opening on its own line, whose first field is the key. Non-greedy to the
	// first closing brace at that same indentation, which is its own: every
	// brace inside it is deeper.
	re := regexp.MustCompile(`(?s)\t\t\{\n\t\t\tKey:  ` + regexp.QuoteMeta(strconv.Quote(plural)) + `,\n.*?\n\t\t\},\n`)
	trimmed := re.ReplaceAllString(region, "")
	if trimmed == region {
		return
	}
	if err := writeRepairedGo(path, src[:start]+trimmed+src[end:]); err != nil {
		// Not fatal: the generate carries on and the duplicate is cosmetic.
		fmt.Println("  ⚠ could not remove the old permissions entry: " + err.Error())
	}
}
