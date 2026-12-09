package scaffold

// The assistant's own page.
//
// The Ask panel is right for a question about the screen somebody is already
// looking at. It is wrong for everything else: it is narrow, it covers the
// thing being discussed, and until conversations were saved it forgot
// everything the moment it closed. A page is where you go to do the work
// rather than to glance at it, and it is the only place a list of past
// conversations can live.
//
// The two share their rendering, from components/ai/conversation.tsx, and
// they share the store. A conversation begun in the panel is in the list
// here, and the panel's header links to it.

// adminAssistantPage emits app/(dashboard)/system/assistant/page.tsx.
func adminAssistantPage() string {
	return `"use client";

import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import { BarChart3, ChevronDown, MessageSquarePlus, MessagesSquare, Pencil, Sparkles, Trash2 } from "lucide-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiClient } from "@/lib/api-client";
import { useConfirm } from "@/components/ui/use-confirm";
import { AskComposer, type Attachment } from "@/components/ai/AskComposer";
import {
  ask,
  EXAMPLES,
  ExchangeView,
  type Chat,
  type Exchange,
  type Step,
} from "@/components/ai/conversation";

interface ChatSummary {
  id: string;
  title: string;
  last_message_at: string;
}

interface StoredTurn {
  id: string;
  role: string;
  text: string;
  steps?: Step[];
  attachments?: Attachment[];
  refused: number;
  truncated: boolean;
}

interface StoredChat {
  id: string;
  title: string;
  messages: StoredTurn[];
}

// rebuild turns stored rows back into the pairs the thread renders.
//
// The store keeps one row per turn because that is what a turn is; the screen
// draws a question with its answer underneath. An assistant row with no
// question before it is still shown, as an answer on its own, because
// dropping it would hide the one case worth seeing: a question that failed.
function rebuild(messages: StoredTurn[]): Exchange[] {
  const thread: Exchange[] = [];
  for (const row of messages) {
    if (row.role === "user") {
      thread.push({
        question: row.text,
        attachments: row.attachments ?? [],
        steps: [],
        running: false,
      });
      continue;
    }
    const open = thread[thread.length - 1];
    if (!open || open.answer) {
      thread.push({
        question: "",
        attachments: [],
        steps: row.steps ?? [],
        running: false,
        answer: { text: row.text, steps: row.steps ?? [], truncated: row.truncated, refused: row.refused },
      });
      continue;
    }
    open.steps = row.steps ?? [];
    open.answer = {
      text: row.text,
      steps: row.steps ?? [],
      truncated: row.truncated,
      refused: row.refused,
    };
  }
  return thread;
}

// when groups the sidebar the way somebody remembers a conversation: not by
// date, which nobody recalls, but by how long ago it was.
function when(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) {
    return "Older";
  }
  const days = Math.floor((Date.now() - then) / 86400000);
  if (days <= 0) {
    return "Today";
  }
  if (days === 1) {
    return "Yesterday";
  }
  if (days <= 7) {
    return "This week";
  }
  if (days <= 30) {
    return "Last 30 days";
  }
  return "Older";
}

const ORDER = ["Today", "Yesterday", "This week", "Last 30 days", "Older"];

export default function AssistantPage() {
  return (
    <Suspense fallback={null}>
      <Assistant />
    </Suspense>
  );
}

function Assistant() {
  const router = useRouter();
  const params = useSearchParams();
  const queryClient = useQueryClient();
  const { confirm, dialog } = useConfirm();

  const current = params.get("chat") ?? "";
  const [thread, setThread] = useState<Exchange[]>([]);
  const [busy, setBusy] = useState(false);
  const [seed, setSeed] = useState("");
  const running = useRef<AbortController | null>(null);
  const endRef = useRef<HTMLDivElement>(null);

  // The id of the conversation whose name is being edited, empty for none.
  const [editing, setEditing] = useState("");
  // Below lg the rail is a disclosure rather than a column, because 375px
  // has no room for both. It was simply hidden, which left a phone with no
  // way to reach the history or start a new chat: the two things this page
  // exists for.
  const [railOpen, setRailOpen] = useState(false);

  const chats = useQuery<ChatSummary[]>({
    queryKey: ["ai-chats"],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/ai/chats");
      return (data.data ?? []) as ChatSummary[];
    },
  });

  const opened = useQuery<StoredChat | null>({
    queryKey: ["ai-chat", current],
    enabled: current !== "",
    queryFn: async () => {
      const { data } = await apiClient.get("/api/ai/chats/" + current);
      return data.data as StoredChat;
    },
  });

  // The thread follows the opened conversation, and only when it changes. A
  // dependency on the query object itself would wipe the answer that is
  // streaming in, because the list refetches while it streams.
  useEffect(() => {
    if (current === "") {
      setThread([]);
      return;
    }
    if (opened.data?.id === current) {
      setThread(rebuild(opened.data.messages ?? []));
    }
  }, [current, opened.data?.id, opened.data?.messages]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [thread, busy]);

  useEffect(() => {
    return () => running.current?.abort();
  }, []);

  const remove = useMutation({
    mutationFn: async (id: string) => {
      await apiClient.delete("/api/ai/chats/" + id);
    },
    onSuccess: (_result, id) => {
      queryClient.invalidateQueries({ queryKey: ["ai-chats"] });
      if (id === current) {
        router.replace("/system/assistant");
      }
    },
  });

  const rename = useMutation({
    mutationFn: async ({ id, title }: { id: string; title: string }) => {
      await apiClient.patch("/api/ai/chats/" + id, { title });
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["ai-chats"] }),
  });

  // Blur and Enter both land here, so a name typed and clicked away from is
  // kept rather than lost. An empty one is a cancellation, not a rename: the
  // API would refuse it and a row with no name is unclickable.
  const commitRename = (id: string, title: string) => {
    setEditing("");
    if (title.trim() !== "") {
      rename.mutate({ id, title: title.trim() });
    }
  };

  const send = useCallback(
    async (question: string, attachments: Attachment[]) => {
      setThread((now) => [...now, { question, attachments, steps: [], running: true }]);
      setBusy(true);

      const controller = new AbortController();
      running.current = controller;

      const patchLast = (patch: (exchange: Exchange) => Exchange) =>
        setThread((now) => {
          if (now.length === 0) {
            return now;
          }
          const next = now.slice();
          next[next.length - 1] = patch(next[next.length - 1]);
          return next;
        });

      let started: Chat | null = null;
      try {
        const answer = await ask(
          { question, attachments, chat_id: current || undefined },
          (step) => patchLast((exchange) => ({ ...exchange, steps: [...exchange.steps, step] })),
          controller.signal,
          (chat) => {
            started = chat;
          },
        );
        patchLast((exchange) => ({ ...exchange, answer, steps: answer.steps, running: false }));
      } catch (err) {
        const message = err instanceof Error ? err.message : "The assistant stopped.";
        patchLast((exchange) => ({ ...exchange, error: message, running: false }));
      } finally {
        running.current = null;
        setBusy(false);
        queryClient.invalidateQueries({ queryKey: ["ai-chats"] });
        // The url last, and only for a conversation that was new. Changing it
        // mid-answer would remount this and throw away the stream.
        if (started && !current) {
          router.replace("/system/assistant?chat=" + (started as Chat).id);
        }
      }
    },
    [current, queryClient, router],
  );

  const grouped = new Map<string, ChatSummary[]>();
  for (const chat of chats.data ?? []) {
    const bucket = when(chat.last_message_at);
    grouped.set(bucket, [...(grouped.get(bucket) ?? []), chat]);
  }

  // 12.25rem is the chrome this page sits inside: the 60px TopBar, the 24px
  // of main's py-6 above it, and the 112px of its pb-28 below. Get it wrong
  // and the document scrolls as well as the message list, so the composer
  // drifts off the bottom of a chat page, which is the one place it must
  // not. assistant_height_test.go holds the three numbers together. dvh, not
  // vh, because mobile browser chrome eats the difference.
  return (
    <div className="flex h-[calc(100dvh-12.25rem)] flex-col gap-3 lg:flex-row lg:gap-5">
      {dialog}

      {/* The rail's controls, at the widths the rail is not a column at. */}
      <div className="flex shrink-0 items-center gap-2 lg:hidden">
        <Link
          href="/system/assistant"
          className="flex items-center gap-2 rounded-lg bg-accent px-3 py-2 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          <MessageSquarePlus className="h-4 w-4" aria-hidden="true" />
          New chat
        </Link>
        <button
          type="button"
          aria-expanded={railOpen}
          aria-controls="assistant-rail"
          onClick={() => setRailOpen((open) => !open)}
          className="flex items-center gap-2 rounded-lg border border-border px-3 py-2 text-sm text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          <MessagesSquare className="h-4 w-4" aria-hidden="true" />
          Chats
          <ChevronDown
            className={"h-3.5 w-3.5 transition-transform " + (railOpen ? "rotate-180" : "")}
            aria-hidden="true"
          />
        </button>
        <Link
          href="/system/ai-analytics"
          aria-label="AI analytics"
          className="ml-auto rounded-lg border border-border p-2 text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          <BarChart3 className="h-4 w-4" aria-hidden="true" />
        </Link>
      </div>

      <aside
        id="assistant-rail"
        className={
          "w-full shrink-0 flex-col lg:flex lg:w-64 " +
          (railOpen ? "flex max-h-64 overflow-y-auto lg:max-h-none lg:overflow-visible" : "hidden")
        }
      >
        <Link
          href="/system/assistant"
          className="hidden items-center justify-center gap-2 rounded-lg bg-accent px-3 py-2.5 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 lg:flex"
        >
          <MessageSquarePlus className="h-4 w-4" aria-hidden="true" />
          New chat
        </Link>

        <Link
          href="/system/ai-analytics"
          className="mt-2 hidden items-center gap-2 rounded-lg px-3 py-2 text-sm text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 lg:flex"
        >
          <BarChart3 className="h-4 w-4" aria-hidden="true" />
          AI analytics
        </Link>

        <nav className="min-h-0 flex-1 overflow-y-auto lg:mt-5" aria-label="Past conversations">
          {chats.isLoading ? (
            <div className="space-y-2 px-1">
              {[0, 1, 2, 3].map((n) => (
                <div key={n} className="h-7 animate-pulse rounded bg-bg-hover" />
              ))}
            </div>
          ) : (chats.data ?? []).length === 0 ? (
            <p className="px-3 text-sm leading-relaxed text-text-muted">
              Nothing here yet. Conversations you have are saved, and the ones
              you start in the Ask panel land here too.
            </p>
          ) : (
            ORDER.filter((bucket) => grouped.has(bucket)).map((bucket) => (
              <div key={bucket} className="mb-5">
                <p className="px-3 pb-1.5 font-mono text-[11px] uppercase tracking-wider text-text-muted">
                  {bucket}
                </p>
                {(grouped.get(bucket) ?? []).map((chat) => (
                  <div key={chat.id} className="group/row flex items-center gap-1">
                    {editing === chat.id ? (
                      // Inline, not window.prompt. A browser prompt is the
                      // same fault as a browser confirm: it wears the
                      // operating system's chrome in the middle of a product,
                      // and it cannot be styled, themed or tested.
                      <input
                        autoFocus
                        defaultValue={chat.title}
                        aria-label={"Name for " + chat.title}
                        onBlur={(event) => commitRename(chat.id, event.target.value)}
                        onKeyDown={(event) => {
                          if (event.key === "Enter") {
                            commitRename(chat.id, event.currentTarget.value);
                          } else if (event.key === "Escape") {
                            setEditing("");
                          }
                        }}
                        className="min-w-0 flex-1 rounded-lg border border-accent bg-background px-3 py-1.5 text-sm text-foreground focus:outline-none"
                      />
                    ) : (
                      <Link
                        href={"/system/assistant?chat=" + chat.id}
                        className={
                          "min-w-0 flex-1 truncate rounded-lg px-3 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 " +
                          (chat.id === current
                            ? "bg-bg-hover font-medium text-foreground"
                            : "text-text-secondary hover:bg-bg-hover hover:text-foreground")
                        }
                      >
                        {chat.title}
                      </Link>
                    )}
                    {/* On hover and on focus, not on hover alone: a control
                        a keyboard can reach and never see is a control a
                        keyboard user cannot use. And always visible below lg,
                        because a touch screen cannot hover at all, so on a
                        phone these were two buttons that could not be
                        reached by any means. */}
                    <button
                      type="button"
                      aria-label={"Rename " + chat.title}
                      onClick={() => setEditing(chat.id)}
                      className="rounded-md p-1.5 text-text-muted transition-opacity hover:text-foreground focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 lg:opacity-0 lg:group-hover/row:opacity-100"
                    >
                      <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      aria-label={"Delete " + chat.title}
                      onClick={async () => {
                        const sure = await confirm({
                          title: "Delete " + chat.title,
                          description:
                            "The conversation and everything in it goes, including any file you attached to it.",
                          confirmLabel: "Delete",
                          danger: true,
                        });
                        if (sure) {
                          remove.mutate(chat.id);
                        }
                      }}
                      className="rounded-md p-1.5 text-text-muted transition-opacity hover:text-danger focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 lg:opacity-0 lg:group-hover/row:opacity-100"
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                    </button>
                  </div>
                ))}
              </div>
            ))
          )}
        </nav>
      </aside>

      <section className="flex min-h-0 min-w-0 flex-1 flex-col rounded-xl border border-border bg-bg-elevated">
        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-6">
          {thread.length === 0 ? (
            <Welcome onPick={setSeed} />
          ) : (
            <div className="mx-auto max-w-3xl space-y-7">
              {thread.map((exchange, index) => (
                <ExchangeView key={index} exchange={exchange} />
              ))}
            </div>
          )}
          <div ref={endRef} />
        </div>

        <div className="mx-auto w-full max-w-3xl">
          <AskComposer busy={busy} onSend={send} seed={seed} onSeedUsed={() => setSeed("")} />
        </div>
      </section>
    </div>
  );
}

function Welcome({ onPick }: { onPick: (question: string) => void }) {
  return (
    <div className="mx-auto flex h-full max-w-xl flex-col items-center justify-center text-center">
      <span className="flex h-12 w-12 items-center justify-center rounded-xl bg-accent/10">
        <Sparkles className="h-6 w-6 text-accent" aria-hidden="true" />
      </span>
      <h1 className="mt-4 text-xl font-semibold text-foreground">How can I help?</h1>
      <p className="mt-2 max-w-sm text-sm leading-relaxed text-text-secondary">
        Ask about your data, or attach a file and say what to do with it.
        Answers come from this application and only from what you are allowed
        to see.
      </p>
      <div className="mt-6 flex flex-wrap justify-center gap-2">
        {EXAMPLES.map((example) => (
          <button
            key={example}
            type="button"
            onClick={() => onPick(example)}
            className="rounded-full border border-border px-3.5 py-1.5 text-sm text-text-secondary transition-colors hover:border-accent/40 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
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
