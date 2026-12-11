package generate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/MUKE-coder/grit/v3/internal/codefmt"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"

	"github.com/MUKE-coder/grit/v3/internal/accessgen"
	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// Generator holds context for generating a resource.
type Generator struct {
	Root         string // project root
	Module       string // Go module path (e.g., myapp/apps/api or myapp)
	Architecture string // "single", "double", "triple", "api", "mobile"
	Frontend     string // "next", "tanstack"
	Definition   *ResourceDefinition
	Roles        []string // optional: restrict routes to these roles
	// Force skips the checks that refuse to overwrite framework files.
	Force bool
	// Portal is how much of the customer's half to write: screens, headless
	// or off. Empty means the project decides, which is what --saas sets up.
	Portal PortalLevel
}

// SharedRoot is where the shared Zod schemas and TypeScript types live.
//
// packages/shared in a monorepo. A single project has no workspace to put a
// package in, so the same files are mirrored into the SPA and reached through the
// same @repo/shared specifier; writing them to packages/shared there means
// writing them nowhere.
func (g *Generator) SharedRoot() string {
	return sharedRootFrom(g.Root)
}

// sharedRootFrom answers the same question for the commands that have a root and
// no Generator.
// removeWebRoot is the customer-facing frontend's directory.
//
// A triple keeps it at apps/web. A double has one frontend, also at apps/web,
// with the admin as a route group inside it. A single IS the frontend: its
// pages are at the project root, under src/.
func removeWebRoot(root, arch string) string {
	if arch == "single" {
		return root
	}
	return filepath.Join(root, "apps", "web")
}

func sharedRootFrom(root string) string {
	// Every place a Grit project keeps its shared types.
	//
	// A monorepo and a Next single have packages/shared. A Vite single mirrors
	// the package into its own source tree instead, because it has no workspace
	// to resolve "@repo/shared" through: src/shared now that the app owns the
	// project root, frontend/src/shared in a project scaffolded before it.
	//
	// Missing the first of those, a generated type was written to a
	// packages/shared that does not exist, and the resource's own page failed to
	// compile on a type the generator had reported writing.
	for _, candidate := range [][]string{
		{"packages", "shared"},
		{"src", "shared"},
		{"frontend", "src", "shared"},
	} {
		if dir := filepath.Join(append([]string{root}, candidate...)...); dirExists(dir) {
			return dir
		}
	}
	return filepath.Join(root, "packages", "shared")
}

// APIRoot returns the base directory for Go files.
//
// A single project keeps its Go module in api/ and gives the project root to
// the frontend. One scaffolded before that layout has the module at the root,
// and `grit generate resource` has to keep working in it: the go.mod is what
// says which, because it is the one file the module cannot be without.
func (g *Generator) APIRoot() string {
	return apiRootFor(g.Root, g.Architecture)
}

// apiRootFrom is where a project's Go module lives, read from the project
// rather than passed in.
//
// For every caller that has a root and no Generator, which is most of the
// standalone commands. They each worked this out for themselves and several
// got it wrong: a --single project keeps its module in api/, and four
// commands returned the project root instead, so `grit generate migration`
// wrote a pair into <root>/migrations that `grit migrate` could never find
// because it reads api/migrations.
func apiRootFrom(root string) string {
	arch, _ := readGritJSON(root)
	return apiRootFor(root, arch)
}

// displayPrefix renders the API root as a path relative to the project, for
// the lines a command prints.
//
// Derived from the root that was actually chosen rather than from the
// architecture, because those two disagreed: a single project got an empty
// prefix while its files went to api/, so every path printed named a file one
// directory up from where it was written.
func displayPrefix(root, apiRoot string) string {
	rel, err := filepath.Rel(root, apiRoot)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel) + "/"
}

// apiRootFor is the one implementation, for a caller that already knows the
// architecture.
//
// The directory on disk decides for a single project rather than the version
// that wrote it: api/go.mod is the current shape, and a project scaffolded
// before the Go module moved there keeps everything at the root.
func apiRootFor(root, architecture string) string {
	if architecture == "single" {
		if api := filepath.Join(root, "api"); fileExists(filepath.Join(api, "go.mod")) {
			return api
		}
		return root
	}
	return filepath.Join(root, "apps", "api")
}

// AdminRoot returns the base directory for admin frontend files.
// AdminRoot is the admin application's directory.
//
// Only meaningful for a project that HAS one: a double's panel is a route group
// inside the web app, and its code lives at AdminCodeRoot with its routes at
// AdminRoutesRoot. See admin_embedded.go.
// One question, one answer: this used to be a second copy of AdminCodeRoot's
// logic, and when a third shape arrived only one of the two learned about it. The
// registry injection reads this one, which is why a resource generated into a
// single project was written and never registered.
func (g *Generator) AdminRoot() string {
	return g.AdminCodeRoot()
}

// UseTanStack returns true if the project uses TanStack Router.
func (g *Generator) UseTanStack() bool {
	return g.Frontend == "tanstack"
}

// Names holds all the naming variants for a resource.
type Names struct {
	Pascal       string // Post
	Camel        string // post
	Snake        string // post
	Kebab        string // post
	Lower        string // post
	Plural       string // posts
	PluralPascal string // Posts
	PluralSnake  string // posts
	PluralKebab  string // posts
}

// NewGenerator creates a generator after detecting the project root and module path.
func NewGenerator(def *ResourceDefinition) (*Generator, error) {
	root, err := findProjectRoot()
	if err != nil {
		return nil, err
	}

	// Read grit.json for architecture and frontend
	arch, frontend := readGritJSON(root)

	module, err := readModulePath(root, arch)
	if err != nil {
		return nil, err
	}

	return &Generator{
		Root:         root,
		Module:       module,
		Architecture: arch,
		Frontend:     frontend,
		Definition:   def,
	}, nil
}

