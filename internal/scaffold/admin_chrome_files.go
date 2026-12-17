package scaffold

import "strings"

// v3.29 chrome components for the admin dashboard.
//
//   components/chrome/DarkModeToggle.tsx — localStorage-backed two-mode toggle
//   components/chrome/PageHeader.tsx     — title/subtitle/search/actions
//   components/chrome/UserMenu.tsx       — avatar + dropdown (activity/settings/billing/logout)
//   components/chrome/NotificationBell.tsx — bell + unread badge stub (full system in
//                                            the notifications bundle)
//   components/chrome/CollapsibleSidebar.tsx — top-mounted collapse + 2 logos
//
// These render inside the (dashboard) layout. Pages import PageHeader at
// the top of their JSX to get a consistent header strip with chrome
// affordances pre-wired.

// adminDarkModeToggleComponent — robust light/dark switcher. v3.31 makes
// the toggle defensive by writing THREE signals on every flip:
//  1. <html data-theme-mode="dark">  — our CSS variable cascade
//  2. <html class="dark">            — Tailwind's darkMode: "class" hook
//  3. <html style="color-scheme: dark"> — browser chrome (scrollbars, native inputs)
//
// Any one of these is sufficient to repaint the dashboard; carrying all
// three means the toggle still works when one path breaks (e.g. a custom
// CSS file forgets to consume data-theme-mode).
func adminDarkModeToggleComponent() string {
	return `"use client";

import { useEffect, useState } from "react";
import { Moon, Sun } from "@/lib/icons";

type Mode = "light" | "dark";

// applyMode writes every signal a downstream consumer might key off so
// the visual swap happens regardless of which mechanism a stylesheet is
// using. Idempotent — safe to call on every render.
function applyMode(mode: Mode) {
  const root = document.documentElement;
  root.setAttribute("data-theme-mode", mode);
  root.classList.toggle("dark", mode === "dark");
  root.style.colorScheme = mode;
}

/**
 * Two-mode light/dark toggle. Persists to localStorage("grit-theme-mode").
 *
 * The theme itself is NOT this component's job any more. A blocking script in
 * the layout applies it before the first paint, because this button lives in
 * the dashboard chrome, which mounts only after /auth/me answers: a dark
 * dashboard used to paint light first on every single load. All the button does
 * now is read what the script decided and flip it.
 *
 * The button stays mounted in SSR (initial render returns the light icon) to
 * avoid a layout jump; the icon settles after hydration.
 */
export function DarkModeToggle({ className = "" }: { className?: string }) {
  const [mode, setMode] = useState<Mode>("light");
  const [hydrated, setHydrated] = useState(false);

  useEffect(() => {
    // The layout script already wrote data-theme-mode. Read it rather than
    // deciding again: two places deciding is how they disagree.
    const applied = document.documentElement.getAttribute("data-theme-mode");
    if (applied === "dark" || applied === "light") {
      setMode(applied);
      setHydrated(true);
      return;
    }
    // Fallback for a host document that carries no theme script (a panel
    // mounted inside an app Grit did not write the shell for). Same decision
    // the script makes, just late enough to flash.
    const stored = window.localStorage.getItem("grit-theme-mode") as Mode | null;
    const osDark = window.matchMedia
      && window.matchMedia("(prefers-color-scheme: dark)").matches;
    const initial: Mode = stored === "dark" || stored === "light" ? stored : (osDark ? "dark" : "light");
    setMode(initial);
    applyMode(initial);
    setHydrated(true);
  }, []);

  const flip = () => {
    const next: Mode = mode === "dark" ? "light" : "dark";
    setMode(next);
    applyMode(next);
    try {
      window.localStorage.setItem("grit-theme-mode", next);
    } catch {
      // Private browsing / storage quota — the in-memory mode still flips,
      // it just won't survive a reload. Non-fatal.
    }
  };

  return (
    <button
      type="button"
      onClick={flip}
      aria-label={mode === "dark" ? "Switch to light mode" : "Switch to dark mode"}
      aria-pressed={mode === "dark"}
      suppressHydrationWarning
      className={"inline-flex h-9 w-9 pointer-coarse:h-11 pointer-coarse:w-11 items-center justify-center rounded-lg border border-border bg-bg-elevated text-text-secondary transition-grit hover:bg-bg-hover " + className}
    >
      {hydrated && mode === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
    </button>
  );
}
`
}

// adminUserMenuComponent — avatar + dropdown with name, email, activity,
// settings, billing, logout. Built off the existing useMe + useLogout
// hooks from v3.27 so it slots into both new and upgraded apps.
func adminUserMenuComponent() string {
	return `"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useMe, useLogout } from "@/hooks/use-auth";
import { Activity, User as UserIcon, LogOut, ShieldCheck } from "@/lib/icons";

/**
 * Avatar button + dropdown. Click outside to close. Click items to
 * navigate (Link) or perform an action (Logout). The dropdown links
 * default to routes Grit ships — change the hrefs to fit your app.
 */
export function UserMenu() {
  const { data: user } = useMe();
  const { mutate: logout } = useLogout();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [open]);

  if (!user) return null;

  const initials = ((user.first_name?.[0] || "") + (user.last_name?.[0] || "")).toUpperCase() || "U";
  const fullName = [user.first_name, user.last_name].filter(Boolean).join(" ") || "User";

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label="Open user menu"
        className="h-9 w-9 overflow-hidden rounded-full ring-2 ring-accent/40 hover:ring-accent transition-colors bg-bg-elevated"
      >
        {user.avatar ? (
          <img src={user.avatar} alt={fullName} width={36} height={36} decoding="async" className="h-full w-full object-cover" />
        ) : (
          <span className="flex h-full w-full items-center justify-center text-sm font-semibold text-foreground">
            {initials}
          </span>
        )}
      </button>

      {open && (
        <div className="absolute right-0 z-50 mt-2 w-64 overflow-hidden rounded-xl border border-border bg-bg-elevated shadow-xl">
          <div className="border-b border-border px-4 py-3">
            <p className="text-sm font-semibold text-foreground truncate">{fullName}</p>
            <p className="text-xs text-text-muted truncate">{user.email}</p>
          </div>
          <nav className="py-1 text-sm">
            <Link
              href="/system/activity"
              onClick={() => setOpen(false)}
              className="flex items-center gap-3 px-4 py-2.5 text-text-secondary hover:bg-bg-hover hover:text-foreground"
            >
              <Activity className="h-4 w-4" />
              User Activity
            </Link>
            <Link
              href="/account"
              onClick={() => setOpen(false)}
              className="flex items-center gap-3 px-4 py-2.5 text-text-secondary hover:bg-bg-hover hover:text-foreground"
            >
              <UserIcon className="h-4 w-4" />
              Profile
            </Link>
            <Link
              href="/account#security"
              onClick={() => setOpen(false)}
              className="flex items-center gap-3 px-4 py-2.5 text-text-secondary hover:bg-bg-hover hover:text-foreground"
            >
              <ShieldCheck className="h-4 w-4" />
              Security
            </Link>
            <button
              type="button"
              onClick={() => { setOpen(false); logout(); }}
              className="flex w-full items-center gap-3 px-4 py-2.5 text-left text-text-secondary hover:bg-bg-hover hover:text-foreground"
            >
              <LogOut className="h-4 w-4" />
              Log out
            </button>
          </nav>
        </div>
      )}
    </div>
  );
}
`
}

