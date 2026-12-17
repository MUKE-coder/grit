package scaffold

// v3.31.1 page redesigns. Three pages get a captivating refresh that
// matches the Walkie Check reference the user shared:
//
//   - /dashboard           — hero greeting + stat grid + charts + Quick Access tiles
//   - /profile             — avatar hero with prominent Upload New + full-width cards
//   - /system/activity     — descriptive feed with type chips, time pills, info drawer

// adminCaptivatingDashboard returns the redesigned dashboard. Recharts
// is already a dep; we lazy-import nothing because the charts render on
// every dashboard hit (it'd be the wrong trade-off to defer them).
// adminLiveClock emits components/chrome/LiveClock.tsx.
func adminLiveClock() string {
	return `"use client";

import { useEffect, useState } from "react";
import { Calendar } from "@/lib/icons";

/**
 * The date and time, for the dashboard header.
 *
 * Client-only on purpose. Formatting a date on the server and again in the
 * browser disagrees on two counts, the clock and the locale, and React's
 * response to a hydration mismatch is to discard the subtree and rebuild it.
 * That is a steep price for a decoration, so this renders nothing until it is
 * mounted and there is nothing for the server to disagree with.
 *
 * The tick is every second but the state is the formatted string, so React
 * bails out of the re-render on the 59 ticks a minute that produce the same
 * text. A 60-second interval would have been cheaper still and would show a
 * minute that is up to a minute stale, which on a clock is the one thing that
 * cannot be wrong.
 */
export function LiveClock() {
  const [now, setNow] = useState<{ date: string; time: string } | null>(null);

  useEffect(() => {
    const read = () => {
      const d = new Date();
      setNow((prev) => {
        const next = {
          date: d.toLocaleDateString(undefined, {
            weekday: "long",
            day: "numeric",
            month: "long",
            year: "numeric",
          }),
          time: d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" }),
        };
        // Same text, same object: React skips the render.
        return prev && prev.date === next.date && prev.time === next.time ? prev : next;
      });
    };
    read();
    const id = setInterval(read, 1000);
    return () => clearInterval(id);
  }, []);

  if (!now) {
    // Reserves the row so the header does not jump when the clock arrives.
    return <div className="h-9" aria-hidden="true" />;
  }

  return (
    <div className="flex items-center gap-2.5 rounded-lg border border-border bg-bg-elevated px-3 py-1.5">
      <Calendar className="h-4 w-4 shrink-0 text-accent" aria-hidden="true" />
      <div className="leading-tight">
        <p className="text-sm font-medium text-foreground">{now.date}</p>
        <p className="font-mono text-xs text-text-muted">{now.time}</p>
      </div>
    </div>
  );
}
`
}

