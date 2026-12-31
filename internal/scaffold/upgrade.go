package scaffold

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fatih/color"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// UpgradeOptions holds the configuration for upgrading a project.
type UpgradeOptions struct {
	// Force overwrites every file, including ones you have edited. This is
	// what upgrade did unconditionally before v3.147.0.
	Force bool
	// ShowDiff prints what the upgrade would have changed in the files it
	// left alone.
	ShowDiff bool

	// Plan writes UPGRADE-PLAN.md: a runbook for the files the upgrade
	// left alone, each with what the new version does to it and a command
	// that proves the change landed. Meant to be handed to a coding agent,
	// which is the only thing that can finish work needing judgment about
	// code somebody else wrote.
	Plan bool
	// Version is the Grit version performing the upgrade, recorded against
	// every file it rewrites.
	Version string
}

// Upgrade regenerates generic scaffold files in an existing Grit project.
// It preserves user-generated code (resource definitions, API handlers, .env)
// while updating framework components to the latest version.
func Upgrade(uOpts UpgradeOptions) error {
	root, err := FindProjectRoot()
	if err != nil {
		return err
	}

	// Read before anything stamps the new one. The runbook's most useful line
	// is which version the project is coming from, because that is what tells
	// the reader where to go and look at what changed in between.
	previousVersion := projectVersion(root)

	projectName, err := readProjectName(root)
	if err != nil {
		return err
	}

	spinner := color.New(color.FgHiBlack)
	green := color.New(color.FgHiGreen)
	cyan := color.New(color.FgHiCyan)

	opts := projectOptions(root)
	opts.ProjectName = projectName
	opts.Version = uOpts.Version

	// Two pieces of machinery, both process-wide for the length of the
	// upgrade. The guard decides what may be overwritten; the recorder notes
	// what was, so the next upgrade knows.
	if err := startGuard(root, uOpts.Force); err != nil {
		return err
	}
	release, err := manifest.Start(root, opts.Version, "scaffold")
	if err != nil {
		return err
	}
	// Every step below can return early. Without this, a failure halfway
	// through would leave the files it had already written unrecorded, and the
	// next upgrade would treat all of them as hand-edited.
	finished := false
	defer func() {
		if !finished {
			stopGuard()
			_ = release()
		}
	}()

	// Detect which apps exist
	hasWeb := dirExists(filepath.Join(root, "apps", "web"))
	hasAdmin := dirExists(filepath.Join(root, "apps", "admin"))
	hasExpo := dirExists(filepath.Join(root, "apps", "expo"))
	hasDesktop := dirExists(filepath.Join(root, "apps", "desktop", "frontend"))
	hasDocs := dirExists(filepath.Join(root, "apps", "docs"))
	hasShared := dirExists(filepath.Join(root, "packages", "shared"))
	// Known from the start, not only at the Expo step: the web and admin
	// package.json pin Expo's React when the project has the Expo app, and
	// they are written before it.
	opts.IncludeExpo = opts.IncludeExpo || hasExpo
	// And the same for the desktop app, which this line used to leave out.
	// Two sources of truth: hasDesktop, probed from the directory, gates the
	// blocks below, while opts.ShouldIncludeDesktop() gates every writer that
	// takes Options. writePasswordStrengthFiles takes Options, so the desktop
	// never got components/password-strength.tsx, while the desktop routes
	// written from the other side imported it:
	//
	//	src/routes/auth/register.tsx(9,34): error TS2307: Cannot find module
	//	'@/components/password-strength'
	opts.IncludeDesktop = opts.IncludeDesktop || hasDesktop
	// Before anything is rewritten: whether i18n was set up, since the files
	// that say so (package.json, the layouts) are among those replaced below.
	hadI18n := i18nInstalled(root)
	// And each app's lint and format scripts, which the rewritten package.json
	// would otherwise decide for a project with its own ESLint or Prettier.
	lintBefore := lintToolingSnapshot(root, opts)

	var updated int

	// --- Root config files ---
	spinner.Printf("  → Updating root configuration...\n")
	rootFiles := map[string]string{
		filepath.Join(root, "turbo.json"): turboJSON(),
		filepath.Join(root, "pnpm-workspace.yaml"): pnpmWorkspaceFor(
			// A single project keeps its frontend beside the Go module, not under
			// apps/, so listing "apps/*" for it installs a workspace with no
			// frontend in it.
			!dirExists(filepath.Join(root, "apps")) && dirExists(filepath.Join(root, "frontend")),
			hasDesktop, hasExpo),
		filepath.Join(root, ".npmrc"): rootNpmrc(),
	}
	n, err := writeUpgradeFiles(rootFiles, uOpts.Force)
	if err != nil {
		return fmt.Errorf("updating root files: %w", err)
	}
	updated += n

	// --- Docker files ---
	spinner.Printf("  → Updating Docker configuration...\n")
	dockerFiles := map[string]string{
		filepath.Join(root, "docker-compose.yml"):      dockerCompose(opts),
		filepath.Join(root, "docker-compose.prod.yml"): dockerComposeProd(opts),
	}
	n, err = writeUpgradeFiles(dockerFiles, uOpts.Force)
	if err != nil {
		return fmt.Errorf("updating Docker files: %w", err)
	}
	updated += n

	// --- API migrate/seed tools ---
	//
	// Asked of the API root rather than of apps/api, because a single project
	// keeps its Go module at the project root and has no apps/ at all. Probing
	// the literal path meant every block below was skipped for both singles:
	// `grit upgrade` on a single project printed "Upgrade complete" and had
	// updated its root config and Docker files and nothing else, so no API fix
	// has ever reached one. internal/routes is the marker because both layouts
	// have it and a frontend-only project does not.
	// Next 16 deprecated the middleware filename, so Grit's gate moves to
	// proxy.ts. Before the API block, because repairDeployHardening inside it
	// ends in writeAdminEdgeGuard, and that writer stands aside when the web app
	// has a file under either name: a middleware.ts left in place would stop the
	// gate it is supposed to deliver from arriving under the new one.
	if err := repairProxyConvention(root, opts); err != nil {
		fmt.Printf("  ⚠ moving middleware.ts to the name Next 16 reads: %v\n", err)
	}

	hasAPI := dirExists(filepath.Join(opts.APIRoot(root), "internal", "routes"))
	if hasAPI {
		// First, because much of what follows imports it: internal/imports,
		// internal/media and the mail and upload handlers all cap their
		// concurrency through it now.
		if err := WriteSlotsPackage(opts.APIRoot(root), opts.Module(), true); err != nil {
			return fmt.Errorf("updating the slots package: %w", err)
		}
		spinner.Printf("  → Updating migration and seed tools...\n")
		if err := writeMigrateSeedFiles(root, opts); err != nil {
			return fmt.Errorf("updating migrate/seed files: %w", err)
		}
		if err := writeCodegenRuntimeFiles(root, opts); err != nil {
			return fmt.Errorf("updating codegen runtime packages: %w", err)
		}
		if err := writeFrameworkOwnedFiles(root, opts); err != nil {
			return fmt.Errorf("updating framework models: %w", err)
		}
		// The MCP server, the assistant and the model client they share.
		//
		// They were scaffold-time files, so every fix to them reached new
		// projects only: a write tool refusing for the wrong reason, blog tools
		// pointing at a path nothing serves, and an unreachable gateway reported
		// as a problem with your key all stayed broken in the projects that
		// already had the feature. Same shape as the media pipeline below, and
		// for the same reason.
		// Before the AI client and before internal/mail's rewrite, because
		// both import it and both are rewritten wholesale here: a project that
		// got them without this package would not compile (grit#333).
		if err := writePaceFiles(root, opts); err != nil {
			return fmt.Errorf("adding the outbound pace limiter: %w", err)
		}
		if err := writeAgentFiles(root, opts); err != nil {
			return fmt.Errorf("updating the MCP server and assistant: %w", err)
		}
		if err := writeAIFiles(root, opts); err != nil {
			return fmt.Errorf("updating the AI client: %w", err)
		}
		if err := writeAIUsageFiles(root, opts); err != nil {
			return fmt.Errorf("updating the AI usage recorder: %w", err)
		}
		if err := writeKnowledgeFiles(root, opts); err != nil {
			return fmt.Errorf("updating the knowledge base: %w", err)
		}
		if err := writeChatFiles(root, opts); err != nil {
			return fmt.Errorf("updating the conversation store: %w", err)
		}
		// The sagas package, for a project that predates it. Created once: it
		// holds the developer's sagas and the generator injects into it.
		if _, err := writeSagaRegistry(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the sagas package: %v\n", err)
		}
		if err := ensureRouteRegistry(root, opts); err != nil {
			return fmt.Errorf("adding the route registry: %w", err)
		}
		green.Printf("  ✓ Migration and seed tools updated\n")
		updated += 4

		// The media pipeline, and the storage/upload code it hooks into.
		//
		// Narrow on purpose. Upgrade does not regenerate API code in general,
		// and widening it here would be that project rather than this feature.
		// These are listed because the pipeline is useless without them:
		// internal/media is new, and the upload handler is where the transform
		// actually happens.
		//
		// writeFile is manifest-guarded, so a file the reader has edited is
		// reported as a conflict rather than overwritten.
		spinner.Printf("  → Updating the media pipeline...\n")
		if err := writeUploadPackageFiles(root, opts); err != nil {
			return fmt.Errorf("updating upload package: %w", err)
		}
		if err := writeAdminSecurityFiles(root, opts); err != nil {
			return fmt.Errorf("updating security page: %w", err)
		}
		if err := writeAdminAccountFiles(root, opts); err != nil {
			return fmt.Errorf("updating security page: %w", err)
		}
		if err := writePasswordStrengthFiles(root, opts); err != nil {
			return fmt.Errorf("updating the password meter: %w", err)
		}
		if err := writeMagicLinkFiles(root, opts); err != nil {
			return fmt.Errorf("updating sign-in links: %w", err)
		}
		if err := writeOAuthNativeFiles(root, opts); err != nil {
			return fmt.Errorf("updating the native OAuth exchange: %w", err)
		}
		if err := ensurePasskeyWiring(root, opts); err != nil {
			return fmt.Errorf("wiring passkeys: %w", err)
		}
		if err := ensureRecoveryWiring(root, opts); err != nil {
			return fmt.Errorf("wiring recovery contacts: %w", err)
		}
		if err := writeAdminPasskeyFiles(root, opts); err != nil {
			return fmt.Errorf("updating passkey UI: %w", err)
		}
		if err := writePasskeyFiles(root, opts); err != nil {
			return fmt.Errorf("updating passkey files: %w", err)
		}
		if err := writeRecoveryFiles(root, opts); err != nil {
			return fmt.Errorf("updating recovery files: %w", err)
		}
		if err := writeMoneyFiles(root, opts); err != nil {
			return fmt.Errorf("updating money files: %w", err)
		}
		// internal/vectors, which cmd/migrate/main.go now imports. That file is
		// rewritten by this upgrade, so without this the project gets a main.go
		// importing a package that is not there and stops compiling: the
		// scaffold's two delivery lists are the new-project path and this one,
		// and a framework-owned file needs both (grit#191).
		if err := writeVectorFiles(root, opts); err != nil {
			return fmt.Errorf("updating vector files: %w", err)
		}
		// These two were in the new-project path and nowhere else, so every
		// file they own was frozen at the version a project was scaffolded
		// with. The callers are refreshed by other paths, which is how it
		// showed up: security_autoban.go calling Bridge.SentinelPost on a
		// bridge from eighteen months ago, and two_factor.go reading a
		// CodeHash the model never gained.
		if err := writeTOTPFiles(root, opts); err != nil {
			return fmt.Errorf("updating two-factor files: %w", err)
		}
		if err := writeSecurityObservabilityFiles(root, opts); err != nil {
			return fmt.Errorf("updating security and observability files: %w", err)
		}
		// Same reason as money: the generator writes calls into this package,
		// so an older copy of it means generated code that does not compile.
		if err := writeRespondFiles(root, opts); err != nil {
			return fmt.Errorf("updating respond files: %w", err)
		}
		// Mail leaves a handler through internal/handlers/mail_dispatch.go now
		// rather than a bare goroutine. A new file, and the repaired auth
		// handlers below do not compile without it.
		if err := writeMailDispatchFiles(root, opts); err != nil {
			return fmt.Errorf("updating mail dispatch files: %w", err)
		}
		// RequestMeta: the three facts a service wanted from *gin.Context, on
		// the request's context instead. Two new files, and the ticket service
		// and session helpers below call into them.
		if err := writeRequestMetaFiles(root, opts); err != nil {
			return fmt.Errorf("updating request meta files: %w", err)
		}
		// The generator writes calls into appendonly for --append-only, and a
		// model registering with a guard the project never installs protects
		// nothing. So the package, and the two calls that install it.
		if err := writeAppendOnlyFiles(root, opts); err != nil {
			return fmt.Errorf("updating append-only files: %w", err)
		}
		if err := EnsureAppendOnlyWiring(opts.APIRoot(root), opts.Module()); err != nil {
			fmt.Printf("  ⚠ %v\n", err)
		}
		// The leak fix for encrypted columns lives in the crypto package and a
		// call at connect time; an older project has neither.
		if err := writeCryptoFiles(root, opts); err != nil {
			return fmt.Errorf("updating crypto files: %w", err)
		}
		if err := EnsureFieldEncryptionWiring(opts.APIRoot(root), opts.Module()); err != nil {
			fmt.Printf("  ⚠ %v\n", err)
		}
		// Restore replays in foreign-key order and lets itself past the
		// append-only triggers. Without it a project with --items or
		// --append-only has backups it cannot restore, which nobody finds out
		// until the day they need one. Only refreshed where the package is
		// already there: a project older than backups may lack what it imports.
		if fileExists(filepath.Join(opts.APIRoot(root), "internal", "backup", "restore.go")) {
			if err := writeBackupFiles(root, opts); err != nil {
				return fmt.Errorf("updating backup files: %w", err)
			}
		}
		// Erasure became a registry so owned resources are erased with their
		// owner, and restore re-applies later erasures through it. Only where the
		// GDPR service is already there.
		if fileExists(filepath.Join(opts.APIRoot(root), "internal", "services", "gdpr.go")) {
			if err := writeErasureFiles(root, opts); err != nil {
				return fmt.Errorf("updating erasure files: %w", err)
			}
		}
		// Resource handlers are the developer's and are not regenerated, but
		// generated text that is still recognisable gets two fixes: owned
		// resources check the owner on every path that reaches a row, and CSV
		// export returns its rows. Anything too changed to patch is named.
		if err := repairResourceHandlers(root, opts); err != nil {
			fmt.Printf("  ⚠ repairing resource handlers: %v\n", err)
		}
		// The contact-app security review's criticals: shared resource routes
		// open to any signed-in account, users and uploads writable through
		// sync, and real secrets in .env.example.
		if err := repairReviewCriticals(root, opts); err != nil {
			fmt.Printf("  ⚠ applying the security review fixes: %v\n", err)
		}
		// Stored XSS: rich text is sanitised in the API on every write, and the
		// blog pages render through DOMPurify.
		if err := ensureRichTextSafety(root, opts); err != nil {
			fmt.Printf("  ⚠ sanitising rich text: %v\n", err)
		}
		// An admin that cannot build because its @hookform/resolvers predates
		// the subpath FormBuilder imports. Edits the one line rather than the
		// whole file: a project that added a dependency of its own has that
		// package.json held back, correctly, and would otherwise stay broken.
		if err := raiseHookformResolvers(root, opts); err != nil {
			fmt.Printf("  ⚠ raising @hookform/resolvers: %v\n", err)
		}
		// A generated handlers test that redeclares a parent fixture, so the
		// test package refuses to build at all. v3.483.0 to v3.487.0 wrote it
		// that way for any resource with a belongs_to.
		if err := repairDuplicateFixtures(root, opts); err != nil {
			fmt.Printf("  ⚠ removing a redeclared test fixture: %v\n", err)
		}
		// SSO becomes a module, off in a new project. config.go and routes.go
		// are both the developer's, so the field and the two route guards each
		// need a repair, in that order; and the project's .env gets
		// MODULE_SSO=true, so the upgrade is not the reason its SAML stops
		// working (grit#187).
		if err := addSSOModuleFlag(root, opts); err != nil {
			fmt.Printf("  ⚠ making SSO a module: %v\n", err)
		}
		// Production is the default and the strict mode: default secrets are
		// refused, GORM Studio and /docs are off, and the auth rate limits match
		// the routes they are for.
		if err := repairProductionSafety(root, opts); err != nil {
			fmt.Printf("  ⚠ hardening production mode: %v\n", err)
		}
		// Tokens: a refresh token is no longer an access token, an access token
		// dies with its session, and the refresh cookie reaches its routes.
		if err := repairTokenSafety(root, opts); err != nil {
			fmt.Printf("  ⚠ tying tokens to their sessions: %v\n", err)
		}
		// Two-factor sign-in: codes cannot be guessed without limit or used
		// twice, and enabling 2FA does not replace a secret already in use.
		if err := repairTwoFactor(root, opts); err != nil {
			fmt.Printf("  ⚠ hardening two-factor sign-in: %v\n", err)
		}
		// The Role model, which nothing delivered on an upgrade until now, so
		// a project's role.go has never changed since it was scaffolded. It
		// goes BEFORE the ceiling: ceiling.go calls models.PlatformRoles, and
		// the file that declares it has to arrive first.
		if err := repairRoleModel(root, opts); err != nil {
			fmt.Printf("  ⚠ updating the Role model: %v\n", err)
		}
		// The grant ceiling: a users.edit or roles.edit holder cannot make
		// themselves ADMIN or hand out more than they hold.
		if err := repairGrantCeiling(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the grant ceiling: %v\n", err)
		}
		// Storage secrets: no minioadmin in the compose files, side containers
		// get only their own settings, and production refuses a default MinIO
		// secret.
		if err := repairStorageSecrets(root, opts); err != nil {
			fmt.Printf("  ⚠ hardening storage secrets: %v\n", err)
		}
		// The Go release the API builds with, in go.mod, its Dockerfiles and
		// its CI workflows.
		if err := repairGoToolchain(root, opts); err != nil {
			fmt.Printf("  ⚠ raising the Go toolchain: %v\n", err)
		}
		// The activity-log chain was hashed at a precision Postgres and MySQL
		// do not store, so it failed verification on its first row. Only where
		// the audit package is already there.
		if fileExists(filepath.Join(opts.APIRoot(root), "internal", "audit", "audit.go")) {
			if err := writeAuditChainFiles(root, opts); err != nil {
				return fmt.Errorf("updating the audit chain: %w", err)
			}
			// And the key it is now written to use. The audit package above is
			// framework-owned and arrives whole; config.go and main.go are the
			// developer's, so they are repaired. Without this the project builds
			// and its tests pass with the chain still unkeyed, which is a safe way
			// to fail and a useless way to finish (review 2.7).
			if err := repairAuditChainKey(root, opts); err != nil {
				fmt.Printf("  ⚠ keying the audit chain: %v\n", err)
			}
		}
		// Replicas behind a load balancer kept separate permission caches and
		// SSO registries, and each ran every scheduled job. The package and the
		// files that use it go first: the SSO files below import it.
		if err := writeClusterFiles(root, opts); err != nil {
			return fmt.Errorf("updating replica coordination: %w", err)
		}
		// Generated update routes call this package for If-Match; a resource
		// generated after this release does not compile without it.
		if err := WriteConcurrencyPackage(opts.APIRoot(root), opts.Module(), true); err != nil {
			return fmt.Errorf("updating the concurrency package: %w", err)
		}
		// Enterprise SSO trusted a customer's identity provider for any email
		// address, so it could sign in as your own administrator. Only where
		// SSO is already there.
		if fileExists(filepath.Join(opts.APIRoot(root), "internal", "handlers", "sso.go")) {
			if err := writeSSOFiles(root, opts); err != nil {
				return fmt.Errorf("updating SSO: %w", err)
			}
		}
		if err := ensureClusterWiring(opts.APIRoot(root), opts.Module()); err != nil {
			fmt.Printf("  ⚠ %v\n", err)
		}
		if changed, err := EnsureEventRelay(opts.APIRoot(root)); err != nil {
			fmt.Printf("  ⚠ %v\n", err)
		} else if changed {
			fmt.Println("  ✓ Started the event relay, so Durable subscribers are delivered")
		}
		// Custom roles reach the admin API through the staff group a new
		// routes.go has. An existing routes.go is not restructured, so say so.
		if f := filepath.Join(opts.APIRoot(root), "internal", "routes", "routes.go"); fileExists(f) && !fileContains(f, "RequireStaff()") {
			fmt.Println("  • Custom roles cannot reach the admin API in this project yet: its routes.go\n" +
				"    predates the staff group. The Roles & permissions docs show the change (Staff routes).")
		}
		// Read-only. .env holds secrets and is the developer's, so a URL that
		// disagrees with the port compose binds is reported, not rewritten.
		for _, w := range envPortDrift(root) {
			fmt.Printf("  ⚠ %s\n", w)
		}
		if err := writeOutboxFiles(root, opts); err != nil {
			return fmt.Errorf("updating outbox files: %w", err)
		}
		if err := writeStockFiles(root, opts); err != nil {
			return fmt.Errorf("updating stock files: %w", err)
		}
		if err := ensureMoneyFrontend(root, opts); err != nil {
			return fmt.Errorf("wiring money frontend: %w", err)
		}
		if err := writeJSONTimeFiles(root, opts); err != nil {
			return fmt.Errorf("updating jsontime files: %w", err)
		}
		if err := writeMediaFiles(root, opts); err != nil {
			return fmt.Errorf("updating media files: %w", err)
		}
		if err := writeScanFiles(root, opts); err != nil {
			return fmt.Errorf("updating scan files: %w", err)
		}
		if err := writeAgentSkillsFiles(root, opts); err != nil {
			return fmt.Errorf("writing agent skills: %w", err)
		}
		// The browser half of realtime: one shared socket, reconnection, and
		// the React Query bindings. The hub has shipped for a long time with
		// nothing on the client able to consume it.
		if err := writeRealtimeClientFiles(root, opts); err != nil {
			return err
		}
		if err := writeStorageFiles(root, opts); err != nil {
			return fmt.Errorf("updating storage files: %w", err)
		}
		// After storage, whose errors it names: the thumbnail job does not retry
		// an image refused before decoding.
		if err := repairThumbnailWorker(root, opts); err != nil {
			fmt.Printf("  ⚠ hardening the thumbnail job: %v\n", err)
		}
		// The module flag tests call config.Load, which refuses the production
		// default without real secrets.
		if err := repairModulesTest(root, opts); err != nil {
			fmt.Printf("  ⚠ fixing the module flag tests: %v\n", err)
		}
		// Uploads, imports, exports and streams get their own body limit and
		// deadlines, instead of one cap and one timeout for every route.
		if err := repairRequestLimits(root, opts); err != nil {
			fmt.Printf("  ⚠ setting per-route request limits: %v\n", err)
		}
		// /api/health reads queue counts from a background snapshot instead of
		// running KEYS inside Redis on every probe.
		if err := repairHealthQueueProbe(root, opts); err != nil {
			fmt.Printf("  ⚠ moving the health check off KEYS: %v\n", err)
		}
		// Gzip moves to middleware/gzip.go: pooled writers, compressed types
		// left alone, and Flush passed through so streams stream.
		if err := repairGzipMiddleware(root, opts); err != nil {
			fmt.Printf("  ⚠ replacing the gzip middleware: %v\n", err)
		}
		// Generated XLSX exports stream rows into the workbook instead of
		// holding them all in memory. After the codegen runtime, which
		// delivers export.NewXLSXStream.
		if err := repairXLSXExports(root, opts); err != nil {
			fmt.Printf("  ⚠ streaming the XLSX exports: %v\n", err)
		}
		// List queries: created_at indexed, totals reused across pages, and
		// searched columns tagged for trigram indexes on Postgres. After the
		// codegen runtime, which delivers internal/paginate.
		if err := repairListPerformance(root, opts); err != nil {
			fmt.Printf("  ⚠ speeding up list queries: %v\n", err)
		}
		// Generated CSV imports: each belongs_to value looked up once, lookup
		// errors fail the row, imports take turns, and the WAF no longer
		// refuses a file over 1 MB. After the codegen runtime, which delivers
		// internal/imports.
		if err := repairImportServices(root, opts); err != nil {
			fmt.Printf("  ⚠ hardening the CSV imports: %v\n", err)
		}
		// app.currency, which those importers read. Before the pass above
		// would be no better: an undeclared key reads as "" and the importer
		// falls back to the literal either way, and this pass has to be able
		// to run on its own for a project whose importers are already current.
		if err := repairSettingsCurrency(root, opts); err != nil {
			fmt.Printf("  ⚠ declaring app.currency: %v\n", err)
		}
		// And the boot-time check of every environment override. After the
		// pass above, because the declaration it repairs is one of the things
		// this then validates, and a project is better off adopting both in
		// one upgrade than reporting a value it is about to fix (grit#325).
		if err := repairSettingsCheckEnv(root, opts); err != nil {
			fmt.Printf("  ⚠ checking the environment overrides at boot: %v\n", err)
		}
		// Sentinel's WAF stepped aside for a richtext body only on its public
		// path, so the admin panel could publish a post whose body quoted a
		// shell command and then never edit it: every PUT answered 403. Adds the
		// /admin twin of each entry, and the resources the list never mentioned.
		if err := repairWAFRichtext(root, opts); err != nil {
			fmt.Printf("  ⚠ excluding the richtext routes from WAF body inspection: %v\n", err)
		}
		// The scheduled ban sweep and the security dashboard it feeds: the
		// config it reads, the routes the page calls, the cron entry and the
		// two call sites of cron.New, which gained a parameter.
		if err := repairSecurityAutoBan(root, opts); err != nil {
			fmt.Printf("  ⚠ wiring the scheduled ban sweep: %v\n", err)
		}
		// Sentinel v2.8.0 arrives through the dependency floors above, and two
		// things in routes.go have to move with it: the local storage route is
		// stepped aside before a stored config.env is read as an env-file probe
		// and refused 403, and auto-block is turned on outside development.
		if err := repairSentinelV280(root, opts); err != nil {
			fmt.Printf("  ⚠ bringing the Sentinel config up to v2.8.0: %v\n", err)
		}
		// Sync pull pages on (updated_at, id) and a soft delete moves updated_at:
		// the soft-delete hook, its wiring and the updated_at indexes.
		if err := repairSyncPull(root, opts); err != nil {
			fmt.Printf("  ⚠ paging sync pull on updated_at: %v\n", err)
		}
		// CI: Dependabot, the security scans and the release follow the
		// project's layout, and ci.yml runs the tests on every pull request.
		if err := repairCIWorkflows(root, opts); err != nil {
			fmt.Printf("  ⚠ updating the CI workflows: %v\n", err)
		}
		// The k6 load tests asked for /health, which no Grit API serves, and
		// /api/blogs, so every one of the six failed on every project before
		// it measured anything.
		if err := repairK6Suite(root, opts); err != nil {
			fmt.Printf("  ⚠ fixing the k6 load tests: %v\n", err)
		}
		// BenchmarkAuthLogin registered a password the project itself refuses,
		// and behind that both benchmarks built an AuthService with no DB. The
		// benchmark step in ci.yml was red in every scaffolded project.
		if err := repairBenchTestGo(root, opts); err != nil {
			fmt.Printf("  ⚠ fixing the handler benchmarks: %v\n", err)
		}
		// The CORS allow list becomes a list with AllowRequestHeader, so the
		// header a plugin introduces arrives with the file that reads it instead
		// of being a line somebody has to remember to add.
		//
		// BEFORE repairReportedBugs, and that ordering is the whole point: that
		// repair inserts If-Match into this list and adds the exposed-headers
		// block beside it, and it used to run 350 lines earlier, when the list did
		// not exist yet. So it did nothing, the list was then built without
		// If-Match, and an upgraded project silently lost optimistic locking from
		// the browser: the bug grit#124 was filed for, reintroduced by the upgrade
		// that was meant to carry its fix. A second grit upgrade fixed it, which
		// is how the idempotency harness in ci.yml found it (review 2.5).
		if err := repairCORSHeaderList(root, opts); err != nil {
			fmt.Printf("  ⚠ making the CORS allow list extensible: %v\n", err)
		}
		// Bugs reported against projects in the field: optimistic locking that
		// no browser could use, downloads answering 404 with the file in the
		// body, a Message-ID the SMTP driver threw away, and a sequence that
		// never resets issuing exactly one number.
		if err := repairReportedBugs(root, opts); err != nil {
			fmt.Printf("  ⚠ applying reported-bug fixes: %v\n", err)
		}
		// Two privilege escalations in the multitenant plugin's membership
		// API: creating an organization granted the platform ADMIN role, and
		// any member could hand themselves any role.
		if err := repairOrgMemberGuards(root, opts); err != nil {
			fmt.Printf("  ⚠ guarding organization membership: %v\n", err)
		}
		// A webhook delivery used to be unique per (provider, event id), so a
		// gateway where every organization connects its own account refused
		// the second one's delivery of a reference the first had used.
		if err := repairWebhookIndexMigration(root, opts); err != nil {
			fmt.Printf("  ⚠ migrating the webhook idempotency key: %v\n", err)
		}
		// policies.Register() had no call site anywhere in a generated
		// project, so every rule in internal/policies was dead: registered
		// into a map nothing filled, and never consulted on any path.
		if err := repairPoliciesBoot(root, opts); err != nil {
			fmt.Printf("  ⚠ wiring the policies into main: %v\n", err)
		}
		// xlsx from npm stopped at 0.18.5, with two high advisories, so the
		// security workflow's audit fails until the patched build is in.
		warnVulnerableXLSX(root)
		// The Next.js public pages render on the server: the blog handler serves
		// sanitised HTML, and the production web container can reach the API.
		if err := repairPublicPages(root, opts); err != nil {
			fmt.Printf("  ⚠ preparing the server-rendered pages: %v\n", err)
		}
		// The admin's stat cards read their counts from the list request, so the
		// users and blog list handlers return them.
		if err := repairListCounts(root, opts); err != nil {
			fmt.Printf("  ⚠ returning list counts for the stat cards: %v\n", err)
		}
		// A duplicate email is a 409 and not a race, a user's role assignment
		// and row move together, and the users list goes through paginate so
		// its search, sort and filters work.
		if err := repairUserWrites(root, opts); err != nil {
			fmt.Printf("  ⚠ making the user writes atomic: %v\n", err)
		}
		// The support desk's visibility rule in one place answering 404, the
		// notification scope in one place including MarkRead, and dashboards
		// that say when Sentinel or Pulse is down instead of rendering zeros.
		if err := refreshSupportAndDashboards(root, opts); err != nil {
			fmt.Printf("  ⚠ refreshing the support desk and the dashboards: %v\n", err)
		}
		// A sentinel error is compared with errors.Is, so wrapping one no
		// longer turns a 404 into a 500.
		if err := repairSentinelErrors(root, opts); err != nil {
			fmt.Printf("  ⚠ comparing sentinel errors with errors.Is: %v\n", err)
		}
		// A server error is logged with its request id, and its text no longer
		// reaches the client or, from /api/health, anonymous callers.
		if err := repairServerErrors(root, opts); err != nil {
			fmt.Printf("  ⚠ keeping server errors out of responses: %v\n", err)
		}
		// Idempotent replays are bound to the caller, a provider sign-in cannot
		// inherit a pre-registered account, reading a user takes users.view, and
		// changing the email or password takes the current password.
		if err := repairAccountSecurity(root, opts); err != nil {
			fmt.Printf("  ⚠ hardening account security: %v\n", err)
		}
		// A plugin can put a working surface in the rail's Content group.
		// Before this the only anchor was SYSTEM_NAV, which renders in the
		// System Hub's Extensions tab, so a board or a calendar was filed
		// under System, where nobody looks for one.
		if err := repairContentNav(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the Content nav anchor for plugins: %v\n", err)
		}
		// Build contexts, the production stack, SQLite in production and the admin
		// panel's sign-in gate.
		if err := repairDeployHardening(root, opts); err != nil {
			fmt.Printf("  ⚠ hardening the deployment: %v\n", err)
		}
		// Database calls follow the request's context, and the dashboard stats
		// count per day in the database.
		if err := repairRequestPerformance(root, opts); err != nil {
			fmt.Printf("  ⚠ binding requests' context and counting stats in SQL: %v\n", err)
		}
		// Activity rows written in batches, scheduled jobs with retry limits, an
		// activity-log prune that keeps the chain, and a shutdown that stops the
		// outbox relay.
		if err := repairBackgroundWork(root, opts); err != nil {
			fmt.Printf("  ⚠ bounding background work: %v\n", err)
		}
		// Per-resource retention (grit#260): the registry and the sweep came
		// with the framework-owned files above, and this schedules the sweep.
		if err := repairRetentionSweep(root, opts); err != nil {
			fmt.Printf("  ⚠ scheduling the retention sweep: %v\n", err)
		}
		// The formatted field types: internal/fieldtypes and the call that
		// installs it, so a resource generated with email, url, domain, tel,
		// country, color, percent, rating, time or json fields is checked on
		// every write. internal/phone is refreshed where a tel field put it.
		if err := repairFieldTypes(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the field type checks: %v\n", err)
		}
		// Forwarded headers are believed only from TRUSTED_PROXIES, so a client
		// cannot choose the IP its sessions, audit rows and rate limits carry.
		if err := repairTrustedProxies(root, opts); err != nil {
			fmt.Printf("  ⚠ trusting forwarded headers only from TRUSTED_PROXIES: %v\n", err)
		}
		// One database per project, wherever a command runs from. config.go is
		// not in the file map, so without this the fix is new projects only.
		//
		// BEFORE the Pulse repair below, and the order is load-bearing: that
		// one anchors on `PulseStorageDSN: resolveSQLitePath(getEnv(...`, and
		// this is what wraps the line in resolveSQLitePath. With this running
		// afterwards, a project old enough to predate the helper got a Pulse
		// repair that matched nothing while routes.go was rewritten to use the
		// fields it did not add. One `grit upgrade` left it not compiling and a
		// second one fixed it, which is not a thing anybody does.
		if err := repairSQLitePath(root); err != nil {
			fmt.Printf("  ⚠ anchoring the SQLite database to the project: %v\n", err)
		}
		// Pulse v1.3.0's profile endpoints and the switches that gate them.
		// config.go and routes.go are not framework-owned, so without this a new
		// project would get profiling and every existing one would not.
		if err := repairPulseProfiling(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the Pulse profiling switches: %v\n", err)
		}
		// The frontends: a tighter CSP, stored links limited to safe schemes, and
		// the SSO redirect kept on the API's origin.
		if err := repairFrontendLinkSafety(root, opts); err != nil {
			fmt.Printf("  ⚠ tightening the CSP and stored links: %v\n", err)
		}
		if err := repairCSPWebSocket(root); err != nil {
			fmt.Printf("  ⚠ letting the CSP admit the realtime socket: %v\n", err)
		}
		// After the socket repair, which leaves the origin line in place
		// whichever spelling it found.
		if err := repairCSPAPIURLFallback(root); err != nil {
			fmt.Printf("  ⚠ letting the CSP read API_URL: %v\n", err)
		}
		// After the socket repair, whose connect-src shape it matches on.
		if err := repairCSPUploadOrigin(root); err != nil {
			fmt.Printf("  ⚠ letting the CSP admit a separate upload host: %v\n", err)
		}
		// After the link-safety repair, which tightens img-src to the line
		// media-src is placed after.
		if err := repairCSPMedia(root); err != nil {
			fmt.Printf("  ⚠ letting the CSP play video and audio: %v\n", err)
		}
		if err := ignoreBuildArtefacts(root); err != nil {
			fmt.Printf("  ⚠ ignoring build artefacts: %v\n", err)
		}
		if err := repairExpoRealtimeToken(root); err != nil {
			fmt.Printf("  ⚠ signing the Expo realtime socket in: %v\n", err)
		}
		if err := repairExpoRefresh(root); err != nil {
			fmt.Printf("  ⚠ sharing the Expo API client's token refresh: %v\n", err)
		}
		if err := repairPushWeb(root); err != nil {
			fmt.Printf("  ⚠ keeping the push tap listener off the web: %v\n", err)
		}
		if err := repairCSPPluginOrigins(root); err != nil {
			fmt.Printf("  ⚠ giving the CSP a list plugins add origins to: %v\n", err)
		}
		if err := repairVariantPublicImport(root); err != nil {
			fmt.Printf("  ⚠ importing respond in the public variants handler: %v\n", err)
		}
		if err := repairVariantRoutes(root); err != nil {
			fmt.Printf("  ⚠ putting the variant routes behind the resource's permissions: %v\n", err)
		}
		if err := repairNextImageLocal(root); err != nil {
			fmt.Printf("  ⚠ letting next/image load stored images in development: %v\n", err)
		}
		if err := repairSQLiteBusy(root); err != nil {
			fmt.Printf("  ⚠ keeping SQLite from failing with a locked database: %v\n", err)
		}
		if err := repairSQLiteReadPool(root, opts); err != nil {
			fmt.Printf("  ⚠ giving a file-backed SQLite database a pool of readers: %v\n", err)
		}
		if err := repairIdentify(root); err != nil {
			fmt.Printf("  ⚠ adding the Identify middleware: %v\n", err)
		}
		if err := repairOAuthHook(root); err != nil {
			fmt.Printf("  ⚠ running the social-login hooks: %v\n", err)
		}
		if err := repairGoogleScope(root); err != nil {
			fmt.Printf("  ⚠ asking Google for the name and photo on a social login: %v\n", err)
		}
		if err := repairEmailTwoFactorRoutes(root); err != nil {
			fmt.Printf("  ⚠ adding the routes for a second factor by email: %v\n", err)
		}
		if err := repairMagicLinkRoutes(root); err != nil {
			return fmt.Errorf("mounting the sign-in link routes: %w", err)
		}
		if err := repairEmailTwoFactorLogin(root); err != nil {
			fmt.Printf("  ⚠ letting a sign-in ask for a code by email: %v\n", err)
		}
		if err := repairExpoRelations(root); err != nil {
			fmt.Printf("  ⚠ naming related records in the Expo screens: %v\n", err)
		}
		if err := repairDesktopForms(root); err != nil {
			fmt.Printf("  ⚠ typing the desktop forms' payloads: %v\n", err)
		}
		if err := repairDesktopTSConfigNode(root); err != nil {
			fmt.Printf("  ⚠ giving the desktop tsconfig.node.json an outDir: %v\n", err)
		}
		// One Redis inspector for the jobs screen, a GDPR export that streams its
		// activity log, indexes for the notification bell, and generated writes
		// that do not read their row back.
		if err := repairPerfLows(root, opts); err != nil {
			fmt.Printf("  ⚠ trimming Redis connections and queries: %v\n", err)
		}
		// Policies: a rule about one row, which neither the permission catalogue
		// nor the owner column can express. Delivered to resources generated
		// before it existed, or a project with forty of them would have to
		// regenerate all forty to use one rule.
		if err := repairGeneratedPolicies(root, opts); err != nil {
			fmt.Printf("  ⚠ wiring the policy checks: %v\n", err)
		}
		// The sign-in routes are rate limited whether or not Sentinel is mounted.
		// Every number used to be read inside mountSentinel, so turning Sentinel
		// off removed the limit rather than loosening it.
		if err := repairAuthRateLimit(root, opts); err != nil {
			fmt.Printf("  ⚠ rate limiting the sign-in routes: %v\n", err)
		}
		// The dashboard layout and upload handlers check for a signed-in user
		// instead of asserting one, and the ticket statuses and priorities the
		// new ticket service uses are declared in models.
		if err := repairCodeQualityLows(root, opts); err != nil {
			fmt.Printf("  ⚠ checking the signed-in user and naming ticket values: %v\n", err)
		}
		// A GDPR erasure is refused without a compliance reason, and a failure to
		// write its audit row is reported rather than swallowed.
		if err := repairGDPRErase(root, opts); err != nil {
			fmt.Printf("  ⚠ requiring a reason for an erasure: %v\n", err)
		}
		// /api/health answers under the version prefix too. The frontends rewrite
		// every /api/... path to /api/v1/..., and this was the one route mounted
		// outside the version group, so the health page read its 404 as degraded.
		if err := repairHealthVersionedRoute(root, opts); err != nil {
			fmt.Printf("  ⚠ mounting the health probe under the version prefix: %v\n", err)
		}
		// Supported, pinned base images with health checks, one pnpm everywhere,
		// development-only seed accounts, the maintained QR library, and MinIO on
		// 127.0.0.1 unless .env opens it.
		if err := repairInfraHygiene(root, opts); err != nil {
			fmt.Printf("  ⚠ updating images, pnpm, seeds and MinIO: %v\n", err)
		}
		// The realtime socket takes a cookie handshake only from the CORS
		// origins, caps connections, and is not mounted with MODULE_REALTIME=false.
		if err := repairRealtimeSecurity(root, opts); err != nil {
			fmt.Printf("  ⚠ securing the realtime socket: %v\n", err)
		}
		// Channels: subscribe and unsubscribe on the socket, authorizers per
		// channel pattern, and Hub.Publish across replicas.
		if err := repairRealtimeChannels(root, opts); err != nil {
			fmt.Printf("  ⚠ adding realtime channels: %v\n", err)
		}
		// Mail drivers: MAIL_MAILER picks smtp, resend, mailgun, postmark,
		// sendgrid, ses, log or failover, and development mail reaches Mailhog.
		if err := repairMailDrivers(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the mail drivers: %v\n", err)
		}
		// The four pacing keys in .env.example. Separate from the mail
		// repair because that one returns early on an edited mailer.go and
		// this applies either way: internal/pace is delivered regardless.
		if err := repairOutboundPace(root, opts); err != nil {
			fmt.Printf("  ⚠ documenting the outbound pacing keys: %v\n", err)
		}
		// Storage behind a Disk interface, and STORAGE_DRIVER=local: files on
		// this machine, the default outside production when MinIO has no
		// credentials.
		if err := repairStorageDisk(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the local storage driver: %v\n", err)
		}
		// Hub sends no longer race a closing connection into a panic, and
		// presence-* channels list their members across replicas.
		if err := repairRealtimePresence(root, opts); err != nil {
			fmt.Printf("  ⚠ adding realtime presence: %v\n", err)
		}
		// Client events between the subscribers of a channel, and the sockets,
		// deliveries, drops and publish failures the hub reports on /api/health.
		// After presence: it counts presence messages too.
		if err := repairRealtimeWhispers(root, opts); err != nil {
			fmt.Printf("  ⚠ adding realtime client events and stats: %v\n", err)
		}
		if err := repairPresenceBeatContext(root, opts); err != nil {
			fmt.Printf("  ⚠ presence heartbeat: %v\n", err)
		}
		// Tickets get a service instead of 350 lines of queries in a handler,
		// and the auth emails go on the job queue instead of into goroutines.
		if err := repairThinServices(root, opts); err != nil {
			fmt.Printf("  ⚠ moving the ticket rules into a service: %v\n", err)
		}
		// After the framework files are delivered: the user handler that arrives
		// with them no longer declares syncUserRoleAssignment, so the old test
		// beside it would not compile.
		if err := pruneMovedUserRoleSyncTest(root, opts); err != nil {
			fmt.Printf("  ⚠ %v\n", err)
		}
		// Before the sign-in repair, and the reason that ordering is not
		// arbitrary: the Login it writes calls AuthService methods that a
		// project from before v3.339.0 does not have.
		if err := repairAuthServiceQueries(root, opts); err != nil {
			fmt.Printf("  ⚠ moving the sign-in queries onto AuthService: %v\n", err)
		}
		// Before the sign-in repair too, and for the same reason: the Login it
		// writes calls tokens.ForClient(c), and a project whose TokenPair has no
		// such method would stop compiling on an upgrade that reported success.
		if err := repairTokenForClient(root, opts); err != nil {
			fmt.Printf("  ⚠ withholding the refresh token from browsers: %v\n", err)
		}
		// And the handlers that answer with a pair. The sign-in repair below only
		// rewrites a Login it recognises, so a project upgraded often enough
		// already has the current shape and would never get the call: found by
		// running the upgrade on a real project and reading the result.
		if err := repairTokenForClientHandlers(root, opts); err != nil {
			fmt.Printf("  ⚠ routing the token responses through ForClient: %v\n", err)
		}
		// After repairThinServices: that one writes auth.go through the manifest
		// guard, which refuses a file this upgrade has already changed.
		// Sign-in says nothing about an account until its password matches, a
		// refused socket token is not explained to the caller, and an import job
		// is read only by whoever started it.
		if err := repairAuthDisclosure(root, opts); err != nil {
			fmt.Printf("  ⚠ closing account and import disclosures: %v\n", err)
		}
		// Advice only: an upgrade never writes a key into an existing .env.
		if advice := fieldKeyAdviceFor(root, opts); advice != "" {
			fmt.Println(advice)
		}
		// The admin's React Query client is created per mount, and the blog
		// editor loads Tiptap on demand.
		if err := repairAdminBundles(root, opts); err != nil {
			fmt.Printf("  ⚠ updating the admin's query client and editor loading: %v\n", err)
		}
		// Connection pools sized for replicas with Sentinel's capped, production
		// through pgbouncer, and a response cache that runs a missed handler once.
		if err := repairPoolAndCache(root, opts); err != nil {
			fmt.Printf("  ⚠ sizing connection pools and the response cache: %v\n", err)
		}
		// /api/health answers four states per component instead of one boolean,
		// so a missing Redis reads as off rather than as down, and reports
		// storage, which nothing reported at all. After the realtime and mail
		// repairs, whose text is in the handler this replaces.
		if err := repairHealthStates(root, opts); err != nil {
			fmt.Printf("  ⚠ giving /api/health its four states: %v\n", err)
		}
		// /healthz and /readyz. After the versioned-route repair, whose output
		// is the anchor this one looks for, and after the four-state repair,
		// which rewrites the same region of the file.
		if err := repairProbesMount(root, opts); err != nil {
			fmt.Printf("  ⚠ mounting /healthz and /readyz: %v\n", err)
		}
		// The built-in blog MCP tools, which pointed at the published path
		// rather than the one with the writes on it. routes.go is the
		// developer's file and never rewritten, so this arrives as a repair.
		if err := repairMCPBlogPath(root, opts); err != nil {
			fmt.Printf("  ⚠ pointing the blog MCP tools at /admin/blogs: %v\n", err)
		}
		// The usage table and the recorder that fills it. Both registrations
		// live in files an upgrade never rewrites, so without this the screen
		// loads and every figure is zero.
		if err := repairAIUsage(root, opts); err != nil {
			fmt.Printf("  ⚠ registering the AI usage table: %v\n", err)
		}
		// /llms.txt and /llms-full.txt, which an agent pointed at this service
		// reads before it calls anything. After the four-state repair, beside
		// whose eventBusStatus the handler is written.
		if err := repairLLMSFiles(root, opts); err != nil {
			fmt.Printf("  ⚠ mounting /llms.txt: %v\n", err)
		}
		// The notification claims table. After the framework files, which
		// deliver the model this registration names.
		if err := repairNotifyModel(root, opts); err != nil {
			fmt.Printf("  ⚠ registering the notification claims table: %v\n", err)
		}
		// The saga tables and the runner. After the framework files, which
		// deliver the engine these two lines reference.
		if err := repairSagaWiring(root, opts); err != nil {
			fmt.Printf("  ⚠ wiring the saga engine: %v\n", err)
		}
		// The bin's routes, for the same reason: routes.go is the developer's
		// file and an upgrade never rewrites it, so the handler written above
		// would serve nothing without this.
		if err := repairTrashRoutes(root, opts); err != nil {
			fmt.Printf("  ⚠ wiring the trash routes: %v\n", err)
		}
		// The port is bound before the database and the routes, so a port
		// already in use is the first thing printed rather than one line after
		// the route dump, and in development a previous build that should have
		// exited is asked for the port back.
		if err := repairDevServerListen(root, opts); err != nil {
			fmt.Printf("  ⚠ binding the port before startup: %v\n", err)
		}
		if err := repairAirKillSettings(root, opts); err != nil {
			fmt.Printf("  ⚠ updating the reload settings: %v\n", err)
		}
		// The libraries every API mounts. A project below the floor misses
		// security fixes; one above it is left alone.
		if raised, err := raiseFrameworkDeps(opts.APIRoot(root)); err != nil {
			fmt.Printf("  ⚠ %v\n", err)
		} else {
			for _, r := range raised {
				green.Printf("  ✓ Raised %s\n", r)
			}
		}
		// And the modules a framework-owned file imports but the project has
		// never required. An upgrade that writes internal/tracing and leaves
		// go.mod alone produces a project that does not compile.
		if added, err := addFrameworkRequires(opts.APIRoot(root)); err != nil {
			fmt.Printf("  ⚠ %v\n", err)
		} else {
			for _, a := range added {
				green.Printf("  ✓ Added %s\n", a)
			}
		}
		green.Printf("  ✓ Media pipeline updated\n")
		green.Printf("    Then run: cd apps/api && go mod tidy\n")
		updated += 3

		// API documentation (gin-docs — now configured in routes.go)
		green.Printf("  ✓ API documentation (gin-docs) configured in routes.go\n")
	}

	// --- A single's API ---
	//
	// A single keeps its Go code at the project root, so the block above, which
	// looks for apps/api, never runs for one. The mail repair anchors on text
	// Grit wrote and checks each step before the next, so it runs here too.
	if !hasAPI && opts.Architecture == ArchSingle && fileExists(filepath.Join(root, "main.go")) &&
		fileExists(filepath.Join(root, "internal", "config", "config.go")) {
		if err := repairMailDrivers(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the mail drivers: %v\n", err)
		}
		// The four pacing keys in .env.example. Separate from the mail
		// repair because that one returns early on an edited mailer.go and
		// this applies either way: internal/pace is delivered regardless.
		if err := repairOutboundPace(root, opts); err != nil {
			fmt.Printf("  ⚠ documenting the outbound pacing keys: %v\n", err)
		}
		if err := repairInfraHygiene(root, opts); err != nil {
			fmt.Printf("  ⚠ updating images, pnpm, seeds and MinIO: %v\n", err)
		}
		if err := repairFieldTypes(root, opts); err != nil {
			fmt.Printf("  ⚠ adding the field type checks: %v\n", err)
		}
		// The port is bound before the database and the routes, so a port
		// already in use is the first thing printed rather than one line after
		// the route dump, and in development a previous build that should have
		// exited is asked for the port back.
		if err := repairDevServerListen(root, opts); err != nil {
			fmt.Printf("  ⚠ binding the port before startup: %v\n", err)
		}
		if err := repairAirKillSettings(root, opts); err != nil {
			fmt.Printf("  ⚠ updating the reload settings: %v\n", err)
		}
	}

	// internal/dbchain: Apply on every connection, and the request id where
	// a GORM callback can read it.
	//
	// Outside both architecture blocks, and after them. Inside one it ran for
	// the other shape’s projects and no others, which is a repair that does
	// nothing and says nothing: it finds the API itself and no-ops when there
	// is none. After, because several repairs above also edit database.go and
	// this has to read the file they leave behind.
	if err := repairDBChain(root, opts); err != nil {
		fmt.Printf("  ⚠ wiring the database callback chain: %v\n", err)
	}

	// The GORM logger, which stops reporting the record-not-found a seeder
	// expects. Last of the database.go repairs and outside the architecture
	// blocks, for the same reason as the one above: it has to read the file
	// the others leave behind, and its anchor is one line none of them touch.
	if err := repairDBLogger(root, opts); err != nil {
		fmt.Printf("  ⚠ quietening the GORM logger: %v\n", err)
	}

	// The counter's first use, which could not survive concurrent callers: a
	// row-level SELECT FOR UPDATE locks nothing when the row does not exist
	// yet, so the first invoice of every new month failed for all but one
	// caller (grit#324).
	//
	// Its own pass, outside the architecture blocks, and a repair at all only
	// because internal/sequence/sequence.go is written ONCE, by the first
	// sequence a project generates, and skipped by every call after that. It
	// is not in writeFrameworkOwnedFiles either, so without this pass the fix
	// would have reached new projects only and every project carrying the bug
	// would have kept it.
	if err := repairSequenceRace(root, opts); err != nil {
		fmt.Printf("  ⚠ fixing the sequence counter's first use: %v\n", err)
	}

	// Every resource the stats dashboard knows about, registered with the
	// chart builder too (grit#348). The generator injected one of the two
	// files for three releases, so a generated resource had working stat tiles
	// and an Insights panel answering CHART_FAILED.
	//
	// Its own pass rather than a check folded into a repair that already edits
	// internal/services, because such a check runs behind that repair's gate
	// and the projects carrying this gap have run every earlier repair
	// already. Last of the services repairs: it reads what is in
	// resource_stats_dispatch.go, so anything that adds a case there should
	// have done so by now.
	if err := repairChartDispatch(root, opts); err != nil {
		fmt.Printf("  ⚠ registering generated resources with the chart builder: %v\n", err)
	}

	// --- Shared package ---
	if hasShared {
		spinner.Printf("  → Updating shared package config...\n")
		sharedFiles := map[string]string{
			filepath.Join(root, "packages", "shared", "package.json"):  sharedPackageJSON(opts),
			filepath.Join(root, "packages", "shared", "tsconfig.json"): sharedTSConfig(),
			// Generated, not edited: a frontend switching on a stale list of error
			// codes is the drift the catalogue exists to end.
			filepath.Join(root, "packages", "shared", "types", "errors.ts"): sharedErrorsTS(projectErrorCodes(root)),
			// The design tokens the admin's components are typed against.
			// apps/admin/components/auth is refreshed on every upgrade, and
			// without these two travelling with it a project ends up with
			// eight auth shells switching on an AuthLayout that still declares
			// three, and shells reading brand.proof from a config that has no
			// such field. Go compiles; pnpm type-check does not.
			filepath.Join(root, "packages", "shared", "themes.ts"): sharedThemes(),
			// brand.config.ts is the file a project is meant to edit, and that
			// is exactly why it is safe here: writeUpgradeFiles holds back
			// anything the manifest records as edited and names it. A rebranded
			// project is told this file is behind, which beats ten type errors
			// with nothing pointing at the cause.
			filepath.Join(root, "packages", "shared", "brand.config.ts"): sharedBrandConfig(opts),
		}
		n, err = writeUpgradeFiles(sharedFiles, uOpts.Force)
		if err != nil {
			return fmt.Errorf("updating shared files: %w", err)
		}
		updated += n
		// The Zod schemas a resource with formatted fields imports. Framework
		// files, delivered whole: field-formats.ts shipped zod 3 syntax
		// against the zod 4 pin, so a project holding the old copy does not
		// type-check (grit#213).
		if err := ensureSharedFieldFormats(filepath.Join(root, "packages", "shared")); err != nil {
			return fmt.Errorf("adding the field format schemas: %w", err)
		}
		// And the script that would have caught it. Separate from the
		// package.json above because that one is held back when a project has
		// edited it, which is most projects, and this is one line they cannot
		// know to add.
		if err := addSharedTypeCheckScript(root); err != nil {
			fmt.Printf("  ⚠ adding the shared type-check script: %v\n", err)
		}
	}

	// --- The web app's section layouts (v3.237.0) ---
	//
	// Before the files are written, because the new map has the landing page and
	// the blog under app/(marketing) and the old one has them at the app root.
	// Writing both leaves two pages resolving to "/", which Next refuses to build.
	if hasWeb && opts.Frontend != FrontendTanStack {
		migrateWebRouteGroups(root, spinner, green, cyan)
	}
	if opts.ShouldEmbedAdmin() || opts.ShouldEmbedAdminInSPA() {
		retireAdminURLEnv(root, green)
	}

	// --- Web app (landing page — always safe to fully regenerate) ---
	if hasWeb && opts.Frontend == FrontendTanStack {
		skipViteApp("web")
	} else if hasWeb {
		spinner.Printf("  → Updating web app (landing page)...\n")
		if adoptNextTSConfig(filepath.Join(root, "apps", "web"), webFileMap(root, opts)) > 0 {
			green.Printf("  ✓ web tsconfig.json differed only by Next.js's own rewrite and is Grit's again\n")
		}
		if adopted := adoptI18nWired(filepath.Join(root, "apps", "web"), webFileMap(root, opts)); adopted > 0 {
			green.Printf("  ✓ %d web file(s) differed only by Grit's i18n wiring and are Grit's again\n", adopted)
		}
		if err := writeWebFiles(root, opts); err != nil {
			return fmt.Errorf("updating web files: %w", err)
		}
		green.Printf("  ✓ Web app updated\n")
		updated += 9
	}

	// --- A single's frontend ---
	//
	// The block above asks whether apps/web exists, which a single does not
	// have: its frontend IS the project root. A --single --next project
	// therefore took every web fix on the day it was created and none since.
	// The Vite single is covered by the SPA block further down, which rewrites
	// its navbar and routes; this is the Next one, which was covered nowhere.
	if opts.SingleUsesNext() && dirExists(filepath.Join(webAppRoot(root, opts), "app")) {
		spinner.Printf("  → Updating the frontend...\n")
		if err := writeWebFiles(root, opts); err != nil {
			return fmt.Errorf("updating the single's frontend: %w", err)
		}
		green.Printf("  ✓ Frontend updated\n")
		updated += 9
	}

	// --- The admin panel inside the web app (a double) ---
	//
	// A web app and no admin app is a double, and before v3.235.0 that meant no
	// admin panel at all: the link was in the navbar and nothing was behind it. The
	// panel is framework-owned, so upgrade delivers it, and the manifest guard
	// reports a file somebody edited rather than overwriting it.
	// Not when that web app is a Vite app: its panel is written by the section
	// below, and writing this one first put 157 files on disk for the next
	// step to delete.
	if hasWeb && !hasAdmin && !opts.ShouldEmbedAdminInSPA() {
		spinner.Printf("  → Adding the admin panel to the web app at /admin...\n")
		embedded := map[string]string{}
		webHost := filepath.Join(root, "apps", "web")
		for path, body := range embeddedAdminFileMap(root, opts) {
			// Resource definitions, their pages and the registry are the reader's
			// once they exist. Writing the template over the registry dropped every
			// resource grit generate had registered.
			if fileExists(path) && isUserOwnedEmbeddedAdminFile(webHost, path) {
				continue
			}
			embedded[path] = body
		}
		n, err := writeUpgradeFiles(embedded, uOpts.Force)
		if err != nil {
			return fmt.Errorf("adding the embedded admin panel: %w", err)
		}
		for _, write := range adminExtraWriters {
			if err := write(root, opts); err != nil {
				return fmt.Errorf("adding the embedded admin panel's widgets: %w", err)
			}
		}
		if n > 0 {
			green.Printf("  ✓ Admin panel available at /admin/dashboard (%d files)\n", n)
		}
		updated += n

		// A web package.json the developer has edited is left alone above, so it
		// never receives a dependency a newer panel imports: the phone and country
		// inputs brought two, and the build then fails on an unresolved import.
		// Add only the entries that are missing, matched by package name, and
		// leave every version the developer chose exactly as it is.
		if ok, err := insertMissingAfter(filepath.Join(webHost, "package.json"), `"dependencies": {`, embeddedWebDependencyLines(opts)); err != nil {
			return fmt.Errorf("adding the admin panel's dependencies to apps/web/package.json: %w", err)
		} else if ok {
			green.Printf("  ✓ apps/web/package.json: added the admin panel's missing dependencies (run pnpm install)\n")
		}
	}

	// --- The admin panel inside the SPA (a single) ---
	//
	// Same deal as the double above: one binary, one SPA, and before v3.236.0 no
	// panel. The screens and the mirrored shared package are framework-owned and
	// written from the templates; the SPA's dependencies, aliases and dev proxy
	// are not, so those are edited in place and only where an entry is missing.
	if host := spaHostRoot(root, opts); opts.ShouldEmbedAdminInSPA() && dirExists(filepath.Join(host, "src")) {
		spinner.Printf("  → Adding the admin panel to the SPA at /admin...\n")
		// Before the files are written: the root route stops drawing the site's
		// chrome in this version, so the public pages have to be in the section
		// whose layout draws it, or an upgraded project loses its navbar.
		migrateSPARouteSections(host, spinner, green)
		// And a Vite web app scaffolded before v3.239.0 carries a Next.js panel it
		// could never compile.
		removeNextPanelFromViteApp(root, opts, green)

		embedded := embeddedSingleAdminFileMap(root, opts)
		spaSrc := filepath.Join(host, "src")
		for path := range embedded {
			if fileExists(path) && isUserOwnedEmbeddedAdminFile(spaSrc, path) {
				delete(embedded, path)
			}
		}
		if opts.Architecture == ArchSingle {
			// Only a single mirrors the shared package: a monorepo has it as a
			// workspace package already.
			for path, body := range singleSharedMirrorFiles(root, opts) {
				embedded[path] = body
			}
		}
		// The root route decides whether a page gets the site's navbar, and the
		// panel's screens must not.
		embedded[filepath.Join(host, "src", "routes", "__root.tsx")] = webTanStackRootRoute(opts)
		// The public site's layout, which is what draws the navbar and footer now.
		embedded[filepath.Join(host, "src", "routes", "_site.tsx")] = singleSiteLayoutRoute()
		// The navbar, for the link to the panel.
		embedded[filepath.Join(host, "src", "components", "navbar.tsx")] = adminHref(viteHostNavbar(opts), opts)
		n, err := writeUpgradeFiles(embedded, uOpts.Force)
		if err != nil {
			return fmt.Errorf("adding the admin panel to the SPA: %w", err)
		}
		for _, write := range adminExtraWriters {
			if err := write(root, opts); err != nil {
				return fmt.Errorf("adding the admin panel's widgets: %w", err)
			}
		}
		wired, err := ensureSPAAdminWiring(host, opts)
		if err != nil {
			return fmt.Errorf("wiring the SPA for the admin panel: %w", err)
		}
		for _, f := range wired {
			green.Printf("  ✓ %s now knows about the panel\n", f)
		}
		if n > 0 {
			green.Printf("  ✓ Admin panel available at /admin/dashboard (%d files)\n", n)
			cyan.Printf("    Run pnpm install in frontend/ for the panel's dependencies.\n")
		}
		updated += n
	}

	// --- Admin panel (generic components only — preserves resource definitions) ---
	if hasAdmin && opts.Frontend == FrontendTanStack {
		skipViteApp("admin")
	} else if hasAdmin {
		// Before anything is written: resources moved from resources/<name>.ts
		// to resources/<name>/<name>.ts in v3.143.0. Writing users/users.ts into
		// a project still holding a flat users.ts would leave two definitions and
		// a registry importing the stale one.
		migrateResourceFolders(root, spinner, green)
		spinner.Printf("  → Updating admin panel components...\n")
		n, err := upgradeAdminFiles(root, opts, uOpts)
		if err != nil {
			return fmt.Errorf("updating admin files: %w", err)
		}
		updated += n
	}

	// The stored theme is applied before the first paint instead of in an
	// effect, and the second theme system the navbar used is removed.
	if err := repairThemeFlash(root, opts); err != nil {
		fmt.Printf("  ⚠ applying the admin theme before first paint: %v\n", err)
	}

	// The public share page reads its share on the server.
	if err := repairPublicFormPage(root, opts); err != nil {
		fmt.Printf("  ⚠ moving the public form's fetch to the server: %v\n", err)
	}

	// Registry entries an earlier upgrade dropped from a panel inside the web app
	// or SPA, now that upgrade leaves the registry alone.
	if restored, err := restoreResourceRegistrations(root, opts); err != nil {
		fmt.Printf("  ⚠ restoring admin resource registrations: %v\n", err)
	} else if len(restored) > 0 {
		green.Printf("  ✓ Registered %d admin resource(s) an earlier upgrade had dropped: %s\n", len(restored), strings.Join(restored, ", "))
	}

	// Model types and profile schemas the admin imports from the shared package,
	// the blog on its resource definition, one rich text editor on Tiptap 3, and
	// one page header. After the panel is written, not with the API repairs:
	// the package.json raised to Tiptap 3 may be one the panel's writer replaced.
	if err := repairAdminScreens(root, opts); err != nil {
		fmt.Printf("  ⚠ updating the admin's shared types, blog pages and editor: %v\n", err)
	}

	// Admin files nothing imports any more: the old sidebar and view modal, the
	// widgets only three dashboard styles use, and an embedded panel's second
	// realtime client. After the panel is written, so an import the new files
	// make is seen before anything is removed.
	if err := pruneDeadFrontendFiles(root); err != nil {
		fmt.Printf("  ⚠ removing admin files nothing imports: %v\n", err)
	}

	// Biome in place of ESLint and Prettier. After the apps are written, and
	// outside the API block, because a single has no apps/api and its frontend
	// is the one to change.
	if err := repairLintTooling(root, opts, lintBefore); err != nil {
		fmt.Printf("  ⚠ moving lint and format to Biome: %v\n", err)
	}

	// The dev scripts: stop deleting .next on every start, and stop opting out
	// of Turbopack. 6.5x on time to a rendered page, measured. Runs after the
	// app files are written, because an unedited package.json is rewritten
	// whole from the template above and this must see the result.
	if err := repairDevScripts(root, opts); err != nil {
		fmt.Printf("  ⚠ repairing the dev scripts: %v\n", err)
	}

	// --- shadcn config for every frontend ---
	//
	// Created when missing, never overwritten. Without it,
	// "npx shadcn@latest add https://ui.gritframework.dev/r/<block>.json"
	// abandons the install and starts an interactive setup instead, asking a
	// project that already knows all the answers to answer them again.
	//
	// Its own step rather than part of the app file maps because there is no
	// upgrade path for apps/web at all: this is a config file, so creating a
	// missing one is safe in a way that rewriting a page never is.
	updated += ensureShadcnConfigs(root, spinner, green)

	// --- brand.css for every frontend ---
	//
	// Created when missing, never overwritten, and never recorded in the
	// manifest. A project that has had its colours in globals.css until now
	// gets somewhere to move them to; one that already has the file is left
	// entirely alone.
	if made := writeBrandCSS(root, opts); made > 0 {
		green.Printf("  ✓ brand.css for %d app(s): empty, and yours. Grit never writes it again\n", made)
		updated += made
	}

	// --- .env.cloud.example ---
	//
	// The README has told people to "cp .env.cloud.example .env" since the
	// cloud path was written, and no project had the file: it was built by a
	// function nothing called. Created when missing, never overwritten, and it
	// holds no secrets, so it is safe to write into a project that is running.
	if wrote, err := createIfMissing(filepath.Join(root, ".env.cloud.example"), envCloudExampleFile(opts)); err == nil && wrote {
		green.Println("  ✓ .env.cloud.example, which the README has always told you to copy")
		updated++
	}
	// Separately, and every time: the file only does anything if the layout
	// imports it, and the layout is framework-owned, so a project that has
	// edited its own gets the file and not the line.
	if wired := ensureBrandCSSImport(root); wired > 0 {
		green.Printf("  ✓ brand.css is imported by %d app(s)\n", wired)
		updated += wired
	}

	// --- Docs ---
	if hasDocs {
		spinner.Printf("  → Updating documentation...\n")
		if err := writeDocsFiles(root, opts); err != nil {
			return fmt.Errorf("updating docs files: %w", err)
		}
		green.Printf("  ✓ Documentation updated\n")
		updated += 15
	}

	// --- Docker ---
	//
	// writeDockerFiles was called from the two scaffold entry points and from
	// nowhere else, so every fix written into a Dockerfile template reached
	// new projects only and an existing one kept what it was scaffolded with.
	// It took somebody attempting a production deploy to find out (grit#216).
	spinner.Printf("  → Updating Docker files...\n")
	if n, err := upgradeDockerFiles(root, opts, uOpts.Force); err != nil {
		fmt.Printf("  ⚠ %v\n", err)
	} else if n > 0 {
		green.Printf("  ✓ Docker files updated\n")
		updated += n
	}

	// --- Desktop (if exists) ---
	//
	// It had none. The desktop client took targeted repairs and never the file
	// map, so every fix written into its templates reached new projects only:
	// an existing one kept whatever it was scaffolded with, for as many
	// releases as it took somebody to notice. The Expo app below is the shape
	// this follows.
	if hasDesktop {
		spinner.Printf("  → Updating desktop app...\n")
		if err := writeDesktopClientFiles(root, opts); err != nil {
			return fmt.Errorf("updating desktop files: %w", err)
		}
		green.Printf("  ✓ Desktop app updated\n")
		updated += 10
	}

	// --- Expo (if exists) ---
	if hasExpo {
		spinner.Printf("  → Updating Expo app...\n")
		opts.IncludeExpo = true
		if err := writeExpoFiles(root, opts); err != nil {
			return fmt.Errorf("updating Expo files: %w", err)
		}
		green.Printf("  ✓ Expo app updated\n")
		updated += 10
	}

	// --- React version pin ---
	// After every package.json has been rewritten: react and react-dom must be
	// the same exact version (React 19 hard-errors otherwise), and with the
	// Expo app in the project every frontend takes Expo's, so the monorepo
	// holds one React. Run earlier, the web and admin package.json written
	// afterwards put 19.2.7 back; run after the manifest is saved, the pin
	// read as the user's edit and the next upgrade left those files alone.
	pinReactVersions(root, spinner)

	written, skipped, unowned, deletedFiles := stopGuardFull()
	if saveErr := release(); saveErr != nil {
		spinner.Printf("  Could not write .grit/manifest.json: %v\n", saveErr)
	}
	// An i18n project had next-intl wired into files this upgrade may just have
	// replaced with the plain templates. Wiring is idempotent, so it is simply
	// done again, which also mounts the switcher and replaces one from before
	// v3.222.0 that never compiled.
	if hadI18n {
		if _, err := AddI18n(root, false); err != nil {
			fmt.Printf("  ⚠ Re-applying i18n: %v\n", err)
		} else {
			fmt.Println("  ✓ i18n wiring re-applied")
		}
	}

	// After every writer that touches .gitignore, which is why it is here
	// rather than with the repair that needs it.
	if err := ignoreQueryLog(root); err != nil {
		fmt.Printf("  ⚠ keeping the recorded query log out of git: %v\n", err)
	}

	finished = true
	_ = updated // superseded by the guard's count, which counts actual writes

	// Record the version in grit.json, which is where people look for it.
	// Never fatal: the upgrade itself has already happened, and failing here
	// over a label would be the wrong trade.
	if err := stampProjectVersion(root, uOpts.Version); err != nil {
		spinner.Printf("  Could not update grit.json: %v\n", err)
	}

	// The frontends' build caches describe the routes as they were a moment ago.
	if cleared := clearFrontendBuildCaches(root); len(cleared) > 0 {
		green.Printf("  ✓ Cleared %s, stale now the routes have changed\n",
			plural(len(cleared), "1 build cache", fmt.Sprintf("%d build caches", len(cleared))))
	}

	fmt.Println()
	green.Printf("  ✓ Upgrade complete. Updated %d files.\n", written)

	// Said every time, because the cache above cannot be removed while a dev
	// server holds it open, which is exactly when it matters.
	cyan.Printf("  Restart any dev server that was running: it compiled the routes as they were.\n")

	// A file Grit has no record of writing is not a file you edited, so it
	// does not belong under that heading. This is the half of grit#125 that
	// destroyed work: an Expo app copied in from another project has no
	// records at all, so every file in it was written through in silence.
	if len(unowned) > 0 {
		fmt.Println()
		yellow := color.New(color.FgHiYellow)
		yellow.Printf("  ⚠ Left alone, because Grit has no record of writing %s and %s differ%s\n",
			plural(len(unowned), "this file", "these files"),
			plural(len(unowned), "it", "they"),
			plural(len(unowned), "s:", ":"))
		for _, s := range unowned {
			fmt.Printf("      %s\n", s.Rel)
		}
		fmt.Println()
		cyan.Println("    These are yours as far as the manifest is concerned: copied in,")
		cyan.Println("    written by hand, or added by a command that did not record them.")
		if uOpts.ShowDiff {
			for _, s := range unowned {
				cyan.Printf("  ── %s ──\n", s.Rel)
				fmt.Println(diffIndent(s.Diff()))
			}
		} else {
			cyan.Println("    grit upgrade --diff     # see what the new version would write")
		}
		cyan.Println("    grit upgrade --force    # take the new version and lose what is there")
	}

	// And a file the project deleted stays deleted. Writing it back overrules
	// a decision without saying so, which is how six deleted Expo screens
	// came back on every upgrade (grit#125).
	if len(deletedFiles) > 0 {
		fmt.Println()
		yellow := color.New(color.FgHiYellow)
		yellow.Printf("  ⚠ Not put back, because Grit wrote %s and %s been deleted since:\n",
			plural(len(deletedFiles), "this file", "these files"),
			plural(len(deletedFiles), "it has", "they have"))
		for _, rel := range deletedFiles {
			fmt.Printf("      %s\n", rel)
		}
		fmt.Println()
		cyan.Println("    grit upgrade --force    # write them back")
	}

	if len(skipped) > 0 {
		fmt.Println()
		yellow := color.New(color.FgHiYellow)
		yellow.Printf("  ⚠ Left alone, because you have edited %s since Grit wrote %s:\n",
			plural(len(skipped), "this file", "these files"),
			plural(len(skipped), "it", "them"))
		for _, s := range skipped {
			fmt.Printf("      %s\n", s.Rel)
		}
		fmt.Println()
		if uOpts.ShowDiff {
			for _, s := range skipped {
				cyan.Printf("  ── %s ──\n", s.Rel)
				fmt.Println(diffIndent(s.Diff()))
			}
		} else {
			cyan.Println("    grit upgrade --diff     # see what the new version would change")
		}
		cyan.Println("    grit upgrade --force    # take the new version and lose your edits")
	}

	// The runbook. Offered rather than written by default: a file appearing
	// at the project root uninvited is noise, and most upgrades leave
	// nothing outstanding.
	if uOpts.Plan {
		path, err := writeUpgradePlan(root, previousVersion, uOpts.Version, skipped, written)
		if err != nil {
			spinner.Printf("  Could not write the plan: %v\n", err)
		} else {
			fmt.Println()
			green.Printf("  ✓ %s\n", filepath.Base(path))
			cyan.Println("    Hand it to a coding agent, or read it yourself: it is the part")
			cyan.Println("    of this upgrade that needs judgment about code you wrote.")
		}
	} else if len(skipped) > 0 {
		cyan.Println("    grit upgrade --plan     # write a runbook for finishing these")
	}

	cyan.Println("  Next steps:")
	// Then this, because without it nothing else works. An upgrade adds the
	// modules the new framework files import to go.mod, and go.sum is left
	// behind: the next command is `grit migrate` and it fails with "missing
	// go.sum entry". This was printed mid-run, a few hundred lines up, where
	// it scrolled past.
	// The build check at the very end runs `go mod tidy` itself, and says so
	// when it could not. This line is for the case where there is no API to
	// check at all, so nothing else will mention go.sum.
	if dirExists(opts.APIRoot(root)) && !dirExists(filepath.Join(opts.APIRoot(root), "internal", "routes")) {
		cyan.Printf("    cd %s && go mod tidy    # go.sum, for the modules this upgrade added\n",
			apiRelPath(root, opts))
	}
	if hasWeb || hasAdmin {
		cyan.Println("    pnpm install    # Install any new dependencies")
		cyan.Println("    pnpm dev        # Restart development servers")
	}
	fmt.Println()

	// The access table is NOT written here. It is read out of the route files,
	// and three steps that add routes run after this function returns: the
	// money repair, which adds the grid's bulk-create and bulk-edit routes, the
	// write-checks repair, and the plugin update, which rewrites routes.go
	// outright. Written here it recorded 219 routes for a project that has 225,
	// and that table is what the routes screen reads and what grit add scout
	// hands the scanner, so those routes were invisible to both. See
	// RegenerateAccessTable, called from the command after the last write
	// (review 2.5).

	spinner.Println("  Note: Resource definitions and API code were preserved.")
	spinner.Println("  Run 'grit sync' to regenerate TypeScript types from Go models.")
	fmt.Println()

	// The build check is NOT here. It belongs after the last thing that
	// writes code, and that is the plugin update, which the cobra command
	// runs once this function has returned. ReportBuild is exported for it.
	return nil
}