// Run generates all files for the resource and injects into existing files.
// announceResourceDef names the two files the admin half just produced, at the
// paths they are actually on disk.
//
// It reads them back rather than rebuilding them from a layout rule. There are
// two layouts in the wild, folder-per-resource and the flat one that predates
// it, and the writer picks between them by looking; a printer that guesses is
// how the output came to name a file that was never written.
//
// The overlay gets a line of its own the first time, because it is where
// custom cells, forms and tables go, and it is the half of the pair that is
// never overwritten. Announcing it once is the difference between finding that
// out here and finding it out after a regenerate eats an afternoon's work.
func (g *Generator) announceResourceDef(resourcesRoot string, names Names, hadCustom bool) {
	if def := scaffold.FindResourceDef(resourcesRoot, names.PluralKebab); def != "" {
		fmt.Printf("  ✓ %s\n", relFromRoot(g.Root, def))
	}
	if hadCustom {
		return
	}
	if custom := scaffold.FindResourceCustom(resourcesRoot, names.PluralKebab); custom != "" {
		fmt.Printf("  ✓ %s  (your custom cells and forms go here, never regenerated)\n",
			relFromRoot(g.Root, custom))
	}
}

func (g *Generator) Run() error {
	names := g.Names()
	apiRoot := g.APIRoot()
	apiPrefix := "apps/api/" // for display
	if g.Architecture == "single" {
		apiPrefix = ""
	}

	// Before the first write, and before the manifest is even opened: a name
	// that collides with a framework file breaks the build somewhere the
	// developer never touched, with an error that does not mention this
	// command.
	if !g.Force {
		if err := g.checkFileCollisions(names); err != nil {
			return err
		}
		// And a name whose plural another resource already owns, which breaks
		// the build the same way for a reason the file paths cannot show: they
		// are built from the singular and stay distinct while the table, the
		// routes and the emitted identifiers all collide.
		if err := g.checkPluralCollisions(names); err != nil {
			return err
		}
		// And a re-run over a resource whose files have been edited since we
		// wrote them, which is how anyone adds a field: same command, one more
		// entry in --fields, and the service layer the docs call yours is
		// rewritten without a word.
		if err := g.checkEditedFiles(names); err != nil {
			return err
		}
	}

	if err := g.checkFlagCombinations(); err != nil {
		return err
	}

	// --append-only depends on two calls the project makes, one when it
	// connects and one when it migrates. A project scaffolded before the flag
	// existed makes neither, and a model registering with a guard nobody
	// installs would protect nothing while looking finished.
	if g.Definition.AppendOnly {
		if err := g.prepareAppendOnly(); err != nil {
			return err
		}
	}
	if g.Definition.OwnedBy != "" && !g.Definition.AppendOnly {
		if err := g.prepareErasure(); err != nil {
			return err
		}
	}
	if g.Definition.Retain != "" {
		if err := g.prepareRetention(); err != nil {
			return err
		}
	}
	if g.Definition.AuditReads {
		if err := g.prepareReadAudit(); err != nil {
			return err
		}
	}
	// Update routes honour If-Match through this package, which a project
	// from before v3.219.0 does not have.
	if err := scaffold.WriteConcurrencyPackage(g.APIRoot(), g.Module, false); err != nil {
		return err
	}
	// Generated services take a concurrency.Precondition, which a copy of the
	// package from before it existed does not declare. Refreshed only when the
	// manifest proves nobody has edited it.
	if path := filepath.Join(g.APIRoot(), "internal", "concurrency", "concurrency.go"); !fileContainsText(path, "func FromRequest(") {
		body := strings.ReplaceAll(scaffold.APIConcurrencyGo(), "{{MODULE}}", g.Module)
		if g.refreshIfUnchanged(path, body) {
			fmt.Println("  ✓ Updated internal/concurrency/concurrency.go")
		} else {
			fmt.Println("  ⚠ internal/concurrency/concurrency.go predates concurrency.FromRequest, which")
			fmt.Println("    generated services use. Run grit upgrade, or replace it with the current template.")
		}
	}
	// Generated services scope owned rows by the actor on the context. That
	// helper is a file of its own, so a project from before it simply gets the
	// file, whatever it has done to authz.go.
	actorPath := filepath.Join(g.APIRoot(), "internal", "authz", "actor.go")
	if !fileExists(actorPath) && fileExists(filepath.Join(g.APIRoot(), "internal", "authz", "authz.go")) {
		if err := writeFileWithDirs(actorPath, strings.ReplaceAll(scaffold.APIAuthzActorGo(), "{{MODULE}}", g.Module)); err != nil {
			return fmt.Errorf("adding internal/authz/actor.go: %w", err)
		}
		fmt.Println("  ✓ Added internal/authz/actor.go")
	}

	// Formatted fields (email, tel, json, ...) are checked by packages a
	// project from before them does not have.
	if err := g.ensureFieldTypeSupport(g.Definition.Fields); err != nil {
		return err
	}

	fmt.Printf("\n  Generating resource: %s\n\n", names.Pascal)

	// Everything this resource writes is attributed to the resource, not to the
	// scaffold, so `grit upgrade --resource Product` knows what it owns. Nested
	// for an inline child: Start relabels rather than restarting.
	release, err := manifest.Start(g.Root, scaffold.DefaultVersion, "resource:"+names.Pascal)
	if err != nil {
		return err
	}
	defer func() {
		if saveErr := release(); saveErr != nil {
			fmt.Printf("  Could not write .grit/manifest.json: %v\n", saveErr)
		}
	}()

	// Inline child (from --items): generate it as its own full resource FIRST,
	// so the parent's has-many + handler can reference models.<Child>, and so
	// the child owns a belongs_to back to the parent (its FK filter powers the
	// parent detail page's items table). The child carries Hidden=true, so it
	// stays out of the sidebar and is managed inline / via the detail page.
	if g.Definition.Items != nil {
		// A line of an append-only record is part of that record. An entry
		// that cannot change, holding lines that can, is not append-only.
		if g.Definition.AppendOnly {
			g.Definition.Items.AppendOnly = true
		}
		// The lines of an audited record are part of what was read.
		if g.Definition.AuditReads {
			g.Definition.Items.AuditReads = true
		}
		childGen := &Generator{
			Root:         g.Root,
			Module:       g.Module,
			Architecture: g.Architecture,
			Frontend:     g.Frontend,
			Definition:   g.Definition.Items,
			Roles:        g.Roles,
		}
		if err := childGen.Run(); err != nil {
			return fmt.Errorf("generating inline items resource %q: %w", g.Definition.Items.Name, err)
		}
		fmt.Printf("\n  Continuing parent resource: %s\n\n", names.Pascal)
	}

	// Before the model is written, because afterwards the old field list is
	// gone. A regenerate with fewer fields than last time is legitimate and is
	// not refused; it is also the thing nobody notices, because the output of
	// the second run looks exactly like the output of the first (review 2.23).
	g.reportDroppedFields(names)

	// 1. Create new Go files
	if err := g.writeGoModel(names); err != nil {
		return fmt.Errorf("writing Go model: %w", err)
	}
	fmt.Printf("  ✓ %sinternal/models/%s.go\n", apiPrefix, names.Snake)

	// Auto-number fields (name:string:auto): stand up the sequence package +
	// Counter migration so the BeforeCreate hook (generated above) can call
	// sequence.Next. GenerateSequence is idempotent about the shared package.
	for _, f := range g.Definition.Fields {
		if !f.IsAuto() {
			continue
		}
		prefix := f.AutoPrefix
		if prefix == "" {
			prefix = defaultPrefix(names.Pascal)
		}
		// Counter and TenantOwned, so the wrapper written in this same run
		// draws from the row the hook above numbers from (grit#321).
		if err := generateSequenceAt(g.Root, g.Module, g.Architecture, SequenceOptions{
			Name:        names.Pascal,
			Prefix:      prefix,
			Counter:     SequenceCounterName(names.Pascal, f.Name),
			TenantOwned: g.Definition.TenantOwned,
		}); err != nil {
			return fmt.Errorf("setting up auto-number for field %q: %w", f.Name, err)
		}
	}

	// Everything from here comes out of that model: the service, the handler,
	// the routes, the shared type and schema, the admin screen. Recorded in
	// the manifest so `grit doctor` can say when one of them is older than
	// the model it describes, which is the state a hand-added column leaves
	// the admin form and the create request in, silently.
	//
	// After the model is written, so the hash is the model this run produced,
	// and after the auto-number sequence package, which is framework code
	// every resource shares rather than anything derived from this one.
	// Cleared when Run returns, so one generator's source cannot leak into
	// the next command's writes.
	generatedModel := filepath.Join(apiRoot, "internal", "models", names.Snake+".go")
	manifest.DerivedFrom(generatedModel, ModelShape(generatedModel))
	defer manifest.DerivedFromNothing()

	if err := g.writeGoService(names); err != nil {
		return fmt.Errorf("writing Go service: %w", err)
	}
	fmt.Printf("  ✓ %sinternal/services/%s.go\n", apiPrefix, names.Snake)

	// The generated handler calls database.Write, so the file that defines it
	// has to be there. grit upgrade does not refresh API code, so a project
	// generated before v3.146.0 would otherwise get a handler referring to a
	// function it has never seen. Written only when absent: it is framework
	// code, but it is in the user's tree and may have been edited.
	if err := g.ensureDialectHelper(); err != nil {
		return err
	}

	// A declared sync policy needs code that can honour it. Checked before
	// routes.go is injected, so the project is never left declaring a policy
	// nothing enforces.
	if err := g.ensureSyncPolicySupport(); err != nil {
		return err
	}

	// Generated handlers emit domain events rather than calling the audit log
	// directly, so the bus and its default subscribers have to exist.
	if err := g.ensureEventsSupport(); err != nil {
		return err
	}

	// A public handler asks paginate for a price window, which a paginate.go
	// from before range filters cannot give it. Checked before the handler is
	// written, so the project is never left with code its own helpers reject.
	if err := g.ensurePaginateSupport(); err != nil {
		return err
	}

	// A workflow field turns the status column into a state machine: a
	// definition, a guarded transition service and a transition endpoint.
	if err := g.writeWorkflow(names); err != nil {
		return err
	}

	if err := g.writeGoHandler(names); err != nil {
		return fmt.Errorf("writing Go handler: %w", err)
	}
	fmt.Printf("  ✓ %sinternal/handlers/%s.go\n", apiPrefix, names.Snake)

	if err := g.writeGoImportHandler(names); err != nil {
		return fmt.Errorf("writing the CSV import: %w", err)
	}

	// A factory, and the tests that use it.
	//
	// Until now this command wrote twelve files and no test, so the only
	// thing between a generator change and a broken resource was somebody
	// scaffolding a project by hand and looking at it. What the tests
	// assert is the wiring rather than the CRUD: that the route refuses an
	// anonymous caller, that the permission is checked and not merely
	// declared, that a created row survives the round trip, and that an
	// unknown id is a 404 rather than a 500.
	// Where this resource's conditional rules go: editable while a draft,
	// approvable by anyone but the raiser. A stub with the rules commented out,
	// because an empty file teaches nothing and a working rule would be a guess
	// about the domain that is wrong more often than right.
	if err := g.ensurePoliciesRegistry(); err != nil {
		return err
	}
	if err := g.writePolicy(names); err != nil {
		return fmt.Errorf("writing the policy: %w", err)
	}
	// The registration goes into policies.go, which every resource registers
	// in: its content follows which resources exist rather than any model's
	// fields. Suspended over the injection as well as over the write, because
	// the injection is by this generator and would otherwise take the source
	// straight back.
	if err := func() error {
		defer manifest.SuspendSource()()
		return g.injectPolicyRegistration(names)
	}(); err != nil {
		return fmt.Errorf("registering the policy: %w", err)
	}
	// And make main call Register, without which every rule in that package
	// is registered into a map nothing ever fills. It had no caller at all
	// until v3.451.0: the package was generated, documented and dead.
	if err := g.injectPolicyBoot(); err != nil {
		return fmt.Errorf("wiring the policies into main: %w", err)
	}
	fmt.Printf("  ✓ %sinternal/policies/%s.go\n", apiPrefix, names.Snake)

	// MCP tools, when the plugin is installed. Self-registering, so there is
	// nothing to inject and nothing for a removal to unpick: see
	// internal/generate/mcp_tools.go.
	if path, err := g.writeMCPTools(); err != nil {
		return fmt.Errorf("writing the MCP tools: %w", err)
	} else if path != "" {
		fmt.Printf("  ✓ %s\n", relFromRoot(g.Root, path))
	}

	// The index an embedding needs, as a checked-in pair. Postgres only, and
	// only for a resource that has one: see internal/generate/vector_index.go.
	for _, f := range g.Definition.Fields {
		name, wrote, err := g.writeVectorIndexMigration(names, f)
		if err != nil {
			return err
		}
		switch {
		case name == "":
		case wrote:
			fmt.Printf("  ✓ %smigrations/%s.{up,down}.sql\n", apiPrefix, name)
			fmt.Printf("      the hnsw index for %s. Run grit migrate to build it\n", toSnakeCase(f.Name))
		default:
			// Said out loud because --force promises to rewrite this
			// resource's files, and the migration directory is not one of
			// them: a second copy of this pair would record as applied
			// alongside the first, and either one's down would drop the index
			// they share (grit#197).
			fmt.Printf("  • %smigrations/%s.{up,down}.sql exists, left alone\n", apiPrefix, name)
			fmt.Printf("      the hnsw index for %s is already a migration. Edit that pair\n", toSnakeCase(f.Name))
			fmt.Printf("      rather than regenerating: a second copy would drop the shared index on rollback\n")
		}
	}

	if err := g.ensureFactoryCounter(); err != nil {
		return err
	}
	if err := g.writeFactory(names); err != nil {
		return fmt.Errorf("writing the factory: %w", err)
	}
	fmt.Printf("  ✓ %sinternal/factory/%s.go\n", apiPrefix, names.Snake)

	if err := g.writeResourceTest(names); err != nil {
		return fmt.Errorf("writing the tests: %w", err)
	}
	fmt.Printf("  ✓ %sinternal/handlers/%s_test.go\n", apiPrefix, names.Snake)

	fmt.Printf("  ✓ %sinternal/handlers/%s_import.go\n", apiPrefix, names.Snake)
	fmt.Printf("  ✓ %sinternal/services/%s_import.go\n", apiPrefix, names.Snake)

	// --tree: the hierarchy queries. Written before the public surface so a
	// public tree endpoint has a service to call.
	if err := g.writeTreeService(names); err != nil {
		return err
	}

	// --public: a narrow read-only surface for callers with no user.
	if err := g.writePublicResource(names); err != nil {
		return err
	}

	// Shared types (monorepo only)
	sharedDir := g.SharedRoot()
	if dirExists(sharedDir) {
		if err := g.writeZodSchema(names); err != nil {
			return fmt.Errorf("writing Zod schema: %w", err)
		}
		fmt.Printf("  ✓ %s/schemas/%s.ts\n", relativeToRoot(g.Root, sharedDir), names.Kebab)

		if err := g.writeTSTypes(names); err != nil {
			return fmt.Errorf("writing TS types: %w", err)
		}
		fmt.Printf("  ✓ %s/types/%s.ts\n", relativeToRoot(g.Root, sharedDir), names.Kebab)
	}

	// Write hooks for web app (monorepo: apps/web, check both hooks/ and src/hooks/)
	webHooksDir := filepath.Join(g.Root, "apps", "web", "hooks")
	webTanStackHooksDir := filepath.Join(g.Root, "apps", "web", "src", "hooks")
	// src/routes is what makes it a Vite app, and a Vite app keeps hooks under
	// src/ whatever else is lying around at the app root.
	viteWeb := dirExists(filepath.Join(g.Root, "apps", "web", "src", "routes"))
	if dirExists(webHooksDir) && !viteWeb {
		if err := g.writeReactQueryHooks(names, "web"); err != nil {
			return fmt.Errorf("writing web hooks: %w", err)
		}
		fmt.Printf("  ✓ apps/web/hooks/use-%s.ts\n", names.PluralKebab)
	} else if dirExists(webTanStackHooksDir) {
		if err := g.writeReactQueryHooksTanStack(names, filepath.Join(g.Root, "apps", "web", "src", "hooks")); err != nil {
			return fmt.Errorf("writing web hooks: %w", err)
		}
		fmt.Printf("  ✓ apps/web/src/hooks/use-%s.ts\n", names.PluralKebab)
	}

	// The customer's half: the pages, the form and the sidebar entry in
	// apps/web/app/(app), or the descriptor alone at the headless level.
	// Nothing at all outside a SaaS project, which is what every version
	// before v3.584.0 wrote for every project.
	if err := g.writePortalFiles(names); err != nil {
		return fmt.Errorf("writing the customer screens: %w", err)
	}

	// The read layer for --public: /public/<plural> with the API key on every
	// request, typed against the allowlist. Without it the hooks above are the
	// only fetch layer a public page has, and they answer 401 (grit#91).
	if path, err := g.writePublicWebReads(names); err != nil {
		return fmt.Errorf("writing public web reads: %w", err)
	} else if path != "" {
		fmt.Printf("  ✓ %s\n", path)
	}

	// Write hooks for single app frontend
	singleHooksDir := filepath.Join(g.Root, "frontend", "src", "hooks")
	if g.Architecture == "single" && dirExists(singleHooksDir) {
		if err := g.writeReactQueryHooksTanStack(names, singleHooksDir); err != nil {
			return fmt.Errorf("writing frontend hooks: %w", err)
		}
		fmt.Printf("  ✓ frontend/src/hooks/use-%s.ts\n", names.PluralKebab)
	}

	// Write admin resource definition + page (if admin app exists)
	adminResourcesDir := filepath.Join(g.AdminCodeRoot(), "resources")
	adminTanStackResourcesDir := g.tanStackResourcesRoot()
	// Whether the admin half actually ran. The closing message promised a
	// sidebar entry unconditionally on a triple project, including when there
	// was no admin directory to write to and nothing had been written: a green
	// tick, and a next step pointing at a screen that does not exist.
	wroteAdmin := false
	// A TanStack panel is asked for first: in the SPA both roots are the same
	// directory, and the Next branch would claim it and write a page.tsx the
	// router never looks at.
	if dirExists(adminResourcesDir) && !g.AdminIsTanStack() {
		wroteAdmin = true
		// Next.js admin
		//
		// Whether the overlay is new decides what we say about it below, and
		// writeResourceCustomStub refuses to touch one that already exists, so
		// the question has to be asked before the write rather than after.
		hadCustom := scaffold.FindResourceCustom(adminResourcesDir, names.PluralKebab) != ""
		if err := g.writeResourceDefinition(names); err != nil {
			return fmt.Errorf("writing resource definition: %w", err)
		}
		g.announceResourceDef(adminResourcesDir, names, hadCustom)

		if err := g.writeResourcePage(names); err != nil {
			return fmt.Errorf("writing resource page: %w", err)
		}
		routes := relativeToRoot(g.Root, g.AdminRoutesRoot())
		fmt.Printf("  ✓ %s/(dashboard)/resources/%s/page.tsx\n", routes, names.PluralKebab)

		if err := g.writeResourceDetailPage(names); err != nil {
			return fmt.Errorf("writing resource detail page: %w", err)
		}
		fmt.Printf("  ✓ %s/(dashboard)/resources/%s/[id]/page.tsx\n", routes, names.PluralKebab)
	} else if dirExists(adminTanStackResourcesDir) {
		wroteAdmin = true
		// TanStack admin
		hadCustom := scaffold.FindResourceCustom(adminTanStackResourcesDir, names.PluralKebab) != ""
		if err := g.writeResourceDefinitionTanStack(names); err != nil {
			return fmt.Errorf("writing resource definition: %w", err)
		}
		g.announceResourceDef(adminTanStackResourcesDir, names, hadCustom)

		if err := g.writeResourcePageTanStack(names); err != nil {
			return fmt.Errorf("writing resource page: %w", err)
		}
		routes := relativeToRoot(g.Root, g.adminTanStackRoutesRoot())
		fmt.Printf("  ✓ %s/_dashboard/resources/%s/index.tsx\n", routes, names.PluralKebab)

		if err := g.writeResourceDetailPageTanStack(names); err != nil {
			return fmt.Errorf("writing resource detail page: %w", err)
		}
		fmt.Printf("  ✓ %s/_dashboard/resources/%s/$id.tsx\n", routes, names.PluralKebab)
	}

	// Mobile (Expo) screens + hooks — file-based routing means creating the
	// files under apps/expo/app/<plural>/ registers /<plural> and /<plural>/:id.
	if g.hasMobileApp() {
		if err := g.writeMobileFiles(names); err != nil {
			return fmt.Errorf("writing mobile files: %w", err)
		}
		fmt.Printf("  ✓ apps/expo/hooks/use-%s.ts\n", names.PluralKebab)
		fmt.Printf("  ✓ apps/expo/app/%s/index.tsx\n", names.PluralKebab)
		fmt.Printf("  ✓ apps/expo/app/%s/[id].tsx\n", names.PluralKebab)
		fmt.Printf("  ✓ apps/expo/app/%s/new.tsx\n", names.PluralKebab)
		fmt.Printf("  ✓ apps/expo/app/%s/edit/[id].tsx\n", names.PluralKebab)
		fmt.Printf("  ✓ apps/expo/components/resource-forms/%s-form.tsx\n", names.PluralKebab)
	}

	// Monorepo desktop client (apps/desktop): generate offline-first CRUD
	// screens (local mirror + outbox via the sync engine) AND register the
	// resource for background sync. The Go syncTables var is the single source
	// of truth (the frontend reads it).
	if g.hasDesktopClient() {
		if err := g.writeDesktopClientResourceFiles(names); err != nil {
			return fmt.Errorf("writing desktop client files: %w", err)
		}
		fmt.Printf("  ✓ apps/desktop/frontend/src/routes/_app/%s.index.tsx\n", names.Plural)
		fmt.Printf("  ✓ apps/desktop/frontend/src/routes/_app/%s.new.tsx\n", names.Plural)
		fmt.Printf("  ✓ apps/desktop/frontend/src/routes/_app/%s.$id.edit.tsx\n", names.Plural)
		fmt.Printf("  ✓ apps/desktop/frontend/src/hooks/use-%s.ts\n", names.PluralKebab)
		if err := g.injectDesktopSyncTable(names); err != nil {
			return fmt.Errorf("registering desktop sync table: %w", err)
		}
		fmt.Printf("  ✓ apps/desktop: registered %q for offline sync\n", names.Plural)
	}

	fmt.Println()

	// 2. Inject into existing files
	fmt.Println("  Injecting into existing files...")

	if err := g.injectAll(names); err != nil {
		return fmt.Errorf("injecting code: %w", err)
	}

	// After injectAll, always. It decides a resource is already wired by
	// finding its handler in routes.go, and a transition route mounted first
	// makes it skip every CRUD route for that resource.
	if err := g.ensureWorkflowRoutes(names); err != nil {
		return err
	}
	if err := g.ensurePublicRoutes(names); err != nil {
		return err
	}
	g.ensureTreeRoutes(names)

	// Resolve new Go dependencies if needed
	needsDatatypes := false
	for _, f := range g.Definition.Fields {
		if f.NeedsDatatypesImport() {
			needsDatatypes = true
			break
		}
	}
	if needsDatatypes {
		cmd := exec.Command("go", "get", "gorm.io/datatypes")
		cmd.Dir = apiRoot
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("adding gorm.io/datatypes dependency: %w\n%s", err, string(out))
		}
		fmt.Println("  ✓ Added gorm.io/datatypes dependency")
	}

	fmt.Println()
	fmt.Printf("  ✅ Resource %s generated successfully!\n\n", names.Pascal)
	// The server does not migrate on start, so without step 2 the first request
	// to the new resource is a 500 about a table that does not exist, and these
	// steps were the only instructions on screen.
	// An embedding column needs the extension, and the stock image has no
	// pgvector. grit migrate creates the extension itself, so the only thing
	// left to say is which image carries it (grit#191).
	for _, f := range g.Definition.Fields {
		if !f.IsVector() {
			continue
		}
		fmt.Printf("  %s is a pgvector column.\n", toSnakeCase(f.Name))
		fmt.Printf("    grit migrate creates the extension before it migrates, so there is\n")
		fmt.Printf("    nothing to run by hand. It needs a server that carries pgvector:\n")
		fmt.Printf("    the stock postgres image does not. In docker-compose.yml use\n\n")
		fmt.Printf("        image: pgvector/pgvector:pg16\n\n")
		fmt.Printf("    %d dimensions is part of the column type, so changing it later means\n", f.VectorDim())
		fmt.Printf("    a migration and re-embedding every row. It is cheap to get right now.\n\n")
		break
	}

	fmt.Printf("  Next steps:\n")
	if g.Architecture == "single" {
		fmt.Printf("    1. cd api && go build ./...\n")
	} else {
		fmt.Printf("    1. cd apps/api && go build ./...\n")
	}
	fmt.Printf("    2. grit migrate   (creates the %s table)\n", names.PluralSnake)
	if g.Architecture == "single" {
		fmt.Printf("    3. Restart the server\n")
	} else {
		fmt.Printf("    3. Restart the API server\n")
	}
	if g.Architecture == "triple" {
		if wroteAdmin {
			fmt.Printf("    4. The admin panel will show %s in the sidebar\n", names.PluralPascal)
		} else {
			fmt.Printf("\n  This project is configured as triple but has no admin app at\n")
			fmt.Printf("  apps/admin/resources, so the resource definition and its screens\n")
			fmt.Printf("  were skipped. The API, the shared types and the web hooks are done.\n")
		}
	}
	fmt.Println()

	// The access table is read out of the route files, and this command just
	// wrote one. Regenerating it here is what keeps the routes screen's access
	// column true for a resource added after the project was scaffolded.
	//
	// A failure is reported and not returned: the resource is written, the
	// build works, and the only thing a stale table costs is one column on one
	// screen. Failing the command after twelve files landed would be worse.
	if res, err := accessgen.Generate(g.Root); err != nil {
		fmt.Printf("  ! the access table could not be regenerated: %v\n", err)
		fmt.Printf("    run `grit doctor` for the detail; the resource itself is fine\n\n")
	} else if res.Changed {
		fmt.Printf("  ✓ %s now covers %d routes\n\n", res.Path, res.Routes)
	}

	return nil
}

