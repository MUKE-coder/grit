package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/codefmt"
	"github.com/MUKE-coder/grit/v3/internal/manifest"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// `grit generate field` used to stop at the model, the Zod schemas, the
// TypeScript type and the admin. Never the handler.
//
// Generated handlers do not bind into the model. They bind into
// Create<X>Request and Update<X>Request and copy fields across one by one, and
// PATCH writes only what an allow-list names. So after adding notes:text to an
// Account, the admin form showed the field and sent it, and:
//
//	POST  {"notes": "supplier balances"}  201, notes came back empty
//	PUT   {"notes": "put"}                200, ignored
//	PATCH {"notes": "patched"}            422, not a writable field
//
// with the column sitting empty in Postgres. Found on a ledger, adding a field
// the way the CLI's own help recommends. The same hole was in the advice to
// edit the model by hand and run grit sync, which never touches a handler
// either.
//
// So a field is added everywhere the generator would have put it: both request
// structs, the create literal, the update map, the PATCH and bulk allow-lists,
// the list's sortable and filterable sets, and the CSV importer.

// handlerFieldParts is what one scalar field contributes to a handler.
type handlerFieldParts struct {
	createField  string
	createAssign string
	patchKey     string
	updateField  string
	updateSet    string
}

// scalarHandlerParts mirrors the scalar branch of writeGoHandler, rule for
// rule. TestAddFieldMatchesTheGenerator fails when the two drift, which is the
// point: a partial copy of a mapping is a copy that falls behind.
func scalarHandlerParts(f Field) handlerFieldParts {
	goName := toPascalCase(f.Name)
	goType := f.GoType()
	jsonTag := toSnakeCase(f.Name)

	bindingTag := ""
	if f.Required {
		bindingTag = ` binding:"required"`
	}

	p := handlerFieldParts{
		createField:  fmt.Sprintf("\t%s %s `json:\"%s\"%s`", goName, goType, jsonTag, bindingTag),
		createAssign: fmt.Sprintf("\t\t%s: req.%s,", goName, goName),
		patchKey:     fmt.Sprintf("\"%s\": true,", jsonTag),
	}
	switch goType {
	case "bool":
		p.updateField = fmt.Sprintf("\t%s *%s `json:\"%s\"`", goName, goType, jsonTag)
		p.updateSet = fmt.Sprintf("\tif req.%s != nil {\n\t\tupdates[\"%s\"] = *req.%s\n\t}", goName, jsonTag, goName)
	case "string":
		p.updateField = fmt.Sprintf("\t%s %s `json:\"%s\"`", goName, goType, jsonTag)
		p.updateSet = fmt.Sprintf("\tif req.%s != \"\" {\n\t\tupdates[\"%s\"] = req.%s\n\t}", goName, jsonTag, goName)
	case "*time.Time":
		p.updateField = fmt.Sprintf("\t%s %s `json:\"%s\"`", goName, goType, jsonTag)
		p.updateSet = fmt.Sprintf("\tif req.%s != nil {\n\t\tupdates[\"%s\"] = req.%s\n\t}", goName, jsonTag, goName)
	default:
		p.updateField = fmt.Sprintf("\t%s *%s `json:\"%s\"`", goName, goType, jsonTag)
		p.updateSet = fmt.Sprintf("\tif req.%s != nil {\n\t\tupdates[\"%s\"] = *req.%s\n\t}", goName, jsonTag, goName)
	}
	return p
}

// importAssign mirrors writeGoImportHandler for the types grit g field
// supports. ok is false for the types the importer skips (date, datetime).
func importAssign(f Field) (code string, needStrconv, ok bool) {
	goName := toPascalCase(f.Name)
	jsonName := toSnakeCase(f.Name)
	switch FieldType(f.Type) {
	case FieldDate, FieldDatetime:
		return "", false, false
	// Every number column fails the row it cannot read rather than storing a
	// zero and reporting success, and it says so from the same emitter the
	// generator uses: these three used to carry their own `n, _ :=` copy, so
	// one column added later put the grit#322 bug back into an importer that
	// had just been repaired of it. TrimRight because a block inserted into
	// existing lines carries no trailing newline of its own.
	case FieldInt, FieldRating:
		return strings.TrimRight(scaffold.ImportNumberAssign(jsonName, goName,
			scaffold.ImportParseInt, "n", "a whole number"), "\n"), true, true
	case FieldUint:
		return strings.TrimRight(scaffold.ImportNumberAssign(jsonName, goName,
			scaffold.ImportParseInt, "uint(n)", "a whole number"), "\n"), true, true
	case FieldFloat, FieldPercent:
		return strings.TrimRight(scaffold.ImportNumberAssign(jsonName, goName,
			scaffold.ImportParseFloat, "n", "a number"), "\n"), true, true
	case FieldBool, FieldToggle:
		return fmt.Sprintf("\t\tif v, ok := get(rec, %q); ok {\n\t\t\titem.%s = v == \"true\" || v == \"1\" || v == \"yes\"\n\t\t}", jsonName, goName), false, true
	default: // string, text, richtext, select
		if f.Encrypted {
			return fmt.Sprintf("\t\tif v, ok := get(rec, %q); ok {\n\t\t\titem.%s = crypto.EncryptedString(v)\n\t\t}", jsonName, goName), false, true
		}
		return fmt.Sprintf("\t\tif v, ok := get(rec, %q); ok {\n\t\t\titem.%s = v\n\t\t}", jsonName, goName), false, true
	}
}

