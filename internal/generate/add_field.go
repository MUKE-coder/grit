package generate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// addFieldSupported lists the field types `grit g field` can add to an existing
// resource without rewriting imports or relationship wiring. Relationship, file,
// slug, and JSON-array types are intentionally excluded — those change imports,
// join tables, or migrations, so regenerating the resource is the safe path.
var addFieldSupported = map[FieldType]bool{
	FieldString: true, FieldText: true, FieldRichtext: true,
	FieldInt: true, FieldUint: true, FieldFloat: true,
	FieldBool: true, FieldToggle: true, FieldSelect: true,
	FieldDate: true, FieldDatetime: true,
	// The formatted types are a column plus a struct tag, so they add in place
	// like the plain ones. json is the exception: it needs gorm.io/datatypes
	// imported into the model and the handler.
	FieldEmail: true, FieldURL: true, FieldDomain: true, FieldTel: true,
	FieldCountry: true, FieldColor: true, FieldPercent: true, FieldRating: true,
	FieldTime: true,
}

// AddField adds a single field to an already-generated resource, in place: it
// injects the column into the Go model, the create/update Zod schemas, the
// TypeScript interface, and the admin resource's form fields and table columns.
// The database column itself is added by GORM on the next `grit migrate` (the
// model is the source of truth), so no migration file is written.
func AddField(resourceName, spec string) error {
	// Unvalidated: a when= here names a column the model already has, which is
	// not in this spec. Checked against the union below, once the existing
	// fields have been read.
	def, err := ParseFieldsUnvalidated(resourceName, spec)
	if err != nil {
		return err
	}
	if len(def.Fields) == 0 {
		return fmt.Errorf("no field parsed from %q", spec)
	}
	f := def.Fields[len(def.Fields)-1]

	if !addFieldSupported[FieldType(f.Type)] {
		return fmt.Errorf("grit g field can't add a %q field yet: regenerate the resource "+
			"for relationship, file, slug, or array fields", f.Type)
	}

	// DefinitionFromModel confirms the resource exists and gives us the project
	// layout (single-binary vs monorepo, Next vs TanStack admin).
	existing, err := DefinitionFromModel(resourceName)
	if err != nil {
		return fmt.Errorf("resource %q not found (generate it first): %w", resourceName, err)
	}
	// A field the model already has.
	//
	// Every injection below is idempotent only for a byte-identical line, so
	// adding a field twice with any difference at all, a changed option list, a
	// different type, appended a SECOND struct field of that name and left a
	// project that does not compile: "State redeclared". The command said
	// "Field added to Part." and exited 0.
	//
	// Found by writing the verified flow for the field-types page, which is the
	// argument for those flows: the second invocation was a typo in the flow
	// file, and the typo was the bug report.
	//
	// Refused rather than replaced. Replacing means deciding what to do with
	// the data already in the column, and that is a migration, not a generator
	// run.
	if had := existingField(existing.Fields, f.Name); had != "" {
		return fmt.Errorf("%s already has a field called %s. Change its type or its options "+
			"in internal/models/%s.go and the schema, type and admin resource beside it, or "+
			"remove the resource and generate it again",
			names0(existing), had, strings.ToLower(toSnakeCase(resourceName)))
	}
	if err := ValidateConditions(append(append([]Field{}, existing.Fields...), f)); err != nil {
		return err
	}
	g, err := NewGenerator(existing)
	if err != nil {
		return err
	}
	names := BuildNames(existing)

	// The checks the new column's format tag names, before the model refers
	// to them.
	if err := g.ensureFieldTypeSupport([]Field{f}); err != nil {
		return err
	}

	if err := g.injectModelField(names, f); err != nil {
		return err
	}
	if err := g.ensureModelImport(names, f); err != nil {
		return err
	}
	// Both edits to the model are done. The injected line carries one space
	// between its name, its type and its tag, where the struct around it is
	// aligned in columns, so without this every `grit generate field` left the
	// project failing `gofmt -l` on a file it had just written. Before the
	// shape is recorded below, so what doctor compares against is the file as
	// it will stay.
	formatGoFile(filepath.Join(g.APIRoot(), "internal", "models", names.Snake+".go"))

	// The model is now what it is going to be, and everything below is
	// generated out of it. Recorded so `grit doctor` does not report the
	// resource as drifted from a model this command has just brought it in
	// line with: a check that fires on the state its own fix produces is
	// worse than no check.
	modelPath := filepath.Join(g.APIRoot(), "internal", "models", names.Snake+".go")
	manifest.DerivedFrom(modelPath, ModelShape(modelPath))
	defer manifest.DerivedFromNothing()

	if err := g.injectFrontendField(names, f); err != nil {
		return err
	}
	// The API last, and not optional. Generated handlers copy request fields
	// into the model one by one, so a column the handler never heard of is
	// shown in the admin, sent by it, and dropped by the API without a word.
	if err := g.injectHandlerField(names, f); err != nil {
		return err
	}
	g.injectImportField(names, f)
	g.injectServiceSort(names, f)
	// The fixtures. Last, and not fatal: by here the column is in the model,
	// the API and the admin, and a factory that could not be edited is worth
	// a line of output rather than an error that makes the command look like
	// it did nothing.
	if err := g.injectFactoryField(names, f); err != nil {
		fmt.Printf("  • the test factory was not updated: %v\n", err)
	}

	// The screens no marker injection reaches (grit#87). The desktop list goes
	// through the same code path grit sync uses, and the Expo form is rebuilt
	// when nobody has edited it. Reported either way: a field that is in the
	// API and absent from a screen is the thing somebody needs to be told.
	reportFieldScreens(names, g.updateFieldScreens(names, f))

	// The portal descriptor, last, because it is rebuilt from the model
	// rather than injected into.
	//
	// Every descriptor says at the top of itself that a column added with
	// grit generate field turns up here without an edit. It did not: the file
	// was written by generate resource and never touched again, so a customer
	// screen built against it went on rendering yesterday's fields. A
	// generated file whose own comment is wrong about it is worse than no
	// file, because the comment is why somebody trusted it.
	if err := g.refreshPortalDescriptor(names, f); err != nil {
		fmt.Printf("  - the portal descriptor was not updated: %v\n", err)
	}
	return nil
}