// adminUseNotifications emits hooks/use-notifications.ts: the one query for the
// notification list, which the bell, the dashboard's tile and the
// notifications page all read.
func adminUseNotifications() string {
	return `import { useQuery } from "@tanstack/react-query";
import type { Notification as NotificationRow } from "@repo/shared/types";
import { apiClient } from "@/lib/api-client";

// The row is the model's, from grit sync, with the two strings that are really
// enums narrowed so the bell can switch on them.
export type Notification = Omit<NotificationRow, "source" | "severity"> & {
  source: "sentinel" | "pulse" | "system";
  severity: "critical" | "high" | "medium" | "low" | "info";
};

export interface NotificationList {
  data: Notification[];
  unread: number;
}

// One key for the notification list wherever it is read. The bell and the
// dashboard's tile used to ask under keys of their own, so the dashboard
// polled the same URL twice a minute, and marking one read in the bell left
// the tile's count where it was.
export const notificationKeys = {
  all: ["notifications"] as const,
  list: () => ["notifications", "list"] as const,
};

// useNotificationList polls the list once a minute. Pass select to read a part
// of it, such as the unread count, without a request of its own.
export function useNotificationList<TSelected = NotificationList>(
  select?: (list: NotificationList) => TSelected,
) {
  return useQuery<NotificationList, Error, TSelected>({
    queryKey: notificationKeys.list(),
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<NotificationList>("/api/notifications");
        return data;
      } catch {
        // The bell is on every page, and a notifications outage should not
        // break any of them.
        return { data: [], unread: 0 };
      }
    },
    select,
    refetchInterval: 60_000,
    retry: false,
    staleTime: 30_000,
  });
}
`
}

// adminNotificationBellComponent — full bell + dropdown. Polls the
// existing GET /api/notifications (returns {data, unread}) every 60s so
// the count and the list stay aligned with one request. Opens a panel
// with the most recent notifications + mark-read affordances.
func adminNotificationBellComponent() string {
	return `"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Bell, Check, AlertCircle, AlertTriangle, Activity } from "@/lib/icons";
import { safeHref } from "@/lib/safe-href";
import { apiClient } from "@/lib/api-client";
import { notificationKeys, useNotificationList, type Notification } from "@/hooks/use-notifications";

const severityColor: Record<Notification["severity"], string> = {
  critical: "text-danger",
  high: "text-warning",
  medium: "text-info",
  low: "text-text-secondary",
  info: "text-text-secondary",
};

const sourceIcon: Record<Notification["source"], typeof AlertCircle> = {
  sentinel: AlertTriangle,
  pulse: Activity,
  system: AlertCircle,
};

/**
 * Bell + dropdown. The bell badge polls /api/notifications every 60s for
 * fresh data. Opening the dropdown reveals the most recent items with a
 * mark-read button per row + a mark-all-read footer. Clicking a row
 * navigates to the linked surface (Sentinel finding, Pulse trace, etc.).
 */
export function NotificationBell() {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const queryClient = useQueryClient();

  const { data } = useNotificationList();

  const markRead = useMutation({
    mutationFn: async (id: string) => apiClient.post("/api/notifications/" + id + "/read"),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: notificationKeys.all }),
  });

  const markAllRead = useMutation({
    mutationFn: async () => apiClient.post("/api/notifications/read-all"),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: notificationKeys.all }),
  });

  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [open]);

  const unread = data?.unread || 0;
  const items = data?.data || [];

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label={"Notifications" + (unread > 0 ? " (" + unread + " unread)" : "")}
        className="relative inline-flex h-9 w-9 pointer-coarse:h-11 pointer-coarse:w-11 items-center justify-center rounded-lg border border-border bg-bg-elevated text-text-secondary transition-grit hover:bg-bg-hover"
      >
        <Bell className="h-4 w-4" />
        {unread > 0 && (
          <span className="absolute -top-1 -right-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-danger px-1 text-[10px] font-semibold text-white">
            {unread > 99 ? "99+" : unread}
          </span>
        )}
      </button>

      {open && (
        <div className="absolute right-0 z-50 mt-2 w-96 max-w-[calc(100vw-2rem)] overflow-hidden rounded-xl border border-border bg-bg-elevated shadow-xl">
          <header className="flex items-center justify-between border-b border-border px-4 py-3">
            <h3 className="text-sm font-semibold text-foreground">Notifications</h3>
            {unread > 0 && (
              <button
                type="button"
                onClick={() => markAllRead.mutate()}
                disabled={markAllRead.isPending}
                className="text-xs font-medium text-accent-text hover:text-accent-text-hover disabled:opacity-50"
              >
                Mark all read
              </button>
            )}
          </header>

          <div className="max-h-96 overflow-y-auto">
            {items.length === 0 ? (
              <p className="px-4 py-8 text-center text-sm text-text-muted">
                You're all caught up
              </p>
            ) : (
              <ul className="divide-y divide-border">
                {items.map((n) => {
                  const Icon = sourceIcon[n.source] || AlertCircle;
                  const unreadRow = !n.read_at;
                  return (
                    <li key={n.id} className={unreadRow ? "bg-bg-secondary/50" : ""}>
                      <div className="flex gap-3 px-4 py-3">
                        <Icon className={"mt-0.5 h-4 w-4 shrink-0 " + severityColor[n.severity]} />
                        <div className="min-w-0 flex-1">
                          <Link
                            href={safeHref(n.link)}
                            onClick={() => { setOpen(false); if (unreadRow) markRead.mutate(n.id); }}
                            className="block"
                          >
                            <p className="text-sm font-medium text-foreground truncate">
                              {n.title}
                              {n.count > 1 && (
                                <span className="ml-1 text-xs text-text-muted">×{n.count}</span>
                              )}
                            </p>
                            {n.body && (
                              <p className="mt-0.5 text-xs text-text-secondary line-clamp-2">{n.body}</p>
                            )}
                            <p className="mt-1 text-[10px] uppercase tracking-wide text-text-muted">
                              {n.source} · {new Date(n.created_at).toLocaleString()}
                            </p>
                          </Link>
                        </div>
                        {unreadRow && (
                          <button
                            type="button"
                            onClick={() => markRead.mutate(n.id)}
                            aria-label="Mark read"
                            className="shrink-0 rounded p-1 text-text-muted hover:bg-bg-hover hover:text-foreground"
                          >
                            <Check className="h-3.5 w-3.5" />
                          </button>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>

          <footer className="border-t border-border px-4 py-2 text-center">
            <Link
              href="/system/notifications"
              onClick={() => setOpen(false)}
              className="inline-flex min-h-[24px] items-center text-xs font-medium text-accent-text hover:text-accent-text-hover"
            >
              View all notifications
            </Link>
          </footer>
        </div>
      )}
    </div>
  );
}
`
}

