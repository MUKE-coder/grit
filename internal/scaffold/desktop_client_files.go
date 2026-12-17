package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// writeDesktopClientFiles scaffolds `apps/desktop/` — a Wails window that
// consumes the shared Go API over HTTP (same API the web/admin/expo apps use).
//
// This is different from `grit new-desktop` (standalone offline-first app):
//   - grit new-desktop:  Wails + embedded Go + local SQLite (offline)
//   - --desktop flag:    Wails shell + remote API (always-online client)
//
// Frontend stack:  React + Vite + TanStack Router + Tailwind + TanStack Query.
// Wails bindings:  only native OS stuff (window controls, file dialogs, keychain).
// Token storage:   OS keychain via github.com/99designs/keyring (not localStorage).
// Design:          premium desktop UX — frameless, command palette, keyboard shortcuts.
func writeDesktopClientFiles(root string, opts Options) error {
	desktopRoot := filepath.Join(root, "apps", "desktop")
	// Desktop module is a peer of apps/api, not a child.
	// opts.Module() returns "<project>/apps/api" for monorepo architectures,
	// so we build the desktop path from the project name directly.
	module := opts.ProjectName + "/apps/desktop"

	files := map[string]string{
		// Go side (minimal — native OS only)
		// keychain.go stays at the top level (same `package main` as main.go/app.go).
		filepath.Join(desktopRoot, "main.go"):     desktopClientMainGo(opts),
		filepath.Join(desktopRoot, "app.go"):      desktopClientAppGo(),
		filepath.Join(desktopRoot, "keychain.go"): desktopClientKeychainGo(opts),
		filepath.Join(desktopRoot, "go.mod"):      desktopClientGoMod(module),
		filepath.Join(desktopRoot, "wails.json"):  desktopClientWailsJSON(opts),
		filepath.Join(desktopRoot, ".gitignore"):  desktopClientGitignore(),
		filepath.Join(desktopRoot, "README.md"):   desktopClientReadme(opts),

		// Frontend config
		filepath.Join(desktopRoot, "frontend", "package.json"):           desktopClientPackageJSON(opts),
		filepath.Join(desktopRoot, "frontend", "tsconfig.json"):          desktopClientTSConfig(),
		filepath.Join(desktopRoot, "frontend", "tsconfig.node.json"):     desktopClientTSConfigNode(),
		filepath.Join(desktopRoot, "frontend", "vite.config.ts"):         desktopClientViteConfig(),
		filepath.Join(desktopRoot, "frontend", "tailwind.config.ts"):     desktopClientTailwindConfig(),
		filepath.Join(desktopRoot, "frontend", "postcss.config.js"):      desktopClientPostCSSConfig(),
		filepath.Join(desktopRoot, "frontend", "index.html"):             desktopClientIndexHTML(opts),
		filepath.Join(desktopRoot, "frontend", "src", "main.tsx"):        desktopClientMainTSX(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "fonts.ts"): desktopClientFontsTS(),
		filepath.Join(desktopRoot, "frontend", "src", "globals.css"):     desktopClientGlobalsCSS(),
		filepath.Join(desktopRoot, "frontend", "src", "vite-env.d.ts"):   desktopClientViteEnvDTS(),

		// Something for //go:embed all:frontend/dist to match before anybody
		// has built the frontend. Without it `go build ./...` in this module
		// fails on a fresh scaffold, which is every Go tool and every editor
		// reporting a broken package on a project nobody has touched yet.
		//
		// A page rather than a .gitkeep, because an empty embed is a window
		// that opens blank. This one says what happened.
		filepath.Join(desktopRoot, "frontend", "dist", "index.html"): desktopClientDistPlaceholder(opts),
		// Committed, unlike index.html, which a real build overwrites. A
		// fresh clone has to satisfy the embed too, or `go build` is broken
		// for everybody who did not run the scaffold themselves.
		filepath.Join(desktopRoot, "frontend", "dist", ".gitkeep"): desktopDistGitkeep(),

		// Routes (TanStack Router file-based)
		filepath.Join(desktopRoot, "frontend", "src", "routes", "__root.tsx"):             desktopClientRootRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "index.tsx"):              desktopClientIndexRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "auth.tsx"):               desktopClientAuthLayoutRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "auth", "login.tsx"):      desktopClientLoginRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "auth", "register.tsx"):   desktopClientRegisterRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app.tsx"):                desktopClientAppLayoutRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "index.tsx"):       desktopClientDashboardRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "profile.tsx"):     desktopClientProfileRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "settings.tsx"):    desktopClientSettingsRoute(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "sync.tsx"):        desktopClientSyncPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "data-backup.tsx"): desktopClientDataBackupPage(),
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-backups.ts"):          desktopClientUseBackups(),

		// System / admin pages — full parity with the admin Internal + System nav.
		filepath.Join(desktopRoot, "frontend", "src", "components", "system-ui.tsx"):                    desktopClientSystemUI(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.index.tsx"):              desktopClientSystemHubPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.users.tsx"):              desktopClientSystemUsersPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.roles.tsx"):              desktopClientSystemRolesPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.activity.tsx"):           desktopClientSystemActivityPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.notifications.tsx"):      desktopClientSystemNotificationsPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.health.tsx"):             desktopClientSystemHealthPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.performance.tsx"):        desktopClientSystemPerformancePage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.security.tsx"):           desktopClientSystemSecurityPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.support.tsx"):            desktopClientSystemSupportPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.support.$id.tsx"):        desktopClientSystemSupportThreadPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.dashboard-settings.tsx"): desktopClientSystemDashboardSettingsPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.files.tsx"):              desktopClientSystemFilesPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.jobs.tsx"):               desktopClientSystemJobsPage(),
		filepath.Join(desktopRoot, "frontend", "src", "routes", "app", "system.cron.tsx"):               desktopClientSystemCronPage(),

		// Layout components
		filepath.Join(desktopRoot, "frontend", "src", "components", "layout", "title-bar.tsx"):       desktopClientTitleBar(opts),
		filepath.Join(desktopRoot, "frontend", "src", "components", "layout", "sidebar.tsx"):         desktopClientSidebarV2(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "layout", "topbar.tsx"):          desktopClientTopbar(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "layout", "page-header.tsx"):     desktopClientPageHeader(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "layout", "command-palette.tsx"): desktopClientCommandPalette(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "layout", "app-shell.tsx"):       desktopClientAppShell(),

		// UI components
		filepath.Join(desktopRoot, "frontend", "src", "components", "ui", "button.tsx"): desktopClientButton(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "ui", "input.tsx"):  desktopClientInput(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "ui", "card.tsx"):   desktopClientCard(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "ui", "dialog.tsx"): desktopClientDialog(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "ui", "avatar.tsx"): desktopClientAvatar(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "ui", "badge.tsx"):  desktopClientBadge(),

		// Desktop primitives — list/detail container, form fields, filter chips.
		// These solve the "every desktop CRUD page reinvents the same 200 LOC" problem.
		filepath.Join(desktopRoot, "frontend", "src", "components", "two-pane.tsx"):    desktopClientTwoPane(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "form.tsx"):        desktopClientForm(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "filter-chip.tsx"): desktopClientFilterChip(),

		// Frontend stdlib + form primitives (v3.15)
		filepath.Join(desktopRoot, "frontend", "src", "lib", "format.ts"):                    desktopClientFormatLib(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "nav-config.ts"):                desktopClientNavConfig(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "currency-field.tsx"):    desktopClientCurrencyField(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "searchable-select.tsx"): desktopClientSearchableSelect(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "date-field.tsx"):        desktopClientDateField(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "drawer.tsx"):            desktopClientDrawer(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "status-badge.tsx"):      desktopClientStatusBadge(),

		// Lib (API client, auth, utils, shortcuts, Wails bridge)
		filepath.Join(desktopRoot, "frontend", "src", "lib", "api-client.ts"):      desktopClientApiClientTS(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "auth-provider.tsx"):  desktopClientAuthProvider(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "query-client.ts"):    desktopClientQueryClient(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "theme-provider.tsx"): desktopClientThemeProvider(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "use-shortcuts.ts"):   desktopClientUseShortcuts(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "wails-bridge.ts"):    desktopClientWailsBridge(),
		filepath.Join(desktopRoot, "frontend", "src", "lib", "utils.ts"):           desktopClientUtils(),

		// Hooks
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-auth.ts"):          desktopClientUseAuth(),
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-permissions.ts"):   desktopClientUsePermissions(),
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-online-status.ts"): desktopClientUseOnlineStatus(),
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-realtime.ts"):      useRealtimeTS(false),
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-sync.ts"):          desktopClientUseSync(),

		// Sync client wrappers + UI
		filepath.Join(desktopRoot, "frontend", "src", "lib", "sync-client.ts"):                 desktopClientSyncClientTS(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "sync-button.tsx"):         desktopClientSyncButton(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "pending-changes.tsx"):     desktopClientPendingChanges(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "conflict-dialog.tsx"):     desktopClientConflictDialog(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "offline-mode-toggle.tsx"): desktopClientOfflineToggle(),
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-sync-status.ts"):           desktopClientUseSyncStatus(),
		filepath.Join(desktopRoot, "frontend", "src", "hooks", "use-pending-uploads.ts"):       desktopClientUsePendingUploads(),

		// Shared resource-table components (list DataTable, date filter, form drawer)
		filepath.Join(desktopRoot, "frontend", "src", "components", "tables", "data-table.tsx"):  desktopClientDataTable(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "tables", "date-filter.tsx"): desktopClientDateFilter(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "resource-drawer.tsx"):       desktopClientResourceDrawer(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "quick-access.tsx"):          desktopClientQuickAccess(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "file-dropzone.tsx"):         desktopClientFileDropzone(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "confirm-dialog.tsx"):        desktopClientConfirmDialog(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "number-input.tsx"):          desktopClientNumberInput(),

		// Theming — shares packages/shared/themes.ts with the admin panel so
		// --theme=atlas|aurora|pulse styles both apps identically.
		filepath.Join(desktopRoot, "frontend", "src", "lib", "theme-tokens.ts"):                    desktopClientThemeTokens(opts),
		filepath.Join(desktopRoot, "frontend", "src", "components", "auth", "AuthShell.tsx"):       desktopClientAuthShell(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "auth", "AuthField.tsx"):       desktopClientAuthField(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "auth", "BrandMark.tsx"):       desktopClientBrandMark(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "auth", "AtlasAuthShell.tsx"):  desktopAtlasAuthShell(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "auth", "AuroraAuthShell.tsx"): desktopAuroraAuthShell(),
		filepath.Join(desktopRoot, "frontend", "src", "components", "auth", "PulseAuthShell.tsx"):  desktopPulseAuthShell(),

		// Realtime client (WebSocket + reconnect + EventTarget bus)
		filepath.Join(desktopRoot, "frontend", "src", "lib", "realtime.ts"): desktopRealtimeTS(),

		// apps/desktop is its own Go module, so it needs its own copy of the ids
		// package — the sync engine mints primary keys offline (LocalCreate) and
		// those rows land in the same server tables as server-created ones.
		filepath.Join(desktopRoot, "internal", "ids", "ids.go"): desktopIDsGo(),

		// Offline-first sync engine (local SQLite + outbox + push/pull orchestration)
		filepath.Join(desktopRoot, "sync", "engine.go"):      desktopSyncEngineGo(),
		filepath.Join(desktopRoot, "sync", "engine_test.go"): desktopSyncEngineTestGo(opts),
		filepath.Join(desktopRoot, "sync", "outbox.go"):      desktopSyncOutboxGo(),
		filepath.Join(desktopRoot, "sync", "local.go"):       desktopSyncLocalGo(),

		// What each table lets a device write, so the engine refuses a write
		// the server is guaranteed to refuse rather than queueing it and
		// parking the failure in front of somebody three days later
		// (grit#214). policy.go reads the table; policies_bootstrap.go is the
		// copy that makes the refusal work on a device that has never reached
		// the server, and `grit sync` rewrites it from the project's own
		// registrations.
		filepath.Join(desktopRoot, "sync", "policy.go"):      tmpl("desktop/sync/policy.go"),
		filepath.Join(desktopRoot, "sync", "policy_test.go"): tmpl("desktop/sync/policy_test.go"),

		// A change the server refuses for a reason that will not change is
		// parked for somebody rather than re-sent on every push for the life
		// of the install (grit#215).
		filepath.Join(desktopRoot, "sync", "failed_state_test.go"): tmpl("desktop/sync/failed_state_test.go"),
	}

	// Not in the map above: it is generated from the project's registrations
	// and must not be overwritten on every upgrade with an empty one.
	if err := ensureSyncPolicyBootstrap(desktopRoot); err != nil {
		return fmt.Errorf("writing the sync policy bootstrap: %w", err)
	}

	for path, content := range files {
		content = strings.ReplaceAll(content, "{{MODULE}}", module)
		content = strings.ReplaceAll(content, "{{PROJECT_NAME}}", opts.ProjectName)
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	// The icon Wails builds the platform icons from. build/appicon was an
	// empty directory, and Wails wants build/appicon.png, a file: the README
	// said so and nothing wrote it, so every generated desktop app had no icon
	// at all. Drawn from the project's accent, the same placeholder the mobile
	// app gets, with the same note beside it.
	if err := writeAppIcons(filepath.Join(desktopRoot, "build"), opts.Theme, "appicon.png"); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(desktopRoot, "build", "README.md"), desktopIconReadme()); err != nil {
		return err
	}

	return nil
}

// desktopClientDistPlaceholder is what the embed matches until the frontend
// has been built.
//
// Wails overwrites frontend/dist on every build, so this is only ever seen by
// somebody who ran the Go binary directly without building the frontend. It
// says so rather than showing an empty window.
func desktopClientDistPlaceholder(opts Options) string {
	return distPlaceholderHTML(opts.ProjectName, "apps/desktop")
}

// distPlaceholderHTML is what frontend/dist/index.html says before anybody has
// built the frontend.
//
// Shared by both desktop shapes, and parameterised by buildFrom because they
// are built from different directories: the monorepo app from apps/desktop and
// a standalone one from its own root. A page telling somebody to cd into a
// directory their project does not have is the kind of wrong that costs ten
// minutes and reads as the framework not knowing what it generated.
func distPlaceholderHTML(projectName, buildFrom string) string {
	return `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <title>` + projectName + `</title>
    <style>
      body {
        margin: 0;
        display: grid;
        place-items: center;
        height: 100vh;
        font: 15px/1.6 system-ui, sans-serif;
        background: #0a0a0f;
        color: #e8e8f0;
      }
      div { max-width: 30rem; padding: 2rem; text-align: center; }
      code { background: #1a1a24; padding: 0.15rem 0.4rem; border-radius: 4px; }
      p { color: #9090a8; }
    </style>
  </head>
  <body>
    <div>
      <h1>The frontend has not been built</h1>
      <p>
        This page is a placeholder so that <code>go build</code> has something
        to embed. Run <code>wails dev</code> or <code>wails build</code> from
        <code>` + buildFrom + `</code> and it will be replaced by the real app.
      </p>
    </div>
  </body>
</html>
`
}

// desktopDistGitkeep is the one file in frontend/dist that is committed.
func desktopDistGitkeep() string {
	return `This directory is build output and is gitignored, except for this file.

//go:embed all:frontend/dist in main.go needs something here, so without it
go build and go vet fail in this module on a fresh clone, before anybody has
run wails build. Deleting this file breaks them again.
`
}

// desktopIconReadme sits beside the generated icon and says it is one.
func desktopIconReadme() string {
	return `# Build assets

` + "`appicon.png`" + ` is a placeholder, drawn at scaffold time from this project's
accent colour. Wails builds every platform icon from it, so replace it with
your own 1024x1024 PNG before you ship.

` + "`bin/`" + ` is where ` + "`wails build`" + ` puts the executable. It is gitignored.
`
}

// ═══════════════════════════════════════════════════════════════════
// Go side — minimal, native OS only
// ═══════════════════════════════════════════════════════════════════

func desktopClientMainGo(opts Options) string {
	return `package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     "` + opts.ProjectName + `",
		Width:     1280,
		Height:    800,
		MinWidth:  1000,
		MinHeight: 700,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 10, G: 10, B: 15, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
		// Drag region: any HTML element with style "--wails-draggable: drag"
		CSSDragProperty: "--wails-draggable",
		CSSDragValue:    "drag",

		Windows: &windows.Options{
			WebviewIsTransparent:              false,
			WindowIsTranslucent:               false,
			DisableWindowIcon:                 false,
			DisableFramelessWindowDecorations: false,
			BackdropType:                      windows.Mica,
		},
		Mac: &mac.Options{
			TitleBar: &mac.TitleBar{
				TitlebarAppearsTransparent: true,
				HideTitle:                  true,
				HideTitleBar:               false,
				FullSizeContent:            true,
				UseToolbar:                 false,
			},
			Appearance:           mac.NSAppearanceNameDarkAqua,
			WebviewIsTransparent: true,
			About: &mac.AboutInfo{
				Title:   "` + opts.ProjectName + `",
				Message: "Built with Grit",
			},
		},
		Linux: &linux.Options{
			WindowIsTranslucent: false,
			WebviewGpuPolicy:    linux.WebviewGpuPolicyAlways,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
`
}

func desktopClientAppGo() string {
	return `package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"{{MODULE}}/sync"
)

// syncTables is the single source of truth for which models the background
// auto-sync loop and manual Sync cover. The frontend reads it via
// GetSyncTables(), and ~grit generate resource~ appends new resources at the
// marker below — so a new resource joins offline sync automatically.
var syncTables = []string{
	// Never users or uploads: the API refuses to sync them, since a push is a
	// generic write and a user row carries its own role.
	// grit:sync-tables
}

// App exposes native OS methods + the offline sync engine to the React
// frontend via Wails bindings. Online business logic still goes through
// HTTP to the shared API; offline-first writes go through the Local*
// methods below, which queue them in the sync engine's outbox until the
// user explicitly clicks "Sync".
type App struct {
	ctx    context.Context
	kc     *Keychain
	sync   *sync.Engine
	apiURL string
}

func NewApp() *App {
	return &App{
		kc: NewKeychain(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Configure the sync engine. The local SQLite lives under the OS-
	// standard user data dir so it survives app updates.
	a.apiURL = os.Getenv("VITE_API_URL")
	if a.apiURL == "" {
		a.apiURL = "http://localhost:8080/api"
	}
	dataDir, err := os.UserConfigDir()
	if err != nil {
		dataDir, _ = os.UserHomeDir()
	}
	dbPath := filepath.Join(dataDir, "{{PROJECT_NAME}}", "sync.db")
	engine, err := sync.Open(dbPath, a.apiURL, func() (string, error) {
		v, _ := a.kc.Get("access_token")
		return v, nil
	})
	if err != nil {
		// Don't crash the whole app; offline features will simply fail
		// closed. The frontend can warn the user via SyncStatus().
		fmt.Println("[sync] open failed:", err)
		return
	}
	a.sync = engine

	// Start the background mirror loop. While the server is reachable and the
	// user hasn't chosen "Work offline", this pulls fresh server data into the
	// local mirror and pushes any queued offline edits every 30s — so going
	// offline always has recent data, and coming back online auto-reconciles.
	engine.StartAutoSync(syncTables, 30*time.Second)
}

// ─── Token storage (OS keychain) ──────────────────────────────────

func (a *App) SetToken(key, value string) error {
	return a.kc.Set(key, value)
}

func (a *App) GetToken(key string) string {
	v, _ := a.kc.Get(key)
	return v
}

func (a *App) DeleteToken(key string) error {
	return a.kc.Delete(key)
}

// ─── Window controls ──────────────────────────────────────────────

func (a *App) MinimiseWindow()   { wailsruntime.WindowMinimise(a.ctx) }
func (a *App) MaximiseWindow()   { wailsruntime.WindowMaximise(a.ctx) }
func (a *App) UnmaximiseWindow() { wailsruntime.WindowUnmaximise(a.ctx) }
func (a *App) ToggleMaximise()   { wailsruntime.WindowToggleMaximise(a.ctx) }
func (a *App) CloseWindow()      { wailsruntime.Quit(a.ctx) }
func (a *App) IsMaximised() bool { return wailsruntime.WindowIsMaximised(a.ctx) }

// ─── File dialogs ─────────────────────────────────────────────────

func (a *App) OpenFileDialog(title string) (string, error) {
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: title,
	})
}

func (a *App) SaveFileDialog(title, defaultFilename string) (string, error) {
	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           title,
		DefaultFilename: defaultFilename,
	})
}

// ─── System info ──────────────────────────────────────────────────

// GetPlatform returns "darwin" | "windows" | "linux".
func (a *App) GetPlatform() string {
	return goruntime.GOOS
}

// GetAppVersion returns the build version.
func (a *App) GetAppVersion() string {
	return "0.1.0"
}

// ─── Offline sync (local-first CRUD + push/pull orchestration) ────
//
// Frontend usage:
//   await LocalCreate("buildings", "", { name: "Foo" })   // generates UUID
//   await LocalUpdate("buildings", id, { name: "Bar" })
//   await LocalDelete("buildings", id)
//   const items = await LocalList("buildings")
//   const result = await Sync(["buildings", "tenants"])
//   if (result.conflicts > 0) { /* open conflict dialog */ }
//
// Reads come from the local SQLite mirror, populated by Sync's pull
// phase. Writes are queued in the outbox and only hit the network when
// the user clicks Sync.

func (a *App) LocalCreate(table, id string, data map[string]interface{}) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	return a.sync.LocalCreate(table, id, data)
}

func (a *App) LocalUpdate(table, id string, data map[string]interface{}) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	return a.sync.LocalUpdate(table, id, data)
}

func (a *App) LocalDelete(table, id string) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	return a.sync.LocalDelete(table, id)
}

func (a *App) LocalGet(table, id string) (map[string]interface{}, error) {
	if a.sync == nil {
		return nil, fmt.Errorf("sync engine not initialized")
	}
	return a.sync.LocalGet(table, id)
}

func (a *App) LocalList(table string) ([]map[string]interface{}, error) {
	if a.sync == nil {
		return nil, fmt.Errorf("sync engine not initialized")
	}
	return a.sync.LocalList(table)
}

// Sync runs Pull (for the listed tables) then Push. Returns counts
// for the UI to render.
func (a *App) Sync(tables []string) (*sync.SyncResult, error) {
	if a.sync == nil {
		return nil, fmt.Errorf("sync engine not initialized")
	}
	return a.sync.Sync(tables)
}

// GetSyncTables returns the models covered by offline sync. The frontend uses
// this instead of a hardcoded list, so a newly generated resource is picked up
// automatically.
func (a *App) GetSyncTables() []string { return syncTables }

// SetOfflineMode toggles the manual "Work offline" switch shown in the
// dashboard. Turning it OFF (going back online) triggers an immediate
// background reconcile so queued edits push and fresh data pulls right away.
func (a *App) SetOfflineMode(offline bool) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	if err := a.sync.SetForceOffline(offline); err != nil {
		return err
	}
	if !offline {
		// Back online. If auto-sync is on, reconcile fully (pull + push queued
		// changes). If the user turned auto-sync off, only pull fresh data —
		// their queued changes wait for a manual confirm on the Pending tab.
		go func() {
			if a.sync.IsAutoSyncEnabled() {
				_, _ = a.sync.SyncNow()
			} else {
				_ = a.sync.PullAll(syncTables)
			}
		}()
	}
	return nil
}

// SetAutoSync toggles whether the app pushes queued changes automatically when
// it comes online (default) or waits for the user to confirm them manually.
func (a *App) SetAutoSync(enabled bool) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	return a.sync.SetAutoSync(enabled)
}

// ConfirmChange pushes a single queued change now — the per-row "Confirm"
// action used when auto-sync is off.
func (a *App) ConfirmChange(table, entityID string) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	_, _, err := a.sync.PushOne(table, entityID)
	return err
}

// RevertChange discards one queued change and restores server state for it.
func (a *App) RevertChange(table, entityID string) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	return a.sync.RevertChange(table, entityID)
}

// RevertAll discards every queued change and restores server state.
func (a *App) RevertAll() error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	return a.sync.RevertAll()
}

// GetSyncStatus returns the reachable/offline/pending snapshot for the
// dashboard indicator.
func (a *App) GetSyncStatus() sync.SyncStatus {
	if a.sync == nil {
		return sync.SyncStatus{}
	}
	return a.sync.Status()
}

// SyncNow forces an immediate Pull+Push (the dashboard "Sync now" action).
func (a *App) SyncNow() (*sync.SyncResult, error) {
	if a.sync == nil {
		return nil, fmt.Errorf("sync engine not initialized")
	}
	return a.sync.SyncNow()
}

// PendingCount returns the number of unpushed entries — wired to the
// title-bar Sync button badge.
func (a *App) PendingCount() (int64, error) {
	if a.sync == nil {
		return 0, nil
	}
	return a.sync.PendingCount()
}

// GetPendingChanges returns the full outbox for the review panel.
func (a *App) GetPendingChanges() ([]sync.Outbox, error) {
	if a.sync == nil {
		return nil, fmt.Errorf("sync engine not initialized")
	}
	return a.sync.GetPendingChanges()
}

// ResolveConflict accepts the user's merged data for a conflicted entry.
// serverVersion is the version the user is overwriting (so the next
// push's optimistic-lock check matches). The engine clears HasConflict
// so the entry is replayed on the next Sync.
func (a *App) ResolveConflict(table, entityID string, mergedData map[string]interface{}, serverVersion int) error {
	if a.sync == nil {
		return fmt.Errorf("sync engine not initialized")
	}
	return a.sync.ResolveConflict(table, entityID, mergedData, serverVersion)
}
`
}

