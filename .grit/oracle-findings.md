# Oracle findings

Written by `grit-oracle`. Every finding has a probe anybody can rerun and, where
it is a bug, a failing law that proves it. `grit-oracle` does not fix what it
finds: the owner column says who does, and nothing here is closed by anybody
else, because nobody else holds the law.

Two sessions so far. Session 1 is the resource generator's naming; session 2 is
list pagination, found by running the method against a freshly generated
project rather than against this repository, and recorded here because the
project it ran in was a throwaway and the templates it found faults in are not.

Session 1, 2026-12-08. Spot: resource naming, `internal/generate`. Chosen
because `git log --grep fix` puts `internal/generate/templates.go` and
`generator.go` in the top ten most-fixed files, and because the plural decides
the table, the route and the identifier stems all at once, which is the shape a
law catches best.

| ID | Finding | Kind | Severity | Owner | Status |
|---|---|---|---|---|---|
| OF-001 | Two resources whose plurals collide leave the project unbuildable, and the generator reports success | possible bug | high | framework | fixed, oracle green, v3.599.0 |
| OF-002 | Every word ending in f or fe gets -ves, including the 27 tested that take -s | possible bug | medium | framework | fixed, v3.599.0 |
| OF-003 | A name that is already plural is accepted and pluralised again: `Users` gives table `userses` | design question | medium | needs a decision | open |
| OF-004 | Case handling differs between the irregular and the regular branches | untested behaviour | low | framework | open, needs OF-003's decision first |
| OF-005 | The `-ss` suffix test cannot change a result | cleanup | low | framework | fixed, v3.599.0 |

Two notes on how this session went, because both are the method working rather
than anecdotes.

**The law was first stated at the wrong level.** It began as "for every pair of
distinct resource names, their plurals differ", owned by `MakeNames`. That law
is unsatisfiable: `calf` and `calve` have one plural in English, and so do
`leaf` and `leave`. Fixing the pluralizer left it red, which is how the mistake
surfaced. The law moved to the only place it can hold, the generator's refusal,
and `TestPluralizeIsNotInjectiveAndCannotBe` now records the impossibility so
nobody states it as a law again.

**The oracle's first red run was the oracle's own model.** It built the
colliding pair by appending `ve` to a `-ves` stem, giving `calfve`, which
collides with nothing. The guard was right to allow it. The model now replaces
the `f` or `fe` rather than appending, and `vesPartner` carries the reason.

---

## OF-001: colliding plurals leave the project unbuildable

- **Kind:** possible bug
- **Class:** any two resource names whose `PluralSnake` is equal. The `-ves`
  rule rewrites a final `f` or `fe`, and the default rule appends `s`, so
  `stem+f`, `stem+fe` and `stem+ve` all reach `stem+ves`. Of 139 realistic
  resource names probed, 10 plurals are claimed by two names each, and seven of
  those pairs are ordinary English: belief/believe, leaf/leave, life/live,
  half/halve, shelf/shelve, calf/calve, serf/serve.
- **Authority:** `internal/generate/reserved.go:18-21` states this exact failure
  as the reason the reserved list exists: "A resource is not just its model,
  generating one also injects routes, handler wiring, permissions and a
  resource definition, all keyed on the same name. Colliding with a framework
  model corrupts every one of those." `internal/generate/file_collision.go:12`
  states that the generator "refuses to generate over a file the scaffold
  owns". A plural collision corrupts the same four things, and neither guard
  sees it: `reservedModels` keys on the Pascal name, and `checkFileCollisions`
  keys on file paths, which are built from the singular and so stay distinct.
- **Smallest case:** on a generated project,
  `grit generate resource Leaf --fields "name:string"` then
  `grit generate resource Leave --fields "reason:string"`. Both print
  "✅ Resource generated successfully" and both print "creates the leaves
  table". Then `go build ./...`:

```
internal/factory/leave.go:45:6:   CreateLeaves redeclared in this block
internal/policies/leave.go:17:6:  registerLeaves redeclared in this block
internal/services/resource_stats_dispatch.go:66:7: duplicate case "leaves"
```

- **Why it matters:** the project stops compiling, with errors in three files
  the developer has never opened and nothing connecting them to the command
  that caused it. `Leave` is a resource name any leave-management or HR product
  has, and `Live` is one any streaming product has. In a project with the admin
  and web apps the damage is wider: `PluralKebab` is also the admin resource
  directory, the `use-<plural>.ts` hook filename and the Expo route directory,
  so the second resource writes over the first one's screens.