// injectAfterAnchor inserts code on the line after the first line equal (trimmed)
// to anchor. Unlike a marker, the anchor is an existing structural line — the
// opening of a struct, schema, or interface — so this works on projects generated
// before the command existed.
func injectAfterAnchor(filePath, anchor, code string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", filePath, err)
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != anchor {
			continue
		}
		// Idempotent within this block rather than within the file. An
		// optional field emits the same line into the create schema and the
		// update schema, and a whole-file check saw the first one and skipped
		// the second, so the update schema silently never got the field.
		if blockHas(lines[i+1:], strings.TrimRight(code, "\n")) {
			return nil
		}
		out := append([]string{}, lines[:i+1]...)
		out = append(out, strings.TrimRight(code, "\n"))
		out = append(out, lines[i+1:]...)
		if err := os.WriteFile(filePath, []byte(strings.Join(out, "\n")), 0644); err != nil {
			return err
		}
		// The manifest has to hear about it, or the file reads as
		// hand-edited from here on and grit upgrade stops maintaining it.
		manifest.Refresh(filePath)
		return nil
	}
	return fmt.Errorf("%w: %q not found in %s", errNoAnchor, anchor, filePath)
}

// blockHas reports whether the anchor's own block already holds this line. The
// block ends at the line that closes it, so the search never runs on into the
// next declaration.
func blockHas(after []string, code string) bool {
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	needle := norm(code)
	if needle == "" {
		return false
	}
	for _, line := range after {
		switch strings.TrimSpace(line) {
		case "});", "}", "})":
			return false
		}
		if norm(line) == needle {
			return true
		}
	}
	return false
}

// errNoAnchor means the file has none of the shapes this injection knows. It
// is a warning rather than a failure: the field is already in the model, and
// the command prints what to add by hand.
var errNoAnchor = errors.New("no anchor")

// injectAfterAnyAnchor tries each anchor in turn.
//
// Built-in resources do not all follow the generated shape: the User schema
// has RegisterSchema where a generated resource has CreateUserSchema, so
// grit generate field User added the Go column and then failed on the shared
// schema, leaving the two halves disagreeing. Found adding a field to User
// while building the blueprints site.
func injectAfterAnyAnchor(filePath string, anchors []string, code string) error {
	for _, anchor := range anchors {
		err := injectAfterAnchor(filePath, anchor, code)
		if err == nil {
			return nil
		}
		// A file that cannot be read is a failure, not a shape we do not know:
		// only a missing anchor is worth trying the next one for.
		if !errors.Is(err, errNoAnchor) {
			return err
		}
	}
	return fmt.Errorf("%w: tried %s in %s", errNoAnchor, strings.Join(anchors, ", "), filePath)
}

