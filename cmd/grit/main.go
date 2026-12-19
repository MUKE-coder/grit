package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/MUKE-coder/grit/v3/internal/accessgen"
	"github.com/MUKE-coder/grit/v3/internal/deploy"
	"github.com/MUKE-coder/grit/v3/internal/devlog"
	"github.com/MUKE-coder/grit/v3/internal/expose"
	"github.com/MUKE-coder/grit/v3/internal/generate"
	"github.com/MUKE-coder/grit/v3/internal/maintenance"
	"github.com/MUKE-coder/grit/v3/internal/manifest"
	"github.com/MUKE-coder/grit/v3/internal/plugin"
	"github.com/MUKE-coder/grit/v3/internal/project"
	"github.com/MUKE-coder/grit/v3/internal/prompt"
	"github.com/MUKE-coder/grit/v3/internal/routeparser"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
	"github.com/MUKE-coder/grit/v3/internal/selfupdate"
	"github.com/MUKE-coder/grit/v3/internal/ui"
)

var version = "3.641.1"

// usageError marks the errors where showing usage is the helpful thing: an
// unknown flag, a missing argument. Everything else is a runtime failure, and
// a flag table is noise in front of it.
type usageError struct {
	cmd string
	err error
}

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func main() {
	if err := rootCommand().Execute(); err != nil {
		// An empty message is a command that has already said everything it
		// has to say and only needs the exit code: `grit test` prints its own
		// report and then returns one of these rather than calling os.Exit,
		// which would skip the deferred cleanup of anything it started.
		if err.Error() != "" {
			fmt.Fprintln(os.Stderr, err)
		}
		var ue usageError
		if errors.As(err, &ue) {
			fmt.Fprintf(os.Stderr, "\nRun '%s --help' for usage.\n", ue.cmd)
		}
		os.Exit(1)
	}
}

// rootCommand builds the whole command tree.
//
// Separate from main so a test can walk it: the docs show hundreds of grit
// commands, and the only way to know they all still exist, with the flags the
// docs give them, is to ask the tree itself.
func rootCommand() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "grit",
		Short: "Grit: Describe your data. Get the whole app.",
		Long:  "Grit is a full-stack meta-framework that fuses Go (Gin + GORM) with Next.js (React + TypeScript).",
		// Cobra prints a failing RunE's error itself, and main prints it again
		// below, so every failed command reported the same message twice.
		// Silencing cobra's copy leaves exactly one, printed where the exit
		// code is decided.
		SilenceErrors: true,

		// And cobra prints the whole usage block ABOVE that error unless this
		// is set. It was set inside nine individual RunE bodies, which is too
		// late for anything that fails before reaching the line and for
		// everything raised anywhere else: the sentence worth reading landed
		// under twenty lines of flags. Set here it is inherited by every
		// subcommand, and a usage error still gets a pointer from main.
		SilenceUsage: true,
	}

	// A flag or argument error is the one case where usage genuinely helps.
	// Marked rather than printed, so main can put the pointer after the
	// message rather than the table before it.
	rootCmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return usageError{cmd: c.CommandPath(), err: err}
	})

	rootCmd.AddCommand(newCmd())
	rootCmd.AddCommand(setupCmd())
	rootCmd.AddCommand(pluginCmd())
	rootCmd.AddCommand(blueprintCmd())
	rootCmd.AddCommand(versionsCmd())
	rootCmd.AddCommand(skillsCmd())
	rootCmd.AddCommand(newDesktopCmd())
	rootCmd.AddCommand(desktopCmd())
	rootCmd.AddCommand(ownCmd())
	rootCmd.AddCommand(initCmd())
	rootCmd.AddCommand(generateCmd())
	rootCmd.AddCommand(removeCmd())
	rootCmd.AddCommand(addCmd())
	rootCmd.AddCommand(exposeCmd())
	rootCmd.AddCommand(startCmd())
	rootCmd.AddCommand(compileCmd())
	rootCmd.AddCommand(studioCmd())
	rootCmd.AddCommand(syncCmd())
	rootCmd.AddCommand(doctorCmd())
	rootCmd.AddCommand(explainCmd())
	rootCmd.AddCommand(scaleCmd())
	rootCmd.AddCommand(envCmd())
	rootCmd.AddCommand(migrateCmd())
	rootCmd.AddCommand(backupCmd())
	rootCmd.AddCommand(restoreCmd())
	rootCmd.AddCommand(packageCmd())
	rootCmd.AddCommand(seedCmd())
	rootCmd.AddCommand(upgradeCmd())
	rootCmd.AddCommand(updateCmd())
	rootCmd.AddCommand(testCmd())
	rootCmd.AddCommand(uiCmd())
	rootCmd.AddCommand(swapCmd())
	rootCmd.AddCommand(mcpCmd())
	rootCmd.AddCommand(docsCmd())
	rootCmd.AddCommand(logsCmd())
	rootCmd.AddCommand(versionCmd())
	rootCmd.AddCommand(routesCmd())
	rootCmd.AddCommand(downCmd())
	rootCmd.AddCommand(upCmd())
	rootCmd.AddCommand(deployCmd())
	rootCmd.AddCommand(portCmd())
	rootCmd.AddCommand(indexCmd())

	return rootCmd
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version of Grit CLI",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("grit version %s\n", version)
		},
	}
}

func initCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write CLAUDE.md / AGENTS.md framework convention docs to the project root",
		Long: `Write the framework's hard-rules documentation into CLAUDE.md and AGENTS.md
in the current directory. Both files get the same content: different LLM
tooling looks for different filenames.

Grit owns one marked section of each file and nothing outside it, so anything
you have written in them is kept and this is safe to re-run. A file with no
marked section yet gets the block appended below what is already there.

--force replaces the whole file, including everything you wrote.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			written, err := scaffold.WriteAgentsDoc(cwd, force)
			if err != nil {
				return err
			}
			if len(written) == 0 {
				fmt.Println("\n  CLAUDE.md and AGENTS.md already hold these conventions: nothing to do.")
				return nil
			}
			fmt.Println()
			for _, name := range written {
				fmt.Printf("  ✓ %s\n", name)
			}
			fmt.Printf("\n  ✅ Framework conventions written. Commit these so contributors\n")
			fmt.Printf("     (and AI assistants) get the rules right on first PR.\n\n")
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false,
		"Replace the whole file, including anything you wrote in it. Not needed to refresh the conventions: that is a merge")
	return cmd
}

func newCmd() *cobra.Command {
	// New architecture/frontend flags
	var archFlag, frontendFlag, style, theme, dbProvider, storageDriver string
	var inPlace, force, includeDesktop, withI18n, withMultitenant bool
	var saas, saasOrgs, saasBilling, noSaaS bool
	var noSaaSOrgs, noSaaSBilling bool
	var noInstall bool

	// Legacy flags (backward compatibility)
	var apiOnly, includeExpo, mobileOnly, full, adminOnly bool

	cmd := &cobra.Command{
		Use:   "new <project-name|.>",
		Short: "Create a new Grit project",
		Long:  "Scaffold a new Grit project. Interactive by default — select architecture and frontend.\nUse flags to skip prompts: grit new my-app --single --vite\nUse `grit new .` to scaffold in the current directory.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			projectArg := strings.TrimSpace(args[0])
			projectName := projectArg

			if filepath.Clean(projectArg) == "." {
				cwd, err := os.Getwd()
				if err != nil {
					return fmt.Errorf("getting current directory: %w", err)
				}
				projectName = filepath.Base(cwd)
				inPlace = true
			}

			if err := scaffold.ValidateProjectName(projectName); err != nil {
				if filepath.Clean(projectArg) == "." {
					return fmt.Errorf("invalid current directory name %q for project generation: %w", projectName, err)
				}
				return err
			}

			opts := scaffold.Options{
				ProjectName:    projectName,
				Style:          style,
				Theme:          theme,
				DBProvider:     dbProvider,
				StorageDriver:  storageDriver,
				InPlace:        inPlace,
				Force:          force,
				IncludeDesktop: includeDesktop,
				// The flags are the starting point. A prompt may change any of
				// the three below, and everything downstream reads opts, so
				// the answer cannot be recorded in grit.json while the
				// installs that act on it test something else.
				SaaS:              saas,
				SaaSOrganizations: saasOrgs,
				SaaSBilling:       saasBilling,
				Version:           version, // inject the current CLI version into scaffolded files
				// Legacy flags
				APIOnly:     apiOnly,
				AdminOnly:   adminOnly,
				IncludeExpo: includeExpo,
				MobileOnly:  mobileOnly,
				Full:        full,
			}

			// Running from a folder that already has the project's name
			// scaffolds into it rather than nesting a second one inside it.
			//
			// The local is what changes, and opts follows it. Setting only
			// opts.InPlace left every step AFTER the scaffold computing its
			// own root from the stale local: the access table was generated
			// against a directory that did not exist, which returns "nothing
			// found" without an error, so the project shipped without
			// internal/access/registry.go and did not compile. Frontend
			// dependencies were installed into the same missing directory.
			if !inPlace {
				cwd, err := os.Getwd()
				if err == nil && filepath.Base(cwd) == projectName {
					inPlace = true
				}
			}
			opts.InPlace = inPlace

			// Map architecture shorthand flags
			switch archFlag {
			case "single":
				opts.Architecture = scaffold.ArchSingle
			case "double":
				opts.Architecture = scaffold.ArchDouble
			case "triple":
				opts.Architecture = scaffold.ArchTriple
			case "api":
				opts.Architecture = scaffold.ArchAPI
			case "mobile":
				opts.Architecture = scaffold.ArchMobile
			case "":
				// Will be set by legacy flags or interactive prompt
			default:
				return fmt.Errorf("invalid architecture %q: must be single, double, triple, api, or mobile", archFlag)
			}

			// Map frontend shorthand flags
			switch frontendFlag {
			case "next":
				opts.Frontend = scaffold.FrontendNext
			case "vite", "tanstack":
				opts.Frontend = scaffold.FrontendTanStack
			case "":
				// Will be set by interactive prompt or default
			default:
				return fmt.Errorf("invalid frontend %q: must be next, vite, or tanstack", frontendFlag)
			}

			// Opposite answers to one question. Taking the last one on the
			// line would be guessing at which they meant.
			if saasOrgs && noSaaSOrgs {
				cmd.SilenceUsage = true
				return fmt.Errorf("--saas-organizations and --no-saas-organizations answer the same question both ways: pass one")
			}
			if saasBilling && noSaaSBilling {
				cmd.SilenceUsage = true
				return fmt.Errorf("--saas-billing and --no-saas-billing answer the same question both ways: pass one")
			}

			// Show interactive selector only when the user did not provide any
			// architecture/frontend shortcuts or explicit long-form flags.
			// We check the resolved flag values directly (set by PreRunE) rather
			// than cmd.Flags().Changed(), which is more reliable across flag sources.
			anyFlagSet := archFlag != "" || frontendFlag != "" ||
				apiOnly || mobileOnly || full || includeExpo || adminOnly

			// --admin is the single shape with no public site, so it decides
			// the architecture rather than modifying whatever --api asked for.
			// Written as `--api --admin` because that is how it reads: the
			// API, plus an admin, and nothing else (grit#89).
			if adminOnly {
				opts.Architecture = scaffold.ArchSingle
				opts.APIOnly = false
				apiOnly = false
				if opts.Frontend == "" {
					opts.Frontend = scaffold.FrontendTanStack
				}
				if opts.Frontend != scaffold.FrontendTanStack {
					cmd.SilenceUsage = true
					return fmt.Errorf(
						"--admin builds the Vite admin into one binary, so it cannot be combined with --next.\n" +
							"Drop --next, or use --triple for a separate Next admin alongside a web app")
				}
			}

			// The wizard runs when no shape flag answered the question, and
			// only when somebody is there to answer it. Without the second
			// half, `grit new myapp` in a script, a Dockerfile or a CI step
			// printed a menu into a log and waited for a keypress until the
			// job timed out. The flag that gives the same shape without a
			// question is --triple, and the default is the same one Enter
			// takes, so saying which shape was assumed is the whole of what
			// the reader needs (the shape of grit#316, in the command that
			// starts every project).
			switch {
			case anyFlagSet:
			case !interactiveTerminal():
				fmt.Println(ui.Note(
					"No terminal to ask on, so taking the recommended stack: "+
						prompt.Recommended.Architecture+" + "+prompt.Recommended.Frontend+".",
					"Pass --triple, --double, --single, --api or --mobile to choose.",
				))
				fmt.Println()
			default:
				printLogo()
				// One line before the first question, because a newcomer
				// facing six architectures has no basis for choosing and the
				// way out is Enter (grit#240).
				fmt.Println(prompt.Hint())
				fmt.Println()
				// Keep empty values so the prompt can collect architecture/frontend.
				opts.Architecture = ""
				opts.Frontend = ""
				if err := prompt.RunNewProjectPrompt(&opts); err != nil {
					return err
				}
			}

			// Final normalization (sets defaults for anything still empty)
			opts.Normalize()

			// The product question, for the project whose stack came from
			// flags.
			//
			// The picker above is all-or-nothing on purpose: one shape flag
			// means somebody has decided, and five more lists would be in
			// their way. That reasoning covers the stack and does not cover
			// this, so `grit new my-app --triple` answered "no customers" on
			// their behalf and recorded it in grit.json.
			//
			// Nothing is asked twice: the picker already asked, and a flag is
			// an answer.
			//
			// A question is answered by EITHER flag. --saas-billing says yes
			// and --no-saas-billing says no, and both of them mean nobody
			// needs to be asked. Until v3.621.0 only the yes existed, so a
			// script that wanted organizations and no Stripe had nothing to
			// type, and the command stopped on a question nobody could
			// answer (grit#316).
			if anyFlagSet {
				if noSaaSOrgs {
					opts.SaaSOrganizations = false
				}
				if noSaaSBilling {
					opts.SaaSBilling = false
				}
				given := prompt.SaaSQuestions{
					App:           cmd.Flags().Changed("saas"),
					Organizations: cmd.Flags().Changed("saas-organizations") || noSaaSOrgs,
					Billing:       cmd.Flags().Changed("saas-billing") || noSaaSBilling,
				}
				if err := askAboutCustomers(&opts, given, noSaaS); err != nil {
					return err
				}
			}

			if err := opts.ValidateDBProvider(); err != nil {
				return err
			}
			if err := opts.ValidateStorageDriver(); err != nil {
				return err
			}
			if err := opts.ValidateStyle(); err != nil {
				return err
			}

			if err := opts.ValidateTheme(); err != nil {
				return err
			}

			// --desktop is incompatible with --single (single apps already bundle their own SPA).
			if opts.IncludeDesktop && opts.Architecture == scaffold.ArchSingle {
				return fmt.Errorf("--desktop is not supported with --single architecture (single apps already bundle their own frontend)")
			}

			printLogo()

			// The shape goes in the result line at the end, beside the timing.
			// Repeating it here as "Architecture: triple | Frontend: next" told
			// somebody what they had chosen a second earlier.
			started := time.Now()

			if err := scaffold.Run(opts); err != nil {
				color.Red("\n  Error: %v\n", err)
				return err
			}

			// The blog example comes out the same way, by running the removal
			// `grit remove resource Blog` runs.
			//
			// Thirty-eight writers put a blog file somewhere, and the blog is
			// also injections: the sync registry, the nav menu, the seeder
			// call, the authz catalog, the WAF exclusion. One code path knows
			// all of it and is exercised by everybody. A second list of blog
			// paths inside the scaffolder would be a second list to keep in
			// step, and the half that drifts is always the one nobody runs
			// (grit#89).
			if adminOnly {
				root := projectName
				if inPlace {
					root = "."
				}
				abs, err := filepath.Abs(root)
				if err != nil {
					abs = root
				}
				if err := generate.RemoveResourceAt(abs, "Blog"); err != nil {
					// Not fatal: the project is scaffolded and usable, and a
					// blog nobody asked for is a smaller problem than a failed
					// `grit new`. Said out loud so it can be finished by hand.
					color.Yellow("\n  ⚠ The blog example could not be removed: %v", err)
					color.New(color.FgHiBlack).Printf("    Run `grit remove resource Blog --force` in %s\n", root)
				}
			}

			// i18n is layered on afterwards by the same function `grit add i18n`
			// calls, rather than by a second set of conditional templates. One
			// implementation means the flag and the command cannot drift, and a
			// project that does not ask for it carries none of it.
			if withI18n {
				root := projectName
				if inPlace {
					root = "."
				}
				res, err := scaffold.AddI18n(root, false)
				if err != nil {
					color.Red("\n  Error adding i18n: %v\n", err)
					return err
				}
				fmt.Printf("  ✓ Internationalisation added (%d files, %d wirings)\n",
					len(res.Written), len(res.Wired))
			}

			// --saas, in three steps that have to happen in this order.
			//
			// Every piece is a command that already exists and is already
			// tested: --saas is the question, not a second implementation.
			//
			// The customer area comes first, and that is not a preference.
			// The organization screen and the billing screen are pages inside
			// app/(app), and each plugin decides where to put its page by
			// looking for that directory. Installed the other way round, both
			// land outside the shell: no sidebar, no header, and no link from
			// anywhere, which is where the organization screen has been since
			// the customer area was added.
			saasRoot := projectName
			if inPlace {
				saasRoot = "."
			}
			if opts.SaaS {
				if err := installCustomerArea(saasRoot, opts); err != nil {
					color.Red("\n  Error adding the customer area: %v\n", err)
					return err
				}
			}

			// Multi-tenancy, by the same route `grit plugin add multitenant`
			// takes. Before the access table is read, so the organization
			// routes are in it on a brand new project (grit#62).
			//
			// --saas asks the same question its own way, and either answer
			// arrives here: one install, not two that can drift.
			if withMultitenant || opts.SaaSOrganizations {
				if err := installMultitenantAt(saasRoot); err != nil {
					color.Red("\n  Error adding multi-tenancy: %v\n", err)
					return err
				}
			}

			// And what a customer pays with, last, so its screen lands inside
			// the area and beside the organization it belongs to.
			if opts.SaaS && opts.SaaSBilling {
				if err := installPluginAt(saasRoot, "stripe"); err != nil {
					color.Red("\n  Error adding billing: %v\n", err)
					return err
				}
			}

			projectRoot := projectName
			if inPlace {
				projectRoot = "."
			}

			// Frontend dependencies, so the thing handed back is a project
			// that runs rather than one that needs a command first.
			//
			// After the plugins and not before them: --saas installs two, and
			// each adds packages to a package.json. Installed any earlier,
			// the Stripe packages would be the ones missing, which is the
			// half nobody notices until the billing page is blank.
			depsInstalled := false
			if opts.ShouldIncludeFrontend() {
				if noInstall {
					fmt.Println()
					fmt.Println(ui.WarningLine("Dependencies skipped",
						"--no-install: run pnpm install before grit start"))
				} else {
					depsInstalled = installFrontendDeps(cmd.Context(), projectRoot)
				}
			}

			// The access table is read out of the route files, which exist only
			// now that the scaffold is on disk. Without this the routes screen
			// has no access column on a brand new project, which is the first
			// place anyone would look at it.
			res, err := accessgen.Generate(projectRoot)
			switch {
			case err != nil:
				color.Yellow("  ! the access table could not be written: %v\n", err)
				color.Yellow("    the project is fine; `grit doctor` has the detail\n")
			case res.Path == "":
				// Generate answers "nothing found" without an error for a project
				// with no Go API, which is a real shape. Said out loud because for
				// every other shape it means the root is wrong and the project will
				// not compile: internal/access refers to a table only registry.go
				// declares.
				color.Yellow("  ! no route file was found under %q, so the access table was not written\n", projectRoot)
				color.Yellow("    run `grit routes --write` inside the project\n")
			}

			printSuccess(projectName, opts, time.Since(started), depsInstalled)
			return nil
		},
	}

	// New flags
	cmd.Flags().StringVar(&archFlag, "arch", "", "Architecture: single, double, triple, api, mobile")
	cmd.Flags().StringVar(&frontendFlag, "frontend", "", "Frontend framework: next, vite (tanstack)")
	cmd.Flags().StringVar(&style, "style", "", "Admin panel style variant (default, modern, minimal, glass)")
	cmd.Flags().StringVar(&dbProvider, "db", "", "Database engine: postgres (default), mysql, sqlite, memory. Writes DB_PROVIDER in .env; sqlite and memory need no database server at all")
	cmd.Flags().StringVar(&storageDriver, "storage", "", "Where uploads go: minio (default), local, s3, r2, b2. Writes STORAGE_DRIVER in .env; local keeps files in a folder and needs no Docker and no bucket")
	cmd.Flags().StringVar(&theme, "theme", "", "Full theme: aurola (default), atlas, aurora, pulse, coral, amber, sky, mono, emerald. Controls the sign-in layout, dashboard, fonts and brand colours. Can also be overridden at runtime via THEME=<name> in .env.")

	// Shorthand architecture flags
	cmd.Flags().BoolVar(&apiOnly, "api", false, "Shorthand for --arch=api")
	cmd.Flags().BoolVar(&adminOnly, "admin", false,
		"The API and the admin in one binary, with no customer-facing site: the admin is served at /, and the blog example is left out. Use with --api, as: grit new my-app --api --admin")
	cmd.Flags().BoolVar(&mobileOnly, "mobile", false, "Shorthand for --arch=mobile")
	// Not "triple with docs" — scaffold.go turns Full on for Expo (IncludeExpo),
	// Wails (IncludeDesktop) AND the docs site, so it is every target at once.
	// The old string undersold it by two whole apps.
	cmd.Flags().BoolVar(&full, "full", false, "Everything: API + web + admin + desktop + Expo + docs site")
	cmd.Flags().BoolVar(&includeExpo, "expo", false, "Include Expo mobile app")
	cmd.Flags().BoolVar(&includeDesktop, "desktop", false, "Include a Wails desktop app that shares the monorepo API")
	cmd.Flags().BoolVar(&withI18n, "i18n", false, "Add internationalisation (next-intl, translated API messages, en/es/fr/sw)")
	cmd.Flags().BoolVar(&saas, "saas", false,
		"The app has customers, not only operators: adds the signed-in customer area "+
			"(apps/web/app/(app), sign-in, guards), records saas in grit.json so a resource "+
			"generated with --owned-by gets a customer screen as well as an admin one, and asks "+
			"whether you need organizations and billing")
	cmd.Flags().BoolVar(&noSaaS, "no-saas", false,
		"Operators only: skip the question about customers, for a script that wants no customer area")
	cmd.Flags().BoolVar(&noInstall, "no-install", false,
		"Do not run pnpm install after scaffolding")
	cmd.Flags().BoolVar(&saasOrgs, "saas-organizations", false,
		"With --saas: customers belong to organizations. Installs the multitenant plugin "+
			"and skips the question")
	cmd.Flags().BoolVar(&saasBilling, "saas-billing", false,
		"With --saas: you charge them. Installs the stripe plugin and skips the question")
	cmd.Flags().BoolVar(&noSaaSOrgs, "no-saas-organizations", false,
		"With --saas: customers do not belong to organizations. Skips the question, for a "+
			"script that wants no multitenant plugin")
	cmd.Flags().BoolVar(&noSaaSBilling, "no-saas-billing", false,
		"With --saas: you do not charge them here. Skips the question, for a script that "+
			"bills some other way than the stripe plugin")
	cmd.Flags().BoolVar(&withMultitenant, "multitenant", false,
		"Add multi-tenancy: organizations, memberships, per-organization roles, "+
			"and query scoping for the models you mark tenant.Owned. The same as "+
			"running grit plugin add multitenant afterwards")

	// Shorthand frontend flags
	cmd.Flags().Bool("vite", false, "Shorthand for --frontend=vite (TanStack Router)")
	cmd.Flags().Bool("next", false, "Shorthand for --frontend=next (Next.js)")

	// Handle shorthand frontend flags
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if v, _ := cmd.Flags().GetBool("vite"); v {
			frontendFlag = "vite"
		}
		if v, _ := cmd.Flags().GetBool("next"); v {
			frontendFlag = "next"
		}
		// Shorthand single/double/triple
		if v, _ := cmd.Flags().GetBool("single"); v {
			archFlag = "single"
		}
		if v, _ := cmd.Flags().GetBool("double"); v {
			archFlag = "double"
		}
		if v, _ := cmd.Flags().GetBool("triple"); v {
			archFlag = "triple"
		}
		return nil
	}

	// Shorthand architecture flags
	cmd.Flags().Bool("single", false, "Shorthand for --arch=single: one folder, the frontend at its root and the Go module in api/, no Turborepo. Defaults to a Vite SPA the binary embeds, with the admin panel inside it at /admin, so the API and the admin ship as one file; add --next for a Next.js frontend, which runs as its own process")
	cmd.Flags().Bool("double", false, "Shorthand for --arch=double: the Go API and one frontend, with the admin as a route group inside it")
	cmd.Flags().Bool("triple", false, "Shorthand for --arch=triple: the Go API, a customer-facing frontend and a separate admin, in one pnpm monorepo")
	cmd.Flags().BoolVar(&inPlace, "here", false,
		"Scaffold into the current directory instead of creating a new folder. It still "+
			"takes the project name as an argument, which is how to scaffold inside a folder "+
			"whose own name is not a legal project name: grit new myapp --here, inside RENANT/. "+
			"Passing a bare dot instead takes the name FROM the directory and refuses an uppercase one")
	cmd.Flags().BoolVar(&force, "force", false, "Allow scaffolding into a non-empty directory (use with --here)")

	return cmd
}

func generateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "generate",
		Short:   "Generate code for your Grit project",
		Aliases: []string{"g"},
	}

	cmd.AddCommand(generateResourceCmd())
	cmd.AddCommand(generateSequenceCmd())
	cmd.AddCommand(generateSeederCmd())
	cmd.AddCommand(generatePerfCmd())
	cmd.AddCommand(generateFieldCmd())
	cmd.AddCommand(generateJobCmd())
	cmd.AddCommand(generateMailCmd())
	cmd.AddCommand(generateWorkflowCmd())
	cmd.AddCommand(generateMigrationCmd())

	return cmd
}

func generateMigrationCmd() *cobra.Command {
	var index string
	var unique bool
	var indexName string

	cmd := &cobra.Command{
		Use:     "migration <name>",
		Aliases: []string{"migrations"},
		Short:   "Generate a versioned SQL pair, for what AutoMigrate cannot do",
		Long: `Generate an up/down SQL pair in apps/api/migrations/.

