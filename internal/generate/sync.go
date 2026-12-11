package generate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
	"github.com/MUKE-coder/grit/v3/internal/scaffold"
)

// Sync parses Go model files and regenerates TypeScript types and Zod schemas.
func Sync() error {
	root, err := findProjectRoot()
	if err != nil {
		return err
	}

	// Resolved, not assumed. This was apps/api/internal/models, so on a
	// --single project, whose Go module is in api/, `grit sync` stopped at
	// "models directory not found" and did nothing at all. The scaffold's own
	// CLAUDE.md calls this command not optional.
	modelsDir := filepath.Join(apiRootFrom(root), "internal", "models")
	if !dirExists(modelsDir) {
		return fmt.Errorf("models directory not found at %s", modelsDir)
	}

	sharedRoot := sharedRootFrom(root)
	if !dirExists(sharedRoot) {
		return fmt.Errorf("shared package not found at %s: sync requires a monorepo project", sharedRoot)
	}

	fmt.Print("\n  Syncing Go types → TypeScript...\n\n")

	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		return fmt.Errorf("reading models directory: %w", err)
	}

	// Cleared when the model loop is done: sync writes a few things after it
	// that belong to no model, and the last one read would otherwise be
	// recorded as their source.
	defer manifest.DerivedFromNothing()

	var synced int
	var adminFieldsAdded int
	var desktopColumnsAdded int
	var mobileFormsRebuilt int
	var adminWarnings []string
	var uiDrift []clientUIDrift
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}

		filePath := filepath.Join(modelsDir, entry.Name())
		structs, err := parseGoStructs(filePath)
		if err != nil {
			fmt.Printf("  ⚠ Skipping %s: %v\n", entry.Name(), err)
			continue
		}

		// Everything written for this model is derived from this model, as it
		// is right now. Set per file rather than once, because the loop moves
		// between models and the last one set would otherwise be recorded
		// against all of them.
		manifest.DerivedFrom(filePath, ModelShape(filePath))

		for _, s := range structs {
			if skipSharedType(s.Name) {
				continue
			}

			// Write TypeScript type
			tsContent := buildTSType(s)
			tsPath := sharedTypePath(sharedRoot, s.Name)
			if err := writeFileWithDirs(tsPath, tsContent); err != nil {
				return fmt.Errorf("writing %s: %w", tsPath, err)
			}
			fmt.Printf("  ✓ %s\n", relFromRoot(root, tsPath))

			// Write Zod schema
			zodContent := buildZodSchema(s)
			zodPath := sharedSchemaPath(sharedRoot, s.Name)
			if err := writeFileWithDirs(zodPath, zodContent); err != nil {
				return fmt.Errorf("writing %s: %w", zodPath, err)
			}
			fmt.Printf("  ✓ %s\n", relFromRoot(root, zodPath))

			// v3.31.16: marker-based partial regen of the admin resource
			// file. Adds any new model fields to the auto-section of
			// columns + form; leaves customised entries alone.
			added, warnings, syncErr := SyncAdminResource(root, s)
			if syncErr != nil {
				fmt.Printf("  ⚠ admin auto-add for %s: %v\n", s.Name, syncErr)
			} else if added > 0 {
				pluralKebab := strings.ReplaceAll(Pluralize(toSnakeCase(s.Name)), "_", "-")
				// The definition sits in a folder of its own on a current
				// project and flat on an older one. SyncAdminResource just
				// resolved that to edit the file; resolve it again to name it,
				// rather than printing a path built from the slug that is
				// wrong in whichever layout the guess did not pick.
				def := scaffold.FindResourceDef(filepath.Join(adminRootFrom(root), "resources"), pluralKebab)
				fmt.Printf("  ✓ %s  (added %d field%s to columns + form)\n",
					relFromRoot(root, def), added, plural(added))
				adminFieldsAdded += added
			}
			adminWarnings = append(adminWarnings, warnings...)

			// The desktop screen can be brought up to date in place too,
			// now that its COLUMNS array is fenced the way the admin's is
			// (grit#87).
			deskAdded, deskWarnings, deskErr := SyncDesktopScreen(root, s)
			if deskErr != nil {
				fmt.Printf("  ⚠ desktop screen for %s: %v\n", s.Name, deskErr)
			} else if deskAdded > 0 {
				fmt.Printf("  ✓ apps/desktop: %d column%s added to the %s screen\n",
					deskAdded, plural(deskAdded), s.Name)
				desktopColumnsAdded += deskAdded
			}
			adminWarnings = append(adminWarnings, deskWarnings...)

			// The Expo form can be rebuilt, which is the other half of
			// grit#87: the form is the screen the report was about, and a
			// rebuild from the model is exact where an insert into three
			// separate places is three things to keep in step. Only when
			// nobody has edited it, which the manifest decides.
			if generatedResource(root, s.Name) {
				if def, defErr := definitionFromModelFileMode(
					apiRootFrom(root), s.Name, modelForRebuild); defErr == nil {
					updated, kept := syncMobileForm(root, def, MakeNames(s.Name))
					if updated != "" {
						fmt.Printf("  ✓ %s  (rebuilt from the model)\n", updated)
						mobileFormsRebuilt++
					}
					if kept != "" {
						adminWarnings = append(adminWarnings, "  ⚠ "+kept)
					}
				}
			}

			// The Expo list still cannot be, so say which fields it never
			// saw. After the desktop and form passes, so it does not name
			// a field one of them just added.
			uiDrift = append(uiDrift, findClientUIDrift(root, s)...)

			synced++
		}
	}

	if synced == 0 {
		fmt.Println("  No models found to sync (User is skipped).")
	} else {
		fmt.Printf("\n  ✅ Synced %d model(s) to TypeScript + Zod\n", synced)
		if adminFieldsAdded > 0 {
			fmt.Printf("  ✅ Auto-added %d field%s to admin resource files\n",
				adminFieldsAdded, plural(adminFieldsAdded))
		}
		if desktopColumnsAdded > 0 {
			fmt.Printf("  ✅ Auto-added %d column%s to desktop screens\n",
				desktopColumnsAdded, plural(desktopColumnsAdded))
		}
		if mobileFormsRebuilt > 0 {
			fmt.Printf("  ✅ Rebuilt %d Expo form%s from their models\n",
				mobileFormsRebuilt, plural(mobileFormsRebuilt))
		}
		for _, w := range adminWarnings {
			fmt.Println(w)
		}
		fmt.Println()
		printClientUIDrift(uiDrift)
	}

	// The models are done, so nothing after this comes out of one.
	//
	// The deferred clear below is not enough on its own: defer runs when this
	// function returns, and everything between here and there was recorded as
	// generated out of whichever model the loop read last. The error
	// catalogue below was the one that showed it.
	manifest.DerivedFromNothing()

	// The error catalogue, which is the other thing packages/shared holds that
	// is generated rather than written.
	//
	// Here because .grit/error-codes.yaml had nowhere to be applied from: the
	// only command that rewrote codes.go was grit upgrade, and nobody runs an
	// upgrade to add an error code (grit#208). The failure is returned rather
	// than warned about, because applying that file is the whole reason this
	// runs.
	written, err := scaffold.WriteErrorCodeFiles(root)
	if err != nil {
		return err
	}
	for _, line := range written {
		fmt.Println("  ✅ " + line)
	}

	// And the desktop app's compiled-in sync policy table, for the same
	// reason: the policies are declared in the API and the desktop engine has
	// to know them before it can reach the API (grit#214). Warned about rather
	// than returned: a project with no desktop app is the common case and a
	// failure here must not stop a type sync.
	if line, err := SyncDesktopPolicyBootstrap(root); err != nil {
		fmt.Printf("  ⚠ updating the desktop sync policies: %v\n", err)
	} else if line != "" {
		fmt.Println("  ✅ " + line)
	}
	fmt.Println()

	return nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// GoStruct represents a parsed Go struct.
