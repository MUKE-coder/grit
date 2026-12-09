package scaffold

import (
	"path/filepath"
	"strings"
	"testing"
)

// Nothing in the admin asks "are you sure" through the browser.
//
// confirm() is a grey system box with the page's address in it, no theme, no
// focus ring, and a button order that differs by platform. It was used in
// three places - revoking an agent key, deleting a public form share,
// deleting a role - not because anybody preferred it but because ConfirmModal
// took an `open` prop, so asking a question needed a piece of state, a
// handler and a remembered row. useConfirm returns a promise, which reads
// like the call it replaces, and that is the only reason a sweep like this
// stays swept.
//
// The exception is the unsaved-changes guard, which runs inside a click
// listener on the document during a navigation. It has to answer before the
// event finishes, and a promise cannot: awaiting one lets the navigation
// through while the dialog is still open. Named here so the next person does
// not spend an afternoon discovering that.
func TestTheAdminNeverAsksThroughTheBrowser(t *testing.T) {
	root := t.TempDir()
	allowed := filepath.Join(root, "apps", "admin", "components", "forms", "unsaved-guard.tsx")

	for path, body := range adminFileMap(root, tripleOptions()) {
		if !strings.HasSuffix(path, ".tsx") && !strings.HasSuffix(path, ".ts") {
			continue
		}
		if path == allowed {
			continue
		}
		for _, call := range []string{"window.confirm(", " confirm(\"", "(confirm("} {
			if strings.Contains(body, call) {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s asks through the browser (%s). Use useConfirm from "+
					"components/ui/use-confirm: const { confirm, dialog } = useConfirm(), "+
					"then await confirm({...}) and render {dialog}.", rel, strings.TrimSpace(call))
			}
		}
	}
}

// The guard above is only worth anything if the file it excuses is really
// the one with the browser call in it.
//
// A sweep whose exception has drifted passes by excusing nothing, which is
// the quiet way this kind of test stops working.
func TestTheUnsavedGuardIsStillTheOneException(t *testing.T) {
	if !strings.Contains(adminUnsavedGuard(), "window.confirm(") {
		t.Error("the unsaved-changes guard no longer calls window.confirm, so the " +
			"exception in the sweep above is excusing a file that does not need it. " +
			"Delete the exception.")
	}
}
