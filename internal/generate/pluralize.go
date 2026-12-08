package generate

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The words ending in f or fe whose plural is -ves. Everything else ending
// that way takes -s, which is the default at the end of Pluralize.
//
// Kept as a list because English keeps it as a list. Adding a word here is the
// whole fix for "this plural is wrong"; adding a suffix rule is how the bug
// this replaced came about.
var takesVes = []string{
	"knife", "life", "wife",
	"calf", "elf", "half", "leaf", "loaf", "self", "sheaf", "shelf",
	"thief", "wolf",
	"dwarf", "hoof", "scarf", "wharf",
}

// Pluralize returns the plural form of a word.
// Handles common English pluralization rules.
func Pluralize(word string) string {
	if word == "" {
		return word
	}

	lower := strings.ToLower(word)

	// Irregular plurals
	irregulars := map[string]string{
		"person":   "people",
		"child":    "children",
		"mouse":    "mice",
		"goose":    "geese",
		"man":      "men",
		"woman":    "women",
		"tooth":    "teeth",
		"foot":     "feet",
		"ox":       "oxen",
		"datum":    "data",
		"medium":   "media",
		"index":    "indices",
		"matrix":   "matrices",
		"vertex":   "vertices",
		"crisis":   "crises",
		"axis":     "axes",
		"analysis": "analyses",
	}

	if plural, ok := irregulars[lower]; ok {
		// unicode.IsUpper on the decoded first rune, rather than the byte range
		// 'A' to 'Z' this used to be. Two reasons, both from a gap check. The
		// upper bound of that range was a boundary no input could decide: it
		// only matters for a word whose first byte is exactly 'Z', and no
		// irregular begins with one. And the byte form answered "not a capital"
		// for every capital outside ASCII, which is not what the line asks.
		first, _ := utf8.DecodeRuneInString(word)
		if unicode.IsUpper(first) {
			return strings.ToUpper(plural[:1]) + plural[1:]
		}
		return plural
	}

	// Words ending in -y preceded by a consonant → -ies
	if strings.HasSuffix(lower, "y") && len(lower) > 1 {
		prev := lower[len(lower)-2]
		if prev != 'a' && prev != 'e' && prev != 'i' && prev != 'o' && prev != 'u' {
			return word[:len(word)-1] + "ies"
		}
	}

	// Words ending in -s, -sh, -ch, -x, -z → -es
	//
	// There was a -ss test here too, which could never be the test that
	// decided: every word ending in -ss ends in -s, and -s is checked first in
	// the same chain. No input distinguished them. -sh stays, because a word
	// ending in -sh ends in -h.
	if strings.HasSuffix(lower, "s") ||
		strings.HasSuffix(lower, "sh") ||
		strings.HasSuffix(lower, "ch") ||
		strings.HasSuffix(lower, "x") ||
		strings.HasSuffix(lower, "z") {
		return word + "es"
	}

	// Words ending in -f or -fe that take -ves. English has no rule here, only
	// a list: chef, roof, belief, staff and cliff all end the same way and all
	// take -s.
	//
	// This was a suffix rule until v3.599.0, and it rewrote every one of them:
	// "cheves", "rooves", "believes", and in the double-f words it dropped a
	// letter as well, giving "stafves" and "clifves". 27 of 27 probed words in
	// that class were wrong, while 12 of 12 words that really do take -ves were
	// right, so the rule was correct for the set it was written from and wrong
	// for everything else ending the same way.
	//
	// Matched as a suffix rather than a whole word, so a compound follows its
	// head: bookshelf gives bookshelves, myself gives myselves.
	for _, stem := range takesVes {
		if !strings.HasSuffix(lower, stem) {
			continue
		}
		if strings.HasSuffix(stem, "fe") {
			return word[:len(word)-2] + "ves"
		}
		return word[:len(word)-1] + "ves"
	}

	// Default: add -s
	return word + "s"
}