Grit migrates with GORM AutoMigrate, which is additive: it adds tables,
columns, indexes and constraints and takes nothing away. That is the right
default, and it means the history can compute a rollback instead of asking you
to write one.

It does not rename a column, change a type, backfill data, drop anything, or
add an index to a table too large to lock. Those go here, in a file that does
it and a file that undoes it. "grit migrate" runs AutoMigrate first and then
every pending pair, in version order.

The index case is the one that bites in production. A plain CREATE INDEX takes
a write lock, so adding one to a large busy table is an outage rather than a
migration. --index writes CONCURRENTLY and the -- grit:no-transaction marker
Postgres requires with it, which is the detail that is easy to get wrong by
hand.

Examples:
  grit generate migration rename_company_to_organisation
  grit generate migration backfill_order_totals
  grit generate migration add_order_customer_index --index orders:customer_id
  grit generate migration one_active_email --index users:email,active --unique`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			printLogo()
			return generate.GenerateMigration(generate.MigrationOptions{
				Name:      args[0],
				Index:     index,
				Unique:    unique,
				IndexName: indexName,
			})
		},
	}

	cmd.Flags().StringVar(&index, "index", "", "Pre-fill both files with an index build and its drop: table:column or table:col_a,col_b")
	cmd.Flags().BoolVar(&unique, "unique", false, "With --index: make it a unique index")
	cmd.Flags().StringVar(&indexName, "index-name", "", "With --index: override the derived idx_<table>_<columns>")

	return cmd
}

func generateWorkflowCmd() *cobra.Command {
	var steps string

	cmd := &cobra.Command{
		Use:   "workflow <Name>",
		Short: "Generate a saga: steps that have to either all finish or be undone",
		Long: `Generate a multi-step process that crosses systems.

A database transaction is the right tool when every write is in one database. It
is no help when the steps are in four places: charge a card, reserve stock, book
a courier, send the receipt. The card does not roll back when the courier
refuses, and the process holding all of that in its head is exactly the thing
that crashes.

A saga is the answer. Each step gets a Do and an Undo. The steps run in order,
and when one fails for good the completed ones are undone newest first. Where the
run got to is a row, so a process that dies between the charge and the
reservation resumes rather than leaving a customer charged for nothing.

Writes internal/sagas/<name>.go with the steps stubbed out, and registers it.
Each stub returns an error until you write it, so a half-built saga fails loudly
instead of reporting success and doing nothing.

Examples:
  grit generate workflow Checkout --steps "charge,reserve_stock,book_courier"
  grit generate workflow Onboarding --steps "create_account,provision,welcome_email"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			cmd.SilenceUsage = true
			return generate.GenerateWorkflow(generate.WorkflowOptions{Name: args[0], Steps: steps})
		},
	}

	cmd.Flags().StringVar(&steps, "steps", "",
		"The step names in order, comma separated (e.g. \"charge,reserve_stock,book_courier\")")

	return cmd
}

func generateMailCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mail <Name>",
		Short: "Generate an email template with typed data and Send and Queue helpers",
		Long: `Generate an email and register it for the admin's Mail Preview.

Writes internal/mail/templates/<name>.go with a typed data struct, an
html/template body inside the shared mail layout, a plain-text alternative,
and Render<Name>, Send<Name> and Queue<Name> helpers.

Examples:
  grit generate mail OrderShipped
  grit generate mail WeeklyDigest`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			cmd.SilenceUsage = true
			return generate.GenerateMail(generate.MailOptions{Name: args[0]})
		},
	}
}

func generateSeederCmd() *cobra.Command {
	var faker bool
	var count int

	cmd := &cobra.Command{
		Use:   "seeder <Resource> [Resource2 ...]",
		Short: "Generate a database seeder for one or more existing resources",
		Long: `Generate a seeder file (internal/database/<name>_seeder.go) for an
already-generated resource, with one example record you can edit. The seeder is
registered in seed.go and runs with "grit seed" (and on migrate).

Pass --faker to fill many rows with gofakeit instead of a single example.

Examples:
  grit generate seeder Customer
  grit generate seeder Customer Order Product
  grit generate seeder Customer --faker --count 50`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			for _, name := range args {
				def, err := generate.DefinitionFromModel(name)
				if err != nil {
					return err
				}
				gen, err := generate.NewGenerator(def)
				if err != nil {
					return err
				}
				if err := gen.WriteSeeder(generate.SeederOptions{Faker: faker, Count: count}); err != nil {
					return err
				}
			}
			fmt.Println()
			color.New(color.FgGreen).Println("  Seeder(s) created. Run 'grit seed' to populate the database.")
			return nil
		},
	}

	cmd.Flags().BoolVar(&faker, "faker", false, "Fill many rows with gofakeit instead of one example record")
	cmd.Flags().IntVar(&count, "count", 10, "Number of rows for the faker seeder")

	return cmd
}

func generatePerfCmd() *cobra.Command {
	var resource string
	var vus int
	var duration string
	var target string

	cmd := &cobra.Command{
		Use:   "perf",
		Short: "Generate a k6 load test for this API",
		Long: `Generate a k6 load test (perf/load.js) plus a runbook (perf/README.md).

The script follows Grit's API conventions: it registers and logs in a user in
setup() to get a bearer token, then every virtual user hits the health check,
the authenticated profile read, and — with --resource — that resource's list
endpoint. Thresholds (p95 < 500ms, error rate < 1%) fail the run on a
regression, so it works as a CI gate as well as an ad-hoc benchmark.

Examples:
  grit generate perf
  grit generate perf --resource Blog --vus 50 --duration 1m
  grit generate perf --target https://staging.example.com`,
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			if err := generate.GeneratePerf(generate.PerfOptions{
				Resource: resource,
				VUs:      vus,
				Duration: duration,
				BaseURL:  target,
			}); err != nil {
				return err
			}

			fmt.Println()
			color.New(color.FgGreen).Println("  ✓ perf/load.js")
			color.New(color.FgGreen).Println("  ✓ perf/pulse.js")
			color.New(color.FgGreen).Println("  ✓ perf/README.md")
			fmt.Println()
			// Sourcing .env is what gets the run recorded, and it is the step
			// people skip, so it is in the command rather than only the runbook.
			color.New(color.FgHiBlack).Println("  Run it:  set -a; source .env; set +a && k6 run perf/load.js")
			color.New(color.FgHiBlack).Println("  The run records itself in Pulse: before/after traffic per route,")
			color.New(color.FgHiBlack).Println("  queries and N+1 findings per window, and a CPU profile of the run.")
			return nil
		},
	}

	cmd.Flags().StringVar(&resource, "resource", "", "Also load-test this resource's list endpoint (e.g. Blog)")
	cmd.Flags().IntVar(&vus, "vus", 20, "Peak number of virtual users")
	cmd.Flags().StringVar(&duration, "duration", "30s", "How long to hold at peak (e.g. 30s, 2m)")
	// Empty rather than a hardcoded localhost:8080: unset, the generator reads
	// the project's own APP_URL from .env. A project on any other port used to
	// get a load test that could not connect to it.
	cmd.Flags().StringVar(&target, "target", "", "Default base URL (defaults to this project's APP_URL; override at run time with BASE_URL)")

	return cmd
}

func generateFieldCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "field <Resource> <name:type[:options]>",
		Short: "Add a field (column) to an existing resource",
		Long: `Add one field to an already-generated resource, in place. It injects the
column into the Go model, the create/update Zod schemas, the TypeScript type,
and the admin form + table. The database column is added by GORM on the next
"grit migrate" (the model is the source of truth), so no migration file is
written.

Supports scalar, select, and toggle types. For relationship, file, slug, or
array fields, regenerate the resource instead.

A column your own code fills takes the server_set modifier, and then it is a
column rather than a question: closed_at:datetime:server_set gets the model
field, the entity schema, the TypeScript type and a sortable table column, and
is left out of the create and update schemas, the admin form, the handler and
the writable whitelist, so no request can set it.

A spec with a | in it must be quoted, or the shell reads it as a pipe and the
field arrives with one option and no error. The readable form avoids the
question: status:select[draft, sent, paid].

Examples:
  grit g field Invoice "status:select:draft=Draft|sent=Sent|paid=Paid"
  grit g field Invoice "status:select[draft, sent, paid]"
  grit g field Invoice notes:text
  grit g field Invoice paid:toggle
  grit g field Invoice settled_at:datetime:server_set

A field the resource already has is refused: changing a column's type or its
options is a migration, not a generator run.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			// Record what it writes. Without this every file this command
			// touches read as hand-edited afterwards, so `grit upgrade`
			// stopped maintaining the whole resource after one `grit g field`:
			// the supported way to add a column quietly opted the resource out
			// of framework fixes.
			if root, err := scaffold.FindProjectRoot(); err == nil {
				if release, startErr := manifest.Start(root, scaffold.DefaultVersion,
					"resource:"+args[0]); startErr == nil {
					defer func() {
						if saveErr := release(); saveErr != nil {
							fmt.Printf("  ⚠ could not record what the field change wrote: %v\n", saveErr)
						}
					}()
				}
			}
			if err := generate.AddField(args[0], args[1]); err != nil {
				return err
			}
			fmt.Println()
			green := color.New(color.FgGreen)
			green.Printf("  Field added to %s.\n", args[0])
			color.New(color.FgHiBlack).Println("  Run 'grit migrate' to add the database column.")
			return nil
		},
	}
	return cmd
}

func generateSequenceCmd() *cobra.Command {
	var prefix string
	var reset string
	var width int

	cmd := &cobra.Command{
		Use:   "sequence <Name>",
		Short: "Generate a sequential numbering helper (e.g. INV-202605-0001)",
		Long: `Generate atomic sequential numbers for a resource.

The first invocation in a project creates internal/sequence/ — a generic
counter package backed by a database row. Every invocation also writes a
typed convenience wrapper at internal/services/<name>_sequence.go so
handlers call services.Next<Name>Number(db, t) without knowing the
prefix/reset/width.

