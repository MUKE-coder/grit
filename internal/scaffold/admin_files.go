package scaffold

import (
	"fmt"
	"path/filepath"
)

// adminLoginPageForStyle returns the login page for the given style variant.
func adminLoginPageForStyle(style string) string {
	switch style {
	case "modern":
		return modernLoginPage()
	case "minimal":
		return minimalLoginPage()
	case "glass":
		return glassLoginPage()
	case "centered":
		return centeredLoginPage()
	default:
		return adminLoginPage()
	}
}

// adminSignUpPageForStyle returns the sign-up page for the given style variant.
func adminSignUpPageForStyle(style string) string {
	switch style {
	case "modern":
		return modernSignUpPage()
	case "minimal":
		return minimalSignUpPage()
	case "glass":
		return glassSignUpPage()
	case "centered":
		return centeredSignUpPage()
	default:
		return adminSignUpPage()
	}
}

// adminForgotPasswordPageForStyle returns the forgot password page for the given style variant.
func adminForgotPasswordPageForStyle(style string) string {
	switch style {
	case "modern":
		return modernForgotPasswordPage()
	case "minimal":
		return minimalForgotPasswordPage()
	case "glass":
		return glassForgotPasswordPage()
	case "centered":
		return centeredForgotPasswordPage()
	default:
		return adminForgotPasswordPage()
	}
}

// adminDashboardPageForStyle returns the dashboard page for the given style variant.
// v3.31.1: the default branch now serves the captivating dashboard
// (stat grid + 7-day chart + severity donut + recent activity feed +
// quick access tiles). The legacy styles still get their original look
// so existing apps that opted into modern/minimal/glass don't visually
// regress on upgrade.
func adminDashboardPageForStyle(style string) string {
	switch style {
	case "modern":
		return modernDashboardPage()
	case "minimal":
		return minimalDashboardPage()
	case "glass":
		return glassDashboardPage()
	case "centered":
		return adminCaptivatingDashboard()
	default:
		return adminCaptivatingDashboard()
	}
}

// socialLoginButtonsJSX returns the shared social login buttons JSX snippet.
// Insert this between the submit button and the "Don't have an account?" or "Already have an account?" text.
func socialLoginButtonsJSX() string {
	return `
          {/* Social Login */}
          <div className="relative my-6">
            <div className="absolute inset-0 flex items-center">
              <div className="w-full border-t border-border" />
            </div>
            <div className="relative flex justify-center text-xs">
              <span className="bg-background px-3 text-text-muted lg:bg-transparent">or continue with</span>
            </div>
          </div>

          <div className="flex gap-3">
            <a
              href={apiUrl("/api/auth/oauth/google")}
              className="flex flex-1 items-center justify-center gap-2 rounded-lg border border-border bg-white px-4 py-2.5 text-sm font-medium text-gray-700 hover:bg-gray-50 transition-colors"
            >
              <svg className="h-5 w-5" viewBox="0 0 24 24">
                <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4" />
                <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853" />
                <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05" />
                <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335" />
              </svg>
              Google
            </a>
            <a
              href={apiUrl("/api/auth/oauth/github")}
              className="flex flex-1 items-center justify-center gap-2 rounded-lg border border-border bg-[#24292f] px-4 py-2.5 text-sm font-medium text-white hover:bg-[#2f363d] transition-colors"
            >
              <svg className="h-5 w-5" fill="currentColor" viewBox="0 0 24 24">
                <path fillRule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2z" clipRule="evenodd" />
              </svg>
              GitHub
            </a>
          </div>
`
}

// adminAuthCallbackPage returns the OAuth callback page for the admin panel.
func adminAuthCallbackPage() string {
	return `"use client";

import { Suspense, useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { apiClient } from "@/lib/api-client";
import { useQueryClient } from "@tanstack/react-query";

// OAuth flow (Grit 3.27+):
//   1. /api/auth/oauth/:provider redirects to the provider
//   2. provider hits /api/auth/oauth/:provider/callback (the GO route)
//   3. that handler:
//        a. exchanges code for user info
//        b. finds-or-creates the user
//        c. generates JWT tokens
//        d. SETS HttpOnly grit_access + grit_refresh cookies via Set-Cookie
//        e. redirects to this page with NO query params
//   4. this page just probes /api/auth/me (which works because the cookies
//      from step d arrived on the redirect response) and routes the user
//      to the right area based on their role.
// The tokens never travel as URL params, never sit in browser history,
// never get logged in nginx access logs.
//
// useSearchParams forces a client bailout during prerender unless it's
// wrapped in a Suspense boundary. The inner component does the work;
// the page export just provides the boundary.
export default function AuthCallbackPage() {
  return (
    <Suspense fallback={<CallbackSpinner />}>
      <CallbackInner />
    </Suspense>
  );
}

function CallbackInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const processed = useRef(false);

  useEffect(() => {
    if (processed.current) return;
    processed.current = true;

    const error = searchParams.get("error");

    if (error) {
      router.push("/login?error=" + encodeURIComponent(error));
      return;
    }

    // The HttpOnly auth cookies are already in place (set by the Go
    // OAuth handler before it 307-redirected here). Probe /me to grab
    // the user and decide where to route them.
    apiClient
      .get("/api/auth/me")
      .then(({ data }) => {
        const user = data.data;
        queryClient.setQueryData(["me"], user);
        router.push(user.role === "USER" ? "/account" : "/dashboard");
      })
      .catch(() => {
        // /me failed even though we just landed here — either the
        // cookies were dropped (cross-origin same-site weirdness),
        // CORS misconfigured, or the user is disabled. Send them
        // back to login with a generic message.
        router.push("/login?error=Authentication+failed");
      });
  }, [searchParams, router, queryClient]);

  return <CallbackSpinner />;
}

function CallbackSpinner() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-background">
      <div className="text-center">
        <div className="inline-flex h-10 w-10 animate-spin items-center justify-center rounded-full border-2 border-accent border-t-transparent" />
        <p className="mt-4 text-sm text-text-secondary">Signing you in...</p>
      </div>
    </div>
  );
}
`
}