type GoStruct struct {
	Name   string
	Fields []GoField
}

// GoField represents a parsed Go struct field.
type GoField struct {
	Name     string
	GoType   string
	JSONName string
	GORMTag  string
	// Format is the formatted field type the column was generated as (email,
	// tel:UG, rating:10, ...), read from its format tag. Empty for the rest.
	Format string
	// Enum is the pipe-separated values a choice column may hold, read from
	// its enum tag. Empty for every other column.
	Enum string

	// The rest of what the model already says about the column, which sync
	// used to ignore and then write a schema that contradicted (grit#108).
	//
	// Binding is the gin binding tag: "required" is the only part that
	// matters here. RequiredIf is the condition under which the column is
	// required, as "status=lost". Sanitize tells rich text from plain text,
	// which are the same Go type. Slug names the column a slug is derived
	// from, and Owner marks the owner column of an --owned-by resource:
	// both are filled by the server, and neither is otherwise distinguishable
	// from an ordinary string.
	Binding    string
	Required   bool
	RequiredIf string
	Sanitize   string
	Slug       string
	Owner      bool
	ServerSet  bool

	// Sensitive is the column saying it may be written and never read back,
	// from its sensitive tag. The create and update schemas keep it; the row
	// type and the entity schema drop it, because the API does not send it.
	Sensitive bool

	// Omitempty is whether the json tag carries omitempty, which is the
	// column saying the key may be absent rather than null. extractTag drops
	// everything after the comma, so this is read separately.
	Omitempty bool
}

