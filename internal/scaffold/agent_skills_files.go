package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeAgentSkillsFiles writes AGENTS.md, CLAUDE.md and .agents/skills into a
// new project.
//
// Every one of these is written once and never overwritten, because they are
// the project's instructions to whoever works on it and a developer edits
// them. grit upgrade refreshes only the files it still owns; see skillOwned.
//
// Shape-aware on purpose. One set of instructions cannot be right for all
// four architectures: in single the Go module is api/ and the frontend is the
// repository root, in triple they are apps/api and apps/web. An agent told
// the wrong layout writes files into directories that are not compiled.
func writeAgentSkillsFiles(root string, opts Options) error {
	layout := layoutFor(string(opts.Architecture))

	files := map[string]string{
		filepath.Join(root, "AGENTS.md"): agentsRootDoc(opts, layout),
		// Anthropic's tooling reads CLAUDE.md, everything else reads
		// AGENTS.md. One import keeps them from drifting apart.
		filepath.Join(root, "CLAUDE.md"): "@AGENTS.md\n",
	}

	// The visual contract. Only where there is something to look at: an
	// API-only project has no page to measure.
	//
	// In this map rather than a framework-owned one because the loop below
	// skips a file that already exists, which is the behaviour this needs.
	// DESIGN.md holds the project's own decisions once somebody has made
	// them, and a refresh that overwrote them would throw away the thing
	// the document is for.
	if !opts.APIOnly {
		files[filepath.Join(root, "DESIGN.md")] = designContractMD(opts)
	}
	for name, body := range agentSkills(opts, layout) {
		files[filepath.Join(root, ".agents", "skills", name, "SKILL.md")] = body
	}

	for path, content := range files {
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}

// layout is where things live in one architecture.
type layout struct {
	Arch string
	// GoDir is the Go module root, relative to the project root.
	GoDir string
	// Build and Test run from the project root.
	Build string
	Test  string
	// Frontend is where the UI lives, or "" for an API-only project.
	Frontend string
	// AdminResources is where a resource definition lands.
	AdminResources string
	// Shared is where the generated types and Zod schemas land.
	Shared string
}

func layoutFor(arch string) layout {
	switch arch {
	case "single":
		return layout{
			Arch: "single", GoDir: "api",
			Build: "cd api && go build ./...", Test: "cd api && go test ./...",
			Frontend: "src", AdminResources: "src/admin-panel/resources", Shared: "src/shared",
		}
	case "double":
		return layout{
			Arch: "double", GoDir: "apps/api",
			Build: "cd apps/api && go build ./...", Test: "cd apps/api && go test ./...",
			Frontend: "apps/web", AdminResources: "apps/web/admin/resources", Shared: "packages/shared/src",
		}
	case "api":
		return layout{
			Arch: "api", GoDir: "apps/api",
			Build: "cd apps/api && go build ./...", Test: "cd apps/api && go test ./...",
		}
	default:
		return layout{
			Arch: "triple", GoDir: "apps/api",
			Build: "cd apps/api && go build ./...", Test: "cd apps/api && go test ./...",
			Frontend: "apps/web", AdminResources: "apps/admin/resources", Shared: "packages/shared/src",
		}
	}
}

func agentsRootDoc(opts Options, l layout) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", opts.ProjectName)
	fmt.Fprintf(&b, "A Grit project: Go API, React frontend, generated admin panel. Architecture `%s`.\n\n", l.Arch)

	b.WriteString("## Read this before writing code\n\n")
	b.WriteString("**Do not hand-write CRUD.** `grit generate resource` writes the Go model,\n")
	b.WriteString("service, handler, policies, routes, tests, CSV import and export, the Zod\n")
	b.WriteString("schema, the TypeScript types and the admin screens in one command. Writing\n")
	b.WriteString("those by hand produces code that does not match the project's conventions\n")
	b.WriteString("and costs a thousand times the tokens. See `.agents/skills/generating-resources`.\n\n")

	b.WriteString("## Layout\n\n```\n")
	fmt.Fprintf(&b, "%-28s Go module: models, services, handlers, routes, migrations\n", l.GoDir+"/")
	if l.Frontend != "" {
		fmt.Fprintf(&b, "%-28s frontend\n", l.Frontend+"/")
		fmt.Fprintf(&b, "%-28s admin resource definitions\n", l.AdminResources+"/")
		fmt.Fprintf(&b, "%-28s generated types and Zod schemas, never hand-edited\n", l.Shared+"/")
	}
	b.WriteString("```\n\n")

	b.WriteString("## Verify\n\n```bash\n")
	fmt.Fprintf(&b, "%s\n%s\n", l.Build, l.Test)
	if l.Frontend != "" {
		b.WriteString("pnpm build                 # also builds the admin the Go binary serves\n")
	}
	b.WriteString("grit doctor                # the project's own audit\n```\n\n")

	b.WriteString("## Rules\n\n")
	b.WriteString("1. Handlers stay thin. Business logic lives in `internal/services`.\n")
	b.WriteString("2. Every error is handled and wrapped: `fmt.Errorf(\"context: %w\", err)`.\n")
	b.WriteString("3. Types and Zod schemas are generated from the Go model. Change the model\n   and run `grit sync`, never edit them by hand.\n")
	b.WriteString("4. Every list endpoint returns `{ data, meta: { total, page, page_size, pages } }`.\n")
	b.WriteString("5. Routes are guarded by a named permission, not by a role string spread\n   through handlers.\n")
	b.WriteString("6. No `any` in TypeScript. Functional components only.\n\n")

	b.WriteString("## Finding things\n\n")
	b.WriteString("`grit docs search <words>` searches the whole framework reference offline\n")
	b.WriteString("and returns scored results. It is one call and it is cheaper than reading\n")
	b.WriteString("files to guess. `grit docs show <url>` prints a page.\n\n")

	b.WriteString("```bash\ngrit docs search owned-by          # what a flag does\ngrit docs search admin widgets     # how a subsystem works\n```\n\n")

	b.WriteString("## Skills\n\n")
	b.WriteString("`.agents/skills/` holds the framework skills for this project:\n\n")
	for _, name := range agentSkillOrder {
		fmt.Fprintf(&b, "- `%s`\n", name)
	}
	b.WriteString("\n## Working on Grit itself\n\n")
	b.WriteString("For deeper work there is a separate expert plugin with skills for the\n")
	b.WriteString("admin, data, performance, security, deployment, mobile, desktop and\n")
	b.WriteString("review, plus a router that picks between them:\n\n")
	b.WriteString("```bash\ngrit skills install        # adds the Grit expert skills to this machine\n```\n")
	return b.String()
}

