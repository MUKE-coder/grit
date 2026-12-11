package generate

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// ResourceDefinition describes a resource to generate.
type ResourceDefinition struct {
	Name   string  `yaml:"name"`
	Fields []Field `yaml:"fields"`

	// Items, when set (via `--items Child:"fields"`), is an inline has-many
	// child resource. It is generated as a normal resource (so it gets its own
	// model/handler/routes and a belongs_to back to this parent), AND the
	// parent gains a has-many slice + an inline line-items form field, so its
	// rows are created atomically with the parent. Nil for ordinary resources.
	Items *ResourceDefinition `yaml:"items,omitempty"`

	// Hidden marks a resource that should be generated fully but kept OUT of the
	// admin sidebar (set on inline `--items` children — you manage them through
	// the parent's form + detail page, not a top-level nav entry).
	Hidden bool `yaml:"-"`

	// Public adds a read-only surface outside the auth middleware, guarded by
	// an API key, for clients with no logged-in user. Set by --public.
	//
	// It does not change the protected routes: the admin panel calls those,
	// and gin panics at boot on two handlers for one method and path.
	Public bool `yaml:"public,omitempty"`

	// Sync, when set, declares how the resource behaves offline: mirrored or
	// not, what happens on a version conflict, which fields cross the wire,
	// and how stale the mirror may get. Nil means the defaults every project
	// had before policies existed.
	Sync *SyncPolicy `yaml:"sync,omitempty"`

	// Tree makes the resource hierarchical: Electronics above Cameras above
	// Lenses. Set by --tree.
	//
	// It adds parent_id, a materialized path, a depth and a sibling position,
	// and generates the queries a hierarchy actually needs: the roots, the
	// whole tree in one query, a node's descendants, its breadcrumbs, and a
	// move that carries its subtree with it.
	//
	// A materialized path rather than a recursive CTE because Grit supports
	// Postgres, MySQL and SQLite: WHERE path LIKE '/1/2/%' is one indexable
	// comparison that behaves identically on all three, where CTE support and
	// syntax do not.
	Tree bool `yaml:"tree,omitempty"`

	// OwnedBy names the belongs_to-User field that says who a row belongs to,
	// set by --owned-by. Empty means the resource is shared: every
	// authenticated caller sees every row, which is right for a product
	// catalogue and wrong for an invoice.
	//
	// When set, the generator scopes the list to the caller, checks ownership
	// on read/update/delete by id, and stamps the owner on create. An ADMIN is
	// exempt from all four, because the admin panel calls the same endpoints.
	OwnedBy string `yaml:"owned_by,omitempty"`

	// TenantOwned embeds tenant.Owned, set by --tenant-owned. It requires the
	// multitenant plugin, which supplies the package.
	//
	// Off by default even when that plugin is installed: scoping is per model,
	// and a shared reference table scoped by accident becomes invisible to
	// every query with no error to explain it.
	TenantOwned bool `yaml:"tenant_owned,omitempty"`

	// AppendOnly makes rows immutable once written, set by --append-only. The
	// API gets create and read routes only, GORM refuses updates and deletes on
	// the table, and grit migrate installs a trigger so raw SQL is refused too.
	// A correction is a new row that reverses the old one.
	//
	// For journals, audit trails and consent records: anything whose history
	// is the point, and where an edit in place is exactly what an auditor
	// would ask you to prove never happened.
	AppendOnly bool `yaml:"append_only,omitempty"`

	// Unique is the columns a composite unique index covers, set by --unique.
	//
	// It is what makes the importer's OnConflict{DoNothing} mean anything: a
	// generated resource has no unique index but its primary key, and the
	// importer assigns a fresh id per row, so nothing ever conflicts and the
	// same CSV imported twice produces two of every row. The job then reports
	// "skipped 0", and the 0 is structural rather than a fact (grit#140).
	//
	// Which columns is a decision per resource, which is why it is a flag and
	// not a default: a contact might be unique by email, by phone, or by name
	// within a company.
	Unique []string `yaml:"unique,omitempty"`

	// AuditReads records every read of this resource in the tamper-evident
	// activity log, set by --audit-reads: who read which rows, when, and from
	// where. For health records, and anything else where access itself has to
	// be accountable. Off by default, because reads are most of all traffic.
	AuditReads bool `yaml:"audit_reads,omitempty"`

	// Confidential removes the ADMIN exemption from this resource's ownership
	// scoping, set by --confidential. The owner reads their rows; a holder of
	// <resource>.read.confidential reads everything and every read is audited;
	// everybody else, administrators included, gets an empty list and a 404.
	//
	// For a product whose rows are customer documents: medical records, legal
	// files, coursework, tax papers. Being an administrator is not a reason to
	// read one, and until this existed it was the only answer the framework
	// had (grit#203).
	//
	// It requires OwnedBy, because a confidential resource with no owner
	// column is readable by nobody, which is never what anybody meant.
	Confidential bool `yaml:"confidential,omitempty"`

	// Retain is how long a row is kept after it is created, as written: 90d,
	// 2w, 36h. Set by --retain. Empty keeps rows until somebody deletes them,
	// which is what every resource did before this existed.
	//
	// For the promise a privacy policy makes ("messages are deleted after 90
	// days"), which trash, erasure and the audit prune could not keep: trash
	// only purges what was already deleted, erasure only what one person owns,
	// and the prune only the activity log (grit#260).
	//
	// Kept as the string that was typed, so a definition file reads the way
	// the policy is written. ParseRetention turns it into a window.
	Retain string `yaml:"retain,omitempty"`
}

