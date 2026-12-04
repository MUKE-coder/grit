package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/prompt"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// readNewCmdSource is grit new's own source, for the guard below.
func readNewCmdSource(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("reading main.go: %v", err)
	}
	return string(b)
}

// The bug this exists for.
//
// `grit new my-app` asked "Does this app have customers?", wrote the answer
// onto opts, recorded "saas": true in grit.json, and then decided what to
// install by reading the --saas flag variable, which the prompt had never
// touched. So answering yes produced a project that called itself a SaaS and
// had no customer area, no organizations and no billing.
//
// Both halves are read here in one test, because that is how the pair came
// apart: there were two copies of the answer and only one of them was ever
// written to.
func TestTheSaaSInstallsReadTheAnswerAndNotTheFlag(t *testing.T) {
	src := readNewCmdSource(t)

	// The flag variables may only be read where opts is built from them.
	for _, stale := range []string{
		"if saas {",
		"if saas &&",
		"|| saasOrgs {",
		"&& saasBilling {",
	} {
		if strings.Contains(src, stale) {
			t.Errorf("grit new decides an install from %q, which a prompt answer does not change; read opts instead", stale)
		}
	}

	for _, want := range []string{
		"if opts.SaaS {",
		"opts.SaaSOrganizations",
		"opts.SaaSBilling",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("grit new no longer reads %s, so the answer may not be reaching the install", want)
		}
	}
}

// Every one of the three has to be on the options the scaffold is given. Two
// of them were not, which is the other half of the same bug: the prompt wrote
// SaaSOrganizations and SaaSBilling onto an Options that was built without
// them.
func TestTheOptionsCarryAllThreeAnswers(t *testing.T) {
	src := readNewCmdSource(t)

	literal := regexp.MustCompile(`(?s)opts := scaffold\.Options\{.*?\n\t\t\t\}`).FindString(src)
	if literal == "" {
		t.Fatal("could not find the scaffold.Options literal in grit new")
	}
	for _, field := range []string{"SaaS:", "SaaSOrganizations:", "SaaSBilling:"} {
		if !strings.Contains(literal, field) {
			t.Errorf("the Options grit new scaffolds from has no %s, so a flag answering it is dropped", field)
		}
	}
}

// --no-saas is the answer a script gives, and it has to be the whole answer:
// no customer area, and neither follow-up.
func TestNoSaaSAnswersAllThree(t *testing.T) {
	opts := &scaffold.Options{
		Architecture:      scaffold.ArchTriple,
		SaaS:              true,
		SaaSOrganizations: true,
		SaaSBilling:       true,
	}
	if err := askAboutCustomers(opts, prompt.SaaSQuestions{}, true); err != nil {
		t.Fatalf("askAboutCustomers: %v", err)
	}
	if opts.SaaS || opts.SaaSOrganizations || opts.SaaSBilling {
		t.Errorf("--no-saas left %+v", opts)
	}
}

// Only the shapes that get one are asked. The customer area is written into
// apps/web, so an API, a mobile backend and a single binary (whose frontend is
// the SPA inside it) all answer no, and asking them produces a yes followed by
// a warning instead of a sign-in page.
func TestTheQuestionIsNotAskedWhereItCannotBeDelivered(t *testing.T) {
	for _, arch := range []scaffold.Architecture{scaffold.ArchAPI, scaffold.ArchMobile, scaffold.ArchSingle} {
		opts := &scaffold.Options{Architecture: arch}
		all := prompt.SaaSQuestions{}
		if err := askAboutCustomers(opts, all, false); err != nil {
			t.Fatalf("%s: %v", arch, err)
		}
		if opts.SaaS {
			t.Errorf("%s: the question was answered yes without being asked", arch)
		}
	}
}
