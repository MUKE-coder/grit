package scaffold

// Phase 4 of PLAN_FORMS_AND_SHARING.md — `grit add web-auth`.
//
// The web app already ships with /login, /register, /forgot-password
// pages and a useMe() hook. What's missing is a way to mark certain
// customer-facing pages as protected. AddWebAuth scaffolds the two
// pieces that close that gap:
//
//   apps/web/proxy.ts                            — SSR cookie redirect
//   apps/web/components/ProtectedWebRoute.tsx    — client-side guard
//
// Both files are idempotent — re-running grit add web-auth without
// --force skips files that exist and prints a notice.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AddWebAuth runs the web-auth scaffold against an existing Grit
// project. The web app at apps/web/ is expected to exist; the
// command is a no-op otherwise (with a clear error).
//
// v3.31.48 -- the command now writes the FULL auth surface, not just
// the two helper files. Web ships without auth UI by default; this
// command adds: AuthShell components + login/register/forgot/callback
// pages + useAuth + AuthProvider + UserMenu + web-session marker +
// the middleware + ProtectedWebRoute. It also OVERWRITES the navbar
// and AppChrome with their auth-aware variants. The overwrite is
// gated by --force for safety; without --force, those two files are
// skipped with a notice (the operator can then merge by hand).
func AddWebAuth(root string, force bool) error {
	// A single project's frontend is the SPA inside the binary, not a Next.js app
	// in apps/web. Same command, same screens, written in the dialect that app
	// speaks. Until now it refused the project outright.
	if feRoot := filepath.Join(root, "frontend"); dirExists(feRoot) && !dirExists(filepath.Join(root, "apps", "web")) {
		return addWebAuthSingle(root, feRoot, force)
	}

	webRoot := filepath.Join(root, "apps", "web")
	// A web app built with --vite is a TanStack Router app, not a Next.js one: it
	// has src/routes and no app directory. The Next.js pages below would land in a
	// directory it does not route, importing next/link, which it cannot resolve.
	if dirExists(filepath.Join(webRoot, "src", "routes")) {
		return addWebAuthSingle(root, webRoot, force)
	}
	if _, err := os.Stat(webRoot); err != nil {
		return fmt.Errorf("apps/web not found at %s: this command needs a project with a web frontend", webRoot)
	}

	// Project name is used by the auth-aware navbar's logo. We derive
	// it from the root directory; the alternative is parsing grit.json,
	// but the dir name is what `grit new` uses anyway.
	// The architecture matters here for one reason: the navbar this writes links
	// to the admin panel, and where that is depends on the shape of the project.
	// Without it the written file keeps the {{ADMIN_HREF}} placeholder, which is a
	// link to a page called literally that.
	opts := Options{ProjectName: filepath.Base(root), Architecture: detectArchitecture(root)}

	// The callback that served the wrong URL.
	//
	// It used to be written to app/(auth)/callback/, and "(auth)" is a route
	// group so that serves /callback, while the API redirects to
	// /auth/callback (grit#106). A project that ran this command before would
	// otherwise keep both: a dead page at the old path, holding the token
	// handling that was removed from the new one for being a leak.
	//
	// Only when it is byte-for-byte a file this command wrote. Somebody who
	// built their own page there keeps it.
	stale := filepath.Join(webRoot, "app", "(auth)", "callback", "page.tsx")
	if existing, err := os.ReadFile(stale); err == nil && isGritWebCallback(string(existing)) {
		if err := os.Remove(stale); err == nil {
			rel, _ := filepath.Rel(root, stale)
			fmt.Printf("  ✗ removed %s (it served /callback; the API redirects to /auth/callback)\n", rel)
			_ = os.Remove(filepath.Dir(stale)) // only succeeds when empty
		}
	}

	for _, f := range webAuthFiles(webRoot, opts) {
		rel, _ := filepath.Rel(root, f.path)

		// An existing file is the operator's, unless it is byte-for-byte the one the
		// scaffold wrote. The navbar is the case that matters: it is a REPLACEMENT
		// here, and skipping it left the promise below ("the navbar now shows a
		// UserMenu") false, with no way into the customer area just written.
		untouched := f.path == filepath.Join(webRoot, "components", "navbar.tsx") &&
			fileHasContent(f.path, adminHref(webNavbar(opts), opts))
		if _, err := os.Stat(f.path); err == nil && !force && !untouched {
			fmt.Printf("  • skipped %s (already exists: pass --force to overwrite)\n", rel)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(f.path), 0755); err != nil {
			return fmt.Errorf("creating directory: %w", err)
		}
		if err := os.WriteFile(f.path, []byte(adminHref(f.content, opts)), 0644); err != nil {
			return fmt.Errorf("writing %s: %w", rel, err)
		}
		fmt.Printf("  ✓ wrote %s\n", rel)
	}

	fmt.Println()
	fmt.Println("  Web-auth is wired in. Next steps:")
	fmt.Println("    1. Open apps/web/proxy.ts and add protected paths to the matcher.")
	fmt.Println("    2. Or wrap a page client-side with <ProtectedWebRoute>.")
	fmt.Println("    3. The navbar now shows Login / Sign up buttons + a UserMenu.")
	fmt.Println("    4. See /docs/concepts/protecting-web-pages for both patterns.")
	fmt.Println()
	return nil
}

