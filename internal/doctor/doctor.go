// Package doctor audits a Grit project for the mistakes that do not announce
// themselves.
//
// Every check here exists because the mistake it finds was made once, in a real
// project, and cost something to find. An encrypted column with no key is a
// plain column, and nothing says so. A resource whose list is not scoped to its
// owner hands every row to every signed-in user, and the only symptom is that
// it works. A tenant-owned model that forgot tenant.Owned is a table shared
// across organizations. None of that fails a build, a test, or a request log,
// which is why it needs a command.
//
// The rule for a check: it must key on something the generator actually writes,
// and it must stay quiet on a project that is right. A linter that cries wolf is
// a linter people turn off.
package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	gritproject "github.com/MUKE-coder/grit/v3/internal/project"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// Finding is one thing wrong, or worth knowing, about a project.
type Finding struct {
	Level    string // "error" | "warning"
	Check    string // the check's name, so a finding can be talked about
	Resource string // what it is about: a resource, a file, a variable
	Message  string
	Fix      string
}

// Report is what `grit doctor` found.
type Report struct {
	Findings  []Finding
	Resources []string // the generated resources it inspected
	Checks    int
}

// Errors counts the findings that are a problem now.
func (r Report) Errors() int { return r.count("error") }

// Warnings counts the findings worth reading but not fatal.
func (r Report) Warnings() int { return r.count("warning") }

func (r Report) count(level string) int {
	n := 0
	for _, f := range r.Findings {
		if f.Level == level {
			n++
		}
	}
	return n
}

// checks is every check, in the order they are reported.
var checks = []struct {
	name string
	run  func(*project) []Finding
}{
	{"connection-pool-too-large", checkConnectionPool},
	{"encryption-key-unset", checkEncryptionKey},
	{"encrypted-column-in-whitelist", checkEncryptedWhitelists},
	{"owned-resource-unscoped", checkOwnedScoping},
	{"owner-settable-from-body", checkOwnerFromBody},
	{"resource-could-be-owned", checkUnownedUserResource},
	// The opposite case, and the one that does not build at all: a model
	// embeds tenant.Owned in a project that has no internal/tenant.
	{"tenant-package-missing", checkTenantPackageMissing},
	{"tenant-shared-resource", checkTenantOwned},
	{"tenant-middleware-missing", checkTenantMiddleware},
	{"database-not-durable", checkDatabaseProvider},
	{"tenant-sso-no-organization", checkTenantSSOProvisioning},
	{"pii-column-not-encrypted", checkPII},
	// A user's rows with nothing that ever removes them, short of erasing the
	// user. Said as what the model shows, not as a verdict on the data
	// (grit#260).
	{"owned-resource-no-retention", checkOwnedRetention},
	// An owned row with a file column that is erased without its files. The
	// file somebody else uploaded onto it survives the erasure, and nothing
	// can find it afterwards either (grit#311).
	{"owned-files-outlive-erasure", checkOwnedFileErasure},
	// A column named like a secret that the API returns, and that an
	// expression can filter on. The rules engine's own denylist is a guess
	// about names; this is the prompt to stop relying on it.
	{"secret-column-not-declared", checkSensitiveColumns},
	// A bool that can never be saved as false, which stores "unticked" as
	// "ticked" with no error anywhere (grit#179).
	{"bool-default-true", checkBoolDefaultTrue},
	// One unique index declared twice on one column, which AutoMigrate
	// creates twice and never drops. Nothing fails; every insert writes a
	// redundant B-tree, and pg_indexes was the only place it was visible
	// (grit#319).
	{"duplicate-unique-index", checkDuplicateUniqueIndex},
	// A sequence counter whose first use cannot survive concurrent callers.
	// internal/sequence/sequence.go is written once and never refreshed, so a
	// project that has not upgraded has no other way to find out, and the
	// symptom is a duplicate key on the busiest day of the month (grit#324).
	{"sequence-first-use-race", checkSequenceRace},
	// A CSV importer inserting in batches under ON CONFLICT DO NOTHING while
	// the model numbers a column, so every row the database declines still
	// spends a number. Here as well as in the upgrade because a hand-written
	// importer gets no repair, and because the repair's gate missed every
	// project reaching its counters through a wrapper (grit#326, grit#327).
	{"sequence-import-gap", checkSequenceImportGap},
	// A subscription checkout that lets the browser choose its own trial
	// length, or any recurring price in the Stripe account it can name. Fixed
	// in stripe plugin v1.4.0; here because the plugin update refuses a
	// handler it cannot vouch for, and that project keeps the old one.
	{"checkout-trusts-body", checkCheckoutTrustsBody},
	// The deployment's own configuration, which no test can see: the five
	// PHASES.md 7.1 asked for. Each one builds, starts, serves traffic and is
	// wrong. See deployment_config_check.go.
	{"cors-origin-wildcard", checkCORSWildcard},
	{"redis-off-in-deployment", checkRedisForDeployment},
	{"storage-not-configured", checkStorageConfigured},
	{"mail-not-configured", checkMailConfigured},
	{"plugin-file-missing", checkPluginFilesPresent},
	// A checked-in SQL pair that cannot be loaded, or cannot be rolled back.
	// Both are readable from the files, so they are found before a deploy
	// rather than after AutoMigrate has already run (grit#162).
	{"sql-migration-unpaired", checkSQLMigrations},
	{"append-only-mutable-routes", checkAppendOnlyRoutes},
	{"studio-unprotected", checkStudio},
	{"default-credentials", checkCredentials},
	{"framework-library-behind", checkFrameworkDeps},
	// The Go on PATH, not the one the image pins: a safe Dockerfile says
	// nothing about the toolchain every local test run uses (grit#178).
	{"go-toolchain-vulnerable", checkGoToolchain},
	{"rate-limits-per-process", checkSentinelCounters},
	{"public-allowlist-sensitive", checkPublicAllowlist},
	{"outbox-topic-undelivered", checkOutboxRelays},
	{"access-table-stale", checkAccessTableStale},
	// The three conventions a machine can check. Each one builds cleanly,
	// logs nothing, and leaves something quietly broken.
	{"pnpm-node-linker-missing", checkNodeLinker},
	{"app-url-port-mismatch", checkAppURLPort},
	{"api-address-mismatch", checkAPIAddressAgrees},
	{"next-not-pinned", checkNextPinned},
	// A model id the gateway cannot resolve. Grit shipped one as its own
	// default for months (grit#186), so the projects that have it are the
	// ones that trusted the .env.example.
	{"ai-model-id-unresolvable", checkAIModelID},
	// Two things a Docker build gets wrong that say nothing until a first
	// production deploy: a NEXT_PUBLIC_* the app reads and the Dockerfile
	// cannot accept, and a workspace package whose node_modules never reaches
	// the builder stage (grit#216). Both are file reads.
	{"next-public-not-a-build-arg", checkNextPublicBuildArgs},
	{"docker-misses-workspace-packages", checkDockerCopiesWorkspacePackages},
	// A route you wrote with no permission in front of it. Forgetting makes a
	// route more permissive, so it is the mistake nothing complains about
	// (grit#179).
	{"route-declares-no-permission", checkRoutePermissions},
	// The one check that reads what a run produced rather than what the
	// repository holds, and still offline: the application writes a file and
	// this reads it. Silent unless there is one.
	{"query-repeated-in-one-request", checkQueryLog},
	// A generated file older than the model it came from. The manifest has
	// always known whether you edited a file; this is the other question,
	// which nothing could answer: whether it is still what the model says.
	{"generated-file-behind-its-source", checkDerivedFiles},
}

