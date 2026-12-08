package generate

import "testing"

func TestPluralize(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		// Irregulars
		{"person", "people"},
		{"Person", "People"},
		{"child", "children"},
		{"mouse", "mice"},
		{"man", "men"},
		{"woman", "women"},
		{"tooth", "teeth"},
		{"foot", "feet"},
		{"datum", "data"},
		{"index", "indices"},
		{"matrix", "matrices"},

		// -y → -ies (consonant before y)
		{"Category", "Categories"},
		{"category", "categories"},
		{"story", "stories"},
		{"country", "countries"},
		{"city", "cities"},
		{"party", "parties"},

		// -y stays (vowel before y)
		{"day", "days"},
		{"key", "keys"},
		{"boy", "boys"},

		// -s, -sh, -ch, -x, -z → -es
		{"class", "classes"},
		{"bush", "bushes"},
		{"church", "churches"},
		{"box", "boxes"},
		{"buzz", "buzzes"},

		// -f / -fe → -ves
		{"leaf", "leaves"},
		{"knife", "knives"},
		{"life", "lives"},
		{"wife", "wives"},
		{"shelf", "shelves"},
		{"half", "halves"},
		{"wolf", "wolves"},
		{"thief", "thieves"},
		// A compound follows its head, because takesVes matches as a suffix.
		{"bookshelf", "bookshelves"},

		// Everything else ending in f, ff or fe takes -s. These were a suffix
		// rule until v3.599.0, which gave "cheves", "rooves" and "believes",
		// and dropped a letter in the double-f words: "stafves", "clifves".
		{"chef", "chefs"},
		{"roof", "roofs"},
		{"belief", "beliefs"},
		{"brief", "briefs"},
		{"proof", "proofs"},
		{"chief", "chiefs"},
		{"staff", "staffs"},
		{"cliff", "cliffs"},
		{"tariff", "tariffs"},
		{"safe", "safes"},
		{"cafe", "cafes"},

		// Default: add -s
		{"Post", "Posts"},
		{"post", "posts"},
		{"Product", "Products"},
		{"User", "Users"},
		{"Comment", "Comments"},
		{"Tag", "Tags"},
		{"Blog", "Blogs"},

		// Edge cases
		{"", ""},
		// One character, which is the shortest input that enters the -y rule.
		{"y", "ys"},
		{"a", "as"},
		// The two irregulars beginning with A, which the case test used to get
		// wrong if its lower bound moved by one.
		{"Axis", "Axes"},
		{"Analysis", "Analyses"},
	}

	for _, tt := range tests {
		got := Pluralize(tt.input)
		if got != tt.want {
			t.Errorf("Pluralize(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