// adminPageHeaderComponent — every dashboard page imports <PageHeader> and
// drops it at the top of its JSX. Title + subtitle live on the left; a
// search box centres; refresh / dark / + / bell / user menu sit on the
// right. Custom action buttons can be passed via the actions prop.
func adminPageHeaderComponent() string {
	return `"use client";

import type { ReactNode } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Search, ArrowLeft } from "@/lib/icons";
import { StatCards, type StatCard, type StatFilter } from "./StatCards";
import { inputClasses } from "@/components/ui/input";

interface PageHeaderProps {
  /** Page title. Required. */
  title: string;
  /** Optional short description shown under the title. */
  subtitle?: string;
  /** When set, renders a search input centred between title and actions. */
  searchPlaceholder?: string;
  /** Search value (controlled). */
  searchValue?: string;
  /** Search change handler. */
  onSearchChange?: (value: string) => void;
  /**
   * This page's actions, right-aligned beside the title.
   *
   * Exactly one of them should be the primary button. Refresh, theme and
   * notifications are not passed here: they apply to the whole panel and live
   * in the TopBar.
   */
  actions?: ReactNode;
  /** Override the auto-derived back link. Pass null to suppress it entirely. */
  backHref?: string | null;
  /** Label for the back link. Defaults to "Back to System Hub". */
  backLabel?: string;
  /** Stat cards shown under the header, e.g. a resource page's totals. */
  stats?: StatCard[];
  /**
   * Given, a card that stands for a subset becomes a button and this is
   * called with what it counted. Left out, every card stays a plain div.
   */
  onStatFilter?: (filter: StatFilter) => void;
  /** Whether the table is currently narrowed to that card. */
  isStatFilterActive?: (filter: StatFilter) => boolean;
  /**
   * The collapsible insights panel, under the cards.
   *
   * A slot rather than a prop of its own, because the panel needs the page's
   * filters and the header has no business knowing what those are.
   */
  insights?: ReactNode;
}

/**
 * Standard dashboard page header. Sticks the title + subtitle on the
 * left, an optional search input in the middle, and the right-hand chrome
 * (refresh / dark toggle / custom actions / bell / user menu) on the
 * right. Layout collapses cleanly on mobile by stacking and hiding the
 * search label.
 */
export function PageHeader({
  title,
  subtitle,
  searchPlaceholder,
  searchValue,
  onSearchChange,
  actions,
  backHref,
  backLabel,
  stats,
  onStatFilter,
  isStatFilterActive,
  insights,
}: PageHeaderProps) {
  const pathname = usePathname();

  // Every operational surface lives under the System Hub, but each page is
  // its own route with no shared layout — so a sub-page would otherwise be a
  // dead end. Derive the back link from the path: any /system/* or
  // /settings/* page (but not the hub itself) gets "Back to System Hub"
  // automatically, including pages added later by plugins. Pass backHref to
  // point somewhere else, or backHref={null} to suppress it.
  const autoBack =
    pathname !== "/system" && (pathname.startsWith("/system/") || pathname.startsWith("/settings"));
  const backTo =
    backHref === null
      ? null
      : backHref
        ? { href: backHref, label: backLabel ?? "Back" }
        : autoBack
          ? { href: "/system", label: backLabel ?? "Back to System Hub" }
          : null;

  return (
    <>
    {/* The page's own title block, in the content flow.
        It used to be sticky chrome with its own background and border,
        carrying the theme toggle, the bell and the user menu. Those are
        panel-wide facts and they now live in the TopBar above, which is the
        sticky one. What is left here is what belongs to this page: where it
        sits, what it is called, what it is for, and its actions.

        Nothing reserves space for a floating menu button any more either:
        that button is inside the TopBar's own row. */}
    <header className="mb-6">
      <div className="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
        {/* Title block — min-w-0 + flex-shrink lets the title wrap
            cleanly when long subtitles share the row with action chrome. */}
        <div className="min-w-0 md:flex-1">
          {backTo && (
            <Link
              href={backTo.href}
              className="mb-1.5 inline-flex items-center gap-1.5 text-xs font-medium text-text-muted transition-colors hover:text-accent"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              {backTo.label}
            </Link>
          )}
          <h1 className="truncate text-[28px] font-semibold leading-tight tracking-[-0.03em] text-foreground">
            {title}
          </h1>
          {subtitle && (
            <p className="mt-1.5 max-w-[70ch] text-sm text-text-secondary">{subtitle}</p>
          )}
        </div>

        {/* Search */}
        {searchPlaceholder && (
          <div className="relative w-full md:max-w-xs md:flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted" />
            <input
              type="search"
              value={searchValue ?? ""}
              onChange={(e) => onSearchChange?.(e.target.value)}
              placeholder={searchPlaceholder}
              className={inputClasses({ className: "pl-9 pr-3" })}
            />
          </div>
        )}

        {/* The page's actions, and only the page's actions.
            shrink-0 and whitespace-nowrap so a label like "Open full Pulse"
            does not wrap mid-word when it shares the row with a title. */}
        {actions && (
          // data-page-actions marks the page's own action slot. The sheen on
          // a primary button is scoped to it in globals.css, because the
          // standard allows one per screen and this is the one: the panel's
          // rule is already one primary action per page and it lives here.
          // Without the scope, the account page lit six buttons at once.
          <div
            data-page-actions=""
            className="flex shrink-0 items-center justify-end gap-2 whitespace-nowrap"
          >
            {actions}
          </div>
        )}
      </div>
    </header>
    {/* The cards are content, not chrome: they scroll away under the header. */}
    {stats && stats.length > 0 && (
      <StatCards stats={stats} onFilter={onStatFilter} isFilterActive={isStatFilterActive} />
    )}
    {insights}
    </>
  );
}
`
}