Examples:
  grit generate sequence Invoice
  grit generate sequence Invoice --prefix INV --reset monthly --width 4
  grit generate sequence Order --prefix ORD --reset yearly --width 6
  grit generate sequence Receipt --reset never`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			return generate.GenerateSequence(generate.SequenceOptions{
				Name:   args[0],
				Prefix: prefix,
				Reset:  reset,
				Width:  width,
			})
		},
	}

	cmd.Flags().StringVar(&prefix, "prefix", "", "Alphabetic prefix (default: first 3 chars of name uppercased)")
	cmd.Flags().StringVar(&reset, "reset", "monthly", "When the counter resets: monthly, yearly, never")
	cmd.Flags().IntVar(&width, "width", 4, "Zero-padded width of the numeric portion")

	return cmd
}

func generateJobCmd() *cobra.Command {
	var cronSpec string

	cmd := &cobra.Command{
		Use:   "job <Name>",
		Short: "Generate a background job, optionally run on a cron schedule",
		Long: `Generate a background job and register it with the worker.

Writes internal/jobs/<name>.go with the task type, a payload struct, a typed
Enqueue<Name> method and the handler you fill in, and registers the handler
with the worker. With --cron it is also scheduled, and listed on the admin's
Cron page.

Examples:
  grit generate job ReconcileLedger
  grit generate job ReconcileLedger --cron "30 23 * * *"
  grit generate job SyncRates --cron "@every 15m"
  grit generate job WeeklyDigest --cron @weekly`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			cmd.SilenceUsage = true
			return generate.GenerateJob(generate.JobOptions{Name: args[0], Cron: cronSpec})
		},
	}

	cmd.Flags().StringVar(&cronSpec, "cron", "", `Also run it on a schedule: five fields like "30 23 * * *", or @daily, @hourly, "@every 15m"`)
	return cmd
}

func removeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "remove",
		Short:   "Remove components from your Grit project",
		Aliases: []string{"rm"},
	}

	cmd.AddCommand(removeResourceCmd())
	cmd.AddCommand(removeRoleCmd())

	return cmd
}

func removeRoleCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "role <ROLE_NAME>",
		Short: "Remove a role from the project",
		Long: `Take a role out of every file ` + "`grit add role`" + ` puts it in: the Go
constant, the Zod enum, the TypeScript union, the shared constants, and the
admin's badge, filter and form option.

ADMIN and USER cannot be removed. The framework's own code names them: the
seeder creates an ADMIN, every generated route guard asks for one, and
registration assigns USER. A project without them compiles and cannot sign
anybody in.

It stops if any of your own code still names the role, because a guard asking
for a role that no longer exists asks for something nothing can be. --force
removes the declarations anyway.

It reads files and never your database, so it cannot tell you whether any
account still holds the role. It prints the query. An account left on a removed
role cannot sign in: the API refuses a role it cannot resolve.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			cHeading.Printf("\n  Removing role: %s\n\n", strings.ToUpper(args[0]))
			cmd.SilenceUsage = true
			return scaffold.RemoveRole(args[0], force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false,
		"Remove the declarations even though your own code still names the role")
	return cmd
}

func removeResourceCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "resource <Name>",
		Short: "Remove a previously generated resource",
		Long:  "Delete generated files and reverse all marker-based injections for a resource.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			if !force {
				fmt.Printf("\n  ⚠ This will remove all files and injections for resource %q.\n", args[0])
				if !generate.ConfirmRemoval() {
					fmt.Println("\n  Cancelled.")
					return nil
				}
			}

			return generate.RemoveResource(args[0])
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")

	return cmd
}

func addCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add components to your Grit project",
	}

	cmd.AddCommand(addRoleCmd())
	cmd.AddCommand(addWebAuthCmd())
	cmd.AddCommand(addI18nCmd())
	cmd.AddCommand(addOfflineCmd())
	cmd.AddCommand(addVariantsCmd())
	cmd.AddCommand(addScoutCmd())
	cmd.AddCommand(addExpoCmd())
	cmd.AddCommand(addDesktopCmd())

	return cmd
}

// addExpoCmd and addDesktopCmd close the gap grit#125 was reported through:
// there was no way to add either app to a project that already existed, so
// the way in was to scaffold a second project and copy the directory across.
// A copied-in app has no manifest records, and until v3.444.0 the next upgrade
// treated every file in it as Grit's and unedited.
func addExpoCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "expo",
		Short: "Add the Expo mobile app to an existing project",
		Long: "Writes apps/expo with the same files `grit new --expo` writes, sets\n" +
			"expo: true in grit.json so `grit upgrade` maintains it, and rewires\n" +
			"pnpm-workspace.yaml, the root package.json and grit.config.ts.\n\n" +
			"Every file is recorded in the manifest as it is written, which is\n" +
			"the reason to use this rather than copying apps/expo from another\n" +
			"project. With records, a later upgrade can tell your edits from the\n" +
			"template and leaves them alone, and a screen you delete stays\n" +
			"deleted. Without them, the first upgrade after a copy writes your\n" +
			"deleted screens back (grit#125).",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			cHeading.Println("\n  Adding the Expo app")
			return scaffold.AddExpo(root, force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Write over an apps/expo that is already there")
	return cmd
}

func addDesktopCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "desktop",
		Short: "Add the Wails desktop app to an existing project",
		Long: "Writes apps/desktop with the same files `grit new --desktop`\n" +
			"writes, sets desktop: true in grit.json so `grit upgrade`\n" +
			"maintains it, and rewires pnpm-workspace.yaml, the root\n" +
			"package.json and grit.config.ts.\n\n" +
			"Recorded in the manifest as it is written, for the same reason as\n" +
			"`grit add expo`: a directory copied in from another project has no\n" +
			"provenance, and an upgrade cannot then tell your work from the\n" +
			"template.\n\n" +
			"Building it needs the Wails CLI:\n" +
			"  go install github.com/wailsapp/wails/v2/cmd/wails@latest",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			cHeading.Println("\n  Adding the desktop app")
			return scaffold.AddDesktop(root, force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Write over an apps/desktop that is already there")
	return cmd
}

func addWebAuthCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "web-auth",
		Short: "Add the customer-facing auth surface to apps/web/",
		Long: "Writes the whole signed-in customer surface, which is a good deal\n" +
			"more than the two helpers this used to describe:\n\n" +
			"  the pages        login (with the 2FA code step), register,\n" +
			"                   forgot and reset password, the OAuth callback\n" +
			"  the (app) group  its layout, the account overview and profile\n" +
			"  the chrome       the auth shells, social buttons, UserMenu, and\n" +
			"                   a navbar that replaces the plain one\n" +
			"  the guards       proxy.ts (SSR cookie redirect) and\n" +
			"                   ProtectedWebRoute.tsx (client guard)\n" +
			"  the helpers      auth hooks, password rules, strength meter\n\n" +
			"About thirty files. Running it on a project that already has its\n" +
			"own navbar or account pages is a bigger decision than adding two\n" +
			"helpers, which is why this now says so.\n\n" +
			"Existing files are left alone unless --force is passed, except one\n" +
			"that is byte-for-byte a file this command wrote.\n\n" +
			"After running, declare which paths are protected in proxy.ts\n" +
			"by editing the matcher, or wrap a page with <ProtectedWebRoute>.\n" +
			"For social sign-in, point OAUTH_FRONTEND_URL at the web app: it\n" +
			"defaults to the admin, so a web OAuth flow lands there instead.",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			cHeading.Println("\n  Adding web-auth helpers to apps/web/")

			return scaffold.AddWebAuth(root, force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite proxy.ts / ProtectedWebRoute.tsx if they already exist")
	return cmd
}

func addRoleCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "role <ROLE_NAME>",
		Short: "Add a new role to the project",
		Long:  "Adds a new role constant to Go models, TypeScript types, Zod schemas, constants, and admin resource definitions.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			cHeading.Printf("\n  Adding role: %s\n\n", strings.ToUpper(args[0]))

			return scaffold.AddRole(args[0])
		},
	}
}

// exposeCmd is the v3.31.21+ parent for "scaffold a public-facing
// Next.js page from an already-generated resource". Subcommands are
// form (a Create-styled page) and table (a paginated list page).
func exposeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "expose",
		Short: "Scaffold a web page that consumes an existing resource",
		Long: "Generates a single Next.js page in apps/web/ that uses the resource's shared Zod schema + the\n" +
			"generated React Query hook. Use to surface a Grit-managed resource on a public marketing page,\n" +
			"a customer dashboard, or anywhere outside the admin panel — without re-implementing the form/table.",
	}
	cmd.AddCommand(exposeFormCmd())
	cmd.AddCommand(exposeTableCmd())
	return cmd
}

func exposeFormCmd() *cobra.Command {
	var to string
	var force bool
	var publicShare bool
	var token string
	cmd := &cobra.Command{
		Use:   "form <Resource>",
		Short: "Scaffold a public form page for a resource",
		Long: "Emits a Next.js page that renders one input per resource field.\n\n" +
			"By default: submits via the authenticated useCreate<Resource>() hook —\n" +
			"the visitor must be signed in.\n\n" +
			"With --public-share: submits via /api/public/forms/<token>/submit — no\n" +
			"auth required. The token comes from a FormShare you created in the\n" +
			"admin (System → Public form sharing). Pass it via --token, or leave it\n" +
			"blank and the generated page reads NEXT_PUBLIC_FORM_TOKEN from .env.\n\n" +
			"Examples:\n" +
			"  grit expose form Contact --to apps/web/app/contact-us/page.tsx\n" +
			"  grit expose form Contact --to apps/web/app/contact-us/page.tsx --public-share --token 9CkLh7gJZ...",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			mode := "auth'd"
			if publicShare {
				mode = "public-share"
			}
			cHeading.Printf("\n  Exposing form for %s (%s) → %s\n\n", args[0], mode, to)

			if err := expose.Form(expose.Opts{
				Resource:    args[0],
				To:          to,
				Root:        root,
				Force:       force,
				PublicShare: publicShare,
				Token:       token,
			}); err != nil {
				return err
			}

			green := color.New(color.FgHiGreen)
			green.Printf("  ✓ Wrote %s\n\n", to)
			fmt.Println("  Next steps:")
			fmt.Println("    cd apps/web && pnpm dev")
			fmt.Printf("    open http://localhost:3000/%s\n", deriveURLFromPath(to))
			if publicShare && token == "" {
				fmt.Println()
				fmt.Println("  ⚠  --token was not provided. The generated page reads")
				fmt.Println("     NEXT_PUBLIC_FORM_TOKEN from your web app's .env: set it before")
				fmt.Println("     the page will work. Create the share in admin → System → Public")
				fmt.Println("     form sharing if you haven't already.")
			}
			fmt.Println()
			return nil
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "Destination path (e.g. apps/web/app/contact-us/page.tsx) — required")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite the destination if it already exists")
	cmd.Flags().BoolVar(&publicShare, "public-share", false, "Submit via /api/public/forms/<token>/submit instead of the auth'd hook")
	cmd.Flags().StringVar(&token, "token", "", "FormShare token for the public submission. Optional — falls back to NEXT_PUBLIC_FORM_TOKEN at runtime when blank.")
	_ = cmd.MarkFlagRequired("to")
	return cmd
}

func exposeTableCmd() *cobra.Command {
	var to string
	var force bool
	cmd := &cobra.Command{
		Use:   "table <Resource>",
		Short: "Scaffold a paginated list page for a resource",
		Long: "Emits a Next.js page that renders a paginated, searchable list of records using\n" +
			"use<Resources>(). Web-styled (plain Tailwind), not the heavy admin DataTable.\n\n" +
			"Example:\n  grit expose table Contact --to apps/web/app/contacts/page.tsx",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			cHeading.Printf("\n  Exposing table for %s → %s\n\n", args[0], to)

			if err := expose.Table(expose.Opts{Resource: args[0], To: to, Root: root, Force: force}); err != nil {
				return err
			}

			green := color.New(color.FgHiGreen)
			green.Printf("  ✓ Wrote %s\n\n", to)
			fmt.Println("  Next steps:")
			fmt.Println("    cd apps/web && pnpm dev")
			fmt.Printf("    open http://localhost:3000/%s\n\n", deriveURLFromPath(to))
			return nil
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "Destination path (e.g. apps/web/app/contacts/page.tsx) — required")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite the destination if it already exists")
	_ = cmd.MarkFlagRequired("to")
	return cmd
}

// deriveURLFromPath turns "apps/web/app/contact-us/page.tsx" into
// "contact-us" so the success message prints a usable URL. Best-effort —
// doesn't try to handle route groups or catch-all params.
func deriveURLFromPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimSuffix(p, "/page.tsx")
	if i := strings.Index(p, "apps/web/app/"); i >= 0 {
		p = p[i+len("apps/web/app/"):]
	}
	return strings.TrimPrefix(p, "/")
}