// ConfidentialPermission is the grant that reads this resource despite the
// ADMIN exemption being gone. One per resource, so a project can hand out
// access to patient records without handing out access to payroll.
func (d *ResourceDefinition) ConfidentialPermission() string {
	return toSnakeCase(Pluralize(d.Name)) + ".confidential"
}

// OwnerField returns the field ownership is checked against, or nil when the
// resource is shared or --owned-by named a field that is not a belongs_to User.
func (d *ResourceDefinition) OwnerField() *Field {
	if d.OwnedBy == "" {
		return nil
	}
	want := toSnakeCase(d.OwnedBy)
	for i := range d.Fields {
		f := &d.Fields[i]
		if f.IsBelongsTo() && toSnakeCase(f.Name) == want {
			return f
		}
	}
	return nil
}

// IsOwned reports whether ownership scoping should be generated.
func (d *ResourceDefinition) IsOwned() bool { return d.OwnerField() != nil }

// ApplyFlags merges the command-line flags into the definition. A flag can add
// to what a --from file declares and never takes it away.
//
// The flags used to be assigned over the definition, so a flag left at its
// default erased the file's value: owned_by: user in a YAML file generated a
// resource every signed-in account could read and edit, with no warning, and
// tree, public, tenant_owned and append_only were dropped the same way.
func (d *ResourceDefinition) ApplyFlags(public, tree bool, ownedBy string, tenantOwned, appendOnly, auditReads, confidential bool, retain string) {
	d.Public = d.Public || public
	d.Tree = d.Tree || tree
	if ownedBy != "" {
		d.OwnedBy = ownedBy
	}
	if retain != "" {
		d.Retain = retain
	}
	d.TenantOwned = d.TenantOwned || tenantOwned
	d.AppendOnly = d.AppendOnly || appendOnly
	d.AuditReads = d.AuditReads || auditReads
	d.Confidential = d.Confidential || confidential
	// Confidential access is access that has to be accountable: the whole
	// reason a grant exists rather than a role is that somebody can be asked
	// afterwards who read what. Implied rather than required, because a person
	// who typed --confidential and not --audit-reads did not mean "and keep no
	// record".
	if d.Confidential {
		d.AuditReads = true
	}
}

// TreeParentField returns the field the tree hangs from, adding it if --tree was
// passed without one.
//
// A tree needs a self-referential belongs_to, and asking somebody to write
// --fields "parent:belongs_to:Category" *and* --tree is asking them to say the
// same thing twice, with one spelling that silently produces a flat list.
func (d *ResourceDefinition) TreeParentField() *Field {
	for i := range d.Fields {
		f := &d.Fields[i]
		if f.IsBelongsTo() && f.RelatedModelName() == toPascalCase(d.Name) {
			return f
		}
	}
	return nil
}

// LoadFromYAML reads a resource definition from a YAML file.
func LoadFromYAML(path string) (*ResourceDefinition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	var def ResourceDefinition
	if err := yaml.Unmarshal(data, &def); err != nil {
		return nil, fmt.Errorf("parsing YAML: %w", err)
	}

	if def.Name == "" {
		return nil, fmt.Errorf("resource name is required in YAML")
	}
	if len(def.Fields) == 0 {
		return nil, fmt.Errorf("at least one field is required")
	}

	for i, f := range def.Fields {
		if f.Name == "" {
			return nil, fmt.Errorf("field %d: name is required", i+1)
		}
		if f.Type == "" {
			return nil, fmt.Errorf("field %q: type is required", f.Name)
		}
		if !isValidType(f.Type) {
			return nil, fmt.Errorf("field %q: invalid type %q (valid: %s)", f.Name, f.Type, strings.Join(ValidFieldTypes(), ", "))
		}
		if f.DefaultCountry != "" {
			if !scaffold.IsCountryCode(f.DefaultCountry) {
				return nil, fmt.Errorf("field %q: default_country %q is not an ISO 3166-1 country code", f.Name, f.DefaultCountry)
			}
			def.Fields[i].DefaultCountry = strings.ToUpper(f.DefaultCountry)
		}
		if f.Max != 0 && (f.Max < 2 || f.Max > 10) {
			return nil, fmt.Errorf("field %q: a rating has 2 to 10 stars (got %d)", f.Name, f.Max)
		}
	}

	// Validated here rather than at generation time, so a bad policy is a
	// message naming the resource and the allowed values, and no code with
	// the mistake baked in is ever written.
	if err := def.Sync.Validate(def.Name); err != nil {
		return nil, err
	}

	// Same for workflows. A state nothing can leave is invisible until a
	// record lands there in production, so it is caught here.
	for _, f := range def.Fields {
		if err := f.Workflow.Validate(def.Name, f.Name, f.OptionValues()); err != nil {
			return nil, err
		}
	}
	if unknown := def.Sync.CheckAgainstFields(def.Name, def.Fields); len(unknown) > 0 {
		return nil, fmt.Errorf(
			"sync policy on %s names field(s) the resource does not have: %s",
			def.Name, strings.Join(unknown, ", "))
	}

	return &def, nil
}