func writeAdminFiles(root string, opts Options) error {
	for path, content := range adminFileMap(root, opts) {
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return writeAdminExtras(root, opts)
}

// adminFileMap is every framework-owned file in apps/admin.
//
// One map, shared by the scaffold and by grit upgrade. It used to be two, and
// the second one was missing 59 entries, which meant a bug in any of those files
// could not be fixed in an existing project: the fix shipped, and upgrade had no
// idea the file existed. The api-keys page shipped with a literal newline inside
// a TS string, so every scaffolded admin failed to compile, and that was the
// bug that made the duplication too expensive to keep.
//
// Files a person is expected to edit are excluded by upgrade rather than left
// out here. See userOwnedAdminFiles.
func adminFileMap(root string, opts Options) map[string]string {
	adminRoot := filepath.Join(root, "apps", "admin")

	files := map[string]string{
		// Config files
		filepath.Join(adminRoot, "package.json"):   adminPackageJSON(opts),
		filepath.Join(adminRoot, "next.config.ts"): adminNextConfig(opts),

		// i18n is NOT scaffolded here. `grit add i18n` writes these same six
		// files and does the three things the scaffold cannot: add the
		// next-intl dependency, wrap the root layout in NextIntlClientProvider,
		// and register the plugin in next.config. Emitting them unconditionally
		// shipped a language switcher importing a package that was not
		// installed — three type errors in every fresh admin — and, because
		// `add i18n` skips files that already exist, the broken copies then
		// blocked the command that would have fixed them.
		filepath.Join(adminRoot, "postcss.config.js"):  postCSSConfigFor(adminRoot),
		filepath.Join(adminRoot, "tsconfig.json"):      adminTSConfig(),
		filepath.Join(adminRoot, "app", "globals.css"): adminGlobalCSS(),
		filepath.Join(adminRoot, "app", "layout.tsx"):  adminRootLayout(opts),

		// Root redirect page
		filepath.Join(adminRoot, "app", "page.tsx"): adminRedirectPage(),

		// Error pages
		filepath.Join(adminRoot, "app", "error.tsx"):        adminErrorPage(),
		filepath.Join(adminRoot, "app", "not-found.tsx"):    adminNotFoundPage(),
		filepath.Join(adminRoot, "app", "global-error.tsx"): adminGlobalErrorPage(),

		// Auth pages — (auth) route group. v3.28: theme-aware AuthShell
		// dispatcher renders the right layout at runtime based on THEME env,
		// so pages stay thin and the legacy style switches are bypassed when
		// a theme is set.
		filepath.Join(adminRoot, "app", "(auth)", "login", "page.tsx"):              adminThemedLoginPage(),
		filepath.Join(adminRoot, "app", "(auth)", "forgot-password", "page.tsx"):    adminThemedForgotPasswordPage(),
		filepath.Join(adminRoot, "app", "(auth)", "verify-email", "page.tsx"):       adminVerifyEmailPage(),
		filepath.Join(adminRoot, "components", "chrome", "EmailVerifiedBanner.tsx"): adminEmailVerifiedBanner(),
		filepath.Join(adminRoot, "app", "(auth)", "reset-password", "page.tsx"):     adminThemedResetPasswordPage(),
		filepath.Join(adminRoot, "app", "(auth)", "callback", "page.tsx"):           adminAuthCallbackPage(),
		filepath.Join(adminRoot, "app", "(auth)", "magic-link", "page.tsx"):         adminMagicLinkPage(),
		filepath.Join(adminRoot, "components", "dashboard", "security-nudges.tsx"):  adminDashboardNudgesTSX(),

		// Theme-aware auth shells (v3.28)
		filepath.Join(adminRoot, "components", "auth", "AuthShell.tsx"):         adminAuthShellDispatcher(),
		filepath.Join(adminRoot, "components", "auth", "AtlasAuthShell.tsx"):    adminAtlasAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "AuroraAuthShell.tsx"):   adminAuroraAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "PulseAuthShell.tsx"):    adminPulseAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "CoralAuthShell.tsx"):    adminCoralAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "AmberAuthShell.tsx"):    adminAmberAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "SkyAuthShell.tsx"):      adminSkyAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "MonoAuthShell.tsx"):     adminMonoAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "EmeraldAuthShell.tsx"):  adminEmeraldAuthShell(),
		filepath.Join(adminRoot, "components", "auth", "SocialAuthButtons.tsx"): adminAuthSocialButtons(),

		// Chrome components (v3.29) — page header, dark toggle, user menu,
		// notification bell, refactored collapsible sidebar with 2-logo brand.
		filepath.Join(adminRoot, "components", "chrome", "PageHeader.tsx"):         adminPageHeaderComponent(),
		filepath.Join(adminRoot, "components", "chrome", "LiveClock.tsx"):          adminLiveClock(),
		filepath.Join(adminRoot, "components", "chrome", "DarkModeToggle.tsx"):     adminDarkModeToggleComponent(),
		filepath.Join(adminRoot, "components", "chrome", "UserMenu.tsx"):           adminUserMenuComponent(),
		filepath.Join(adminRoot, "components", "chrome", "NotificationBell.tsx"):   adminNotificationBellComponent(),
		filepath.Join(adminRoot, "components", "chrome", "CollapsibleSidebar.tsx"): adminCollapsibleSidebarComponent(opts),
		filepath.Join(adminRoot, "components", "chrome", "SessionWatchdog.tsx"):    adminSessionWatchdogComponent(),
		filepath.Join(adminRoot, "components", "chrome", "system-guard.tsx"):       adminSystemGuardComponent(),
		filepath.Join(adminRoot, "components", "chrome", "QuickAccess.tsx"):        adminQuickAccessComponent(),
		filepath.Join(adminRoot, "components", "chrome", "FloatingDock.tsx"):       adminFloatingDock(),
		filepath.Join(adminRoot, "components", "chrome", "CommandPalette.tsx"):     adminCommandPaletteComponent(),
		filepath.Join(adminRoot, "components", "chrome", "TopBar.tsx"):             adminTopBarComponent(),

		// UI primitives (v3.29) — responsive form/table building blocks.
		filepath.Join(adminRoot, "components", "ui", "ResponsiveSheet.tsx"): adminResponsiveSheetComponent(),
		filepath.Join(adminRoot, "components", "ui", "CurrencyInput.tsx"):   adminCurrencyInputComponent(),
		filepath.Join(adminRoot, "components", "ui", "IconButton.tsx"):      adminIconButtonComponent(),
		// Swappable slots — see admin_ui_primitives.go.
		filepath.Join(adminRoot, "components", "ui", "button.tsx"):          adminButtonPrimitive(),
		filepath.Join(adminRoot, "components", "ui", "input.tsx"):           adminInputPrimitive(),
		filepath.Join(adminRoot, "components", "ui", "ResponsiveTable.tsx"): adminResponsiveTableComponent(),
		filepath.Join(adminRoot, "components", "ui", "pill.tsx"):            adminPillPrimitive(),
		filepath.Join(adminRoot, "components", "ui", "empty-state.tsx"):     adminEmptyStatePrimitive(),
		filepath.Join(adminRoot, "components", "ui", "segmented.tsx"):       adminSegmentedPrimitive(),
		filepath.Join(adminRoot, "components", "ui", "tabs-underline.tsx"):  adminUnderlineTabsPrimitive(),
		filepath.Join(adminRoot, "components", "ui", "radio-card.tsx"):      adminRadioCardPrimitive(),
		filepath.Join(adminRoot, "components", "ui", "hub-tile.tsx"):        adminHubTilePrimitive(),
		filepath.Join(adminRoot, "components", "ui", "note.tsx"):            adminNotePrimitive(),
		filepath.Join(adminRoot, "components", "ui", "copy-button.tsx"):     adminCopyButtonPrimitive(),
		filepath.Join(adminRoot, "components", "ui", "stat-strip.tsx"):      adminStatStripPrimitive(),
		filepath.Join(adminRoot, "lib", "export.ts"):                        adminExportLib(),
		filepath.Join(adminRoot, "hooks", "use-system-health.ts"):           adminUseSystemHealth(),

		// v3.31 UX bundle — toast hook with milliseconds, skeleton, UserCell
		// table helper, system hub page, full notifications page.
		filepath.Join(adminRoot, "hooks", "use-toasted-mutation.ts"):                          adminToastHook(),
		filepath.Join(adminRoot, "components", "ui", "Skeleton.tsx"):                          adminSkeletonComponent(),
		filepath.Join(adminRoot, "components", "ui", "UserCell.tsx"):                          adminUserCellComponent(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "page.tsx"):                  adminSystemHubPageV2(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "notifications", "page.tsx"): adminNotificationsPage(),
		// v3.31.5: dedicated System Health / Security / Performance pages.
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "health", "page.tsx"):         adminSystemHealthPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "security", "page.tsx"):       adminSecurityPageV2(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "access-reviews", "page.tsx"): adminAccessReviewPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "gdpr", "page.tsx"):           adminGDPRPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "audit", "page.tsx"):          adminAuditPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "threats", "page.tsx"):        adminThreatsPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "api-keys", "page.tsx"):       adminAPIKeysPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "knowledge", "page.tsx"):      adminKnowledgePage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "assistant", "page.tsx"):      adminAssistantPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "ai-analytics", "page.tsx"):   adminAIAnalyticsPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "ai-agents", "page.tsx"):      adminAIAgentsPage(),
		// Ask: the same tools the MCP server offers, driven by somebody typing a
		// question instead of by an agent.
		filepath.Join(adminRoot, "components", "ai", "AskLauncher.tsx"):             adminAskLauncher(),
		filepath.Join(adminRoot, "components", "ai", "AskComposer.tsx"):             adminAskComposer(),
		filepath.Join(adminRoot, "components", "ai", "AskPanel.tsx"):                adminAskPanel(),
		filepath.Join(adminRoot, "components", "ai", "conversation.tsx"):            adminConversation(),
		filepath.Join(adminRoot, "components", "ai", "ToolOutput.tsx"):              adminToolOutput(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "sso", "page.tsx"): adminSSOPage(),
		// Roles & permissions. The SAME component is used by the Vite admin — a
		// permission editor that disagreed between the two would be a security
		// bug, not a cosmetic one.
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "roles", "page.tsx"):       adminRolesPage(),
		filepath.Join(adminRoot, "hooks", "use-roles.ts"):                                   adminUseRoles(),
		filepath.Join(adminRoot, "hooks", "use-permissions.ts"):                             adminUsePermissions(),
		filepath.Join(adminRoot, "hooks", "use-modules.ts"):                                 adminUseModules(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "performance", "page.tsx"): adminPerformancePageV2(),
		// v3.31.20: public form-share management page (Phase 2)
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "form-shares", "page.tsx"): adminFormSharesPage(),

		// Dashboard route group layout
		filepath.Join(adminRoot, "app", "(dashboard)", "layout.tsx"): adminDashboardLayout(),

		// Lib
		filepath.Join(adminRoot, "lib", "api-core.ts"):    apiCoreTS(opts),
		filepath.Join(adminRoot, "lib", "active-org.ts"):  activeOrgTS(opts),
		filepath.Join(adminRoot, "lib", "detail-href.ts"): adminDetailHrefTS(opts),
		filepath.Join(adminRoot, "lib", "api-client.ts"):  adminAPIClient(),
		// The session marker and the edge gate that reads it (review 2.15).
		// proxy.ts is skipped for the embedded panel: the web app it lives inside
		// has a proxy of its own, carrying adminGate.
		filepath.Join(adminRoot, "lib", "admin-session.ts"):     adminSessionLib(opts),
		filepath.Join(adminRoot, "proxy.ts"):                    adminProxyTS(),
		filepath.Join(adminRoot, "lib", "tiptap-extensions.ts"): adminTiptapExtensions(),
		filepath.Join(adminRoot, "lib", "query-client.ts"):      adminQueryClient(),
		filepath.Join(adminRoot, "lib", "utils.ts"):             adminUtils(),
		filepath.Join(adminRoot, "lib", "safe-href.ts"):         adminSafeHrefTS(),
		filepath.Join(adminRoot, "components.json"):             nextComponentsJSON(),
		filepath.Join(adminRoot, "lib", "resource.ts"):          adminResourceTypes(),
		filepath.Join(adminRoot, "lib", "form-values.ts"):       adminFormValues(),
		filepath.Join(adminRoot, "lib", "icons.ts"):             adminIconMap(),
		filepath.Join(adminRoot, "lib", "i18n.tsx"):             adminI18nLib(),
		filepath.Join(adminRoot, "lib", "formatters.ts"):        adminFormatters(),
		filepath.Join(adminRoot, "lib", "file-accepts.ts"):      adminFileAcceptsLib(),
		// v3.31.35 — SheetJS-backed Excel/CSV/JSON helpers used by the
		// export menu and import modal on every resource list page.
		filepath.Join(adminRoot, "lib", "read-document.ts"): adminReadDocument(),
		filepath.Join(adminRoot, "lib", "excel-utils.ts"):   adminExcelUtils(),

		// Shared components
		filepath.Join(adminRoot, "components", "shared", "providers.tsx"): adminProviders(),

		// Layout components
		filepath.Join(adminRoot, "components", "layout", "admin-layout.tsx"): adminLayoutComponent(),
		filepath.Join(adminRoot, "components", "chrome", "StatCards.tsx"):    adminStatCards(),
		filepath.Join(adminRoot, "components", "forms", "unsaved-guard.tsx"): adminUnsavedGuard(),

		// Table components
		filepath.Join(adminRoot, "components", "tables", "data-table.tsx"):      adminDataTable(),
		filepath.Join(adminRoot, "components", "tables", "column-header.tsx"):   adminColumnHeader(),
		filepath.Join(adminRoot, "components", "tables", "cell-renderers.tsx"):  adminCellRenderers(),
		filepath.Join(adminRoot, "components", "tables", "stacked-cell.tsx"):    adminStackedCell(),
		filepath.Join(adminRoot, "components", "tables", "table-filters.tsx"):   adminTableFilters(),
		filepath.Join(adminRoot, "components", "tables", "bulk-action-bar.tsx"): adminBulkActionBar(),
		filepath.Join(adminRoot, "components", "tables", "table-tabs.tsx"):      adminTableTabs(),
		// The spreadsheet editors: one grid core, and the two things it is
		// used for. Bulk edit opens the selection in it; Bulk Create opens
		// blank rows.
		filepath.Join(adminRoot, "components", "tables", "data-grid.tsx"):         adminDataGrid(),
		filepath.Join(adminRoot, "components", "insights", "insights-panel.tsx"):  adminInsightsPanel(),
		filepath.Join(adminRoot, "components", "insights", "insights-charts.tsx"): adminInsightsCharts(),
		filepath.Join(adminRoot, "components", "tables", "bulk-edit-grid.tsx"):    adminBulkEditGrid(),
		filepath.Join(adminRoot, "components", "tables", "bulk-create-grid.tsx"):  adminBulkCreateGrid(),
		filepath.Join(adminRoot, "components", "tables", "table-toolbar.tsx"):     adminTableToolbar(),
		filepath.Join(adminRoot, "components", "tables", "date-filter.tsx"):       adminDateFilter(),
		// v3.31.35 — export menu (CSV/Excel/JSON dropdown with
		// all-pages fetch) + import modal (drop file -> preview ->
		// batched POST). Both client-side via SheetJS.
		filepath.Join(adminRoot, "components", "tables", "export-menu.tsx"):       adminExportMenu(),
		filepath.Join(adminRoot, "components", "tables", "import-modal.tsx"):      adminImportModal(),
		filepath.Join(adminRoot, "components", "tables", "table-pagination.tsx"):  adminTablePagination(),
		filepath.Join(adminRoot, "components", "tables", "table-skeleton.tsx"):    adminTableSkeleton(),
		filepath.Join(adminRoot, "components", "tables", "table-empty-state.tsx"): adminTableEmptyState(),

		// Form components
		filepath.Join(adminRoot, "components", "forms", "form-builder.tsx"):                              adminFormBuilder(),
		filepath.Join(adminRoot, "components", "forms", "form-modal.tsx"):                                adminFormModal(),
		filepath.Join(adminRoot, "components", "forms", "form-sheet.tsx"):                                adminFormSheet(),
		filepath.Join(adminRoot, "components", "forms", "form-page.tsx"):                                 adminFormPage(),
		filepath.Join(adminRoot, "components", "forms", "update-groups.tsx"):                             adminUpdateGroups(),
		filepath.Join(adminRoot, "components", "forms", "form-stepper.tsx"):                              adminFormStepper(),
		filepath.Join(adminRoot, "components", "forms", "form-modal-steps.tsx"):                          adminFormModalSteps(),
		filepath.Join(adminRoot, "components", "forms", "form-page-steps.tsx"):                           adminFormPageSteps(),
		filepath.Join(adminRoot, "components", "forms", "fields", "generate-button.tsx"):                 adminGenerateButton(),
		filepath.Join(adminRoot, "components", "forms", "fields", "text-field.tsx"):                      adminTextField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "textarea-field.tsx"):                  adminTextareaField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "number-field.tsx"):                    adminNumberField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "money-field.tsx"):                     adminMoneyField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "select-field.tsx"):                    adminSelectField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "date-field.tsx"):                      adminDateField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "toggle-field.tsx"):                    adminToggleField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "checkbox-field.tsx"):                  adminCheckboxField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "radio-field.tsx"):                     adminRadioField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "checkbox-group-field.tsx"):            adminCheckboxGroupField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "image-field.tsx"):                     adminImageField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "images-field.tsx"):                    adminImagesField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "video-field.tsx"):                     adminVideoField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "videos-field.tsx"):                    adminVideosField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "file-field.tsx"):                      adminFileField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "files-field.tsx"):                     adminFilesField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "relationship-select-field.tsx"):       adminRelationshipSelectField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "multi-relationship-select-field.tsx"): adminMultiRelationshipSelectField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "inline-create-dialog.tsx"):            adminInlineCreateDialog(),
		filepath.Join(adminRoot, "components", "forms", "fields", "line-items-field.tsx"):                adminLineItemsField(),
		filepath.Join(adminRoot, "components", "forms", "fields", "rich-text-field.tsx"):                 adminRichTextField(),

		// UI components
		filepath.Join(adminRoot, "components", "ui", "dropzone.tsx"):      adminDropzone(),
		filepath.Join(adminRoot, "components", "ui", "use-confirm.tsx"):   adminUseConfirm(),
		filepath.Join(adminRoot, "components", "ui", "confirm-modal.tsx"): adminConfirmModal(),

		// Resource components
		filepath.Join(adminRoot, "components", "resource", "resource-page.tsx"):        adminResourcePage(),
		filepath.Join(adminRoot, "components", "resource", "resource-detail-page.tsx"): adminResourceDetailPage(),
		filepath.Join(adminRoot, "components", "resource", "resource-tree.tsx"):        adminResourceTree(),
		filepath.Join(adminRoot, "components", "resource", "tree-breadcrumbs.tsx"):     adminTreeBreadcrumbs(),

		// Resource definitions
		filepath.Join(adminRoot, "resources", "index.ts"):                  adminResourceRegistry(),
		filepath.Join(adminRoot, "resources", "users", "users.ts"):         adminUsersResource(),
		filepath.Join(adminRoot, "resources", "users", "users.custom.tsx"): AdminResourceCustomStub("User", "User"),
		filepath.Join(adminRoot, "resources", "blogs", "blogs.ts"):         adminBlogsResource(),
		filepath.Join(adminRoot, "resources", "blogs", "blogs.custom.tsx"): AdminResourceCustomStub("Blog", "Blog"),

		// Profile components
		filepath.Join(adminRoot, "components", "profile", "delete-account-dialog.tsx"): adminDeleteAccountDialog(),
		filepath.Join(adminRoot, "components", "profile", "active-sessions.tsx"):       adminActiveSessions(),
		filepath.Join(adminRoot, "components", "profile", "two-factor-card.tsx"):       adminTwoFactorCard(),

		// Hooks
		filepath.Join(adminRoot, "hooks", "use-auth.ts"):                       adminUseAuth(),
		filepath.Join(adminRoot, "hooks", "use-resource.ts"):                   adminUseResource(),
		filepath.Join(adminRoot, "hooks", "use-notifications.ts"):              adminUseNotifications(),
		filepath.Join(adminRoot, "hooks", "use-resource-controller.ts"):        adminUseResourceController(),
		filepath.Join(adminRoot, "hooks", "use-resource-url-state.ts"):         adminUseResourceURLState(),
		filepath.Join(adminRoot, "hooks", "use-resource-selection.ts"):         adminUseResourceSelection(),
		filepath.Join(adminRoot, "hooks", "use-resource-dialogs.ts"):           adminUseResourceDialogs(),
		filepath.Join(adminRoot, "hooks", "use-resource-detail-controller.ts"): adminUseResourceDetailController(),
		filepath.Join(adminRoot, "hooks", "use-system.ts"):                     adminUseSystem(),
		filepath.Join(adminRoot, "hooks", "use-api-keys.ts"):                   adminUseAPIKeys(),
		filepath.Join(adminRoot, "hooks", "use-sso.ts"):                        adminUseSSO(),
		filepath.Join(adminRoot, "hooks", "use-form-shares.ts"):                adminUseFormShares(),
		filepath.Join(adminRoot, "hooks", "use-access-reviews.ts"):             adminUseAccessReviews(),
		filepath.Join(adminRoot, "hooks", "use-profile.ts"):                    adminUseProfile(),
		// v3.31.40 — per-user dashboard customisation
		filepath.Join(adminRoot, "hooks", "use-dashboard-layout.ts"):                        adminUseDashboardLayoutTS(),
		filepath.Join(adminRoot, "lib", "dashboard-catalog.ts"):                             adminDashboardCatalogTS(),
		filepath.Join(adminRoot, "app", "(dashboard)", "settings", "dashboard", "page.tsx"): adminDashboardSettingsPageTS(),

		// Dashboard pages — (dashboard) route group (style variant)
		filepath.Join(adminRoot, "app", "(dashboard)", "dashboard", "page.tsx"):                                    adminDashboardPageForStyle(opts.Style),
		filepath.Join(adminRoot, "app", "(dashboard)", "profile", "page.tsx"):                                      adminCaptivatingProfile(),
		filepath.Join(adminRoot, "app", "(dashboard)", "resources", "users", "page.tsx"):                           adminUsersPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "resources", "users", adminDetailSegment(opts), "page.tsx"): adminResourceDetailRoute("users", "users", "Users", opts),
		// The Blog resource runs on <ResourcePage> like every other resource
		// (contact-app review M42). Its content field is a richtext field, which
		// renders the Word-style editor below.
		filepath.Join(adminRoot, "app", "(dashboard)", "resources", "blogs", "page.tsx"):                           adminBlogsPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "resources", "blogs", adminDetailSegment(opts), "page.tsx"): adminResourceDetailRoute("blogs", "blogs", "Blogs", opts),
		filepath.Join(adminRoot, "components", "forms", "word-editor.tsx"):                                         adminWordEditor(),

		// System pages — under (dashboard) route group
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "jobs", "page.tsx"):   adminJobsPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "sagas", "page.tsx"):  adminSagasPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "routes", "page.tsx"): adminRoutesPage(),
		// v3.31.77 — full-database backups (weekly cron + manual + download)
		filepath.Join(adminRoot, "hooks", "use-backups.ts"):                             adminUseBackups(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "backups", "page.tsx"): adminBackupsPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "files", "page.tsx"):   adminFilesPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "cron", "page.tsx"):    adminCronPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "mail", "page.tsx"):    adminMailPage(),
		// v3.31.5: /system/security + /system/performance were redesigned;
		// the original adminSecurityPage / adminObservabilityPage live on as
		// alternates under /observability (kept for compatibility) but the
		// canonical security surface now lives at /system/security (wired above).
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "observability", "page.tsx"): adminObservabilityPage(),
		filepath.Join(adminRoot, "public", ".gitkeep"):                                        "",

		// v3.30 — activity dashboard + ticket system pages
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "activity", "page.tsx"):                          adminWalkieActivityPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "support", "page.tsx"):                           adminSupportListPage(),
		filepath.Join(adminRoot, "app", "(dashboard)", "system", "support", adminDetailSegment(opts), "page.tsx"): adminTicketThreadPage(opts),
	}

	if adminStyleUsesWidgets(opts.Style) {
		for rel, body := range adminWidgetFiles() {
			files[filepath.Join(adminRoot, rel)] = body
		}
	}

	// The inputs, cells and rules for the formatted field types.
	for path, body := range adminFieldTypeFiles(adminRoot) {
		files[path] = body
	}

	return files
}

