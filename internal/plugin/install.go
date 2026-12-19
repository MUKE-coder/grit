package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MUKE-coder/grit/v3/internal/codefmt"
)

// Install applies a plugin to the project and records what it did.
//
// Ordering matters: files are written before injections, so an injected import
// always refers to a file that exists. If any step fails the install stops and
// reports — it does not attempt a partial rollback, because a half-reverted
// project is harder to reason about than one you can inspect and re-run
// `grit plugin remove` on. The lockfile is written LAST, but records everything
// applied up to that point.
func Install(ctx Context, p Plugin) (*InstalledPlugin, error) {
	lock, err := LoadLock(ctx.Root)
	if err != nil {
		return nil, err
	}

	if _, already := lock.Find(p.Name); already {
		return nil, fmt.Errorf("%s is already installed: run `grit plugin remove %s` first to reinstall", p.Name, p.Name)
	}

	// Dependencies between plugins are checked up front so a half-applied
	// install can't leave a project referencing something that isn't there.
	for _, req := range p.Requires {
		if _, ok := lock.Find(req); !ok {
			return nil, fmt.Errorf("%s requires the %q plugin: install it first: grit plugin add %s", p.Name, req, req)
		}
	}

	// Before the first write, so a project missing something this plugin needs
	// is told about it instead of ending up with files that do not compile.
	if p.Preflight != nil {
		if err := p.Preflight(ctx); err != nil {
			return nil, err
		}
	}

	record := InstalledPlugin{
		Name:        p.Name,
		Version:     p.Version,
		InstalledAt: time.Now().UTC(),
		Requires:    p.Requires,
		Source:      p.Source,
		// GoDeps is appended as each one is actually fetched, so the lockfile
		// records what landed rather than what was merely declared.
		NodeDeps: p.NodeDeps,
	}

	// --- Go dependencies ---
	//
	// Run BEFORE any file is written: `go get` loads the module graph, and a
	// tree that already contains generated code importing a module not yet in
	// go.mod is exactly the state that makes it fail. Doing it first also means
	// a network error aborts the install before anything on disk changed.
	if len(p.GoDeps) > 0 {
		apiDir := ctx.APIRoot
		if apiDir == "" {
			apiDir = ctx.Root
		}
		for _, d := range p.GoDeps {
			spec := d.Name
			if d.Version != "" {
				spec += "@" + d.Version
			}
			cmd := exec.Command("go", "get", spec)
			cmd.Dir = apiDir
			cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
			if out, err := cmd.CombinedOutput(); err != nil {
				return nil, fmt.Errorf("go get %s: %w\n%s", spec, err, strings.TrimSpace(string(out)))
			}
			record.GoDeps = append(record.GoDeps, d)
			fmt.Printf("  ✓ go get %s\n", spec)
		}
	}

	// --- Files ---
	if p.Files != nil {
		files := p.Files(ctx)
		paths := make([]string, 0, len(files))
		for rel := range files {
			paths = append(paths, rel)
		}
		sortStrings(paths)

		// Every destination is checked before any of them is written.
		//
		// Never clobber: a plugin overwriting a file the user has edited is a
		// data-loss bug, and removal would then delete something the plugin did
		// not create. Checked in its own pass because the collision used to be
		// found file by file, so a plugin whose fourth file collided had already
		// written three, and the project it left behind did not compile. A
		// conflict is also worth seeing in full: one path at a time means
		// retrying four times to learn there were four.
		var taken []string
		for _, rel := range paths {
			if _, err := os.Stat(filepath.Join(ctx.Root, rel)); err == nil {
				taken = append(taken, rel)
			}
		}
		if len(taken) > 0 {
			return nil, fmt.Errorf("refusing to overwrite %d existing file(s), so nothing was written:\n  %s\n\nMove them aside and retry",
				len(taken), strings.Join(taken, "\n  "))
		}

		for _, rel := range paths {
			abs := filepath.Join(ctx.Root, rel)
			if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
				return nil, fmt.Errorf("creating dir for %s: %w", rel, err)
			}
			written := codefmt.File(abs, files[rel])
			if err := os.WriteFile(abs, []byte(written), 0644); err != nil {
				return nil, fmt.Errorf("writing %s: %w", rel, err)
			}
			record.Files = append(record.Files, rel)
			// What this file looked like when the plugin wrote it, so a later
			// update knows whether anyone has touched it since.
			if record.FileHashes == nil {
				record.FileHashes = map[string]string{}
			}
			record.FileHashes[rel] = hashOf(written)
			fmt.Printf("  ✓ %s\n", rel)
		}
	}

	// --- Injections ---
	if p.Injections != nil {
		for _, inj := range p.Injections(ctx) {
			abs := filepath.Join(ctx.Root, inj.File)
			if !fileExists(abs) {
				if inj.Optional {
					continue
				}
				return nil, fmt.Errorf("injection target %s does not exist", inj.File)
			}
			if err := injectBefore(abs, inj.Marker, inj.Code); err != nil {
				// The project already has this wiring, somewhere other than
				// where Grit puts it. Said once and skipped, never fatal: it is
				// a reason not to write, not a reason to stop.
				var declared *AlreadyDeclaredError
				if errors.As(err, &declared) {
					fmt.Printf("  ⚠ %s: %v\n", inj.File, err)
					continue
				}
				if inj.Optional {
					fmt.Printf("  ⚠ skipped %s (%v)\n", inj.File, err)
					continue
				}
				return nil, fmt.Errorf("injecting into %s: %w", inj.File, err)
			}
			// Record the EXACT text, so removal deletes precisely this.
			record.Injections = append(record.Injections, LockedInjection{
				File:   inj.File,
				Marker: inj.Marker,
				Code:   inj.Code,
			})
			fmt.Printf("  ✓ patched %s\n", inj.File)
		}
	}

	// --- env settings ---
	//
	// After the files, because the keys are only worth having once the code
	// that reads them is there, and before the lockfile, which records them.
	envKeys, err := writeEnvVars(ctx.Root, p)
	if err != nil {
		return nil, err
	}
	record.EnvKeys = envKeys

	// --- npm dependencies ---
	//
	// Declared per workspace ("apps/expo"). A workspace the project does not
	// have is skipped: a plugin written for every client installs into the ones
	// that exist. These were recorded in the lockfile and never written, which
	// nobody noticed until the first plugin (push) needed one.
	for _, d := range p.NodeDeps {
		if d.Workspace == "" {
			continue
		}
		pkg := filepath.Join(ctx.Root, d.Workspace, "package.json")
		if !fileExists(pkg) {
			continue
		}
		added, err := addNodeDependency(pkg, d.Name, d.Version)
		if err != nil {
			return nil, fmt.Errorf("adding %s to %s: %w", d.Name, d.Workspace, err)
		}
		if added {
			fmt.Printf("  ✓ %s depends on %s %s (run pnpm install)\n", d.Workspace, d.Name, d.Version)
		}
	}

	lock.Add(record)
	if err := lock.Save(ctx.Root); err != nil {
		return nil, err
	}

	// After the lockfile, not before: this writes two generated files the
	// plugin does not own and must not be recorded as owning, or removing the
	// plugin would delete the project's error codes.
	RefreshErrorCodes(ctx.Root)
	return &record, nil
}