// Run audits the project at root.
func Run(root string) (*Report, error) {
	return RunWith(root, Options{})
}

// Options are the few things a caller can point the audit at. Everything else
// it finds for itself, which is what makes `grit doctor` one word.
type Options struct {
	// QueryLog overrides where the recorded query log is read from. Empty
	// uses .grit/queries.jsonl when it exists, and reports nothing when it
	// does not.
	QueryLog string
}

// RunWith is Run with the caller's options.
func RunWith(root string, opts Options) (*Report, error) {
	p, err := loadProject(root)
	if err != nil {
		return nil, err
	}
	p.queryLog = opts.QueryLog
	report := &Report{Resources: p.resources, Checks: len(checks)}
	for _, c := range checks {
		for _, f := range c.run(p) {
			f.Check = c.name
			report.Findings = append(report.Findings, f)
		}
	}
	return report, nil
}

// --------------------------------------------------------------- the project

// field is one column of a model, as the model declares it.
type field struct {
	Go   string // the Go field name
	Type string // the Go type, as written
	JSON string // the json tag, which is the column name
	// Sensitive is the column declaring that it is written and never read
	// back. Read from the line rather than from fieldRe, which stops at the
	// json tag and never sees the rest.
	Sensitive bool
}

type model struct {
	Name        string
	Fields      []field
	byGo        map[string]field
	OwnerColumn string // from GetOwnerID, empty when the resource is shared
	TenantOwned bool
	AppendOnly  bool
	// Retained is a retention.Register for the model, which --retain writes
	// into the model file (grit#260).
	Retained bool
	// Erased is an erasure registration, and ErasesFiles is one that carries
	// a cleanup. --owned-by writes the first, and the second for a resource
	// with file columns (grit#311).
	Erased      bool
	ErasesFiles bool
	// Source is the struct's own lines, tags included.
	//
	// Fields loses the gorm tag, and some faults live only there: a bool with
	// default:true can never be stored as false, and nothing in the parsed
	// field list says so (grit#179).
	Source string
}

func (m *model) encrypted() []string {
	var out []string
	for _, f := range m.Fields {
		if strings.Contains(f.Type, "crypto.EncryptedString") {
			out = append(out, f.JSON)
		}
	}
	return out
}

// hasFileColumn reports whether any column of the model points at a stored
// object, which is what makes erasing one of its rows more than a DELETE.
//
// Read from Source rather than from Fields, because both shapes a file column
// takes are the same word: *files.FileRef for one and files.FileRefs for many.
func (m *model) hasFileColumn() bool {
	return strings.Contains(m.Source, "files.FileRef")
}

// hasUserRelation reports whether the model points at a user, which is what
// makes "should this be owned?" worth asking.
func (m *model) hasUserRelation() bool {
	for _, f := range m.Fields {
		if f.Type == "User" || f.Type == "*User" || f.JSON == "user_id" {
			return true
		}
	}
	return false
}

type project struct {
	root, apiRoot string
	env           map[string]string
	goMod         string
	routes        string            // every routes file, concatenated
	routeFiles    map[string]string // resource snake name → its own routes file
	models        map[string]*model
	handlers      map[string]string // resource → handlers/<snake>.go
	services      map[string]string // resource → services/<snake>.go
	publics       map[string]string // resource → handlers/<snake>_public.go
	snake         map[string]string // resource → its file name
	resources     []string          // resources with a handler and a service
	hasTenant     bool
	allGo         string // every Go file under internal/, concatenated
	// queryLog is the recorded query log to read, when the caller named one.
	// Empty means the conventional place, .grit/queries.jsonl, if it is there.
	queryLog string
}

var (
	structRe   = regexp.MustCompile(`(?m)^type (\w+) struct \{`)
	fieldRe    = regexp.MustCompile("^\\s*(\\w+)\\s+([\\w\\.\\*\\[\\]]+)\\s+`[^`]*json:\"([a-zA-Z0-9_]+)")
	ownerRe    = regexp.MustCompile(`func \(\w+ \*(\w+)\) GetOwnerID\(\) string \{\s*\n?\s*return \w+\.(\w+)`)
	registerRe = regexp.MustCompile(`appendonly\.Register\(&(\w+)\{\}\)`)
	retainRe   = regexp.MustCompile(`retention\.Register\(&(\w+)\{\}`)
	// The erasure registration, and whether it carries a cleanup. The two
	// are told apart because a row with a file column needs the cleanup:
	// without one the row goes and the file stays (grit#311). Register(&
	// cannot match RegisterWithCleanup(&.
	erasureRe      = regexp.MustCompile(`erasure\.Register\(&(\w+)\{\}`)
	erasureFilesRe = regexp.MustCompile(`erasure\.RegisterWithCleanup\(&(\w+)\{\}`)
	// A record's lines are removed with it, so they are covered by its window.
	linesRe = regexp.MustCompile(`retention\.WithLines\(&(\w+)\{\}`)
	// outbox.Enqueue(tx, "topic", ...) and the relays that drain it.
	enqueueRe = regexp.MustCompile(`outbox\.Enqueue\([^,]+,\s*"([^"]+)"`)
	relayRe   = regexp.MustCompile(`(?s)outbox\.Relay\{.{0,400}?\}`)
	prefixRe  = regexp.MustCompile(`TopicPrefix:\s*(?:"([^"]*)"|(\w+))`)
)