// ServerFilled reports a column whose value the server decides, read from the
// model rather than from a definition: a slug's source column, the owner of an
// --owned-by row, or a server:"true" tag.
//
// The Field twin of this lives in field.go. Both exist because the generator
// works from a definition and sync works from the parsed model, and the two
// have to agree about which columns a form may ask for (grit#323).
func (f GoField) ServerFilled() bool { return f.ServerSet || f.Owner || f.Slug != "" }

// parseGoStructs parses all struct declarations from a Go file.
// ParseGoStructs is the public entry point — needed by the
// internal/expose package which scaffolds web pages from a Go model.
func ParseGoStructs(filePath string) ([]GoStruct, error) {
	return parseGoStructs(filePath)
}

func parseGoStructs(filePath string) ([]GoStruct, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", filePath, err)
	}

	var structs []GoStruct

	for _, decl := range node.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.TYPE {
			continue
		}

		for _, spec := range genDecl.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}

			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				continue
			}

			s := GoStruct{Name: typeSpec.Name.Name}

			for _, field := range structType.Fields.List {
				if len(field.Names) == 0 {
					continue // embedded field
				}

				goField := GoField{
					Name:   field.Names[0].Name,
					GoType: typeToString(field.Type),
				}

				// Parse struct tags
				if field.Tag != nil {
					tag := field.Tag.Value
					tag = strings.Trim(tag, "`")

					goField.JSONName = extractTag(tag, "json")
					goField.Omitempty = jsonOmitempty(tag)
					goField.GORMTag = extractTag(tag, "gorm")
					goField.Format = extractTag(tag, "format")
					goField.Enum = extractTag(tag, "enum")
					goField.Binding = extractTag(tag, "binding")
					goField.Required = extractTag(tag, "required") == "true"
					goField.RequiredIf = extractTag(tag, "requiredif")
					goField.Sanitize = extractTag(tag, "sanitize")
					goField.Slug = extractTag(tag, "slug")
					goField.Owner = extractTag(tag, "owner") == "true"
					goField.ServerSet = extractTag(tag, "server") == "true"
					goField.Sensitive = extractTag(tag, "sensitive") == "true"
				}

				// Skip fields with json:"-"
				if goField.JSONName == "-" {
					continue
				}

				// Default JSON name to snake_case of Go name
				if goField.JSONName == "" {
					goField.JSONName = toSnakeCase(goField.Name)
				}

				s.Fields = append(s.Fields, goField)
			}

			structs = append(structs, s)
		}
	}

	return structs, nil
}

func typeToString(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + typeToString(t.X)
	case *ast.SelectorExpr:
		return typeToString(t.X) + "." + t.Sel.Name
	case *ast.ArrayType:
		return "[]" + typeToString(t.Elt)
	case *ast.IndexExpr:
		return typeToString(t.X) + "[" + typeToString(t.Index) + "]"
	default:
		return "interface{}"
	}
}

