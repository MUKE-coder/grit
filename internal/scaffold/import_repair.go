package scaffold

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
	"github.com/MUKE-coder/grit/v3/internal/project"
)

// oldImportNameLookupRe is a belongs_to column resolved by natural key as grit
// generate wrote it before v3.257.0: a query per row, and any error, not only
// "not found", taken as a reason to create the record, unchecked.
var oldImportNameLookupRe = regexp.MustCompile(`\t\tif v, ok := get\(rec, "(\w+)"\); ok && v != "" \{\n` +
	`\t\t\tvar rel models\.(\w+)\n` +
	`\t\t\tif err := db\.Where\("(\w+) = \?", v\)\.First\(&rel\)\.Error; err != nil \{\n` +
	`\t\t\t\trel = models\.(\w+)\{(\w+): v\}\n` +
	`\t\t\t\tdb\.Create\(&rel\)\n` +
	`\t\t\t\}\n` +
	`\t\t\titem\.(\w+) = (&?)rel\.ID\n` +
	`\t\t\}\n`)

const (
	importCountersAnchor = "\tcreated, skipped, failed := 0, 0, 0\n"
	importOpenAnchor     = "\tf, err := os.Open(path)\n"
)

// The number columns as grit generate wrote them before v3.622.0, each
// dropping its parse error (grit#322). A cell that is not a number stored the
// zero value and the import reported success: a money column also took its
// currency from a hardcoded "USD", which is a hundred times the figure for
// every zero-decimal currency.
//
// Machine-written text, matched exactly, so an importer somebody has edited by
// hand is left alone rather than guessed at.
var (
	oldImportMoneyRe = regexp.MustCompile(`\t\tif v, ok := get\(rec, "(\w+)"\); ok && v != "" \{\n` +
		`\t\t\tcur := "USD"\n` +
		`\t\t\tif c, ok := get\(rec, "\w+"\); ok && c != "" \{\n` +
		`\t\t\t\tcur = c\n` +
		`\t\t\t\}\n` +
		`\t\t\tmajor, _ := strconv\.ParseFloat\(v, 64\)\n` +
		`\t\t\titem\.(\w+) = money\.FromMajor\(major, cur\)\n` +
		`\t\t\}\n`)

	oldImportIntRe = regexp.MustCompile(`\t\tif v, ok := get\(rec, "(\w+)"\); ok \{\n` +
		`\t\t\tn, _ := strconv\.Atoi\(v\)\n` +
		`\t\t\titem\.(\w+) = (n|uint\(n\))\n` +
		`\t\t\}\n`)

	oldImportFloatRe = regexp.MustCompile(`\t\tif v, ok := get\(rec, "(\w+)"\); ok \{\n` +
		`\t\t\tn, _ := strconv\.ParseFloat\(v, 64\)\n` +
		`\t\t\titem\.(\w+) = n\n` +
		`\t\t\}\n`)
)