// loadProject reads everything the checks look at, once.
func loadProject(root string) (*project, error) {
	p := &project{
		root:       root,
		apiRoot:    apiRootOf(root),
		models:     map[string]*model{},
		handlers:   map[string]string{},
		services:   map[string]string{},
		publics:    map[string]string{},
		snake:      map[string]string{},
		routeFiles: map[string]string{},
	}
	internal := filepath.Join(p.apiRoot, "internal")
	if !dirExists(internal) {
		return nil, fmt.Errorf("no Go API at %s: run grit doctor inside a Grit project", p.apiRoot)
	}
	p.env = readEnv(filepath.Join(root, ".env"))
	p.goMod = readFile(filepath.Join(p.apiRoot, "go.mod"))
	p.hasTenant = dirExists(filepath.Join(internal, "tenant"))

	modelFiles := goFiles(filepath.Join(internal, "models"))
	for name, src := range modelFiles {
		for _, m := range parseModels(src) {
			p.models[m.Name] = m
			p.snake[m.Name] = strings.TrimSuffix(name, ".go")
		}
	}
	// Lines are named in their record's file, not their own, so this waits
	// until every model has been read.
	for _, src := range modelFiles {
		for _, l := range linesRe.FindAllStringSubmatch(src, -1) {
			if m := p.models[l[1]]; m != nil {
				m.Retained = true
			}
		}
	}
	// Every handler and service, keyed by its file name.
	//
	// These are read only as p.handlers[snake] and p.services[snake], where
	// snake is the resource's own model file, so an exact name is all the
	// discrimination needed: product_import.go is keyed "product_import" and
	// nothing ever looks that up.
	//
	// Until v3.505.0 this skipped every file whose name contained an
	// underscore, on the reasoning that those are the generator's extra
	// handlers (_import, _tree, _variant). It is also every resource whose
	// name is more than one word: CartItem lives in cart_item.go, so it was
	// dropped, and with it every per-resource check. A project reported
	// "9 resource(s)" while having 19, and which nine depended on how the
	// resources happened to be named (grit#206).
	for name, src := range goFiles(filepath.Join(internal, "handlers")) {
		if strings.HasSuffix(name, "_public.go") {
			p.publics[strings.TrimSuffix(name, "_public.go")] = src
			continue
		}
		p.handlers[strings.TrimSuffix(name, ".go")] = src
	}
	for name, src := range goFiles(filepath.Join(internal, "services")) {
		p.services[strings.TrimSuffix(name, ".go")] = src
	}
	// Every Go file in the API, for the checks that are not about one resource.
	// An application's own outbox relay can be anywhere: a service, a command, a
	// package of its own.
	// The whole API, not only internal/: a relay is often a command of its own.
	p.allGo = allGoFiles(p.apiRoot)

	for name, src := range goFiles(filepath.Join(internal, "routes")) {
		p.routes += src
		if strings.HasSuffix(name, "_routes.go") {
			p.routeFiles[strings.TrimSuffix(name, "_routes.go")] = src
		}
	}

	// A generated resource is one the generator wrote, which is not the same as
	// "has a model and a handler": the framework ships handlers and services for
	// its own tables, and a session or a passkey referencing a user is not a
	// user-owned resource. Asked the loose way, every project reported four
	// framework tables as possibly-owned, including a project with no resources
	// of its own at all.
	//
	// Every generated resource declares a bulk request, and no built-in does. The
	// generator has written one since v3.142.0, before it wrote list configs, so
	// the bulk request alone finds every generated resource. A list config is no
	// longer a mark of the generator: since v3.282.0 the built-in users and
	// ticket lists use paginate too, and counting them made every fresh project
	// report User and Ticket as resources it had to fix.
	for name := range p.models {
		snake := p.snake[name]
		code := p.handlers[snake] + p.services[snake]
		if !strings.Contains(code, "Bulk"+name+"Request") {
			continue
		}
		p.resources = append(p.resources, name)
	}
	sort.Strings(p.resources)
	return p, nil
}

// parseModels reads the structs in one model file, with their fields and the
// markers the flags leave behind.
func parseModels(src string) []*model {
	var out []*model
	lines := strings.Split(src, "\n")
	for _, loc := range structRe.FindAllStringSubmatchIndex(src, -1) {
		name := src[loc[2]:loc[3]]
		m := &model{Name: name, byGo: map[string]field{}}
		start := strings.Count(src[:loc[0]], "\n") + 1
		for i := start; i < len(lines); i++ {
			line := lines[i]
			if strings.HasPrefix(line, "}") {
				break
			}
			if strings.Contains(line, "tenant.Owned") {
				m.TenantOwned = true
			}
			m.Source += line + "\n"
			if f := fieldRe.FindStringSubmatch(line); f != nil {
				col := field{
					Go:        f[1],
					Type:      f[2],
					JSON:      f[3],
					Sensitive: strings.Contains(line, `sensitive:"true"`),
				}
				m.Fields = append(m.Fields, col)
				m.byGo[col.Go] = col
			}
		}
		out = append(out, m)
	}
	// GetOwnerID and the append-only registration sit outside the struct.
	for _, o := range ownerRe.FindAllStringSubmatch(src, -1) {
		for _, m := range out {
			if m.Name == o[1] {
				m.OwnerColumn = m.byGo[o[2]].JSON
			}
		}
	}
	for _, r := range registerRe.FindAllStringSubmatch(src, -1) {
		for _, m := range out {
			if m.Name == r[1] {
				m.AppendOnly = true
			}
		}
	}
	for _, r := range retainRe.FindAllStringSubmatch(src, -1) {
		for _, m := range out {
			if m.Name == r[1] {
				m.Retained = true
			}
		}
	}
	for _, r := range erasureRe.FindAllStringSubmatch(src, -1) {
		for _, m := range out {
			if m.Name == r[1] {
				m.Erased = true
			}
		}
	}
	for _, r := range erasureFilesRe.FindAllStringSubmatch(src, -1) {
		for _, m := range out {
			if m.Name == r[1] {
				m.Erased, m.ErasesFiles = true, true
			}
		}
	}
	return out
}

