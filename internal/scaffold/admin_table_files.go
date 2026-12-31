package scaffold

// adminDataTable returns the advanced DataTable component.
func adminDataTable() string {
	return `"use client";

import { useT } from "@/lib/i18n";
import { memo, useCallback, useEffect, useMemo, useRef, useState, type MouseEvent, type ReactNode } from "react";
import Link from "next/link";
import type { ColumnDefinition, RowActionDefinition } from "@/lib/resource";
import { ColumnHeader } from "./column-header";
import { renderCell, getNestedValue } from "./cell-renderers";
import { TableSkeleton } from "./table-skeleton";
import { TableEmptyState } from "./table-empty-state";
import { Eye, ArrowUpRight, Copy, Check, MoreHorizontal } from "@/lib/icons";

// ClickableCell wraps a rendered cell when the column defines onClick. The two
// built-ins ("link" → open the row, "copy" → copy the value) get an affordance
// icon on hover; a custom function is called with (value, row). stopPropagation
// keeps the cell click from bubbling to the row.
function ClickableCell({
  column,
  value,
  row,
  onView,
  children,
}: {
  column: ColumnDefinition;
  value: unknown;
  row: Record<string, unknown>;
  onView?: (item: Record<string, unknown>) => void;
  children: ReactNode;
}) {
  const [copied, setCopied] = useState(false);
  const behavior = column.onClick;
  if (!behavior) return <>{children}</>;

  const handle = (e: MouseEvent) => {
    e.stopPropagation();
    if (behavior === "link") {
      onView?.(row);
    } else if (behavior === "copy") {
      const text = value == null ? "" : String(value);
      if (navigator.clipboard) {
        navigator.clipboard.writeText(text).then(() => {
          setCopied(true);
          setTimeout(() => setCopied(false), 1200);
        });
      }
    } else if (typeof behavior === "function") {
      behavior(value, row);
    }
  };

  const title =
    behavior === "link" ? "Open" : behavior === "copy" ? "Copy" : undefined;

  return (
    <button
      type="button"
      onClick={handle}
      title={title}
      className="group/cell inline-flex min-h-[24px] max-w-full items-center gap-1.5 text-left hover:text-accent transition-colors"
    >
      <span className="truncate">{children}</span>
      {behavior === "link" && (
        <ArrowUpRight className="h-3 w-3 shrink-0 opacity-0 group-hover/cell:opacity-60 transition-opacity" />
      )}
      {behavior === "copy" &&
        (copied ? (
          <Check className="h-3 w-3 shrink-0 text-success" />
        ) : (
          <Copy className="h-3 w-3 shrink-0 opacity-0 group-hover/cell:opacity-60 transition-opacity" />
        ))}
    </button>
  );
}

// Generic in the row type so a typed customisation can wrap it. A
// ResourceCustomisation<Product> hands its Table slot Product[], and without
// the type parameter (props) => <Card><DataTable {...props} /></Card> would not
// compile — Product has no index signature.
interface DataTableProps<T extends object = Record<string, unknown>> {
  columns: ColumnDefinition<T>[];
  data: T[];
  isLoading?: boolean;
  /** Refetching with rows on screen: they stay, and a bar shows above them. */
  isFetching?: boolean;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  onSort?: (key: string) => void;
  selectedRows?: string[];
  onSelectRows?: (rows: string[]) => void;
  onView?: (item: T) => void;
  onEdit?: (item: T) => void;
  onDelete?: (id: string) => void;
  /** Extra per-row actions from the resource's table.rowActions. */
  rowActions?: RowActionDefinition[];
  /**
   * Whether a search or a filter is narrowing these rows. It decides which
   * empty state to show: advice about filters is only useful to somebody who
   * set one.
   */
  isFiltered?: boolean;
}

// The default for selectedRows. A fresh [] per render would rebuild the
// selection Set below on every render of a table nobody is selecting in.
const noSelection: string[] = [];

export function DataTable<T extends object = Record<string, unknown>>({
  columns: columnsProp,
  data: dataProp,
  isLoading,
  isFetching,
  sortBy,
  sortOrder,
  onSort,
  selectedRows = noSelection,
  onSelectRows,
  onView: onViewProp,
  onEdit: onEditProp,
  onDelete,
  rowActions,
  isFiltered,
}: DataTableProps<T>) {
  // The row type is erased once, here. Everything below reads cells by string
  // key, and a concrete interface has no index signature to read them through.
  // Doing it at the boundary keeps the cast in one place instead of scattering
  // it through the render.
  const columns = columnsProp as unknown as ColumnDefinition[];
  const data = dataProp as unknown as Record<string, unknown>[];
  const onView = onViewProp as ((item: Record<string, unknown>) => void) | undefined;
  const onEdit = onEditProp as ((item: Record<string, unknown>) => void) | undefined;
  const t = useT();

  // One Set per selection change, so each row asks "am I selected?" in
  // constant time. selectedRows.includes per row made a page of 100 rows with
  // 100 selected do 10,000 comparisons on every render.
  const selected = useMemo(() => new Set(selectedRows), [selectedRows]);
  const allIds = useMemo(() => data.map((row) => String(row.id)), [data]);
  const allSelected = allIds.length > 0 && allIds.every((id) => selected.has(id));

  // toggleRow reads the selection through a ref so its identity survives a
  // selection change. That is what lets the memoised rows below skip
  // re-rendering: ticking one box re-renders one row, not the page.
  const selectionRef = useRef(selectedRows);
  useEffect(() => {
    selectionRef.current = selectedRows;
  }, [selectedRows]);
  const toggleRow = useCallback(
    (id: string) => {
      if (!onSelectRows) return;
      const current = selectionRef.current;
      onSelectRows(current.includes(id) ? current.filter((r) => r !== id) : [...current, id]);
    },
    [onSelectRows],
  );

  if (isLoading) {
    return <TableSkeleton columns={columns.length + (onSelectRows ? 1 : 0) + (onView || onEdit || onDelete || (rowActions && rowActions.length) ? 1 : 0)} />;
  }

  if (data.length === 0) {
    return <TableEmptyState filtered={Boolean(isFiltered)} />;
  }

  const toggleAll = () => {
    if (!onSelectRows) return;
    onSelectRows(allSelected ? [] : allIds);
  };

  const hasActions = Boolean(onView || onEdit || onDelete || (rowActions && rowActions.length > 0));

  return (
    <div className="relative overflow-x-auto" aria-busy={isFetching || undefined}>
      {isFetching && (
        <div aria-hidden="true" className="absolute inset-x-0 top-0 h-0.5 animate-pulse bg-accent" />
      )}
      <table className="w-full">
        <thead>
          <tr className="border-b border-border">
            {onSelectRows && (
              <th className="w-[48px] px-4 py-3">
                {/* The padding is the point: a 16px checkbox is under the 24px
                    minimum target (WCAG 2.5.8), and the label is what the
                    pointer and the screen reader both get hold of. */}
                <label className="inline-flex cursor-pointer p-1">
                  <input
                    type="checkbox"
                    checked={allSelected}
                    onChange={toggleAll}
                    aria-label={allSelected ? "Clear the selection" : "Select every row on this page"}
                    className="h-4 w-4 rounded border-border bg-bg-tertiary accent-accent"
                  />
                </label>
              </th>
            )}
            {columns.map((col) => (
              <ColumnHeader
                key={col.key}
                column={col}
                sortBy={sortBy}
                sortOrder={sortOrder}
                onSort={onSort}
              />
            ))}
            {hasActions && (
              <th className="px-4 py-3 text-right text-xs font-medium text-text-muted uppercase tracking-wider w-[140px]">
                {t("table.actions", "Actions")}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {data.map((row, idx) => {
            const id = allIds[idx];
            return (
              <DataTableRow
                key={id || idx}
                id={id}
                row={row}
                columns={columns}
                isSelected={selected.has(id)}
                selectable={Boolean(onSelectRows)}
                onToggle={toggleRow}
                hasActions={hasActions}
                onView={onView}
                onEdit={onEdit}
                onDelete={onDelete}
                rowActions={rowActions}
              />
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

interface DataTableRowProps {
  id: string;
  row: Record<string, unknown>;
  columns: ColumnDefinition[];
  isSelected: boolean;
  selectable: boolean;
  onToggle: (id: string) => void;
  hasActions: boolean;
  onView?: (item: Record<string, unknown>) => void;
  onEdit?: (item: Record<string, unknown>) => void;
  onDelete?: (id: string) => void;
  rowActions?: RowActionDefinition[];
}

// rowName is what a row's checkbox calls it.
//
// "Select" on its own is what every row said before, so a screen reader read
// twenty identical checkboxes and the person had no way to tell which one they
// were ticking. The first column with readable text is the name a person would
// use, which is usually the title, and an id is the fallback rather than the
// first choice: nobody identifies a row by its uuid.
function rowName(row: Record<string, unknown>, columns: ColumnDefinition[]): string {
  for (const col of columns) {
    const value = row[col.key];
    if (typeof value === "string" && value.trim() && value.length < 80) {
      return value.trim();
    }
    if (typeof value === "number") return String(value);
  }
  return "this row";
}

// One row, memoised: it re-renders when its own row, its selected state or the
// table's column and action props change, and not when a neighbour is ticked.
const DataTableRow = memo(function DataTableRow({
  id,
  row,
  columns,
  isSelected,
  selectable,
  onToggle,
  hasActions,
  onView,
  onEdit,
  onDelete,
  rowActions,
}: DataTableRowProps) {

  return (
    <tr
      className={` + "`" + ` border-b border-border/50 transition-colors ${
        isSelected ? "bg-accent/5" : "hover:bg-bg-hover/50"
      }` + "`" + `}
    >
      {selectable && (
        <td className="px-4 py-3">
          <label className="inline-flex cursor-pointer p-1">
            <input
              type="checkbox"
              checked={isSelected}
              onChange={() => onToggle(id)}
              aria-label={"Select " + rowName(row, columns)}
              className="h-4 w-4 rounded border-border bg-bg-tertiary accent-accent"
            />
          </label>
        </td>
      )}
      {columns.map((col) => {
        // Read once: the value feeds both the click wrapper and the renderer.
        const value = getNestedValue(row, col.key);
        return (
          <td
            key={col.key}
            className="px-4 py-3 text-sm text-foreground"
            style={col.width ? { width: col.width } : undefined}
          >
            <ClickableCell column={col} value={value} row={row} onView={onView}>
              {renderCell(col, value, row)}
            </ClickableCell>
          </td>
        );
      })}
      {hasActions && (
        <td className="px-4 py-3 text-right text-sm">
          <RowActions
            row={row}
            id={id}
            columns={columns}
            onView={onView}
            onEdit={onEdit}
            onDelete={onDelete}
            rowActions={rowActions}
          />
        </td>
      )}
    </tr>
  );
});

/**
 * A row's actions: the two you reach for, then the rest behind a menu.
 *
 * Every action used to sit in the row, in a line, in the same grey. On the
 * users table that was View, Edit, Delete and Erase (GDPR) side by side,
 * which puts "remove this person's data permanently" one pixel-accurate
 * mis-click from "look at them", in a row that is 44px tall and repeated
 * twenty times down the page.
 *
 * So: View and Edit stay, because they are what the actions column is for.
 * Anything destructive goes in the menu, after a divider, in red. Reaching it
 * takes a click and a deliberate second one, which is the whole point.
 */
function RowActions({
  row,
  id,
  columns,
  onView,
  onEdit,
  onDelete,
  rowActions,
}: {
  row: Record<string, unknown>;
  id: string;
  columns: ColumnDefinition[];
  onView?: (row: Record<string, unknown>) => void;
  onEdit?: (row: Record<string, unknown>) => void;
  onDelete?: (id: string) => void;
  rowActions?: RowActionDefinition[];
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const wrapRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (event: globalThis.MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const extras = (rowActions ?? []).filter((a) => !a.visible || a.visible(row));
  const quiet = extras.filter((a) => a.variant !== "danger");
  const dangerous = extras.filter((a) => a.variant === "danger");
  const inMenu = quiet.length + dangerous.length + (onDelete ? 1 : 0);

  const itemClass =
    "flex w-full items-center px-3 py-2 text-left text-[13px] transition-grit ";

  return (
    <div ref={wrapRef} className="relative flex items-center justify-end gap-1">
      {onView && (
        <button
          type="button"
          onClick={() => onView(row)}
          aria-label={t("table.view", "View") + " " + rowName(row, columns)}
          className="rounded-md p-1.5 text-text-secondary transition-grit hover:bg-bg-hover hover:text-foreground"
        >
          <Eye className="h-4 w-4" />
        </button>
      )}
      {onEdit && (
        <button
          type="button"
          onClick={() => onEdit(row)}
          className="rounded-md px-2 py-1 text-[13px] text-text-secondary transition-grit hover:bg-bg-hover hover:text-foreground"
        >
          {t("form.edit", "Edit")}
        </button>
      )}

      {inMenu > 0 && (
        <>
          <button
            type="button"
            onClick={() => setOpen((v) => !v)}
            aria-haspopup="menu"
            aria-expanded={open}
            aria-label={t("table.moreActions", "More actions for") + " " + rowName(row, columns)}
            className="rounded-md p-1.5 text-text-secondary transition-grit hover:bg-bg-hover hover:text-foreground"
          >
            <MoreHorizontal className="h-4 w-4" />
          </button>

          {open && (
            <div
              role="menu"
              className="absolute right-0 top-full z-20 mt-1 min-w-[180px] overflow-hidden rounded-lg border border-border bg-bg-elevated py-1 shadow-lg motion-safe:animate-grit-rise"
            >
              {quiet.map((a) =>
                a.href ? (
                  <Link
                    key={a.label}
                    role="menuitem"
                    href={a.href(row)}
                    onClick={() => setOpen(false)}
                    className={itemClass + "text-text-secondary hover:bg-bg-hover hover:text-foreground"}
                  >
                    {a.label}
                  </Link>
                ) : (
                  <button
                    key={a.label}
                    type="button"
                    role="menuitem"
                    onClick={() => {
                      setOpen(false);
                      a.onClick?.(row);
                    }}
                    className={itemClass + "text-text-secondary hover:bg-bg-hover hover:text-foreground"}
                  >
                    {a.label}
                  </button>
                )
              )}

              {/* Destructive actions start here. */}
              {(onDelete || dangerous.length > 0) && quiet.length > 0 && (
                <div className="my-1 border-t border-border" />
              )}

              {onDelete && (
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    setOpen(false);
                    onDelete(id);
                  }}
                  className={itemClass + "text-danger-text hover:bg-danger-soft"}
                >
                  {t("form.delete", "Delete")}
                </button>
              )}

              {/* And this divider is the one that matters.
                  Delete is reversible: the row goes to the trash and comes
                  back. Everything below is not, and on the users table the
                  item directly under Delete erases a person's data under
                  Art. 17. Two red words a pixel apart, one undoable and one
                  not, is a menu that will eventually be misread, so they do
                  not touch. */}
              {onDelete && dangerous.length > 0 && (
                <div className="my-1 border-t border-border" />
              )}

              {dangerous.map((a) =>
                a.href ? (
                  <Link
                    key={a.label}
                    role="menuitem"
                    href={a.href(row)}
                    onClick={() => setOpen(false)}
                    className={itemClass + "text-danger-text hover:bg-danger-soft"}
                  >
                    {a.label}
                  </Link>
                ) : (
                  <button
                    key={a.label}
                    type="button"
                    role="menuitem"
                    onClick={() => {
                      setOpen(false);
                      a.onClick?.(row);
                    }}
                    className={itemClass + "text-danger-text hover:bg-danger-soft"}
                  >
                    {a.label}
                  </button>
                )
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}
`
}