func desktopClientKeychainGo(opts Options) string {
	return `package main

import (
	"github.com/99designs/keyring"
)

// Keychain is a thin wrapper around go-keyring that uses the best available
// OS-native secret store (macOS Keychain, Windows Credential Manager,
// Linux Secret Service). Falls back to an encrypted file in ~/.config on
// systems without a keyring daemon.
type Keychain struct {
	ring keyring.Keyring
}

func NewKeychain() *Keychain {
	ring, err := keyring.Open(keyring.Config{
		ServiceName: "` + opts.ProjectName + `",
		AllowedBackends: []keyring.BackendType{
			keyring.KeychainBackend,           // macOS
			keyring.WinCredBackend,            // Windows
			keyring.SecretServiceBackend,      // Linux (GNOME)
			keyring.KWalletBackend,            // Linux (KDE)
			keyring.FileBackend,               // fallback
		},
		FilePasswordFunc: keyring.FixedStringPrompt(""),
		FileDir:          "~/.config/` + opts.ProjectName + `/keyring",
	})
	if err != nil {
		// Best-effort: fall back to in-memory (not persisted).
		return &Keychain{ring: nil}
	}
	return &Keychain{ring: ring}
}

func (k *Keychain) Set(key, value string) error {
	if k.ring == nil {
		return nil
	}
	return k.ring.Set(keyring.Item{
		Key:  key,
		Data: []byte(value),
	})
}

func (k *Keychain) Get(key string) (string, error) {
	if k.ring == nil {
		return "", nil
	}
	item, err := k.ring.Get(key)
	if err != nil {
		return "", err
	}
	return string(item.Data), nil
}

func (k *Keychain) Delete(key string) error {
	if k.ring == nil {
		return nil
	}
	return k.ring.Remove(key)
}
`
}

func desktopClientGoMod(module string) string {
	return `module ` + module + `

go ` + GoToolchainPin + `

require (
	github.com/99designs/keyring v1.2.2
	github.com/glebarez/sqlite v1.11.0
	github.com/google/uuid v1.6.0
	// Keep this in step with the CLI version the release workflow installs.
	// Wails warns on every build when the two differ, and for a long time
	// this said 2.9.2 while the current CLI was several minor versions ahead.
	github.com/wailsapp/wails/v2 v2.17.1
	gorm.io/gorm v1.31.1
)

// Wails asks for an older x/net than the API module pins. This is a separate
// module, so it needs the floor too: v0.58.0 and below carry GO-2026-6617,
// the HPACK encoder race, and three others, and v0.60.0 carries
// CVE-2026-78661 in x/net/html. One constant for both modules, because three
// literals that have to agree is how one of them gets left behind.
require golang.org/x/net ` + XNetVersion + `

// The keychain's own floor. Wails pulls 99designs/keyring, which pulls jose2go,
// and at v1.5.0 govulncheck traces GO-2025-4123 and GO-2023-2409 to
// desktop.Keychain.Get: both are reachable from the path that reads the
// signed-in user's token off their machine (grit#188). Denial of service rather
// than key disclosure, and it needs control of the keyring file, so it is not
// an emergency; it is also one line.
require github.com/dvsekhvalnov/jose2go v1.11.0
`
}

func desktopClientWailsJSON(opts Options) string {
	return `{
  "$schema": "https://wails.io/schemas/config.v2.json",
  "name": "` + opts.ProjectName + `",
  "outputfilename": "` + opts.ProjectName + `",
  "frontend:install": "pnpm install",
  "frontend:build": "pnpm build",
  "frontend:dev:watcher": "pnpm dev",
  "frontend:dev:serverUrl": "auto",
  "author": {
    "name": "",
    "email": ""
  },
  "info": {
    "productName": "` + opts.ProjectName + `",
    "productVersion": "0.1.0",
    "copyright": "",
    "comments": "Built with Grit"
  }
}
`
}

func desktopClientGitignore() string {
	return `# Build output
build/bin/
frontend/dist/
# ...except this one file. //go:embed all:frontend/dist needs something to
# match, and without it go build and go vet fail in this module on a fresh
# clone, before anybody has run wails build.
!frontend/dist/.gitkeep
frontend/node_modules/
frontend/wailsjs/

# Go
*.exe
*.test

# Editor
.vscode/
.idea/
*.swp

# OS
.DS_Store
Thumbs.db

# Env
.env
.env.local
`
}

func desktopClientReadme(opts Options) string {
	return `# ` + opts.ProjectName + ` — Desktop

Native desktop app built with [Wails v2](https://wails.io). Shares the same
Go API (over HTTP) as the web app, admin panel, and mobile app in this monorepo.

## Prerequisites

- Go 1.26+ (the go.mod pins the exact patch release)
- pnpm 8+
- [Wails CLI](https://wails.io/docs/gettingstarted/installation): ` + "`" + `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1` + "`" + `

## Development

From the project root, make sure the API is running:

` + "```bash" + `
cd apps/api && go run cmd/server/main.go
` + "```" + `

Then start the desktop app:

` + "```bash" + `
cd apps/desktop
wails dev
` + "```" + `

This opens the app window with hot reload for both Go and React.

## Build

` + "```bash" + `
wails build
` + "```" + `

Outputs a native binary in ` + "`" + `build/bin/` + "`" + `.

## Architecture

This desktop app is a **thin client** of the shared API. Unlike ` + "`" + `grit new-desktop` + "`" + `
(standalone offline-first app), this app:

- Has NO embedded Go business logic
- Has NO local SQLite
- Calls the same API that the web/mobile apps call
- Uses OS keychain (via ` + "`" + `99designs/keyring` + "`" + `) for secure JWT storage
- Uses Wails bindings only for native OS stuff (window controls, file dialogs, keychain)

See [GRIT_STYLE_GUIDE.md](../../GRIT_STYLE_GUIDE.md) §14.5 for desktop design patterns.
`
}

// ═══════════════════════════════════════════════════════════════════
// Frontend config
// ═══════════════════════════════════════════════════════════════════

// desktopClientPackageJSON emits the Wails frontend package.json.
//
// The "build" script runs vite BEFORE tsc on purpose: the TanStack Router
// plugin generates src/routeTree.gen.ts during vite's build, and tsc can't
// typecheck the routes until that file exists. With "tsc -b && vite build" a
// fresh clone fails with "Cannot find module './routeTree.gen'" plus a
// createFileRoute error on every route — which breaks `wails build`, since it
// shells out to this script. tsc still gates the build: a type error exits
// non-zero and wails aborts.
func desktopClientPackageJSON(opts Options) string {
	return `{
  "name": "@` + opts.ProjectName + `/desktop",
  "version": "0.1.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build && tsc -b",
    "type-check": "tsr generate && tsc -b",
    "preview": "vite preview",
    "lint": "` + biomeLintScript + `",
    "format": "` + biomeFormatScript + `"
  },
  "dependencies": {
    "@fontsource-variable/geist": "^5.2.9",
    "@fontsource/dm-serif-display": "^5.2.8",
    "@fontsource/inter": "^5.2.8",
    "@fontsource/jetbrains-mono": "^5.2.8",
    "@fontsource/onest": "^5.2.11",
    "@tanstack/react-query": "^5.0.0",
    "@tanstack/react-router": "^1.95.0",
    "axios": "^1.7.9",
    "class-variance-authority": "^0.7.1",
    "clsx": "^2.1.1",
    "lucide-react": "^0.469.0",
    "react": "` + reactVersionFor(opts) + `",
    "react-dom": "` + reactVersionFor(opts) + `",
    "react-hook-form": "^7.54.0",
    "@hookform/resolvers": "^3.9.0",
    "recharts": "^2.15.0",
    "tailwind-merge": "^2.5.5",
    "zod": "` + zodVersion + `"
  },
  "devDependencies": {
    "@tanstack/router-cli": "^1.167.40",
    "@tanstack/router-plugin": "^1.95.0",
    "@types/node": "^22.10.0",
    "@types/react": "^19.0.0",
    "@types/react-dom": "^19.0.0",
    "@vitejs/plugin-react": "^5.2.0",
    "autoprefixer": "^10.4.20",
    "postcss": "^8.4.49",
    "tailwindcss": "^3.4.0",
    "typescript": "^5.7.0",
    "vite": "^6.4.4"
  }
}
`
}

func desktopClientTSConfig() string {
	return `{
  "compilerOptions": {
    "target": "ES2022",
    "useDefineForClassFields": true,
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "skipLibCheck": true,
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "jsx": "react-jsx",
    "strict": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "noFallthroughCasesInSwitch": true,
    "baseUrl": ".",
    "paths": {
      "@/*": ["./src/*"],
      "@repo/shared": ["../../../packages/shared"],
      "@repo/shared/*": ["../../../packages/shared/*"]
    }
  },
  "include": ["src"],
  "references": [{ "path": "./tsconfig.node.json" }]
}
`
}

func desktopClientTSConfigNode() string {
	return `{
  "compilerOptions": {
    "composite": true,
` + desktopTSConfigNodeOutDir + `    "skipLibCheck": true,
    "module": "ESNext",
    "moduleResolution": "bundler",
    "allowSyntheticDefaultImports": true,
    "strict": true
  },
  "include": ["vite.config.ts"]
}
`
}

func desktopClientViteConfig() string {
	return `import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";
import { TanStackRouterVite } from "@tanstack/router-plugin/vite";
import path from "node:path";

// Where the Go API listens, resolved once.
//
// envDir is the monorepo root, not this directory: the app runs from
// apps/desktop/frontend and there is no .env there, so reading it from cwd
// returned undefined and every value below fell back to its default.
//
// APP_PORT is the same variable the Go binary reads, so moving the API moves
// the proxy and the client with it. The client used to carry its own literal
// localhost:8080, which meant that on a project that had moved APP_PORT it
// called a port nothing was listening on, or worse, one that answered and
// belonged to something else.
const viteMode = process.env.NODE_ENV || "development";
const viteEnv = loadEnv(viteMode, path.resolve(__dirname, "../../.."), "");
const apiTarget =
  viteEnv.VITE_API_URL?.replace(/\/api\/?$/, "") ||
  "http://localhost:" + (viteEnv.APP_PORT || "8080");

// Handed to the browser bundle so the client and the proxy cannot disagree.
// api-client.ts reads import.meta.env.VITE_API_URL, and Vite exposes a
// variable to client code only when it carries the VITE_ prefix, which
// APP_PORT does not.
const clientEnv = {
  "import.meta.env.VITE_API_URL": JSON.stringify(apiTarget + "/api"),
};

export default defineConfig({
  plugins: [
    TanStackRouterVite({ routesDirectory: "./src/routes", generatedRouteTree: "./src/routeTree.gen.ts" }),
    react(),
  ],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
      "@repo/shared": path.resolve(__dirname, "../../../packages/shared"),
    },
  },
  define: clientEnv,
  server: {
    port: 5174,
    strictPort: true,
    // In dev, proxy /api to the Go API server. Wails dev mode runs this Vite
    // server and wraps it in a native window.
    proxy: {
      "/api": {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
});
`
}

func desktopClientTailwindConfig() string {
	return `import type { Config } from "tailwindcss";

// GRIT_STYLE_GUIDE-aligned config, plus desktop-specific overrides
// (larger base padding, tighter focus rings, command palette tokens).
export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  darkMode: "class",
  theme: {
    extend: {
      fontFamily: {
        // Driven by the active theme (atlas: Inter, aurora: Geist,
        // pulse: Onest + DM Serif Display). See lib/theme-tokens.ts.
        sans: ["var(--font-ui)", "system-ui", "sans-serif"],
        display: ["var(--font-display)", "var(--font-ui)", "system-ui", "sans-serif"],
        mono: ["JetBrains Mono", "ui-monospace", "monospace"],
      },
      colors: {
        // Grit purple
        primary: {
          50: "#F3F0FE",
          100: "#E6DFFD",
          200: "#CCC0FB",
          400: "#9B8BF5",
          500: "#7C6CE9",
          600: "#6C5CE7",
          700: "#5B4BD6",
          800: "#4A3DB5",
          900: "#3B2F8F",
        },
        // CSS variable bindings for runtime theming
        background: "var(--bg-primary)",
        surface: "var(--bg-secondary)",
        "surface-2": "var(--bg-tertiary)",
        "surface-3": "var(--bg-elevated)",
        // Every colour here is a CSS variable, and Tailwind 3 cannot apply an
        // opacity to a bare var(): it emits NO rule for bg-accent/10, so the
        // tint is simply absent and the class on the element does nothing.
        // color-mix with <alpha-value> makes the opacity variants real, and
        // works on a hex variable in WebView2 and WKWebView. See grit#126.
        "surface-hover": "color-mix(in srgb, var(--bg-hover) calc(<alpha-value> * 100%), transparent)",
        border: "color-mix(in srgb, var(--border) calc(<alpha-value> * 100%), transparent)",
        "border-subtle": "color-mix(in srgb, var(--border-subtle) calc(<alpha-value> * 100%), transparent)",
        foreground: "color-mix(in srgb, var(--text-foreground) calc(<alpha-value> * 100%), transparent)",
        "foreground-secondary": "color-mix(in srgb, var(--text-secondary) calc(<alpha-value> * 100%), transparent)",
        "foreground-muted": "color-mix(in srgb, var(--text-muted) calc(<alpha-value> * 100%), transparent)",
        accent: "color-mix(in srgb, var(--accent) calc(<alpha-value> * 100%), transparent)",
        "accent-hover": "color-mix(in srgb, var(--accent-hover) calc(<alpha-value> * 100%), transparent)",
        // The label on an accent fill. Used by button.tsx and form.tsx, and
        // never defined, so every primary button kept the inherited dark
        // text on a dark purple fill.
        "accent-fg": "var(--accent-fg)",
        // Accent as a text colour, which is the opposite contrast question
        // from accent as a fill and needs its own value: #6C5CE7 reads under
        // a white label and does not read AS text on this app's surfaces
        // (grit#330). Plain var, like accent-fg, because text is painted at
        // full opacity; the color-mix wrappers above exist for the fills that
        // are used at /10 and /20.
        "accent-text": "var(--accent-text)",
        success: "#059669",
        warning: "#D97706",
        danger: "#DC2626",
        info: "#2563EB",
        // Each status colour as text, which is the same split as accent-fg
        // against accent-text: the fills above carry a white label, and the
        // same hex printed as words on a /10 wash of itself measures 2.31:1
        // to 3.40:1 (grit#339). A Tailwind colour that is not declared
        // renders nothing at all, so both desktop shapes list all four.
        "success-text": "var(--success-text)",
        "warning-text": "var(--warning-text)",
        "danger-text": "var(--danger-text)",
        "info-text": "var(--info-text)",
      },
      boxShadow: {
        xs: "0 1px 2px 0 rgba(0, 0, 0, 0.3)",
        "focus": "0 0 0 2px rgba(108, 92, 231, 0.25)",
      },
      borderRadius: {
        // Each theme ships its own radius token (atlas .625rem, aurora .75rem,
        // pulse .5rem).
        DEFAULT: "var(--radius)",
      },
      spacing: {
        // Desktop uses larger padding than web — more breathing room
        "content": "2rem",     // 32px main content padding
        "sidebar": "15rem",    // 240px fixed sidebar
        "titlebar": "3rem",    // 48px custom title bar
        "listpane": "22rem",   // 352px list pane in TwoPane layout
      },
    },
  },
  plugins: [],
} satisfies Config;
`
}

func desktopClientPostCSSConfig() string {
	return `export default {
  plugins: {
    tailwindcss: {},
    autoprefixer: {},
  },
};
`
}

func desktopClientIndexHTML(opts Options) string {
	return `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>` + opts.ProjectName + `</title>
    <!-- Fonts are self-hosted (bundled by Vite via @fontsource, imported in
         src/lib/fonts.ts) so they render offline inside the Wails webview —
         no external CDN. -->
  </head>
  <body>
    <div id="app"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
`
}

func desktopClientMainTSX() string {
	return `import React from "react";
import ReactDOM from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider, createRouter, createHashHistory } from "@tanstack/react-router";
import { routeTree } from "./routeTree.gen";
import { queryClient } from "./lib/query-client";
import { AuthProvider } from "./lib/auth-provider";
import { ThemeProvider } from "./lib/theme-provider";
import { ConfirmProvider } from "./components/confirm-dialog";
import "./lib/fonts";
import "./globals.css";
// Yours, and never written over. Imported last so what it sets wins.
import "./brand.css";

// Hash history works inside Wails' single-page webview context.
const router = createRouter({
  routeTree,
  history: createHashHistory(),
  context: { auth: undefined! }, // populated by AuthProvider
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

ReactDOM.createRoot(document.getElementById("app")!).render(
  <React.StrictMode>
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <AuthProvider>
          <ConfirmProvider>
            <RouterProvider router={router} />
          </ConfirmProvider>
        </AuthProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </React.StrictMode>
);
`
}

// desktopClientFontsTS bundles every theme's fonts locally (via @fontsource)
// so they render inside the Wails webview with no network — the previous
// Google-Fonts CDN link never loaded offline. All themes are imported since
// the active theme is switchable at runtime.
func desktopClientFontsTS() string {
	return `// Self-hosted fonts, bundled by Vite. Imported once from main.tsx.
// aurola and aurora → Geist, atlas → Inter, pulse → Onest + DM Serif Display;
// mono → JetBrains Mono.
import "@fontsource/inter/400.css";
import "@fontsource/inter/500.css";
import "@fontsource/inter/600.css";
import "@fontsource/inter/700.css";
import "@fontsource/onest/400.css";
import "@fontsource/onest/500.css";
import "@fontsource/onest/600.css";
import "@fontsource/onest/700.css";
import "@fontsource-variable/geist";
import "@fontsource/dm-serif-display/400.css";
import "@fontsource/jetbrains-mono/400.css";
import "@fontsource/jetbrains-mono/500.css";
import "@fontsource/jetbrains-mono/600.css";
`
}

func desktopClientGlobalsCSS() string {
	return `@tailwind base;
@tailwind components;
@tailwind utilities;

/* ═══════════════════════════════════════════════════════════════════
   Grit Desktop — theme tokens (GRIT_STYLE_GUIDE §17)
   ═══════════════════════════════════════════════════════════════════ */

:root {
  /* Light mode — rarely used on desktop but supported */
  --bg-primary: #FAFAFA;
  --bg-secondary: #FFFFFF;
  --bg-tertiary: #F4F4F5;
  --bg-elevated: #FFFFFF;
  --bg-hover: #F4F4F5;

  --text-foreground: #18181B;
  --text-secondary: #52525B;
  --text-muted: #65656E;

  --border: #E4E4E7;
  --border-subtle: #F4F4F5;

  --accent: #6C5CE7;
  --accent-hover: #5B4BD6;
  --accent-fg: #FFFFFF;
  /* #6C5CE7 as text measures 3.44:1 on an accent wash over --bg-tertiary. */
  --accent-text: #4A3BC4;
  /* The status colours as text on this app's light surfaces. The fills they
     come from measure 2.30:1 to 3.48:1 here; these clear AA on the page, the
     elevated card and a /10 or /20 wash of their own fill. */
  --success-text: #065F46;
  --warning-text: #92400E;
  --danger-text: #991B1B;
  --info-text: #075985;
}

.dark {
  /* Dark mode — default on desktop */
  --bg-primary: #0a0a0f;
  --bg-secondary: #111118;
  --bg-tertiary: #1a1a24;
  --bg-elevated: #22222e;
  --bg-hover: #2a2a38;

  --text-foreground: #e8e8f0;
  --text-secondary: #9090a8;
  /* 4.9:1 on bg-primary. The previous #606078 measured 3.1:1 and failed AA. */
  --text-muted: #9292a7;

  --border: #2a2a3a;
  --border-subtle: #1a1a24;

  --accent: #6c5ce7;
  --accent-hover: #7c6cf7;
  --accent-fg: #ffffff;
  /* Lighter than the fill, because here the surfaces under the text are dark:
     #6c5ce7 as text measures 2.40:1 on an accent wash over --bg-hover. */
  --accent-text: #b4a7f9;
  /* Light on dark, the opposite direction from the light block above: the
     300-level values read from 6.54:1 up on every desktop surface, where the
     fills they come from bottom out at 2.31:1. */
  --success-text: #6ee7b7;
  --warning-text: #fcd34d;
  --danger-text: #fca5a5;
  --info-text: #7dd3fc;
}

html, body, #app {
  height: 100%;
  margin: 0;
  /* Driven by the active theme (atlas: Inter, aurora: Geist, pulse: Onest).
     Fonts are bundled via @fontsource — see src/lib/fonts.ts. */
  font-family: var(--font-ui), system-ui, sans-serif;
  background-color: var(--bg-primary);
  color: var(--text-foreground);
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
  overflow: hidden; /* Desktop window is already fixed; no page scroll */
}

/* Drag region for Wails frameless window */
.drag-region {
  --wails-draggable: drag;
}

.no-drag {
  --wails-draggable: no-drag;
}

/* Custom scrollbar — desktop users see scrollbars more */
::-webkit-scrollbar {
  width: 10px;
  height: 10px;
}

::-webkit-scrollbar-track {
  background: transparent;
}

::-webkit-scrollbar-thumb {
  background: var(--border);
  border-radius: 999px;
  border: 2px solid var(--bg-primary);
}

::-webkit-scrollbar-thumb:hover {
  background: var(--text-muted);
}

/* Focus ring matches GRIT_STYLE_GUIDE */
*:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
  border-radius: 4px;
}
`
}

