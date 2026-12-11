package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// SyncAdminResource walks one Go struct → its admin resource file and
// appends any model fields that aren't represented as columns or form
// fields yet.
//
// The strategy is intentionally conservative:
//   - Only INSERTS, never deletes. If you remove a field from the Go
//     model, the admin file keeps showing it (and your customisations).
//   - Only fires when a field's "key:" string isn't found anywhere in
//     the file — so an operator who hand-edited a row to change its
//     label or format never has their changes overwritten.
//   - Insertion happens inside the marker fences:
//     // grit:cols:auto-start ... // grit:cols:auto-end
//     // grit:fields:auto-start ... // grit:fields:auto-end
//     If those markers are absent (file was generated before v3.31.16),
//     this function gives up gracefully and the operator is told what
//     to add by hand. No silent corruption.
//
// Returns the number of fields added across columns + form, plus any
// human-readable warnings to surface in the CLI output.
func SyncAdminResource(root string, s GoStruct) (added int, warnings []string, err error) {
	plural := Pluralize(toSnakeCase(s.Name))
	kebab := strings.ReplaceAll(plural, "_", "-")
	resourcesRoot := filepath.Join(adminRootFrom(root), "resources")
	path := scaffold.FindResourceDef(resourcesRoot, kebab)
	if path == "" {
		// No definition in either layout. Not an error: the operator may have
		// a Go model with no admin resource behind it.
		return 0, nil, nil
	}

	data, statErr := os.ReadFile(path)
	if os.IsNotExist(statErr) {
		// No admin resource file for this model — operator either never
		// generated one or removed it. Either way: not our problem.
		return 0, nil, nil
	}
	if statErr != nil {
		return 0, nil, fmt.Errorf("reading %s: %w", path, statErr)
	}

	content := string(data)

	// The overlay migration runs first and independently of the fences below.
	// It has to: the resources that most need it are the hand-written ones that
	// never had fences at all.
	overlayCreated, overlayErr := ensureCustomOverlayFile(filepath.Dir(path), kebab, s.Name)
	if overlayErr != nil {
		return 0, nil, overlayErr
	}
	if overlayCreated {
		// Beside the definition, wherever that turned out to be, which is not
		// necessarily beside where this message used to claim it was.
		warnings = append(warnings, fmt.Sprintf(
			"  + %s created — custom tables, forms and cells go here",
			relFromRoot(root, filepath.Join(filepath.Dir(path), kebab+".custom.tsx")),
		))
	}

	if wired, changed := ensureCustomOverlayImport(content, kebab); changed {
		if err := os.WriteFile(path, []byte(wired), 0644); err != nil {
			return 0, warnings, fmt.Errorf("writing %s: %w", path, err)
		}
		manifest.Refresh(path)
		content = wired
	}

	// Markers came in at v3.31.16. Older files don't have them; fall
	// back to a warning so the operator knows the auto-add can't help
	// them on this resource without a small one-time edit.
	if !strings.Contains(content, "// grit:cols:auto-end") ||
		!strings.Contains(content, "// grit:fields:auto-end") {
		warnings = append(warnings, fmt.Sprintf(
			"  ⚠ %s: missing grit:cols:auto-end / grit:fields:auto-end markers — auto-add skipped.\n     Re-run `grit generate` to regenerate the resource file, or add the markers by hand to enable sync auto-add.",
			path,
		))
		return 0, warnings, nil
	}

	updated := content
	for _, f := range s.Fields {
		fieldKey := f.JSONName
		if fieldKey == "" {
			fieldKey = toSnakeCase(f.Name)
		}
		if isAutoField(fieldKey) || f.Name == "Version" || isAssociation(f, s.Fields) {
			continue
		}
		// An embedding, which the generator deliberately leaves out of both
		// the table and the form: 1536 numbers in a cell, and a text input
		// nobody can fill in. This is the other writer, so without the same
		// skip `grit sync` would add back what `grit generate` left out
		// (grit#191).
		if f.GoType == "vectors.Vector" {
			continue
		}

		// Skip if already referenced anywhere in the file — covers both
		// inside-the-markers and a customised version the operator moved
		// outside the fence.
		needle := fmt.Sprintf(`key: "%s"`, fieldKey)
		if strings.Contains(updated, needle) {
			continue
		}

		updated = insertBeforeMarker(updated, "// grit:cols:auto-end",
			buildAutoColumnLine(f, fieldKey))
		// A column the server fills gets the table column and NOT the form
		// field, which is the rule grit generate follows and the one this
		// writer did not: a slug, the owner of an --owned-by row, an auto
		// number, and anything carrying server:"true".
		//
		// Adding the input back is not cosmetic. The API refuses the value and
		// the admin still asks for it, so somebody fills it in, saves, sees no
		// error and believes the write happened. It was also the command the
		// docs tell you to run after changing a model that put it back
		// (grit#323).
		if !f.ServerFilled() {
			updated = insertBeforeMarker(updated, "// grit:fields:auto-end",
				buildAutoFormFieldLine(f, fieldKey))
		}
		added++
	}

	if added > 0 {
		if err := os.WriteFile(path, []byte(updated), 0644); err != nil {
			return added, warnings, fmt.Errorf("writing %s: %w", path, err)
		}
		// The overlay-import write above refreshes and this, the write that
		// matters, did not: the definition then read as hand-edited from the
		// first sync onwards, so grit upgrade stopped maintaining it and the
		// new drift check reported it as somebody else’s work.
		manifest.Refresh(path)
	}
	return added, warnings, nil
}