- **Why the tests miss it:** `pluralize_test.go` is 40 single-word examples. It
  covers `leaf`, `knife` and `life` for the `-ves` rule and never a pair, and
  no test anywhere generates two resources whose plurals are equal. A test per
  word cannot see a property of a pair.
- **How often:** 10 colliding plurals in 139 probed names; the oracle's
  campaign finds a counterexample in its first case at any seed.
- **Oracle:** `internal/generate/pluralize_oracle_test.go`, law 1, owning
  `pluralize.go#Pluralize` through `generator.go#MakeNames`.
- **RED:** `-rapid.seed=229140357681382002` on unchanged code, minimised to
  stem `aa`: resources `Aaf` and `Aave` both own `aaves`.
- **Second formulation (ORC-011):** asked through the identifiers the generator
  emits rather than through `PluralSnake`, `Leaf` and `Leave` agree on all four:
  `CreateLeaves`, `registerLeaves`, the stats dispatch case `leaves`, and the
  route `/leaves`. Those are exactly the three compile errors above, predicted
  before the build was read.
- **New case (the law is a law, not a list):** the law predicts a collision for
  a stem in no dictionary and no test. `Zarqf` and `Zarqve` both own `zarqves`.
- **Owner:** framework. The fix is a guard in the generator, not in any
  generated file.
- **Fix:** `internal/generate/plural_collision.go`, called from the pre-flight
  block in `generator.go` beside `checkFileCollisions`, which is where that
  file's own comment said this message belonged. It reads the resources the
  manifest already records, so nothing new is maintained by hand.
- **GREEN:** `TestTheGeneratorRefusesASecondResourceWithTheSamePlural` passes
  100 generated cases, both declared states reached. Verified through the CLI
  on a generated project: `grit generate resource Leave` after `Leaf` now
  prints `"Leave" and "Leaf" both become "leaves"`, names the consequence,
  suggests `CustomerLeave`, and exits 1.
- **Not fixed, and deliberately:** a project with no manifest, where the guard
  stands aside as `checkFileCollisions` does, and `--force`, which generates
  anyway. Both are in the oracle's limits.

## OF-002: the -ves rule applies to every f and fe word

- **Kind:** possible bug
- **Class:** every word ending in `f`, `ff` or `fe` whose English plural adds
  `s`. The rule has no exceptions, so it rewrites all of them. 27 of 27 probed
  words in this class are wrong, and 12 of 12 words that genuinely take `-ves`
  are right, so the boundary is clean: the rule is correct for the set it was
  written for and wrong for everything else that ends the same way.
- **Authority:** `internal/generate/pluralize.go:5-6`, the docstring:
  "Pluralize returns the plural form of a word. Handles common English
  pluralization rules." `chef`, `roof`, `belief`, `staff` and `cliff` are
  common, and the returned string is not the plural form.
- **Smallest case:** `Pluralize("chef")` is `"cheves"`, expected `"chefs"`.
  Worse in the double-f words, where the rule drops a letter:
  `Pluralize("staff")` is `"stafves"` and `Pluralize("cliff")` is `"clifves"`.
- **Why it matters:** the plural is the table name, the route segment and the
  permission string. A product with a `Chef` resource gets the table `cheves`,
  the route `/api/cheves` and the permission `cheves.view`. None of that is
  broken, so nobody notices until it is in a public API and expensive to
  rename.
- **Why the tests miss it:** the three examples in `pluralize_test.go` for this
  rule are `leaf`, `knife` and `life`, all of which really do take `-ves`. The
  test confirms the rule on the set it was written from.
- **How often:** 27 of 27 in the probed class. The full English class is larger.
- **Owner:** framework.
- **Fix:** the suffix rule is now a list, `takesVes` in `pluralize.go`, matched
  as a suffix so a compound follows its head (`bookshelf` gives
  `bookshelves`). Everything else ending in f or fe falls through to the
  default `-s`.
- **Verified through the CLI:** `Chef` now gives the `chefs` table, `Staff`
  gives `staffs`, `Belief` gives `beliefs`, and `Shelf` still gives `shelves`
  as the control. A project with all four plus `Leaf` builds clean.