// jsonOmitempty reports whether the json tag asks for the key to be left out
// when the value is empty, which is the column saying the key may be absent
// rather than null. extractTag cannot answer this: it drops everything after
// the first comma, which is where the option lives.
func jsonOmitempty(tag string) bool {
	value := strings.Trim(extractRawTag(tag, "json"), " ")
	parts := strings.Split(value, ",")
	for _, part := range parts[1:] {
		if strings.TrimSpace(part) == "omitempty" {
			return true
		}
	}
	return false
}

// extractRawTag is extractTag without the truncation at the first comma.
func extractRawTag(tag, key string) string {
	search := key + `:"`
	idx := strings.Index(tag, search)
	if idx == -1 {
		return ""
	}
	rest := tag[idx+len(search):]
	end := strings.Index(rest, `"`)
	if end == -1 {
		return ""
	}
	return rest[:end]
}

func extractTag(tag, key string) string {
	search := key + `:"`
	idx := strings.Index(tag, search)
	if idx == -1 {
		return ""
	}
	rest := tag[idx+len(search):]
	end := strings.Index(rest, `"`)
	if end == -1 {
		return ""
	}
	value := rest[:end]
	// json:"name,omitempty" → just "name"
	if comma := strings.Index(value, ","); comma != -1 {
		value = value[:comma]
	}
	return value
}

// buildTSType writes a model's TypeScript interface.
//
// The same fix buildZodSchema had, for the same reason, a release later. That
// one stopped deciding and handed the column to Field.ZodType(); this one went
// on calling goTypeToTS, which knows the builtins and nothing else, so sync
// wrote unknown where the generator had written Money and FileRef, string
// where it had written a union of the enum's values, and unknown | null for
// every association. Sync is the documented step after generating, so the
// weaker file is the one a project kept.
//
// It is now the only writer of this file. `grit generate resource` reads the
// model it has just written and calls this, rather than building an interface
// from the definition. The definition knows the fields somebody asked for; the
// model is what the API serialises, and those are not the same list. version,
// archived_at and a --tree resource's path, depth, position and children are on
// every model and were on no generated type, so a request returned six fields
// the TypeScript said did not exist.

func buildTSType(s GoStruct) string {
	imports := map[string]string{}
	var fields strings.Builder

	for _, f := range s.Fields {
		if model := associationModel(f, s); model != "" {
			// A self-reference needs no import: the interface is in this very
			// file, and importing it is TS2440, which fails the whole
			// workspace rather than one file.
			if model != s.Name {
				imports[model] = "./" + strings.ReplaceAll(toSnakeCase(model), "_", "-")
			}
			tsType := model
			if strings.HasPrefix(f.GoType, "[]") {
				tsType += "[]"
			}
			// Always optional: an association is in the response when the
			// query preloaded it and absent when it did not.
			fields.WriteString(fmt.Sprintf("  %s?: %s;\n", f.JSONName, tsType))
			continue
		}

		if f.Sensitive {
			// Never in a response, so never in the interface that describes
			// one. Leaving it in made `item.recovery_phrase` compile and
			// then be undefined at runtime, which is the drift this file
			// exists to prevent.
			continue
		}

		tsType := tsTypeOf(f, s)
		if strings.Contains(tsType, "FileRef") {
			imports["FileRef"] = "../schemas/file-ref"
		}
		if strings.Contains(tsType, "Money") {
			imports["Money"] = "./money"
		}
		// omitempty means the key is absent rather than null, which is a
		// different thing to read in TypeScript.
		optional := ""
		if f.Omitempty {
			optional = "?"
		}
		fields.WriteString(fmt.Sprintf("  %s%s: %s;\n", f.JSONName, optional, tsType))
	}

	head := ""
	if len(imports) > 0 {
		// A map, so a model named by both a belongs_to and a many_to_many is
		// imported once. Written twice it was TS2300, duplicate identifier,
		// and `grit generate resource Article author_id:belongs_to:Author
		// tags:many_to_many:Author` produced a project that would not
		// typecheck.
		names := make([]string, 0, len(imports))
		for name := range imports {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			head += fmt.Sprintf("import type { %s } from %q;\n", name, imports[name])
		}
		head += "\n"
	}

	return head + fmt.Sprintf("export interface %s {\n%s}\n", s.Name, fields.String())
}