// Names builds all naming variants from the resource name.
func (g *Generator) Names() Names {
	return MakeNames(g.Definition.Name)
}

// MakeNames builds the standard naming variants for any raw resource name.
// Exposed so other generators (e.g. sequence) can reuse the same conversion.
func MakeNames(raw string) Names {
	pascal := toPascalCase(raw)
	snake := toSnakeCase(pascal)
	kebab := strings.ReplaceAll(snake, "_", "-")
	camel := strings.ToLower(pascal[:1]) + pascal[1:]
	lower := strings.ToLower(pascal)

	plural := Pluralize(snake)
	pluralPascal := toPascalCase(plural)
	pluralKebab := strings.ReplaceAll(plural, "_", "-")

	return Names{
		Pascal:       pascal,
		Camel:        camel,
		Snake:        snake,
		Kebab:        kebab,
		Lower:        lower,
		Plural:       plural,
		PluralPascal: pluralPascal,
		PluralSnake:  plural,
		PluralKebab:  pluralKebab,
	}
}

func findProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("getting working directory: %w", err)
	}

	// grit.json first, across the whole walk, before any fallback is
	// considered.
	//
	// Ordering, not preference. These checks used to run together at each
	// level, and in a single-architecture project the Go module is api/,
	// which holds both go.mod and internal/. Running this command from there
	// matched the "single app" fallback and returned api/ as the project
	// root, one directory below the real one. grit.json was never read, the
	// architecture fell back to triple, and a whole resource was written into
	// api/apps/api/internal: a tree no Go module compiles. The command
	// reported success.
	for d := dir; ; {
		if fileExists(filepath.Join(d, "grit.json")) {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}

	// No grit.json anywhere above: a project from before it existed, or a
	// directory that is not a Grit project at all. Fall back to the shape
	// markers.
	for {
		if fileExists(filepath.Join(dir, "docker-compose.yml")) ||
			fileExists(filepath.Join(dir, "turbo.json")) {
			return dir, nil
		}
		if fileExists(filepath.Join(dir, "go.mod")) && dirExists(filepath.Join(dir, "internal")) {
			return dir, nil
		}
		if fileExists(filepath.Join(dir, "apps", "api", "go.mod")) {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find project root (no grit.json, docker-compose.yml, or turbo.json found)")
		}
		dir = parent
	}
}

