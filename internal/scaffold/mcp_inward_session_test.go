package scaffold

import (
	"strings"
	"testing"
)

// A tool call has to run as whoever asked, and there are two kinds of asker.
//
// An outside agent arrives with a key, in Authorization or X-API-Key. Somebody
// using the Ask panel in the admin arrives the way every other admin request
// does: a session cookie, and the double-submit CSRF token beside it. The
// inward request copied the first pair and not the second, so every tool a
// person called through the panel ran signed out and came back
// "Authentication required".
//
// It looked like it worked. The first thing anybody tries is a read, the read
// everybody tries first is the blog list, and that route is public. Writes
// failed, and the model summarised them as successes, which is the other half
// of why this went unnoticed for a release.
func TestAnInternalCallCarriesTheCallersSession(t *testing.T) {
	call := apiMCPCallGo()

	for _, header := range []struct{ name, why string }{
		{"Authorization", "an agent's bearer token"},
		{"X-API-Key", "an agent's key in the other header"},
		{"X-Organization-ID", "the organisation the caller is working in"},
		{"Cookie", "the session of somebody using the Ask panel, without which " +
			"every tool they call runs signed out"},
		{"X-CSRF-Token", "the double-submit token that pairs with that cookie, " +
			"without which every write is refused by the CSRF middleware"},
	} {
		if !strings.Contains(call, `"`+header.name+`"`) {
			t.Errorf("an internal tool call no longer carries %s inward (%s)", header.name, header.why)
		}
	}

	// And the guard that keeps this from being a way in: the headers are a
	// list, not everything the client sent.
	if strings.Contains(call, "for name := range c.Request.Header") {
		t.Error("the internal call copies every header the client sent. The list is " +
			"deliberate: what a client sends to the MCP endpoint is its business " +
			"with that endpoint, not with the API behind it")
	}
}
