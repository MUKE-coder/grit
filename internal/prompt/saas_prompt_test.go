package prompt

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
	"github.com/MUKE-coder/grit/v3/internal/ui"
)

// answerSaaS drives the standalone product form and returns what the three
// answers come out as.
//
// The form is driven as the bubbletea model it is, the same way
// enterThrough does, because the thing worth asserting is what a person
// pressing keys ends up with and not that a list contains a string.
func answerSaaS(t *testing.T, ask SaaSQuestions, keys ...tea.KeyMsg) (saas, orgs, billing bool) {
	t.Helper()

	var s, o, b bool
	form := huh.NewForm(saasGroups(&s, &o, &b,
		func() bool { return !ask.App },
		func() bool { return !s || !ask.Organizations },
		func() bool { return !s || !ask.Billing },
	)...).WithTheme(ui.PromptTheme())
	form.Update(tea.WindowSizeMsg{Width: testCols, Height: testRows})
	form.Init()

	for _, key := range keys {
		if form.State != huh.StateNormal {
			break
		}
		model, cmd := form.Update(key)
		form = model.(*huh.Form)
		for cmd != nil {
			msg := cmd()
			if msg == nil {
				break
			}
			model, cmd = form.Update(msg)
			form = model.(*huh.Form)
		}
	}
	return s, o, b
}

var (
	yes   = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}
	no    = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}}
	enter = tea.KeyMsg{Type: tea.KeyEnter}
)

// The three questions have to be answerable on their own, because that is the
// path `grit new my-app --triple` takes: the stack came from flags and the
// product question did not.
func TestTheStandaloneFormCollectsAllThree(t *testing.T) {
	all := SaaSQuestions{App: true, Organizations: true, Billing: true}

	// One key per question: huh submits a confirm on y or n, so an Enter
	// after each would answer the next question as well.
	saas, orgs, billing := answerSaaS(t, all, yes, yes, yes)
	if !saas || !orgs || !billing {
		t.Errorf("answering yes three times gave saas=%v orgs=%v billing=%v, want all true",
			saas, orgs, billing)
	}
}

// Saying no to the first question has to stop the other two being asked: a
// project with no customers is not getting an organizations plugin because
// the cursor passed over a question.
func TestNoCustomersHidesTheFollowUps(t *testing.T) {
	all := SaaSQuestions{App: true, Organizations: true, Billing: true}

	saas, orgs, billing := answerSaaS(t, all, no, yes, yes)
	if saas {
		t.Error("answering no left saas true")
	}
	if orgs || billing {
		t.Errorf("the follow-ups were answered anyway: orgs=%v billing=%v", orgs, billing)
	}
}

// Nothing to ask means nothing is shown. RunSaaSPrompt is called on a path
// where every answer may already have come from a flag, and a form with every
// group hidden does not return on its own.
func TestNothingToAskRunsNoForm(t *testing.T) {
	opts := &scaffold.Options{SaaS: true, SaaSOrganizations: true, SaaSBilling: true}
	if err := RunSaaSPrompt(opts, SaaSQuestions{}); err != nil {
		t.Fatalf("RunSaaSPrompt with no questions: %v", err)
	}
	if !opts.SaaS || !opts.SaaSOrganizations || !opts.SaaSBilling {
		t.Errorf("the flags' answers were overwritten: %+v", opts)
	}
}

// Enter through it means no, which is what the hint above the picker promises:
// the way out of every question is Enter, and it cannot quietly buy Stripe.
func TestEnterThroughMeansNoCustomers(t *testing.T) {
	all := SaaSQuestions{App: true, Organizations: true, Billing: true}

	saas, orgs, billing := answerSaaS(t, all, enter, enter, enter)
	if saas || orgs || billing {
		t.Errorf("pressing Enter gave saas=%v orgs=%v billing=%v, want all false",
			saas, orgs, billing)
	}
}

func TestAnyIsAboutTheThreeTogether(t *testing.T) {
	for _, q := range []SaaSQuestions{
		{App: true},
		{Organizations: true},
		{Billing: true},
	} {
		if !q.Any() {
			t.Errorf("%+v: Any() is false, so the question would never be asked", q)
		}
	}
	if (SaaSQuestions{}).Any() {
		t.Error("an empty SaaSQuestions wants asking")
	}
}