// code returns the resource's service when it has one, and its handler as well,
// so a check can look wherever the queries happen to live: before v3.224.0 they
// were in the handler.
func (p *project) code(resource string) string {
	snake := p.snake[resource]
	return p.services[snake] + "\n" + p.handlers[snake]
}

// --------------------------------------------------------------- the checks

// An encrypted field with no key is a plain column.
//
// crypto.EncryptedString stores the value as it is when FIELD_ENCRYPTION_KEY is
// unset, so nothing fails and the column is readable in the database. Found
// while verifying v3.224.0: a "secret" column came back in clear text from
// Postgres, and the API had answered 201.
func checkEncryptionKey(p *project) []Finding {
	var with []string
	for _, name := range p.resources {
		if len(p.models[name].encrypted()) > 0 {
			with = append(with, name)
		}
	}
	if len(with) == 0 || strings.TrimSpace(p.env["FIELD_ENCRYPTION_KEY"]) != "" {
		return nil
	}
	return []Finding{{
		Level:    "error",
		Resource: strings.Join(with, ", "),
		Message:  "has encrypted fields, and FIELD_ENCRYPTION_KEY is not set in .env, so they are stored in the clear",
		Fix:      "set FIELD_ENCRYPTION_KEY to 32 random bytes (openssl rand -base64 32), or set it in the deployment's environment",
	}}
}

// Ciphertext differs on every write, so searching, sorting or filtering an
// encrypted column returns nothing or noise. The generator leaves it out of
// the whitelists; a hand-edited one can put it back.
func checkEncryptedWhitelists(p *project) []Finding {
	var out []Finding
	for _, name := range p.resources {
		src := p.code(name)
		for _, col := range p.models[name].encrypted() {
			for _, line := range strings.Split(src, "\n") {
				if !strings.Contains(line, "Searchable:") && !strings.Contains(line, "Sortable:") && !strings.Contains(line, "Filterable:") {
					continue
				}
				if strings.Contains(line, `"`+col+`"`) {
					out = append(out, Finding{
						Level:    "warning",
						Resource: name + "." + col,
						Message:  "is encrypted and is in a search, sort or filter whitelist, where it matches nothing",
						Fix:      "remove " + col + " from that list: ciphertext differs on every write",
					})
					break
				}
			}
		}
	}
	return out
}

// An owned resource has to be scoped on every path that reads or writes by id,
// not only the obvious ones.
//
// The list is the path people forget, and an export is the list without pages.
// PDF and Patch shipped unguarded once, and a second ordinary account printed
// another user's record and rewrote it.
func checkOwnedScoping(p *project) []Finding {
	var out []Finding
	for _, name := range p.resources {
		m := p.models[name]
		if m.OwnerColumn == "" {
			continue
		}
		service, handler := p.services[p.snake[name]], p.handlers[p.snake[name]]
		// Since v3.224.0 the service scopes; before it, the handler did.
		//
		// ScopeConfidential and OwnsConfidential count. They are what
		// --confidential generates in place of ScopeOwned and Owns, and they
		// are stricter, not absent: an ADMIN is not exempt from them. Looking
		// only for the plain names reported seven correctly scoped resources
		// as wide open and, because this check is an error and grit doctor is
		// documented as a CI gate, made the quickest route to a green
		// pipeline dropping the flag (grit#206).
		newShape := strings.Contains(service, "authz.ScopeOwned(") ||
			strings.Contains(service, "authz.Owns(") ||
			strings.Contains(service, "authz.ScopeConfidential(") ||
			strings.Contains(service, "authz.OwnsConfidential(")
		oldShape := strings.Contains(handler, "authz.ScopeToOwner(") || strings.Contains(handler, "authz.OwnsOr404(")
		if !newShape && !oldShape {
			out = append(out, Finding{
				Level:    "error",
				Resource: name,
				Message:  "is owned (" + m.OwnerColumn + ") and nothing scopes it: every signed-in caller can read and change every row",
				Fix:      "regenerate it with --owned-by, or scope its queries with authz.ScopeOwned and authz.Owns",
			})
			continue
		}
		if !newShape {
			continue // an older project, guarded the way its generation did
		}
		// A --confidential resource scopes with the stricter pair. Asking for
		// the plain names reported every method of every such resource as
		// unscoped, which is the opposite of true (grit#206).
		scope, owns := "authz.ScopeOwned(", "authz.Owns("
		if strings.Contains(service, "authz.ScopeConfidential(") {
			scope, owns = "authz.ScopeConfidential(", "authz.OwnsConfidential("
		}
		for _, want := range []struct{ method, call string }{
			{"List", scope},
			{"Export", scope},
			{"Bulk", scope},
			{"GetByID", owns},
			{"load", owns},
			// The grid, added in v3.505.0. BulkEdit names its rows by id and
			// loaded them with no scope at all, so a caller holding the edit
			// permission could rewrite any other user's row; BulkCreate read
			// the owner out of the row it was given. Both shipped in v3.372.0
			// and were not checked here, which is most of why they lasted.
			{"BulkEdit", scope},
			{"BulkCreate", "authz.UserIDFrom("},
		} {
			body, found := goMethod(service, name+"Service) "+want.method+"(")
			if !found || strings.Contains(body, want.call) {
				continue
			}
			out = append(out, Finding{
				Level:    "error",
				Resource: name + "Service." + want.method,
				Message:  "does not scope an owned resource, so it reaches other users' rows",
				Fix:      "add " + want.call + "...) there, as the other methods have it",
			})
		}
	}
	return out
}

// The owner comes from the session, never from the request body. A client that
// can set it can file rows under somebody else's name.
func checkOwnerFromBody(p *project) []Finding {
	var out []Finding
	for _, name := range p.resources {
		m := p.models[name]
		if m.OwnerColumn == "" {
			continue
		}
		if strings.Contains(p.handlers[p.snake[name]], `json:"`+m.OwnerColumn+`"`) {
			out = append(out, Finding{
				Level:    "error",
				Resource: name,
				Message:  "accepts " + m.OwnerColumn + " from the request body, so a caller can give a row to another account",
				Fix:      "drop it from the create and update requests: the service stamps it from the caller",
			})
		}
	}
	return out
}

