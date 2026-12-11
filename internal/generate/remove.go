package generate

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/accessgen"
	"github.com/MUKE-coder/grit/v3/internal/manifest"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// RemoveResource removes a previously generated resource — deleting files and
// reversing all marker-based injections.
func RemoveResource(name string) error {
	root, err := findProjectRoot()
	if err != nil {
		return err
	}
	return RemoveResourceAt(root, name)
}

// RemoveResourceAt is RemoveResource against a project named rather than
// found, for a caller that has just created one and whose working directory
// is still outside it.
//
// `grit new --admin` uses it: dropping the blog by running the same removal
// everybody else runs is cheaper and safer than teaching thirty-eight writers
// a condition, because one code path already knows every file, injection and
// registry entry the blog touches (grit#89).
func RemoveResourceAt(root, name string) error {
	def := &ResourceDefinition{Name: name}
	// The architecture, read from grit.json like everything else reads it.
	//
	// Without it the generator answers every path question as though this were
	// a monorepo, and the two roots below were spelled out as apps/api and
	// apps/web besides. On a single, whose Go code is in api/ and whose
	// frontend is at the project root, that meant removal deleted the two
	// files whose roots happened to be resolved properly, left the model, the
	// handler, the service, the seeder and the hook where they were, and
	// printed "removed successfully". Found while fixing grit#111, which is
	// the same fault seen from the other side: there an upgrade put back what
	// removal had taken out, here removal never took it out at all.
	arch, frontend := readGritJSON(root)
	gen := &Generator{Root: root, Architecture: arch, Frontend: frontend, Definition: def}
	names := gen.Names()

	apiRoot := gen.APIRoot()
	sharedRoot := sharedRootFrom(root)
	adminRoot := adminRootFrom(root)
	webRoot := removeWebRoot(root, arch)

	fmt.Printf("\n  Removing resource: %s\n\n", names.Pascal)

	// --- Delete generated files ---
	fmt.Println("  Deleting files...")

	// Every artefact `generate resource` can write, plus the differently-named
	// files the SCAFFOLD ships for its demo resources.
	//
	// Two naming conventions exist and both must be handled:
	//   - generated:  handlers/blog.go, services/blog.go
	//   - scaffolded: handlers/blog_handler.go, services/blog_service.go,
	//                 database/blogs_seeder.go
	// Missing the scaffold set is why `grit remove resource Blog` used to delete
	// only the model and leave the app unable to compile.
	//
	// Paths that don't exist are skipped, so listing every variant is safe.
	filesToDelete := []string{
		// --- Go API: generated naming ---
		filepath.Join(apiRoot, "internal", "models", names.Snake+".go"),
		filepath.Join(apiRoot, "internal", "services", names.Snake+".go"),
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+".go"),
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+"_import.go"),
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_import.go"),
		filepath.Join(apiRoot, "internal", "factory", names.Snake+".go"),
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+"_test.go"),
		// The --public handler, and the variant files if `grit add variants`
		// was run against this resource.
		//
		// Leaving the public one behind is not cosmetic: it is written only
		// when absent, so a resource regenerated with different fields keeps
		// the old allowlist and the API stops compiling on a column the model
		// no longer has.
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+"_public.go"),
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+"_variant.go"),
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+"_variant_public.go"),
		filepath.Join(apiRoot, "internal", "models", names.Snake+"_variant.go"),
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_variants.go"),
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_variants_test.go"),
		filepath.Join(apiRoot, "internal", "database", names.Snake+"_variants_seeder.go"),
		// --- Go API: scaffolded demo-resource naming ---
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+"_handler.go"),
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_service.go"),
		// Both spellings. seeder.go writes PluralKebab, and this deleted only
		// PluralSnake, which are the same string for a one-word resource and
		// different for every other: `grit remove BlogPost` left
		// blog-posts_seeder.go behind and the project would not build. The
		// snake form stays because projects generated before carry it.
		filepath.Join(apiRoot, "internal", "database", names.PluralKebab+"_seeder.go"),
		filepath.Join(apiRoot, "internal", "database", names.PluralSnake+"_seeder.go"),
		// --- --tree ---
		filepath.Join(apiRoot, "internal", "handlers", names.Snake+"_tree.go"),
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_tree.go"),
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_tree_test.go"),
		// --- the auto-number wrapper, from an auto field ---
		//
		// Written by generate resource beside the model's BeforeCreate hook,
		// and left behind by every removal until v3.622.0: dead code naming a
		// model that no longer exists, which still compiled, so nothing
		// complained (grit#321). The shared internal/sequence package and the
		// Counter rows stay: other resources number from them.
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_sequence.go"),
		// --- the resource's workflow, from a status field ---
		filepath.Join(apiRoot, "internal", "services", names.Snake+"_workflow.go"),
		// The definition itself, which registers the state machine from its
		// own init(). internal/workflow/workflow.go is the shared package and
		// stays: other resources register into it.
		filepath.Join(apiRoot, "internal", "workflow", names.Snake+".go"),
		// The policy file names the model in its signature, so leaving it
		// behind stops the project compiling the moment the model goes. Its
		// register call is taken out of policies.go below; deleting one
		// without the other leaves a different compile error.
		filepath.Join(apiRoot, "internal", "policies", names.Snake+".go"),
		// The MCP tools, if the plugin is installed. Nothing imports the file
		// and the tools reach the app over HTTP, so leaving it behind still
		// compiles: it would simply go on offering an agent five tools whose
		// routes answer 404, and tools/list would advertise them. A removal
		// that leaves a working build and a lying catalogue is worse than one
		// that breaks, because nothing says so.
		filepath.Join(apiRoot, "internal", "mcp", "tools_"+names.PluralSnake+".go"),
		// --- shared package ---
		filepath.Join(sharedRoot, "schemas", names.Kebab+".ts"),
		filepath.Join(sharedRoot, "types", names.Kebab+".ts"),
		// --- web (Next.js + Vite layouts) ---
		filepath.Join(webRoot, "hooks", "use-"+names.PluralKebab+".ts"),
		filepath.Join(webRoot, "src", "hooks", "use-"+names.PluralKebab+".ts"),
		filepath.Join(webRoot, "lib", names.Kebab+"-api.ts"),
		// The --public read layer, for the same reason as its handler: it is
		// written only when absent, so a resource regenerated with different
		// fields would keep a type describing the old allowlist.
		filepath.Join(webRoot, "lib", names.PluralKebab+"-public.ts"),
		filepath.Join(webRoot, "src", "lib", names.PluralKebab+"-public.ts"),
		// --- admin: Next.js ---
		filepath.Join(adminRoot, "hooks", "use-"+names.PluralKebab+".ts"),
		filepath.Join(adminRoot, "resources", names.PluralKebab, names.PluralKebab+".ts"),
		filepath.Join(adminRoot, "resources", names.PluralKebab+".ts"),
		filepath.Join(adminRoot, "app", "(dashboard)", "resources", names.PluralKebab, "page.tsx"),
		// --- admin: TanStack/Vite ---
		filepath.Join(adminRoot, "src", "hooks", "use-"+names.PluralKebab+".ts"),
		filepath.Join(adminRoot, "src", "resources", names.PluralKebab, names.PluralKebab+".ts"),
		filepath.Join(adminRoot, "src", "resources", names.PluralKebab+".ts"),
		filepath.Join(adminRoot, "src", "routes", "_dashboard", "resources", names.PluralKebab+".tsx"),
		filepath.Join(adminRoot, "src", "pages", "resources", names.PluralKebab+".tsx"),
		// --- admin: embedded, where the routes belong to the host app's router ---
		filepath.Join(adminRoot, "pages", "resources", names.PluralKebab+".tsx"),
		filepath.Join(webRoot, "app", "admin", "(dashboard)", "resources", names.PluralKebab, "page.tsx"),
		filepath.Join(root, "frontend", "src", "routes", "admin", "_dashboard", "resources", names.PluralKebab, "index.tsx"),
		filepath.Join(root, "frontend", "src", "routes", "admin", "_dashboard", "resources", names.PluralKebab, "$id.tsx"),
		// --- admin at the root of the SPA: `grit new --api --admin` ---
		//
		// No /admin segment, because the panel is the whole app. Without
		// these two the removal deleted the resource definition and left the
		// route files importing it, which is a build error rather than a
		// stale screen.
		filepath.Join(root, "src", "routes", "_dashboard", "resources", names.PluralKebab, "index.tsx"),
		filepath.Join(root, "src", "routes", "_dashboard", "resources", names.PluralKebab, "$id.tsx"),
		filepath.Join(root, "src", "routes", "_dashboard", "resources", names.PluralKebab+".tsx"),
		filepath.Join(webRoot, "src", "routes", "admin", "_dashboard", "resources", names.PluralKebab, "index.tsx"),
		filepath.Join(webRoot, "src", "routes", "admin", "_dashboard", "resources", names.PluralKebab, "$id.tsx"),
		filepath.Join(root, "frontend", "src", "hooks", "use-"+names.PluralKebab+".ts"),
	}

	emptied := map[string]bool{}
	for _, f := range filesToDelete {
		if _, err := os.Stat(f); err == nil {
			if err := os.Remove(f); err != nil {
				return fmt.Errorf("deleting %s: %w", f, err)
			}
			rel, _ := filepath.Rel(root, f)
			fmt.Printf("  ✗ %s\n", rel)
			emptied[filepath.Dir(f)] = true
		}
	}

	// The customer's half: the pages, the form, the descriptor and the entry
	// in the customer sidebar. A directory and an injection rather than a flat
	// list, so it cannot live in filesToDelete above.
	for _, gone := range gen.removePortalFiles(names) {
		fmt.Printf("  ✗ %s\n", gone)
	}
	// And the folder, when the resource had one of its own and it is now
	// empty. Left behind it still reads as "the blog is sort of here", which
	// is the thing a removal exists to settle.
	//
	// Only a directory that is empty, and never the root: os.Remove refuses a
	// non-empty one, so this cannot take anything with it.
	for dir := range emptied {
		if dir == root || !strings.HasPrefix(dir, root) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			continue
		}
		if err := os.Remove(dir); err == nil {
			rel, _ := filepath.Rel(root, dir)
			fmt.Printf("  ✗ %s/\n", filepath.ToSlash(rel))
		}
	}

	// The customisation overlay, which is hand-written and so gets different
	// treatment from everything above. Left in place it does not merely go
	// stale — it imports a type the shared package no longer exports, and the
	// admin stops type-checking over a resource that is supposed to be gone.
	// An untouched stub is deleted; anything with real work in it is set aside
	// as .bak, which keeps it off the TypeScript build without throwing it away.
	for _, overlay := range []string{
		filepath.Join(adminRoot, "resources", names.PluralKebab, names.PluralKebab+".custom.tsx"),
		filepath.Join(adminRoot, "resources", names.PluralKebab+".custom.tsx"),
		filepath.Join(adminRoot, "src", "resources", names.PluralKebab, names.PluralKebab+".custom.tsx"),
		filepath.Join(adminRoot, "src", "resources", names.PluralKebab+".custom.tsx"),
	} {
		body, err := os.ReadFile(overlay)
		if err != nil {
			continue
		}
		rel, _ := filepath.Rel(root, overlay)
		// The stub's only statement is an empty object literal. Anything else
		// means someone wrote something here.
		if strings.Contains(string(body), "= {};") {
			if err := os.Remove(overlay); err != nil {
				return fmt.Errorf("deleting %s: %w", overlay, err)
			}
			fmt.Printf("  ✗ %s\n", rel)
			continue
		}
		if err := os.Rename(overlay, overlay+".bak"); err != nil {
			return fmt.Errorf("archiving %s: %w", overlay, err)
		}
		fmt.Printf("  → %s.bak (your customisations, kept out of the build)\n", rel)
	}

	// Whole directories owned by the resource. RemoveAll (not Remove) because
	// these contain nested dynamic routes — admin's [id]/page.tsx and web's
	// [slug]/page.tsx — so an empty-dir check would never fire.
	dirsToDelete := []string{
		// Only if empty: a .bak the operator wanted kept lives in here.
		filepath.Join(adminRoot, "resources", names.PluralKebab),
		filepath.Join(adminRoot, "src", "resources", names.PluralKebab),
		filepath.Join(adminRoot, "app", "(dashboard)", "resources", names.PluralKebab),
		filepath.Join(webRoot, "app", "admin", "(dashboard)", "resources", names.PluralKebab),
		filepath.Join(root, "frontend", "src", "routes", "admin", "_dashboard", "resources", names.PluralKebab),
		filepath.Join(webRoot, "src", "routes", "admin", "_dashboard", "resources", names.PluralKebab),
		filepath.Join(webRoot, "app", names.Kebab),
		// The public pages moved into the (marketing) route group, and a page
		// left behind imports the resource's deleted files, so the web build
		// fails the moment the resource is removed.
		filepath.Join(webRoot, "app", "(marketing)", names.Kebab),
	}
	for _, d := range dirsToDelete {
		if _, err := os.Stat(d); err != nil {
			continue
		}
		if err := os.RemoveAll(d); err == nil {
			rel, _ := filepath.Rel(root, d)
			fmt.Printf("  ✗ %s%c\n", rel, filepath.Separator)
		}
	}

	fmt.Println()
	fmt.Println("  Cleaning injections...")

	// --- Reverse injections ---

	routesFile := filepath.Join(apiRoot, "internal", "routes", "routes.go")
	// The API reference moved out of routes.go in v3.154.0. A project from
	// before that still has it inline, so try the new home and fall back,
	// which is what the generator does when it writes these entries.
	docsFile := filepath.Join(apiRoot, "internal", "routes", "apidocs.go")
	if !fileExists(docsFile) {
		docsFile = routesFile
	}
	modelFile := filepath.Join(apiRoot, "internal", "models", "user.go")
	schemaIndex := filepath.Join(sharedRoot, "schemas", "index.ts")
	typesIndex := filepath.Join(sharedRoot, "types", "index.ts")
	constantsIndex := filepath.Join(sharedRoot, "constants", "index.ts")
	registryFile := filepath.Join(adminRoot, "resources", "index.ts")

	// 0. Remove the policy registration.
	//
	// generate writes internal/policies/<snake>.go and a register call in
	// policies.go; remove deleted neither until v3.411.1, so a removed
	// resource left the project not compiling while reporting success.
	policiesFile := filepath.Join(apiRoot, "internal", "policies", "policies.go")
	if fileExists(policiesFile) {
		if removeLinesContaining(policiesFile,
			fmt.Sprintf("register%s()", names.PluralPascal)) == nil {
			fmt.Println("  ✗ Removed policy registration")
		}
	}

	// 1. Remove model from AutoMigrate
	if fileExists(modelFile) {
		if removeLinesContaining(modelFile, fmt.Sprintf("&%s{}", names.Pascal)) == nil {
			fmt.Println("  ✗ Removed model from AutoMigrate")
		}
	}

	// 1b. Remove the offline-sync registration.
	//
	// MUST run before the inline model-list surgery below. That step strips
	// ", &models.X{}" wherever it appears, which also matches
	//     syncRegistry.Register("xs", &models.X{})
	// leaving `Register("xs")` — a call with too few arguments that the
	// whole-line removal could no longer recognise.
	if fileExists(routesFile) {
		removeLinesContaining(routesFile,
			fmt.Sprintf("syncRegistry.Register(%q, &models.%s{})", names.Plural, names.Pascal))
	}

	// 2. Remove the model from every inline []interface{} model list (GORM Studio
	// mount, Pulse config, ...). Both separator positions are tried: the model
	// may sit mid-slice ("&M{}, ") or last ( ", &M{}" ), and only handling the
	// former left the trailing entry behind.
	removedAny := false
	for _, f := range dedupe(routesFile, docsFile) {
		if !fileExists(f) {
			continue
		}
		if removeInlineText(f, fmt.Sprintf("&models.%s{}, ", names.Pascal)) == nil {
			removedAny = true
		}
		if removeInlineText(f, fmt.Sprintf(", &models.%s{}", names.Pascal)) == nil {
			removedAny = true
		}
	}
	if removedAny {
		fmt.Println("  ✗ Removed model from studio/model lists")
	}

	// 3pre. The resource's own routes file, when it has one.
	//
	// Deleting it unmounts everything the resource served, because the file is
	// the only thing that registered it. The line-by-line unpicking below runs
	// anyway: a project can hold both shapes at once, one resource generated
	// before the split and another after.
	splitRemoved, err := removeResourceRoutes(apiRoot, names.Snake)
	if err != nil {
		return err
	}
	if splitRemoved {
		fmt.Printf("  ✗ Removed internal/routes/%s_routes.go\n", names.Snake)
	}

	// 3. Remove handler initialization — two shapes exist:
	//   generated:  xHandler := &handlers.XHandler{ ... }   (multi-line literal)
	//   scaffolded: xHandler := handlers.NewXHandler(db)    (single-line ctor)
	if fileExists(routesFile) {
		removedInit := removeLineBlock(routesFile,
			fmt.Sprintf("%sHandler := &handlers.%sHandler{", names.Camel, names.Pascal),
			"}") == nil
		if removeLinesContaining(routesFile,
			fmt.Sprintf("%sHandler := handlers.New%sHandler(", names.Camel, names.Pascal)) == nil {
			removedInit = true
		}
		if removedInit {
			fmt.Println("  ✗ Removed handler initialization")
		}
	}

	// 3b. Remove a public route group keyed on the plural name, e.g.
	//     blogs := r.Group("/api/blogs") { ... }
	if fileExists(routesFile) {
		removeLineBlock(routesFile,
			fmt.Sprintf("%s := r.Group(", names.Plural),
			"}")
		// The scaffold declares it on the versioned group instead, as
		//     blogs := v1.Group("/blogs") { ... }
		// and an empty group left behind is a variable declared and not used,
		// so the API no longer compiled.
		if removeLineBlock(routesFile, fmt.Sprintf("\t%s := v1.Group(", names.Plural), "}") == nil {
			removeLinesContaining(routesFile, fmt.Sprintf("// Public %s routes (no auth required)", names.Lower))
		}
	}

	// 4+5. Remove routes (protected + admin)
	if fileExists(routesFile) {
		removed := removeLinesContaining(routesFile, names.Camel+"Handler.")
		if removed == nil {
			fmt.Println("  ✗ Removed API routes")
		}
		// --tree injects five routes and a handler declaration of its own, and
		// the sweep above cannot see them: it looks for `blogPostHandler.` and
		// the tree writes `blogPostTreeHandler.`, which does not contain it. So
		// the routes stayed, calling a handler whose file had just been
		// deleted, and the project did not compile. The declaration goes with
		// them, because a variable declared and not used is also a build error.
		if removeLinesContaining(routesFile, names.Camel+"TreeHandler") == nil {
			fmt.Println("  ✗ Removed the tree routes")
		}
	}

	// 5b. Remove the WAF exclusion a richtext body earned. Unconditional: the
	// definition is gone by the time a resource is removed, so the block itself
	// is the record of whether there was one.
	if removeWAFRichtext(routesFile, names) {
		fmt.Println("  ✗ Removed the WAF body-inspection exclusion")
	}

	// 5c. Remove the API-reference entries.
	if fileExists(docsFile) {
		public := removeDocsRoutes(docsFile, "/api/"+apiVersion+"/"+names.Plural)
		// The admin endpoints of a scaffolded resource are documented under
		// /admin/<plural>, and left behind they still name its model.
		admin := removeDocsRoutes(docsFile, "/api/"+apiVersion+"/admin/"+names.Plural)
		if public == nil || admin == nil {
			fmt.Println("  ✗ Removed the /docs entries")
		}
	}

	// 6. Remove role-restricted route group (if present)
	if fileExists(routesFile) {
		removeLineBlock(routesFile,
			fmt.Sprintf("// %s routes (restricted to", names.PluralPascal),
			"}")
		removeLineBlock(routesFile,
			fmt.Sprintf("%sGroup := protected.Group", names.Camel),
			"}")
	}

	// 7. Remove schema export
	if fileExists(schemaIndex) {
		if removeSchemaExportBlock(schemaIndex, names.Pascal, names.Kebab) == nil {
			fmt.Println("  ✗ Removed schema export")
		}
	}

	// 8. Remove type export
	if fileExists(typesIndex) {
		if removeLinesContaining(typesIndex, fmt.Sprintf(`from "./%s"`, names.Kebab)) == nil {
			fmt.Println("  ✗ Removed type export")
		}
	}

	// 9. Remove API route constants block
	if fileExists(constantsIndex) {
		upper := strings.ToUpper(names.Plural)
		if removeLineBlock(constantsIndex, fmt.Sprintf("  %s: {", upper), "},") == nil {
			fmt.Println("  ✗ Removed API route constants")
		}
	}

	// 10. Remove the resource import from the registry (Next.js and Vite admins).
	for _, reg := range []string{registryFile, filepath.Join(adminRoot, "src", "resources", "index.ts")} {
		if !fileExists(reg) {
			continue
		}
		// No closing quote in the needle: the import is "./carriers" in a flat
		// project and "./carriers/carriers" in a foldered one, and matching the
		// quote would only catch the first.
		if removeLinesContaining(reg, fmt.Sprintf(`from "./%s`, names.PluralKebab)) == nil {
			fmt.Println("  ✗ Removed resource import")
		}
	}

	// 11. Remove the resource from the registry list.
	//
	// Both spellings must be tried: `generate resource` exports the singular
	// (categoryResource) while the scaffold's demo resources use the plural
	// (blogsResource, usersResource). Handling only the singular left
	// "blogsResource," in the array with its import gone, which compiled but
	// failed type-check with "Cannot find name 'blogsResource'".
	for _, reg := range []string{registryFile, filepath.Join(adminRoot, "src", "resources", "index.ts")} {
		if !fileExists(reg) {
			continue
		}
		removed := removeLinesContaining(reg, fmt.Sprintf("%sResource,", names.Camel)) == nil
		if removeLinesContaining(reg, fmt.Sprintf("%sResource,", names.Plural)) == nil {
			removed = true
		}
		if removed {
			fmt.Println("  ✗ Removed resource from registry")
		}
	}

	// 13+14. Reverse the two switch-dispatch injections. These were the reason a
	// removed resource still failed to compile: both files keep a `case` arm
	// referencing models.<Name>, which no longer exists.
	//
	// generate also ADDS the encoding/json import to form_share_dispatch, so the
	// helper prunes imports that the removal just orphaned — otherwise we trade
	// "undefined: models.X" for "imported and not used".
	formShareFile := filepath.Join(apiRoot, "internal", "services", "form_share_dispatch.go")
	if fileExists(formShareFile) {
		// Two arms are injected: the create-dispatch and the public-fields lookup.
		n := removeCaseBlocks(formShareFile, fmt.Sprintf("case %q:", names.Pascal))
		pruneUnusedImports(formShareFile)
		if n > 0 {
			fmt.Println("  ✗ Removed form-share dispatch")
		}

		// And the third injection into this same file: the name in
		// RegisteredResources(), which the admin's New Share modal reads.
		//
		// This one had no removal at all (grit#305). It compiles either way,
		// because what is left behind is a string in a slice and not a
		// reference to the deleted type, so nothing complained: a resource
		// that no longer existed simply stayed in the dropdown. Generation
		// printed three form-share steps and removal printed two, which is
		// the only place the asymmetry was visible.
		//
		// The quoted Pascal name with its trailing comma cannot match the
		// `case "Name":` arms above, which end in a colon and are gone by now
		// anyway.
		if removeLinesContaining(formShareFile, fmt.Sprintf("%q,", names.Pascal)) == nil {
			fmt.Println("  ✗ Removed resource from the New Share dropdown")
		}
	}

	// Every switch-dispatch file keyed by the plural resource name. Adding a new
	// dispatch to the scaffold? Add it here too, or removal silently leaves a
	// `case` arm referencing a deleted model.
	for _, d := range []struct{ file, label string }{
		{"resource_stats_dispatch.go", "resource-stats dispatch"},
		{"chart_dispatch.go", "chart dispatch"},
	} {
		path := filepath.Join(apiRoot, "internal", "services", d.file)
		if !fileExists(path) {
			continue
		}
		if removeCaseBlocks(path, fmt.Sprintf("case %q:", names.Plural)) > 0 {
			pruneUnusedImports(path)
			fmt.Printf("  ✗ Removed %s\n", d.label)
		}
	}

	// 15. Remove the seeder call. Scaffolded demo resources register a
	// Seed<Plural>(db) block in database/seed.go; deleting the seeder file
	// without this leaves an undefined reference.
	seedFile := filepath.Join(apiRoot, "internal", "database", "seed.go")
	if fileExists(seedFile) {
		if removeLineBlock(seedFile,
			fmt.Sprintf("if err := Seed%s(db); err != nil {", names.PluralPascal),
			"}") == nil {
			fmt.Println("  ✗ Removed seeder call")
		}
	}

	// 15b. Remove the resource's permissions from the authz catalog.
	//
	// Uses the module Key line as the anchor and cuts to the closing brace of
	// that literal. Leaving it behind would keep a deleted resource showing up
	// in the roles UI as a grantable permission — the same generate/remove drift
	// that made removal leave broken code in the first place.
	permsFile := filepath.Join(apiRoot, "internal", "authz", "permissions.go")
	if fileExists(permsFile) {
		removed := removeStructBlock(permsFile, fmt.Sprintf("Key:  %q,", names.Plural))
		// A resource the scaffold ships is a Feature inside one of the
		// scaffold's own groups rather than a Module of its own, so the block
		// above does not match it and never did. Blog is the one that matters:
		// after removing it the roles screen still offered blogs.view and
		// blogs.edit for a resource that was no longer there (grit#74).
		if removeLinesContaining(permsFile, fmt.Sprintf("{Key: %q,", names.Plural)) == nil {
			removed = true
		}
		// And then the group it was the only member of, because an empty
		// "Publishing" heading in the role editor is the same leftover one
		// level up.
		if pruneEmptyPermissionGroups(permsFile) {
			removed = true
		}
		if removed {
			fmt.Println("  ✗ Removed permissions from the authz catalog")
		}
	}

	// 15c. The comment that introduced the routes, once the routes are gone.
	//
	// Cosmetic, and it is the kind of thing somebody later reads as evidence
	// that a resource still exists.
	if fileExists(routesFile) {
		if removeLinesContaining(routesFile,
			fmt.Sprintf("// %s management.", names.Pascal)) == nil {
			fmt.Printf("  ✗ Removed the %s routes comment\n", names.Lower)
		}
	}

	// 16. Blog only: strip the "Recent Posts" section from the web home page.
	//
	// This is the one piece of demo content that lives inside a hand-designed
	// page rather than in a file of its own, so it can't be deleted wholesale.
	// The scaffold wraps it in grit:home:blog-* markers precisely so removal can
	// cut it out; without this the home page keeps importing the deleted
	// use-blogs hook and the web app fails to build.
	if strings.EqualFold(names.Pascal, "Blog") {
		// The scaffold's WAF body-inspection exclusion names /blogs by hand,
		// alongside /posts and /articles, because a richtext body trips the
		// injection heuristics. removeWAFRichtext only takes back what a
		// generated resource added, so these survived and left the exclusion
		// list describing routes that no longer exist (grit#74). The /posts
		// and /articles entries stay: they are the scaffold's allowance for
		// resources somebody may still add.
		if fileExists(routesFile) {
			dropped := removeLinesContaining(routesFile, `"/blogs", "/blogs/*",`) == nil
			if removeLinesContaining(routesFile, `"/admin/blogs", "/admin/blogs/*",`) == nil {
				dropped = true
			}
			if dropped {
				fmt.Println("  ✗ Removed the blog WAF exclusion")
			}
		}
		// The home page moved into the (marketing) route group; a project from
		// before that has it at the app root.
		homePage := filepath.Join(webRoot, "app", "(marketing)", "page.tsx")
		if !fileExists(homePage) {
			homePage = filepath.Join(webRoot, "app", "page.tsx")
		}
		if fileExists(homePage) {
			cut := removeMarkedRegion(homePage, "grit:home:blog-start", "grit:home:blog-end")
			if removeMarkedRegion(homePage, "grit:home:blog-hook-start", "grit:home:blog-hook-end") {
				cut = true
			}
			// The hero's primary call to action is "Read the Blog", which after
			// this is a link to a 404. Marked separately because it sits in the
			// middle of the hero, not in the section below it.
			if removeMarkedRegion(homePage, "grit:home:blog-cta-start", "grit:home:blog-cta-end") {
				cut = true
			}
			if removeLinesContaining(homePage, "// grit:home:blog-import") == nil {
				cut = true
			}
			removeLinesContaining(homePage, `from "@/hooks/use-blogs"`)
			removeLinesContaining(homePage, `from "@/lib/blog-api"`)
			if cut {
				fmt.Println("  ✗ Removed blog section from web home page")
			}
		}
	}

	// The Blog example is the one resource the framework's own templates
	// mention, so removing it leaves five /blog links in a navbar the removal
	// has never known about: nav-menu.ts belongs to the web app rather than to
	// the resource. The templates omit their Blog parts once the model is gone,
	// so this re-renders them rather than editing them, which is what keeps the
	// files framework-owned (grit#173).
	if names.Pascal == "Blog" {
		if err := scaffold.RewriteWebFilesWithoutTheBlog(root); err != nil {
			fmt.Printf("  ! the web navbar still links to the blog: %v\n", err)
		} else {
			fmt.Println("  ✓ Rewrote the web navbar and landing page without the blog")
		}
	}

	// The resource took its route file with it, so the access table now
	// names routes that no longer exist. A stale entry here is harmless to
	// the build and wrong on the routes screen, which is exactly the kind of
	// quietly-wrong this table exists to avoid.
	if res, err := accessgen.Generate(root); err != nil {
		fmt.Printf("  ! the access table could not be regenerated: %v\n", err)
	} else if res.Changed {
		fmt.Printf("  ✓ %s now covers %d routes\n", res.Path, res.Routes)
	}

	// The manifest still claimed every file this resource owned. Those are
	// all deleted now, so `grit doctor` read them as Missing and `grit
	// upgrade` had entries it could neither repair nor explain. Forget exists
	// for exactly this and nothing called it.
	forgetResourceFiles(root, names)

	fmt.Println()
	fmt.Printf("  ✅ Resource %s removed successfully!\n\n", names.Pascal)

	return nil
}

