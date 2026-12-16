package scaffold

// The uploads the scanner refused, as a screen.
//
// A threat that is only in a log is a threat nobody reads. The useful
// questions are not "what happened at 14:02" but "is this the same file
// arriving again" and "is this one client", and both of those are a pivot
// rather than a scroll: by content hash, and by client fingerprint. So the
// list is filtered by exactly those two things, and the summary above it
// exists to answer "is anything happening" without reading the list at all.
//
// The row that matters most on this page is not a refusal. It is a suspicious
// verdict that policy allowed, because that file is in the bucket right now.
// Those are counted separately and called out.

func adminThreatsPage() string {
	return `"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/chrome/PageHeader";
import { apiClient } from "@/lib/api-client";
// Only what this page draws, and only names @/lib/icons actually re-exports:
// ShieldAlert and FileWarning are in no icon map, so importing them would
// fail the admin build rather than fall back to anything.
import { ShieldCheck, Search } from "@/lib/icons";
import { Pill, type PillTone } from "@/components/ui/pill";
import { Note } from "@/components/ui/note";
import { EmptyState } from "@/components/ui/empty-state";
import { Segmented } from "@/components/ui/segmented";
import { inputClasses } from "@/components/ui/input";

interface ThreatEvent {
  id: string;
  user_id?: string;
  ip_address: string;
  user_agent?: string;
  fingerprint: string;
  request_id?: string;
  route: string;
  filename: string;
  declared_mime: string;
  detected_kind: string;
  size: number;
  sha256: string;
  verdict: string;
  rule: string;
  detail: string;
  scanner: string;
  action: string;
  quarantine_key?: string;
  created_at: string;
}

interface Bucket {
  key: string;
  count: number;
}

interface ThreatSummary {
  total: number;
  malicious: number;
  suspicious: number;
  allowed: number;
  last_24h: number;
  by_rule: Bucket[] | null;
  top_clients: Bucket[] | null;
  clamav: boolean;
  block_suspicious: boolean;
  quarantine: boolean;
}

const VERDICT_TONE: Record<string, PillTone> = {
  malicious: "bad",
  suspicious: "warn",
  clean: "good",
};

function useThreatSummary() {
  return useQuery<ThreatSummary>({
    queryKey: ["threats", "summary"],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/v1/admin/threats/summary");
      return data.data;
    },
  });
}

function useThreats(filters: { verdict: string; search: string }) {
  return useQuery({
    queryKey: ["threats", filters],
    queryFn: async () => {
      const params = new URLSearchParams({ page_size: "50" });
      if (filters.verdict !== "all") params.set("verdict", filters.verdict);
      // One box, two pivots. A 64-character hex string is a file hash and a
      // 32-character one is a client fingerprint, so there is no need to make
      // somebody choose which field they are pasting into.
      const term = filters.search.trim();
      if (/^[0-9a-f]{64}$/i.test(term)) params.set("sha256", term.toLowerCase());
      else if (/^[0-9a-f]{32}$/i.test(term)) params.set("fingerprint", term.toLowerCase());
      else if (term) params.set("rule", term);
      const { data } = await apiClient.get("/api/v1/admin/threats?" + params.toString());
      return data as { data: ThreatEvent[]; meta: { total: number } };
    },
  });
}

function bytes(n: number): string {
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(0) + " KB";
  return (n / (1024 * 1024)).toFixed(1) + " MB";
}

export default function ThreatsPage() {
  const [verdict, setVerdict] = useState("all");
  const [search, setSearch] = useState("");
  const summary = useThreatSummary();
  const list = useThreats({ verdict, search });

  const rows = list.data?.data ?? [];
  const s = summary.data;

  return (
    <div>
      <PageHeader
        title="Upload threats"
        subtitle="Files the scanner refused or flagged. Every check reads the bytes, so a renamed executable is caught whatever its name and content type claim."
      />

      <div className="space-y-6">
        {/* What is switched on. Shown before the counts, because a page of
            zeros means something different depending on this. */}
        <section className="rounded-2xl border border-border bg-bg-elevated p-5">
          <div className="flex flex-wrap items-center gap-3">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-text" aria-hidden="true">
              <ShieldCheck className="h-4 w-4" />
            </span>
            <div className="min-w-0 flex-1">
              <h2 className="text-[15px] font-semibold text-foreground">Scanning</h2>
              <p className="mt-0.5 text-[13px] text-text-secondary">
                Signature checks always run and cannot be switched off. The rest is configuration.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Pill tone="good" dot>Signatures</Pill>
              <Pill tone={s?.clamav ? "good" : "neutral"} dot>
                {s?.clamav ? "ClamAV" : "No ClamAV"}
              </Pill>
              <Pill tone={s?.block_suspicious ? "good" : "warn"} dot>
                {s?.block_suspicious ? "Suspicious refused" : "Suspicious allowed"}
              </Pill>
              <Pill tone={s?.quarantine ? "good" : "neutral"} dot>
                {s?.quarantine ? "Quarantine on" : "No quarantine"}
              </Pill>
            </div>
          </div>
          {s && !s.clamav && (
            <Note className="mt-4">
              ClamAV is not configured, so nothing here knows named malware families. The signature
              checks still catch renamed executables, web shells, polyglots and macro documents. Set
              CLAMAV_ADDR to add the layer that recognises specific malware.
            </Note>
          )}
        </section>

        {/* The counts. Four numbers, and the third one is the point. */}
        {s && (
          <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {[
              { label: "Refused", value: s.malicious, tone: "bad" as PillTone, hint: "Certain. Nothing was stored." },
              { label: "Flagged", value: s.suspicious, tone: "warn" as PillTone, hint: "A judgement call." },
              { label: "Flagged and kept", value: s.allowed, tone: s.allowed > 0 ? "warn" : "neutral" as PillTone, hint: "These files are in storage." },
              { label: "Last 24 hours", value: s.last_24h, tone: "neutral" as PillTone, hint: "Across every verdict." },
            ].map((card) => (
              <div key={card.label} className="rounded-2xl border border-border bg-bg-elevated p-5">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[13px] text-text-secondary">{card.label}</span>
                  {card.value > 0 && (
                    <Pill tone={card.tone} dot>
                      {card.value.toLocaleString()}
                    </Pill>
                  )}
                </div>
                <p className="mt-2 text-2xl font-semibold tabular-nums text-foreground">
                  {card.value.toLocaleString()}
                </p>
                <p className="mt-1 text-xs text-text-muted">{card.hint}</p>
              </div>
            ))}
          </section>
        )}

        {/* What is being tried, and who is trying it. Two lists, because they
            answer different questions and the second one is the one that says
            "this is deliberate" rather than "somebody uploaded the wrong file". */}
        {s && ((s.by_rule?.length ?? 0) > 0 || (s.top_clients?.length ?? 0) > 0) && (
          <section className="grid gap-4 lg:grid-cols-2">
            {(s.by_rule?.length ?? 0) > 0 && (
              <div className="rounded-2xl border border-border bg-bg-elevated p-5">
                <h3 className="text-[15px] font-semibold text-foreground">What is being tried</h3>
                <ul className="mt-3 space-y-2">
                  {s.by_rule!.map((b) => (
                    <li key={b.key} className="flex items-center justify-between gap-3 text-sm">
                      <code className="truncate text-foreground">{b.key}</code>
                      <span className="shrink-0 tabular-nums text-text-secondary">{b.count}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {(s.top_clients?.length ?? 0) > 0 && (
              <div className="rounded-2xl border border-border bg-bg-elevated p-5">
                <h3 className="text-[15px] font-semibold text-foreground">Repeat clients</h3>
                <p className="mt-0.5 text-[13px] text-text-secondary">
                  One refusal is somebody's mistake. Twenty under one fingerprint is not.
                </p>
                <ul className="mt-3 space-y-2">
                  {s.top_clients!.map((b) => (
                    <li key={b.key} className="flex items-center justify-between gap-3 text-sm">
                      <button
                        type="button"
                        onClick={() => setSearch(b.key)}
                        className="truncate text-left font-mono text-xs text-accent-text hover:underline"
                      >
                        {b.key}
                      </button>
                      <span className="shrink-0 tabular-nums text-text-secondary">{b.count}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </section>
        )}

        {/* The list. */}
        <section className="rounded-2xl border border-border bg-bg-elevated">
          <div className="flex flex-wrap items-center gap-3 border-b border-border p-4">
            <Segmented
              label="Verdict"
              value={verdict}
              onChange={setVerdict}
              options={[
                { value: "all", label: "All" },
                { value: "malicious", label: "Refused" },
                { value: "suspicious", label: "Flagged" },
              ]}
            />
            <div className="relative min-w-[16rem] flex-1">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted" />
              <input
                className={inputClasses() + " pl-9"}
                placeholder="A file hash, a client fingerprint, or a rule"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </div>
          </div>

          {list.isLoading ? (
            <p className="p-8 text-center text-sm text-text-secondary">Loading…</p>
          ) : rows.length === 0 ? (
            <EmptyState
              icon={<ShieldCheck className="h-6 w-6" />}
              title={search || verdict !== "all" ? "Nothing matches" : "No threats recorded"}
              description={
                search || verdict !== "all"
                  ? "Try a different filter."
                  : "Every upload so far has passed. This page fills itself in when one does not."
              }
            />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-border text-left text-xs uppercase tracking-wide text-text-muted">
                    <th className="p-3 font-medium">When</th>
                    <th className="p-3 font-medium">Verdict</th>
                    <th className="p-3 font-medium">What arrived</th>
                    <th className="p-3 font-medium">Rule</th>
                    <th className="p-3 font-medium">Client</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((t) => (
                    <tr key={t.id} className="border-b border-border/60 last:border-0 align-top">
                      <td className="whitespace-nowrap p-3 text-xs text-text-secondary">
                        {new Date(t.created_at).toLocaleString()}
                      </td>
                      <td className="p-3">
                        <div className="flex flex-col gap-1">
                          <Pill tone={VERDICT_TONE[t.verdict] ?? "neutral"} dot>
                            {t.verdict}
                          </Pill>
                          {t.action === "allowed" && (
                            <span className="text-[11px] text-warning">kept in storage</span>
                          )}
                        </div>
                      </td>
                      <td className="max-w-xs p-3">
                        {/* The filename is attacker-controlled, so it is
                            rendered as text in a truncating cell and never as
                            a link or a title attribute. */}
                        <p className="truncate font-medium text-foreground">{t.filename || "(no name)"}</p>
                        <p className="mt-0.5 text-xs text-text-secondary">{t.detected_kind}</p>
                        <p className="mt-0.5 text-xs text-text-muted">
                          {bytes(t.size)}
                          {" · "}
                          <button
                            type="button"
                            onClick={() => setSearch(t.sha256)}
                            className="font-mono text-accent-text hover:underline"
                            title="Find every attempt with these exact bytes"
                          >
                            {t.sha256.slice(0, 12)}
                          </button>
                        </p>
                      </td>
                      <td className="max-w-sm p-3">
                        <code className="text-xs text-foreground">{t.rule}</code>
                        <p className="mt-0.5 text-xs text-text-secondary">{t.detail}</p>
                        <p className="mt-0.5 text-[11px] text-text-muted">via {t.scanner}</p>
                      </td>
                      <td className="p-3 text-xs">
                        <button
                          type="button"
                          onClick={() => setSearch(t.fingerprint)}
                          className="font-mono text-accent-text hover:underline"
                          title="Find everything this client tried"
                        >
                          {t.fingerprint.slice(0, 12)}
                        </button>
                        <p className="mt-0.5 text-text-secondary">{t.ip_address}</p>
                        {t.user_id && <p className="mt-0.5 text-text-muted">user {t.user_id.slice(0, 8)}</p>}
                        <p className="mt-0.5 text-text-muted">{t.route}</p>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
`
}