// plural picks a word based on a count, so the summary reads as English rather
// than as "1 file(s)".
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// diffIndent pads a unified diff so it lines up with the rest of the CLI
// output without disturbing the leading +/- that makes it readable.
func diffIndent(diff string) string {
	lines := strings.Split(strings.TrimRight(diff, "\n"), "\n")
	for i, line := range lines {
		lines[i] = "  " + line
	}
	return strings.Join(lines, "\n")
}

// migrateResourceFolders gives every resource its own folder, for both the
// Next.js and the Vite admin. A failure is a warning rather than a stopped
// upgrade, because the rest of it is still worth having.
func migrateResourceFolders(root string, spinner, green *color.Color) {
	for _, rel := range [][]string{
		{"apps", "admin", "resources"},
		{"apps", "admin", "src", "resources"},
	} {
		dir := filepath.Join(append([]string{root}, rel...)...)
		if !dirExists(dir) {
			continue
		}
		moved, err := MigrateResourceLayout(dir)
		if err != nil {
			spinner.Printf("  Could not reorganise %s: %v\n", filepath.Join(rel...), err)
			continue
		}
		if moved > 0 {
			green.Printf("  Moved %d resource(s) into their own folders\n", moved)
		}
	}
}

// upgradeAdminFiles regenerates admin panel generic files while preserving
// user-created resource definitions and pages.
// apiRelPath is where the Go API lives, as a person would type it: apps/api in
// a triple or double, the project root itself in a single.
func apiRelPath(root string, opts Options) string {
	rel, err := filepath.Rel(root, opts.APIRoot(root))
	if err != nil || rel == "." {
		return "."
	}
	return filepath.ToSlash(rel)
}