func generateResourceCmd() *cobra.Command {
	var fromFile string
	var interactive bool
	var fields string
	var roles string
	var seed bool
	var faker bool
	var seedCount int
	var items string
	var force bool
	var publicRead bool
	var tree bool
	var ownedBy string
	var portal string
	var tenantOwned bool
	var appendOnly bool
	var auditReads bool
	var confidential bool
	var unique string
	var retain string

	cmd := &cobra.Command{
		Use:   "resource <Name>",
		Short: "Generate a full-stack CRUD resource",
		Long:  "Generate Go model, handler, service, Zod schemas, TypeScript types, React Query hooks, and admin page.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]

			// Before anything is written: a name the scaffold already owns
			// silently overwrites that model and breaks the build somewhere
			// else entirely. Checked here rather than in Run() so nothing has
			// been touched by the time we refuse.
			if !force {
				if err := generate.CheckReservedName(name); err != nil {
					// Not a usage mistake — the flags were fine, the name was
					// not. Dumping the flag list underneath would bury the
					// sentence that says what to do instead.
					cmd.SilenceUsage = true
					return err
				}
			}

			printLogo()

			var def *generate.ResourceDefinition
			var err error

			switch {
			case fromFile != "":
				def, err = generate.LoadFromYAML(fromFile)
				if err != nil {
					return err
				}
				// Override name if provided
				if name != "" {
					def.Name = name
				}
			case fields != "":
				def, err = generate.ParseInlineFields(name, fields)
				if err != nil {
					return err
				}
			case interactive:
				def, err = generate.PromptInteractive(name)
				if err != nil {
					return err
				}
			case force:
				// --force with no --fields rebuilds from the model that is
				// already there (grit#87).
				//
				// Retyping the complete field list to regenerate one resource
				// is not merely tedious: a type remembered as string that was
				// text, or a missing unique, silently becomes the new truth,
				// and the first symptom is a column that changed under a table
				// full of data. The model is the one list that cannot be wrong.
				var spelled string
				def, spelled, err = generate.RebuildDefinitionFromModel(name)
				if err != nil {
					cmd.SilenceUsage = true
					return fmt.Errorf("%w\n\nPass --fields to say what the resource should hold", err)
				}
				// Printed, because --force is destructive and the list has to be
				// checkable before it is used. It is pasteable too: edit it and
				// hand it back as --fields.
				fmt.Printf("  Rebuilding %s from its own model:\n\n    --fields %q\n\n", name, spelled)
			default:
				return fmt.Errorf("specify fields with --fields, --from, or use -i for interactive mode\n\nExamples:\n  grit generate resource Post --fields \"title:string,content:text,published:bool\"\n  grit generate resource Post --fields \"title:string,slug:string:unique,views:int\"\n  grit generate resource Post --from post.yaml\n  grit generate resource Post -i\n\nOr rebuild an existing resource from its own model:\n  grit generate resource Post --force")
			}

			// --items: attach an inline has-many child (e.g. Invoice + InvoiceItem).
			// The child is generated fully and the parent gets a line-items field.
			if items != "" {
				child, ierr := generate.ParseItems(name, items)
				if ierr != nil {
					return ierr
				}
				def.Items = child
			}

			// Detect project type and dispatch
			info, _ := project.DetectProject()
			if info != nil && info.Type == project.ProjectDesktop {
				if def.Items != nil {
					return fmt.Errorf("--items (inline line-items) isn't supported for desktop projects yet")
				}
				// The desktop generator never reads the flags below, and a
				// retention window silently dropped is a privacy policy that
				// says rows are deleted while nothing deletes them.
				if retain != "" || def.Retain != "" {
					return fmt.Errorf("--retain isn't supported for desktop projects yet: the desktop generator " +
						"has no retention sweep, so the rows would never be removed. Leave it off")
				}
				return generate.RunDesktop(def)
			}

			gen, err := generate.NewGenerator(def)
			if err != nil {
				return err
			}

			// Parse --roles flag
			if roles != "" {
				parts := strings.Split(roles, ",")
				for _, r := range parts {
					r = strings.TrimSpace(strings.ToUpper(r))
					if r != "" {
						gen.Roles = append(gen.Roles, r)
					}
				}
			}

			// By this point the flags parsed and the project was found, so any
			// failure below is about the request, not about how it was typed.
			// Dumping the flag list under it buries the sentence that says what
			// to do instead.
			cmd.SilenceUsage = true
			gen.Force = force
			// How much of the customer's half to write. Empty means the
			// project decides, which is what --saas recorded in grit.json.
			level, perr := generate.ValidPortalLevel(portal)
			if perr != nil {
				return perr
			}
			gen.Portal = level
			// Merged, not assigned: a flag left at its default must not erase
			// what a --from file declared.
			gen.Definition.ApplyFlags(publicRead, tree, ownedBy, tenantOwned, appendOnly, auditReads, confidential, retain)
			def = gen.Definition

			// The flag only helps somebody who knows it exists. When the
			// plugin is installed and it was not passed, name it once: a
			// shared table is a legitimate thing to generate, so this is a
			// note rather than a refusal.
			if !def.TenantOwned && generate.PluginInstalled(gen.Root, "multitenant") {
				fmt.Printf("  • multitenant is installed and %s is shared: every "+
					"organization will see every row.\n"+
					"    Pass --tenant-owned to scope it.\n",
					gen.Names().Pascal)
			}

			// --owned-by without that field adds it, for the same reason --tree
			// adds its parent: making somebody write both --owned-by user and
			// --fields "user:belongs_to:User" is asking for one fact twice,
			// with a spelling that silently generates an unscoped resource.
			if def.EnsureOwnerField() {
				fmt.Println("  • --owned-by added " + def.OwnedBy + ":belongs_to:User")
			}

			// --tree without a self-referential parent field adds one, because
			// requiring both --tree and --fields "parent:belongs_to:Category" is
			// asking for the same fact twice, with one spelling that quietly
			// produces a flat list.
			if def.Tree && def.TreeParentField() == nil {
				def.Fields = append(def.Fields, generate.Field{
					Name:         "parent",
					Type:         "belongs_to",
					RelatedModel: gen.Names().Pascal,
				})
				fmt.Println("  • --tree added parent:belongs_to:" + gen.Names().Pascal)
			}

			// --unique, after the fields are final, because --owned-by and
			// --tree add fields and a unique index may name one of them.
			if unique != "" {
				cols, err := resolveUniqueColumns(def, unique)
				if err != nil {
					return err
				}
				switch covered := alreadyUniqueOnItsOwn(def, cols); {
				case len(cols) == 1 && len(covered) == 1:
					// The same index twice, under two names. Said rather
					// than silently dropped, because the flag was typed and
					// a flag that does nothing without saying so is the
					// next bug report (grit#319).
					fmt.Printf("  • --unique %s was left out: %s:unique already makes that column "+
						"unique, and a one-column composite beside it is the same index under a "+
						"second name, written on every insert\n", cols[0], covered[0])
				case len(covered) > 0:
					def.Unique = cols
					fmt.Printf("  • --unique: a row is unique by (%s)\n", strings.Join(cols, ", "))
					fmt.Printf("  ⚠ %s is unique on its own, so the composite over (%s) can never "+
						"be violated. Drop :unique from the field, or drop the column from --unique\n",
						strings.Join(covered, " and "), strings.Join(cols, ", "))
				default:
					def.Unique = cols
					fmt.Printf("  • --unique: a row is unique by (%s)\n", strings.Join(cols, ", "))
				}
			}
			if err := gen.Run(); err != nil {
				return err
			}
			// Said back once, because it is the one flag whose effect is a
			// deletion that happens later, unattended, every night. After Run,
			// so a value Run refuses is never announced as the policy.
			if spec := def.RetentionSpec(); spec != "" {
				fmt.Printf("  • --retain %s: rows are removed for good %s after they are created, with their files\n",
					spec, spec)
			}

			// --seed / --faker: also emit a seeder for this resource.
			if seed || faker {
				if err := gen.WriteSeeder(generate.SeederOptions{Faker: faker, Count: seedCount}); err != nil {
					return err
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&fromFile, "from", "", "YAML file defining the resource fields")
	cmd.Flags().BoolVarP(&interactive, "interactive", "i", false, "Interactively define fields")
	cmd.Flags().StringVar(&fields, "fields", "", "Inline field definitions (e.g., \"title:string,content:text,published:bool\")")
	cmd.Flags().StringVar(&items, "items", "", "Inline has-many child rendered as a line-items table in this resource's form (e.g., \"InvoiceItem:description:string,qty:int,unit_rate:float\")")
	cmd.Flags().StringVar(&roles, "roles", "", "Restrict routes to specific roles (comma-separated, e.g., \"ADMIN,EDITOR\")")
	cmd.Flags().BoolVar(&seed, "seed", false, "Also generate a seeder file with one example record")
	cmd.Flags().BoolVar(&faker, "faker", false, "Also generate a seeder that fills many rows with gofakeit (implies --seed)")
	cmd.Flags().BoolVar(&publicRead, "public", false,
		"Also expose read-only list and detail endpoints under /api/v1/public/, guarded by an API key")
	cmd.Flags().BoolVar(&tree, "tree", false,
		"Make the resource hierarchical: a self-referential parent, a materialized path, depth and sibling order, plus the tree queries and a move endpoint")
	cmd.Flags().BoolVar(&tenantOwned, "tenant-owned", false,
		"Scope the resource to an organization (requires the multitenant plugin): embeds tenant.Owned, so queries are filtered by the active org and OrgID is stamped on insert")
	cmd.Flags().StringVar(&portal, "portal", "",
		"How much of the customer-facing half to write into apps/web/app/(app): "+
			"screens (pages, a form and a sidebar entry), headless (the descriptor and the "+
			"hooks, no JSX, for a screen you are writing yourself), or off. "+
			"Defaults to screens in a project created with --saas when the resource is "+
			"owned, and to off everywhere else")
	cmd.Flags().StringVar(&ownedBy, "owned-by", "",
		"Scope the resource to its owner: the named belongs_to-User field decides who may read or write each row (e.g. --owned-by user). Adds the field if absent. ADMIN is exempt")
	cmd.Flags().StringVar(&unique, "unique", "",
		"Columns a row is unique by TOGETHER, comma-separated (e.g. --unique \"name,company\"). "+
			"Gives the CSV importer something to conflict with, so re-importing the same file skips rows "+
			"instead of duplicating them, and a duplicate write answers 409 rather than succeeding. "+
			"For ONE column the :unique field modifier is the whole job (reference:string:unique) and "+
			"does all of the above; passing both declares the same index twice")
	cmd.Flags().BoolVar(&appendOnly, "append-only", false,
		"Rows are created and read, never changed or deleted: no update or delete routes, a GORM guard, and a database trigger installed by grit migrate. For ledgers, audit trails and consent records")
	cmd.Flags().BoolVar(&auditReads, "audit-reads", false,
		"Record every read of this resource in the tamper-evident activity log: who read which rows, when, from where. For health records and other data where access itself must be accountable")
	cmd.Flags().BoolVar(&confidential, "confidential", false,
		"Administrators cannot read this resource. The owner sees their own rows; a holder of <resource>.read.confidential sees everything and every read is audited; everyone else gets an empty list and a 404. Needs --owned-by. For customer documents: medical records, legal files, coursework")
	cmd.Flags().StringVar(&retain, "retain", "",
		"Delete rows this long after they are created, with their stored files: a whole number of days, weeks or hours (e.g. --retain 90d, 2w, 36h). For the retention a privacy policy promises")
	cmd.Flags().IntVar(&seedCount, "count", 10, "Number of rows for the faker seeder")
	cmd.Flags().BoolVar(&force, "force", false, "Generate even when the name collides with a built-in model (overwrites it)")

	return cmd
}

func migrateCmd() *cobra.Command {
	var fresh, yes bool

	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Run database migrations",
		Long: "Connect to the database and run GORM AutoMigrate for all models. Use --fresh to drop all tables first.\n\n" +
			"Each run records what it added, so `grit migrate status` shows the history and\n" +
			"`grit migrate down` undoes the last run.\n\n" +
			"--fresh drops every table and asks first. Pass --yes to mean it without being asked.",
		RunE: func(cmd *cobra.Command, args []string) error {
			// The migrate tool says why it refused; a usage dump buries it.
			cmd.SilenceUsage = true
			printLogo()

			goArgs := []string{"run", "cmd/migrate/main.go", "--grit-version", version}
			if fresh {
				goArgs = append(goArgs, "--fresh")
			}
			if yes {
				goArgs = append(goArgs, "--yes")
			}
			if fresh {
				cHeading.Println("\n  Running fresh migration (drop + re-migrate)...")
			} else {
				cHeading.Println("\n  Running database migrations...")
			}

			return runMigrateTool(goArgs)
		},
	}

	cmd.Flags().BoolVar(&fresh, "fresh", false, "Drop all tables before migrating (migrate:fresh)")
	cmd.Flags().BoolVar(&yes, "yes", false,
		"Skip the confirmation --fresh asks for. For CI and scripts, where there is no one to answer")
	cmd.AddCommand(migratePlanCmd(), migrateStatusCmd(), migrateDownCmd())

	return cmd
}

// runMigrateTool shells out to the project's own cmd/migrate, which knows the
// database config and the models. Same pattern as `grit backup`.
func runMigrateTool(goArgs []string) error {
	apiDir, err := findAPIDir()
	if err != nil {
		return err
	}

	c := exec.Command("go", goArgs...)
	c.Dir = apiDir
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin

	if err := c.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			// The tool has already printed why it stopped, in a sentence. Returning
			// the error here would add a second line reading "exit status 1", which
			// is how a refusal that explains itself ends up looking like a crash.
			os.Exit(exit.ExitCode())
		}
		return err
	}
	return nil
}

// migratePlanCmd is `grit migrate plan`.
//
// A migration is the highest-blast-radius thing a deploy runs, and until this
// the only way to see what one would do was to do it (grit#58). The plan is
// computed from GORM's own parse of the models against the live schema, by
// the same Diff that records what a run actually changed, so a plan and the
// run it describes cannot disagree about what counts as a change.
//
// It reports no seconds. Lock duration depends on the table, the hardware and
// the concurrent load, and a number printed here would be believed.
func migratePlanCmd() *cobra.Command {
	var strict bool

	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Show what a migration would change, and change nothing",
		Long: "Print the tables, columns and indexes the next `grit migrate` would add, with a\n" +
			"warning for the two that are worth knowing about first: a NOT NULL column with no\n" +
			"default on a table that already has rows, and an index build on a large one.\n\n" +
			"Nothing is written, including the migration history, so it is safe to run against\n" +
			"production. --strict exits non-zero when the plan carries a warning, for a pipeline\n" +
			"that should stop and ask somebody.\n\n" +
			"AutoMigrate never drops a column, a table or an index, so no plan loses data. The\n" +
			"command that can is grit migrate down.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			printLogo()
			cHeading.Println("\n  What a migration would change...")
			argv := []string{"run", "cmd/migrate/main.go", "--plan"}
			if strict {
				argv = append(argv, "--strict")
			}
			return runMigrateTool(argv)
		},
	}
	cmd.Flags().BoolVar(&strict, "strict", false,
		"exit non-zero when the plan carries a warning")
	return cmd
}

func migrateStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show what each migration run changed",
		Long: "List the recorded migration runs, newest first, with the tables, columns and\n" +
			"indexes each one added and whether it has been rolled back.\n\n" +
			"Grit has no migration files: AutoMigrate decides what to change by comparing the\n" +
			"models to the database. So the history is not a list of scripts that were run, it\n" +
			"is a record of what actually changed, taken from the schema before and after.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			printLogo()
			cHeading.Println("\n  Migration history...")
			return runMigrateTool([]string{"run", "cmd/migrate/main.go", "--status"})
		},
	}
}

func migrateDownCmd() *cobra.Command {
	var steps int
	var dryRun bool
	var yes bool
	// Two histories, because there are two mechanisms. An AutoMigrate run's
	// reverse is computed from what it changed; a SQL pair's reverse is the
	// file beside it. One command undoing "the last thing" would have to
	// interleave them, and the order it picked would be a guess.
	var sqlOnly bool

	cmd := &cobra.Command{
		Use:   "down",
		Short: "Undo what the last migration run added",
		Long: "Drop the tables, columns and indexes that the most recent migration run added,\n" +
			"in the reverse of the order it added them.\n\n" +
			"This is not a down script, because there are none to write: AutoMigrate only ever\n" +
			"adds, so the reverse of a run is computed from what that run changed.\n\n" +
			"It cannot bring data back. A column this drops takes everything written into it,\n" +
			"so every statement is printed first and nothing runs without a confirmation or\n" +
			"--yes. Use --dry-run to see the statements and stop. The first run on an empty\n" +
			"database is a baseline and is refused: use `grit migrate --fresh` to start over.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			printLogo()
			if sqlOnly {
				cHeading.Println("\n  Rolling back the last SQL migration...")
			} else {
				cHeading.Println("\n  Rolling back the last migration...")
			}

			flag := "--down"
			if sqlOnly {
				flag = "--sql-down"
			}
			goArgs := []string{"run", "cmd/migrate/main.go", flag, "--steps", strconv.Itoa(steps)}
			if dryRun {
				goArgs = append(goArgs, "--dry-run")
			}
			if yes {
				goArgs = append(goArgs, "--yes")
			}
			return runMigrateTool(goArgs)
		},
	}

	cmd.Flags().IntVar(&steps, "steps", 1, "How many runs to undo, newest first")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print the statements and change nothing")
	cmd.Flags().BoolVar(&yes, "yes", false, "Do not ask before dropping (for scripts and CI)")
	cmd.Flags().BoolVar(&sqlOnly, "sql", false, "Undo checked-in SQL migrations from apps/api/migrations instead of an AutoMigrate run")

	return cmd
}

// backupCmd shells out to the project's cmd/backup, which knows the database and
// object-storage config. Same pattern as `grit migrate`.
func backupCmd() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Back up the entire database",
		Long: "Dump every registered model to a ZIP archive: one CSV per table, a dump.sql of\n" +
			"INSERTs in parent-to-child order, and a metadata.json manifest of row counts.\n\n" +
			"By default the archive is uploaded to object storage (R2 / S3 / MinIO) and indexed,\n" +
			"the same way the weekly cron does it. Pass --output to write a local file instead,\n" +
			"which needs no storage credentials.",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			apiDir, err := findAPIDir()
			if err != nil {
				return err
			}

			goArgs := []string{"run", "./cmd/backup"}
			if output != "" {
				abs, err := filepath.Abs(output)
				if err != nil {
					return err
				}
				goArgs = append(goArgs, "--output", abs)
			}

			c := exec.Command("go", goArgs...)
			c.Dir = apiDir
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin
			if output != "" {
				cHeading.Printf("\n  Backing up the database to %s...\n", output)
			} else {
				cHeading.Println("\n  Backing up the database to object storage...")
			}

			return c.Run()
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "", "Write the archive to a local file instead of uploading it")

	return cmd
}

// restoreCmd replays an archive. The article's hardest-won lesson: a backup you
// have never restored is a rumour — so restore ships as a first-class command.
func restoreCmd() *cobra.Command {
	var noMigrate bool

	cmd := &cobra.Command{
		Use:   "restore <backup.zip>",
		Short: "Restore the database from a backup archive",
		Long: "Run migrations, then replay the archive's dump.sql inside a single transaction —\n" +
			"either every row lands or none does.\n\n" +
			"Point this at an EMPTY database: the archive carries data, not schema, and existing\n" +
			"rows will collide on their primary keys. Use --no-migrate if the schema already exists.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			apiDir, err := findAPIDir()
			if err != nil {
				return err
			}

			// The child runs with cwd=apiDir, so a relative path would resolve
			// from the wrong directory.
			archive, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			if _, err := os.Stat(archive); err != nil {
				return fmt.Errorf("backup archive not found: %s", archive)
			}

			goArgs := []string{"run", "./cmd/restore"}
			if noMigrate {
				goArgs = append(goArgs, "--migrate=false")
			}
			goArgs = append(goArgs, archive)

			c := exec.Command("go", goArgs...)
			c.Dir = apiDir
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin

			cHeading.Printf("\n  Restoring the database from %s...\n", args[0])

			return c.Run()
		},
	}

	cmd.Flags().BoolVar(&noMigrate, "no-migrate", false, "Skip running migrations before restoring")

	return cmd
}

// packageCmd builds a distributable desktop installer. It's a thin, friendly
// wrapper over `wails build` — detects the desktop project, checks prerequisites,
// runs the build, and prints where the artifact landed. For a full versioned
// release (branded installers + GitHub release) use scripts/release-desktop.sh.
func packageCmd() *cobra.Command {
	var platform string
	var noInstaller, clean bool

	cmd := &cobra.Command{
		Use:   "package",
		Short: "Build a distributable desktop installer (.exe / .app / binary)",
		Long: "Compile the desktop app into a shippable artifact you can hand to a user.\n\n" +
			"On Windows this produces an NSIS installer (.exe) by default — the single file\n" +
			"someone double-clicks to install your app. On macOS/Linux it produces the\n" +
			"platform binary/app bundle. Run this from inside a `grit new-desktop` project.\n\n" +
			"It wraps `wails build`; for a full versioned release (branded installers +\n" +
			"GitHub release) use scripts/release-desktop.sh <version> instead.",
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := project.DetectProject()
			if err != nil || info.Type != project.ProjectDesktop {
				return fmt.Errorf("not inside a desktop project: run this from a `grit new-desktop` app")
			}

			// wails is required; makensis is required for the Windows installer.
			if _, err := exec.LookPath("wails"); err != nil {
				return fmt.Errorf("wails is not installed or not on PATH: see https://wails.io/docs/gettingstarted/installation")
			}
			targetsWindows := strings.HasPrefix(platform, "windows") ||
				(platform == "" && runtime.GOOS == "windows")
			buildInstaller := targetsWindows && !noInstaller
			if buildInstaller {
				if _, err := exec.LookPath("makensis"); err != nil {
					return fmt.Errorf("makensis (NSIS) is not installed or not on PATH: needed to build the Windows installer.\n\n" +
						"  Install it:\n" +
						"    winget install NSIS.NSIS   (or)   choco install nsis   (or)   scoop install nsis\n" +
						"    Then add the NSIS folder (usually C:\\Program Files (x86)\\NSIS) to your PATH so 'makensis' resolves.\n" +
						"    Download instead: https://nsis.sourceforge.io\n\n" +
						"  Or run 'grit package --no-installer' to build just the raw .exe (no installer).")
				}
			}

			printLogo()

			wailsArgs := []string{"build"}
			if platform != "" {
				wailsArgs = append(wailsArgs, "-platform", platform)
			}
			if clean {
				wailsArgs = append(wailsArgs, "-clean")
			}
			if buildInstaller {
				wailsArgs = append(wailsArgs, "-nsis")
				cHeading.Println("\n  Building desktop installer (this can take a minute)...")
			} else {
				cHeading.Println("\n  Building desktop app...")
			}

			c := exec.Command("wails", wailsArgs...)
			c.Dir = info.Root
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin
			if err := c.Run(); err != nil {
				return fmt.Errorf("wails build failed: %w", err)
			}

			// Point at the artifacts. Wails writes everything to build/bin.
			binDir := filepath.Join(info.Root, "build", "bin")
			green := color.New(color.FgHiGreen, color.Bold)
			cyan := color.New(color.FgHiCyan)
			gray := color.New(color.FgHiBlack)
			green.Println("\n  ✓ Build complete")
			fmt.Println()
			if buildInstaller {
				cyan.Println("  Your installer is in build/bin/ (the *-installer.exe file).")
				gray.Println("  Hand that single file to anyone — double-click to install.")
			} else {
				cyan.Println("  Your app is in build/bin/.")
			}
			if entries, derr := os.ReadDir(binDir); derr == nil {
				for _, e := range entries {
					if e.IsDir() {
						continue
					}
					gray.Printf("    build/bin/%s\n", e.Name())
				}
			}
			fmt.Println()
			return nil
		},
	}

	cmd.Flags().StringVar(&platform, "platform", "", "Target platform, e.g. windows/amd64, darwin/arm64 (default: host)")
	cmd.Flags().BoolVar(&noInstaller, "no-installer", false, "Build the raw binary only, skip the NSIS installer (Windows)")
	cmd.Flags().BoolVar(&clean, "clean", false, "Clean the build directory before building")

	return cmd
}

