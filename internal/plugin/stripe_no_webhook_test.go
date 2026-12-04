package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A subscription settles without a webhook, and the thing that settles it has
// a caller.
//
// Two halves that have to agree, with nothing comparing them until a customer
// pays. The handler tells Stripe to return the customer to success_path with
// ?session_id=..., and the page named there has to read that session back:
// POST /subscriptions/refresh is the only thing that records a subscription on
// a project with no STRIPE_WEBHOOK_SECRET, because the row is otherwise written
// by the checkout.session.completed event.
//
// It shipped half done. refreshSubscription was exported from lib/subscription
// and called by nothing, the success path defaulted to /billing/done, which the
// plugin does not write, and so somebody who paid came back to a billing page
// that said "You are not subscribed" and offered them the button again.
func TestASubscriptionSettlesWithoutAWebhook(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{
		filepath.Join("apps", "web"),
		filepath.Join("apps", "web", "app", "(app)"),
	} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx := Context{Root: root, Module: "shop/apps/api", Architecture: "triple", Frontend: "next"}
	files := stripeFiles(ctx)

	hooks := files["apps/web/hooks/use-subscription.ts"]
	if hooks == "" {
		t.Fatal("the plugin writes no subscription hooks")
	}
	if !strings.Contains(hooks, "export function useSettleCheckout()") {
		t.Error("use-subscription.ts does not export useSettleCheckout, so nothing reads the " +
			"session Stripe returns with and a project without a webhook secret never " +
			"records a subscription somebody paid for")
	}
	if !strings.Contains(hooks, "refreshSubscription(sessionID)") {
		t.Error("useSettleCheckout does not call refreshSubscription, which is the one " +
			"request that reads the checkout session back from Stripe")
	}
	if !strings.Contains(hooks, `searchParams.delete("session_id")`) {
		t.Error("the session id is left in the URL, so a reload settles a checkout again")
	}
	// Next prerenders the page on the server, where there is no URL, so the
	// first render must not depend on one or the markup it hydrates against
	// disagrees with the markup it produces.
	if !strings.Contains(hooks, "useState(false)") {
		t.Error("useSettleCheckout no longer starts from a fixed value, so the server and " +
			"the browser render different markup on the page Stripe returns to")
	}

	page := files["apps/web/app/(app)/billing/page.tsx"]
	if page == "" {
		t.Fatal("the plugin writes no billing page into a project with a customer area")
	}
	if !strings.Contains(page, "useSettleCheckout()") {
		t.Error("the billing page does not settle the checkout it is the return page for")
	}

	// And the handler sends the customer to a page that exists and does that.
	handler := files["apps/api/internal/handlers/subscription.go"]
	if handler == "" {
		t.Fatal("the plugin writes no subscription handler")
	}
	if !strings.Contains(handler, `h.url(req.SuccessPath, "/billing") + "?session_id={CHECKOUT_SESSION_ID}"`) {
		t.Error("the default success path is not the billing page the plugin writes, or it " +
			"no longer carries the session id Stripe fills in")
	}
}