func desktopClientViteEnvDTS() string {
	return `/// <reference types="vite/client" />

// Wails bindings are injected at runtime. This is a placeholder type so
// TypeScript compiles before the first build generates wailsjs/.
//
// IMPORTANT: every method bound on the Go App struct (app.go) must be declared
// here, or any file that calls it fails typechecking — which is what
// "pnpm build" (and therefore "wails build") runs. Add a binding in app.go?
// Add it here too.

// Structural mirrors of the Go sync types. Kept structural (not imported) so
// this .d.ts has no module dependencies; lib/sync-client.ts declares the same
// shapes and TypeScript matches them by structure.
type WailsSyncResult = {
  pushed: number;
  pulled: number;
  conflicts: number;
  errors?: string[];
  started_at: string;
  finished_at: string;
};

type WailsOutboxEntry = {
  ID: number;
  Model: string;
  EntityID: string;
  Op: "create" | "update" | "delete";
  Data: string | null;
  Version: number;
  CreatedAt: number;
  HasConflict: boolean;
  ServerData: string | null;
  ServerVersion: number;
  ConflictMsg: string;
};

type WailsSyncStatus = {
  reachable: boolean;
  force_offline: boolean;
  auto_sync: boolean;
  syncing: boolean;
  pending: number;
  last_sync?: string;
  last_error?: string;
  device_id?: string;
  tables?: string[];
};

declare global {
  interface Window {
    runtime?: {
      EventsOn: (event: string, callback: (...args: unknown[]) => void) => void;
      EventsEmit: (event: string, ...args: unknown[]) => void;
    };
    go?: {
      main: {
        App: {
          SetToken: (key: string, value: string) => Promise<void>;
          GetToken: (key: string) => Promise<string>;
          DeleteToken: (key: string) => Promise<void>;
          MinimiseWindow: () => Promise<void>;
          MaximiseWindow: () => Promise<void>;
          UnmaximiseWindow: () => Promise<void>;
          ToggleMaximise: () => Promise<void>;
          CloseWindow: () => Promise<void>;
          IsMaximised: () => Promise<boolean>;
          OpenFileDialog: (title: string) => Promise<string>;
          SaveFileDialog: (title: string, defaultFilename: string) => Promise<string>;
          GetPlatform: () => Promise<"darwin" | "windows" | "linux">;
          GetAppVersion: () => Promise<string>;

          // Offline sync engine (local mirror + outbox)
          LocalCreate: (table: string, id: string, data: Record<string, unknown>) => Promise<void>;
          LocalUpdate: (table: string, id: string, data: Record<string, unknown>) => Promise<void>;
          LocalDelete: (table: string, id: string) => Promise<void>;
          LocalGet: (table: string, id: string) => Promise<Record<string, unknown> | null>;
          LocalList: (table: string) => Promise<Record<string, unknown>[]>;
          Sync: (tables: string[]) => Promise<WailsSyncResult>;
          PendingCount: () => Promise<number>;
          GetPendingChanges: () => Promise<WailsOutboxEntry[]>;
          ResolveConflict: (
            table: string,
            entityID: string,
            mergedData: Record<string, unknown>,
            serverVersion: number,
          ) => Promise<void>;

          // Online/offline mode
          GetSyncTables: () => Promise<string[]>;
          SetOfflineMode: (offline: boolean) => Promise<void>;
          GetSyncStatus: () => Promise<WailsSyncStatus>;
          SyncNow: () => Promise<WailsSyncResult>;

          // Auto-sync preference + manual confirm / revert
          SetAutoSync: (enabled: boolean) => Promise<void>;
          ConfirmChange: (table: string, entityID: string) => Promise<void>;
          RevertChange: (table: string, entityID: string) => Promise<void>;
          RevertAll: () => Promise<void>;
        };
      };
    };
  }
}

export {};
`
}

// ═══════════════════════════════════════════════════════════════════
// Routes (TanStack Router file-based)
// ═══════════════════════════════════════════════════════════════════

func desktopClientRootRoute() string {
	return `import { Outlet, createRootRoute } from "@tanstack/react-router";

export const Route = createRootRoute({
  component: RootComponent,
});

function RootComponent() {
  return <Outlet />;
}
`
}

func desktopClientIndexRoute() string {
	return `import { createFileRoute, redirect } from "@tanstack/react-router";

// Root redirect: if authenticated go to /app, else /auth/login
export const Route = createFileRoute("/")({
  beforeLoad: async () => {
    // Check for token via Wails bridge (falls back to localStorage in dev)
    const { getToken } = await import("@/lib/wails-bridge");
    const token = await getToken("access_token");
    if (token) {
      throw redirect({ to: "/app" });
    }
    throw redirect({ to: "/auth/login" });
  },
});
`
}

func desktopClientAuthLayoutRoute() string {
	return `import { Outlet, createFileRoute, redirect } from "@tanstack/react-router";
import { TitleBar } from "@/components/layout/title-bar";

export const Route = createFileRoute("/auth")({
  beforeLoad: async () => {
    const { getToken } = await import("@/lib/wails-bridge");
    const token = await getToken("access_token");
    if (token) {
      throw redirect({ to: "/app" });
    }
  },
  component: AuthLayout,
});

function AuthLayout() {
  return (
    <div className="flex flex-col h-screen bg-background">
      <TitleBar showSidebarControls={false} />
      {/* flex + min-h-0 so the AuthShell (a flex child) STRETCHES to the full
          remaining height. A plain flex-1 wrapper computes height:auto, leaving
          the shell's min-h-full resolving to content height — that's why the
          split hero didn't reach the bottom. overflow-auto scrolls a tall form. */}
      <div className="flex-1 flex min-h-0 overflow-auto">
        <Outlet />
      </div>
    </div>
  );
}
`
}

func desktopClientLoginRoute() string {
	return `import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useState } from "react";
import { Loader2, Eye, EyeOff } from "lucide-react";
import { useLogin, useVerifyTOTP } from "@/hooks/use-auth";
import { AuthShell } from "@/components/auth/AuthShell";
import { authInputCls, authInputStyle, AuthSubmit } from "@/components/auth/AuthField";

export const Route = createFileRoute("/auth/login")({
  component: LoginPage,
});

const LoginSchema = z.object({
  email: z.string().email("Invalid email"),
  password: z.string().min(6, "Minimum 6 characters"),
});

type LoginInput = z.infer<typeof LoginSchema>;

function LoginPage() {
  const navigate = useNavigate();
  const { mutate: login, isPending, error } = useLogin();
  const { mutate: verifyTOTP, isPending: verifying, error: verifyError } = useVerifyTOTP();
  const [showPassword, setShowPassword] = useState(false);
  // Set when the password was right and the account owes a 2FA code.
  const [pendingToken, setPendingToken] = useState<string | null>(null);
  // "app" or "email": which second factor this account uses, as the
  // sign-in response reported it.
  const [factorMethod, setFactorMethod] = useState("app");
  const [code, setCode] = useState("");
  const [useBackup, setUseBackup] = useState(false);
  const [trustDevice, setTrustDevice] = useState(false);

  const { register, handleSubmit, formState: { errors } } = useForm<LoginInput>({
    resolver: zodResolver(LoginSchema),
  });

  const onSubmit = (data: LoginInput) => {
    login(data, {
      onSuccess: (res) => {
        const d = res as { totp_required?: boolean; pending_token?: string; method?: string };
        if (d?.totp_required && d.pending_token) {
          setPendingToken(d.pending_token);
          // Which factor this account uses. Empty means an authenticator: that
          // is what every account meant before codes by email existed.
          setFactorMethod(d.method ?? "app");
          return;
        }
        navigate({ to: "/app" });
      },
    });
  };

  const onVerify = (e: React.FormEvent) => {
    e.preventDefault();
    if (!pendingToken) return;
    verifyTOTP(
      { pending_token: pendingToken, code, trust_device: trustDevice, backup: useBackup },
      { onSuccess: () => navigate({ to: "/app" }) }
    );
  };

  // Replaces the credentials form rather than sitting under it, so there is
  // one obvious thing to do.
  if (pendingToken) {
    const enough = code.trim().length >= (useBackup ? 8 : 6);
    return (
      <AuthShell
        mode="login"
        title="Two-factor authentication"
        subtitle={
          useBackup
            ? "Enter one of your backup codes"
            : factorMethod === "email"
              ? "We emailed you a 6-digit code. It expires in a few minutes."
              : "Enter the 6-digit code from your authenticator app"
        }
        errorMessage={
          verifyError ? ((verifyError as Error).message || "That code was not accepted") : undefined
        }
      >
        <form onSubmit={onVerify} className="space-y-5">
          <div className="space-y-1.5">
            <label htmlFor="totp-code" className="block text-sm font-medium">
              {useBackup ? "Backup code" : "Authentication code"}
            </label>
            <input
              id="totp-code"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              className={authInputCls + " text-center tracking-[0.4em] text-lg"}
              style={authInputStyle}
              placeholder={useBackup ? "XXXXXXXX" : "000000"}
              inputMode={useBackup ? "text" : "numeric"}
              autoComplete="one-time-code"
              maxLength={useBackup ? 8 : 6}
              autoFocus
            />
          </div>

          {!useBackup && (
            <label className="flex cursor-pointer items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={trustDevice}
                onChange={(e) => setTrustDevice(e.target.checked)}
                className="h-4 w-4 rounded"
              />
              Trust this device for 30 days
            </label>
          )}

          <AuthSubmit disabled={verifying || !enough}>
            {verifying ? (<><Loader2 className="h-4 w-4 animate-spin" /> Verifying…</>) : "Verify and sign in"}
          </AuthSubmit>

          <div className="flex items-center justify-between text-sm">
            <button
              type="button"
              onClick={() => { setUseBackup(!useBackup); setCode(""); }}
              className="text-accent-text hover:underline"
            >
              {useBackup ? "Use your authenticator app" : "Use a backup code"}
            </button>
            <button
              type="button"
              onClick={() => { setPendingToken(null); setCode(""); setUseBackup(false); }}
              className="text-text-secondary hover:underline"
            >
              Back
            </button>
          </div>
        </form>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      mode="login"
      title="Welcome back"
      subtitle="Sign in to your account"
      errorMessage={error ? ((error as Error).message || "Invalid email or password") : undefined}
    >
      <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
        <div className="space-y-1.5">
          <label htmlFor="email" className="block text-sm font-medium">Email</label>
          <input
            id="email"
            type="email"
            autoComplete="username"
            placeholder="you@example.com"
            className={authInputCls}
            style={authInputStyle}
            {...register("email")}
          />
          {errors.email && <p className="text-xs text-[#dc2626]">{errors.email.message}</p>}
        </div>

        <div className="space-y-1.5">
          <label htmlFor="password" className="block text-sm font-medium">Password</label>
          <div className="relative">
            <input
              id="password"
              type={showPassword ? "text" : "password"}
              autoComplete="current-password"
              placeholder="Enter your password"
              className={authInputCls + " pr-10"}
              style={authInputStyle}
              {...register("password")}
            />
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              className="absolute right-3 top-1/2 -translate-y-1/2 opacity-60 hover:opacity-100"
              aria-label={showPassword ? "Hide password" : "Show password"}
            >
              {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>
          {errors.password && <p className="text-xs text-[#dc2626]">{errors.password.message}</p>}
        </div>

        <AuthSubmit disabled={isPending}>
          {isPending ? (<><Loader2 className="h-4 w-4 animate-spin" /> Signing in…</>) : "Sign In"}
        </AuthSubmit>
      </form>
    </AuthShell>
  );
}
`
}

func desktopClientRegisterRoute() string {
	return `import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Loader2 } from "lucide-react";
import { useRegister } from "@/hooks/use-auth";
import { AuthShell } from "@/components/auth/AuthShell";
import { authInputCls, authInputStyle, AuthSubmit } from "@/components/auth/AuthField";
import { PasswordStrength } from "@/components/password-strength";

export const Route = createFileRoute("/auth/register")({
  component: RegisterPage,
});

const RegisterSchema = z.object({
  first_name: z.string().min(1, "Required"),
  last_name: z.string().min(1, "Required"),
  email: z.string().email("Invalid email"),
  password: z.string().min(8, "Minimum 8 characters"),
});

type RegisterInput = z.infer<typeof RegisterSchema>;

function RegisterPage() {
  const navigate = useNavigate();
  const { mutate: registerUser, isPending, error } = useRegister();

  const { register, handleSubmit, watch, formState: { errors } } = useForm<RegisterInput>({
    resolver: zodResolver(RegisterSchema),
  });

  const onSubmit = (data: RegisterInput) => {
    registerUser(data, { onSuccess: () => navigate({ to: "/app" }) });
  };

  return (
    <AuthShell
      mode="sign-up"
      title="Create your account"
      subtitle="Get started in less than a minute"
      errorMessage={error ? ((error as Error).message || "Could not create your account") : undefined}
    >
      <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
        <div className="grid grid-cols-2 gap-3">
          <div className="space-y-1.5">
            <label className="block text-sm font-medium">First name</label>
            <input type="text" placeholder="Jane" className={authInputCls} style={authInputStyle} {...register("first_name")} />
            {errors.first_name && <p className="text-xs text-[#dc2626]">{errors.first_name.message}</p>}
          </div>
          <div className="space-y-1.5">
            <label className="block text-sm font-medium">Last name</label>
            <input type="text" placeholder="Doe" className={authInputCls} style={authInputStyle} {...register("last_name")} />
            {errors.last_name && <p className="text-xs text-[#dc2626]">{errors.last_name.message}</p>}
          </div>
        </div>

        <div className="space-y-1.5">
          <label className="block text-sm font-medium">Email</label>
          <input type="email" autoComplete="username" placeholder="you@example.com" className={authInputCls} style={authInputStyle} {...register("email")} />
          {errors.email && <p className="text-xs text-[#dc2626]">{errors.email.message}</p>}
        </div>

        <div className="space-y-1.5">
          <label className="block text-sm font-medium">Password</label>
          <input type="password" autoComplete="new-password" aria-describedby="password-strength" placeholder="At least 8 characters" className={authInputCls} style={authInputStyle} {...register("password")} />
          {errors.password && <p className="text-xs text-[#dc2626]">{errors.password.message}</p>}
          <PasswordStrength
            value={watch("password") ?? ""}
            about={[watch("email") ?? "", watch("first_name") ?? "", watch("last_name") ?? ""]}
          />
        </div>

        <AuthSubmit disabled={isPending}>
          {isPending ? (<><Loader2 className="h-4 w-4 animate-spin" /> Creating account…</>) : "Create account"}
        </AuthSubmit>
      </form>
    </AuthShell>
  );
}
`
}
func desktopClientAppLayoutRoute() string {
	return `import { Outlet, createFileRoute, redirect } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { TitleBar } from "@/components/layout/title-bar";
import { Sidebar } from "@/components/layout/sidebar";
import { Topbar } from "@/components/layout/topbar";
import { CommandPalette } from "@/components/layout/command-palette";
import { QuickAccess } from "@/components/quick-access";
import { usePendingUploads } from "@/hooks/use-pending-uploads";
import { useShortcuts } from "@/lib/use-shortcuts";

export const Route = createFileRoute("/app")({
  beforeLoad: async () => {
    const { getToken } = await import("@/lib/wails-bridge");
    const token = await getToken("access_token");
    if (!token) {
      throw redirect({ to: "/auth/login" });
    }
  },
  component: AppLayout,
});

function AppLayout() {
  const [paletteOpen, setPaletteOpen] = useState(false);

  // Uploads files that were picked offline once the connection returns.
  usePendingUploads();

  // Global keyboard shortcuts
  useShortcuts({
    "mod+k": () => setPaletteOpen(true),
  });

  // Close palette on escape
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if (e.key === "Escape") setPaletteOpen(false);
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, []);

  return (
    <div className="flex flex-col h-screen bg-background">
      {/* Frameless title bar */}
      <TitleBar />

      <div className="flex flex-1 overflow-hidden">
        {/* Fixed desktop sidebar (NOT collapsible — desktop has room) */}
        <Sidebar />

        <div className="flex-1 flex flex-col overflow-hidden">
          {/* Topbar: search, notifications, theme, user */}
          <Topbar onOpenPalette={() => setPaletteOpen(true)} />

          {/* Main content — 32px padding (more negative space than web) */}
          <main className="flex-1 overflow-auto p-content">
            <Outlet />
          </main>
        </div>
      </div>

      {/* Command palette (Cmd+K) */}
      <CommandPalette open={paletteOpen} onOpenChange={setPaletteOpen} />

      {/* Floating quick-access button (configurable) */}
      <QuickAccess />
    </div>
  );
}
`
}

func desktopClientDashboardRoute() string {
	return `import { useMemo } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import {
  AreaChart, Area, CartesianGrid, ResponsiveContainer,
  Tooltip, XAxis, YAxis, PieChart, Pie, Cell,
} from "recharts";
import {
  Activity as ActivityIcon, ArrowUpRight, Users, Bell,
  TrendingUp, Database, ChevronRight,
} from "lucide-react";
import { useMe } from "@/hooks/use-auth";
import { apiClient } from "@/lib/api-client";
import { NAV_SECTIONS } from "@/lib/nav-config";
import { useSyncStatus } from "@/hooks/use-sync-status";
import { PageHeader } from "@/components/layout/page-header";

// The desktop dashboard mirrors the admin panel's "captivating" dashboard:
// a time-of-day greeting, four stat tiles, a 7-day activity area chart, a
// severity donut, a recent-activity feed, and quick-access resource tiles.
// It stays offline-first: every API query falls back to zero/empty on error
// (i.e. when the app is offline), so the dashboard never blanks out.

export const Route = createFileRoute("/app/")({
  component: DashboardPage,
});

interface ActivityRow {
  id: string;
  action: string;
  severity: "info" | "warn" | "critical";
  summary: string;
  ip_address: string;
  created_at: string;
}

// Resource tiles come from the local nav config (the "Manage" section) so
// they render instantly and work fully offline.
const resourceNav = NAV_SECTIONS.find((s) => s.title === "Manage")?.items ?? [];

function DashboardPage() {
  const { data: user } = useMe();
  const { status: sync } = useSyncStatus();
  const online = sync.reachable && !sync.force_offline;

  const greeting = (() => {
    const h = new Date().getHours();
    if (h < 12) return "Good morning";
    if (h < 17) return "Good afternoon";
    return "Good evening";
  })();

  const userCount = useQuery<number>({
    queryKey: ["dashboard", "users"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<{ meta?: { total: number } }>("/users?page_size=1");
        return data.meta?.total || 0;
      } catch {
        return 0;
      }
    },
    refetchInterval: 60_000,
  });

  const activityStats = useQuery<{ info: number; warn: number; critical: number; total: number }>({
    queryKey: ["dashboard", "activity-stats"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<{ data: { info: number; warn: number; critical: number; total: number } }>("/user-activity/stats");
        return data.data;
      } catch {
        return { info: 0, warn: 0, critical: 0, total: 0 };
      }
    },
    refetchInterval: 60_000,
  });

  const notifications = useQuery<number>({
    queryKey: ["dashboard", "notifications-unread"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<{ unread: number }>("/notifications");
        return data.unread || 0;
      } catch {
        return 0;
      }
    },
    refetchInterval: 60_000,
  });

  const recentActivity = useQuery<ActivityRow[]>({
    queryKey: ["dashboard", "recent-activity"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<{ data: ActivityRow[] }>("/user-activity?page_size=8");
        return data.data;
      } catch {
        return [];
      }
    },
    refetchInterval: 60_000,
  });

  // 7-day activity series. Real data would come from an /api/dashboard
  // endpoint; the shape is pre-built so swapping it in is a one-line change.
  const weekSeries = useMemo(() => {
    const today = new Date();
    return Array.from({ length: 7 }).map((_, i) => {
      const d = new Date(today);
      d.setDate(today.getDate() - (6 - i));
      return {
        day: d.toLocaleDateString(undefined, { weekday: "short" }),
        events: Math.round(20 + Math.random() * 80),
      };
    });
  }, []);

  const severitySeries = useMemo(() => {
    const s = activityStats.data;
    if (!s || s.total === 0) return [{ name: "Info", value: 1, color: "var(--accent)" }];
    return [
      { name: "Info", value: s.info, color: "var(--accent)" },
      { name: "Warn", value: s.warn, color: "#D97706" },
      { name: "Critical", value: s.critical, color: "#DC2626" },
    ].filter((d) => d.value > 0);
  }, [activityStats.data]);

  const chartTooltip = {
    contentStyle: {
      background: "var(--bg-elevated)",
      border: "1px solid var(--border)",
      borderRadius: 8,
      fontSize: 12,
    },
    labelStyle: { color: "var(--text-secondary)" },
    itemStyle: { color: "var(--text-foreground)" },
  };

  return (
    <div>
      <PageHeader
        title={greeting + ", " + (user?.first_name || "there")}
        description="Here's a snapshot of what's happening across your app right now."
      />


      {/* Stat tiles */}
      <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <StatTile
          label="Users"
          value={userCount.data ?? 0}
          icon={<Users className="h-4 w-4" />}
          to="/app/categories"
          accent="default"
        />
        <StatTile
          label="Events (24h)"
          value={activityStats.data?.total ?? 0}
          icon={<ActivityIcon className="h-4 w-4" />}
          accent="default"
          sublabel={(activityStats.data?.critical ?? 0) > 0 ? activityStats.data!.critical + " critical" : "All clear"}
          sublabelTone={(activityStats.data?.critical ?? 0) > 0 ? "danger" : "success"}
        />
        <StatTile
          label="Notifications"
          value={notifications.data ?? 0}
          icon={<Bell className="h-4 w-4" />}
          accent={notifications.data ? "warning" : "default"}
          sublabel={notifications.data ? "unread" : "you're caught up"}
        />
        <StatTile
          label="Sync status"
          value={online ? "Online" : "Offline"}
          icon={<Database className="h-4 w-4" />}
          to="/app/sync"
          accent={online ? "success" : "warning"}
          sublabel={(sync.pending ?? 0) > 0 ? sync.pending + " pending" : "all synced"}
          sublabelTone={(sync.pending ?? 0) > 0 ? "danger" : "muted"}
        />
      </div>

      {/* Charts row */}
      <div className="mt-6 grid grid-cols-1 gap-4 lg:grid-cols-3">
        <div className="rounded-xl border border-border bg-surface-3 p-5 lg:col-span-2">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <p className="text-sm font-semibold text-foreground">Activity, past 7 days</p>
              <p className="text-xs text-foreground-muted">Events recorded per day across the platform</p>
            </div>
            <TrendingUp className="h-4 w-4 text-foreground-muted" />
          </div>
          <div className="h-56 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={weekSeries}>
                <defs>
                  <linearGradient id="activityFill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="var(--accent)" stopOpacity={0.35} />
                    <stop offset="100%" stopColor="var(--accent)" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
                <XAxis dataKey="day" stroke="var(--text-muted)" fontSize={11} tickLine={false} axisLine={false} />
                <YAxis stroke="var(--text-muted)" fontSize={11} tickLine={false} axisLine={false} />
                <Tooltip {...chartTooltip} />
                <Area type="monotone" dataKey="events" stroke="var(--accent)" strokeWidth={2} fill="url(#activityFill)" />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>

        <div className="rounded-xl border border-border bg-surface-3 p-5">
          <div className="mb-4">
            <p className="text-sm font-semibold text-foreground">Severity mix</p>
            <p className="text-xs text-foreground-muted">Past 24 hours</p>
          </div>
          <div className="h-48 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <PieChart>
                <Pie data={severitySeries} dataKey="value" innerRadius={40} outerRadius={70} paddingAngle={2}>
                  {severitySeries.map((s, i) => <Cell key={i} fill={s.color} />)}
                </Pie>
                <Tooltip {...chartTooltip} />
              </PieChart>
            </ResponsiveContainer>
          </div>
          <ul className="mt-2 space-y-1.5 text-xs">
            {severitySeries.map((s) => (
              <li key={s.name} className="flex items-center justify-between">
                <span className="flex items-center gap-2 text-foreground-secondary">
                  <span className="inline-block h-2 w-2 rounded-full" style={{ background: s.color }} />
                  {s.name}
                </span>
                <span className="font-semibold text-foreground">{s.value}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>

      {/* Recent activity feed */}
      <div className="mt-6 rounded-xl border border-border bg-surface-3">
        <header className="flex items-center justify-between border-b border-border px-5 py-3.5">
          <div>
            <p className="text-sm font-semibold text-foreground">Recent activity</p>
            <p className="text-xs text-foreground-muted">Latest 8 events across the platform</p>
          </div>
        </header>
        {recentActivity.isLoading ? (
          <div className="px-5 py-12 text-center text-sm text-foreground-muted">Loading...</div>
        ) : (recentActivity.data ?? []).length === 0 ? (
          <div className="px-5 py-12 text-center text-sm text-foreground-muted">No activity yet.</div>
        ) : (
          <ul className="divide-y divide-border">
            {(recentActivity.data ?? []).map((row) => (
              <li key={row.id} className="flex items-start gap-3 px-5 py-3 text-sm">
                <SeverityDot severity={row.severity} />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-foreground">{row.summary}</p>
                  <p className="text-xs text-foreground-muted">
                    <code className="font-mono">{row.action}</code>
                    {row.ip_address && (
                      <span title={row.ip_address}>
                        {" · "}
                        {row.ip_address === "::1" || row.ip_address === "127.0.0.1" ? "localhost" : row.ip_address}
                      </span>
                    )}
                  </p>
                </div>
                <span className="shrink-0 text-xs text-foreground-muted">{timeAgo(row.created_at)}</span>
              </li>
            ))}
          </ul>
        )}
      </div>

      {/* Quick access tiles */}
      {resourceNav.length > 0 && (
        <div className="mt-6">
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-wide text-foreground-muted">Quick access</h2>
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-4">
            {resourceNav.map((r) => {
              const Icon = r.icon;
              return (
                <Link
                  key={r.to}
                  to={r.to}
                  className="group rounded-xl border border-border bg-surface-3 p-4 transition-colors hover:bg-surface-hover"
                >
                  <div className="mb-2 inline-flex h-9 w-9 items-center justify-center rounded-lg bg-accent/10 text-accent-text">
                    <Icon className="h-4 w-4" />
                  </div>
                  <p className="text-sm font-semibold text-foreground group-hover:text-accent">{r.label}</p>
                  <p className="text-xs text-foreground-muted">Manage {r.label.toLowerCase()}</p>
                </Link>
              );
            })}
            <Link
              to="/app/sync"
              className="group rounded-xl border border-dashed border-border bg-surface-3 p-4 transition-colors hover:bg-surface-hover"
            >
              <div className="mb-2 inline-flex h-9 w-9 items-center justify-center rounded-lg bg-surface-hover text-foreground-secondary">
                <ChevronRight className="h-4 w-4" />
              </div>
              <p className="text-sm font-semibold text-foreground group-hover:text-accent">Sync center</p>
              <p className="text-xs text-foreground-muted">Offline status &amp; pending changes</p>
            </Link>
          </div>
        </div>
      )}
    </div>
  );
}

interface StatTileProps {
  label: string;
  value: number | string;
  icon: React.ReactNode;
  to?: string;
  accent: "default" | "success" | "warning" | "danger";
  sublabel?: string;
  sublabelTone?: "success" | "danger" | "muted";
}

const accentClass: Record<StatTileProps["accent"], string> = {
  default: "bg-accent/10 text-accent-text",
  success: "bg-success/10 text-success-text",
  warning: "bg-warning/10 text-warning-text",
  danger: "bg-danger/10 text-danger-text",
};

const sublabelClass: Record<NonNullable<StatTileProps["sublabelTone"]>, string> = {
  success: "text-success-text",
  danger: "text-danger-text",
  muted: "text-foreground-muted",
};

function StatTile({ label, value, icon, to, accent, sublabel, sublabelTone = "muted" }: StatTileProps) {
  const inner = (
    <>
      <div className="flex items-center justify-between">
        <span className={"inline-flex h-9 w-9 items-center justify-center rounded-lg " + accentClass[accent]}>{icon}</span>
        {to && <ArrowUpRight className="h-4 w-4 text-foreground-muted opacity-0 transition-opacity group-hover:opacity-100" />}
      </div>
      <p className="mt-3 text-xs font-medium uppercase tracking-wide text-foreground-muted">{label}</p>
      <p className="text-2xl font-bold text-foreground">{value}</p>
      {sublabel && <p className={"mt-1 text-xs " + sublabelClass[sublabelTone]}>{sublabel}</p>}
    </>
  );
  const cls = "group block rounded-xl border border-border bg-surface-3 p-4 transition-colors hover:bg-surface-hover";
  return to ? <Link to={to} className={cls}>{inner}</Link> : <div className={cls}>{inner}</div>;
}

const severityDotClass: Record<ActivityRow["severity"], string> = {
  info: "bg-accent",
  warn: "bg-warning",
  critical: "bg-danger",
};

function SeverityDot({ severity }: { severity: ActivityRow["severity"] }) {
  return (
    <span className="mt-1.5 inline-block h-2 w-2 shrink-0 rounded-full">
      <span className={"block h-full w-full rounded-full " + severityDotClass[severity]} />
    </span>
  );
}

function timeAgo(iso: string): string {
  const diff = Date.now() - new Date(iso).getTime();
  const sec = Math.round(diff / 1000);
  if (sec < 60) return sec + "s ago";
  const min = Math.round(sec / 60);
  if (min < 60) return min + "m ago";
  const hr = Math.round(min / 60);
  if (hr < 24) return hr + "h ago";
  return Math.round(hr / 24) + "d ago";
}
`
}