var agentSkillOrder = []string{
	"generating-resources",
	"database-and-models",
	"auth-and-permissions",
	"api-and-validation",
	"admin-panel",
	"testing-grit-apps",
	"frontend",
	"background-work",
}

func agentSkills(opts Options, l layout) map[string]string {
	skills := map[string]string{
		"generating-resources": skillGeneratingResources(l),
		"database-and-models":  skillDatabaseAndModels(l),
		"auth-and-permissions": skillAuthAndPermissions(l),
		"api-and-validation":   skillAPIAndValidation(l),
		"testing-grit-apps":    skillTesting(l),
		"background-work":      skillBackgroundWork(l),
	}
	// An API-only project has no admin and no frontend, and a skill about
	// screens that do not exist is a skill that sends an agent to write them.
	if l.Frontend != "" {
		skills["admin-panel"] = skillAdminPanel(l)
		skills["frontend"] = skillFrontend(l)
	}
	return skills
}

func skillHeader(name, description string) string {
	return fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n", name, description)
}

func skillGeneratingResources(l layout) string {
	return skillHeader("generating-resources",
		"Generates a full CRUD resource in a Grit project: Go model, service, handler, policies, routes, tests, Zod schema, TypeScript types and admin screens. Use whenever a new entity is needed, before writing any CRUD by hand.") +
		"# Generating a resource\n\n" +
		"One command writes every layer. Run it from the **project root**.\n\n" +
		"```bash\ngrit generate resource Contact --fields \"name:string,email:string,phone:tel,notes:text,starred:bool\"\n```\n\n" +
		"Then:\n\n```bash\ngrit migrate\n" + l.Build + "\n```\n\n" +
		"## Field types\n\n" +
		"```\nstring text richtext int uint float bool toggle select radio check\ndatetime date time money slug email url domain tel country color\npercent rating json string_array file files vector\nbelongs_to one_to_one many_to_many\n```\n\n" +
		"Some names carry meaning: a field called `price`, `amount`, `total`, `cost`,\n`fee` or `subtotal` becomes money; `avatar`, `image`, `logo`, `photo`, `cover`,\n`banner` or `thumbnail` becomes a file; `notes`, `bio`, `body`, `content`,\n`description` or `summary` becomes text.\n\n" +
		"## Flags worth knowing\n\n" +
		"| Flag | What it does |\n|---|---|\n" +
		"| `--owned-by user` | Each row belongs to a user; that decides who may read or write it |\n" +
		"| `--roles ADMIN,EDITOR` | Restrict the routes to those roles |\n" +
		"| `--unique email` | A row is unique by these columns; a duplicate write is 409 |\n" +
		"| `--faker --count 1000` | Also write a seeder that fills rows |\n" +
		"| `--seed` | A seeder with one example row |\n" +
		"| `--public` | Read-only list and detail under `/api/v1/public/`, behind an API key |\n" +
		"| `--tree` | Hierarchical: parent, path, depth, move endpoint |\n" +
		"| `--items` | An inline has-many rendered as a line-items table |\n" +
		"| `--append-only` | Create and read only; no update or delete |\n" +
		"| `--audit-reads` | Record every read in the tamper-evident log |\n" +
		"| `--retain 90d` | Delete rows this long after creation, with their files |\n" +
		"| `--confidential` | Administrators cannot read it; needs `--owned-by` |\n\n" +
		"`grit generate resource <Name> --help` lists them all.\n\n" +
		"## Related commands\n\n" +
		"```bash\ngrit generate field Contact source:select:web,referral,event   # add one column\ngrit remove resource Contact                                   # undo it cleanly\ngrit sync                                                      # Go types -> TS + Zod\n```\n\n" +
		"## Rules\n\n" +
		"- Run it from the project root, not from `" + l.GoDir + "`.\n" +
		"- Do not hand-edit the generated Zod schemas or TypeScript types. They come\n  from the Go model; change the model and run `grit sync`.\n" +
		"- Do not hand-write a second CRUD handler for a resource that has one.\n" +
		"- Removing a resource is `grit remove resource`, not deleting files: the\n  generator injected registrations into a dozen other files.\n"
}