// sortableInList mirrors the handler's list Sortable set: strings and whole
// numbers. A bool is filterable and pointless to sort by.
func sortableInList(f Field) bool {
	// Same rule as the generator's own whitelists: a secret is not a sort key
	// (grit#306). Without this, a column added later by `grit generate field`
	// was sortable even though the same column declared at generate time was
	// not.
	if f.IsSecret() {
		return false
	}
	switch f.GoType() {
	case "string", "int", "uint":
		return true
	}
	return false
}

// ── line editing ────────────────────────────────────────────────────────────

type goLines struct {
	lines []string
	crlf  bool
}

func readGoLines(path string) (*goLines, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := string(raw)
	crlf := strings.Contains(s, "\r\n")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return &goLines{lines: strings.Split(s, "\n"), crlf: crlf}, nil
}

func (l *goLines) write(path string) error {
	s := codefmt.Go(strings.Join(l.lines, "\n"))
	if l.crlf {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	if err := os.WriteFile(path, []byte(s), 0644); err != nil {
		return err
	}
	// Same reason as every other write Grit makes: a file it changed and
	// did not record reads as the developer's from then on.
	manifest.Refresh(path)
	return nil
}

// find returns the first line at or after from whose trimmed text is want.
func (l *goLines) find(from int, want string) int {
	if from < 0 {
		return -1
	}
	for i := from; i < len(l.lines); i++ {
		if strings.TrimSpace(l.lines[i]) == want {
			return i
		}
	}
	return -1
}

// findPrefix is find on a prefix of the trimmed line.
func (l *goLines) findPrefix(from int, prefix string) int {
	if from < 0 {
		return -1
	}
	for i := from; i < len(l.lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(l.lines[i]), prefix) {
			return i
		}
	}
	return -1
}

// closeOf returns the line closing the block opened at open: the first later
// line that is the opener's indentation followed by "}".
func (l *goLines) closeOf(open int) int {
	if open < 0 {
		return -1
	}
	line := l.lines[open]
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	for i := open + 1; i < len(l.lines); i++ {
		if l.lines[i] == indent+"}" {
			return i
		}
	}
	return -1
}

func (l *goLines) insert(at int, code string) {
	add := strings.Split(code, "\n")
	out := make([]string, 0, len(l.lines)+len(add))
	out = append(out, l.lines[:at]...)
	out = append(out, add...)
	out = append(out, l.lines[at:]...)
	l.lines = out
}

// addToInlineMap puts key into a one-line map literal on line i, before its
// last closing brace.
func (l *goLines) addToInlineMap(i int, key string) {
	if i < 0 {
		return
	}
	line := l.lines[i]
	if strings.Contains(line, fmt.Sprintf("%q: true", key)) {
		return
	}
	at := strings.LastIndex(line, "}")
	if at < 0 {
		return
	}
	l.lines[i] = line[:at] + fmt.Sprintf(", %q: true", key) + line[at:]
}

func (l *goLines) contains(s string) bool {
	return strings.Contains(strings.Join(l.lines, "\n"), s)
}

// ── the injections ──────────────────────────────────────────────────────────