// forgetResourceFiles drops the resource's files from the manifest.
//
// Keyed on the generator string the generator recorded, "resource:<Name>",
// rather than on the paths above: the two lists would have to be kept in step
// with each other forever, and this way a file a future generator adds is
// forgotten without anyone remembering to add it here too.
func forgetResourceFiles(root string, names Names) {
	m, err := manifest.Load(root)
	if err != nil {
		return // no manifest, or one we cannot read: nothing to correct
	}
	generator := "resource:" + names.Pascal
	forgotten := 0
	for _, rel := range m.Entries() {
		if m.Files[manifest.Key(rel)].Generator == generator {
			m.Forget(rel)
			forgotten++
		}
	}
	if forgotten == 0 {
		return
	}
	if err := m.Save(root, scaffold.DefaultVersion); err != nil {
		fmt.Printf("  ! the manifest still lists %s: %v\n", names.Pascal, err)
		return
	}
	fmt.Printf("  ✗ Removed %d manifest entries\n", forgotten)
}

// removeStructBlock deletes a composite-literal element identified by a line it
// contains, e.g. the permission-catalog entry anchored on `Key:  "products",`.
//
// Brace-counting rather than indentation-matching: the catalog literal nests
// three levels (Module > Group > Feature), so scanning for "a line at the same
// indent" would stop at the first inner closing brace and leave a fragment
// behind. Starts from the anchor's opening "{" line and consumes until the brace
// depth returns to zero.
//
// Braces inside string literals would confuse the counter, but catalog entries
// hold identifiers and display names, so this stays honest for its one caller.
// pruneEmptyPermissionGroups deletes any permission Group left with no
// features, and reports whether it deleted one.
//
// Removing a resource that was the only feature of a group leaves
//
//	{
//		Key:  "publishing",
//		Name: "Publishing",
//		Features: []Feature{
//		},
//	},
//
// which compiles and shows an empty heading in the role editor. Found when
// the blog resource was removed from a real project (grit#74).
//
// Line-based and deliberately narrow: it only ever removes a group whose
// Features literal opens and closes with nothing in between, so it cannot
// eat a group that still has members.
func pruneEmptyPermissionGroups(filePath string) bool {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	lines := strings.Split(string(data), "\n")

	changed := false
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "Features: []Feature{" {
			continue
		}
		// Find the literal's closing line, skipping blanks and comments. The
		// scaffold explains its built-in features with a comment above them,
		// and that comment outlives the feature: without this the group is
		// "empty" in every sense except the one this check tested for, and
		// the roles screen keeps an empty Publishing heading.
		close := -1
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t == "" || strings.HasPrefix(t, "//") {
				continue
			}
			if t == "}," {
				close = j
			}
			break
		}
		if close < 0 {
			continue // the group still has features
		}
		// Walk back to the "{" that opened this group.
		start := -1
		for j := i - 1; j >= 0 && j > i-6; j-- {
			if strings.TrimSpace(lines[j]) == "{" {
				start = j
				break
			}
		}
		if start < 0 {
			continue
		}
		// And forward to the line closing the group, which is the one after
		// the empty Features literal's own closing line.
		end := close + 1
		if end >= len(lines) || strings.TrimSpace(lines[end]) != "}," {
			continue
		}
		lines = append(lines[:start], lines[end+1:]...)
		changed = true
		i = start - 1
	}
	if !changed {
		return false
	}
	if err := os.WriteFile(filePath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return false
	}
	return true
}