// adminCollapsibleSidebarComponent — refactored sidebar with two-logo
// brand area and a top-mounted collapse chevron. Replaces the old sidebar
// that put the chevron in the navbar middle. Collapsed state shrinks to
// icon-only nav rail.
func adminCollapsibleSidebarComponent(opts Options) string {
	// {{GRIT_VERSION}} is substituted at scaffold time so the sidebar
	// footer truthfully reports the CLI version that generated the app —
	// helps when an upgrade later changes the scaffold and a user is
	// figuring out which template they're running.
	body := `"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { resources } from "@/resources";
// grit:nav:imports
import { brand } from "@repo/shared/brand";
import { useLogout } from "@/hooks/use-auth";
import { usePermissions } from "@/hooks/use-permissions";
import { useT } from "@/lib/i18n";
import { openCommandPalette } from "@/components/chrome/CommandPalette";
import {
  getIcon,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Search,
  LayoutDashboard,
  LayoutGrid,
  Activity,
  MessageSquare,
  Bell,
  Settings,
  TrendingUp,
  Shield,
  ShieldCheck,
  HardDrive,
  UserCircle,
  UserCheck,
  Webhook,
  User as UserIcon,
  LogOut,
} from "@/lib/icons";
import type { User } from "@repo/shared/types";

// GRIT_CLI_VERSION is the scaffold version that generated this file.
// Surfaced in the sidebar footer so the user can quickly see what Grit
// release their dashboard was built from. Update by re-scaffolding or
// hand-bumping if you carry framework patches locally.
const GRIT_CLI_VERSION = "v{{GRIT_VERSION}}";

// Which deployment this panel is pointing at, under the app name.
//
// Two tabs of the same admin look identical, and the fact worth knowing
// before you press a destructive button is which database is behind it.
//
// Derived from the API URL rather than from an environment variable somebody
// has to remember to set: a label that is configured separately from the
// thing it describes is a label that will one day say "staging" on top of
// production. NEXT_PUBLIC_APP_ENV overrides it when a deployment wants its
// own word.
const ENVIRONMENT_LABEL = (() => {
  const explicit = process.env.NEXT_PUBLIC_APP_ENV;
  if (explicit) return explicit;
  try {
    const host = new URL(process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080").hostname;
    if (host === "localhost" || host === "127.0.0.1" || host === "::1") return "local";
    return host;
  } catch {
    return "local";
  }
})();

// Internal nav block — pages that exist for every Grit app regardless of
// which resources were generated. Kept out of the resources registry so
// developers don't accidentally remove them when editing resources.ts.
// NavEntry describes a plugin-injectable System link. As of v3.102.0 the
// built-in operational surfaces (Health, Performance, Security, Roles, …) no
// longer live in the rail — they're grouped into tabs inside the System Hub
// (/system). SYSTEM_NAV therefore holds ONLY what Grit plugins inject
// (Webhooks, Impersonate, …); the hub reads it and lists those under an
// "Extensions" tab. Exported so the hub can import it.
export type NavEntry = {
  href: string;
  label: string;
  iconKey: string;
  adminOnly: boolean;
  /** Permission required to see this item, e.g. "roles.view". Optional. */
  requires?: string;
  /** Optional module this item belongs to; hidden when that module is off. */
  module?: string;
};

// Plugins inject their System link here (see internal/plugin/*.go — they anchor
// on the injection marker below). Empty by default. That marker MUST stay
// inside this array literal, or "grit plugin add" can't wire its nav link.
export const SYSTEM_NAV: readonly NavEntry[] = [
  // grit:nav:system
] as const;` + contentNavDeclaration + `

// The system pages that earn a place in the rail.
//
// Four, not thirty. The test is whether somebody opens it while working rather
// than while configuring: Operations when something feels slow, Security when
// something looks wrong, Backups before anything irreversible, and Account
// because it is where your own password and sessions are. Everything else is
// one click further on, in the hub.
const SYSTEM_GROUP = "__system";

const SYSTEM_LINKS: ReadonlyArray<{
  href: string;
  label: string;
  i18nKey: string;
  icon: React.ReactNode;
}> = [
  { href: "/system/performance", label: "Operations", i18nKey: "nav.operations", icon: <TrendingUp className="h-5 w-5" /> },
  { href: "/system/security", label: "Security", i18nKey: "nav.security", icon: <ShieldCheck className="h-5 w-5" /> },
  { href: "/system/backups", label: "Backups", i18nKey: "nav.backups", icon: <HardDrive className="h-5 w-5" /> },
  { href: "/account", label: "Account", i18nKey: "nav.account", icon: <UserCircle className="h-5 w-5" /> },
];

// Icon lookup for plugin-injected SYSTEM_NAV entries, keyed by iconKey.
// Exported so the System Hub's Extensions tab renders the same icons. Keep
// every entry even if the default (empty) nav doesn't use it: plugins
// reference these keys, and listing them keeps the icon imports live.
export const INTERNAL_ICON: Record<string, React.ReactNode> = {
  Activity: <Activity className="h-5 w-5" />,
  ActivityIcon: <Activity className="h-5 w-5" />,
  MessageSquare: <MessageSquare className="h-5 w-5" />,
  Bell: <Bell className="h-5 w-5" />,
  Settings: <Settings className="h-5 w-5" />,
  TrendingUp: <TrendingUp className="h-5 w-5" />,
  Shield: <Shield className="h-5 w-5" />,
  ShieldCheck: <ShieldCheck className="h-5 w-5" />,
  UserCheck: <UserCheck className="h-5 w-5" />,
  LayoutGrid: <LayoutGrid className="h-5 w-5" />,
  Webhook: <Webhook className="h-5 w-5" />,
};

interface SidebarProps {
  user: User;
  collapsed: boolean;
  onToggleCollapsed: () => void;
  mobileOpen: boolean;
  onMobileClose: () => void;
}

/**
 * Collapsible left sidebar. Three vertical zones:
 *
 *   ┌──────────────────────┐
 *   │  [logo]      [<]     │  ← brand + collapse chevron (fixed)
 *   ├──────────────────────┤
 *   │  > Dashboard         │
 *   │  > Resource A        │  ← scrollable nav (overflow-y-auto)
 *   │  > Internal section  │
 *   │  ...                 │
 *   ├──────────────────────┤
 *   │  [avatar] Name +     │  ← rich user menu + version (sticky bottom)
 *   │           email      │
 *   └──────────────────────┘
 */
export function CollapsibleSidebar({
  user,
  collapsed,
  onToggleCollapsed,
  mobileOpen,
  onMobileClose,
}: SidebarProps) {
  const pathname = usePathname();

  // The key cap on the search button.
  //
  // Decided after mount, not during render: the server has no platform to
  // read, so rendering the Mac label on the server and the Windows one in the
  // browser is a hydration mismatch React discards the whole subtree over.
  // Ctrl is the default because it is right everywhere except one platform.
  const [shortcutLabel, setShortcutLabel] = useState("Ctrl K");
  useEffect(() => {
    if (/Mac|iPhone|iPad|iPod/.test(navigator.userAgent)) setShortcutLabel("⌘K");
  }, []);

  // A group is open when the reader said so, and otherwise when it holds the
  // page being shown. Worked out during render: copying it into state from an
  // effect rendered the sidebar twice per navigation, and compared the path
  // with "/" + slug, which no resource page matches, so a group never opened.
  const [manualGroups, setManualGroups] = useState<Record<string, boolean>>({});
  const activeGroup = resources.find(
    (r) => r.group && pathname.startsWith("/resources/" + r.slug)
  )?.group;
  // A resource group opens when you are inside it. The system group opens by
  // default, because the four links in it were promoted out of the hub to save
  // a click and a collapsed group gives that click straight back.
  const isGroupOpen = (key: string) =>
    manualGroups[key] ?? (key === SYSTEM_GROUP || key === activeGroup);

  const isAdmin = user.role === "ADMIN" || user.role === "EDITOR";
  const toggle = (key: string) => setManualGroups((p) => ({ ...p, [key]: !isGroupOpen(key) }));

  const { can, isLoading: permsLoading } = usePermissions();
  const t = useT();

  // The System Hub fronts operations pages that each need a permission. Shown
  // to an ADMIN, or to anyone holding one of them: by role name alone it put an
  // EDITOR in front of pages the API then refused.
  const showSystem =
    user.role === "ADMIN" ||
    (!permsLoading &&
      ["system.view", "jobs.view", "backups.view", "audit.view", "roles.view"].some((p) => can(p)));

  // Permission gating, on top of the adminOnly check.
  //
  // Only applied once permissions have loaded: can() fails closed while the
  // request is in flight, so filtering during load would briefly blank items an
  // admin is entitled to. This is a UX layer either way — every route is
  // enforced server-side.
  //
  // Every generated resource registers a "<slug>.view" permission (feature key
  // == slug), so a user who was granted, say, only Categories and Products sees
  // exactly those two in the nav — not the whole catalog. Super-admins short-
  // circuit inside can(), so they still see everything.
  const visibleResources = resources.filter(
    (r) => !r.hidden && (!r.adminOnly || isAdmin) && (permsLoading || can(r.slug + ".view"))
  );

  const groups: Record<string, typeof resources> = { _root: [] };
  for (const r of visibleResources) {
    const key = r.group || "_root";
    if (!groups[key]) groups[key] = [];
    groups[key].push(r);
  }` + contentNavFilter + `

  return (
    <>
      {mobileOpen && (
        <div
          className="fixed inset-0 z-30 bg-black/50 md:hidden"
          onClick={onMobileClose}
        />
      )}

      <aside
        className={
          "fixed top-0 left-0 z-40 flex h-screen flex-col border-r border-border bg-bg-secondary transition-grit duration-200 " +
          (collapsed ? "w-16 " : "w-64 ") +
          (mobileOpen ? "translate-x-0 " : "-translate-x-full md:translate-x-0 ")
        }
      >
        {/* Brand row — fixed at top.
            The second line is the environment. An admin panel in one tab looks
            exactly like the same panel in another, and the one fact that
            matters before you press a destructive button is which deployment
            you are pointing at. Mono, because it is a machine value. */}
        <div className="relative flex h-16 items-center border-b border-border px-3 shrink-0">
          <Link href="/dashboard" className="flex flex-1 items-center gap-2.5 overflow-hidden">
            <BrandMark collapsed={collapsed} />
            {!collapsed && (
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[15px] font-semibold leading-tight text-foreground">
                  {brand.name}
                </span>
                <span className="block truncate font-mono text-[11px] leading-tight text-text-muted">
                  {ENVIRONMENT_LABEL}
                </span>
              </span>
            )}
          </Link>

          {/* Inside the brand row, not hanging off the sidebar's edge.
              It used to be a floating circle at -right-3, which put half of it
              outside the sidebar. That was invisible against an empty page
              background and became clutter the moment a top bar appeared
              underneath it: a control that belongs to the sidebar, drawn on
              top of the bar that belongs to the page. */}
          <button
            type="button"
            onClick={onToggleCollapsed}
            aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
            className={
              "hidden h-7 w-7 shrink-0 items-center justify-center rounded-md text-text-muted transition-grit hover:bg-bg-hover hover:text-foreground md:inline-flex " +
              (collapsed ? "absolute inset-x-0 bottom-1 mx-auto" : "")
            }
          >
            {collapsed ? <ChevronRight className="h-4 w-4" /> : <ChevronLeft className="h-4 w-4" />}
          </button>
        </div>

        {/* Nav — scrollable middle zone. flex-1 + min-h-0 makes it scroll
            instead of pushing the footer off-screen when there are many
            items. Custom scrollbar styles keep the rail subtle. */}
        {/* Search. A button, not an input: it opens the command palette, and an
            input that does not take typing is a lie about what will happen.
            The key cap says how to reach it without the mouse. */}
        {!collapsed && (
          <div className="px-2 pt-3">
            <button
              type="button"
              onClick={() => {
                onMobileClose();
                openCommandPalette();
              }}
              className="flex w-full items-center gap-2 rounded-md border border-border bg-bg-tertiary px-2.5 py-2 text-sm text-text-muted transition-grit hover:border-border-strong hover:text-text-secondary"
            >
              <Search className="h-4 w-4 shrink-0" />
              <span className="flex-1 text-left">{t("nav.search", "Search or jump to…")}</span>
              <kbd className="shrink-0 rounded border border-border bg-bg-elevated px-1.5 py-0.5 font-mono text-[10px] text-text-muted">
                {shortcutLabel}
              </kbd>
            </button>
          </div>
        )}

        <nav className="flex-1 min-h-0 space-y-1 overflow-y-auto px-2 py-3 [scrollbar-width:thin] [scrollbar-color:var(--border)_transparent]">
          <SidebarLink
            href="/dashboard"
            icon={<LayoutDashboard className="h-5 w-5" />}
            label={t("nav.dashboard", "Dashboard")}
            active={pathname === "/dashboard"}
            collapsed={collapsed}
            onClick={onMobileClose}
          />

          {/* The resources, under a heading of their own so the system group
              below reads as a different kind of thing rather than more of the
              same list. Suppressed when there are none, because a heading over
              nothing is worse than no heading. A plugin-injected working
              surface counts toward "none": the heading has to appear for a
              project whose only Content entry came from a plugin. */}
          {!collapsed && (groups._root.length > 0 || visibleContentNav.length > 0) && (
            <p className="-mx-2 mt-3 border-t border-border px-4 pb-0.5 pt-3 text-xs font-semibold uppercase tracking-wider text-text-muted">
              {t("nav.content", "Content")}
            </p>
          )}

          {groups._root.map((r) => {
            const Icon = getIcon(r.icon);
            return (
              <SidebarLink
                key={r.slug}
                href={"/resources/" + r.slug}
                icon={<Icon className="h-5 w-5" />}
                label={t("resources." + r.slug + ".plural", r.label?.plural ?? r.name)}
                active={pathname.startsWith("/resources/" + r.slug)}
                collapsed={collapsed}
                onClick={onMobileClose}
              />
            );
          })}
` + contentNavRender + `
          {Object.entries(groups)
            .filter(([k]) => k !== "_root")
            .map(([groupName, items]) => (
              <div key={groupName} className={collapsed ? "pt-1" : "-mx-2 mt-3 border-t border-border px-2 pt-3"}>
                {!collapsed && (
                  <button
                    type="button"
                    onClick={() => toggle(groupName)}
                    className="flex w-full items-center justify-between rounded px-2 py-1.5 text-xs font-semibold uppercase tracking-wider text-text-muted hover:text-text-secondary"
                  >
                    <span>{groupName}</span>
                    <ChevronDown
                      className={
                        "h-3.5 w-3.5 transition-transform " +
                        (isGroupOpen(groupName) ? "rotate-0" : "-rotate-90")
                      }
                    />
                  </button>
                )}
                {(collapsed || isGroupOpen(groupName)) && items.map((r) => {
                  const Icon = getIcon(r.icon);
                  return (
                    <SidebarLink
                      key={r.slug}
                      href={"/resources/" + r.slug}
                      icon={<Icon className="h-5 w-5" />}
                      label={t("resources." + r.slug + ".plural", r.label?.plural ?? r.name)}
                      active={pathname.startsWith("/resources/" + r.slug)}
                      collapsed={collapsed}
                      onClick={onMobileClose}
                    />
                  );
                })}
              </div>
            ))}

          {/* System Hub — a single entry point for every operational surface
              (Health, Performance, Security, Roles, GDPR, Access Reviews, plus
              anything plugins add). They're grouped into tabs inside the hub at
              /system rather than crowding the rail. Admin-only, matching the
              surfaces it fronts. Highlights for /system/* and /settings/*. */}
          {/* System — the four surfaces that get opened daily, then the hub
              that fronts the other thirty. Promoting these is only affordable
              because the group header keeps them from reading as a flat list:
              before this, Operations was two clicks from anywhere. */}
          {showSystem && (
            <div className={collapsed ? "pt-2" : "-mx-2 mt-3 border-t border-border px-2 pt-3"}>
              {!collapsed && (
                <button
                  type="button"
                  onClick={() => toggle(SYSTEM_GROUP)}
                  aria-expanded={isGroupOpen(SYSTEM_GROUP)}
                  className="flex w-full items-center justify-between rounded px-2 py-1.5 text-xs font-semibold uppercase tracking-wider text-text-muted hover:text-text-secondary"
                >
                  <span>{t("nav.system", "System")}</span>
                  <ChevronDown
                    className={
                      "h-3.5 w-3.5 transition-transform " +
                      (isGroupOpen(SYSTEM_GROUP) ? "rotate-0" : "-rotate-90")
                    }
                  />
                </button>
              )}
              {(collapsed || isGroupOpen(SYSTEM_GROUP)) && (
                <>
                  {SYSTEM_LINKS.map((link) => (
                    <SidebarLink
                      key={link.href}
                      href={link.href}
                      icon={link.icon}
                      label={t(link.i18nKey, link.label)}
                      active={pathname.startsWith(link.href)}
                      collapsed={collapsed}
                      onClick={onMobileClose}
                    />
                  ))}
                  <SidebarLink
                    href="/system"
                    icon={<LayoutGrid className="h-5 w-5" />}
                    label={t("nav.systemHub", "System Hub")}
                    active={pathname === "/system" || pathname.startsWith("/settings")}
                    collapsed={collapsed}
                    onClick={onMobileClose}
                  />
                </>
              )}
            </div>
          )}
        </nav>

        {/* Footer — sticky bottom: rich user menu + grit version */}
        <SidebarUserMenu user={user} collapsed={collapsed} />
      </aside>
    </>
  );
}

// SidebarUserMenu — sits at the bottom of the sidebar. Click to pop a
// menu with profile / billing / activity / logout. When collapsed shows
// just the avatar + indicator dot. Mirrors the top-right UserMenu but
// renders with the user's name/email visible inline.
function SidebarUserMenu({ user, collapsed }: { user: User; collapsed: boolean }) {
  const { mutate: logout } = useLogout();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [open]);

  const initials = ((user.first_name?.[0] || "") + (user.last_name?.[0] || "")).toUpperCase() || "U";
  const fullName = [user.first_name, user.last_name].filter(Boolean).join(" ") || "User";

  return (
    <div ref={ref} className="relative border-t border-border shrink-0">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label="Open account menu"
        className={
          "flex w-full items-center gap-3 px-3 py-3 text-left transition-colors hover:bg-bg-hover " +
          (collapsed ? "justify-center" : "")
        }
      >
        <span
          className={
            "inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full overflow-hidden ring-2 ring-accent/30 bg-bg-elevated text-sm font-semibold text-foreground"
          }
        >
          {user.avatar ? (
            <img src={user.avatar} alt={fullName} width={36} height={36} decoding="async" className="h-full w-full object-cover" />
          ) : initials}
        </span>
        {!collapsed && (
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-semibold text-foreground">{fullName}</span>
            <span className="block truncate text-xs text-text-muted">{user.email}</span>
          </span>
        )}
        {!collapsed && (
          <ChevronDown className={"h-3.5 w-3.5 text-text-muted transition-transform " + (open ? "rotate-180" : "")} />
        )}
      </button>

      {open && (
        <div className="absolute bottom-full left-2 right-2 mb-2 overflow-hidden rounded-xl border border-border bg-bg-elevated shadow-xl">
          <div className="border-b border-border px-4 py-3">
            <p className="text-sm font-semibold text-foreground truncate">{fullName}</p>
            <p className="text-xs text-text-muted truncate">{user.email}</p>
          </div>
          <nav className="py-1 text-sm">
            <Link
              href="/system/activity"
              onClick={() => setOpen(false)}
              className="flex items-center gap-3 px-4 py-2.5 text-text-secondary hover:bg-bg-hover hover:text-foreground"
            >
              <Activity className="h-4 w-4" />
              User Activity
            </Link>
            <Link
              href="/account"
              onClick={() => setOpen(false)}
              className="flex items-center gap-3 px-4 py-2.5 text-text-secondary hover:bg-bg-hover hover:text-foreground"
            >
              <UserIcon className="h-4 w-4" />
              Profile
            </Link>
            <button
              type="button"
              onClick={() => { setOpen(false); logout(); }}
              className="flex w-full items-center gap-3 px-4 py-2.5 text-left text-text-secondary hover:bg-bg-hover hover:text-foreground"
            >
              <LogOut className="h-4 w-4" />
              Log out
            </button>
          </nav>
          {!collapsed && (
            <div className="border-t border-border px-4 py-2 text-center">
              <p className="text-[10px] uppercase tracking-wide text-text-muted">Grit {GRIT_CLI_VERSION}</p>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function BrandMark({ collapsed }: { collapsed: boolean }) {
  const src = collapsed ? (brand.logo.mark || brand.logo.image) : (brand.logo.image || brand.logo.mark);

  if (src) {
    return (
      <img
        src={src}
        alt={brand.name}
        height={32}
        decoding="async"
        className={collapsed ? "h-8 w-8 object-contain" : "h-8 w-auto object-contain"}
      />
    );
  }

  return (
    <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-accent text-accent-fg font-bold text-sm">
      {brand.logo.text}
    </span>
  );
}

interface LinkProps {
  href: string;
  icon: React.ReactNode;
  label: string;
  active: boolean;
  collapsed: boolean;
  onClick?: () => void;
  /** A count or a state, right-aligned. "2 off", "3". */
  badge?: string;
  /** Colours the badge when it is reporting a problem rather than a count. */
  badgeTone?: "neutral" | "warn" | "bad";
}

function SidebarLink({
  href,
  icon,
  label,
  active,
  collapsed,
  onClick,
  badge,
  badgeTone = "neutral",
}: LinkProps) {
  // The active item is a filled row with a bar on the sidebar's own edge.
  //
  // It was a tinted fill in the accent colour, which put the one saturated
  // thing on the screen on the item you are already looking at, and left the
  // label in accent text that reads as a link to somewhere else. A neutral
  // fill with full-strength text says "you are here" without competing, and
  // the bar is what you find when you glance at the rail.
  //
  // before:-left-2 reaches past the nav's px-2 to the sidebar edge, which is
  // where the eye tracks it. Inside the padding it reads as part of the
  // button and stops being a position marker.
  const bar =
    "before:absolute before:-left-2 before:top-1/2 before:h-5 before:w-[3px] " +
    "before:-translate-y-1/2 before:rounded-r-full before:bg-accent before:content-['']";

  const badgeClass =
    badgeTone === "bad"
      ? "bg-danger-soft text-danger-text"
      : badgeTone === "warn"
        ? "bg-warning-soft text-warning-text"
        : "bg-bg-hover text-text-muted";

  return (
    <Link
      href={href}
      onClick={onClick}
      aria-label={collapsed ? label : undefined}
      aria-current={active ? "page" : undefined}
      title={collapsed ? label : undefined}
      className={
        "relative flex items-center gap-3 rounded-md px-2.5 py-2 text-sm transition-grit " +
        (active
          ? "bg-bg-hover font-medium text-foreground " + bar
          : "font-normal text-text-secondary hover:bg-bg-hover hover:text-foreground")
      }
    >
      <span className="flex h-5 w-5 shrink-0 items-center justify-center">{icon}</span>
      {!collapsed && <span className="flex-1 truncate">{label}</span>}
      {!collapsed && badge && (
        <span
          className={
            "shrink-0 rounded px-1.5 py-0.5 font-mono text-[11px] leading-none " + badgeClass
          }
        >
          {badge}
        </span>
      )}
    </Link>
  );
}
`
	return strings.ReplaceAll(body, "{{GRIT_VERSION}}", opts.Version)
}