// repairImportNumbers rewrites every number column that threw its parse error
// away, and takes a money column's fallback currency from the project's own
// app.currency setting instead of the literal.
//
// Every edit is decided before any is made: replacing a money block without
// also declaring importCurrency above it would leave the importer unable to
// compile, so where the declaration has nowhere to go the money half is
// skipped whole and said out loud.
func repairImportNumbers(out *string, apiRoot string) (fixed []string, warn []string, needSettings bool) {
	src := *out
	money := oldImportMoneyRe.FindAllStringSubmatchIndex(src, -1)
	declared := strings.Contains(src, "importCurrency :=")
	canDeclare := declared || strings.Count(src, importCountersAnchor) == 1
	if len(money) > 0 && !canDeclare {
		warn = append(warn, "an amount column here reads a hardcoded USD, which is a hundred times "+
			"the figure for a currency with no minor unit, and the importer is not the one grit "+
			"generate wrote: take the fallback from settings.String(ctx, \"app.currency\")")
		money = nil
	}

	// Backwards, so an earlier replacement cannot move a later match.
	replaced := 0
	for i := len(money) - 1; i >= 0; i-- {
		loc := money[i]
		col := src[loc[2]:loc[3]]
		goName := src[loc[4]:loc[5]]
		src = src[:loc[0]] + ImportMoneyAssign(col, goName) + src[loc[1]:]
		fixed = append([]string{col}, fixed...)
		replaced++
	}
	if replaced > 0 && !declared {
		setup := ImportCurrencyFallback
		if fileExists(filepath.Join(apiRoot, "internal", "settings", "defaults.go")) {
			setup = ImportCurrencySetup
			needSettings = true
		}
		src = strings.Replace(src, importCountersAnchor, setup+importCountersAnchor, 1)
	}

	for _, re := range []struct {
		re   *regexp.Regexp
		expr string
		kind string
	}{
		{oldImportIntRe, ImportParseInt, "a whole number"},
		{oldImportFloatRe, ImportParseFloat, "a number"},
	} {
		matches := re.re.FindAllStringSubmatchIndex(src, -1)
		for i := len(matches) - 1; i >= 0; i-- {
			loc := matches[i]
			col := src[loc[2]:loc[3]]
			goName := src[loc[4]:loc[5]]
			// The int pattern has a third group, for uint(n); the float one
			// does not, so there are six indexes rather than eight.
			assign := "n"
			if len(loc) > 6 && loc[6] >= 0 {
				assign = src[loc[6]:loc[7]]
			}
			src = src[:loc[0]] + ImportNumberAssign(col, goName, re.expr, assign, re.kind) + src[loc[1]:]
			fixed = append([]string{col}, fixed...)
		}
	}

	if len(fixed) == 0 {
		return nil, warn, false
	}
	*out = src
	return fixed, warn, needSettings
}

// importLimitGateDirect is ImportLimitGate for an importer generated before
// v3.251.0, which has no record helper to report the wait through.
const importLimitGateDirect = `	// Imports take turns: each holds a database connection and writes in
	// batches for its whole run, and a burst of them drained the pool every
	// request shares. See internal/imports.
	release := imports.Wait(func() {
		if err := db.Model(&models.ImportJob{}).Where("id = ?", jobID).Update("message", "Waiting for another import to finish").Error; err != nil {
			log.Printf("import job %s: recording that it is waiting: %v", jobID, err)
		}
	})
	defer release()

`

// repairImportServices brings generated CSV importers up to the fix for H19 in
// the contact-app review: a belongs_to column cost a query per row, a lookup
// error created a record without checking the create, and any number of imports
// ran at once.
//
// internal/imports is framework code and arrives whole. The importers are
// generated but the developer's, so each change anchors on what grit generate
// wrote and is skipped, with a note, where that text has changed.
func repairImportServices(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	if err := repairWAFImportExclusion(root, opts); err != nil {
		return err
	}
	// Its own pass, and after that one: see the comment on it.
	if err := repairWAFChatFilesExclusion(root, opts); err != nil {
		return err
	}
	if !fileContains(filepath.Join(apiRoot, "internal", "imports", "limit.go"), "func Wait(") {
		return nil
	}
	services, err := goSources(filepath.Join(apiRoot, "internal", "services"))
	if err != nil {
		return err
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	module := opts.Module()
	// One reader for "is this project multitenant", shared with the generator,
	// which decides the same thing when it writes a new importer.
	multitenant := project.PluginInstalled(root, "multitenant")
	for _, path := range services {
		if !strings.HasSuffix(path, "_import.go") {
			continue
		}
		if err := repairSourceFile(root, m, path, func(src string) (string, []string, []string) {
			return repairImportServiceSource(src, module, apiRoot, multitenant)
		}); err != nil {
			return err
		}
	}
	return nil
}

// wafImportExclusion steps Sentinel's WAF aside for every generated import, in
// wafExcludedRoutes. Its 1 MB body cap refused any CSV larger than that with 413
// WAF_BODY_TOO_LARGE before the importer ran, which the body limit an import
// route gets (100 MB, v3.252.0) never reached.
const wafImportExclusion = `		// Every generated resource's CSV import. A spreadsheet is over the WAF's
		// body cap, and its cells trip the injection heuristics. "*" spans the
		// one segment naming the resource.
		"/*/import",
`

const wafUploadsEntry = "\t\t\"/uploads\", \"/uploads/*\",\n"

// repairWAFImportExclusion adds the imports to routes.go's WAF exclusions.
func repairWAFImportExclusion(root string, opts Options) error {
	routes := filepath.Join(opts.APIRoot(root), "internal", "routes", "routes.go")
	if !fileExists(routes) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, routes, repairWAFImportExclusionSource)
}