// removeNodeDependency takes "name": "version" back out of a package.json.
//
// Textual, like the add, so the file keeps its formatting and key order. The
// version has to match what the plugin installed: a package somebody has
// since changed, or one another plugin also needs at a different version, is
// reported rather than removed. That is the same rule an edited injection
// gets, and for the same reason.
//
// Returns false with no error when the entry is absent or not the one this
// plugin wrote, which the caller turns into a warning.
func removeNodeDependency(path, name, version string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	src := string(raw)

	entry := "\"" + name + "\": \"" + version + "\""
	at := strings.Index(src, entry)
	if at < 0 {
		return false, nil
	}

	// Take the whole line, and the comma that joined it to its neighbour. The
	// entry is either followed by a comma (another key follows) or preceded by
	// one (it is last), and removing the wrong one leaves JSON that does not
	// parse.
	start := strings.LastIndex(src[:at], "\n")
	if start < 0 {
		return false, fmt.Errorf("the dependency is on the first line, which is not a package.json this wrote")
	}
	end := strings.Index(src[at:], "\n")
	if end < 0 {
		end = len(src)
	} else {
		end += at
	}

	line := src[start:end]
	out := src[:start] + src[end:]
	if !strings.Contains(line, ",") {
		// It was the last entry, so the line before it still ends in a comma
		// that now dangles.
		if cut := strings.LastIndex(out[:start], ","); cut >= 0 && strings.TrimSpace(out[cut+1:start]) == "" {
			out = out[:cut] + out[cut+1:]
		}
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// addNodeDependency adds "name": "version" to a package.json's dependencies,
// as text, so the file keeps its formatting and key order. A package already
// listed there, or in devDependencies, is left as it is.
func addNodeDependency(path, name, version string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	src := string(raw)
	if strings.Contains(src, "\""+name+"\":") {
		return false, nil
	}
	const anchor = "\"dependencies\": {"
	i := strings.Index(src, anchor)
	if i < 0 {
		return false, fmt.Errorf("no \"dependencies\" object")
	}
	nl := "\n"
	if strings.Contains(src, "\r\n") {
		nl = "\r\n"
	}
	after := i + len(anchor)
	// Indent like the first existing entry, or four spaces for an empty object.
	indent := "    "
	rest := strings.TrimLeft(src[after:], "\r\n")
	if j := strings.IndexFunc(rest, func(r rune) bool { return r != ' ' && r != '\t' }); j > 0 {
		indent = rest[:j]
	}
	entry := nl + indent + "\"" + name + "\": \"" + version + "\""
	if !strings.HasPrefix(strings.TrimSpace(src[after:]), "}") {
		entry += ","
	}
	return true, os.WriteFile(path, []byte(src[:after]+entry+src[after:]), 0o644)
}

// Remove undoes an install using the lockfile record.
//
// Everything it does is derived from what Install recorded — there is no
// separate removal list to fall out of sync. Anything it can't cleanly reverse
// is reported rather than forced, so the user is told what to check instead of
// being handed a project that doesn't compile.
func Remove(root, name string) ([]string, error) {
	lock, err := LoadLock(root)
	if err != nil {
		return nil, err
	}

	record, ok := lock.Find(name)
	if !ok {
		return nil, fmt.Errorf("%s is not installed", name)
	}

	// Refuse if another installed plugin depends on this one.
	// Checked against the LOCKFILE, not the registry: a plugin installed by a
	// newer CLI, or fetched from outside the built-in set, still has its
	// requirements honoured. Consulting the registry here meant an unknown
	// plugin's dependencies were silently ignored.
	for _, other := range lock.Plugins {
		if other.Name == name {
			continue
		}
		for _, req := range other.Requires {
			if req == name {
				return nil, fmt.Errorf("%s is required by %s: remove that first", name, other.Name)
			}
		}
	}

	var warnings []string

	// Injections first: they reference the files, so undo them before the files
	// disappear.
	for _, inj := range record.Injections {
		abs := filepath.Join(root, inj.File)
		if !fileExists(abs) {
			continue // file already gone; nothing to undo
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("could not read %s: %v", inj.File, err))
			continue
		}
		content := string(data)
		if !strings.Contains(content, inj.Code) {
			// The user edited the injected block. Removing a guess could delete
			// their work, so say so and move on.
			warnings = append(warnings, fmt.Sprintf(
				"%s: the injected block was modified — remove it by hand (anchor: %s)", inj.File, inj.Marker))
			continue
		}
		// injectBefore inserts the snippet as its own line, so remove the
		// trailing newline with it — otherwise every install/remove cycle
		// leaves a blank line behind and the file never returns to its
		// original state.
		if strings.Contains(content, inj.Code+"\n") {
			content = strings.Replace(content, inj.Code+"\n", "", 1)
		} else {
			content = strings.Replace(content, inj.Code, "", 1)
		}
		if err := os.WriteFile(abs, []byte(content), 0644); err != nil {
			warnings = append(warnings, fmt.Sprintf("could not write %s: %v", inj.File, err))
			continue
		}
		fmt.Printf("  ✗ reverted %s\n", inj.File)
	}

	// Files, then any directories the plugin left empty.
	var dirs []string
	for _, rel := range record.Files {
		abs := filepath.Join(root, rel)
		if !fileExists(abs) {
			continue
		}
		if err := os.Remove(abs); err != nil {
			warnings = append(warnings, fmt.Sprintf("could not delete %s: %v", rel, err))
			continue
		}
		dirs = append(dirs, filepath.Dir(abs))
		fmt.Printf("  ✗ %s\n", rel)
	}
	pruneEmptyDirs(root, dirs)

	// The dependencies the install added.
	//
	// Reverted here because nothing else does, and "removal leaves the project
	// as it was" is the one property a plugin is judged on. Found reviewing the
	// first community submission: every file and patch came back and
	// "calendarkit-pro": "2.0.0" stayed in apps/admin/package.json, so
	// pnpm install kept fetching a package nothing imported. The install side
	// of this had the mirror-image bug once: the deps were recorded in the
	// lockfile and never written.
	for _, d := range record.NodeDeps {
		if d.Workspace == "" {
			continue
		}
		pkg := filepath.Join(root, d.Workspace, "package.json")
		if !fileExists(pkg) {
			continue
		}
		removed, err := removeNodeDependency(pkg, d.Name, d.Version)
		switch {
		case err != nil:
			warnings = append(warnings, fmt.Sprintf(
				"could not take %s out of %s/package.json: %v", d.Name, d.Workspace, err))
		case removed:
			fmt.Printf("  ✗ %s no longer depends on %s\n", d.Workspace, d.Name)
		default:
			// Left alone rather than guessed at: the same rule an edited
			// injection gets. A version somebody has changed is a decision,
			// and a package another plugin also needs is not this one's to
			// take away.
			warnings = append(warnings, fmt.Sprintf(
				"%s is still in %s/package.json at a version this plugin did not write (%s): "+
					"remove it by hand if nothing else needs it", d.Name, d.Workspace, d.Version))
		}
	}

	// Go modules are named rather than edited out.
	//
	// An unused require is harmless to a build, go.sum has to agree with it,
	// and `go mod tidy` is the tool that does this correctly. Editing go.mod
	// by hand here would be a worse version of a command the project already
	// has.
	if len(record.GoDeps) > 0 {
		names := make([]string, 0, len(record.GoDeps))
		for _, d := range record.GoDeps {
			names = append(names, d.Name)
		}
		fmt.Printf("  → %s is no longer imported. Run `go mod tidy` in the API to drop it from go.mod\n",
			strings.Join(names, ", "))
	}

	// Settings are named, never edited out. Same reason as go.mod, with more
	// at stake: by now the value beside a key may be a real credential, and a
	// tidy-up that rewrites .env is one that can take a live secret out of a
	// deployment.
	if note := envRemovalNote(record.EnvKeys); note != "" {
		fmt.Printf("  → %s\n", note)
	}

	lock.Remove(name)
	if err := lock.Save(root); err != nil {
		return warnings, err
	}
	return warnings, nil
}

// injectBefore inserts code on the line before a marker.
//
// Self-contained rather than shared with internal/generate: a plugin applying
// an edit and a resource generator applying one have different failure
// expectations, and coupling them means a change for one silently alters the
// other.
// AlreadyDeclaredError says an injection was skipped because the file already
// declares the variable it introduces. Not a failure: the project has the
// wiring, somewhere other than where Grit would put it.
type AlreadyDeclaredError struct {
	Name string
	File string
}

func (e *AlreadyDeclaredError) Error() string {
	return e.Name + " is already declared in " + filepath.Base(e.File) +
		", so injecting it again would not compile"
}

// declaresVariable returns the name a block of Go introduces with :=, when it
// introduces exactly one at the top level of the block. Multiple declarations
// or none means this guard does not apply and the ordinary marker rules do.
func declaresVariable(code string) (string, bool) {
	var found string
	for _, line := range strings.Split(code, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		at := strings.Index(trimmed, " := ")
		if at <= 0 {
			continue
		}
		name := strings.TrimSpace(trimmed[:at])
		// One name only: `a, b := f()` is a different shape and is left alone.
		if name == "" || strings.ContainsAny(name, " ,.\t()[]{}") {
			continue
		}
		if found != "" && found != name {
			return "", false
		}
		found = name
	}
	return found, found != ""
}

// fileDeclares reports whether content already declares that name with
// :=, ignoring commented-out lines.
func fileDeclares(content, name string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		if strings.HasPrefix(trimmed, name+" := ") {
			return true
		}
	}
	return false
}