// PromptInteractive guides the user through defining fields interactively.
func PromptInteractive(name string) (*ResourceDefinition, error) {
	reader := bufio.NewReader(os.Stdin)
	def := &ResourceDefinition{Name: name}

	fmt.Println()
	fmt.Printf("  Defining fields for %s\n", name)
	fmt.Println("  Enter fields as name:type[:modifiers] (e.g., title:string, slug:slug:name)")
	fmt.Printf("  Valid types: %s\n", strings.Join(ValidFieldTypes(), ", "))
	fmt.Println("  Valid modifiers: unique, required, optional, auto, encrypted, sensitive")
	fmt.Println("  Slug fields: slug:slug (auto-detect source) or slug:slug:name (explicit source)")
	fmt.Println("  Relationships: category:belongs_to or author:belongs_to:User, tags:many_to_many:Tag")
	fmt.Println("  Press Enter with no input when done.")
	fmt.Println()

	for {
		fmt.Print("  > ")
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("reading input: %w", err)
		}

		line = strings.TrimSpace(line)
		if line == "" {
			break
		}

		field, err := parseFieldInput(line)
		if err != nil {
			fmt.Printf("  ⚠ %s\n", err)
			continue
		}

		def.Fields = append(def.Fields, field)
		fmt.Printf("  ✓ Added %s (%s)\n", field.Name, field.Type)
	}

	if len(def.Fields) == 0 {
		return nil, fmt.Errorf("at least one field is required")
	}

	if err := validateConditions(def.Fields); err != nil {
		return nil, err
	}

	return def, nil
}

// validateConditions checks that every when= names a field of this resource.
//
// Caught here rather than at render time, because a condition on a field that
// does not exist produces a predicate reading an undefined property: the input
// is simply never shown, with nothing anywhere saying why.
func validateConditions(fields []Field) error {
	known := make(map[string]bool, len(fields))
	for _, f := range fields {
		known[toSnakeCase(f.Name)] = true
		// A belongs_to is written as category and stored as category_id, and
		// a condition may reasonably name either.
		if f.IsBelongsTo() {
			known[f.FKColumnName()] = true
		}
	}
	for _, f := range fields {
		if f.ShowWhen == nil {
			continue
		}
		on := toSnakeCase(f.ShowWhen.Field)
		if on == toSnakeCase(f.Name) {
			return fmt.Errorf("field %q: when= cannot depend on itself", f.Name)
		}
		if !known[on] {
			return fmt.Errorf("field %q: when= names %q, which is not a field of this resource", f.Name, f.ShowWhen.Field)
		}
	}
	return nil
}

// ParseInlineFields parses a comma-separated list of field definitions.
// Format: "title:string,content:text,published:bool"
//
// v3.31.30: bracket-aware. File-field type lists use brackets to scope
// commas so they don't collide with the top-level field separator:
//
//	"image:file:image,attachments:files:[pdf,doc,image]"
//
// Without bracket awareness, the `pdf,doc,image` would split across
// three "fields" and produce nonsense.
func ParseInlineFields(name string, fieldStr string) (*ResourceDefinition, error) {
	def := &ResourceDefinition{Name: name}

	parts := splitTopLevelCommas(fieldStr)
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		field, err := parseFieldInput(part)
		if err != nil {
			return nil, err
		}
		def.Fields = append(def.Fields, field)
	}

	if len(def.Fields) == 0 {
		return nil, fmt.Errorf("at least one field is required")
	}

	if err := validateConditions(def.Fields); err != nil {
		return nil, err
	}

	return def, nil
}

// ParseFieldsUnvalidated is ParseInlineFields without the cross-field checks.
//
// For grit generate field, where the spec holds the one field being added and
// a when= on it names a column that is already on the model. The caller
// validates against the union, because here there is nothing to validate
// against and refusing would make the modifier unusable on an existing
// resource.
func ParseFieldsUnvalidated(name string, fieldStr string) (*ResourceDefinition, error) {
	def := &ResourceDefinition{Name: name}
	for _, part := range splitTopLevelCommas(fieldStr) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		field, err := parseFieldInput(part)
		if err != nil {
			return nil, err
		}
		def.Fields = append(def.Fields, field)
	}
	if len(def.Fields) == 0 {
		return nil, fmt.Errorf("at least one field is required")
	}
	return def, nil
}

// ValidateConditions is validateConditions for callers outside this file.
func ValidateConditions(fields []Field) error { return validateConditions(fields) }