- **Status:** fixed, v3.599.0. No law of its own: a law here would be a model
  of English, which is the same list as the fix, so the list is the law and
  `pluralize_test.go` holds the examples. The oracle records only that
  injectivity is impossible, which is the part a list cannot fix.

## OF-003: a name that is already plural is pluralised again

- **Kind:** design question. Nothing decides this, so it is not yet a bug.
- **What happens:** `MakeNames("Users")` gives model `Users`, table `userses`,
  route `/userses`. `CheckReservedName("Users")` returns nil, so nothing
  refuses it, and the new `userses` table sits beside the built-in `users`.
  Every one of 141 probed names has `Pluralize(Pluralize(w)) != Pluralize(w)`,
  so this is the whole domain rather than an edge.
- **Why it is a question:** typing the plural is a natural mistake, and two
  readings are defensible. Either the generator refuses a name that looks
  already plural and says so, which is what `reservedModels` does for a
  different kind of bad name and is consistent with it. Or it is accepted as
  given, on the grounds that `Series`, `News` and `Status` are legitimate
  singular resource names ending in `s`, and refusing them would be worse than
  the mistake it prevents.
- **What I would recommend, for the record:** warn rather than refuse, and only
  when singularising the name gives a name that is already a resource or a
  reserved model. That catches `Users` next to `User` and leaves `Status`
  alone.
- **Owner:** needs a decision before anybody writes code.
- **Status:** open

## OF-004: case handling differs between the two branches

- **Kind:** untested behaviour
- **What happens:** the irregular branch lower-cases the word, looks it up, and
  then re-capitalises only the first letter. The regular branches append to the
  original. So the same input shape gets different treatment:

```
Pluralize("PERSON")  = "People"    the whole word is re-cased
Pluralize("USER")    = "USERs"     the word is left alone
Pluralize("pErson")  = "people"    the capital is lost
Pluralize("INDEX")   = "Indices"
```

- **Authority:** none. Nothing documents what a non-PascalCase resource name
  should do, which is why this is untested behaviour rather than a bug.
- **Why it matters, mildly:** a resource named with an initialism is realistic,
  and `MakeNames` runs `toPascalCase` first, so most of this is unreachable
  through the CLI. `Pluralize` is exported, and the sequence generator calls
  `MakeNames` too, so it is worth deciding rather than leaving to chance.
- **How often:** 4 of 9 case variants probed return something the other branch
  would not.
- **Owner:** framework, after a decision on what a non-Pascal name should mean.
- **Status:** confirmed, low

## OF-005: the -ss suffix test cannot change a result

- **Kind:** cleanup, found by reading the branch and confirmed by probe
- **What happens:** the `-es` branch tests `HasSuffix(lower, "s")` and then
  `HasSuffix(lower, "ss")` in the same `||` chain. Every string ending in `ss`
  ends in `s`, and the `s` test comes first, so the `ss` term can never be the
  term that decides. 0 of 141 probed inputs distinguish them.
- **Why it is here rather than ignored:** this is what a gap check reports as a
  survivor, and the right response to a survivor that no input can distinguish
  is to delete the code, not to widen the oracle. Leaving it means the next
  person reads a rule that does not exist.
- **Owner:** framework.
- **Status:** fixed, v3.599.0. The `-ss` test is gone and the comment says why,
  so the next reader does not add it back. `-sh` stays: a word ending in `sh`
  ends in `h`, so that test does decide.

---

## The gap check

Green is not done, so the laws above were run against mutated copies of the
code they own: `internal/generate/pluralize.go` and
`internal/generate/plural_collision.go`, and nothing else in the package.
Scoping matters here, because `internal/generate` produces 5704 mutants and
this oracle is answerable for 28 of them.

First run, on the code as the fixes left it: **18 killed, 3 survived, 7 not
viable.** There are no equivalent mutants, so each survivor is a missing
history, a missing observation, a missing law, or dead code. All three were in
`Pluralize`, and they were one of each:

**`len(lower) > 1` at the -y rule, from `>= 1`.** A missing history. The
mutant reads `lower[len(lower)-2]` on a one-character word, so `Pluralize("y")`
panics, and nothing anywhere passed a single character: not the table test, and
not the oracle, whose stems are two to six letters.

**`word[0] >= 'A'` in the irregular branch, from `> 'A'`.** A missing
observation and a missing law. The mutant treats a word beginning with exactly
`A` as lowercase, so `Pluralize("Axis")` returns `axes`. Two irregulars begin
with `A` and no test used either. Nothing was asserting that the plural keeps
the word's first letter at all, which is the law that catches it.

