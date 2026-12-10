package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The where grammar is written twice: once over a spreadsheet in
// file_tools.go, once over records in match.go. A model that has written
// "Phone 1 - Value does not start with +254" against a file writes the same
// sentence against the table, so a test that exists on one side only is a
// refusal nobody can explain from the outside.
//
// Both sources are read here, in one test, because a test per side passes
// happily while the pair is broken.
func TestTheWhereGrammarIsOneLanguage(t *testing.T) {
	match := apiMCPMatchGo()
	files := apiMCPFileToolsGo()

	// file_tools takes its list from match.go rather than keeping a copy. If
	// somebody gives it one back, this is the line that notices.
	if !strings.Contains(files, "var whereTests = conditionTests") {
		t.Error("file_tools.go no longer shares conditionTests, so the two grammars can drift")
	}

	tests := []string{
		"is empty", "is not empty", "is not", "is",
		"starts with", "does not start with",
		"contains", "does not contain",
	}
	for _, test := range tests {
		if !strings.Contains(match, `"`+test+`"`) && !strings.Contains(match, `" `+test+` "`) &&
			!strings.Contains(match, `" `+test+`"`) {
			t.Errorf("match.go does not declare the test %q", test)
		}
		// Every test must also be acted on, not merely listed: a case the
		// switch has no arm for falls through to equality and silently
		// answers the wrong question.
		if !strings.Contains(match, `case "`+test+`"`) && test != "is" {
			t.Errorf("match.go lists %q but its switch has no arm for it", test)
		}
		if !strings.Contains(files, `case "`+test+`"`) && test != "is" {
			t.Errorf("file_tools.go lists %q but its switch has no arm for it", test)
		}
	}
}

// Every tool that takes a where must describe it with the shared sentence
// rather than its own paraphrase. Three paraphrases is how a grammar grows a
// fourth test on one side only.
func TestEveryWhereDescriptionQuotesTheGrammar(t *testing.T) {
	sources := map[string]string{
		"file_tools.go": apiMCPFileToolsGo(),
		"import.go":     apiMCPImportGo(),
		"tools.go":      apiMCPToolsGo(),
	}
	for name, src := range sources {
		if !strings.Contains(src, "conditionGrammar") {
			t.Errorf("%s describes a where without quoting conditionGrammar", name)
		}
	}
	if !strings.Contains(apiMCPMatchGo(), "const conditionGrammar =") {
		t.Fatal("conditionGrammar is not declared in match.go")
	}
}

// The cap the API enforces and the batch size the tools split at have to be
// the same number. A tool that splits at 1000 against a route that refuses
// over 500 is a tool that fails on the second batch of every long list.
func TestTheBatchSizeMatchesTheAPICap(t *testing.T) {
	if !strings.Contains(apiMCPMatchGo(), "const bulkBatch = 500") {
		t.Error("bulkBatch is not 500 in match.go")
	}
	// The generated handler's binding is the other half of the pair. It lives
	// in internal/generate, so it is read from disk rather than imported: the
	// point is to read both sources in one test, and a test per package
	// passes happily while the two numbers disagree.
	templates, err := os.ReadFile(filepath.Join("..", "generate", "crud_templates.go"))
	if err != nil {
		t.Fatalf("reading the generated handlers: %v", err)
	}
	const cap = "max=500"
	if !strings.Contains(string(templates), cap) {
		t.Errorf("the generated bulk routes no longer cap at %s, so bulkBatch is wrong", cap)
	}
}

// Every bulk tool that can be handed more rows than the cap must go through
// a batching helper. A direct proxy is the bug this release fixes.
func TestNoBulkToolProxiesAnUncappedList(t *testing.T) {
	src := apiMCPToolsGo()
	for _, direct := range []string{
		`s.proxy(c, http.MethodPost, entry.Path+"/bulk-create", nil, body)`,
		`s.proxy(c, http.MethodPost, entry.Path+"/bulk-edit", nil, body)`,
	} {
		if strings.Contains(src, direct) {
			t.Errorf("a bulk route is still proxied whole, so a list over the cap is refused: %s", direct)
		}
	}
	for _, helper := range []string{"s.postItems(", "chunkIDs(ids, bulkBatch)"} {
		if !strings.Contains(src, helper) {
			t.Errorf("tools.go does not use %s", helper)
		}
	}
}

// change_matching is the tool the refusal asked for, so the refusal has to
// point at it. An agent told only "ids is required" tries again with no ids.
func TestTheIDsRefusalNamesTheToolThatTakesACondition(t *testing.T) {
	src := apiMCPToolsGo()
	if !strings.Contains(src, `"change_matching_" + entry.Name`) {
		t.Fatal("change_matching_<resource> is not registered")
	}
	if !strings.Contains(src, `"change_matching_" + entry.Name + " takes a condition instead."`) {
		t.Error("the ids refusal does not point at change_matching, so a model retries the same call")
	}
}

// The navbar's right-hand end was empty: a logo, three dropdowns, and no way
// to begin. Both branches must offer something, at both widths, and the
// weight must agree with how the hero ranks the same action.
func TestTheNavbarHasACallToAction(t *testing.T) {
	saas := Options{ProjectName: "demo", Architecture: "triple", SaaS: true}
	plain := Options{ProjectName: "demo", Architecture: "triple"}

	for name, src := range map[string]string{
		"saas":  webNavbar(saas),
		"plain": webNavbar(plain),
	} {
		if !strings.Contains(src, "h-9 items-center") {
			t.Errorf("the %s navbar has no call to action", name)
		}
		// Desktop and mobile, because a CTA above 768px only is one most of
		// the traffic never sees.
		if strings.Count(src, "h-9 items-center") < 2 {
			t.Errorf("the %s navbar's call to action is missing from the mobile sheet", name)
		}
	}

	// A SaaS repeats the hero's primary, so it is filled. Everything else
	// repeats the hero's second button, so it is bordered. A filled button in
	// the bar under an outline in the hero says two different things about
	// which action matters.
	if !strings.Contains(webNavbar(saas), "bg-foreground px-4") {
		t.Error("the SaaS navbar's Get started is not the primary treatment")
	}
	if strings.Contains(webNavbar(plain), "bg-foreground px-4") {
		t.Error("a non-SaaS navbar fills its button although the hero shows that action as an outline")
	}

	// signupHref only exists in a SaaS project, so importing it elsewhere is
	// a build error in a file no Go test compiles.
	if strings.Contains(webNavbar(plain), "after-signup") {
		t.Error("a non-SaaS navbar imports signupHref, which that project does not have")
	}
	if !strings.Contains(webNavbar(saas), `from "@/lib/after-signup"`) {
		t.Error("the SaaS navbar uses signupHref without importing it")
	}

	// ADMIN_URL is declared only where a button reads it.
	if strings.Contains(webNavbar(plain), "ADMIN_URL") &&
		!strings.Contains(webNavbar(plain), "const ADMIN_URL =") {
		t.Error("the navbar reads ADMIN_URL without declaring it")
	}
	if strings.Contains(webNavbar(saas), "const ADMIN_URL =") {
		t.Error("the SaaS navbar declares an ADMIN_URL nothing in it uses")
	}
}