// ParseItems parses the `--items Child:"field:type,..."` spec into an inline
// child ResourceDefinition owned by the parent. The child gets a synthesized
// belongs_to back to the parent (so its FK column + list filter exist) and is
// flagged Hidden (generated fully, but kept out of the sidebar). Example:
//
//	ParseItems("Invoice", `InvoiceItem:description:string,qty:int,unit_rate:float`)
func ParseItems(parentName, spec string) (*ResourceDefinition, error) {
	spec = strings.TrimSpace(spec)
	// Split off the child name (everything up to the first colon); the rest is
	// the field spec passed to ParseInlineFields.
	idx := strings.Index(spec, ":")
	if idx < 0 {
		return nil, fmt.Errorf("--items must be \"ChildName:field:type,...\" (got %q)", spec)
	}
	childName := strings.TrimSpace(spec[:idx])
	fieldStr := strings.TrimSpace(spec[idx+1:])
	if childName == "" || fieldStr == "" {
		return nil, fmt.Errorf("--items must be \"ChildName:field:type,...\" (got %q)", spec)
	}

	child, err := ParseInlineFields(childName, fieldStr)
	if err != nil {
		return nil, fmt.Errorf("parsing --items fields: %w", err)
	}

	// Synthesize the belongs_to back-link to the parent so the child owns a
	// <parent>_id FK column and a matching list filter.
	parentPascal := toPascalCase(parentName)
	child.Fields = append(child.Fields, Field{
		Name:         toSnakeCase(parentPascal),
		Type:         string(FieldBelongsTo),
		Required:     true,
		RelatedModel: parentPascal,
	})
	child.Hidden = true

	return child, nil
}

// splitTopLevelCommas splits a string on commas that are NOT inside
// square brackets. Used so file-field type lists like [pdf,doc,image]
// stay glued together.
func splitTopLevelCommas(s string) []string {
	var out []string
	var buf strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '[':
			depth++
			buf.WriteRune(r)
		case ']':
			if depth > 0 {
				depth--
			}
			buf.WriteRune(r)
		case ',':
			if depth == 0 {
				out = append(out, buf.String())
				buf.Reset()
			} else {
				buf.WriteRune(r)
			}
		default:
			buf.WriteRune(r)
		}
	}
	if buf.Len() > 0 {
		out = append(out, buf.String())
	}
	return out
}

// parseFieldInput parses a field definition string.
// modsAfter returns the parts after index n, or nothing when the spec is
// shorter than that. A bare name:type has no third part, and slicing past the
// end of it panicked on the first belongs_to written without a model.
func modsAfter(parts []string, n int) []string {
	if len(parts) <= n {
		return nil
	}
	return parts[n:]
}

// applyFieldModifiers reads the modifiers that follow a type's own argument,
// for the branches that parse their argument and return early.
//
// Deliberately a subset: unique, required, optional and when=. The positional
// ones (auto and its prefix) belong to the main loop, where the position is
// meaningful.
// serverSetRedundant names why a column is already the server's to write, or
// "" when server_set means something on it.
//
// A slug is derived from another column by a hook, an auto number comes from a
// sequence in BeforeCreate, and a many_to_many is a join table rather than a
// column, so in all three there is nothing a request could have sent. Accepting
// the modifier there and ignoring it would teach the wrong thing about what it
// does (grit#323).
func serverSetRedundant(typ string, auto bool) string {
	switch {
	case auto:
		return "auto"
	case typ == "slug", typ == "many_to_many":
		return typ
	}
	return ""
}

func applyFieldModifiers(f *Field, mods []string) error {
	for _, mod := range mods {
		switch strings.ToLower(strings.TrimSpace(mod)) {
		case "":
			continue
		case "unique":
			f.Unique = true
		case "required":
			f.Required = true
		case "optional":
			f.Required = false
		case "server_set", "server-set":
			if why := serverSetRedundant(f.Type, f.Auto); why != "" {
				return fmt.Errorf("field %q: %s is already filled by the server, so server_set adds nothing", f.Name, why)
			}
			f.ServerSet = true
			f.Required = false
		default:
			cond, ok := parseWhenModifier(mod)
			if !ok {
				return fmt.Errorf("invalid modifier %q for field %q (valid here: unique, required, optional, server_set, when=<field>=<value>)", strings.TrimSpace(mod), f.Name)
			}
			f.ShowWhen = cond
		}
	}
	return nil
}

// parseWhenModifier reads when=<field>=<value>.
//
// The value may hold anything but a colon, which the field syntax already
// reserves. An empty field name or an empty value is not a condition anyone
// meant, so it is reported as an invalid modifier rather than silently
// matching everything.
func parseWhenModifier(mod string) (*FieldCondition, bool) {
	rest, ok := cutPrefixFold(strings.TrimSpace(mod), "when=")
	if !ok {
		return nil, false
	}
	field, value, ok := strings.Cut(rest, "=")
	field, value = strings.TrimSpace(field), strings.TrimSpace(value)
	if !ok || field == "" || value == "" {
		return nil, false
	}
	return &FieldCondition{Field: field, Value: value}, true
}

// cutPrefixFold is strings.CutPrefix, ignoring case on the prefix.
func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

// normalizeFieldSpec rewrites the readable field syntax into the positional
// one, so there is one parser rather than two.
//
//	cycle:select[monthly, annually] if kind == recurring
//	cycle:select:monthly|annually:when=kind=recurring
//
// Both are accepted, and the second is what the rest of this file sees. The
// brackets say "this type's argument" in the one place a reader looks for it,
// and the condition reads as a sentence instead of as a third colon.
func normalizeFieldSpec(input string) (string, error) {
	spec, cond, err := cutCondition(input)
	if err != nil {
		return "", err
	}
	spec, err = expandBracketArgument(spec)
	if err != nil {
		return "", err
	}
	if cond != "" {
		spec += ":" + cond
	}
	return spec, nil
}