// tsTypeOf is a column's TypeScript type, decided by the same reconstruction
// the Zod schema uses: the field the column was generated from, rendered by
// Field.TSType(). Falls back to the plain Go mapping for a column the model
// says nothing useful about.
func tsTypeOf(f GoField, s GoStruct) string {
	field, ok := inferField(f, s.Fields)
	if !ok {
		return goTypeToTS(f.GoType)
	}
	tsType := field.TSType()
	// The column decides whether it can be null, and a pointer is how it says
	// so. Both directions, because Field.TSType() answers for the field type
	// in general: a datetime is nullable as a resource field, declared
	// *jsontime.DateTime, while the created_at every model carries is a plain
	// time.Time that marshals to a string and never to null.
	//
	// Without the first half an optional foreign key read as string, and a
	// tree's root row has no parent. Without the second, every model's
	// created_at claimed it could be null.
	pointer := strings.HasPrefix(f.GoType, "*")
	switch {
	case pointer && !strings.Contains(tsType, "null"):
		tsType += " | null"
	case !pointer && strings.HasSuffix(tsType, " | null"):
		tsType = strings.TrimSuffix(tsType, " | null")
	}
	return tsType
}

// associationModel is the model a field holds a record or records of, or "" if
// the field is a column rather than an association.
func associationModel(f GoField, s GoStruct) string {
	if !isAssociation(f, s.Fields) {
		return ""
	}
	base := strings.TrimPrefix(strings.TrimPrefix(f.GoType, "[]"), "*")
	// A tagged association can still name something that is not a model in
	// this package, and a type we cannot import is worse than no property.
	if base == "" || strings.Contains(base, ".") || base[0] < 'A' || base[0] > 'Z' {
		return ""
	}
	return base
}

