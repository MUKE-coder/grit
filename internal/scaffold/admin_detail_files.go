package scaffold

import "strings"

// adminResourceDetailPage returns the generic record detail page. Every "view"
// action navigates here instead of opening a modal: it presents the record's
// fields, lets you edit in place (reusing the FormSheet), and — the important
// part — fetches every RELATED table (a resource's own inline line-items, plus
// any registry resource that belongs_to this one) so an Invoice shows its items
// and payments without a hand-written page.
// adminUseResourceDetailController emits hooks/use-resource-detail-controller.ts.
func adminUseResourceDetailController() string {
	return `"use client";

import { useCallback, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import type {
  RelatedResource,
  ResourceDefinition,
  ResourceDetailController,
  TableAction,
} from "@/lib/resource";
import { useResourceItem, useDeleteResource } from "@/hooks/use-resource";
import { apiClient } from "@/lib/api-client";
import { resources } from "@/resources";

/*
 * Everything a resource DETAIL page needs except the markup.
 *
 * The list page got this treatment first, and the reasoning is the same: the
 * data was never the hard part, the rest of the page was. Loading one record
 * is a hook call. Working out which other resources point at this one, pulling
 * the inline line-item fields out of the form definition, fetching a
 * server-rendered PDF through the auth interceptor rather than a bare link,
 * and routing back to the list after a delete are not.
 *
 * const c = useResourceDetailController(resource, id)
 * <MyDetail record={c.record} onEdit={c.edit} sections={c.related} />
 */

/** The first present human-readable field, else the resource's own label. */
function titleOf(resource: ResourceDefinition, record: Record<string, unknown> | undefined): string {
  if (!record) return resource.label?.singular ?? resource.name;
  for (const key of ["number", "title", "name", "label", "reference", "slug", "email"]) {
    const value = record[key];
    if (typeof value === "string" && value) return value;
  }
  return resource.label?.singular ?? resource.name;
}

export function useResourceDetailController<T = Record<string, unknown>>(
  resource: ResourceDefinition,
  id: string,
): ResourceDetailController<T> {
  const router = useRouter();
  const { data, isLoading } = useResourceItem<T>(resource.endpoint, id);
  const record = data?.data;

  const [editing, setEditing] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [isPdfBusy, setPdfBusy] = useState(false);

  // The same actions the list honours. Without this the detail page offered
  // Edit and Delete on a resource that had removed both from its table.
  const actions = resource.table.actions ?? ["create", "view", "edit", "delete"];
  const can = (action: TableAction) => actions.includes(action);

  const singular = resource.label?.singular ?? resource.name;
  const { mutate: deleteItem, isPending: isDeleting } = useDeleteResource(resource.endpoint, singular);

  // Through apiClient, not a bare <a href>: that way the auth cookies, the
  // CSRF header and the 401-refresh interceptor all apply. A link gets none
  // of them and silently downloads a login page.
  const downloadPdf = useCallback(async () => {
    setPdfBusy(true);
    try {
      const res = await apiClient.get(resource.endpoint + "/" + id + "/pdf", {
        responseType: "blob",
      });
      const url = URL.createObjectURL(new Blob([res.data], { type: "application/pdf" }));
      window.open(url, "_blank", "noopener,noreferrer");
      // Revoked late: revoking straight away can race the new tab's load.
      setTimeout(() => URL.revokeObjectURL(url), 60000);
    } finally {
      setPdfBusy(false);
    }
  }, [resource.endpoint, id]);

  const lineItemFields = useMemo(
    () => (resource.form?.fields ?? []).filter((f) => f.type === "line-items"),
    [resource.form?.fields],
  );

  // Other resources in the registry that belong to this one, found by a
  // relationship-select whose relatedEndpoint is this endpoint. Anything
  // already rendered inline as line items is skipped, so it is not shown twice.
  const related = useMemo<RelatedResource[]>(() => {
    const inlineEndpoints = new Set(
      (resource.form?.fields ?? [])
        .filter((f) => f.type === "line-items" && f.itemEndpoint)
        .map((f) => f.itemEndpoint as string),
    );
    const out: RelatedResource[] = [];
    for (const other of resources) {
      if (other.slug === resource.slug || other.hidden || inlineEndpoints.has(other.endpoint)) continue;
      const fkField = (other.form?.fields ?? []).find(
        (f) => f.type === "relationship-select" && f.relatedEndpoint === resource.endpoint,
      );
      if (fkField) out.push({ resource: other, fk: fkField.key });
    }
    return out;
  }, [resource]);

  const columns = useMemo(
    () => resource.table.columns.filter((col) => !col.hidden),
    [resource.table.columns],
  );

  const back = useCallback(() => {
    router.push("/resources/" + resource.slug);
  }, [router, resource.slug]);

  return {
    resource,
    id,

    record,
    isLoading,
    notFound: !isLoading && !record,
    title: titleOf(resource, record as Record<string, unknown> | undefined),

    columns,
    lineItemFields,
    related,

    can,
    edit: () => setEditing(true),
    remove: () => setConfirmOpen(true),
    print: () => window.print(),
    downloadPdf,
    back,
    isPdfBusy,
    isDeleting,

    form: { open: editing, item: (record ?? null) as T | null, close: () => setEditing(false) },
    confirmDelete: {
      open: confirmOpen,
      confirm: () => {
        setConfirmOpen(false);
        // Back to the list: staying on the detail page of a record that no
        // longer exists shows "could not be found", which reads as an error
        // rather than as the delete having worked.
        deleteItem(id, { onSuccess: back });
      },
      cancel: () => setConfirmOpen(false),
    },
  };
}
`
}

