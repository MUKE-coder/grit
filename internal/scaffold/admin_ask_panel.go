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
import { Sparkles, X } from "lucide-react";
import Link from "next/link";

import { AskComposer, type Attachment } from "./AskComposer";
import {
  ask,
  EXAMPLES,
  ExchangeView,
  type Chat,
  type Exchange,
} from "./conversation";

export function AskPanel({ onClose, writes }: { onClose: () => void; writes: boolean }) {
  const [thread, setThread] = useState<Exchange[]>([]);
  const [busy, setBusy] = useState(false);
  const [seed, setSeed] = useState("");

  // The conversation this panel is in. Empty until the first answer names
  // one; carried into every question after that, which is what makes the
  // second question in the panel a follow-up rather than a stranger.
  const [chat, setChat] = useState<Chat | null>(null);

  const endRef = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLElement>(null);
  const running = useRef<AbortController | null>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [thread, busy]);

  // A question in flight belongs to this panel. Closing it stops the stream;
  // the tools that already ran have already run, which the message says.
  useEffect(() => {
    return () => running.current?.abort();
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

  const send = async (question: string, attachments: Attachment[]) => {
    setThread((current) => [...current, { question, attachments, steps: [], running: true }]);
    setBusy(true);

    const controller = new AbortController();
    running.current = controller;

    const patchLast = (patch: (exchange: Exchange) => Exchange) =>
      setThread((current) => {
        if (current.length === 0) {
          return current;
        }
        const next = current.slice();
        next[next.length - 1] = patch(next[next.length - 1]);
        return next;
      });

    try {
      const answer = await ask(
        { question, attachments, chat_id: chat?.id },
        (step) => patchLast((exchange) => ({ ...exchange, steps: [...exchange.steps, step] })),
        controller.signal,
        setChat,
      );
      patchLast((exchange) => ({ ...exchange, answer, steps: answer.steps, running: false }));
    } catch (err) {
      const message = err instanceof Error ? err.message : "The assistant stopped.";
      patchLast((exchange) => ({ ...exchange, error: message, running: false }));
    } finally {
      running.current = null;
      setBusy(false);
    }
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
        <span className="ml-auto flex items-center gap-1">
        {chat ? (
          <Link
            href={"/system/assistant?chat=" + chat.id}
            onClick={onClose}
            className="rounded-md px-2 py-1 text-xs text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
          >
            Open in Assistant
          </Link>
        ) : null}
        <button
          type="button"
          onClick={onClose}
          aria-label="Close"
          className="inline-flex h-8 w-8 items-center justify-center rounded-md text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          <X className="h-4 w-4" aria-hidden="true" />
        </button>
        </span>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5">
        {thread.length === 0 ? (
          <Empty writes={writes} onPick={setSeed} />
        ) : (
          <div className="space-y-7">
            {thread.map((exchange, index) => (
              <ExchangeView key={index} exchange={exchange} />
            ))}
          </div>
        )}
        <div ref={endRef} />
      </div>

      <AskComposer busy={busy} onSend={send} seed={seed} onSeedUsed={() => setSeed("")} />
    </aside>
  );
}

function Empty({ writes, onPick }: { writes: boolean; onPick: (question: string) => void }) {
  return (
    <div className="pt-8 text-center">
      <Sparkles className="mx-auto h-8 w-8 text-text-muted" aria-hidden="true" />
      <p className="mt-3 text-sm font-medium text-foreground">Ask about your data</p>
      <p className="mx-auto mt-1 max-w-xs text-sm leading-relaxed text-text-secondary">
        Answers come from this application, not from the model{"'"}s memory, and
        only from what you are allowed to see.
      </p>
      {/* What it may do, said before somebody asks it to do the other thing.
          Reading this after a refusal is reading it too late. */}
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
            onClick={() => onPick(example)}
            className="block w-full rounded-lg border border-border px-3 py-2 text-left text-sm text-text-secondary transition-colors hover:border-accent/40 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
          >
            {example}
          </button>
        ))}
      </div>
    </div>
  );
}
`
}

// adminConversation emits components/ai/conversation.tsx: the wire shapes,
// the stream reader and the components that draw an exchange.
//
// Its own file because two surfaces render a conversation now, the panel and
// the assistant page, and they have to render it identically. Two copies of
// this drift the moment one of them gets a fix, and the drift shows up as a
// reader being told different things about the same answer depending on
// where they opened it.
func adminConversation() string {
	return `"use client";

