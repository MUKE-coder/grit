package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/MUKE-coder/grit/v3/internal/plugin"
	"github.com/MUKE-coder/grit/v3/internal/project"
)

func pluginCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plugin",
		Short: "Install and manage Grit plugins",
		Long: "Plugins extend a Grit project with generated code — models, routes, pages and\n" +
			"migrations written into your repo, not hidden behind a runtime dependency.\n\n" +
			"Everything an install does is recorded in .grit/plugins.lock.json, and\n" +
			"`grit plugin remove` replays that record backwards. Commit the lockfile.",
	}

	cmd.AddCommand(pluginNewCmd())
	cmd.AddCommand(pluginListCmd())
	cmd.AddCommand(pluginSearchCmd())
	cmd.AddCommand(pluginSubmitCmd())
	cmd.AddCommand(pluginInfoCmd())
	cmd.AddCommand(pluginAddCmd())
	cmd.AddCommand(pluginUpdateCmd())
	cmd.AddCommand(pluginRemoveCmd())

	return cmd
}

// findProjectRoot walks up looking for grit.json.
//
// grit.json is the canonical marker every `grit new` project gets, whatever its
// architecture. project.DetectProject keys off turbo.json/wails.json instead,
// which an --api project has neither of — so it can't be used here.
func findProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "grit.json")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no grit.json found in this directory or any parent")
		}
		dir = parent
	}
}

// describeShape names a project the way a plugin's when clauses talk about it.
//
// For the one message that has to tell somebody why a plugin wrote nothing:
// "this is a triple project with a next frontend and an admin panel" is
// actionable, and "0 files, 0 patches" is not.
func describeShape(ctx plugin.Context) string {
	shape := ctx.Architecture
	if shape == "" {
		shape = "unrecognised"
	}
	article := "a"
	if strings.ContainsRune("aeiou", rune(shape[0])) {
		article = "an"
	}
	out := article + " " + shape + " project"

	// An api or mobile project has no frontend and no panel, and the Context
	// carries "next" for both because that is its default rather than
	// something detected. Saying "with a next frontend" there would be the
	// message inventing a detail to explain itself with.
	if _, ok := plugin.HasAdminPanel(ctx); !ok {
		return out + ", which has no admin panel"
	}
	if ctx.Frontend != "" {
		out += " with a " + ctx.Frontend + " frontend"
	}
	return out + " and an admin panel"
}

// pluginContext builds the Context a plugin needs from the detected project.
func pluginContext() (plugin.Context, error) {
	root, err := findProjectRoot()
	if err != nil {
		return plugin.Context{}, fmt.Errorf("not inside a Grit project: %w", err)
	}
	return pluginContextAt(root)
}

// pluginContextAt is the same for a project whose root is already known, which
// is the case when `grit new` installs a plugin into the project it has just
// written: there is nothing to walk up from, because the working directory is
// still the one `grit new` was run in.
func pluginContextAt(root string) (plugin.Context, error) {
	ctx := plugin.Context{
		Root:         root,
		ProjectName:  filepath.Base(root),
		Architecture: "triple",
		Frontend:     "next",
	}

	// Module path comes from the API's go.mod — plugins emit imports with it.
	if info, err := project.DetectProjectFrom(root); err == nil && info.Module != "" {
		ctx.Module = info.Module
	}

	// grit.json is the source of truth for shape; fall back to sane defaults so
	// a hand-made project still works.
	if data, err := os.ReadFile(filepath.Join(root, "grit.json")); err == nil {
		var meta struct {
			Architecture string `json:"architecture"`
			Frontend     string `json:"frontend"`
		}
		if json.Unmarshal(data, &meta) == nil {
			if meta.Architecture != "" {
				ctx.Architecture = meta.Architecture
			}
			if meta.Frontend != "" {
				ctx.Frontend = meta.Frontend
			}
		}
	}

	// Single-binary apps keep Go code at the root; monorepos use apps/api.
	if ctx.Architecture == "single" {
		ctx.APIRoot = root
	} else {
		ctx.APIRoot = filepath.Join(root, "apps", "api")
	}

	// Fall back to reading the module from go.mod directly, since
	// DetectProjectFrom only recognises monorepo/desktop layouts.
	if ctx.Module == "" {
		ctx.Module = readGoModule(filepath.Join(ctx.APIRoot, "go.mod"))
	}
	return ctx, nil
}