// adminColumnHeader returns the sortable column header component.
func adminColumnHeader() string {
	return `import type { ColumnDefinition } from "@/lib/resource";
import { ChevronUp, ChevronDown } from "@/lib/icons";

interface ColumnHeaderProps {
  column: ColumnDefinition;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  onSort?: (key: string) => void;
}

export function ColumnHeader({ column, sortBy, sortOrder, onSort }: ColumnHeaderProps) {
  const isSorted = sortBy === column.key;

  if (!column.sortable || !onSort) {
    return (
      <th
        className="px-4 py-3 text-left text-xs font-medium text-text-muted uppercase tracking-wider"
        style={column.width ? { width: column.width } : undefined}
      >
        {column.label}
      </th>
    );
  }

  return (
    <th
      className="px-4 py-3 text-left text-xs font-medium text-text-muted uppercase tracking-wider cursor-pointer hover:text-foreground transition-colors select-none"
      style={column.width ? { width: column.width } : undefined}
      onClick={() => onSort(column.key)}
    >
      <div className="flex items-center gap-1">
        <span>{column.label}</span>
        <div className="flex flex-col">
          <ChevronUp
            className={` + "`" + `h-3 w-3 -mb-0.5 ${
              isSorted && sortOrder === "asc" ? "text-accent" : "text-text-muted/30"
            }` + "`" + `}
          />
          <ChevronDown
            className={` + "`" + `h-3 w-3 -mt-0.5 ${
              isSorted && sortOrder === "desc" ? "text-accent" : "text-text-muted/30"
            }` + "`" + `}
          />
        </div>
      </div>
    </th>
  );
}
`
}