func skillDatabaseAndModels(l layout) string {
	return skillHeader("database-and-models",
		"GORM models, migrations, seeders and queries in a Grit project. Use when adding or changing a model, writing a migration, or writing a query.") +
		"# Database and models\n\n" +
		"Models are GORM structs in `" + l.GoDir + "/internal/models`. A generated model\nalready has its hooks, soft delete and tags; prefer `grit generate resource`\nover writing one.\n\n" +
		"## Migrations\n\n```bash\ngrit migrate              # apply pending\ngrit migrate --fresh      # drop and rebuild (development only)\ngrit migrate down         # undo the last run\ngrit migrate --status     # what has run\n```\n\n" +
		"Migrations are SQL in `" + l.GoDir + "/migrations`, forward and back. They are\nreviewable and diffable; that is deliberate.\n\n" +
		"## Queries\n\n" +
		"- Query in `internal/services`, never in a handler.\n" +
		"- Eager load deliberately with `Preload`. An N+1 in a list endpoint is the\n  most common performance defect in this codebase.\n" +
		"- Use `paginate.List[T]` for list endpoints, not hand-rolled offsets.\n" +
		"- Never interpolate input into SQL. Bind it, and allow-list any sort column\n  a caller can choose.\n\n" +
		"## Traps\n\n" +
		"- A `BeforeUpdate` hook that calls `SetColumn` is lost to `Save(&struct)`.\n  Only `Updates(map)` honours it.\n" +
		"- `FindInBatches` hands the callback a tx with no query on it. Read the\n  destination slice, keep its error, and do not add an ORDER BY.\n" +
		"- A slice column needs an explicit `gorm:\"type:...\"` tag. Without one it\n  writes and comes back empty.\n" +
		"- Each `:memory:` SQLite connection is its own empty database, so a test\n  that needs concurrency needs exactly one connection.\n"
}