// readGritJSON reads the grit.json manifest for architecture and frontend.
// Returns defaults ("triple", "next") if file doesn't exist.
func readGritJSON(root string) (string, string) {
	data, err := os.ReadFile(filepath.Join(root, "grit.json"))
	if err != nil {
		// Fallback: detect architecture from directory structure
		if dirExists(filepath.Join(root, "frontend")) && !dirExists(filepath.Join(root, "apps")) {
			return "single", "tanstack"
		}
		return "triple", "next"
	}

	// Simple JSON parsing without encoding/json to avoid import bloat
	content := string(data)
	arch := extractJSONValue(content, "architecture")
	frontend := extractJSONValue(content, "frontend")

	if arch == "" {
		arch = "triple"
	}
	if frontend == "" {
		frontend = "next"
	}

	return arch, frontend
}

// extractJSONValue does simple string extraction from JSON (avoids encoding/json import).
func extractJSONValue(json, key string) string {
	search := fmt.Sprintf(`"%s"`, key)
	idx := strings.Index(json, search)
	if idx < 0 {
		return ""
	}

	// Find the value after the colon
	rest := json[idx+len(search):]
	colonIdx := strings.Index(rest, ":")
	if colonIdx < 0 {
		return ""
	}
	rest = rest[colonIdx+1:]

	// Find the quoted value
	startQuote := strings.Index(rest, `"`)
	if startQuote < 0 {
		return ""
	}
	rest = rest[startQuote+1:]
	endQuote := strings.Index(rest, `"`)
	if endQuote < 0 {
		return ""
	}
	return rest[:endQuote]
}