// webAuthFiles returns the full set of files `grit add web-auth`
// scaffolds. Two kinds:
//
//   - new files (UserMenu, web-session, useAuth, AuthProvider, the
//     four (auth) pages, the five themed shells, middleware,
//     ProtectedWebRoute) — written unless they already exist
//   - a REPLACEMENT for the base scaffold's plain navbar, with the
//     auth-aware variant — needs --force to overwrite, since the
//     operator may have customised it
//
// Keeping the list in one function lets the install + an eventual
// uninstall command see the same set.
type webAuthFile struct {
	path    string
	content string
}

// isGritWebCallback reports whether a file is one this command wrote, in
// either of the two shapes it has had.
//
// Matched on content rather than on a hash, because the file changed between
// versions and both are ours to remove: the one that read tokens from the
// query string, and the one that does not.
func isGritWebCallback(src string) bool {
	if !strings.Contains(src, "AuthCallbackPage") || !strings.Contains(src, "CallbackSpinner") {
		return false
	}
	return strings.Contains(src, "Signing you in...")
}

func webAuthFiles(webRoot string, opts Options) []webAuthFile {
	files := []webAuthFile{
		// Hooks + lib
		{filepath.Join(webRoot, "hooks", "use-auth.ts"), webUseAuth()},
		{filepath.Join(webRoot, "lib", "auth-provider.tsx"), webAuthProvider()},
		{filepath.Join(webRoot, "lib", "web-session.ts"), webSessionLib(opts)},

		// The password rules and the strength meter. Here as well as in
		// writePasswordStrengthFiles because this command runs against a project
		// an upgrade may never touch, and the register page below imports them.
		{filepath.Join(webRoot, "lib", "password-rules.ts"), passwordRulesTS()},
		{filepath.Join(webRoot, "components", "password-strength.tsx"), passwordStrengthTSX()},

		// Auth pages -- (auth) route group
		{filepath.Join(webRoot, "app", "(auth)", "login", "page.tsx"), webThemedLoginPage()},
		{filepath.Join(webRoot, "app", "(auth)", "register", "page.tsx"), webThemedRegisterPage()},
		{filepath.Join(webRoot, "app", "(auth)", "forgot-password", "page.tsx"), webThemedForgotPasswordPage()},
		{filepath.Join(webRoot, "app", "(auth)", "reset-password", "page.tsx"), webThemedResetPasswordPage()},
		// /auth/callback, which is where the API redirects after a social
		// sign-in. "(auth)" is a route group, so it is not in the URL: this
		// file used to sit one level up and served /callback, and every web
		// OAuth sign-in landed on a 404 (grit#106). OAUTH_FRONTEND_URL
		// decides which app a social sign-in returns to, and it defaults to
		// the admin, so a web OAuth flow needs it pointed here.
		{filepath.Join(webRoot, "app", "(auth)", "auth", "callback", "page.tsx"), webAuthCallback()},

		// The customer's own shell. Not the panel's: see web_auth_shell.go for
		// what the admin's split screen told somebody signing up for the product.
		{filepath.Join(webRoot, "components", "auth", "AuthShell.tsx"), webAuthShell(opts)},
		{filepath.Join(webRoot, "components", "auth", "AuthDone.tsx"), webAuthDone()},
		{filepath.Join(webRoot, "components", "auth", "SocialAuthButtons.tsx"), adminAuthSocialButtons()},

		// UserMenu drives the navbar's Login/Sign up + avatar dropdown.
		{filepath.Join(webRoot, "components", "UserMenu.tsx"), webUserMenu()},

		// The customer area: a route group with its own layout, and the two pages
		// every signed-in customer expects to find. The user menu has linked to
		// /account since v3.31.42 and the proxy has protected it, with nothing
		// there to protect.
		{filepath.Join(webRoot, "app", "(app)", "layout.tsx"), webAccountLayout(opts)},
		// Where sign-up ends. Before v3.594.0 it ended on the marketing page,
		// which is to say it did not end anywhere.
		{filepath.Join(webRoot, "lib", "after-signup.ts"), webAfterSignupTS()},
		{filepath.Join(webRoot, "app", "(app)", "dashboard", "page.tsx"), webDashboardPage()},
		// The two shapes the dashboard is built from, and the two shapes a
		// plugin's own cards are built from. See web_dashboard_files.go.
		{filepath.Join(webRoot, "components", "dashboard", "stat-tile.tsx"), webDashboardStatTile()},
		{filepath.Join(webRoot, "components", "dashboard", "panel.tsx"), webDashboardPanel()},
		{filepath.Join(webRoot, "app", "(app)", "account", "page.tsx"), webAccountOverviewPage()},
		{filepath.Join(webRoot, "app", "(app)", "account", "profile", "page.tsx"), webAccountProfilePage()},

		// Page protection helpers (the original v3.31.22 contents).
		{filepath.Join(webRoot, "proxy.ts"), webProxyTS(opts)},
		{filepath.Join(webRoot, "components", "ProtectedWebRoute.tsx"), webProtectedRouteTSX()},

		// REPLACEMENT -- the base scaffold ships a plain navbar; the auth-aware
		// one adds the UserMenu. --force is required to overwrite an existing file.
		{filepath.Join(webRoot, "components", "navbar.tsx"), webNavbarWithAuth(opts)},
	}

	// The panel's eight themed shells are NOT written here any more.
	//
	// They were, and AuthShell.tsx was the dispatcher that picked between
	// them by theme. The web app got three of the eight at first, so the
	// dispatcher imported five modules nobody had written and the app stopped
	// type-checking; the fix was to write all eight. v3.594.0 went the other
	// way and gave the customer one shell of its own, which is one file, with
	// no dispatcher and nothing to keep in step.

	return files
}