// readGoModule returns the module path from a go.mod, or "" if unreadable.
func readGoModule(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

func pluginListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available plugins",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			// Installed state is only knowable inside a project; listing what's
			// available should still work anywhere.
			installed := map[string]string{}
			if ctx, err := pluginContext(); err == nil {
				if lock, err := plugin.LoadLock(ctx.Root); err == nil {
					for _, p := range lock.Plugins {
						installed[p.Name] = p.Version
					}
				}
			}

			all := plugin.All()
			if len(all) == 0 {
				fmt.Println("  No plugins are available yet.")
				return nil
			}

			fmt.Println("  Available plugins:")
			fmt.Println()
			for _, p := range all {
				status := color.New(color.Faint).Sprint("not installed")
				if v, ok := installed[p.Name]; ok {
					status = color.GreenString("installed (v%s)", v)
				}
				fmt.Printf("  %-16s %s\n", color.CyanString(p.Name), status)
				fmt.Printf("  %-16s %s\n", "", color.New(color.Faint).Sprint(p.Summary))
				fmt.Println()
			}
			printModulePlugins()

			printCommunityPlugins()

			fmt.Println("  grit plugin search <term> find one by what it does")
			fmt.Println("  grit plugin info <name>   details")
			fmt.Println("  grit plugin add <name>    install")
			fmt.Println("  grit plugin submit        list one of your own")
			fmt.Println()
			return nil
		},
	}
}

// printCommunityPlugins lists what other people have written.
//
// Printed even when empty. A section that disappears when there is nothing in
// it reads as "there is no such thing as a community plugin", which is the
// opposite of what an empty index means.
func printCommunityPlugins() {
	faint := color.New(color.Faint)

	fmt.Println("  Community plugins:")
	fmt.Println("  " + faint.Sprint("written by other people, listed but not audited") + "\n")

	entries := plugin.Community()
	if len(entries) == 0 {
		fmt.Println("  " + faint.Sprint("None listed yet. Yours could be the first: grit plugin submit"))
		fmt.Println()
		return
	}

	for _, p := range entries {
		fmt.Printf("  %-16s %s\n", color.CyanString(p.Name), faint.Sprintf("by %s", p.Author))
		fmt.Printf("  %-16s %s\n", "", faint.Sprint(p.Summary))
		fmt.Printf("  %-16s %s\n", "", faint.Sprintf("grit plugin add %s", p.Repo))
	}
	fmt.Println()
}

// addFromRepo clones a plugin repository and reads its manifest.
//
// The confirmation is not a formality. A built-in plugin is code the Grit
// team wrote and tests; a repository is code somebody else wrote, and the
// index it may have come from is a list, not an audit. Saying the source out
// loud and waiting is the difference between a decision and an accident.
//
// The clone is left on disk when the install fails, and the path is printed,
// because the usual reason an install fails is that the manifest needs
// reading.
func addFromRepo(cmd *cobra.Command, arg string, force bool) (plugin.Plugin, error) {
	raw, ref := plugin.SplitRef(arg)
	url := plugin.RepoURL(raw)

	if !force {
		fmt.Println(color.YellowString("  ⚠ This installs code from a repository Grit does not control."))
		if ref != "" {
			fmt.Printf("    Source: %s at %s\n", url, ref)
		} else {
			fmt.Printf("    Source: %s\n", url)
		}
		fmt.Println("    It will write files into your project and patch existing ones.")
		fmt.Println("    Read them afterwards with `git diff`, as you would any dependency.")
		fmt.Println()
		if !confirm() {
			return plugin.Plugin{}, fmt.Errorf("cancelled")
		}
		fmt.Println()
	}

	dir, err := plugin.TempCloneDir(url)
	if err != nil {
		return plugin.Plugin{}, err
	}

	fmt.Printf("  Cloning %s\n", color.New(color.Faint).Sprint((&plugin.Source{
		Kind: plugin.SourceRepo, URL: url, Ref: ref,
	}).Describe()))
	p, _, err := plugin.CloneAndLoadRef(url, ref, dir)
	if err != nil {
		// Only worth naming if the clone got far enough to leave something in
		// it. A ref that does not exist leaves an empty directory, and
		// pointing somebody at that is sending them to read nothing.
		if plugin.KeepOrRemoveFailedClone(dir) {
			fmt.Printf("  %s\n", color.New(color.Faint).Sprintf("the clone is at %s", dir))
		}
		return plugin.Plugin{}, err
	}
	// Removing it on success keeps a plugin's own repository from being
	// mistaken for the installed copy: what is installed is in your project.
	cmd.PostRun = func(*cobra.Command, []string) { _ = os.RemoveAll(dir) }
	return p, nil
}

func pluginSubmitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "submit",
		Short: "List a plugin you wrote in the community index",
		Long: "Prints what to send and where to send it.\n\n" +
			"Submission is a GitHub issue, reviewed by hand. The review is shallow on\n" +
			"purpose: that the repository exists, that it installs and removes cleanly\n" +
			"on a fresh project, and that it is not obviously hostile. Nobody audits\n" +
			"the code for you, and listing is not endorsement.",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			faint := color.New(color.Faint)

			fmt.Println("  Listing a plugin you wrote")
			fmt.Println()
			fmt.Println("  Before you submit, check that on a freshly scaffolded project:")
			fmt.Println()
			fmt.Println("    " + color.CyanString("grit plugin add <your repo>") + faint.Sprint("   installs without errors"))
			fmt.Println("    " + color.CyanString("go build ./...") + faint.Sprint("                compiles afterwards"))
			fmt.Println("    " + color.CyanString("grit plugin remove <name>") + faint.Sprint("     leaves it compiling again"))
			fmt.Println()
			fmt.Println("  That last one is the one people skip. Removal replays the lockfile")
			fmt.Println("  backwards, so it only works if every injection the plugin makes is")
			fmt.Println("  one the lockfile recorded.")
			fmt.Println()
			fmt.Println("  Then open:")
			fmt.Println("    " + plugin.SubmitURL)
			fmt.Println()
			fmt.Println("  Writing one first:")
			fmt.Println("    " + faint.Sprint("https://gritframework.dev/docs/plugins/authoring"))
			fmt.Println()
			return nil
		},
	}
}

// modulePlugins are the packages at github.com/MUKE-coder/grit-plugins.
//
// They are installed with go get rather than grit plugin add, so they cannot
// be folded into the list above without implying a command that does not work.
// Listing them anyway matters more than the tidiness of one list: without it
// the CLI reads as a complete catalogue of five, and the nine it does not
// mention are the ones people go looking for first.
var modulePlugins = []struct{ name, summary string }{
	{"websockets", "Realtime hub with rooms, presence and typing indicators"},
	{"notifications", "In-app and push notifications with a delivery log"},
	{"search", "Full-text search across resources"},
	{"stripe", "Subscriptions and billing (one-off checkout is grit plugin add stripe)"},
	{"oauth", "Sign in with Google, GitHub and friends"},
	{"i18n", "Translated API messages and locale negotiation"},
	{"video", "Video upload, transcode and playback"},
	{"export", "Scheduled exports to CSV and XLSX"},
	{"conference", "Audio and video rooms"},
}

func printModulePlugins() {
	fmt.Println("  Go module plugins:")
	fmt.Println("  " + color.New(color.Faint).Sprint(
		"installed with go get, from github.com/MUKE-coder/grit-plugins") + "\n")
	for _, p := range modulePlugins {
		fmt.Printf("  %-16s %s\n", color.CyanString(p.name),
			color.New(color.Faint).Sprint(p.summary))
	}
	fmt.Println()
	fmt.Println("  " + color.New(color.Faint).Sprint(
		"go get github.com/MUKE-coder/grit-plugins/grit-<name>"))
	fmt.Println()
}

func pluginInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info <name>",
		Short: "Show what a plugin does",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			p, err := plugin.Get(args[0])
			if err != nil {
				// Not built in. It may still be a name this CLI prints, so look
				// in the community index before refusing.
				for _, c := range plugin.Community() {
					if strings.EqualFold(c.Name, args[0]) {
						printCommunityInfo(c)
						return nil
					}
				}
				return err
			}

			fmt.Printf("  %s  %s\n\n", color.CyanString(p.Name), color.New(color.Faint).Sprintf("v%s", p.Version))
			fmt.Printf("  %s\n\n", p.Summary)
			if p.Description != "" {
				for _, line := range strings.Split(strings.TrimSpace(p.Description), "\n") {
					fmt.Printf("  %s\n", line)
				}
				fmt.Println()
			}
			if len(p.Requires) > 0 {
				fmt.Printf("  Requires: %s\n\n", strings.Join(p.Requires, ", "))
			}
			if len(p.GoDeps) > 0 {
				fmt.Println("  Go dependencies:")
				for _, d := range p.GoDeps {
					fmt.Printf("    %s %s\n", d.Name, d.Version)
				}
				fmt.Println()
			}

			// Compatibility, which for a built-in is not a stored field. It
			// ships inside this binary and its contract test runs in this
			// repository's own suite, so the Grit it was last tested against is
			// the Grit you are holding. Saying that is honest; a "tested with"
			// column that somebody has to remember to bump is not.
			fmt.Printf("  Compatibility:   %s\n", color.New(color.Faint).Sprintf(
				"built in to grit v%s, and tested with it", version))
			printKnownIssues(p.KnownIssues)
			return nil
		},
	}
}

// printCommunityInfo is `grit plugin info` for a plugin this binary does not
// contain. Without it the command answered "unknown plugin" for every name in
// the index it prints two commands earlier, which reads as the index being
// wrong rather than the lookup being partial.
func printCommunityInfo(p plugin.CommunityPlugin) {
	faint := color.New(color.Faint)

	fmt.Printf("  %s  %s\n\n", color.CyanString(p.Name), faint.Sprintf("by %s", p.Author))
	fmt.Printf("  %s\n\n", p.Summary)
	fmt.Printf("  Repository:      %s\n", p.Repo)
	if p.Added != "" {
		fmt.Printf("  Listed:          %s\n", faint.Sprint(p.Added))
	}
	if len(p.Architectures) > 0 {
		fmt.Printf("  Architectures:   %s\n", strings.Join(p.Architectures, ", "))
	}

	// The three things box 7.3 asks for, and the point of each is that an
	// absent value is printed rather than skipped. A missing row reads as "no
	// problems here"; "not stated" reads as what it is.
	tested, minGrit := p.TestedWith, p.MinGrit
	if tested == "" {
		tested = faint.Sprint("not stated by the author")
	}
	if minGrit == "" {
		minGrit = faint.Sprint("not stated")
	}
	fmt.Printf("  Tested with:     %s\n", tested)
	fmt.Printf("  Needs at least:  %s\n", minGrit)
	printKnownIssues(p.KnownIssues)

	fmt.Println()
	fmt.Println("  " + faint.Sprint("Written by somebody else and not audited by us. Read the"))
	fmt.Println("  " + faint.Sprint("repository before installing: grit plugin add "+p.Repo))
	fmt.Println()
}

// printKnownIssues prints the list, or says there are none on record, which is
// not the same claim as there being none.
func printKnownIssues(issues []string) {
	faint := color.New(color.Faint)
	if len(issues) == 0 {
		fmt.Printf("  Known issues:    %s\n", faint.Sprint("none on record"))
		return
	}
	fmt.Println("  Known issues:")
	for _, issue := range issues {
		fmt.Printf("    %s %s\n", color.YellowString("!"), issue)
	}
}