func readModulePath(root, arch string) (string, error) {
	// Every place a Grit project has ever put its go.mod, in the order that
	// answers soonest for the layout this project most likely is.
	//
	// api/ for a single, apps/api for a monorepo, the project root for a single
	// scaffolded before api/ existed. The architecture only decides which to try
	// first: the file itself decides the answer, so a project that disagrees with
	// its own grit.json still resolves instead of failing on a path that was
	// correct in the abstract.
	candidates := []string{
		filepath.Join(root, "apps", "api", "go.mod"),
		filepath.Join(root, "api", "go.mod"),
		filepath.Join(root, "go.mod"),
	}
	if arch == "single" {
		candidates = []string{
			filepath.Join(root, "api", "go.mod"),
			filepath.Join(root, "go.mod"),
			filepath.Join(root, "apps", "api", "go.mod"),
		}
	}

	var data []byte
	var err error
	for _, path := range candidates {
		data, err = os.ReadFile(path)
		if err == nil {
			break
		}
	}
	if err != nil {
		return "", fmt.Errorf("reading go.mod: %w (checked %s)", err, strings.Join(candidates, ", "))
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimPrefix(line, "module "), nil
		}
	}

	return "", fmt.Errorf("no module directive found in go.mod")
}

// commonInitialisms is the set of Go initialisms that should be fully
// uppercased when converting snake_case/kebab-case to PascalCase. Matches
// the rules enforced by golint/staticcheck so generated code is idiomatic.
var commonInitialisms = map[string]bool{
	"acl":   true,
	"api":   true,
	"ascii": true,
	"cpu":   true,
	"css":   true,
	"db":    true,
	"dns":   true,
	"eof":   true,
	"guid":  true,
	"html":  true,
	"http":  true,
	"https": true,
	"id":    true,
	"ip":    true,
	"json":  true,
	"jwt":   true,
	"lhs":   true,
	"pdf":   true,
	"qps":   true,
	"ram":   true,
	"rhs":   true,
	"rpc":   true,
	"sla":   true,
	"smtp":  true,
	"sql":   true,
	"ssh":   true,
	"tcp":   true,
	"tls":   true,
	"ttl":   true,
	"udp":   true,
	"ui":    true,
	"uid":   true,
	"url":   true,
	"utf8":  true,
	"uuid":  true,
	"vm":    true,
	"xml":   true,
	"xmpp":  true,
	"xsrf":  true,
	"xss":   true,
}