// webProxyTS — runs on every Next.js request. Cheap: checks for
// the existence of the grit_access HttpOnly cookie. If the cookie is
// missing AND the path matches a protected pattern, redirect to /login
// with the original path as a `next` query param. Otherwise pass
// through.
//
// Why "existence" not "validity"? The middleware can't verify a JWT
// without a network call (it'd add latency to every page request). A
// missing cookie is a guaranteed unauth state. An invalid/expired
// cookie still gets bounced — by the API itself when the page makes
// its first authenticated call. The middleware just stops the
// "blank page, then 401, then redirect" flicker.
func webProxyTS(opts Options) string {
	return `import { NextResponse, type NextRequest } from "next/server";
import { afterSetupPath, afterSignInPath } from "@/lib/after-signup";
import { WEB_SESSION_COOKIE } from "@/lib/web-session";

// v3.31.22 — apps/web/proxy.ts (middleware.ts until v3.459.0, which is the
// same convention under the name Next 16 deprecated)
//
// SSR cookie gate for protected pages. Edit PROTECTED_PATHS to add
// routes that require sign-in. Anything not listed here remains
// public, regardless of cookie state.
//
// v3.31.42 update: the gate now reads grit_web_session instead of
// grit_access. grit_access is set by the API on the API origin
// (e.g. localhost:8080) and is the same cookie the admin app uses
// after its own login — which meant an admin who's signed in via
// apps/admin could walk straight into apps/web's protected pages
// in the same browser. grit_web_session is set by the web app's
// own login/register flow on the WEB origin, so admin-only
// sessions don't unlock the web's gates. See lib/web-session.ts
// for the full rationale.
//
// What this DOESN'T do:
//   - Verify any JWT (would add an API round-trip to every request).
//     Forged markers without a valid API session still get bounced —
//     useMe() returns null after a 401 from /api/auth/me and
//     ProtectedWebRoute forwards to /login.
//   - Touch any cookie itself. Login/refresh/logout flows own the
//     marker; this middleware only reads.

// Add paths here that require an authenticated visitor.
const PROTECTED_PATHS: string[] = [
  "/dashboard",
  "/onboarding/:path*",
  "/account",
  "/account/:path*",
  // "/checkout",
];

// Paths that should be inaccessible to ALREADY-signed-in users: the login
// form and the register form. Sends them where signing in would have.
const AUTH_PATHS: string[] = [
  "/login",
  "/register",
  "/forgot-password",
];

function matchesAny(pathname: string, patterns: string[]): boolean {
  for (const pat of patterns) {
    if (pat === pathname) return true;
    // Naive prefix match for ":path*" suffixes.
    if (pat.endsWith(":path*")) {
      const prefix = pat.slice(0, -":path*".length);
      if (pathname === prefix.replace(/\/$/, "") || pathname.startsWith(prefix)) {
        return true;
      }
    }
  }
  return false;
}

` + adminGateTS(opts) + `
export function proxy(request: NextRequest) {
  const gate = adminGate(request);
  if (gate) return gate;

  const { pathname } = request.nextUrl;
  const hasSession = request.cookies.has(WEB_SESSION_COOKIE);

  if (!hasSession && matchesAny(pathname, PROTECTED_PATHS)) {
    const url = request.nextUrl.clone();
    url.pathname = "/login";
    url.searchParams.set("next", pathname);
    return NextResponse.redirect(url);
  }

  if (hasSession && matchesAny(pathname, AUTH_PATHS)) {
    // A tier chosen on the pricing page has to survive this bounce. Somebody
    // already signed in who picked a plan used to land on the dashboard with
    // the choice wiped off the URL, which reads as a sign-up that silently
    // did nothing.
    const chosen = request.nextUrl.searchParams.get("plan");
    let destination = afterSignInPath();
    if (chosen) {
      destination = afterSetupPath(chosen);
    }
    const target = new URL(destination, request.nextUrl.origin);
    const url = request.nextUrl.clone();
    url.pathname = target.pathname;
    url.search = target.search;
    return NextResponse.redirect(url);
  }

  return NextResponse.next();
}

// Matcher: limit the proxy to the paths it might act on
// — saves Next.js work on every static asset request. Keep this
// in sync with PROTECTED_PATHS + AUTH_PATHS above.
export const config = {
  matcher: [
    "/admin",
    "/admin/:path*",
    "/dashboard",
    "/onboarding/:path*",
    "/account/:path*",
    "/login",
    "/register",
    "/forgot-password",
  ],
};
`
}

