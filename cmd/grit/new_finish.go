package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/MUKE-coder/grit/v3/internal/prompt"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
	"github.com/MUKE-coder/grit/v3/internal/setup"
	"github.com/MUKE-coder/grit/v3/internal/ui"
)

// interactiveTerminal reports whether there is somebody at the keyboard to
// answer a question.
//
// Both halves matter. A pipe or a redirect means no answer is coming, and a
// prompt there hangs a build until it is killed. CI is checked as well because
// a runner can allocate a pty and still have nobody watching it, which is the
// case that hangs for the full job timeout rather than failing.
//
// ui.StdinIsTerminal rather than ModeCharDevice, which is what this used to
// ask: on Windows /dev/null is a character device, so the redirect that says
// "nobody is answering" read as a terminal and the command hung (grit#316).
func interactiveTerminal() bool {
	if os.Getenv("CI") != "" {
		return false
	}
	return ui.StdinIsTerminal()
}

// askAboutCustomers asks the product questions that no flag answered.
//
// The stack questions are skipped once any shape flag is given, and that is
// right: somebody who typed --triple --next has said what they want and does
// not want five more lists. The product question is not one of those. Whether
// the app has customers decides whether a resource generated with
// --owned-by user gets a customer screen, what grit.json records, and whether
// there is a signed-in area at all, and none of that is implied by the shape
// of the monorepo. It used to be answered for them, silently, as no.
//
// Skipped when a flag already said, when there is nobody to ask, and for a
// shape with no browser frontend to put a customer area in.
func askAboutCustomers(opts *scaffold.Options, given prompt.SaaSQuestions, noSaaS bool) error {
	if noSaaS {
		opts.SaaS, opts.SaaSOrganizations, opts.SaaSBilling = false, false, false
		return nil
	}
	// ShouldIncludeWeb is the apps/web question, which is the one that
	// matters: that directory is where the signed-in area is written. An API,
	// a mobile backend and a single binary's embedded SPA all answer no, and
	// --saas on any of them records the bit and prints a warning.
	if !opts.ShouldIncludeWeb() {
		return nil
	}
	ask := prompt.SaaSQuestions{
		App:           !given.App,
		Organizations: !given.Organizations,
		Billing:       !given.Billing,
	}
	// --saas on its own still has two questions left, so "nothing to ask"
	// is about the three together.
	if !ask.Any() || !interactiveTerminal() {
		return nil
	}
	fmt.Println()
	return prompt.RunSaaSPrompt(opts, ask)
}

// installFrontendDeps runs pnpm install in the new project, and reports
// whether the project is ready to start.
//
// A scaffold that ends with "now run pnpm install" has handed back a project
// that does not run yet, and the step is the same every time: there is no
// decision in it worth a line of output and a wait. `grit setup` has installed
// dependencies since it shipped; `grit new`, which is what the docs and every
// tutorial tell somebody to type first, did not.
//
// Nothing here is fatal. A missing pnpm or a dropped network leaves a complete
// project on disk and one command to run, which is exactly where the old
// behaviour left everybody, so it is reported and the scaffold still succeeds.
func installFrontendDeps(ctx context.Context, root string) bool {
	fmt.Println()
	fmt.Println(ui.Section("Installing dependencies"))
	fmt.Println()

	err := setup.InstallFrontendDeps(ctx, root, false)
	if err == nil {
		fmt.Println()
		fmt.Println(ui.Step("Frontend dependencies", "installed"))
		return true
	}
	fmt.Println()
	if errors.Is(err, setup.ErrPnpmUnavailable) {
		fmt.Println(ui.WarningBlock("pnpm is not installed", err.Error(),
			"Install pnpm (npm install -g pnpm), then run:",
			"  pnpm install"))
		return false
	}
	fmt.Println(ui.WarningBlock("Frontend dependencies did not install", err.Error(),
		"The project is complete. Finish it with:",
		"  pnpm install"))
	return false
}
