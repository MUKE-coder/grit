/*
 * The illustrations and charts for /business-case.
 *
 * Three rules they are all built on, and the first two are the brand's:
 *
 *   1. Colour comes from the --flow-* tokens, the same set LaneFlow and
 *      StatBars use. They are defined in both themes, so an SVG that names
 *      them works in dark and light with no second copy. Never wrap one in
 *      hsl(): scripts/check-colour-tokens.py exists because a component did
 *      that once and 275 diagram boxes rendered as black holes.
 *
 *   2. In a comparison, Grit carries the accent and the other side is one
 *      neutral grey. A chart where both sides have a brand colour reads as a
 *      traffic light and invites the reader to pick a favourite colour
 *      instead of a number.
 *
 *   3. Every number drawn here is a real measured one or a structural label.
 *      No illustration invents a figure. A revenue number or a conversion
 *      rate on a mocked panel is a claim the business has to stand behind,
 *      and the surrounding pixels being an illustration does not make the
 *      figure illustrative.
 */

const soft = (token: string, alpha: number) => `rgb(from var(${token}) r g b / ${alpha})`

/* ------------------------------------------------------------------ *
 * A screenshot in a browser frame.
 *
 * Same chrome as components/platform-showcase.tsx, because two different
 * window frames on one site read as two different products. The caption is
 * required rather than optional: an uncaptioned product shot on a page aimed
 * at a buyer is the one most likely to be read as a promise.
 * ------------------------------------------------------------------ */
export function Shot({
  src,
  alt,
  label,
  caption,
  priority = false,
}: {
  src: string
  alt: string
  /** What the address bar says. A real route, never a marketing string. */
  label: string
  caption: string
  priority?: boolean
}) {
  return (
    <figure className="m-0">
      <div className="overflow-hidden rounded-xl border border-border bg-surface-1 shadow-[0_24px_64px_-16px_rgb(0_0_0/0.45)]">
        <div className="flex items-center gap-2 border-b border-border bg-surface-2 px-3.5 py-2.5">
          <span className="flex gap-1.5" aria-hidden="true">
            <i className="h-2.5 w-2.5 rounded-full bg-fg-subtle/30" />
            <i className="h-2.5 w-2.5 rounded-full bg-fg-subtle/30" />
            <i className="h-2.5 w-2.5 rounded-full bg-fg-subtle/30" />
          </span>
          <span className="mx-auto max-w-[70%] truncate font-mono text-[11px] text-fg-subtle">
            {label}
          </span>
        </div>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={src}
          alt={alt}
          className="block h-auto w-full"
          loading={priority ? 'eager' : 'lazy'}
        />
      </div>
      <figcaption className="mt-3 text-caption text-fg-subtle">{caption}</figcaption>
    </figure>
  )
}

/* ------------------------------------------------------------------ *
 * Copies, against a record.
 *
 * The left half is four files with the same data and no way to tell which is
 * right. The right half is one row with a chain behind it. It is drawn rather
 * than described because "version history is per file, not per row" is a
 * sentence people nod at and a picture people understand.
 * ------------------------------------------------------------------ */