// pluginSearchCmd is `grit plugin search`. The index has existed since
// v3.560.0 and `grit plugin list` printed all of it, which stops being an
// answer the moment the list is longer than a screen.
//
// It searches the summary and the description, not just the name, because
// somebody looking for a plugin is searching for what it does. "calendar" is
// the easy case; "booking" is the one that matters, and it only matches if the
// description is in scope.
func pluginSearchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search <term>",
		Short: "Search plugins by name, summary or description",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			term := strings.ToLower(strings.Join(args, " "))
			faint := color.New(color.Faint)

			var builtIn []plugin.Plugin
			for _, p := range plugin.All() {
				if matchesTerm(term, p.Name, p.Summary, p.Description) {
					builtIn = append(builtIn, p)
				}
			}
			var community []plugin.CommunityPlugin
			for _, c := range plugin.Community() {
				if matchesTerm(term, c.Name, c.Summary, c.Author, c.Repo) {
					community = append(community, c)
				}
			}

			if len(builtIn) == 0 && len(community) == 0 {
				fmt.Printf("  No plugin matches %s.\n\n", color.CyanString(term))
				fmt.Println("  " + faint.Sprint("grit plugin list     everything that exists"))
				fmt.Println("  " + faint.Sprint("grit plugin submit   list one of your own"))
				fmt.Println()
				// Not an error. Nothing went wrong: the answer is that there is
				// no such plugin, and a non-zero exit would make a shell script
				// treat a successful search as a failure.
				return nil
			}

			if len(builtIn) > 0 {
				fmt.Println("  Built in:")
				fmt.Println()
				for _, p := range builtIn {
					fmt.Printf("  %-16s %s\n", color.CyanString(p.Name), faint.Sprintf("v%s", p.Version))
					fmt.Printf("  %-16s %s\n", "", faint.Sprint(p.Summary))
					fmt.Println()
				}
			}
			if len(community) > 0 {
				fmt.Println("  Community:")
				fmt.Println("  " + faint.Sprint("written by other people, listed but not audited") + "\n")
				for _, c := range community {
					fmt.Printf("  %-16s %s\n", color.CyanString(c.Name), faint.Sprintf("by %s", c.Author))
					fmt.Printf("  %-16s %s\n", "", faint.Sprint(c.Summary))
					fmt.Println()
				}
			}

			fmt.Printf("  %s\n", faint.Sprint("grit plugin info <name>   compatibility and known issues"))
			fmt.Println()
			return nil
		},
	}
}

// matchesTerm reports whether any field contains the term, compared in lower
// case. Substring rather than word matching: "auth" should find
// "authentication", and a plugin index is too small for ranking to earn its
// complexity.
func matchesTerm(term string, fields ...string) bool {
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), term) {
			return true
		}
	}
	return false
}

func pluginAddCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "add <name|./path|repo-url>",
		Short: "Install a plugin into this project",
		Long: `Install a built-in plugin by name, one of your own from a directory, or
somebody else's from a git repository:

  grit plugin add kanban
  grit plugin add ./plugins/product-reviews
  grit plugin add github.com/someone/grit-calendar

A plugin directory holds a plugin.json manifest and the files it installs.
Everything else is identical: the same lockfile records what was written, and
` + "`" + `grit plugin remove` + "`" + ` replays it backwards whichever way it arrived.

A repository is somebody else's code landing in your project, so it is
confirmed before anything is cloned. Nothing from the repository is executed:
Grit reads its plugin.json and writes the files it names.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			// An explicit path means a plugin of your own. Requiring ./ or an
			// absolute path rather than sniffing for a directory keeps a local
			// folder from ever shadowing a built-in that shares its name.
			var p plugin.Plugin
			var err error
			switch {
			case plugin.IsRepoRef(args[0]):
				p, err = addFromRepo(cmd, args[0], force)
			case plugin.IsDirRef(args[0]):
				p, err = plugin.LoadDir(args[0])
			default:
				p, err = plugin.Get(args[0])
			}
			if err != nil {
				cmd.SilenceUsage = true
				return err
			}
			ctx, err := pluginContext()
			if err != nil {
				return err
			}

			fmt.Printf("  Installing %s v%s\n\n", color.CyanString(p.Name), p.Version)

			// A plugin writes code and edits files. Uncommitted work makes that
			// hard to review or undo, so say so before touching anything.
			if !force && isDirtyGitTree(ctx.Root) {
				fmt.Println(color.YellowString("  ⚠ You have uncommitted changes."))
				fmt.Println("    Installing writes files and patches existing ones; committing first")
				fmt.Println("    makes the change reviewable with `git diff`.")
				fmt.Println("    Re-run with --force to install anyway.")
				fmt.Println()
				return fmt.Errorf("working tree is dirty")
			}

			record, err := plugin.Install(ctx, p)
			if err != nil {
				return err
			}

			fmt.Println()
			if len(record.Files) == 0 && len(record.Injections) == 0 {
				// "installed (0 files, 0 patches)" is a success message for
				// something that did not happen. Every file and injection this
				// plugin had was gated off for this project: a when clause for
				// another architecture, or an admin path on a project with no
				// admin panel. Saying so is the difference between a plugin
				// that does not support this shape and a plugin that is broken,
				// and the user cannot tell those apart from a green tick.
				fmt.Printf("  %s %s installed nothing on this project.\n",
					color.YellowString("⚠"), p.Name)
				fmt.Println("    Everything it writes is gated to a project shape this one is not:")
				fmt.Printf("    this is %s", describeShape(ctx))
				fmt.Println(". Check the plugin's README for what it supports.")
			} else {
				fmt.Printf("  %s %s installed (%d files, %d patches)\n",
					color.GreenString("✅"), p.Name, len(record.Files), len(record.Injections))
			}

			if len(p.GoDeps) > 0 {
				fmt.Println()
				fmt.Println("  Add the Go dependencies:")
				for _, d := range p.GoDeps {
					fmt.Printf("    go get %s@%s\n", d.Name, d.Version)
				}
			}
			if len(p.NextSteps) > 0 {
				fmt.Println()
				fmt.Println("  Next steps:")
				for i, s := range p.NextSteps {
					fmt.Printf("    %d. %s\n", i+1, s)
				}
			}
			fmt.Println()
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Install even with uncommitted changes")
	return cmd
}

func pluginRemoveCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:     "remove <name>",
		Aliases: []string{"rm"},
		Short:   "Remove an installed plugin",
		Long: "Deletes the files the plugin wrote and reverts the snippets it injected,\n" +
			"using the record in .grit/plugins.lock.json.\n\n" +
			"Anything you edited by hand is reported rather than overwritten — removal\n" +
			"never guesses at a block that no longer matches what was installed.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			ctx, err := pluginContext()
			if err != nil {
				return err
			}

			if !force {
				fmt.Printf("\n  ⚠ This removes every file and patch from %q.\n", args[0])
				if !confirm() {
					fmt.Println("\n  Cancelled.")
					return nil
				}
			}

			fmt.Println()
			warnings, err := plugin.Remove(ctx.Root, args[0])
			if err != nil {
				return err
			}

			fmt.Println()
			if len(warnings) > 0 {
				fmt.Println(color.YellowString("  Needs your attention:"))
				for _, w := range warnings {
					fmt.Printf("    • %s\n", w)
				}
				fmt.Println()
			}
			fmt.Printf("  %s %s removed\n\n", color.GreenString("✅"), args[0])
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Skip the confirmation prompt")
	return cmd
}

// confirm asks for a y/N before a destructive step.
func confirm() bool {
	fmt.Print("  Continue? [y/N]: ")
	var answer string
	// A read error means no usable stdin (CI, a pipe). Declining is the safe
	// default — silently proceeding would delete files nobody agreed to.
	if _, err := fmt.Scanln(&answer); err != nil {
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

// isDirtyGitTree reports whether the project has uncommitted changes.
//
// Best-effort: if git is missing or this isn't a repo, report clean rather than
// blocking the install. The check is a courtesy so the user can review a
// plugin's edits with `git diff`, not a safety mechanism.
func isDirtyGitTree(root string) bool {
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return len(strings.TrimSpace(string(out))) > 0
}

// pluginUpdateCmd exists because a plugin fix used to reach nobody: add refuses
// once a plugin is installed, and remove-then-add loses local edits and moves
// the injections, which has broken a build.
func pluginUpdateCmd() *cobra.Command {
	var force bool
	var all bool
	var overwrite bool
	var ref string
	var from string

	cmd := &cobra.Command{
		Use:   "update [name]",
		Short: "Bring installed plugins up to this CLI's version of them",
		Long: `Rewrite the files an installed plugin owns, and add the ones it has gained.

  grit plugin update stripe
  grit plugin update --all