// adminExtraWriters write framework-owned admin files that live outside the
// map above: the per-resource dashboard widgets (v3.31.44) and the preset
// chart builder (v3.31.47). The scaffold and grit upgrade both run this list.
// Before v3.222.1 upgrade ran neither writer, so no fix to those files ever
// reached a project that already existed.
var adminExtraWriters = []func(root string, opts Options) error{
	func(root string, opts Options) error {
		if err := writeAdminResourceDashboardWidgets(root, opts); err != nil {
			return fmt.Errorf("writing resource dashboard widgets: %w", err)
		}
		return nil
	},
	func(root string, opts Options) error {
		if err := writeAdminCustomChartFiles(root, opts); err != nil {
			return fmt.Errorf("writing custom chart files: %w", err)
		}
		return nil
	},
	// The Vitest and Playwright files. Written at scaffold time only until
	// v3.481.0, so a test added to the framework reached new projects and
	// nobody else: eleven of them, including every one that covers the admin's
	// own forms. Manifest-guarded like everything else here, so a project that
	// has edited one keeps its version (grit#163).
	func(root string, opts Options) error {
		if err := writeFrontendTestFiles(root, opts); err != nil {
			return fmt.Errorf("writing frontend test files: %w", err)
		}
		return nil
	},
}

// writeAdminExtras writes the pieces that are generated per-resource or in
// groups rather than as one entry in the map above.
func writeAdminExtras(root string, opts Options) error {
	adminRoot := filepath.Join(root, "apps", "admin")

	for _, write := range adminExtraWriters {
		if err := write(root, opts); err != nil {
			return err
		}
	}

	if err := writeBrandLogo(filepath.Join(adminRoot, "public"), "grit_logo.png"); err != nil {
		return err
	}

	return nil
}

func adminPackageJSON(opts Options) string {
	return fmt.Sprintf(`{
  "name": "@%s/admin",
  "version": "0.1.0",
  "private": true,
  "scripts": {
    "//dev": "--webpack is a workaround for an upstream Turbopack bug: its Google-fonts loader fails to resolve its own @vercel/turbopack-next/internal/font/google/font module, and the app never renders (grit#77). It does not reproduce on every machine, which is why it survived so long. Remove the flag once Turbopack ships the fix and dev gets faster again.",
    "dev": "rm -rf .next && next dev --webpack --port 3001",
    "build": "next build",
    "start": "next start",
    "lint": "`+biomeLintScript+`",
    "format": "`+biomeFormatScript+`",
    "type-check": "tsc --noEmit",
    "analyze": "ANALYZE=true next build",
    "test": "vitest run",
    "test:watch": "vitest",
    "test:ui": "vitest --ui"
  },
  "dependencies": {
`+fieldInputDependencyLines("    ")+`    "@hookform/resolvers": "`+HookformResolversVersion+`",
    "@tanstack/react-query": "^5.17.0",
    "axios": "^1.6.0",
    "class-variance-authority": "^0.7.0",
    "clsx": "^2.1.0",
    "lucide-react": "^0.468.0",
    "next": "`+nextVersion+`",
    "react": "`+reactVersionFor(opts)+`",
    "react-dom": "`+reactVersionFor(opts)+`",
`+tiptapDependencyLines("    ")+`    "react-dropzone": "^14.2.0",
    "react-hook-form": "^7.55.0",
    "recharts": "^2.12.0",
    "sonner": "^1.3.0",
    "tailwind-merge": "^2.2.0",
    "tw-animate-css": "^1.4.0",
    "pdfjs-dist": "4.10.38",
    "xlsx": "https://cdn.sheetjs.com/xlsx-0.20.3/xlsx-0.20.3.tgz",
    "@react-pdf/renderer": "^4.1.5",
    "zod": "`+zodVersion+`",
    "@repo/shared": "workspace:*",
    "@repo/upload": "workspace:*"
  },
  "devDependencies": {
    "@testing-library/jest-dom": "^6.4.0",
    "@testing-library/react": "^16.0.0",
    "@testing-library/user-event": "^14.5.0",
    "@vitejs/plugin-react": "^5.2.0",
    "@types/node": "^20.0.0",
    "@types/react": "^19.0.0",
    "@types/react-dom": "^19.0.0",
    "@tailwindcss/postcss": "^4.1.13",
    "jsdom": "^25.0.0",
    "postcss": "^8.4.0",
    "tailwindcss": "^4.1.13",
    "typescript": "^5.3.0",
    "vitest": "^4.1.12"
  }
}
`, opts.ProjectName)
}

func adminNextConfig(opts Options) string {
	return `import type { NextConfig } from "next";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

// Hoist the monorepo's root .env into process.env. Next.js auto-loads
// .env only from the package's own directory, so without this the THEME
// and SOCIAL_AUTH_ENABLED values set at the root are invisible to the
// admin app. Shell env wins — we only fill in unset keys.
const rootEnv = resolve(process.cwd(), "..", "..", ".env");
if (existsSync(rootEnv)) {
  for (const line of readFileSync(rootEnv, "utf8").split(/\r?\n/)) {
    const m = line.match(/^([A-Z_][A-Z0-9_]*)=(.*)$/i);
    if (!m) continue;
    if (process.env[m[1]] === undefined) process.env[m[1]] = m[2].trim();
  }
}

` + nextSecurityHeaders() + `
const nextConfig: NextConfig = {
  output: "standalone",
  reactStrictMode: true,
  // @repo/upload ships raw TypeScript (its package.json points main at src/),
  // so Next has to transpile it. lib/api-client.ts has imported it since
  // v3.31.30 and this list did not mention it: the build fails with "Module
  // parse failed: Unexpected token" on a type-only import, which is what a
  // workspace package that is never compiled looks like.
  transpilePackages: ["@repo/shared", "@repo/upload"],
  // Mirror THEME + SOCIAL_AUTH_ENABLED from .env into the NEXT_PUBLIC_*
  // namespace so server components and the client bundle both see the
  // active theme without a flash of unstyled content. Falls back to the
  // safe defaults when the vars aren't set (atlas, social auth on).
  env: {
    NEXT_PUBLIC_THEME: process.env.THEME || "atlas",
    NEXT_PUBLIC_SOCIAL_AUTH_ENABLED: process.env.SOCIAL_AUTH_ENABLED || "true",
    // API_URL is where .env says the API is, and the docker build already
    // passes it through under this name. Outside Docker nothing did, so a
    // project whose API moved off 8080 built a frontend that called 8080.
    NEXT_PUBLIC_API_URL:
      process.env.NEXT_PUBLIC_API_URL || process.env.API_URL || "http://localhost:8080",
  },
` + nextSecurityHeadersConfig(opts) + `  // Uncomment and run "ANALYZE=true pnpm build" to inspect the bundle
  // ...(process.env.ANALYZE === "true"
  //   ? { ...require("@next/bundle-analyzer")({ enabled: true })(nextConfig) }
  //   : {}),
};

export default nextConfig;
`
}