// injectFrontendField adds the field to the Zod schema, the TypeScript type and
// the admin resource, for a project that has them.
//
// An --api project has no packages/shared and no apps/admin. generate resource
// has always checked before writing there; this did not, so on an API-only
// project the command failed on the first missing file, after the model had
// already been changed: the field was reported as added, the column existed after
// the next migrate, and the schema, type and admin form were silently absent.
// adminResourceFiles lists where a resource's admin definition can live: both
// layouts, both frontends. Missing paths are skipped, so listing all four is
// cheaper than detecting which one this project uses.
func (g *Generator) adminResourceFiles(names Names) []string {
	return []string{
		filepath.Join(g.AdminRoot(), "resources", names.PluralKebab, names.PluralKebab+".ts"),
		filepath.Join(g.AdminRoot(), "resources", names.PluralKebab+".ts"),
		filepath.Join(g.AdminRoot(), "src", "resources", names.PluralKebab, names.PluralKebab+".ts"),
		filepath.Join(g.AdminRoot(), "src", "resources", names.PluralKebab+".ts"),
	}
}

// adminResourceFile returns the first admin definition this resource has.
func (g *Generator) adminResourceFile(names Names) (string, bool) {
	for _, path := range g.adminResourceFiles(names) {
		if fileExists(path) {
			return path, true
		}
	}
	return "", false
}

func (g *Generator) injectFrontendField(names Names, f Field) error {
	if dirExists(g.SharedRoot()) {
		// A file that has none of the shapes we know is reported and skipped:
		// the column is already in the model, and stopping here would leave
		// the resource half-generated with no way to finish it.
		if err := g.injectZodField(names, f); err != nil {
			if !errors.Is(err, errNoAnchor) {
				return err
			}
			fmt.Printf("  • Add this to the schema by hand: %s: %s\n", toSnakeCase(f.Name), f.ZodType())
		}
		if err := g.injectTSField(names, f); err != nil {
			if !errors.Is(err, errNoAnchor) {
				return err
			}
			fmt.Printf("  • Add this to the type by hand: %s: %s\n", toSnakeCase(f.Name), f.TSType())
		}
	}
	// Only when this resource actually has an admin definition. An --api project
	// that has run grit upgrade has an apps/admin directory without one, and a
	// resource generated for the API alone never had one: in both cases there is
	// nothing to inject, which is not the same as a failure.
	if _, found := g.adminResourceFile(names); found {
		if err := g.injectAdminField(names, f); err != nil {
			if !errors.Is(err, errNoAnchor) {
				return err
			}
			fmt.Printf("  • the admin page for %s has no field markers, so add the form field and column there by hand\n", names.PluralKebab)
		}
	}
	return nil
}

func (g *Generator) injectModelField(names Names, f Field) error {
	path := filepath.Join(g.APIRoot(), "internal", "models", names.Snake+".go")
	goName := toPascalCase(f.Name)
	tags := fmt.Sprintf(`json:"%s"`, toSnakeCase(f.Name))
	if gt := f.GORMTag(); gt != "" {
		tags = fmt.Sprintf(`gorm:"%s" %s`, gt, tags)
	}
	// The same rule the struct builder uses: a conditional field carries its
	// requirement as requiredif, which is evaluated against the row, and never
	// as binding:"required", which is evaluated against nothing.
	if f.ShowWhen != nil {
		if f.Required {
			tags += fmt.Sprintf(` requiredif:"%s=%s"`, toSnakeCase(f.ShowWhen.Field), f.ShowWhen.Value)
		}
	} else if f.Required && f.GoType() == "string" {
		tags += ` binding:"required"`
	} else if f.Required && !f.IsSlug() {
		// Required, and not a string, so gin cannot carry the rule:
		// binding:"required" rejects 0 and false, which are values these
		// columns legitimately hold, so the generator has always left it off.
		// That left the model saying nothing at all about a required int or a
		// required money column, and `grit sync` read the silence as optional
		// (grit#108). Declared here instead: a statement for whoever reads the
		// model, with none of binding's runtime behaviour.
		tags += ` required:"true"`
	}
	if FieldType(f.Type) == FieldRichtext && !f.Encrypted {
		tags += ` sanitize:"html"`
	}
	if enum := f.EnumTag(); enum != "" {
		tags += fmt.Sprintf(` enum:"%s"`, enum)
	}
	if format := f.FormatTag(); format != "" {
		tags += fmt.Sprintf(` format:"%s"`, format)
		if docs := f.DocsTag(); docs != "" {
			tags += fmt.Sprintf(` docs:"%s"`, docs)
		}
	}
	// See templates.go: the dimension internal/vectors reads. Both writers
	// emit it, and TestBothModelWritersEmitTheVectorTag reads both.
	if dim := f.VectorTag(); dim != "" {
		tags += fmt.Sprintf(` vector:"%s"`, dim)
	}
	// The same tag the struct builder writes. Without it the column would be
	// filterable, searchable, exported and returned, which is every promise
	// the modifier makes, broken silently because a second writer did not
	// know about it.
	if f.Sensitive {
		tags += ` sensitive:"true"`
	}
	// Likewise: `grit sync` reads this tag to decide what a form may ask for
	// and what the create and update schemas accept. Without it here, a column
	// added with server_set was marked server-set nowhere, so the modifier was
	// accepted and silently did nothing (grit#323).
	if f.ServerSet {
		tags += ` server:"true"`
	}
	line := fmt.Sprintf("\t%s %s `%s`", goName, f.GoType(), tags)
	if err := injectModelLine(path, names.Pascal, line); err != nil {
		return err
	}
	// Rebuilt from the file, not from f: the model may already have had one
	// sensitive column, and a method that named only the new one would start
	// returning the old one again.
	return ensureSensitiveMarshalJSON(path, names.Pascal)
}