func repairWAFImportExclusionSource(src string) (string, []string, []string) {
	const decl = "func wafExcludedRoutes() []string {"
	start := strings.Index(src, decl)
	if start < 0 || strings.Contains(src, `"/*/import"`) {
		return src, nil, nil
	}
	end := strings.Index(src[start:], "\n}\n")
	pos := strings.Index(src[start:], wafUploadsEntry)
	if end < 0 || pos < 0 || pos > end {
		return src, nil, []string{`Sentinel's WAF refuses any CSV import over 1 MB, and wafExcludedRoutes is not the one Grit wrote: add "/*/import" to its paths`}
	}
	at := start + pos + len(wafUploadsEntry)
	return src[:at] + wafImportExclusion + src[at:],
		[]string{"CSV imports over 1 MB are no longer refused by the WAF's body cap"}, nil
}

// wafChatFilesExclusion steps the WAF aside for the assistant's attachments,
// for the two reasons the import exclusion above gives, and for the same
// spreadsheets. It was found by uploading a real Google Contacts export: at
// 143 KB it went through, and the 2 MB one the same person would send next
// came back 413 WAF_BODY_TOO_LARGE, "Request body exceeds inspection limit",
// which names nothing anybody can act on.
const wafChatFilesExclusion = `		// A spreadsheet attached to a conversation, for the two reasons above:
		// it is over the WAF's body cap, and a CSV's cells read as injection.
		"/ai/chat-files",
`

// repairWAFChatFilesExclusion is its own pass with its own gate, because the
// pass above returns the moment it sees "/*/import": a project that got the
// import exclusion on an earlier upgrade would never reach this one.
func repairWAFChatFilesExclusion(root string, opts Options) error {
	routes := filepath.Join(opts.APIRoot(root), "internal", "routes", "routes.go")
	if !fileExists(routes) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, routes, repairWAFChatFilesExclusionSource)
}

func repairWAFChatFilesExclusionSource(src string) (string, []string, []string) {
	const decl = "func wafExcludedRoutes() []string {"
	start := strings.Index(src, decl)
	// The newline is the whole gate. routes.go names /ai/chat-files three
	// times: twice as a route it mounts, where the quoted path is followed by
	// ", chatHandler", and once in this list, where it is followed by a comma
	// and a line break. A gate on the bare path matched the routes the pass
	// above this one had already added, so this one never ran at all.
	if start < 0 || strings.Contains(src, "\"/ai/chat-files\",\n") {
		return src, nil, nil
	}
	// After the import exclusion, which is where the template has it, so a
	// repaired routes.go is byte-identical to a fresh one. The pass above
	// runs first and puts that block in; a project whose list it could not
	// recognise has neither, and the uploads line is the fallback.
	end := strings.Index(src[start:], "\n}\n")
	anchor := wafImportExclusion
	pos := strings.Index(src[start:], anchor)
	if pos < 0 || (end >= 0 && pos > end) {
		anchor = wafUploadsEntry
		pos = strings.Index(src[start:], anchor)
	}
	if end < 0 || pos < 0 || pos > end {
		return src, nil, []string{`the WAF refuses any attachment over 1 MB with a message naming an inspection limit: add "/ai/chat-files" to wafExcludedRoutes`}
	}
	at := start + pos + len(anchor)
	return src[:at] + wafChatFilesExclusion + src[at:],
		[]string{"a spreadsheet over 1 MB can be attached to a conversation: the WAF no longer refuses it"}, nil
}