func toPascalCase(s string) string {
	// Handle snake_case, kebab-case, and already PascalCase
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-' || r == ' '
	})

	if len(parts) == 0 {
		return s
	}

	result := ""
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		if commonInitialisms[strings.ToLower(part)] {
			result += strings.ToUpper(part)
		} else {
			result += strings.ToUpper(part[:1]) + part[1:]
		}
	}
	return result
}

// toSnakeCase converts PascalCase / camelCase / already-snake to snake_case.
// Handles initialism runs: "OwnerID" → "owner_id", "ImageURL" → "image_url",
// "APIKey" → "api_key" (not "a_p_i_key").
func toSnakeCase(s string) string {
	runes := []rune(s)
	var result []rune
	for i, r := range runes {
		if unicode.IsUpper(r) {
			// Insert underscore before this uppercase letter when:
			//   (a) the previous rune was lowercase (camelCase boundary), OR
			//   (b) the previous rune was uppercase AND the next rune is lowercase
			//       (end of an initialism run, e.g. URLPath -> URL|Path)
			if i > 0 {
				prev := runes[i-1]
				if unicode.IsLower(prev) {
					result = append(result, '_')
				} else if unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
					result = append(result, '_')
				}
			}
			result = append(result, unicode.ToLower(r))
		} else {
			result = append(result, r)
		}
	}
	return string(result)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// hasDesktopClient reports whether the monorepo has a Wails desktop client