Only files nobody has touched are rewritten: each one is fingerprinted when the
plugin writes it, so an edited file is reported and left exactly as it is.
Patches already in place stay where they sit, and only a new one is applied.
Nothing is ever deleted.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			cmd.SilenceUsage = true

			if len(args) == 0 && !all {
				return fmt.Errorf("name a plugin, or pass --all")
			}

			ctx, err := pluginContext()
			if err != nil {
				return err
			}

			lock, err := plugin.LoadLock(ctx.Root)
			if err != nil {
				return err
			}
			names := args
			if all {
				names = lock.Installed()
			}
			if len(names) == 0 {
				fmt.Println("  No plugins are installed.")
				fmt.Println()
				return nil
			}

			// Rewriting files is the kind of change you want to read in a
			// diff, exactly like an install.
			if !force && isDirtyGitTree(ctx.Root) {
				fmt.Println(color.YellowString("  ⚠ You have uncommitted changes."))
				fmt.Println("    Updating rewrites files the plugin owns; committing first")
				fmt.Println("    makes the change reviewable with `git diff`.")
				fmt.Println("    Re-run with --force to update anyway.")
				fmt.Println()
				return fmt.Errorf("working tree is dirty")
			}

			for _, name := range names {
				record, ok := lock.Find(name)
				if !ok {
					fmt.Printf("  %s %s is not installed\n", color.YellowString("⚠"), name)
					continue
				}

				// A built-in updates from this binary; anything else is
				// reloaded from wherever it was installed from, which is what
				// the lockfile's source is for. Before v3.641.0 nothing
				// recorded that, and the answer was a shrug (grit#344).
				p, cleanup, err := reloadInstalled(record, ref, from)
				if err != nil {
					cmd.SilenceUsage = true
					return err
				}

				// Where it is actually being read from, which with --ref is
				// not what the lockfile says: printing the recorded ref while
				// fetching a different one is the sort of line somebody
				// quotes back at you.
				if at := p.Source; at != nil && at.Kind != "" {
					fmt.Printf("  %s %s\n", color.New(color.Faint).Sprint("from"),
						color.New(color.Faint).Sprint(at.Describe()))
				}

				res, err := plugin.UpdateWith(ctx, p, plugin.UpdateOptions{Overwrite: overwrite})
				cleanup()
				if err != nil {
					return err
				}
				printUpdate(res)
				printMoved(p.Source, res)
			}
			fmt.Println()
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Update even with uncommitted changes")
	cmd.Flags().BoolVar(&all, "all", false, "Update every installed plugin")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "Take the plugin's version of every file, including ones you have edited")
	cmd.Flags().StringVar(&ref, "ref", "", "For a plugin installed from a repository: the branch or tag to update to")
	cmd.Flags().StringVar(&from, "from", "", "Update from this repository URL or directory instead of where the plugin was installed from")
	return cmd
}

// firstLine is the headline of a multi-line error, for a context that is a
// list: the rest of the message is guidance, and guidance repeated once per
// item stops being a list.
func firstLine(err error) string {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		return msg[:i]
	}
	return msg
}

// reloadInstalled reads an installed plugin again from wherever it came from.
//
// One writer, because there are two commands that update plugins and the
// second one is the one people actually run. `grit upgrade` had its own loop
// calling plugin.Get, so v3.641.0 taught `grit plugin update` where a
// repository plugin lives and left `grit upgrade` printing the refusal that
// grit#344 was filed on, over a project whose source it had just recorded.
func reloadInstalled(record *plugin.InstalledPlugin, ref, from string) (plugin.Plugin, func(), error) {
	source := record.Source
	if from != "" {
		resolved, err := plugin.SourceFor(from)
		if err != nil {
			return plugin.Plugin{}, func() {}, err
		}
		source = resolved
	}
	return plugin.Reload(record.Name, source, ref)
}

// printMoved names the commit an update moved to, when the source is a
// repository and the version string did not change.
//
// Without it a repository plugin that ships a fix without bumping its version
// reports "already up to date" over a set of files it just rewrote, which is
// the one line somebody reads to decide whether to look at the diff.
func printMoved(src *plugin.Source, res *plugin.UpdateResult) {
	// Blocked means nothing was written and the lockfile still names the old
	// commit, so printing a move under it would be a lie about the files on
	// disk.
	if src == nil || src.Kind != plugin.SourceRepo || res.ToCommit == "" || res.Blocked {
		return
	}
	short := func(c string) string {
		if len(c) > 8 {
			return c[:8]
		}
		return c
	}
	switch {
	case res.FromCommit == res.ToCommit:
		fmt.Printf("    %s\n", color.New(color.Faint).Sprintf("at %s, unchanged", short(res.ToCommit)))
	case res.FromCommit == "":
		fmt.Printf("    %s\n", color.New(color.Faint).Sprintf("now at %s", short(res.ToCommit)))
	default:
		fmt.Printf("    %s\n", color.New(color.Faint).Sprintf("%s to %s",
			short(res.FromCommit), short(res.ToCommit)))
	}
}