func skillAuthAndPermissions(l layout) string {
	return skillHeader("auth-and-permissions",
		"Authentication, roles, permissions and per-record policies in a Grit project. Use when guarding a route, adding a role, or deciding who may see a row.") +
		"# Auth and permissions\n\n" +
		"Everything below already exists in a new project: login, registration,\nemail verification, password reset, TOTP, passkeys, magic links, OAuth,\nsessions with revoke, and lockout. Do not build any of it.\n\n" +
		"## Guarding a route\n\n" +
		"Routes live in `" + l.GoDir + "/internal/routes/<resource>_routes.go`, one file\nper resource, and that file is the whole surface for it.\n\n" +
		"```go\nm.Staff.GET(\"/contacts\", middleware.RequireRole(\"ADMIN\", \"perm:contacts.view\"), h.List)\n```\n\n" +
		"- `m.Public` is outside auth, behind an API key.\n" +
		"- `m.Protected` takes a JWT or an API key.\n" +
		"- `m.Staff` also requires the named permission. ADMIN holds every one.\n\n" +
		"Name the permission `<resource>.<action>`. Do not scatter role strings\nthrough handlers.\n\n" +
		"## Per-record rules\n\n" +
		"Policies in `internal/policies` decide a single row. Generate a resource\nwith `--owned-by user` and the scoping is written for you: a list is filtered,\na single record is a 404 rather than a 403.\n\n" +
		"## Rules\n\n" +
		"- Never compare a role string in a handler. Guard the route.\n" +
		"- A new way to write a table needs the same scope as the existing one.\n  A bulk endpoint that skips the policy is the usual mistake.\n" +
		"- Never log a token, a password or a session id.\n"
}

func skillAPIAndValidation(l layout) string {
	return skillHeader("api-and-validation",
		"Handlers, the response envelope, validation and error codes in a Grit API. Use when adding an endpoint or changing a response.") +
		"# API and validation\n\n" +
		"## The envelope, always\n\n" +
		"```json\n{ \"data\": { } }\n{ \"data\": [ ], \"meta\": { \"total\": 100, \"page\": 1, \"page_size\": 20, \"pages\": 5 } }\n{ \"error\": { \"code\": \"VALIDATION_ERROR\", \"message\": \"...\", \"details\": { } } }\n```\n\n" +
		"Use `respond.OK`, `respond.Created`, `respond.Fail` and `paginate.List[T]`.\nDo not write `c.JSON` with a shape of your own.\n\n" +
		"## Status codes\n\n" +
		"200 OK, 201 Created, 400 bad request, 401 unauthenticated, 403 forbidden,\n404 not found, 409 conflict, 422 validation, 500 server error.\n\n" +
		"## Validation\n\n" +
		"- Bind into a request struct with `binding:\"...\"` tags, never into a model.\n- The Zod schema in `" + l.Shared + "` is generated from the Go model, so the\n  frontend and the API agree by construction. Do not edit it.\n\n" +
		"## Handlers\n\n" +
		"Thin. Parse, call a service, respond. Business logic and every query live in\n`internal/services`. A handler longer than about forty lines is doing something\nthat belongs in a service.\n"
}

func skillAdminPanel(l layout) string {
	return skillHeader("admin-panel",
		"The generated admin panel: resource definitions, columns, filters, forms, widgets and bulk actions. Use when changing how a resource appears in the admin.") +
		"# Admin panel\n\n" +
		"A generated resource already appears in the admin with a table, filters,\nsearch, a create and edit drawer, CSV import and export, bulk actions and\nstat cards. You change how it looks by editing its definition, not by\nwriting a page.\n\n" +
		"```\n" + l.AdminResources + "/<resource>/<resource>.ts          the definition\n" +
		l.AdminResources + "/<resource>/<resource>.custom.tsx  your overrides\n```\n\n" +
		"Edit the `.custom.tsx` file for anything bespoke. The other one is\nregenerated.\n\n" +
		"## The definition\n\n" +
		"`defineResource()` describes columns, filters, form fields and actions.\nChanging a column's label, order, width or visibility is a line there.\n\n" +
		"## Rules\n\n" +
		"- Do not write a new admin page for a resource that has a definition.\n" +
		"- Use the existing primitives in `components/ui`. A hand-rolled select or\n  date picker will not match, and the form primitives are already wired to\n  the validation.\n" +
		"- An icon in the admin's icon map is not automatically a named export from\n  `@/lib/icons`. Check before importing one.\n"
}