func upgradeAdminFiles(root string, opts Options, uOpts UpgradeOptions) (int, error) {
	adminRoot := filepath.Join(root, "apps", "admin")
	green := color.New(color.FgHiGreen)

	// One list, shared with the scaffold. Keeping a second copy here is what
	// left 59 files unreachable by upgrade, including a page that shipped
	// broken: the fix went out, and upgrade had no idea the file existed.
	//
	// Everything framework-owned is refreshed. Two things protect the reader's
	// work. The manifest guard at writeFile refuses to overwrite a file whose
	// contents are not exactly what Grit last wrote there, so local edits
	// survive whatever is in this map. And userOwnedAdminFiles below excludes
	// the handful of files a person is *expected* to edit, so they are not even
	// offered as conflicts on every upgrade.
	files := map[string]string{}
	for path, body := range adminFileMap(root, opts) {
		if isUserOwnedAdminFile(adminRoot, path) {
			continue
		}
		files[path] = body
	}

	// Read before the rewrite: package.json is refreshed below, and a pristine
	// one loses next-intl until i18n is wired again at the end of the upgrade.
	keepI18n := fileContains(filepath.Join(adminRoot, "package.json"), `"next-intl"`)
	if adoptNextTSConfig(adminRoot, files) > 0 {
		green.Printf("  ✓ admin tsconfig.json differed only by Next.js's own rewrite and is Grit's again\n")
	}
	if adopted := adoptI18nWired(adminRoot, files); adopted > 0 {
		green.Printf("  ✓ %d admin file(s) differed only by Grit's i18n wiring and are Grit's again\n", adopted)
	}

	n, err := writeUpgradeFiles(files, uOpts.Force)
	if err != nil {
		return 0, err
	}

	// The dashboard widgets and chart builder are written by writers of their
	// own rather than the map above, and upgrade used to run neither, so a fix
	// to them reached new projects only: v3.222.0's stat cards still asked by
	// the admin slug in every project that upgraded to it. The same list the
	// scaffold runs, so the two cannot drift apart again.
	for _, write := range adminExtraWriters {
		if err := write(root, opts); err != nil {
			return n, err
		}
	}

	// resources/users.ts now imports ./users.custom, so the overlay has to be
	// there or the admin will not compile after an upgrade. createIfMissing,
	// never write: the whole promise of that file is that it is never
	// overwritten, and an upgrade is exactly when someone would lose work.
	created, err := createIfMissing(
		filepath.Join(adminRoot, "resources", "users", "users.custom.tsx"),
		AdminResourceCustomStub("User", "User"),
	)
	if err != nil {
		return n, err
	}
	if created {
		n++
	}

	n += pruneAdminStrays(adminRoot)
	if !keepI18n {
		n += pruneUnwiredI18n(adminRoot)
	}

	// The variants editor, where the add-on is installed. It is written by
	// `grit add variants` and was never refreshed, so a fix to the matrix or
	// the option library reached new installations only.
	if n := refreshVariantsAdmin(root, opts); n > 0 {
		green.Printf("  ✓ Variants editor updated (%d files)\n", n)
	}
	green.Printf("  ✓ Admin panel updated (%d files)\n", n)
	return n, nil
}