func adminTailwindConfig() string {
	return `import type { Config } from "tailwindcss";

const config: Config = {
  darkMode: "class",
  content: [
    "./app/**/*.{ts,tsx}",
    "./components/**/*.{ts,tsx}",
    "./lib/**/*.{ts,tsx}",
    // resources/ holds the .custom.tsx overlays — real JSX, and the one place
    // people are invited to write their own markup. Leaving it out meant every
    // class written there was dropped from the build: the DOM was correct, the
    // component was correct, and the screen showed white text on nothing. Only
    // a browser catches that, so the glob has to be right up front.
    "./resources/**/*.{ts,tsx}",
    "./hooks/**/*.{ts,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        background: "var(--bg-primary)",
        "bg-secondary": "var(--bg-secondary)",
        "bg-tertiary": "var(--bg-tertiary)",
        "bg-elevated": "var(--bg-elevated)",
        "bg-hover": "var(--bg-hover)",
        border: "var(--border)",
        foreground: "var(--text-primary)",
        "text-secondary": "var(--text-secondary)",
        "text-muted": "var(--text-muted)",
        accent: {
          DEFAULT: "var(--accent)",
          hover: "var(--accent-hover)",
        },
        success: "var(--success)",
        danger: "var(--danger)",
        warning: "var(--warning)",
        info: "var(--info)",
      },
      fontFamily: {
        // v3.28.1: --font-display + --font-mono are set per theme in the
        // root layout (Inter for atlas, Geist for aurora, Onest for pulse).
        // System fonts trail as fallbacks so an unsupported theme name
        // still produces readable text.
        sans: ["var(--font-display)", "system-ui", "sans-serif"],
        mono: ["var(--font-mono)", "ui-monospace", "monospace"],
        serif: ["var(--font-serif)", "Georgia", "serif"],
      },
    },
  },
  plugins: [require("tailwindcss-animate")],
};

export default config;
`
}

func adminPostCSSConfig() string {
	// v4 ships its own PostCSS plugin and does its own prefixing, so neither the
	// bare tailwindcss plugin nor autoprefixer belongs here any more. Leaving
	// autoprefixer in is not merely redundant: it re-processes v4's output and
	// is known to mangle its @property rules.
	return `module.exports = {
  plugins: {
    "@tailwindcss/postcss": {},
  },
};
`
}

func adminTSConfig() string {
	return `{
  "compilerOptions": {
    "target": "ES2017",
    "lib": ["dom", "dom.iterable", "esnext"],
    "allowJs": true,
    "skipLibCheck": true,
    "strict": true,
    "noEmit": true,
    "esModuleInterop": true,
    "module": "esnext",
    "moduleResolution": "bundler",
    "resolveJsonModule": true,
    "isolatedModules": true,
    "jsx": "react-jsx",
    "incremental": true,
    "plugins": [{ "name": "next" }],
    "paths": {
      "@/*": ["./*"]
    }
  },
  "include": ["next-env.d.ts", "**/*.ts", "**/*.tsx", ".next/types/**/*.ts", ".next/dev/types/**/*.ts"],
  "exclude": ["node_modules", "vitest.config.ts", "vitest.setup.ts", "playwright.config.ts", "**/__tests__/**", "**/*.test.ts", "**/*.test.tsx", "**/*.spec.ts", "**/*.spec.tsx", "e2e"]
}
`
}

func adminGlobalCSS() string {
	return `@import "tailwindcss";
/* Successor to tailwindcss-animate for v4: provides the animate-in, fade-in
 * and zoom-in used by the dialog, sheet and dropdown components. */
@import "tw-animate-css";

/* The design tokens (declared per [data-theme] below) mapped onto Tailwind's
 * utility colours and fonts. Shared with the web app. */
` + themeTokenMapCSS() + `
/* v3 parity: v4 defaults the border color to currentColor, but the admin
 * relies on the themed border everywhere. Point bare borders at --border. */
@layer base {
  *,
  ::after,
  ::before {
    border-color: var(--border);
  }
}

` + adminScreenCSS() + themeScopedTokenCSS()
}

// adminScreenCSS is the part of the admin stylesheet that is about the screens
// rather than the palette: print isolation for a record page, the toaster, and
// the dark-mode flip.
//
// Split out because the embedded panel needs exactly this and none of the rest:
// the web app hosting it already declares the same tokens, with the same names and
// the same values, and declaring them twice would mean two places to change a
// colour.
func adminScreenCSS() string {
	return `/* Motion: one curve, three durations.
 *
 * Tailwind v4 routes every transition-* utility through these two variables,
 * so setting them here is what makes the whole panel move the same way. The
 * alternative is a duration and an easing on each of two hundred class
 * strings, which is how an interface ends up feeling assembled rather than
 * made: nothing is wrong and nothing agrees.
 *
 * The curve is the house curve. It leaves quickly and arrives slowly, which
 * is what reads as responsive rather than sluggish at these durations.
 *
 * 180ms is the default because it covers the common case, a thing changing
 * state in place. The other two are for the cases that are not that, and they
 * are tokens rather than numbers so a component can say what it is doing:
 *
 *   --t-press   a click landing. Under 200ms or it reads as lag.
 *   --t-enter   something arriving that was not there: a dialog, a new row.
 */
@theme {
  --default-transition-timing-function: cubic-bezier(0.17, 0.55, 0.55, 1);
  --default-transition-duration: 180ms;
  --ease-grit: cubic-bezier(0.17, 0.55, 0.55, 1);

  /* Three animations, and deliberately no more. Each one answers a question:
     a submit was refused, this row is new, that saved. An animation that
     cannot name its question is decoration, and decoration is what makes an
     interface feel cheap rather than considered. */
  --animate-grit-shake: grit-shake 220ms var(--ease-grit);
  --animate-grit-rise: grit-rise 240ms var(--ease-grit);
  --animate-grit-saved: grit-saved 1200ms var(--ease-grit);

  /* One entrance for everything that arrives on top of the page: a dialog, a
     popover, a menu, a toast. They used to each pick their own combination of
     fade and zoom at their own duration, which is four things appearing in
     four different ways in one interface. 8px up and 0.97 reads as coming
     forward rather than growing. */
  --animate-grit-enter: grit-enter var(--t-enter) var(--ease-grit);

  /* The two lights. Neither carries information on its own: the sweep says a
     busy button is still busy, and the sheen is the one flourish the panel
     allows itself, on the one primary action a page has. */
  --animate-grit-sweep: grit-sweep 1300ms var(--ease-grit) infinite;
  --animate-grit-sheen: grit-sheen 700ms var(--ease-grit);

  /* Tailwind ships animate-spin at 1s. 0.7s is the speed at which a spinner
     reads as working rather than as waiting, and setting it here moves all
     ninety-odd spinners in the panel at once instead of one class string at
     a time. */
  --animate-spin: spin 0.7s linear infinite;
}

/* The admin's transition, named.
 *
 * Replaces transition-grit, which asks the browser to watch every animatable
 * property: the day a utility adds a width or a padding to the element, it
 * starts animating that too and relayouts the page every frame. Nobody
 * writes that bug, it arrives.
 *
 * All three properties, like Tailwind's own transition-* utilities. Setting
 * only transition-property looks right and is not: the duration falls back to
 * the CSS initial value of 0s, so every call site that did not happen to
 * carry its own duration-* stops transitioning altogether. Replacing
 * transition-all with a property list alone would have silently removed the
 * animation from most of the places it was meant to fix.
 *
 * The duration and the curve come from the theme variables above, so this
 * inherits the house values rather than restating them. */
@utility transition-grit {
  transition-property: color, background-color, border-color, outline-color,
    text-decoration-color, fill, stroke, box-shadow, opacity, transform;
  transition-timing-function: var(--default-transition-timing-function);
  transition-duration: var(--default-transition-duration);
}

@keyframes grit-shake {
  0%, 100% { transform: translateX(0); }
  25% { transform: translateX(-3px); }
  75% { transform: translateX(3px); }
}

/* A row that was not there a moment ago. Only new rows get this: animating
   the whole list on every render is the tell that nobody decided. */
@keyframes grit-rise {
  from { opacity: 0; transform: translateY(4px); }
  to { opacity: 1; transform: translateY(0); }
}

/* The save confirming itself where the person is already looking. box-shadow
   rather than background, so it reads over whatever the row is coloured. */
@keyframes grit-saved {
  0% { box-shadow: inset 0 0 0 9999px color-mix(in srgb, var(--success) 18%, transparent); }
  100% { box-shadow: inset 0 0 0 9999px transparent; }
}

/* Arriving: forward and up, never growing from nothing. */
@keyframes grit-enter {
  from { opacity: 0; transform: translateY(8px) scale(0.97); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}

/* A light crossing a surface. Parked outside it between runs, which is why
   neither of these needs an opacity: the overflow does the hiding. */
@keyframes grit-sweep {
  from { transform: translateX(-100%); }
  to { transform: translateX(100%); }
}
/* translate, not transform.
 *
 * Tailwind v4 parks the element with before:-translate-x-full, and in v4 that
 * sets the standalone translate property rather than transform. A
 * keyframe on transform does not replace it, it composes with it: the light
 * would start a full width further left and finish at the edge it was
 * supposed to leave from. Animating the property the parking used is what
 * makes it a sweep instead of a twitch. */
@keyframes grit-sheen {
  from { translate: -100%; }
  to { translate: 100%; }
}

:root {
  --t-press: 120ms;
  --t-enter: 260ms;
}

/* Base layer, so a Tailwind utility on the element still wins.
 *
 * These are the behaviours that belong to a kind of element rather than to a
 * component, which is what stops every call site having to remember them. */
@layer base {
  /* A busy button keeps its colour and gains a faint light crossing it.
   *
   * Greying out a saving button says "you cannot do this" when the truth is
   * "I am doing it", and the spinner alone is a 16px glyph that somebody who
   * looked away will miss entirely. The light is the part you catch out of
   * the corner of an eye. */
  button[aria-busy="true"],
  a[aria-busy="true"] {
    position: relative;
    overflow: hidden;
    cursor: progress;
  }
  button[aria-busy="true"]::after,
  a[aria-busy="true"]::after {
    content: "";
    position: absolute;
    inset: 0;
    pointer-events: none;
    background: linear-gradient(
      100deg,
      transparent 20%,
      color-mix(in srgb, white 20%, transparent) 50%,
      transparent 80%
    );
    transform: translateX(-100%);
    animation: var(--animate-grit-sweep);
  }

  /* While busy, the idle icon goes.
   *
   * A spinner beside a plus sign is two answers to one question. Doing it
   * here rather than in the component is what lets a call site write
   * <Button loading><Plus/>Create</Button> and get the right thing, instead
   * of every call site hand-rolling {!loading && <Plus/>} and half of them
   * forgetting. */
  button[aria-busy="true"] > svg:not(.animate-spin) {
    display: none;
  }

  /* The focus ring arrives rather than appearing. 120ms, and on the offset
     only, so the ring itself is instant and it is the distance that moves. */
  :focus-visible {
    transition: outline-offset 120ms var(--ease-grit);
  }
}

/* The one flourish the panel allows itself.
 *
 * A single light crossing the primary button on hover, once, over 700ms. The
 * standard it comes from says one button per screen; the panel's own rule is
 * one primary action per page, so the variant can carry it without anybody
 * deciding again. */
@utility grit-sheen {
  position: relative;
  overflow: hidden;
}

/* One per screen, and this is the one.
 *
 * The sheen rides on the primary variant, and a page can hold several primary
 * buttons: the account page has six, one per card, and lighting all six on
 * hover is a flourish that has become wallpaper. Scoping the animation to the
 * page header's action slot picks exactly the button the panel already calls
 * the page's primary action. Everywhere else the element is still there and
 * still parked off the left edge, costing nothing and doing nothing. */
[data-page-actions] .grit-sheen:hover::before {
  animation: var(--animate-grit-sheen);
}

/* The off switch, which the scaffold did not have anywhere at all.
 *
 * Not the usual blanket "turn every duration to 0.01ms". That removes the
 * colour change on a hover and the fade on a focus ring, which are
 * information rather than movement: taking them away removes the feedback
 * instead of the discomfort somebody asked to be spared.
 *
 * So movement goes and colour stays. transition-property is narrowed to the
 * paint properties, which drops transform and any layout property an
 * individual rule asked for, and animations stop outright.
 */
@media (prefers-reduced-motion: reduce) {
  *,
  *::before,
  *::after {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    scroll-behavior: auto !important;
    transition-property: color, background-color, border-color, outline-color,
      text-decoration-color, fill, stroke, opacity, box-shadow !important;
  }

  /* Except the ones that are the only sign anything is happening.
   *
   * The blanket rule above runs every animation once for a hundredth of a
   * millisecond, which for a spinner means it completes one rotation and
   * stops. The panel has ninety of them, and with reduced motion on, every
   * saving button, every loading table and every refetching list looked
   * exactly like an idle one. Reduced motion is a request for less movement,
   * not for less information.
   *
   * So a progress indicator keeps going, slowly. A decorative sweep does not:
   * it carries nothing the colour and the spinner do not already say. */
  .animate-spin,
  .animate-pulse,
  [data-grit-progress] {
    animation-duration: 1.6s !important;
    animation-iteration-count: infinite !important;
  }
  button[aria-busy="true"]::after,
  a[aria-busy="true"]::after,
  .grit-sheen::before {
    animation: none !important;
    display: none !important;
  }
}

/* Print: isolate the record. Everything is hidden, then only #print-area (the
 * detail card + line items) is made visible and floated to the top-left, so the
 * sidebar, navbar and action buttons never reach the paper. Resource detail
 * pages wrap their printable content in #print-area and mark controls .no-print. */
@page {
  margin: 16mm 14mm;
}
@media print {
  body * { visibility: hidden !important; }
  #print-area, #print-area * { visibility: visible !important; }
  #print-area {
    position: absolute !important;
    left: 0; top: 0; width: 100%;
    padding: 0 !important; margin: 0 !important;
  }
  .no-print { display: none !important; }
  body { background: #fff !important; }
  /* Ink-friendly: drop the dark surfaces and shadows the screen theme uses. */
  #print-area * {
    background: transparent !important;
    box-shadow: none !important;
    color: #000 !important;
  }
  #print-area .rounded-xl, #print-area .rounded-lg {
    border-color: #d4d4d8 !important;
  }
  /* Keep tables readable across page breaks: repeat the head on each page
     and never split a row down the middle. */
  #print-area thead { display: table-header-group; }
  #print-area tfoot { display: table-footer-group; }
  #print-area tr, #print-area img { break-inside: avoid; page-break-inside: avoid; }
  #print-area h1, #print-area h2 { break-after: avoid; page-break-after: avoid; }
}

/* v3.28.1 — theme-aware CSS variables.
 *
 * Each theme overrides the variable set via [data-theme="<name>"] on the
 * <html> root. The root layout writes that attribute from NEXT_PUBLIC_THEME
 * at render time, so swapping THEME in .env re-paints the whole dashboard
 * without code edits.
 *
 * Defaults (:root) match the Atlas theme — that's the scaffold default.
 * The legacy dark palette is preserved under [data-theme="midnight"] so
 * teams that want the old look can opt in.
 */

` + themePaletteCSS() + `
/* No sideways scroll on a phone.
 *
 * At 375px the keys table is 835px wide inside an overflow-x-auto box, and
 * every overflowing element on the page has a clipping ancestor, and the
 * document still reported a scrollWidth of 446. A root that grows for
 * something already contained is the one case this is for: clip rather than
 * hidden, so position:sticky inside the page keeps working.
 *
 * Tested at 375px on the pages with the widest tables. */
html,
body {
  overflow-x: clip;
}

body {
  background-color: var(--bg-primary);
  color: var(--text-primary);
  font-family: var(--font-display), system-ui, sans-serif;
  /* Base a notch below the 16px browser default so the whole admin reads a bit
     tighter and more dashboard-dense. Tailwind's text-* scale is rem-based, so
     this rescales every size proportionally. */
  font-size: 15px;
}


::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}

::-webkit-scrollbar-track {
  background: var(--bg-primary);
}

::-webkit-scrollbar-thumb {
  background: var(--bg-hover);
  border-radius: 3px;
}

/* Sonner toaster — bridge our theme tokens into sonner's richColors slots
 * so success = Grit --success, error = Grit --danger, etc. Works across
 * every theme because each [data-theme] already redefines these tokens. */
[data-sonner-toaster] {
  --normal-bg: var(--bg-elevated);
  --normal-text: var(--text-primary);
  --normal-border: var(--border);

  --success-bg: color-mix(in srgb, var(--success) 14%, var(--bg-elevated));
  --success-text: var(--success);
  --success-border: color-mix(in srgb, var(--success) 32%, transparent);

  --error-bg: color-mix(in srgb, var(--danger) 14%, var(--bg-elevated));
  --error-text: var(--danger);
  --error-border: color-mix(in srgb, var(--danger) 32%, transparent);

  --warning-bg: color-mix(in srgb, var(--warning) 16%, var(--bg-elevated));
  --warning-text: var(--warning);
  --warning-border: color-mix(in srgb, var(--warning) 36%, transparent);

  --info-bg: color-mix(in srgb, var(--info) 14%, var(--bg-elevated));
  --info-text: var(--info);
  --info-border: color-mix(in srgb, var(--info) 32%, transparent);
}

[data-sonner-toast].grit-toast [data-icon] svg {
  width: 18px;
  height: 18px;
}
` + adminDarkModeCSSAddon()
}