func desktopClientProfileRoute() string {
	return `import { useEffect, useRef, useState } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { User as UserIcon, Briefcase, Lock, Upload, Loader2, Save, Trash2, ShieldCheck, Copy, Check } from "lucide-react";
import { PageHeader } from "@/components/layout/page-header";
import { PasswordStrength } from "@/components/password-strength";
import { useConfirm } from "@/components/confirm-dialog";
import {
  useMe,
  useLogout,
  useTOTPStatus,
  useTOTPSetup,
  useEnableTOTP,
  useDisableTOTP,
  useRegenerateBackupCodes,
} from "@/hooks/use-auth";
import { apiClient, uploadFile } from "@/lib/api-client";

export const Route = createFileRoute("/app/profile")({
  component: ProfilePage,
});

const inputCls =
  "w-full rounded-lg border border-border bg-surface-2 px-4 py-2.5 text-[13px] text-foreground outline-none focus:border-accent focus:ring-1 focus:ring-accent";
const cardCls = "rounded-xl border border-border bg-surface p-6";

function Section({ icon: Icon, title, description, children }: { icon: any; title: string; description: string; children: React.ReactNode }) {
  return (
    <div className={cardCls}>
      <div className="mb-5 flex items-center gap-3">
        <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-accent/10 text-accent-text"><Icon className="h-4 w-4" /></span>
        <div>
          <h3 className="text-[14px] font-semibold text-foreground">{title}</h3>
          <p className="text-[12px] text-foreground-muted">{description}</p>
        </div>
      </div>
      {children}
    </div>
  );
}

/* Recovery codes exist for exactly one render - the server keeps only hashes.
   The panel therefore refuses to close until they have been copied or saved,
   because "grab them later" is not something the API can honour. */
function BackupCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const [saved, setSaved] = useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(codes.join("\n"));
    } catch {
      // Clipboard access can be refused. Mark them saved anyway - refusing
      // would trap the user in a panel with no exit, and Download still works.
    }
    setSaved(true);
  };

  const download = () => {
    const blob = new Blob([codes.join("\n") + "\n"], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "backup-codes.txt";
    a.click();
    URL.revokeObjectURL(url);
    setSaved(true);
  };

  return (
    <div className="rounded-lg border border-warning/40 bg-warning/[0.06] p-4">
      <p className="mb-1 text-[13px] font-semibold text-foreground">Save your backup codes</p>
      <p className="mb-3 text-[12px] text-foreground-muted">
        Each code works once, if you lose your authenticator. This is the only time they are
        shown.
      </p>
      <div className="mb-3 grid grid-cols-2 gap-2 font-mono text-[13px]">
        {codes.map((c) => (
          <div key={c} className="rounded bg-surface-2 px-3 py-1.5 text-center tracking-wider">
            {c}
          </div>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <button onClick={copy} className="inline-flex items-center gap-1.5 rounded-lg border border-border px-3 py-1.5 text-[13px] hover:bg-surface-hover">
          {saved ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />} Copy
        </button>
        <button onClick={download} className="rounded-lg border border-border px-3 py-1.5 text-[13px] hover:bg-surface-hover">
          Download
        </button>
        <button
          onClick={onDone}
          disabled={!saved}
          title={saved ? undefined : "Copy or download them first"}
          className="ml-auto rounded-lg bg-accent px-3 py-1.5 text-[13px] font-semibold text-white disabled:opacity-50"
        >
          I have saved them
        </button>
      </div>
    </div>
  );
}

function TwoFactorSection() {
  const { data: status, isLoading } = useTOTPStatus();
  const setup = useTOTPSetup();
  const enable = useEnableTOTP();
  const disable = useDisableTOTP();
  const regenerate = useRegenerateBackupCodes();

  const [secret, setSecret] = useState<string | null>(null);
  const [qr, setQr] = useState<string | null>(null);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [password, setPassword] = useState("");
  const [disabling, setDisabling] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const errText = (e: unknown) =>
    (e as { response?: { data?: { error?: { message?: string } } } })?.response?.data?.error
      ?.message ?? "Something went wrong";

  const startSetup = () => {
    setError(null);
    setup.mutate(undefined, {
      onSuccess: (d) => { setSecret(d.secret); setQr(d.qr_code); },
      onError: (e) => setError(errText(e)),
    });
  };

  const confirmEnable = () => {
    if (!secret) return;
    setError(null);
    enable.mutate({ secret, code }, {
      onSuccess: (d) => { setCodes(d.backup_codes); setSecret(null); setQr(null); setCode(""); },
      onError: (e) => setError(errText(e)),
    });
  };

  return (
    <Section
      icon={ShieldCheck}
      title="Two-factor authentication"
      description={
        isLoading
          ? "Checking..."
          : status?.enabled
            ? "On - a code from your authenticator app is required to sign in."
            : "Off - your password alone signs you in."
      }
    >
      <div className="space-y-4">
        {error && <p className="rounded-lg bg-danger/10 px-3 py-2 text-[12px] text-danger-text">{error}</p>}

        {codes && <BackupCodes codes={codes} onDone={() => setCodes(null)} />}

        {!isLoading && !status?.enabled && !secret && !codes && (
          <button
            onClick={startSetup}
            disabled={setup.isPending}
            className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50"
          >
            {setup.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
            Turn on two-factor
          </button>
        )}

        {secret && qr && (
          <div className="grid gap-5 sm:grid-cols-[auto_1fr]">
            {/* Rendered by the API, so no QR encoder ships in this bundle. */}
            <div className="rounded-lg border border-border bg-white p-3">
              <img src={qr} alt="Two-factor setup QR code" width={168} height={168} />
            </div>
            <div className="min-w-0 space-y-3">
              <p className="text-[12px] text-foreground-muted">
                Scan this with Google Authenticator, 1Password, Authy or similar. Cannot scan?
                Enter this key by hand:
              </p>
              <code className="block break-all rounded bg-surface-2 px-3 py-2 font-mono text-[11px] text-foreground">
                {secret}
              </code>
              <div className="flex flex-wrap items-center gap-2">
                <input
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  placeholder="000000"
                  inputMode="numeric"
                  maxLength={6}
                  className="w-32 rounded-lg border border-border bg-surface-2 px-3 py-2 text-center font-mono tracking-[0.3em] text-foreground outline-none focus:border-accent"
                />
                <button
                  onClick={confirmEnable}
                  disabled={enable.isPending || code.trim().length !== 6}
                  className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50"
                >
                  {enable.isPending && <Loader2 className="h-4 w-4 animate-spin" />} Verify and turn on
                </button>
                <button
                  onClick={() => { setSecret(null); setQr(null); setCode(""); }}
                  className="rounded-lg border border-border px-4 py-2 text-[13px] hover:bg-surface-hover"
                >
                  Cancel
                </button>
              </div>
            </div>
          </div>
        )}

        {status?.enabled && !codes && (
          <>
            <div className="flex flex-wrap items-center gap-3">
              <span className="text-[12px] text-foreground-muted">
                {status.backup_codes_remaining} backup code
                {status.backup_codes_remaining === 1 ? "" : "s"} left
              </span>
              <button
                onClick={() => regenerate.mutate(undefined, {
                  onSuccess: (d) => setCodes(d.backup_codes),
                  onError: (e) => setError(errText(e)),
                })}
                disabled={regenerate.isPending}
                className="rounded-lg border border-border px-3 py-1.5 text-[13px] hover:bg-surface-hover disabled:opacity-50"
              >
                Generate new codes
              </button>
            </div>

            <div className="border-t border-border pt-4">
              {disabling ? (
                <div className="flex flex-wrap items-center gap-2">
                  <input
                    type="password"
                    autoComplete="current-password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="Confirm your password"
                    className="w-56 rounded-lg border border-border bg-surface-2 px-3 py-2 text-[13px] text-foreground outline-none focus:border-accent"
                  />
                  <button
                    onClick={() => {
                      setError(null);
                      disable.mutate(password, {
                        onSuccess: () => { setDisabling(false); setPassword(""); },
                        onError: (e) => setError(errText(e)),
                      });
                    }}
                    disabled={disable.isPending || !password}
                    className="rounded-lg bg-danger px-4 py-2 text-[13px] font-semibold text-white disabled:opacity-50"
                  >
                    Turn off two-factor
                  </button>
                  <button
                    onClick={() => { setDisabling(false); setPassword(""); }}
                    className="rounded-lg border border-border px-4 py-2 text-[13px] hover:bg-surface-hover"
                  >
                    Cancel
                  </button>
                </div>
              ) : (
                <button onClick={() => setDisabling(true)} className="text-[13px] text-danger hover:underline">
                  Turn off two-factor authentication
                </button>
              )}
            </div>
          </>
        )}
      </div>
    </Section>
  );
}

function ProfilePage() {
  const { data: user } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const { mutate: logout } = useLogout();
  const askConfirm = useConfirm();
  const avatarRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);

  const [firstName, setFirstName] = useState("");
  const [lastName, setLastName] = useState("");
  const [email, setEmail] = useState("");
  const [jobTitle, setJobTitle] = useState("");
  const [bio, setBio] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [pwError, setPwError] = useState("");

  useEffect(() => {
    if (!user) return;
    setFirstName(user.first_name ?? "");
    setLastName(user.last_name ?? "");
    setEmail(user.email ?? "");
    setJobTitle((user as any).job_title ?? "");
    setBio((user as any).bio ?? "");
  }, [user]);

  const update = useMutation({
    mutationFn: (data: Record<string, unknown>) => apiClient.put("/profile", data),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["me"] }),
  });
  const del = useMutation({
    mutationFn: () => apiClient.delete("/profile"),
    onSuccess: () => logout(undefined, { onSuccess: () => navigate({ to: "/auth/login" }) }),
  });

  const onAvatar = async (file: File) => {
    setUploading(true);
    try {
      const ref = await uploadFile(file);
      update.mutate({ avatar: ref.url });
    } finally {
      setUploading(false);
      if (avatarRef.current) avatarRef.current.value = "";
    }
  };

  const savePassword = () => {
    setPwError("");
    if (password.length < 8) { setPwError("Password must be at least 8 characters"); return; }
    if (password !== confirm) { setPwError("Passwords do not match"); return; }
    update.mutate({ password }, { onSuccess: () => { setPassword(""); setConfirm(""); } });
  };

  const avatarUrl = (user as any)?.avatar as string | undefined;

  return (
    <div>
      <PageHeader title="Profile" description="Manage your personal details, job profile, and password." />

      <div className="mt-6 max-w-3xl space-y-4">
        {/* Profile picture */}
        <div className={cardCls}>
          <div className="flex items-center gap-4">
            <div className="flex h-16 w-16 items-center justify-center overflow-hidden rounded-xl bg-accent/20">
              {avatarUrl ? <img src={avatarUrl} alt="" className="h-full w-full object-cover" /> : <span className="text-xl font-semibold text-accent">{user?.first_name?.charAt(0)?.toUpperCase() || "?"}</span>}
            </div>
            <div className="min-w-0 flex-1">
              <p className="text-[16px] font-semibold text-foreground">{user?.first_name} {user?.last_name}</p>
              <p className="text-[13px] text-foreground-secondary">{user?.email}</p>
              <p className="mt-0.5 text-[11px] font-semibold uppercase tracking-wider text-accent">{user?.role}</p>
            </div>
            <input ref={avatarRef} type="file" accept="image/*" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; if (f) onAvatar(f); }} />
            <button onClick={() => avatarRef.current?.click()} disabled={uploading} className="flex items-center gap-2 rounded-lg bg-accent px-3 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50">
              {uploading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Upload className="h-4 w-4" />} Upload new
            </button>
          </div>
        </div>

        {/* Personal */}
        <Section icon={UserIcon} title="Personal information" description="Your name and primary email address.">
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wider text-foreground-muted">First name</label>
                <input value={firstName} onChange={(e) => setFirstName(e.target.value)} className={inputCls} />
              </div>
              <div>
                <label className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wider text-foreground-muted">Last name</label>
                <input value={lastName} onChange={(e) => setLastName(e.target.value)} className={inputCls} />
              </div>
            </div>
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wider text-foreground-muted">Email</label>
              <input type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} className={inputCls} />
            </div>
            <div className="flex justify-end">
              <button onClick={() => update.mutate({ first_name: firstName, last_name: lastName, email })} disabled={update.isPending} className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50">
                <Save className="h-4 w-4" /> Save changes
              </button>
            </div>
          </div>
        </Section>

        {/* Professional */}
        <Section icon={Briefcase} title="Professional information" description="What you do, and a short bio teammates and customers can see.">
          <div className="space-y-4">
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wider text-foreground-muted">Job title</label>
              <input value={jobTitle} onChange={(e) => setJobTitle(e.target.value)} placeholder="Software Engineer" className={inputCls} />
            </div>
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wider text-foreground-muted">Bio</label>
              <textarea value={bio} onChange={(e) => setBio(e.target.value)} rows={4} placeholder="A short bio about yourself..." className={inputCls} />
            </div>
            <div className="flex justify-end">
              <button onClick={() => update.mutate({ job_title: jobTitle, bio })} disabled={update.isPending} className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50">
                <Save className="h-4 w-4" /> Save changes
              </button>
            </div>
          </div>
        </Section>

        {/* Password */}
        <Section icon={Lock} title="Password" description="Choose a new password that's at least 8 characters long.">
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wider text-foreground-muted">New password</label>
                <input type="password" autoComplete="new-password" aria-describedby="password-strength" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="At least 8 characters" className={inputCls} />
              </div>
              <div>
                <label className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wider text-foreground-muted">Confirm password</label>
                <input type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} placeholder="Re-enter your password" className={inputCls} />
              </div>
            </div>
            <PasswordStrength value={password} />
            {pwError && <p className="text-[12px] text-danger">{pwError}</p>}
            <div className="flex justify-end">
              <button onClick={savePassword} disabled={update.isPending} className="flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50">
                <Lock className="h-4 w-4" /> Update password
              </button>
            </div>
          </div>
        </Section>

        <TwoFactorSection />

        {/* Delete account */}
        <div className="rounded-xl border border-danger/30 bg-danger/5 p-6">
          <div className="flex items-center justify-between gap-4">
            <div>
              <h3 className="text-[14px] font-semibold text-foreground">Delete account</h3>
              <p className="text-[12px] text-foreground-muted">Permanently remove your account and all associated data. This action cannot be undone.</p>
            </div>
            <button onClick={async () => { if (await askConfirm({ title: "Delete account", message: "Permanently remove your account and all associated data. This action cannot be undone.", danger: true, confirmLabel: "Delete account" })) del.mutate(); }} className="flex shrink-0 items-center gap-2 rounded-lg border border-danger/40 px-4 py-2 text-[13px] font-semibold text-danger-text hover:bg-danger/10">
              <Trash2 className="h-4 w-4" /> Delete account
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
`
}

func desktopClientSettingsRoute() string {
	return `import { createFileRoute } from "@tanstack/react-router";
import { PageHeader } from "@/components/layout/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { useTheme } from "@/lib/theme-provider";
import { Moon, Sun } from "lucide-react";
import { OfflineModeToggle } from "@/components/offline-mode-toggle";
import { QuickAccessSettings } from "@/components/quick-access";

export const Route = createFileRoute("/app/settings")({
  component: SettingsPage,
});

function SettingsPage() {
  const { theme, setTheme } = useTheme();

  return (
    <div>
      <PageHeader title="Settings" description="Configure your desktop app" />

      <div className="mt-6 max-w-2xl space-y-4">
        <Card>
          <CardContent className="p-6">
            <div>
              <h3 className="text-[15px] font-semibold text-foreground">Sync &amp; Offline</h3>
              <p className="mt-1 mb-4 text-[13px] text-foreground-secondary">
                By default the app works online and mirrors your data locally.
                Switch to offline to keep working against the local copy — your
                changes queue up and sync automatically when you switch back.
              </p>
              <OfflineModeToggle />
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-6">
            <div className="flex items-center justify-between">
              <div>
                <h3 className="text-[15px] font-semibold text-foreground">Appearance</h3>
                <p className="mt-1 text-[13px] text-foreground-secondary">
                  Choose your preferred theme
                </p>
              </div>
              <button
                onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
                className="flex items-center gap-2 rounded-lg border border-border bg-surface-2 px-3 h-9 text-[13px] font-medium text-foreground hover:bg-surface-hover transition-colors"
              >
                {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
                {theme === "dark" ? "Light" : "Dark"}
              </button>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-6">
            <QuickAccessSettings />
          </CardContent>
        </Card>

        <Card>
          <CardContent className="p-6">
            <h3 className="text-[15px] font-semibold text-foreground">Keyboard Shortcuts</h3>
            <p className="mt-1 text-[13px] text-foreground-secondary">
              Global shortcuts available everywhere in the app.
            </p>
            <div className="mt-4 space-y-2 text-[13px]">
              <div className="flex items-center justify-between">
                <span className="text-foreground-secondary">Command palette</span>
                <kbd className="rounded border border-border bg-surface-2 px-1.5 py-0.5 text-[11px] font-mono">⌘K</kbd>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-foreground-secondary">Settings</span>
                <kbd className="rounded border border-border bg-surface-2 px-1.5 py-0.5 text-[11px] font-mono">⌘,</kbd>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-foreground-secondary">Logout</span>
                <kbd className="rounded border border-border bg-surface-2 px-1.5 py-0.5 text-[11px] font-mono">⌘L</kbd>
              </div>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
`
}

// ═══════════════════════════════════════════════════════════════════
// Layout components
// ═══════════════════════════════════════════════════════════════════