func (g *Generator) injectZodField(names Names, f Field) error {
	path := filepath.Join(g.SharedRoot(), "schemas", names.Kebab+".ts")
	snake := toSnakeCase(f.Name)
	if module, name := f.SharedSchema(); module != "" {
		if err := ensureTSNamedImport(path, module, name); err != nil {
			return err
		}
	}
	// A column the server fills is returned and never accepted, so it goes in
	// the entity schema and in neither of the two the API validates a request
	// against. Putting it in those is what made the admin form ask for it
	// (grit#323).
	if f.ServerFilled() {
		return injectAfterAnyAnchor(path,
			[]string{fmt.Sprintf("export const %sSchema = z.object({", names.Pascal)},
			fmt.Sprintf("  %s: %s,", snake, f.ZodType()))
	}

	// A generated resource has Create<Name>Schema. The built-in User has
	// RegisterSchema instead, which is the same thing under another name.
	createAnchors := []string{fmt.Sprintf("export const Create%sSchema = z.object({", names.Pascal)}
	if names.Pascal == "User" {
		createAnchors = append(createAnchors, "export const RegisterSchema = z.object({")
	}
	if err := injectAfterAnyAnchor(path, createAnchors,
		fmt.Sprintf("  %s: %s,", snake, f.ZodType())); err != nil {
		return err
	}
	updateZod := f.ZodType()
	updateZod = OptionalForUpdate(updateZod)
	return injectAfterAnyAnchor(path,
		[]string{fmt.Sprintf("export const Update%sSchema = z.object({", names.Pascal)},
		fmt.Sprintf("  %s: %s,", snake, updateZod))
}

func (g *Generator) injectTSField(names Names, f Field) error {
	// A sensitive column is never in a response, so it is never in the
	// interface that describes one. The create and update schemas still get
	// it, from injectZodField, which is the pair that says what goes in.
	if f.Sensitive {
		return nil
	}
	path := filepath.Join(g.SharedRoot(), "types", names.Kebab+".ts")
	return injectAfterAnyAnchor(path,
		[]string{fmt.Sprintf("export interface %s {", names.Pascal)},
		fmt.Sprintf("  %s: %s;", toSnakeCase(f.Name), f.TSType()))
}

