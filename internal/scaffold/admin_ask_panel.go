package scaffold

// The chat panel, and the one idea that keeps it small.
//
// The assistant returns two things: a sentence, and the raw output of every
// tool it called. The sentence is the model's. The data is the application's,
// and the panel draws it rather than trusting the sentence to describe it.
//
// That division is what stops this growing a component per tool. The envelope
// every Grit endpoint already returns is structured enough to render blind: a
// data array is a table, a data object is a record, and meta carries the
// count. So the panel switches on the shape of the answer, not on which tool
// produced it, and a resource generated next month renders correctly without
// anybody touching this file.
//
// It also means the figures on screen are the API's, not the model's. If the
// sentence and the table disagree, the table is right, and the person can see
// both. A chat that only paraphrases its tools is a chat you have to take on
// trust.

// adminAskPanel emits components/ai/AskPanel.tsx.
func adminAskPanel() string {
	return `"use client";

import { useEffect, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { AlertTriangle, Loader2, Send, Sparkles, X } from "lucide-react";

import { apiClient } from "@/lib/api-client";
import { Button } from "@/components/ui/button";
import { ToolOutput } from "./ToolOutput";

interface Step {
  tool: string;
  args?: Record<string, unknown>;
  output?: string;
  failed?: boolean;
}

interface Answer {
  text: string;
  steps: Step[];
  truncated: boolean;
  // Counted by the API from the tool results, not taken from the sentence.
  refused: number;
}

interface Exchange {
  question: string;
  answer?: Answer;
  error?: string;
}

// Questions worth putting in front of somebody who has never used this.
//
// Deliberately about the data rather than about the assistant: "what can you
// do" is the question an empty chat box invites and the least useful one to
// answer, because the honest answer is a list of tool names.
const EXAMPLES = [
  "How many users signed up this month?",
  "Show me the most recent blog posts",
  "Which records were created today?",
];

export function AskPanel({ onClose, writes }: { onClose: () => void; writes: boolean }) {
  const [question, setQuestion] = useState("");
  const [thread, setThread] = useState<Exchange[]>([]);
  const endRef = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLElement>(null);
  const box = useRef<HTMLTextAreaElement>(null);

  const ask = useMutation({
    mutationFn: async (text: string) => {
      const { data } = await apiClient.post("/api/ai/ask", { question: text });
      return data.data as Answer;
    },
  });

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [thread, ask.isPending]);

  // Focus starts in the box, which is the only thing anybody opened this to
  // do. Without it the first keystroke goes to the page behind the scrim.
  useEffect(() => {
    box.current?.focus();
  }, []);

  // Tab stays inside, which is what aria-modal promises and what a scrim
  // implies. The same containment the admin's other dialogs use.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Tab") {
        return;
      }
      const stops = panel.current?.querySelectorAll<HTMLElement>(
        "textarea, input, button:not([disabled]), [href], [tabindex]:not([tabindex='-1'])",
      );
      if (!stops || stops.length === 0) {
        return;
      }
      const first = stops[0];
      const last = stops[stops.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  const send = () => {
    const text = question.trim();
    if (text === "" || ask.isPending) {
      return;
    }
    setQuestion("");
    setThread((current) => [...current, { question: text }]);
    ask.mutate(text, {
      onSuccess: (answer) =>
        setThread((current) => replaceLast(current, { answer })),
      onError: (err: unknown) =>
        setThread((current) => replaceLast(current, { error: messageFor(err) })),
    });
  };

  return (
    <aside
      ref={panel}
      role="dialog"
      aria-modal="true"
      aria-label="Ask about your data"
      className="fixed inset-y-0 right-0 z-50 flex w-full max-w-xl flex-col border-l border-border bg-background shadow-2xl"
    >
      <header className="flex shrink-0 items-center justify-between gap-3 border-b border-border px-5 py-3.5">
        <span className="flex items-center gap-2 text-sm font-semibold text-foreground">
          <Sparkles className="h-4 w-4 text-accent" aria-hidden="true" />
          Ask
        </span>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close"
          className="inline-flex h-8 w-8 items-center justify-center rounded-md text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          <X className="h-4 w-4" aria-hidden="true" />
        </button>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5">
        {thread.length === 0 ? (
          <div className="pt-8 text-center">
            <Sparkles className="mx-auto h-8 w-8 text-text-muted" aria-hidden="true" />
            <p className="mt-3 text-sm font-medium text-foreground">Ask about your data</p>
            <p className="mx-auto mt-1 max-w-xs text-sm leading-relaxed text-text-secondary">
              Answers come from this application, not from the model{"'"}s memory,
              and only from what you are allowed to see.
            </p>
            {/* What it may do, said before somebody asks it to do the other
                thing. Reading this after a refusal is reading it too late. */}
            <p className="mx-auto mt-2 max-w-xs text-sm leading-relaxed text-text-muted">
              {writes
                ? "It can change things here, and will say what it is about to change before it does."
                : "It can read. It cannot change anything."}
            </p>
            <div className="mt-5 space-y-2">
              {EXAMPLES.map((example) => (
                <button
                  key={example}
                  type="button"
                  onClick={() => setQuestion(example)}
                  className="block w-full rounded-lg border border-border px-3 py-2 text-left text-sm text-text-secondary transition-colors hover:border-accent/40 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
                >
                  {example}
                </button>
              ))}
            </div>
          </div>
        ) : (
          <div className="space-y-6">
            {thread.map((exchange, index) => (
              <ExchangeView key={index} exchange={exchange} />
            ))}
            {ask.isPending ? <Thinking /> : null}
          </div>
        )}
        <div ref={endRef} />
      </div>

      <div className="shrink-0 border-t border-border p-4">
        <div className="flex items-end gap-2">
          <textarea
            ref={box}
            value={question}
            onChange={(event) => setQuestion(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.shiftKey) {
                event.preventDefault();
                send();
              }
            }}
            rows={1}
            aria-label="Your question"
            placeholder="Ask a question"
            className="max-h-32 min-h-[2.5rem] flex-1 resize-y rounded-lg border border-border bg-background px-3 py-2 text-sm text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
          />
          {/* The shared primitive, so a button swap reaches this one too,
              and so busy is handled the way the rest of the panel's buttons
              handle it: colour kept, spinner swapped in, still focusable. */}
          <Button
            size="icon"
            onClick={send}
            loading={ask.isPending}
            disabled={question.trim() === ""}
            aria-label="Send"
          >
            <Send className="h-4 w-4" aria-hidden="true" />
          </Button>
        </div>
      </div>
    </aside>
  );
}

function replaceLast(thread: Exchange[], patch: Partial<Exchange>): Exchange[] {
  if (thread.length === 0) {
    return thread;
  }
  const next = thread.slice();
  next[next.length - 1] = { ...next[next.length - 1], ...patch };
  return next;
}

function messageFor(err: unknown): string {
  const typed = err as { response?: { data?: { error?: { message?: string } } } };
  return (
    typed.response?.data?.error?.message ??
    "The assistant could not be reached. Nothing was changed."
  );
}

function Thinking() {
  return (
    <p className="flex items-center gap-2 text-sm text-text-secondary">
      <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
      Reading your data
    </p>
  );
}

function ExchangeView({ exchange }: { exchange: Exchange }) {
  return (
    <div className="space-y-3">
      <p className="ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-sm bg-accent px-3.5 py-2 text-sm text-accent-fg">
        {exchange.question}
      </p>

      {exchange.error ? (
        // Not red. A model that could not be reached is not the person's
        // mistake, and an alarm colour makes them think they broke something.
        <p className="text-sm leading-relaxed text-text-secondary">{exchange.error}</p>
      ) : null}

      {exchange.answer ? (
        <>
          {exchange.answer.steps.map((step, index) => (
            <ToolOutput key={index} tool={step.tool} output={step.output} failed={step.failed} />
          ))}
          {exchange.answer.text ? (
            <p className="text-sm leading-relaxed text-foreground">{exchange.answer.text}</p>
          ) : null}
          {/* Above the model's sentence in importance, because the sentence
              can be wrong about this and the count cannot. Asked to create ten
              records against an endpoint that answered 404 ten times, a model
              will tell you it created ten records. */}
          {exchange.answer.refused > 0 ? (
            <p className="flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/5 px-3 py-2 text-sm leading-relaxed text-text-secondary">
              <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warning" aria-hidden="true" />
              <span>
                {exchange.answer.refused === 1
                  ? "One action was refused, so this answer may describe work that did not happen."
                  : exchange.answer.refused +
                    " actions were refused, so this answer may describe work that did not happen."}
              </span>
            </p>
          ) : null}
          {exchange.answer.truncated ? (
            <p className="text-xs leading-relaxed text-text-muted">
              It stopped after several steps, so this may be part of an answer.
              Try asking for one thing at a time.
            </p>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
`
}