func desktopClientTitleBar(opts Options) string {
	return `import { Minus, Square, X } from "lucide-react";
import { useEffect, useState } from "react";
import {
  minimise,
  toggleMaximise,
  closeWindow,
  getPlatform,
} from "@/lib/wails-bridge";
import { useOnlineStatus } from "@/hooks/use-online-status";
import { SyncButton } from "@/components/sync-button";
import { getSyncTables } from "@/lib/wails-bridge";

interface TitleBarProps {
  showSidebarControls?: boolean;
}

// Frameless title bar with drag region and OS-specific window controls.
// macOS: traffic lights on the left. Windows/Linux: min/max/close on the right.
export function TitleBar({ showSidebarControls: _ = true }: TitleBarProps) {
  const [platform, setPlatform] = useState<"darwin" | "windows" | "linux">("windows");
  // Sync tables are owned by the Go side (grit generate resource appends to
  // them), so read them at runtime rather than hardcoding a list here.
  const [syncTables, setSyncTables] = useState<string[]>([]);

  useEffect(() => {
    getPlatform().then(setPlatform);
    getSyncTables().then(setSyncTables).catch(() => {});
  }, []);

  const isMac = platform === "darwin";

  return (
    <div
      className="drag-region flex h-titlebar shrink-0 items-center justify-between border-b border-border-subtle bg-surface px-3 select-none"
    >
      {/* Left: macOS traffic lights OR spacer on Win/Linux */}
      <div className="flex items-center gap-2">
        {isMac ? (
          <div className="flex items-center gap-2">
            <MacTrafficLight color="close" onClick={closeWindow} />
            <MacTrafficLight color="minimise" onClick={minimise} />
            <MacTrafficLight color="maximise" onClick={toggleMaximise} />
          </div>
        ) : (
          <div className="flex items-center gap-2 pl-2">
            <div className="h-6 w-6 rounded-md bg-accent flex items-center justify-center">
              <span className="text-[11px] font-bold text-white">` + projectInitial(opts) + `</span>
            </div>
            <span className="text-[13px] font-medium text-foreground">` + opts.ProjectName + `</span>
          </div>
        )}
      </div>

      {/* Center: app name (macOS only, since controls are on left) */}
      {isMac && (
        <div className="text-[13px] font-medium text-foreground-secondary">` + opts.ProjectName + `</div>
      )}

      {/* Right: sync button + connection indicator + (on Windows/Linux) window controls */}
      <div className="no-drag flex items-center">
        <SyncButton tables={syncTables} />
        <ConnectionIndicator />
        {!isMac && (
          <>
            <WinControl icon={<Minus className="h-3.5 w-3.5" />} onClick={minimise} />
            <WinControl icon={<Square className="h-3 w-3" />} onClick={toggleMaximise} />
            <WinControl icon={<X className="h-4 w-4" />} onClick={closeWindow} variant="close" />
          </>
        )}
      </div>
    </div>
  );
}

// ConnectionIndicator renders a small colored dot reflecting whether the
// API is reachable. Green = healthy, amber = no network or API unreachable.
// Hover for last-checked timestamp.
function ConnectionIndicator() {
  const { isOnline, lastCheckedAt } = useOnlineStatus();
  const label = isOnline ? "Connected" : "Reconnecting...";
  const checked = lastCheckedAt ? lastCheckedAt.toLocaleTimeString() : "...";
  return (
    <div
      role="group"
      className="flex h-titlebar items-center px-3"
      title={` + "`" + `${label} (last check: ${checked})` + "`" + `}
      aria-label={label}
    >
      <span
        className={` + "`" + `h-2 w-2 rounded-full transition-colors ${
          isOnline ? "bg-success animate-none" : "bg-warning animate-pulse"
        }` + "`" + `}
      />
    </div>
  );
}

function MacTrafficLight({
  color,
  onClick,
}: {
  color: "close" | "minimise" | "maximise";
  onClick: () => void;
}) {
  const bg = {
    close: "bg-[#ff5f57] hover:bg-[#ff5f57]/80",
    minimise: "bg-[#febc2e] hover:bg-[#febc2e]/80",
    maximise: "bg-[#28c840] hover:bg-[#28c840]/80",
  }[color];

  return (
    <button
      onClick={onClick}
      className={` + "`" + `no-drag h-3 w-3 rounded-full transition-colors ${bg}` + "`" + `}
      aria-label={color}
    />
  );
}

function WinControl({
  icon,
  onClick,
  variant = "default",
}: {
  icon: React.ReactNode;
  onClick: () => void;
  variant?: "default" | "close";
}) {
  const hoverClass =
    variant === "close"
      ? "hover:bg-danger hover:text-white"
      : "hover:bg-surface-hover";

  return (
    <button
      onClick={onClick}
      className={` + "`" + `flex h-titlebar w-12 items-center justify-center text-foreground-secondary transition-colors ${hoverClass}` + "`" + `}
    >
      {icon}
    </button>
  );
}
`
}

func desktopClientSidebar() string {
	return `import { Link, useRouterState } from "@tanstack/react-router";
import { Home, User, Settings, LayoutGrid } from "lucide-react";

// Fixed-width desktop sidebar. NOT collapsible — desktop windows are wide
// enough, and a fixed sidebar is more predictable for power users.
export function Sidebar() {
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  const items = [
    { to: "/app", label: "Dashboard", icon: Home },
    { to: "/app/profile", label: "Profile", icon: User },
    { to: "/app/settings", label: "Settings", icon: Settings },
  ];

  return (
    <aside className="w-sidebar shrink-0 border-r border-border-subtle bg-surface flex flex-col">
      {/* Workspace header */}
      <div className="px-4 py-3 border-b border-border-subtle">
        <div className="flex items-center gap-2">
          <div className="h-7 w-7 rounded-md bg-accent/10 flex items-center justify-center">
            <LayoutGrid className="h-3.5 w-3.5 text-accent" />
          </div>
          <span className="text-[13px] font-semibold text-foreground">Workspace</span>
        </div>
      </div>

      {/* Nav */}
      <nav className="flex-1 p-3 space-y-0.5">
        {items.map((item) => {
          const Icon = item.icon;
          const active = pathname === item.to || (item.to !== "/app" && pathname.startsWith(item.to));
          return (
            <Link
              key={item.to}
              to={item.to}
              className={` + "`" + `flex items-center gap-3 rounded-lg px-3 py-2 text-[13px] font-medium transition-colors ${
                active
                  ? "bg-accent/10 text-accent-text"
                  : "text-foreground-secondary hover:bg-surface-hover hover:text-foreground"
              }` + "`" + `}
            >
              <Icon className="h-4 w-4 shrink-0" />
              {item.label}
            </Link>
          );
        })}
      </nav>

      {/* Footer */}
      <div className="px-4 py-3 border-t border-border-subtle text-[11px] text-foreground-muted">
        Built with Grit
      </div>
    </aside>
  );
}
`
}

func desktopClientTopbar() string {
	return `import { Search } from "lucide-react";

interface TopbarProps {
  onOpenPalette: () => void;
}

// Slim top bar: just the ⌘K search/command-palette trigger. The standard
// action cluster (refresh · theme · New · notifications · user menu) lives in
// each page's <PageHeader>, matching the admin panel.
export function Topbar({ onOpenPalette }: TopbarProps) {
  return (
    <header className="flex h-14 shrink-0 items-center border-b border-border-subtle bg-background px-6">
      <button
        onClick={onOpenPalette}
        className="flex h-9 w-80 items-center gap-2 rounded-lg border border-border bg-surface-2 px-3 text-[13px] text-foreground-muted transition-colors hover:bg-surface-hover"
      >
        <Search className="h-3.5 w-3.5" />
        <span>Search or jump to...</span>
        <div className="ml-auto flex items-center gap-1 font-mono text-[11px]">
          <kbd className="rounded bg-surface px-1 py-0.5">⌘K</kbd>
        </div>
      </button>
    </header>
  );
}
`
}

func desktopClientPageHeader() string {
	return `import { useState } from "react";
import type { LucideIcon } from "lucide-react";
import { TrendingUp, TrendingDown, RefreshCw, Bell, Sun, Moon, User, Settings, LogOut } from "lucide-react";
import { useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useTheme } from "@/lib/theme-provider";
import { useMe, useLogout } from "@/hooks/use-auth";
import { cn } from "@/lib/utils";

export interface StatCard {
  label: string;
  value: string | number;
  icon?: LucideIcon;
  color?: "default" | "success" | "warning" | "danger";
  trend?: { value: number; direction: "up" | "down" };
}

interface PageHeaderProps {
  title: string;
  description?: string;
  /** Page-specific primary action(s) — e.g. a "New X" button — shown inline
      in the action cluster (the "New" slot of refresh · theme · New · bell · user). */
  actions?: React.ReactNode;
  stats?: StatCard[];
}

// PageHeader owns the standard top-right action cluster on every page (matches
// the admin panel): refresh, theme switcher, [page action], notifications,
// user menu. Pages pass their primary CTA via the actions prop.
export function PageHeader({ title, description, actions, stats }: PageHeaderProps) {
  return (
    <div className="mb-8">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 flex-1">
          <h1 className="text-2xl font-bold tracking-tight text-foreground">{title}</h1>
          {description && (
            <p className="mt-1 text-[14px] text-foreground-secondary">{description}</p>
          )}
        </div>
        <HeaderActions>{actions}</HeaderActions>
      </div>

      {stats && stats.length > 0 && (
        <div className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {stats.map((stat, i) => (
            <StatCardItem key={i} stat={stat} />
          ))}
        </div>
      )}
    </div>
  );
}

const iconBtn =
  "flex h-9 w-9 items-center justify-center rounded-lg text-foreground-secondary transition-colors hover:bg-surface-hover hover:text-foreground";

function HeaderActions({ children }: { children?: React.ReactNode }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const { theme, setTheme } = useTheme();
  const { data: user } = useMe();
  const { mutate: logout } = useLogout();
  const [spinning, setSpinning] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);

  const refresh = () => {
    setSpinning(true);
    qc.invalidateQueries();
    setTimeout(() => setSpinning(false), 600);
  };

  return (
    <div className="flex shrink-0 items-center gap-1.5">
      <button onClick={refresh} className={iconBtn} title="Refresh" aria-label="Refresh">
        <RefreshCw className={cn("h-4 w-4", spinning && "animate-spin")} />
      </button>
      <button
        onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
        className={iconBtn}
        title="Toggle theme"
        aria-label="Toggle theme"
      >
        {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
      </button>

      {children && <div className="mx-0.5 flex items-center gap-2">{children}</div>}

      <button
        onClick={() => navigate({ to: "/app/system/notifications" })}
        className={iconBtn}
        title="Notifications"
        aria-label="Notifications"
      >
        <Bell className="h-4 w-4" />
      </button>

      <div className="relative">
        <button
          onClick={() => setMenuOpen((o) => !o)}
          className="flex h-8 w-8 items-center justify-center rounded-full bg-accent/20 transition-colors hover:bg-accent/30"
          title="Account"
        >
          <span className="text-[13px] font-semibold text-accent">
            {user?.first_name?.charAt(0)?.toUpperCase() || "?"}
          </span>
        </button>
        {menuOpen && (
          <>
            <div className="fixed inset-0 z-40" onClick={() => setMenuOpen(false)} />
            <div className="absolute right-0 top-full z-50 mt-2 w-60 overflow-hidden rounded-xl border border-border bg-surface-3 shadow-xl">
              <div className="border-b border-border-subtle px-4 py-3">
                <p className="text-[13px] font-semibold text-foreground">{user?.first_name} {user?.last_name}</p>
                <p className="truncate text-[12px] text-foreground-muted">{user?.email}</p>
              </div>
              <div className="p-1">
                <button onClick={() => { setMenuOpen(false); navigate({ to: "/app/profile" }); }} className="flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-[13px] text-foreground-secondary hover:bg-surface-hover hover:text-foreground">
                  <User className="h-4 w-4" /> Profile
                </button>
                <button onClick={() => { setMenuOpen(false); navigate({ to: "/app/settings" }); }} className="flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-[13px] text-foreground-secondary hover:bg-surface-hover hover:text-foreground">
                  <Settings className="h-4 w-4" /> Settings
                </button>
                <button onClick={() => { setMenuOpen(false); logout(undefined, { onSuccess: () => navigate({ to: "/auth/login" }) }); }} className="flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-[13px] text-danger-text hover:bg-danger/10">
                  <LogOut className="h-4 w-4" /> Log out
                </button>
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

const colorClasses: Record<string, { bg: string; text: string }> = {
  default: { bg: "bg-accent/10", text: "text-accent-text" },
  success: { bg: "bg-success/10", text: "text-success-text" },
  warning: { bg: "bg-warning/10", text: "text-warning-text" },
  danger: { bg: "bg-danger/10", text: "text-danger-text" },
};

function StatCardItem({ stat }: { stat: StatCard }) {
  const color = colorClasses[stat.color || "default"];
  const Icon = stat.icon;

  return (
    <div className="rounded-xl border border-border bg-surface p-5 transition-colors hover:border-foreground-muted/30">
      <div className="flex items-start justify-between">
        <div className="min-w-0 flex-1">
          <p className="text-[11px] font-semibold uppercase tracking-wider text-foreground-muted">
            {stat.label}
          </p>
          <div className="mt-2 flex items-baseline gap-2">
            <p className="text-2xl font-bold text-foreground tabular-nums">
              {typeof stat.value === "number" ? stat.value.toLocaleString() : stat.value}
            </p>
            {stat.trend && (
              <span
                className={` + "`" + `flex items-center gap-0.5 text-xs font-medium ${
                  stat.trend.direction === "up" ? "text-success" : "text-danger"
                }` + "`" + `}
              >
                {stat.trend.direction === "up" ? (
                  <TrendingUp className="h-3 w-3" />
                ) : (
                  <TrendingDown className="h-3 w-3" />
                )}
                {stat.trend.value}%
              </span>
            )}
          </div>
        </div>
        {Icon && (
          <div className={` + "`" + `flex h-9 w-9 items-center justify-center rounded-lg ${color.bg}` + "`" + `}>
            <Icon className={` + "`" + `h-4 w-4 ${color.text}` + "`" + `} />
          </div>
        )}
      </div>
    </div>
  );
}
`
}

func desktopClientCommandPalette() string {
	return `import { useNavigate } from "@tanstack/react-router";
import { useState, useEffect, useRef } from "react";
import { Search, Home, User, Settings, LogOut, ArrowRight } from "lucide-react";
import { useLogout } from "@/hooks/use-auth";

interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function CommandPalette({ open, onOpenChange }: CommandPaletteProps) {
  const navigate = useNavigate();
  const { mutate: logout } = useLogout();
  const [query, setQuery] = useState("");
  const [selectedIndex, setSelectedIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const go = (to: string) => {
    navigate({ to });
    onOpenChange(false);
    setQuery("");
  };

  const commands = [
    { id: "dashboard", label: "Dashboard", shortcut: "G D", icon: Home, action: () => go("/app") },
    { id: "profile", label: "Profile", shortcut: "G P", icon: User, action: () => go("/app/profile") },
    { id: "settings", label: "Settings", shortcut: "⌘,", icon: Settings, action: () => go("/app/settings") },
    { id: "logout", label: "Log out", shortcut: "⌘L", icon: LogOut, action: () => { logout(undefined, { onSuccess: () => go("/auth/login") }); } },
  ];

  const filtered = commands.filter((c) =>
    c.label.toLowerCase().includes(query.toLowerCase())
  );

  useEffect(() => {
    if (open) {
      setTimeout(() => inputRef.current?.focus(), 0);
      setQuery("");
      setSelectedIndex(0);
    }
  }, [open]);

  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if (!open) return;
      if (e.key === "ArrowDown") {
        e.preventDefault();
        setSelectedIndex((i) => Math.min(i + 1, filtered.length - 1));
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        setSelectedIndex((i) => Math.max(i - 1, 0));
      } else if (e.key === "Enter") {
        e.preventDefault();
        filtered[selectedIndex]?.action();
      }
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [open, filtered, selectedIndex]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[100] flex items-start justify-center pt-[15vh] bg-black/40 backdrop-blur-sm">
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-[560px] mx-4 rounded-xl border border-border bg-surface-3 shadow-2xl overflow-hidden"
      >
        {/* Input */}
        <div className="flex items-center gap-3 border-b border-border-subtle px-4 h-12">
          <Search className="h-4 w-4 text-foreground-muted shrink-0" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => { setQuery(e.target.value); setSelectedIndex(0); }}
            placeholder="Type a command or search..."
            className="flex-1 bg-transparent text-[14px] text-foreground placeholder:text-foreground-muted focus:outline-none"
          />
          <kbd className="rounded border border-border bg-surface-2 px-1.5 py-0.5 text-[10px] font-mono text-foreground-muted">ESC</kbd>
        </div>

        {/* Results */}
        <div className="max-h-[400px] overflow-y-auto p-2">
          {filtered.length === 0 ? (
            <div className="px-4 py-8 text-center text-[13px] text-foreground-muted">
              No results for "{query}"
            </div>
          ) : (
            filtered.map((cmd, i) => {
              const Icon = cmd.icon;
              const isSelected = i === selectedIndex;
              return (
                <button
                  key={cmd.id}
                  onClick={cmd.action}
                  onMouseEnter={() => setSelectedIndex(i)}
                  className={` + "`" + `flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left transition-colors ${
                    isSelected ? "bg-accent/10" : "hover:bg-surface-hover"
                  }` + "`" + `}
                >
                  <Icon className={` + "`" + `h-4 w-4 shrink-0 ${isSelected ? "text-accent" : "text-foreground-secondary"}` + "`" + `} />
                  <span className={` + "`" + `flex-1 text-[14px] ${isSelected ? "text-foreground" : "text-foreground-secondary"}` + "`" + `}>
                    {cmd.label}
                  </span>
                  <div className="flex items-center gap-1">
                    {cmd.shortcut && (
                      <kbd className="rounded border border-border bg-surface-2 px-1.5 py-0.5 text-[11px] font-mono text-foreground-muted">
                        {cmd.shortcut}
                      </kbd>
                    )}
                    {isSelected && <ArrowRight className="h-3.5 w-3.5 text-accent" />}
                  </div>
                </button>
              );
            })
          )}
        </div>
      </div>
      <div
        className="fixed inset-0 -z-10"
        onClick={() => onOpenChange(false)}
      />
    </div>
  );
}
`
}

// ═══════════════════════════════════════════════════════════════════
// UI components (minimal — GRIT_STYLE_GUIDE tokens)
// ═══════════════════════════════════════════════════════════════════

func desktopClientButton() string {
	return `import { forwardRef } from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const buttonVariants = cva(
  "inline-flex items-center justify-center gap-1.5 rounded-lg text-[13px] font-medium transition-colors focus-visible:ring-2 focus-visible:ring-accent/20 focus-visible:outline-none disabled:opacity-50 disabled:cursor-not-allowed",
  {
    variants: {
      variant: {
        primary: "bg-accent text-accent-fg hover:bg-accent-hover",
        secondary: "border border-border bg-surface-2 text-foreground hover:bg-surface-hover",
        ghost: "text-foreground-secondary hover:bg-surface-hover hover:text-foreground",
        danger: "bg-danger text-white hover:bg-danger/90",
      },
      size: {
        sm: "h-8 px-2.5",
        md: "h-9 px-3",
        lg: "h-11 px-4 text-[14px]",
      },
    },
    defaultVariants: {
      variant: "primary",
      size: "md",
    },
  }
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, ...props }, ref) => {
    return (
      <button
        ref={ref}
        className={cn(buttonVariants({ variant, size }), className)}
        {...props}
      />
    );
  }
);
Button.displayName = "Button";
`
}

func desktopClientInput() string {
	return `import { forwardRef } from "react";
import { cn } from "@/lib/utils";

export const Input = forwardRef<
  HTMLInputElement,
  React.InputHTMLAttributes<HTMLInputElement>
>(({ className, ...props }, ref) => {
  return (
    <input
      ref={ref}
      className={cn(
        "w-full h-10 rounded-lg border border-border bg-surface-2 px-3 text-[14px] text-foreground placeholder:text-foreground-muted focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/20 transition-colors",
        className
      )}
      {...props}
    />
  );
});
Input.displayName = "Input";
`
}

func desktopClientCard() string {
	return `import { forwardRef } from "react";
import { cn } from "@/lib/utils";

export const Card = forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div
      ref={ref}
      className={cn("rounded-xl border border-border bg-surface shadow-xs", className)}
      {...props}
    />
  )
);
Card.displayName = "Card";

export const CardHeader = forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div
      ref={ref}
      className={cn("flex flex-col space-y-1.5 p-6 pb-3", className)}
      {...props}
    />
  )
);
CardHeader.displayName = "CardHeader";

export const CardTitle = forwardRef<HTMLHeadingElement, React.HTMLAttributes<HTMLHeadingElement>>(
  ({ className, ...props }, ref) => (
    <h3
      ref={ref}
      className={cn("text-[15px] font-semibold leading-none tracking-tight text-foreground", className)}
      {...props}
    />
  )
);
CardTitle.displayName = "CardTitle";

export const CardDescription = forwardRef<HTMLParagraphElement, React.HTMLAttributes<HTMLParagraphElement>>(
  ({ className, ...props }, ref) => (
    <p
      ref={ref}
      className={cn("text-[13px] text-foreground-secondary", className)}
      {...props}
    />
  )
);
CardDescription.displayName = "CardDescription";

export const CardContent = forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn("p-6 pt-3", className)} {...props} />
  )
);
CardContent.displayName = "CardContent";

export const CardFooter = forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div
      ref={ref}
      className={cn("flex items-center p-6 pt-0", className)}
      {...props}
    />
  )
);
CardFooter.displayName = "CardFooter";
`
}

func desktopClientDialog() string {
	return `import { useEffect } from "react";
import { X } from "lucide-react";
import { cn } from "@/lib/utils";

interface DialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  children: React.ReactNode;
  className?: string;
}

export function Dialog({ open, onOpenChange, children, className }: DialogProps) {
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if (e.key === "Escape") onOpenChange(false);
    };
    if (open) window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [open, onOpenChange]);

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 backdrop-blur-sm p-4"
      onClick={() => onOpenChange(false)}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className={cn(
          "relative w-full max-w-lg rounded-2xl border border-border bg-surface shadow-xl",
          className
        )}
      >
        <button
          onClick={() => onOpenChange(false)}
          className="absolute right-4 top-4 rounded-md p-1 text-foreground-muted hover:bg-surface-hover hover:text-foreground transition-colors"
          aria-label="Close"
        >
          <X className="h-4 w-4" />
        </button>
        {children}
      </div>
    </div>
  );
}

export function DialogHeader({ children }: { children: React.ReactNode }) {
  return <div className="px-6 pt-6 pb-3">{children}</div>;
}

export function DialogTitle({ children }: { children: React.ReactNode }) {
  return <h2 className="text-[17px] font-semibold text-foreground">{children}</h2>;
}

export function DialogDescription({ children }: { children: React.ReactNode }) {
  return <p className="mt-1 text-[13px] text-foreground-secondary">{children}</p>;
}

export function DialogBody({ children }: { children: React.ReactNode }) {
  return <div className="px-6 py-3">{children}</div>;
}

export function DialogFooter({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex justify-end gap-2 px-6 pb-6 pt-3">{children}</div>
  );
}
`
}

func desktopClientAvatar() string {
	return `import { cn } from "@/lib/utils";

interface AvatarProps {
  src?: string;
  alt?: string;
  fallback?: string;
  size?: "sm" | "md" | "lg";
  className?: string;
}

const sizeClasses = {
  sm: "h-7 w-7 text-[11px]",
  md: "h-9 w-9 text-[13px]",
  lg: "h-12 w-12 text-[15px]",
};

export function Avatar({ src, alt, fallback, size = "md", className }: AvatarProps) {
  if (src) {
    return (
      <img
        src={src}
        alt={alt}
        className={cn("rounded-full object-cover", sizeClasses[size], className)}
      />
    );
  }

  return (
    <div
      className={cn(
        "rounded-full bg-accent/20 flex items-center justify-center font-medium text-accent-text",
        sizeClasses[size],
        className
      )}
    >
      {fallback?.charAt(0)?.toUpperCase() || "?"}
    </div>
  );
}
`
}

func desktopClientBadge() string {
	return `import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium",
  {
    variants: {
      variant: {
        default: "bg-accent/10 text-accent-text",
        success: "bg-success/10 text-success-text",
        warning: "bg-warning/10 text-warning-text",
        danger: "bg-danger/10 text-danger-text",
        muted: "bg-surface-2 text-foreground-secondary",
      },
    },
    defaultVariants: { variant: "default" },
  }
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
`
}

// ═══════════════════════════════════════════════════════════════════
// Lib (API client, auth, shortcuts, Wails bridge)
// ═══════════════════════════════════════════════════════════════════

