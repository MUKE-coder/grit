package plugin

import (
	"os"
	"path/filepath"
)

// The Plans screen in the admin.
//
// grit#343: models.Plan's own doc comment says the pricing page, the sign-up
// flow and the admin all read one list, and that changing what you sell does
// not need a deploy. Two of those three were true. There was no admin screen
// and no write route, so the only ways to change a tier were to edit
// internal/database/plans_seeder.go and redeploy, or to open the database.
//
// v3.640.0 made it worse than untidy by adding Plan.Entitlements, which decides
// what a tier actually allows. Raising a customer-facing ceiling from 3 to 5
// became the column most worth changing without a release, and the one a
// hand-written UPDATE is most likely to get wrong: "limit" typed as "limits"
// stores perfectly and grants nothing.
//
// The issue listed adding Plan to GORM Studio as the cheaper option. It needed
// inline plugin injections plus inline removal, because the Studio marker is
// mid-line. This route needs neither: both admin registry markers
// (grit:resources and grit:resource-list) are already on lines of their own.

// stripeAdminResourcesDir is where this project keeps its admin resource
// definitions, or "" when it has no admin panel.
//
// Decided by looking for the registry on disk rather than by reading
// ctx.Architecture, for the reason internal/generate does the same: the
// registry is the file the injections have to land in, so if it is not there
// the screen has nowhere to mount. An api or mobile project has no admin, and
// a project whose admin was removed by hand is the same case.
func stripeAdminResourcesDir(ctx Context) string {
	if ctx.Root == "" {
		return ""
	}
	dir := adminFile(ctx, "resources")
	if !fileExists(filepath.Join(ctx.Root, filepath.FromSlash(dir), "index.ts")) {
		return ""
	}
	return dir
}

// stripeAdminPlanFiles are the screen's files, in whichever admin this project
// has.
func stripeAdminPlanFiles(ctx Context) map[string]string {
	dir := stripeAdminResourcesDir(ctx)
	if dir == "" {
		return nil
	}

	files := map[string]string{
		dir + "/plans/plans.ts": adminSource(ctx, stripeTemplate(ctx, "admin_plans_resource.ts.tmpl")),
		// The editor for the entitlements column. In the plugin rather than in
		// the framework's form builder because "entitlements" is a billing
		// idea, and FieldType is a closed union that should not grow one. It
		// arrives through FieldDefinition.component, which takes a component
		// and not a name in a registry, so a missing one is a compile error.
		dir + "/plans/entitlements-editor.tsx": adminSource(ctx, stripeTemplate(ctx, "admin_entitlements_editor.tsx.tmpl")),
	}

	// Written once and never again, like every other resource's overlay: it is
	// where somebody puts their own renderers, and an update that overwrote it
	// would take their work with it. The plugin's own contribution to it is one
	// line, giving entitlements its editor.
	custom := filepath.Join(ctx.Root, filepath.FromSlash(dir), "plans", "plans.custom.tsx")
	if _, err := os.Stat(custom); os.IsNotExist(err) {
		files[dir+"/plans/plans.custom.tsx"] = adminSource(ctx, stripeTemplate(ctx, "admin_plans_custom.tsx.tmpl"))
	}

	page, route := adminPageFile(ctx, "resources/plans", "plans")
	if route == "" {
		// Next: the page file is its own route, and the detail route is a
		// directory segment.
		files[page] = adminSource(ctx, stripeTemplate(ctx, "admin_plans_page.tsx.tmpl"))
		files[filepath.ToSlash(filepath.Join(filepath.Dir(page), "[id]", "page.tsx"))] =
			adminSource(ctx, stripeTemplate(ctx, "admin_plans_detail_page.tsx.tmpl"))
		return files
	}

	// TanStack: routing is the file tree, so the component cannot also be the
	// route. The generator writes resources/<slug>/index.tsx and $id.tsx under
	// _dashboard, and these match it.
	dirOf := filepath.ToSlash(filepath.Dir(route))
	files[dirOf+"/plans/index.tsx"] = stripeTanStackResourceRoute(
		"resources/plans/", "ResourcePage", "resource-page")
	files[dirOf+"/plans/$id.tsx"] = stripeTanStackResourceRoute(
		"resources/plans/$id", "ResourceDetailPage", "resource-detail-page")
	return files
}

// stripeTanStackResourceRoute is the route file TanStack Router needs.
//
// The detail page reads the id from the route rather than from props, which is
// the one structural difference from the Next pages: useParams on the route
// instead of a params promise.
func stripeTanStackResourceRoute(routeID, component, module string) string {
	if component == "ResourceDetailPage" {
		return `import { createFileRoute } from '@tanstack/react-router'
import { ResourceDetailPage } from '@/components/resource/` + module + `'
import { plansResource } from '@/resources/plans/plans'

export const Route = createFileRoute('/_dashboard/` + routeID + `')({
  component: RouteComponent,
})

function RouteComponent() {
  const { id } = Route.useParams()
  return <ResourceDetailPage resource={plansResource} id={id} />
}
`
	}
	return `import { createFileRoute } from '@tanstack/react-router'
import { ResourcePage } from '@/components/resource/` + module + `'
import { plansResource } from '@/resources/plans/plans'

export const Route = createFileRoute('/_dashboard/` + routeID + `')({
  component: () => <ResourcePage resource={plansResource} />,
})
`
}

// stripeAdminPlanInjections mount the screen in the admin's resource registry.
//
// Two markers, both already on their own line, so injectBefore is enough and
// the inline-injection work grit#343 named as the blocker for the Studio route
// is not needed here.
func stripeAdminPlanInjections(ctx Context) []Injection {
	dir := stripeAdminResourcesDir(ctx)
	if dir == "" {
		return nil
	}
	return []Injection{
		{
			File:   dir + "/index.ts",
			Marker: "// grit:resources",
			Code:   `import { plansResource } from "./plans/plans";`,
		},
		{
			File:   dir + "/index.ts",
			Marker: "// grit:resource-list",
			Code:   "  plansResource,",
		},
		// Registering a resource in the admin also puts a tile on the
		// dashboard, and the tile reads a different endpoint. Without these two
		// the screen works perfectly and the dashboard answers 500 for plans on
		// every load, showing "Total Plans 0" over a table of three.
		//
		// The dispatch is also the whitelist: only the resources named here are
		// reachable through the dashboard endpoints, which is why it is a case
		// and not reflection over the model registry.
		//
		// Optional because a project old enough to lack the marker should lose
		// the tile rather than the install.
		{
			File:     apiPath(ctx, "internal/services/resource_stats_dispatch.go"),
			Marker:   "// grit:resource-stats:dispatch",
			Optional: true,
			Code: "\tcase \"plans\":\n" +
				"\t\treturn reflectiveResourceStats(db, resourceName, &models.Plan{}, filter)\n",
		},
		{
			// A second file carrying the same marker, for the Insights charts
			// on the resource page. Named separately because one injection
			// writes one file, whatever a shared marker name suggests.
			File:     apiPath(ctx, "internal/services/chart_dispatch.go"),
			Marker:   "// grit:resource-stats:dispatch",
			Optional: true,
			Code: "\tcase \"plans\":\n" +
				"\t\treturn reflectiveChart(db, &models.Plan{}, params)\n",
		},
	}
}