// Files earlier upgrades wrote to paths the scaffold does not use.
//
// The admin components were renamed to kebab-case a long time ago, but this
// command's path list was not, so every `grit upgrade` since has written
// components/tables/DataTable.tsx next to the real data-table.tsx and left it
// there. Nothing imported them. The visible symptom was the opposite of an
// error: upgrade reported dozens of files updated while the components the app
// actually renders were never touched, so no fix shipped in one ever arrived.
//
// They are safe to delete precisely because nothing ever imported them — but
// only when the real file is present, so a half-finished rename cannot take the
// last copy with it.
var adminStrayFiles = map[string]string{
	"components/tables/DataTable.tsx":           "components/tables/data-table.tsx",
	"components/tables/ColumnHeader.tsx":        "components/tables/column-header.tsx",
	"components/tables/CellRenderers.tsx":       "components/tables/cell-renderers.tsx",
	"components/tables/TableFilters.tsx":        "components/tables/table-filters.tsx",
	"components/tables/TableToolbar.tsx":        "components/tables/table-toolbar.tsx",
	"components/tables/TablePagination.tsx":     "components/tables/table-pagination.tsx",
	"components/tables/Skeleton.tsx":            "components/tables/table-skeleton.tsx",
	"components/tables/EmptyState.tsx":          "components/tables/table-empty-state.tsx",
	"components/tables/Formatters.ts":           "lib/formatters.ts",
	"components/forms/FormBuilder.tsx":          "components/forms/form-builder.tsx",
	"components/forms/FormModal.tsx":            "components/forms/form-modal.tsx",
	"components/forms/fields/TextField.tsx":     "components/forms/fields/text-field.tsx",
	"components/forms/fields/TextAreaField.tsx": "components/forms/fields/textarea-field.tsx",
	"components/forms/fields/NumberField.tsx":   "components/forms/fields/number-field.tsx",
	"components/forms/fields/SelectField.tsx":   "components/forms/fields/select-field.tsx",
	"components/forms/fields/DateField.tsx":     "components/forms/fields/date-field.tsx",
	"components/forms/fields/ToggleField.tsx":   "components/forms/fields/toggle-field.tsx",
	"components/forms/fields/CheckboxField.tsx": "components/forms/fields/checkbox-field.tsx",
	"components/forms/fields/RadioField.tsx":    "components/forms/fields/radio-field.tsx",
	"components/layout/AdminLayout.tsx":         "components/layout/admin-layout.tsx",
	"components/layout/Sidebar.tsx":             "components/layout/sidebar.tsx",
	"components/layout/Navbar.tsx":              "components/layout/navbar.tsx",
	"components/layout/ThemeProvider.tsx":       "components/shared/theme-provider.tsx",
	"components/shared/Providers.tsx":           "components/shared/providers.tsx",
	"components/widgets/StatsCard.tsx":          "components/widgets/stats-card.tsx",
	"components/widgets/ChartWidget.tsx":        "components/widgets/chart-widget.tsx",
	"components/widgets/ActivityWidget.tsx":     "components/widgets/activity-widget.tsx",
	"components/widgets/WidgetGrid.tsx":         "components/widgets/widget-grid.tsx",
	"components/resource/ResourcePage.tsx":      "components/resource/resource-page.tsx",
	"resources/registry.ts":                     "resources/index.ts",
	"postcss.config.mjs":                        "postcss.config.js",
}