func desktopClientWailsBridge() string {
	return `// Wails bridge — wraps Wails runtime calls with safe fallbacks for dev mode.
//
// In production (Wails-built binary), window.go.main.App is injected.
// In dev mode (Vite running outside Wails), fall back to localStorage for
// token storage and no-op for window controls so the app still works when
// you run "pnpm dev" directly from the frontend folder.

const isWails = typeof window !== "undefined" && !!window.go?.main?.App;

// ─── Token storage (OS keychain or localStorage fallback) ─────────

export async function setToken(key: string, value: string): Promise<void> {
  if (isWails) {
    return window.go!.main.App.SetToken(key, value);
  }
  localStorage.setItem(key, value);
}

export async function getToken(key: string): Promise<string> {
  if (isWails) {
    return window.go!.main.App.GetToken(key);
  }
  return localStorage.getItem(key) || "";
}

export async function deleteToken(key: string): Promise<void> {
  if (isWails) {
    return window.go!.main.App.DeleteToken(key);
  }
  localStorage.removeItem(key);
}

// ─── Window controls ──────────────────────────────────────────────

export async function minimise(): Promise<void> {
  if (isWails) return window.go!.main.App.MinimiseWindow();
}

export async function toggleMaximise(): Promise<void> {
  if (isWails) return window.go!.main.App.ToggleMaximise();
}

export async function closeWindow(): Promise<void> {
  if (isWails) return window.go!.main.App.CloseWindow();
}

// ─── System info ──────────────────────────────────────────────────

export async function getPlatform(): Promise<"darwin" | "windows" | "linux"> {
  if (isWails) return window.go!.main.App.GetPlatform();
  // In dev (browser), detect from user agent.
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes("mac")) return "darwin";
  if (ua.includes("linux")) return "linux";
  return "windows";
}

export async function getAppVersion(): Promise<string> {
  if (isWails) return window.go!.main.App.GetAppVersion();
  return "0.1.0-dev";
}

// ─── File dialogs ─────────────────────────────────────────────────

export async function openFileDialog(title: string): Promise<string> {
  if (isWails) return window.go!.main.App.OpenFileDialog(title);
  throw new Error("openFileDialog requires Wails runtime");
}

export async function saveFileDialog(title: string, defaultFilename: string): Promise<string> {
  if (isWails) return window.go!.main.App.SaveFileDialog(title, defaultFilename);
  throw new Error("saveFileDialog requires Wails runtime");
}

// ─── Offline sync mode ────────────────────────────────────────────

export interface SyncStatus {
  reachable: boolean;
  force_offline: boolean;
  auto_sync: boolean;
  syncing: boolean;
  pending: number;
  last_sync?: string;
  last_error?: string;
  device_id?: string;
  tables?: string[];
}

// getSyncTables returns the models covered by offline sync (owned by the Go
// side so a newly generated resource is included automatically).
export async function getSyncTables(): Promise<string[]> {
  if (isWails) return window.go!.main.App.GetSyncTables();
  return [];
}

// setOfflineMode flips the manual "Work offline" switch. Turning it off
// triggers an immediate background reconcile on the Go side.
export async function setOfflineMode(offline: boolean): Promise<void> {
  if (isWails) return window.go!.main.App.SetOfflineMode(offline);
}

// getSyncStatus returns the reachable/offline/pending snapshot.
export async function getSyncStatus(): Promise<SyncStatus> {
  if (isWails) return window.go!.main.App.GetSyncStatus();
  return { reachable: true, force_offline: false, auto_sync: true, syncing: false, pending: 0 };
}

// setAutoSync toggles whether queued changes push automatically on reconnect.
export async function setAutoSync(enabled: boolean): Promise<void> {
  if (isWails) return window.go!.main.App.SetAutoSync(enabled);
}

// syncNow forces an immediate Pull+Push.
export async function syncNow(): Promise<unknown> {
  if (isWails) return window.go!.main.App.SyncNow();
  return null;
}
`
}

// desktopClientUseSyncStatus polls the Go engine's sync status so the dashboard
// toggle and any status pill stay live.
// desktopClientUsePendingUploads reconciles files that were picked while
// offline. Offline, FileDropzone stores the file inline as a data: URL. When
// the connection returns, this hook scans the local mirror for those pending
// refs, uploads each to /uploads, and swaps in the real FileRef — then the
// normal sync pushes the corrected record.
func desktopClientUsePendingUploads() string {
	return `import { useEffect } from "react";
import { uploadFile, type FileRef } from "@/lib/api-client";
import { getSyncTables } from "@/lib/wails-bridge";
import { localList, localUpdate } from "@/lib/sync-client";
import { useSyncStatus } from "@/hooks/use-sync-status";

function isPendingRef(v: unknown): v is FileRef {
  return !!v && typeof v === "object" && typeof (v as any).url === "string" && (v as any).url.startsWith("data:");
}

async function uploadRef(ref: FileRef): Promise<FileRef> {
  const blob = await (await fetch(ref.url)).blob();
  const file = new File([blob], ref.name || "upload", { type: ref.mime || blob.type });
  return uploadFile(file);
}

// Returns a patched record if any pending file refs were uploaded, else null.
async function reconcile(row: Record<string, unknown>): Promise<Record<string, unknown> | null> {
  let changed = false;
  const data: Record<string, unknown> = { ...row };
  for (const [key, val] of Object.entries(row)) {
    if (isPendingRef(val)) {
      data[key] = await uploadRef(val);
      changed = true;
    } else if (Array.isArray(val) && val.some(isPendingRef)) {
      data[key] = await Promise.all(val.map((v) => (isPendingRef(v) ? uploadRef(v) : v)));
      changed = true;
    }
  }
  return changed ? data : null;
}

export function usePendingUploads() {
  const { status } = useSyncStatus();
  const online = status.reachable && !status.force_offline;

  useEffect(() => {
    if (!online) return;
    let cancelled = false;
    (async () => {
      try {
        const tables = await getSyncTables();
        for (const table of tables) {
          if (cancelled) return;
          const rows = await localList(table).catch(() => [] as Record<string, unknown>[]);
          for (const row of rows) {
            if (cancelled) return;
            const patched = await reconcile(row).catch(() => null);
            if (patched && !cancelled) await localUpdate(table, String((row as any).id), patched);
          }
        }
      } catch {
        /* best-effort — retried on the next online transition */
      }
    })();
    return () => { cancelled = true; };
  }, [online]);
}
`
}

func desktopClientUseSyncStatus() string {
	return `import { useCallback, useEffect, useState } from "react";
import {
  getSyncStatus,
  setOfflineMode as setOfflineModeBridge,
  setAutoSync as setAutoSyncBridge,
  syncNow,
  type SyncStatus,
} from "@/lib/wails-bridge";

// useSyncStatus polls the engine every 4s (and on demand) for the
// reachable/offline/pending snapshot, and exposes actions to toggle offline
// mode and force a sync.
export function useSyncStatus() {
  const [status, setStatus] = useState<SyncStatus>({
    reachable: true,
    force_offline: false,
    auto_sync: true,
    syncing: false,
    pending: 0,
  });
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    try {
      setStatus(await getSyncStatus());
    } catch {
      /* engine not ready yet — keep last snapshot */
    }
  }, []);

  useEffect(() => {
    refresh();
    const id = setInterval(refresh, 4000);
    return () => clearInterval(id);
  }, [refresh]);

  const setOffline = useCallback(
    async (offline: boolean) => {
      setBusy(true);
      try {
        await setOfflineModeBridge(offline);
        await refresh();
      } finally {
        setBusy(false);
      }
    },
    [refresh],
  );

  const forceSync = useCallback(async () => {
    setBusy(true);
    try {
      await syncNow();
      await refresh();
    } finally {
      setBusy(false);
    }
  }, [refresh]);

  const setAutoSync = useCallback(
    async (enabled: boolean) => {
      setBusy(true);
      try {
        await setAutoSyncBridge(enabled);
        await refresh();
      } finally {
        setBusy(false);
      }
    },
    [refresh],
  );

  return { status, busy, setOffline, setAutoSync, forceSync, refresh };
}
`
}

// desktopClientOfflineToggle is the dashboard "Work offline" switch + status
// pill. Toggling it OFF (back online) triggers an immediate reconcile.
func desktopClientOfflineToggle() string {
	return `import { Cloud, CloudOff, RefreshCw } from "lucide-react";
import { useSyncStatus } from "@/hooks/use-sync-status";

// OfflineModeToggle is the dashboard control for switching between online
// (mirror + sync) and offline (work against the local copy) mode. When online
// it shows reachability + pending count; when offline it shows how many edits
// are queued to push on reconnect.
export function OfflineModeToggle() {
  const { status, busy, setOffline, forceSync } = useSyncStatus();
  const offline = status.force_offline;

  return (
    <div className="flex items-center gap-3 rounded-lg border border-border bg-surface px-3 py-2">
      {offline ? (
        <CloudOff className="h-4 w-4 text-warning" />
      ) : (
        <Cloud className={"h-4 w-4 " + (status.reachable ? "text-success" : "text-danger")} />
      )}

      <div className="min-w-0 flex-1">
        <div className="text-[13px] font-medium text-foreground">
          {offline ? "Working offline" : status.reachable ? "Online" : "Server unreachable"}
        </div>
        <div className="text-[11px] text-foreground-muted">
          {status.pending > 0
            ? status.pending + " change" + (status.pending === 1 ? "" : "s") + " waiting to sync"
            : status.last_sync
              ? "Last synced " + new Date(status.last_sync).toLocaleTimeString()
              : "All changes synced"}
        </div>
      </div>

      {!offline && status.reachable && (
        <button
          type="button"
          onClick={forceSync}
          disabled={busy}
          title="Sync now"
          className="rounded p-1.5 text-foreground-secondary hover:bg-surface-hover disabled:opacity-50"
        >
          <RefreshCw className={"h-4 w-4 " + (busy ? "animate-spin" : "")} />
        </button>
      )}

      <button
        type="button"
        onClick={() => setOffline(!offline)}
        disabled={busy}
        role="switch"
        aria-checked={offline}
        title={offline ? "Switch back online" : "Switch to offline mode"}
        className={
          "relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors " +
          (offline ? "bg-warning" : "bg-accent")
        }
      >
        <span
          className={
            "inline-block h-4 w-4 rounded-full bg-white transition-transform " +
            (offline ? "translate-x-6" : "translate-x-1")
          }
        />
      </button>
    </div>
  );
}
`
}

// desktopClientSyncPage is the dedicated Sync screen for the offline-first
// desktop app: device status, per-module sync state, the pending-change queue,
// a Work-offline toggle and a Sync-now action. Mirrors the layout of a
// production offline app's sync page.
func desktopClientSyncPage() string {
	return `import { createFileRoute } from "@tanstack/react-router";
import React, { useEffect, useState } from "react";
import {
  RefreshCw,
  Cloud,
  CloudOff,
  Database,
  ListChecks,
  Plus,
  Pencil,
  Trash2,
  ChevronRight,
  RotateCcw,
  Check,
  Loader2,
  AlertTriangle,
} from "lucide-react";
import { PageHeader } from "@/components/layout/page-header";
import { useSyncStatus } from "@/hooks/use-sync-status";
import {
  getPendingChanges,
  confirmChange,
  revertChange,
  revertAll,
  parseGoBytes,
  type OutboxEntry,
} from "@/lib/sync-client";

export const Route = createFileRoute("/app/sync")({ component: SyncPage });

type Tab = "overview" | "modules" | "pending" | "settings";

function relTime(iso?: string): string {
  if (!iso) return "never";
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return "never";
  return relFromMs(t);
}

// Outbox CreatedAt is unix seconds (Go nowUnix()).
function relTimeUnix(secs?: number): string {
  if (!secs) return "";
  return relFromMs(secs * 1000);
}

function relFromMs(ms: number): string {
  const s = Math.max(0, Math.round((Date.now() - ms) / 1000));
  if (s < 60) return s + "s ago";
  const m = Math.round(s / 60);
  if (m < 60) return m + "m ago";
  const h = Math.round(m / 60);
  if (h < 24) return h + "h ago";
  return Math.round(h / 24) + "d ago";
}

function StatCard({ label, value, hint }: { label: string; value: React.ReactNode; hint?: string }) {
  return (
    <div className="rounded-xl border border-border bg-surface p-5">
      <div className="text-[11px] font-semibold uppercase tracking-wider text-foreground-muted">{label}</div>
      <div className="mt-2 text-[18px] font-semibold text-foreground">{value}</div>
      {hint && <div className="mt-0.5 text-[12px] text-foreground-secondary">{hint}</div>}
    </div>
  );
}

// A human label for a queued record, pulled from its payload.
function entityLabel(data: Record<string, unknown> | null, fallbackId: string): string {
  if (data) {
    for (const k of ["name", "title", "sku", "slug", "email"]) {
      const v = data[k];
      if (typeof v === "string" && v.trim()) return v;
    }
  }
  return fallbackId.slice(0, 8) + "…";
}

// A short, readable summary of what a change carries — the meaningful scalar
// fields, so the user can see *what* is about to sync, not just that something is.
function fieldSummary(data: Record<string, unknown> | null): { key: string; value: string }[] {
  if (!data) return [];
  const skip = new Set(["id", "_deleted", "version", "created_at", "updated_at", "deleted_at"]);
  const out: { key: string; value: string }[] = [];
  for (const [k, v] of Object.entries(data)) {
    if (skip.has(k)) continue;
    let value: string;
    if (v == null) value = "—";
    else if (Array.isArray(v)) value = ` + "`" + `${v.length} item${v.length === 1 ? "" : "s"}` + "`" + `;
    else if (typeof v === "object") {
      const o = v as Record<string, unknown>;
      value = typeof o.name === "string" ? String(o.name) : "attached";
    } else value = String(v);
    if (value.length > 60) value = value.slice(0, 57) + "…";
    out.push({ key: k, value });
  }
  return out;
}

const OP_META: Record<OutboxEntry["Op"], { label: string; icon: React.ElementType; cls: string }> = {
  create: { label: "Created", icon: Plus, cls: "bg-success/10 text-success-text" },
  update: { label: "Updated", icon: Pencil, cls: "bg-warning/10 text-warning-text" },
  delete: { label: "Deleted", icon: Trash2, cls: "bg-danger/10 text-danger-text" },
};

function OpBadge({ op }: { op: OutboxEntry["Op"] }) {
  const m = OP_META[op] ?? OP_META.update;
  const Icon = m.icon;
  return (
    <span className={"inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-semibold " + m.cls}>
      <Icon className="h-3 w-3" /> {m.label}
    </span>
  );
}

function SyncPage() {
  const { status, busy, setOffline, setAutoSync, forceSync } = useSyncStatus();
  const [tab, setTab] = useState<Tab>("overview");
  const [pending, setPending] = useState<OutboxEntry[]>([]);
  const [expanded, setExpanded] = useState<number | null>(null);
  const [acting, setActing] = useState<number | null>(null);
  const [confirmDiscardAll, setConfirmDiscardAll] = useState(false);

  const load = () => getPendingChanges().then(setPending).catch(() => {});

  useEffect(() => {
    let alive = true;
    const tick = () => getPendingChanges().then((p) => { if (alive) setPending(p); }).catch(() => {});
    tick();
    const id = setInterval(tick, 3000);
    return () => { alive = false; clearInterval(id); };
  }, []);

  const offline = status.force_offline;
  const autoSync = status.auto_sync;
  const syncing = status.syncing || busy;
  const tables = status.tables ?? [];
  const perModel: Record<string, number> = {};
  for (const p of pending) perModel[p.Model] = (perModel[p.Model] || 0) + 1;

  const statusText = offline ? "Working offline" : status.reachable ? "Online" : "Server unreachable";

  const doConfirm = async (p: OutboxEntry) => {
    setActing(p.ID);
    try {
      await confirmChange(p.Model, p.EntityID);
      await load();
    } finally {
      setActing(null);
    }
  };
  const doRevert = async (p: OutboxEntry) => {
    setActing(p.ID);
    try {
      await revertChange(p.Model, p.EntityID);
      await load();
    } finally {
      setActing(null);
    }
  };
  const doRevertAll = async () => {
    setActing(-1);
    try {
      await revertAll();
      await load();
      setConfirmDiscardAll(false);
    } finally {
      setActing(null);
    }
  };

  const tabs: { key: Tab; label: string; badge?: number }[] = [
    { key: "overview", label: "Overview" },
    { key: "modules", label: "Modules" },
    { key: "pending", label: "Pending changes", badge: pending.length },
    { key: "settings", label: "Settings" },
  ];

  return (
    <div>
      <PageHeader title="Sync" description="Status, modules, and pending changes for this device." />

      {/* Tab bar + Sync now */}
      <div className="mt-6 flex items-center justify-between border-b border-border-subtle">
        <div className="flex gap-1">
          {tabs.map((t) => (
            <button
              key={t.key}
              onClick={() => setTab(t.key)}
              className={
                "px-3 py-2 text-[13px] font-medium border-b-2 -mb-px transition-colors " +
                (tab === t.key
                  ? "border-accent text-accent-text"
                  : "border-transparent text-foreground-secondary hover:text-foreground")
              }
            >
              {t.label}
              {t.badge ? (
                <span className="ml-1.5 inline-flex h-5 min-w-[20px] items-center justify-center rounded-full bg-accent/15 px-1.5 text-[10px] font-semibold text-accent-text">
                  {t.badge}
                </span>
              ) : null}
            </button>
          ))}
        </div>
        <div className="mb-2 flex items-center gap-2">
          {syncing && (
            <span className="flex items-center gap-1.5 text-[12px] font-medium text-accent">
              <Loader2 className="h-3.5 w-3.5 animate-spin" /> Syncing…
            </span>
          )}
          <button
            onClick={forceSync}
            disabled={busy || offline}
            className="flex items-center gap-2 rounded-lg bg-accent px-3 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50"
          >
            <RefreshCw className={"h-4 w-4 " + (syncing ? "animate-spin" : "")} /> Sync now
          </button>
        </div>
      </div>

      {tab === "overview" && (
        <div className="mt-6 space-y-4">
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard
              label="Status"
              value={
                <span className={"flex items-center gap-2 " + (offline ? "text-warning" : status.reachable ? "text-success" : "text-danger")}>
                  {offline ? <CloudOff className="h-4 w-4" /> : <Cloud className="h-4 w-4" />}
                  {statusText}
                </span>
              }
              hint={autoSync ? "auto-sync on" : "auto-sync off — confirm manually"}
            />
            <StatCard
              label="Last sync"
              value={syncing ? <span className="flex items-center gap-2 text-accent"><Loader2 className="h-4 w-4 animate-spin" />Syncing…</span> : relTime(status.last_sync)}
            />
            <StatCard label="Pending changes" value={String(status.pending)} hint={status.pending === 0 ? "all synced" : "waiting to push"} />
            <StatCard label="Device ID" value={<span className="font-mono text-[13px]">{(status.device_id || "—").slice(0, 8)}…</span>} />
          </div>

          <div className="rounded-xl border border-border bg-surface p-5">
            <div className="flex items-start justify-between gap-4">
              <div>
                <h3 className="text-[15px] font-semibold text-foreground">Work offline</h3>
                <p className="mt-1 max-w-2xl text-[13px] text-foreground-secondary">
                  When on, this device stops talking to the server. Your edits keep working against the local
                  copy and queue up; they push automatically the moment you switch back online.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setOffline(!offline)}
                disabled={busy}
                role="switch"
                aria-checked={offline}
                className={
                  "relative mt-1 inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors " +
                  (offline ? "bg-warning" : "bg-accent")
                }
              >
                <span className={"inline-block h-4 w-4 rounded-full bg-white transition-transform " + (offline ? "translate-x-6" : "translate-x-1")} />
              </button>
            </div>
            {status.last_error && (
              <p className="mt-3 rounded-lg bg-danger/10 px-3 py-2 text-[12px] text-danger-text">Last error: {status.last_error}</p>
            )}
          </div>
        </div>
      )}

      {tab === "modules" && (
        <div className="mt-6 rounded-xl border border-border bg-surface overflow-hidden">
          <table className="w-full text-[13px]">
            <thead className="border-b border-border-subtle text-foreground-secondary">
              <tr>
                <th className="px-4 py-2 text-left font-medium">Module</th>
                <th className="px-4 py-2 text-right font-medium">Pending</th>
                <th className="px-4 py-2 text-right font-medium">State</th>
              </tr>
            </thead>
            <tbody>
              {tables.length === 0 ? (
                <tr><td className="px-4 py-6 text-foreground-muted" colSpan={3}>No modules registered for sync yet.</td></tr>
              ) : (
                tables.map((m) => (
                  <tr key={m} className="border-b border-border-subtle last:border-0">
                    <td className="px-4 py-2.5">
                      <span className="flex items-center gap-2 text-foreground">
                        <Database className="h-4 w-4 text-foreground-muted" /> {m}
                      </span>
                    </td>
                    <td className="px-4 py-2.5 text-right">{perModel[m] || 0}</td>
                    <td className="px-4 py-2.5 text-right">
                      {perModel[m] ? <span className="text-warning">queued</span> : <span className="text-success">synced</span>}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      )}

      {tab === "pending" && (
        <div className="mt-6 space-y-3">
          {/* Manual-confirm banner when auto-sync is off */}
          {!autoSync && pending.length > 0 && (
            <div className="flex items-center justify-between gap-3 rounded-xl border border-warning/30 bg-warning/5 px-4 py-3">
              <p className="text-[13px] text-foreground-secondary">
                <span className="font-semibold text-foreground">Auto-sync is off.</span> Review each change and confirm to push it.
              </p>
              <button
                onClick={forceSync}
                disabled={busy || offline}
                className="rounded-lg bg-accent px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50"
              >
                Confirm all
              </button>
            </div>
          )}

          <div className="rounded-xl border border-border bg-surface overflow-hidden">
            {pending.length === 0 ? (
              <div className="flex flex-col items-center justify-center py-16 text-center">
                <ListChecks className="h-8 w-8 text-foreground-muted" />
                <p className="mt-3 text-[14px] font-medium text-foreground">Nothing pending</p>
                <p className="text-[13px] text-foreground-secondary">Every local change has been pushed to the server.</p>
              </div>
            ) : (
              <table className="w-full text-[13px]">
                <thead className="border-b border-border-subtle text-foreground-secondary">
                  <tr>
                    <th className="w-8 px-2 py-2" />
                    <th className="px-2 py-2 text-left font-medium">Change</th>
                    <th className="px-4 py-2 text-left font-medium">Record</th>
                    <th className="px-4 py-2 text-left font-medium">Module</th>
                    <th className="px-4 py-2 text-left font-medium">When</th>
                    <th className="px-4 py-2 text-right font-medium">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {pending.map((p) => {
                    const data = parseGoBytes(p.Data);
                    const label = entityLabel(data, p.EntityID);
                    const isOpen = expanded === p.ID;
                    const rowBusy = acting === p.ID;
                    return (
                      <React.Fragment key={p.ID}>
                        <tr className="border-b border-border-subtle last:border-0 hover:bg-surface-hover/40">
                          <td className="px-2 py-2.5 align-top">
                            <button
                              onClick={() => setExpanded(isOpen ? null : p.ID)}
                              className="rounded p-0.5 text-foreground-muted hover:text-foreground"
                              title="Details"
                            >
                              <ChevronRight className={"h-4 w-4 transition-transform " + (isOpen ? "rotate-90" : "")} />
                            </button>
                          </td>
                          <td className="px-2 py-2.5"><OpBadge op={p.Op} /></td>
                          <td className="px-4 py-2.5">
                            <div className="font-medium text-foreground">{label}</div>
                            <div className="font-mono text-[11px] text-foreground-muted">{String(p.EntityID).slice(0, 8)}…</div>
                          </td>
                          <td className="px-4 py-2.5 text-foreground-secondary">{p.Model}</td>
                          <td className="px-4 py-2.5 text-foreground-muted">{relTimeUnix(p.CreatedAt)}</td>
                          <td className="px-4 py-2.5">
                            <div className="flex items-center justify-end gap-1.5">
                              {p.HasConflict ? (
                                <span className="inline-flex items-center gap-1 rounded-full bg-danger/10 px-2 py-0.5 text-[11px] font-medium text-danger-text">
                                  <AlertTriangle className="h-3 w-3" /> conflict
                                </span>
                              ) : (
                                !autoSync && (
                                  <button
                                    onClick={() => doConfirm(p)}
                                    disabled={rowBusy || offline}
                                    className="inline-flex items-center gap-1 rounded-md bg-accent/10 px-2 py-1 text-[12px] font-medium text-accent-text hover:bg-accent/20 disabled:opacity-50"
                                    title="Push this change now"
                                  >
                                    {rowBusy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Check className="h-3.5 w-3.5" />} Confirm
                                  </button>
                                )
                              )}
                              <button
                                onClick={() => doRevert(p)}
                                disabled={rowBusy}
                                className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-[12px] font-medium text-foreground-secondary hover:bg-danger/10 hover:text-danger-text disabled:opacity-50"
                                title="Discard this change"
                              >
                                {rowBusy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RotateCcw className="h-3.5 w-3.5" />} Revert
                              </button>
                            </div>
                          </td>
                        </tr>
                        {isOpen && (
                          <tr className="border-b border-border-subtle bg-surface-2/40 last:border-0">
                            <td />
                            <td colSpan={5} className="px-4 py-3">
                              {p.HasConflict && p.ConflictMsg && (
                                <p className="mb-2 rounded-md bg-danger/10 px-3 py-1.5 text-[12px] text-danger-text">{p.ConflictMsg}</p>
                              )}
                              <div className="grid gap-x-6 gap-y-1 sm:grid-cols-2">
                                {fieldSummary(data).map((f) => (
                                  <div key={f.key} className="flex items-baseline gap-2 text-[12px]">
                                    <span className="w-28 shrink-0 truncate font-mono text-foreground-muted">{f.key}</span>
                                    <span className="truncate text-foreground">{f.value}</span>
                                  </div>
                                ))}
                                {fieldSummary(data).length === 0 && (
                                  <span className="text-[12px] text-foreground-muted">No field data (e.g. a delete).</span>
                                )}
                              </div>
                            </td>
                          </tr>
                        )}
                      </React.Fragment>
                    );
                  })}
                </tbody>
              </table>
            )}
          </div>

          {/* Discard-all control */}
          {pending.length > 0 && (
            <div className="flex justify-end">
              {confirmDiscardAll ? (
                <div className="flex items-center gap-2 text-[13px]">
                  <span className="text-foreground-secondary">Discard all {pending.length} pending changes?</span>
                  <button onClick={doRevertAll} disabled={acting === -1} className="inline-flex items-center gap-1 rounded-md bg-danger px-3 py-1.5 text-[12px] font-semibold text-white hover:opacity-90 disabled:opacity-50">
                    {acting === -1 ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Trash2 className="h-3.5 w-3.5" />} Yes, discard all
                  </button>
                  <button onClick={() => setConfirmDiscardAll(false)} className="rounded-md px-3 py-1.5 text-[12px] font-medium text-foreground-secondary hover:text-foreground">Cancel</button>
                </div>
              ) : (
                <button onClick={() => setConfirmDiscardAll(true)} className="inline-flex items-center gap-1.5 text-[12px] font-medium text-foreground-secondary hover:text-danger">
                  <Trash2 className="h-3.5 w-3.5" /> Discard all
                </button>
              )}
            </div>
          )}
        </div>
      )}

      {tab === "settings" && (
        <div className="mt-6 space-y-4">
          <div className="rounded-xl border border-border bg-surface p-5">
            <div className="flex items-start justify-between gap-4">
              <div>
                <h3 className="text-[15px] font-semibold text-foreground">Auto-sync when online</h3>
                <p className="mt-1 max-w-2xl text-[13px] text-foreground-secondary">
                  On by default: the moment this device is back online, queued changes push automatically. Turn it
                  off to review and confirm each change yourself — your edits stay queued on the{" "}
                  <span className="font-medium text-foreground">Pending changes</span> tab until you confirm them
                  (all at once, or one by one). Fresh server data still pulls in either way.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setAutoSync(!autoSync)}
                disabled={busy}
                role="switch"
                aria-checked={autoSync}
                className={
                  "relative mt-1 inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors " +
                  (autoSync ? "bg-accent" : "bg-foreground-muted/40")
                }
              >
                <span className={"inline-block h-4 w-4 rounded-full bg-white transition-transform " + (autoSync ? "translate-x-6" : "translate-x-1")} />
              </button>
            </div>
            <div className="mt-4 flex items-center gap-2 rounded-lg bg-surface-2 px-3 py-2 text-[12px] text-foreground-secondary">
              {autoSync ? (
                <><Cloud className="h-4 w-4 text-success" /> Changes push automatically when you reconnect.</>
              ) : (
                <><CloudOff className="h-4 w-4 text-warning" /> Manual mode — confirm changes on the Pending tab to push them.</>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
`
}