/**
 * Everything two surfaces need to hold a conversation: the shapes on the
 * wire, the reader that turns a stream of events into an answer, and the
 * components that draw one.
 *
 * Extracted from AskPanel when the assistant got a page of its own. The panel
 * and the page must render a conversation identically, and the way to
 * guarantee that is for there to be one of it: two copies drift the moment
 * one of them gets a fix.
 */

import { useState } from "react";
import { AlertTriangle, Check, Loader2, Paperclip } from "lucide-react";

import { apiUrl, csrfToken } from "@/lib/api-client";
import { type Attachment } from "./AskComposer";
import { ToolOutput } from "./ToolOutput";

export interface Step {
  tool: string;
  args?: Record<string, unknown>;
  output?: string;
  failed?: boolean;
}

export interface Answer {
  text: string;
  steps: Step[];
  truncated: boolean;
  // Counted by the API from the tool results, not taken from the sentence.
  refused: number;
}

export interface Exchange {
  question: string;
  attachments: Attachment[];
  // Filled as the work happens, so a long job is visible while it runs
  // rather than only once it is over.
  steps: Step[];
  running: boolean;
  answer?: Answer;
  error?: string;
}

// Questions worth putting in front of somebody who has never used this.
//
// Deliberately about the data rather than about the assistant: "what can you
// do" is the question an empty chat box invites and the least useful one to
// answer, because the honest answer is a list of tool names.
export const EXAMPLES = [
  "How many users signed up this month?",
  "Show me the most recent blog posts",
  "Which records were created today?",
];

// ---------------------------------------------------------------------------
// Reading the answer as it arrives
// ---------------------------------------------------------------------------

// ask streams one question and reports each step on the way.
//
// fetch rather than EventSource, which cannot carry a body: the question, the
// conversation so far and any attached file all go up in the request. The
// events come back in the same shape either way.
export interface Asked {
  question: string;
  attachments?: Attachment[];
  // chat_id continues a saved conversation. Omitted, the API opens one and
  // names it in a chat event before the first step.
  chat_id?: string;
}

export interface Chat {
  id: string;
  title: string;
}

export async function ask(
  body: Asked,
  onStep: (step: Step) => void,
  signal: AbortSignal,
  onChat?: (chat: Chat) => void,
): Promise<Answer> {
  const response = await fetch(apiUrl("/api/ai/ask/stream"), {
    method: "POST",
    credentials: "include",
    signal,
    headers: {
      "Content-Type": "application/json",
      "X-CSRF-Token": csrfToken(),
    },
    body: JSON.stringify(body),
  });

  // A refusal arrives as ordinary JSON, because it happens before the first
  // event is written.
  if (!response.ok || !response.body) {
    let message = "The assistant could not be reached. Nothing was changed.";
    try {
      const failure = await response.json();
      message = failure?.error?.message ?? message;
    } catch {
      // Not JSON, so the sentence above is the best there is.
    }
    throw new Error(message);
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let answer: Answer | null = null;
  let failure = "";

  // One event per blank-line-separated block, which is the wire format rather
  // than a convention: splitting on single newlines breaks any payload that
  // contains one.
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      break;
    }
    buffer += decoder.decode(value, { stream: true });

    let split = buffer.indexOf("\n\n");
    while (split !== -1) {
      const block = buffer.slice(0, split);
      buffer = buffer.slice(split + 2);
      split = buffer.indexOf("\n\n");

      let name = "message";
      const data: string[] = [];
      for (const line of block.split("\n")) {
        if (line.startsWith("event:")) {
          name = line.slice(6).trim();
        } else if (line.startsWith("data:")) {
          data.push(line.slice(5).trim());
        }
      }
      if (data.length === 0) {
        continue;
      }

      let payload: unknown;
      try {
        payload = JSON.parse(data.join("\n"));
      } catch {
        continue;
      }

      if (name === "step") {
        onStep(payload as Step);
      } else if (name === "chat") {
        // First event of a new conversation, carrying the id the next
        // question has to quote. Reported before any work, so closing the
        // panel mid-answer still leaves a chat to reopen.
        onChat?.(payload as Chat);
      } else if (name === "answer") {
        answer = payload as Answer;
      } else if (name === "error") {
        failure = (payload as { message?: string }).message ?? "The assistant stopped.";
      }
    }
  }

  if (failure) {
    throw new Error(failure);
  }
  if (!answer) {
    // The stream ended without either event, which is a dropped connection
    // rather than a refusal: whatever the tools already did has been done.
    throw new Error("The answer did not arrive. Anything the tools already did has been done.");
  }
  return answer;
}