func seedCmd() *cobra.Command {
	var count int64
	cmd := &cobra.Command{
		Use:   "seed [Resource]",
		Short: "Run database seeders",
		Long: "Populate the database with initial data (admin user, demo users).\n\n" +
			"With a resource and --count, top that resource's table up to that many rows:\n" +
			"  grit seed Contact --count 1000000\n" +
			"Rows are inserted in batches, and a run that stopped partway resumes where it stopped.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			apiDir, err := findAPIDir()
			if err != nil {
				return err
			}

			runArgs := []string{"run", "cmd/seed/main.go"}
			if len(args) == 1 || count > 0 {
				if len(args) == 0 {
					return fmt.Errorf("--count needs a resource: grit seed <Resource> --count %d", count)
				}
				if count <= 0 {
					return fmt.Errorf("give the number of rows: grit seed %s --count 1000", args[0])
				}
				// A seed entry point from before --count existed ignores the flags
				// and would run every seeder instead. Say so rather than do that.
				entry, err := os.ReadFile(filepath.Join(apiDir, "cmd", "seed", "main.go"))
				if err != nil {
					return fmt.Errorf("reading cmd/seed/main.go: %w", err)
				}
				if !strings.Contains(string(entry), "SeedOne(") {
					return fmt.Errorf("this project's cmd/seed/main.go predates grit seed --count: run grit upgrade first")
				}
				runArgs = append(runArgs, "-resource", args[0], "-count", strconv.FormatInt(count, 10))
			}

			c := exec.Command("go", runArgs...)
			c.Dir = apiDir
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin
			cHeading.Println("\n  Seeding database...")

			return c.Run()
		},
	}
	cmd.Flags().Int64Var(&count, "count", 0, "With a resource: the number of rows its table should hold (tops up, resumes)")
	return cmd
}

// findAPIDir locates the apps/api directory from the project root.
// airVersion pins the air hot-reload tool. Grit runs it via `go run` when it
// isn't already on PATH, so a Grit app hot-reloads out of the box — the user
// never has to `go install` anything. Bump this to upgrade the bundled air.
const airVersion = "v1.65.3"

// apiHotReloadArgv returns the command to run the Go API from apiDir with Go
// hot-reload, and a one-line note describing which path was chosen. Order:
//  1. a globally-installed `air` on PATH (fastest — respects the user's own)
//  2. air via `go run github.com/air-verse/air@<pinned>` — no install needed;
//     compiled once, then served from the build cache
//
// Both read the .air.toml that every Grit API ships with. There's no
// no-hot-reload fallback anymore: `go run` air always works when Go is present
// (the first run downloads air, which needs network — same as any first build).
func apiHotReloadArgv() (bin string, args []string, note string) {
	if p, err := exec.LookPath("air"); err == nil {
		return p, nil, "API hot-reload via air (.go files auto-rebuild)."
	}
	return "go",
		[]string{"run", "github.com/air-verse/air@" + airVersion},
		"API hot-reload via air (bundled — first run downloads it, then cached)."
}

// statOK reports whether a path exists, which is the only question the deploy
// command asks about a layout.
func statOK(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func findAPIDir() (string, error) {
	root, err := scaffold.FindProjectRoot()
	if err != nil {
		return "", err
	}
	// Three layouts, newest first.
	//
	// A monorepo keeps the API in apps/api. A single project keeps it in api/,
	// beside a frontend that owns the project root. A single project scaffolded
	// before that layout has it at the root itself, and still has to work:
	// `grit migrate` on somebody's existing app is not allowed to stop finding
	// it. FindProjectRoot has already confirmed grit.json, so the last case is
	// the root.
	for _, dir := range []string{
		filepath.Join(root, "apps", "api"),
		filepath.Join(root, "api"),
	} {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
	}
	return root, nil
}

// errUpgradeLeftItBroken exits non-zero after an upgrade whose build check
// failed. It carries no message of its own: the report above it has already
// named every compile error and said what to do about each one, and main only
// needs the exit code (grit#337).
//
// Returning nil there meant a script could not see the failure. `grit upgrade
// && grit migrate` carried straight on into a project that does not compile,
// and this repo's own ci.yml guard went green on an upgrade that had broken
// the example it ran against.
//
// Only a real build failure reaches this. ReportBuild answers true whenever
// the check could not be run at all, which v3.419.0 decided deliberately: no
// Go toolchain, no API directory, `go mod tidy` failing or a timeout are not
// the project's fault, and failing the command for one of those would punish
// an upgrade that went perfectly well.
var errUpgradeLeftItBroken = errors.New("")

func upgradeCmd() *cobra.Command {
	var force bool
	var showDiff bool
	var writePlan bool
	var dryRun bool
	var to string

	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade an existing Grit project to the latest scaffold templates",
		Long: "Regenerates framework components (admin panel, web app, configs) while preserving your resource definitions and API code.\n\n" +
			"Files you have edited since Grit wrote them are left alone. Use --diff to see what the new version would change in them, --dry-run to look without upgrading at all, or --force to take it anyway.",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			// --to stable is a version like any other once it is resolved.
			// Resolved here rather than inside upgradeToVersion so the
			// version printed, compared and fetched is the same string
			// (grit#245).
			if strings.EqualFold(strings.TrimSpace(to), "stable") {
				resolved, rerr := selfupdate.ResolveChannel("stable")
				if rerr != nil {
					cmd.SilenceUsage = true
					return rerr
				}
				cMuted.Printf("  Stable channel: v%s\n\n", resolved)
				to = resolved
			}

			// A named version is applied by that version's own binary, since
			// the templates are compiled in. Nothing below may run: the steps
			// after scaffold.Upgrade are this CLI's repairs, and running them
			// over a project another version has just written would mix the
			// two (grit#158).
			if to != "" && strings.TrimPrefix(to, "v") != version {
				cHeading.Printf("\n  Upgrading project to Grit v%s\n\n", strings.TrimPrefix(to, "v"))
				return upgradeToVersion(to, upgradePassthrough(force, showDiff, writePlan, dryRun))
			}

			cHeading.Printf("\n  Upgrading project to Grit v%s\n\n", version)

			// Said before anything is written, not after. A person who
			// reached for --plan expecting a dry run has one line in which to
			// press Ctrl+C, and it is worth more than a note in the summary.
			if writePlan {
				cMuted.Println("  --plan upgrades the project as well as writing UPGRADE-PLAN.md.")
				cMuted.Println("  To see what would change without changing anything, use --dry-run.")
				fmt.Println()
			}

			upgradeOpts := scaffold.UpgradeOptions{
				Force:    force,
				ShowDiff: showDiff,
				Plan:     writePlan,
				Version:  version,
			}

			// A dry run stops here: it runs the upgrade on a copy, says what
			// that changed, and leaves this project alone. Nothing below it
			// may run, because every one of those steps writes.
			if dryRun {
				return scaffold.UpgradeDryRun(upgradeOpts)
			}

			if err := scaffold.Upgrade(upgradeOpts); err != nil {
				return err
			}

			// The repairs below write through writeRepaired, which calls
			// manifest.Refresh so that a file a repair fixed still reads as
			// Grit's and keeps receiving later fixes (review 2.5).
			//
			// Refresh is a no-op unless a recording session is open, and the
			// only one was inside scaffold.Upgrade, which has returned by
			// now. So every repair here was refreshing into the void: the
			// file kept its pre-repair hash, and from then on `grit upgrade`
			// treated it as hand-edited and `grit generate resource` refused
			// to regenerate it. The convention had a test enforcing the call
			// and nothing checking the call did anything.
			//
			// Opened here rather than moved into Upgrade: these repairs are
			// deliberately after it, because one of them adds methods that
			// another then edits.
			if root, err := os.Getwd(); err == nil {
				if release, err := manifest.Start(root, scaffold.DefaultVersion, "repair"); err == nil {
					defer func() { _ = release() }()
				}
			}

			// The generated services, which scaffold.Upgrade deliberately does
			// not touch: they are the project's code. A fix that only the
			// generator carries reaches new resources and leaves every
			// existing one broken, and "a record with a price cannot be
			// saved" is not something to leave broken.
			if changed, blocked, err := generate.RepairMoneyUpdates(filepath.Join("apps", "api")); err != nil {
				return err
			} else {
				green := color.New(color.FgGreen)
				yellow := color.New(color.FgYellow)
				for _, line := range changed {
					green.Printf("  ✓ %s\n", line)
				}
				for _, line := range blocked {
					yellow.Printf("  ⚠ %s\n", line)
				}
			}

			// And who the grid may write. BulkEdit loaded the rows the request
			// named with no ownership scope, so a caller holding the edit
			// permission could rewrite any other user's row by its id, and
			// BulkCreate took the owner out of the row it was given. Both
			// since v3.372.0 (grit#205). After the pass above, which is what
			// adds the two methods to a service that predates them.
			if changed, blocked, err := generate.RepairGridOwnerScoping(filepath.Join("apps", "api")); err != nil {
				return err
			} else {
				for _, line := range changed {
					color.New(color.FgGreen).Printf("  ✓ %s\n", line)
				}
				for _, line := range blocked {
					color.New(color.FgYellow).Printf("  ⚠ %s\n", line)
				}
			}

			// The generated tests a --confidential resource already has, which
			// are the project's own files and so are reported rather than
			// rewritten. Before v3.505.0 they signed in as an ADMIN and
			// expected to see the row, which is what the flag removes.
			for _, line := range generate.ConfidentialTestsNeedingRegeneration(filepath.Join("apps", "api")) {
				color.New(color.FgYellow).Printf("  ⚠ %s\n", line)
			}

			// And what they read. Export carried its own copy of the paginate
			// search clause, and the copy did not escape LIKE wildcards, so an
			// export of a search for "50%" contained every row while the screen
			// beside it showed the right ones (review 2.19).
			if changed, err := generate.RepairExportSearchClause(filepath.Join("apps", "api")); err != nil {
				color.New(color.FgYellow).Printf("  ⚠ sharing the export search clause: %v\n", err)
			} else {
				for _, line := range changed {
					color.New(color.FgGreen).Printf("  ✓ %s\n", line)
				}
			}

			// And what those services write. A patch or a bulk action applied the
			// column whitelist and wrote the map, so binding:"required" never fired
			// on either path and a rule in internal/policies was evadable by
			// selecting the rows. After the repair above, which is what adds the
			// grid methods these checks also cover.
			if err := scaffold.RepairServiceChecks(); err != nil {
				color.New(color.FgYellow).Printf("  ⚠ checking what a patch and a bulk action write: %v\n", err)
			}

			// A field the framework added to a model it ships.
			//
			// internal/models is the project's own, so an upgrade leaves it
			// alone, which is right for every model a project wrote and wrong
			// for the handful the framework ships: the service beside it IS
			// rewritten, and a service referencing a field the model does not
			// declare is a package that will not build.
			if err := scaffold.RepairFrameworkModels(); err != nil {
				color.New(color.FgYellow).Printf("  ⚠ carrying framework fields into the models: %v\n", err)
			}

			// Plugins are part of the project too. Left to a command of its
			// own, nobody runs it, and a plugin fix reaches nobody: that is
			// how the Stripe plugin could learn to record what a renewal
			// charged and no existing shop could have it.
			upgradeInstalledPlugins()

			// The access table, now that every route exists. Read out of the route
			// files, so it has to come after the three steps above that add routes:
			// written at the end of Upgrade it recorded 219 routes for a project
			// with 225, and the routes screen and grit add scout both read it.
			if root, err := os.Getwd(); err == nil {
				scaffold.RegenerateAccessTable(root)
			}

			// Handlers off err.Error() for a binding failure (grit#225).
			//
			// Its own pass with its own gate, after everything that writes a
			// handler, because a project's handlers are its own and upgrade
			// preserves them: converting the templates reached new projects and
			// nobody else. A check folded into an existing repair would only
			// reach projects that repair had not already visited.
			if root, err := os.Getwd(); err == nil {
				if err := scaffold.RepairBindFailures(root); err != nil {
					color.New(color.FgYellow).Printf("  ⚠ moving handlers off err.Error() for a bind failure: %v\n", err)
				}
			}

			// Last, because a plugin update rewrites routes.go and this is the
			// one check that catches an upgrade which has left the project not
			// compiling. Run inside Upgrade() it said the storefront was fine and
			// the Stripe plugin then gave routes.go a second paymentService.
			if root, err := os.Getwd(); err == nil {
				if !scaffold.ReportBuild(root) {
					color.New(color.FgHiCyan).Printf("  Fix those first: nothing else will work until it compiles.\n")
					fmt.Println()
					return errUpgradeLeftItBroken
				}
			}
			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Overwrite every file, including ones you have edited")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Say what the upgrade would change and change nothing: runs it on a copy and diffs the two")
	cmd.Flags().StringVar(&to, "to", "", "Apply a named version's framework files instead of this CLI's (e.g. --to 3.455.0), or --to stable for the channel. Downloads that release, verifies its signed checksum, caches it in ~/.grit/versions and runs it. Your installed CLI is not changed")
	cmd.Flags().BoolVar(&showDiff, "diff", false, "Upgrade, and show what it would have changed in the files it leaves alone. Use --dry-run to look without upgrading")
	// Says "and upgrades" out loud. Every other tool with a --plan means a dry
	// run, so this one reads as one, and somebody ran it on a project with no
	// git expecting to be shown what would happen (grit#111). The flag still
	// does what it has always done; the help no longer implies otherwise, and
	// it names the flag that does look without touching anything.
	cmd.Flags().BoolVar(&writePlan, "plan", false,
		"Upgrade, and also write UPGRADE-PLAN.md: a runbook for the files the upgrade leaves alone. Not a dry run: use --dry-run for that")

	return cmd
}