// injectAdminField adds the form field and table column at the resource
// definition's auto markers. The resource file lives at apps/admin/resources for
// the Next admin and apps/admin/src/resources for the TanStack admin — inject
// into whichever exists.
func (g *Generator) injectAdminField(names Names, f Field) error {
	candidates := g.adminResourceFiles(names)
	label := strings.Join(splitPascal(toPascalCase(f.Name)), " ")
	snake := toSnakeCase(f.Name)

	formParts := []string{
		fmt.Sprintf(`key: "%s"`, snake),
		fmt.Sprintf(`label: "%s"`, label),
		fmt.Sprintf(`type: "%s"`, f.FormFieldType()),
	}
	// Same rule as a field generated with its resource: a conditional field's
	// requirement is a predicate, not a flag, or the form refuses to submit
	// over an input nobody can see.
	if f.Required && f.ShowWhen == nil {
		formParts = append(formParts, "required: true")
	}
	if f.ShowWhen != nil {
		pred := fmt.Sprintf(`(v) => v.%s === %q`, toSnakeCase(f.ShowWhen.Field), f.ShowWhen.Value)
		formParts = append(formParts, "visibleWhen: "+pred)
		if f.Required {
			formParts = append(formParts, "requiredWhen: "+pred)
		}
	}
	if f.HasOptions() {
		formParts = append(formParts, "options: "+f.OptionsLiteral())
	}
	colParts := []string{fmt.Sprintf(`key: "%s"`, snake), fmt.Sprintf(`label: "%s"`, label)}
	switch FieldType(f.Type) {
	case FieldTel:
		if f.DefaultCountry != "" {
			formParts = append(formParts, fmt.Sprintf(`defaultCountry: %q`, f.DefaultCountry))
		}
	case FieldCountry:
		if f.DefaultCountry != "" {
			formParts = append(formParts, fmt.Sprintf(`defaultValue: %q`, f.DefaultCountry))
		}
	case FieldRating:
		formParts = append(formParts, fmt.Sprintf(`max: %d`, f.RatingMax()))
		colParts = append(colParts, fmt.Sprintf(`ratingMax: %d`, f.RatingMax()))
	}
	// A formatted column renders as its type: a mailto link, stars, a swatch.
	if f.IsFormatted() {
		colParts = append(colParts, fmt.Sprintf(`format: "%s"`, f.ColumnFormat()))
	}
	formLine := "      { " + strings.Join(formParts, ", ") + " },"
	colLine := "      { " + strings.Join(colParts, ", ") + " },"

	injected := false
	for _, path := range candidates {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		// A hand-written resource definition, and the built-in Users page, have
		// no auto markers. The field is already in the model, the schema and
		// the type by now, so this is reported and skipped rather than failing
		// the command halfway through.
		if !hasMarker(path, "// grit:fields:auto-end") {
			return fmt.Errorf("%w: %s has no field markers", errNoAnchor, filepath.Base(path))
		}
		// The mirror of the rule below: a column the server fills gets the
		// table column and not the form field, because an input whose value
		// the API discards is a save that reports success and changes nothing.
		if !f.ServerFilled() {
			if err := injectBefore(path, "// grit:fields:auto-end", formLine); err != nil {
				return err
			}
		}
		// The form keeps the field, because a value nobody can set is a
		// comment. The table does not: the API sends nothing, so the column
		// would be blanks, and a sortable one would reorder the table by a
		// value nobody can see.
		if !f.Sensitive {
			if err := injectBefore(path, "// grit:cols:auto-end", colLine); err != nil {
				return err
			}
		}
		injected = true
	}
	if !injected {
		return fmt.Errorf("admin resource definition for %s not found", names.PluralKebab)
	}
	return nil
}

// injectModelLine adds a field at the end of the declared ones.
//
// A generated model reads in two halves: the fields the resource was
// generated with, then the framework's own block, which starts at Version
// and runs through the timestamps to ArchivedAt. A new column belongs at the
// bottom of the first half, which is where somebody adding it by hand would
// put it.
//
// This used to inject straight after the struct opening, so a new field
// landed above ID: ahead of the primary key and every field the resource
// already had. It compiled, and it looked like a mistake.
//
// Falls back to the struct opening when there is no Version line, which is
// what a hand-written model may look like. Wrong place beats not added.
func injectModelLine(filePath, pascal, code string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", filePath, err)
	}
	content := string(data)
	if alreadyInjected(content, strings.TrimRight(code, "\n")) {
		return nil
	}

	lines := strings.Split(content, "\n")
	open := fmt.Sprintf("type %s struct {", pascal)
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == open {
			start = i
			break
		}
	}
	if start < 0 {
		return fmt.Errorf("struct %s not found in %s", pascal, filePath)
	}

	at := start + 1
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "}" {
			break
		}
		if strings.HasPrefix(trimmed, "Version ") || strings.HasPrefix(trimmed, "Version\t") {
			at = i
			break
		}
	}

	out := append([]string{}, lines[:at]...)
	out = append(out, strings.TrimRight(code, "\n"))
	out = append(out, lines[at:]...)
	if err := os.WriteFile(filePath, []byte(strings.Join(out, "\n")), 0644); err != nil {
		return err
	}
	manifest.Refresh(filePath)
	return nil
}

// hasMarker reports whether a file carries an injection marker, so a file
// without one can be reported rather than failed on.
func hasMarker(path, marker string) bool {
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), marker)
}

// existingField returns the model's spelling of a field it already has, or "".
//
// Case-insensitive on the column name, because a field arrives as state, State
// or STATE depending on how it was typed and the model has one of those.
func existingField(fields []Field, name string) string {
	want := strings.ToLower(toSnakeCase(name))
	for _, f := range fields {
		if strings.ToLower(toSnakeCase(f.Name)) == want {
			return f.Name
		}
	}
	return ""
}

// names0 is the resource's display name for a message.
func names0(def *ResourceDefinition) string {
	if def == nil {
		return "the resource"
	}
	return BuildNames(def).Pascal
}