func skillTesting(l layout) string {
	return skillHeader("testing-grit-apps",
		"Writing and running tests in a Grit project: the Go testkit, HTTP tests, factories and the frontend tests. Use when adding a test or when a change needs verifying.") +
		"# Testing\n\n```bash\n" + l.Test + "\n" + l.Test + " -run TestName -v\n```\n\n" +
		"## Go\n\n" +
		"`internal/testkit` boots an isolated app:\n\n" +
		"```go\ndb := testkit.DB(t)                                  // migrated, isolated\nuser := testkit.User(t, db, \"a@example.com\", \"ADMIN\")\ntoken := testkit.SignIn(t, db, auth, user)\nclient := testkit.New(t, engine).As(token)\n```\n\n" +
		"A generated resource comes with a handler test. Extend it rather than\nstarting a new file.\n\n" +
		"## Traps\n\n" +
		"- `testkit.DB` runs AutoMigrate; `grit migrate` does more. A green test is\n  not evidence that a constraint exists in production.\n" +
		"- A model with a foreign key needs the referenced row to exist. Create the\n  user before the thing that belongs to it.\n" +
		"- `go test` runs `go vet`, so a printf-style helper given a `fmt.Sprintf`\n  fails the tests while `go build` passes.\n"
}

func skillFrontend(l layout) string {
	body := skillHeader("frontend",
		"The React frontend of a Grit project: where pages live, data fetching, forms and the generated hooks. Use when building or changing a customer-facing screen.") +
		"# Frontend\n\n" +
		"```\n" + l.Frontend + "/     the application\n" + l.Shared + "/     generated types and Zod schemas\n```\n\n"

	switch l.Arch {
	case "single":
		body += "One app at the repository root, served by the Go binary. The admin is\nmounted inside it at `/admin`. `pnpm build` writes the bundle the binary\nembeds, so the API serves a stale UI until you run it.\n\n"
	case "double":
		body += "One frontend with the admin as a route group inside it.\n\n"
	default:
		body += "Two frontends: `apps/web` for customers and `apps/admin` for operators,\nsharing types through `packages/shared`.\n\n"
	}

	return body +
		"## Data\n\n" +
		"- Every fetch goes through a React Query hook. No `fetch` in a component.\n" +
		"- A generated resource already has its hooks. Use them.\n" +
		"- Errors: `toast.error(apiErrorMessage(err))`, and `apiErrorFields(err)` for\n  per-field messages.\n\n" +
		"## Rules\n\n" +
		"- Functional components only. No `any`.\n" +
		"- Tailwind utilities, no custom CSS files.\n" +
		"- Use the design tokens, not raw colours. An unknown utility renders nothing.\n"
}

func skillBackgroundWork(l layout) string {
	return skillHeader("background-work",
		"Queues, scheduled jobs, events and long-running work in a Grit project. Use when something should happen outside the request.") +
		"# Background work\n\n" +
		"Jobs run on asynq, backed by Redis. Without `REDIS_URL` the queue, the cache\nand cron are disabled and the app still runs.\n\n" +
		"## Rules\n\n" +
		"- A job must be idempotent. It will run twice.\n" +
		"- Enqueue the id, not the record. The row will have changed by the time the\n  worker reads it.\n" +
		"- Anything slower than about 200ms that the caller does not need the result\n  of belongs in a job: email, image work, exports, third-party calls.\n" +
		"- A multi-step process that must finish or be undone is a saga, in\n  `internal/sagas`, not a chain of jobs.\n\n" +
		"## Seeing what happened\n\n" +
		"The admin has Jobs, Cron and Sagas pages: queue depth, failures and the\ndead-letter queue. Check there before adding a log line.\n"
}