func adminResourceDetailPage() string {
	return `"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import dynamic from "next/dynamic";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { apiClient } from "@/lib/api-client";
import type { ResourceDefinition, ColumnDefinition, FieldDefinition } from "@/lib/resource";
import { useResource } from "@/hooks/use-resource";
import { useResourceDetailController } from "@/hooks/use-resource-detail-controller";
import { renderCell, getNestedValue } from "@/components/tables/cell-renderers";
import { DataTable } from "@/components/tables/data-table";
import { ConfirmModal } from "@/components/ui/confirm-modal";
import { ArrowLeft, Pencil, Trash2, Loader2, Printer, Plus, FileText, Clock } from "@/lib/icons";
import { useLocalizedResource } from "@/lib/i18n";
import { detailHref } from "@/lib/detail-href";
import { buttonClasses } from "@/components/ui/button";

// The form stack loads when a record is edited or a related one created, the way
// the list page loads it. Suspense covers the Vite admin, where dynamic() is
// React.lazy.
const FormSheet = dynamic(() =>
  import("@/components/forms/form-sheet").then((m) => m.FormSheet)
);

interface ResourceDetailPageProps {
  resource: ResourceDefinition;
  id: string;
}

// Convert a line-items field's itemFields into table columns for the detail
// view (read-only). renderCell handles the value formatting.
function itemColumns(itemFields: FieldDefinition[]): ColumnDefinition[] {
  return itemFields.map((f) => ({ key: f.key, label: f.label }));
}

interface HistoryEntry {
  id: string;
  user_id: string;
  action: string;
  severity: "info" | "warn" | "critical";
  summary: string;
  created_at: string;
}

interface ActorRow {
  id: string;
  email: string;
  first_name?: string;
  last_name?: string;
}

// The History tab: everything that happened to this record, newest first.
//
// It reads the semantic activity feed rather than the raw request log,
// because the feed already carries the four things somebody wants here: who,
// when, what they did, and which fields changed. Every generated handler
// emits a resource event and the audit subscriber turns it into a row, so
// this is a view onto something the project was already recording.
//
// What was missing was a way to ask for one record. The feed could be
// narrowed to every supplier and not to this supplier, so an editor looking
// at a row had to go to the system log and filter it by hand (grit#261).
//
// What it does not show is the old and new value of each field. The feed
// records which fields changed, never what they held, and that is a
// deliberate line: the activity log is readable by anybody holding
// audit.view, and copying values into it would make that permission a way to
// read every value anybody ever typed, including on a resource its holder is
// not allowed to open.
function RecordHistory({ resource, id }: { resource: ResourceDefinition; id: string }) {
  // The feed stores the entity name lowercased, which is what LogCreate and
  // its siblings write.
  const type = (resource.name ?? "").toLowerCase();

  const { data: entries, isLoading, isError } = useQuery<HistoryEntry[]>({
    queryKey: ["record-history", type, id],
    queryFn: async () => {
      const params = new URLSearchParams({
        resource_type: type,
        resource_id: id,
        page_size: "100",
      });
      const { data } = await apiClient.get<{ data: HistoryEntry[] }>(
        "/api/user-activity?" + params.toString()
      );
      return data.data ?? [];
    },
  });

  // One cached request for the names, not one per row. Staff who may not list
  // users get a 403 here, and the entry falls back to the actor id, which
  // still tells two actors apart.
  const { data: actors } = useQuery<Record<string, string>>({
    queryKey: ["record-history", "actors"],
    staleTime: 5 * 60 * 1000,
    queryFn: async () => {
      try {
        const { data } = await apiClient.get<{ data: ActorRow[] }>("/api/users?page_size=200");
        const map: Record<string, string> = {};
        for (const u of data.data ?? []) {
          const name = [u.first_name, u.last_name].filter(Boolean).join(" ").trim();
          map[u.id] = name !== "" ? name : u.email;
        }
        return map;
      } catch {
        return {};
      }
    },
  });

  const actorName = (userID: string) => {
    if (userID === "") return "System";
    return actors?.[userID] ?? userID;
  };

  if (isLoading) {
    return (
      <div className="flex items-center gap-2 rounded-xl border border-border bg-bg-elevated p-6 text-sm text-text-muted">
        <Loader2 className="h-4 w-4 animate-spin" /> Loading history…
      </div>
    );
  }

  // Said rather than shown as an empty list: "no history" and "we could not
  // fetch the history" look identical otherwise, and one of them is a bug.
  if (isError) {
    return (
      <div className="rounded-xl border border-border bg-bg-elevated p-6 text-sm text-text-muted">
        The history could not be loaded. You may not have permission to read the
        activity log.
      </div>
    );
  }

  if (!entries || entries.length === 0) {
    return (
      <div className="rounded-xl border border-border bg-bg-elevated p-6 text-sm text-text-muted">
        Nothing has been recorded against this record yet. Changes made from
        here, from the API or from a job will appear as they happen.
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-border bg-bg-elevated p-6">
      <h2 className="mb-5 text-sm font-semibold text-foreground">History</h2>
      <ol className="space-y-0">
        {entries.map((entry, i) => (
          <li key={entry.id} className="relative flex gap-4 pb-6 last:pb-0">
            {/* The rail, drawn per row and stopped on the last one so the
                line ends at the final entry rather than trailing past it. */}
            {i < entries.length - 1 && (
              <span
                aria-hidden="true"
                className="absolute left-[11px] top-6 bottom-0 w-px bg-border"
              />
            )}
            <span
              aria-hidden="true"
              className={
                "mt-1 grid h-[22px] w-[22px] shrink-0 place-items-center rounded-full border " +
                (entry.severity === "critical"
                  ? "border-danger/40 bg-danger/10 text-danger-text"
                  : entry.severity === "warn"
                    ? "border-warning/40 bg-warning/10 text-warning-text"
                    : "border-border bg-bg-tertiary text-text-muted")
              }
            >
              <Clock className="h-3 w-3" />
            </span>
            <div className="min-w-0 flex-1">
              <p className="text-sm text-foreground">{entry.summary}</p>
              <p className="mt-0.5 text-xs text-text-muted">
                {actorName(entry.user_id)}
                {" · "}
                <time dateTime={entry.created_at}>
                  {new Date(entry.created_at).toLocaleString()}
                </time>
                {" · "}
                <span className="font-mono">{entry.action}</span>
              </p>
            </div>
          </li>
        ))}
      </ol>
    </div>
  );
}

// v3.145.0: a thin router, the same split ResourcePage has. A DetailPage slot
// replaces everything below, so it is checked first and unconditionally:
// somebody who has supplied a whole page owns its header and its dialogs too.
export function ResourceDetailPage({ resource: definition, id }: ResourceDetailPageProps) {
  const resource = useLocalizedResource(definition);
  const CustomPage = resource.components?.DetailPage;
  if (CustomPage) return <CustomPage resource={resource} id={id} />;
  return <ResourceDetailView resource={resource} id={id} />;
}

// The default detail view. Every piece of state it uses comes from
// useResourceDetailController, so this component is markup and nothing else.
// That is the proof the hook is complete enough to build your own on.
function ResourceDetailView({ resource, id }: ResourceDetailPageProps) {
  const c = useResourceDetailController(resource, id);
  const [tab, setTab] = useState<"details" | "history">("details");

  const CustomHeader = resource.components?.DetailHeader;
  const CustomFields = resource.components?.DetailFields;
  const CustomAside = resource.components?.DetailAside;

  const record = c.record;
  const isLoading = c.isLoading;
  const lineItemFields = c.lineItemFields;
  const related = c.related;
  const pdfBusy = c.isPdfBusy;
  const isDeleting = c.isDeleting;
  const downloadPdf = c.downloadPdf;
  const setEditing = (open: boolean) => (open ? c.edit() : c.form.close());
  const setConfirmDelete = (open: boolean) => (open ? c.remove() : c.confirmDelete.cancel());
  const editing = c.form.open;
  const confirmDelete = c.confirmDelete.open;

  if (isLoading) {
    return (
      <div className="flex items-center gap-2 p-8 text-sm text-text-muted">
        <Loader2 className="h-4 w-4 animate-spin" /> Loading…
      </div>
    );
  }
  if (!record) {
    return (
      <div className="p-8">
        <Link href={"/resources/" + resource.slug} className="text-sm text-accent-text hover:underline">
          ← Back to {resource.label?.plural ?? resource.name}
        </Link>
        <p className="mt-4 text-sm text-text-muted">This record could not be found.</p>
      </div>
    );
  }

  const cols = c.columns;

  return (
    // space-y-6 rather than a margin on each block. A DetailAside or
    // DetailFields component is somebody else's, and it should not have to know
    // this page's rhythm to sit correctly in it.
    <div id="print-area" className="space-y-6">
      {/* Header */}
      {CustomHeader ? (
        <CustomHeader resource={resource} id={id} controller={c} />
      ) : (
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <Link
            href={"/resources/" + resource.slug}
            className="no-print mb-2 inline-flex items-center gap-1 text-xs text-text-muted hover:text-foreground"
          >
            <ArrowLeft className="h-3.5 w-3.5" /> Back to {resource.label?.plural ?? resource.name}
          </Link>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">{c.title}</h1>
          <p className="text-sm text-text-muted">{resource.label?.singular ?? resource.name} details</p>
        </div>
        <div className="no-print flex items-center gap-2">
          {/* The PDF is rendered server-side (GET <endpoint>/:id/pdf) so it
              looks the same everywhere and can be emailed or archived —
              unlike the browser's print dialog, which only reproduces the
              page. Fetched through apiClient rather than opened as a bare
              link: auth rides HttpOnly cookies, and a cross-origin top-level
              navigation (admin :3001 → api :8080) would not reliably carry
              them. The blob is opened in a new tab for viewing/saving. */}
          <button
            onClick={downloadPdf}
            disabled={pdfBusy}
            className="inline-flex items-center gap-1.5 rounded-lg border border-border px-3 py-2 text-sm text-text-secondary hover:border-accent/40 hover:text-foreground transition-colors disabled:opacity-50"
          >
            {pdfBusy ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileText className="h-4 w-4" />}
            PDF
          </button>
          <button
            onClick={() => window.print()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-border px-3 py-2 text-sm text-text-secondary hover:border-accent/40 hover:text-foreground transition-colors"
          >
            <Printer className="h-4 w-4" /> Print
          </button>
          {c.can("edit") && (
          <button
            onClick={() => setEditing(true)}
            className={buttonClasses()}
          >
            <Pencil className="h-4 w-4" /> Edit
          </button>
          )}
          {c.can("delete") && (
          <button
            disabled={isDeleting}
            onClick={() => setConfirmDelete(true)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-border px-3 py-2 text-sm text-text-secondary hover:border-danger/40 hover:text-danger-text disabled:opacity-50 transition-colors"
          >
            <Trash2 className="h-4 w-4" /> Delete
          </button>
          )}
        </div>
      </div>

      )}

      {/* Details or History. A strip rather than a section at the bottom of
          the page: a record with related tables already scrolls, and a
          history nobody scrolls to is a history nobody reads.

          no-print because the printed record and the PDF are the record, not
          the audit trail of it. */}
      <div className="no-print flex items-center gap-1 border-b border-border">
        {([
          ["details", resource.label?.singular ?? resource.name],
          ["history", "History"],
        ] as const).map(([key, label]) => (
          <button
            key={key}
            type="button"
            onClick={() => setTab(key)}
            aria-current={tab === key ? "page" : undefined}
            className={
              "-mb-px border-b-2 px-3 py-2 text-sm transition-colors " +
              (tab === key
                ? "border-accent text-foreground"
                : "border-transparent text-text-muted hover:text-foreground")
            }
          >
            {label}
          </button>
        ))}
      </div>

      {tab === "history" && <RecordHistory resource={resource} id={id} />}

      {tab === "details" && (
      <>
      {/* Details */}
      {CustomFields ? (
        <CustomFields resource={resource} id={id} controller={c} />
      ) : (
      <div className="rounded-xl border border-border bg-bg-elevated p-6">
        <h2 className="mb-5 text-sm font-semibold text-foreground">Details</h2>
        <dl className="grid grid-cols-1 gap-x-8 gap-y-5 sm:grid-cols-2 lg:grid-cols-3">
          {cols.map((col) => (
            <div key={col.key} className="min-w-0">
              <dt className="text-xs font-medium uppercase tracking-wide text-text-muted">{col.label}</dt>
              <dd className="mt-1 break-words text-sm text-foreground">
                {renderCell(col, getNestedValue(record, col.key), record)}
              </dd>
            </div>
          ))}
        </dl>
      </div>
      )}

      {/* Anything of your own that belongs between the fields and the related
          records: a status timeline, an activity feed, a map. */}
      {CustomAside && <CustomAside resource={resource} id={id} controller={c} />}

      {/* Inline line-items on this resource */}
      {lineItemFields.map((f) =>
        f.itemEndpoint && f.foreignKey ? (
          <RelatedTable
            key={f.key}
            title={f.label}
            endpoint={f.itemEndpoint}
            fk={f.foreignKey}
            parentId={id}
            columns={itemColumns(f.itemFields ?? [])}
          />
        ) : null
      )}

      {/* Related registry resources — not part of the printed record */}
      {related.length > 0 && (
        <div className="no-print space-y-6">
          {related.map(({ resource: r, fk }) => (
            <RelatedTable
              key={r.slug}
              title={r.label?.plural ?? r.name}
              endpoint={r.endpoint}
              fk={fk}
              parentId={id}
              columns={r.table.columns.filter((c) => !c.hidden)}
              slug={r.slug}
              createResource={r}
            />
          ))}
        </div>
      )}

      </>
      )}

      <ConfirmModal
        open={confirmDelete}
        title={"Delete this " + (resource.label?.singular ?? resource.name) + "?"}
        description="This cannot be undone."
        confirmLabel="Delete"
        variant="danger"
        loading={isDeleting}
        onCancel={c.confirmDelete.cancel}
        onConfirm={c.confirmDelete.confirm}
      />

      {editing && (
        <Suspense fallback={null}>
          <FormSheet resource={resource} item={record} onClose={() => setEditing(false)} />
        </Suspense>
      )}
    </div>
  );
}

function RelatedTable({
  title,
  endpoint,
  fk,
  parentId,
  columns,
  slug,
  createResource,
}: {
  title: string;
  endpoint: string;
  fk: string;
  parentId: string;
  columns: ColumnDefinition[];
  slug?: string;
  // When set, the table gets a "New <child>" button that opens the child's
  // create form pre-scoped to this parent (its belongs_to FK is pre-filled).
  createResource?: ResourceDefinition;
}) {
  const router = useRouter();
  const [creating, setCreating] = useState(false);
  const { data, isLoading } = useResource<Record<string, unknown>>(endpoint, {
    filters: { [fk]: parentId },
    pageSize: 100,
  });
  const rows = data?.data ?? [];
  const childLabel = createResource?.label?.singular ?? createResource?.name ?? "item";

  return (
    <div className="rounded-xl border border-border bg-bg-elevated">
      <div className="flex items-center justify-between gap-2 border-b border-border px-6 py-4">
        <div className="flex items-center gap-2">
          <h2 className="text-sm font-semibold text-foreground">{title}</h2>
          <span className="rounded-full bg-bg-hover px-2 py-0.5 text-xs text-text-muted">{rows.length}</span>
        </div>
        {createResource && (
          <button
            onClick={() => setCreating(true)}
            className={buttonClasses({ size: "sm", className: "no-print" })}
          >
            <Plus className="h-3.5 w-3.5" /> New {childLabel}
          </button>
        )}
      </div>
      <div className="p-2">
        <DataTable
          columns={columns}
          data={rows}
          isLoading={isLoading}
          onView={slug ? (item) => router.push(detailHref("/resources/" + slug, String(item.id))) : undefined}
        />
      </div>
      {creating && createResource && (
        <Suspense fallback={null}>
          <FormSheet
            resource={createResource}
            item={null}
            defaults={{ [fk]: parentId }}
            onClose={() => setCreating(false)}
          />
        </Suspense>
      )}
    </div>
  );
}
`
}

