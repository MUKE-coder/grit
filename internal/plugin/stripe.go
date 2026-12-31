package plugin

import (
	"embed"
	"os"
	"path/filepath"
	"strings"
)

func init() { Register(stripePlugin()) }

//go:embed stripe/*.tmpl
var stripeTemplates embed.FS

// stripePlugin takes payments through Stripe.
//
// Design:
//
//   - No stripe-go. Payments needs four REST calls, and every project already
//     verifies Stripe's webhook signatures in internal/webhooks. stripe-go's
//     own webhook parser also refuses events whose API version differs from
//     the library's, which breaks a working endpoint on the first upgrade.
//
//   - The server decides the amount. There is no route that starts a
//     payment; the app's checkout handler works out the total and calls
//     payments.Service.Create, and the browser only receives a client secret.
//
//   - Stripe's word marks a payment paid, never the browser's: the webhook,
//     or Refresh reading the intent back with the secret key. Every change is
//     a conditional update, so redelivered and out-of-order events are
//     harmless, and OnSucceeded runs once, in the transaction that marks the
//     payment paid.
//
// Found missing building the storefront blueprint, whose blog post did all of
// this by hand.
func stripePlugin() Plugin {
	return Plugin{
		Name:    "stripe",
		Version: "1.6.0",
		Summary: "Stripe payments and subscriptions: server-priced checkout, hosted billing, refunds, and plan entitlements a route can enforce. A publishable key and a secret key are enough; webhooks are optional",
		Description: `Takes money through Stripe without trusting the browser with the price.

  • payments.Service.Create(Checkout{UserID, Reference, Amount, Currency}) from
    your own checkout handler starts a PaymentIntent and answers the client
    secret; reloading the checkout reuses it, a changed basket cancels it
  • POST /payments/:id/refresh asks Stripe how the payment stands and records
    the answer, which is what settles a payment when there are no webhooks:
    the return page the customer lands on calls it
  • POST /webhooks/stripe (verified with STRIPE_WEBHOOK_SECRET, deduplicated
    by event id) settles it the moment it happens, for a deployment that has
    somewhere for Stripe to send events; OnSucceeded marks your order paid,
    once, in the same transaction
  • GET /admin/payments and POST /admin/payments/:id/refund for the admin
  • <StripeCheckout> and <PaymentResult> for the web app, in the app's
    colours; card details go from the browser to Stripe, never to the API

  • Subscriptions: subscriptionService.Start sends the customer to Stripe's
    hosted checkout, the billing portal handles cards, invoices and cancelling,
    and OnActive/OnEnded grant and take away what it buys
  • Entitlements: a plan carries what it ALLOWS, not only the prose on its
    card. models.On() and models.Limit(20), gated with billingGate.Require and
    billingGate.RequireRoom, and held inside the transaction by
    billing.CheckRoom; useEntitlement() in React, for display
  • A failed renewal keeps access while Stripe retries the card, and ends it
    when Stripe gives up: past_due is entitled, unpaid is not

Webhooks are optional, and that is a supported way to run this rather than a
degraded one. Set a publishable key and a secret key and everything works: the
return page reads the payment or the checkout session back from Stripe, and a
subscription is re-read at the one moment it can change on its own, which is
the end of the period Stripe last named. Set STRIPE_WEBHOOK_SECRET as well and
none of that reading happens, because the events are the better answer and
they arrive as things occur.

No SDK: plain REST calls, with the API version pinned.

Billing belongs to the organization when the multitenant plugin is installed:
one Stripe customer per organization, so two organizations hold two plans and
a payment made in one is not readable from the other. Without that plugin
nothing changes, because org_id is simply never set.`,

		NextSteps: []string{
			"On a project made before v3.311.0, run grit upgrade first: it adds the payment error codes and the CSP list the plugin writes Stripe's origins into",
			"Run the migration:   grit migrate",
			"Install packages:    pnpm install",
			"Your keys go in .env, where this install has just put the four lines, each with a comment: paste the test pair from dashboard.stripe.com/test/apikeys into STRIPE_SECRET_KEY and NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY",
			"That is everything payments needs. STRIPE_WEBHOOK_SECRET is optional: without it the return page reads the result back from Stripe, and a subscription is re-read when the period it was sold ends",
			"Start a payment in your checkout handler: paymentService.Create(ctx, payments.Checkout{UserID: userID, Reference: \"order:\" + order.ID, Amount: order.TotalCents, Currency: \"usd\"})",
			"With organizations: take the scope off the request, payments.ScopeFrom(c), and pass its UserID and OrgID. The organization then owns the billing, so it survives the person who subscribed leaving and another admin can change the card",
			"Already had payments before organizations? Those rows have org_id NULL and an organization-scoped read will not return them. Only you know which organization each belongs to: UPDATE payments SET org_id = '<org>' WHERE ... , and the same for subscriptions",
			"Mark the order paid in routes.go: paymentService.OnSucceeded = func(ctx context.Context, tx *gorm.DB, p models.Payment) error { ... }",
			"Webhooks, when you want them: stripe listen --forward-to localhost:8080/webhooks/stripe, then put the whsec_... it prints in STRIPE_WEBHOOK_SECRET",
			"Subscriptions: make a recurring price in the Stripe dashboard, put its id on the tier (NEXT_PUBLIC_STRIPE_PRICE_ID seeds the Pro one), then POST /subscriptions/checkout {\"plan\": \"pro\"} and send the customer to the url it answers. The slug, not the price: the server reads the price and the trial length off the plan row, so neither is the browser's to choose",
			"A free trial is a column on the plan, plans.trial_days, and one per account ever: cancelling and coming back does not start another. Set it to 0 to sell with no trial",
			"What a tier ALLOWS is plans.entitlements, beside the Features prose it has always had: models.On(\"sso\") for a switch and models.Limit(20) for a ceiling. Gate a route with billingGate.Require(\"sso\") or billingGate.RequireRoom(\"projects\"), and tell the gate how to count anything with a ceiling: billingGate.Count(\"projects\", billing.Rows(&models.Project{}))",
			"Change a tier without a deploy on the admin's Plans screen, under Resources. Price, trial, card copy, which tier is recommended, and the entitlements, which get a real editor rather than a JSON box: the type is two buttons, because \"limit\" typed as \"limits\" is valid JSON that saves fine and grants nothing. Retiring a tier is the Active toggle; deleting one is refused while anybody is subscribed to it",
			"RequireRoom is the friendly refusal and never the guarantee: two requests pass it in the same instant. The service that writes the row calls billing.CheckRoom inside its transaction, and handlers.WriteNoRoom turns that refusal into the same 402 the middleware gives",
			"In React: const { allowed, remaining, plan } = useEntitlement(\"projects\"). Display only, so grey out a button with it and never trust it: the API decides, every time",
			"Grant what a subscription buys in routes.go: subscriptionService.OnActive = func(ctx context.Context, tx *gorm.DB, s models.Subscription) error { ... }, and OnEnded to take it away",
			"Where Stripe returns the customer: SITE_URL=https://example.com in .env (it falls back to OAUTH_FRONTEND_URL, then localhost:3000)",
		},

		// Where the keys go, in the project rather than in terminal output that
		// has scrolled away by the time somebody looks for it.
		//
		// All four in the root .env, which is the one place: the API finds it
		// by walking up, and each frontend's next.config.ts hoists it into
		// process.env before the build, which is what makes a NEXT_PUBLIC_
		// value here reach the browser bundle. Split across .env and
		// apps/web/.env.local, a pair of keys that belong together would be in
		// two files and the question would still be fair.
		EnvVars: []EnvVar{
			{
				Key: "STRIPE_SECRET_KEY",
				Comment: []string{
					"Stripe's test keys: dashboard.stripe.com/test/apikeys",
					"The secret key. Only the API ever sees it.",
				},
			},
			{
				Key: "NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY",
				Comment: []string{
					"The publishable half of the same pair, pk_test_... It is",
					"compiled into the browser bundle, which is what it is for:",
					"card details go from the browser to Stripe and never to us.",
				},
			},
			{
				Key: "NEXT_PUBLIC_STRIPE_PRICE_ID",
				Comment: []string{
					"The recurring price behind the Pro tier, price_... Make one",
					"at dashboard.stripe.com/test/products, put it here, and run",
					"grit seed: Pro becomes buyable. The other tiers take their",
					"price ids on the admin's Plans screen, which is also where",
					"the trial, the card copy and the entitlements are edited.",
					"Leave this empty and every paid tier says it is not",
					"configured rather than offering a button that fails at",
					"Stripe.",
				},
			},
			{
				Key:      "STRIPE_WEBHOOK_SECRET",
				Optional: true,
				Comment: []string{
					"Optional. Commented out because payments work without it:",
					"the return page reads the result back from Stripe, and a",
					"subscription is re-read when its period ends.",
					"Set it when Stripe has somewhere to send events, which is",
					"any real deployment, and in development with:",
					"  stripe listen --forward-to localhost:8080/webhooks/stripe",
				},
			},
		},

		NodeDeps: []Dependency{
			{Name: "@stripe/stripe-js", Version: "^9.17.0", Workspace: "apps/web"},
			{Name: "@stripe/react-stripe-js", Version: "^6.11.0", Workspace: "apps/web"},
		},

		Files:      stripeFiles,
		Injections: stripeInjections,
	}
}