func desktopClientApiClientTS() string {
	return `import axios, { type AxiosRequestConfig, type InternalAxiosRequestConfig } from "axios";
import { getToken, setToken, deleteToken } from "./wails-bridge";

// Where the API is, decided once in vite.config.ts.
//
// The frontend is served from file:// in a Wails build, so a relative "/api"
// cannot work and this needs the full address. The config resolves it from
// VITE_API_URL or APP_PORT and defines it here at build time, which is why
// there is no fallback port in this file: one used to be here, it said 8080,
// and on a project that had moved APP_PORT it reached whatever else happened
// to be listening. The "/api" at the end is a last resort for a bundle built
// without the config, and is relative on purpose.
//
// Unlike the web/admin clients, this baseURL already carries "/api", so the
// version is appended here rather than rewritten per-request. Bump
// API_VERSION to move the whole desktop client to a new API version.
export const API_VERSION = "v1";

const API_ROOT = import.meta.env.VITE_API_URL || "/api";

const API_URL = API_ROOT.replace(/\/+$/, "") + "/" + API_VERSION;

export const apiClient = axios.create({
  baseURL: API_URL,
  headers: {
    "Content-Type": "application/json",
    // This app runs in a webview, so it looks like a browser to the API, and
    // it keeps the refresh token in the OS keychain rather than in a cookie.
    // The API omits that token from the body for browsers (review 2.10), so
    // this is how a client with a better place to put it asks for it.
    "X-Grit-Client": "native",
  },
});

// Attach JWT from OS keychain (or localStorage in dev) and auto-generate an
// Idempotency-Key for unsafe methods so the server can dedupe retries (e.g.
// the 401 refresh path below re-issues the same request — without a stable
// key, a network blip mid-write could double-charge or double-create).
apiClient.interceptors.request.use(async (config: InternalAxiosRequestConfig) => {
  const token = await getToken("access_token");
  if (token && config.headers) {
    config.headers.Authorization = ` + "`" + `Bearer ${token}` + "`" + `;
  }
  if (config.headers) {
    const method = (config.method || "get").toUpperCase();
    const unsafe = method === "POST" || method === "PUT" || method === "PATCH" || method === "DELETE";
    if (unsafe && !config.headers["Idempotency-Key"]) {
      config.headers["Idempotency-Key"] = crypto.randomUUID();
    }
  }
  return config;
});

// Refresh on 401
let isRefreshing = false;
let refreshQueue: Array<(token: string) => void> = [];

apiClient.interceptors.response.use(
  (res) => res,
  async (error) => {
    const original = error.config as AxiosRequestConfig & { _retry?: boolean };

    // Don't try to refresh on the auth endpoints themselves — a wrong
    // password is a real 401 that should bubble up cleanly. Refreshing
    // here would 401 again, wipe tokens, and leave the user stuck in
    // a login loop.
    const url = original.url || "";
    const isAuthEndpoint =
      url.includes("/auth/login") ||
      url.includes("/auth/register") ||
      url.includes("/auth/refresh");

    if (error.response?.status === 401 && !original._retry && !isAuthEndpoint) {
      original._retry = true;

      if (isRefreshing) {
        return new Promise((resolve) => {
          refreshQueue.push((token: string) => {
            if (original.headers) original.headers.Authorization = ` + "`" + `Bearer ${token}` + "`" + `;
            resolve(apiClient(original));
          });
        });
      }

      isRefreshing = true;

      try {
        const refreshToken = await getToken("refresh_token");
        if (!refreshToken) throw new Error("No refresh token");

        const { data } = await axios.post(` + "`" + `${API_URL}/auth/refresh` + "`" + `, { refresh_token: refreshToken });

        // Same wrapper as login: { data: { tokens: { access_token, ... } } }
        const tokens = data.data.tokens;

        await setToken("access_token", tokens.access_token);
        await setToken("refresh_token", tokens.refresh_token);

        for (const cb of refreshQueue) cb(tokens.access_token);
        refreshQueue = [];

        if (original.headers) original.headers.Authorization = ` + "`" + `Bearer ${tokens.access_token}` + "`" + `;
        return apiClient(original);
      } catch (refreshErr) {
        await deleteToken("access_token");
        await deleteToken("refresh_token");
        // Let the UI handle redirect to login via auth state
        return Promise.reject(refreshErr);
      } finally {
        isRefreshing = false;
      }
    }

    return Promise.reject(error);
  }
);

// FileRef mirrors the server's files.FileRef — what the upload endpoint returns
// and what a file/files form field stores.
export interface FileRef {
  url: string;
  key?: string;
  name: string;
  mime?: string;
  size?: number;
  thumbnail_url?: string;
}

// uploadFile posts a single file to /uploads (multipart) and returns its
// FileRef. Uploads require the API — offline callers should guard on
// reachability first. onProgress reports 0–100.
export async function uploadFile(file: File, onProgress?: (pct: number) => void): Promise<FileRef> {
  const form = new FormData();
  form.append("file", file);
  const { data } = await apiClient.post("/uploads", form, {
    headers: { "Content-Type": "multipart/form-data" },
    onUploadProgress: (e) => {
      if (onProgress && e.total) onProgress(Math.round((e.loaded / e.total) * 100));
    },
  });
  return data.data as FileRef;
}
`
}

func desktopClientAuthProvider() string {
	return `import { createContext, useContext, useEffect, useState } from "react";

export interface User {
  id: string;
  first_name: string;
  last_name: string;
  email: string;
  role: string;
}

interface AuthContextValue {
  isHydrated: boolean;
}

const AuthContext = createContext<AuthContextValue>({ isHydrated: false });

export function useAuthContext() {
  return useContext(AuthContext);
}

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [isHydrated, setIsHydrated] = useState(false);

  // Give useAuth hooks a chance to initialize before rendering routes.
  useEffect(() => {
    setIsHydrated(true);
  }, []);

  return (
    <AuthContext.Provider value={{ isHydrated }}>
      {children}
    </AuthContext.Provider>
  );
}
`
}

func desktopClientQueryClient() string {
	return `import { QueryClient } from "@tanstack/react-query";

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
    mutations: {
      retry: 0,
    },
  },
});
`
}

func desktopClientThemeProvider() string {
	return `import { createContext, useContext, useEffect, useState } from "react";
import { activeTheme, applyThemeVars } from "@/lib/theme-tokens";

type Theme = "light" | "dark";

interface ThemeContextValue {
  /** Light/dark colour mode. */
  theme: Theme;
  setTheme: (theme: Theme) => void;
  /** The active brand theme (atlas | aurora | pulse) from @repo/shared. */
  tokens: typeof activeTheme;
}

const ThemeContext = createContext<ThemeContextValue>({
  theme: "dark",
  setTheme: () => {},
  tokens: activeTheme,
});

export function useTheme() {
  return useContext(ThemeContext);
}

// ThemeProvider owns two orthogonal things:
//   1. the brand theme (atlas/aurora/pulse) — fixed at scaffold time, shared
//      with the admin panel via packages/shared/themes.ts
//   2. the light/dark colour mode — a desktop affordance the user toggles
//
// It writes both onto <html> as CSS variables, which every Tailwind colour
// utility in this app already reads. That's why changing the theme restyles
// the dashboard, settings, sidebar and generated resource screens without
// touching a single page.
export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(() => {
    if (typeof window !== "undefined") {
      const saved = localStorage.getItem("grit-theme") as Theme | null;
      if (saved === "light" || saved === "dark") return saved;
    }
    // Light-first mirrors the admin panel, whose themes are light palettes.
    return "light";
  });

  useEffect(() => {
    const root = document.documentElement;
    if (theme === "dark") root.classList.add("dark");
    else root.classList.remove("dark");
    applyThemeVars(theme);
    localStorage.setItem("grit-theme", theme);
  }, [theme]);

  return (
    <ThemeContext.Provider value={{ theme, setTheme: setThemeState, tokens: activeTheme }}>
      {children}
    </ThemeContext.Provider>
  );
}
`
}

func desktopClientUseShortcuts() string {
	return `import { useEffect } from "react";

// Register global keyboard shortcuts. "mod+k" = Cmd+K on Mac, Ctrl+K on Win/Linux.
export function useShortcuts(bindings: Record<string, () => void>) {
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      const key = e.key.toLowerCase();

      for (const [combo, callback] of Object.entries(bindings)) {
        const parts = combo.toLowerCase().split("+");
        const needsMod = parts.includes("mod");
        const needsShift = parts.includes("shift");
        const needsAlt = parts.includes("alt");
        const targetKey = parts[parts.length - 1];

        if (needsMod && !mod) continue;
        if (needsShift !== e.shiftKey) continue;
        if (needsAlt !== e.altKey) continue;
        if (targetKey !== key) continue;

        e.preventDefault();
        callback();
        return;
      }
    };

    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [bindings]);
}
`
}

func desktopClientUtils() string {
	return `import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
`
}

// ═══════════════════════════════════════════════════════════════════
// Desktop primitives — TwoPane / Form / FilterChip
// Pattern lifted from the rental-manager project. Every desktop CRUD
// page reinvents these otherwise.
// ═══════════════════════════════════════════════════════════════════

func desktopClientTwoPane() string {
	return `import { Search, Plus, Inbox } from "lucide-react";
import { cn } from "@/lib/utils";

// TwoPane is the master-detail layout that almost every desktop CRUD
// page wants: a fixed-width list on the left (TwoPane.List) and a
// detail view on the right (TwoPane.Detail) that fills the rest.
//
// Usage:
//   <TwoPane>
//     <ListPane title="Buildings" search={s} onSearch={setS} onNew={...}>
//       {items.map((b) => <ListRow ... />)}
//     </ListPane>
//     <DetailPane empty={!selected}>{selected ? ... : null}</DetailPane>
//   </TwoPane>
export function TwoPane({ children }: { children: React.ReactNode }) {
  return <div className="flex h-full overflow-hidden">{children}</div>;
}

interface ListPaneProps {
  title: string;
  count?: number;
  onNew?: () => void;
  newLabel?: string;
  search: string;
  onSearch: (v: string) => void;
  searchPlaceholder?: string;
  filters?: React.ReactNode;
  children: React.ReactNode;
  footer?: React.ReactNode;
  // Optional slot rendered before the New button (e.g. a refresh button).
  toolbar?: React.ReactNode;
}

// ListPane: sticky header (title + search + new) + scrollable body.
export function ListPane({
  title,
  count,
  onNew,
  newLabel = "New",
  search,
  onSearch,
  searchPlaceholder = "Search...",
  filters,
  children,
  footer,
  toolbar,
}: ListPaneProps) {
  return (
    <aside className="w-listpane shrink-0 border-r border-border bg-surface flex flex-col">
      <div className="px-4 pt-4 pb-2 space-y-3">
        <div className="flex items-center justify-between">
          <div className="flex items-baseline gap-2">
            <h2 className="text-[15px] font-semibold text-foreground">{title}</h2>
            {count !== undefined && (
              <span className="text-[12px] text-foreground-muted">{count}</span>
            )}
          </div>
          <div className="flex items-center gap-1.5">
            {toolbar}
            {onNew && (
              <button
                type="button"
                onClick={onNew}
                className="h-8 px-2.5 rounded-lg bg-accent text-accent-fg text-[12px] font-medium hover:bg-accent-hover transition-colors inline-flex items-center gap-1"
              >
                <Plus className="h-3.5 w-3.5" />
                {newLabel}
              </button>
            )}
          </div>
        </div>

        <div className="relative">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-foreground-muted" />
          <input
            type="search"
            value={search}
            onChange={(e) => onSearch(e.target.value)}
            placeholder={searchPlaceholder}
            className="w-full h-8 pl-8 pr-2.5 rounded-lg border border-border bg-surface-2 text-[12.5px] placeholder:text-foreground-muted focus:border-accent focus:outline-none"
          />
        </div>

        {filters}
      </div>
      <div className="flex-1 overflow-y-auto">{children}</div>
      {footer && <div className="px-4 py-2 border-t border-border-subtle">{footer}</div>}
    </aside>
  );
}

interface ListRowProps {
  onClick?: () => void;
  selected?: boolean;
  icon?: React.ReactNode;
  title: React.ReactNode;
  subtitle?: React.ReactNode;
  rightTop?: React.ReactNode;
  rightBottom?: React.ReactNode;
}

// ListRow: avatar/icon + title/subtitle + right meta. Selected state
// shows a 2px accent bar on the left edge.
export function ListRow({
  onClick,
  selected,
  icon,
  title,
  subtitle,
  rightTop,
  rightBottom,
}: ListRowProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "relative w-full flex items-start gap-3 py-3 px-4 text-left transition-colors border-b border-border-subtle",
        "hover:bg-surface-hover",
        selected && "bg-surface-hover"
      )}
    >
      {selected && (
        <span aria-hidden className="absolute inset-y-0 left-0 w-[2px] bg-accent" />
      )}
      {icon && (
        <div className="h-9 w-9 rounded-full bg-surface-2 shrink-0 flex items-center justify-center text-[12px] font-semibold text-foreground-secondary overflow-hidden">
          {icon}
        </div>
      )}
      <div className="flex-1 min-w-0">
        <div className="text-[13.5px] font-medium text-foreground truncate">{title}</div>
        {subtitle && (
          <div className="text-[12px] text-foreground-muted truncate mt-0.5">
            {subtitle}
          </div>
        )}
      </div>
      {(rightTop || rightBottom) && (
        <div className="flex flex-col items-end gap-1 shrink-0">
          {rightTop && <div className="text-[11.5px] text-foreground-muted">{rightTop}</div>}
          {rightBottom}
        </div>
      )}
    </button>
  );
}

// DetailPane: sticky header + scrollable content. When empty=true,
// shows a centered EmptyState instead.
export function DetailPane({
  header,
  children,
  empty,
  emptyTitle = "Nothing selected",
  emptyHint = "Pick an item from the list, or create a new one.",
}: {
  header?: React.ReactNode;
  children?: React.ReactNode;
  empty?: boolean;
  emptyTitle?: string;
  emptyHint?: string;
}) {
  if (empty) {
    return (
      <section className="flex-1 flex items-center justify-center bg-background">
        <EmptyState title={emptyTitle} hint={emptyHint} />
      </section>
    );
  }
  return (
    <section className="flex-1 flex flex-col min-w-0 bg-background overflow-hidden">
      {header && (
        <div className="border-b border-border bg-surface px-6 py-4">{header}</div>
      )}
      <div className="flex-1 overflow-y-auto p-6">{children}</div>
    </section>
  );
}

// EmptyState: inbox icon + title + hint + optional action.
export function EmptyState({
  title,
  hint,
  action,
}: {
  title: string;
  hint?: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col items-center text-center max-w-sm px-6">
      <div className="h-14 w-14 rounded-full bg-surface-2 flex items-center justify-center mb-4">
        <Inbox className="h-6 w-6 text-foreground-muted" />
      </div>
      <div className="text-[14px] font-semibold text-foreground">{title}</div>
      {hint && <div className="text-[13px] text-foreground-secondary mt-1">{hint}</div>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  );
}

// DetailSection: small caps section header inside a detail pane.
export function DetailSection({
  title,
  action,
  children,
}: {
  title: string;
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section className="mb-6">
      <div className="flex items-center justify-between mb-3">
        <h3 className="text-[11px] font-semibold uppercase tracking-wider text-foreground-muted">
          {title}
        </h3>
        {action}
      </div>
      {children}
    </section>
  );
}

// DetailField: labelled value row, used heavily in detail panes.
export function DetailField({
  label,
  value,
}: {
  label: string;
  value: React.ReactNode;
}) {
  return (
    <div>
      <div className="text-[11px] font-medium uppercase tracking-wider text-foreground-muted mb-0.5">
        {label}
      </div>
      <div className="text-[13.5px] text-foreground">
        {value || <span className="text-foreground-muted">--</span>}
      </div>
    </div>
  );
}
`
}

func desktopClientForm() string {
	return `import { forwardRef } from "react";
import { cn } from "@/lib/utils";

// FieldWrap is the shared chrome around every form field: label,
// required marker, child input, hint OR error message.
function FieldWrap({
  label,
  hint,
  error,
  required,
  className,
  children,
}: {
  label?: string;
  hint?: string;
  error?: string;
  required?: boolean;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <label className={cn("block space-y-1", className)}>
      {label && (
        <span className="block text-[12.5px] font-medium text-foreground-secondary">
          {label}
          {required && <span className="text-danger ml-0.5">*</span>}
        </span>
      )}
      {children}
      {error ? (
        <span className="block text-[11.5px] text-danger">{error}</span>
      ) : hint ? (
        <span className="block text-[11.5px] text-foreground-muted">{hint}</span>
      ) : null}
    </label>
  );
}

const baseInput =
  "w-full h-10 px-3 rounded-lg border border-border bg-surface text-[13.5px] text-foreground placeholder:text-foreground-muted focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/15 disabled:bg-surface-2 disabled:text-foreground-muted";

interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  label?: string;
  hint?: string;
  error?: string;
}

export const TextField = forwardRef<HTMLInputElement, InputProps>(
  ({ label, hint, error, required, className, ...props }, ref) => (
    <FieldWrap label={label} hint={hint} error={error} required={required}>
      <input
        ref={ref}
        required={required}
        className={cn(baseInput, className)}
        {...props}
      />
    </FieldWrap>
  )
);
TextField.displayName = "TextField";

interface TextAreaProps extends React.TextareaHTMLAttributes<HTMLTextAreaElement> {
  label?: string;
  hint?: string;
  error?: string;
}

export const TextAreaField = forwardRef<HTMLTextAreaElement, TextAreaProps>(
  ({ label, hint, error, required, className, ...props }, ref) => (
    <FieldWrap label={label} hint={hint} error={error} required={required}>
      <textarea
        ref={ref}
        required={required}
        className={cn(
          baseInput,
          "h-auto min-h-[90px] py-2 resize-y",
          className
        )}
        {...props}
      />
    </FieldWrap>
  )
);
TextAreaField.displayName = "TextAreaField";

interface SelectOpt {
  value: string;
  label: string;
}
interface SelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {
  label?: string;
  hint?: string;
  error?: string;
  options: SelectOpt[];
  placeholder?: string;
}

export const SelectField = forwardRef<HTMLSelectElement, SelectProps>(
  (
    { label, hint, error, required, className, options, placeholder, ...props },
    ref
  ) => (
    <FieldWrap label={label} hint={hint} error={error} required={required}>
      <select
        ref={ref}
        required={required}
        className={cn(baseInput, "appearance-none pr-9 bg-no-repeat", className)}
        style={{
          backgroundImage:
            "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 24 24' fill='none' stroke='%238F95A3' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpolyline points='6 9 12 15 18 9'/%3E%3C/svg%3E\")",
          backgroundPosition: "right 12px center",
        }}
        {...props}
      >
        {placeholder && <option value="">{placeholder}</option>}
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </FieldWrap>
  )
);
SelectField.displayName = "SelectField";

// FormGrid lays fields out in 1, 2, or 3 columns on >= sm breakpoints,
// stacking to one column on small screens.
export function FormGrid({
  columns = 2,
  children,
}: {
  columns?: 1 | 2 | 3;
  children: React.ReactNode;
}) {
  const cls =
    columns === 1
      ? "grid grid-cols-1 gap-4"
      : columns === 3
      ? "grid grid-cols-1 sm:grid-cols-3 gap-4"
      : "grid grid-cols-1 sm:grid-cols-2 gap-4";
  return <div className={cls}>{children}</div>;
}

// FormSection groups related fields under a small caps title.
export function FormSection({
  title,
  description,
  children,
}: {
  title?: string;
  description?: string;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-3">
      {(title || description) && (
        <div>
          {title && (
            <h3 className="text-[11px] font-semibold uppercase tracking-wider text-foreground-muted">
              {title}
            </h3>
          )}
          {description && (
            <p className="text-[12.5px] text-foreground-secondary mt-0.5">
              {description}
            </p>
          )}
        </div>
      )}
      {children}
    </section>
  );
}

// FormActions is the sticky-footer cancel/submit pair every form needs.
// Pass isPending from your TanStack mutation to disable + show "Saving..."
export function FormActions({
  onCancel,
  submitLabel = "Save",
  isPending,
  extra,
}: {
  onCancel?: () => void;
  submitLabel?: string;
  isPending?: boolean;
  extra?: React.ReactNode;
}) {
  return (
    <div className="flex items-center justify-between pt-4 border-t border-border-subtle">
      <div>{extra}</div>
      <div className="flex gap-2">
        {onCancel && (
          <button
            type="button"
            onClick={onCancel}
            className="h-9 px-3.5 rounded-lg border border-border bg-surface text-[13px] font-medium text-foreground-secondary hover:bg-surface-hover"
          >
            Cancel
          </button>
        )}
        <button
          type="submit"
          disabled={isPending}
          className="h-9 px-3.5 rounded-lg bg-accent text-accent-fg text-[13px] font-medium hover:bg-accent-hover disabled:opacity-60"
        >
          {isPending ? "Saving..." : submitLabel}
        </button>
      </div>
    </div>
  );
}
`
}