// parseCondition reads "<field> == <value>", the body of an if.
func parseCondition(text string) (*FieldCondition, error) {
	field, value, ok := strings.Cut(text, "==")
	if !ok {
		return nil, fmt.Errorf("a condition reads <field> == <value>, got %q", strings.TrimSpace(text))
	}
	field, value = strings.TrimSpace(field), unquote(strings.TrimSpace(value))
	if field == "" || value == "" {
		return nil, fmt.Errorf("a condition reads <field> == <value>, got %q", strings.TrimSpace(text))
	}
	return &FieldCondition{Field: field, Value: value}, nil
}

// cutCondition takes a trailing "if <field> == <value>" off a spec and returns
// it as the when= modifier it is equivalent to.
func cutCondition(input string) (spec, cond string, err error) {
	at := indexOutsideBrackets(input, " if ")
	if at < 0 {
		return input, "", nil
	}
	spec, rest := input[:at], strings.TrimSpace(input[at+len(" if "):])

	field, value, ok := strings.Cut(rest, "==")
	if !ok {
		return "", "", fmt.Errorf("a condition reads if <field> == <value>, got %q", strings.TrimSpace(rest))
	}
	field, value = strings.TrimSpace(field), unquote(strings.TrimSpace(value))
	if field == "" || value == "" {
		return "", "", fmt.Errorf("a condition reads if <field> == <value>, got %q", strings.TrimSpace(rest))
	}
	if strings.ContainsAny(field+value, ":=|") {
		return "", "", fmt.Errorf("a condition cannot contain : = or | , got %q", strings.TrimSpace(rest))
	}
	return strings.TrimSpace(spec), "when=" + field + "=" + value, nil
}

// expandBracketArgument turns type[...] into the third segment that type
// already takes.
//
// What goes in the brackets depends on the type, exactly as the third segment
// always has: options for a select, the accept list for a file, the related
// model for a relationship, the source for a slug.
func expandBracketArgument(spec string) (string, error) {
	open := indexOutsideQuotes(spec, '[')
	if open < 0 {
		return spec, nil
	}
	close := strings.LastIndexByte(spec, ']')
	if close < open {
		return "", fmt.Errorf("a [ with no closing ] in %q", spec)
	}
	head, inner, tail := spec[:open], spec[open+1:close], spec[close+1:]
	if tail != "" && !strings.HasPrefix(tail, ":") {
		return "", fmt.Errorf("unexpected %q after the ] in %q", tail, spec)
	}
	// Already positional: files:[pdf,doc] puts its list in the third segment
	// with a colon of its own, and that spelling predates this one.
	if strings.HasSuffix(head, ":") {
		return spec, nil
	}

	typ := head
	if i := strings.LastIndexByte(head, ':'); i >= 0 {
		typ = head[i+1:]
	}

	items := splitTopLevelCommas(inner)
	for i := range items {
		items[i] = strings.TrimSpace(items[i])
	}

	switch typ {
	case "select", "radio", "check":
		// value, or value="Label" when the label is not just the value
		// capitalised. Joined with the pipe the option parser reads.
		opts := make([]string, 0, len(items))
		for _, item := range items {
			if value, label, ok := strings.Cut(item, "="); ok {
				opts = append(opts, strings.TrimSpace(value)+"="+unquote(strings.TrimSpace(label)))
				continue
			}
			opts = append(opts, item)
		}
		return head + ":" + strings.Join(opts, "|") + tail, nil
	case "file", "files":
		// The accept list is already written in brackets, so it goes back the
		// way it came.
		return head + ":[" + strings.Join(items, ",") + "]" + tail, nil
	default:
		if len(items) != 1 {
			return "", fmt.Errorf("%s takes one value in its brackets, got %d", typ, len(items))
		}
		return head + ":" + items[0] + tail, nil
	}
}

// indexOutsideBrackets finds sub outside any [ ] pair, so a label holding the
// word it looks for is not mistaken for the real thing.
func indexOutsideBrackets(s, sub string) int {
	depth := 0
	for i := 0; i+len(sub) <= len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		}
		if depth == 0 && strings.HasPrefix(s[i:], sub) {
			return i
		}
	}
	return -1
}

// indexOutsideQuotes finds a byte that is not inside a quoted label.
func indexOutsideQuotes(s string, want byte) int {
	quoted := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted && s[i] == want {
			return i
		}
	}
	return -1
}