func updateCmd() *cobra.Command {
	var forceRelease bool
	var wantVersion string
	var allowDowngrade bool
	var channel string

	cmd := &cobra.Command{
		Use:     "update",
		Aliases: []string{"self-update"},
		Short:   "Update the Grit CLI to the latest version",
		Long: `Update Grit to the latest version.

Behaviour:
  1. Checks the latest version on GitHub.
  2. If you're already on latest, exits without doing anything.
  3. If Go is installed, runs 'go install ...@latest' (fast, idempotent).
  4. If Go is NOT installed, downloads the matching binary from the
     GitHub release for your OS / arch and atomically swaps it in.

Channels:
  edge     the newest release. The default, and what Grit has always done.
  stable   the newest release at least a week old whose first week of
           nightly canary runs all came back green. For a team that cannot
           take a release every day. No backports: a fix lands on edge and
           reaches stable when it has aged.

Flags:
  --channel        edge (default) or stable.
  --from-release   Skip the 'go install' path and always pull the
                   binary directly from GitHub releases.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()
			green := color.New(color.FgHiGreen, color.Bold)
			yellow := color.New(color.FgHiYellow)
			spinner := color.New(color.FgHiBlack)

			cHeading.Printf("\n  Grit self-update — current: v%s\n\n", version)

			// A channel resolves to a version, and from there this is the
			// ordinary pinned-version path. Resolved before the latest-release
			// check, because on the stable channel the latest release is not
			// the question.
			if channel != "" && !strings.EqualFold(channel, "edge") {
				if wantVersion != "" {
					cmd.SilenceUsage = true
					return fmt.Errorf("--channel and --version both name a release to install: pass one")
				}
				resolved, rerr := selfupdate.ResolveChannel(channel)
				if rerr != nil {
					cmd.SilenceUsage = true
					return rerr
				}
				if resolved != "" {
					spinner.Printf("  → Channel %s: v%s\n", strings.ToLower(channel), resolved)
					wantVersion = resolved
					// Moving onto stable from a newer edge build is a
					// downgrade, and it is the point of asking for it.
					allowDowngrade = true
				}
			}

			// 1. Check latest first. Both strategies (go install / GitHub binary)
			//    do the same thing when already on latest — namely, nothing. Do
			//    a single cheap HTTP round-trip up front and bail if there's
			//    nothing to do. Saves a full 'go install' cycle (which would
			//    otherwise hit the module proxy and recompile every time the
			//    user runs `grit update`).
			spinner.Println("  → Checking GitHub for the latest release...")
			latest, upToDate, verr := selfupdate.LatestVersion(version)
			if verr != nil {
				// Network failure shouldn't be fatal — fall through to the
				// strategy that may have a cached copy.
				yellow.Printf("  ! Couldn't query GitHub: %v\n", verr)
				yellow.Println("  ! Proceeding with the update anyway.")
			} else if upToDate && wantVersion == "" {
				fmt.Println()
				green.Printf("  ✓ Already on the latest version (v%s). Nothing to do.\n\n", version)
				return nil
			} else if wantVersion == "" {
				spinner.Printf("  → New version available: v%s → v%s\n", version, latest)
			}

			// 2. Pick a strategy: GitHub binary swap or `go install`.
			//
			// A named version forces the release path. `go install` resolves
			// @latest and nothing else here, so honouring --version through it
			// would install the wrong thing and say it had worked.
			useRelease := forceRelease || wantVersion != "" || allowDowngrade
			if !useRelease {
				if _, err := exec.LookPath("go"); err != nil {
					spinner.Println("  → Go toolchain not on PATH — using GitHub binary.")
					useRelease = true
				}
			}

			if useRelease {
				if err := selfupdate.RunWith(version, selfupdate.Options{
					Version:        wantVersion,
					AllowDowngrade: allowDowngrade,
				}); err != nil {
					return fmt.Errorf("self-update: %w", err)
				}
				fmt.Println()
				return nil
			}

			// 3. `go install` strategy — overwrites the binary in $GOBIN.
			binPath, err := os.Executable()
			if err != nil {
				return fmt.Errorf("finding current binary: %w", err)
			}
			binPath, err = filepath.EvalSymlinks(binPath)
			if err != nil {
				return fmt.Errorf("resolving binary path: %w", err)
			}

			// Binary-replacement strategy by OS:
			//
			//   Linux / macOS: POSIX keeps the running process's inode alive
			//                  even if the file at the path is overwritten,
			//                  so 'go install' can write straight over the
			//                  current binary. We don't touch anything — go
			//                  install handles it.
			//
			//   Windows:       .exe files are locked while running, so the
			//                  binary must be moved aside before 'go install'
			//                  can write. We rename to .old, run go install,
			//                  then delete the .old. On failure we rename
			//                  back so the user is never stranded without a
			//                  working binary.
			// Prove we can write here before moving anything.
			//
			// Every failure past this point leaves the install half-done, and
			// the errors the OS gives are not ones anybody can act on: on
			// Windows an unwritable directory reports "Access is denied" from
			// the rename, several steps after the actual problem. Better to
			// find out now and say which directory and what to do about it.
			if err := checkInstallDirWritable(filepath.Dir(binPath)); err != nil {
				return err
			}

			var rollback func() // populated on Windows; nil elsewhere
			var oldPath string
			if runtime.GOOS == "windows" {
				oldPath = asideName(binPath)
				spinner.Printf("  → Moving running binary aside: %s → .old\n", binPath)
				if err := os.Rename(binPath, oldPath); err != nil {
					return fmt.Errorf("moving the current binary aside: %w\n\n"+
						"  Close any other grit process and try again.", err)
				}
				rollback = func() {
					// If go install didn't write a new binary at binPath,
					// put the original back.
					if _, err := os.Stat(binPath); os.IsNotExist(err) {
						_ = os.Rename(oldPath, binPath)
					}
				}
			}

			// v3.30.2: pin the install target to the resolved GitHub tag
			// instead of @latest. proxy.golang.org's view of @latest can lag
			// minutes behind a freshly-pushed tag, which produces the
			// surprising "self-update says X but binary reports Y" bug.
			// Falling back to @latest only when the GitHub lookup failed —
			// in that case the proxy is the only signal we have.
			target := "github.com/MUKE-coder/grit/v3/cmd/grit@latest"
			if latest != "" {
				target = "github.com/MUKE-coder/grit/v3/cmd/grit@v" + latest
			}

			// Force the install to land where grit ACTUALLY lives (e.g.
			// ~/.grit/bin from the install script), not the Go default GOBIN
			// (~/go/bin). Without this, `go install` writes the new binary to
			// GOBIN while we've just renamed the real one aside — leaving the
			// user's `grit` path empty. (Fixes the self-update bug where
			// `grit update` reported success but left no grit on PATH.)
			installDir := filepath.Dir(binPath)
			spinner.Printf("  → Running: go install %s  (GOBIN=%s)\n", target, installDir)
			c := exec.Command("go", "install", target)
			c.Env = append(os.Environ(), "GOBIN="+installDir)
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				if rollback != nil {
					rollback()
					yellow.Println("  ! Restored the original binary.")
				}
				return fmt.Errorf("installing latest version: %w", err)
			}

			if runtime.GOOS == "windows" {
				// go install succeeded — drop the rename'd backup.
				_ = os.Remove(oldPath)
				sweepAsideBinaries(binPath)
			}

			// Sanity check: ask the freshly-installed binary what version
			// it reports. If it doesn't match the tag we asked for, surface
			// it loudly — the user otherwise has no way to know they're
			// running a stale binary that lied about its version.
			if latest != "" {
				if got, err := installedVersion(binPath); err == nil && got != "" && got != latest {
					fmt.Println()
					yellow.Printf("  ! Expected v%s but the installed binary reports v%s.\n", latest, got)
					yellow.Println("    Your GOPATH/bin may have an older binary on PATH, or the Go module")
					yellow.Println("    proxy hasn't indexed the new tag yet. Try again in a minute, or run:")
					yellow.Printf("      go install github.com/MUKE-coder/grit/v3/cmd/grit@v%s\n", latest)
					fmt.Println()
					return nil
				}
			}

			fmt.Println()
			if latest != "" {
				green.Printf("  ✓ Updated to v%s\n", latest)
			} else {
				green.Println("  ✓ Grit CLI updated successfully!")
			}
			spinner.Println("  Run 'grit version' to verify.")
			fmt.Println()
			return nil
		},
	}

	cmd.Flags().StringVar(&channel, "channel", "",
		"edge (default) or stable: the newest release that has aged a week with a green canary")
	cmd.Flags().BoolVar(&forceRelease, "from-release", false,
		"Skip 'go install' and download the binary directly from the GitHub release")
	cmd.Flags().StringVar(&wantVersion, "version", "",
		"Install this release instead of the latest (e.g. --version 3.440.0). "+
			"Implies --from-release, because 'go install' can only resolve @latest here")
	cmd.Flags().BoolVar(&allowDowngrade, "allow-downgrade", false,
		"Permit installing a release older than the one you are running. Off by "+
			"default: moving backwards silently is how a fixed vulnerability comes back")
	return cmd
}

// installedVersion runs `<binPath> version` and parses out the semver.
// Used by the self-update flow to verify that the freshly-installed
// binary actually matches the version we asked the Go proxy for. Returns
// the version without the leading 'v', or "" if the call fails or the
// output doesn't contain a recognisable version line.
//
// We intentionally exec a fresh process (rather than reading the in-memory
// `version` variable) — the running binary still has the old version
// baked in, so checking ourselves would always say "no change".
func installedVersion(binPath string) (string, error) {
	out, err := exec.Command(binPath, "version").Output()
	if err != nil {
		return "", err
	}
	// `grit version` prints something like:
	//   Grit CLI v3.30.2 ...
	// We scan for the first vX.Y.Z occurrence and strip the v.
	re := regexp.MustCompile(`v(\d+\.\d+\.\d+)`)
	if m := re.FindStringSubmatch(string(out)); len(m) >= 2 {
		return m[1], nil
	}
	return "", nil
}

func startCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start development servers",
		Long: "With no args, starts every app in the project in parallel — the Go API, the " +
			"frontend apps (web/admin via pnpm dev), and, when apps/desktop exists, the Wails " +
			"desktop app too. Ctrl+C stops all of them.\n\n" +
			"Run a single app from anywhere in the project:\n" +
			"  grit start server    Go API only\n" +
			"  grit start web       web app (Next.js)\n" +
			"  grit start admin     admin panel (Next.js)\n" +
			"  grit start expo      Expo mobile app\n" +
			"  grit start desktop   Wails desktop app\n" +
			"  grit start client    all frontend apps via Turborepo\n\n" +
			"Inside a standalone desktop project (grit new-desktop), 'grit start' runs 'wails dev'.",
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := project.DetectProject()
			if err != nil {
				// Not inside a project — show subcommand help
				return cmd.Help()
			}
			if info.Type == project.ProjectDesktop {
				printLogo()
				cHeading.Println("\n  Starting Wails desktop app...")

				c := exec.Command("wails", "dev")
				c.Dir = info.Root
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				c.Stdin = os.Stdin
				return c.Run()
			}
			// Web project — run server + client in parallel.
			apiDir, err := findAPIDir()
			if err != nil {
				return err
			}
			return runDevPair(info.Root, apiDir)
		},
	}

	cmd.AddCommand(startClientCmd())
	cmd.AddCommand(startServerCmd())
	// Per-app starters, so `grit start <app>` from the root runs just one.
	cmd.AddCommand(startAppCmd("web", "Start the web app (Next.js)", "apps/web", "pnpm", []string{"dev"}, false))
	cmd.AddCommand(startAppCmd("admin", "Start the admin panel (Next.js)", "apps/admin", "pnpm", []string{"dev"}, false))
	cmd.AddCommand(startAppCmd("expo", "Start the Expo mobile app", "apps/expo", "pnpm", []string{"start"}, false))
	cmd.AddCommand(startAppCmd("desktop", "Start the Wails desktop app", "apps/desktop", "wails", []string{"dev"}, true))

	return cmd
}

// teeToDevLog points a single process at both the terminal and the project's
// dev log, and returns a close function.
//
// The log is what `grit logs` reads and what the MCP tools hand an agent, and
// for a while it only existed when `grit start` ran everything at once. The
// projects least likely to do that are the ones that most need it: an --api
// project has no other way to start, and a --mobile project runs its API and
// its Expo app as separate commands by design.
//
// A log that cannot be opened is not worth failing a dev server over, so this
// says so once and carries on writing to the terminal alone.
func teeToDevLog(c *exec.Cmd, root, label string) func() {
	log, err := devlog.Open(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  (not writing %s: %v)\n", filepath.Join(devlog.Dir, devlog.Name), err)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		return func() {}
	}
	c.Stdout = io.MultiWriter(os.Stdout, devlog.Prefixed(log, label))
	c.Stderr = io.MultiWriter(os.Stderr, devlog.Prefixed(log, label))
	return func() { log.Close() }
}

// startAppCmd builds a `grit start <app>` subcommand that runs a single app's
// dev process from anywhere in the project. appSubdir is relative to the
// project root; requiresWails gates the desktop app on the Wails toolchain.
func startAppCmd(use, short, appSubdir, bin string, args []string, requiresWails bool) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			dir := filepath.Join(root, appSubdir)
			if _, err := os.Stat(dir); err != nil {
				return fmt.Errorf("this project has no %s app (expected %s/)", use, appSubdir)
			}
			if requiresWails {
				if _, err := exec.LookPath("wails"); err != nil {
					return fmt.Errorf("the Wails toolchain isn't on PATH: install it from https://wails.io, then run 'grit start %s'", use)
				}
			}
			cHeading.Printf("\n  Starting %s...\n", use)

			c := exec.Command(bin, args...)
			c.Dir = dir
			c.Stdin = os.Stdin
			defer teeToDevLog(c, root, use)()
			return c.Run()
		},
	}
}

// runDevPair launches the Go API and the pnpm dev pipeline in parallel,
// streams their stdout/stderr with a coloured prefix per source, and
// shuts both down cleanly on Ctrl+C. If either child exits first, the
// other is terminated so users don't end up with a zombie process.
//
// projectRoot: where `pnpm dev` runs (turbo picks up apps/web + admin).
// apiDir:      where `go run cmd/server/main.go` runs (apps/api).
func runDevPair(projectRoot, apiDir string) error {
	printLogo()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Run the API with Go hot-reload via air, bundled through `go run` so the
	// user never installs it. Uses a global `air` when present.
	apiBin, apiArgs, apiNote := apiHotReloadArgv()

	apiCmd := exec.CommandContext(ctx, apiBin, apiArgs...)
	apiCmd.Dir = apiDir
	apiCmd.Stdin = nil // child shouldn't fight for the terminal

	// The frontends, when this project has any. An --api project has no
	// package.json at its root, and pnpm in a directory without one exits
	// immediately: runDevProcs shuts the others down when any of them leaves,
	// so the API came up and was killed a second later. `grit start` is the
	// command the home page and every tutorial print.
	procs := []devProc{
		{prefix: color.New(color.FgHiGreen).Sprint("[api] "), cmd: apiCmd},
	}
	hasFrontend := false
	if _, err := os.Stat(filepath.Join(projectRoot, "package.json")); err == nil {
		hasFrontend = true
		clientCmd := exec.CommandContext(ctx, "pnpm", "dev")
		clientCmd.Dir = projectRoot
		clientCmd.Stdin = nil
		procs = append(procs,
			devProc{prefix: color.New(color.FgHiCyan).Sprint("[web] "), cmd: clientCmd})
	}

	// If the monorepo includes the Wails desktop client, launch it too — so a
	// single `grit start` at the root brings up every app. Best-effort: skip
	// (with a note) when the Wails toolchain isn't installed, rather than
	// failing the whole command. Non-desktop projects are unaffected.
	desktopDir := filepath.Join(projectRoot, "apps", "desktop")
	desktopIncluded := false
	if _, err := os.Stat(filepath.Join(desktopDir, "wails.json")); err == nil {
		if _, err := exec.LookPath("wails"); err == nil {
			desktopCmd := exec.CommandContext(ctx, "wails", "dev")
			desktopCmd.Dir = desktopDir
			desktopCmd.Stdin = nil
			procs = append(procs, devProc{prefix: color.New(color.FgHiBlue).Sprint("[desktop] "), cmd: desktopCmd})
			desktopIncluded = true
		} else {
			color.New(color.FgYellow).Println("  apps/desktop found, but 'wails' isn't on PATH — skipping the desktop app.")
			color.New(color.FgHiBlack).Println("  Install Wails (https://wails.io) to launch it with grit start.")
		}
	}

	switch {
	case desktopIncluded:
		cHeading.Println("\n  Starting API + web + desktop in parallel...")
	case hasFrontend:
		cHeading.Println("\n  Starting API + client apps in parallel...")
	default:
		cHeading.Println("\n  Starting the API...")
	}
	color.New(color.FgHiBlack).Println("  " + apiNote)
	color.New(color.FgHiBlack).Println("  Press Ctrl+C to stop everything.")
	fmt.Println()

	return runDevProcs(ctx, cancel, procs)
}

// devProc is one child in the parallel dev runner.
type devProc struct {
	prefix string
	cmd    *exec.Cmd
}

// runDevProcs starts every process, streams their prefixed output onto one
// terminal, forwards Ctrl+C / SIGTERM to all of them, and when any one exits
// (or the user interrupts) shuts the rest down so they leave together.
func runDevProcs(ctx context.Context, cancel context.CancelFunc, procs []devProc) error {
	var outWg sync.WaitGroup
	started := make([]*exec.Cmd, 0, len(procs))

	// Everything these processes print also goes to .grit/logs/dev.log, so
	// that something other than a person can read it.
	//
	// A Grit application logs to stderr, which is right for a container and
	// leaves an agent with nothing to look at. Best effort on purpose: a log
	// that cannot be opened must never stop the dev servers, so Open returning
	// an error is noted and ignored, and a nil writer is usable and does
	// nothing.
	var devLog *devlog.Writer
	if root, err := scaffold.FindProjectRoot(); err == nil {
		if w, err := devlog.Open(root); err == nil {
			devLog = w
			defer devLog.Close()
			color.New(color.FgHiBlack).Printf("  Recording output to %s\n", devlog.Dir+"/"+devlog.Name)
		}
	}

	for _, p := range procs {
		out, _ := p.cmd.StdoutPipe()
		errPipe, _ := p.cmd.StderrPipe()
		if err := p.cmd.Start(); err != nil {
			for _, s := range started {
				_ = killProcess(s)
			}
			return fmt.Errorf("starting process: %w", err)
		}
		started = append(started, p.cmd)
		outWg.Add(2)
		go prefixCopy(&outWg, p.prefix, out, os.Stdout, devLog)
		go prefixCopy(&outWg, p.prefix, errPipe, os.Stderr, devLog)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	// One waiter per process. doneCh is buffered to len(started) so no send
	// ever blocks (Wait is called exactly once per process).
	var procWg sync.WaitGroup
	doneCh := make(chan error, len(started))
	for _, c := range started {
		c := c
		procWg.Add(1)
		go func() { doneCh <- c.Wait(); procWg.Done() }()
	}

	select {
	case <-sigCh:
		color.New(color.FgHiBlack).Println("\n  Caught Ctrl+C — stopping all apps...")
	case err := <-doneCh:
		if err != nil {
			color.New(color.FgHiYellow).Printf("\n  A process exited: %v — stopping the rest.\n", err)
		} else {
			color.New(color.FgHiBlack).Println("\n  A process exited — stopping the rest.")
		}
	}

	// Polite Interrupt first, then cancel the context (kills on most platforms).
	for _, c := range started {
		if c.Process != nil {
			_ = c.Process.Signal(os.Interrupt)
		}
	}
	cancel()

	procWg.Wait()
	outWg.Wait()
	return nil
}

// prefixCopy streams r line-by-line into w, prefixing every line with
// prefix. Used so the API and the client share one terminal without the
// developer guessing whose output is whose.
// prefixCopy writes each line to the terminal and, when there is one, to the
// run's log.
//
// The log gets the line without the colour prefix: an agent reading it back
// should not have to strip ANSI escapes, and the process name is more useful
// as plain text than as a colour.
func prefixCopy(wg *sync.WaitGroup, prefix string, r io.Reader, w io.Writer, log *devlog.Writer) {
	defer wg.Done()
	plain := stripANSI(prefix)
	scanner := bufio.NewScanner(r)
	// Default token cap is 64 KB which truncates fat lines from webpack /
	// turbo. Lift it so we don't lose error messages.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		fmt.Fprintln(w, prefix+line)
		if log != nil {
			// The whole line, not just the prefix.
			//
			// Stripping only the prefix left Vite's and turbo's own colour
			// codes in the file, so the thing written for a reader that cannot
			// see colour was full of escape sequences. Checked by reading the
			// log rather than by assuming the prefix was the only source.
			fmt.Fprintln(log, plain+stripANSI(line))
		}
	}
}

// ansiEscape matches the colour codes the prefixes carry.
var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(s string) string { return ansiEscape.ReplaceAllString(s, "") }

// killProcess sends SIGINT then falls back to Kill if the process is
// still alive — used in error paths where we never even got both
// children to Start.
func killProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	_ = cmd.Process.Signal(os.Interrupt)
	return cmd.Process.Kill()
}

func compileCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "compile",
		Short: "Build desktop application executable",
		Long:  "Compile the Wails desktop app into a distributable binary. Only available in desktop projects.",
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := project.DetectProject()
			if err != nil {
				return fmt.Errorf("not inside a Grit project: %w", err)
			}
			if info.Type != project.ProjectDesktop {
				return fmt.Errorf("grit compile is only available in desktop projects (wails.json not found)")
			}

			printLogo()
			cHeading.Println("\n  Building desktop executable...")

			c := exec.Command("wails", "build")
			c.Dir = info.Root
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin
			return c.Run()
		},
	}
}

func studioCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "studio",
		Short: "Open GORM Studio database browser",
		Long:  "Launch GORM Studio at http://localhost:8080/studio. For web projects, ensure your API server is running first. For desktop, starts the studio server and opens the browser.",
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := project.DetectProject()
			if err != nil {
				return fmt.Errorf("not inside a Grit project: %w", err)
			}

			printLogo()

			if info.Type == project.ProjectDesktop {
				cHeading.Println("\n  Starting GORM Studio...")

				c := exec.Command("go", "run", "cmd/studio/main.go")
				c.Dir = info.Root
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				c.Stdin = os.Stdin
				return c.Run()
			}

			// Web project — open browser
			gray := color.New(color.FgHiBlack)
			gray.Println("\n  GORM Studio is available at http://localhost:8080/studio")
			gray.Println("  Make sure your API server is running (grit start server)")

			openURL("http://localhost:8080/studio")
			return nil
		},
	}
}

func startClientCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "client",
		Short: "Start frontend apps (web, admin, expo)",
		Long:  "Runs 'pnpm dev' from the project root to start all frontend apps via Turborepo.",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			cHeading.Println("\n  Starting client apps...")

			c := exec.Command("pnpm", "dev")
			c.Dir = root
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin

			return c.Run()
		},
	}
}

func startServerCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "server",
		Short: "Start the Go API server",
		Long:  "Runs the Go API server. Uses 'air' when it's on PATH (so .go file edits hot-reload), falls back to 'go run cmd/server/main.go' otherwise.",
		RunE: func(cmd *cobra.Command, args []string) error {
			apiDir, err := findAPIDir()
			if err != nil {
				return err
			}
			cHeading.Println("\n  Starting API server...")

			// Go hot-reload via air, bundled through `go run` (no install).
			bin, args2, note := apiHotReloadArgv()
			color.New(color.FgHiBlack).Println("  " + note)

			c := exec.Command(bin, args2...)
			c.Dir = apiDir
			c.Stdin = os.Stdin

			// An --api project starts no other way, so without this it had no
			// dev log at all and `grit logs` had nothing to read.
			root, rootErr := scaffold.FindProjectRoot()
			if rootErr == nil {
				defer teeToDevLog(c, root, "api")()
			} else {
				c.Stdout, c.Stderr = os.Stdout, os.Stderr
			}

			return c.Run()
		},
	}
}

func syncCmd() *cobra.Command {
	var check bool

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync Go types to TypeScript types and Zod schemas",
		Long: `Parse Go model files and regenerate TypeScript types and Zod schemas in packages/shared.

With --check it writes nothing and exits non-zero if packages/shared is not
what the models imply, which is the form to run in CI: a field added to a
model and never synced otherwise passes the build and reaches a client as
undefined.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			// --check first, and before the manifest session: it writes
			// nothing, so it has nothing to record, and starting a session
			// for it would make a read-only command take the project lock.
			if check {
				drift, err := generate.SyncCheck()
				if err != nil {
					return err
				}
				if !generate.PrintSyncCheck(drift) {
					cmd.SilenceUsage = true
					return fmt.Errorf("packages/shared does not match the Go models")
				}
				return nil
			}

			// Record what it writes. Without this the manifest kept the hash
			// the generator wrote, the bytes on disk no longer matched it,
			// and every file sync had ever rewritten read as hand-edited:
			// `grit upgrade` then refused to update it, so the shared types
			// and schemas of any project that had run sync were quietly
			// excluded from framework fixes.
			//
			// Not fatal when it cannot start. A project with no manifest
			// predates one, and sync still has work to do.
			if root, err := scaffold.FindProjectRoot(); err == nil {
				if release, startErr := manifest.Start(root, scaffold.DefaultVersion, "sync"); startErr == nil {
					defer func() {
						if saveErr := release(); saveErr != nil {
							fmt.Printf("  ⚠ could not record what sync wrote: %v\n", saveErr)
						}
					}()
				}
			}
			return generate.Sync()
		},
	}
	cmd.Flags().BoolVar(&check, "check", false,
		"report what sync would change and exit non-zero, writing nothing")
	cmd.AddCommand(syncDoctorCmd())
	return cmd
}