// adminSessionWatchdogComponent — silent session manager that warns the
// user before their JWT expires and gives them a chance to extend.
//
// Why: HttpOnly cookie JWTs expire silently. Without a warning the user
// loses unsaved form work the moment they click "save" 16 minutes after
// they last loaded the page. This component:
//   - Tracks last user activity (mouse / keyboard / touch).
//   - At IDLE_WARN_MS of inactivity (default 14:30), opens a modal with
//     a 30-second countdown asking "Stay signed in or sign out?".
//   - "Stay signed in" POSTs /api/auth/refresh (the API rotates the
//     access cookie via Set-Cookie) and resets the timer.
//   - "Sign out" (or countdown → 0) calls useLogout() which clears
//     cookies server-side and routes to /login.
//   - Activity only records a timestamp; one 5-second interval compares it
//     with IDLE_WARN_MS, so the modal only opens for genuinely idle tabs and
//     a moving mouse costs no timer calls at all.
//
// Configurable via two env vars exposed at build time:
//
//	NEXT_PUBLIC_SESSION_IDLE_MS    — when to open the modal (default 870_000 = 14:30)
//	NEXT_PUBLIC_SESSION_COUNTDOWN_MS — how long the countdown runs (default 30_000)
func adminSessionWatchdogComponent() string {
	return `"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { apiClient } from "@/lib/api-client";
import { useLogout } from "@/hooks/use-auth";
import { buttonClasses } from "@/components/ui/button";

// Defaults: 14:30 idle, 30s countdown. The pair sums to a 15-minute
// session — match this to your API JWT TTL.
const IDLE_WARN_MS = Number(process.env.NEXT_PUBLIC_SESSION_IDLE_MS ?? 14 * 60 * 1000 + 30 * 1000);
const COUNTDOWN_MS = Number(process.env.NEXT_PUBLIC_SESSION_COUNTDOWN_MS ?? 30 * 1000);

const ACTIVITY_EVENTS = ["mousemove", "mousedown", "keydown", "touchstart", "wheel"] as const;

// How often the idle check runs. Activity only records a timestamp; this one
// interval compares it, so the modal opens at most this late.
const IDLE_CHECK_EVERY_MS = 5 * 1000;

export function SessionWatchdog() {
  const [open, setOpen] = useState(false);
  const [remaining, setRemaining] = useState(COUNTDOWN_MS);
  const lastActivityRef = useRef<number>(Date.now());
  const openRef = useRef(false);
  const countdownTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const { mutate: logout } = useLogout();

  const stopCountdown = useCallback(() => {
    if (countdownTimerRef.current) {
      clearInterval(countdownTimerRef.current);
      countdownTimerRef.current = null;
    }
  }, []);

  useEffect(() => {
    openRef.current = open;
  }, [open]);

  // Activity writes a number and nothing else. mousemove and wheel fire 60 to
  // 120 times a second, and clearing and re-arming a timeout on each one was
  // that many timer calls for a check that only has to happen every few seconds.
  // While the modal is open activity is ignored, so the countdown plays out and
  // nobody dismisses it by wiggling the mouse.
  useEffect(() => {
    const onActivity = () => {
      if (!openRef.current) lastActivityRef.current = Date.now();
    };
    for (const ev of ACTIVITY_EVENTS) {
      window.addEventListener(ev, onActivity, { passive: true });
    }
    const idleCheck = setInterval(() => {
      if (openRef.current || Date.now() - lastActivityRef.current < IDLE_WARN_MS) return;
      openRef.current = true;
      setRemaining(COUNTDOWN_MS);
      setOpen(true);
    }, IDLE_CHECK_EVERY_MS);
    return () => {
      for (const ev of ACTIVITY_EVENTS) window.removeEventListener(ev, onActivity);
      clearInterval(idleCheck);
      stopCountdown();
    };
  }, [stopCountdown]);

  // Countdown ticker — runs only while the modal is open.
  useEffect(() => {
    if (!open) return;
    countdownTimerRef.current = setInterval(() => {
      setRemaining((prev) => {
        const next = prev - 1000;
        if (next <= 0) {
          stopCountdown();
          setOpen(false);
          logout();
          return 0;
        }
        return next;
      });
    }, 1000);
    return stopCountdown;
  }, [open, logout, stopCountdown]);

  const stay = async () => {
    stopCountdown();
    // Count the click as activity before the modal closes, so the idle check
    // cannot reopen it while the refresh is still in flight.
    lastActivityRef.current = Date.now();
    setOpen(false);
    try {
      await apiClient.post("/api/auth/refresh");
    } catch {
      // Refresh failed (likely a stale refresh cookie). Force logout.
      logout();
      return;
    }
    lastActivityRef.current = Date.now();
  };

  const signOut = () => {
    stopCountdown();
    setOpen(false);
    logout();
  };

  if (!open) return null;

  const seconds = Math.ceil(remaining / 1000);

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="session-watchdog-title"
      className="fixed inset-0 z-50 flex items-center justify-center bg-background/80 backdrop-blur-sm"
    >
      <div className="w-full max-w-md rounded-2xl border border-border bg-bg-elevated p-6 shadow-2xl">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-warning/15 text-warning-text">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-5 w-5">
              <circle cx="12" cy="12" r="10" />
              <polyline points="12 6 12 12 16 14" />
            </svg>
          </div>
          <h2 id="session-watchdog-title" className="text-lg font-semibold text-foreground">
            Still there?
          </h2>
        </div>

        <p className="mt-3 text-sm text-text-secondary">
          For your security we&apos;ll sign you out automatically after{' '}
          <span className="font-semibold text-foreground">{seconds}s</span> of further inactivity.
        </p>

        <div className="mt-5">
          <div className="h-1 w-full overflow-hidden rounded-full bg-bg-hover">
            {/* scaleX, not width. A width transition relayouts the page on
                every frame for the whole countdown; a transform is composited
                and never touches layout. They look the same. */}
            <div
              data-grit-progress=""
              className="h-full w-full origin-left bg-accent transition-transform duration-1000 ease-linear"
              style={{ transform: "scaleX(" + remaining / COUNTDOWN_MS + ")" }}
            />
          </div>
        </div>

        <div className="mt-6 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <button
            type="button"
            onClick={signOut}
            className="inline-flex items-center justify-center rounded-lg border border-border bg-bg-elevated px-4 py-2 text-sm font-medium text-foreground hover:bg-bg-hover"
          >
            Sign out
          </button>
          <button
            type="button"
            onClick={stay}
            autoFocus
            className={buttonClasses()}
          >
            Stay signed in
          </button>
        </div>
      </div>
    </div>
  );
}
`
}

