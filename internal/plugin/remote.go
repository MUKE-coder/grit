package plugin

import (
	"os"
	"path/filepath"
	"strings"
)

// IsRepoRef reports whether a `grit plugin add` argument names a git
// repository rather than a built-in plugin or a local directory.
//
// A host is required. "user/repo" would be friendlier to type and is not
// accepted, because it is ambiguous with a plugin name and the ambiguity
// resolves in the worst direction: a typo that silently fetches and runs
// somebody else's code is a bad trade for four saved keystrokes.
func IsRepoRef(arg string) bool {
	switch {
	case strings.HasPrefix(arg, "https://"), strings.HasPrefix(arg, "http://"):
		return true
	case strings.HasPrefix(arg, "git@"):
		return true
	case strings.HasPrefix(arg, "github.com/"),
		strings.HasPrefix(arg, "gitlab.com/"),
		strings.HasPrefix(arg, "codeberg.org/"),
		strings.HasPrefix(arg, "bitbucket.org/"):
		return true
	}
	return false
}

// RepoURL turns an argument into something git can clone.
func RepoURL(arg string) string {
	if strings.HasPrefix(arg, "http") || strings.HasPrefix(arg, "git@") {
		return arg
	}
	return "https://" + arg
}

// CloneAndLoad fetches a plugin repository into dir and reads its manifest.
//
// The clone is shallow and the directory is the caller's to remove. Nothing
// from the repository is executed: LoadDir reads plugin.json and the files it
// names, and Install writes them. That is the whole trust surface, and it is
// the same one as a local directory plugin, which is why this can exist at
// all. It is still somebody else's code landing in your project, so the
// caller is expected to have said so out loud first.
// One implementation, in CloneAndLoadRef: a second clone path would be the
// copy that forgets to stamp the Source, and a plugin installed without one is
// a plugin that cannot be updated.
func CloneAndLoad(url, dir string) (Plugin, error) {
	p, _, err := CloneAndLoadRef(url, "", dir)
	return p, err
}

// TempCloneDir makes a directory for a clone, named after the plugin so the
// path in any error message says what is being installed.
func TempCloneDir(url string) (string, error) {
	name := filepath.Base(strings.TrimSuffix(url, ".git"))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "plugin"
	}
	return os.MkdirTemp("", "grit-plugin-"+name+"-")
}