// unquote strips one pair of surrounding double quotes, which a label needs
// when it holds a space.
func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// Format: "name:type" or "name:type:modifier1:modifier2"
// Valid modifiers: unique, required, optional
//
// v3.31.30: file/files type. Third part is the accept-list (single
// alias or bracketed alias list):
//
//	image:file:image
//	attachment:file:all
//	attachment:file:[pdf,doc,image,video,zip]
//	gallery_images:files:image
func parseFieldInput(input string) (Field, error) {
	// The readable form is rewritten into the positional one first, so
	// everything below sees a single syntax.
	input, err := normalizeFieldSpec(strings.TrimSpace(input))
	if err != nil {
		return Field{}, err
	}
	parts := splitFieldParts(input)
	if len(parts) < 2 {
		return Field{}, fmt.Errorf("expected format name:type[:modifiers], got %q", input)
	}

	name := strings.TrimSpace(parts[0])
	typ := strings.TrimSpace(parts[1])

	if name == "" {
		return Field{}, fmt.Errorf("field name cannot be empty")
	}
	if !isValidType(typ) {
		return Field{}, fmt.Errorf("invalid type %q for field %q (valid: %s)", typ, name, strings.Join(ValidFieldTypes(), ", "))
	}

	// file / files: third part is the accept-list. Bare alias for single
	// type (image:file:image) or bracketed list for multi
	// (attachments:files:[pdf,doc,image]). Defaults to "all" if omitted.
	if typ == "file" || typ == "files" {
		acceptStr := "all"
		if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
			acceptStr = strings.TrimSpace(parts[2])
		}
		accepts, err := parseFileAccepts(acceptStr)
		if err != nil {
			return Field{}, fmt.Errorf("field %q: %w", name, err)
		}
		f := Field{
			Name:        name,
			Type:        typ,
			Required:    false,
			FileAccepts: accepts,
		}
		if err := applyFieldModifiers(&f, modsAfter(parts, 3)); err != nil {
			return Field{}, err
		}
		return f, nil
	}

	// A vector's third part is its dimension, not a modifier. It is part of
	// the column type, so it cannot be changed later without a migration and
	// a full re-embed, which is why it is required rather than defaulted: a
	// guess here is expensive and silent.
	if typ == "vector" {
		if len(parts) < 3 || strings.TrimSpace(parts[2]) == "" {
			return Field{}, fmt.Errorf("field %q: a vector needs its number of dimensions, "+
				"as in %s:vector[1536]. It is part of the column type, so changing it later "+
				"means a migration and re-embedding every row: 1536 is OpenAI's "+
				"text-embedding-3-small, 3072 its large, 768 many open models", name, name)
		}
		dim, err := strconv.Atoi(strings.TrimSpace(parts[2]))
		if err != nil || dim <= 0 {
			return Field{}, fmt.Errorf("field %q: %q is not a number of dimensions",
				name, strings.TrimSpace(parts[2]))
		}
		if dim > vectorMaxDimension {
			return Field{}, fmt.Errorf("field %q: %d dimensions is past pgvector's limit of %d",
				name, dim, vectorMaxDimension)
		}
		f := Field{Name: name, Type: typ, Max: dim}
		if err := applyFieldModifiers(&f, modsAfter(parts, 3)); err != nil {
			return Field{}, err
		}
		return f, nil
	}

	// Slug fields: third part is the source field name, not a modifier
	if typ == "slug" {
		slugSource := ""
		if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
			slugSource = strings.TrimSpace(parts[2])
		}
		f := Field{
			Name:       name,
			Type:       typ,
			Required:   false,
			Unique:     true,
			SlugSource: slugSource,
		}
		// A slug names its source in the third position, so its modifiers
		// start at the fourth even when there is no source.
		if err := applyFieldModifiers(&f, modsAfter(parts, 3)); err != nil {
			return Field{}, err
		}
		return f, nil
	}

	// belongs_to and one_to_one: third part is the related model name, optional
	// and inferred from the field name.
	//   category:belongs_to        → Category
	//   author:belongs_to:User     → User
	//   user:one_to_one:User       → User, with a unique foreign key
	//
	// Parsed together because they are the same shape. They differ only in the
	// GORM tag, where one_to_one gets uniqueIndex.
	if typ == "belongs_to" || typ == "one_to_one" {
		relatedModel := ""
		if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
			relatedModel = strings.TrimSpace(parts[2])
		}
		f := Field{
			Name:         name,
			Type:         typ,
			Required:     true,
			RelatedModel: relatedModel,
		}
		// The related model is optional here, so a modifier may sit in its
		// place: client:belongs_to:optional names no model and is not one.
		rest := modsAfter(parts, 3)
		if relatedModel != "" && isFieldModifier(relatedModel) {
			f.RelatedModel = ""
			rest = modsAfter(parts, 2)
		}
		if err := applyFieldModifiers(&f, rest); err != nil {
			return Field{}, err
		}
		return f, nil
	}

	// many_to_many: third part is the related model name (required)
	// e.g., tags:many_to_many:Tag
	if typ == "many_to_many" {
		if len(parts) < 3 || strings.TrimSpace(parts[2]) == "" {
			return Field{}, fmt.Errorf("many_to_many requires a related model name (e.g., tags:many_to_many:Tag)")
		}
		relatedModel := strings.TrimSpace(parts[2])
		f := Field{
			Name:         name,
			Type:         typ,
			Required:     false,
			RelatedModel: relatedModel,
		}
		if err := applyFieldModifiers(&f, modsAfter(parts, 3)); err != nil {
			return Field{}, err
		}
		return f, nil
	}

	// select / check: third part is the value=Label option list, pipe-separated
	// (e.g. status:select:draft=Draft|sent=Sent|paid=Paid). A bare value gets a
	// humanized label.
	if typ == "select" || typ == "radio" || typ == "check" {
		if len(parts) < 3 || strings.TrimSpace(parts[2]) == "" {
			return Field{}, fmt.Errorf("%s field %q needs options, e.g. %s:%s:draft=Draft|sent=Sent", typ, name, name, typ)
		}
		options, err := parseFieldOptions(strings.TrimSpace(parts[2]))
		if err != nil {
			return Field{}, fmt.Errorf("field %q: %w", name, err)
		}
		f := Field{
			Name:     name,
			Type:     typ,
			Required: typ == "select" || typ == "radio", // single-choice fields default to required
			Options:  options,
		}
		// Anything after the options is a modifier. This branch used to return
		// here, so status:select:a=A|b=B:optional silently stayed required and
		// a when= on a select, which is the commonest place to want one, did
		// nothing at all.
		if err := applyFieldModifiers(&f, modsAfter(parts, 3)); err != nil {
			return Field{}, err
		}
		return f, nil
	}

	// Default: string fields are required
	required := typ == "string"
	unique := false
	auto := false
	autoPrefix := ""

	// Parse optional modifiers (parts[2], parts[3], etc.). Index-based so `auto`
	// can consume an optional prefix that follows it (name:string:auto:INV).
	encrypted := false
	sensitive := false
	serverSet := false
	var showWhen *FieldCondition
	mods := parts[2:]

	// tel, country and rating take an option in the third position, the same
	// place a slug names its source and a select its choices. Modifiers follow
	// it: phone:tel:UG:unique. The option is optional, so a modifier may sit
	// there instead (phone:tel:unique), and only a value of the option's shape
	// is taken as one.
	defaultCountry, ratingMax := "", 0
	if len(mods) > 0 {
		opt := strings.TrimSpace(mods[0])
		switch typ {
		case "tel", "country":
			if len(opt) == 2 && !isFieldModifier(opt) {
				if !scaffold.IsCountryCode(opt) {
					return Field{}, fmt.Errorf("field %q: %q is not an ISO 3166-1 country code (use two letters, e.g. %s:%s:UG)", name, opt, name, typ)
				}
				defaultCountry = strings.ToUpper(opt)
				mods = mods[1:]
			}
		case "rating":
			if n, err := strconv.Atoi(opt); err == nil {
				if n < 2 || n > 10 {
					return Field{}, fmt.Errorf("field %q: a rating has 2 to 10 stars (got %d)", name, n)
				}
				ratingMax = n
				mods = mods[1:]
			}
		}
	}
	for i := 0; i < len(mods); i++ {
		mod := strings.TrimSpace(mods[i])
		switch strings.ToLower(mod) {
		case "unique":
			unique = true
		case "required":
			required = true
		case "optional":
			required = false
		case "auto":
			// Auto-generated from a sequence in BeforeCreate. Never user-required.
			auto = true
			required = false
			// An immediately following segment is the sequence prefix (case-preserved).
			if i+1 < len(mods) && strings.TrimSpace(mods[i+1]) != "" {
				autoPrefix = strings.TrimSpace(mods[i+1])
				i++
			}
		case "encrypted":
			encrypted = true
		case "sensitive":
			sensitive = true
		case "server_set", "server-set":
			// The server decides this column's value, so nothing in a request
			// body may set it and no form may ask for it. Until v3.622.0 this
			// could only be said in a YAML definition, which a project
			// generated from --fields does not have, so the documented
			// behaviour was unreachable for most resources (grit#323).
			serverSet = true
			required = false
		case "":
			// ignore empty modifiers
		default:
			// when=<field>=<value>, which is a modifier with an argument
			// rather than a keyword. Matched on the original rather than the
			// lowered copy, because the value it compares against is the
			// select option the person wrote and "Recurring" is not
			// "recurring" to a string comparison.
			if cond, ok := parseWhenModifier(mods[i]); ok {
				showWhen = cond
				continue
			}
			return Field{}, fmt.Errorf("invalid modifier %q for field %q (valid: unique, required, optional, auto, encrypted, sensitive, server_set, when=<field>=<value>)", mod, name)
		}
	}

	if encrypted {
		switch typ {
		case "string", "text", "richtext":
		default:
			return Field{}, fmt.Errorf("field %q: encrypted is only valid on string, text and richtext fields (got %q)", name, typ)
		}
		if unique {
			return Field{}, fmt.Errorf("field %q: an encrypted column cannot be unique: every write produces different ciphertext, so the index could never catch a duplicate", name)
		}
	}

	if sensitive {
		// A column nothing may read back has to be one somebody could have
		// typed. Marking a relationship or a file sensitive would hide the
		// association from every response while the admin still rendered a
		// picker for it, which is a screen that cannot work.
		switch typ {
		case "string", "text", "richtext", "json":
		default:
			return Field{}, fmt.Errorf("field %q: sensitive is only valid on string, text, richtext and json fields (got %q)", name, typ)
		}
	}

	if serverSet {
		if why := serverSetRedundant(typ, auto); why != "" {
			return Field{}, fmt.Errorf("field %q: %s is already filled by the server, so server_set adds nothing", name, why)
		}
	}

	if auto && typ != "string" {
		return Field{}, fmt.Errorf("field %q: auto is only valid on string fields (got %q)", name, typ)
	}

	if unique && typ == "json" {
		return Field{}, fmt.Errorf("field %q: a json column cannot be unique", name)
	}

	return Field{
		Name:           name,
		Type:           typ,
		Required:       required,
		Unique:         unique,
		Auto:           auto,
		AutoPrefix:     autoPrefix,
		Encrypted:      encrypted,
		Sensitive:      sensitive,
		ServerSet:      serverSet,
		ShowWhen:       showWhen,
		DefaultCountry: defaultCountry,
		Max:            ratingMax,
	}, nil
}

