package scaffold

// The customer's dashboard, and the two pieces a plugin builds its cards from.
//
// The first version of this screen was a checklist and a dashed box, which was
// honest and looked like a placeholder, because it was one. The problem it was
// avoiding is real: a dashboard filled with invented revenue and a chart of
// users nobody has is the fastest way to make a product look like a demo, and
// all of it has to be deleted before the app can tell the truth.
//
// The answer is not fewer things on the screen. It is a real layout whose
// every value is read from something the project actually knows: whether the
// email is confirmed, how many people are in the organisation, which plan is
// being paid for. A plugin adds its own tile and its own panel through two
// markers, so the dashboard grows as the project does rather than shipping
// with four slots waiting to be filled.
//
// StatTile and Panel are their own files so the page and the plugins' cards
// share one set of corners, one border and one padding scale. Three copies of
// a card is three cards that stop matching.

// webDashboardStatTile emits components/dashboard/stat-tile.tsx.
func webDashboardStatTile() string {
	return `import Link from "next/link";
import type { LucideIcon } from "lucide-react";

export type StatTone = "neutral" | "good" | "attention";

const toneRing: Record<StatTone, string> = {
  neutral: "bg-bg-tertiary text-text-secondary",
  good: "bg-success/10 text-success-text",
  attention: "bg-warning/10 text-warning-text",
};

export interface StatTileProps {
  label: string;
  /** The figure or the word. Keep it short: this is set large. */
  value: string;
  /** One line under it. Say what the figure means, not that it is a figure. */
  hint?: string;
  icon: LucideIcon;
  tone?: StatTone;
  /** Where the tile goes when it is actionable. Omit for a tile that is only a reading. */
  href?: string;
}

// One reading, in a box the same shape as every other reading.
export function StatTile({ label, value, hint, icon: Icon, tone = "neutral", href }: StatTileProps) {
  const body = (
    <>
      <div className="flex items-center justify-between gap-3">
        <span className="text-sm font-medium text-text-secondary">{label}</span>
        <span className={"flex h-8 w-8 items-center justify-center rounded-lg " + toneRing[tone]}>
          <Icon className="h-4 w-4" aria-hidden="true" />
        </span>
      </div>
      <p className="mt-4 text-2xl font-semibold tracking-tight text-foreground">{value}</p>
      {hint ? <p className="mt-1 text-sm text-text-secondary">{hint}</p> : null}
    </>
  );

  const shell = "rounded-xl border border-border bg-background p-5";
  if (!href) {
    return <div className={shell}>{body}</div>;
  }
  return (
    <Link
      href={href}
      className={
        shell +
        " block transition-colors hover:border-border-strong hover:bg-bg-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
      }
    >
      {body}
    </Link>
  );
}

/** Four tiles while the data loads, the size the tiles will be. */
// The same tile with its content not here yet.
//
// It mirrors the real one's shape: a label bar, the icon's square, the figure,
// the hint. An empty pulsing rectangle was what this used to be, and beside
// three filled tiles it reads as a card that failed rather than a card that is
// loading. The height is the real tile's height, so nothing moves when the
// answer arrives.
export function StatTileSkeleton() {
  return (
    <div
      aria-hidden="true"
      className="h-[8.25rem] animate-pulse rounded-xl border border-border bg-background p-5"
    >
      <div className="flex items-center justify-between gap-3">
        <span className="h-4 w-16 rounded bg-bg-tertiary" />
        <span className="h-8 w-8 rounded-lg bg-bg-tertiary" />
      </div>
      <div className="mt-4 h-7 w-28 rounded bg-bg-tertiary" />
      <div className="mt-2 h-4 w-36 rounded bg-bg-tertiary" />
    </div>
  );
}
`
}

// webDashboardPanel emits components/dashboard/panel.tsx.
func webDashboardPanel() string {
	return `import type { ReactNode } from "react";

export interface PanelProps {
  title: string;
  /** A link or a button on the right of the heading. */
  action?: ReactNode;
  children: ReactNode;
}

// A titled box. The dashboard is a column of these and the grid they sit in.
export function Panel({ title, action, children }: PanelProps) {
  return (
    <section className="rounded-xl border border-border bg-background">
      <header className="flex items-center justify-between gap-3 border-b border-border px-6 py-4">
        <h2 className="text-base font-semibold text-foreground">{title}</h2>
        {action}
      </header>
      <div className="px-6 py-5">{children}</div>
    </section>
  );
}

/** The row a list shows while it loads: the real height, so nothing jumps. */
export function PanelRowSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <ul className="space-y-3">
      {Array.from({ length: rows }).map((_, i) => (
        <li key={i} className="h-11 animate-pulse rounded-lg bg-bg-secondary" />
      ))}
    </ul>
  );
}
`
}