// A resource that belongs to a user and is not scoped to one is the default
// every signed-in account can read. Sometimes that is right, which is why this
// is a question rather than an error.
func checkUnownedUserResource(p *project) []Finding {
	var out []Finding
	for _, name := range p.resources {
		m := p.models[name]
		if m.OwnerColumn != "" || !m.hasUserRelation() {
			continue
		}
		// A tenant-owned model is already scoped: the callers who can see a row
		// are the ones in its organization, not everybody signed in. And a user
		// column on such a model is usually a person the row NAMES, an account
		// manager or an assignee, rather than the person it belongs to, so
		// "regenerate with --owned-by user" would be wrong advice (grit#178).
		if m.TenantOwned {
			continue
		}
		out = append(out, Finding{
			Level:    "warning",
			Resource: name,
			Message:  "references a user but is not scoped to one: every signed-in caller sees every row",
			Fix:      "if each row belongs to its user, regenerate with --owned-by user; if the resource is shared, nothing to do",
		})
	}
	return out
}

// A model that embeds tenant.Owned in a project with no internal/tenant does
// not compile, and the error says nothing about the model: the Go toolchain
// reports "package <module>/internal/tenant is not in std", because an import
// path whose first element has no dot in it is looked for in the standard
// library. grit generate refuses the combination now; this is for a project
// that already has it, where the only visible symptom is that grit migrate and
// every build fail.
func checkTenantPackageMissing(p *project) []Finding {
	if p.hasTenant {
		return nil
	}
	var out []Finding
	for _, name := range p.resources {
		if !p.models[name].TenantOwned {
			continue
		}
		out = append(out, Finding{
			Level:    "error",
			Resource: name,
			Message:  "embeds tenant.Owned but this project has no internal/tenant, so it does not build",
			Fix:      "run grit plugin add multitenant, which supplies the package, or take tenant.Owned off the model and regenerate",
		})
	}
	return out
}

// The multitenant plugin scopes by a column. A model without tenant.Owned has
// no column to scope by, so its table is shared across every organization, and
// the plugin cannot tell that from a table that is meant to be.
func checkTenantOwned(p *project) []Finding {
	if !p.hasTenant {
		return nil
	}
	var out []Finding
	for _, name := range p.resources {
		if p.models[name].TenantOwned {
			continue
		}
		out = append(out, Finding{
			Level:    "warning",
			Resource: name,
			Message:  "is not tenant-owned in a project with the multitenant plugin: its rows are shared across organizations",
			Fix:      "add tenant.Owned to the model and run grit migrate, or leave it if the table is deliberately global",
		})
	}
	return out
}

// checkDatabaseProvider reports a database that will not survive production.
//
// DB_PROVIDER=memory keeps everything in RAM. The app works perfectly until it
// restarts, at which point every row is gone: there is no error to see and no
// file to recover, which is why this is an error rather than a warning when
// APP_ENV says production.
//
// SQLite in production is a decision, not a mistake, so it is a warning that
// names what you are taking on rather than a refusal.
func checkDatabaseProvider(p *project) []Finding {
	provider := strings.ToLower(strings.TrimSpace(p.env["DB_PROVIDER"]))
	if provider == "" {
		return nil
	}
	// isDeployed rather than APP_ENV == "production", because an absent APP_ENV
	// is read as production by the generated config.Load, and staging losing
	// every row at a restart is the same defect as production losing them.
	if !isDeployed(p) {
		return nil
	}

	switch provider {
	case "memory", ":memory:":
		return []Finding{{
			Level:    "error",
			Check:    "database-not-durable",
			Resource: "DB_PROVIDER",
			Message: "is memory while APP_ENV is " + envLabel(p) + ": the whole database is in RAM and " +
				"every row is gone at the next restart, with nothing to recover from",
			Fix: "set DB_PROVIDER to postgres, mysql or sqlite, with the matching settings in .env",
		}}
	case "sqlite", "sqlite3", "file":
		return []Finding{{
			Level:    "warning",
			Check:    "database-not-durable",
			Resource: "DB_PROVIDER",
			Message: "is sqlite while APP_ENV is " + envLabel(p) + ": one file on one machine, so no " +
				"second replica can read it, and a container without a mounted volume loses it on redeploy",
			Fix: "keep it only if the file is on a persistent volume and one process writes it; otherwise " +
				"use postgres or mysql",
		}}
	}
	return nil
}

// checkTenantMiddleware looks for the organization resolver on every
// authenticated route group, in the right order.
//
// The multitenant plugin used to mount middleware.Tenant on the protected group
// only. The staff group carries every DELETE and every bulk route, and the admin
// group every admin-only endpoint, so on those the request never resolved an
// organization: the scoping callback failed closed and the answer was a 500. A
// project that installed the plugin before v3.233.0 still looks like that, and
// grit upgrade does not rewrite routes.go, which plugins and people both edit.
//
// Order matters as much as presence. A role held through an organization
// membership has to be resolved before RequireStaff reads the caller's grants, or
// a member who is staff of the organization they are acting in gets a 403.
func checkTenantMiddleware(p *project) []Finding {
	if !p.hasTenant || p.routes == "" {
		return nil
	}

	var out []Finding
	for _, group := range []struct{ name, mount, gate string }{
		{"staff", "staff.Use(middleware.Tenant(db))", "staff.Use(middleware.RequireStaff())"},
		{"admin", "admin.Use(middleware.Tenant(db))", `admin.Use(middleware.RequireRole("ADMIN"))`},
	} {
		at := strings.Index(p.routes, group.mount)
		if at < 0 {
			out = append(out, Finding{
				Level:    "error",
				Check:    "tenant-middleware-missing",
				Resource: group.name + " routes",
				Message: "the " + group.name + " group does not resolve the active organization, so every " +
					"tenant-owned row it touches answers 500: the DELETE and bulk routes live here",
				Fix: "add " + group.mount + " in internal/routes/routes.go, above " + group.gate,
			})
			continue
		}
		if gate := strings.Index(p.routes, group.gate); gate >= 0 && at > gate {
			out = append(out, Finding{
				Level:    "error",
				Check:    "tenant-middleware-missing",
				Resource: group.name + " routes",
				Message: "the organization is resolved after the permission gate, so a role held through an " +
					"organization membership grants nothing on these routes",
				Fix: "move " + group.mount + " above " + group.gate,
			})
		}
	}
	return out
}