func adminCaptivatingDashboard() string {
	return `"use client";

import Link from "next/link";
import dynamic from "next/dynamic";
import { Suspense, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useMe } from "@/hooks/use-auth";
import { useNotificationList, type NotificationList } from "@/hooks/use-notifications";
import { DashboardSecurityNudges } from "@/components/dashboard/security-nudges";
import { usePermissions } from "@/hooks/use-permissions";
import { resources } from "@/resources";
import { PageHeader } from "@/components/chrome/PageHeader";
import { LiveClock } from "@/components/chrome/LiveClock";
import { SkeletonCards } from "@/components/ui/Skeleton";
import { StatStrip } from "@/components/ui/stat-strip";
import { DateFilter, dateRangeToQueryParams, type DateRange } from "@/components/tables/date-filter";
import { ResourceWidgetsRow } from "@/components/dashboard/ResourceWidgetsRow";
// grit:dashboard:imports
import {
  useResourceDashboardStats,
  type ResourceDashboardStats,
} from "@/hooks/use-resource";
import type { ResourceDefinition } from "@/lib/resource";
import { useSystemHealth } from "@/hooks/use-system-health";
import { EmptyState } from "@/components/ui/empty-state";
import { apiClient } from "@/lib/api-client";
import {
  Activity as ActivityIcon, ArrowUpRight,
  Users, Bell, Database, Shield, getIcon,
} from "@/lib/icons";

// Recharts is about 400 KB. The chart loads after the page renders, so the
// greeting, stat tiles and activity feed do not wait for it. Suspense shows the
// placeholder in the Vite admin, where dynamic() is React.lazy.
const SeverityPieChart = dynamic(
  () => import("@/components/dashboard/DashboardCharts").then((m) => m.SeverityPieChart),
  { ssr: false, loading: ChartPlaceholder },
);

function ChartPlaceholder() {
  return <div className="h-full w-full animate-pulse rounded-lg bg-bg-hover/40" />;
}

interface MeStats {
  users: number;
  active_users: number;
}
interface ActivityRow {
  id: string;
  action: string;
  severity: "info" | "warn" | "critical";
  summary: string;
  ip_address: string;
  created_at: string;
}
interface ActivityListResponse { data: ActivityRow[] }
interface ActivityStatsResponse { data: { info: number; warn: number; critical: number; total: number } }

function unreadCount(list: NotificationList) {
  return list.unread || 0;
}

export default function DashboardPage() {
  const { data: user } = useMe();
  // Gate every resource-driven widget by the viewer's "<slug>.view" grant so
  // the dashboard shows the same surface the sidebar does — a user granted
  // only Categories + Products sees only those, not the whole catalog. Fails
  // open while permissions load (can() is closed until then); super-admins
  // short-circuit inside can(). Every underlying route is enforced server-side.
  const { can, isSuper, isLoading: permsLoading } = usePermissions();
  // hidden is an inline --items child: no sidebar entry, no page of its own,
  // and no case in the server's resource-stats dispatch, which the generator
  // writes only for top-level resources. Left in, each one costs two 400s on
  // every dashboard load and offers a tile to a table nobody browses.
  const visibleResources = resources.filter(
    (r) => !r.hidden && (permsLoading || can(r.slug + ".view")),
  );
  const canViewUsers = permsLoading || can("users.view");
  const canViewActivity = permsLoading || can("audit.view");
  // v3.31.44 -- shared DateFilter scopes the per-resource widgets
  // (Total + Latest N). Held in state here so the filter survives
  // hot-reload but doesn't bleed into the URL (would conflict with
  // the resource list pages' own URL-bound filter).
  const [dateRange, setDateRange] = useState<DateRange>({});
  const greeting = (() => {
    const h = new Date().getHours();
    if (h < 12) return "Good morning";
    if (h < 17) return "Good afternoon";
    return "Good evening";
  })();

  // Pull a small bundle of stats from endpoints that already exist —
  // each query is cheap, falls back to zero on error so partial outages
  // don't blank the dashboard.
  const userCount = useQuery<MeStats>({
    queryKey: ["dashboard", "users"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<{ meta?: { total: number } }>("/api/users?page_size=1");
        return { users: data.meta?.total || 0, active_users: data.meta?.total || 0 };
      } catch {
        return { users: 0, active_users: 0 };
      }
    },
    refetchInterval: 60_000,
  });

  const activityStats = useQuery<ActivityStatsResponse["data"]>({
    queryKey: ["dashboard", "activity-stats"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<ActivityStatsResponse>("/api/user-activity/stats");
        return data.data;
      } catch {
        return { info: 0, warn: 0, critical: 0, total: 0 };
      }
    },
    refetchInterval: 60_000,
  });

  // The bell in the header reads the same list, so the two share one request
  // and a notification marked read in the bell updates this tile as well.
  const notifications = useNotificationList(unreadCount);

  const recentActivity = useQuery<ActivityRow[]>({
    queryKey: ["dashboard", "recent-activity"],
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<ActivityListResponse>("/api/user-activity?page_size=8");
        return data.data;
      } catch {
        return [];
      }
    },
    refetchInterval: 60_000,
  });

  const health = useSystemHealth();
  // All three severities, always, with their real counts.
  //
  // This used to answer an empty 24 hours with [{ name: "Info", value: 1 }]:
  // a made-up data point, so that the donut had something to draw. A chart
  // that invents a number to avoid looking empty is worse than an empty
  // chart, because a reader cannot tell the difference. An empty state says
  // it plainly instead.
  //
  // The legend keeps all three rows even at nought. A legend that grows a row
  // when the first warning arrives moves everything under it, and "Critical 0"
  // is an answer somebody wanted.
  const severitySeries = useMemo(() => {
    const s = activityStats.data;
    return [
      { name: "Info", value: s?.info ?? 0, color: "var(--info)" },
      { name: "Warning", value: s?.warn ?? 0, color: "var(--warning)" },
      { name: "Critical", value: s?.critical ?? 0, color: "var(--danger)" },
    ];
  }, [activityStats.data]);

  const severityTotal = severitySeries.reduce((sum, d) => sum + d.value, 0);

  // The donut can only draw slices it has. The legend shows the zeros.
  const severitySlices = useMemo(
    () => severitySeries.filter((d) => d.value > 0),
    [severitySeries],
  );

  const statsLoading = userCount.isLoading || activityStats.isLoading;

  return (
    <div>
      <DashboardSecurityNudges />
      <PageHeader
        title={greeting + ", " + (user?.first_name || "Admin")}
        subtitle="Here's a snapshot of what's happening across your app right now."
        actions={<LiveClock />}
      />

      {/* v3.31.44 -- range filter scopes the per-resource widgets
          below. Sits on its own row so the existing "Resources"
          stat tile (count of registered modules) reads correctly
          against the dashboard's overall mode. */}
      <div className="mb-4 flex items-center justify-between">
        <p className="text-xs font-medium uppercase tracking-wide text-text-muted">
          Showing resource activity for
        </p>
        <DateFilter value={dateRange} onChange={setDateRange} label="Range" />
      </div>

      {/* Stat tiles */}
      {statsLoading ? (
        <SkeletonCards count={4} />
      ) : (
        <StatStrip className="mb-2">
          {canViewUsers && (
            <StatTile
              label="Users"
              value={userCount.data?.users ?? 0}
              icon={<Users className="h-4 w-4" />}
              href="/resources/users"
              accent="info"
            />
          )}
          {canViewActivity && (
            <StatTile
              label="Events (24h)"
              value={activityStats.data?.total ?? 0}
              icon={<ActivityIcon className="h-4 w-4" />}
              href="/system/activity"
              accent="default"
              sublabel={(activityStats.data?.critical ?? 0) > 0 ? (activityStats.data?.critical + " critical") : "All clear"}
              sublabelTone={(activityStats.data?.critical ?? 0) > 0 ? "danger" : "success"}
            />
          )}
          <StatTile
            label="Notifications"
            value={notifications.data ?? 0}
            icon={<Bell className="h-4 w-4" />}
            href="/system/notifications"
            accent={notifications.data ? "warning" : "default"}
            sublabel={notifications.data ? "unread" : "you're caught up"}
          />
          <StatTile
            label="Resources"
            value={visibleResources.length}
            icon={<Database className="h-4 w-4" />}
            href="/dashboard"
            accent="default"
            sublabel="modules registered"
          />
        </StatStrip>
      )}

      {/* Activity row. There is no per-day event count endpoint, so the
          "past 7 days" chart that used to sit here plotted random numbers.
          It is gone rather than faked: the feed and the 24 hour severity mix
          below are both read from /api/user-activity. */}
      {/* items-start, or the shorter card stretches to the taller one and
          leaves several hundred pixels of empty card under its legend. */}
      <div className="mt-6 grid grid-cols-1 items-start gap-4 lg:grid-cols-3">
        <div className="rounded-xl border border-border bg-bg-elevated lg:col-span-2">
          <header className="flex items-center justify-between border-b border-border px-5 py-3.5">
            <div>
              <p className="text-sm font-semibold text-foreground">Recent activity</p>
              <p className="text-xs text-text-muted">Latest 8 events across the platform</p>
            </div>
            <Link href="/system/activity" className="inline-flex min-h-[24px] items-center text-xs font-medium text-accent-text hover:text-accent-text-hover">
              View all
            </Link>
          </header>
          {recentActivity.isLoading ? (
            <div className="px-5 py-12 text-center text-sm text-text-muted">Loading...</div>
          ) : (recentActivity.data ?? []).length === 0 ? (
            <div className="px-5 py-12 text-center text-sm text-text-muted">No activity yet.</div>
          ) : (
            <ul className="divide-y divide-border">
              {(recentActivity.data ?? []).map((row) => (
                <li key={row.id} className="flex items-start gap-3 px-5 py-3 text-sm">
                  <SeverityDot severity={row.severity} />
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-foreground">{row.summary}</p>
                    <p className="text-xs text-text-muted">
                      <code className="font-mono">{row.action}</code>
                      {row.ip_address && (
                        <span title={row.ip_address}>
                          {" · "}
                          {row.ip_address === "::1" || row.ip_address === "127.0.0.1"
                            ? "localhost"
                            : row.ip_address}
                        </span>
                      )}
                    </p>
                  </div>
                  <span className="shrink-0 text-xs text-text-muted">
                    {timeAgo(row.created_at)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>

        {/* The severity mix.
            The chart was 192px tall and full width, which made a three-value
            breakdown the largest object on the dashboard, and it sat above a
            legend rather than beside one, so the card was twice as tall as it
            needed to be and still left a gap under it. Chart on the left,
            legend on the right, both inside one row. */}
        <div className="flex flex-col rounded-xl border border-border bg-bg-elevated">
          <header className="border-b border-border px-5 py-3.5">
            <p className="text-sm font-semibold text-foreground">Severity mix</p>
            <p className="text-xs text-text-muted">
              Past 24 hours
              {severityTotal > 0 && " · " + severityTotal + (severityTotal === 1 ? " event" : " events")}
            </p>
          </header>
          {severityTotal === 0 ? (
            <EmptyState
              icon={<ActivityIcon className="h-5 w-5" />}
              title="Nothing in the last 24 hours"
              description="Sign-ins, writes and security events are counted here as they happen."
            />
          ) : (
            <div className="flex items-center gap-4 px-5 py-4">
              <div className="h-28 w-28 shrink-0">
                <Suspense fallback={<ChartPlaceholder />}>
                  <SeverityPieChart data={severitySlices} />
                </Suspense>
              </div>
              <ul className="min-w-0 flex-1 space-y-2 text-xs">
                {severitySeries.map((s) => (
                  <li key={s.name} className="flex items-center justify-between gap-3">
                    <span className="flex min-w-0 items-center gap-2 text-text-secondary">
                      <span
                        className="inline-block h-2 w-2 shrink-0 rounded-full"
                        style={{ background: s.color }}
                      />
                      <span className="truncate">{s.name}</span>
                    </span>
                    <span className="shrink-0 font-semibold text-foreground tabular-nums">{s.value}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </div>

      {/* Quick Access tiles — bottom section */}
      <div className="mt-6">
        <h2 className="mb-3 text-sm font-semibold uppercase tracking-wide text-text-muted">Quick access</h2>
        <div className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-4">
          {visibleResources.slice(0, 8).map((r) => (
            <QuickAccessTile key={r.slug} resource={r} dateRange={dateRange} />
          ))}
          {(permsLoading || isSuper) && (
            <Link
              href="/system"
              className="group rounded-xl border border-dashed border-border bg-bg-elevated p-4 transition-colors hover:bg-bg-hover"
            >
              <div className="mb-2 inline-flex h-9 w-9 items-center justify-center rounded-lg bg-bg-hover text-text-secondary">
                <Shield className="h-4 w-4" />
              </div>
              <p className="text-sm font-semibold text-foreground group-hover:text-accent">System hub</p>
              <p className="text-xs text-text-muted">
                {health.summary.healthy > 0 || health.summary.off > 0
                  ? health.summary.healthy +
                    " healthy" +
                    (health.summary.off > 0 ? " · " + health.summary.off + " off" : "") +
                    (health.summary.degraded > 0 ? " · " + health.summary.degraded + " degraded" : "")
                  : "Jobs, files, security, observability"}
              </p>
            </Link>
          )}
        </div>
      </div>

      {/* v3.31.44 -- per-resource widgets. One row per registered
          resource: Total + 30-day sparkline on the left, Latest N
          records on the right. Resources opting out (` + "`" + `dashboard: { enabled: false }` + "`" + `)
          are skipped here. Each row's queries are keyed on the
          shared DateFilter range so changing the filter refetches
          every widget in lockstep. */}
      {visibleResources.filter((r) => r.dashboard?.enabled !== false).length > 0 && (
        <div className="mt-8">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wide text-text-muted">
              By resource
            </h2>
            <p className="text-[11px] text-text-muted">
              Scoped to the range above &middot; sparkline always last 30 days
            </p>
          </div>
          <div className="space-y-4">
            {visibleResources
              .filter((r) => r.dashboard?.enabled !== false)
              .map((r) => (
                <ResourceWidgetsRow key={r.slug} resource={r} dateRange={dateRange} />
              ))}
          </div>
        </div>
      )}

      {/* grit:dashboard:widgets */}
    </div>
  );
}

interface StatTileProps {
  label: string;
  value: number | string;
  icon: React.ReactNode;
  href: string;
  accent: "default" | "info" | "warning" | "danger";
  sublabel?: string;
  sublabelTone?: "success" | "danger" | "muted";
}

// The icon is inline with the label now, not a tinted tile, so only its
// colour is needed. At 14px a tinted square was the loudest thing in the
// cell and said nothing the label did not.
const accentTextClass: Record<StatTileProps["accent"], string> = {
  default: "text-accent",
  info: "text-info",
  warning: "text-warning",
  danger: "text-danger",
};

const sublabelClass: Record<NonNullable<StatTileProps["sublabelTone"]>, string> = {
  success: "text-success-text",
  danger: "text-danger-text",
  muted: "text-text-muted",
};

// One quick-access tile.
//
// Its own component so it can read the resource's count. The sub-line used to
// say "Manage blogs" under a tile titled Blogs, which is the title again as a
// verb: a reader learns nothing from it and the row of tiles is a menu.
//
// The count comes from useResourceDashboardStats with the same endpoint and
// the same params the per-resource widgets further down the page pass, so
// React Query serves both from one request. A different param here would
// quietly double the dashboard's requests, which is the kind of cost that
// does not show up until somebody has twelve resources.
function QuickAccessTile({
  resource,
  dateRange,
}: {
  resource: ResourceDefinition;
  dateRange: DateRange;
}) {
  const Icon = getIcon(resource.icon);
  const { data } = useResourceDashboardStats(
    resource.endpoint,
    dateRangeToQueryParams(dateRange),
    pickTotalOnly,
  );
  const plural = (resource.label?.plural ?? resource.slug).toLowerCase();
  const singular = (resource.label?.singular ?? resource.name).toLowerCase();

  return (
    <Link
      href={"/resources/" + resource.slug}
      className="group rounded-xl border border-border bg-bg-elevated p-4 transition-grit hover:border-border-strong"
    >
      <div className="mb-2 inline-flex h-9 w-9 items-center justify-center rounded-lg bg-bg-hover text-text-secondary">
        <Icon className="h-4 w-4" />
      </div>
      <p className="text-sm font-semibold text-foreground group-hover:text-accent">
        {resource.label?.plural ?? resource.name}
      </p>
      <p className="text-xs text-text-muted">
        {data === undefined
          ? "Manage " + plural
          : data.toLocaleString() + " " + (data === 1 ? singular : plural)}
      </p>
    </Link>
  );
}

// The tile needs one number out of the shared response.
function pickTotalOnly(stats: ResourceDashboardStats) {
  return stats.total;
}

// One cell of the strip at the top of the dashboard.
//
// The same shape as a resource page's stat cell: mono eyebrow with the icon
// inline, a large tabular number, and a line saying what it means. It is a
// link, which is the one difference, and the arrow appears on hover to say
// so without taking a column of its own at rest.
function StatTile({ label, value, icon, href, accent, sublabel, sublabelTone = "muted" }: StatTileProps) {
  return (
    <Link
      href={href}
      className="group block h-full px-5 py-4 transition-grit hover:bg-bg-tertiary"
    >
      <p className="flex items-center gap-1.5 font-mono text-[11px] uppercase tracking-wider text-text-muted">
        <span className={"shrink-0 " + accentTextClass[accent]} aria-hidden="true">
          {icon}
        </span>
        <span className="truncate">{label}</span>
        <ArrowUpRight className="ml-auto h-3.5 w-3.5 shrink-0 opacity-0 transition-grit group-hover:opacity-100" />
      </p>
      <p className="mt-2 text-[30px] font-semibold leading-none tracking-[-0.02em] text-foreground tabular-nums">
        {value}
      </p>
      <p className={"mt-1.5 truncate text-[13px] " + sublabelClass[sublabelTone]}>
        {sublabel ?? "\u00a0"}
      </p>
    </Link>
  );
}

const severityDotClass: Record<ActivityRow["severity"], string> = {
  info: "bg-info",
  warn: "bg-warning",
  critical: "bg-danger",
};

function SeverityDot({ severity }: { severity: ActivityRow["severity"] }) {
  return (
    <span className="mt-1.5 inline-block h-2 w-2 shrink-0 rounded-full" >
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
  const days = Math.round(hr / 24);
  return days + "d ago";
}
`
}