func adminRootLayout(opts Options) string {
	// Pick fonts based on the active theme. Loaded at build time, so the
	// scaffold flag THEME locks the fonts in — switching THEME at runtime
	// without re-scaffolding will fall back to the system font for the
	// missing family.
	var fontImport, fontVars, bodyClass string
	switch opts.Theme {
	case "aurola", "aurora":
		fontImport = `import { Geist, Geist_Mono } from "next/font/google";

const geist = Geist({ subsets: ["latin"], variable: "--font-display" });
const geistMono = Geist_Mono({ subsets: ["latin"], variable: "--font-mono", preload: false });`
		fontVars = "${geist.variable} ${geistMono.variable}"
		bodyClass = "min-h-screen font-sans antialiased"
	case "pulse":
		fontImport = `import { Onest, JetBrains_Mono } from "next/font/google";

// Pulse is Cloudflare-inspired: a clean sans throughout, no serif display face.
const onest = Onest({ subsets: ["latin"], variable: "--font-display" });
const jetbrainsMono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono", preload: false });`
		fontVars = "${onest.variable} ${jetbrainsMono.variable}"
		bodyClass = "min-h-screen font-sans antialiased"
	default: // atlas
		fontImport = `import { Inter, JetBrains_Mono } from "next/font/google";

const inter = Inter({ subsets: ["latin"], variable: "--font-display" });
const jetbrainsMono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono", preload: false });`
		fontVars = "${inter.variable} ${jetbrainsMono.variable}"
		bodyClass = "min-h-screen font-sans antialiased"
	}

	return fmt.Sprintf(`import type { Metadata } from "next";
%s
import "./globals.css";
// Yours, and never written over. Imported last so what it sets wins.
import "./brand.css";
import { Providers } from "@/components/shared/providers";

export const metadata: Metadata = {
  title: "%s Admin",
  description: "Admin panel, built with Grit",
  // <meta name="generator" content="Grit">, the convention every static site
  // generator and CMS uses and the one technology scanners read. No version:
  // knowing an app is a Grit app is fine, and knowing which release it is
  // running is a list of that release's advisories. Delete the line to opt out.
  generator: "Grit",
};

%s

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  // v3.28.1: data-theme drives the CSS variable cascade in globals.css.
  // Reading process.env at render time means changing THEME in .env +
  // restarting the dev server re-paints the dashboard without code edits.
  // Defaults to "atlas" so a missing env doesn't blank the surface.
  const dataTheme = process.env.NEXT_PUBLIC_THEME || "atlas";

  return (
    // suppressHydrationWarning: the theme script below and DarkModeToggle both
    // mutate html.classList + data-theme-mode + style. Without this React would
    // log a noisy mismatch on the first paint even though the behaviour is
    // intentional.
    <html lang="en" data-theme={dataTheme} suppressHydrationWarning>
      <head>
        {/*
          The stored theme is applied before the browser paints anything. It used
          to be applied in an effect inside DarkModeToggle, which mounts only
          after /auth/me answers, so every load of a dark dashboard showed a
          light one first for as long as that request took.

          dangerouslySetInnerHTML is the only way to get a synchronous inline
          script into the document: next/script defers it, and a deferred script
          is the flash again.
        */}
        {/* biome-ignore lint/security/noDangerouslySetInnerHtml: a constant script of Grit's, no user input. */}
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body className={`+"`%s "+`%s`+"`"+`}>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
`, fontImport, opts.ProjectName, adminThemeScriptSource(), fontVars, bodyClass)
}

func adminProviders() string {
	return `"use client";

` + adminProvidersNewImports + `

` + adminProvidersNewBody + `
    <QueryClientProvider client={queryClient}>
      {children}
      {/*
        richColors gives us sonner's tinted success/error/warning/info
        surfaces. We override sonner's default palette via CSS vars in
        globals.css so green = Grit success (#00b894), red = danger
        (#ff6b6b), etc. — matching the rest of the design system.
      */}
      <Toaster
        richColors
        position="bottom-right"
        theme="dark"
        toastOptions={{
          classNames: {
            toast: "grit-toast",
          },
        }}
      />
    </QueryClientProvider>
  );
}
`
}