// checkTenantSSOProvisioning reports the gap between single sign-on and
// organizations.
//
// A user created by SSO or a social login joins no organization: nothing in the
// provisioning path knows about them, and which organization somebody belongs to
// is a policy decision (their email domain, the connection they came through, a
// group the identity provider released) that the framework cannot make. The
// result, with the rest of v3.233.0 in place, is an honest 400 NO_ORGANIZATION on
// every tenant-owned endpoint rather than a silent empty list, which is the right
// failure and still a surprise if nobody said so.
func checkTenantSSOProvisioning(p *project) []Finding {
	if !p.hasTenant {
		return nil
	}
	if !strings.Contains(p.routes, "samlHandler") && !strings.Contains(p.routes, "/auth/sso") &&
		!strings.Contains(p.routes, "oauthHandler") {
		return nil
	}
	// A project that registers the hook has answered this. OnSSOLogin is where
	// the membership is decided, and warning at somebody who has already
	// written it is the kind of noise that gets a linter switched off
	// (grit#178).
	//
	// The registration, not the hook's own declaration: services.OnSSOLogin is
	// defined in every project that has the plugin, so looking for the name
	// alone would silence this for everybody.
	if strings.Contains(p.allGo, "OnSSOLogin(") && !onlyDeclaresSSOHook(p.allGo) {
		return nil
	}
	return []Finding{{
		Level:    "warning",
		Check:    "tenant-sso-no-organization",
		Resource: "single sign-on",
		Message: "a user provisioned by SSO or a social login joins no organization, so every tenant-owned " +
			"endpoint answers NO_ORGANIZATION until somebody adds them to one",
		Fix: "add the membership where you know the policy: map the email domain or the SSO connection to an " +
			"organization after sign-in, or have an administrator invite them",
	}}
}

// onlyDeclaresSSOHook reports whether every OnSSOLogin in the project is its
// own declaration rather than a call registering a handler.
//
// `func OnSSOLogin(` is the plugin's own definition and is present in every
// project that has it. A call site is anything else, and that is what means
// somebody has decided the membership policy.
func onlyDeclaresSSOHook(src string) bool {
	return strings.Count(src, "OnSSOLogin(") == strings.Count(src, "func OnSSOLogin(")
}

// piiColumns are column names that usually hold something that should not be
// readable in a database dump. Deliberately short: a name that is merely
// personal (email, phone) is not on it, because encrypting what the app filters
// and sorts by breaks the app, and a warning nobody can act on is noise.
var piiColumns = []string{
	"ssn", "social_security", "national_id", "passport", "tax_id",
	"date_of_birth", "dob", "diagnosis", "medical", "prescription",
	"card_number", "cvv", "iban", "bank_account", "account_number", "routing_number",
}

func checkPII(p *project) []Finding {
	var out []Finding
	for _, name := range p.resources {
		for _, f := range p.models[name].Fields {
			if f.Type != "string" || strings.Contains(f.Type, "crypto.") {
				continue
			}
			for _, needle := range piiColumns {
				if !strings.Contains(f.JSON, needle) {
					continue
				}
				out = append(out, Finding{
					Level:    "warning",
					Resource: name + "." + f.JSON,
					Message:  "looks like data that should not be readable in the database, and is a plain column",
					Fix:      "generate the field as " + f.JSON + ":string:encrypted, or leave it if the value is not sensitive here",
				})
				break
			}
		}
	}
	return out
}

// An append-only resource refuses an update in the model and in a database
// trigger. A route that still offers one can only fail, and it tells a reader
// the row can be edited.
func checkAppendOnlyRoutes(p *project) []Finding {
	var out []Finding
	for _, name := range p.resources {
		if !p.models[name].AppendOnly {
			continue
		}
		src, ok := p.routeFiles[p.snake[name]]
		if !ok {
			src = p.routes // an older project keeps every route in routes.go
		}
		for _, verb := range []string{".PUT(", ".PATCH(", ".DELETE("} {
			if !strings.Contains(src, verb) {
				continue
			}
			out = append(out, Finding{
				Level:    "error",
				Resource: name,
				Message:  "is append-only and still mounts " + strings.Trim(verb, ".(") + ": the write is refused, so the endpoint only ever fails",
				Fix:      "remove that route, or stop registering the model with appendonly if corrections are allowed now",
			})
			break
		}
	}
	return out
}

// GORM Studio browses and edits every table. Unauthenticated, it is the
// database on the internet.
func checkStudio(p *project) []Finding {
	if strings.EqualFold(p.env["GORM_STUDIO_ENABLED"], "false") {
		return nil
	}
	production := isDeployed(p)
	user, password := strings.TrimSpace(p.env["GORM_STUDIO_USERNAME"]), strings.TrimSpace(p.env["GORM_STUDIO_PASSWORD"])
	if user == "" || password == "" {
		return []Finding{{
			Level:    "error",
			Resource: "/studio",
			Message:  "is mounted with no login: the scaffold adds basic auth only when GORM_STUDIO_USERNAME and GORM_STUDIO_PASSWORD are both set",
			Fix:      "set both in .env, or set GORM_STUDIO_ENABLED=false",
		}}
	}
	if password == "studio" || strings.Contains(password, "change-me") {
		level := "warning"
		if production {
			level = "error"
		}
		return []Finding{{
			Level:    level,
			Resource: "/studio",
			Message:  "still has its default password, and it can browse and edit every table",
			Fix:      "set GORM_STUDIO_PASSWORD in .env: openssl rand -hex 16",
		}}
	}
	return nil
}