// i18n files the scaffold used to write without the dependency that makes them
// compile. `grit add i18n` writes the same six files AND adds next-intl, wraps
// the layout and registers the plugin — and it skips files that already exist,
// so these copies did not merely fail to type-check, they blocked the command
// that would have fixed them. Removed only when next-intl is absent, which is
// exactly the case where they cannot be doing anything useful.
func pruneUnwiredI18n(adminRoot string) int {
	pkg, err := os.ReadFile(filepath.Join(adminRoot, "package.json"))
	if err != nil || strings.Contains(string(pkg), `"next-intl"`) {
		return 0
	}
	removed := 0
	for _, dead := range []string{
		"i18n/request.ts",
		"lib/locale.ts",
		"components/language-switcher.tsx",
		"messages/en.json",
		"messages/fr.json",
		"messages/sw.json",
	} {
		path := filepath.Join(adminRoot, filepath.FromSlash(dead))
		if err := os.Remove(path); err == nil {
			// Forget it too: a recorded file that is absent reads as one the
			// project deleted, and the guard will not re-create it.
			manifest.Drop(path)
			removed++
		}
	}
	if removed > 0 {
		fmt.Printf("  ✓ Removed %d unwired i18n file(s): run `grit add i18n` to set it up properly\n", removed)
	}
	return removed
}