export function CopiesVersusRecord() {
  const files = [
    'forecast.xlsx',
    'forecast v2.xlsx',
    'forecast FINAL.xlsx',
    'forecast FINAL (2).xlsx',
  ]
  return (
    <div className="grid gap-px overflow-hidden rounded-xl border border-border bg-border md:grid-cols-2">
      {/* Left: the copies. */}
      <div className="bg-surface-1 p-6">
        <p className="g-eyebrow mb-5">{'{ TODAY }'}</p>
        <div className="relative h-[168px]">
          {files.map((name, i) => (
            <div
              key={name}
              className="absolute flex w-[210px] items-center gap-2.5 rounded-lg border px-3 py-2.5"
              style={{
                left: i * 18,
                top: i * 34,
                borderColor: soft('--flow-rose', 0.35),
                background: soft('--flow-rose', 0.07),
              }}
            >
              <svg width="14" height="16" viewBox="0 0 14 16" aria-hidden="true">
                <path
                  d="M1 1h7l5 5v9H1z"
                  fill="none"
                  stroke="var(--flow-rose)"
                  strokeWidth="1.2"
                  strokeLinejoin="round"
                />
                <path d="M8 1v5h5" fill="none" stroke="var(--flow-rose)" strokeWidth="1.2" />
              </svg>
              <span className="truncate font-mono text-[11px] text-fg">{name}</span>
            </div>
          ))}
        </div>
        <p className="mt-4 text-body-sm text-fg-muted">
          Four files, one of them right. Nothing records which cell changed, when, or by whom.
        </p>
      </div>

      {/* Right: one row, and the chain behind it. */}
      <div className="bg-surface-1 p-6">
        <p className="g-eyebrow mb-5">{'{ AFTER }'}</p>
        {/*
          The height is fixed only once the two halves sit side by side, where
          it lines the two captions up. Stacked, it is dead space under the
          chain, because the left half needs the height for its absolutely
          positioned cards and this half does not.
        */}
        <div className="md:h-[168px]">
          <div
            className="flex items-center gap-2.5 rounded-lg border px-3 py-2.5"
            style={{
              borderColor: soft('--flow-accent', 0.4),
              background: soft('--flow-accent', 0.09),
            }}
          >
            <span className="h-[7px] w-[7px] bg-accent" aria-hidden="true" />
            <span className="font-mono text-[11px] text-fg">invoice #1043</span>
            <span className="ml-auto font-mono text-[11px] text-fg-subtle">one row</span>
          </div>
          <div className="mt-3 flex flex-col gap-2 pl-4">
            {[
              ['created', 'asha'],
              ['total changed', 'musa'],
              ['approved', 'asha'],
            ].map(([what, who], i) => (
              <div key={what} className="relative flex items-center gap-3">
                {/* The link to the entry above: this is the chain. */}
                {i > 0 && (
                  <span
                    aria-hidden="true"
                    className="absolute -top-2 left-[3px] h-2 w-px"
                    style={{ background: soft('--flow-green', 0.6) }}
                  />
                )}
                <span
                  aria-hidden="true"
                  className="h-[7px] w-[7px] rounded-full"
                  style={{ background: 'var(--flow-green)' }}
                />
                <span className="font-mono text-[11px] text-fg-muted">{what}</span>
                <span className="font-mono text-[11px] text-fg-subtle">{who}</span>
              </div>
            ))}
          </div>
        </div>
        <p className="mt-4 text-body-sm text-fg-muted">
          One row, and every change to it kept in order. The entries are hash-chained, so a
          removed or edited one is detectable.
        </p>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ *
 * The strangler: modules moving one at a time over one database.
 *
 * The honest shape of a legacy replacement, and the reason the diagram is
 * worth drawing is the middle row: both applications are live at once,
 * against the same data. That is the part people do not believe until they
 * see it, and it is what makes the proposal a test rather than a bet.
 * ------------------------------------------------------------------ */
export function StranglerDiagram() {
  const modules = [
    { name: 'Invoicing', state: 'moved' },
    { name: 'Stock', state: 'moving' },
    { name: 'Payroll', state: 'old' },
    { name: 'Reports', state: 'old' },
    { name: 'Customers', state: 'old' },
  ] as const

  const TONE = {
    moved: { token: '--flow-accent', label: 'On Grit' },
    moving: { token: '--flow-amber', label: 'In progress' },
    old: { token: '--flow-neutral', label: 'Still on PHP' },
  } as const

  return (
    <div className="rounded-xl border border-border bg-surface-1 p-6 md:p-8">
      <div className="grid gap-6 md:grid-cols-[1fr_auto_1fr] md:items-center">
        {/* The old application. */}
        <div
          className="rounded-lg border p-5"
          style={{ borderColor: soft('--flow-neutral', 0.5) }}
        >
          <p className="g-eyebrow mb-1">{'{ KEEPS RUNNING }'}</p>
          <p className="text-h4 text-fg">Your PHP application</p>
          <p className="mt-2 text-body-sm text-fg-muted">
            Untouched, serving everything that has not moved yet.
          </p>
        </div>

        {/* The shared database. */}
        <div className="flex flex-col items-center gap-2 px-2">
          <svg width="56" height="64" viewBox="0 0 56 64" aria-hidden="true">
            <ellipse
              cx="28"
              cy="12"
              rx="22"
              ry="8"
              fill={soft('--flow-cyan', 0.14)}
              stroke="var(--flow-cyan)"
              strokeWidth="1.3"
            />
            <path
              d="M6 12v40c0 4.4 9.8 8 22 8s22-3.6 22-8V12"
              fill={soft('--flow-cyan', 0.08)}
              stroke="var(--flow-cyan)"
              strokeWidth="1.3"
            />
            <path
              d="M6 28c0 4.4 9.8 8 22 8s22-3.6 22-8M6 42c0 4.4 9.8 8 22 8s22-3.6 22-8"
              fill="none"
              stroke={soft('--flow-cyan', 0.55)}
              strokeWidth="1.1"
            />
          </svg>
          <span className="text-center font-mono text-[11px] leading-tight text-fg-subtle">
            one database
          </span>
        </div>

        {/* The new one. */}
        <div
          className="rounded-lg border p-5"
          style={{
            borderColor: soft('--flow-accent', 0.45),
            background: soft('--flow-accent', 0.07),
          }}
        >
          <p className="g-eyebrow mb-1">{'{ ARRIVES A MODULE AT A TIME }'}</p>
          <p className="text-h4 text-fg">The Grit application</p>
          <p className="mt-2 text-body-sm text-fg-muted">
            Behind the same sign-in, so nobody has two systems to learn.
          </p>
        </div>
      </div>

      {/* The modules, and where each one is. */}
      <div className="mt-7 border-t border-border pt-6">
        <div className="flex flex-wrap gap-2.5">
          {modules.map((m) => {
            const tone = TONE[m.state]
            return (
              <span
                key={m.name}
                className="inline-flex items-center gap-2 rounded-md border px-3 py-1.5 text-body-sm"
                style={{
                  borderColor: soft(tone.token, 0.45),
                  background: soft(tone.token, 0.08),
                }}
              >
                <i
                  aria-hidden="true"
                  className="h-[7px] w-[7px] rounded-full"
                  style={{ background: `var(${tone.token})` }}
                />
                <span className="text-fg">{m.name}</span>
                <span className="font-mono text-[11px] text-fg-subtle">{tone.label}</span>
              </span>
            )
          })}
        </div>
        <p className="mt-4 max-w-[68ch] text-body-sm text-fg-muted">
          The module names are an example. What is not an example is the shape: nothing is
          switched off until its replacement has been in real use, and a module that does not
          work out costs you that module.
        </p>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ *
 * The layers a sign-in attempt passes through.
 *
 * A funnel, because each band genuinely refuses something the one above it
 * let past, and the order is the order a request meets them. It is the
 * clearest way to make the point the section is for: these are not features
 * somebody will add, they are a stack that is already there.
 * ------------------------------------------------------------------ */
export function DefenceStack() {
  const layers = [
    { name: 'Rate limit', note: 'too many attempts from one source', token: '--flow-rose' },
    { name: 'Lockout', note: 'answers exactly like a wrong password', token: '--flow-amber' },
    { name: 'Second factor', note: 'a leaked password is not enough', token: '--flow-violet' },
    { name: 'Session', note: 'a row that can be revoked per device', token: '--flow-blue' },
    { name: 'Role', note: 'may this person touch this resource', token: '--flow-cyan' },
    { name: 'Record scope', note: 'may they touch THIS row', token: '--flow-green' },
  ]
  return (
    <div className="rounded-xl border border-border bg-surface-1 p-6 md:p-8">
      <div className="flex items-center gap-3">
        <span className="font-mono text-[11px] uppercase tracking-[0.08em] text-fg-subtle">
          a request arrives
        </span>
        <span className="h-px flex-1" style={{ background: soft('--flow-neutral', 0.4) }} />
      </div>

      <div className="mt-5 flex flex-col gap-2">
        {layers.map((layer, i) => (
          <div
            key={layer.name}
            className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-lg border px-4 py-3"
            style={{
              borderColor: soft(layer.token, 0.4),
              background: soft(layer.token, 0.07),
              // Each band is narrower than the one above: the funnel is the point.
              marginLeft: `${i * 2.2}%`,
              marginRight: `${i * 2.2}%`,
            }}
          >
            <i
              aria-hidden="true"
              className="h-[7px] w-[7px] shrink-0 rounded-full"
              style={{ background: `var(${layer.token})` }}
            />
            <span className="text-body-sm font-medium text-fg">{layer.name}</span>
            <span className="text-body-sm text-fg-muted">{layer.note}</span>
          </div>
        ))}
      </div>

      <div className="mt-5 flex items-center gap-3">
        <span className="h-px flex-1" style={{ background: soft('--flow-green', 0.45) }} />
        <span className="font-mono text-[11px] uppercase tracking-[0.08em] text-fg-subtle">
          and only then, the row
        </span>
      </div>
      <p className="mt-5 max-w-[68ch] text-body-sm text-fg-muted">
        Every band is present in a project on the day it is generated. None of them is a later
        task, which is the entire argument of this section.
      </p>
    </div>
  )
}

/* ------------------------------------------------------------------ *
 * The benchmark, twice, because throughput and latency answer different
 * questions and a reader only cares about one of them.
 *
 * Throughput is "how many people at once". Latency is "how long do I wait".
 * Drawing the same figures two ways is not padding: the second chart is the
 * one an operations lead reads, and it is a dumbbell rather than a second
 * bar chart so the two are not confused at a glance.
 * ------------------------------------------------------------------ */
export interface Scenario {
  label: string
  short: string
  rival: number
  grit: number
  ratio: string
  rivalMs: number
  gritMs: number
}

export function ThroughputChart({ scenarios }: { scenarios: Scenario[] }) {
  const peak = Math.max(...scenarios.map((s) => s.grit))
  return (
    <div>
      <h4 className="text-h4 text-fg">Requests served per second</h4>
      <p className="mt-1.5 text-caption text-fg-subtle">
        Higher is better. How many people the same hardware serves at once.
      </p>
      <div className="mt-6 flex flex-col gap-5">
        {scenarios.map((s) => (
          <div
            key={s.label}
            className="grid items-center gap-2 sm:grid-cols-[150px_minmax(0,1fr)] sm:gap-4"
          >
            <div className="text-body-sm text-fg">{s.short}</div>
            <div className="flex flex-col gap-2">
              {[
                { v: s.grit, grit: true },
                { v: s.rival, grit: false },
              ].map((row) => (
                <div
                  key={row.grit ? 'g' : 'r'}
                  className="grid grid-cols-[minmax(0,1fr)_56px] items-center gap-3"
                >
                  <div
                    className="h-[22px] min-w-[3px] rounded-sm"
                    style={{
                      width: `${(row.v / peak) * 100}%`,
                      background: row.grit
                        ? 'linear-gradient(90deg, rgb(from var(--flow-accent) r g b / 0.55), var(--flow-accent))'
                        : 'var(--chart-rival)',
                    }}
                  />
                  <span className="text-right font-mono text-[12px] tabular-nums text-fg-muted">
                    {row.v.toLocaleString('en-GB')}
                  </span>
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

export function LatencyChart({ scenarios }: { scenarios: Scenario[] }) {
  const worst = Math.max(...scenarios.map((s) => s.rivalMs))
  const pct = (ms: number) => (ms / worst) * 100
  return (
    <div>
      <h4 className="text-h4 text-fg">How long one person waits</h4>
      <p className="mt-1.5 text-caption text-fg-subtle">
        Lower is better. The median response, so half of all requests were faster than this.
      </p>
      <div className="mt-6 flex flex-col gap-5">
        {scenarios.map((s) => (
          <div
            key={s.label}
            className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 sm:grid-cols-[150px_minmax(0,1fr)_auto]"
          >
            <div className="order-1 text-body-sm text-fg">{s.short}</div>
            {/*
              The two figures live in their own column rather than beside their
              dots. Beside the dots they overlap whenever the two values are
              close: 8.0 ms against 23.9 ms rendered as one unreadable smear at
              375px. The colour, not the position, says which is which.
            */}
            <div className="order-3 col-span-2 h-[22px] sm:order-2 sm:col-span-1">
              <div className="relative h-full">
                <span
                  aria-hidden="true"
                  className="absolute left-0 right-0 top-1/2 h-px -translate-y-1/2"
                  style={{ background: soft('--flow-neutral', 0.28) }}
                />
                <span
                  aria-hidden="true"
                  className="absolute top-1/2 h-[3px] -translate-y-1/2 rounded-full"
                  style={{
                    left: `${pct(s.gritMs)}%`,
                    width: `${pct(s.rivalMs) - pct(s.gritMs)}%`,
                    background: soft('--flow-accent', 0.3),
                  }}
                />
                <i
                  aria-hidden="true"
                  className="absolute top-1/2 h-[11px] w-[11px] -translate-x-1/2 -translate-y-1/2 rounded-full ring-2 ring-bg"
                  style={{ left: `${pct(s.gritMs)}%`, background: 'var(--flow-accent)' }}
                />
                <i
                  aria-hidden="true"
                  className="absolute top-1/2 h-[11px] w-[11px] -translate-x-1/2 -translate-y-1/2 rounded-full ring-2 ring-bg"
                  style={{ left: `${pct(s.rivalMs)}%`, background: 'var(--chart-rival)' }}
                />
              </div>
            </div>
            <div className="order-2 flex items-baseline justify-self-end font-mono text-[11px] tabular-nums sm:order-3">
              <span className="w-[56px] text-right" style={{ color: 'var(--flow-accent)' }}>
                {s.gritMs.toFixed(1)} ms
              </span>
              <span className="w-[62px] text-right text-fg-subtle">{s.rivalMs.toFixed(1)} ms</span>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

export function ChartLegend() {
  return (
    <div className="flex flex-wrap gap-5 text-body-sm text-fg-muted">
      <span className="inline-flex items-center gap-2">
        <i
          aria-hidden="true"
          className="h-2.5 w-2.5 rounded-sm"
          style={{ background: 'var(--flow-accent)' }}
        />
        Grit, Go with Gin and GORM
      </span>
      <span className="inline-flex items-center gap-2">
        <i aria-hidden="true" className="h-2.5 w-2.5 rounded-sm bg-chart-rival" />
        Laravel 13, PHP 8.4
      </span>
    </div>
  )
}

/* ------------------------------------------------------------------ *
 * The stat band under the hero.
 *
 * Four measured figures, each in its own flow colour so the band carries
 * colour without any one of them becoming the brand. The figures are taken
 * with a command on the date the page states; see the page's own comment.
 * ------------------------------------------------------------------ */
export function StatBand({
  items,
}: {
  items: { figure: string; label: string; token: string }[]
}) {
  return (
    <div className="grid gap-px overflow-hidden rounded-xl border border-border bg-border sm:grid-cols-2 lg:grid-cols-4">
      {items.map((item) => (
        <div key={item.label} className="relative bg-surface-1 p-6">
          <span
            aria-hidden="true"
            className="absolute left-0 top-0 h-full w-[3px]"
            style={{ background: `var(${item.token})` }}
          />
          <div
            className="text-[40px] font-medium leading-none tracking-[-0.04em] tabular-nums"
            style={{ color: `var(${item.token})` }}
          >
            {item.figure}
          </div>
          <p className="mt-3 text-body-sm text-fg-muted">{item.label}</p>
        </div>
      ))}
    </div>
  )
}