// adminStackedCell — helper used by packed-column resource definitions.
//
// Returns a small two-line cell (top: primary text, bottom: muted
// secondary). Called as a plain function from .ts resource files so we
// don't have to force every generated resource file to .tsx just to
// embed a tiny stacked layout. React happily renders the JSX a
// function-component returns whether you call it as JSX or as a
// function — and because there are no hooks here, the direct-call
// pattern is safe.
//
// Used by the v3.31.19 column-pack heuristic in generate/templates.go
// whenever a resource has both `name` and `email` (or both `first_name`
// and `last_name`).
func adminStackedCell() string {
	return `import type { ReactNode } from "react";

interface StackedCellProps {
  top: string;
  bottom?: string;
  topClassName?: string;
  bottomClassName?: string;
}

// Renders a two-line cell: bold primary text on top, muted secondary
// below. Designed to be called directly from a resource definition's
// cell: callback — no JSX needed at the call site, so resource files
// stay .ts instead of being forced to .tsx.
export function StackedCell({
  top,
  bottom,
  topClassName,
  bottomClassName,
}: StackedCellProps): ReactNode {
  return (
    <div className="flex flex-col">
      <span className={topClassName ?? "font-medium text-foreground"}>{top}</span>
      {bottom && (
        <span className={bottomClassName ?? "text-xs text-text-muted"}>
          {bottom}
        </span>
      )}
    </div>
  );
}
`
}