// existsExact reports whether path exists with exactly this spelling.
//
// os.Stat is not good enough here. Windows and macOS match file names without
// regard to case, so Stat("providers.tsx") happily returns the entry for
// "Providers.tsx" — and a prune that trusts it deletes the only copy while
// believing it kept one. Reading the directory and comparing names byte for
// byte is the only answer that means the same thing on every platform.
func existsExact(path string) bool {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return false
	}
	want := filepath.Base(path)
	for _, e := range entries {
		if e.Name() == want {
			return true
		}
	}
	return false
}

func pruneAdminStrays(adminRoot string) int {
	removed := 0
	for stray, real := range adminStrayFiles {
		// Pairs that differ only in case (Providers.tsx / providers.tsx) need
		// no special handling once existsExact is doing the looking: on a
		// case-insensitive filesystem only one of the two spellings is really
		// there, so the "is the real one present?" check below fails and the
		// single copy survives. On a case-sensitive one both exist and the
		// stray is genuinely a stray.
		strayPath := filepath.Join(adminRoot, filepath.FromSlash(stray))
		if !existsExact(strayPath) {
			continue
		}
		if !existsExact(filepath.Join(adminRoot, filepath.FromSlash(real))) {
			continue // the real one is missing — leave the copy alone
		}
		if err := os.Remove(strayPath); err == nil {
			manifest.Drop(strayPath)
			removed++
		}
	}
	if removed > 0 {
		fmt.Printf("  ✓ Removed %d stale duplicate component file(s) from earlier upgrades\n", removed)
	}
	return removed
}