func removeStructBlock(filePath, anchor string) bool {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	lines := strings.Split(string(data), "\n")

	anchorIdx := -1
	for i, l := range lines {
		if strings.Contains(l, anchor) {
			anchorIdx = i
			break
		}
	}
	if anchorIdx == -1 {
		return false
	}

	// Walk back to the "{" that opens this element.
	start := -1
	for i := anchorIdx; i >= 0; i-- {
		if strings.HasSuffix(strings.TrimSpace(lines[i]), "{") {
			start = i
			break
		}
	}
	if start == -1 {
		return false
	}

	depth := 0
	end := -1
	for i := start; i < len(lines); i++ {
		depth += strings.Count(lines[i], "{") - strings.Count(lines[i], "}")
		if depth <= 0 {
			end = i
			break
		}
	}
	if end == -1 {
		return false
	}

	out := append([]string{}, lines[:start]...)
	rest := lines[end+1:]
	if dropsTrailingBlank(out, rest) {
		rest = rest[1:]
	}
	out = append(out, rest...)
	return os.WriteFile(filePath, []byte(strings.Join(out, "\n")), 0644) == nil
}

// removeMarkedRegion deletes the lines between two grit markers, inclusive,
// reporting whether anything was cut.
//
// Used for demo content embedded in hand-designed files, where there is no
// standalone file to delete — the scaffold brackets the region so removal can
// take it out without parsing JSX.
func removeMarkedRegion(filePath, startMarker, endMarker string) bool {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	lines := strings.Split(string(data), "\n")

	start, end := -1, -1
	for i, l := range lines {
		if start == -1 && strings.Contains(l, startMarker) {
			start = i
			continue
		}
		if start != -1 && strings.Contains(l, endMarker) {
			end = i
			break
		}
	}
	// An unmatched start marker means the file was edited by hand; leave it
	// alone rather than truncating to the end of the file.
	if start == -1 || end == -1 {
		return false
	}

	out := append([]string{}, lines[:start]...)
	rest := lines[end+1:]
	if dropsTrailingBlank(out, rest) {
		rest = rest[1:]
	}
	out = append(out, rest...)
	return os.WriteFile(filePath, []byte(strings.Join(out, "\n")), 0644) == nil
}