// adminCellRenderers returns the cell renderer functions.
func adminCellRenderers() string {
	return `import type { ColumnDefinition } from "@/lib/resource";
import { Play, ExternalLink } from "@/lib/icons";
import { safeHref } from "@/lib/safe-href";
import { Pill } from "@/components/ui/pill";
import { formatDate, formatRelative, formatCurrency } from "@/lib/formatters";
import { formatMoney, type Money } from "@repo/shared/types";
import { lazy, Suspense } from "react";
import { countryFlag, countryName } from "@/lib/countries";
import { formatTimeOfDay } from "@/lib/field-formats";

// libphonenumber's metadata loads with the first phone cell, not with every
// table.
const PhoneCell = lazy(() => import("./phone-cell"));

export function renderCell(
  column: ColumnDefinition,
  value: unknown,
  row: Record<string, unknown>
): React.ReactNode {
  // v3.31.15: custom cell renderer takes precedence — lets the resource
  // definition pack multiple fields into one column without needing a
  // hand-written page.tsx wrapper.
  if (column.cell) {
    return column.cell(row);
  }

  if (value === null || value === undefined) {
    return <span className="text-text-muted">—</span>;
  }

  let content: React.ReactNode;

  switch (column.format) {
    case "badge":
      content = <BadgeCell value={String(value)} config={column.badge} />;
      break;
    case "boolean":
      content = <BooleanCell value={Boolean(value)} labels={column.booleanLabels} />;
      break;
    case "currency":
      content = <CurrencyCell value={Number(value)} prefix={column.currencyPrefix} />;
      break;
    case "money":
      // A {amount, currency} object, not a number. It formats itself from the
      // currency it carries, so a UGX row and a USD row in the same table are
      // each right, which a fixed prefix cannot manage.
      content = <MoneyCell value={value as Money | null} />;
      break;
    case "date":
      content = <DateCell value={String(value)} />;
      break;
    case "relative":
      content = <RelativeCell value={String(value)} />;
      break;
    case "image":
      content = <ImageCell value={String(value)} />;
      break;
    case "video":
      content = <VideoCell value={String(value)} />;
      break;
    case "file":
      // FileRef object — single uploaded file. The column key points to a
      // JSON column on the row, so value is the parsed FileRef (or null).
      content = <FileRefCell value={value as FileRefLike | null} />;
      break;
    case "files":
      // FileRef[] — multi-file gallery. Show a compact stack of thumbnails.
      content = <FileRefsCell value={(value as FileRefLike[]) ?? []} />;
      break;
    case "link":
      content = <LinkCell value={String(value)} />;
      break;
    case "email":
      content = <EmailCell value={String(value)} />;
      break;
    case "color":
      content = <ColorCell value={String(value)} />;
      break;
    case "richtext":
      content = <RichTextCell value={String(value)} />;
      break;
    case "domain":
      content = <DomainCell value={String(value)} />;
      break;
    case "tel":
      content = (
        <Suspense fallback={<span className="font-mono text-sm tabular-nums">{String(value)}</span>}>
          <PhoneCell value={String(value)} />
        </Suspense>
      );
      break;
    case "country":
      content = <CountryCell value={String(value)} />;
      break;
    case "percent":
      content = <PercentCell value={Number(value)} />;
      break;
    case "rating":
      content = <RatingCell value={Number(value)} max={column.ratingMax ?? 5} />;
      break;
    case "time":
      content = <span className="text-sm tabular-nums">{formatTimeOfDay(String(value))}</span>;
      break;
    case "json":
      content = <JSONCell value={value} />;
      break;
    case "user":
      // v3.31.5: packed avatar + name + email cell. Pulls the related
      // fields off the row so a single column shows everything you'd
      // otherwise spread across 3-4 columns.
      content = <UserCellInline row={row} />;
      break;
    default:
      content = <span>{String(value)}</span>;
  }

  if (column.className) {
    return <span className={column.className}>{content}</span>;
  }
  return content;
}

function UserCellInline({ row }: { row: Record<string, unknown> }) {
  const first = (row.first_name as string) || "";
  const last = (row.last_name as string) || "";
  const email = (row.email as string) || "";
  const avatar = (row.avatar as string) || "";
  const fullName = [first, last].filter(Boolean).join(" ") || (email || "User");
  const initials = ((first[0] || "") + (last[0] || "")).toUpperCase() || "U";
  return (
    <div className="flex items-center gap-2.5 min-w-0">
      <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full ring-1 ring-border bg-bg-elevated text-xs font-semibold text-foreground overflow-hidden">
        {avatar ? <img src={avatar} alt={fullName} width={32} height={32} loading="lazy" decoding="async" className="h-full w-full object-cover" /> : initials}
      </span>
      <div className="min-w-0">
        <p className="truncate text-sm font-medium text-foreground">{fullName}</p>
        {email && <p className="truncate text-xs text-text-muted">{email}</p>}
      </div>
    </div>
  );
}

function BadgeCell({
  value,
  config,
}: {
  value: string;
  config?: Record<string, { color: string; label: string }>;
}) {
  const badge = config?.[value];
  if (!badge) {
    return (
      <span className="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium bg-bg-hover text-text-secondary">
        {value}
      </span>
    );
  }

  // An entry with an empty label means no chip for this value, not a chip with
  // nothing in it. A sparse flag is the common case: one plan of three is
  // recommended, and painting the other two with a blank grey pill reads as a
  // value that failed to load. Rendered as the same muted dash every other
  // empty cell in this table uses, so a column of them looks deliberate.
  if (badge.label === "") {
    return <span className="text-text-muted">—</span>;
  }

  const colorMap: Record<string, string> = {
    accent: "bg-accent/10 text-accent-text",
    success: "bg-success/10 text-success-text",
    danger: "bg-danger/10 text-danger-text",
    warning: "bg-warning/10 text-warning-text",
    info: "bg-info/10 text-info-text",
    muted: "bg-bg-hover text-text-secondary",
    green: "bg-success/10 text-success-text",
    red: "bg-danger/10 text-danger-text",
    yellow: "bg-warning/10 text-warning-text",
    blue: "bg-info/10 text-info-text",
  };

  const className = colorMap[badge.color] ?? "bg-bg-hover text-text-secondary";

  return (
    <span className={` + "`" + `inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${className}` + "`" + `}>
      {badge.label}
    </span>
  );
}

// A boolean, as a pill.
//
// Yes and No by default, because this renders every boolean column there is.
// It used to say Active and Inactive, which reads correctly for a column
// called "active" and wrongly for all the others: a contact's "starred"
// column said Inactive, an order's "paid" column said Active. A column whose
// own header already names the thing only needs the answer, so a column that
// wants better words asks for them with booleanLabels.
//
// A pill rather than a tick and a word. Down a column of twenty rows, a row
// of ticks and crosses reads as a column of punctuation: the eye finds the
// shape before the colour, and the two shapes are the same size. A filled
// pill has a silhouette, so a scan down the column finds the odd one out
// without reading any of them.
function BooleanCell({
  value,
  labels,
}: {
  value: boolean;
  labels?: { true: string; false: string };
}) {
  const word = value ? (labels?.true ?? "Yes") : (labels?.false ?? "No");
  return (
    <Pill tone={value ? "good" : "neutral"} dot>
      {word}
    </Pill>
  );
}

function CurrencyCell({ value, prefix = "$" }: { value: number; prefix?: string }) {
  return <span className="font-mono text-sm">{formatCurrency(value, prefix)}</span>;
}

function MoneyCell({ value }: { value: Money | null }) {
  // Tabular numerals and right alignment, because a column of prices is read
  // by scanning down it, and proportional digits make that harder than it
  // needs to be.
  return (
    <span className="block text-right font-mono text-sm tabular-nums">
      {formatMoney(value)}
    </span>
  );
}

function DateCell({ value }: { value: string }) {
  return <span className="text-text-secondary text-sm">{formatDate(value)}</span>;
}

function RelativeCell({ value }: { value: string }) {
  return <span className="text-text-secondary text-sm">{formatRelative(value)}</span>;
}

function ImageCell({ value }: { value: string }) {
  // Guard empty/invalid values — rendering <img src=""> makes the browser
  // re-request the whole page and logs a console warning.
  if (!value || value === "null" || value === "undefined") {
    return <span className="text-text-muted">—</span>;
  }
  return (
    <img
      src={value}
      alt=""
      width={32}
      height={32}
      loading="lazy"
      decoding="async"
      className="h-8 w-8 rounded-full object-cover border border-border"
    />
  );
}

function VideoCell({ value }: { value: string }) {
  if (!value || value === "null" || value === "undefined") {
    return <span className="text-text-muted">—</span>;
  }
  return (
    <div className="relative h-10 w-16 rounded overflow-hidden bg-bg-tertiary">
      <video src={value} className="h-full w-full object-cover" muted />
      <div className="absolute inset-0 flex items-center justify-center bg-black/30">
        <Play className="h-3.5 w-3.5 text-white fill-white" />
      </div>
    </div>
  );
}

// v3.31.30 — FileRef-aware table cells. The Go side stores a FileRef
// JSON object in the column; the cell renders a thumbnail for images,
// a generic-by-MIME icon for everything else.

type FileRefLike = {
  url: string;
  name: string;
  mime: string;
  size?: number;
  thumbnail_url?: string;
};

function FileRefCell({ value }: { value: FileRefLike | null }) {
  if (!value || !value.url) {
    return <span className="text-text-muted">—</span>;
  }
  const isImage = value.mime?.startsWith("image/");
  if (isImage) {
    return (
      <img
        src={value.thumbnail_url || value.url}
        alt={value.name}
        title={value.name}
        width={32}
        height={32}
        loading="lazy"
        decoding="async"
        className="h-8 w-8 rounded object-cover border border-border"
      />
    );
  }
  return (
    <a
` + fileRefHrefNew + `      target="_blank"
      rel="noopener noreferrer"
      title={value.name}
      className="inline-flex items-center gap-1.5 text-sm text-accent-text hover:underline"
    >
      <ExternalLink className="h-3.5 w-3.5" />
      <span className="truncate max-w-[140px]">{value.name}</span>
    </a>
  );
}

function FileRefsCell({ value }: { value: FileRefLike[] }) {
  if (!value || value.length === 0) {
    return <span className="text-text-muted">—</span>;
  }
  // Stack the first 3 thumbnails, then a "+N" overflow chip.
  const visible = value.slice(0, 3);
  const overflow = value.length - visible.length;
  return (
    <div className="flex items-center gap-1">
      {visible.map((f, i) => {
        const isImage = f.mime?.startsWith("image/");
        if (isImage) {
          return (
            <img
              key={i}
              src={f.thumbnail_url || f.url}
              alt={f.name}
              title={f.name}
              width={32}
              height={32}
              loading="lazy"
              decoding="async"
              className="h-8 w-8 rounded object-cover border border-border"
            />
          );
        }
        return (
          <span
            key={i}
            title={f.name}
            className="inline-flex h-8 w-8 items-center justify-center rounded border border-border bg-bg-tertiary text-[10px] font-semibold text-text-muted"
          >
            FILE
          </span>
        );
      })}
      {overflow > 0 && (
        <span className="text-xs font-medium text-text-muted ml-1">
          +{overflow}
        </span>
      )}
    </div>
  );
}

` + linkCellNew + `      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 text-sm text-accent-text hover:underline"
    >
      {hostname}
      <ExternalLink className="h-3 w-3" />
    </a>
  );
}

function EmailCell({ value }: { value: string }) {
  return (
    <a
      href={` + "`" + `mailto:${value}` + "`" + `}
      className="text-sm text-accent-text hover:underline"
    >
      {value}
    </a>
  );
}

` + fieldTypeCells + `function ColorCell({ value }: { value: string }) {
  return (
    <div className="inline-flex items-center gap-2">
      <span
        className="h-5 w-5 rounded-full border border-border shrink-0"
        style={{ backgroundColor: value }}
      />
      <span className="font-mono text-xs text-text-secondary">{value}</span>
    </div>
  );
}

function RichTextCell({ value }: { value: string }) {
  const stripped = value.replace(/<[^>]*>/g, "").trim();
  const truncated = stripped.length > 100 ? stripped.slice(0, 100) + "..." : stripped;
  return <span className="text-text-secondary">{truncated}</span>;
}
`
}