func stripeTemplate(ctx Context, name string) string {
	raw, err := stripeTemplates.ReadFile("stripe/" + name)
	if err != nil {
		// The templates are compiled in; a missing one is a build mistake.
		panic("stripe plugin template missing: " + name)
	}
	return strings.ReplaceAll(string(raw), "{{MODULE}}", ctx.Module)
}

// stripeHasCustomerArea reports whether this project has the signed-in
// customer area that grit add web-auth writes, which is where a billing
// screen belongs: it is the customer's own, not the operator's.
func stripeHasCustomerArea(ctx Context) bool {
	if ctx.Root == "" || !hasNextWeb(ctx) {
		return false
	}
	info, err := os.Stat(filepath.Join(ctx.Root, "apps", "web", "app", "(app)"))
	return err == nil && info.IsDir()
}

// hasNextWeb is a Next.js web app, the one frontend the payment form is
// written for: a Vite app's production CSP is in nginx.conf instead.
func hasNextWeb(ctx Context) bool {
	return hasWebApp(ctx) && ctx.Frontend != "tanstack"
}

func stripeFiles(ctx Context) map[string]string {
	files := map[string]string{
		apiPath(ctx, "internal/models/payment.go"): stripeTemplate(ctx, "payment_model.go.tmpl"),
		// Who a payment or subscription belongs to. One file for both project
		// shapes: it reads the organization off the gin context by key name,
		// so it compiles with or without the multitenant plugin (grit#144).
		apiPath(ctx, "internal/payments/scope.go"):         stripeTemplate(ctx, "billing_scope.go.tmpl"),
		apiPath(ctx, "internal/payments/scope_test.go"):    stripeTemplate(ctx, "billing_scope_test.go.tmpl"),
		apiPath(ctx, "internal/payments/stripe.go"):        stripeTemplate(ctx, "stripe_client.go.tmpl"),
		apiPath(ctx, "internal/payments/service.go"):       stripeTemplate(ctx, "payments_service.go.tmpl"),
		apiPath(ctx, "internal/payments/payments_test.go"): stripeTemplate(ctx, "payments_test.go.tmpl"),
		apiPath(ctx, "internal/handlers/payment.go"):       stripeTemplate(ctx, "payment_handler.go.tmpl"),

		apiPath(ctx, "internal/models/subscription.go"): stripeTemplate(ctx, "subscription_model.go.tmpl"),
		// One row per account that has had its free trial, so cancelling and
		// coming back does not start another one.
		apiPath(ctx, "internal/models/subscription_trial.go"):   stripeTemplate(ctx, "subscription_trial_model.go.tmpl"),
		apiPath(ctx, "internal/payments/billing.go"):            stripeTemplate(ctx, "stripe_billing.go.tmpl"),
		apiPath(ctx, "internal/payments/subscriptions.go"):      stripeTemplate(ctx, "subscriptions_service.go.tmpl"),
		apiPath(ctx, "internal/payments/invoices.go"):           stripeTemplate(ctx, "subscription_invoices.go.tmpl"),
		apiPath(ctx, "internal/payments/subscriptions_test.go"): stripeTemplate(ctx, "subscriptions_test.go.tmpl"),
		apiPath(ctx, "internal/handlers/subscription.go"):       stripeTemplate(ctx, "subscription_handler.go.tmpl"),
		// The tiers on the pricing page, as rows rather than constants, so the
		// page, the sign-up flow and the admin all read one list.
		apiPath(ctx, "internal/models/plan.go"): stripeTemplate(ctx, "plan_model.go.tmpl"),
		// What a plan allows, as opposed to what its card says. Plan.Features
		// is prose nothing reads back, so a tier promising three team members
		// stopped nobody from inviting a fourth.
		apiPath(ctx, "internal/models/entitlement.go"):    stripeTemplate(ctx, "entitlement_model.go.tmpl"),
		apiPath(ctx, "internal/billing/entitlements.go"):  stripeTemplate(ctx, "billing_entitlements.go.tmpl"),
		apiPath(ctx, "internal/billing/gate.go"):          stripeTemplate(ctx, "billing_gate.go.tmpl"),
		apiPath(ctx, "internal/billing/billing_test.go"):  stripeTemplate(ctx, "billing_test.go.tmpl"),
		apiPath(ctx, "internal/handlers/plan.go"):         stripeTemplate(ctx, "plan_handler.go.tmpl"),
		apiPath(ctx, "internal/database/plans_seeder.go"): stripeTemplate(ctx, "plans_seeder.go.tmpl"),
	}
	if hasNextWeb(ctx) {
		files["apps/web/lib/payments.ts"] = stripeTemplate(ctx, "web_payments.ts.tmpl")
		files["apps/web/hooks/use-payment.ts"] = stripeTemplate(ctx, "web_use_payment.ts.tmpl")
		files["apps/web/components/stripe-checkout.tsx"] = stripeTemplate(ctx, "web_stripe_checkout.tsx.tmpl")
		files["apps/web/lib/subscription.ts"] = stripeTemplate(ctx, "web_subscription.ts.tmpl")
		files["apps/web/lib/entitlements.ts"] = stripeTemplate(ctx, "web_entitlements.ts.tmpl")
		files["apps/web/hooks/use-entitlement.ts"] = stripeTemplate(ctx, "web_use_entitlement.ts.tmpl")
		files["apps/web/hooks/use-subscription.ts"] = stripeTemplate(ctx, "web_use_subscription.ts.tmpl")
		// The price list and the page that reads it. Marketing, not account:
		// /pricing is where somebody decides, before they have a session.
		files["apps/web/lib/plans.ts"] = stripeTemplate(ctx, "web_plans.ts.tmpl")
		files["apps/web/hooks/use-plans.ts"] = stripeTemplate(ctx, "web_use_plans.ts.tmpl")
		files["apps/web/app/(marketing)/pricing/page.tsx"] = stripeTemplate(ctx, "web_pricing_page.tsx.tmpl")
		// The customer's billing screen, inside the signed-in area when the
		// project has one. Until now the plugin shipped the hooks and left
		// the page to be written, which for the one screen every paying
		// product needs is the wrong place to stop.
		if stripeHasCustomerArea(ctx) {
			files["apps/web/app/(app)/billing/page.tsx"] = stripeTemplate(ctx, "web_billing_page.tsx.tmpl")
			// The dashboard's plan tile, in the folder the dashboard reads
			// its own shapes from.
			files["apps/web/components/dashboard/PlanStat.tsx"] = stripeTemplate(ctx, "web_plan_stat.tsx.tmpl")
		}
	}
	// The operator's half: a Plans screen in the admin, so changing a tier is
	// not a deploy. See stripe_admin_plans.go, and grit#343 for why it is here
	// rather than in GORM Studio.
	for path, body := range stripeAdminPlanFiles(ctx) {
		files[path] = body
	}
	return files
}