**`word[0] <= 'Z'` in the same condition, from `< 'Z'`.** Dead, in the same
sense the `-ss` test was. It matters only for a word whose first byte is
exactly `Z`, and that line is reached only for the seventeen irregulars, none
of which begins with one. No input can decide it, so widening the histories
would be writing a test that cannot fail.

The response to the first two is law 2, `TestPluralizeAnswersForEveryWord`: for
every non-empty word, the plural is non-empty and starts with the word's own
first character, case included. True of all three branches, and it was never
red on shipped code. Both cases are reached by the fixed half of the campaign
rather than left to a seed, because each is one specific string out of the
whole alphabet. The table test gained `y`, `a`, `Axis` and `Analysis` for the
same reason.

The response to the third was to stop asking the question in two byte
comparisons and ask it once, with `unicode.IsUpper` on the decoded first rune.
That removes the boundary nobody can test, and it also fixes something the byte
form got wrong on its own terms: it answered "not a capital" for every capital
outside ASCII.

Second run, after those three changes: **17 killed, 0 survived, 7 not viable.**
100% efficacy, and worth reading carefully rather than as a score, because only
one of the three was killed by a test.

The scope went from 28 mutants to 24. `unicode.IsUpper` is a function call
rather than a comparison, so the mutator produces nothing there, where the
two-term byte range produced four mutants: the two undecidable boundaries and
two negations that were already killed. So two of the three survivors are gone
because there is no longer a mutant to survive, which is the correct outcome
for a boundary no input can decide and not a sign the oracle got stronger.
`len(lower) > 1` still has its boundary mutant and law 3 now kills it.

The `>= 'A'` case was real and decidable, and it has no mutant any more either,
so law 3 was calibrated against it by hand instead (ORC-006). Reintroducing the
behaviour as `unicode.IsUpper(first) && first != 'A'` fails law 3 at "Axis":
`Pluralize("Axis") is "axes", which starts with "a" rather than "A"`. Restoring
`len(lower) >= 1` panics it at "y" with `index out of range [-1]`. Both come
from the fixed half of the campaign, so neither depends on a seed. The
calibration is written into the test so the next reader does not have to repeat
it to believe the law does anything.

**Two notes for whoever runs this next.** `gremlins`'s `-E` flag silently
ignores a regexp containing a character class, so `-E '[a-z]+_factory\.go'`
excluded nothing and the run reported 5704 mutants as though the scope had been
accepted. Use plain substrings, one `-E` per file, and check the mutant count
against a `--dry-run` before trusting a verdict. And do not edit the repository
while a run is gathering coverage: gremlins compares the module before and
after, decides the tests are writing into it, and drops to one mutant at a
time.

---

# Session 2, 2026-12-08: list pagination

Run against a generated project (`grit new ... --api`, one resource) rather
than against this repository, because that is where the scaffolded runtime can
actually be executed. The faults are in the templates, so they are recorded
here. Both shipped in v3.601.0.

| ID | Finding | Kind | Severity | Owner | Status |
|---|---|---|---|---|---|
| OF-007 | `Bind` has no test at all, and both its page-size boundaries are silent off-by-ones | untested behaviour | medium | `api_paginate_test_file.go` | fixed, calibrated, v3.601.0 |
| OF-006 | `List` does not apply the pagination invariants its own doc comment claims | inconsistency | medium | `api_files.go` | fixed, oracle green, v3.601.0 |

## OF-006: `List` does not apply the invariants it documents

- **Kind:** inconsistency. Two sources disagree about one guarantee.
- **Authority:** `internal/scaffold/api_files.go:3574`, the doc comment on
  `List`: "Invariants enforced: page >= 1, 1 <= page_size <= MaxPageSize". The
  clamp was in `Bind` only; `List` began at `api_files.go:3725` and normalised
  `sort_by` and `sort_order` but never `Page` or `PageSize`.
- **Smallest case:** `List(q, Params{Page: 1, PageSize: -5}, cfg)` on 60 rows
  returns all 60 and reports `"page_size": -5`. A negative `LIMIT` means no
  limit, so the cap was absent rather than exceeded.
