package scaffold

import (
	"os"
	"strings"
	"testing"
)

// TestEveryRoutesRepairAnchorIsInTheTemplate reads both sides of a pair that
// has to agree: the anchor a repair matches on, and the template that is
// supposed to contain it.
//
// A repair whose anchor is wrong does not fail. It warns, or returns the
// source untouched, and the upgrade reports success. That is how the knowledge
// base shipped mounted on new projects and absent from every existing one: the
// anchor had been written through a heredoc that ate its escapes, so the
// string it compared against was the text "' + TAB + TAB + '" rather than two
// tabs. A test per side would have passed. This one reads both.
func TestEveryRoutesRepairAnchorIsInTheTemplate(t *testing.T) {
	// api_files.go holds routes.go, models/user.go and main.go verbatim inside
	// raw string literals, so an anchor's decoded value appears in it as-is.
	source, err := os.ReadFile("api_files.go")
	if err != nil {
		t.Fatalf("reading the template source: %v", err)
	}
	templates := string(source)

	anchors := map[string]string{
		"aiUsageModelAnchor":      aiUsageModelAnchor,
		"aiUsageInitAnchor":       aiUsageInitAnchor,
		"aiAdminRouteAnchor":      aiAdminRouteAnchor,
		"knowledgeSettingsAnchor": knowledgeSettingsAnchor,
		"knowledgeHandlerAnchor":  knowledgeHandlerAnchor,
		"knowledgeWriteAnchor":    knowledgeWriteAnchor,
		"chatRoutesAnchor":        chatRoutesAnchor,
		"knowledgeHandlerLine":    knowledgeHandlerLine,
		"chatHandlerLine":         chatHandlerLine,
	}

	for name, anchor := range anchors {
		if anchor == "" {
			t.Errorf("%s is empty, so it matches everywhere", name)
			continue
		}
		if strings.Contains(anchor, "' + ") {
			t.Errorf("%s reads %q: that is a heredoc's escapes written out as text, "+
				"not the line it is meant to match", name, anchor)
			continue
		}
		if n := strings.Count(templates, anchor); n != 1 {
			t.Errorf("%s appears %d times in the templates, want exactly 1.\n"+
				"The repair it belongs to matches nothing (or picks one of several), "+
				"so an upgraded project silently does without it.\nAnchor: %q",
				name, n, anchor)
		}
	}

	// aiRoutesInsideTheGuard is deliberately absent from the template: it is
	// the shape v3.611.0 wrote, and the pass that owns it exists to take it
	// out again. A test asserting it is present would be asserting the bug.
	if strings.Contains(templates, aiRoutesInsideTheGuard) {
		t.Error("the template still writes the AI admin routes inside the MCP guard, " +
			"so a project with AI on and MCP off gets screens that answer 404")
	}
}