func stripeInjections(ctx Context) []Injection {
	injections := []Injection{
		{
			File:   apiPath(ctx, "internal/models/user.go"),
			Marker: "// grit:models",
			Code:   "\t\t&Payment{},\n\t\t&Subscription{},\n\t\t&Plan{},",
		},
		{
			// Its own entry rather than another line in the block above.
			// grit plugin update matches a recorded injection by its exact
			// code, so adding a line to that string would make it match
			// nothing and register &Payment{}, &Subscription{} and &Plan{} a
			// second time in a project that already has them.
			File:   apiPath(ctx, "internal/models/user.go"),
			Marker: "// grit:models",
			Code:   "\t\t&SubscriptionTrial{},",
		},
		{
			File:   apiPath(ctx, "internal/routes/routes.go"),
			Marker: "// grit:imports",
			Code:   "\t\"" + ctx.Module + "/internal/payments\"",
		},
		{
			// Its own entry rather than a second line on the one above, so an
			// update to a project that already has the payments import still
			// matches it: grit plugin update finds a recorded injection by its
			// exact code.
			File:   apiPath(ctx, "internal/routes/routes.go"),
			Marker: "// grit:imports",
			Code:   "\t\"" + ctx.Module + "/internal/billing\"",
		},
		{
			File:   apiPath(ctx, "internal/routes/routes.go"),
			Marker: "// grit:handlers",
			Code: "\t// Payments through Stripe. Your checkout handler calls\n" +
				"\t// paymentService.Create with the amount it worked out, and\n" +
				"\t// paymentService.OnSucceeded is where the order is marked paid.\n" +
				"\tpaymentService := payments.NewService(db)\n" +
				"\tpaymentService.Register()\n" +
				"\tpaymentHandler := handlers.NewPaymentHandler(db, paymentService)\n" +
				"\t// Subscriptions: a hosted Stripe checkout starts one, Stripe's billing\n" +
				"\t// portal manages it, and the webhooks keep our row in step. Set\n" +
				"\t// OnActive and OnEnded to grant and take away what it buys.\n" +
				"\tsubscriptionService := payments.NewSubscriptions(db, paymentService)\n" +
				"\tsubscriptionService.Register()\n" +
				"\tsubscriptionHandler := handlers.NewSubscriptionHandler(subscriptionService, payments.SiteURL())\n" +
				"\t// The price list, read by the pricing page before anybody signs in.\n" +
				"\tplanHandler := handlers.NewPlanHandler(db)",
		},
		{
			File:   apiPath(ctx, "internal/routes/routes.go"),
			Marker: "// grit:handlers",
			Code: "\t// What a plan allows. Gate a route with billingGate.Require(\"sso\")\n" +
				"\t// or billingGate.RequireRoom(\"team_members\"), and tell it how to\n" +
				"\t// count anything that has a ceiling:\n" +
				"\t//\n" +
				"\t//\tbillingGate.Count(\"team_members\", billing.Rows(&models.Member{}))\n" +
				"\t//\n" +
				"\t// RequireRoom is the friendly refusal and not the guarantee: the\n" +
				"\t// service that writes the row calls billing.CheckRoom inside its\n" +
				"\t// transaction, which is where the ceiling is actually held.\n" +
				"\tbillingGate := billing.NewGate(db)",
		},
		{
			File:   apiPath(ctx, "internal/routes/routes.go"),
			Marker: "// grit:routes:protected",
			Code: "\t\t// Payments: the caller's own, as recorded or as Stripe has it now.\n" +
				"\t\tprotected.GET(\"/payments/:id\", paymentHandler.Get)\n" +
				"\t\tprotected.POST(\"/payments/:id/refresh\", paymentHandler.Refresh)\n" +
				"\t\t// Subscriptions: the caller's own, and the hosted pages that start\n" +
				"\t\t// and manage them.\n" +
				"\t\tprotected.GET(\"/subscriptions/me\", subscriptionHandler.Current)\n" +
				"\t\tprotected.POST(\"/subscriptions/checkout\", subscriptionHandler.Start)\n" +
				"\t\tprotected.POST(\"/subscriptions/portal\", subscriptionHandler.Portal)\n" +
				"\t\tprotected.POST(\"/subscriptions/refresh\", subscriptionHandler.Refresh)\n" +
				"\t\tprotected.POST(\"/subscriptions/cancel\", subscriptionHandler.Cancel)\n" +
				"\t\tprotected.POST(\"/subscriptions/resume\", subscriptionHandler.Resume)\n" +
				"\t\t// What this plan allows, for a page that greys out what it does not\n" +
				"\t\t// include. Display only: every gate decides again server-side.\n" +
				"\t\tprotected.GET(\"/entitlements\", billingGate.Mine)",
		},
		{
			// Anonymous, and it has to be. The pricing page is read by somebody
			// deciding whether to have an account at all, so it cannot sit behind
			// a session, and grit:routes:public is the API-key group, which a
			// browser on a marketing page does not carry. grit:routes:custom
			// hangs off v1 with neither.
			File:   apiPath(ctx, "internal/routes/routes.go"),
			Marker: "// grit:routes:custom",
			Code:   "\tv1.GET(\"/plans\", planHandler.List)",
		},
		{
			File:   apiPath(ctx, "internal/routes/routes.go"),
			Marker: "// grit:routes:admin",
			Code: "\t\tadmin.GET(\"/admin/payments\", paymentHandler.List)\n" +
				"\t\tadmin.POST(\"/admin/payments/:id/refund\", paymentHandler.Refund)\n" +
				"\t\t// The price list, writable. models.Plan says the pricing page, the\n" +
				"\t\t// sign-up flow and the admin all read one list and that changing\n" +
				"\t\t// what you sell needs no deploy; until grit#343 the admin was the\n" +
				"\t\t// part that was not true. AdminList includes retired tiers, which\n" +
				"\t\t// the public GET /plans deliberately does not.\n" +
				"\t\tadmin.GET(\"/admin/plans\", planHandler.AdminList)\n" +
				"\t\tadmin.GET(\"/admin/plans/:id\", planHandler.AdminGet)\n" +
				"\t\tadmin.POST(\"/admin/plans\", planHandler.AdminCreate)\n" +
				"\t\tadmin.PUT(\"/admin/plans/:id\", planHandler.AdminUpdate)\n" +
				"\t\tadmin.DELETE(\"/admin/plans/:id\", planHandler.AdminDelete)",
		},
	}
	injections = append(injections, Injection{
		File:   apiPath(ctx, "internal/database/seed.go"),
		Marker: "// grit:seeders",
		Code: "\tif err := SeedPlans(db); err != nil {\n" +
			"\t\treturn fmt.Errorf(\"seeding plans: %w\", err)\n" +
			"\t}",
	})
	// Mount the Plans screen in the admin's resource registry. Nil on a
	// project with no admin panel, which is an api or a mobile one.
	injections = append(injections, stripeAdminPlanInjections(ctx)...)

	if hasNextWeb(ctx) {
		// Stripe.js is a script, its form is frames, and it calls its API
		// from the browser: all three are refused without these. A config
		// from before the marker is reported with the lines to add.
		injections = append(injections, Injection{
			File:   "apps/web/next.config.ts",
			Marker: "// grit:csp-origins",
			Code: "  [\"script-src\", \"https://js.stripe.com\"],\n" +
				"  [\"frame-src\", \"https://js.stripe.com\"],\n" +
				"  [\"frame-src\", \"https://hooks.stripe.com\"],\n" +
				"  [\"connect-src\", \"https://api.stripe.com\"],\n" +
				"  [\"img-src\", \"https://*.stripe.com\"],",
			Optional: true,
		})
	}

	// Billing in the customer sidebar. Both halves together: an entry naming
	// an icon the layout does not import does not compile, and that file is
	// the one every signed-in page renders through.
	if stripeHasCustomerArea(ctx) {
		injections = append(injections,
			Injection{
				File:     "apps/web/app/(app)/layout.tsx",
				Marker:   "// grit:nav-icons",
				Code:     "import { CreditCard } from \"lucide-react\";",
				Optional: true,
			},
			Injection{
				File:     "apps/web/app/(app)/layout.tsx",
				Marker:   "// grit:nav",
				Code:     "  { href: \"/billing\", label: \"Billing\", icon: CreditCard },",
				Optional: true,
			},
		)
	}

	// "Sign up" goes to the pricing page: a project that sells tiers asks
	// which one before it asks for an email.
	injections = append(injections, Injection{
		File:     "apps/web/lib/after-signup.ts",
		Marker:   "// grit:signup-entry",
		Code:     "  \"/pricing\",",
		Optional: true,
	})

	// Where a chosen tier gets paid for. Without this the plan rides through
	// sign-up and is dropped at the end of it.
	if stripeHasCustomerArea(ctx) {
		injections = append(injections, Injection{
			File:     "apps/web/lib/after-signup.ts",
			Marker:   "// grit:plan-redeem",
			Code:     "  \"/billing\",",
			Optional: true,
		})
	}

	// The plan, on the dashboard. Optional because a project with no
	// customer area has no dashboard to put it on.
	injections = append(injections,
		Injection{File: "apps/web/app/(app)/dashboard/page.tsx", Marker: "// grit:dashboard-imports", Optional: true,
			Code: `import { PlanStat } from "@/components/dashboard/PlanStat";`},
		Injection{File: "apps/web/app/(app)/dashboard/page.tsx", Marker: "{/* grit:dashboard-stats */}", Optional: true,
			Code: `        <PlanStat />`},
	)

	return injections
}