// (apps/desktop with the sync-enabled app.go) to register the resource with.
func (g *Generator) hasDesktopClient() bool {
	return fileExists(filepath.Join(g.Root, "apps", "desktop", "app.go"))
}

// injectDesktopSyncTable adds the resource's table to the desktop client's
// syncTables var (the // grit:sync-tables marker), so the background mirror and
// offline toggle cover it automatically. Idempotent.
//
// This does NOT use the generic injectBefore: the table name (e.g. "buildings")
// appears in docstring examples elsewhere in app.go, which would make the
// substring-based already-injected guard falsely skip a real injection. So we
// scope both the duplicate check and the insertion to the syncTables var block.
func (g *Generator) injectDesktopSyncTable(names Names) error {
	path := filepath.Join(g.Root, "apps", "desktop", "app.go")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	content := string(data)

	const marker = "// grit:sync-tables"
	markerIdx := strings.Index(content, marker)
	if markerIdx == -1 {
		// Older desktop scaffold without the marker — nothing to do.
		return nil
	}
	// The var block is everything from "var syncTables" up to the marker.
	blockStart := strings.Index(content, "var syncTables")
	if blockStart == -1 || blockStart > markerIdx {
		return nil
	}
	block := content[blockStart:markerIdx]
	entryQuoted := "\"" + names.Plural + "\""
	if strings.Contains(block, entryQuoted) {
		return nil // already registered
	}

	// Insert the entry on its own line immediately before the marker line.
	lineStart := strings.LastIndexByte(content[:markerIdx], '\n') + 1
	insertion := "\t" + entryQuoted + ",\n"
	updated := content[:lineStart] + insertion + content[lineStart:]
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		return err
	}
	manifest.Refresh(path)
	return nil
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// writeFileWithDirs writes a generated file, creating parent directories as
// needed. Go files are gofmt'd on the way out (see internal/codefmt).
func writeFileWithDirs(path, content string) error {
	// An admin file landing inside the web app has its imports and links
	// repointed. Keyed on the destination, because the admin's screens are
	// written from several places and a rewrite at any one of them would miss the
	// others: that is how a resource's pages were repointed and its definition was
	// not, and the build failed on the definition.
	content = embeddedAdminFileContent(path, content)

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}
	final := codefmt.File(path, content)
	if err := os.WriteFile(path, []byte(final), 0644); err != nil {
		return err
	}
	manifest.Note(path, final)
	return nil
}

