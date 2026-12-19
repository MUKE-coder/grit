package doctor

import (
	"os"
	"path/filepath"
	"strings"
)

// A subscription checkout that takes the price or the trial from the request.
//
// Until v1.4.0 of the stripe plugin, POST /subscriptions/checkout read two
// values out of the request body and handed both to Stripe without looking at
// them:
//
//   - trial_days, so a customer could ask for a 700 day free trial and get it
//   - price_id, so a customer could subscribe to any recurring price in the
//     Stripe account whose id they could name, including a retired one or one
//     built for a single negotiated customer
//
// Both decide money, which breaks the rule the plugin is described by: the
// server decides the amount, never the browser.
//
// Here as well as in the plugin update for the reason every doctor check
// exists. `grit plugin update stripe` only rewrites a file it can vouch for,
// so a project whose lockfile predates file fingerprints, or whose handler has
// local edits, is told the update is blocked and keeps the old handler. That
// project needs to know, and the person running it should not have to diff a
// template to find out.
//
// Offline like the rest of doctor: it reads the handler the project has on
// disk. An error rather than a warning, because unlike most findings here this
// one has a number attached to it in somebody's Stripe account.
func checkCheckoutTrustsBody(p *project) []Finding {
	path := filepath.Join(p.apiRoot, "internal", "handlers", "subscription.go")
	body, err := os.ReadFile(path)
	if err != nil {
		return nil // no subscriptions in this project
	}
	src := string(body)

	// The request struct is what settles it. A project may well mention
	// trial_days in a comment, and the fixed handler mentions price_id on
	// purpose, so the test is whether the field is bound off the body.
	//
	// Keyed on the json tag rather than the Go field name because that tag is
	// the wire contract: renaming TrialDays changes nothing a client sends.
	var found []string
	if strings.Contains(src, `json:"trial_days"`) {
		found = append(found, "trial_days")
	}
	// price_id alone is fine: the fixed handler still accepts it and looks it
	// up. What is not fine is requiring it and never resolving it, which is
	// exactly what the old struct did.
	if strings.Contains(src, `json:"price_id" binding:"required"`) && !strings.Contains(src, `json:"plan"`) {
		found = append(found, "price_id")
	}
	if len(found) == 0 {
		return nil
	}

	return []Finding{{
		Level:    "error",
		Resource: "subscriptions",
		Message: "internal/handlers/subscription.go binds " + strings.Join(found, " and ") +
			" off the checkout request body and passes " + verbFor(found) +
			" to Stripe without checking, so a customer can choose their own trial length " +
			"or subscribe to any recurring price in the Stripe account they can name. Both " +
			"decide money, and this plugin's own rule is that the server decides money",
		Fix: "grit plugin update stripe (v1.4.0 or later), which reads the price and the trial " +
			"length off the plans table instead; if the update reports this file as edited or " +
			"unverified, take the new handler and service from a freshly generated project, or " +
			"run it with --force once you have checked your own edits are not lost",
	}}
}

// verbFor keeps the sentence grammatical whether one field is found or two.
func verbFor(found []string) string {
	if len(found) == 1 {
		return "it"
	}
	return "them"
}