// ---------------------------------------------------------------------------
// One question and its answer
// ---------------------------------------------------------------------------

// AttachedFile is one chip under a question: what was attached, how big it
// was, and a way to get it back.
function AttachedFile({ file }: { file: Attachment }) {
  const size =
    file.rows && file.rows > 0
      ? file.rows.toLocaleString() + (file.rows === 1 ? " row" : " rows")
      : "";

  const body = (
    <>
      <Paperclip className="h-3 w-3 shrink-0" aria-hidden="true" />
      <span className="truncate">{file.name}</span>
      {size ? <span className="shrink-0 text-text-muted">{size}</span> : null}
    </>
  );

  if (!file.id) {
    return (
      <span className="flex max-w-[16rem] items-center gap-1.5 rounded-lg border border-border px-2 py-1 text-xs text-text-secondary">
        {body}
      </span>
    );
  }

  return (
    <a
      href={fileHref(file.id)}
      download={file.name}
      className="flex max-w-[16rem] items-center gap-1.5 rounded-lg border border-border px-2 py-1 text-xs text-text-secondary transition-colors hover:border-accent/40 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
    >
      {body}
    </a>
  );
}

// fileHref is apiUrl, not a hand-built path. A path written by hand skips
// the version rewrite and lands on the unversioned alias, which exists for
// clients that cannot be updated and is not where this should be.
export function fileHref(id: string): string {
  return apiUrl("/api/ai/chat-files/" + encodeURIComponent(id));
}