// adminCaptivatingProfile returns the redesigned profile page. Reuses
// the existing useUpdateProfile / useChangePassword hooks; only the
// chrome around them changes.
func adminCaptivatingProfile() string {
	return `"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

// Merged into /account. Kept as a redirect rather than deleted: this path was
// the user menu's target for years, it is where a USER lands after signing in,
// and it is in release notes and bookmarks.
export default function ProfileRedirect() {
	const router = useRouter();
	useEffect(() => {
		router.replace("/account");
	}, [router]);

	return (
		<p className="p-8 text-sm text-text-secondary">
			Moved to <a className="underline" href="/account">your account</a>.
		</p>
	);
}
`
}

func adminWalkieActivityPage() string {
	return `"use client";

import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/chrome/PageHeader";
import { IconButton } from "@/components/ui/IconButton";
import { SkeletonCards, Skeleton } from "@/components/ui/Skeleton";
import { ResponsiveSheet } from "@/components/ui/ResponsiveSheet";
import { apiClient } from "@/lib/api-client";
import { exportToExcel } from "@/lib/export";
import { inputClasses } from "@/components/ui/input";
import { StatStrip } from "@/components/ui/stat-strip";
import { UnderlineTabs } from "@/components/ui/tabs-underline";
import {
  Activity as ActivityIcon, AlertCircle, Flag, Download,
  LogIn, LogOut, UserPlus, ShoppingCart, FileText, Settings as SettingsIcon, Shield,
  Users as UsersIcon,
} from "@/lib/icons";

interface ActivityRow {
  id: string;
  user_id: string;
  action: string;
  severity: "info" | "warn" | "critical";
  summary: string;
  resource_type: string;
  resource_id: string;
  ip_address: string;
  user_agent: string;
  metadata: string;
  created_at: string;
}
interface ListResponse { data: ActivityRow[] }
interface StatsResponse { data: { info: number; warn: number; critical: number; total: number } }

const TABS = ["All", "Flagged", "Critical", "After hours"] as const;
type Tab = (typeof TABS)[number];

// Chip palette + icon per action prefix. Falls back to "Event" with a
// generic activity icon when an action doesn't match any known prefix.
function actionChip(action: string): { label: string; icon: React.ReactNode; tone: string } {
  if (action.startsWith("auth.login_failed") || action === "auth.login_blocked")
    return { label: "Auth failed", icon: <Shield className="h-3.5 w-3.5" />, tone: "bg-danger/10 text-danger-text" };
  if (action.startsWith("auth.login"))
    return { label: "Sign-in", icon: <LogIn className="h-3.5 w-3.5" />, tone: "bg-success/10 text-success-text" };
  if (action.startsWith("auth.logout"))
    return { label: "Sign-out", icon: <LogOut className="h-3.5 w-3.5" />, tone: "bg-text-muted/10 text-text-secondary" };
  if (action.startsWith("auth.register"))
    return { label: "Sign-up", icon: <UserPlus className="h-3.5 w-3.5" />, tone: "bg-info/10 text-info-text" };
  if (action.startsWith("ticket"))
    return { label: "Ticket", icon: <FileText className="h-3.5 w-3.5" />, tone: "bg-warning/10 text-warning-text" };
  if (action.startsWith("sale") || action.startsWith("order"))
    return { label: "Sale", icon: <ShoppingCart className="h-3.5 w-3.5" />, tone: "bg-accent/10 text-accent-text" };
  if (action.startsWith("user"))
    return { label: "User", icon: <UsersIcon className="h-3.5 w-3.5" />, tone: "bg-info/10 text-info-text" };
  if (action.startsWith("settings"))
    return { label: "Settings", icon: <SettingsIcon className="h-3.5 w-3.5" />, tone: "bg-text-muted/10 text-text-secondary" };
  return { label: "Event", icon: <ActivityIcon className="h-3.5 w-3.5" />, tone: "bg-accent/10 text-accent-text" };
}

export default function ActivityPage() {
  const [tab, setTab] = useState<Tab>("All");
  const [search, setSearch] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [detail, setDetail] = useState<ActivityRow | null>(null);

  const { data: stats } = useQuery<StatsResponse["data"]>({
    queryKey: ["user-activity", "stats"],
    queryFn: async () => {
      const { data } = await apiClient.get<StatsResponse>("/api/user-activity/stats");
      return data.data;
    },
    refetchInterval: 60_000,
  });

  const { data: rows, isLoading } = useQuery<ActivityRow[]>({
    queryKey: ["user-activity", "feed", search, tab, from, to],
    queryFn: async () => {
      const params = new URLSearchParams({ page_size: "200" });
      if (search) params.set("q", search);
      if (tab === "Critical") params.set("severity", "critical");
      const { data } = await apiClient.get<ListResponse>("/api/user-activity?" + params.toString());
      let out = data.data;
      // Client-side filters for Flagged + After-hours tabs and date range
      // since the API doesn't currently expose those facets — cheap on
      // the page-size we request, and keeps the handler small.
      if (tab === "Flagged") out = out.filter((r) => r.severity !== "info");
      if (tab === "After hours") out = out.filter((r) => {
        const h = new Date(r.created_at).getHours();
        return h < 7 || h >= 19;
      });
      if (from) out = out.filter((r) => new Date(r.created_at) >= new Date(from));
      if (to) {
        const toDate = new Date(to);
        toDate.setHours(23, 59, 59, 999);
        out = out.filter((r) => new Date(r.created_at) <= toDate);
      }
      return out;
    },
  });

  // How many of the loaded rows are outside working hours.
  //
  // Counted over the rows already fetched, which is what the tab filters
  // too, so the number and the list it leads to always agree. The API has no
  // facet for this.
  const afterHoursCount = useMemo(
    () =>
      (rows ?? []).filter((r) => {
        const h = new Date(r.created_at).getHours();
        return h < 7 || h >= 19;
      }).length,
    [rows],
  );

  // Group rows by their day (e.g. "TODAY · SAT, JUN 20, 2026 · 12 EVENTS").
  const grouped = useMemo(() => {
    const groups: Record<string, ActivityRow[]> = {};
    for (const r of rows ?? []) {
      const key = new Date(r.created_at).toDateString();
      if (!groups[key]) groups[key] = [];
      groups[key].push(r);
    }
    return Object.entries(groups);
  }, [rows]);

  // Active-users count is sourced from the visible rows so the header
  // stays in sync with whatever the user has filtered to.
  const activeUsers = useMemo(() => {
    const ids = new Set<string>();
    for (const r of rows ?? []) if (r.user_id) ids.add(r.user_id);
    return ids.size;
  }, [rows]);

  const onExport = async () => {
    const payload = (rows ?? []).map((r) => ({
      Time: new Date(r.created_at).toLocaleString(),
      Severity: r.severity,
      Action: r.action,
      Summary: r.summary,
      User: r.user_id,
      Resource: r.resource_type + ":" + r.resource_id,
      IP: r.ip_address,
      UserAgent: r.user_agent,
    }));
    await exportToExcel(payload, "user-activity-" + new Date().toISOString().slice(0, 10));
  };

  return (
    <div>
      <PageHeader
        title="Activity"
        subtitle="Descriptive feed of what each user did — sign-ins, writes, security events."
        searchPlaceholder="Search the feed..."
        searchValue={search}
        onSearchChange={setSearch}
      />

      {/* Every tab carries its count.
          Only "All" did, so Flagged, Critical and After hours were three
          questions you had to click to answer. "Flagged 0" is the answer, and
          a tab nobody has to open is the cheapest thing an interface can
          give. The counts come from the same stats the strip below reads, so
          they cannot disagree with it. */}
      <UnderlineTabs
        className="mb-6"
        label="Activity views"
        value={tab}
        onChange={(v) => setTab(v as (typeof TABS)[number])}
        tabs={TABS.map((t) => ({
          value: t,
          label: t,
          count:
            t === "All"
              ? (rows?.length ?? 0)
              : t === "Flagged"
                ? (stats?.warn ?? 0) + (stats?.critical ?? 0)
                : t === "Critical"
                  ? (stats?.critical ?? 0)
                  : afterHoursCount,
        }))}
      />

      {!stats ? (
        <SkeletonCards count={4} />
      ) : (
        <StatStrip className="mb-6">
          <SummaryCard
            label="Events"
            value={rows?.length ?? 0}
            icon={<ActivityIcon className="h-3.5 w-3.5" />}
            tone="default"
            hint="In the range below"
          />
          <SummaryCard
            label="Flagged"
            value={(stats.warn || 0) + (stats.critical || 0)}
            icon={<Flag className="h-3.5 w-3.5" />}
            tone="warning"
            hint={
              (stats.warn || 0) + (stats.critical || 0) === 0
                ? "Nothing needs a look"
                : "Warnings and critical, past 24h"
            }
          />
          <SummaryCard
            label="Critical"
            value={stats.critical}
            icon={<AlertCircle className="h-3.5 w-3.5" />}
            tone="danger"
            hint={stats.critical === 0 ? "All clear" : "Look at these first"}
          />
          <SummaryCard
            label="Active users"
            value={activeUsers}
            icon={<UsersIcon className="h-3.5 w-3.5" />}
            tone="info"
            hint="Seen in this feed"
          />
        </StatStrip>
      )}

      {/* Filter bar */}
      <div className="mb-6 grid grid-cols-1 gap-3 rounded-xl border border-border bg-bg-elevated p-4 md:grid-cols-[1fr_1fr_auto] md:items-end">
        <Field label="From">
          <input
            type="date"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
            className={inputClasses()}
          />
        </Field>
        <Field label="To">
          <input
            type="date"
            value={to}
            onChange={(e) => setTo(e.target.value)}
            className={inputClasses()}
          />
        </Field>
        <IconButton
          variant="secondary"
          icon={<Download className="h-4 w-4" />}
          label="Export"
          onClick={onExport}
        />
      </div>

      {/* Feed */}
      {isLoading ? (
        <div className="space-y-3">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="rounded-xl border border-border bg-bg-elevated p-4">
              <Skeleton shape="text" className="w-1/2 mb-2" />
              <Skeleton shape="text" className="w-3/4" />
            </div>
          ))}
        </div>
      ) : grouped.length === 0 ? (
        <div className="rounded-xl border border-border bg-bg-elevated p-12 text-center">
          <ActivityIcon className="mx-auto h-10 w-10 text-text-muted" />
          <p className="mt-3 text-base font-medium text-foreground">No matching events</p>
          <p className="mt-1 text-sm text-text-muted">Try a different tab or widen the date range.</p>
        </div>
      ) : (
        <div className="space-y-6">
          {grouped.map(([day, items]) => {
            const date = new Date(day);
            const today = new Date(); today.setHours(0,0,0,0);
            const target = new Date(date); target.setHours(0,0,0,0);
            const isToday = today.getTime() === target.getTime();
            return (
              <section key={day}>
                <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-text-muted">
                  {isToday ? "Today" : "On"} · {date.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric", year: "numeric" })} · {items.length} event{items.length === 1 ? "" : "s"}
                </p>
                <ul className="space-y-2">
                  {items.map((row) => {
                    const chip = actionChip(row.action);
                    return (
                      <li
                        key={row.id}
                        className="flex items-start gap-4 rounded-xl border border-border bg-bg-elevated px-4 py-3"
                      >
                        <span className="shrink-0 pt-0.5 text-xs font-mono text-text-muted">
                          {new Date(row.created_at).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}
                        </span>
                        <span className={"inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-0.5 text-xs font-semibold " + chip.tone}>
                          {chip.icon}
                          {chip.label}
                        </span>
                        <div className="min-w-0 flex-1">
                          <p className="truncate text-sm font-medium text-foreground">{row.summary}</p>
                          <p className="truncate text-xs text-text-muted">
                            <code className="font-mono">{row.action}</code>
                            {row.ip_address && <span> · {prettyIP(row.ip_address)}</span>}
                          </p>
                        </div>
                        <button
                          type="button"
                          onClick={() => setDetail(row)}
                          className="shrink-0 rounded-md border border-border bg-bg-secondary px-2.5 py-1 text-xs font-medium text-text-secondary hover:bg-bg-hover hover:text-foreground"
                        >
                          Info
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </section>
            );
          })}
        </div>
      )}

      {/* Detail drawer */}
      <ResponsiveSheet
        open={detail !== null}
        onClose={() => setDetail(null)}
        title={detail?.summary || "Event"}
        description={detail ? new Date(detail.created_at).toLocaleString() : undefined}
        size="lg"
      >
        {detail && (
          <dl className="space-y-3 text-sm">
            <KV label="Action" value={<code className="font-mono">{detail.action}</code>} />
            <KV label="Severity" value={detail.severity.toUpperCase()} />
            <KV label="Resource" value={detail.resource_type ? detail.resource_type + " · " + detail.resource_id : "—"} />
            <KV label="User" value={detail.user_id || "system"} />
            <KV label="IP" value={prettyIP(detail.ip_address)} />
            <KV label="User agent" value={<span className="text-xs text-text-muted">{detail.user_agent || "—"}</span>} />
            {detail.metadata && (
              <div>
                <p className="mb-1 text-xs font-semibold uppercase tracking-wide text-text-muted">Metadata</p>
                <pre className="overflow-x-auto rounded-lg bg-bg-secondary p-3 text-xs">{prettyJSON(detail.metadata)}</pre>
              </div>
            )}
          </dl>
        )}
      </ResponsiveSheet>
    </div>
  );
}

// v3.31.49 -- IPv6 loopback (::1) and IPv4 loopback (127.0.0.1) are
// the actual IP for local-dev requests; gin.Context.ClientIP() does
// the right thing. But "::1" reads as cryptic to operators -- and
// every dev sees it on every event. Show "localhost" with the raw
// value tucked next to it so the origin is obvious and inspectable.
function prettyIP(ip: string | null | undefined): React.ReactNode {
  if (!ip) return "—";
  if (ip === "::1" || ip === "127.0.0.1" || ip === "0.0.0.0") {
    return (
      <span title={ip}>
        localhost <span className="text-xs text-text-muted">({ip})</span>
      </span>
    );
  }
  return ip;
}

// One cell of the activity strip.
//
// The tinted fills are gone. Four cards in amber, red, blue and grey made the
// loudest thing on a quiet page a count of zero: on a system with nothing
// wrong, Flagged and Critical were the two most prominent objects on the
// screen, both saying 0. The colour is on the icon, where it labels the row
// without claiming the page.
function SummaryCard({
  label,
  value,
  icon,
  tone,
  hint,
}: {
  label: string;
  value: number;
  icon: React.ReactNode;
  tone: "default" | "warning" | "danger" | "info";
  hint?: string;
}) {
  const iconClass = {
    default: "text-text-muted",
    warning: "text-warning",
    danger: "text-danger",
    info: "text-info",
  }[tone];
  // A zero on a page about problems is good news, so it is said in green
  // rather than in the colour of the thing that is not happening.
  const hintClass =
    value === 0 && (tone === "warning" || tone === "danger")
      ? "text-success-text"
      : "text-text-muted";

  return (
    <div className="h-full px-5 py-4">
      <p className="flex items-center gap-1.5 font-mono text-[11px] uppercase tracking-wider text-text-muted">
        <span className={"shrink-0 " + iconClass} aria-hidden="true">{icon}</span>
        <span className="truncate">{label}</span>
      </p>
      <p className="mt-2 text-[30px] font-semibold leading-none tracking-[-0.02em] text-foreground tabular-nums">
        {value}
      </p>
      <p className={"mt-1.5 truncate text-[13px] " + hintClass}>{hint ?? "\u00a0"}</p>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-text-muted">{label}</span>
      {children}
    </label>
  );
}

function KV({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="grid grid-cols-3 gap-3 border-b border-border pb-2 last:border-b-0">
      <dt className="text-xs font-semibold uppercase tracking-wide text-text-muted">{label}</dt>
      <dd className="col-span-2 text-sm text-foreground">{value}</dd>
    </div>
  );
}

function prettyJSON(s: string): string {
  try { return JSON.stringify(JSON.parse(s), null, 2); } catch { return s; }
}
`
}