// buildZodSchema writes a model's create, update and entity schemas.
//
// It decides nothing about a field. inferField reconstructs the resource field
// the column was generated from and Field.ZodType() renders it, which is the
// same call the generator makes, so the file sync writes says what the file the
// generator wrote said. See sync_infer.go for why that matters.
func buildZodSchema(s GoStruct) string {
	var createFields strings.Builder
	var updateFields strings.Builder
	var refinements []conditionalRequired
	var shaped []Field
	createKeys := map[string]bool{}

	for _, f := range s.Fields {
		// Skip auto-generated fields
		if isAutoField(f.JSONName) {
			continue
		}
		// An association is not a field. Including it put `contact:
		// z.unknown()` beside `contact_id` in the schema, which validates
		// nothing and invites a form to send the whole related record back.
		if isAssociation(f, s.Fields) {
			continue
		}
		// Filled by the server. A slug is derived from another column by a
		// hook, and the owner of an --owned-by row is the signed-in user,
		// whatever the body said. Asking a create form for either is asking
		// for a value that will be discarded, and the form cannot be
		// submitted without inventing one.
		if f.ServerFilled() {
			continue
		}

		field, zodType, ok := syncZod(f, s)
		if ok {
			shaped = append(shaped, field)

			// "Required while it is shown" is a predicate, not a flag.
			// Marking it required in the object rejects every row the
			// condition does not hold for.
			if field.ShowWhen != nil && field.Required {
				refinements = append(refinements, conditionalRequired{
					Field: f.JSONName,
					On:    toSnakeCase(field.ShowWhen.Field),
					Value: field.ShowWhen.Value,
				})
				if !strings.Contains(zodType, ".optional()") {
					zodType += ".optional()"
				}
			}
		}

		// The JSON tag's own name, not camelCase.
		//
		// The API decodes with ShouldBindJSON against `json:"contact_id"`, so
		// a payload keyed contactId is a payload the API ignores: the field
		// arrives empty and the error names a field the form did fill in.
		// The generator always wrote snake_case here and sync rewrote the
		// same file in camelCase, so whichever ran last decided whether the
		// app worked (grit#102).
		key := f.JSONName
		if key == "" {
			key = toSnakeCase(f.Name)
		}

		createKeys[key] = true
		createFields.WriteString(fmt.Sprintf("  %s: %s,\n", key, zodType))

		updateZod := OptionalForUpdate(zodType)
		updateFields.WriteString(fmt.Sprintf("  %s: %s,\n", key, updateZod))
	}

	// A refinement reads a sibling, so it can only be emitted for a field the
	// schema has. See refinementsFor.
	kept, dropped := refinementsFor(refinements, createKeys)
	warnDroppedRefinements(s.Name, dropped)

	// The entity schema is emitted alongside the create and update pair.
	//
	// Not decoration: the scaffold's own packages/shared/schemas/index.ts
	// re-exports <Name>Schema for every resource it ships. Writing this file
	// without one left the barrel importing a member that no longer existed,
	// which is a TS2305 inside @repo/shared, which fails the type-check of the
	// admin AND the web app. The reported symptom was that sync broke the
	// login page, and nothing in the project imported the missing schema at
	// all: the stale re-export was the entire fault.
	//
	// It is also the useful one. Create and update describe what goes in;
	// this describes what comes back, id and timestamps included, which is
	// what you validate an API response against. A slug and an owner column
	// belong here for the same reason: the server fills them, and then sends
	// them.
	var entityFields strings.Builder
	for _, f := range s.Fields {
		if f.Sensitive {
			// The create and update schemas above still have it. This one
			// validates a response, and the response does not carry it.
			continue
		}
		// Keyed by the JSON tag, like the create and update pair above and
		// like everything the API actually sends. This one was camelCase too,
		// and it is the schema you validate a response against, so it
		// rejected every response the API had just produced.
		key := f.JSONName
		if key == "" {
			key = toSnakeCase(f.Name)
		}
		// An association appears in a response, so unlike create and update
		// it belongs here. It is another resource's shape, though, and this
		// builder has no way to reach for it, so it stays permissive rather
		// than pretending to validate.
		zodType := fieldZod(f)
		switch {
		case isAssociation(f, s.Fields):
			zodType = "z.unknown().optional()"
		case isAutoField(f.JSONName):
			// id, the timestamps, archived_at and the version, from their Go
			// types alone. These are the framework's columns and the API
			// always sends them: inferring a resource field from one would
			// make id optional and created_at nullable, which is a response
			// this API does not produce.
			//
			// Their PRESENCE still follows the same rule as everything else,
			// though. archived_at is a *time.Time with omitempty, so the
			// interface says `archived_at?: string | null` and this said
			// `z.string().nullable()`, required. One of the two columns the
			// row type and the row schema disagreed about (grit#145).
			zodType = responseZod(zodType, f, s)
		default:
			if field, zod, ok := syncZod(f, s); ok {
				shaped = append(shaped, field)
				zodType = responseZod(zod, f, s)
			}
		}
		entityFields.WriteString(fmt.Sprintf("  %s: %s,\n", key, zodType))
	}

	return fmt.Sprintf(`%s

export const %sSchema = z.object({
%s});

export const Create%sSchema = z.object({
%s})%s;

export const Update%sSchema = z.object({
%s});

export type %s = z.infer<typeof %sSchema>;
export type Create%sInput = z.infer<typeof Create%sSchema>;
export type Update%sInput = z.infer<typeof Update%sSchema>;
`, zodSchemaImports(shaped),
		s.Name, entityFields.String(),
		s.Name, createFields.String(), zodRefinements(kept),
		s.Name, updateFields.String(),
		s.Name, s.Name, s.Name, s.Name, s.Name, s.Name)
}