func adminUseAuth() string {
	return `import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import type {
  User,
  LoginRequest,
  RegisterRequest,
  AuthResponse,
  ApiResponse,
} from "@repo/shared/types";
import { apiClient } from "@/lib/api-client";
import {
  encodeAssertion,
  toRequestOptions,
  type RequestOptionsJSON,
} from "@/lib/webauthn";

// Auth flow (Grit 3.27+):
//   - User shape lives in packages/shared/types/user.ts (the SAME type
//     the Go API serialises and the web app imports). Never inline it.
//   - Login / register / OAuth set HttpOnly grit_access + grit_refresh
//     cookies via Set-Cookie. The browser stores them; JS never reads.
//   - apiClient has withCredentials: true so the cookies are attached
//     automatically on every request.
//   - useMe returns null on 401 instead of throwing so guard components
//     can read user === null cleanly without a try/catch.
//   - useLogout posts to /api/auth/logout — the API clears the cookies
//     via Set-Cookie max-age=0; we just clear the query cache + redirect.

export function useMe() {
  return useQuery<User | null>({
    queryKey: ["me"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<ApiResponse<User>>("/api/auth/me");
        return data.data;
      } catch (err: unknown) {
        const e = err as { response?: { status?: number } };
        if (e.response?.status === 401) return null;
        throw err;
      }
    },
    retry: false,
    staleTime: 10 * 60 * 1000,
  });
}

// A login can end in two places: signed in, or holding a short-lived pending
// token because the account has 2FA on and this device is not trusted.
export interface TOTPChallenge {
  totp_required: true;
  pending_token: string;
}

function isChallenge(d: AuthResponse | TOTPChallenge): d is TOTPChallenge {
  return (d as TOTPChallenge).totp_required === true;
}

export function useLogin() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (credentials: LoginRequest) => {
      // POST is enough — the API responds with Set-Cookie headers for
      // grit_access + grit_refresh. The 'tokens' field in the JSON body
      // is preserved for native bearer clients (mobile/desktop); the
      // browser ignores it.
      const { data } = await apiClient.post<ApiResponse<AuthResponse | TOTPChallenge>>(
        "/api/auth/login",
        credentials
      );
      return data;
    },
    onSuccess: (data) => {
      // Reading data.data.user here without the guard is what used to break:
      // on a 2FA account it is undefined, and the redirect threw instead of
      // showing the code prompt.
      if (isChallenge(data.data)) return;
      queryClient.setQueryData(["me"], data.data.user);
      router.push(data.data.user.role === "USER" ? "/account" : "/dashboard");
    },
  });
}

// Signs in with a passkey, no email and no password.
//
// BeginLogin is called without a user, so the challenge carries no
// allowCredentials and the browser offers whichever passkeys it holds for this
// site: the discoverable-credential flow, which is the one that lets somebody
// tap a fingerprint reader and be in.
//
// The server answers with the same token pair a password sign-in issues and
// records the same session row, so everything downstream, including Active
// Sessions, is unchanged.
export function usePasskeyLogin() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async () => {
      const { data: begun } = await apiClient.post<
        ApiResponse<{ session_id: string; options: RequestOptionsJSON }>
      >("/api/auth/passkeys/login/begin", {});

      const assertion = (await navigator.credentials.get({
        publicKey: toRequestOptions(begun.data.options),
      })) as PublicKeyCredential | null;
      if (!assertion) throw new Error("No passkey was chosen.");

      // The session id goes in the query string because the body is the raw
      // assertion: the server hands it to the WebAuthn library unparsed, and
      // wrapping it in an envelope would mean unwrapping it there.
      const { data } = await apiClient.post<ApiResponse<AuthResponse>>(
        "/api/auth/passkeys/login/finish?session=" + encodeURIComponent(begun.data.session_id),
        encodeAssertion(assertion),
      );
      return data;
    },
    onSuccess: (data) => {
      queryClient.setQueryData(["me"], data.data.user);
      router.push(data.data.user.role === "USER" ? "/account" : "/dashboard");
    },
  });
}

// Completes a login that stopped at the 2FA prompt. Same shape for an
// authenticator code and a backup code — only the endpoint differs — so the
// form can offer both without branching.
export function useVerifyTOTP() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (payload: {
      pending_token: string;
      code: string;
      trust_device?: boolean;
      backup?: boolean;
    }) => {
      const path = payload.backup
        ? "/api/auth/totp/backup-codes/verify"
        : "/api/auth/totp/verify";
      const { data } = await apiClient.post<ApiResponse<AuthResponse>>(path, {
        pending_token: payload.pending_token,
        code: payload.code.trim(),
        trust_device: payload.trust_device ?? false,
      });
      return data;
    },
    onSuccess: (data) => {
      queryClient.setQueryData(["me"], data.data.user);
      router.push(data.data.user.role === "USER" ? "/account" : "/dashboard");
    },
  });
}

/* ── Two-factor management ─────────────────────────────────────────── */

export interface TOTPStatus {
  enabled: boolean;
  backup_codes_remaining: number;
  trusted_devices: number;
}

export interface TrustedDevice {
  id: string;
  user_agent: string;
  ip_address: string;
  created_at: string;
  expires_at: string;
  current: boolean;
}

export function useTOTPStatus() {
  return useQuery({
    queryKey: ["totp-status"],
    queryFn: async () => {
      const { data } = await apiClient.get<ApiResponse<TOTPStatus>>("/api/auth/totp/status");
      return data.data;
    },
  });
}

export function useTrustedDevices(enabled: boolean) {
  return useQuery({
    queryKey: ["trusted-devices"],
    // Pointless call when 2FA is off — there can be no trusted devices.
    enabled,
    queryFn: async () => {
      const { data } = await apiClient.get<ApiResponse<TrustedDevice[]>>(
        "/api/auth/totp/trusted-devices"
      );
      return data.data;
    },
  });
}

export function useTOTPSetup() {
  return useMutation({
    mutationFn: async () => {
      const { data } = await apiClient.post<
        ApiResponse<{ secret: string; uri: string; qr_code: string }>
      >("/api/auth/totp/setup", {});
      return data.data;
    },
  });
}

export function useEnableTOTP() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (payload: { secret: string; code: string }) => {
      const { data } = await apiClient.post<ApiResponse<{ backup_codes: string[] }>>(
        "/api/auth/totp/enable",
        { secret: payload.secret, code: payload.code.trim() }
      );
      return data.data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["totp-status"] }),
  });
}

export function useDisableTOTP() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (password: string) => {
      const { data } = await apiClient.post("/api/auth/totp/disable", { password });
      return data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["totp-status"] });
      queryClient.invalidateQueries({ queryKey: ["trusted-devices"] });
    },
  });
}

export function useRegenerateBackupCodes() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { data } = await apiClient.post<ApiResponse<{ backup_codes: string[] }>>(
        "/api/auth/totp/backup-codes",
        {}
      );
      return data.data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["totp-status"] }),
  });
}

export function useRevokeTrustedDevice() {
  const queryClient = useQueryClient();
  return useMutation({
    // No id revokes every device; an id revokes just that one.
    mutationFn: async (id?: string) => {
      const path = id
        ? "/api/auth/totp/trusted-devices/" + id
        : "/api/auth/totp/trusted-devices";
      const { data } = await apiClient.delete(path);
      return data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["trusted-devices"] });
      queryClient.invalidateQueries({ queryKey: ["totp-status"] });
    },
  });
}

export function useRegister() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (payload: RegisterRequest) => {
      const { data } = await apiClient.post<ApiResponse<AuthResponse>>(
        "/api/auth/register",
        payload
      );
      return data;
    },
    onSuccess: (data) => {
      queryClient.setQueryData(["me"], data.data.user);
      router.push(data.data.user.role === "USER" ? "/account" : "/dashboard");
    },
  });
}

export function useLogout() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async () => {
      try {
        await apiClient.post("/api/auth/logout");
      } catch {
        // The API clears the cookies via Set-Cookie max-age=0 even on
        // a 4xx, so falling through here is safe — local state still
        // gets wiped by onSettled.
      }
    },
    onSettled: () => {
      queryClient.clear();
      if (typeof window !== "undefined") {
        window.location.href = "/login";
      }
    },
  });
}
`
}

func adminAPIClient() string {
	return `import { createUploader, createAxiosTransport } from "@repo/upload";
import { optimizeImage } from "@repo/upload/web";
import { createApiClient } from "@/lib/api-core";
import { setAdminSession, clearAdminSession } from "@/lib/admin-session";

// The API's address, the /api/v1 rewrite, the CSRF header and the idempotency
// key are in lib/api-core.ts, whose copy in the web app is the same file. What
// is left here is what only the admin needs: the public-IP hint and the
// 401-refresh retry.
export { API_URL, API_VERSION, apiUrl, csrfToken, versionedPath } from "@/lib/api-core";

// Auth storage policy (Grit 3.27+):
//   - The API issues HttpOnly grit_access + grit_refresh cookies on
//     login / register / refresh / OAuth callback. The browser stores
//     them automatically; JS never reads or writes the access token.
//   - withCredentials: true tells axios to attach those cookies on every
//     request, including cross-origin dev (admin :3001 → api :8080).
//   - The CSRF token rides a NON-HttpOnly grit_csrf cookie. We echo it
//     into X-CSRF-Token on every state-changing method — the API's
//     AutoCSRF middleware requires that double-submit token for the
//     mutation to pass.
//   - The 401-refresh interceptor below POSTS /api/auth/refresh with no
//     body — the API reads grit_refresh from the cookie and issues a
//     new grit_access via Set-Cookie. JS still never sees a token.
export const apiClient = createApiClient();

// v3.31.49 -- public-IP hint, off unless you ask for it.
//
// When the operator runs the admin on localhost (the default), the API
// sees the TCP peer as ::1 and logs that in the activity feed. With
// NEXT_PUBLIC_IP_HINT=1 the browser fetches its public IP once (cached
// in sessionStorage for the tab's lifetime) and attaches it as
// X-Public-IP-Hint. The API uses it only when the observed peer is
// loopback -- production traffic from real proxies keeps using the
// trusted X-Forwarded-For path and never honours this hint, so it
// cannot be used to spoof audit records.
//
// Opt-in since v3.471.0. It was on in development, which meant a
// freshly scaffolded app made a request to a third party, api.ipify.org,
// on page load, to put a nicer value in a log line nobody had asked
// about. Correctly guarded to development and still not something a
// generated project should do without being asked (grit#148).
const IP_HINT_ENABLED = process.env.NEXT_PUBLIC_IP_HINT === "1";

let publicIPCache: string | null = null;
async function getPublicIPHint(): Promise<string | null> {
  if (!IP_HINT_ENABLED) return null;
  if (publicIPCache) return publicIPCache;
  if (typeof window === "undefined") return null;
  const cached = window.sessionStorage.getItem("grit_public_ip");
  if (cached) {
    publicIPCache = cached;
    return cached;
  }
  try {
    const res = await fetch("https://api.ipify.org?format=json", {
      cache: "no-store",
    });
    if (!res.ok) return null;
    const data = (await res.json()) as { ip?: string };
    if (data.ip) {
      publicIPCache = data.ip;
      window.sessionStorage.setItem("grit_public_ip", data.ip);
      return data.ip;
    }
  } catch {
    // Offline / blocked by an ad-blocker -- fall through; the API
    // will log "::1" as it does today.
  }
  return null;
}
// Kick off the lookup eagerly so the cache is warm by the time the
// first request fires. Fire-and-forget; failures are silent.
//
// Dev only, for two reasons: the hint is only ever honoured when the API sees
// a loopback peer (production goes through X-Forwarded-For), and a production
// build should not reach out to a third party on every page load.
if (typeof window !== "undefined" && process.env.NODE_ENV !== "production") {
  void getPublicIPHint();
}

// The CSRF header and the Idempotency-Key come from createApiClient. This one
// is the admin's alone.
apiClient.interceptors.request.use((config) => {
  // v3.31.49 -- attach the cached public-IP hint when we have one.
  if (publicIPCache && config.headers) {
    config.headers["X-Public-IP-Hint"] = publicIPCache;
  }
  return config;
});

let isRefreshing = false;
let failedQueue: Array<{
  resolve: (value: unknown) => void;
  reject: (reason: unknown) => void;
}> = [];

const processQueue = (error: unknown) => {
  failedQueue.forEach((promise) => {
    if (error) {
      promise.reject(error);
    } else {
      promise.resolve(undefined);
    }
  });
  failedQueue = [];
};

// Endpoints that answer with a session. proxy.ts gates every panel page
// on a marker cookie written on this origin, and this is where it is written:
// one list, rather than a call in each of the four auth mutations plus the
// OAuth callback page plus the magic-link page, where the next route added
// would have been the one that forgot.
const SESSION_PATHS = [
  "/auth/login",
  "/auth/register",
  "/auth/refresh",
  "/auth/me",
  "/auth/totp/verify",
  "/auth/totp/backup-codes/verify",
  "/auth/magic-link/consume",
  "/auth/passkeys/login/finish",
];

function marksASession(url: string): boolean {
  return SESSION_PATHS.some((p) => url.includes(p));
}

apiClient.interceptors.response.use(
  (response) => {
    const url = response.config?.url || "";
    if (url.includes("/auth/logout")) {
      clearAdminSession();
    } else if (marksASession(url)) {
      // A 200 carrying totp_required is a challenge, not a session: the cookies
      // are not set until the code is accepted. Stamping here would open the
      // panel to a browser that stopped at the second factor.
      const body = response.data as { data?: { totp_required?: boolean } } | undefined;
      if (body?.data?.totp_required !== true) setAdminSession();
    }
    return response;
  },
  async (error) => {
    const originalRequest = error.config;

    // No session, so no marker: the next page load is stopped at the edge
    // instead of downloading the panel to be told the same thing again. Both
    // ways out of a dead session come through here, the 401 from /auth/me on a
    // page that is open and the failed refresh below.
    if (error.response?.status === 401 && (originalRequest?.url || "").includes("/auth/me")) {
      clearAdminSession();
    }

    // Skip refresh on the auth endpoints themselves — a wrong password
    // 401-ing into a refresh attempt would loop and wipe the session.
    const url = originalRequest?.url || "";
    const isAuthEndpoint =
      url.includes("/auth/login") ||
      url.includes("/auth/register") ||
      url.includes("/auth/refresh") ||
      url.includes("/auth/me");

    if (error.response?.status === 401 && !originalRequest._retry && !isAuthEndpoint) {
      // Marked before either path replays it, not just before the refresh.
      // A request that queues behind an in-flight refresh is replayed too, and
      // without the mark a second 401 on that replay reads as a first attempt
      // and starts the whole dance again: a refresh storm rather than one
      // clean sign-out, which is what several tabs on a dead session produce.
      originalRequest._retry = true;

      if (isRefreshing) {
        return new Promise((resolve, reject) => {
          failedQueue.push({ resolve, reject });
        }).then(() => apiClient(originalRequest));
      }

      isRefreshing = true;

      try {
        // Empty body — the API reads grit_refresh from the HttpOnly
        // cookie that the browser attached automatically, and issues a
        // new grit_access via the Set-Cookie response header.
        await apiClient.post("/api/auth/refresh");

        processQueue(null);
        return apiClient(originalRequest);
      } catch (refreshError) {
        processQueue(refreshError);
        // The cookies are HttpOnly so we can't expire them from JS.
        // Forcing a navigation to /login lets the user re-authenticate;
        // the next successful login replaces the cookies via Set-Cookie.
        clearAdminSession();
        if (typeof window !== "undefined") {
          window.location.href = "/login";
        }
        return Promise.reject(refreshError);
      } finally {
        isRefreshing = false;
      }
    }

    return Promise.reject(error);
  }
);

/**
 * The shared uploader: optimise on the client, then upload straight to storage.
 *
 * Built once at module scope so the profile list is fetched once per session
 * rather than per file.
 */
const uploader = createUploader({
  // "/api" here, not "/api/v1": the interceptor above pins the version, so the
  // package never has to know it exists.
  transport: createAxiosTransport(apiClient, "/api"),
  optimize: optimizeImage,
});

/**
 * Upload a file, optimising it first.
 *
 * The bytes go browser to storage through a presigned URL and never touch the
 * API. Optimising before the PUT is what makes that worth having: a 6 MB photo
 * is about 35 KB by the time it is sent, so the upload is faster, the bucket
 * is smaller, and on mobile data the difference is most of the wait.
 *
 * The signature is unchanged, so every existing call site keeps working. What
 * changed is that onProgress now covers the thumbnail as well as the primary,
 * and the returned data carries the renditions.
 */
export async function uploadFile(
  file: File,
  endpoint = "/api/uploads",
  onProgress?: (percent: number) => void,
  accepts?: string[]
): Promise<{ data: Record<string, unknown>; message: string }> {
  // The endpoint carries the field's metadata as query params — see
  // buildUploadEndpoint(). Read them back out instead of dropping them:
  // without accepts, a field declared file:zip could never upload (the API
  // falls back to its global allow-list) and a field declared file:pdf would
  // happily take a PNG.
  let fieldAccepts = accepts;
  let profile: string | undefined;
  if (endpoint.includes("?")) {
    const q = new URLSearchParams(endpoint.slice(endpoint.indexOf("?") + 1));
    if (!fieldAccepts?.length) {
      const a = q.get("accepts");
      if (a) fieldAccepts = a.split(",").map((x) => x.trim()).filter(Boolean);
    }
    profile = q.get("profile") ?? undefined;
  }

  const ref = await uploader.upload(file, file.name, {
    accepts: fieldAccepts,
    profile,
    onProgress: onProgress ? (f) => onProgress(Math.round(f * 100)) : undefined,
  });

  return {
    data: ref as unknown as Record<string, unknown>,
    message: "File uploaded successfully",
  };
}
`
}