// addImportLikeGenerate puts path in an importer's import block where grit
// generate puts it, so an upgraded importer reads like a fresh one. A block
// without those neighbours gets the import as a group of its own.
func addImportLikeGenerate(content, path, module string) (string, bool) {
	start := strings.Index(content, "\nimport (\n")
	if start < 0 {
		return content, false
	}
	end := strings.Index(content[start:], "\n)\n")
	if end < 0 {
		return content, false
	}
	block := content[start : start+end+1]
	line := "\t\"" + path + "\"\n"
	if strings.Contains(block, "\n"+line) {
		return content, true
	}
	anchor, after := "", false
	switch path {
	case "errors":
		anchor, after = "\t\"encoding/json\"\n", true
	case "gorm.io/gorm":
		anchor = "\t\"gorm.io/gorm/clause\"\n"
	case module + "/internal/imports":
		anchor = "\t\"" + module + "/internal/models\"\n"
	case module + "/internal/settings":
		// After models, which is where the generator puts it and what gofmt
		// wants: imports, models, settings, tenant.
		anchor, after = "\t\""+module+"/internal/models\"\n", true
	}
	if i := strings.Index(block, "\n"+anchor); anchor != "" && i >= 0 {
		at := start + i + 1
		if after {
			at += len(anchor)
		}
		return content[:at] + line + content[at:], true
	}
	return addImportGroup(content, path)
}

func repairImportServiceSource(src, module, apiRoot string, multitenant bool) (string, []string, []string) {
	if !strings.Contains(src, ") ImportCSV(ctx context.Context, jobID, path string) {") {
		return src, nil, nil
	}
	out := src
	var fixed, warn []string
	imports := []string{}

	if matches := oldImportNameLookupRe.FindAllStringSubmatchIndex(out, -1); len(matches) > 0 {
		if strings.Count(out, importCountersAnchor) != 1 {
			warn = append(warn, "a belongs_to column here still costs a query per row and ignores lookup errors, and the importer is not the one grit generate wrote: resolve each value once and fail the row on an error")
		} else {
			resolvers := make([]string, 0, len(matches))
			for i := len(matches) - 1; i >= 0; i-- {
				loc := matches[i]
				group := func(n int) string { return out[loc[2*n]:loc[2*n+1]] }
				base, rel, key, rel2, keyGo, fk, amp := group(1), group(2), group(3), group(4), group(5), group(6), group(7)
				if rel != rel2 {
					continue
				}
				out = out[:loc[0]] + ImportNameAssign(base, fk, amp == "&") + out[loc[1]:]
				unfillable := ImportUnfillableColumns(apiRoot, rel, key)
				resolvers = append([]string{ImportNameResolverFor(base, rel, key, keyGo, unfillable)}, resolvers...)
			}
			if len(resolvers) > 0 {
				out = strings.Replace(out, importCountersAnchor, strings.Join(resolvers, "")+importCountersAnchor, 1)
				imports = append(imports, "errors", "gorm.io/gorm")
				fixed = append(fixed, "each value in a belongs_to column is looked up once per import, and a lookup error fails the row")
			}
		}
	}

	// A resolver generated before v3.443.0 creates a missing parent from the
	// natural key alone. Where the related model needs more than that, every
	// row naming a parent that does not exist fails on the constraint, which
	// in a real contact list is nearly every row (grit#129). The refusal
	// replaces it, but only when the model on disk says so.
	if replaced, names := replaceCreatingResolvers(&out, apiRoot); replaced > 0 {
		fixed = append(fixed, "a belongs_to parent that an import cannot create correctly is no "+
			"longer created at all, and the row says why ("+strings.Join(names, ", ")+")")
	}

	// An unscoped User lookup is a cross-tenant read: an import running in one
	// organization could file rows under somebody who belongs only to
	// another, and the row error said whether that address exists at all.
	// Only narrowed where there IS an organization: a project without the
	// plugin has no members table to narrow against (grit#139).
	if multitenant {
		if n := scopeImportUserLookups(&out, module); n > 0 {
			imports = append(imports, module+"/internal/tenant")
			fixed = append(fixed, "a user named in a CSV is resolved among this "+
				"organization's members, not every user on the platform")
		}
	}

	// A number column that cannot read its cell fails the row now, rather than
	// storing zero under a job reporting success, and an amount with no
	// currency beside it takes the project's own (grit#322).
	if cols, numberWarn, needSettings := repairImportNumbers(&out, apiRoot); len(cols) > 0 {
		if needSettings {
			imports = append(imports, module+"/internal/settings")
		}
		fixed = append(fixed, "a cell that is not a number fails its row instead of being "+
			"stored as zero, and an amount takes app.currency rather than a hardcoded USD ("+
			strings.Join(cols, ", ")+")")
		warn = append(warn, numberWarn...)
	} else {
		warn = append(warn, numberWarn...)
	}

	if !strings.Contains(out, "imports.Wait(") {
		switch {
		case strings.Count(out, importOpenAnchor) != 1:
			warn = append(warn, "imports here are not limited, and the importer is not the one grit generate wrote: call imports.Wait before it opens the file")
		case strings.Contains(out, "record := func("):
			out = strings.Replace(out, importOpenAnchor, ImportLimitGate+importOpenAnchor, 1)
			imports = append(imports, module+"/internal/imports")
			fixed = append(fixed, "imports take turns, IMPORT_CONCURRENCY at a time (default 2)")
		case strings.Contains(out, "\tdb := s.db(ctx)\n"):
			// An importer generated before v3.251.0 has no record helper, so
			// the waiting message is written to the job directly.
			out = strings.Replace(out, importOpenAnchor, importLimitGateDirect+importOpenAnchor, 1)
			imports = append(imports, "log", module+"/internal/imports")
			fixed = append(fixed, "imports take turns, IMPORT_CONCURRENCY at a time (default 2)")
		default:
			warn = append(warn, "imports here are not limited, and the importer is not the one grit generate wrote: call imports.Wait before it opens the file")
		}
	}

	// Comment-only, and before the grit#326 edit below rather than after it,
	// because that one matches a whole block of the generator's text and a
	// rewritten comment inside the block would stop it matching.
	if out2, fixedComment := repairCurrencyComment(out); len(fixedComment) > 0 {
		out = out2
		fixed = append(fixed, fixedComment...)
	}

	// grit#326, last of the source edits so the anchors above still match the
	// text the generator wrote. It needs errors and gorm, which the loop below
	// adds along with everything else.
	if gapped, gapFixed, gapWarn := repairImportSequenceGap(out, apiRoot); len(gapFixed) > 0 {
		out = gapped
		fixed = append(fixed, gapFixed...)
		imports = append(imports, "errors", "gorm.io/gorm")
	} else {
		warn = append(warn, gapWarn...)
	}

	for _, path := range imports {
		var ok bool
		if out, ok = addImportLikeGenerate(out, path, module); !ok {
			return src, nil, append(warn, "could not add the "+path+" import to the importer, so it was left as it was")
		}
	}
	if len(fixed) == 0 {
		return src, nil, warn
	}
	return out, fixed, warn
}

