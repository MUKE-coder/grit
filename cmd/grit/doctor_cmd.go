package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/MUKE-coder/grit/v3/internal/doctor"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// doctorCmd is `grit doctor`: an audit of the project for the mistakes that do
// not announce themselves.
//
// Separate from `grit sync doctor`, which checks one thing (the offline sync
// configuration) and keeps its own command.
func doctorCmd() *cobra.Command {
	var asJSON bool
	var queryLog string
	var envOnly bool
	var skipNode, skipDocker bool

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Audit the project for silent security and configuration mistakes",
		Long: "Checks the project for the mistakes that do not announce themselves: an\n" +
			"encrypted field with no key, a resource nothing scopes to its owner, a table\n" +
			"shared across organizations, a database browser with no login, dashboard\n" +
			"credentials still at their defaults.\n\n" +
			"Exits non-zero when anything is an error, so CI can run it.\n\n" +
			"Everything it reads is a file, so it needs no database and no running\n" +
			"server. The one exception reads a file a run produced: record one with\n" +
			"GRIT_QUERY_LOG=.grit/queries.jsonl and it reports the same query issued\n" +
			"many times inside one request, which is what an N+1 looks like.\n\n" +
			"grit doctor --env checks the machine instead of a project: whether Go, Node,\n" +
			"pnpm and Docker are installed and new enough, and whether the ports a project\n" +
			"needs are free. It needs no project, so run it before grit new.",
		RunE: func(cmd *cobra.Command, args []string) error {
			// --env answers "is this machine ready", which is a question
			// somebody asks BEFORE there is a project. Looking for a project
			// root first would answer a different question, badly.
			if envOnly {
				return runEnvDoctor(cmd.Context(), asJSON, skipNode, skipDocker)
			}

			root, err := scaffold.FindProjectRoot()
			if err != nil {
				return err
			}
			report, err := doctor.RunWith(root, doctor.Options{QueryLog: queryLog})
			if err != nil {
				return err
			}

			if asJSON {
				out, err := json.MarshalIndent(report, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(out))
				if report.Errors() > 0 {
					os.Exit(1)
				}
				return nil
			}

			red := color.New(color.FgHiRed)
			yellow := color.New(color.FgHiYellow)
			cyan := color.New(color.FgHiCyan)
			green := color.New(color.FgHiGreen)
			gray := color.New(color.FgHiBlack)

			fmt.Println()
			cyan.Printf("  %d checks over %d resource(s)\n", report.Checks, len(report.Resources))
			fmt.Println()

			for _, f := range report.Findings {
				printer, mark := yellow, "⚠"
				if f.Level == "error" {
					printer, mark = red, "✗"
				}
				if f.Resource != "" {
					printer.Printf("  %s %s %s\n", mark, f.Resource, f.Message)
				} else {
					printer.Printf("  %s %s\n", mark, f.Message)
				}
				// The remedy is labelled and coloured, the check id is not.
				//
				// Both used to print in the same gray, one under the other,
				// and the remedy read as metadata: grit#320 was filed saying
				// doctor "names the file but not the remedy" by somebody
				// looking straight at `grit routes --write`. A line nobody
				// sees is a line nobody has.
				if f.Fix != "" {
					cyan.Printf("      fix: ")
					fmt.Printf("%s\n", f.Fix)
				}
				gray.Printf("      (%s)\n", f.Check)
			}

			if len(report.Findings) == 0 {
				green.Println("  ✓ Nothing to report.")
			} else {
				fmt.Println()
				gray.Printf("  %d error(s), %d warning(s)\n", report.Errors(), report.Warnings())
			}
			fmt.Println()

			if report.Errors() > 0 {
				os.Exit(1)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "Print the report as JSON, for CI")
	cmd.Flags().BoolVar(&envOnly, "env", false,
		"Check this MACHINE rather than a project: Go, Node, pnpm, Docker and the ports a "+
			"generated project needs. Run it before grit new; it needs no project")
	cmd.Flags().BoolVar(&skipNode, "no-node", false,
		"With --env: skip Node and pnpm, for an API-only project")
	cmd.Flags().BoolVar(&skipDocker, "no-docker", false,
		"With --env: skip Docker, for a project on SQLite and local storage")
	cmd.Flags().StringVar(&queryLog, "queries", "",
		"A recorded query log to read (default .grit/queries.jsonl when it exists). "+
			"Record one with GRIT_QUERY_LOG=<path> while the app or its tests run.")
	return cmd
}