// syncDoctorCmd is `grit sync doctor`.
//
// Everything it checks is something that fails silently. A field allowlist
// naming a column that does not exist does not error: it excludes the real
// column, and clients mirror rows with the value missing. A model without a
// Version field cannot detect a conflict, so it takes whichever write landed
// last and nobody is told. None of that appears in a build or a request log,
// which is exactly why it needs a command.
func syncDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check the project's offline sync configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}

			report, err := generate.SyncDoctor(root)
			if err != nil {
				return err
			}

			red := color.New(color.FgHiRed)
			yellow := color.New(color.FgHiYellow)
			cyan := color.New(color.FgHiCyan)
			green := color.New(color.FgHiGreen)
			gray := color.New(color.FgHiBlack)

			fmt.Println()
			cyan.Printf("  Sync configuration: %d model(s) registered\n", len(report.Registered))
			if len(report.Registered) > 0 {
				gray.Printf("    %s\n", strings.Join(report.Registered, ", "))
			}
			fmt.Println()

			for _, f := range report.Findings {
				label, printer := "info", gray
				switch f.Level {
				case "error":
					label, printer = "error", red
				case "warning":
					label, printer = "warning", yellow
				}
				if f.Model != "" {
					printer.Printf("  %s  %s: %s\n", label, f.Model, f.Message)
				} else {
					printer.Printf("  %s  %s\n", label, f.Message)
				}
				if f.Fix != "" {
					gray.Printf("         %s\n", f.Fix)
				}
			}

			if len(report.Findings) == 0 {
				green.Println("  Everything checks out.")
			}
			fmt.Println()

			if report.Errors() > 0 {
				return fmt.Errorf("%d problem(s) will stop sync working correctly", report.Errors())
			}
			if report.Warnings() > 0 {
				yellow.Printf("  %d warning(s). Nothing is broken, but read them.\n\n", report.Warnings())
			}
			return nil
		},
	}
}

func openURL(url string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		exec.Command("open", url).Start()
	default:
		exec.Command("xdg-open", url).Start()
	}
}

// printLogo draws the wordmark. Three commands show it: grit new, grit version
// and grit on its own. Everything else opens with printHeader, because a
// banner on every command is a banner nobody reads.
func printLogo() {
	fmt.Print(ui.Wordmark(version))
}

// printHeader is the one-line opening for every other command:
//
//	░▒▓█ grit migrate  v3.387.0 · sqlite
//
// meta is whatever is worth knowing before the output starts, such as which
// database the command is about to talk to.
func printHeader(command string, meta ...string) {
	detail := "v" + version
	for _, m := range meta {
		if m != "" {
			detail += " · " + m
		}
	}
	fmt.Println()
	fmt.Println(ui.Header(command, detail))
	fmt.Println()
}

// printSuccess is the last thing grit new prints: what was made, then what to
// do next, then where everything listens.
//
// The shape is from the style guide: a result line carrying the facts, a
// command column with muted comments beside it, and one faint rule above the
// URL table and nowhere else.
func printSuccess(name string, opts scaffold.Options, took time.Duration, depsInstalled bool) {
	fmt.Println()

	// What it is, in the detail rather than in six lines of prose.
	detail := []string{architectureLabel(opts)}
	// The theme paints auth pages and a dashboard, so it is a fact about a
	// project that has a frontend and noise on one that does not.
	if opts.Theme != "" && opts.Architecture != scaffold.ArchAPI {
		detail = append(detail, strings.ToUpper(opts.Theme[:1])+opts.Theme[1:])
	}
	if opts.DBProvider != "" {
		detail = append(detail, opts.DBProvider)
	}
	if d := ui.Duration(took); d != "" {
		detail = append(detail, d)
	}
	fmt.Println(ui.Result("Created", name, strings.Join(detail, " · ")))
	fmt.Println()

	fmt.Println(ui.Section("Next steps"))
	fmt.Println()

	type step struct{ cmd, note string }
	steps := []step{}
	if !opts.InPlace {
		steps = append(steps, step{"cd " + name, ""})
	}
	// First, when it applies, because everything below it needs a go.sum and
	// will fail without one. The scaffold already said this where it happened;
	// that line is a hundred lines up by now (review 2.12).
	if dir := scaffold.DependenciesPending(); dir != "" {
		steps = append(steps, step{"go mod tidy", "in " + dir + ": this did not resolve, and the rest needs it"})
	}
	if opts.DBProvider == "postgres" || opts.DBProvider == "mysql" {
		// Only worth saying when something actually has to be started: with
		// sqlite there is no server, and the line was a detour.
		steps = append(steps, step{"docker compose up -d", "Postgres, Redis, MinIO, Mailhog"})
	}
	// Only when it is still to do. Printing it after it has just run is how
	// somebody comes to believe a command did not work.
	if opts.ShouldIncludeFrontend() && !depsInstalled {
		steps = append(steps, step{"pnpm install", "frontend deps, one time"})
	}
	steps = append(steps,
		step{"grit migrate", "create database tables"},
		step{"grit seed", "sample data, optional"},
	)
	if opts.Architecture == scaffold.ArchAPI {
		steps = append(steps, step{"grit start server", "run the API"})
	} else {
		steps = append(steps, step{"grit start", "run everything"})
	}
	if opts.ShouldIncludeExpo() {
		steps = append(steps, step{"grit start expo", "run the Expo app"})
	}

	column := 0
	for _, s := range steps {
		if n := len([]rune(s.cmd)); n > column {
			column = n
		}
	}
	for _, s := range steps {
		fmt.Println(ui.Command(s.cmd, s.note, column+4))
	}

	fmt.Println()
	fmt.Println(ui.Rule(52))

	type link struct{ label, href string }
	links := []link{
		{"API", "http://localhost:8080"},
		{"API docs", "http://localhost:8080/docs"},
		{"GORM Studio", "http://localhost:8080/studio"},
		{"Sentinel", "http://localhost:8080/sentinel/ui"},
	}
	if opts.ShouldIncludeWeb() {
		links = append(links, link{"Web app", "http://localhost:3000"})
	}
	if opts.ShouldIncludeAdmin() {
		links = append(links, link{"Admin", "http://localhost:3001"})
	}
	if opts.ShouldIncludeSingleSPA() {
		links = append(links, link{"Frontend", "http://localhost:5173"})
	}
	if opts.ShouldIncludeExpo() {
		links = append(links, link{"Expo", "exp://localhost:8081"})
	}
	if opts.ShouldIncludeDesktop() {
		links = append(links, link{"Desktop", "wails dev, from apps/desktop"})
	}
	if opts.ShouldIncludeDocs() {
		links = append(links, link{"Docs", "http://localhost:3002"})
	}
	// The services docker compose starts. Not listed when nothing starts them.
	if opts.DBProvider == "postgres" {
		links = append(links, link{"PostgreSQL", "localhost:5434"})
	}
	if opts.DBProvider == "mysql" {
		links = append(links, link{"MySQL", "localhost:3308"})
	}
	links = append(links,
		link{"Redis", "localhost:6380"},
		link{"MinIO", "http://localhost:9003"},
		link{"Mailhog", "http://localhost:8025"},
	)

	labelColumn := 0
	for _, l := range links {
		if n := len([]rune(l.label)); n > labelColumn {
			labelColumn = n
		}
	}
	for _, l := range links {
		fmt.Println(ui.URL(l.label, l.href, labelColumn+3))
	}
	fmt.Println()
}

// architectureLabel is the shape in a word, for the result line.
func architectureLabel(opts scaffold.Options) string {
	if opts.Full {
		return "Full"
	}
	switch opts.Architecture {
	case scaffold.ArchSingle:
		return "Single"
	case scaffold.ArchDouble:
		return "Double"
	case scaffold.ArchTriple:
		return "Triple"
	case scaffold.ArchAPI:
		return "API only"
	case scaffold.ArchMobile:
		return "Mobile"
	default:
		return string(opts.Architecture)
	}
}

// newDesktopCmd is the same project as `grit new <name> --desktop`, by a second
// name. A genuine double, and the only one the CLI review found: `update` and
// `upgrade` replace different things, `version` and `versions` answer different
// questions, and `--single` is documented shorthand.
//
// Deprecated rather than deleted. Somebody has this in a README or a Makefile,
// and a command that stops existing is a worse answer than one that works and
// says what to use instead. Cobra prints the message on every run and keeps the
// command out of `--help`, which is the behaviour this wants: discoverable only
// to somebody who already typed it (grit#157).
func newDesktopCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "new-desktop <project-name>",
		Short: "Create a new Wails desktop application (deprecated: use grit new --desktop)",
		Long: "Scaffold a standalone desktop app with Go backend (Wails), React frontend, SQLite/PostgreSQL, and local auth.\n\n" +
			"Deprecated. `grit new <name> --desktop` does the same thing and is the one\n" +
			"documented way. This name still works and will be removed no sooner than\n" +
			"v4.0.0; the deprecation policy is at https://gritframework.com/docs/versioning#deprecation.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			projectName := args[0]

			if err := scaffold.ValidateProjectName(projectName); err != nil {
				return err
			}

			printLogo()
			cHeading.Printf("\n  Creating new Grit desktop app: %s\n\n", projectName)

			opts := scaffold.DesktopOptions{
				ProjectName: projectName,
			}

			if err := scaffold.RunDesktop(opts); err != nil {
				color.Red("\n  Error: %v\n", err)
				return err
			}

			printDesktopSuccess(projectName)
			return nil
		},
	}

	// Printed to stderr by cobra on every run, so a script that pipes stdout
	// still shows it to the person who runs the script.
	cmd.Deprecated = "use `grit new <project-name> --desktop` instead. " +
		"This name will be removed no sooner than v4.0.0."

	return cmd
}

func printDesktopSuccess(name string) {
	green := color.New(color.FgHiGreen, color.Bold)
	white := color.New(color.FgWhite)
	cyan := color.New(color.FgHiCyan)
	gray := color.New(color.FgHiBlack)

	fmt.Println()
	green.Println("  ✓ Desktop app created successfully!")
	fmt.Println()

	white.Println("  Next steps:")
	fmt.Println()
	cyan.Printf("    cd %s\n", name)
	cyan.Println("    wails dev")
	fmt.Println()

	gray.Println("  ─────────────────────────────────────")
	gray.Printf("  Desktop App:  http://localhost:34115  (Wails dev window)\n")
	gray.Printf("  Embedded API: http://127.0.0.1:34999  (curl / other clients)\n")
	gray.Printf("  Database:     SQLite (%s.db)\n", name)
	gray.Println("  ─────────────────────────────────────")
	fmt.Println()

	gray.Println("  To build a distributable installer:")
	cyan.Println("    grit package")
	fmt.Println()
}

// ── grit routes ──────────────────────────────────────────────────────────────