// isFieldModifier reports a word parseFieldInput reads as a modifier.
func isFieldModifier(s string) bool {
	if _, ok := cutPrefixFold(strings.TrimSpace(s), "when="); ok {
		return true
	}
	switch strings.ToLower(s) {
	case "unique", "required", "optional", "auto", "encrypted", "sensitive":
		return true
	}
	return false
}

// parseFieldOptions turns "draft=Draft|sent=Sent|paid=Paid" into options. A bare
// value ("draft") is kept as the value with a humanized label ("Draft").
func parseFieldOptions(s string) ([]FieldOption, error) {
	var out []FieldOption
	seen := map[string]bool{}
	for _, pair := range strings.Split(s, "|") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		value, label := pair, ""
		if i := strings.Index(pair, "="); i >= 0 {
			value = strings.TrimSpace(pair[:i])
			label = strings.TrimSpace(pair[i+1:])
		}
		if value == "" {
			return nil, fmt.Errorf("empty option value in %q", s)
		}
		if seen[value] {
			return nil, fmt.Errorf("duplicate option value %q", value)
		}
		seen[value] = true
		if label == "" {
			label = humanizeLabel(value)
		}
		out = append(out, FieldOption{Value: value, Label: label})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no options parsed from %q", s)
	}
	return out, nil
}