// syncZod renders one column, by reconstructing the resource field it was
// generated from and asking the generator's own emitter.
//
// Two rules live here rather than in Field.ZodType, because the generator
// applies them at its call site too: a self-reference has to accept the empty
// string, since that is how "this is a root" is spelled, and a belongs_to never
// takes .optional() from ZodType, so an optional relationship says so itself.
//
// ok is false when the Go type says nothing a resource field can be inferred
// from, and the caller keeps the plain type mapping.
// OptionalForUpdate makes a validator accept an absent key.
//
// The update schema exists so a PATCH can send only what changed, which means
// every key in it is optional. This used to skip anything already carrying
// .nullable(), which reads as "that one can be empty already" and is wrong:
// .nullable() allows null, not absent. An optional date was therefore a key
// every partial update had to send, which is the opposite of what the schema
// is for (grit#114).
//
// One function because the rule was written out at three call sites, and three
// copies of a rule is three chances for it to stop being the same rule.
// responseZod turns a create-shaped validator into a response-shaped one.
//
// The entity schema describes what the API SENDS, and it was being built from
// the create shape, which carries .optional() for anything a create form may
// leave out. A create-time rule applied to a response: it made
// z.infer<typeof ProductSchema> disagree with the Product interface next door
// about whether `price` can be undefined, and both are exported as Product, so
// which answer you got depended on which module you imported (grit#145).
//
// One rule, buildTSType's, because the interface is the thing this has to
// agree with:
//
//   - optional ONLY when the JSON tag says omitempty, which is what makes a
//     key absent rather than null,
//   - nullable when the Go field is a pointer, which is what makes it null.
//
// The runtime checks are left alone. z.string().min(1) infers string exactly
// as z.string() does, so keeping them changes what a response is validated
// against and not what the type says.
func responseZod(zod string, f GoField, s GoStruct) string {
	// Whatever the create shape decided about presence is not this schema's
	// business, so it is removed before the response rules are applied.
	zod = strings.ReplaceAll(zod, ".optional()", "")

	ts := tsTypeOf(f, s)
	if strings.Contains(ts, "| null") && !strings.Contains(zod, ".nullable()") {
		zod += ".nullable()"
	}
	if f.Omitempty {
		zod += ".optional()"
	}
	return zod
}

func OptionalForUpdate(zod string) string {
	if strings.Contains(zod, ".optional()") {
		return zod
	}
	return zod + ".optional()"
}

func syncZod(f GoField, s GoStruct) (Field, string, bool) {
	field, ok := inferField(f, s.Fields)
	if !ok {
		return field, fieldZod(f), false
	}
	zod := field.ZodType()
	if FieldType(field.Type) == FieldBelongsTo {
		if selfReferencing(f, s) {
			zod += `.or(z.literal(""))`
		}
		if !field.Required {
			zod += ".nullable().optional()"
		}
	}
	return field, zod, true
}

func goTypeToTS(goType string) string {
	switch goType {
	case "string":
		return "string"
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64":
		return "number"
	case "bool":
		return "boolean"
	case "*time.Time":
		return "string | null"
	case "time.Time":
		return "string"
	case "gorm.DeletedAt":
		return "string | null"
	// The API's date wrappers marshal to a string. Without these they fell
	// through to unknown, so every date column in a generated type was
	// something the frontend had to cast before it could be read.
	case "jsontime.DateTime", "jsontime.Date":
		return "string"
	case "*jsontime.DateTime", "*jsontime.Date":
		return "string | null"
	// An embedding is a list of numbers to everyone but the database. Without
	// this it fell through to unknown, and `grit sync` would have rewritten
	// the type the generator had just written.
	case "vectors.Vector":
		return "number[]"
	default:
		if strings.Contains(goType, "JSONSlice[string]") {
			return "string[]"
		}
		if strings.HasPrefix(goType, "[]") {
			inner := goTypeToTS(goType[2:])
			return inner + "[]"
		}
		if strings.HasPrefix(goType, "*") {
			inner := goTypeToTS(goType[1:])
			return inner + " | null"
		}
		return "unknown"
	}
}

// fieldZod is a parsed field's Zod validator: its format's rule when it has a
// format tag, its Go type's otherwise. Self-contained, because sync writes
// schema files that import nothing but zod.
func fieldZod(f GoField) string {
	kind, param, _ := strings.Cut(f.Format, ":")
	switch FieldType(kind) {
	case FieldEmail:
		return `z.email().or(z.literal(""))`
	case FieldURL:
		return `z.url().regex(/^https?:\/\//i).or(z.literal(""))`
	case FieldDomain:
		return `z.string().regex(/^([a-z0-9-]+\.)+[a-z0-9-]{2,63}$/i).or(z.literal(""))`
	case FieldTel:
		return `z.string().regex(/^\+[1-9][0-9]{6,14}$/).or(z.literal(""))`
	case FieldCountry:
		return `z.string().regex(/^[A-Z]{2}$/).or(z.literal(""))`
	case FieldColor:
		return `z.string().regex(/^#[0-9a-f]{6}$/).or(z.literal(""))`
	case FieldTime:
		return `z.string().regex(/^([01][0-9]|2[0-3]):[0-5][0-9]$/).or(z.literal(""))`
	case FieldPercent:
		return "z.number().min(0).max(100)"
	case FieldRating:
		max := DefaultRatingMax
		if n, err := strconv.Atoi(param); err == nil && n > 0 {
			max = n
		}
		return fmt.Sprintf("z.number().int().min(0).max(%d)", max)
	case FieldJSON:
		return "z.unknown()"
	}
	return goTypeToZod(f.GoType, f.GORMTag)
}

