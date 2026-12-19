package plugin

import (
	"strings"
	"testing"
)

// The checkout must not take money decisions from the request body.
//
// Two values used to arrive that way and both decide money: trial_days is how
// long the customer is not charged, and price_id is what they are charged.
// This reads the templates a project is actually given, because the generated
// project's own tests (subscriptions_test.go.tmpl) only run once somebody has
// generated one, and a template that stops emitting the fix would ship for a
// release before anybody noticed.
func TestTheCheckoutTemplatesDoNotTrustTheBody(t *testing.T) {
	ctx := Context{Root: t.TempDir(), Module: "example.com/app"}
	files := stripeFiles(ctx)

	handler := mustFile(t, files, "apps/api/internal/handlers/subscription.go")
	service := mustFile(t, files, "apps/api/internal/payments/subscriptions.go")
	plan := mustFile(t, files, "apps/api/internal/models/plan.go")

	// 1. No trial length on the wire, under any spelling of the field.
	if strings.Contains(handler, `json:"trial_days"`) {
		t.Error("the checkout request still binds trial_days: a customer can choose their own trial length")
	}
	// 2. The trial comes off the plan row instead.
	if !strings.Contains(plan, "TrialDays int") {
		t.Error("models.Plan has no TrialDays, so there is nowhere for the server to keep the trial length")
	}
	// 3. The price is resolved against the plans table, and only active rows.
	if !strings.Contains(service, "func (s *Subscriptions) planFor(") {
		t.Fatal("the service has no planFor: nothing resolves the price against the plans table")
	}
	if !strings.Contains(service, `Where("active = ?", true)`) {
		t.Error("planFor does not filter on active, so a retired tier is still for sale")
	}
	// 4. What Stripe is told is the row's price, never the request's.
	if !strings.Contains(service, "PriceID:    plan.StripePriceID,") {
		t.Error("the checkout does not send the plan row's price to Stripe")
	}
	if strings.Contains(service, "PriceID:    in.PriceID,") {
		t.Error("the checkout still sends the request's own price to Stripe")
	}
	// 5. The refusal happens before Stripe is called at all, so probing for
	//    valid price ids costs us nothing and teaches the prober nothing.
	planAt := strings.Index(service, "plan, err := s.planFor(")
	stripeAt := strings.Index(service, "s.Stripe.StartCheckout(")
	customerAt := strings.Index(service, "s.customerFor(")
	if planAt < 0 || stripeAt < 0 || customerAt < 0 {
		t.Fatal("the Start path no longer has the three calls this orders")
	}
	if planAt > customerAt || planAt > stripeAt {
		t.Error("the plan is resolved after Stripe is contacted, so an unknown price still costs an API call")
	}
}

// One trial per account, enforced by the database rather than by a read
// followed by a write.
func TestTheTrialIsClaimedUnderAUniqueIndex(t *testing.T) {
	ctx := Context{Root: t.TempDir(), Module: "example.com/app"}
	files := stripeFiles(ctx)

	model := mustFile(t, files, "apps/api/internal/models/subscription_trial.go")
	service := mustFile(t, files, "apps/api/internal/payments/subscriptions.go")
	scope := mustFile(t, files, "apps/api/internal/payments/scope.go")

	if !strings.Contains(model, "uniqueIndex") || !strings.Contains(model, "ScopeKey string") {
		t.Error("SubscriptionTrial has no unique scope key, so two checkouts at once both get a trial")
	}
	// A nullable org_id in the unique index would make every single-tenant
	// account able to trial twice, because two NULLs are two rows.
	if strings.Contains(model, `OrgID  *string `+"`gorm:\"size:36;uniqueIndex") {
		t.Error("the unique index is over a nullable column, which does not constrain anything")
	}
	if !strings.Contains(scope, "func (s Scope) TrialKey() string") {
		t.Error("Scope has no TrialKey, so nothing builds the key the index is on")
	}
	if !strings.Contains(service, "clause.OnConflict{DoNothing: true}") {
		t.Error("the trial claim is not an insert-or-ignore, so a tie is an error rather than a decision")
	}
	if !strings.Contains(service, "res.RowsAffected == 0") {
		t.Error("nothing reads whether the claim was won, so the loser is given a trial too")
	}
}

// The plugin version has to move, because grit plugin update is keyed on it
// and the lockfile is what tells a project it is behind.
func TestTheStripePluginVersionMovedForTheFix(t *testing.T) {
	p := stripePlugin()
	if p.Version == "1.3.0" {
		t.Error("the stripe plugin is still 1.3.0, the version that trusts the request body")
	}
}

// mustFile is one emitted file, or a failure naming what was asked for.
func mustFile(t *testing.T, files map[string]string, path string) string {
	t.Helper()
	body, ok := files[path]
	if !ok {
		t.Fatalf("the stripe plugin does not emit %s", path)
	}
	return body
}
