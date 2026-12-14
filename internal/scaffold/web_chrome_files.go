package scaffold

// web_chrome_files.go — the web app's chrome: the layout each section of the app
// draws around its pages, the user menu in the navbar, and the web-session marker.
//
//   - webMarketingLayout is the public site's layout: navbar and footer. It is a
//     route group's layout, so a page gets this chrome by living in the group,
//     not by matching a path prefix. The prefix list that came before did not
//     know about /admin, and the panel rendered inside the site's navbar.
//   - UserMenu shows Login/Sign up CTAs for anonymous visitors and an avatar
//     dropdown for signed-in users.
//   - web-session.ts manages a non-HttpOnly marker cookie on the web origin so
//     the middleware can tell admin sessions apart from web sessions when both
//     apps run in the same browser.

// webMarketingLayout wraps the public pages: the landing page and the blog.
//
// Everything else has a layout of its own. The admin panel draws its sidebar and
// topbar, the customer area its account shell, the auth pages their full-bleed
// shell, and a public form share is deliberately bare.
func webMarketingLayout() string {
	return `import { Navbar } from "@/components/navbar";
import { Footer } from "@/components/footer";

// The public site. Anything under app/(marketing) gets this chrome; the group
// name is in parentheses, so it is not part of the URL: this file wraps / and
// /blog, and nothing else in the app.
export default function MarketingLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <>
      <Navbar />
      <main className="min-h-screen">{children}</main>
      <Footer />
    </>
  );
}
`
}

func webUserMenu() string {
	return `"use client";

// v3.31.42 -- UserMenu shows different chrome in the navbar
// depending on whether the visitor is signed in:
//   - signed in : avatar dropdown with Account + Sign out
//   - signed out: Log in + Sign up buttons
//   - loading   : a small placeholder so the navbar doesn't shift
//                 layout once useMe() resolves
//
// The signed-in / signed-out decision uses the same useMe() that
// every other auth-aware page reads, so it picks up login + logout
// immediately via React Query's cache.

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useMe, useLogout } from "@/hooks/use-auth";
import { signupHref } from "@/lib/after-signup";
import { ChevronDown, LogOut, User as UserIcon } from "lucide-react";
// grit:web-org-imports

export function UserMenu() {
  const { data: user, isLoading } = useMe();
  const logout = useLogout();
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  // Close on outside click. Attached only while the dropdown is open
  // so we don't pay the cost on every page.
  useEffect(() => {
    if (!open) return;
    function handle(e: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("mousedown", handle);
    return () => document.removeEventListener("mousedown", handle);
  }, [open]);

  if (isLoading) {
    // Reserve roughly the same width as the signed-out CTA pair so
    // the navbar doesn't jump on auth resolve.
    return <div className="h-8 w-32 rounded-md bg-bg-elevated/40 animate-pulse" />;
  }

  if (!user) {
    return (
      <div className="flex items-center gap-2">
        <Link
          href="/login"
          className="rounded-lg border border-border bg-transparent px-3 py-1.5 text-sm font-medium text-foreground hover:bg-bg-hover transition-colors"
        >
          Log in
        </Link>
        <Link
          href={signupHref()}
          className="rounded-lg bg-accent px-3 py-1.5 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          Sign up
        </Link>
      </div>
    );
  }

  const firstName = (user as { first_name?: string }).first_name || "";
  const lastName = (user as { last_name?: string }).last_name || "";
  const email = (user as { email?: string }).email || "";
  const fullName =
    [firstName, lastName].filter(Boolean).join(" ") || email || "Account";
  const initials =
    ((firstName[0] || "") + (lastName[0] || "")).toUpperCase() ||
    email.slice(0, 2).toUpperCase() ||
    "U";

  return (
    <div ref={rootRef} className="relative">
      {/* grit:web-org-switcher */}
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex items-center gap-2 rounded-lg border border-border bg-bg-elevated/60 px-2 py-1.5 text-sm text-foreground hover:bg-bg-hover transition-colors"
      >
        <span className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-accent/15 text-accent-text text-xs font-semibold">
          {initials}
        </span>
        <span className="hidden sm:inline max-w-[100px] truncate">{fullName}</span>
        <ChevronDown className="h-3.5 w-3.5 text-text-muted" />
      </button>

      {open && (
        <div className="absolute right-0 top-full z-50 mt-1 w-56 rounded-lg border border-border bg-bg-elevated shadow-lg">
          <div className="border-b border-border px-3 py-2.5">
            <p className="truncate text-sm font-medium text-foreground">{fullName}</p>
            {email && (
              <p className="truncate text-xs text-text-muted">{email}</p>
            )}
          </div>
          <div className="p-1">
            <Link
              href="/account"
              onClick={() => setOpen(false)}
              className="flex items-center gap-2 rounded-md px-2.5 py-2 text-sm text-foreground hover:bg-bg-hover transition-colors"
            >
              <UserIcon className="h-3.5 w-3.5 text-text-muted" />
              Account
            </Link>
            <button
              type="button"
              onClick={() => {
                setOpen(false);
                logout.mutate();
              }}
              className="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-sm text-foreground hover:bg-bg-hover transition-colors"
            >
              <LogOut className="h-3.5 w-3.5 text-text-muted" />
              Sign out
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
`
}