// adminTableFilters returns the table filters component.
func adminTableFilters() string {
	return `"use client";

import type { FilterDefinition } from "@/lib/resource";
import { inputClasses } from "@/components/ui/input";
import { X } from "@/lib/icons";

interface TableFiltersProps {
  filters: FilterDefinition[];
  values: Record<string, string>;
  onChange: (key: string, value: string) => void;
}

export function TableFilters({ filters, values, onChange }: TableFiltersProps) {
  const hasActiveFilters = Object.values(values).some((v) => v);

  return (
    <div className="flex flex-wrap items-center gap-2 border-b border-border px-4 py-2.5">
      {filters.map((filter) => (
        <FilterControl
          key={filter.key}
          filter={filter}
          value={values[filter.key] ?? ""}
          onChange={(value) => onChange(filter.key, value)}
        />
      ))}

      {hasActiveFilters && (
        <>
          {/* What is actually on, as chips that remove themselves.
              A select showing "Admin" says which filter is set only if you
              know what the control is; a chip reading "Role: Admin" says it
              on its own, and a row of them says how many are on at a glance. */}
          {filters
            .filter((filter) => values[filter.key])
            .map((filter) => (
              <button
                key={"chip-" + filter.key}
                type="button"
                onClick={() => onChange(filter.key, "")}
                className="inline-flex items-center gap-1 rounded-full border border-accent/30 bg-accent/10 py-1 pl-2.5 pr-2 text-xs text-accent-text transition-colors hover:bg-accent/20"
              >
                <span>
                  {filter.label}: {activeLabel(filter, values[filter.key] ?? "")}
                </span>
                <X className="h-3 w-3" aria-hidden="true" />
                <span className="sr-only">Remove the {filter.label} filter</span>
              </button>
            ))}

          <button
            type="button"
            onClick={() => {
              for (const f of filters) onChange(f.key, "");
            }}
            className="ml-auto text-xs text-text-secondary transition-colors hover:text-foreground"
          >
            Clear all
          </button>
        </>
      )}
    </div>
  );
}

/** The chosen value as the filter itself words it. */
function activeLabel(filter: FilterDefinition, value: string): string {
  const option = filter.options?.find((o) => o.value === value);
  if (option) return option.label;
  if (filter.type === "boolean") return value === "true" ? "Yes" : "No";
  return value;
}

function FilterControl({
  filter,
  value,
  onChange,
}: {
  filter: FilterDefinition;
  value: string;
  onChange: (value: string) => void;
}) {
  switch (filter.type) {
    case "select":
      return (
        <select
          value={value}
          onChange={(e) => onChange(e.target.value)}
          aria-label={` + "`" + `Filter by ${filter.label}` + "`" + `}
          className={inputClasses({ inputSize: "sm", fullWidth: false })}
        >
          <option value="">{filter.placeholder ?? ` + "`" + `All ${filter.label}` + "`" + `}</option>
          {filter.options?.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      );

    case "boolean":
      return (
        <select
          value={value}
          onChange={(e) => onChange(e.target.value)}
          aria-label={` + "`" + `Filter by ${filter.label}` + "`" + `}
          className={inputClasses({ inputSize: "sm", fullWidth: false })}
        >
          <option value="">{filter.placeholder ?? ` + "`" + `All ${filter.label}` + "`" + `}</option>
          <option value="true">Yes</option>
          <option value="false">No</option>
        </select>
      );

    case "number-range":
      return (
        <div className="flex items-center gap-2">
          <span className="text-xs text-text-muted">{filter.label}</span>
          <input
            type="number"
            placeholder="Min"
            aria-label={` + "`" + `${filter.label}, from` + "`" + `}
            value={value.split(",")[0] ?? ""}
            onChange={(e) => {
              const max = value.split(",")[1] ?? "";
              onChange([e.target.value, max].join(","));
            }}
            className="w-20 rounded-lg border border-border bg-bg-tertiary px-2 py-1.5 text-sm text-foreground focus:border-accent focus:outline-none"
          />
          <span className="text-text-muted">—</span>
          <input
            type="number"
            placeholder="Max"
            aria-label={` + "`" + `${filter.label}, to` + "`" + `}
            value={value.split(",")[1] ?? ""}
            onChange={(e) => {
              const min = value.split(",")[0] ?? "";
              onChange([min, e.target.value].join(","));
            }}
            className="w-20 rounded-lg border border-border bg-bg-tertiary px-2 py-1.5 text-sm text-foreground focus:border-accent focus:outline-none"
          />
        </div>
      );

    case "date-range":
      return (
        <div className="flex items-center gap-2">
          <span className="text-xs text-text-muted">{filter.label}</span>
          <input
            type="date"
            aria-label={` + "`" + `${filter.label}, from` + "`" + `}
            value={value.split(",")[0] ?? ""}
            onChange={(e) => {
              const end = value.split(",")[1] ?? "";
              onChange([e.target.value, end].join(","));
            }}
            className={inputClasses({ inputSize: "sm", fullWidth: false })}
          />
          <span className="text-text-muted">to</span>
          <input
            type="date"
            aria-label={` + "`" + `${filter.label}, to` + "`" + `}
            value={value.split(",")[1] ?? ""}
            onChange={(e) => {
              const start = value.split(",")[0] ?? "";
              onChange([start, e.target.value].join(","));
            }}
            className={inputClasses({ inputSize: "sm", fullWidth: false })}
          />
        </div>
      );

    default:
      return null;
  }
}
`
}

