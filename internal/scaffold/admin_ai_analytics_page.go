package scaffold

// What the assistant and the agents did, how well, and what it cost.
//
// Every figure is counted from rows the application wrote itself. The one
// figure that can be missing is cost, because only some gateways report one,
// and the screen says so rather than showing a zero that looks measured. A
// spend figure somebody puts in a budget has to come from whoever is
// charging.
//
// The charts are two bar rows drawn with divs. A chart library for sixty bars
// is 90KB and a dependency on a page most people open once a week, and the
// thing people read off these is the shape: which days were busy, and whether
// anything is climbing.

// adminAIAnalyticsPage emits app/(dashboard)/system/ai-analytics/page.tsx.
func adminAIAnalyticsPage() string {
	return `"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { apiClient } from "@/lib/api-client";
import { PageHeader } from "@/components/chrome/PageHeader";

interface Totals {
  questions: number;
  conversations: number;
  tool_calls: number;
  tool_calls_ok: number;
  from_agents: number;
  input_tokens: number;
  output_tokens: number;
  median_ms: number;
  slowest_ms: number;
  cost_micros?: number;
}

interface Day {
  day: string;
  questions: number;
  tool_calls: number;
  cost_micros: number;
}

interface ToolRow {
  tool: string;
  calls: number;
  ok: number;
  from_agents: number;
  median_ms: number;
}

interface PersonRow {
  user_id: string;
  name: string;
  email: string;
  questions: number;
  tool_calls: number;
  cost_micros: number;
}

interface ModelRow {
  model: string;
  provider: string;
  questions: number;
  cost_micros: number;
}

interface Report {
  days: number;
  totals: Totals;
  by_day: Day[];
  tools: ToolRow[];
  people: PersonRow[];
  models: ModelRow[];
  has_cost: boolean;
}

const WINDOWS = [7, 30, 90];

export default function AIAnalyticsPage() {
  const [days, setDays] = useState(30);

  const report = useQuery<Report>({
    queryKey: ["ai", "analytics", days],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/ai/analytics?days=" + days);
      return data.data as Report;
    },
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="AI analytics"
        subtitle="What the assistant and your connected agents did, how well, and what it cost."
        actions={
          <div className="inline-flex rounded-lg border border-border p-0.5">
            {WINDOWS.map((option) => (
              <button
                key={option}
                type="button"
                onClick={() => setDays(option)}
                aria-pressed={days === option}
                className={
                  "rounded-md px-3 py-1.5 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 " +
                  (days === option
                    ? "bg-bg-elevated text-foreground"
                    : "text-text-secondary hover:text-foreground")
                }
              >
                {option} days
              </button>
            ))}
          </div>
        }
      />

      {report.isLoading ? <Skeleton /> : null}

      {report.data ? (
        <>
          {/* Belt as well as braces. The API sends empty lists now, but an
              admin can be newer than the API it talks to during an upgrade,
              and reading .length off a null here takes the whole page to its
              error boundary rather than showing one empty card. */}
          <Tiles report={report.data} />
          <div className="grid gap-4 lg:grid-cols-2">
            <Bars
              title="Questions by day"
              subtitle={range(report.data.by_day ?? [])}
              values={(report.data.by_day ?? []).map((day) => day.questions)}
              labels={(report.data.by_day ?? []).map((day) => day.day)}
            />
            {report.data.has_cost ? (
              <Bars
                title="Spend by day"
                subtitle="As the gateway reported it"
                values={(report.data.by_day ?? []).map((day) => day.cost_micros)}
                labels={(report.data.by_day ?? []).map((day) => day.day)}
                format={money}
                accent
              />
            ) : (
              <Bars
                title="Tool calls by day"
                subtitle={range(report.data.by_day ?? [])}
                values={(report.data.by_day ?? []).map((day) => day.tool_calls)}
                labels={(report.data.by_day ?? []).map((day) => day.day)}
                accent
              />
            )}
          </div>
          <div className="grid gap-4 lg:grid-cols-2">
            <Tools rows={report.data.tools ?? []} />
            <People rows={report.data.people ?? []} hasCost={report.data.has_cost} />
          </div>
          {(report.data.models ?? []).length > 0 ? <Models rows={report.data.models} /> : null}
        </>
      ) : null}
    </div>
  );
}

// ---------------------------------------------------------------------------

function Tiles({ report }: { report: Report }) {
  const { totals } = report;
  const worked =
    totals.tool_calls === 0 ? null : Math.round((totals.tool_calls_ok / totals.tool_calls) * 100);

  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <Tile
        label="Questions asked"
        value={String(totals.questions)}
        note={
          totals.conversations === 0
            ? "Nobody has asked yet"
            : totals.conversations + (totals.conversations === 1 ? " conversation" : " conversations")
        }
      />
      <Tile
        label="Tool calls that worked"
        value={worked === null ? "None yet" : worked + "%"}
        note={
          totals.tool_calls === 0
            ? "No tool has been called"
            : totals.tool_calls +
              " calls, " +
              (totals.tool_calls - totals.tool_calls_ok) +
              " refused, " +
              totals.from_agents +
              " from agents"
        }
        tone={worked !== null && worked < 90 ? "warning" : "normal"}
      />
      <Tile
        label="Time to answer"
        value={totals.median_ms === 0 ? "None yet" : seconds(totals.median_ms)}
        note={
          totals.slowest_ms === 0
            ? "Nothing measured"
            : "Typical question. The slowest took " + seconds(totals.slowest_ms)
        }
      />
      {/* Cost last, and only when a gateway reported one. A zero here would
          be read as "it is free", which is a different claim from "nobody
          told us". */}
      {report.has_cost ? (
        <Tile
          label="Spent"
          value={money(totals.cost_micros ?? 0)}
          note={"Over " + report.days + " days, as the gateway reported it"}
        />
      ) : (
        <Tile
          label="Tokens"
          value={compact(totals.input_tokens + totals.output_tokens)}
          note={
            compact(totals.input_tokens) +
            " read, " +
            compact(totals.output_tokens) +
            " written. This gateway reports no cost."
          }
        />
      )}
    </div>
  );
}

function Tile({
  label,
  value,
  note,
  tone = "normal",
}: {
  label: string;
  value: string;
  note: string;
  tone?: "normal" | "warning";
}) {
  return (
    <div className="rounded-xl border border-border bg-bg-elevated p-5">
      <p className="text-sm text-text-secondary">{label}</p>
      <p
        className={
          "mt-2 text-3xl font-semibold tabular-nums " +
          (tone === "warning" ? "text-warning" : "text-foreground")
        }
      >
        {value}
      </p>
      <p className="mt-1 text-xs leading-relaxed text-text-muted">{note}</p>
    </div>
  );
}

// ---------------------------------------------------------------------------

function Bars({
  title,
  subtitle,
  values,
  labels,
  format = (value: number) => String(value),
  accent = false,
}: {
  title: string;
  subtitle: string;
  values: number[];
  labels: string[];
  format?: (value: number) => string;
  accent?: boolean;
}) {
  const highest = Math.max(1, ...values);
  const total = values.reduce((sum, value) => sum + value, 0);

  return (
    <div className="rounded-xl border border-border bg-bg-elevated p-5">
      <p className="text-sm font-medium text-foreground">{title}</p>
      <p className="mt-0.5 text-xs text-text-muted">{subtitle}</p>

      {total === 0 ? (
        <p className="mt-6 text-sm text-text-muted">Nothing in this window.</p>
      ) : (
        <div className="mt-5 flex h-32 items-end gap-[3px]">
          {values.map((value, index) => (
            <div
              key={labels[index]}
              // The bar is a div with a height, and the title is the whole
              // tooltip: a charting library for sixty bars is 90KB on a page
              // somebody opens once a week.
              title={labels[index] + ": " + format(value)}
              style={{ height: Math.max(2, Math.round((value / highest) * 100)) + "%" }}
              className={
                "min-w-[3px] flex-1 rounded-sm " +
                (accent ? "bg-success/70" : "bg-text-muted/50")
              }
            />
          ))}
        </div>
      )}

      {labels.length > 0 ? (
        <div className="mt-2 flex justify-between font-mono text-[11px] text-text-muted">
          <span>{labels[0]}</span>
          <span>{labels[labels.length - 1]}</span>
        </div>
      ) : null}
    </div>
  );
}

// ---------------------------------------------------------------------------

function Tools({ rows }: { rows: ToolRow[] }) {
  return (
    <Card title="Tools" subtitle="The most used first">
      {rows.length === 0 ? (
        <Empty>No tool has been called in this window.</Empty>
      ) : (
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-border text-xs text-text-muted">
              <th className="px-4 py-2 text-left font-medium">Tool</th>
              <th className="px-4 py-2 text-right font-medium">Calls</th>
              <th className="px-4 py-2 text-right font-medium">Worked</th>
              <th className="px-4 py-2 text-right font-medium">Typical</th>
            </tr>
          </thead>
          <tbody>
            {rows.slice(0, 12).map((row) => {
              const worked = Math.round((row.ok / Math.max(1, row.calls)) * 100);
              return (
                <tr key={row.tool} className="border-b border-border last:border-0">
                  <td className="px-4 py-2">
                    <span className="font-mono text-xs text-foreground">{row.tool}</span>
                    {row.from_agents > 0 ? (
                      <span className="ml-2 text-xs text-text-muted">
                        {row.from_agents} from agents
                      </span>
                    ) : null}
                  </td>
                  <td className="px-4 py-2 text-right tabular-nums text-foreground">{row.calls}</td>
                  <td
                    className={
                      "px-4 py-2 text-right tabular-nums " +
                      (worked === 100 ? "text-success" : "text-warning")
                    }
                  >
                    {worked}%
                  </td>
                  <td className="px-4 py-2 text-right tabular-nums text-text-secondary">
                    {row.median_ms} ms
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
    </Card>
  );
}

function People({ rows, hasCost }: { rows: PersonRow[]; hasCost: boolean }) {
  return (
    <Card title="People" subtitle={hasCost ? "Who asks, and what it cost" : "Who asks"}>
      {rows.length === 0 ? (
        <Empty>Nobody has used the assistant in this window.</Empty>
      ) : (
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-border text-xs text-text-muted">
              <th className="px-4 py-2 text-left font-medium">Person</th>
              <th className="px-4 py-2 text-right font-medium">Questions</th>
              <th className="px-4 py-2 text-right font-medium">Tool calls</th>
              {hasCost ? <th className="px-4 py-2 text-right font-medium">Spent</th> : null}
            </tr>
          </thead>
          <tbody>
            {rows.slice(0, 12).map((row) => (
              <tr key={row.user_id} className="border-b border-border last:border-0">
                <td className="px-4 py-2">
                  <span className="text-foreground">{row.name}</span>
                  {row.email ? (
                    <span className="ml-2 text-xs text-text-muted">{row.email}</span>
                  ) : null}
                </td>
                <td className="px-4 py-2 text-right tabular-nums text-foreground">{row.questions}</td>
                <td className="px-4 py-2 text-right tabular-nums text-text-secondary">
                  {row.tool_calls}
                </td>
                {hasCost ? (
                  <td className="px-4 py-2 text-right tabular-nums text-text-secondary">
                    {money(row.cost_micros)}
                  </td>
                ) : null}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}

function Models({ rows }: { rows: ModelRow[] }) {
  return (
    <Card title="Models" subtitle="What answered">
      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-border text-xs text-text-muted">
            <th className="px-4 py-2 text-left font-medium">Model</th>
            <th className="px-4 py-2 text-left font-medium">Gateway</th>
            <th className="px-4 py-2 text-right font-medium">Questions</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.model} className="border-b border-border last:border-0">
              <td className="px-4 py-2 font-mono text-xs text-foreground">{row.model}</td>
              <td className="px-4 py-2 text-text-secondary">{row.provider}</td>
              <td className="px-4 py-2 text-right tabular-nums text-foreground">{row.questions}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  );
}

function Card({
  title,
  subtitle,
  children,
}: {
  title: string;
  subtitle: string;
  children: React.ReactNode;
}) {
  return (
    <div className="overflow-hidden rounded-xl border border-border bg-bg-elevated">
      <div className="border-b border-border px-5 py-4">
        <p className="text-sm font-medium text-foreground">{title}</p>
        <p className="mt-0.5 text-xs text-text-muted">{subtitle}</p>
      </div>
      {children}
    </div>
  );
}

function Empty({ children }: { children: React.ReactNode }) {
  return <p className="px-5 py-8 text-center text-sm text-text-muted">{children}</p>;
}

function Skeleton() {
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4" aria-hidden="true">
      {[0, 1, 2, 3].map((index) => (
        // The tile's real shape, not a grey line: a skeleton that mirrors
        // only the height still moves everything when the content lands.
        <div key={index} className="rounded-xl border border-border bg-bg-elevated p-5">
          <div className="h-4 w-28 animate-pulse rounded bg-bg-hover" />
          <div className="mt-3 h-8 w-20 animate-pulse rounded bg-bg-hover" />
          <div className="mt-2 h-3 w-36 animate-pulse rounded bg-bg-hover" />
        </div>
      ))}
    </div>
  );
}

// ---------------------------------------------------------------------------

function range(days: Day[]): string {
  if (days.length === 0) {
    return "";
  }
  return days[0].day + " to " + days[days.length - 1].day;
}

// money renders the gateway's own figure. Micros in, two decimals out, with
// no currency symbol: the gateway bills in its currency and this does not
// know which one, and a wrong symbol on a money figure is worse than none.
function money(micros: number): string {
  return (micros / 1000000).toFixed(2);
}

function seconds(ms: number): string {
  if (ms < 1000) {
    return ms + " ms";
  }
  return (ms / 1000).toFixed(1) + " s";
}

function compact(value: number): string {
  if (value < 1000) {
    return String(value);
  }
  if (value < 1000000) {
    return (value / 1000).toFixed(1) + "k";
  }
  return (value / 1000000).toFixed(2) + "M";
}
`
}