// webProtectedRouteTSX — client-side guard. Use when a page can't
// be expressed as a middleware match (e.g. role-gated content where
// the role isn't carried in the cookie, or per-page-flag like
// "owner-only"). Shows a spinner while useMe() probes, redirects on
// null user, renders children otherwise.
func webProtectedRouteTSX() string {
	return `"use client";

// v3.31.22 — apps/web/components/ProtectedWebRoute.tsx
//
// Client-side route guard. Wrap a page's contents to enforce
// authentication. Pairs with apps/web/proxy.ts — the proxy
// handles the SSR cookie check; this component handles the
// post-hydration "is the cookie actually valid?" probe.
//
// Use this when you need:
//   - Role/permission checks beyond cookie existence (the cookie
//     doesn't carry role; useMe() returns the full user payload).
//   - Per-page protection without editing proxy.ts.
//
// For simple "is the visitor signed in?" pages, proxy.ts is
// faster — it bounces unauthenticated requests before the page
// ever loads.

import { useEffect, type ReactNode } from "react";
import { useRouter, usePathname } from "next/navigation";
import { RefreshCw, WifiOff } from "lucide-react";
import { useMe } from "@/hooks/use-auth";

interface ProtectedWebRouteProps {
  children: ReactNode;
  // Optional role gate. When set, the user's role must match (or
  // include, for arrays). Visitors with a session but the wrong
  // role get bounced to / (the landing page).
  roles?: string | string[];
  // Where to send unauthenticated visitors. Defaults to /login with
  // a ?next= param so they return to the original page after login.
  loginPath?: string;
  // Custom loading view while useMe() is mid-flight.
  fallback?: ReactNode;
}

export function ProtectedWebRoute({
  children,
  roles,
  loginPath = "/login",
  fallback,
}: ProtectedWebRouteProps) {
  const { data: user, isLoading, isError, refetch, isRefetching } = useMe();
  const router = useRouter();
  const pathname = usePathname();

  useEffect(() => {
    if (isLoading) return;
    // Only a known-signed-out visitor is sent to the sign-in page.
    //
    // isError used to redirect here too, which meant any server outage signed
    // the customer out: useMe returns null for a 401 and throws for a 500, a
    // timeout or a dropped connection, so an API that was merely unreachable
    // bounced them to /login. They could not sign in there either, because the
    // same API was down, and the edge gate still held their session marker and
    // sent them back, so the two gates volleyed between /login and /dashboard.
    // An outage is not a sign-out. It is reported below instead.
    if (user === null) {
      const next = encodeURIComponent(pathname ?? "/");
      router.replace(loginPath + "?next=" + next);
      return;
    }
    if (isError) return;
    if (roles) {
      const allowed = Array.isArray(roles) ? roles : [roles];
      // user.role is the source of truth — falls back to a friendlier
      // redirect (to the landing page) for authenticated-but-wrong-role
      // visitors, since a /login bounce wouldn't help them.
      const userWithRole = user as { role?: string };
      if (!userWithRole.role || !allowed.includes(userWithRole.role)) {
        router.replace("/");
      }
    }
  }, [isLoading, isError, user, roles, router, pathname, loginPath]);

  // The server could not be reached, which is not the same as being signed
  // out. Say so, and offer the one thing that can help, rather than spinning
  // forever or bouncing to a sign-in page that cannot work either.
  if (isError) {
    return (
      <div className="flex min-h-screen items-center justify-center px-6">
        <div className="w-full max-w-sm rounded-2xl border border-border bg-background p-7 text-center">
          <span className="mx-auto flex h-10 w-10 items-center justify-center rounded-full bg-warning/10">
            <WifiOff className="h-5 w-5 text-warning" aria-hidden="true" />
          </span>
          <h1 className="mt-4 text-base font-semibold text-foreground">
            We cannot reach the server
          </h1>
          <p className="mt-2 text-sm leading-relaxed text-text-secondary">
            You are still signed in. This is a problem at our end, not with your
            account.
          </p>
          <button
            type="button"
            onClick={() => refetch()}
            disabled={isRefetching}
            aria-busy={isRefetching}
            className="mt-5 inline-flex w-full items-center justify-center gap-2 rounded-lg bg-accent px-4 py-2.5 text-sm font-semibold text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 disabled:cursor-not-allowed"
          >
            <RefreshCw
              className={"h-4 w-4" + (isRefetching ? " animate-spin" : "")}
              aria-hidden="true"
            />
            {isRefetching ? "Trying again" : "Try again"}
          </button>
        </div>
      </div>
    );
  }

  if (isLoading || !user) {
    return (
      fallback ?? (
        <div className="flex min-h-screen items-center justify-center">
          <div className="h-8 w-8 animate-spin rounded-full border-2 border-slate-300 border-t-slate-900" />
        </div>
      )
    );
  }

  return <>{children}</>;
}
`
}