// adminTableToolbar returns the table toolbar component.
func adminTableToolbar() string {
	return `"use client";

import { useT } from "@/lib/i18n";
import { useState } from "react";
import type { ResourceDefinition, ColumnDefinition } from "@/lib/resource";
import { Search, Upload, Columns3, LayoutGrid } from "@/lib/icons";
import { DateFilter, type DateRange } from "./date-filter";
import { ExportMenu } from "./export-menu";

interface TableToolbarProps {
  resource: ResourceDefinition;
  search: string;
  onSearch: (value: string) => void;
  selectedCount: number;
  onBulkDelete?: () => void;
  allColumns: ColumnDefinition[];
  hiddenColumns: string[];
  onToggleColumn: (key: string) => void;
  data?: Record<string, unknown>[];
  // v3.31.34 — date filter state lifted from the parent page so
  // it can persist to URL search params and feed both the list
  // and stats queries.
  dateRange?: DateRange;
  onDateRangeChange?: (next: DateRange) => void;
  // v3.31.35 — same URLSearchParams the list query uses, so the
  // ExportMenu's all-pages loop applies the same filters/sort the
  // user is looking at.
  apiSearchParams?: URLSearchParams;
  // v3.31.35 — opens the Excel import modal. Hidden when the
  // resource opts out via table.import = false.
  onImport?: () => void;
  // Opens the bulk-create grid: many rows at once, between Import (a file you
  // already have) and New (one record). Hidden when the resource opts out via
  // table.bulkCreate = false, or when the caller cannot create.
  onBulkCreate?: () => void;
}

export function TableToolbar({
  resource,
  search,
  onSearch,
  onBulkCreate,
  allColumns,
  hiddenColumns,
  onToggleColumn,
  data,
  dateRange,
  onDateRangeChange,
  apiSearchParams,
  onImport,
}: TableToolbarProps) {
  const [columnsOpen, setColumnsOpen] = useState(false);
  const t = useT();

  // Date filter is on by default; opt-out via { enabled: false }.
  const dateFilterCfg = resource.table.dateFilter;
  const showDateFilter = dateFilterCfg?.enabled !== false && onDateRangeChange;

  // v3.31.35 — bulk Export still operates on the rows the user has
  // selected, which by definition fit on the current page. Uses the
  // visible columns so it matches the toolbar Export's behaviour.
  const visibleColumns = allColumns.filter((c) => !hiddenColumns.includes(c.key));

  return (
    <div className="flex flex-wrap items-center gap-3 border-b border-border p-4">
      {/* Search */}
      {resource.table.searchable && (
        <div className="flex items-center gap-2 rounded-lg border border-border bg-bg-tertiary px-3 py-2">
          <Search className="h-4 w-4 text-text-muted" aria-hidden="true" />
          {/* A placeholder is not a label: it is announced inconsistently and
              it disappears the moment somebody types. The visible cue stays
              the placeholder; the name is on the input. */}
          <input
            type="search"
            value={search}
            onChange={(e) => onSearch(e.target.value)}
            aria-label={t("table.searchLabel", "Search " + (resource.label?.plural ?? resource.name))}
            placeholder={resource.table.searchPlaceholder ?? t("table.searchPlaceholder", "Search...")}
            className="w-48 bg-transparent text-sm text-foreground placeholder:text-text-muted focus:outline-none"
          />
        </div>
      )}

      {/* v3.31.34 — date-window filter */}
      {showDateFilter && (
        <DateFilter
          value={dateRange ?? {}}
          onChange={onDateRangeChange!}
          label={dateFilterCfg?.label ?? "Created"}
        />
      )}

      <div className="flex-1" />

      {/* Bulk actions used to live here, squeezed between the search box and
          the column picker. They are their own bar at the foot of the table
          now: the toolbar is for changing what you are looking at, the bar is
          for acting on what you picked, and mixing the two put a Delete button
          one gap away from a Search field. */}

      {/* Column visibility */}
      <div className="relative">
        <button
          onClick={() => setColumnsOpen(!columnsOpen)}
          className="flex items-center gap-1.5 rounded-lg border border-border px-3 py-1.5 text-sm text-text-secondary hover:bg-bg-hover transition-colors"
          title={t("table.columns", "Toggle columns")}
        >
          <Columns3 className="h-3.5 w-3.5" />
        </button>

        {columnsOpen && (
          <>
            <div className="fixed inset-0 z-40" onClick={() => setColumnsOpen(false)} />
            <div className="absolute right-0 top-full mt-2 w-48 rounded-lg border border-border bg-bg-elevated shadow-lg z-50 p-2">
              {allColumns.map((col) => (
                <label
                  key={col.key}
                  className="flex items-center gap-2 rounded-md px-2 py-1.5 text-sm text-foreground hover:bg-bg-hover cursor-pointer"
                >
                  <input
                    type="checkbox"
                    checked={!hiddenColumns.includes(col.key)}
                    onChange={() => onToggleColumn(col.key)}
                    className="h-3.5 w-3.5 rounded border-border bg-bg-tertiary accent-accent"
                  />
                  {col.label}
                </label>
              ))}
            </div>
          </>
        )}
      </div>

      {/* v3.31.35 — Excel import button. Hidden when the resource
          opts out via table.import = false. */}
      {onImport && resource.table.import !== false && (
        <button
          onClick={onImport}
          className="flex items-center gap-1.5 rounded-lg border border-border px-3 py-1.5 text-sm text-text-secondary hover:bg-bg-hover transition-colors"
          title="Import from Excel"
        >
          <Upload className="h-3.5 w-3.5" />
          {t("table.import", "Import")}
        </button>
      )}

      {/* v3.31.35 — Export menu (CSV / Excel / JSON). Replaces the
          v3.31.34 one-shot CSV button. Hidden when table.export = false. */}
      {apiSearchParams && (
        <ExportMenu
          resource={resource}
          columns={visibleColumns}
          currentPageData={data}
          apiSearchParams={apiSearchParams}
        />
      )}

      {/* Many at once, in a spreadsheet. Beside New rather than inside it: a
          button that sometimes opens a form and sometimes a grid is a button
          nobody can predict. */}
      {onBulkCreate && resource.table.bulkCreate !== false && (
        <button
          onClick={onBulkCreate}
          className="flex items-center gap-1.5 rounded-lg border border-border px-3 py-1.5 text-sm text-text-secondary hover:bg-bg-hover transition-colors"
          title={"Add several " + (resource.label?.plural ?? resource.slug) + " in a grid"}
        >
          <LayoutGrid className="h-3.5 w-3.5" />
          {t("table.bulkCreate", "Bulk Create")}
        </button>
      )}

      {/* No create button here.
          There is one in the page header, four inches up and to the right,
          and there was one here too: the same words, the same colour, the
          same action, on every resource page in the panel. Two primary
          buttons is not twice the affordance, it is a reader working out
          whether they do the same thing. The header is where a page's one
          action belongs, so this is the one that goes.

          Import, Export and Bulk Create stay. They are other ways in, not
          another copy of the main one. */}
    </div>
  );
}
`
}