// adminResourceDetailRoute returns the thin per-resource [id] route wrapper that
// renders <ResourceDetailPage> for a given resource. Emitted for every resource
// so "view" always has a page to land on.
// adminDetailHrefTS emits lib/detail-href.ts: the one place that knows how a
// detail URL is spelled in this project.
//
// Three screens link to a record: the resource table's row click, the
// relationship picker's jump to a related row, and the support ticket list.
// They spelled the URL out, so the shape was repeated three times and a project
// whose routes were a different shape had three places to fix.
func adminDetailHrefTS(opts Options) string {
	if opts.StaticExport() {
		return `// Where a record's detail page lives.
//
// This app is a static export: there is no server to fill a dynamic segment,
// and the ids are rows in a database the build never sees. So the detail page
// is one file at <base>/view and the record arrives in the query string.
export function detailHref(base: string, id: string | number): string {
  return base + "/view?id=" + encodeURIComponent(String(id));
}
`
	}
	return `// Where a record's detail page lives.
//
// A dynamic segment, filled per request by the server (Next) or by the router
// in the browser (TanStack).
export function detailHref(base: string, id: string | number): string {
  return base + "/" + encodeURIComponent(String(id));
}
`
}

// adminDetailSegment is the directory a resource's detail page lives in.
//
// "[id]" for a Next app with a server, which fills the segment per request.
// "view" for a static export, which cannot: the id arrives as ?id= instead.
// The TanStack admin keeps its own "$id" convention and does not come here.
func adminDetailSegment(opts Options) string {
	if opts.StaticExport() {
		return "view"
	}
	return "[id]"
}

