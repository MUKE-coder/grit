package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// project lays out the minimum a plugin can be installed into.
func project(t *testing.T) Context {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "apps", "api", "internal", "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "grit.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return testCtx(root)
}

// sellable is a plugin directory shaped like one somebody sells: a version, a
// file, and nothing built into this CLI.
func sellable(t *testing.T, version, body string) string {
	t.Helper()
	return writePlugin(t, `{
	  "name": "ledger",
	  "version": "`+version+`",
	  "summary": "A ledger",
	  "files": [{"from": "files/ledger.go", "to": "{{API_ROOT}}/internal/models/ledger.go"}]
	}`, map[string]string{"files/ledger.go": body})
}

// THE BUG, as a test.
//
// A plugin installed from a directory or a repository could not be updated at
// all: the lockfile recorded what it wrote and never where it came from, so
// `grit plugin update` had nothing to reload and refused. The only way through
// was remove-then-add, which deletes every file the plugin owns before putting
// them back, losing the local edits the update path exists to protect
// (grit#344).
func TestAPluginInstalledFromADirectoryCanBeUpdated(t *testing.T) {
	ctx := project(t)
	dir := sellable(t, "1.0.0", "package models\n\nconst Ledger = 1\n")

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(ctx, p); err != nil {
		t.Fatal(err)
	}

	// The seller ships a new version into the same directory.
	if err := os.WriteFile(filepath.Join(dir, "files", "ledger.go"),
		[]byte("package models\n\nconst Ledger = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"),
		[]byte(strings.Replace(readFile(t, filepath.Join(dir, "plugin.json")),
			`"version": "1.0.0"`, `"version": "1.1.0"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	// What the command does: read the lockfile, go back to the source.
	lock, err := LoadLock(ctx.Root)
	if err != nil {
		t.Fatal(err)
	}
	record, ok := lock.Find("ledger")
	if !ok {
		t.Fatal("the lockfile has no record of the plugin")
	}
	if record.Source == nil {
		t.Fatal("the install recorded no source, so an update has nowhere to go: this is grit#344")
	}

	next, cleanup, err := Reload("ledger", record.Source, "")
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	defer cleanup()
	if next.Version != "1.1.0" {
		t.Errorf("reloaded version = %q, want the seller's new one", next.Version)
	}

	res, err := UpdateWith(ctx, next, UpdateOptions{})
	if err != nil {
		t.Fatalf("UpdateWith: %v", err)
	}
	if res.From != "1.0.0" || res.To != "1.1.0" {
		t.Errorf("reported %s to %s", res.From, res.To)
	}
	if got := readFile(t, filepath.Join(ctx.Root, "apps/api/internal/models/ledger.go")); !strings.Contains(got, "Ledger = 2") {
		t.Errorf("the new version did not arrive: %q", got)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// An install records the source, which is the half of the fix that reaches
// projects: without it every other part of this has nothing to read.
func TestAnInstallRecordsWhereThePluginCameFrom(t *testing.T) {
	ctx := project(t)
	dir := sellable(t, "1.0.0", "package models\n")

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(ctx, p); err != nil {
		t.Fatal(err)
	}

	lock, err := LoadLock(ctx.Root)
	if err != nil {
		t.Fatal(err)
	}
	record, _ := lock.Find("ledger")
	if record.Source == nil {
		t.Fatal("no source recorded")
	}
	if record.Source.Kind != SourceDir {
		t.Errorf("kind = %q, want %q", record.Source.Kind, SourceDir)
	}
	// Absolute, because the CLI runs from the project root and the path was
	// typed relative to wherever the person was standing.
	if !filepath.IsAbs(record.Source.Path) {
		t.Errorf("path = %q, which is not absolute", record.Source.Path)
	}
	if want, _ := filepath.Abs(dir); record.Source.Path != want {
		t.Errorf("path = %q, want %q", record.Source.Path, want)
	}
}

// An update has to leave the lockfile saying where the files on disk actually
// came from, or the next update goes back to the old place.
func TestAnUpdateRecordsTheSourceItCameFrom(t *testing.T) {
	ctx := project(t)
	dir := sellable(t, "1.0.0", "package models\n")
	p, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(ctx, p); err != nil {
		t.Fatal(err)
	}

	// The same plugin, reached over a repository this time, two commits on.
	p.Version = "1.1.0"
	p.Source = &Source{Kind: SourceRepo, URL: "https://example.test/ledger.git", Ref: "v1.1.0", Commit: "bbbb2222"}

	res, err := UpdateWith(ctx, p, UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.ToCommit != "bbbb2222" {
		t.Errorf("ToCommit = %q", res.ToCommit)
	}

	lock, err := LoadLock(ctx.Root)
	if err != nil {
		t.Fatal(err)
	}
	record, _ := lock.Find("ledger")
	if record.Source == nil || record.Source.Kind != SourceRepo {
		t.Fatalf("source = %+v, want the repository it was just updated from", record.Source)
	}
	if record.Source.Commit != "bbbb2222" || record.Source.Ref != "v1.1.0" {
		t.Errorf("source = %+v, want the new ref and commit", record.Source)
	}
}

// A built-in carries no source, and an update from one must not erase the
// source a repository install recorded. Otherwise `grit plugin update --all`
// over a project holding both kinds quietly breaks the next update of the one
// that was working.
func TestAnUpdateWithNoSourceKeepsTheRecordedOne(t *testing.T) {
	ctx := project(t)
	dir := sellable(t, "1.0.0", "package models\n")
	p, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(ctx, p); err != nil {
		t.Fatal(err)
	}

	p.Version = "1.1.0"
	p.Source = nil

	if _, err := UpdateWith(ctx, p, UpdateOptions{}); err != nil {
		t.Fatal(err)
	}

	lock, err := LoadLock(ctx.Root)
	if err != nil {
		t.Fatal(err)
	}
	record, _ := lock.Find("ledger")
	if record.Source == nil {
		t.Fatal("the update erased the source, so the next one has nowhere to go")
	}
	if record.Source.Kind != SourceDir {
		t.Errorf("kind = %q", record.Source.Kind)
	}
}

// Reloading from a directory that has been moved or deleted is the common
// failure for a plugin somebody is writing, and the message has to say what to
// type rather than report a stat error.
func TestReloadFromAMissingDirectorySaysHowToPointItSomewhereElse(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "not-there")
	_, _, err := Reload("ledger", &Source{Kind: SourceDir, Path: gone}, "")
	if err == nil {
		t.Fatal("reloading from a directory that is not there succeeded")
	}
	for _, want := range []string{gone, "--from"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not mention %q:\n%s", want, err)
		}
	}
	// The same path can have come from --from on this very command, so the
	// message must not claim the lockfile is where it was read from.
	if strings.Contains(err.Error(), "was installed from") {
		t.Errorf("the error blames the lockfile for a path --from may have supplied:\n%s", err)
	}
}

// A lockfile written before sources were recorded has none, and the answer
// cannot be a shrug: it has to name the one command that fixes it.
//
// It must be --from rather than remove-and-reinstall, which was the first
// version of this message. Reinstalling deletes every file the plugin owns
// before putting them back, so it loses exactly the local edits that make
// somebody reach for update instead, and it would be this message sending
// them there.
func TestReloadWithNoRecordedSourceSaysHowToNameTheSource(t *testing.T) {
	_, _, err := Reload("ledger", nil, "")
	if err == nil {
		t.Fatal("reloading a plugin this CLI does not carry succeeded")
	}
	if !strings.Contains(err.Error(), "grit plugin update ledger --from") {
		t.Errorf("the error does not name the one command that fixes it:\n%s", err)
	}
	if strings.Contains(err.Error(), "plugin remove") {
		t.Errorf("the error sends somebody to reinstall, which loses their edits:\n%s", err)
	}
}

// A built-in has no source and does not need one: the registry in this binary
// is where its update comes from.
func TestReloadWithNoSourceFallsBackToTheBuiltInRegistry(t *testing.T) {
	p, cleanup, err := Reload("stripe", nil, "")
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	defer cleanup()
	if p.Name != "stripe" {
		t.Errorf("name = %q", p.Name)
	}
}

// The ref travels with the argument rather than in a flag, so one command can
// take several sources without one flag each.
func TestARepositoryArgumentCarriesItsRef(t *testing.T) {
	cases := []struct{ arg, url, ref string }{
		{"https://example.test/p.git", "https://example.test/p.git", ""},
		{"https://example.test/p.git#v1.2.0", "https://example.test/p.git", "v1.2.0"},
		{"https://example.test/p.git#main", "https://example.test/p.git", "main"},
		{"../local/plugin", "../local/plugin", ""},
		// A trailing "#" asks for the default branch, not for a ref named "".
		{"https://example.test/p.git#", "https://example.test/p.git", ""},
	}
	for _, c := range cases {
		url, ref := SplitRef(c.arg)
		if url != c.url || ref != c.ref {
			t.Errorf("SplitRef(%q) = %q, %q; want %q, %q", c.arg, url, ref, c.url, c.ref)
		}
	}
}

// Describe is what a command prints, so it has to read as a place rather than
// as a struct.
func TestASourceDescribesItselfInOneLine(t *testing.T) {
	cases := []struct {
		src  *Source
		want string
	}{
		{nil, "built into this CLI"},
		{&Source{}, "built into this CLI"},
		{&Source{Kind: SourceDir, Path: "/home/me/plugins/ledger"}, "/home/me/plugins/ledger"},
		{&Source{Kind: SourceRepo, URL: "https://example.test/p.git"}, "https://example.test/p.git"},
		{&Source{Kind: SourceRepo, URL: "https://example.test/p.git", Ref: "v1.2.0"}, "https://example.test/p.git#v1.2.0"},
	}
	for _, c := range cases {
		if got := c.src.Describe(); got != c.want {
			t.Errorf("Describe() = %q, want %q", got, c.want)
		}
	}
}

// A shallow clone cannot checkout a ref it did not fetch, so the ref has to go
// to git as --branch. Read off the source because getting this wrong fails
// only against a real repository, which no unit test clones.
func TestARefIsClonedWithBranchRatherThanCheckedOut(t *testing.T) {
	body := readFile(t, "source.go")
	if !strings.Contains(body, `"--branch", ref`) {
		t.Error("CloneAndLoadRef does not pass the ref to git as --branch")
	}
	if strings.Contains(body, `"checkout"`) {
		t.Error("CloneAndLoadRef runs git checkout, which cannot work on a --depth 1 clone")
	}
}

// --from takes the same spellings as `grit plugin add`, because a --from that
// only took a directory was a one-way door: using it once recorded a directory
// source, and going back to the repository then meant the remove-and-reinstall
// this change exists to avoid.
func TestWhereToUpdateFromTakesARepositoryOrADirectory(t *testing.T) {
	repo, err := SourceFor("https://example.test/p.git#v1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if repo.Kind != SourceRepo || repo.URL != "https://example.test/p.git" || repo.Ref != "v1.2.0" {
		t.Errorf("repo source = %+v", repo)
	}

	// The shorthand `grit plugin add` accepts, which has to resolve to a URL
	// git can clone rather than to a directory named github.com.
	short, err := SourceFor("github.com/owner/p")
	if err != nil {
		t.Fatal(err)
	}
	if short.Kind != SourceRepo || short.URL != "https://github.com/owner/p" {
		t.Errorf("shorthand source = %+v", short)
	}

	dir, err := SourceFor(".")
	if err != nil {
		t.Fatal(err)
	}
	if dir.Kind != SourceDir || !filepath.IsAbs(dir.Path) {
		t.Errorf("directory source = %+v, want an absolute path", dir)
	}
}

// Cloning a tag lands on a detached HEAD, and git's advice about it arrives in
// the middle of an install addressed to somebody who will never see that
// clone again: it is deleted when the install finishes.
func TestCloningATagDoesNotPrintGitsDetachedHeadAdvice(t *testing.T) {
	if !strings.Contains(readFile(t, "source.go"), `"-c", "advice.detachedHead=false", "clone"`) {
		t.Error("the clone does not turn off git's detached-HEAD advice")
	}
}

// A shallow clone of an annotated tag prints
// "warning: refs/tags/v1.2.0 <sha> is not a commit!", which is harmless, true
// of every properly tagged release, and reads like a failure in the middle of
// an install that worked. Found by running an upgrade on a real project, not
// by reading: the commit resolves correctly either way.
//
// Held rather than discarded, because when a clone does fail the reason is
// usually only in git's stderr.
func TestTheClonesChatterIsHeldBackUntilItFails(t *testing.T) {
	body := readFile(t, "source.go")
	if strings.Contains(body, "cmd.Stderr = os.Stderr") {
		t.Error("the clone streams git's stderr, so a harmless tag warning lands in an install that worked")
	}
	if !strings.Contains(body, "cmd.Stderr = &stderr") {
		t.Error("the clone does not capture git's stderr")
	}
	// Captured and then dropped would be worse than streaming: a failed clone
	// would report only git's exit status.
	if !strings.Contains(body, "stderr.String()") {
		t.Error("the captured stderr is never read, so a failed clone loses the reason")
	}
}

// A failed clone leaves a directory behind, and whether it is worth naming
// depends on whether anything is in it. A ref that does not exist leaves an
// empty one, so the old message sent somebody to read nothing and the temp
// directory collected an entry per typo. Two were sitting in mine.
func TestAnEmptyFailedCloneIsRemovedRatherThanNamed(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "empty-clone")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if KeepOrRemoveFailedClone(empty) {
		t.Error("an empty clone directory was kept, so the caller names a directory with nothing in it")
	}
	if _, err := os.Stat(empty); err == nil {
		t.Error("the empty clone directory is still there, so a repeated typo fills the temp directory")
	}

	// The other failure: the repository came down and had no plugin.json. The
	// files are the only way to see why, so they stay.
	withFiles := filepath.Join(t.TempDir(), "partial-clone")
	if err := os.MkdirAll(withFiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(withFiles, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !KeepOrRemoveFailedClone(withFiles) {
		t.Error("a clone that fetched files was not kept, so there is no way to see why it had no manifest")
	}
	if _, err := os.Stat(filepath.Join(withFiles, "README.md")); err != nil {
		t.Error("the fetched files were deleted")
	}
}