// adminQueryClient is lib/query-client.ts: the admin's React Query defaults and
// a factory, not a client. Contact-app review M24: the file used to export one
// client created when the module loaded, which on the server is one cache
// shared by every request it renders.
func adminQueryClient() string {
	return adminQueryClientSource
}

// adminQueryClientSource is shared with repairAdminQueryClient.
const adminQueryClientSource = `import { QueryClient, type DefaultOptions } from "@tanstack/react-query";

export const adminQueryDefaults: DefaultOptions = {
  queries: {
    staleTime: 5 * 60 * 1000,
    retry: 1,
    refetchOnWindowFocus: false,
  },
  mutations: {
    retry: 0,
  },
};

// A new client, for <Providers> to create once per mount.
//
// Never a client at module scope. A module is loaded once per server process, so
// a client created there is one cache for every request the server renders: the
// moment a page prefetches or suspends on a query, one user's data is in the
// next user's HTML.
export function makeQueryClient(): QueryClient {
  return new QueryClient({ defaultOptions: adminQueryDefaults });
}
`

// The lines of the old providers.tsx that used the module-level client.
const (
	adminProvidersOldImports = `import { QueryClientProvider } from "@tanstack/react-query";
import { Toaster } from "sonner";
import { queryClient } from "@/lib/query-client";`
	adminProvidersNewImports = `import { useState } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { Toaster } from "sonner";
import { makeQueryClient } from "@/lib/query-client";`
	adminProvidersOldBody = `export function Providers({ children }: { children: React.ReactNode }) {
  return (`
	adminProvidersNewBody = `export function Providers({ children }: { children: React.ReactNode }) {
  // One client per mount: per request on the server, once in the browser.
  const [queryClient] = useState(makeQueryClient);

  return (`
)

func adminUtils() string {
	return `import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
`
}

// adminRedirectPage returns the panel's root page: a redirect to /dashboard,
// answered by the server.
func adminRedirectPage() string {
	return `import { redirect } from "next/navigation";

// The root of the panel only ever sends a visitor on, so the server does it: a
// 307 before any JavaScript loads. This used to be a client page that
// downloaded the app, asked /api/auth/me who was signed in, and only then
// navigated, so every visit to the root paid for a page it never showed.
//
// Nothing is lost by not asking: the dashboard's layout sends a signed-out
// visitor to the login, and a USER with no grants to their profile.
export default function RootPage() {
  redirect("/dashboard");
}
`
}

// adminDashboardLayout returns the (dashboard) route group layout with AdminLayout.
func adminDashboardLayout() string {
	// A server component: AdminLayout is the client boundary, and a layout
	// marked "use client" only moves that boundary up for no gain.
	return `import { AdminLayout } from "@/components/layout/admin-layout";
import { SystemGuard } from "@/components/chrome/system-guard";

export default function DashboardGroupLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <AdminLayout>
      <SystemGuard />
      {children}
    </AdminLayout>
  );
}
`
}