func goTypeToZod(goType, gormTag string) string {
	switch goType {
	case "string":
		if strings.Contains(gormTag, "type:text") {
			return "z.string()"
		}
		return "z.string()"
	case "int", "int8", "int16", "int32", "int64":
		return "z.number().int()"
	case "uint", "uint8", "uint16", "uint32", "uint64":
		return "z.number().int().nonnegative()"
	case "float32", "float64":
		return "z.number()"
	case "bool":
		return "z.boolean()"
	case "*time.Time":
		return "z.string().nullable()"
	case "time.Time":
		return "z.string()"
	case "datatypes.Date", "*datatypes.Date":
		return "z.string()"
	// The API's own date and datetime wrappers. They marshal to a string, and
	// falling through to z.unknown() meant the schema validated nothing for
	// every date column a resource had.
	case "jsontime.DateTime", "jsontime.Date":
		return "z.string()"
	case "*jsontime.DateTime", "*jsontime.Date":
		return "z.string().nullable()"
	// An embedding. The column enforces the width, so the schema says only
	// what it is: a list of numbers.
	case "vectors.Vector":
		return "z.array(z.number())"
	default:
		if strings.Contains(goType, "JSONSlice[string]") {
			return "z.array(z.string()).optional()"
		}
		// A pointer is the column saying it may be NULL, which is how an
		// optional foreign key is written. Without this an optional
		// belongs_to came out as z.unknown(): the schema validated nothing,
		// so the one surface that should have caught a bad relationship id
		// accepted anything at all (grit#100).
		if strings.HasPrefix(goType, "*") {
			inner := goTypeToZod(strings.TrimPrefix(goType, "*"), gormTag)
			if inner == "z.unknown()" {
				return inner
			}
			return inner + ".nullable().optional()"
		}
		return "z.unknown()"
	}
}

func isAutoField(jsonName string) bool {
	auto := map[string]bool{
		"id":         true,
		"created_at": true,
		"updated_at": true,
		"deleted_at": true,
		// The framework's own archive bookkeeping, which sync was offering as
		// an editable date on every form (grit#101).
		"archived_at": true,
		// Optimistic locking. The row's version travels as an ETag and comes
		// back as If-Match, never in the body: the service drops it from
		// every write. Required on create, as sync had it, it asked a form
		// for a number nobody has and refused to submit without one
		// (grit#108).
		"version": true,
	}
	return auto[jsonName]
}

// skipSharedType reports a model that packages/shared does not get from sync.
//
// User has hand-written schemas: it carries the auth fields, and regenerating
// it from the struct would overwrite rules the struct does not express.
//
// Shared with sync --check rather than repeated there. The pair "which models,
// and where their files go" is exactly the kind that drifts, and a check
// looking at a different path from the writer would pass while comparing
// nothing.
func skipSharedType(model string) bool {
	return model == "User"
}

// sharedTypePath is where a model's TypeScript interface goes.
func sharedTypePath(sharedRoot, model string) string {
	return filepath.Join(sharedRoot, "types", sharedFileBase(model)+".ts")
}

// sharedSchemaPath is where a model's Zod schema goes.
func sharedSchemaPath(sharedRoot, model string) string {
	return filepath.Join(sharedRoot, "schemas", sharedFileBase(model)+".ts")
}

// sharedFileBase turns BlogPost into blog-post, which is the TypeScript file
// naming convention the rest of the project follows.
func sharedFileBase(model string) string {
	return strings.ReplaceAll(toSnakeCase(model), "_", "-")
}
