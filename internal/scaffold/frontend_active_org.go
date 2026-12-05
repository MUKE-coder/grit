package scaffold

import "strings"

// ActiveOrgStorageKey is the localStorage key a project remembers its active
// organization under.
//
// Scoped to the project, because the browser scopes storage by origin and
// every Grit project in development is served from the same one. Two projects
// on localhost:3000 used to share a single "grit.active_org", so the id left
// behind by the last one was sent as X-Organization-ID by the next one, which
// answered 404 to every request including /api/auth/me. v3.595.0 made the
// client heal from that; this stops it happening at all. The two are
// complementary: scoping stops the collision, healing covers an organization
// that was deleted or a membership revoked, which no amount of scoping helps.
//
// Anything deriving this key must call this function. A second copy of the
// string is a pair that has to agree, and such a pair goes wrong silently.
func ActiveOrgStorageKey(project string) string {
	return "grit." + storageScope(project) + ".active_org"
}

// storageScope reduces a project name to the characters a storage key can
// safely carry. ValidateProjectName already allows only these, so this is for
// a project whose directory was renamed by hand after it was generated.
func storageScope(project string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(project) {
		usable := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-'
		if usable {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "app"
	}
	return b.String()
}

// activeOrgTS emits lib/active-org.ts, the one place a client remembers which
// organization the reader is working in.
//
// It exists in every project, with or without the multitenant plugin, because
// the thing that reads it is the API client, and the API client is rewritten
// by every upgrade. A plugin that injected the header into api-client.ts would
// make that file read as the developer's own edit: the injection would survive
// and the file would stop receiving the fixes that actually matter in it,
// which are CSRF, token refresh and the 401 retry. So the plumbing is the
// framework's and the value is the plugin's. See grit#141.
//
// With no organization set, getActiveOrg returns null and the client sends no
// header, which is exactly what a single-tenant project wants.
func activeOrgTS(opts Options) string {
	return `/**
 * Which organization the reader is working in.
 *
 * The API resolves the active organization from X-Organization-ID, and this is
 * where the client remembers which one to send. Set by the organization
 * switcher the multitenant plugin installs; null in a project that has no
 * organizations, in which case no header is sent at all.
 *
 * Per browser, not per account: it is a view preference, and the API verifies
 * membership on every request regardless of what arrives in the header. A
 * forged id gets a 404, not another tenant's data.
 *
 * The key carries the project name because the browser scopes storage by
 * origin, and every project in development shares localhost:3000. Without it
 * the last project to run leaves an organization id the next one sends on
 * every request, and gets a 404 on all of them.
 */

const KEY = "` + ActiveOrgStorageKey(opts.ProjectName) + `";

/**
 * Every listener, so a change reaches the switcher, the query cache and
 * anything else watching without prop-drilling through the layout.
 */
type Listener = (orgID: string | null) => void;
const listeners = new Set<Listener>();

/**
 * Read in memory as well as in storage.
 *
 * Storage can throw (a private window, blocked site data) and can be absent
 * (server rendering), and a client that cannot read it must still send the
 * organization chosen a moment ago in this tab. So the memory copy is the
 * answer and storage is how it survives a reload.
 */
let current: string | null = null;
let loaded = false;

function load(): string | null {
  if (loaded) return current;
  loaded = true;
  if (typeof window === "undefined") return null;
  try {
    current = window.localStorage.getItem(KEY) || null;
  } catch {
    // Private window, blocked site data, or a browser that refuses. The
    // switcher still works for this page's lifetime.
    current = null;
  }
  return current;
}

/** The active organization, or null when the reader has not chosen one. */
export function getActiveOrg(): string | null {
  return load();
}

/**
 * Choose one, or pass null to go back to whatever the API decides.
 *
 * Callers must clear their query cache: every list the reader is looking at
 * was fetched for the previous organization, and showing those rows under a
 * new organization's name is worse than showing nothing. useActiveOrg does
 * that; a caller going direct has to.
 */
export function setActiveOrg(orgID: string | null): void {
  load();
  if (current === orgID) return;
  current = orgID;
  if (typeof window !== "undefined") {
    try {
      if (orgID) window.localStorage.setItem(KEY, orgID);
      else window.localStorage.removeItem(KEY);
    } catch {
      // Not fatal: the choice holds for this page.
    }
  }
  for (const fn of listeners) fn(orgID);
}

/** Watch for a change. Returns the unsubscribe. */
export function subscribeActiveOrg(fn: Listener): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}
`
}
