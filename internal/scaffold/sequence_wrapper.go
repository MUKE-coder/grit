package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Whether a model numbers a column for itself, when the call is one level away.
//
// grit#326 fixed the CSV importer spending a sequence number on a row that
// ON CONFLICT DO NOTHING then declined to write. The upgrade that carries the
// fix to an existing project is gated on the model actually numbering a
// column, read off disk, because the hook is the thing that spends the number
// and a flag in a definition is not.
//
// That gate matched `sequence.Next(tx,` literally, and grit#327 is the project
// it missed. A multi-tenant product wants a counter per organisation, so the
// "which bucket" decision has to live somewhere, and `models` must not import
// `services`: that is an import cycle and the docs say so. What is left is the
// model itself or a small package beside it, which is how `internal/refs`
// gets written:
//
//	func (m *Payment) BeforeCreate(tx *gorm.DB) error {
//	        n, err := refs.Next(tx, refs.Payment, m.OrgID)
//	        ...
//	}
//
// That model spends a sequence number on every insert and the literal gate
// sees nothing. The project upgraded, got no importer rewritten, and could not
// tell the difference between "already correct" and "not detected", because a
// pass that rewrites nothing prints nothing.
//
// So the predicate follows one level: resolve the calls in BeforeCreate to
// project-local packages and ask whether any of those packages imports
// internal/sequence. One level is enough, and deliberately not more. A wrapper
// exists only to pick a bucket, which is a job that does not need a second
// wrapper, and a project that hides its numbering behind a chain has decided
// that no tool reading its source should find it.
//
// Reading source rather than running anything is what keeps both callers
// offline: this one is used by the upgrade repair, which must not need a
// database, and by the `sequence-import-gap` doctor check, which must not
// need one either.

// beforeCreateRe finds the start of a BeforeCreate hook on any receiver.
var beforeCreateRe = regexp.MustCompile(`func \(\w+ \*?\w+\) BeforeCreate\(`)

// qualifiedCallRe matches a package-qualified call: the alias, and the method.
// Loose on purpose. A local variable's method call matches too (tx.Model), and
// it costs nothing: the alias simply will not resolve to an import.
var qualifiedCallRe = regexp.MustCompile(`\b([a-z][a-zA-Z0-9_]*)\.([A-Z]\w*)\(`)

// sequenceImport is the package that issues the numbers. Matched as a suffix
// so it holds whatever the project's module path is.
const sequenceImport = "/internal/sequence"

// ModelNumbersAColumn reports whether the model file at modelPath spends a
// sequence number in its BeforeCreate hook, following one level of
// indirection into a project-local wrapper package (grit#327).
//
// apiRoot is the Go application root, the directory holding go.mod. An empty
// apiRoot, an unreadable model or a model with no BeforeCreate is false: this
// answers "does this spend a number", and an answer it cannot establish is no.
func ModelNumbersAColumn(apiRoot, modelPath string) bool {
	raw, err := os.ReadFile(modelPath)
	if err != nil {
		return false
	}
	src := string(raw)

	body := beforeCreateBody(src)
	if body == "" {
		return false
	}
	// The call, not the word. A comment naming sequence.Next above a hook
	// that does not call it must not count, which is the
	// guard-matches-its-own-prose lesson applied to somebody else's file.
	body = stripLineComments(body)

	if strings.Contains(body, "sequence.Next(") {
		return true
	}
	if apiRoot == "" {
		return false
	}

	module := moduleOf(apiRoot)
	if module == "" {
		return false
	}
	imports := importAliases(src, module)

	for _, call := range qualifiedCallRe.FindAllStringSubmatch(body, -1) {
		dir, ok := imports[call[1]]
		if !ok {
			continue
		}
		if packageImportsSequence(filepath.Join(apiRoot, dir)) {
			return true
		}
	}
	return false
}

// beforeCreateBody returns the text of the first BeforeCreate hook in src,
// brace-matched from its opening brace, or "" when there is none.
//
// Brace matching rather than a regexp over the whole function, because the
// body holds braces of its own (a composite literal, an if, a closure) and a
// non-greedy match would stop at the first one.
func beforeCreateBody(src string) string {
	at := beforeCreateRe.FindStringIndex(src)
	if at == nil {
		return ""
	}
	open := strings.Index(src[at[1]:], "{")
	if open < 0 {
		return ""
	}
	start := at[1] + open
	depth := 0
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start : i+1]
			}
		}
	}
	return src[start:]
}

// stripLineComments removes // comments, so a comment naming a call does not
// read as the call. Block comments are left alone: they do not appear inside a
// generated hook, and stripping them properly means a real scanner.
func stripLineComments(src string) string {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		if at := strings.Index(line, "//"); at >= 0 {
			lines[i] = line[:at]
		}
	}
	return strings.Join(lines, "\n")
}

// importAliases maps each project-local import in src to its directory
// relative to apiRoot, keyed on the name the file calls it by.
//
// The key is the explicit alias when the import has one, and otherwise the
// last path segment, which is the Go default and right for every package a
// generated project has. A package whose name differs from its directory is
// not resolved, and the cost of that is one wrapper shape going undetected
// rather than a wrong answer.
func importAliases(src, module string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		// An import line is an optional alias then a quoted path. Anything
		// else in the file has no quoted path starting with the module.
		open := strings.Index(line, `"`)
		if open < 0 {
			continue
		}
		rest := line[open+1:]
		close := strings.Index(rest, `"`)
		if close < 0 {
			continue
		}
		path := rest[:close]
		if !strings.HasPrefix(path, module+"/") {
			continue
		}
		alias := strings.TrimSpace(line[:open])
		if alias == "" || alias == "import" {
			alias = path[strings.LastIndex(path, "/")+1:]
		}
		out[alias] = filepath.FromSlash(strings.TrimPrefix(path, module+"/"))
	}
	return out
}

// packageImportsSequence reports whether any non-test Go file in dir imports
// internal/sequence.
func packageImportsSequence(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "//") {
				continue
			}
			if strings.Contains(line, sequenceImport+`"`) {
				return true
			}
		}
	}
	return false
}

// moduleOf reads the module path out of apiRoot/go.mod.
func moduleOf(apiRoot string) string {
	raw, err := os.ReadFile(filepath.Join(apiRoot, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if module, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(module)
		}
	}
	return ""
}
