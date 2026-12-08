// This oracle owns the promise that two resources never claim the same plural,
// checked on whether the generator refuses the second one. The plural becomes
// the table, the route segment, the permission string and the stem of emitted
// identifiers such as CreateLeaves and registerLeaves, so two resources
// sharing one plural declare the same functions twice and the project stops
// compiling. It owns internal/generate/plural_collision.go#Generator.checkPluralCollisions.
//
//	MakeNames("Calf").PluralSnake   // -> "calves"
//	MakeNames("Calve").PluralSnake  // -> "calves", the same table
//	checkPluralCollisions           // -> refuses the second, naming both and a way out
//
// The hook: both of those plurals are correct English, so this is not a
// pluralizer bug and no pluralizer can fix it. "Calf" and "calve" are two
// words with one plural, as are leaf and leave, life and live, half and halve.
// The only place the promise can be kept is the guard.
//
// The mechanism has two parts. The -ves list rewrites a final f or fe, and the
// default rule appends s, so a name ending in a -ves stem and the same name
// ending in that stem plus ve meet at one string. Nothing downstream
// re-checks: reservedModels keys on the Pascal name and checkFileCollisions
// keys on file paths, which are built from the singular and stay distinct.
//
// The laws:
//
//  1. For every pair of resource names whose PluralSnake is equal, and which
//     are two resources after Pascal conversion, the generator refuses the
//     second. Authority: reserved.go:18-21 gives this failure as the reason
//     that list exists, "Colliding with a framework model corrupts every one
//     of those"; file_collision.go:53 skips another resource's files saying it
//     is "a different mistake with a different message", and this is that
//     message. Reproduced before the guard existed: `grit generate resource
//     Leaf` then `grit generate resource Leave` both reported success and left
//     `go build ./...` failing in internal/factory, internal/policies and
//     internal/services.
//  2. For every pair of resource names whose PluralSnake differs, the
//     generator allows the second. Without this, a guard that refused
//     everything would satisfy law 1 (ORC-013).
//  3. For every non-empty word, Pluralize returns a non-empty string whose
//     first character is the word's own first character, case included. That
//     is what makes the answer a form of the word rather than a different
//     word, and it is the one thing true of all three branches. Authority:
//     pluralize.go:18-19, "Pluralize returns the plural form of a word".
//     Added after a gap check, not after a bug: see the test's own comment.
//
// How the oracle knows: the model predicts refusal from the construction of
// the pair rather than by asking the pluralizer, so it does not reproduce the
// classifier it judges (ORC-002). A pair built as stem+"calf" against
// stem+"calve" is known to collide without calling Pluralize; two unrelated
// stems are known not to. The histories vary the stem, and the two
// constructions are the declared states, each reached by construction rather
// than by chance, because random names almost never collide (ORC-015). The
// driver writes a manifest recording the first resource and runs the guard for
// the second; the check compares the verdict with the model at that one
// checkpoint.
//
// Limits. It says nothing about whether a plural is correct English. It says
// nothing about a project with no manifest, where the guard stands aside on
// purpose, nor about --force, which generates anyway. And Pluralize itself is
// not injective and cannot be: that is a property of English, recorded here so
// nobody states it as a law again.
package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// The stems whose plural is -ves. A name ending in one of these, and the same
// name ending in that stem plus "ve", are two resources with one plural. Named
// here independently of takesVes in production, so a change there does not
// quietly change what this oracle expects.
var oracleVesStems = []string{"calf", "half", "leaf", "self", "shelf", "knife", "life", "wife"}

// vesPartner is the word that shares a plural with a -ves word: the same word
// with its f or fe replaced by ve. calf and calve both give calves, knife and
// knive both give knives. This is a fact about the words, not a copy of the
// production rule, which asks a different question (does this end in a -ves
// stem) and is the thing being judged.
func vesPartner(ves string) string {
	if strings.HasSuffix(ves, "fe") {
		return strings.TrimSuffix(ves, "fe") + "ve"
	}
	return strings.TrimSuffix(ves, "f") + "ve"
}

