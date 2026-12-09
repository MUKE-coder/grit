package scaffold

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The assistant page is the one page whose height must be exact.
//
// Every other admin page grows and lets the document scroll. A chat page
// cannot: its composer is pinned to the bottom of its own column, so if the
// document scrolls too, the composer drifts off the screen and the reader
// scrolls a page to reach the box they are typing in.
//
// That makes its height a number derived from three others, in two other
// files, and a magic number in a calc() is exactly the sort of thing a later
// change to the dock or the top bar breaks without a word. So the three are
// read here and added up.
func TestTheAssistantPageIsExactlyTheHeightOfTheSpaceItIsGiven(t *testing.T) {
	root := t.TempDir()
	files := adminFileMap(root, tripleOptions())

	topbar := files[filepath.Join(root, "apps", "admin", "components", "chrome", "TopBar.tsx")]
	layout := files[filepath.Join(root, "apps", "admin", "components", "layout", "admin-layout.tsx")]
	page := files[filepath.Join(root, "apps", "admin", "app", "(dashboard)", "system", "assistant", "page.tsx")]
	for name, body := range map[string]string{"topbar": topbar, "admin layout": layout, "assistant page": page} {
		if body == "" {
			t.Fatalf("no %s in the file map, so this test is checking nothing", name)
		}
	}

	// The top bar's own height.
	bar := regexp.MustCompile(`h-\[(\d+)px\]`).FindStringSubmatch(topbar)
	if bar == nil {
		t.Fatalf("the top bar no longer declares h-[Npx], so the assistant page cannot be measured against it")
	}
	barPx, _ := strconv.Atoi(bar[1])

	// main's padding above and below the page.
	main := regexp.MustCompile(`<main[^>]*className="([^"]*)"`).FindStringSubmatch(layout)
	if main == nil {
		t.Fatal("no <main> with a className in components/layout/admin-layout.tsx")
	}
	classes := strings.Fields(main[1])
	py := tailwindRem(t, classes, "py-")
	pb := tailwindRem(t, classes, "pb-")
	if py == 0 || pb == 0 {
		t.Fatalf("main's padding is %v, and this test needs a py- and a pb- to add up", classes)
	}

	wantRem := float64(barPx)/16 + py + pb
	want := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(wantRem, 'f', 2, 64), "0"), ".")

	got := regexp.MustCompile(`h-\[calc\(100dvh-([0-9.]+)rem\)\]`).FindStringSubmatch(page)
	if got == nil {
		t.Fatalf("the assistant page no longer sizes itself with h-[calc(100dvh-Nrem)], so the composer may scroll off the bottom")
	}
	if got[1] != want {
		t.Errorf("the assistant page reserves %srem, but the top bar (%dpx) plus main's py-%g and pb-%g come to %srem. "+
			"Too little and the document scrolls as well as the message list; too much and the composer floats above the fold.",
			got[1], barPx, py*4, pb*4, want)
	}
}

// tailwindRem reads the first class with the given prefix as rem. Tailwind's
// spacing scale is 0.25rem per step.
func tailwindRem(t *testing.T, classes []string, prefix string) float64 {
	t.Helper()
	for _, class := range classes {
		if !strings.HasPrefix(class, prefix) || strings.Contains(class, ":") {
			continue
		}
		step, err := strconv.ParseFloat(strings.TrimPrefix(class, prefix), 64)
		if err != nil {
			continue
		}
		return step * 0.25
	}
	return 0
}