func webSessionLib(opts Options) string {
	return `// A non-HttpOnly marker cookie set on the WEB origin (e.g.
// localhost:3000) after a successful login or registration through the
// web app's own auth flow.
//
// The project is in the name because cookies ignore the port: a marker
// written by another Grit project on this machine arrives at this origin
// too, and proxy.ts reads it before any JavaScript runs. Unscoped, the last
// project you ran decided whether this one thought you were signed in.
//
// Why a separate cookie when the API already sets grit_access on
// the API origin? Because the API origin (localhost:8080) is shared
// between the admin and web apps -- the browser attaches grit_access
// to every cross-origin call to the API from either app. Without
// this marker, an admin who's logged in via apps/admin can hit any
// "protected" page in apps/web (the API call succeeds, useMe()
// returns the admin user, ProtectedWebRoute is happy). That's a
// real surprise vs the user's expectation that web-side auth and
// admin-side auth are independent.
//
// The marker fixes this without weakening the actual session
// security:
//   - Middleware checks for grit_web_session at the edge. No
//     marker on the web origin -> redirect to /login. Admins
//     who never signed in through the web app don't have it.
//   - The marker is forgeable from devtools (any client cookie is),
//     but useMe() still calls the API which validates the real
//     grit_access JWT. Forging the marker without a valid session
//     only gets you past the marker check; the API still 401s.
//
// SameSite=Lax + Path=/ matches the rest of the web app cookies and
// stays attached on top-level navigations from links.

// Exported so proxy.ts can read the gate's cookie from here rather than
// spelling it out a second time. It used to be module-private, which is
// exactly why the gate held its own copy of the string.
export const WEB_SESSION_COOKIE = "` + SessionCookieName(opts.ProjectName, "web") + `";

// The name this marker had before it carried the project.//
// The unscoped name is still written beside the scoped one, and that is
// deliberate. An upgrade refreshes this file and the gate separately, and the
// gate is refused if the reader has edited it. Writing only the scoped name
// would then leave a gate reading a cookie nothing sets, which locks everybody
// out of the panel: the one failure here that a reader cannot work around.
// Writing both means either gate opens. It costs a second marker with no
// secret in it, and it can be deleted once no project is running the old gate.
const LEGACY_WEB_SESSION_COOKIE = "grit_web_session";
const MAX_AGE_SECONDS = 7 * 24 * 60 * 60; // 7 days, matches refresh window

export function setWebSessionMarker(): void {
  if (typeof document === "undefined") return;
  for (const name of [WEB_SESSION_COOKIE, LEGACY_WEB_SESSION_COOKIE]) {
    document.cookie = name + "=1; Path=/; Max-Age=" + MAX_AGE_SECONDS + "; SameSite=Lax";
  }
}

export function clearWebSessionMarker(): void {
  if (typeof document === "undefined") return;
  for (const name of [WEB_SESSION_COOKIE, LEGACY_WEB_SESSION_COOKIE]) {
    document.cookie = name + "=; Path=/; Max-Age=0; SameSite=Lax";
  }
}

export function hasWebSessionMarker(): boolean {
  if (typeof document === "undefined") return false;
  return document.cookie.split("; ").some((c) => c.startsWith(WEB_SESSION_COOKIE + "="));
}
`
}