// ensureDialectHelper writes internal/database/dialect.go when it is missing.
//
// database.Write and database.SupportsReturning are what let a generated
// handler use RETURNING on Postgres and SQLite while still reloading on MySQL,
// which has no such clause and does not say so.
func (g *Generator) ensureDialectHelper() error {
	path := filepath.Join(g.APIRoot(), "internal", "database", "dialect.go")
	if fileExists(path) {
		return nil
	}
	body := strings.ReplaceAll(scaffold.APIDialectGo(), "{{MODULE}}", g.Module)
	if err := writeFileWithDirs(path, body); err != nil {
		return fmt.Errorf("writing dialect helper: %w", err)
	}
	fmt.Println("  ✓ Added internal/database/dialect.go")
	return nil
}

// checkFlagCombinations refuses combinations the generated code cannot honour,
// before anything is written.
func (g *Generator) checkFlagCombinations() error {
	// The tree endpoints (the whole tree, breadcrumbs, move, reorder) read and
	// rearrange rows by id with no notion of an owner. An owned tree would scope
	// its list and hand its hierarchy to every signed-in user anyway.
	if g.Definition.Tree && g.Definition.IsOwned() {
		return fmt.Errorf("--tree and --owned-by cannot be combined yet: the tree " +
			"endpoints are not scoped to an owner, so every signed-in user could read " +
			"and rearrange every row. Generate it with one or the other")
	}
	// Public reads are anonymous and the tree endpoints return the whole
	// hierarchy at once, so neither could say who read which rows.
	if g.Definition.AuditReads && g.Definition.Public {
		return fmt.Errorf("--audit-reads and --public cannot be combined: public reads " +
			"are anonymous, so there is nobody to record. Serve the resource to signed-in " +
			"callers, or leave its reads unaudited")
	}
	if g.Definition.AuditReads && g.Definition.Tree {
		return fmt.Errorf("--audit-reads and --tree cannot be combined yet: the tree " +
			"endpoints return the whole hierarchy without recording who read it")
	}
	// A confidential resource with no owner column is readable by nobody: the
	// scope has no column to compare against, so every caller but a grant
	// holder matches nothing. That is never what somebody meant to type, and
	// finding out costs a generate, a migrate and a confused afternoon.
	if g.Definition.Confidential && !g.Definition.IsOwned() {
		return fmt.Errorf("--confidential needs --owned-by: without an owner column there "+
			"is nobody the rows belong to, so nobody but a holder of %s could read them. "+
			"Add --owned-by <user field>", g.Definition.ConfidentialPermission())
	}
	// Public reads are anonymous, so there is no actor to scope by and the
	// rows would be served to the internet, which is the opposite of the flag.
	if g.Definition.Confidential && g.Definition.Public {
		return fmt.Errorf("--confidential and --public cannot be combined: public reads are " +
			"anonymous and unscoped, so marking a resource confidential and then publishing " +
			"it hands every row to the internet")
	}
	// --tenant-owned embeds tenant.Owned, and the package that declares it comes
	// from the multitenant plugin. Without the plugin the model imports a
	// package that is not there, so the project stops building, and the error
	// names the Go toolchain rather than this command: "package
	// keep/internal/tenant is not in std". Nothing said the flag had a
	// prerequisite until the build broke.
	if g.Definition.TenantOwned && !fileExists(filepath.Join(g.APIRoot(), "internal", "tenant", "tenant.go")) {
		return fmt.Errorf("--tenant-owned needs the multitenant plugin, which is what " +
			"supplies internal/tenant: the model embeds tenant.Owned, so without that " +
			"package the project will not build. Run `grit plugin add multitenant` first, " +
			"or generate the resource without --tenant-owned")
	}
	return g.Definition.checkRetention()
}