func printUpdate(res *plugin.UpdateResult) {
	version := res.To
	if res.From != res.To {
		version = res.From + " → " + res.To
	}
	if res.Blocked {
		fmt.Printf("  %s %s (%s): nothing was changed\n", color.YellowString("⚠"), res.Name, version)
		fmt.Println("    This project installed the plugin before Grit recorded what it wrote,")
		fmt.Println("    so an edit of yours and a change in the plugin look the same here. Doing")
		fmt.Println("    half of an update would leave a project that does not build, so none of")
		fmt.Println("    it was done. These are the files it cannot vouch for:")
		for _, f := range res.Unverified {
			fmt.Printf("      %s\n", f)
		}
		color.New(color.FgHiCyan).Printf("    grit plugin update %s --overwrite   # take the plugin's version, then read git diff\n", res.Name)
		return
	}
	if !res.Changed() && len(res.Edited) == 0 && len(res.Unverified) == 0 {
		fmt.Printf("  %s %s (%s) is already up to date\n", color.GreenString("✓"), res.Name, version)
		return
	}

	fmt.Printf("  %s %s (%s)\n", color.CyanString("→"), res.Name, version)
	for _, f := range res.Added {
		fmt.Printf("    %s %s (new)\n", color.GreenString("+"), f)
	}
	for _, f := range res.Replaced {
		fmt.Printf("    %s %s\n", color.GreenString("✓"), f)
	}
	for _, f := range res.Injected {
		fmt.Printf("    %s patched %s\n", color.GreenString("✓"), f)
	}
	for _, d := range res.Deps {
		fmt.Printf("    %s %s (run pnpm install)\n", color.GreenString("✓"), d)
	}
	if len(res.Edited) > 0 {
		fmt.Println(color.YellowString("    Left alone, because you have edited them since the plugin wrote them:"))
		for _, f := range res.Edited {
			fmt.Printf("      %s\n", f)
		}
	}
	if len(res.Unverified) > 0 {
		fmt.Println(color.YellowString("    Left alone, because this project was set up before plugin files were fingerprinted,"))
		fmt.Println(color.YellowString("    so an edit and an improvement look the same here. Compare with a fresh project:"))
		for _, f := range res.Unverified {
			fmt.Printf("      %s\n", f)
		}
	}
	if len(res.Edited)+len(res.Unverified) > 0 {
		cyan := color.New(color.FgHiCyan)
		cyan.Printf("    grit plugin update %s --overwrite   # take the plugin's version, then read git diff\n", res.Name)
		if len(res.Added) > 0 {
			fmt.Println("    A file left behind is often the one the new file needs, so if the build")
			fmt.Println("    breaks, that is what to look at first.")
		}
	}
	if len(res.Orphaned) > 0 {
		fmt.Println("    No longer part of the plugin, and kept in case you use them:")
		for _, f := range res.Orphaned {
			fmt.Printf("      %s\n", f)
		}
	}
}

// installMultitenantAt installs the multitenant plugin into a project that has
// just been scaffolded, for `grit new --multitenant` (grit#62).
//
// It goes through plugin.Install, the same call `grit plugin add multitenant`
// makes, so the flag and the command cannot produce different projects. The
// dirty-tree check that command makes is deliberately skipped: this project
// was created a second ago by the process doing the installing, so there is no
// work of anybody's to lose.
func installMultitenantAt(root string) error {
	p, err := plugin.Get("multitenant")
	if err != nil {
		return err
	}
	ctx, err := pluginContextAt(root)
	if err != nil {
		return err
	}
	record, err := plugin.Install(ctx, p)
	if err != nil {
		return err
	}
	fmt.Printf("  ✓ Multi-tenancy added (%d files, %d patches)\n",
		len(record.Files), len(record.Injections))
	fmt.Println("    Models are shared until you say otherwise: add tenant.Owned to")
	fmt.Println("    the ones that belong to an organization, or generate them with")
	fmt.Println("    --tenant-owned. The API resolves the active organization itself;")
	fmt.Println("    a client sends X-Organization-ID only to work in another one.")
	return nil
}