// adminToolOutput emits components/ai/ToolOutput.tsx.
//
// One component for every tool there will ever be, because it reads the
// envelope rather than the tool name. See the file comment above.
func adminToolOutput() string {
	return `"use client";

import { useState } from "react";
import { AlertTriangle, ChevronDown, ChevronRight } from "lucide-react";

// Columns nobody asked to see. They are in almost every row and they push the
// one column somebody actually wanted off the side of a narrow panel.
const NOISY = new Set([
  "id",
  "created_at",
  "updated_at",
  "deleted_at",
  "archived_at",
  "version",
  "user_id",
  "organization_id",
]);

// Three, because the panel is about 500px wide and a fourth column turns
// every cell into an ellipsis. A table nobody can read is not more
// informative than a narrower one that they can.
const MAX_COLUMNS = 3;
const MAX_ROWS = 8;

// Past this, a value is a document rather than a field. A body column in a
// four-column table is the worst thing on screen: it is markup, it is long,
// and it pushes the column somebody actually asked about off the right edge.
// Measured across the rows on screen rather than guessed from column names,
// because "notes" is short in one application and an essay in the next.
const MAX_CELL = 48;

interface Envelope {
  data?: unknown;
  meta?: { total?: number; page?: number; page_size?: number };
  message?: string;
}

export function ToolOutput({
  tool,
  output,
  failed,
}: {
  tool: string;
  output?: string;
  failed?: boolean;
}) {
  if (!output) {
    return null;
  }

  if (failed) {
    return (
      <div className="rounded-lg border border-border bg-bg-secondary px-3.5 py-3">
        <p className="flex items-start gap-2 text-sm leading-relaxed text-text-secondary">
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warning" aria-hidden="true" />
          <span>
            <span className="font-mono text-xs text-foreground">{tool}</span> could not
            run. The assistant was told why and will say so.
          </span>
        </p>
      </div>
    );
  }

  let envelope: Envelope | null = null;
  try {
    envelope = JSON.parse(output) as Envelope;
  } catch {
    envelope = null;
  }

  // Not JSON, so it is one of the tools that answers in prose, such as
  // get_skill. Show it as prose.
  if (!envelope || typeof envelope !== "object") {
    return <Prose tool={tool} text={output} />;
  }

  if (Array.isArray(envelope.data)) {
    return <Table tool={tool} rows={envelope.data as Record<string, unknown>[]} meta={envelope.meta} />;
  }
  if (envelope.data && typeof envelope.data === "object") {
    return <Record tool={tool} row={envelope.data as Record<string, unknown>} />;
  }
  return <Prose tool={tool} text={output} />;
}

function Shell({ tool, children }: { tool: string; children: React.ReactNode }) {
  return (
    <div className="overflow-hidden rounded-lg border border-border bg-bg-secondary">
      <p className="border-b border-border px-3.5 py-2 font-mono text-xs text-text-muted">{tool}</p>
      {children}
    </div>
  );
}

function Prose({ tool, text }: { tool: string; text: string }) {
  const [open, setOpen] = useState(false);
  const short = text.length <= 400;
  return (
    <Shell tool={tool}>
      <div className="px-3.5 py-3">
        <p className="whitespace-pre-wrap text-sm leading-relaxed text-text-secondary">
          {short || open ? text : text.slice(0, 400) + "..."}
        </p>
        {short ? null : (
          <button
            type="button"
            onClick={() => setOpen((value) => !value)}
            className="mt-2 inline-flex items-center gap-1 rounded text-xs font-medium text-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
          >
            {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
            {open ? "Show less" : "Show all"}
          </button>
        )}
      </div>
    </Shell>
  );
}

function Table({
  tool,
  rows,
  meta,
}: {
  tool: string;
  rows: Record<string, unknown>[];
  meta?: { total?: number };
}) {
  if (rows.length === 0) {
    return (
      <Shell tool={tool}>
        <p className="px-3.5 py-3 text-sm text-text-secondary">Nothing matched.</p>
      </Shell>
    );
  }

  const shown = rows.slice(0, MAX_ROWS);
  const columns = chooseColumns(shown);

  return (
    <Shell tool={tool}>
      {/* table-fixed, so the columns divide the panel between them instead of
          sizing to their content and running off the right edge. Sideways
          scroll inside a panel that is itself an overlay is a thing people do
          not find. */}
      <table className="w-full table-fixed text-sm">
        <thead>
          <tr className="border-b border-border">
            {columns.map((column) => (
              <th key={column} className="truncate px-3.5 py-2 text-left text-xs font-semibold text-text-muted">
                {label(column)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {shown.map((row, index) => (
            <tr key={index} className="border-b border-border last:border-0">
              {columns.map((column) => (
                <td key={column} className="truncate px-3.5 py-2 text-foreground">
                  {cell(row[column])}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <p className="border-t border-border px-3.5 py-2 text-xs text-text-muted">
        {footer(rows.length, shown.length, meta?.total)}
      </p>
    </Shell>
  );
}

// footer says what is on screen against what exists, because a table showing
// eight of two hundred rows with no note is a table somebody reads as two
// hundred.
function footer(returned: number, shown: number, total?: number): string {
  const of = typeof total === "number" ? " of " + total : "";
  if (shown < returned) {
    return "Showing " + shown + " of " + returned + " returned" + (of ? "," + of + " in total" : "");
  }
  return returned + " row" + (returned === 1 ? "" : "s") + of;
}

function Record({ tool, row }: { tool: string; row: Record<string, unknown> }) {
  const keys = Object.keys(row).filter((key) => !NOISY.has(key)).slice(0, 10);
  return (
    <Shell tool={tool}>
      <dl className="divide-y divide-border">
        {keys.map((key) => (
          <div key={key} className="flex gap-4 px-3.5 py-2">
            <dt className="w-32 shrink-0 text-xs text-text-muted">{label(key)}</dt>
            <dd className="min-w-0 flex-1 truncate text-sm text-foreground">{cell(row[key])}</dd>
          </div>
        ))}
      </dl>
    </Shell>
  );
}

// The columns worth a third of the panel when a record has a dozen of them.
//
// Not a schema: a list of the names that carry what a record IS, in the order
// somebody would read them. Everything else keeps its own order behind them,
// so a resource using none of these words is unaffected.
const PREFERRED = [
  "name",
  "title",
  "subject",
  "email",
  "status",
  "state",
  "amount",
  "total",
  "price",
  "quantity",
  "due_date",
  "role",
];

function chooseColumns(rows: Record<string, unknown>[]): string[] {
  const keys = Object.keys(rows[0]);
  const interesting = keys.filter((key) => !NOISY.has(key));
  // Every column was noise, which happens on a join table. Better to show the
  // ids than an empty table.
  const usable = interesting.length > 0 ? interesting : keys;

  const short = usable.filter((key) => rows.every((row) => cell(row[key]).length <= MAX_CELL));
  // Every column is long, which is true of a notes table. Then a truncated
  // long column is still the best answer available.
  const sized = short.length > 0 ? short : usable;

  // A column that is empty in every row on screen is a third of the width
  // spent saying nothing, while the column next to it is an ellipsis.
  const filled = sized.filter((key) => rows.some((row) => cell(row[key]) !== ""));
  const chosen = filled.length > 0 ? filled : sized;

  return chosen
    .slice()
    .sort((left, right) => rank(left) - rank(right))
    .slice(0, MAX_COLUMNS);
}

function rank(key: string): number {
  const preferred = PREFERRED.indexOf(key);
  // Behind every preferred name, and otherwise undisturbed: sort is stable, so
  // the rest keep the order the API sent them in.
  return preferred === -1 ? PREFERRED.length : preferred;
}

function label(key: string): string {
  const words = key.split("_").join(" ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

function cell(value: unknown): string {
  if (value === null || value === undefined) {
    return "";
  }
  if (typeof value === "boolean") {
    return value ? "Yes" : "No";
  }
  if (typeof value === "object") {
    // A nested object or array in a cell is a relationship, and the useful
    // thing about it in one line is how much of it there is.
    if (Array.isArray(value)) {
      return value.length + " item" + (value.length === 1 ? "" : "s");
    }
    const named = value as { name?: string; title?: string };
    return named.name ?? named.title ?? "1 item";
  }
  return String(value);
}
`
}

