package scaffold

// Telling the assistant what is not in a table.
//
// Files are read in the browser, by the readers that are already here: the
// spreadsheet reader the import screen uses, and pdf.js, loaded the first
// time somebody drops a PDF and never before. So the server parses nothing,
// stores no binary, and the person sees the text that was extracted before
// they save it.
//
// That last part is the reason to do it this way rather than uploading. A
// scanned PDF extracts as nothing at all, and an assistant that was given
// nothing answers as though the document said nothing. Here it is visible: a
// document with no text to save cannot be saved, and the screen says why.

// adminKnowledgePage emits app/(dashboard)/system/knowledge/page.tsx.
func adminKnowledgePage() string {
	return `"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileText, Loader2, Plus, Search, Trash2, Upload } from "lucide-react";

import { apiClient } from "@/lib/api-client";
import { PageHeader } from "@/components/chrome/PageHeader";
import { Button } from "@/components/ui/button";
import { useConfirm } from "@/components/ui/use-confirm";
import { ACCEPT, isSupported, readDocument, SUPPORTED_LABEL } from "@/lib/read-document";

interface Doc {
  id: string;
  title: string;
  kind: "file" | "note";
  source?: string;
  bytes: number;
  created_at: string;
}

interface Hit {
  document_id: string;
  title: string;
  text: string;
}

export default function KnowledgePage() {
  const queryClient = useQueryClient();
  const { confirm, dialog } = useConfirm();
  const [adding, setAdding] = useState(false);
  const [question, setQuestion] = useState("");
  const [hits, setHits] = useState<Hit[] | null>(null);

  const docs = useQuery<Doc[]>({
    queryKey: ["knowledge"],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/knowledge");
      return (data.data ?? []) as Doc[];
    },
  });

  const remove = useMutation({
    mutationFn: async (id: string) => {
      await apiClient.delete("/api/knowledge/" + id);
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["knowledge"] }),
  });

  // The same search the assistant's tool runs, so what somebody sees here is
  // what it would find. A screen that previewed differently would be a screen
  // nobody could use to debug an answer.
  const search = useMutation({
    mutationFn: async (query: string) => {
      const { data } = await apiClient.get("/api/knowledge/search?q=" + encodeURIComponent(query));
      return (data.data ?? []) as Hit[];
    },
    onSuccess: (found) => setHits(found),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Knowledge"
        subtitle="What the assistant knows that is not in a table: policies, handbooks, the way your team words things."
        actions={
          <Button size="sm" onClick={() => setAdding((open) => !open)}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            Add a document
          </Button>
        }
      />

      {adding ? (
        <AddDocument
          onClose={() => setAdding(false)}
          onSaved={() => {
            setAdding(false);
            queryClient.invalidateQueries({ queryKey: ["knowledge"] });
          }}
        />
      ) : null}

      <section className="rounded-xl border border-border bg-bg-elevated p-5">
        <p className="text-sm font-medium text-foreground">Try a question</p>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          The same search the assistant runs. If a question does not find the
          passage here, it will not find it there either.
        </p>
        <div className="mt-3 flex gap-2">
          <input
            value={question}
            onChange={(event) => setQuestion(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && question.trim() !== "") {
                search.mutate(question.trim());
              }
            }}
            placeholder="What does the refund policy say?"
            aria-label="Search the knowledge base"
            className="flex-1 rounded-lg border border-border bg-background px-3 py-2 text-sm text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/20"
          />
          <Button
            variant="secondary"
            onClick={() => question.trim() !== "" && search.mutate(question.trim())}
            loading={search.isPending}
            disabled={question.trim() === ""}
          >
            <Search className="h-4 w-4" aria-hidden="true" />
            Search
          </Button>
        </div>

        {hits !== null ? (
          hits.length === 0 ? (
            <p className="mt-4 text-sm text-text-secondary">
              Nothing matched. This is keyword search, so try the words the
              document itself would use.
            </p>
          ) : (
            <ul className="mt-4 space-y-3">
              {hits.map((hit, index) => (
                <li key={index} className="rounded-lg border border-border bg-bg-secondary p-3">
                  <p className="text-xs font-medium text-text-muted">{hit.title}</p>
                  <p className="mt-1 text-sm leading-relaxed text-text-secondary">{hit.text}</p>
                </li>
              ))}
            </ul>
          )
        ) : null}
      </section>

      <section className="overflow-hidden rounded-xl border border-border bg-bg-elevated">
        {docs.isLoading ? (
          <p className="px-5 py-8 text-center text-sm text-text-muted">Reading the shelf</p>
        ) : (docs.data ?? []).length === 0 ? (
          <div className="px-5 py-10 text-center">
            <FileText className="mx-auto h-8 w-8 text-text-muted" aria-hidden="true" />
            <p className="mt-3 text-sm font-medium text-foreground">Nothing here yet</p>
            <p className="mx-auto mt-1 max-w-md text-sm leading-relaxed text-text-secondary">
              The assistant can read your rows already. This is for everything
              else: what a status means here, what the policy is, how your team
              words things.
            </p>
          </div>
        ) : (
          <ul className="divide-y divide-border">
            {(docs.data ?? []).map((doc) => (
              <li key={doc.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
                <div className="min-w-0">
                  <p className="text-sm font-medium text-foreground">{doc.title}</p>
                  <p className="mt-0.5 text-xs text-text-muted">
                    {doc.kind === "file" ? doc.source || "A file" : "A note"} ·{" "}
                    {words(doc.bytes)} · added {new Date(doc.created_at).toLocaleDateString()}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    const ok = await confirm({
                      title: "Remove " + doc.title,
                      description:
                        "The assistant stops being able to read it. Nothing else changes.",
                      confirmLabel: "Remove",
                      danger: true,
                    });
                    if (ok) {
                      remove.mutate(doc.id);
                    }
                  }}
                  className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm font-medium text-danger-text transition-colors hover:bg-danger/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-danger/40"
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  Remove
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      {dialog}
    </div>
  );
}

// ---------------------------------------------------------------------------

function AddDocument({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");
  const [kind, setKind] = useState<"file" | "note">("note");
  const [source, setSource] = useState("");
  const [reading, setReading] = useState(false);
  const [trouble, setTrouble] = useState("");

  const save = useMutation({
    mutationFn: async () => {
      await apiClient.post("/api/knowledge", { title, text, kind, source });
    },
    onSuccess: onSaved,
  });

  const take = async (file: File | undefined) => {
    if (!file) {
      return;
    }
    // accept= is a hint the picker honours and nothing else does: a file
    // dragged in, or renamed, arrives here regardless. Without this a .docx
    // fell through to file.text() and its zip bytes were saved as the
    // document, which reads as a page of mojibake and searches as nothing.
    if (!isSupported(file.name)) {
      setTrouble(
        file.name + " is not a format this can read. " + SUPPORTED_LABEL + ". " +
          "For anything else, open it and paste the text.",
      );
      return;
    }
    setReading(true);
    setTrouble("");
    try {
      const extracted = await readDocument(file);
      if (extracted.trim() === "") {
        // The commonest failure, and the one that is invisible once saved: a
        // scanned PDF is pictures of words, and an assistant given nothing
        // answers as though the document said nothing.
        setTrouble(
          file.name +
            " had no text in it. A scanned document is pictures of words, so there " +
            "is nothing to read: run it through OCR first, or paste the part that matters.",
        );
        return;
      }
      setText(extracted);
      setKind("file");
      setSource(file.name);
      if (title.trim() === "") {
        setTitle(file.name.replace(/[.][^.]+$/, ""));
      }
    } catch {
      setTrouble(file.name + " could not be read.");
    } finally {
      setReading(false);
    }
  };

  return (
    <section className="space-y-4 rounded-xl border border-border bg-bg-elevated p-5">
      <div>
        <h2 className="text-base font-semibold text-foreground">Add a document</h2>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          Upload a file or paste the text. It is read here in your browser, so
          you can see what the assistant will get before you save it.
        </p>
      </div>

      <div>
        <label htmlFor="kb-title" className="mb-1 block text-sm font-medium text-foreground">
          Title
        </label>
        <input
          id="kb-title"
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          placeholder="Refund policy"
          className="w-full rounded-lg border border-border bg-background px-3 py-2 text-sm text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/20"
        />
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-border px-3 py-2 text-sm font-medium text-text-secondary transition-colors hover:bg-bg-hover hover:text-foreground">
          {reading ? (
            <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
          ) : (
            <Upload className="h-4 w-4" aria-hidden="true" />
          )}
          Choose a file
          <input
            type="file"
            accept={ACCEPT}
            className="hidden"
            onChange={(event) => {
              void take(event.target.files?.[0]);
              event.target.value = "";
            }}
          />
        </label>
        <span className="text-xs text-text-muted">{SUPPORTED_LABEL}</span>
      </div>

      {trouble ? <p className="text-sm leading-relaxed text-warning-text">{trouble}</p> : null}

      <div>
        <label htmlFor="kb-text" className="mb-1 block text-sm font-medium text-foreground">
          Text
        </label>
        <textarea
          id="kb-text"
          value={text}
          onChange={(event) => {
            setText(event.target.value);
            setKind("note");
          }}
          rows={10}
          placeholder="Paste the policy, the handbook section, or whatever the assistant should know."
          className="w-full resize-y rounded-lg border border-border bg-background px-3 py-2 font-mono text-xs leading-relaxed text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/20"
        />
        <p className="mt-1 text-xs text-text-muted">
          {text.length === 0 ? "Nothing yet" : words(text.length) + " to be stored"}
        </p>
      </div>

      {save.isError ? (
        <p className="text-sm text-warning-text">
          That could not be saved. It may be larger than the knowledge base takes
          in one piece.
        </p>
      ) : null}

      <div className="flex items-center gap-2">
        <Button
          onClick={() => save.mutate()}
          loading={save.isPending}
          disabled={title.trim() === "" || text.trim() === ""}
        >
          Save
        </Button>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
      </div>
    </section>
  );
}

// words is a size somebody can judge.
//
// Characters mean nothing to a reader: "about 1,200 words" says whether this
// is a paragraph or a handbook, which is the only thing the list is being
// asked.
function words(characters: number): string {
  const estimate = Math.round(characters / 6);
  if (estimate < 1000) {
    return "about " + estimate + " words";
  }
  return "about " + (estimate / 1000).toFixed(1) + "k words";
}
`
}