// migrateSPARouteSections moves a single project's public pages under _site.
//
// The same change the Next.js web app gets in migrateWebRouteGroups, in the
// dialect TanStack speaks: a pathless layout route rather than a route group.
// The files are moved, so local edits survive, and the id each one declares is
// rewritten because TanStack checks that it equals the file's path.
func migrateSPARouteSections(host string, spinner, green *color.Color) {
	routes := filepath.Join(host, "src", "routes")
	site := filepath.Join(routes, "_site")
	if !dirExists(routes) || fileExists(filepath.Join(site, "index.tsx")) {
		return // not a single project, or already migrated
	}

	moved := 0
	for _, m := range [][2]string{
		{filepath.Join(routes, "index.tsx"), filepath.Join(site, "index.tsx")},
		{filepath.Join(routes, "blog"), filepath.Join(site, "blog")},
	} {
		if _, err := os.Stat(m[0]); err != nil {
			continue
		}
		if _, err := os.Stat(m[1]); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(m[1]), 0o755); err != nil {
			continue
		}
		if err := os.Rename(m[0], m[1]); err == nil {
			moved++
		}
	}
	if moved == 0 {
		return
	}

	// Every file that moved now declares an id one segment short of its path.
	_ = filepath.Walk(site, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".tsx") {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		fixed := siteRouteID(string(body))
		if fixed != string(body) {
			_ = os.WriteFile(path, []byte(fixed), 0o644)
		}
		return nil
	})

	spinner.Printf("  → Moving the public pages into routes/_site...\n")
	green.Printf("  ✓ The site layout is _site.tsx now, so /admin and /account keep their own\n")
}

// removeNextPanelFromViteApp deletes a panel that was written in the wrong dialect.
//
// Before v3.239.0, `grit new x --double --vite` wrote the Next.js panel: route
// files under apps/web/app/admin and components under apps/web/admin-panel,
// importing next/link. A Vite app has no app directory to route and cannot
// resolve next/link, so none of it ever ran, and leaving it in place would put a
// second copy of every screen beside the one that works.
func removeNextPanelFromViteApp(root string, opts Options, green *color.Color) {
	if opts.Architecture == ArchSingle {
		return
	}
	removed := 0
	for _, dead := range []string{
		filepath.Join(webAppRoot(root, opts), "app", "admin"),
		filepath.Join(webAppRoot(root, opts), "admin-panel"),
	} {
		if _, err := os.Stat(dead); err != nil {
			continue
		}
		if err := os.RemoveAll(dead); err == nil {
			manifest.DropTree(dead)
			removed++
		}
	}
	if removed > 0 {
		green.Printf("  ✓ Removed the Next.js panel this Vite app could not compile\n")
	}
}

// retireAdminURLEnv comments out a NEXT_PUBLIC_ADMIN_URL this project should not
// have.
//
// The navbar reads that variable and falls back to a value the scaffold compiles
// in: the admin app's port in a triple, /admin/dashboard where the panel is
// inside the app. v3.235.0 got the fallback right and left .env alone, and .env
// set the variable to localhost:3001 in every project ever scaffolded, so the
// link still pointed at a port with nothing behind it.
//
// Only the exact line the scaffold wrote is touched. A value somebody chose is
// theirs, even if it looks wrong from here.
func retireAdminURLEnv(root string, green *color.Color) {
	const stale = "NEXT_PUBLIC_ADMIN_URL=http://localhost:3001"
	replacement := "# The admin panel is part of this app, so the link to it is a path the app\n" +
		"# already knows. Set this only if you move the panel to its own origin.\n" +
		"# NEXT_PUBLIC_ADMIN_URL="

	for _, name := range []string{".env", ".env.example"} {
		path := filepath.Join(root, name)
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), stale) {
			continue
		}
		out := strings.Replace(string(data), stale, replacement, 1)
		if err := os.WriteFile(path, []byte(out), 0o644); err == nil {
			green.Printf("  ✓ %s no longer points the Admin link at localhost:3001\n", name)
		}
	}
}