// vectorMaxDimension is pgvector's ceiling for a vector column. An hnsw or
// ivfflat index stops at 2000, which is a different limit and a warning rather
// than a refusal: a wider column still stores and still searches.
const vectorMaxDimension = 16000

func isValidType(t string) bool {
	for _, valid := range ValidFieldTypes() {
		if t == valid {
			return true
		}
	}
	return false
}

// splitFieldParts splits a field definition on colons, BUT keeps anything
// inside square brackets as a single token. Needed because file/files
// types use brackets to scope accept-lists:
//
//	"attachments:files:[pdf,doc,image]" → ["attachments", "files", "[pdf,doc,image]"]
//
// Without bracket awareness the third part would just be "[pdf" and the
// rest of the accept-list would split into invalid parts.
func splitFieldParts(input string) []string {
	var out []string
	var buf strings.Builder
	depth := 0
	for _, r := range input {
		switch r {
		case '[':
			depth++
			buf.WriteRune(r)
		case ']':
			if depth > 0 {
				depth--
			}
			buf.WriteRune(r)
		case ':':
			if depth == 0 {
				out = append(out, buf.String())
				buf.Reset()
			} else {
				buf.WriteRune(r)
			}
		default:
			buf.WriteRune(r)
		}
	}
	out = append(out, buf.String())
	return out
}

// validFileAccepts is the set of accept-aliases recognised by the file
// CLI syntax. These are HIGH-LEVEL aliases — the scaffolded API
// translates them to concrete MIME types at request time.
var validFileAccepts = map[string]bool{
	"image":   true,
	"video":   true,
	"audio":   true,
	"pdf":     true,
	"doc":     true,
	"excel":   true,
	"csv":     true,
	"zip":     true,
	"archive": true,
	"all":     true,
}

// fileAcceptSynonyms are spellings that mean one of the aliases above.
//
// "document" is the natural guess for the alias spelled "doc", and
// file[document] was refused with a list that contains "doc": a correct error
// about a distinction with nothing behind it (grit#318). Normalised to the
// canonical alias here, so nothing downstream learns a second spelling.
var fileAcceptSynonyms = map[string]string{
	"document":    "doc",
	"documents":   "doc",
	"word":        "doc",
	"spreadsheet": "excel",
	"xls":         "excel",
	"xlsx":        "excel",
	"images":      "image",
	"picture":     "image",
	"photo":       "image",
}

// parseFileAccepts parses the accept-list of a file/files field type.
// Accepts a bare alias ("image", "all", ...) or a bracketed list
// ("[pdf,doc,image]"). Returns the normalised lowercase aliases.
func parseFileAccepts(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("file accept-list cannot be empty")
	}
	// Strip outer brackets if present.
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if canonical, ok := fileAcceptSynonyms[p]; ok {
			p = canonical
		}
		if !validFileAccepts[p] {
			valids := []string{"image", "video", "audio", "pdf", "doc", "excel", "csv", "zip", "archive", "all"}
			return nil, fmt.Errorf("invalid file accept alias %q (valid: %s)", p, strings.Join(valids, ", "))
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("file accept-list cannot be empty")
	}
	return out, nil
}

// EnsureOwnerField adds the --owned-by relation when the fields do not already
// declare it, reporting whether it added one.
//
// --owned-by user without user:belongs_to:User in the fields is asking for one
// fact twice, with a spelling mistake silently producing an unscoped resource.
//
// Here rather than in cmd/grit, where it was until v3.505.3, because a
// definition assembled anywhere else is a different definition: a test that
// wanted the real shape had to copy these six lines, and a copy of the thing
// under test is not a test of it (grit#207).
func (d *ResourceDefinition) EnsureOwnerField() bool {
	if d.OwnedBy == "" || d.OwnerField() != nil {
		return false
	}
	d.Fields = append(d.Fields, Field{
		Name:         d.OwnedBy,
		Type:         "belongs_to",
		RelatedModel: "User",
	})
	return true
}