- **The probe, on 60 rows:** 6 of 9 inputs in the class, 2 of those 6 return
  the whole table. `page=0` and `page=-3` reach the database as a negative
  `OFFSET`, which SQLite reads as zero and another engine may reject, so the
  same call is a first page on one database and an error on another.
- **Reachability, stated plainly:** not reachable over HTTP in a scaffolded
  project. `Bind` clamps and every generated caller goes through it, which is
  why it survived. It becomes reachable at the first hand-written handler,
  job, export or seeder that builds `Params` itself, which the exported fields
  and the `With` method both invite.
- **Why the tests missed it:** each side was tested and the pair was not. The
  clamp is tested where it lives, against `Bind`, with an HTTP request;
  `paginate_test.go` drives `List` through well-formed `Params` throughout.
- **Fix:** the clamp moved into `List`, the layer every path crosses, cursor
  mode included. `Bind` keeps its copy because it answers before a `Params`
  exists. Verified first that the five generated batch constants above
  `MaxPageSize` do not reach `List`: they use raw GORM, and the autoban sweep
  sends `page_size` to Sentinel over HTTP.
- **RED, then GREEN:** red on unchanged code at `law 2: page=0 came back as
  meta.page=0` and at two inputs returning 40 rows the clamped call does not;
  green in a freshly generated project with all five declared states reached.
  Removing the clamp again fails both the oracle and the shipped test.

## OF-007: the function that did the clamping had no test

- **Kind:** untested behaviour, found by the gap check.
- **Class:** `Bind` is the only enforcement point for every HTTP request a
  generated project serves, and `api_paginate_test_file.go` shipped no test
  for it. Mutating `pageSize < 1` to `<= 1`, and `pageSize > MaxPageSize` to
  `>=`, changed nothing any test noticed.
- **Why it matters:** both are off-by-one mistakes a reader could make on that
  line, and both are silent. `?page_size=1` becomes a twenty-row page, and
  `?page_size=100`, the documented maximum, becomes a twenty-row page. The
  caller asking for the maximum notices last, because twenty rows still look
  like a page.
- **Why the boundary values are the point:** testing 0 and 101 leaves both
  mutations alive. 1 and `MaxPageSize` are the only inputs that separate the
  two versions, and they are exactly the pair nobody writes by hand.
- **Fix and calibration:** `TestBindClampsPageAndPageSizeAtTheBoundaries`,
  twelve cases. Both mutants were then reapplied by hand and both now fail,
  with `?page_size=1 gave page_size 20, want 1` and `?page_size=100 gave
  page_size 20, want 100`.

## What probed clean, and the gap check

Four properties held and are recorded so nobody re-checks them. Pagination is
a partition: 32 of 32 configurations, 50 and 1,200 rows, four sort columns,
page sizes 1 to 100, with only four distinct names so the sort column is
almost all ties, each row returned exactly once. The deep-page deferred join
agrees with a plain offset either side of `deepPageOffset`, 9 of 9. Cursor
mode agrees with offset mode, 120 of 120, same order. A nullable sort column
still partitions, 6 of 6, both directions. `?skip_total=1` over-estimates
`has_more` on an exactly-full last page and that is not a finding: the
template states the trade-off in advance.

One probe failed and the probe was wrong, not the code: cursor mode needs
`Config.CursorMode`, which I had not set. Recorded because the method says the
model is the first suspect on a red run, and this is the second time in two
sessions it was.

The gap check ran 137 mutants over the generated `paginate.go`: 79 killed, 42
survived, 56 not covered, 16 not viable, 65% efficacy. **That number is the
whole package and needs splitting.** All six mutants on the code the laws own
were killed. Three survivors sat on `Bind`, two of which became OF-007. The
third, `page < 1` becoming `page <= 1`, is undecidable because `DefaultPage`
is 1, so both versions are the same function; confirmed by applying it and
running the package green. Nothing to delete there, unlike the `-ss` case in
session 1, because the comparison is load-bearing for page 0. The remaining 39
survivors are in the search-clause builder, cursor encoding, insights
bucketing and the date filters, outside both laws, and are not claimed as
findings: a survivor is a question, not a bug.

**An open decision.** The guards that ship are plain table tests, because
adding `pgregory.net/rapid` to every scaffolded `go.mod` is a dependency
decision and not one to take by writing an import. The rapid oracle for these
laws exists and was the thing that found OF-006, but it lives only in the
throwaway project. If property-based oracles are to be a part of what a Grit
project ships, that needs deciding on purpose.