// creatingResolverRe matches a generated resolver that creates a missing
// parent. Everything it needs to write the replacement is inside it: the CSV
// column, the related model, the natural key both ways.
//
// Anchored on the generated text rather than parsed, because that text is
// known: the generator wrote it. A project that edited the resolver by hand no
// longer matches, and is left alone rather than rewritten.
var creatingResolverRe = regexp.MustCompile(`(?s)\t(\w+)IDs := map\[string\]string\{\}\n` +
	`\tresolve\w+ := func\(v string\) \(string, error\) \{.*?` +
	`db\.Where\("(\w+) = \?", v\)\.First\(&rel\)\.Error\n` +
	`\t\tif errors\.Is\(err, gorm\.ErrRecordNotFound\) \{\n` +
	`\t\t\trel = models\.(\w+)\{(\w+): v\}.*?` +
	`fmt\.Errorf\("(\w+) %q: %w", v, err\).*?\n\t\}\n\n`)

// replaceCreatingResolvers swaps each resolver that creates a parent it cannot
// fill in for one that refuses the row instead. Returns how many, and which
// columns, for the upgrade report.
func replaceCreatingResolvers(out *string, apiRoot string) (int, []string) {
	matches := creatingResolverRe.FindAllStringSubmatchIndex(*out, -1)
	if len(matches) == 0 {
		return 0, nil
	}

	var names []string
	replaced := 0
	// Backwards, so an earlier match's offsets stay valid.
	for i := len(matches) - 1; i >= 0; i-- {
		loc := matches[i]
		group := func(n int) string { return (*out)[loc[2*n]:loc[2*n+1]] }
		keyJSON, rel, base := group(2), group(3), group(5)

		unfillable := ImportUnfillableColumns(apiRoot, rel, keyJSON)
		if len(unfillable) == 0 {
			continue // a name is all it needs: creating one is right
		}
		*out = (*out)[:loc[0]] + ImportNameResolverNoCreate(base, rel, keyJSON, unfillable) + (*out)[loc[1]:]
		names = append([]string{rel + " needs " + strings.Join(unfillable, ", ")}, names...)
		replaced++
	}
	return replaced, names
}

