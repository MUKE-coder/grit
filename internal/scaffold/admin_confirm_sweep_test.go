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

// The modal every one of those confirms renders must behave like a modal.
//
// It did not. It was a styled div: no role, so a screen reader announced
// nothing; no aria-modal, so the page behind stayed in the reading order; no
// Escape, so the only way out was the mouse; and no focus management, so the
// next Tab landed on whatever was behind it. All four fail only for people
// using a keyboard or a screen reader, which is why it shipped for months.
//
// Both admins, because the Vite one is a translation of this file and a
// translation can drop a line.
func TestTheConfirmModalBehavesLikeAModal(t *testing.T) {
	root := t.TempDir()
	panels := map[string]string{
		"Next":     adminFileMap(root, tripleOptions())[filepath.Join(root, "apps", "admin", "components", "ui", "confirm-modal.tsx")],
		"TanStack": adminTanStackFileMap(root, Options{ProjectName: "app", Architecture: ArchTriple, Theme: "atlas"})[filepath.Join(root, "apps", "admin", "src", "components", "ui", "confirm-modal.tsx")],
	}

	for name, body := range panels {
		if body == "" {
			t.Errorf("%s: no confirm-modal.tsx in the file map", name)
			continue
		}
		for _, want := range []struct{ fragment, why string }{
			{`aria-modal="true"`, "the page behind stays in the reading order"},
			{`role={variant === "danger" ? "alertdialog" : "dialog"}`, "a screen reader announces nothing"},
			{`aria-labelledby="confirm-title"`, "the dialog is announced without its question"},
			{`id="confirm-title"`, "aria-labelledby points at nothing"},
			{`id="confirm-description"`, "aria-describedby points at nothing"},
			{`event.key === "Escape"`, "the only way out is the mouse"},
			{`event.key !== "Tab"`, "Tab leaves the dialog for the page behind it"},
			{"safe.current?.focus()", "focus stays outside, so the first Tab is the page behind"},
			{"back.focus()", "focus is lost when the dialog closes"},
		} {
			if !strings.Contains(body, want.fragment) {
				t.Errorf("%s confirm-modal.tsx is missing %s, so %s", name, want.fragment, want.why)
			}
		}
	}
}