// injectHandlerField adds f to the resource's handler wherever the generator
// would have put it. Refuses, rather than warns, when the create request is
// missing: carrying on would reproduce exactly the silent drop this exists to
// fix.
func (g *Generator) injectHandlerField(names Names, f Field) error {
	rel := filepath.ToSlash(filepath.Join("apps", "api", "internal", "handlers", names.Snake+".go"))
	path := filepath.Join(g.APIRoot(), "internal", "handlers", names.Snake+".go")
	l, err := readGoLines(path)
	if err != nil {
		return fmt.Errorf("reading the %s handler: %w", names.Pascal, err)
	}
	p := scalarHandlerParts(f)
	snake := toSnakeCase(f.Name)

	// A column the server fills never reaches the request structs, the create
	// assignment, the update map or the PATCH allow-list. It stays sortable
	// and filterable, which are reads.
	//
	// This is the half of server_set that is a security property rather than a
	// tidiness one: a request struct with no such field cannot be made to
	// accept one, whatever the body says (grit#323).
	if f.ServerFilled() {
		return g.handlerReadsOnly(l, path, rel, names, f)
	}

	createOpen := l.find(0, fmt.Sprintf("type Create%sRequest struct {", names.Pascal))
	createClose := l.closeOf(createOpen)
	if createClose < 0 {
		return fmt.Errorf("could not find Create%sRequest in %s.\n\n"+
			"The field is in the model, but the API will not accept it until it is added there\n"+
			"and to Update%sRequest, the create assignment and the PATCH allow-list", names.Pascal, rel, names.Pascal)
	}
	// Already added: the whole command is safe to re-run.
	for i := createOpen; i < createClose; i++ {
		if strings.Contains(l.lines[i], fmt.Sprintf("json:\"%s\"", snake)) {
			return nil
		}
	}
	l.insert(createClose, p.createField)

	if open := l.find(0, fmt.Sprintf("type Update%sRequest struct {", names.Pascal)); open >= 0 {
		if end := l.closeOf(open); end >= 0 {
			l.insert(end, p.updateField)
		}
	}

	create := l.findPrefix(0, fmt.Sprintf("func (h *%sHandler) Create(", names.Pascal))
	if lit := l.find(create, fmt.Sprintf("item := models.%s{", names.Pascal)); lit >= 0 {
		if end := l.closeOf(lit); end >= 0 {
			l.insert(end, p.createAssign)
		}
	}

	update := l.findPrefix(0, fmt.Sprintf("func (h *%sHandler) Update(", names.Pascal))
	if m := l.find(update, "updates := map[string]interface{}{}"); m >= 0 {
		l.insert(m+1, p.updateSet)
	}

	// The PATCH allow-list, and bulk edit's copy of it.
	for _, fn := range []string{"Patch", "Bulk"} {
		start := l.findPrefix(0, fmt.Sprintf("func (h *%sHandler) %s(", names.Pascal, fn))
		if open := l.find(start, "allowed := map[string]bool{"); open >= 0 {
			if end := l.closeOf(open); end >= 0 {
				indent := l.lines[end][:len(l.lines[end])-1]
				l.insert(end, indent+"\t"+p.patchKey)
			}
		}
	}

	// The list's sort and filter whitelists.
	if sortableInList(f) {
		l.addToInlineMap(l.findPrefix(0, "Sortable:"), snake)
	}
	if !f.IsSecret() {
		l.addToInlineMap(l.findPrefix(0, "Filterable:"), snake)
	}
	if f.Encrypted && !l.contains("/internal/crypto\"") {
		if models := l.findPrefix(0, fmt.Sprintf("%q", g.Module+"/internal/models")); models >= 0 {
			l.insert(models, fmt.Sprintf("\t%q", g.Module+"/internal/crypto"))
		}
	}

	if f.NeedsJSONTimeImport() && !l.contains("/internal/jsontime\"") {
		if models := l.findPrefix(0, fmt.Sprintf("%q", g.Module+"/internal/models")); models >= 0 {
			l.insert(models, fmt.Sprintf("\t%q", g.Module+"/internal/jsontime"))
		}
	}

	if err := l.write(path); err != nil {
		return fmt.Errorf("writing %s: %w", rel, err)
	}
	fmt.Printf("  ✓ %s  (create, update, patch)\n", rel)

	// From v3.224.0 the writable columns and the list's whitelists live in
	// the service, which owns the queries. A handler from before still has
	// them, and was handled above.
	if l.findPrefix(0, "Sortable:") < 0 {
		return g.injectServiceWhitelists(names, f, p.patchKey)
	}
	return nil
}