func adminResourceDetailRoute(camelName, pluralKebab, pascalName string, opts Options) string {
	// A static export cannot build a dynamic segment, because its values are rows
	// in a database and the build has no database. The id moves to the query
	// string: one page, built once, that reads which record to show at runtime.
	// Same component, same screen, a URL the build can produce.
	if opts.StaticExport() {
		src := `"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { ResourceDetailPage } from "@/components/resource/resource-detail-page";
import { {{CAMEL}}Resource } from "@/resources/{{KEBAB}}/{{KEBAB}}";

// useSearchParams cannot be read while prerendering: the params are not known
// until a browser has a URL. Suspense gives React something to render until
// then, and without it the export fails the whole build.
export default function {{PASCAL}}DetailPage() {
  return (
    <Suspense fallback={<div className="p-8 text-sm text-text-muted">Loading...</div>}>
      <{{PASCAL}}Detail />
    </Suspense>
  );
}

function {{PASCAL}}Detail() {
  const id = useSearchParams().get("id") ?? "";
  return <ResourceDetailPage resource={{{CAMEL}}Resource} id={id} />;
}
`
		src = strings.ReplaceAll(src, "{{CAMEL}}", camelName)
		src = strings.ReplaceAll(src, "{{KEBAB}}", pluralKebab)
		src = strings.ReplaceAll(src, "{{PASCAL}}", pascalName)
		return src
	}

	src := `"use client";

import { use } from "react";
import { ResourceDetailPage } from "@/components/resource/resource-detail-page";
import { {{CAMEL}}Resource } from "@/resources/{{KEBAB}}/{{KEBAB}}";

export default function {{PASCAL}}DetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  return <ResourceDetailPage resource={{{CAMEL}}Resource} id={id} />;
}
`
	src = strings.ReplaceAll(src, "{{CAMEL}}", camelName)
	src = strings.ReplaceAll(src, "{{KEBAB}}", pluralKebab)
	src = strings.ReplaceAll(src, "{{PASCAL}}", pascalName)
	return src
}

// adminResourceDetailRouteTanStack is the TanStack equivalent of the Next detail
// route wrapper — a $id route that reads the param and renders <ResourceDetailPage>.
func adminResourceDetailRouteTanStack(camelName, pluralKebab string) string {
	src := `import { createFileRoute } from '@tanstack/react-router'
import { ResourceDetailPage } from '@/components/resource/resource-detail-page'
import { {{CAMEL}}Resource } from '@/resources/{{KEBAB}}/{{KEBAB}}'

export const Route = createFileRoute('/_dashboard/resources/{{KEBAB}}/$id')({
  component: RouteComponent,
})

function RouteComponent() {
  const { id } = Route.useParams()
  return <ResourceDetailPage resource={{{CAMEL}}Resource} id={id} />
}
`
	src = strings.ReplaceAll(src, "{{CAMEL}}", camelName)
	src = strings.ReplaceAll(src, "{{KEBAB}}", pluralKebab)
	return src
}