// The credentials that guard the dashboards, and the secret that signs every
// session. Sentinel and Pulse refuse to mount in production on their defaults,
// which is a floor, not a setting anyone should rely on.
func checkCredentials(p *project) []Finding {
	production := isDeployed(p)
	level := "warning"
	if production {
		level = "error"
	}
	var out []Finding
	for _, c := range []struct{ key, bad, what string }{
		{"SENTINEL_PASSWORD", "sentinel", "the Sentinel dashboard"},
		{"PULSE_PASSWORD", "pulse", "the Pulse dashboard"},
		{"SENTINEL_SECRET_KEY", "sentinel-secret-change-me", "Sentinel's dashboard sessions"},
	} {
		v := strings.TrimSpace(p.env[c.key])
		if v == "" || v == c.bad || strings.Contains(v, "change-me") || strings.Contains(v, "generate-a-random") {
			out = append(out, Finding{
				Level:    level,
				Resource: c.key,
				Message:  "is still the default, and it guards " + c.what,
				Fix:      "set " + c.key + " in .env: openssl rand -hex 32",
			})
		}
	}
	// Scout is opt-in, so its absence says nothing and only an enabled one is
	// worth a word. Its two failures are opposite: with no password it does
	// not mount at all, and somebody who set SCOUT_ENABLED=true believes they
	// have a scanner running. With a guessable one, its dashboard is a list of
	// where this application is weakest, handed to whoever finds the URL.
	if strings.EqualFold(strings.TrimSpace(p.env["SCOUT_ENABLED"]), "true") {
		pw := strings.TrimSpace(p.env["SCOUT_PASSWORD"])
		switch {
		case pw == "":
			out = append(out, Finding{
				Level:    "warning",
				Resource: "SCOUT_PASSWORD",
				Message:  "is empty while SCOUT_ENABLED=true, so Scout logs a line and does not mount: there is no scanner running",
				Fix:      "set SCOUT_PASSWORD in .env: openssl rand -hex 32",
			})
		case pw == "scout" || strings.Contains(pw, "change-me") || len(pw) < 12:
			out = append(out, Finding{
				Level:    level,
				Resource: "SCOUT_PASSWORD",
				Message:  "is guessable, and it guards the Scout dashboard, which lists every weakness Scout has found in this application",
				Fix:      "set SCOUT_PASSWORD in .env: openssl rand -hex 32",
			})
		}
	}

	// The JWT secret signs access tokens. Short or empty, they can be forged.
	if jwt := strings.TrimSpace(p.env["JWT_SECRET"]); len(jwt) < 32 || strings.Contains(jwt, "change-me") {
		out = append(out, Finding{
			Level:    "error",
			Resource: "JWT_SECRET",
			Message:  "is empty, a placeholder, or under 32 characters: access tokens can be forged",
			Fix:      "set JWT_SECRET in .env: openssl rand -hex 32",
		})
	}
	// v3.226.0 keys the audit chain. Absent, the chain still works, unkeyed.
	if strings.TrimSpace(p.env["SENTINEL_AUDIT_KEY"]) == "" {
		out = append(out, Finding{
			Level:    "warning",
			Resource: "SENTINEL_AUDIT_KEY",
			Message:  "is not set, so the security audit log's chain is unkeyed: someone with database access can rewrite it and relink the chain",
			Fix:      "set SENTINEL_AUDIT_KEY in .env: openssl rand -hex 32",
		})
	}
	return out
}

// The libraries every API mounts, against the versions this CLI ships with.
// grit upgrade raises them; this says so before something goes wrong.
func checkFrameworkDeps(p *project) []Finding {
	var out []Finding
	for _, d := range scaffold.FrameworkDepFloors() {
		m := regexp.MustCompile(`(?m)^\s*(?:require\s+)?` + regexp.QuoteMeta(d.Path) + `\s+(v\S+)`).FindStringSubmatch(p.goMod)
		if m == nil || !scaffold.VersionBelow(m[1], d.Floor) {
			continue
		}
		out = append(out, Finding{
			Level:    "warning",
			Resource: d.Path,
			Message:  "is at " + m[1] + ", below " + d.Floor + ": " + d.Why,
			Fix:      "run grit upgrade, which raises it",
		})
	}
	return out
}

// Rate limits and lockouts counted per process give a client one allowance per
// replica. Only worth saying when the project has the Redis to share them.
func checkSentinelCounters(p *project) []Finding {
	mounted := strings.Contains(p.routes, "sentinel.MountE(") || strings.Contains(p.routes, "sentinel.Mount(")
	hasRedis := p.env["REDIS_URL"] != "" || p.env["REDIS_HOST"] != ""
	if !mounted || !hasRedis || strings.Contains(p.routes, "redisstore.New(") {
		return nil
	}
	return []Finding{{
		Level:    "warning",
		Resource: "sentinel",
		Message:  "counts rate limits and AuthShield lockouts in this process, so each replica allows a client the full limit again",
		Fix:      "pass Counters: redisstore.New(svc.Cache.Client()) to sentinel.Config (see the Sentinel docs, Replicas)",
	}}
}

// A public response is an allowlist. The generator refuses to publish anything
// that smells like cost, stock or internal notes; the file is yours to edit,
// and an edit is how one of those reaches the internet.
var heldBackColumns = []string{
	"cost", "margin", "profit", "internal", "note", "secret", "password",
	"token", "commission", "supplier", "wholesale", "stock", "inventory",
}

