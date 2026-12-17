package scaffold

// The screen that hands an agent a key.
//
// Everything underneath it already existed: the MCP server, the tool
// catalogue, API keys, and the middleware that enforces an endpoint
// allowlist. What was missing was the only part a person touches, and without
// it granting an agent three tools meant composing an endpoint array by hand
// and posting it with curl, which nobody does and nobody should.
//
// The screen's one real job is to make the grant legible. An operator is
// deciding what a program they did not write may do to their data, and the
// two questions they actually have are "which of these change something" and
// "what happens if I get this wrong". So writes carry a badge rather than
// being inferable from the verb in the name, the presets exist because
// read-only is what most people want and ticking thirty boxes to get it is
// how they end up granting everything instead, and the key is shown once with
// the configuration already written out, because a key you have to assemble
// into JSON yourself is a key somebody pastes into a text file.

// adminAIAgentsPage emits app/(dashboard)/system/ai-agents/page.tsx.
func adminAIAgentsPage() string {
	return `"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Check, Copy, KeyRound, Plus, ShieldAlert, Trash2 } from "lucide-react";

import { apiClient } from "@/lib/api-client";
import { useAPIKeys, useCreateAPIKey, useRevokeAPIKey, type APIKey } from "@/hooks/use-api-keys";
import { useConfirm } from "@/components/ui/use-confirm";

// ---------------------------------------------------------------------------
// The catalogue
// ---------------------------------------------------------------------------

// The briefing an agent is given, assembled from the tools this key actually
// holds.
//
// Not a nicety. An agent handed a url and a key discovers the tool names and
// then guesses at the rest, and the guesses are consistent: it passes field
// values as top-level arguments rather than under data, it writes before
// calling describe, and it retries a refusal unchanged. Every line below is
// one of those, written down once so it is not learned by failing.
//
// Generated rather than stored, so it cannot drift from the grants: change
// what the key may do and the briefing changes with it.
function briefing(opts: {
  app: string;
  address: string;
  token: string;
  tools: CatalogueTool[];
  instructions?: string;
}): string {
  const reads = opts.tools.filter((tool) => !tool.writes);
  const writes = opts.tools.filter((tool) => tool.writes);
  const lines: string[] = [];

  lines.push("You are connected to " + opts.app + " over MCP. Its data is the source of");
  lines.push("truth for every question about it: use the tools below rather than anything");
  lines.push("you remember, and never state a figure, name, date or status a tool did not");
  lines.push("give you in this conversation.");
  lines.push("");
  lines.push("Connection");
  lines.push("  url     " + opts.address);
  lines.push("  header  Authorization: Bearer " + opts.token);
  lines.push("");

  if (reads.length > 0) {
    lines.push("Tools that read");
    for (const tool of reads) {
      lines.push("  " + tool.name + " - " + firstSentence(tool.description));
    }
    lines.push("");
  }
  if (writes.length > 0) {
    lines.push("Tools that change things");
    for (const tool of writes) {
      lines.push("  " + tool.name + " - " + firstSentence(tool.description));
    }
    lines.push("");
  }

  lines.push("How to call them");
  lines.push("  - Field values go in a data object, never as top-level arguments:");
  lines.push("    create_x {\"data\": {\"name\": \"Acme\"}}");
  lines.push("  - Call describe_<resource> before your first write. Only the fields it lists");
  lines.push("    exist, and a write carrying anything else is rejected whole.");
  lines.push("  - List tools take page, page_size, search and sort. Ids are strings.");
  if (writes.length > 0) {
    lines.push("  - Say what you are about to change, and what it will become, before you");
    lines.push("    change it.");
  }
  lines.push("");

  lines.push("When something is refused");
  lines.push("  These tools run as the person who created this key, so you reach exactly");
  lines.push("  what they reach. A refusal is an answer: read the code and the message,");
  lines.push("  say what happened, and do not retry the same call. A shorter list than");
  lines.push("  expected is usually a permission rather than missing data.");

  if (opts.instructions && opts.instructions.trim() !== "") {
    lines.push("");
    lines.push("About this installation");
    for (const line of opts.instructions.trim().split("\n")) {
      lines.push("  " + line);
    }
  }

  return lines.join("\n") + "\n";
}

// A tool description is two or three sentences, written for the model that
// reads the schema. The briefing is read by a person deciding what to paste,
// so it gets the first sentence and no more.
function firstSentence(text: string): string {
  const end = text.indexOf(". ");
  return end === -1 ? text : text.slice(0, end + 1);
}

interface CatalogueTool {
  name: string;
  description: string;
  writes: boolean;
  endpoint?: string;
}

interface CatalogueGroup {
  resource: string;
  label: string;
  tools: CatalogueTool[];
}

interface Catalogue {
  app: string;
  /** Granted on every key without being ticked: the MCP endpoint, and the one whoami reads. */
  always_endpoints?: string[];
  instructions?: string;
  endpoint: string;
  required_endpoint: string;
  writes_enabled: boolean;
  groups: CatalogueGroup[];
}

function useCatalogue() {
  return useQuery<Catalogue>({
    queryKey: ["mcp", "catalogue"],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/mcp/catalogue");
      return data.data as Catalogue;
    },
  });
}

// An agent key is an API key that may reach the MCP endpoint. There is no
// separate kind of key: the same allowlist that decides which tools it has
// decides whether it can connect at all.
function isAgentKey(key: APIKey, required: string): boolean {
  return (key.endpoints ?? []).some((entry) => entry === required);
}

function grantedTools(key: APIKey, groups: CatalogueGroup[]): string[] {
  const held = new Set(key.endpoints ?? []);
  const names: string[] = [];
  for (const group of groups) {
    for (const tool of group.tools) {
      // Tools with no endpoint are held by every key. Counting them is right;
      // listing them is not, because a summary reading "whoami, get_skill,
      // list_resources" for every agent tells an operator nothing.
      if (!tool.endpoint) {
        continue;
      }
      if (held.has(tool.endpoint)) {
        names.push(tool.name);
      }
    }
  }
  // Tools with no endpoint are held by every key, so they are counted but not
  // listed: a summary line reading "whoami, get_skill, list_resources" for
  // every agent tells an operator nothing.
  return names;
}

export default function AIAgentsPage() {
  const catalogue = useCatalogue();
  const keys = useAPIKeys();
  const [connecting, setConnecting] = useState(false);

  const required = catalogue.data?.required_endpoint ?? "POST /api/v1/mcp";
  const agents = useMemo(
    () => (keys.data ?? []).filter((key) => !key.revoked_at && isAgentKey(key, required)),
    [keys.data, required],
  );

  return (
    <div className="space-y-8">
      <header>
        <h1 className="text-2xl font-bold tracking-tight text-foreground">AI and agents</h1>
        <p className="mt-2 max-w-2xl text-sm leading-relaxed text-text-secondary">
          Use this system from Claude Code, Cursor, or anything else that speaks
          MCP. Each key acts as the person who created it, does only what you
          tick, and is refused everything else by the same rules that guard the
          rest of the API.
        </p>
      </header>

      {catalogue.isError ? (
        <Panel>
          <p className="flex items-start gap-2.5 text-sm leading-relaxed text-text-secondary">
            <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-warning" aria-hidden="true" />
            <span>
              The MCP server is not running. Set <Code>MCP_ENABLED=true</Code> in
              the API{"'"}s environment and restart it. It is off by default,
              because handing your records to an agent is a decision rather than
              something to discover.
            </span>
          </p>
        </Panel>
      ) : null}

      {catalogue.data ? (
        <>
          <ServerAddress endpoint={catalogue.data.endpoint} />
          <ModelPanel />
          <Instructions current={catalogue.data.instructions ?? ""} />
          <ConnectedAgents
            agents={agents}
            groups={catalogue.data.groups}
            loading={keys.isLoading}
            onConnect={() => setConnecting(true)}
          />
          {connecting ? (
            <ConnectPanel catalogue={catalogue.data} onDone={() => setConnecting(false)} />
          ) : null}
        </>
      ) : null}
    </div>
  );
}

// ---------------------------------------------------------------------------

// Where the API lives, as the admin already knows it.
//
// Guessing from the browser's own origin works in development and is wrong
// everywhere else: the admin and the API share a host on a laptop and almost
// never in production. This is the same value every other request uses.
function apiBase(): string {
  return (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/+$/, "");
}

function Panel({ children }: { children: React.ReactNode }) {
  return <div className="rounded-xl border border-border bg-bg-elevated p-5">{children}</div>;
}

function Code({ children }: { children: React.ReactNode }) {
  return (
    <code className="rounded bg-bg-tertiary px-1.5 py-0.5 font-mono text-xs text-foreground">
      {children}
    </code>
  );
}

function CopyButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      onClick={() => {
        navigator.clipboard.writeText(value).then(
          () => {
            setCopied(true);
            window.setTimeout(() => setCopied(false), 1500);
          },
          () => setCopied(false),
        );
      }}
      className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-border px-2.5 py-1.5 text-xs font-medium text-text-secondary transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
    >
      {copied ? <Check className="h-3.5 w-3.5 text-success" aria-hidden="true" /> : <Copy className="h-3.5 w-3.5" aria-hidden="true" />}
      {copied ? "Copied" : label}
    </button>
  );
}

interface ModelStatus {
  configured: boolean;
  reason?: string;
  provider?: string;
  gateway?: string;
  model?: string;
  reachable?: boolean;
  detail?: string;
}

// The model, and a button that checks it.
//
// Every AI failure in a new project is configuration, and from the outside a
// refused key, an unknown model and a network that never connected look
// identical: one sentence saying it did not work. This is the screen that
// tells them apart, before somebody discovers it by asking a question.
function ModelPanel() {
  const [result, setResult] = useState<ModelStatus | null>(null);
  const [checking, setChecking] = useState(false);

  const status = useQuery<ModelStatus>({
    queryKey: ["ai", "status"],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/ai/status");
      return data.data as ModelStatus;
    },
  });

  const check = async () => {
    setChecking(true);
    setResult(null);
    try {
      const { data } = await apiClient.get("/api/ai/status?check=1");
      setResult(data.data as ModelStatus);
    } catch {
      setResult({ configured: true, reachable: false, detail: "The check itself could not be run." });
    } finally {
      setChecking(false);
    }
  };

  if (status.isLoading || !status.data) {
    return null;
  }

  if (!status.data.configured) {
    return (
      <Panel>
        <p className="text-sm font-medium text-foreground">No model configured</p>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          {status.data.reason} Agents connecting over MCP do not need one: they
          bring their own. The Ask panel does.
        </p>
      </Panel>
    );
  }

  const shown = result ?? status.data;

  return (
    <Panel>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm font-medium text-foreground">Model</p>
          <p className="mt-1 font-mono text-xs text-text-secondary">
            {shown.model} via {shown.gateway}
          </p>
        </div>
        <button
          type="button"
          onClick={check}
          disabled={checking}
          aria-busy={checking}
          className="rounded-lg border border-border px-3 py-1.5 text-sm font-medium text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground disabled:opacity-60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          {checking ? "Checking" : "Test it"}
        </button>
      </div>

      {result ? (
        <p
          className={
            "mt-3 text-sm leading-relaxed " +
            (result.reachable ? "text-success" : "text-text-secondary")
          }
        >
          {result.reachable
            ? "It answered. The model is reachable and the key works."
            : result.detail}
        </p>
      ) : null}
    </Panel>
  );
}

// What every agent is told on connect, editable here.
//
// It was MCP_INSTRUCTIONS in a .env file, which means a deploy to change one
// sentence and nobody but the person with shell access can change it at all.
// The one paragraph most worth writing - what this system is for, what your
// words mean - is the one a deploy is least suited to.
function Instructions({ current }: { current: string }) {
  const [text, setText] = useState(current);
  const [saved, setSaved] = useState(false);
  const queryClient = useQueryClient();

  const save = useMutation({
    mutationFn: async () => {
      await apiClient.put("/api/settings", { values: { "mcp.instructions": text } });
    },
    onSuccess: () => {
      setSaved(true);
      // The catalogue carries this text, so the prompt on this page and the
      // handshake an agent gets cannot disagree with what is in the box.
      queryClient.invalidateQueries({ queryKey: ["mcp", "catalogue"] });
      window.setTimeout(() => setSaved(false), 2500);
    },
  });

  return (
    <Panel>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm font-medium text-foreground">What agents are told</p>
          <p className="mt-1 max-w-xl text-sm leading-relaxed text-text-secondary">
            Sent on connect, and with every question in the Ask panel. Say what
            this system is for and what your words mean. An agent told that a
            customer is a company and never a person stops guessing.
          </p>
        </div>
        <button
          type="button"
          onClick={() => save.mutate()}
          disabled={save.isPending || text === current}
          className="rounded-lg border border-border px-3 py-1.5 text-sm font-medium text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          {save.isPending ? "Saving" : saved ? "Saved" : "Save"}
        </button>
      </div>

      <textarea
        value={text}
        onChange={(event) => setText(event.target.value)}
        rows={4}
        placeholder="Northwind runs our wholesale orders. A customer is a company, never a person."
        className="mt-3 w-full resize-y rounded-lg border border-border bg-background px-3 py-2 text-sm leading-relaxed text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/20"
      />

      {save.isError ? (
        <p className="mt-2 text-sm text-warning-text">
          That could not be saved. You may not have permission to change settings.
        </p>
      ) : null}
    </Panel>
  );
}

function ServerAddress({ endpoint }: { endpoint: string }) {
  const address = apiBase() + endpoint;
  return (
    <Panel>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm font-medium text-foreground">Server address</p>
          <p className="mt-1 truncate font-mono text-xs text-text-secondary">{address}</p>
        </div>
        <CopyButton value={address} label="Copy" />
      </div>
    </Panel>
  );
}

// ---------------------------------------------------------------------------

function ConnectedAgents({
  agents,
  groups,
  loading,
  onConnect,
}: {
  agents: APIKey[];
  groups: CatalogueGroup[];
  loading: boolean;
  onConnect: () => void;
}) {
  const revoke = useRevokeAPIKey();
  const { confirm, dialog } = useConfirm();

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-base font-semibold text-foreground">Connected agents</h2>
        <button
          type="button"
          onClick={onConnect}
          className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Connect an agent
        </button>
      </div>

      {loading ? (
        <div className="h-24 animate-pulse rounded-xl border border-border bg-bg-secondary" />
      ) : agents.length === 0 ? (
        <Panel>
          <div className="py-6 text-center">
            <Bot className="mx-auto h-8 w-8 text-text-muted" aria-hidden="true" />
            <p className="mt-3 text-sm font-medium text-foreground">No agents yet</p>
            <p className="mx-auto mt-1 max-w-sm text-sm leading-relaxed text-text-secondary">
              Connect one and it can read the parts of this system you allow,
              from wherever you already work.
            </p>
          </div>
        </Panel>
      ) : (
        <div className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-bg-elevated">
          {agents.map((agent) => {
            const tools = grantedTools(agent, groups);
            return (
              <div key={agent.id} className="flex flex-wrap items-start justify-between gap-4 p-4">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-semibold text-foreground">{agent.name}</span>
                    <span className="font-mono text-xs text-text-muted">{agent.prefix}</span>
                  </div>
                  <p className="mt-1 text-sm text-text-secondary">
                    {tools.length === 0
                      ? "Every tool this key's owner may use."
                      : tools.length + " tool" + (tools.length === 1 ? "" : "s") + ": " + tools.slice(0, 6).join(", ") +
                        (tools.length > 6 ? ", and " + (tools.length - 6) + " more" : "")}
                  </p>
                  <p className="mt-1 text-xs text-text-muted">
                    {agent.last_used_at ? "Last used " + new Date(agent.last_used_at).toLocaleDateString() : "Never used"}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    const ok = await confirm({
                      title: "Revoke " + agent.name,
                      description:
                        "The agent stops working immediately, and its key cannot be " +
                        "brought back. Connect it again to issue a new one.",
                      confirmLabel: "Revoke",
                      danger: true,
                    });
                    if (ok) {
                      revoke.mutate(agent.id);
                    }
                  }}
                  className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm font-medium text-danger-text transition-colors hover:bg-danger/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-danger/40"
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  Revoke
                </button>
              </div>
            );
          })}
        </div>
      )}
      {dialog}
    </section>
  );
}

// ---------------------------------------------------------------------------

function ConnectPanel({ catalogue, onDone }: { catalogue: Catalogue; onDone: () => void }) {
  const create = useCreateAPIKey();
  const [name, setName] = useState("Claude Code");
  const [picked, setPicked] = useState<Set<string>>(() => readOnlyEndpoints(catalogue));
  const [issued, setIssued] = useState<string | null>(null);

  const grantable = useMemo(
    () => catalogue.groups.flatMap((group) => group.tools).filter((tool) => Boolean(tool.endpoint)),
    [catalogue.groups],
  );
  const reads = grantable.filter((tool) => !tool.writes);

  const toggle = (endpoint: string) => {
    setPicked((current) => {
      const next = new Set(current);
      if (next.has(endpoint)) {
        next.delete(endpoint);
      } else {
        next.add(endpoint);
      }
      return next;
    });
  };

  if (issued) {
    return <IssuedKey token={issued} catalogue={catalogue} granted={picked} name={name} onDone={onDone} />;
  }

  return (
    <section className="space-y-5 rounded-xl border border-border bg-bg-elevated p-5">
      <div>
        <h2 className="text-base font-semibold text-foreground">Connect an AI agent</h2>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          It gets a key that acts as you, and can use only the tools you tick.
        </p>
      </div>

      <div>
        <label htmlFor="agent-name" className="block text-sm font-medium text-foreground">
          Name
        </label>
        <input
          id="agent-name"
          value={name}
          onChange={(event) => setName(event.target.value)}
          className="mt-2 w-full max-w-sm rounded-lg border border-border bg-background px-3 py-2 text-sm text-foreground focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
        />
        <p className="mt-1.5 text-xs text-text-muted">Which agent, so you know what to revoke later.</p>
      </div>

      <div>
        <p className="text-sm font-medium text-foreground">What it may do</p>
        <div className="mt-2 flex flex-wrap gap-2">
          <Preset label={"Everything (" + grantable.length + ")"} onClick={() => setPicked(new Set(grantable.map((tool) => tool.endpoint as string)))} />
          <Preset label={"Read only (" + reads.length + ")"} onClick={() => setPicked(readOnlyEndpoints(catalogue))} />
          <Preset label="None" onClick={() => setPicked(new Set())} />
        </div>
        <p className="mt-2 text-xs text-text-muted">
          Everything means everything this key{"'"}s owner is already allowed to
          do. It does not add permissions, and the rest stay off.
        </p>
        {!catalogue.writes_enabled ? (
          <p className="mt-2 flex items-start gap-2 text-xs leading-relaxed text-text-secondary">
            <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warning" aria-hidden="true" />
            <span>
              Writing through MCP is switched off for this server, so the tools
              marked below are listed but will refuse. Turn it on with{" "}
              <Code>MCP_WRITE_ENABLED=true</Code>.
            </span>
          </p>
        ) : null}
      </div>

      <div className="space-y-5">
        {catalogue.groups.map((group) => (
          <fieldset key={group.label}>
            <legend className="text-xs font-semibold uppercase tracking-wide text-text-muted">
              {group.label}
            </legend>
            <div className="mt-2 space-y-2.5">
              {grantsOf(group).map((grant) => (
                <GrantRow
                  key={grant.key}
                  grant={grant}
                  checked={grant.endpoint === "" || picked.has(grant.endpoint)}
                  onToggle={() => grant.endpoint && toggle(grant.endpoint)}
                />
              ))}
            </div>
          </fieldset>
        ))}
      </div>

      <div className="flex flex-wrap items-center gap-3 border-t border-border pt-4">
        <button
          type="button"
          disabled={create.isPending || name.trim() === ""}
          aria-busy={create.isPending}
          onClick={() => {
            // The MCP endpoint itself is always granted. Without it the key
            // cannot reach the server at all, and every tool it was given is
            // unreachable in a way that reads as the grant being wrong.
            const endpoints = [
              ...(catalogue.always_endpoints ?? [catalogue.required_endpoint]),
              ...Array.from(picked),
            ];
            create.mutate(
              { name: name.trim(), kind: "secret", endpoints },
              { onSuccess: (result) => setIssued(result.token) },
            );
          }}
          className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 disabled:cursor-not-allowed"
        >
          <KeyRound className="h-4 w-4" aria-hidden="true" />
          {create.isPending ? "Creating" : "Create the key (" + countTools(catalogue, picked) + " tools)"}
        </button>
        <button
          type="button"
          onClick={onDone}
          className="rounded-lg px-3 py-2 text-sm font-medium text-text-secondary transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          Cancel
        </button>
      </div>
    </section>
  );
}

function readOnlyEndpoints(catalogue: Catalogue): Set<string> {
  const out = new Set<string>();
  for (const group of catalogue.groups) {
    for (const tool of group.tools) {
      if (tool.endpoint && !tool.writes) {
        out.add(tool.endpoint);
      }
    }
  }
  return out;
}

function Preset({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="rounded-full border border-border px-3.5 py-1.5 text-sm font-medium text-foreground transition-colors hover:bg-bg-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
    >
      {label}
    </button>
  );
}

// A grant is one endpoint and the tools it turns on.
//
// Several tools can share a route: describe_blogs and list_blogs are both
// GET /api/v1/blogs, because describing a resource you may read is reading it.
// One checkbox per tool would therefore have ticked and unticked its
// neighbour, which reads as a bug rather than as two names for one permission.
// One checkbox per grant, naming what it turns on, is the honest shape.
interface Grant {
  key: string;
  endpoint: string;
  tools: CatalogueTool[];
  writes: boolean;
}

function grantsOf(group: CatalogueGroup): Grant[] {
  const byEndpoint = new Map<string, Grant>();
  for (const tool of group.tools) {
    const endpoint = tool.endpoint ?? "";
    const existing = byEndpoint.get(endpoint);
    if (existing) {
      existing.tools.push(tool);
      existing.writes = existing.writes || tool.writes;
      continue;
    }
    byEndpoint.set(endpoint, {
      key: endpoint === "" ? group.label + ":always" : endpoint,
      endpoint,
      tools: [tool],
      writes: tool.writes,
    });
  }
  return Array.from(byEndpoint.values());
}

// How many tools the ticks turn on.
//
// Two counts were wrong here before this one. Counting the ticked endpoints
// said four where the preset said six, because describe and list share a
// route. Counting every tool the key ends up with said nine, because it
// swept in the three that cannot be withheld. This counts what the ticks
// control, which is what the presets count, so the two agree. The three that
// are always available say so on their own row.
function countTools(catalogue: Catalogue, picked: Set<string>): number {
  let total = 0;
  for (const group of catalogue.groups) {
    for (const tool of group.tools) {
      if (tool.endpoint && picked.has(tool.endpoint)) {
        total += 1;
      }
    }
  }
  return total;
}

function GrantRow({
  grant,
  checked,
  onToggle,
}: {
  grant: Grant;
  checked: boolean;
  onToggle: () => void;
}) {
  const fixed = grant.endpoint === "";
  return (
    <label className={"flex items-start gap-3 " + (fixed ? "opacity-60" : "cursor-pointer")}>
      <input
        type="checkbox"
        checked={checked}
        disabled={fixed}
        onChange={onToggle}
        className="mt-0.5 h-4 w-4 shrink-0 rounded border-border text-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
      />
      <span className="min-w-0">
        <span className="flex flex-wrap items-center gap-2">
          {grant.tools.map((tool) => (
            <span key={tool.name} className="font-mono text-sm font-medium text-foreground">
              {tool.name}
            </span>
          ))}
          {grant.writes ? (
            <span className="rounded-full bg-warning/10 px-2 py-0.5 text-[0.6875rem] font-semibold text-warning-text">
              Makes changes
            </span>
          ) : null}
          {fixed ? <span className="text-xs text-text-muted">always available</span> : null}
        </span>
        <span className="mt-0.5 block text-sm leading-relaxed text-text-secondary">
          {grant.tools[0].description}
        </span>
      </span>
    </label>
  );
}

// ---------------------------------------------------------------------------

function IssuedKey({
  token,
  catalogue,
  granted,
  name,
  onDone,
}: {
  token: string;
  catalogue: Catalogue;
  granted: Set<string>;
  name: string;
  onDone: () => void;
}) {
  const address = apiBase() + catalogue.endpoint;
  const tools = catalogue.groups
    .flatMap((group) => group.tools)
    .filter((tool) => !tool.endpoint || granted.has(tool.endpoint));
  const prompt = briefing({
    app: catalogue.app,
    address,
    token,
    tools,
    instructions: catalogue.instructions,
  });
  const config = JSON.stringify(
    { mcpServers: { [name.toLowerCase().replace(/[^a-z0-9]+/g, "-")]: { url: address, headers: { Authorization: "Bearer " + token } } } },
    null,
    2,
  );

  return (
    <section className="space-y-5 rounded-xl border border-success/30 bg-success/5 p-5">
      <div>
        <h2 className="text-base font-semibold text-foreground">{name} is connected</h2>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          This is the only time the key is shown. It is stored as a hash, so
          nobody can read it back to you later, including us.
        </p>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-background p-3">
        <code className="min-w-0 flex-1 truncate font-mono text-xs text-foreground">{token}</code>
        <CopyButton value={token} label="Copy key" />
      </div>

      <div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm font-medium text-foreground">Configuration</p>
          <CopyButton value={config} label="Copy configuration" />
        </div>
        <pre className="mt-2 overflow-x-auto rounded-lg border border-border bg-background p-3 font-mono text-xs leading-relaxed text-text-secondary">
          {config}
        </pre>
      </div>

      <div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm font-medium text-foreground">What to tell the agent</p>
          <CopyButton value={prompt} label="Copy prompt" />
        </div>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          Paste this where your agent takes instructions. It lists the tools
          this key holds, how to call them, and what to do when one is refused.
        </p>
        <pre className="mt-2 max-h-80 overflow-auto rounded-lg border border-border bg-background p-3 font-mono text-xs leading-relaxed text-text-secondary">
          {prompt}
        </pre>
      </div>

      <button
        type="button"
        onClick={onDone}
        className="rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
      >
        Done
      </button>
    </section>
  );
}
`
}