// A stem is the part that varies: lower-case letters, the domain that Pascal
// conversion and snake_case both round-trip without loss. The grammar
// generates only legal resource names, so nothing is filtered afterwards
// (ORC-004).
func oracleStem(t *rapid.T, label string) string {
	return rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz")), 2, 6, -1).Draw(t, label)
}

// oracleRoot writes a project root whose manifest records one resource. The
// guard reads only the manifest, so the rest of a project is not needed, and
// rapid.T has no TempDir of its own, so this releases the directory through
// Cleanup (ORC-010).
func oracleRoot(t *rapid.T, firstResource string) string {
	root, err := os.MkdirTemp("", "grit-oracle-")
	if err != nil {
		t.Fatalf("could not make a project root: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })

	names := MakeNames(firstResource)
	entry := fmt.Sprintf(
		`{"format":1,"grit":"3.599.0","files":{%q:{"generator":%q,"grit":"3.599.0","hash":"sha256:x"}}}`,
		filepath.ToSlash(filepath.Join("apps", "api", "internal", "models", names.Snake+".go")),
		"resource:"+names.Pascal,
	)
	dir := filepath.Join(root, ".grit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("could not make .grit: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(entry), 0o644); err != nil {
		t.Fatalf("could not write the manifest: %v", err)
	}
	return root
}

// runGuard is the driver. It builds a project whose manifest records `first` as
// a generated resource, then asks the guard about `second`, and records the one
// observation the contract owes: whether it refused, and what it said.
func runGuard(t *rapid.T, first, second string) (refused bool, message string) {
	root := oracleRoot(t, first)

	def, err := ParseInlineFields(second, "name:string")
	if err != nil {
		t.Fatalf("the grammar produced a name the parser rejects: %q: %v", second, err)
	}
	g := newTestGenerator(root, "oracle/apps/api", def)

	guardErr := g.checkPluralCollisions(g.Names())
	if guardErr == nil {
		return false, ""
	}
	return true, guardErr.Error()
}

func TestTheGeneratorRefusesASecondResourceWithTheSamePlural(t *testing.T) {
	// Reach lives outside the campaign: rapid runs the closure once per
	// generated case, so a counter inside it would reset every time.
	reached := map[string]int{}

	rapid.Check(t, func(t *rapid.T) {
		stem := oracleStem(t, "stem")
		ves := oracleVesStems[rapid.IntRange(0, len(oracleVesStems)-1).Draw(t, "vesStem")]

		// Two declared states, each entered by construction rather than by
		// chance. "collides" builds the pair the -ves rule brings together;
		// "distinct" builds a pair nothing brings together.
		state := rapid.SampledFrom([]string{"collides", "distinct"}).Draw(t, "state")
		reached[state]++

		// The pair English brings together is the f-word and the ve-word:
		// calf against calve, knife against knive. Appending "ve" instead of
		// replacing the ending gives "calfve", which shares a plural with
		// nothing, and the first run of this oracle failed on exactly that
		// mistake in the model rather than on the guard.
		first, second := stem+ves, stem+vesPartner(ves)
		if state == "distinct" {
			first, second = stem+"ox", stem+"cat"
		}

		// The premise of both laws: these are two resources. If Pascal
		// conversion already made them one, neither law has anything to say.
		firstNames, secondNames := MakeNames(first), MakeNames(second)
		if firstNames.Pascal == secondNames.Pascal {
			t.Skipf("%q and %q are one resource after Pascal conversion", first, second)
		}

		// The model: predicted from the construction, not from the pluralizer.
		wantRefused := state == "collides"

		refused, message := runGuard(t, first, second)

		if refused != wantRefused {
			verdict := "allowed"
			if refused {
				verdict = "refused"
			}
			t.Fatalf("law %d: %q after %q was %s; the pair was built to %s (plurals %q and %q)",
				map[bool]int{true: 1, false: 2}[wantRefused],
				secondNames.Pascal, firstNames.Pascal, verdict, state,
				firstNames.PluralSnake, secondNames.PluralSnake)
		}

		// A refusal that does not say what collided, or offer a way on, is a
		// refusal somebody will pass --force to get past without reading.
		if !refused {
			return
		}
		for _, owed := range []string{firstNames.Pascal, secondNames.Pascal, firstNames.PluralSnake, "grit generate resource "} {
			if !strings.Contains(message, owed) {
				t.Errorf("the refusal does not mention %q:\n%s", owed, message)
			}
		}
	})

	for _, state := range []string{"collides", "distinct"} {
		if reached[state] == 0 {
			t.Errorf("reach: no history entered %q, so its law was never checked", state)
		}
	}
}

// ORC-006. A check comparing two expressions that are always equal passes
// every mutant, and nothing else in the run says so. The wrong design here is
// the one that was shipped until v3.599.0: no guard at all.
func TestThePluralGuardRejectsTheDesignThatHadNoGuard(t *testing.T) {
	noGuard := func(Names) error { return nil }

	const module = "oracle/apps/api"
	root := setupMinimalProject(t, module)
	writeManifest(t, root, map[string]string{
		"apps/api/internal/models/leaf.go": "resource:Leaf",
	})
	def, err := ParseInlineFields("Leave", "reason:string")
	if err != nil {
		t.Fatalf("ParseInlineFields: %v", err)
	}
	g := newTestGenerator(root, module, def)

	if noGuard(g.Names()) == nil && g.checkPluralCollisions(g.Names()) == nil {
		t.Fatal("calibration: law 1 does not reject the design that has no guard, so it would pass whatever the guard did")
	}
	if err := g.checkPluralCollisions(g.Names()); err == nil {
		t.Fatal("calibration: Leave after Leaf was allowed")
	}
}

// The new case, which is what makes law 1 a law rather than the Leaf and Leave
// story: a stem in no documentation, no test and no dictionary is predicted to
// be refused, and is.
func TestThePluralGuardRefusesAnUnseenStem(t *testing.T) {
	const module = "oracle/apps/api"
	for _, pair := range [][2]string{{"Zarqshelf", "Zarqshelve"}, {"Blemknife", "Blemknive"}} {
		root := setupMinimalProject(t, module)
		writeManifest(t, root, map[string]string{
			"apps/api/internal/models/" + MakeNames(pair[0]).Snake + ".go": "resource:" + pair[0],
		})
		def, err := ParseInlineFields(pair[1], "name:string")
		if err != nil {
			t.Fatalf("ParseInlineFields(%q): %v", pair[1], err)
		}
		g := newTestGenerator(root, module, def)

		if MakeNames(pair[0]).PluralSnake != MakeNames(pair[1]).PluralSnake {
			t.Fatalf("the prediction is wrong before the guard runs: %q gives %q and %q gives %q",
				pair[0], MakeNames(pair[0]).PluralSnake, pair[1], MakeNames(pair[1]).PluralSnake)
		}
		if err := g.checkPluralCollisions(g.Names()); err == nil {
			t.Errorf("%q after %q was allowed, and both own %q",
				pair[1], pair[0], MakeNames(pair[0]).PluralSnake)
		} else {
			fmt.Printf("predicted refusal holds: %s after %s, both own %q\n",
				pair[1], pair[0], MakeNames(pair[0]).PluralSnake)
		}
	}
}

// A second formulation (ORC-011), because law 1 and the guard could share a
// mistake about what "the same plural" means. This one asks through the
// identifiers the generator emits rather than through PluralSnake, so a fault
// in the naming variants shows as a disagreement. These four are exactly the
// three compile errors the collision produced before the guard existed.
func TestCollidingPluralsProduceCollidingIdentifiers(t *testing.T) {
	a, b := MakeNames("Leaf"), MakeNames("Leave")
	if a.Pascal == b.Pascal {
		t.Fatal("Leaf and Leave are expected to be two resources")
	}

	for _, emitted := range []struct {
		what string
		of   func(Names) string
	}{
		{"the factory helper", func(n Names) string { return "Create" + n.PluralPascal }},
		{"the policy registrar", func(n Names) string { return "register" + n.PluralPascal }},
		{"the stats dispatch case", func(n Names) string { return n.PluralSnake }},
		{"the route segment", func(n Names) string { return "/" + n.PluralKebab }},
	} {
		if emitted.of(a) != emitted.of(b) {
			t.Errorf("%s differs between the two resources, which contradicts the collision", emitted.what)
		}
	}
}

// Recorded rather than asserted: Pluralize is not injective, and no change to
// it can make it so, because calf and calve have one plural in English. A law
// stating otherwise is unsatisfiable, and this is here so nobody writes one.
func TestPluralizeIsNotInjectiveAndCannotBe(t *testing.T) {
	for _, pair := range [][2]string{{"calf", "calve"}, {"leaf", "leave"}, {"half", "halve"}} {
		if Pluralize(pair[0]) != Pluralize(pair[1]) {
			t.Errorf("%q and %q no longer share a plural; the guard's reason for existing has changed and this oracle needs rereading",
				pair[0], pair[1])
		}
	}
}

// Law 3: Pluralize answers for every word, and the answer is a form of that
// word.
//
// For every non-empty word, Pluralize returns a non-empty string whose first
// character is the word's own first character, case included. That is what
// makes it a plural rather than a different word, and it is the one thing true
// of all three branches: the irregular table re-cases exactly the first letter,
// the -ies and -ves rules replace the tail, and the default appends.
//
// Authority: pluralize.go:18-19, "Pluralize returns the plural form of a word",
// and the fact that MakeNames and the sequence generator both call it on
// whatever a developer typed after `grit generate resource`, where a panic is a
// crash with no message attached to the command that caused it.
//
// This law was never red on shipped code. It is here because the gap check
// found two cases nothing distinguished:
//
//   - at the -y rule, `len(lower) > 1` from `len(lower) >= 1`. The second form
//     reads lower[len(lower)-2] on a one-character word, so Pluralize("y")
//     panics. No test anywhere passed a single character.
//   - in the irregular branch, `word[0] >= 'A'` from `word[0] > 'A'`. The
//     second form treats a word beginning with exactly 'A' as lowercase, so
//     Pluralize("Axis") returns "axes". Two irregulars begin with A and no test
//     used either.
//
// Both are now reached by the fixed half of the campaign rather than left to a
// seed, because each is one specific string out of the whole alphabet.
//
// Calibrated by hand (ORC-006), because the second of those two no longer has
// a mutant: unicode.IsUpper is a call rather than a comparison, so the
// mutator cannot produce a boundary there at all. Reintroducing the behaviour
// as `unicode.IsUpper(first) && first != 'A'` fails this law at "Axis", and
// restoring `len(lower) >= 1` panics it at "y". Both from the fixed half, so
// neither depends on a seed.
func TestPluralizeAnswersForEveryWord(t *testing.T) {
	// The fixed half (ORC-007): one word on each boundary the function has.
	// "y" is the shortest input that enters the -y rule. "Axis" and "Analysis"
	// are the only irregulars beginning with A. "ox" is the shortest irregular.
	fixed := []string{
		"y", "Y", "a", "A", "s", "S", "f", "e", "x", "z",
		"Axis", "axis", "Analysis", "analysis", "ox", "Ox",
		"Person", "person", "PERSON", "Leaf", "Chef", "Shelf",
	}
	for _, word := range fixed {
		checkPluralIsAFormOf(t, word)
	}

	rapid.Check(t, func(t *rapid.T) {
		letters := rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"))
		word := rapid.StringOfN(letters, 1, 8, -1).Draw(t, "word")
		checkPluralIsAFormOf(t, word)
	})
}

// checkPluralIsAFormOf is law 2's check, and the only place either test
// reports a violation.
func checkPluralIsAFormOf(t rapid.TB, word string) {
	plural := Pluralize(word)
	if plural == "" {
		t.Fatalf("Pluralize(%q) is empty; a resource with no plural has no table, no route and no permission string", word)
	}
	if plural[0] != word[0] {
		t.Fatalf("Pluralize(%q) is %q, which starts with %q rather than %q; the plural of a word is a form of that word, and the generator uses both in the same file",
			word, plural, plural[:1], word[:1])
	}
}