// unscopedUserLookupRe matches the generated User lookup that reads every user
// on the platform. The generator wrote this text, so it is matched rather than
// parsed; an importer somebody edited by hand no longer matches and is left
// alone.
//
// Group 1 is the CSV column, 2 the column looked up ("email" or "id"), 3 the
// foreign key field, and 4 the "&" of an optional relationship.
var unscopedUserLookupRe = regexp.MustCompile(
	`\t\tif v, ok := get\(rec, "([a-z_]+)"\); ok && v != ""([^{]*)\{\n` +
		`\t\t\tvar rel models\.User\n` +
		`\t\t\tif err := db\.Where\("(\w+) = \?", v\)\.First\(&rel\)\.Error; err != nil \{\n` +
		`\t\t\t\tmessage := fmt\.Sprintf\("no user with \w+ %q", v\)\n` +
		`(?s).*?` +
		`\t\t\titem\.(\w+) = (&?)rel\.ID\n` +
		`\t\t\}\n`)

// scopeImportUserLookups rewrites each one to resolve among the active
// organization's members. Returns how many it changed.
func scopeImportUserLookups(out *string, module string) int {
	if strings.Contains(*out, "tenant.FromContext(ctx)") {
		return 0 // already scoped
	}
	matches := unscopedUserLookupRe.FindAllStringSubmatchIndex(*out, -1)
	if len(matches) == 0 {
		return 0
	}
	// Backwards, so an earlier match's offsets stay valid.
	for i := len(matches) - 1; i >= 0; i-- {
		loc := matches[i]
		group := func(n int) string { return (*out)[loc[2*n]:loc[2*n+1]] }
		col, cond, where, fk, amp := group(1), group(2), group(3), group(4), group(5)
		// cond is whatever sat between the emptiness check and the brace,
		// which for an --owned-by resource is " && canAssignOwner". The
		// trailing space belongs to the template, not to the condition.
		replacement := ImportUserLookup(col, where, fk, strings.TrimRight(cond, " "), amp == "&", true)
		*out = (*out)[:loc[0]] + replacement + (*out)[loc[1]:]
	}
	return len(matches)
}

// staleCurrencyComment is the sentence every importer generated before
// v3.624.2 carried, pointing at System > Settings > General.
//
// There is no Settings page in the admin. v3.623.0 corrected this same
// sentence in the docs, the help text and a repair message, and missed the
// copy in the emitted importer, because the three it fixed were the three
// somebody had grepped for. internal/scaffold/admin_breadcrumb_test.go now
// fails on any generated file naming an admin page that is not mounted.
const staleCurrencyComment = `	// beside it. System > Settings > General, or APP_CURRENCY.
`

const freshCurrencyComment = `	// beside it. APP_CURRENCY owns it, and PUT /api/settings is refused for
	// this key: it decides the scale every money column is stored at, so the
	// deployment owns the answer rather than a row somebody can change while
	// rows are being written.
`

// repairCurrencyComment replaces it. Comment-only: the statement below it is
// untouched, so this cannot stop a project compiling however the file has been
// edited around it.
func repairCurrencyComment(src string) (string, []string) {
	n := strings.Count(src, staleCurrencyComment)
	if n == 0 {
		return src, nil
	}
	return strings.Replace(src, staleCurrencyComment, freshCurrencyComment, n),
		[]string{"the currency comment no longer points at System > Settings > General, " +
			"which is not a page: it names APP_CURRENCY and says why a stored override is refused"}
}