// migrateWebRouteGroups moves a web app from one layout for everything to one
// layout per section.
//
// The old shape wrapped every page in the marketing navbar and footer from the
// root layout, and a client component took them away again for a list of path
// prefixes. The list never knew about /admin, so the admin panel rendered inside
// the site's chrome. The new shape puts the public pages in a route group whose
// layout draws that chrome, which changes no URL and cannot go stale.
//
// The framework's own pages are moved, not rewritten, so local edits survive. A
// page the project added itself stays where it is: only its author knows whether
// it is a public page, and it is named rather than guessed at.
func migrateWebRouteGroups(root string, spinner, green, cyan *color.Color) {
	app := filepath.Join(root, "apps", "web", "app")
	marketing := filepath.Join(app, "(marketing)")
	if !dirExists(app) || fileExists(filepath.Join(marketing, "page.tsx")) {
		return // never scaffolded, or already migrated
	}

	moves := [][2]string{
		{filepath.Join(app, "page.tsx"), filepath.Join(marketing, "page.tsx")},
		{filepath.Join(app, "blog"), filepath.Join(marketing, "blog")},
	}
	moved := 0
	for _, m := range moves {
		if _, err := os.Stat(m[0]); err != nil {
			continue
		}
		if _, err := os.Stat(m[1]); err == nil {
			continue // something is already there; leave both alone
		}
		if err := os.MkdirAll(filepath.Dir(m[1]), 0o755); err != nil {
			continue
		}
		if err := os.Rename(m[0], m[1]); err == nil {
			moved++
		}
	}
	if moved == 0 {
		return
	}
	spinner.Printf("  → Moving the public pages into app/(marketing)...\n")
	green.Printf("  ✓ The site layout is the (marketing) group's now, so /admin keeps its own\n")

	// AppChrome decided this by path prefix and nothing imports it any more.
	chrome := filepath.Join(root, "apps", "web", "components", "AppChrome.tsx")
	if err := os.Remove(chrome); err == nil {
		manifest.Drop(chrome)
		green.Printf("  ✓ Removed components/AppChrome.tsx: the layouts decide now\n")
	}

	// Pages this project wrote itself, which are outside every group and so have
	// no chrome until somebody decides which section they belong to.
	var orphans []string
	entries, err := os.ReadDir(app)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		switch e.Name() {
		case "(marketing)", "(app)", "(auth)", "admin", "forms":
			continue
		}
		if fileExists(filepath.Join(app, e.Name(), "page.tsx")) {
			orphans = append(orphans, e.Name())
		}
	}
	if len(orphans) > 0 {
		cyan.Printf("    Your own pages are still at the app root: %s.\n", strings.Join(orphans, ", "))
		cyan.Printf("    Move the public ones into app/(marketing)/ to give them the navbar and footer.\n")
	}
}

// detectArchitecture works out a project's shape from what is on disk.
//
// Used by upgrade, which has no flag to read: a project does not record which
// architecture it was scaffolded as, and the directories say it plainly enough.
//
//	apps/admin        a triple: web, admin and api
//	apps/web only     a double: the admin panel is a route group inside the web app
//	apps/expo only    mobile
//	apps/api only     api
//	no apps/ at all   single: one binary with the SPA embedded
func detectArchitecture(root string) Architecture {
	apps := filepath.Join(root, "apps")
	switch {
	case dirExists(filepath.Join(apps, "admin")):
		return ArchTriple
	case dirExists(filepath.Join(apps, "web")):
		return ArchDouble
	case dirExists(filepath.Join(apps, "expo")):
		return ArchMobile
	case dirExists(filepath.Join(apps, "api")):
		return ArchAPI
	case !dirExists(apps):
		return ArchSingle
	default:
		// An apps/ directory holding something unexpected. Treat it as API-only,
		// which writes the least.
		return ArchAPI
	}
}

// ensureShadcnConfigs gives every frontend a components.json if it has none.
//
// The shadcn CLI refuses to install into a project without one, and Grit UI is
// distributed as a shadcn registry, so a project scaffolded before this shipped
// cannot install a block without answering four setup questions first, one of
// which offers a component library that is wrong for the project.
//
// Layout decides the contents: an App Router app declares rsc true and points
// at app/globals.css, a Vite app declares false and points at src/globals.css.
// Detected from the file that is actually there rather than from a flag, so a
// project that switched frontends still gets the right one.
func ensureShadcnConfigs(root string, spinner, green *color.Color) int {
	created := 0
	for _, app := range []string{"web", "admin"} {
		appRoot := filepath.Join(root, "apps", app)
		if !dirExists(appRoot) {
			continue
		}

		body := viteComponentsJSON()
		if fileExists(filepath.Join(appRoot, "app", "globals.css")) {
			body = nextComponentsJSON()
		}

		wrote, err := createIfMissing(filepath.Join(appRoot, "components.json"), body)
		if err == nil && wrote {
			created++
			green.Printf("  ✓ apps/%s/components.json (shadcn and Grit UI installs)\n", app)
		}
	}
	return created
}

// createIfMissing writes a file only when it is absent, and reports whether it
// did. Used for the files an upgrade must guarantee exist without ever
// clobbering their contents.
func createIfMissing(path, content string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, fmt.Errorf("checking %s: %w", path, err)
	}
	if err := writeFile(path, content); err != nil {
		return false, fmt.Errorf("writing %s: %w", path, err)
	}
	return true, nil
}

// writeUpgradeFiles writes files, creating directories as needed.
// Returns the number of files written.
func writeUpgradeFiles(files map[string]string, force bool) (int, error) {
	count := 0
	for path, content := range files {
		if err := writeFile(path, content); err != nil {
			return count, fmt.Errorf("writing %s: %w", path, err)
		}
		count++
	}
	return count, nil
}

// pinReactVersions pins react and react-dom to one exact version in every web
// frontend: 19.2.7, or Expo's version when the project has the Expo app (see
// alignReactVersions).
//
// The advice is pnpm dedupe, not pnpm install: install keeps a version the
// lockfile already holds when it still satisfies the range, so a package that
// asks for "react": ">=18" kept its own 19.2.7 and the project still had two
// Reacts. dedupe re-resolves, and installs.
func pinReactVersions(root string, spinner *color.Color) {
	target := monorepoReactVersion(root)
	for _, p := range alignReactVersions(root) {
		spinner.Printf("  ✓ pinned react/react-dom to %s in %s (run pnpm dedupe, which also installs)\n", target, filepath.Base(filepath.Dir(p)))
	}
}

// FindProjectRoot walks up from the current directory looking for a Grit project.
func FindProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("getting working directory: %w", err)
	}

	for {
		// grit.json is the universal project marker — present in every mode
		// (single / api-only / monorepo). Monorepo modes also have turbo.json +
		// apps/api, which we still accept as a fallback for older projects.
		if fileExists(filepath.Join(dir, "grit.json")) {
			return dir, nil
		}
		if fileExists(filepath.Join(dir, "turbo.json")) && dirExists(filepath.Join(dir, "apps", "api")) {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "", fmt.Errorf("not inside a Grit project (no grit.json found)\n\nRun this command from your Grit project root or any subdirectory")
}

// readProjectName reads the project name from the root package.json.
// moduleProjectName reads the project's name out of the API's go.mod, or
// returns "" when there is no API to read.
//
// The module is the name Grit generated the project with: a single's is the
// project name, a monorepo's is "<project>/apps/api". It is the one record of
// the name that the Go code itself depends on, which makes it the right one to
// trust over a package.json somebody may have renamed.
func moduleProjectName(root string) string {
	for _, dir := range []string{
		filepath.Join(root, "apps", "api"),
		filepath.Join(root, "api"),
		root,
	} {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "module ") {
				continue
			}
			module := strings.TrimSpace(strings.TrimPrefix(line, "module "))
			module = strings.TrimSuffix(module, "/apps/api")
			if module == "" {
				return ""
			}
			// A module path may be a URL (github.com/you/shop); the project's
			// name is its last segment.
			if i := strings.LastIndex(module, "/"); i >= 0 {
				module = module[i+1:]
			}
			return module
		}
	}
	return ""
}

func readProjectName(root string) (string, error) {
	// go.mod first, because the module path is the thing that must not change.
	// Get this wrong and every regenerated Go file imports a module that does
	// not exist, and the API stops compiling with an error naming the standard
	// library.
	//
	// A single's root package.json is its FRONTEND's, named "@<project>/web".
	// The scope strip below takes the last segment of that, which is "web", so
	// every --single --next project came out of its first upgrade with a module
	// called web and a build that could not resolve a single internal package.
	if name := moduleProjectName(root); name != "" {
		return name, nil
	}

	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		// Fall back to directory name
		return filepath.Base(root), nil
	}

	var pkg struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return filepath.Base(root), nil
	}

	name := pkg.Name
	// Remove @scope/ prefix if present
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		name = name[idx+1:]
	}

	if name == "" {
		return filepath.Base(root), nil
	}

	return name, nil
}

// readProjectStyle reads the style variant from grit.config.ts.
// Returns "default" if the file doesn't exist or the style isn't found.
func readProjectStyle(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "grit.config.ts"))
	if err != nil {
		return "default"
	}

	re := regexp.MustCompile(`style:\s*"([^"]+)"`)
	matches := re.FindSubmatch(data)
	if len(matches) < 2 {
		return "default"
	}

	style := string(matches[1])
	for _, valid := range ValidStyles {
		if style == valid {
			return style
		}
	}

	return "default"
}

// clearFrontendBuildCaches removes the Next and Vite build output the upgrade
// has just made stale, and returns what it managed to remove.
//
// Best effort on purpose. On Windows a running dev server holds these
// directories open and the removal fails; the upgrade has still succeeded, and
// the line printed next to this one says the thing that actually fixes it.
func clearFrontendBuildCaches(root string) []string {
	var cleared []string
	for _, app := range []string{
		filepath.Join("apps", "web"),
		filepath.Join("apps", "admin"),
		filepath.Join("apps", "docs"),
		"frontend", // a single, before v3.380.0
		".",        // a single: the frontend is the project root
	} {
		for _, cache := range []string{".next", filepath.Join("node_modules", ".vite")} {
			dir := filepath.Join(root, app, cache)
			if !dirExists(dir) {
				continue
			}
			if err := os.RemoveAll(dir); err == nil {
				rel, relErr := filepath.Rel(root, dir)
				if relErr != nil {
					rel = dir
				}
				cleared = append(cleared, filepath.ToSlash(rel))
			}
		}
	}
	return cleared
}

// readProjectTheme returns the theme this project uses.
//
// THEME in .env is the one place it is written for every surface: the two Next
// apps mirror it into NEXT_PUBLIC_THEME, a Vite app reads VITE_THEME beside it,
// and the API renders its emails with it. Reading the same variable here means
// an upgrade repaints nothing.
func readProjectTheme(root string) string {
	data, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) != "THEME" {
			continue
		}
		theme := strings.ToLower(strings.TrimSpace(value))
		for _, valid := range ValidThemes {
			if theme == valid {
				return theme
			}
		}
	}
	return ""
}

// fileExists returns true if a file exists.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// dirExists returns true if a directory exists.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// isUserOwnedAdminFile reports whether a path is one the reader owns.
//
// These are excluded from upgrade even though the scaffold writes them, because
// they exist to be edited: a resource definition is where columns, filters and
// form fields are configured, and a .custom overlay is a promise that Grit will
// never touch it.
//
// The users resource definition is the one exception and is refreshed
// deliberately: it is the built-in one, it gains fields as the framework does,
// and the manifest guard still refuses to touch it if it has been edited.
func isUserOwnedAdminFile(adminRoot, path string) bool {
	rel, err := filepath.Rel(adminRoot, path)
	if err != nil {
		return false
	}
	return isUserOwnedAdminRel(filepath.ToSlash(rel))
}

// isUserOwnedAdminRel applies isUserOwnedAdminFile's rules to a path inside the
// panel, written with forward slashes.
func isUserOwnedAdminRel(rel string) bool {
	if rel == "resources/users/users.ts" {
		return false
	}
	// Every .custom overlay, whatever the resource.
	if strings.HasSuffix(rel, ".custom.tsx") {
		return true
	}
	// Resource definitions and their generated pages.
	if strings.HasPrefix(rel, "resources/") {
		return true
	}
	if strings.HasPrefix(rel, "app/(dashboard)/resources/") {
		return true
	}
	// The demo Blog resource, which people delete or rewrite.
	if strings.Contains(rel, "/blogs/") {
		return true
	}
	return false
}

// i18nInstalled reports whether grit add i18n has run on this project.
func i18nInstalled(root string) bool {
	for _, app := range []string{"admin", "web"} {
		if fileContains(filepath.Join(root, "apps", app, "package.json"), `"next-intl"`) {
			return true
		}
	}
	for _, api := range []string{filepath.Join(root, "apps", "api"), root} {
		if fileExists(filepath.Join(api, "internal", "i18n", "i18n.go")) {
			return true
		}
	}
	return false
}