// adminTablePagination returns the pagination component.
func adminTablePagination() string {
	return `import { useT } from "@/lib/i18n";

interface TablePaginationProps {
  page: number;
  pageSize: number;
  total: number;
  totalPages: number;
  onPageChange: (page: number) => void;
  onPageSizeChange: (size: number) => void;
}

export function TablePagination({
  page,
  pageSize,
  total,
  totalPages,
  onPageChange,
  onPageSizeChange,
}: TablePaginationProps) {
  const t = useT();
  if (total === 0) return null;

  const start = (page - 1) * pageSize + 1;
  const end = Math.min(page * pageSize, total);

  return (
    <div className="flex flex-wrap items-center justify-between gap-4 border-t border-border p-4">
      <div className="flex items-center gap-3">
        <p className="text-sm text-text-muted">
          {t("table.showing", "Showing {start}–{end} of {total}", { start, end, total })}
        </p>
        {/* Toolbar chrome, not a form field — the input slot sets w-full,
            which would stretch this to fill the row. */}
        <select
          value={pageSize}
          onChange={(e) => onPageSizeChange(Number(e.target.value))}
          aria-label={t("table.perPageLabel", "Rows per page")}
          className="rounded-lg border border-border bg-bg-tertiary px-2 py-1 text-sm text-foreground focus:border-accent focus:outline-none"
        >
          {[10, 20, 50, 100].map((size) => (
            <option key={size} value={size}>
              {t("table.perPage", "{size} / page", { size })}
            </option>
          ))}
        </select>
      </div>

      <div className="flex items-center gap-1">
        <button
          onClick={() => onPageChange(1)}
          disabled={page <= 1}
          className="rounded-lg border border-border bg-bg-tertiary px-2.5 py-1.5 text-sm text-text-secondary hover:bg-bg-hover disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
        >
          {t("table.first", "First")}
        </button>
        <button
          onClick={() => onPageChange(page - 1)}
          disabled={page <= 1}
          className="rounded-lg border border-border bg-bg-tertiary px-2.5 py-1.5 text-sm text-text-secondary hover:bg-bg-hover disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
        >
          {t("table.prev", "Prev")}
        </button>

        {generatePageNumbers(page, totalPages).map((p, i) =>
          p === -1 ? (
            <span key={` + "`" + `ellipsis-${i}` + "`" + `} className="px-1 text-text-muted">...</span>
          ) : (
            <button
              key={p}
              onClick={() => onPageChange(p)}
              className={` + "`" + `rounded-lg px-3 py-1.5 text-sm font-medium transition-colors ${
                p === page
                  ? "bg-accent text-accent-fg"
                  : "border border-border bg-bg-tertiary text-text-secondary hover:bg-bg-hover"
              }` + "`" + `}
            >
              {p}
            </button>
          )
        )}

        <button
          onClick={() => onPageChange(page + 1)}
          disabled={page >= totalPages}
          className="rounded-lg border border-border bg-bg-tertiary px-2.5 py-1.5 text-sm text-text-secondary hover:bg-bg-hover disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
        >
          {t("table.next", "Next")}
        </button>
        <button
          onClick={() => onPageChange(totalPages)}
          disabled={page >= totalPages}
          className="rounded-lg border border-border bg-bg-tertiary px-2.5 py-1.5 text-sm text-text-secondary hover:bg-bg-hover disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
        >
          {t("table.last", "Last")}
        </button>
      </div>
    </div>
  );
}

function generatePageNumbers(current: number, total: number): number[] {
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1);

  if (current <= 3) return [1, 2, 3, 4, -1, total];
  if (current >= total - 2) return [1, -1, total - 3, total - 2, total - 1, total];

  return [1, -1, current - 1, current, current + 1, -1, total];
}
`
}

