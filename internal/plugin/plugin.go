// Package plugin provides Grit's extension mechanism.
//
// A Grit plugin is not a runtime-loaded module. Grit is a code generator, so a
// plugin *generates code into your project*: it writes files, injects snippets
// at marker comments, and declares dependencies. What you get is ordinary code
// in your repo that you can read, edit and delete — no vendored magic, and no
// framework indirection at runtime.
//
// The design constraint that shapes everything here: **installation records
// exactly what it did**, and removal replays that record backwards.
//
// Grit already had a feature that generated code one way and removed it via a
// separately hand-maintained list. The two drifted, and `grit remove resource`
// silently left behind handlers, services and switch arms that no longer
// compiled. A plugin system multiplies that risk by every plugin anyone writes,
// so removal here is driven by the lockfile written at install time — never by
// a second list a plugin author has to remember to update.
package plugin

import (
	"fmt"
	"sort"
	"strings"
)

// Context describes the project a plugin is being applied to. Plugins use it to
// emit code that matches the project's module path and shape.
type Context struct {
	// Root is the project root (the directory holding grit.json).
	Root string
	// Module is the Go module path of the API, e.g. "myapp/apps/api".
	Module string
	// APIRoot is where Go code lives — the project root for --single, or
	// apps/api for a monorepo.
	APIRoot string
	// Architecture is single | double | triple | api | mobile.
	Architecture string
	// Frontend is next | tanstack.
	Frontend string
	// ProjectName is the project's own name, used to scope anything the
	// browser keys by origin rather than by project: two Grit projects on
	// localhost:3000 share one localStorage. Taken from the directory the
	// project root is, which is what `grit new` named it.
	ProjectName string
}

// Injection inserts a snippet at a marker comment in an existing file.
//
// Code is inserted on the line BEFORE Marker, matching how the rest of Grit's
// codegen works. The exact text is recorded in the lockfile so removal can take
// out precisely what was put in.
type Injection struct {
	// File is relative to the project root.
	File string
	// Marker is the anchor comment, e.g. "// grit:models".
	Marker string
	// Code is the snippet to insert.
	Code string
	// Optional marks an injection that may legitimately not apply — e.g. a
	// frontend file in an --api project. A missing marker is then a warning
	// rather than a failed install.
	Optional bool
}

// Dependency is a package the plugin needs.
type Dependency struct {
	// Name is the import path (Go) or package name (npm).
	Name string
	// Version is a Go module version or npm semver range.
	Version string
	// Workspace targets an npm dependency at a specific app, e.g. "apps/admin".
	// Empty means the Go API.
	Workspace string
}

// Plugin describes an installable extension.
//
// Files and Injections are functions rather than data so a plugin can adapt to
// the project — a triple app needs admin pages an --api project does not.
type Plugin struct {
	Name    string
	Version string
	// Summary is one line, shown by `grit plugin list`.
	Summary string
	// Description is the longer text for `grit plugin info`.
	Description string

	// Requires names plugins that must be installed first.
	Requires []string

	// Preflight states a requirement the plugin cannot inject its way out of:
	// something the project must already have for the generated code to
	// compile. It runs before anything is written, so a project that is not
	// ready is told what to do rather than left half-installed.
	//
	// For a requirement an older project can be brought up to, say so in the
	// error: "run grit upgrade first" is a fix; "incompatible" is not.
	Preflight func(ctx Context) error

	// Files returns path (relative to project root) -> file content.
	Files func(ctx Context) map[string]string

	// Injections returns edits to existing files.
	Injections func(ctx Context) []Injection

	// GoDeps and NodeDeps are added to go.mod / package.json.
	GoDeps   []Dependency
	NodeDeps []Dependency

	// EnvVars are the settings the plugin's code reads, appended to the
	// project's .env and .env.example with a comment saying where each value
	// comes from. A key already in the file is left alone.
	EnvVars []EnvVar

	// NextSteps are printed after a successful install: migrations to run,
	// env vars to set, and so on.
	NextSteps []string

	// KnownIssues are the things that are wrong with this plugin today, shown
	// by `grit plugin info` before somebody installs it rather than discovered
	// afterwards.
	//
	// There is no compatibility or last-tested field beside it, deliberately. A
	// built-in plugin is compiled from this same binary and its contract test
	// runs in this repository's suite, so the Grit version it was last tested
	// against IS the version you are running, and a field restating that is a
	// field that can disagree with the truth. Community plugins are the case
	// where compatibility is genuinely unknown, and they carry their own fields
	// in community.json.
	KnownIssues []string

	// Source is where this plugin was loaded from, set by the loader rather
	// than by the plugin itself: a manifest cannot be trusted to say where it
	// lives, and the installer is the only thing that knows. Nil for a
	// built-in, which is the one kind that needs no record because the
	// registry is compiled in.
	Source *Source
}

// registry holds the plugins built into the CLI.
//
// Built-in for now. The Plugin shape is deliberately data-driven so a future
// release can load a manifest from a git repo or registry without changing how
// install and removal work.
var registry = map[string]Plugin{}

// Register adds a plugin to the built-in registry. Called from init() in each
// plugin's file.
func Register(p Plugin) {
	if p.Name == "" {
		panic("plugin: Name is required")
	}
	if _, dup := registry[p.Name]; dup {
		panic("plugin: duplicate registration: " + p.Name)
	}
	registry[p.Name] = p
}

// Get returns a plugin by name.
func Get(name string) (Plugin, error) {
	p, ok := registry[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Plugin{}, fmt.Errorf("unknown plugin %q: run `grit plugin list` to see what's available", name)
	}
	return p, nil
}

// All returns every registered plugin, sorted by name.
func All() []Plugin {
	out := make([]Plugin, 0, len(registry))
	for _, p := range registry {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
