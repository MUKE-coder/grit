package scaffold

import (
	"os"
	"strings"
	"testing"
)

// TestTheInvitationPreviewIsRateLimited is grit#199 item 4.
//
// The multitenant plugin mounts GET /organization-invitations/preview outside
// the authenticated group, because an invited person has to be able to ask
// what a link is before they have an account. Without a rule of its own the
// catch-all let one address ask 300 times every 10 seconds.
//
// This is a two-things-that-must-agree test: it reads the rule out of the
// rate-limit table AND the route out of the plugin that mounts it, because a
// test per side passes happily while the pair has drifted and the rule is
// matching a path nobody serves.
func TestTheInvitationPreviewIsRateLimited(t *testing.T) {
	rules := tmpl("api/ratelimit/rules.go")

	const label = `{Label: "/api/" + APIVersion + "/organization-invitations/preview"`
	if !strings.Contains(rules, label) {
		t.Fatal("the rate-limit table has no rule for the public invitation preview, so it falls through to the 300-per-10s catch-all (grit#199)")
	}
	// Tight enough to matter. The catch-all is 300; anything near that is a
	// rule in name only.
	if !strings.Contains(rules, label+", MaxRequests: 10, Window: 10 * time.Second}") {
		t.Error("the preview rule is present but not at the 10-per-10s a public credential-reading endpoint should get")
	}
	// It must sit ABOVE the catch-all. Match tries exact labels across the
	// whole table before prefixes, so order is not strictly load-bearing, but
	// a rule written below the thing it overrides reads as dead to anybody
	// editing the table.
	if strings.Index(rules, label) > strings.Index(rules, `{Label: "/api/", MaxRequests: 300`) {
		t.Error("the preview rule is written below the catch-all it narrows")
	}

	// The other side: the plugin still mounts that exact path, unauthenticated.
	plugin, err := os.ReadFile("../plugin/multitenant.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(plugin)
	const route = `v1.GET(\"/organization-invitations/preview\"`
	if !strings.Contains(src, route) {
		t.Fatal("the multitenant plugin no longer mounts /organization-invitations/preview on v1, so the rate-limit rule names a route nobody serves")
	}
	// And it is still the public group. If it ever moves behind auth the rule
	// is harmless, but the comment explaining why it exists stops being true.
	if strings.Contains(src, `protected.GET(\"/organization-invitations/preview\"`) {
		t.Error("the preview route has moved behind authentication: revisit the rule's comment")
	}
}