// adminReadDocument emits lib/read-document.ts.
//
// Separate from the excel helper because it covers more than spreadsheets,
// and separate from the chat composer because both now need it: a file
// dropped in the chat and a file added to the knowledge base are read the
// same way, and two copies of "which extensions and how" is one copy that
// goes stale.
func adminReadDocument() string {
	return `/**
 * Reading a document in the browser.
 *
 * Every parser is loaded on first use, never at module scope: pdf.js is about
 * 350KB and SheetJS about 500KB, and a page that imports both at the top
 * ships them to everybody who opens the admin.
 */

import { readSheetPreview } from "@/lib/excel-utils";

const SHEETS = [".xlsx", ".xls", ".csv", ".tsv"];
const TEXTS = [".txt", ".md", ".markdown", ".json", ".log", ".yaml", ".yml", ".html", ".xml"];
const PDFS = [".pdf"];

// SUPPORTED_LABEL and ACCEPT are both built from the three lists above, so
// the sentence under the button, what the file picker will show, and what
// readDocument can actually parse are one decision rather than three that
// drift. The label used to say "Word-style text", which invited a .docx: the
// picker had no filter, nothing checked the extension, and the zip's bytes
// were saved as the document.
export const SUPPORTED_LABEL = "PDF, plain text, Markdown, JSON, spreadsheets and CSV";

export const ACCEPT = [...PDFS, ...TEXTS, ...SHEETS].join(",");

export function extensionOf(name: string): string {
  const dot = name.lastIndexOf(".");
  return dot === -1 ? "" : name.slice(dot).toLowerCase();
}

export function isSupported(name: string): boolean {
  const extension = extensionOf(name);
  return SHEETS.includes(extension) || TEXTS.includes(extension) || PDFS.includes(extension);
}

/**
 * readDocument returns the text of a file, or an empty string when there is
 * none to find.
 *
 * Empty is a real answer, not a failure: a scanned PDF is pictures of words.
 * The caller says so rather than saving a document the assistant will read as
 * blank.
 */
export async function readDocument(file: File): Promise<string> {
  const extension = extensionOf(file.name);

  if (PDFS.includes(extension)) {
    return readPDF(file);
  }

  if (SHEETS.includes(extension)) {
    // The whole sheet here, not the first fifty rows: a price list in the
    // knowledge base is useless truncated, and the limit that matters is the
    // one the API enforces on the document as a whole.
    const sheet = await readSheetPreview(file, 100000);
    if (sheet.headers.length === 0) {
      return "";
    }
    return [sheet.headers.join("\t"), ...sheet.lines].join("\n");
  }

  return file.text();
}

async function readPDF(file: File): Promise<string> {
  const pdfjs = await import("pdfjs-dist");
  // The worker is loaded from the same copy as the library, so the two
  // versions cannot drift: a mismatch there fails with a message about an
  // API version, which reads like a bug in this code.
  pdfjs.GlobalWorkerOptions.workerSrc = new URL(
    "pdfjs-dist/build/pdf.worker.min.mjs",
    import.meta.url,
  ).toString();

  const data = new Uint8Array(await file.arrayBuffer());
  const doc = await pdfjs.getDocument({ data }).promise;

  const pages: string[] = [];
  for (let number = 1; number <= doc.numPages; number += 1) {
    const page = await doc.getPage(number);
    const content = await page.getTextContent();
    const text = content.items
      .map((item) => ("str" in item ? item.str : ""))
      .join(" ")
      .replace(/[ \t]+/g, " ")
      .trim();
    if (text !== "") {
      pages.push(text);
    }
  }
  return pages.join("\n\n");
}
`
}