// fileHasContent reports whether the file is byte-for-byte what was passed.
func fileHasContent(path, content string) bool {
	data, err := os.ReadFile(path)
	return err == nil && string(data) == content
}

// addWebAuthSingle writes the auth pages and the customer area into the SPA.
//
// The SPA has shipped lib/auth.ts since it existed, with login, register,
// refresh, logout and the TOTP challenge, and no screen that called any of it.
func addWebAuthSingle(root, feRoot string, force bool) error {
	// The same screens either way; the architecture decides only what the brand
	// line says and which navbar counts as untouched.
	opts := Options{
		ProjectName:  filepath.Base(root),
		Architecture: detectArchitecture(root),
		Frontend:     readProjectFrontend(root),
	}
	if opts.Architecture != ArchSingle && opts.Frontend == "" {
		opts.Frontend = FrontendTanStack
	}

	for _, f := range singleAuthFiles(feRoot, opts) {
		rel, _ := filepath.Rel(root, f.path)

		// An existing file is the developer's, unless it is byte-for-byte the one
		// the scaffold wrote. The navbar is the case that matters: it is a
		// replacement here, and skipping it leaves no way to reach any of this.
		base, replaceable := spaAuthBase(feRoot, opts, f.path)
		untouched := replaceable && fileHasContent(f.path, base)
		if _, err := os.Stat(f.path); err == nil && !force && !untouched {
			fmt.Printf("  • skipped %s (already exists: pass --force to overwrite)\n", rel)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(f.path), 0755); err != nil {
			return fmt.Errorf("creating directory: %w", err)
		}
		if err := os.WriteFile(f.path, []byte(f.content), 0644); err != nil {
			return fmt.Errorf("writing %s: %w", rel, err)
		}
		fmt.Printf("  ✓ wrote %s\n", rel)
	}

	fmt.Println()
	fmt.Println("  Web-auth is wired in. Next steps:")
	fmt.Println("    1. /login and /register are live, and /account is behind them.")
	fmt.Println("    2. The route tree regenerates on the next dev run or build.")
	fmt.Println("    3. Add a section under frontend/src/routes/account/ and a line to NAV.")
	fmt.Println()
	return nil
}