// handlerReadsOnly wires a server-filled column into the list's sort and
// filter whitelists, and into nothing that writes.
//
// Deliberately not the request structs: see injectHandlerField.
func (g *Generator) handlerReadsOnly(l *goLines, path, rel string, names Names, f Field) error {
	snake := toSnakeCase(f.Name)
	if sortableInList(f) {
		l.addToInlineMap(l.findPrefix(0, "Sortable:"), snake)
	}
	if !f.IsSecret() {
		l.addToInlineMap(l.findPrefix(0, "Filterable:"), snake)
	}
	if err := l.write(path); err != nil {
		return fmt.Errorf("writing %s: %w", rel, err)
	}
	fmt.Printf("  ✓ %s  (sortable, filterable: the server fills this column, so no request may set it)\n", rel)
	if l.findPrefix(0, "Sortable:") < 0 {
		return g.injectServiceWhitelists(names, f, "")
	}
	return nil
}

// injectServiceWhitelists adds f to a service's writable columns and to the
// list's sort and filter whitelists.
func (g *Generator) injectServiceWhitelists(names Names, f Field, patchKey string) error {
	rel := filepath.ToSlash(filepath.Join("apps", "api", "internal", "services", names.Snake+".go"))
	path := filepath.Join(g.APIRoot(), "internal", "services", names.Snake+".go")
	l, err := readGoLines(path)
	if err != nil {
		// Best effort, like the CSV import: the handler already has the field,
		// and a service reshaped by hand is reported rather than fatal.
		fmt.Printf("  ⚠ %s: could not read it, so add %q to its writable columns and list whitelists by hand\n",
			rel, toSnakeCase(f.Name))
		return nil
	}
	snake := toSnakeCase(f.Name)

	// Not writable, by declaration. Everything below this that writes is
	// skipped, and the sort and filter whitelists are not.
	if f.ServerFilled() {
		if sortableInList(f) {
			l.addToInlineMap(l.findPrefix(0, "Sortable:"), snake)
		}
		if !f.IsSecret() {
			l.addToInlineMap(l.findPrefix(0, "Filterable:"), snake)
		}
		if err := l.write(path); err != nil {
			return fmt.Errorf("writing %s: %w", rel, err)
		}
		fmt.Printf("  ✓ %s  (sortable, filterable)\n", rel)
		return nil
	}
	if l.find(0, fmt.Sprintf("var writable%s = map[string]bool{", names.Pascal)) < 0 {
		fmt.Printf("  ⚠ %s: no writable%s map, so PATCH will not accept %q until it is added there\n",
			rel, names.Pascal, snake)
	}
	if open := l.find(0, fmt.Sprintf("var writable%s = map[string]bool{", names.Pascal)); open >= 0 {
		if end := l.closeOf(open); end >= 0 {
			already := false
			for i := open; i < end; i++ {
				if strings.Contains(l.lines[i], fmt.Sprintf("%q:", snake)) {
					already = true
				}
			}
			if !already {
				l.insert(end, "\t"+patchKey)
			}
		}
	}
	if sortableInList(f) {
		l.addToInlineMap(l.findPrefix(0, "Sortable:"), snake)
	}
	if !f.IsSecret() {
		l.addToInlineMap(l.findPrefix(0, "Filterable:"), snake)
	}
	if err := l.write(path); err != nil {
		return fmt.Errorf("writing %s: %w", rel, err)
	}
	fmt.Printf("  ✓ %s  (writable, sortable, filterable)\n", rel)
	return nil
}