func desktopClientFilterChip() string {
	return `import { X } from "lucide-react";
import { cn } from "@/lib/utils";

// FilterChip is a toggleable pill used to compose filter bars on
// desktop list views. Active chips show a subtle accent background
// and an X to clear; inactive chips look like neutral tags.
//
// Pair with FilterBar for the standard horizontal scrollable layout:
//
//   <FilterBar>
//     <FilterChip active={status === "all"} onClick={() => setStatus("all")}>All</FilterChip>
//     <FilterChip active={status === "open"} onClick={() => setStatus("open")} onClear={() => setStatus("all")}>Open</FilterChip>
//   </FilterBar>
export function FilterChip({
  children,
  active,
  onClick,
  onClear,
  count,
}: {
  children: React.ReactNode;
  active?: boolean;
  onClick?: () => void;
  // When provided AND active, an X button appears that calls onClear instead
  // of toggling the chip. Lets users clear a single filter without opening a menu.
  onClear?: () => void;
  // Optional count rendered after the label (e.g. "Open (3)").
  count?: number;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 h-7 pl-2.5 rounded-full text-[12px] font-medium border transition-colors select-none",
        onClear ? "pr-1" : "pr-2.5",
        active
          ? "bg-accent/15 border-accent/30 text-accent-text"
          : "bg-surface border-border text-foreground-secondary hover:bg-surface-hover hover:text-foreground cursor-pointer"
      )}
      onClick={!active ? onClick : undefined}
      role={!active ? "button" : undefined}
      tabIndex={!active ? 0 : undefined}
      onKeyDown={(e) => {
        if (!active && onClick && (e.key === "Enter" || e.key === " ")) {
          e.preventDefault();
          onClick();
        }
      }}
    >
      <span>{children}</span>
      {count !== undefined && (
        <span className={cn("text-[11px]", active ? "text-accent/70" : "text-foreground-muted")}>
          {count}
        </span>
      )}
      {active && onClear && (
        <button
          type="button"
          onClick={onClear}
          className="ml-0.5 h-5 w-5 rounded-full hover:bg-accent/20 inline-flex items-center justify-center"
          aria-label="Clear filter"
        >
          <X className="h-3 w-3" />
        </button>
      )}
    </span>
  );
}

// FilterBar wraps a row of FilterChips with horizontal scroll for
// when there are too many to fit. Use directly inside a ListPane
// via the filters prop.
export function FilterBar({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-1.5 overflow-x-auto -mx-1 px-1 pb-1 scrollbar-thin">
      {children}
    </div>
  );
}
`
}

// ═══════════════════════════════════════════════════════════════════
// Hooks
// ═══════════════════════════════════════════════════════════════════

func desktopClientUseOnlineStatus() string {
	return `import { useEffect, useState } from "react";
import { apiClient } from "@/lib/api-client";

// useOnlineStatus tracks whether the desktop client can reach the API.
//
// "Online" here means two things together:
//   1) the OS reports a network connection (navigator.onLine), AND
//   2) the API has answered a heartbeat in the last HEARTBEAT_INTERVAL_MS
//
// We need both because navigator.onLine only reflects the OS-level network
// link — it returns true even when the API is down or the user is on a
// captive-portal Wi-Fi that hasn't been authenticated. The API heartbeat
// is the truth signal; navigator.onLine is just a cheap pre-check that
// stops us from making a doomed request when the laptop lid was just
// closed.
//
// The heartbeat hits GET /api/health which Grit's API exposes for free —
// no auth required, no DB hit, fast 200 OK.

const HEARTBEAT_INTERVAL_MS = 15_000;
const HEARTBEAT_TIMEOUT_MS = 5_000;

export function useOnlineStatus() {
  const [isOnline, setIsOnline] = useState<boolean>(
    typeof navigator !== "undefined" ? navigator.onLine : true,
  );
  const [lastCheckedAt, setLastCheckedAt] = useState<Date | null>(null);

  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setInterval> | null = null;

    const ping = async () => {
      // OS says no network → don't even try.
      if (typeof navigator !== "undefined" && !navigator.onLine) {
        if (!cancelled) {
          setIsOnline(false);
          setLastCheckedAt(new Date());
        }
        return;
      }
      try {
        const controller = new AbortController();
        const timeoutId = setTimeout(() => controller.abort(), HEARTBEAT_TIMEOUT_MS);
        await apiClient.get("/health", { signal: controller.signal, timeout: HEARTBEAT_TIMEOUT_MS });
        clearTimeout(timeoutId);
        if (!cancelled) {
          setIsOnline(true);
          setLastCheckedAt(new Date());
        }
      } catch {
        if (!cancelled) {
          setIsOnline(false);
          setLastCheckedAt(new Date());
        }
      }
    };

    ping();
    timer = setInterval(ping, HEARTBEAT_INTERVAL_MS);

    const handleOnline = () => ping();
    const handleOffline = () => {
      if (!cancelled) {
        setIsOnline(false);
        setLastCheckedAt(new Date());
      }
    };

    if (typeof window !== "undefined") {
      window.addEventListener("online", handleOnline);
      window.addEventListener("offline", handleOffline);
    }

    return () => {
      cancelled = true;
      if (timer) clearInterval(timer);
      if (typeof window !== "undefined") {
        window.removeEventListener("online", handleOnline);
        window.removeEventListener("offline", handleOffline);
      }
    };
  }, []);

  return { isOnline, lastCheckedAt };
}
`
}

func desktopClientUseAuth() string {
	return `import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api-client";
import { setToken, deleteToken } from "@/lib/wails-bridge";
import type { User } from "@/lib/auth-provider";

interface LoginInput {
  email: string;
  password: string;
}

interface RegisterInput {
  first_name: string;
  last_name: string;
  email: string;
  password: string;
}

// The API wraps auth payloads as:
//   { "data": { "user": {...}, "tokens": { access_token, refresh_token, expires_at } } }
// apiClient hands us the body, so mutationFn returns data.data — i.e. this shape.
// Reading access_token off the top level (the old bug) stored an undefined token,
// which made /app's beforeLoad bounce straight back to /auth/login after a
// *successful* login.
interface AuthTokens {
  access_token: string;
  refresh_token: string;
  expires_at: number;
}

interface AuthResponse {
  user: User;
  tokens: AuthTokens;
}

export function useMe() {
  return useQuery<User>({
    queryKey: ["me"],
    queryFn: async () => {
      const { data } = await apiClient.get("/auth/me");
      return data.data;
    },
    retry: false,
  });
}

// A login ends either signed in, or holding a short-lived pending token
// because the account has 2FA on and this device is not trusted.
export interface TOTPChallenge {
  totp_required: true;
  pending_token: string;
}

function isChallenge(d: AuthResponse | TOTPChallenge): d is TOTPChallenge {
  return (d as TOTPChallenge).totp_required === true;
}

export function useLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: LoginInput): Promise<AuthResponse | TOTPChallenge> => {
      const { data } = await apiClient.post("/auth/login", input);
      return data.data;
    },
    onSuccess: async (data) => {
      // Reading data.tokens unguarded is what used to break: on a 2FA account
      // that field does not exist, so the desktop app threw instead of asking
      // for a code, leaving those users unable to sign in at all.
      if (isChallenge(data)) return;
      await setToken("access_token", data.tokens.access_token);
      await setToken("refresh_token", data.tokens.refresh_token);
      qc.setQueryData(["me"], data.user);
    },
  });
}

// Completes a login that stopped at the 2FA prompt. An authenticator code and
// a backup code differ only by endpoint, so one hook covers both.
export function useVerifyTOTP() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      pending_token: string;
      code: string;
      trust_device?: boolean;
      backup?: boolean;
    }): Promise<AuthResponse> => {
      const path = input.backup
        ? "/auth/totp/backup-codes/verify"
        : "/auth/totp/verify";
      const { data } = await apiClient.post(path, {
        pending_token: input.pending_token,
        code: input.code.trim(),
        trust_device: input.trust_device ?? false,
      });
      return data.data;
    },
    onSuccess: async (data) => {
      await setToken("access_token", data.tokens.access_token);
      await setToken("refresh_token", data.tokens.refresh_token);
      qc.setQueryData(["me"], data.user);
    },
  });
}

/* ── Two-factor enrolment ──────────────────────────────────────────────
   The challenge half shipped first, which left desktop users able to sign in
   with 2FA but only able to turn it on from the admin panel. These close that.

   The QR is rendered server-side as a PNG data URI, so no QR encoder ships in
   the desktop bundle. */

export interface TOTPStatus {
  enabled: boolean;
  backup_codes_remaining: number;
  trusted_devices: number;
}

export function useTOTPStatus() {
  return useQuery({
    queryKey: ["totp-status"],
    queryFn: async (): Promise<TOTPStatus> => {
      const { data } = await apiClient.get("/auth/totp/status");
      return data.data;
    },
  });
}

export function useTOTPSetup() {
  return useMutation({
    mutationFn: async (): Promise<{ secret: string; uri: string; qr_code: string }> => {
      const { data } = await apiClient.post("/auth/totp/setup", {});
      return data.data;
    },
  });
}

export function useEnableTOTP() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: { secret: string; code: string }): Promise<{ backup_codes: string[] }> => {
      const { data } = await apiClient.post("/auth/totp/enable", {
        secret: input.secret,
        code: input.code.trim(),
      });
      return data.data;
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["totp-status"] }),
  });
}

export function useDisableTOTP() {
  const qc = useQueryClient();
  return useMutation({
    // Re-authenticating with a password is the point: an unlocked machine
    // should not be enough to take the second factor off an account.
    mutationFn: async (password: string) => {
      const { data } = await apiClient.post("/auth/totp/disable", { password });
      return data;
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["totp-status"] }),
  });
}

export function useRegenerateBackupCodes() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (): Promise<{ backup_codes: string[] }> => {
      const { data } = await apiClient.post("/auth/totp/backup-codes", {});
      return data.data;
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["totp-status"] }),
  });
}

export function useRegister() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: RegisterInput): Promise<AuthResponse> => {
      const { data } = await apiClient.post("/auth/register", input);
      return data.data;
    },
    onSuccess: async (data) => {
      await setToken("access_token", data.tokens.access_token);
      await setToken("refresh_token", data.tokens.refresh_token);
      qc.setQueryData(["me"], data.user);
    },
  });
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      try {
        await apiClient.post("/auth/logout");
      } catch {
        // Best-effort — continue cleanup even if server call fails
      }
      await deleteToken("access_token");
      await deleteToken("refresh_token");
    },
    onSuccess: () => {
      qc.clear();
    },
  });
}
`
}

func desktopClientDataBackupPage() string {
	return `import { createFileRoute } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import {
  Database, Download, RefreshCw, Loader2, AlertCircle, CheckCircle2, Clock, HardDriveDownload, Save,
} from "lucide-react";
import { PageHeader } from "@/components/layout/page-header";
import {
  useBackups, useGenerateBackup, useDownloadBackup, useBackupSchedule, useUpdateBackupSchedule,
  type Backup, type BackupFrequency,
} from "@/hooks/use-backups";

export const Route = createFileRoute("/app/data-backup")({ component: DataBackupPage });

function formatBytes(n: number): string {
  if (!n) return "—";
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
  return (n / (1024 * 1024)).toFixed(1) + " MB";
}
function formatDate(iso?: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return d.toLocaleString(undefined, { month: "short", day: "numeric", year: "numeric", hour: "numeric", minute: "2-digit" });
}

const STATUS: Record<Backup["status"], { cls: string; icon: React.ElementType }> = {
  RUNNING: { cls: "bg-info/10 text-info-text", icon: Loader2 },
  READY: { cls: "bg-success/10 text-success-text", icon: CheckCircle2 },
  FAILED: { cls: "bg-danger/10 text-danger-text", icon: AlertCircle },
  PURGED: { cls: "bg-foreground-muted/10 text-foreground-muted", icon: Database },
};

function StatusBadge({ status }: { status: Backup["status"] }) {
  const s = STATUS[status];
  const Icon = s.icon;
  return (
    <span className={"inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-semibold " + s.cls}>
      <Icon className={"h-3 w-3 " + (status === "RUNNING" ? "animate-spin" : "")} /> {status}
    </span>
  );
}

const FREQUENCIES: { key: BackupFrequency; label: string; hint: string }[] = [
  { key: "daily", label: "Daily", hint: "every day" },
  { key: "weekly", label: "Weekly", hint: "every Sunday" },
  { key: "monthly", label: "Monthly", hint: "1st of month" },
  { key: "yearly", label: "Yearly", hint: "Jan 1" },
];

function ScheduleCard() {
  const { data: schedule, isLoading } = useBackupSchedule();
  const update = useUpdateBackupSchedule();
  const [freq, setFreq] = useState<BackupFrequency>("weekly");
  const [time, setTime] = useState("02:00");
  const [enabled, setEnabled] = useState(true);

  useEffect(() => {
    if (schedule) { setFreq(schedule.frequency); setTime(schedule.time); setEnabled(schedule.enabled); }
  }, [schedule]);

  const dirty = schedule && (schedule.frequency !== freq || schedule.time !== time || schedule.enabled !== enabled);

  return (
    <div className="rounded-xl border border-border bg-surface p-5">
      <div className="flex items-start justify-between gap-4">
        <div className="flex items-center gap-3">
          <span className="inline-flex h-9 w-9 items-center justify-center rounded-lg bg-accent/10 text-accent-text"><Clock className="h-5 w-5" /></span>
          <div>
            <h3 className="text-[15px] font-semibold text-foreground">Automatic backups</h3>
            <p className="text-[13px] text-foreground-secondary">A full backup runs on this schedule. Default is weekly.</p>
          </div>
        </div>
        <button
          type="button"
          onClick={() => setEnabled((v) => !v)}
          role="switch"
          aria-checked={enabled}
          className={"relative mt-1 inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors " + (enabled ? "bg-accent" : "bg-foreground-muted/40")}
        >
          <span className={"inline-block h-4 w-4 rounded-full bg-white transition-transform " + (enabled ? "translate-x-6" : "translate-x-1")} />
        </button>
      </div>

      <div className={"mt-4 transition-opacity " + (enabled ? "" : "pointer-events-none opacity-50")}>
        <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-foreground-muted">Frequency</p>
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          {FREQUENCIES.map((f) => (
            <button
              key={f.key}
              onClick={() => setFreq(f.key)}
              className={
                "rounded-lg border px-3 py-2.5 text-center transition-colors " +
                (freq === f.key ? "border-accent bg-accent/5 text-accent-text" : "border-border text-foreground-secondary hover:bg-surface-hover")
              }
            >
              <div className="text-[13px] font-medium text-foreground">{f.label}</div>
              <div className="text-[11px] text-foreground-muted">{f.hint}</div>
            </button>
          ))}
        </div>

        <div className="mt-4 flex items-end gap-4">
          <div>
            <label className="mb-1.5 block text-[11px] font-semibold uppercase tracking-wider text-foreground-muted">Time of day</label>
            <input
              type="time"
              value={time}
              onChange={(e) => setTime(e.target.value)}
              className="rounded-lg border border-border bg-surface-2 px-3 py-2 text-[13px] text-foreground outline-none focus:border-accent"
            />
          </div>
          <span className="pb-2 text-[12px] text-foreground-muted">server local time</span>
        </div>
      </div>

      <div className="mt-5 flex items-center justify-end gap-3">
        {update.isSuccess && !dirty && <span className="text-[12px] text-success">Saved</span>}
        {update.isError && <span className="text-[12px] text-danger">Couldn&apos;t save</span>}
        <button
          onClick={() => update.mutate({ frequency: freq, time, enabled })}
          disabled={isLoading || update.isPending || !dirty}
          className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50"
        >
          {update.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />} Save schedule
        </button>
      </div>
    </div>
  );
}

function DataBackupPage() {
  const { data: backups, isLoading } = useBackups();
  const generate = useGenerateBackup();
  const download = useDownloadBackup();

  const list = backups ?? [];
  const running = list.some((b) => b.status === "RUNNING");
  const latest = list.find((b) => b.status === "READY");

  return (
    <div>
      <PageHeader title="Data & Backup" description="Full-database snapshots — schedule them, or take one on demand." />

      <div className="mt-6 space-y-4">
        <ScheduleCard />

        {/* Latest + generate */}
        <div className="rounded-xl border border-border bg-surface p-5">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <span className="inline-flex h-11 w-11 items-center justify-center rounded-xl bg-accent/10 text-accent-text"><HardDriveDownload className="h-6 w-6" /></span>
              <div>
                <div className="text-[13px] text-foreground-secondary">Latest backup</div>
                {latest ? (
                  <>
                    <div className="text-[16px] font-semibold text-foreground">{formatDate(latest.created_at)}</div>
                    <div className="text-[12px] text-foreground-muted">{formatBytes(latest.size_bytes)} · {latest.table_count} tables · {latest.row_count.toLocaleString()} rows</div>
                  </>
                ) : (
                  <div className="text-[15px] font-medium text-foreground-muted">No backup yet</div>
                )}
              </div>
            </div>
            <div className="flex items-center gap-2">
              {latest && (
                <button
                  onClick={() => download.mutate(latest.id)}
                  disabled={download.isPending}
                  className="inline-flex items-center gap-2 rounded-lg border border-border px-4 py-2 text-[13px] font-medium text-foreground hover:bg-surface-hover disabled:opacity-50"
                >
                  <Download className="h-4 w-4" /> Download
                </button>
              )}
              <button
                onClick={() => generate.mutate()}
                disabled={generate.isPending || running}
                className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-[13px] font-semibold text-white hover:bg-accent-hover disabled:opacity-50"
              >
                {generate.isPending || running ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />} Generate now
              </button>
            </div>
          </div>
          {generate.isError && (
            <p className="mt-3 flex items-center gap-2 rounded-lg bg-danger/10 px-3 py-2 text-[12px] text-danger-text">
              <AlertCircle className="h-4 w-4 shrink-0" />
              {(generate.error as { response?: { data?: { error?: { message?: string } } } })?.response?.data?.error?.message ?? "Failed to start the backup"}
            </p>
          )}
        </div>

        {/* History */}
        <div className="rounded-xl border border-border bg-surface overflow-hidden">
          <div className="border-b border-border-subtle px-5 py-3 text-[13px] font-semibold text-foreground">Recent backups</div>
          {isLoading ? (
            <div className="flex items-center justify-center py-14"><Loader2 className="h-5 w-5 animate-spin text-foreground-muted" /></div>
          ) : list.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-14 text-center">
              <Database className="h-8 w-8 text-foreground-muted" />
              <p className="mt-3 text-[14px] font-medium text-foreground">No backups yet</p>
              <p className="text-[13px] text-foreground-secondary">Generate one now, or wait for the next scheduled run.</p>
            </div>
          ) : (
            <table className="w-full text-[13px]">
              <thead className="border-b border-border-subtle text-foreground-secondary">
                <tr>
                  <th className="px-5 py-2 text-left font-medium">Date</th>
                  <th className="px-4 py-2 text-left font-medium">Kind</th>
                  <th className="px-4 py-2 text-left font-medium">Status</th>
                  <th className="px-4 py-2 text-right font-medium">Size</th>
                  <th className="px-4 py-2 text-right font-medium">Rows</th>
                  <th className="px-5 py-2 text-right font-medium"></th>
                </tr>
              </thead>
              <tbody>
                {list.map((b) => (
                  <tr key={b.id} className="border-b border-border-subtle last:border-0">
                    <td className="px-5 py-2.5 text-foreground">{formatDate(b.created_at)}</td>
                    <td className="px-4 py-2.5 text-foreground-secondary">{b.kind}</td>
                    <td className="px-4 py-2.5">
                      <StatusBadge status={b.status} />
                      {b.status === "FAILED" && b.error && <div className="mt-1 max-w-xs truncate text-[11px] text-danger" title={b.error}>{b.error}</div>}
                    </td>
                    <td className="px-4 py-2.5 text-right text-foreground-secondary">{formatBytes(b.size_bytes)}</td>
                    <td className="px-4 py-2.5 text-right text-foreground-secondary">{b.row_count ? b.row_count.toLocaleString() : "—"}</td>
                    <td className="px-5 py-2.5 text-right">
                      {b.status === "READY" && (
                        <button
                          onClick={() => download.mutate(b.id)}
                          disabled={download.isPending}
                          className="inline-flex items-center gap-1.5 rounded-md border border-border px-2.5 py-1 text-[12px] font-medium text-foreground hover:bg-surface-hover disabled:opacity-50"
                        >
                          <Download className="h-3.5 w-3.5" /> Download
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <p className="text-[12px] text-foreground-muted">
          Each archive is a ZIP: one CSV per table, a <code className="rounded bg-surface-2 px-1 py-0.5 font-mono text-[11px]">dump.sql</code> of INSERTs,
          and a <code className="rounded bg-surface-2 px-1 py-0.5 font-mono text-[11px]">metadata.json</code> manifest. Restore with <code className="rounded bg-surface-2 px-1 py-0.5 font-mono text-[11px]">grit restore backup.zip</code>.
        </p>
      </div>
    </div>
  );
}
`
}

func desktopClientUseBackups() string {
	return `import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/lib/api-client";

export interface Backup {
  id: string;
  kind: "SCHEDULED" | "WEEKLY" | "MANUAL" | "CLI";
  status: "RUNNING" | "READY" | "FAILED" | "PURGED";
  size_bytes: number;
  table_count: number;
  row_count: number;
  error?: string;
  created_at: string;
  completed_at?: string;
}

export type BackupFrequency = "daily" | "weekly" | "monthly" | "yearly";

export interface BackupSchedule {
  frequency: BackupFrequency;
  time: string; // "HH:MM"
  enabled: boolean;
}

// Poll every 3s while a backup is RUNNING, then go idle.
export function useBackups() {
  return useQuery<Backup[]>({
    queryKey: ["backups"],
    queryFn: async () => (await apiClient.get("/backups")).data.data ?? [],
    refetchInterval: (query) =>
      (query.state.data ?? []).some((b) => b.status === "RUNNING") ? 3000 : false,
  });
}

export function useGenerateBackup() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => (await apiClient.post("/backups/generate")).data.data as Backup,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["backups"] }),
  });
}

// Mints a 15-minute pre-signed URL, then opens it so the OS downloads the file.
export function useDownloadBackup() {
  return useMutation({
    mutationFn: async (id: string) => (await apiClient.get(` + "`" + `/backups/${id}/download` + "`" + `)).data.data.url as string,
    onSuccess: (url) => { window.open(url, "_blank"); },
  });
}

export function useBackupSchedule() {
  return useQuery<BackupSchedule>({
    queryKey: ["backup-schedule"],
    queryFn: async () => (await apiClient.get("/backup-settings")).data.data,
  });
}

export function useUpdateBackupSchedule() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (s: BackupSchedule) => (await apiClient.put("/backup-settings", s)).data.data as BackupSchedule,
    onSuccess: (data) => qc.setQueryData(["backup-schedule"], data),
  });
}
`
}