// adminLoginPage returns the split-screen login page.
func adminLoginPage() string {
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { apiUrl } from "@/lib/api-core";
import { Eye, EyeOff } from "@/lib/icons";
import { buttonClasses } from "@/components/ui/button";
import { useLogin } from "@/hooks/use-auth";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { LoginSchema, type LoginInput } from "@repo/shared/schemas";

const inputClass = "w-full rounded-lg border border-border bg-bg-tertiary px-4 py-3 text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent transition-colors";
const errorInputClass = "w-full rounded-lg border border-danger bg-bg-tertiary px-4 py-3 text-foreground placeholder:text-text-muted focus:border-danger focus:outline-none focus:ring-1 focus:ring-danger transition-colors";

export default function LoginPage() {
  const [showPassword, setShowPassword] = useState(false);
  const { mutate: login, isPending, error: serverError } = useLogin();

  const { register, handleSubmit, formState: { errors } } = useForm<LoginInput>({
    resolver: zodResolver(LoginSchema),
  });

  const onSubmit = (data: LoginInput) => {
    login(data);
  };

  return (
    <div className="flex min-h-screen">
      {/* Left panel — branding */}
      <div className="hidden lg:flex lg:w-1/2 flex-col justify-between bg-gradient-to-br from-accent/20 via-bg-secondary to-bg-primary p-12">
        <div>
          <span className="text-2xl font-bold text-accent">G</span>
          <span className="text-2xl font-bold text-accent">rit</span>
          <span className="ml-2 rounded-md bg-accent/10 px-2 py-0.5 text-xs font-medium text-accent-text">
            Admin
          </span>
        </div>
        <div className="space-y-4">
          <h1 className="text-4xl font-bold text-foreground leading-tight">
            Manage everything<br />in one place.
          </h1>
          <p className="text-text-secondary text-lg max-w-md">
            The admin dashboard for your Grit application. Monitor, manage, and control your entire platform.
          </p>
        </div>
        <p className="text-text-muted text-sm">Built with Grit: Go + React framework</p>
      </div>

      {/* Right panel — form */}
      <div className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-md space-y-8">
          <div className="lg:hidden text-center mb-8">
            <span className="text-2xl font-bold text-accent">Grit</span>
            <span className="ml-2 rounded-md bg-accent/10 px-2 py-0.5 text-xs font-medium text-accent-text">
              Admin
            </span>
          </div>

          <div>
            <h2 className="text-2xl font-bold text-foreground">Welcome back</h2>
            <p className="mt-2 text-text-secondary">Sign in to your admin account</p>
          </div>

          <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
            {serverError && (
              <div className="rounded-lg bg-danger/10 border border-danger/20 px-4 py-3 text-sm text-danger-text">
                {(serverError as unknown as { response?: { data?: { error?: { message?: string } } } })?.response?.data?.error?.message || "Invalid credentials"}
              </div>
            )}

            <div className="space-y-2">
              <label htmlFor="email" className="block text-sm font-medium text-text-secondary">
                Email
              </label>
              <input
                id="email"
                type="email"
                autoComplete="username"
                {...register("email")}
                className={errors.email ? errorInputClass : inputClass}
                placeholder="you@example.com"
                autoFocus
              />
              {errors.email && <p className="text-sm text-danger-text">{errors.email.message}</p>}
            </div>

            <div className="space-y-2">
              <label htmlFor="password" className="block text-sm font-medium text-text-secondary">
                Password
              </label>
              <div className="relative">
                <input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="current-password"
                  {...register("password")}
                  className={errors.password ? errorInputClass + " pr-12" : inputClass + " pr-12"}
                  placeholder="Enter your password"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 p-1.5 text-text-muted hover:text-text-secondary transition-colors"
                >
                  {showPassword ? <EyeOff className="h-5 w-5" /> : <Eye className="h-5 w-5" />}
                </button>
              </div>
              {errors.password && <p className="text-sm text-danger-text">{errors.password.message}</p>}
            </div>

            <div className="flex items-center justify-between">
              <label className="flex items-center gap-2 text-sm text-text-secondary cursor-pointer">
                <input type="checkbox" className="h-4 w-4 rounded border-border bg-bg-tertiary accent-accent" />
                Remember me
              </label>
              <Link href="/forgot-password" className="text-sm text-accent-text hover:text-accent-text-hover transition-colors">
                Forgot password?
              </Link>
            </div>

            <button
              type="submit"
              disabled={isPending}
              className={buttonClasses({ size: "lg", className: "w-full" })}
            >
              {isPending ? "Signing in..." : "Sign In"}
            </button>
          </form>
` + socialLoginButtonsJSX() + `
          <p className="text-center text-sm text-text-secondary">
            Don&apos;t have an account?{" "}
            <Link href="/sign-up" className="text-accent-text hover:text-accent-text-hover font-medium transition-colors">
              Create one
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
`
}

// adminSignUpPage returns the split-screen sign-up page.
func adminSignUpPage() string {
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { apiUrl } from "@/lib/api-core";
import { Eye, EyeOff } from "@/lib/icons";
import { useRegister } from "@/hooks/use-auth";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { RegisterSchema, type RegisterInput } from "@repo/shared/schemas";
import { PasswordStrength } from "@/components/password-strength";
import { buttonClasses } from "@/components/ui/button";

const inputClass = "w-full rounded-lg border border-border bg-bg-tertiary px-4 py-3 text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent transition-colors";
const errorInputClass = "w-full rounded-lg border border-danger bg-bg-tertiary px-4 py-3 text-foreground placeholder:text-text-muted focus:border-danger focus:outline-none focus:ring-1 focus:ring-danger transition-colors";

export default function SignUpPage() {
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const { mutate: registerUser, isPending, error: serverError } = useRegister();

  const { register, handleSubmit, watch, formState: { errors } } = useForm<RegisterInput>({
    resolver: zodResolver(RegisterSchema),
  });

  const onSubmit = (data: RegisterInput) => {
    registerUser({
      first_name: data.firstName,
      last_name: data.lastName,
      email: data.email,
      password: data.password,
    });
  };

  return (
    <div className="flex min-h-screen">
      {/* Left panel — branding */}
      <div className="hidden lg:flex lg:w-1/2 flex-col justify-between bg-gradient-to-br from-accent/20 via-bg-secondary to-bg-primary p-12">
        <div>
          <span className="text-2xl font-bold text-accent">G</span>
          <span className="text-2xl font-bold text-accent">rit</span>
          <span className="ml-2 rounded-md bg-accent/10 px-2 py-0.5 text-xs font-medium text-accent-text">
            Admin
          </span>
        </div>
        <div className="space-y-4">
          <h1 className="text-4xl font-bold text-foreground leading-tight">
            Get started with<br />your admin panel.
          </h1>
          <p className="text-text-secondary text-lg max-w-md">
            Create your account and start managing your application in minutes.
          </p>
        </div>
        <p className="text-text-muted text-sm">Built with Grit: Go + React framework</p>
      </div>

      {/* Right panel — form */}
      <div className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-md space-y-8">
          <div className="lg:hidden text-center mb-8">
            <span className="text-2xl font-bold text-accent">Grit</span>
            <span className="ml-2 rounded-md bg-accent/10 px-2 py-0.5 text-xs font-medium text-accent-text">
              Admin
            </span>
          </div>

          <div>
            <h2 className="text-2xl font-bold text-foreground">Create account</h2>
            <p className="mt-2 text-text-secondary">Sign up to get started</p>
          </div>

          <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
            {serverError && (
              <div className="rounded-lg bg-danger/10 border border-danger/20 px-4 py-3 text-sm text-danger-text">
                {(serverError as unknown as { response?: { data?: { error?: { message?: string } } } })?.response?.data?.error?.message || "Registration failed"}
              </div>
            )}

            <div className="grid grid-cols-2 gap-4">
              <div className="space-y-2">
                <label htmlFor="firstName" className="block text-sm font-medium text-text-secondary">
                  First name
                </label>
                <input
                  id="firstName"
                  type="text"
                  {...register("firstName")}
                  className={errors.firstName ? errorInputClass : inputClass}
                  placeholder="John"
                  autoFocus
                />
                {errors.firstName && <p className="text-sm text-danger-text">{errors.firstName.message}</p>}
              </div>
              <div className="space-y-2">
                <label htmlFor="lastName" className="block text-sm font-medium text-text-secondary">
                  Last name
                </label>
                <input
                  id="lastName"
                  type="text"
                  {...register("lastName")}
                  className={errors.lastName ? errorInputClass : inputClass}
                  placeholder="Doe"
                />
                {errors.lastName && <p className="text-sm text-danger-text">{errors.lastName.message}</p>}
              </div>
            </div>

            <div className="space-y-2">
              <label htmlFor="email" className="block text-sm font-medium text-text-secondary">
                Email
              </label>
              <input
                id="email"
                type="email"
                autoComplete="username"
                {...register("email")}
                className={errors.email ? errorInputClass : inputClass}
                placeholder="you@example.com"
              />
              {errors.email && <p className="text-sm text-danger-text">{errors.email.message}</p>}
            </div>

            <div className="space-y-2">
              <label htmlFor="password" className="block text-sm font-medium text-text-secondary">
                Password
              </label>
              <div className="relative">
                <input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  {...register("password")}
                  className={errors.password ? errorInputClass + " pr-12" : inputClass + " pr-12"}
                  placeholder="Min. 8 characters"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 p-1.5 text-text-muted hover:text-text-secondary transition-colors"
                >
                  {showPassword ? <EyeOff className="h-5 w-5" /> : <Eye className="h-5 w-5" />}
                </button>
              </div>
              {errors.password && <p className="text-sm text-danger-text">{errors.password.message}</p>}
              <PasswordStrength
                value={watch("password") ?? ""}
                about={[watch("email") ?? "", watch("firstName") ?? "", watch("lastName") ?? ""]}
              />
            </div>

            <div className="space-y-2">
              <label htmlFor="confirmPassword" className="block text-sm font-medium text-text-secondary">
                Confirm password
              </label>
              <div className="relative">
                <input
                  id="confirmPassword"
                  type={showConfirmPassword ? "text" : "password"}
                  autoComplete="new-password"
                  {...register("confirmPassword")}
                  className={errors.confirmPassword ? errorInputClass + " pr-12" : inputClass + " pr-12"}
                  placeholder="Repeat your password"
                />
                <button
                  type="button"
                  onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 p-1.5 text-text-muted hover:text-text-secondary transition-colors"
                >
                  {showConfirmPassword ? <EyeOff className="h-5 w-5" /> : <Eye className="h-5 w-5" />}
                </button>
              </div>
              {errors.confirmPassword && <p className="text-sm text-danger-text">{errors.confirmPassword.message}</p>}
            </div>

            <button
              type="submit"
              disabled={isPending}
              className={buttonClasses({ size: "lg", className: "w-full" })}
            >
              {isPending ? "Creating account..." : "Create Account"}
            </button>
          </form>
` + socialLoginButtonsJSX() + `
          <p className="text-center text-sm text-text-secondary">
            Already have an account?{" "}
            <Link href="/login" className="text-accent-text hover:text-accent-text-hover font-medium transition-colors">
              Sign in
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
`
}

// adminForgotPasswordPage returns the split-screen forgot password page.
func adminForgotPasswordPage() string {
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { apiClient } from "@/lib/api-client";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { ForgotPasswordSchema, type ForgotPasswordInput } from "@repo/shared/schemas";
import { buttonClasses } from "@/components/ui/button";

const inputClass = "w-full rounded-lg border border-border bg-bg-tertiary px-4 py-3 text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent transition-colors";
const errorInputClass = "w-full rounded-lg border border-danger bg-bg-tertiary px-4 py-3 text-foreground placeholder:text-text-muted focus:border-danger focus:outline-none focus:ring-1 focus:ring-danger transition-colors";

export default function ForgotPasswordPage() {
  const [sent, setSent] = useState(false);
  const [loading, setLoading] = useState(false);

  const { register, handleSubmit, formState: { errors } } = useForm<ForgotPasswordInput>({
    resolver: zodResolver(ForgotPasswordSchema),
  });

  const onSubmit = async (data: ForgotPasswordInput) => {
    setLoading(true);
    try {
      await apiClient.post("/api/auth/forgot-password", data);
      setSent(true);
    } catch {
      setSent(true); // Always show success for security
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="flex min-h-screen">
      {/* Left panel — branding */}
      <div className="hidden lg:flex lg:w-1/2 flex-col justify-between bg-gradient-to-br from-accent/20 via-bg-secondary to-bg-primary p-12">
        <div>
          <span className="text-2xl font-bold text-accent">G</span>
          <span className="text-2xl font-bold text-accent">rit</span>
          <span className="ml-2 rounded-md bg-accent/10 px-2 py-0.5 text-xs font-medium text-accent-text">
            Admin
          </span>
        </div>
        <div className="space-y-4">
          <h1 className="text-4xl font-bold text-foreground leading-tight">
            Reset your<br />password.
          </h1>
          <p className="text-text-secondary text-lg max-w-md">
            Enter your email and we&apos;ll send you a link to get back into your account.
          </p>
        </div>
        <p className="text-text-muted text-sm">Built with Grit: Go + React framework</p>
      </div>

      {/* Right panel — form */}
      <div className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-md space-y-8">
          <div className="lg:hidden text-center mb-8">
            <span className="text-2xl font-bold text-accent">Grit</span>
          </div>

          <div>
            <h2 className="text-2xl font-bold text-foreground">Forgot password?</h2>
            <p className="mt-2 text-text-secondary">No worries, we&apos;ll send you reset instructions.</p>
          </div>

          {sent ? (
            <div className="rounded-xl bg-bg-secondary border border-border p-8 text-center space-y-4">
              <div className="flex justify-center">
                <div className="h-12 w-12 rounded-full bg-success/10 flex items-center justify-center">
                  <svg className="h-6 w-6 text-success" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
                  </svg>
                </div>
              </div>
              <h3 className="text-lg font-medium text-foreground">Check your email</h3>
              <p className="text-text-secondary text-sm">
                If an account with that email exists, we&apos;ve sent a password reset link.
              </p>
              <Link
                href="/login"
                className="inline-block text-accent-text hover:text-accent-text-hover font-medium text-sm transition-colors"
              >
                Back to login
              </Link>
            </div>
          ) : (
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-5">
              <div className="space-y-2">
                <label htmlFor="email" className="block text-sm font-medium text-text-secondary">
                  Email
                </label>
                <input
                  id="email"
                  type="email"
                  autoComplete="username"
                  {...register("email")}
                  className={errors.email ? errorInputClass : inputClass}
                  placeholder="you@example.com"
                  autoFocus
                />
                {errors.email && <p className="text-sm text-danger-text">{errors.email.message}</p>}
              </div>

              <button
                type="submit"
                disabled={loading}
                className={buttonClasses({ size: "lg", className: "w-full" })}
              >
                {loading ? "Sending..." : "Send Reset Link"}
              </button>
            </form>
          )}

          <p className="text-center text-sm text-text-secondary">
            <Link href="/login" className="text-accent-text hover:text-accent-text-hover font-medium transition-colors">
              Back to login
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
`
}

func adminErrorPage() string {
	return `"use client";

import { useEffect, useState } from "react";
import { buttonClasses } from "@/components/ui/button";

/*
 * A stale chunk, which is what a deploy does to a tab that was already open.
 *
 * Next splits the app into hashed files. A deploy replaces them, so this tab
 * asks for a name that is gone, gets a 404 and throws. Nothing is wrong with
 * the app, and reset() cannot help: it re-renders the same tree, which asks
 * for the same missing file. Only a reload fetches the new names.
 *
 * Matched on the message rather than the class, because the error has been
 * through a minifier and the name has not survived: webpack says "Loading
 * chunk N failed", native ESM says "Failed to fetch dynamically imported
 * module", Safari says "Importing a module script failed".
 */
function isStaleChunk(error: Error): boolean {
  const text = (error.name + " " + error.message).toLowerCase();
  return (
    text.includes("chunkloaderror") ||
    text.includes("loading chunk") ||
    text.includes("loading css chunk") ||
    text.includes("failed to fetch dynamically imported module") ||
    text.includes("importing a module script failed")
  );
}

// One automatic reload per tab, ever. Without the guard, an error this
// misidentifies becomes an infinite refresh, which is worse than the error.
const RELOAD_GUARD = "grit:reloaded-after-stale-chunk";

function reloadOnceForStaleChunk(error: Error): boolean {
  if (!isStaleChunk(error)) return false;
  try {
    if (window.sessionStorage.getItem(RELOAD_GUARD) !== "1") {
      window.sessionStorage.setItem(RELOAD_GUARD, "1");
      window.location.reload();
    }
  } catch {
    // Storage disabled or private mode. Do not reload without a guard; the
    // button still works.
  }
  return true;
}

export default function ErrorPage({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const [stale, setStale] = useState(false);

  useEffect(() => {
    console.error(error);
    setStale(reloadOnceForStaleChunk(error));
  }, [error]);

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4">
      <div className="w-full max-w-md text-center">
        <div className="mx-auto mb-6 flex h-16 w-16 items-center justify-center rounded-full bg-danger/10 border border-danger/20">
          <svg className="h-8 w-8 text-danger" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
          </svg>
        </div>
        <h2 className="mb-2 text-2xl font-bold text-foreground">
          {stale ? "A new version was deployed" : "Something went wrong"}
        </h2>
        <p className="mb-6 text-text-secondary">
          {stale
            ? "This tab was open while the panel was updated, so part of it is no longer where this page expects. Reloading fixes it."
            : "An unexpected error occurred. You can try again or go back."}
        </p>
        {error.digest && (
          <p className="mb-4 text-xs text-text-muted font-mono">Error ID: {error.digest}</p>
        )}
        <div className="flex gap-3 justify-center">
          <button
            onClick={() => window.history.back()}
            className="inline-flex items-center gap-2 rounded-lg border border-border bg-bg-secondary px-4 py-2.5 text-sm font-medium text-foreground hover:bg-bg-tertiary transition-colors"
          >
            Go Back
          </button>
          <button
            onClick={() => (stale ? window.location.reload() : reset())}
            className={buttonClasses()}
          >
            {stale ? "Reload" : "Try Again"}
          </button>
        </div>
      </div>
    </div>
  );
}
`
}

func adminNotFoundPage() string {
	return `import Link from "next/link";

export default function NotFound() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4">
      <div className="w-full max-w-md text-center">
        <p className="mb-4 text-7xl font-bold text-accent">404</p>
        <h2 className="mb-2 text-2xl font-bold text-foreground">Page not found</h2>
        <p className="mb-8 text-text-secondary">
          The page you&apos;re looking for doesn&apos;t exist or has been moved.
        </p>
        <div className="flex gap-3 justify-center">
          <Link
            href="/dashboard"
            className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-white hover:bg-accent-hover transition-colors"
          >
            Dashboard
          </Link>
        </div>
      </div>
    </div>
  );
}
`
}

func adminGlobalErrorPage() string {
	return `"use client";

export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <html lang="en" className="dark">
      <body style={{ minHeight: "100vh", backgroundColor: "#0a0a0f", fontFamily: "system-ui, sans-serif", margin: 0 }}>
        <div style={{ display: "flex", minHeight: "100vh", alignItems: "center", justifyContent: "center", padding: "1rem" }}>
          <div style={{ maxWidth: "28rem", textAlign: "center" }}>
            <div style={{ margin: "0 auto 1.5rem", display: "flex", height: "4rem", width: "4rem", alignItems: "center", justifyContent: "center", borderRadius: "9999px", backgroundColor: "rgba(239,68,68,0.1)", border: "1px solid rgba(239,68,68,0.2)" }}>
              <svg style={{ height: "2rem", width: "2rem", color: "#f87171" }} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
              </svg>
            </div>
            <h2 style={{ marginBottom: "0.5rem", fontSize: "1.5rem", fontWeight: 700, color: "#e8e8f0" }}>Application Error</h2>
            <p style={{ marginBottom: "1.5rem", color: "#9090a8" }}>
              A critical error occurred. Please try refreshing the page.
            </p>
            {error.digest && (
              <p style={{ marginBottom: "1rem", fontSize: "0.75rem", color: "#606078", fontFamily: "monospace" }}>Error ID: {error.digest}</p>
            )}
            <button
              onClick={reset}
              style={{ display: "inline-flex", alignItems: "center", gap: "0.5rem", borderRadius: "0.5rem", backgroundColor: "#6c5ce7", padding: "0.625rem 1.25rem", fontSize: "0.875rem", fontWeight: 500, color: "white", border: "none", cursor: "pointer" }}
            >
              Try Again
            </button>
          </div>
        </div>
      </body>
    </html>
  );
}
`
}