// removeCaseBlocks deletes every `case <label>:` arm from a Go switch, returning
// how many it removed.
//
// An arm runs from its `case` line until the next line at the same indentation
// that starts a new arm (`case`/`default:`) or is a grit injection marker —
// mirroring the shape `generate resource` writes. Trailing blank lines inside the
// arm are dropped with it so the switch doesn't accumulate gaps.
//
// A resource can appear in more than one switch in the same file (form_share
// dispatch injects both a create arm and a public-fields arm), hence "Blocks".
func removeCaseBlocks(filePath, caseLabel string) int {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return 0
	}

	lines := strings.Split(string(data), "\n")
	var out []string
	removed := 0

	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != caseLabel {
			out = append(out, lines[i])
			continue
		}

		// Consume the arm.
		removed++
		indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " \t"))
		i++
		for i < len(lines) {
			trimmed := strings.TrimSpace(lines[i])
			lineIndent := len(lines[i]) - len(strings.TrimLeft(lines[i], " \t"))
			isBoundary := lineIndent <= indent && trimmed != "" &&
				(strings.HasPrefix(trimmed, "case ") ||
					strings.HasPrefix(trimmed, "default:") ||
					strings.HasPrefix(trimmed, "// grit:") ||
					trimmed == "}")
			if isBoundary {
				break
			}
			i++
		}
		i-- // the outer loop's i++ will land us on the boundary line

		// Drop blank lines the arm left behind.
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}
	}

	if removed == 0 {
		return 0
	}
	if err := os.WriteFile(filePath, []byte(strings.Join(out, "\n")), 0644); err != nil {
		return 0
	}
	return removed
}