// isAssociation reports whether a parsed field is a GORM association rather
// than a column of its own.
//
// Sync read them as missing fields and appended a free-text input for each: a
// resource with five belongs_to got five duplicate text boxes beside the
// relationship-selects the generator had already written correctly, and a
// duplicate column beside the one that renders the related record's label
// (grit#101). The generated form was wrong the moment it was generated,
// because generate and sync disagreed about what a field is.
func isAssociation(f GoField, all []GoField) bool {
	// What the generator writes, and what a hand-written association usually
	// carries: the tag naming the key.
	if strings.Contains(f.GORMTag, "foreignKey:") || strings.Contains(f.GORMTag, "many2many:") {
		return true
	}
	// GORM also infers by convention, so a model edited by hand may carry no
	// tag at all. A bare capitalised type with no package qualifier is a model
	// in this package; time.Time, gorm.DeletedAt and datatypes.JSON are not,
	// and neither is any builtin.
	base := strings.TrimPrefix(strings.TrimPrefix(f.GoType, "[]"), "*")
	if base == "" || strings.Contains(base, ".") || base[0] < 'A' || base[0] > 'Z' {
		return false
	}
	// A slice of models is a has-many, which has no foreign key on this side.
	if strings.HasPrefix(f.GoType, "[]") {
		return true
	}
	// And a belongs_to is the struct standing beside its own key column.
	for _, other := range all {
		if other.Name == f.Name+"ID" {
			return true
		}
	}
	return false
}

// ensureCustomOverlayImport adds the overlay import and threads it into the
// defineResource call, for resource files generated before overlays existed.
//
// Both edits are guarded, and the function is a no-op when either is already
// present — running grit sync twice must not produce two imports or a
// defineResource with the overlay passed twice.
func ensureCustomOverlayImport(content, kebab string) (string, bool) {
	importLine := fmt.Sprintf("import custom from \"./%s.custom\";", kebab)
	if strings.Contains(content, importLine) {
		return content, false
	}

	// Anchor on the defineResource import, which every resource file has.
	const anchor = "import { defineResource } from \"@/lib/resource\";"
	idx := strings.Index(content, anchor)
	if idx < 0 {
		return content, false // unrecognisable file — leave it alone
	}
	insertAt := idx + len(anchor)
	content = content[:insertAt] + "\n" + importLine + content[insertAt:]

	// Pass it to defineResource. The generated files close with "});" on its
	// own line at column zero; anything else has been hand-restructured and is
	// safer left as it is.
	if strings.Contains(content, "\n});\n") {
		content = strings.Replace(content, "\n});\n", "\n}, custom);\n", 1)
	}
	return content, true
}