func checkPublicAllowlist(p *project) []Finding {
	var out []Finding
	for snake, src := range p.publics {
		block, ok := structBlock(src, "struct {")
		if !ok {
			continue
		}
		for _, line := range strings.Split(block, "\n") {
			f := fieldRe.FindStringSubmatch(line)
			if f == nil {
				continue
			}
			for _, needle := range heldBackColumns {
				if !strings.Contains(f[3], needle) {
					continue
				}
				out = append(out, Finding{
					Level:    "warning",
					Resource: snake + "_public.go: " + f[3],
					Message:  "is published to anonymous callers, and it is the kind of column the generator holds back",
					Fix:      "remove it from the public struct unless the value is meant to be public",
				})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Resource < out[j].Resource })
	return out
}

// --------------------------------------------------------------- small helpers

// lowerFirst is the generator's camel form of a resource name: Invoice becomes
// invoice, as in invoiceListConfig.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// goMethod returns one method's body, from its signature to its closing brace.
func goMethod(src, signature string) (string, bool) {
	start := strings.Index(src, signature)
	if start < 0 {
		return "", false
	}
	end := strings.Index(src[start:], "\n}\n")
	if end < 0 {
		return src[start:], true
	}
	return src[start : start+end], true
}

// structBlock returns the first struct body in src.
func structBlock(src, opener string) (string, bool) {
	start := strings.Index(src, opener)
	if start < 0 {
		return "", false
	}
	end := strings.Index(src[start:], "\n}")
	if end < 0 {
		return "", false
	}
	return src[start : start+end], true
}

// apiRootOf returns the directory holding the Go API: the project root for a
// single-binary layout, apps/api for a monorepo.
// apiRootOf resolves where this project keeps its Go module.
//
// One resolver, in internal/project, because there were three and two of them
// were missing api/. doctor's was the one that was right, and being right in
// one of three places is how grit new --i18n and grit versions each failed on
// a single project in their own vocabulary.
func apiRootOf(root string) string {
	return gritproject.APIRoot(root)
}

// readEnv reads KEY=VALUE lines. Values keep their '#' unless it is spaced off
// as a trailing comment, which is how the scaffold writes .env.example.
func readEnv(path string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(readFile(path), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if i := strings.Index(value, " #"); i >= 0 {
			value = value[:i]
		}
		out[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return out
}

// goFiles returns the non-test Go files in dir, by file name.
func goFiles(dir string) map[string]string {
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		out[name] = readFile(filepath.Join(dir, name))
	}
	return out
}

func readFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// checkOutboxRelays finds topics that are written and never delivered.
//
// outbox.Enqueue puts a row in the table; a relay is what takes it out again.
// The event bus starts one for "event:" and leaves everything else alone on
// purpose, so a topic of your own with no relay of your own is a queue that only
// grows. It is silent: the write succeeds, the transaction commits, and the
// message sits at pending with zero attempts until somebody reads the table.
func checkOutboxRelays(p *project) []Finding {
	topics := map[string]bool{}
	for _, m := range enqueueRe.FindAllStringSubmatch(p.allGo, -1) {
		topics[m[1]] = true
	}
	if len(topics) == 0 {
		return nil
	}

	// A relay with no prefix drains everything, which settles the question.
	for _, m := range relayRe.FindAllStringSubmatch(p.allGo, -1) {
		if !strings.Contains(m[0], "TopicPrefix") {
			return nil
		}
	}

	prefixes := []string{}
	for _, m := range prefixRe.FindAllStringSubmatch(p.allGo, -1) {
		if m[1] != "" {
			prefixes = append(prefixes, m[1])
			continue
		}
		// TopicPrefix: someConstant — resolve it if the constant is a literal.
		if v := constValue(p.allGo, m[2]); v != "" {
			prefixes = append(prefixes, v)
		}
	}

	var uncovered []string
	for topic := range topics {
		covered := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(topic, prefix) {
				covered = true
				break
			}
		}
		if !covered {
			uncovered = append(uncovered, topic)
		}
	}
	sort.Strings(uncovered)

	var out []Finding
	for _, topic := range uncovered {
		out = append(out, Finding{
			Level:    "warning",
			Resource: topic,
			Message: "this project enqueues outbox messages on " + topic +
				" and runs no relay that covers it, so those rows stay pending forever",
			Fix: "start an outbox.Relay with TopicPrefix set to the prefix of your topics, " +
				"the way internal/events does for \"event:\", and give it a Deliver that " +
				"does the sending",
		})
	}
	return out
}

// constValue finds a string constant's value, for TopicPrefix: someConstant.
func constValue(src, name string) string {
	m := regexp.MustCompile(name + `\s*=\s*"([^"]*)"`).FindStringSubmatch(src)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

// allGoFiles concatenates every Go file under dir, recursively, for the checks
// that are about the project rather than about one resource.
func allGoFiles(dir string) string {
	var b strings.Builder
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		// Without the comments: the outbox package documents itself with an
		// Enqueue example, and a check that reads comments reports a project
		// for a line of prose. A linter that cries wolf gets turned off.
		b.WriteString(withoutComments(readFile(path)))
		b.WriteString("\n")
		return nil
	})
	return b.String()
}

// withoutComments drops whole-line // comments and /* */ blocks.
//
// Line comments only when the line is nothing else, so a URL inside a string is
// untouched. That is enough for the checks that read code: what they must not
// read is documentation showing how a call is written.
func withoutComments(src string) string {
	var b strings.Builder
	inBlock := false
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case inBlock:
			if strings.Contains(trimmed, "*/") {
				inBlock = false
			}
			continue
		case strings.HasPrefix(trimmed, "//"):
			continue
		case strings.HasPrefix(trimmed, "/*"):
			if !strings.Contains(trimmed, "*/") {
				inBlock = true
			}
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

// The arithmetic behind "sorry, too many clients already".
//
// Every API instance opens its own pool, so the database sees
// instances x DB_MAX_OPEN_CONNS connections, and that has to stay under
// max_connections with room left for migrations, psql and the backup job. The
// number people get wrong is instances: a pool of 25 is comfortable on one
// machine and fatal on eight, and nothing in .env mentions the other seven.
//
// This is a warning rather than an error because the instance count is a guess
// unless the project says so. APP_INSTANCES is how you tell it.
func checkConnectionPool(p *project) []Finding {
	pool := envInt(p.env["DB_MAX_OPEN_CONNS"], 25)
	instances := envInt(p.env["APP_INSTANCES"], 0)
	maxConns := envInt(p.env["DB_MAX_CONNECTIONS"], 0)

	// Nothing to say about a database with no pooler and no stated ceiling on
	// a project running one instance. That is the overwhelming majority.
	if instances <= 1 && maxConns == 0 {
		return nil
	}
	if maxConns == 0 {
		// Postgres ships with 100 and most managed tiers give less, not more.
		maxConns = 100
	}
	if instances < 1 {
		instances = 1
	}

	// A pooler makes the arithmetic somebody else's problem: the app's
	// connections terminate at pgbouncer, and only its pool reaches Postgres.
	if strings.Contains(strings.ToLower(p.env["DATABASE_URL"]), "pgbouncer") ||
		strings.TrimSpace(p.env["PGBOUNCER_URL"]) != "" {
		return nil
	}

	want := instances * pool
	headroom := maxConns - maxConns/5 // keep a fifth back for everything else

	if want <= headroom {
		return nil
	}
	return []Finding{{
		Level:    "warning",
		Resource: "database",
		Message: fmt.Sprintf(
			"%d instances x DB_MAX_OPEN_CONNS=%d is %d connections, and max_connections is %d. Spikes will fail with \"sorry, too many clients already\" while every dashboard looks healthy",
			instances, pool, want, maxConns),
		Fix: fmt.Sprintf(
			"put pgbouncer in front (docker-compose.prod.yml already has it), or set DB_MAX_OPEN_CONNS=%d",
			max(1, headroom/instances)),
	}}
}

// envInt reads a whole number from .env, falling back rather than failing: a
// typo in a pool size should not stop an audit that has other things to say.
func envInt(raw string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && v > 0 {
		return v
	}
	return fallback
}