// pruneUnusedImports drops imports the file no longer references, so removing
// the last consumer of an import doesn't just trade "undefined: models.X" for
// "imported and not used".
//
// Only intended for the dispatch files we edit above — it is not a general
// goimports. Two details matter:
//   - Usage is tested with comments stripped. These files document the codegen
//     contract in prose ("re-marshals fields into the typed model via
//     json.Marshal(fields)"), and matching that comment made the import look
//     used when it wasn't.
//   - Blank (_) and dot (.) imports are never touched; their whole purpose is a
//     side effect the selector test can't see.
func pruneUnusedImports(filePath string) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return
	}
	lines := strings.Split(string(data), "\n")

	// Locate the import block. Single-line `import "x"` files have nothing to
	// prune for our purposes, so only the parenthesised form is handled.
	start, end := -1, -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "import (") {
			start = i
			continue
		}
		if start != -1 && strings.TrimSpace(l) == ")" {
			end = i
			break
		}
	}
	if start == -1 || end == -1 {
		return
	}

	// Body with comments stripped — what counts as real usage.
	var body strings.Builder
	for i, l := range lines {
		if i >= start && i <= end {
			continue // the import block itself is not usage
		}
		if idx := strings.Index(l, "//"); idx != -1 {
			l = l[:idx]
		}
		body.WriteString(l)
		body.WriteString("\n")
	}
	code := body.String()

	var kept []string
	changed := false
	for i := start + 1; i < end; i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			kept = append(kept, line)
			continue
		}
		// Side-effect imports stay, always.
		if strings.HasPrefix(trimmed, "_ ") || strings.HasPrefix(trimmed, ". ") {
			kept = append(kept, line)
			continue
		}

		q := strings.Index(trimmed, `"`)
		if q == -1 {
			kept = append(kept, line)
			continue
		}
		path := strings.Trim(trimmed[q:], `"`)

		pkg := path
		if idx := strings.LastIndex(path, "/"); idx != -1 {
			pkg = path[idx+1:]
		}
		if alias := strings.TrimSpace(trimmed[:q]); alias != "" {
			pkg = alias
		}

		if strings.Contains(code, pkg+".") {
			kept = append(kept, line)
			continue
		}
		changed = true
	}
	if !changed {
		return
	}

	// Collapse blank runs the pruning left inside the block.
	var block []string
	for _, l := range kept {
		if strings.TrimSpace(l) == "" && (len(block) == 0 || strings.TrimSpace(block[len(block)-1]) == "") {
			continue
		}
		block = append(block, l)
	}
	for len(block) > 0 && strings.TrimSpace(block[len(block)-1]) == "" {
		block = block[:len(block)-1]
	}

	out := append([]string{}, lines[:start+1]...)
	out = append(out, block...)
	out = append(out, lines[end:]...)
	os.WriteFile(filePath, []byte(strings.Join(out, "\n")), 0644)
}