export function ExchangeView({ exchange }: { exchange: Exchange }) {
  return (
    <div className="space-y-3">
      <p className="ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-sm bg-accent px-3.5 py-2 text-sm text-accent-fg">
        {exchange.question}
      </p>

      {exchange.attachments.length > 0 ? (
        <ul className="ml-auto flex w-fit flex-wrap justify-end gap-1.5">
          {exchange.attachments.map((file, at) => (
            <li key={file.id ?? at}>
              {/* A link when the file was kept, plain text when it was not.
                  Reopening a conversation and finding the spreadsheet it is
                  about is the point; a dead chip would be worse than none,
                  so only a file with an id gets one. */}
              <AttachedFile file={file} />
            </li>
          ))}
        </ul>
      ) : null}

      {exchange.running ? <Progress steps={exchange.steps} /> : null}

      {!exchange.running && exchange.steps.length > 0
        ? groupSteps(exchange.steps).map((group, index) =>
            group.steps.length === 1 ? (
              <ToolOutput
                key={index}
                tool={group.tool}
                output={group.steps[0].output}
                failed={group.steps[0].failed}
              />
            ) : (
              <Repeated key={index} tool={group.tool} steps={group.steps} />
            ),
          )
        : null}

      {exchange.error ? (
        // Not red. A model that could not be reached is not the person's
        // mistake, and an alarm colour makes them think they broke something.
        <p className="text-sm leading-relaxed text-text-secondary">{exchange.error}</p>
      ) : null}

      {exchange.answer?.text ? (
        <p className="text-sm leading-relaxed text-foreground">{exchange.answer.text}</p>
      ) : null}

      {/* Above the model's sentence in importance, because the sentence can be
          wrong about this and the count cannot. Asked to create ten records
          against an endpoint that answered 404 ten times, a model will tell
          you it created ten records. */}
      {exchange.answer && exchange.answer.refused > 0 ? (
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

      {exchange.answer?.truncated ? (
        <p className="text-xs leading-relaxed text-text-muted">
          It stopped after the step limit, so this may be part of an answer. Try
          asking for one thing at a time.
        </p>
      ) : null}
    </div>
  );
}

// Progress is what there is to see while the work is happening.
//
// A line per step, the newest one spinning. The alternative is a single
// spinner for a minute, which tells somebody nothing except that they should
// probably reload, and reloading starts the whole job again.
function Progress({ steps }: { steps: Step[] }) {
  const recent = steps.slice(-5);
  return (
    <ul className="space-y-1.5">
      {recent.map((step, index) => (
        <li key={index} className="flex items-center gap-2 text-sm text-text-secondary">
          {step.failed ? (
            <AlertTriangle className="h-3.5 w-3.5 shrink-0 text-warning" aria-hidden="true" />
          ) : (
            <Check className="h-3.5 w-3.5 shrink-0 text-success" aria-hidden="true" />
          )}
          <span>{phrase(step.tool)}</span>
        </li>
      ))}
      <li className="flex items-center gap-2 text-sm text-text-secondary" aria-live="polite">
        <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin" aria-hidden="true" />
        <span>{steps.length === 0 ? "Reading your data" : "Working"}</span>
      </li>
    </ul>
  );
}

// Repeated collapses a run of the same tool.
//
// Ten create calls are ten cards, which buries the answer under the work. One
// line says what happened, and the detail is a disclosure away for the times
// it matters.
function Repeated({ tool, steps }: { tool: string; steps: Step[] }) {
  const [open, setOpen] = useState(false);
  const refused = steps.filter((step) => step.failed).length;

  return (
    <div className="overflow-hidden rounded-lg border border-border bg-bg-secondary">
      <button
        type="button"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        className="flex w-full items-center justify-between gap-3 px-3.5 py-2.5 text-left transition-colors hover:bg-bg-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
      >
        <span className="flex items-center gap-2 text-sm text-foreground">
          {refused > 0 ? (
            <AlertTriangle className="h-3.5 w-3.5 shrink-0 text-warning" aria-hidden="true" />
          ) : (
            <Check className="h-3.5 w-3.5 shrink-0 text-success" aria-hidden="true" />
          )}
          <span className="font-mono text-xs text-text-muted">{tool}</span>
          <span>
            {steps.length} times
            {refused > 0 ? ", " + refused + " refused" : ""}
          </span>
        </span>
        <span className="text-xs text-text-muted">{open ? "Hide" : "Show each"}</span>
      </button>

      {open ? (
        <div className="space-y-2 border-t border-border p-2">
          {steps.map((step, index) => (
            <ToolOutput key={index} tool={tool} output={step.output} failed={step.failed} />
          ))}
        </div>
      ) : null}
    </div>
  );
}

interface Group {
  tool: string;
  steps: Step[];
}

// groupSteps joins a consecutive run of one tool.
//
// Consecutive on purpose: list, create, create, list is three groups, because
// collapsing across the second list would say the creates happened together
// when they did not.
function groupSteps(steps: Step[]): Group[] {
  const groups: Group[] = [];
  for (const step of steps) {
    const last = groups[groups.length - 1];
    if (last && last.tool === step.tool) {
      last.steps.push(step);
      continue;
    }
    groups.push({ tool: step.tool, steps: [step] });
  }
  return groups;
}

// phrase turns a tool name into something to read while waiting.
//
// Built from the name rather than from a table, because a resource generated
// next month has to read as well as the ones here today.
function phrase(tool: string): string {
  const under = tool.indexOf("_");
  if (under === -1) {
    return tool;
  }
  const verb = tool.slice(0, under);
  const subject = tool.slice(under + 1).split("_").join(" ");
  switch (verb) {
    case "list":
      return "Reading " + subject;
    case "get":
      return "Reading one " + subject;
    case "describe":
      // The subject is plural here, because the tool is describe_<resource>.
      // "Checking what a blogs has" is what reading the verb and not the noun
      // produces.
      return "Checking the fields on " + subject;
    case "create":
      return "Creating a " + subject;
    case "update":
      return "Changing a " + subject;
    case "delete":
      return "Removing a " + subject;
    default:
      return tool;
  }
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
    // The refusal itself, not a sentence about one.
    //
    // This used to read "could not run. The assistant was told why and will
    // say so", which is true and useless: the model's own summary then said
    // it had created ten records, and the one place that knew the server was
    // read-only was hiding it. What the API said is short, specific, and
    // usually the fix.
    return (
      <div className="rounded-lg border border-warning/30 bg-warning/5 px-3.5 py-3">
        <p className="flex items-start gap-2 text-sm leading-relaxed text-text-secondary">
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warning" aria-hidden="true" />
          <span>
            <span className="font-mono text-xs text-foreground">{tool}</span> was refused.{" "}
            {refusalReason(output)}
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

  // describe_<resource> is the first call of almost every job, and its answer
  // is a schema rather than an envelope. Printed raw it is forty lines of JSON
  // above the thing somebody asked for.
  const schema = envelope as unknown as { resource?: string; fields?: FieldNote[] };
  if (schema.resource && Array.isArray(schema.fields)) {
    return <Fields tool={tool} fields={schema.fields} />;
  }

  if (Array.isArray(envelope.data)) {
    return <Table tool={tool} rows={envelope.data as Record<string, unknown>[]} meta={envelope.meta} />;
  }
  if (envelope.data && typeof envelope.data === "object") {
    return <Record tool={tool} row={envelope.data as Record<string, unknown>} />;
  }
  return <Prose tool={tool} text={output} />;
}

// refusalReason pulls the sentence worth reading out of a refusal.
//
// Two shapes arrive here. A tool that refused by itself answers in prose. A
// tool that reached the API and was turned away answers with the status and
// the error envelope, where the message is the part a person can act on and
// the rest is machinery.
function refusalReason(output: string): string {
  const brace = output.indexOf("{");
  if (brace === -1) {
    return output.trim();
  }
  try {
    const envelope = JSON.parse(output.slice(brace)) as {
      error?: { message?: string; code?: string; details?: Record<string, string> };
    };
    const message = envelope.error?.message;
    if (!message) {
      return output.slice(0, brace).trim();
    }
    const fields = envelope.error?.details
      ? Object.entries(envelope.error.details)
          .map(([field, why]) => field + ": " + why)
          .join(", ")
      : "";
    return fields ? message + " (" + fields + ")" : message;
  } catch {
    return output.slice(0, brace).trim();
  }
}

interface FieldNote {
  name: string;
  type: string;
  required?: boolean;
  read_only?: boolean;
  note?: string;
}

// Fields is a schema, as a line per field.
//
// What a person checks here is whether the column they care about exists and
// what it is called, which is two words per field rather than four lines.
function Fields({ tool, fields }: { tool: string; fields: FieldNote[] }) {
  const [open, setOpen] = useState(false);
  const writable = fields.filter((field) => !field.read_only);
  const shown = open ? writable : writable.slice(0, 6);

  return (
    <Shell tool={tool}>
      <ul className="divide-y divide-border">
        {shown.map((field) => (
          <li key={field.name} className="flex items-baseline gap-3 px-3.5 py-1.5">
            <span className="font-mono text-xs text-foreground">{field.name}</span>
            <span className="text-xs text-text-muted">{field.type}</span>
            {field.required ? <span className="text-xs text-warning-text">required</span> : null}
          </li>
        ))}
      </ul>
      {writable.length > shown.length || open ? (
        <button
          type="button"
          onClick={() => setOpen(!open)}
          className="w-full border-t border-border px-3.5 py-2 text-left text-xs font-medium text-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          {open ? "Show fewer" : "All " + writable.length + " fields"}
        </button>
      ) : null}
    </Shell>
  );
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