func routesCmd() *cobra.Command {
	var write bool
	var check bool
	var strict bool
	cmd := &cobra.Command{
		Use:   "routes",
		Short: "List all registered API routes",
		Long: `Parse the route files and display every registered HTTP route with its
method, path, handler and middleware group.

With --write, rewrite internal/access/registry.go from the same parse. That
table is what the admin's routes screen and the MCP route tool read to say
which permission guards a route, and it is generated rather than discovered
because gin exposes a route's last handler and nothing in front of it.

Use --write after editing a guard by hand:

    m.Protected.POST("/pipelines", middleware.RequireRole("ADMIN", "perm:pipelines.create"), h.Create)
    grit routes --write

grit generate and grit remove already refresh it, and grit upgrade refreshes
it along with everything else. This is the narrow one, for when the only thing
that changed is a guard you wrote yourself.

With --check, exit non-zero when a route you wrote stands behind
authentication and demands no permission. Forgetting one makes a route MORE
permissive, which is the wrong way round, so this turns "somebody forgot" into
a failing build. Declare it on the route:

    m.Staff.POST("/payslips/:id/email", perm("payroll.edit"), h.EmailOne)

or say why it needs none:

    m.Protected.GET("/notifications", openToAnySignedIn("scoped to the caller"), h.List)

--check looks at the routes in files Grit did not write, because a generated
project has 67 routes that are legitimately the caller's own things and asking
each to declare a permission would be 67 false positives. --strict checks every
route, for a project willing to annotate those too.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("getting working directory: %w", err)
			}

			if check || strict {
				cmd.SilenceUsage = true
				return runRouteCheck(cwd, strict)
			}

			routesFile, err := routeparser.FindRoutesFile(cwd)
			if err != nil {
				return err
			}

			routes, err := routeparser.ParseProject(routesFile)
			if err != nil {
				return err
			}
			cHeading.Printf("\n  API Routes (%s)\n\n", routesFile)

			fmt.Println(routeparser.FormatTable(routes))

			if !write {
				return nil
			}

			root, err := findProjectRoot()
			if err != nil {
				return err
			}
			res, err := accessgen.Generate(root)
			if err != nil {
				return fmt.Errorf("writing the access table: %w", err)
			}
			switch {
			case res.Path == "":
				cMuted.Println("  This project has no internal/access table to write.")
			case res.Changed:
				cOK.Printf("  ✓ %s now covers %d routes\n\n", res.Path, res.Routes)
			default:
				cMuted.Printf("  %s was already current (%d routes).\n\n", res.Path, res.Routes)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&write, "write", false,
		"rewrite internal/access/registry.go from the route files")
	cmd.Flags().BoolVar(&check, "check", false,
		"exit non-zero when a route you wrote declares no permission")
	cmd.Flags().BoolVar(&strict, "strict", false,
		"with --check, include the routes in files Grit wrote")
	return cmd
}

// runRouteCheck reports the routes that stand behind authentication and demand
// nothing, which is the failure grit#179 asked for: forgetting a guard makes a
// route more permissive, so the mistake nobody notices is the costly one.
func runRouteCheck(cwd string, strict bool) error {
	root, err := findProjectRoot()
	if err != nil {
		return err
	}
	res, err := routeparser.Check(root, strict)
	if err != nil {
		return err
	}

	scope := "the routes you wrote"
	if strict {
		scope = "every route"
	}
	cHeading.Printf("\n  Route permissions (%s)\n\n", scope)

	if !res.ManifestKnown && !strict {
		cMuted.Println("  This project has no manifest entries for its route files, so Grit's own")
		cMuted.Println("  routes cannot be told from yours. Nothing was checked. Run with --strict")
		cMuted.Println("  to check every route, or `grit upgrade` to record what Grit wrote.")
		fmt.Println()
		return nil
	}

	if res.OK() {
		cOK.Printf("  \u2713 %d route(s) checked, every one declares what it requires\n\n", res.Checked)
		return nil
	}

	for _, f := range res.Undeclared {
		where := f.File
		if where == "" {
			where = "an unknown file"
		}
		cErr.Printf("  \u2717 %-6s %s\n", f.Route.Method, f.Route.Path)
		cMuted.Printf("      %s  \u2192  %s\n", where, f.Route.Handler)
	}

	fmt.Println()
	cErr.Printf("  %d route(s) stand behind authentication and demand no permission.\n", len(res.Undeclared))
	cMuted.Println("  Any signed-in account can reach them, which with open registration is anybody.")
	fmt.Println()
	cMuted.Println("  Declare what each one needs:")
	cMuted.Println("      m.Staff.POST(\"/payslips/:id/email\", perm(\"payroll.edit\"), h.EmailOne)")
	fmt.Println()
	cMuted.Println("  Or say why it needs none, which is a real answer for a route whose")
	cMuted.Println("  handler scopes every row to the caller:")
	cMuted.Println("      m.Protected.GET(\"/notifications\", openToAnySignedIn(\"scoped to the caller\"), h.List)")
	fmt.Println()

	return fmt.Errorf("%d route(s) declare no permission", len(res.Undeclared))
}

// ── grit down / grit up ─────────────────────────────────────────────────────

func downCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "down",
		Short: "Put the application in maintenance mode",
		Long:  "Creates a .maintenance file that triggers the maintenance middleware, returning 503 for all requests.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}

			if maintenance.IsEnabled(cwd) {
				color.Yellow("\n  Application is already in maintenance mode.\n")
				return nil
			}

			if err := maintenance.Enable(cwd); err != nil {
				return err
			}

			color.New(color.FgHiYellow, color.Bold).Println("\n  Application is now in maintenance mode.")
			color.New(color.FgHiBlack).Println("  All requests will receive 503 Service Unavailable.")
			color.New(color.FgHiBlack).Println("  Run 'grit up' to bring it back online.")
			fmt.Println()
			return nil
		},
	}
}

func upCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "up",
		Short: "Bring the application back online",
		Long:  "Removes the .maintenance file, allowing normal request handling to resume.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}

			if err := maintenance.Disable(cwd); err != nil {
				return err
			}

			color.New(color.FgHiGreen, color.Bold).Println("\n  Application is back online!")
			color.New(color.FgHiBlack).Println("  Normal request handling has resumed.")
			fmt.Println()
			return nil
		},
	}
}

// ── grit deploy ──────────────────────────────────────────────────────────────

func deployCmd() *cobra.Command {
	var host, port, keyFile, domain, appPort string
	var envFile, healthPath string
	var keepReleases int
	var rollbackDeploy bool
	var railway, railwayProvision, railwayNoDomain, dryRun bool
	var railwayService, railwayEnv string
	var k8s bool
	var k8sNamespace, k8sImage, k8sWebImage, k8sAdminImage, k8sOut string
	var k8sReplicas int

	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy application to a remote server, or to Railway",
		// A missing Railway CLI is not a usage error, and printing the flag
		// list under the instructions for fixing it buries them.
		SilenceUsage: true,
		Long: "Build the application, upload via SSH, configure systemd service, and optionally set up Caddy reverse proxy with auto-TLS.\n\n" +
			"With --railway, deploy to Railway instead: link the project, push the variables from .env, upload the API and generate a URL.",
		RunE: func(cmd *cobra.Command, args []string) error {
			printLogo()

			if k8s {
				return writeKubernetesManifests(k8sConfigFromFlags(
					k8sNamespace, k8sImage, k8sWebImage, k8sAdminImage, k8sOut, k8sReplicas))
			}

			if railway {
				return deploy.Railway(deploy.RailwayConfig{
					Service:     railwayService,
					Environment: railwayEnv,
					Provision:   railwayProvision,
					Domain:      !railwayNoDomain,
					DryRun:      dryRun,
				})
			}

			// Try to detect app name from go.mod or grit.config
			// Where the Go module is, which is not where the user is standing in
			// any layout but the oldest single. Deploy read go.mod from the working
			// directory: from a monorepo root that is a file which does not exist,
			// so the app was named "grit-app" and the build then failed on "go.mod
			// file not found" after announcing the deploy.
			apiDir, err := findAPIDir()
			if err != nil {
				return err
			}

			appName := "grit-app"
			if data, err := os.ReadFile(filepath.Join(apiDir, "go.mod")); err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					if strings.HasPrefix(line, "module ") {
						parts := strings.Fields(line)
						if len(parts) >= 2 {
							// A monorepo's module is "<project>/apps/api", whose base
							// is "api": the systemd unit, the remote directory and the
							// binary were all called that, so two Grit projects on one
							// server would have overwritten each other.
							module := strings.TrimSuffix(parts[1], "/apps/api")
							appName = filepath.Base(module)
						}
						break
					}
				}
			}

			// Fall back to env vars if flags not set
			if host == "" {
				host = os.Getenv("DEPLOY_HOST")
			}
			if keyFile == "" {
				keyFile = os.Getenv("DEPLOY_KEY_FILE")
			}
			if domain == "" {
				domain = os.Getenv("DEPLOY_DOMAIN")
			}

			// The frontend to build before the binary, for a project whose binary
			// embeds one. Only a single project does: a monorepo's frontends are
			// Next.js apps with their own hosting, and building them here would do
			// nothing for the binary being uploaded.
			webDir := ""
			if projectRoot, rootErr := scaffold.FindProjectRoot(); rootErr == nil {
				// The .env the release gets, resolved against the project rather
				// than the working directory. A monorepo keeps it at the root and
				// a single keeps it beside the module, and deploy run from a
				// subdirectory would otherwise find neither.
				if envFile == "" {
					for _, candidate := range []string{
						filepath.Join(apiDir, ".env"),
						filepath.Join(projectRoot, ".env"),
					} {
						if statOK(candidate) {
							envFile = candidate
							break
						}
					}
				}
				switch {
				case statOK(filepath.Join(apiDir, "web", "index.html")):
					webDir = projectRoot
				case statOK(filepath.Join(projectRoot, "frontend", "package.json")) &&
					!statOK(filepath.Join(projectRoot, "apps")):
					webDir = filepath.Join(projectRoot, "frontend")
				}
			}

			cfg := deploy.Config{
				Host:       host,
				Port:       port,
				KeyFile:    keyFile,
				AppName:    appName,
				Domain:     domain,
				AppPort:    appPort,
				APIDir:     apiDir,
				WebDir:     webDir,
				EnvFile:    envFile,
				Keep:       keepReleases,
				Rollback:   rollbackDeploy,
				HealthPath: healthPath,
				DryRun:     dryRun,
			}
			if rollbackDeploy {
				cHeading.Printf("\n  Rolling %s back on %s\n\n", appName, host)
			} else {
				cHeading.Printf("\n  Deploying %s to %s\n\n", appName, host)
			}

			if err := deploy.Run(cfg); err != nil {
				color.Red("\n  Deploy failed: %v\n", err)
				return err
			}

			// A dry run deployed nothing, and saying otherwise is the one thing a
			// dry run must not do: it printed "Deployment successful! Live at:
			// https://..." directly under a plan that had just said nothing was run.
			if dryRun {
				return nil
			}

			green := color.New(color.FgHiGreen, color.Bold)
			if rollbackDeploy {
				green.Println("\n  Rolled back.")
				return nil
			}
			green.Println("\n  Deployment successful!")
			if domain != "" {
				color.New(color.FgHiBlack).Printf("  Live at: https://%s\n\n", domain)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&host, "host", "", "SSH host (e.g. user@server.com) or DEPLOY_HOST env var")
	cmd.Flags().StringVar(&port, "port", "22", "SSH port")
	cmd.Flags().StringVar(&keyFile, "key", "", "Path to SSH private key or DEPLOY_KEY_FILE env var")
	cmd.Flags().StringVar(&domain, "domain", "", "Domain for Caddy reverse proxy or DEPLOY_DOMAIN env var")
	cmd.Flags().StringVar(&appPort, "app-port", "8080", "Port the app runs on")
	cmd.Flags().StringVar(&envFile, "env-file", "", "Local .env uploaded into the release (default: the API's own .env)")
	cmd.Flags().IntVar(&keepReleases, "keep", 5, "How many old releases to keep on the server")
	cmd.Flags().StringVar(&healthPath, "health-path", "/api/health", "Path probed after the restart; a release that fails it is rolled back")
	cmd.Flags().BoolVar(&rollbackDeploy, "rollback", false, "Put the previous release back, without building or uploading anything")

	cmd.Flags().BoolVar(&railway, "railway", false, "Deploy to Railway instead of a server over SSH")
	cmd.Flags().StringVar(&railwayService, "service", "api", "Railway service to deploy into")
	cmd.Flags().StringVar(&railwayEnv, "environment", "", "Railway environment (default: the project's own)")
	cmd.Flags().BoolVar(&railwayProvision, "provision", false, "Add Postgres and Redis, and point DATABASE_URL and REDIS_URL at them")
	cmd.Flags().BoolVar(&railwayNoDomain, "no-domain", false, "Skip generating a public URL")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print every command that would run, and run none of them")

	cmd.Flags().BoolVar(&k8s, "k8s", false, "Write Kubernetes manifests into deploy/k8s instead of deploying")
	cmd.Flags().StringVar(&k8sNamespace, "k8s-namespace", "", "Namespace for the manifests (default: the app name)")
	cmd.Flags().StringVar(&k8sImage, "k8s-image", "", "API image, with its tag (default: <app>-api:latest)")
	cmd.Flags().StringVar(&k8sWebImage, "k8s-web-image", "", "Web image; defaults to <app>-web:<api tag> when the project has a web app")
	cmd.Flags().StringVar(&k8sAdminImage, "k8s-admin-image", "", "Admin image; defaults to <app>-admin:<api tag> when the project has an admin app")
	cmd.Flags().StringVar(&k8sOut, "k8s-out", "", "Where to write them (default: deploy/k8s)")
	cmd.Flags().IntVar(&k8sReplicas, "k8s-replicas", 2, "Starting API replicas, and the HPA floor")

	return cmd
}

// k8sConfigFromFlags reads the project and fills in everything the flags
// did not say.
//
// The frontends are detected by looking for the Dockerfile that would build
// them rather than by reading grit.json's architecture, because what decides
// whether a Deployment can exist is whether there is an image to run, and an
// older project may have no grit.json at all.
func k8sConfigFromFlags(namespace, image, webImage, adminImage, out string, replicas int) deploy.K8sConfig {
	cfg := deploy.K8sConfig{
		Namespace:  namespace,
		Image:      image,
		WebImage:   webImage,
		AdminImage: adminImage,
		OutDir:     out,
		Replicas:   replicas,
	}

	root, err := scaffold.FindProjectRoot()
	if err != nil {
		return cfg
	}
	cfg.AppName = filepath.Base(root)
	if cfg.OutDir == "" {
		cfg.OutDir = filepath.Join(root, "deploy", "k8s")
	}
	if cfg.Image == "" {
		cfg.Image = cfg.AppName + "-api:latest"
	}

	// The frontends take the API's tag, so one deploy ships one version of
	// everything rather than a new API against last week's admin.
	tag := "latest"
	if i := strings.LastIndex(cfg.Image, ":"); i >= 0 && !strings.Contains(cfg.Image[i:], "/") {
		tag = cfg.Image[i+1:]
	}
	for _, app := range []struct {
		dir   string
		field *string
	}{
		{"web", &cfg.WebImage},
		{"admin", &cfg.AdminImage},
	} {
		if *app.field != "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, "apps", app.dir, "Dockerfile")); err == nil {
			*app.field = cfg.AppName + "-" + app.dir + ":" + tag
		}
	}

	// APP_URL in the project's .env is the one place a project already says
	// what it is called from outside, so the Ingress host comes from there
	// rather than from a flag nobody would remember to pass.
	cfg.Domain = domainFromEnv(root)
	return cfg
}

// domainFromEnv reads the host out of APP_URL, or returns empty.
func domainFromEnv(root string) string {
	data, err := os.ReadFile(filepath.Join(root, ".env")) // #nosec G304 -- the project's own .env
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		value, ok := strings.CutPrefix(line, "APP_URL=")
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		value = strings.TrimPrefix(strings.TrimPrefix(value, "https://"), "http://")
		host, _, _ := strings.Cut(value, "/")
		host, _, _ = strings.Cut(host, ":")
		// localhost is what a development .env says, and an Ingress for it
		// is an Ingress nobody can reach.
		if host == "" || host == "localhost" || strings.HasPrefix(host, "127.") {
			return ""
		}
		return host
	}
	return ""
}

// writeKubernetesManifests runs the generator and reports what it wrote.
func writeKubernetesManifests(cfg deploy.K8sConfig) error {
	fmt.Println()
	fmt.Printf("  Kubernetes manifests for %s\n\n", cfg.AppName)
	return deploy.Kubernetes(cfg)
}

// upgradeInstalledPlugins updates every plugin this project has installed, with
// the same rule as the rest of an upgrade: a file you have edited is left as it
// is and reported. Never fatal, because the scaffold upgrade has already
// happened and a plugin that cannot be updated is not a reason to fail it.
func upgradeInstalledPlugins() {
	ctx, err := pluginContext()
	if err != nil {
		return // not a project with plugins, or no grit.json: nothing to do
	}
	lock, err := plugin.LoadLock(ctx.Root)
	if err != nil || len(lock.Installed()) == 0 {
		return
	}

	cyan := color.New(color.FgHiCyan)
	fmt.Println()
	cyan.Println("  Plugins:")
	for _, name := range lock.Installed() {
		record, ok := lock.Find(name)
		if !ok {
			continue
		}
		// Through the same reloader `grit plugin update` uses, so a plugin
		// installed from a repository is updated here too. This loop used to
		// call plugin.Get and refuse everything that was not built in, which
		// is grit#344 in the command people actually run.
		p, cleanup, err := reloadInstalled(record, "", "")
		if err != nil {
			// Only reachable for a lockfile written before sources were
			// recorded. The message names the one command that fixes it, and
			// its first line is enough here: an upgrade lists every plugin and
			// six lines of explanation per plugin is not a list any more.
			fmt.Printf("    %s %s\n", color.YellowString("⚠"), firstLine(err))
			fmt.Printf("      %s\n", color.New(color.Faint).Sprintf(
				"fix: grit plugin update %s --from <repository URL or directory>", name))
			continue
		}
		res, err := plugin.UpdateWith(ctx, p, plugin.UpdateOptions{})
		cleanup()
		if err != nil {
			fmt.Printf("    %s %s: %v\n", color.YellowString("⚠"), name, err)
			continue
		}
		printUpdate(res)
		printMoved(p.Source, res)
	}
}

// resolveUniqueColumns turns --unique into the column names the index covers,
// and refuses the spellings that would produce a model nothing can migrate.
//
// Checked here rather than at migrate time, because a unique index that fails
// to create leaves a resource whose importer silently duplicates every row,
// which is the bug this flag exists to fix (grit#140).
func resolveUniqueColumns(def *generate.ResourceDefinition, unique string) ([]string, error) {
	var cols []string
	seen := map[string]bool{}

	for _, raw := range strings.Split(unique, ",") {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		field := uniqueFieldNamed(def, name)
		if field == nil {
			return nil, fmt.Errorf("--unique names %q, which is not a field of this resource.\n\n"+
				"The columns available are: %s", name, strings.Join(uniqueFieldNames(def), ", "))
		}
		// A column the database cannot index, or can index and should not.
		switch generate.FieldType(field.Type) {
		case generate.FieldManyToMany:
			return nil, fmt.Errorf("--unique names %q, which is a many-to-many relation. "+
				"It has no column on this table: it lives in a join table, and a row's "+
				"uniqueness cannot depend on it", name)
		case generate.FieldMoney:
			return nil, fmt.Errorf("--unique names %q, which is a money field. It is two "+
				"columns, an amount and a currency, and a unique index over a price is "+
				"almost never what somebody means", name)
		case generate.FieldFiles, generate.FieldStringArray:
			return nil, fmt.Errorf("--unique names %q, which stores a list in one column. "+
				"Two rows holding the same values in a different order would be distinct, "+
				"so the index would not mean what it says", name)
		case generate.FieldRichtext:
			return nil, fmt.Errorf("--unique names %q, which is rich text. Most databases "+
				"refuse to index a column that long, and the migration would fail", name)
		}

		key := strings.TrimSuffix(name, "_id")
		if seen[key] {
			return nil, fmt.Errorf("--unique names %q twice", name)
		}
		seen[key] = true
		cols = append(cols, name)
	}

	if len(cols) == 0 {
		return nil, fmt.Errorf("--unique was given no columns")
	}
	return cols, nil
}

// uniqueFieldNamed finds a field by the name --unique used, accepting either
// spelling of a relation: "company" and "company_id" are the same column.
func uniqueFieldNamed(def *generate.ResourceDefinition, name string) *generate.Field {
	want := strings.TrimSuffix(strings.ToLower(name), "_id")
	for i := range def.Fields {
		if strings.TrimSuffix(strings.ToLower(def.Fields[i].Name), "_id") == want {
			return &def.Fields[i]
		}
	}
	return nil
}

// alreadyUniqueOnItsOwn names the columns of a --unique index that are
// already unique by themselves, because their field carries :unique.
//
// A single-column --unique over such a column is the SAME index twice:
//
//	Reference string `gorm:"size:255;uniqueIndex;uniqueIndex:idx_payment_unique,priority:1"`
//
// AutoMigrate creates both, nothing fails, and every insert into the table
// writes a second B-tree for no reason. The tables where a human-readable
// unique reference is wanted are usually a product's highest-insert tables,
// and pg_indexes was the only place it was visible (grit#319).
//
// Over more than one column the two declarations are different indexes, and
// the redundancy runs the other way: a column unique on its own makes any
// composite containing it unviolatable. That is worth saying and not worth
// overruling, because which of the two the caller meant is their decision.
func alreadyUniqueOnItsOwn(def *generate.ResourceDefinition, cols []string) []string {
	var covered []string
	for _, name := range cols {
		field := uniqueFieldNamed(def, name)
		if field != nil && field.Unique {
			covered = append(covered, field.Name)
		}
	}
	return covered
}

// uniqueFieldNames lists what the caller could have named, for the error.
func uniqueFieldNames(def *generate.ResourceDefinition) []string {
	out := make([]string, 0, len(def.Fields))
	for _, f := range def.Fields {
		out = append(out, f.Name)
	}
	return out
}
