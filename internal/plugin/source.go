package plugin

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Where an installed plugin came from, so `grit plugin update` can go back
// there.
//
// # The gap this closes
//
// A built-in plugin needs no source: the registry is compiled into the CLI, so
// "update" means "take the version this binary carries". A repository plugin
// has no such thing, and the lockfile used to record what it installed without
// recording where from, so update had nothing to fetch and said so. The only
// way through was remove-then-add, which deletes every file the plugin owns
// before putting them back, losing exactly the local edits the careful update
// path exists to preserve (grit#344).
//
// That mattered most for the case repository plugins exist to serve: a plugin
// somebody sells with a year of updates, where the supported way to take one
// cannot be "delete your files first".
//
// # Two decisions this encodes
//
// **An update takes the tip of the ref it was installed from**, and Commit is
// recorded for provenance rather than as a lock. Pinning the commit and making
// somebody pass a flag to move would make `grit plugin update` a no-op by
// default, which is not what anybody types it for. A plugin that wants
// immovable versions installs from a tag: the ref is remembered, so updating
// re-reads that tag and finds the same thing.
//
// **A local directory is recorded even though the path is this machine's.**
// A teammate's checkout and a CI runner will not have it, and recording it
// anyway is still right: a path is how you iterate on a plugin you are
// writing, which is most of what directory installs are for, and "the
// directory this was installed from is gone" is a better answer than refusing
// to remember. Kind is what makes that message specific instead of a confusing
// clone failure.
type Source struct {
	// Kind is "repo" or "dir". Empty means a built-in, which is the shape
	// every lockfile written before this existed has.
	Kind string `json:"kind"`

	// URL is the clone URL, for a repo.
	URL string `json:"url,omitempty"`

	// Ref is the branch or tag asked for, empty for the default branch. An
	// update re-reads this, so installing from a tag is how you hold a version
	// still.
	Ref string `json:"ref,omitempty"`

	// Commit is what Ref resolved to at install time. Provenance, not a lock:
	// it is here so an update can say which commit it moved from, and so a
	// support question about a customer's project has an exact answer.
	Commit string `json:"commit,omitempty"`

	// Path is the absolute directory, for a dir.
	Path string `json:"path,omitempty"`
}

// Source kinds.
const (
	SourceRepo = "repo"
	SourceDir  = "dir"
)

// Describe is the source in one line, for a command to print.
func (s *Source) Describe() string {
	if s == nil || s.Kind == "" {
		return "built into this CLI"
	}
	switch s.Kind {
	case SourceDir:
		return s.Path
	case SourceRepo:
		if s.Ref != "" {
			return s.URL + "#" + s.Ref
		}
		return s.URL
	}
	return s.Kind
}

// SplitRef separates a repository argument from the ref after a "#".
//
//	https://github.com/owner/repo.git#v1.2.0
//
// The "#" spelling rather than a --ref flag, because the ref belongs to the
// argument: a command that takes several sources would otherwise need one flag
// per source, and this is the spelling npm and Go modules already taught
// everybody.
func SplitRef(arg string) (string, string) {
	if i := strings.Index(arg, "#"); i >= 0 {
		return arg[:i], arg[i+1:]
	}
	return arg, ""
}

// SourceFor reads an argument as a place to install or update from.
//
// The same spelling as `grit plugin add`, deliberately: a repository URL with
// an optional "#ref", or a directory. Without this, `--from` took a directory
// only and was a one-way door, because using it once recorded a directory
// source and there was then no way back to the repository short of
// remove-and-reinstall, which is the thing this whole change exists to avoid.
func SourceFor(arg string) (*Source, error) {
	if IsRepoRef(arg) {
		url, ref := SplitRef(arg)
		return &Source{Kind: SourceRepo, URL: RepoURL(url), Ref: ref}, nil
	}
	abs, err := filepath.Abs(arg)
	if err != nil {
		return nil, err
	}
	return &Source{Kind: SourceDir, Path: abs}, nil
}