// adminDarkModeCSSAddon — dark-mode variable overrides keyed off BOTH
// the .dark class (Tailwind's canonical selector) and data-theme-mode
// (our explicit attribute). Carrying both selectors means the toggle
// still produces a visible repaint even if a stylesheet only listens
// to one of them. v3.31: dropped the per-theme dark refinements that
// were silently winning specificity over the base dark block; the
// flat dark palette is good enough and removes a footgun.
func adminDarkModeCSSAddon() string {
	return `

/* v3.31 — Dark mode. The DarkModeToggle component writes three signals
 * to <html> on every flip: class="dark", data-theme-mode="dark", and
 * style="color-scheme: dark". We honour the two pertinent to CSS here.
 * The active data-theme (atlas / aurora / pulse) keeps its accent hue;
 * only the surface + text variables flip. */

.dark,
[data-theme-mode="dark"] {
  --bg-primary: #0a0a0f;
  --bg-secondary: #111118;
  --bg-tertiary: #1a1a24;
  --bg-elevated: #22222e;
  --bg-hover: #2a2a38;
  --border: #2a2a3a;
  --text-primary: #e8e8f0;
  --text-secondary: #9090a8;
  /* Lifted from #7c7c96, which read 4.9:1 on the page and 3.48:1 on
     --bg-hover: a muted caption on a hovered row is the commonest place this
     token lands and the only place it was never measured (grit#341). */
  --text-muted: #9292a7;

  /* Status colours as TEXT on a near-black page. One set for every theme,
     because the dark surfaces are shared: a 300-level value of each hue
     measures 6.69:1 at worst across all ten themes, on the page, on a card
     and on every wash the templates paint.

     This is the half that was worse than the light one. Only aurola declared
     any dark status colours at all, so every other theme inherited its LIGHT
     ones onto this canvas: amber's danger was 2.40:1 here and pulse's info
     2.15:1. Inheriting across the mode boundary is the same defect v3.632.0
     fixed for --accent-text. The FILLS are deliberately left inherited: they
     carry white labels on the toaster and on bg-danger/90, which is a
     different question with a different answer, and nothing reported them. */
  --success-text: #6ee7b7;
  --danger-text: #fca5a5;
  --warning-text: #fcd34d;
  --info-text: #7dd3fc;
}

/* Per-theme accent lifts so blue/purple/black don't disappear on the
 * dark canvas. These come after the base dark block on purpose — the
 * surface tokens above stay; only the brand colours refresh. */

/* aurola's dark half is its own, not the shared set above.
 *
 * Per-theme dark surfaces were dropped in v3.31 because they were winning
 * specificity over the base block by accident. This one does it on purpose
 * and says so: aurola's dark canvas is a neutral near-black with cool greys
 * over it, and dropping it onto midnight's blue-violet surfaces would leave
 * the default theme looking like a different theme after one click of the
 * toggle. It comes after the base block, like the accent lifts below. */

.dark[data-theme="aurola"],
[data-theme-mode="dark"][data-theme="aurola"] {
  --bg-primary: #08090b;
  --bg-secondary: #0f1114;
  --bg-tertiary: #15181c;
  --bg-elevated: #1c2025;
  --bg-hover: #23272d;
  --border: #23272d;
  --text-primary: #edeef0;
  --text-secondary: #a1a7b0;
  /* 4.61:1 on --bg-hover, which is the surface that decides it. The previous
     value was chosen against the page (5.3:1 on #08090b) and measured 3.97:1
     on a hovered row (grit#341). */
  --text-muted: #898f98;
  /* Lifted violet. The label on it is the canvas rather than white, because
     white on this is 2.1:1 and the brightness is the point. */
  --accent: #a99bff;
  --accent-hover: #c4b8ff;
  --accent-fg: #08090b;
  /* Already light enough to read as text: 6.36:1 on an accent wash over this
     theme's own --bg-tertiary. Declared rather than inherited, because the
     light block's --accent-text is a dark violet meant for a white page. */
  --accent-text: #a99bff;
  --success: #3dd68c;
  --danger: #ff6b6b;
  --warning: #f5a524;
  --info: #8fc7ff;
}

.dark[data-theme="atlas"],
[data-theme-mode="dark"][data-theme="atlas"] {
  --accent: #60a5fa;
  --accent-hover: #93c5fd;
  /* One step lighter again for text. 8.16:1 on an accent wash over a card. */
  --accent-text: #93c5fd;
  /* Near-black label: white on this blue is 2.5:1, and the brightness is the
     point of lifting the accent for the dark canvas, so the label moves
     rather than the colour. */
  --accent-fg: #0a0a0f;
}

/* And the hover for that text, where it is not already readable. A fill's
 * hover goes towards the page so the button lifts under the cursor, which on a
 * dark canvas means DARKER, and that is the wrong direction for text sitting
 * on it. Six themes declared a dark --accent-text and no dark --accent-hover,
 * so a link here hovered to the light block's fill hover: sky dropped to
 * 2.61:1, emerald to 2.57, mono to 1.31. Each value below is one step lighter
 * than that theme's own dark --accent-text. */
.dark[data-theme="aurora"],
[data-theme-mode="dark"][data-theme="aurora"] {
  /* Apple-dark greys, kept dark enough that the white button label reads. */
  --accent: #48484a;
  --accent-hover: #636366;
  --accent-fg: #ffffff;
  /* A grey dark enough to carry a white label is 1.17:1 as text on this
     canvas, which is the clearest case in the set for why the two roles
     cannot share a value. 10.74:1 as text. */
  --accent-text: #d1d1d6;
  --accent-text-hover: #e5e5ea;
}

.dark[data-theme="pulse"],
[data-theme-mode="dark"][data-theme="pulse"] {
  /* Cloudflare blue, brightened one step for the dark canvas. */
  --accent: #3b82f6;
  --accent-hover: #60a5fa;
  /* 3.8:1 with a white label, which is under AA for anything but large text. */
  --accent-fg: #0a0a0f;
  /* 8.54:1 as text on an accent wash over a card. */
  --accent-text: #93c5fd;
}

/* The five light themes with no accent lift of their own. They keep their
   light --accent as the dark fill, which is a separate question and left
   alone; what they cannot keep is a text accent chosen for a white page.
   Each value below was measured against the dark page, the dark card and a
   10% accent wash over that card, and clears 4.5:1 on all three. */

.dark[data-theme="coral"],
[data-theme-mode="dark"][data-theme="coral"] {
  /* 6.03:1, against #9f1239's 2.46 inherited from the light block. */
  --accent-text: #fb7185;
  --accent-text-hover: #fda4af;
}

.dark[data-theme="amber"],
[data-theme-mode="dark"][data-theme="amber"] {
  /* The amber itself, which reads at 6.80:1 here. The light block darkens it
     to #92400e to survive a white page, and that is 2.79 on this one: the
     largest swing of any theme in the set, 9.20 down to 2.79. */
  --accent-text: #f59e0b;
  --accent-text-hover: #fbbf24;
}

.dark[data-theme="sky"],
[data-theme-mode="dark"][data-theme="sky"] {
  /* 7.48:1, against #075985's 2.61. */
  --accent-text: #38bdf8;
  --accent-text-hover: #7dd3fc;
}

.dark[data-theme="mono"],
[data-theme-mode="dark"][data-theme="mono"] {
  /* mono declares no --accent-text at all, so text-accent-text resolves to
     the near-black fill: 1.00:1, the same colour as the page. */
  --accent-text: #d4d4d4;
  --accent-text-hover: #f5f5f5;
}

.dark[data-theme="emerald"],
[data-theme-mode="dark"][data-theme="emerald"] {
  /* 8.33:1, against #065f46's 2.57. This is the theme grit#330 was filed
     against, and the light fix for it is what made the dark side worse. */
  --accent-text: #34d399;
  --accent-text-hover: #6ee7b7;
}

/* Form controls + selection still need the dark hint or the browser
 * renders them with the OS light scheme regardless of our vars. */
.dark input,
.dark textarea,
.dark select,
[data-theme-mode="dark"] input,
[data-theme-mode="dark"] textarea,
[data-theme-mode="dark"] select {
  color-scheme: dark;
}
`
}