// adminTableSkeleton returns the loading skeleton component.
func adminTableSkeleton() string {
	return `interface TableSkeletonProps {
  columns: number;
  rows?: number;
}

export function TableSkeleton({ columns, rows = 5 }: TableSkeletonProps) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full">
        <thead>
          <tr className="border-b border-border">
            {Array.from({ length: columns }).map((_, i) => (
              <th key={i} className="px-4 py-3">
                <div className="h-3 w-16 animate-pulse rounded bg-bg-hover" />
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {Array.from({ length: rows }).map((_, rowIdx) => (
            <tr key={rowIdx} className="border-b border-border/50">
              {Array.from({ length: columns }).map((_, colIdx) => (
                <td key={colIdx} className="px-4 py-3">
                  <div
                    className="h-4 animate-pulse rounded bg-bg-hover"
                    style={{ width: ` + "`" + `${50 + Math.random() * 50}%` + "`" + ` }}
                  />
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
`
}

// adminTableEmptyState returns the empty state component.
func adminTableEmptyState() string {
	return `import { Database } from "@/lib/icons";
import { useT } from "@/lib/i18n";

// Two empty states, because they are two different situations.
//
// A table narrowed to nothing by a search is telling you to widen it. A table
// with nothing in it is telling you to add the first record, and advising
// that person to adjust filters they never set sends them looking for a
// control that is already in its default position.
export function TableEmptyState({ filtered = false }: { filtered?: boolean }) {
  const t = useT();
  const title = filtered
    ? t("table.empty", "No records found")
    : t("table.emptyAll", "Nothing here yet");
  const hint = filtered
    ? t("table.emptyHint", "Try adjusting your search or filters")
    : t("table.emptyAllHint", "The first record you add shows up here.");
  return (
    <div className="flex flex-col items-center justify-center py-16 px-4">
      <div className="rounded-full bg-bg-tertiary p-4 mb-4">
        <Database className="h-8 w-8 text-text-muted" />
      </div>
      <h3 className="text-sm font-medium text-foreground mb-1">{title}</h3>
      <p className="text-sm text-text-muted">{hint}</p>
    </div>
  );
}
`
}

// adminFormatters returns the date/currency formatting utilities.
func adminFormatters() string {
	return `export function formatDate(value: string): string {
  try {
    return new Date(value).toLocaleDateString("en-US", {
      year: "numeric",
      month: "short",
      day: "numeric",
    });
  } catch {
    return value;
  }
}

export function formatRelative(value: string): string {
  try {
    const date = new Date(value);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const diffSecs = Math.floor(diffMs / 1000);
    const diffMins = Math.floor(diffSecs / 60);
    const diffHours = Math.floor(diffMins / 60);
    const diffDays = Math.floor(diffHours / 24);

    if (diffSecs < 60) return "just now";
    if (diffMins < 60) return ` + "`" + `${diffMins}m ago` + "`" + `;
    if (diffHours < 24) return ` + "`" + `${diffHours}h ago` + "`" + `;
    if (diffDays < 7) return ` + "`" + `${diffDays}d ago` + "`" + `;
    if (diffDays < 30) return ` + "`" + `${Math.floor(diffDays / 7)}w ago` + "`" + `;

    return formatDate(value);
  } catch {
    return value;
  }
}

export function formatCurrency(value: number, prefix = "$"): string {
  return prefix + value.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}
`
}

// fieldTypeCells are the table cells of the formatted field types, spliced into
// cell-renderers.tsx.
const fieldTypeCells = `/**
 * Reads a column key that may name a nested property: "board.name".
 *
 * A belongs_to column is generated with a dotted key, because the API returns
 * the related object rather than a flattened field. Every surface that renders
 * a column has to resolve it the same way; the list table did and the record
 * page did not, so a detail page showed a dash for every relation while the
 * list beside it showed the name.
 */
export function getNestedValue(obj: Record<string, unknown>, path: string): unknown {
  if (!path.includes(".")) return obj[path];
  return path.split(".").reduce<unknown>(
    (acc, key) => acc && typeof acc === "object" ? (acc as Record<string, unknown>)[key] : undefined,
    obj
  );
}

function DomainCell({ value }: { value: string }) {
  // Stored bare (example.co.ug), so the scheme is the cell's to add.
  return (
    <a
      href={safeHref("https://" + value)}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 text-sm text-accent-text hover:underline"
    >
      {value}
      <ExternalLink className="h-3 w-3" />
    </a>
  );
}

function CountryCell({ value }: { value: string }) {
  return (
    <span className="inline-flex items-center gap-2 text-sm">
      <span aria-hidden="true">{countryFlag(value)}</span>
      {countryName(value)}
    </span>
  );
}

function PercentCell({ value }: { value: number }) {
  if (!Number.isFinite(value)) return <span className="text-text-muted">{String(value)}</span>;
  return (
    <span className="block text-right font-mono text-sm tabular-nums">
      {new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 }).format(value)}%
    </span>
  );
}

function RatingCell({ value, max }: { value: number; max: number }) {
  if (!value) return <span className="text-xs text-text-muted">Not rated</span>;
  return (
    <span role="img" aria-label={value + " out of " + max + " stars"} className="inline-flex items-center gap-0.5">
      {Array.from({ length: max }, (_, i) => (
        <svg key={i} aria-hidden="true" viewBox="0 0 24 24" className={"h-3.5 w-3.5 " + (i < value ? "text-warning" : "text-text-muted")} fill={i < value ? "currentColor" : "none"} stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round">
          <path d="M12 2.5l2.9 6.1 6.6.8-4.9 4.6 1.3 6.6L12 17.3l-5.9 3.3 1.3-6.6-4.9-4.6 6.6-.8z" />
        </svg>
      ))}
    </span>
  );
}

function JSONCell({ value }: { value: unknown }) {
  // Collapsed to one line in a table; open it to read the whole value.
  const full = JSON.stringify(value, null, 2) ?? "";
  const line = JSON.stringify(value) ?? "";
  return (
    <details className="max-w-xs text-xs">
      <summary className="cursor-pointer truncate font-mono text-text-secondary">
        {line.length > 60 ? line.slice(0, 60) + "…" : line}
      </summary>
      <pre className="mt-1 max-h-64 overflow-auto rounded-md border border-border bg-bg-secondary p-2 font-mono text-text-secondary">
        {full}
      </pre>
    </details>
  );
}

`
