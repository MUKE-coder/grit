package scaffold

// The composer: what somebody types into, and the two things they can bring
// with the question.
//
// Split out of the panel because it is the part that grows. A question box is
// a textarea; a composer is a textarea, a file reader, a microphone, a row of
// controls that have to stay out of the way of the text, and a hint that
// stops people pressing Enter for a new line. Keeping it here leaves the panel
// as what it is: a thread.
//
// What it does NOT do is upload. A spreadsheet is read where it was chosen,
// by the reader the import screen already uses, and the question carries what
// it says rather than a reference to bytes on a server. No upload, no
// temporary storage, no new dependency, and the person can see what was read
// before any of it is sent.

// adminAskComposer emits components/ai/AskComposer.tsx.
func adminAskComposer() string {
	return `"use client";

import { useEffect, useRef, useState } from "react";
import { Loader2, Mic, Paperclip, Send, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import { apiClient } from "@/lib/api-client";
import { getApiErrorMessage } from "@/lib/api-core";
import { readSheetAsCSV } from "@/lib/excel-utils";

// 8 MB, the same number the server refuses above. Checked here as well so a
// 40 MB file is turned away before it is uploaded rather than after.
const MAX_FILE_BYTES = 8 * 1024 * 1024;

const SHEET_TYPES = [".xlsx", ".xls", ".csv", ".tsv"];
const TEXT_TYPES = [".txt", ".md", ".json", ".log", ".yaml", ".yml"];

export interface Attachment {
  // id is the file as the server kept it. Everything else here describes it;
  // this is the thing a tool can actually read all of.
  id?: string;
  name: string;
  kind: "sheet" | "text";
  text: string;
  rows?: number;
  headers?: string[];
  truncated?: boolean;
}

function extensionOf(name: string): string {
  const dot = name.lastIndexOf(".");
  return dot === -1 ? "" : name.slice(dot).toLowerCase();
}

// read sends the file and keeps what comes back.
//
// It used to parse the file here and send the first fifty rows as the whole
// of it. That was fine for answering a question about a small sheet and
// quietly wrong for everything else: a 1,766-row export arrived as fifty
// rows, so "import these" imported fifty and said it was done.
//
// Now the file is uploaded and the server answers with its id and a sample.
// The sample is what the model reads; the id is what import_rows uses. An
// xlsx is still parsed here first, because the server reads CSV and the
// browser is where the spreadsheet reader already is.
async function read(file: File): Promise<Attachment> {
  const extension = extensionOf(file.name);
  const sheet = SHEET_TYPES.includes(extension);

  let payload: Blob = file;
  let name = file.name;
  if (sheet && (extension === ".xlsx" || extension === ".xls")) {
    // Converted to CSV on the way out, so the whole workbook is uploaded as
    // something the server can stream, not just the rows a preview read.
    const csv = await readSheetAsCSV(file);
    payload = new Blob([csv], { type: "text/csv" });
    name = file.name.replace(/\.xlsx?$/i, ".csv");
  }

  const body = new FormData();
  body.append("file", payload, name);

  // Content-Type undefined on purpose. The client sets application/json for
  // every request, and axios only computes a multipart boundary when the
  // header is not already set: left alone, the upload goes out labelled JSON
  // and the server finds no file in it.
  const { data } = await apiClient.post<{
    data: {
      id: string;
      name: string;
      kind: "sheet" | "text";
      rows: number;
      headers?: string[];
      text: string;
      truncated: boolean;
    };
  }>("/api/ai/chat-files", body, { headers: { "Content-Type": undefined } });

  return {
    id: data.data.id,
    name: data.data.name,
    kind: data.data.kind,
    text: data.data.text,
    rows: data.data.rows,
    headers: data.data.headers,
    truncated: data.data.truncated,
  };
}

// Dictation, where the browser has it.
//
// The Web Speech API rather than recording audio and sending it somewhere to
// be transcribed: no upload, no key, no new provider, and the words appear
// while they are being said. It is Chrome and Edge today, so the button is
// absent elsewhere rather than present and dead.
interface Recognition {
  continuous: boolean;
  interimResults: boolean;
  lang: string;
  start(): void;
  stop(): void;
  onresult: ((event: { resultIndex: number; results: ArrayLike<ArrayLike<{ transcript: string }> & { isFinal: boolean }> }) => void) | null;
  onerror: (() => void) | null;
  onend: (() => void) | null;
}

function recognitionClass(): (new () => Recognition) | null {
  if (typeof window === "undefined") {
    return null;
  }
  const w = window as unknown as {
    SpeechRecognition?: new () => Recognition;
    webkitSpeechRecognition?: new () => Recognition;
  };
  return w.SpeechRecognition ?? w.webkitSpeechRecognition ?? null;
}

export function AskComposer({
  busy,
  onSend,
  seed,
  onSeedUsed,
}: {
  busy: boolean;
  onSend: (question: string, attachments: Attachment[]) => void;
  /** A question chosen from the empty state, dropped into the box to edit. */
  seed?: string;
  onSeedUsed?: () => void;
}) {
  const [text, setText] = useState("");
  const [files, setFiles] = useState<Attachment[]>([]);
  const [reading, setReading] = useState(false);
  const [listening, setListening] = useState(false);
  const [trouble, setTrouble] = useState("");

  const box = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const listener = useRef<Recognition | null>(null);

  // State rather than a ref, which was the first version and was wrong in a
  // way no test would have caught: a ref set in an effect changes nothing on
  // screen, so the microphone stayed hidden in every browser that has it.
  // Checked in an effect rather than during render because the server has no
  // window, and reading one there is a hydration mismatch.
  const [canDictate, setCanDictate] = useState(false);

  useEffect(() => {
    setCanDictate(recognitionClass() !== null);
    box.current?.focus();
  }, []);

  // Grows with the text to a ceiling, then scrolls. Set on every change
  // rather than with CSS, because a textarea has no content-height.
  useEffect(() => {
    const element = box.current;
    if (!element) {
      return;
    }
    element.style.height = "auto";
    element.style.height = Math.min(element.scrollHeight, 200) + "px";
  }, [text]);

  useEffect(() => {
    return () => listener.current?.stop();
  }, []);

  // An example question lands in the box rather than being sent, because the
  // examples are a starting point and the useful version is usually a word
  // different.
  useEffect(() => {
    if (!seed) {
      return;
    }
    setText(seed);
    onSeedUsed?.();
    box.current?.focus();
  }, [seed, onSeedUsed]);

  const send = () => {
    const question = text.trim();
    if (question === "" || busy || reading) {
      return;
    }
    onSend(question, files);
    setText("");
    setFiles([]);
    setTrouble("");
  };

  const take = async (chosen: FileList | null) => {
    if (!chosen || chosen.length === 0) {
      return;
    }
    setReading(true);
    setTrouble("");
    const added: Attachment[] = [];
    for (const file of Array.from(chosen)) {
      const extension = extensionOf(file.name);
      if (!SHEET_TYPES.includes(extension) && !TEXT_TYPES.includes(extension)) {
        setTrouble(file.name + " is not a kind this reads. Spreadsheets, CSV and text files.");
        continue;
      }
      if (file.size > MAX_FILE_BYTES) {
        setTrouble(
          file.name +
            " is larger than 8 MB. For a file that size the resource's own import screen is better: it checks every row before writing any of them.",
        );
        continue;
      }
      try {
        added.push(await read(file));
      } catch (err) {
        // The server's own sentence, when there is one. "could not be read"
        // for a file that was refused for being 9 MB sends somebody looking
        // for a problem with the file.
        setTrouble(getApiErrorMessage(err, file.name + " could not be read."));
      }
    }

    setFiles([...files, ...added]);
    setReading(false);
    box.current?.focus();
  };

  const dictate = () => {
    if (listening) {
      listener.current?.stop();
      return;
    }
    const Recognition = recognitionClass();
    if (!Recognition) {
      return;
    }

    const recogniser = new Recognition();
    recogniser.continuous = true;
    recogniser.interimResults = true;
    recogniser.lang = navigator.language || "en-US";

    // Appended to what is already typed, and only the final results: an
    // interim result is replaced by the next one, so writing those in puts
    // every half-heard word in the box.
    let settled = "";
    recogniser.onresult = (event) => {
      for (let i = event.resultIndex; i < event.results.length; i += 1) {
        const result = event.results[i];
        if (result.isFinal) {
          settled += result[0].transcript;
        }
      }
      setText((current) => {
        const base = current.endsWith(" ") || current === "" ? current : current + " ";
        return base + settled.trim();
      });
      settled = "";
    };
    recogniser.onerror = () => {
      setListening(false);
      setTrouble("The microphone could not be used. Check the browser's permission for this site.");
    };
    recogniser.onend = () => setListening(false);

    listener.current = recogniser;
    setListening(true);
    recogniser.start();
  };

  return (
    <div className="shrink-0 border-t border-border p-3">
      {files.length > 0 ? (
        <ul className="mb-2 flex flex-wrap gap-2">
          {files.map((file, index) => (
            <li
              key={file.name + index}
              className="flex items-center gap-2 rounded-lg border border-border bg-bg-secondary px-2.5 py-1.5 text-xs text-text-secondary"
            >
              <Paperclip className="h-3 w-3 shrink-0" aria-hidden="true" />
              <span className="max-w-[12rem] truncate text-foreground">{file.name}</span>
              <span className="text-text-muted">
                {file.kind === "sheet"
                  ? (file.rows ?? 0) + (file.rows === 1 ? " row" : " rows") + (file.truncated ? ", all of it kept" : "")
                  : file.truncated
                    ? "shortened"
                    : "text"}
              </span>
              <button
                type="button"
                onClick={() => setFiles(files.filter((_, at) => at !== index))}
                aria-label={"Remove " + file.name}
                className="rounded text-text-muted transition-colors hover:text-danger focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
              >
                <X className="h-3 w-3" aria-hidden="true" />
              </button>
            </li>
          ))}
        </ul>
      ) : null}

      {trouble ? <p className="mb-2 text-xs leading-relaxed text-warning-text">{trouble}</p> : null}

      {/* One bordered box holding the text and its controls, rather than a
          field with buttons beside it: the controls belong to the message. */}
      <div className="rounded-xl border border-border bg-background transition-colors focus-within:border-accent focus-within:ring-2 focus-within:ring-accent/20">
        <textarea
          ref={box}
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && !event.shiftKey) {
              event.preventDefault();
              send();
            }
          }}
          rows={1}
          aria-label="Your question"
          placeholder={listening ? "Listening" : "Ask a question, or attach a file"}
          className="block max-h-[200px] w-full resize-none bg-transparent px-3.5 pt-3 pb-1 text-sm leading-relaxed text-foreground placeholder:text-text-muted focus:outline-none"
        />

        <div className="flex items-center gap-1 px-2 pb-2">
          <input
            ref={picker}
            type="file"
            multiple
            accept={[...SHEET_TYPES, ...TEXT_TYPES].join(",")}
            onChange={(event) => {
              void take(event.target.files);
              event.target.value = "";
            }}
            className="hidden"
          />
          <button
            type="button"
            onClick={() => picker.current?.click()}
            disabled={reading}
            aria-label="Attach a file"
            title="Attach a spreadsheet, CSV or text file"
            className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-text-muted transition-colors hover:bg-bg-hover hover:text-foreground disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
          >
            {reading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Paperclip className="h-4 w-4" />}
          </button>

          {canDictate ? (
            <button
              type="button"
              onClick={dictate}
              aria-label={listening ? "Stop dictating" : "Dictate"}
              aria-pressed={listening}
              title="Dictate"
              className={
                "inline-flex h-8 w-8 items-center justify-center rounded-lg transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 " +
                (listening
                  ? "bg-danger/10 text-danger-text"
                  : "text-text-muted hover:bg-bg-hover hover:text-foreground")
              }
            >
              <Mic className={"h-4 w-4 " + (listening ? "motion-safe:animate-pulse" : "")} />
            </button>
          ) : null}

          <span className="ml-1 hidden text-[11px] text-text-muted sm:inline">
            {listening ? "Listening. Say it, then press the microphone again." : "Enter to send, Shift and Enter for a new line"}
          </span>

          {/* The shared primitive, so a button swap reaches this one too, and
              so busy is handled the way the rest of the admin handles it:
              colour kept, spinner swapped in, still focusable. */}
          <Button
            size="icon"
            className="ml-auto"
            onClick={send}
            loading={busy}
            disabled={reading || text.trim() === ""}
            aria-label="Send"
          >
            <Send className="h-4 w-4" aria-hidden="true" />
          </Button>
        </div>
      </div>
    </div>
  );
}
`
}