// ensureCustomOverlayFile creates resources/<kebab>.custom.tsx when it is
// absent, and never touches it when it is there. Reports whether it created one.
func ensureCustomOverlayFile(dir, kebab, pascal string) (bool, error) {
	path := filepath.Join(dir, kebab+".custom.tsx")
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, fmt.Errorf("checking %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(scaffold.AdminResourceCustomStub(pascal, pascal)), 0644); err != nil {
		return false, fmt.Errorf("writing %s: %w", path, err)
	}
	return true, nil
}

// insertBeforeMarker injects a new line above the given marker comment,
// preserving the marker's indentation so the result stays neatly
// aligned.
func insertBeforeMarker(content, marker, line string) string {
	idx := strings.Index(content, marker)
	if idx < 0 {
		return content // marker missing — caller already warned
	}
	// Walk back to the start of the marker's line to pick up its indent.
	lineStart := strings.LastIndex(content[:idx], "\n") + 1
	indent := content[lineStart:idx]
	insert := indent + line + "\n"
	return content[:lineStart] + insert + content[lineStart:]
}

// buildAutoColumnLine emits a sensible default { key, label, ... } column
// entry for a Go field. Best-effort — operators are expected to refine
// later (badges, formats, custom cells), but the field at least shows up
// without further action.
func buildAutoColumnLine(f GoField, key string) string {
	label := humanLabel(f.Name)
	parts := []string{
		fmt.Sprintf(`key: "%s"`, key),
		fmt.Sprintf(`label: "%s"`, label),
	}

	// A formatted field says what it is; nothing to guess.
	if ff, ok := fieldFromFormatTag(f.JSONName, f.Format); ok {
		parts = append(parts, fmt.Sprintf(`format: "%s"`, ff.ColumnFormat()))
		if FieldType(ff.Type) == FieldRating {
			parts = append(parts, fmt.Sprintf(`ratingMax: %d`, ff.RatingMax()))
		}
		if ff.IsSortable() {
			parts = append(parts, `sortable: true`)
		}
		return "{ " + strings.Join(parts, ", ") + " },"
	}

	switch guessFormat(f) {
	case "boolean":
		parts = append(parts, `format: "boolean"`)
		if labels := booleanLabelsFor(f.JSONName); labels != "" {
			parts = append(parts, labels)
		}
	case "currency":
		parts = append(parts, `format: "currency", currencyPrefix: "$"`)
	case "date":
		parts = append(parts, `format: "date"`)
	case "relative":
		parts = append(parts, `format: "relative"`)
	case "image":
		parts = append(parts, `format: "image"`)
	case "email":
		parts = append(parts, `format: "email"`)
	}

	if isSortable(f) {
		parts = append(parts, `sortable: true`)
	}
	if isSearchable(f) {
		parts = append(parts, `searchable: true`)
	}

	return "{ " + strings.Join(parts, ", ") + " },"
}

// buildAutoFormFieldLine emits a sensible default { key, label, type } form
// entry. Operators tighten the validation/help text later.
func buildAutoFormFieldLine(f GoField, key string) string {
	label := humanLabel(f.Name)
	formType := guessFormFieldType(f)
	ff, formatted := fieldFromFormatTag(f.JSONName, f.Format)
	if formatted {
		formType = ff.FormFieldType()
	}
	parts := []string{
		fmt.Sprintf(`key: "%s"`, key),
		fmt.Sprintf(`label: "%s"`, label),
		fmt.Sprintf(`type: "%s"`, formType),
	}
	if formatted {
		switch FieldType(ff.Type) {
		case FieldTel:
			if ff.DefaultCountry != "" {
				parts = append(parts, fmt.Sprintf(`defaultCountry: %q`, ff.DefaultCountry))
			}
		case FieldRating:
			parts = append(parts, fmt.Sprintf(`max: %d`, ff.RatingMax()))
		}
		return "{ " + strings.Join(parts, ", ") + " },"
	}
	// v3.31.38: numberKind hints the comma-formatting NumberField at
	// the Go-side domain. Only set when the Go type is numeric.
	switch f.GoType {
	case "int", "int32", "int64":
		parts = append(parts, `numberKind: "int"`)
	case "uint", "uint32", "uint64":
		parts = append(parts, `numberKind: "uint"`)
	case "float32", "float64":
		parts = append(parts, `numberKind: "float"`)
	}
	return "{ " + strings.Join(parts, ", ") + " },"
}