func injectBefore(path, marker, code string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(data)

	// A declaration the file already has. The marker check below asks
	// whether this exact block sits directly above this marker, which is
	// the right question for a snippet that may legitimately repeat and the
	// wrong one for `x := ...`: that can exist once in a scope, so a second
	// one does not compile however the lines around the marker have moved.
	if name, ok := declaresVariable(code); ok && fileDeclares(content, name) {
		return &AlreadyDeclaredError{Name: name, File: path}
	}

	lines := strings.Split(content, "\n")
	codeLines := strings.Split(code, "\n")

	for i, line := range lines {
		if strings.TrimSpace(line) != strings.TrimSpace(marker) {
			continue
		}
		// Already applied? Only the lines directly above THIS marker can
		// answer that. Searching the whole file asks a different question and
		// gets it wrong twice over: a plugin legitimately injecting the same
		// snippet at two markers loses the second, and a snippet that occurs
		// naturally somewhere else blocks the injection entirely. Both fail
		// silently, which is the worst way for codegen to be wrong.
		if i >= len(codeLines) && slicesEqual(lines[i-len(codeLines):i], codeLines) {
			return nil
		}
		out := append([]string{}, lines[:i]...)
		out = append(out, code)
		out = append(out, lines[i:]...)
		// Formatted, because two plugins injecting at the same marker leave
		// the second one's import out of order: a project with both video and
		// stripe installed stopped being gofmt-clean. No plugin has to know
		// what another injected.
		joined := strings.Join(out, "\n")
		return os.WriteFile(path, []byte(codefmt.File(path, joined)), 0644)
	}
	return fmt.Errorf("marker %q not found", marker)
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// dirExists reports whether p is a directory.
//
// Beside fileExists because the pair is read together: a plugin's "from" is
// one or the other, and telling them apart is what stopped a directory being
// accepted as a file and installing nothing.
func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// pruneEmptyDirs removes directories a plugin emptied, deepest first, stopping
// at the project root.
func pruneEmptyDirs(root string, dirs []string) {
	sortStrings(dirs)
	for i := len(dirs) - 1; i >= 0; i-- {
		d := dirs[i]
		for strings.HasPrefix(d, root) && d != root {
			entries, err := os.ReadDir(d)
			if err != nil || len(entries) > 0 {
				break
			}
			if os.Remove(d) != nil {
				break
			}
			d = filepath.Dir(d)
		}
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// hashOf is the fingerprint stored in the lockfile for a file the plugin wrote.
func hashOf(content string) string {
	// Normalised, because a line ending is not a change: git rewrites them on
	// checkout on Windows, and a fingerprint that moves when it does would
	// report every file in the project as edited.
	sum := sha256.Sum256([]byte(normalizeEOL(content)))
	return hex.EncodeToString(sum[:])
}