// adminAskLauncher emits components/ai/AskLauncher.tsx.
//
// It owns whether the panel is open, so the layout does not have to, and it
// asks the API whether there is an assistant before drawing anything. A button
// that opens a panel whose only possible answer is "not switched on for this
// installation" is a button that teaches people the feature is broken.
func adminAskLauncher() string {
	return `"use client";

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useQuery } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";

import { apiClient } from "@/lib/api-client";
import { AskPanel } from "./AskPanel";

interface Capability {
  enabled: boolean;
  tools: number;
  writes: boolean;
}

export function AskLauncher() {
  const [open, setOpen] = useState(false);
  const launcher = useRef<HTMLButtonElement>(null);

  // Closing puts the focus back where it was, rather than at the top of the
  // document. Somebody who opened this from the keyboard is otherwise left
  // tabbing from the beginning of the page to find where they were.
  const close = () => {
    setOpen(false);
    launcher.current?.focus();
  };

  const { data } = useQuery<Capability>({
    queryKey: ["ai", "capability"],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/ai/ask");
      return data.data as Capability;
    },
    // Switched on in the environment, so it does not change while somebody is
    // looking at the screen.
    staleTime: 10 * 60 * 1000,
    retry: false,
  });

  useEffect(() => {
    if (!open) {
      return;
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        launcher.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  // Nothing at all while the answer is unknown, rather than a button that
  // might vanish. A control that appears a second late is less confusing than
  // one that disappears under the cursor.
  if (!data?.enabled || data.tools === 0) {
    return null;
  }

  return (
    <>
      {/* The dock's primary button: the one thing on screen that is allowed
          to be accent-filled, because it is the one somebody is being invited
          to try. */}
      <button
        ref={launcher}
        type="button"
        onClick={() => setOpen(true)}
        aria-label="Ask about your data"
        aria-haspopup="dialog"
        aria-expanded={open}
        className="` + dockButtonClasses + ` bg-accent text-accent-fg hover:bg-accent-hover"
      >
        <Sparkles className="h-6 w-6" aria-hidden="true" />
      </button>

      {/* Through a portal, or the panel inherits the dock's stacking context
          and a 48px corner decides how tall a full-height overlay may be. */}
      {open
        ? createPortal(
            <>
              <div
                role="presentation"
                onClick={close}
                className="fixed inset-0 z-40 bg-black/40"
              />
              <AskPanel onClose={close} writes={data.writes} />
            </>,
            document.body,
          )
        : null}
    </>
  );
}
`
}