// humanLabel turns "PhoneNumber" or "phone_number" into "Phone number".
func humanLabel(name string) string {
	// Convert to space-separated words, capitalize first letter only.
	words := splitPascal(toPascalCase(name))
	if len(words) == 0 {
		return name
	}
	words[0] = strings.ToUpper(words[0][:1]) + strings.ToLower(words[0][1:])
	for i := 1; i < len(words); i++ {
		words[i] = strings.ToLower(words[i])
	}
	return strings.Join(words, " ")
}

// guessFormat reads the field's Go type + name to suggest a column
// format. Conservative — defaults to "text" when nothing matches.
func guessFormat(f GoField) string {
	name := strings.ToLower(f.Name)

	if f.GoType == "bool" {
		return "boolean"
	}
	if strings.Contains(f.GoType, "time.Time") {
		// CreatedAt-shaped names get "relative"; everything else "date".
		if strings.HasSuffix(name, "_at") || name == "createdat" || name == "updatedat" {
			return "relative"
		}
		return "date"
	}
	if f.GoType == "float64" || f.GoType == "float32" {
		if isMoneyField(name) {
			return "currency"
		}
	}
	if f.GoType == "string" && isURLField(name) {
		// URL-named strings are often image URLs in practice.
		switch name {
		case "avatar", "photo", "image", "thumbnail", "logo", "cover", "icon", "banner":
			return "image"
		}
	}
	if name == "email" {
		return "email"
	}
	return ""
}

// guessFormFieldType picks an admin form input type from the Go type.
func guessFormFieldType(f GoField) string {
	name := strings.ToLower(f.Name)
	switch {
	case f.GoType == "bool":
		return "toggle"
	case f.GoType == "int" || f.GoType == "uint" || f.GoType == "float64" || f.GoType == "float32":
		return "number"
	case strings.Contains(f.GoType, "time.Time"):
		if strings.HasSuffix(name, "_at") {
			return "datetime"
		}
		return "date"
	case isLongTextField(name):
		return "textarea"
	default:
		return "text"
	}
}

// isSortable mirrors Field.IsSortable() but for the parser's GoField type.
func isSortable(f GoField) bool {
	switch f.GoType {
	case "string", "int", "uint", "float64", "float32":
		return true
	}
	if strings.Contains(f.GoType, "time.Time") {
		return true
	}
	return false
}

// isSearchable mirrors Field.IsSearchable() for GoField.
func isSearchable(f GoField) bool {
	return f.GoType == "string"
}

// booleanLabelsFor is the pair of words a boolean column shows, for the
// handful of column names where Yes and No are not the words anybody uses.
//
// Yes/No stays the default because it is the only pair that is never wrong: a
// contact's "starred" column saying Inactive is worse than one saying No. But
// a column called "active" saying Yes is a small, constant friction on the
// page people open most, and the fix is three names.
//
// Deliberately short, and deliberately not clever. Guessing from the shape of
// a name is how a check once skipped every two-word resource, so this matches
// whole names only: a field called "active_subscription" gets Yes/No, which is
// correct, rather than Active/Inactive, which would be a sentence fragment.
func booleanLabelsFor(jsonName string) string {
	switch jsonName {
	case "active", "is_active", "enabled", "is_enabled":
		return `booleanLabels: { true: "Active", false: "Inactive" }`
	case "published", "is_published":
		return `booleanLabels: { true: "Published", false: "Draft" }`
	case "archived", "is_archived":
		return `booleanLabels: { true: "Archived", false: "Live" }`
	}
	return ""
}
