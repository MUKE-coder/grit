package main

import (
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/plugin"
)

// A plugin index is only an index if you can ask it a question. `grit plugin
// list` printed all of it, which stops being an answer the moment the list is
// longer than a screen (PHASES.md 7.3).

func TestSearchMatchesWhatAPluginDoes(t *testing.T) {
	// The point of searching the summary and description rather than the name:
	// somebody looking for a plugin searches for the job, not the product. None
	// of these terms is in the name of the plugin that should answer it.
	for term, want := range map[string]string{
		"billing":       "stripe",
		"subscriptions": "stripe",
		"organization":  "multitenant",
	} {
		t.Run(term, func(t *testing.T) {
			var hits []string
			for _, p := range plugin.All() {
				if matchesTerm(term, p.Name, p.Summary, p.Description) {
					hits = append(hits, p.Name)
				}
			}
			found := false
			for _, h := range hits {
				if h == want {
					found = true
				}
			}
			if !found {
				t.Errorf("searching %q did not find %q; found %v", term, want, hits)
			}
			// And it must not match the name, or the test is only proving that
			// substring search works on names.
			if strings.Contains(strings.ToLower(want), term) {
				t.Errorf("%q is in the name %q, so this case does not test the summary", term, want)
			}
		})
	}
}

func TestSearchIsCaseInsensitiveAndMatchesSubstrings(t *testing.T) {
	cases := []struct {
		name   string
		term   string
		fields []string
		want   bool
	}{
		{"exact", "stripe", []string{"stripe"}, true},
		{"different case in the term", "stripe", []string{"Stripe Payments"}, true},
		{"different case in the field", "STRIPE", []string{"stripe"}, true},
		{"a prefix of a longer word", "auth", []string{"authentication"}, true},
		{"a later field", "views", []string{"saved", "Table views you can keep"}, true},
		{"no match anywhere", "quantum", []string{"stripe", "payments"}, false},
		{"no fields at all", "stripe", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchesTerm(strings.ToLower(tc.term), tc.fields...); got != tc.want {
				t.Errorf("matchesTerm(%q, %v) = %v, want %v", tc.term, tc.fields, got, tc.want)
			}
		})
	}
}

// The command has to be registered, not merely written. A subcommand nobody
// adds to the tree passes every unit test it has and does not exist.
func TestSearchAndInfoAreRegistered(t *testing.T) {
	want := map[string]bool{"search": false, "info": false, "list": false}
	for _, c := range pluginCmd().Commands() {
		name := strings.Fields(c.Use)[0]
		if _, ok := want[name]; ok {
			want[name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("grit plugin %s is not registered", name)
		}
	}
}

// Every name this CLI prints has to be a name it can then describe.
//
// Before this, `grit plugin info` looked only at the built-in registry, so
// every community plugin listed two commands earlier answered "unknown
// plugin". That reads as the index being wrong rather than the lookup being
// partial, and the index is the thing we are asking people to submit to.
func TestEveryCommunityPluginCanBeDescribed(t *testing.T) {
	entries := plugin.Community()
	if len(entries) == 0 {
		t.Skip("the community index is empty, so there is nothing to describe")
	}
	for _, c := range entries {
		if _, err := plugin.Get(c.Name); err == nil {
			// Also built in, so info finds it on the first lookup.
			continue
		}
		var resolved bool
		for _, candidate := range plugin.Community() {
			if strings.EqualFold(candidate.Name, c.Name) {
				resolved = true
				break
			}
		}
		if !resolved {
			t.Errorf("community plugin %q is listed but info cannot resolve it", c.Name)
		}
		// The fallback is only useful if there is something to print.
		if strings.TrimSpace(c.Repo) == "" {
			t.Errorf("community plugin %q has no repo, so info would print a blank line", c.Name)
		}
	}
}

// The three fields box 7.3 is actually about. They are optional, and the
// reason they are optional is the reason they must be *printed* when absent:
// a missing row reads as "no problems here", which is a claim nobody made.
func TestCompatibilityFieldsAreOptionalAndParsed(t *testing.T) {
	for _, c := range plugin.Community() {
		// Nothing asserts these are set. What matters is that a set value is a
		// plausible version rather than prose, because the output presents it
		// as one.
		for label, v := range map[string]string{"tested_with": c.TestedWith, "min_grit": c.MinGrit} {
			if v == "" {
				continue
			}
			if strings.ContainsAny(v, " \t") || !strings.Contains(v, ".") {
				t.Errorf("%s: %s is %q, which is not a bare version", c.Name, label, v)
			}
		}
	}
}