// CloneAndLoadRef fetches a plugin repository at a ref and reads its manifest.
//
// Shallow, like the refless clone, which is why the ref has to go to git as
// --branch: `clone --depth 1` followed by `checkout <ref>` fails, because the
// one commit it fetched is almost never the one asked for. --branch takes a
// tag as well as a branch, which is the whole set of refs worth installing
// from.
//
// Returns the plugin and the commit the ref resolved to.
func CloneAndLoadRef(url, ref, dir string) (Plugin, string, error) {
	// advice.detachedHead off because cloning a tag lands on a detached HEAD
	// and git then prints five lines about `git switch -c`, in the middle of
	// an install, to somebody who is not going to commit to this clone: it is
	// deleted when the install finishes.
	args := []string{"-c", "advice.detachedHead=false", "clone", "--depth", "1", "--quiet"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, url, dir)

	// git's stderr is held rather than streamed, and shown only if the clone
	// fails. A shallow clone of an ANNOTATED tag prints
	// "warning: refs/tags/v1.2.0 <sha> is not a commit!", which is harmless,
	// true of every properly tagged release, and reads like a failure in the
	// middle of an install that worked. Held rather than discarded, because
	// the reason a clone failed is usually only in there.
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			detail = "\n\n" + detail
		}
		if ref != "" {
			return Plugin{}, "", fmt.Errorf("cloning %s at %q: %w%s\n\n"+
				"If that ref does not exist, `git ls-remote %s` lists what does.",
				url, ref, err, detail, url)
		}
		return Plugin{}, "", fmt.Errorf("cloning %s: %w%s", url, err, detail)
	}

	commit := headCommit(dir)

	// A repository may hold the plugin at its root or under plugin/, which is
	// the layout the submission guide asks for when a repo is a whole project
	// that happens to ship a plugin.
	var lastErr error
	for _, candidate := range []string{dir, filepath.Join(dir, "plugin")} {
		p, err := LoadDir(candidate)
		if err == nil {
			p.Source = &Source{Kind: SourceRepo, URL: url, Ref: ref, Commit: commit}
			return p, commit, nil
		}
		lastErr = err
	}
	return Plugin{}, commit, fmt.Errorf("%s has no plugin.json at its root or in plugin/: %w", url, lastErr)
}

// headCommit reads the commit a clone landed on.
//
// Best effort: a failure here is not a reason to fail an install, because the
// commit is provenance and the files are already correct without it. An empty
// string prints as unknown rather than being presented as a fact.
func headCommit(dir string) string {
	cmd := exec.Command("git", "-C", dir, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// KeepOrRemoveFailedClone decides what to do with the directory a failed
// clone was going into, and reports whether it kept it.
//
// Two different failures end up here. A clone that fetched the repository and
// then found no plugin.json left files worth looking at, so the directory
// stays and the caller names it. A clone that never got that far (a ref that
// does not exist, no network, no access) leaves an EMPTY directory, and
// naming that sends somebody to look at nothing while the temp directory fills
// up one entry per typo.
func KeepOrRemoveFailedClone(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	if len(entries) > 0 {
		return true
	}
	_ = os.RemoveAll(dir)
	return false
}

// Reload loads an installed plugin again from wherever it came from, so an
// update has something to compare against.
//
// Returns the plugin and a cleanup to run when the caller is finished with it,
// which removes a clone. The reloaded plugin carries its own Source, including
// the commit the ref resolved to, so the caller never has to thread that
// separately and UpdateWith can record it from the one place that already
// writes the lockfile.
//
// ref overrides the recorded one, which is how somebody moves a plugin from
// one tag to the next. src overrides the recorded source, which is how
// somebody points an update at a directory that has moved.
func Reload(name string, src *Source, ref string) (Plugin, func(), error) {
	noop := func() {}

	if src == nil || src.Kind == "" {
		// Installed before sources were recorded, or built in. Either way the
		// CLI's own registry is the only place to look.
		p, err := Get(name)
		if err != nil {
			return Plugin{}, noop, fmt.Errorf(
				"%s is not built into this CLI and its lockfile entry does not say where it came from.\n\n"+
					"Lockfiles written before Grit v3.641.0 recorded plugin sources have none. Name the\n"+
					"place once and this update records it, so you only have to do it the first time:\n"+
					"  grit plugin update %s --from <repository URL or directory>\n\n"+
					"That keeps the files you have edited. Reinstalling would not: it deletes every file\n"+
					"the plugin owns before putting them back.",
				name, name)
		}
		return p, noop, nil
	}

	switch src.Kind {
	case SourceDir:
		if _, err := os.Stat(src.Path); err != nil {
			// Not "was installed from": this path can have come from --from on
			// this very command, and telling somebody the lockfile said what
			// they just typed sends them to read the wrong file.
			return Plugin{}, noop, fmt.Errorf(
				"%s: %s is not there.\n\n"+
					"A directory source is this machine's path, so a lockfile naming one is wrong on\n"+
					"every other machine. Point the update at where the plugin lives now:\n"+
					"  grit plugin update %s --from <repository URL or directory>",
				name, src.Path, name)
		}
		p, err := LoadDir(src.Path)
		if err != nil {
			return Plugin{}, noop, err
		}
		// LoadDir records the directory itself, so there is one writer for
		// what a directory source looks like.
		return p, noop, nil

	case SourceRepo:
		want := src.Ref
		if ref != "" {
			want = ref
		}
		dir, err := TempCloneDir(src.URL)
		if err != nil {
			return Plugin{}, noop, err
		}
		cleanup := func() { _ = os.RemoveAll(dir) }
		p, _, err := CloneAndLoadRef(src.URL, want, dir)
		if err != nil {
			cleanup()
			return Plugin{}, noop, err
		}
		return p, cleanup, nil
	}

	return Plugin{}, noop, fmt.Errorf("%s has an unknown source kind %q in the lockfile",
		name, src.Kind)
}