// injectImportField teaches the CSV importer the new column. Best effort: the
// importer is a convenience, and a hand-reshaped one is reported, not fatal.
//
// The rows are built in services/<name>_import.go from v3.225.0 and in the
// handler before it, so the file holding them is found rather than assumed.
// The downloadable template's header row is the handler's either way.
func (g *Generator) injectImportField(names Names, f Field) {
	// An import is a write path like any other: a server-filled column read
	// from a CSV would be overwritten by the hook that owns it (grit#323).
	if f.ServerFilled() {
		return
	}
	code, needStrconv, ok := importAssign(f)
	if !ok {
		return
	}
	handlerPath := filepath.Join(g.APIRoot(), "internal", "handlers", names.Snake+"_import.go")
	rowsPath := filepath.Join(g.APIRoot(), "internal", "services", names.Snake+"_import.go")
	if !fileExists(rowsPath) {
		rowsPath = handlerPath
	}
	rel := relFromRoot(g.Root, rowsPath)
	l, err := readGoLines(rowsPath)
	if err != nil {
		return
	}
	snake := toSnakeCase(f.Name)
	if l.contains(fmt.Sprintf("get(rec, %q)", snake)) {
		return
	}

	lit := l.find(0, fmt.Sprintf("item := models.%s{}", names.Pascal))
	batch := l.findPrefix(lit, "batch = append(batch, pendingRow{")
	if lit < 0 || batch < 0 {
		fmt.Printf("  ⚠ %s: add %q to the CSV import by hand\n", rel, snake)
		return
	}
	l.insert(batch, code)

	if f.Encrypted && !l.contains("/internal/crypto\"") {
		if models := l.findPrefix(0, fmt.Sprintf("%q", g.Module+"/internal/models")); models >= 0 {
			l.insert(models, fmt.Sprintf("\t%q", g.Module+"/internal/crypto"))
		}
	}
	if needStrconv {
		for _, pkg := range []string{"strconv", "strings", "fmt"} {
			if l.contains("\"" + pkg + "\"") {
				continue
			}
			if imp := l.find(0, "import ("); imp >= 0 {
				l.insert(imp+1, "\t\""+pkg+"\"")
			}
		}
	}
	if err := l.write(rowsPath); err != nil {
		fmt.Printf("  ⚠ %s: %v\n", rel, err)
		return
	}

	// The downloadable template's header row.
	if h, err := readGoLines(handlerPath); err == nil {
		tmpl := h.findPrefix(0, fmt.Sprintf("func (h *%sHandler) Template(", names.Pascal))
		if hdr := h.findPrefix(tmpl, "c.String(http.StatusOK, \""); hdr >= 0 {
			h.lines[hdr] = strings.Replace(h.lines[hdr], `\n")`, ","+snake+`\n")`, 1)
			if err := h.write(handlerPath); err != nil {
				fmt.Printf("  ⚠ %s: %v\n", relFromRoot(g.Root, handlerPath), err)
			}
		}
	}
	fmt.Printf("  ✓ %s  (CSV import)\n", rel)
}

// injectServiceSort lets the list sort by the new column. The service keeps
// its own whitelist, because sort_by goes into ORDER BY.
func (g *Generator) injectServiceSort(names Names, f Field) {
	path := filepath.Join(g.APIRoot(), "internal", "services", names.Snake+".go")
	l, err := readGoLines(path)
	if err != nil {
		return
	}
	if f.Encrypted {
		return // ciphertext sorts as noise
	}
	i := l.findPrefix(0, fmt.Sprintf("sortable%s := map[string]bool{", names.Pascal))
	if i < 0 {
		return
	}
	l.addToInlineMap(i, toSnakeCase(f.Name))
	if err := l.write(path); err != nil {
		fmt.Printf("  ⚠ services/%s.go: %v\n", names.Snake, err)
	}
}

// ensureModelImport gives the model the import a new field's type lives in.
//
// injectModelField adds the struct line and nothing else, so a date or
// datetime field put *jsontime.Date into a model that did not import jsontime
// and the project stopped building with "undefined: jsontime". Found adding
// opened_on:date to a ledger account. Every other type grit g field supports is
// a builtin.
func (g *Generator) ensureModelImport(names Names, f Field) error {
	var needed []string
	if f.NeedsJSONTimeImport() {
		needed = append(needed, "jsontime")
	}
	if f.Encrypted {
		needed = append(needed, "crypto")
	}
	if f.IsTel() {
		// Blank: the import is what registers the tel check with fieldtypes.
		needed = append(needed, "_ phone")
	}
	if len(needed) == 0 {
		return nil
	}
	path := filepath.Join(g.APIRoot(), "internal", "models", names.Snake+".go")
	l, err := readGoLines(path)
	if err != nil {
		return fmt.Errorf("reading the %s model: %w", names.Pascal, err)
	}
	changed := false
	for _, pkg := range needed {
		alias := ""
		if name, ok := strings.CutPrefix(pkg, "_ "); ok {
			pkg, alias = name, "_ "
		}
		if l.contains("/internal/" + pkg + "\"") {
			continue
		}
		imp := fmt.Sprintf("\t%s%q", alias, g.Module+"/internal/"+pkg)
		switch ids, open := l.findPrefix(0, fmt.Sprintf("%q", g.Module+"/internal/ids")), l.find(0, "import ("); {
		case ids >= 0:
			l.insert(ids+1, imp)
		case open >= 0:
			l.insert(open+1, imp)
		default:
			return fmt.Errorf("could not add the %s import to models/%s.go: add %s by hand", pkg, names.Snake, imp)
		}
		changed = true
	}
	if !changed {
		return nil
	}
	return l.write(path)
}