// removeLinesContaining removes all lines from a file that contain the given pattern.
// dropsTrailingBlank reports whether the blank line that followed a deleted
// entry should be deleted with it.
//
// Every injection into a marker-driven list leaves a blank line after the entry
// it wrote, because injectBefore appends a newline to code that already ends in
// one. One blank per entry is tidy and gofmt keeps it. Deleting an entry and
// keeping its blank puts that blank against the previous entry's blank, and two
// in a row is the one whitespace thing gofmt rewrites, so a project failed
// `gofmt -l` on three files straight after `grit remove resource` (grit#304).
//
// So the blank goes only when there is already one on the other side. A list
// written without blank separators keeps its shape, and the first entry in a
// list keeps the blank that separates the list from whatever is above it.
//
// Done here rather than by running the file through codefmt on write, which was
// the first attempt and was wrong: a removal makes several string edits to one
// file in sequence, and reformatting between them moves the text the next edit
// looks for. gofmt dropped the comma before a trailing /* grit:studio */
// comment and the edit that came next stopped matching.
func dropsTrailingBlank(kept []string, rest []string) bool {
	if len(kept) == 0 || len(rest) == 0 {
		return false
	}
	return strings.TrimSpace(kept[len(kept)-1]) == "" && strings.TrimSpace(rest[0]) == ""
}

