package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every link to the organization screen points at the URL the screen is
// written at.
//
// Two things that had to agree with nothing comparing them. The page goes to
// app/(app)/organization in a project with the customer area and to
// app/account/organization without it, and a route group in parentheses is not
// part of the URL, so those are /organization and /account/organization. Both
// the navbar switcher and the page shown after accepting an invitation spelled
// the second one, always.
//
// So in any --saas project the navbar's "Create or join an organization" was a
// 404, and so was "Go to your organizations" after accepting an invite: the
// two entry points to the feature the plugin exists for.
func TestEveryOrganizationLinkMatchesThePage(t *testing.T) {
	for _, tc := range []struct {
		name          string
		customerArea  bool
		wantPage      string
		wantLink      string
		forbiddenLink string
	}{
		{
			name:          "with the customer area",
			customerArea:  true,
			wantPage:      "apps/web/app/(app)/organization/page.tsx",
			wantLink:      "/organization",
			forbiddenLink: "/account/organization",
		},
		{
			name:         "without it",
			customerArea: false,
			wantPage:     "apps/web/app/account/organization/page.tsx",
			wantLink:     "/account/organization",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.customerArea {
				if err := os.MkdirAll(filepath.Join(root, "apps", "web", "app", "(app)"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			ctx := Context{Root: root, Module: "shop/apps/api", Architecture: "triple", Frontend: "next"}
			files := multitenantFiles(ctx)

			if _, ok := files[tc.wantPage]; !ok {
				t.Fatalf("the organization page is not at %s; the rest of this test is about links to it", tc.wantPage)
			}

			for _, name := range []string{
				"apps/web/components/OrganizationSwitcher.tsx",
				"apps/web/app/invitations/accept/page.tsx",
			} {
				body := files[name]
				if body == "" {
					t.Fatalf("%s was not written", name)
				}
				if !strings.Contains(body, tc.wantLink) {
					t.Errorf("%s links to no %s, so nothing reaches the organization screen", name, tc.wantLink)
				}
				if tc.forbiddenLink != "" && strings.Contains(body, tc.forbiddenLink) {
					t.Errorf("%s still links to %s, which this project does not serve: that link is a 404",
						name, tc.forbiddenLink)
				}
			}
		})
	}
}

// The Vite app keeps its own route file, and that one really is at
// /account/organization, so its links must not be rewritten with the Next
// app's answer.
func TestTheViteOrganizationLinkIsLeftAlone(t *testing.T) {
	root := t.TempDir()
	// The directory the Next predicate looks for, to prove the Vite branch
	// does not consult it.
	if err := os.MkdirAll(filepath.Join(root, "apps", "web", "app", "(app)"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := Context{Root: root, Module: "shop/apps/api", Architecture: "triple", Frontend: "vite"}
	files := multitenantFiles(ctx)

	route := files["apps/web/src/routes/account.organization.tsx"]
	if !strings.Contains(route, `createFileRoute("/account/organization")`) {
		t.Fatalf("the Vite route is no longer /account/organization:\n%s", route)
	}
	for _, name := range []string{
		"apps/web/src/components/OrganizationSwitcher.tsx",
		"apps/web/src/pages/invitation-accept.tsx",
	} {
		if !strings.Contains(files[name], "/account/organization") {
			t.Errorf("%s no longer points at the URL the Vite route serves", name)
		}
	}
}
