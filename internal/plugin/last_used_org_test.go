package plugin

import (
	"strings"
	"testing"
)

// The server resolving the active organization is what lets a client stop
// holding one. These read the emitted code, because that is what a project
// actually runs: a plan that is correct and not emitted changes nothing.

func mtTestContext() Context {
	return Context{
		Root:         ".",
		ProjectName:  "plan596",
		Module:       "plan596/apps/api",
		APIRoot:      "apps/api",
		Architecture: "triple",
		Frontend:     "next",
	}
}

func TestTheMemberRowRecordsWhenItWasLastUsed(t *testing.T) {
	model := mtOrganizationModel(mtTestContext())

	if !strings.Contains(model, "LastUsedAt *time.Time") {
		t.Fatal("OrganizationMember has no LastUsedAt, so the server cannot tell which organization somebody was working in")
	}
	// Nullable matters: the resolver distinguishes never-used from used at the
	// zero time, and a non-pointer column cannot express the difference.
	if strings.Contains(model, "LastUsedAt time.Time") {
		t.Error("LastUsedAt is not a pointer, so never-used and used-at-the-zero-time become the same row")
	}
}

func TestTheResolverFallsBackToTheMostRecentlyUsedOrganization(t *testing.T) {
	middleware := mtMiddleware(mtTestContext())

	if !strings.Contains(middleware, "case len(memberships) > 1:") {
		t.Fatal("the resolver has no case for somebody who belongs to several organizations, so naming none resolves to none")
	}
	if !strings.Contains(middleware, "active = lastUsedOrganization(memberships)") {
		t.Error("the several-memberships case does not use the last-used organization")
	}
	for _, helper := range []string{
		"func lastUsedOrganization(",
		"func moreRecentlyUsed(",
		"func stampLastUsed(",
	} {
		if !strings.Contains(middleware, helper) {
			t.Errorf("the middleware calls into %s but does not define it", helper)
		}
	}
	// A fallback that varies between two identical requests looks like the
	// data moved, so the never-stamped case has to be ordered by something.
	if !strings.Contains(middleware, "candidate.CreatedAt.Before(best.CreatedAt)") {
		t.Error("two never-used memberships have no tiebreak, so the fallback depends on row order")
	}
}

// A write per request would turn every read into a read and a write.
func TestStampingTheActiveOrganizationIsDebounced(t *testing.T) {
	middleware := mtMiddleware(mtTestContext())

	if !strings.Contains(middleware, "const lastUsedDebounce =") {
		t.Fatal("nothing bounds how often the last-used stamp is written")
	}
	if !strings.Contains(middleware, "time.Since(*membership.LastUsedAt) < lastUsedDebounce") {
		t.Error("the debounce constant is declared but never consulted")
	}
}

// Found by running the thing rather than reading it: an id taken from
// /organizations/:id was written as the working organization whenever the
// membership had never been stamped, so opening another organization's
// settings moved where the next unnamed request landed.
func TestOnlyADeliberateChoiceIsStamped(t *testing.T) {
	middleware := mtMiddleware(mtTestContext())

	stamp := middleware[strings.Index(middleware, "func stampLastUsed("):]
	gate := strings.Index(stamp, "if !explicit {")
	loop := strings.Index(stamp, "for _, membership := range memberships")
	if gate < 0 {
		t.Fatal("stampLastUsed writes for a fallback as well as a choice, so reading one organization switches to it")
	}
	if gate > loop {
		t.Error("the explicit gate is inside the loop, where a never-stamped membership reaches the write before it")
	}
}

// CLAUDE.md: every error is handled. A silent failure here is a fallback that
// quietly stops working.
func TestTheStampReportsAFailedWrite(t *testing.T) {
	middleware := mtMiddleware(mtTestContext())

	if !strings.Contains(middleware, `log.Printf("tenant: could not record the active organization`) {
		t.Error("a failed last-used write is swallowed, so the fallback degrades with nothing said")
	}
}

func TestTheSwitcherAdoptsTheOrganizationTheAPIResolved(t *testing.T) {
	switcher := mtOrganizationsHook()

	if !strings.Contains(switcher, "export function useResolvedOrganization()") {
		t.Fatal("nothing reads the organization the API resolved, so the switcher is back to guessing")
	}
	if strings.Contains(switcher, "switchTo(organizations[0].id);") {
		t.Error("the switcher still picks the first organization outright, which disagrees with the API for anybody in two")
	}
	// One request, two views of it. A second query key would be a second
	// round trip for data already on the wire.
	if strings.Count(switcher, `queryKey: ["organizations", "mine"]`) != 2 {
		t.Error("the list and the resolved organization do not share one query key, so each costs its own request")
	}
}

// The customer side had the same bug the admin did, and it matters more
// there: a --saas project's own users are the ones who belong to two
// organizations. v3.596.0 fixed the admin hook and left both apps/web hooks
// guessing organizations[0].
func TestEveryFrontendAdoptsTheResolvedOrganization(t *testing.T) {
	hooks := map[string]string{
		"admin":               mtOrganizationsHook(),
		"apps/web (Next)":     mtWebOrganizationHook(),
		"apps/web (TanStack)": mtTanStackWebOrganizationHook(),
	}
	for name, hook := range hooks {
		if strings.Contains(hook, "switchTo(organizations[0].id); return;") {
			t.Errorf("the %s hook still picks the first organization outright, which disagrees with the API for anybody in two", name)
		}
		if !strings.Contains(hook, "data.active") && !strings.Contains(hook, "resolved") {
			t.Errorf("the %s hook never reads the organization the API resolved", name)
		}
	}
}