func removeLinesContaining(filePath, pattern string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	var result []string
	removed := false

	for i := 0; i < len(lines); i++ {
		if strings.Contains(lines[i], pattern) {
			removed = true
			if dropsTrailingBlank(result, lines[i+1:]) {
				i++
			}
			continue
		}
		result = append(result, lines[i])
	}

	if !removed {
		return fmt.Errorf("pattern %q not found", pattern)
	}

	return os.WriteFile(filePath, []byte(strings.Join(result, "\n")), 0644)
}

// removeInlineText removes a specific text from any line in a file.
func removeInlineText(filePath, text string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	content := string(data)
	if !strings.Contains(content, text) {
		return fmt.Errorf("text %q not found", text)
	}

	newContent := strings.Replace(content, text, "", 1)
	return os.WriteFile(filePath, []byte(newContent), 0644)
}

// removeLineBlock removes a block of lines starting with startPattern and ending
// with the first line containing endPattern (inclusive).
func removeLineBlock(filePath, startPattern, endPattern string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	var result []string
	inBlock := false
	removed := false

	for _, line := range lines {
		if !inBlock && strings.Contains(line, startPattern) {
			inBlock = true
			removed = true
			continue
		}
		if inBlock {
			if strings.Contains(strings.TrimSpace(line), endPattern) {
				inBlock = false
				continue
			}
			continue
		}
		result = append(result, line)
	}

	if !removed {
		return fmt.Errorf("block starting with %q not found", startPattern)
	}

	// Cutting a block that had a blank line on each side leaves two blank lines
	// where it was. Cosmetic in isolation, and not cosmetic at all for a
	// framework-owned file: `grit upgrade` adopts a file whose contents already
	// match what the template would write, and holds back one that differs, so
	// a stray blank line is the difference between seed.go going back to
	// receiving framework fixes and never receiving another one (grit#173).
	result = collapseDoubleBlanks(result)

	return os.WriteFile(filePath, []byte(strings.Join(result, "\n")), 0644)
}

// collapseDoubleBlanks reduces any run of two or more blank lines to one.
//
// Only safe because it runs on Go and TypeScript, where consecutive blank lines
// carry no meaning. It would be wrong on Markdown inside a raw string, and
// there is none in the files this is called on.
func collapseDoubleBlanks(lines []string) []string {
	out := make([]string, 0, len(lines))
	blank := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			if blank {
				continue
			}
			blank = true
		} else {
			blank = false
		}
		out = append(out, line)
	}
	return out
}

// removeSchemaExportBlock removes a multi-line export block for a given schema
// from the schemas/index.ts file. Handles both single-line and multi-line exports.
func removeSchemaExportBlock(filePath, pascal, kebab string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	var result []string
	inBlock := false
	removed := false
	fromPattern := fmt.Sprintf(`from "./%s"`, kebab)

	for i, line := range lines {
		// Single-line export: export { ... } from "./kebab";
		if !inBlock && strings.Contains(line, fromPattern) {
			removed = true
			continue
		}

		// Multi-line export: starts with "export {"
		if !inBlock && strings.Contains(line, "export {") {
			// Look ahead to see if this block references our schema
			isOurs := false
			for j := i; j < len(lines); j++ {
				if strings.Contains(lines[j], fromPattern) {
					isOurs = true
					break
				}
				if strings.Contains(lines[j], "from \"") && !strings.Contains(lines[j], fromPattern) {
					break
				}
			}
			if isOurs {
				inBlock = true
				removed = true
				continue
			}
		}

		if inBlock {
			if strings.Contains(line, fromPattern) {
				inBlock = false
				continue
			}
			continue
		}

		result = append(result, line)
	}

	if !removed {
		return fmt.Errorf("schema export for %q not found", pascal)
	}

	return os.WriteFile(filePath, []byte(strings.Join(result, "\n")), 0644)
}

// removeDocsRoutes deletes the docs.Route(...) chains this resource added to
// routes.go.
//
// The chains are method-call fluent blocks, not brace-delimited, so neither
// removeLinesContaining nor removeLineBlock can express them: a chain starts at
// a docs.Route("<METHOD> <base>...") line and runs until the first line that
// does not end in a dot. Matching includes the closing quote so a resource
// whose plural prefixes another ("order" vs "orders") cannot take its
// neighbour's routes with it.
func removeDocsRoutes(filePath, base string) error {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(content), "\n")
	result := make([]string, 0, len(lines))
	removed := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if !docsRouteUnder(line, base) {
			result = append(result, line)
			continue
		}

		removed = true
		// Consume the chain: every line but the last ends with a dot.
		for i < len(lines) && strings.HasSuffix(strings.TrimRight(lines[i], " 	"), ".") {
			i++
		}
		// i now sits on the chain's final line, which the loop's i++ skips.
	}

	if !removed {
		return fmt.Errorf("no docs routes for %q", base)
	}

	return os.WriteFile(filePath, []byte(strings.Join(result, "\n")), 0644)
}

// docsRouteUnder reports whether line starts a docs.Route chain for base or for
// a path beneath it: base itself, /:id, /:slug, /bulk and the rest. The match
// stops at a path segment, so "order" never takes "orders" with it.
func docsRouteUnder(line, base string) bool {
	const open = "docs.Route(\""
	at := strings.Index(line, open)
	if at < 0 {
		return false
	}
	route := line[at+len(open):]
	end := strings.Index(route, "\"")
	if end < 0 {
		return false
	}
	fields := strings.Fields(route[:end])
	if len(fields) != 2 {
		return false
	}
	path := fields[1]
	return path == base || strings.HasPrefix(path, base+"/")
}

// ConfirmRemoval prompts the user for confirmation.
func ConfirmRemoval() bool {
	fmt.Print("  Are you sure? (y/N): ")
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(strings.ToLower(input))
	return input == "y" || input == "yes"
}

// dedupe returns the paths with duplicates dropped, preserving order.
//
// routesFile and docsFile are the same path on a project generated before
// the API reference moved out, and removing the same inline entry twice
// would take a second, unrelated model with it.
func dedupe(paths ...string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
