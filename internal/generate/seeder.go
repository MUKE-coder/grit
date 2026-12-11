package generate

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// SeederOptions controls how a resource seeder is generated.
type SeederOptions struct {
	Faker bool // use gofakeit to generate many records instead of one static example
	Count int  // number of faker records (default 10)
}

// WriteSeeder generates internal/database/<plural>_seeder.go for the resource
// and registers its Seed<Plural> call in seed.go. Called by the generator
// (via --seed/--faker) and by the standalone "grit generate seeder" command.
func (g *Generator) WriteSeeder(opts SeederOptions) error {
	names := MakeNames(g.Definition.Name)
	content := g.seederContent(names, opts)
	path := filepath.Join(g.APIRoot(), "internal", "database", names.PluralKebab+"_seeder.go")
	if err := writeFileWithDirs(path, content); err != nil {
		return fmt.Errorf("writing seeder: %w", err)
	}
	if err := g.injectSeederCall(names); err != nil {
		return fmt.Errorf("registering seeder: %w", err)
	}
	// The real path, not a hardcoded apps/api. In a single-architecture
	// project the Go module is api/, so this line named a file that does not
	// exist and sent whoever read it to the wrong directory.
	shown := path
	if rel, err := filepath.Rel(g.Root, path); err == nil {
		shown = rel
	}
	fmt.Printf("  ✓ %s\n", filepath.ToSlash(shown))
	return nil
}

// injectSeederCall adds a Seed<Plural> call to seed.go's Seed() at the
// grit:seeders marker. Idempotent (injectBefore skips duplicates).
func (g *Generator) injectSeederCall(names Names) error {
	seedPath := filepath.Join(g.APIRoot(), "internal", "database", "seed.go")
	if !fileExists(seedPath) {
		return nil
	}
	call := "\tif err := Seed" + names.PluralPascal + "(db); err != nil {\n" +
		"\t\treturn fmt.Errorf(\"seeding " + names.Plural + ": %w\", err)\n" +
		"\t}\n"
	return injectBefore(seedPath, "// grit:seeders", call)
}

func (g *Generator) seederContent(names Names, opts SeederOptions) string {
	count := opts.Count
	if count <= 0 {
		count = 10
	}
	mode := "static"
	if opts.Faker {
		mode = "faker"
	}
	fieldLines, relPreamble, needsTime, needsFiles, needsStrings, needsMoney, needsJSONTime, needsDatatypesSlice := g.seederFieldLines(mode)
	if relPreamble != "" {
		relPreamble = "\t// Link each row to an existing parent (loaded once).\n" + relPreamble + "\n"
	}

	// Assemble imports — only what the record actually references.
	var imports strings.Builder
	// fmt is needed by the "no parent rows exist yet" guard, which only appears
	// when the resource has a belongs_to. Keyed off the preamble rather than a
	// separate flag, because that guard is the only thing in a seeder that uses
	// it and an unused import will not compile.
	if relPreamble != "" || strings.Contains(fieldLines, "fmt.") {
		imports.WriteString("\t\"fmt\"\n")
	}
	// The faker seeder logs through SeedTopUp; only the static one logs itself.
	if !opts.Faker {
		imports.WriteString("\t\"log\"\n")
	}
	if needsStrings {
		imports.WriteString("\t\"strings\"\n")
	}
	if needsTime {
		imports.WriteString("\t\"time\"\n")
	}
	imports.WriteString("\n")
	// The formatted fields' samples, and datatypes for a static json example.
	needsFieldTypes, needsPhone, needsDatatypes := false, false, false
	needsDatatypes = needsDatatypes || needsDatatypesSlice
	for _, f := range g.Definition.Fields {
		switch {
		case f.IsTel():
			needsPhone = needsPhone || opts.Faker
		case FieldType(f.Type) == FieldJSON && !opts.Faker:
			needsDatatypes = true
		case f.IsFormatted():
			needsFieldTypes = needsFieldTypes || opts.Faker
		}
	}
	if opts.Faker {
		imports.WriteString("\t\"github.com/brianvoe/gofakeit/v7\"\n")
	}
	if needsFieldTypes {
		imports.WriteString("\t\"" + g.Module + "/internal/fieldtypes\"\n")
	}
	imports.WriteString("\t\"" + g.Module + "/internal/models\"\n")
	if needsFiles {
		imports.WriteString("\t\"" + g.Module + "/internal/files\"\n")
	}
	if needsPhone {
		imports.WriteString("\t\"" + g.Module + "/internal/phone\"\n")
	}
	if needsMoney {
		imports.WriteString("\t\"" + g.Module + "/internal/money\"\n")
	}
	if needsJSONTime {
		imports.WriteString("\t\"" + g.Module + "/internal/jsontime\"\n")
	}
	if needsDatatypes {
		imports.WriteString("\t\"gorm.io/datatypes\"\n")
	}
	imports.WriteString("\t\"gorm.io/gorm\"\n")

	lower := strings.ToLower(names.Lower)
	header := "package database\n\nimport (\n" + imports.String() + ")\n\n"

	if opts.Faker {
		// The row function builds row i. It converts i to int once, and only when a
		// field uses it: an unused variable does not compile.
		rowIndex := ""
		if seederUsesRowIndex.MatchString(fieldLines) {
			rowIndex = "\t\t\ti := int(n)\n"
		}
		target := fmt.Sprintf("%d", count)
		return header +
			"// Seed" + names.PluralPascal + " tops " + names.Plural + " up to " + target + " fake rows. It is what\n" +
			"// \"grit seed\" runs; \"grit seed " + names.Pascal + " --count N\" runs Seed" + names.PluralPascal + "To with any\n" +
			"// other target.\n" +
			"func Seed" + names.PluralPascal + "(db *gorm.DB) error {\n" +
			"\treturn Seed" + names.PluralPascal + "To(db, " + target + ")\n" +
			"}\n\n" +
			"func init() {\n" +
			"\tRegisterSeeder(\"" + names.Pascal + "\", Seed" + names.PluralPascal + "To, \"" + names.Plural + "\", \"" + names.PluralSnake + "\")\n" +
			"}\n\n" +
			"// Seed" + names.PluralPascal + "To tops " + names.Plural + " up to target rows. It counts what is there and\n" +
			"// inserts only the rest, in batches, so running it twice does nothing the second\n" +
			"// time and a run that stopped partway resumes where it stopped. Row i is the\n" +
			"// row's number in the table, which keeps a unique column unique however many\n" +
			"// rows are asked for. Swap the gofakeit calls for your own values.\n" +
			"func Seed" + names.PluralPascal + "To(db *gorm.DB, target int64) error {\n" +
			relPreamble +
			"\treturn SeedTopUp(db, \"" + names.Plural + "\", SeedPlan[models." + names.Pascal + "]{\n" +
			"\t\tTarget: target,\n" +
			"\t\tMake: func(n int64) models." + names.Pascal + " {\n" +
			rowIndex +
			"\t\t\treturn models." + names.Pascal + "{\n" +
			indentSeederLines(fieldLines) +
			"\t\t\t}\n" +
			"\t\t},\n" +
			"\t})\n" +
			"}\n"
	}

	return header +
		"// Seed" + names.PluralPascal + " inserts sample " + names.Plural + ".\n" +
		"// Edit the values below or add more entries to the slice. Run with\n" +
		"// \"grit seed\" (or on migrate). Pass --faker to grit to generate many\n" +
		"// rows with gofakeit instead.\n" +
		"func Seed" + names.PluralPascal + "(db *gorm.DB) error {\n" +
		"\tvar count int64\n" +
		"\tdb.Model(&models." + names.Pascal + "{}).Count(&count)\n" +
		"\tif count > 0 {\n" +
		"\t\tlog.Println(\"" + names.PluralPascal + " already seeded, skipping...\")\n" +
		"\t\treturn nil\n" +
		"\t}\n\n" +
		relPreamble +
		"\trecords := []models." + names.Pascal + "{\n" +
		"\t\t{\n" +
		fieldLines +
		"\t\t},\n" +
		"\t}\n\n" +
		"\tfor _, r := range records {\n" +
		"\t\tif err := db.Create(&r).Error; err != nil {\n" +
		"\t\t\tlog.Printf(\"Warning: failed to seed " + lower + ": %v\", err)\n" +
		"\t\t}\n" +
		"\t}\n" +
		"\tlog.Printf(\"Seeded %d " + lower + "(s)\", len(records))\n" +
		"\treturn nil\n" +
		"}\n"
}

// DefinitionFromModel reconstructs a minimal ResourceDefinition by parsing an
// already-generated Go model. Used by the standalone "grit generate seeder"
// command (which doesn't get --fields). It locates the project the same way
// the generator does, so it works across every architecture.
func DefinitionFromModel(name string) (*ResourceDefinition, error) {
	root, err := findProjectRoot()
	if err != nil {
		return nil, err
	}
	names := MakeNames(name)
	for _, apiRoot := range []string{filepath.Join(root, "apps", "api"), root} {
		if modelFileFor(apiRoot, names) != "" {
			return definitionFromModelFile(apiRoot, name)
		}
	}
	return nil, fmt.Errorf("no model found for %q: generate the resource first (looked in apps/api/internal/models and internal/models)", names.Pascal)
}

// modelFileFor returns the path of a resource's model file, or "".
//
// Snake first, because that is what every generator in this package writes:
// filepath.Join(..., "models", names.Snake+".go"). Looking it up as Lower
// instead, which this file did until v3.168.0, is identical for a one-word
// resource and wrong for every other one: OrderItem is written to
// order_item.go and was looked for in orderitem.go, so `grit generate field`
// and `grit generate seeder` reported a model that was plainly on disk as
// missing.
//
// Lower is kept as a fallback for a model somebody wrote by hand under the
// flat name, which costs one stat call and saves a confusing failure.
func modelFileFor(apiRoot string, names Names) string {
	for _, candidate := range []string{names.Snake, names.Lower} {
		path := filepath.Join(apiRoot, "internal", "models", candidate+".go")
		if fileExists(path) {
			return path
		}
	}
	return ""
}

// definitionFromModelFile parses a specific model file into a definition for
// a seeder. See definitionFromModelFileMode for the other reader of the same
// file, and for what the two differ about.
func definitionFromModelFile(apiRoot, name string) (*ResourceDefinition, error) {
	return definitionFromModelFileMode(apiRoot, name, modelForSeeder)
}

// definitionFromModelFileMode parses a model file into a definition, keeping
// or dropping the columns a seeder must not invent. See
// rebuild_from_model.go for why this is a parameter rather than a second
// function.
func definitionFromModelFileMode(apiRoot, name string, mode modelReadMode) (*ResourceDefinition, error) {
	names := MakeNames(name)
	modelPath := modelFileFor(apiRoot, names)
	if modelPath == "" {
		modelPath = filepath.Join(apiRoot, "internal", "models", names.Snake+".go")
	}
	structs, err := parseGoStructs(modelPath)
	if err != nil {
		return nil, fmt.Errorf("reading model for %s: %w (has the resource been generated?)", names.Pascal, err)
	}
	var target *GoStruct
	for i := range structs {
		if structs[i].Name == names.Pascal {
			target = &structs[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("model %s not found in %s", names.Pascal, modelPath)
	}

	// Columns the framework owns. None of them were declared by whoever
	// generated the resource, so none of them should turn up in a seeder for a
	// person to wonder about and then leave alone.
	//
	// archived_at is the one that bites: seeding it puts every row in the
	// archive, where the default list does not show them, and the seeder looks
	// like it worked. It is also *time.Time, so the generated file did not
	// compile, which is the only reason this was noticed.
	//
	// path, depth and position are the --tree columns. BeforeCreate computes
	// all three from the parent; a literal here describes a hierarchy that does
	// not exist.
	skip := map[string]bool{
		"id": true, "created_at": true, "updated_at": true,
		"deleted_at": true, "version": true,
		"archived_at": true,
		"path":        true,
		"depth":       true,
		"position":    true,
	}
	// A seeder must not invent a slug, which BeforeCreate computes, nor a
	// foreign key, which would point at a row that may not exist. A rebuild
	// has to keep both: a definition without them regenerates a model without
	// the columns.
	if mode == modelForSeeder {
		skip["slug"] = true
	}
	def := &ResourceDefinition{Name: names.Pascal}
	for _, gf := range target.Fields {
		jn := gf.JSONName
		if jn == "" || skip[jn] {
			continue // a column the framework owns, not one somebody declared
		}
		if strings.HasSuffix(jn, "_id") {
			if mode == modelForSeeder {
				continue // a FK we cannot safely seed
			}
			// A belongs_to, spelled from the column rather than from the
			// association field: <target>ID is the column, and the model's
			// own Preload field is skipped below as a relation.
			if related := belongsToTargetFor(gf, target); related != "" {
				def.Fields = append(def.Fields, Field{
					Name:         strings.TrimSuffix(jn, "_id"),
					Type:         string(FieldBelongsTo),
					RelatedModel: related,
					// Without this a required relationship rebuilds as
					// *string with default:null, which is a migration that
					// drops a NOT NULL nobody asked to drop.
					Required: columnIsRequired(gf),
					// And without this the server:"true" tag is dropped on
					// the way back from the model, so a rebuild or an Expo
					// form regenerated from it asked for the column again
					// (grit#323).
					ServerSet: gf.ServerSet,
				})
			}
			continue
		}
		if mode == modelForRebuild {
			// The association field, not a column: `Client *Client` is what
			// Preload fills, and its column is the client_id handled above.
			// A seeder skipped these because goTypeToFieldType had no answer
			// for them, which is the same silence a rebuild must not keep.
			if isAssociationField(gf) {
				continue
			}
			f, rerr := rebuildFieldFor(gf)
			if rerr != nil {
				return nil, rerr
			}
			// Read from the model's own tag, so a definition rebuilt from it
			// still knows the column is the server's to write (grit#323).
			f.ServerSet = gf.ServerSet
			def.Fields = append(def.Fields, f)
			continue
		}
		// A formatted field says what it is in its format tag, and has to be
		// seeded with values its rule accepts: a tel column filled with
		// gofakeit.Phone() is a seeder whose every insert is refused.
		if f, ok := fieldFromFormatTag(jn, gf.Format); ok {
			def.Fields = append(def.Fields, f)
			continue
		}
		// A choice column says what it may hold in its enum tag. Without
		// this the field falls through as a plain string and the seeder
		// fills it with words the form cannot offer.
		if f, ok := fieldFromEnumTag(jn, gf.Enum); ok {
			def.Fields = append(def.Fields, f)
			continue
		}
		ft := goTypeToFieldType(gf.GoType)
		if ft == "" {
			continue // relation / unknown type — user wires it up
		}
		// A nullable time is left NULL rather than seeded.
		//
		// Narrow on purpose. The value branch emits time.Now(), which does not
		// assign to a *time.Time, so the generated file would not compile. The
		// other pointer this hits is *files.FileRef, which seeds correctly as
		// &files.FileRef{...} and is worth keeping: a category with no image is
		// a duller demo than one with.
		if strings.HasPrefix(gf.GoType, "*") && ft == string(FieldDatetime) {
			continue
		}
		def.Fields = append(def.Fields, Field{Name: jn, Type: ft})
	}
	return def, nil
}

// fieldFromEnumTag rebuilds a choice field from its model's enum tag.
//
// The type is select rather than radio or check, because the three are the
// same column and the seeder only cares that the value comes from the list.
func fieldFromEnumTag(jsonName, enum string) (Field, bool) {
	enum = strings.TrimSpace(enum)
	if enum == "" {
		return Field{}, false
	}
	var options []FieldOption
	for _, value := range strings.Split(enum, "|") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		options = append(options, FieldOption{Value: value, Label: humanizeLabel(value)})
	}
	if len(options) == 0 {
		return Field{}, false
	}
	return Field{Name: jsonName, Type: string(FieldSelect), Options: options}, true
}

// fieldFromFormatTag rebuilds a formatted field from its model's format tag:
// "tel:UG" is a tel field reading local numbers in Uganda, "rating:10" ten
// stars.
func fieldFromFormatTag(name, format string) (Field, bool) {
	if format == "" {
		return Field{}, false
	}
	kind, param, _ := strings.Cut(format, ":")
	f := Field{Name: name, Type: kind}
	if !f.IsFormatted() {
		return Field{}, false
	}
	switch FieldType(kind) {
	case FieldTel:
		f.DefaultCountry = param
	case FieldRating:
		if n, err := strconv.Atoi(param); err == nil {
			f.Max = n
		}
	}
	return f, true
}

func goTypeToFieldType(t string) string {
	switch strings.TrimPrefix(t, "*") {
	case "string":
		return "string"
	case "int", "int64", "int32":
		return "int"
	case "uint", "uint64", "uint32":
		return "uint"
	case "float64", "float32":
		return "float"
	case "bool":
		return "bool"
	case "time.Time":
		return "datetime"
	case "files.FileRef":
		return "file"
	case "files.FileRefs":
		return "files"
	default:
		return ""
	}
}

// moneyColumnNames are the words that make a whole number a price rather than a
// count. A quantity of 1 to 100 is fine; a price of 1 to 100 is not a price.
var moneyColumnNames = []string{
	"price", "amount", "cost", "total", "subtotal", "fee", "salary", "wage",
	"balance", "budget", "revenue", "deposit", "charge",
}

// isMoneyColumn reports whether a whole-number column holds money.
func isMoneyColumn(lower string) bool {
	for _, needle := range moneyColumnNames {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// peopleResourceNames are the resources whose rows are people, where a name
// column wants a person's name.
//
// Read off the resource rather than the column, because "name" says nothing on
// its own: it is a person on Customer and a thing on Product, and the seeder
// only ever has the one resource in front of it. The list is short and it is
// meant to be: when it is wrong the seeder produces a plausible name of the
// other kind, which a developer fixes in one line, and the alternative is
// guessing from a column that carries no such information at all.
var peopleResourceNames = map[string]bool{
	"user": true, "customer": true, "client": true, "member": true,
	"employee": true, "staff": true, "person": true, "contact": true,
	"author": true, "student": true, "teacher": true, "patient": true,
	"doctor": true, "driver": true, "guest": true, "attendee": true,
	"subscriber": true, "lead": true, "applicant": true, "tenant": true,
	"owner": true, "agent": true, "speaker": true, "instructor": true,
}

// seedsPeople reports whether this resource's rows are people.
func (g *Generator) seedsPeople() bool {
	return peopleResourceNames[strings.ToLower(toSnakeCase(g.Definition.Name))]
}

// seederFieldLines returns the "GoField: value," lines for one record, a
// preamble that resolves belongs_to relations (loads the related ids so each
// row links to a real parent), and whether the time/files packages are needed.
// Slug (auto), m2m and string-array fields are skipped — the user wires those
// up by hand.
func (g *Generator) seederFieldLines(mode string) (lines, preamble string, needsTime, needsFiles, needsStrings, needsMoney, needsJSONTime, needsDatatypesSlice bool) {
	var b, pre strings.Builder
	seenRel := map[string]bool{}
	for _, f := range g.Definition.Fields {
		if f.IsSlug() || f.IsManyToMany() || f.IsStringArray() {
			continue
		}
		// belongs_to: link to a real existing parent. We load the parent ids
		// once (Pluck) and pick one per row — random for faker, the first for
		// the static example. If none exist yet the FK is left empty.
		if f.IsBelongsTo() {
			rel := MakeNames(f.RelatedModelName())
			fkGo := toPascalCase(f.FKColumnName())
			idsVar := lowerCamel(rel.Lower) + "IDs"

			// A self-reference is left unset, so every seeded row is a root.
			//
			// Picking a random parent out of the table currently being seeded
			// builds a hierarchy nobody asked for, and can pick a row that ends
			// up being its own ancestor. Roots are the honest default: arrange
			// them by dragging in the admin, which is what the tree view is for.
			if rel.Pascal == toPascalCase(g.Definition.Name) {
				continue
			}

			if !seenRel[idsVar] {
				pre.WriteString("\tvar " + idsVar + " []string\n")
				pre.WriteString("\tdb.Model(&models." + rel.Pascal + "{}).Pluck(\"id\", &" + idsVar + ")\n")

				// A required foreign key with no parent rows to point at cannot
				// be seeded at all. Saying so beats writing "" and letting the
				// database answer with SQLSTATE 23503, which is what used to
				// happen and reads as a bug in Grit rather than a seed order
				// the project has not set up yet.
				pre.WriteString("\tif len(" + idsVar + ") == 0 {\n")
				pre.WriteString("\t\treturn fmt.Errorf(\"cannot seed " + g.Names().Lower +
					": no " + rel.Lower + " rows exist yet. Seed " + rel.Pascal +
					" first (generate it with --faker, or add rows in the admin), then run grit seed again\")\n")
				pre.WriteString("\t}\n")

				seenRel[idsVar] = true
			}
			if mode == "faker" {
				b.WriteString("\t\t\t" + fkGo + ": pickID(" + idsVar + "),\n")
			} else {
				b.WriteString("\t\t\t" + fkGo + ": firstID(" + idsVar + "),\n")
			}
			continue
		}
		goField := toPascalCase(f.Name)
		label := strings.Join(splitPascal(toPascalCase(f.Name)), " ")
		lower := strings.ToLower(f.Name)
		ft := FieldType(f.Type)
		faker := mode == "faker"
		var val string

		switch {
		case f.IsFile():
			needsFiles = true
			if faker {
				val = `&files.FileRef{URL: "https://picsum.photos/seed/" + gofakeit.UUID() + "/600/400", Name: "sample.jpg", MIME: "image/jpeg"}`
			} else {
				val = `&files.FileRef{URL: "https://picsum.photos/seed/` + toSnakeCase(f.Name) + `/600/400", Name: "sample.jpg", MIME: "image/jpeg"}`
			}
		case f.IsFiles():
			needsFiles = true
			if faker {
				val = `files.FileRefs{{URL: "https://picsum.photos/seed/" + gofakeit.UUID() + "/600/400", Name: "sample.jpg", MIME: "image/jpeg"}}`
			} else {
				val = `files.FileRefs{{URL: "https://picsum.photos/seed/` + toSnakeCase(f.Name) + `/600/400", Name: "sample.jpg", MIME: "image/jpeg"}}`
			}
		case ft == FieldInt:
			switch {
			case faker && isMoneyColumn(lower):
				val = "gofakeit.Number(1000, 500000)"
			case faker:
				val = "gofakeit.Number(1, 100)"
			default:
				val = "10"
			}
		case ft == FieldUint:
			switch {
			case faker && isMoneyColumn(lower):
				val = "uint(gofakeit.Number(1000, 500000))"
			case faker:
				val = "uint(gofakeit.Number(1, 100))"
			default:
				val = "10"
			}
		case ft == FieldFloat:
			if faker {
				val = "gofakeit.Price(1, 1000)"
			} else {
				val = "9.99"
			}
		// money.Money is two columns, an amount in minor units and a
		// currency. Falling through to the string default below wrote
		// Price: "Sample Price" into a struct field, and the project did
		// not compile.
		case ft == FieldMoney:
			needsMoney = true
			if faker {
				val = `money.New(int64(gofakeit.Number(500, 50000)), "USD")`
			} else {
				val = `money.New(1999, "USD")`
			}
		// A toggle is a bool with a different control on the form, so it
		// seeds the same way. Matching only FieldBool sent it to the string
		// default below.
		case ft == FieldBool || ft == FieldToggle:
			if faker {
				val = "gofakeit.Bool()"
			} else {
				val = "true"
			}
		// A date column is a *jsontime.Date and a datetime a
		// *jsontime.DateTime, not a time.Time: the admin sends
		// "2001-08-06" and "2001-08-06T14:30", and time.Time parses
		// neither. See internal/jsontime.
		case ft == FieldDate:
			needsJSONTime = true
			if faker {
				val = "&jsontime.Date{Time: gofakeit.Date()}"
			} else {
				needsTime = true
				val = "&jsontime.Date{Time: time.Now()}"
			}
		case ft == FieldDatetime:
			needsJSONTime = true
			if faker {
				val = "&jsontime.DateTime{Time: gofakeit.Date()}"
			} else {
				needsTime = true
				val = "&jsontime.DateTime{Time: time.Now()}"
			}
		// A choice field has to be seeded from its own choices. Falling through
		// to the string branch below put gofakeit.Word() in a status column, so
		// a freshly seeded app opened on rows reading "moreover" and "ouch" —
		// values the form's own dropdown cannot offer and the API's validation
		// would reject. Anything rendering a status badge then has to cope with
		// a value that is not in the union its own generated type declares.
		// A check field holds several of its own values, so it is a JSON
		// slice rather than a string. Falling through to the default wrote
		// a sentence into it.
		case ft == FieldCheck && len(f.Options) > 0:
			needsDatatypesSlice = true
			val = `datatypes.JSONSlice[string]{"` + f.Options[0].Value + `"}`
		case (ft == FieldSelect || ft == FieldRadio) && len(f.Options) > 0:
			values := make([]string, 0, len(f.Options))
			for _, o := range f.Options {
				values = append(values, strconv.Quote(o.Value))
			}
			if faker {
				val = "gofakeit.RandomString([]string{" + strings.Join(values, ", ") + "})"
			} else {
				val = values[0]
			}
		case f.IsFormatted():
			val = seederFormattedValue(f, faker)
		case ft == FieldText || ft == FieldRichtext:
			if faker {
				val = "gofakeit.Sentence(12)"
			} else {
				val = `"A sample ` + strings.ToLower(label) + `."`
			}
		default: // string
			if faker {
				switch {
				// A unique column comes first, before any of the nicer
				// generators below.
				//
				// gofakeit.Word() returns a real word from a finite list, so
				// forty rows on a unique column collide and the seeder logs a
				// constraint failure for the ones that lose. A SKU or a
				// reference number is exactly the field people mark unique, and
				// it is the one where a readable prefix plus entropy is more
				// useful than a plausible word anyway.
				case f.Unique:
					// The row number, not random characters: four letters and four
					// digits collide about a hundred times in a million rows, and
					// each collision fails its whole batch.
					val = "fmt.Sprintf(" + strconv.Quote(strings.ToUpper(skuPrefix(f.Name)+"-")+"%07d") + ", i+1)"
				case strings.Contains(lower, "email"):
					val = "gofakeit.Email()"
				// Before the plain "name" rule, which put a full name such as
				// "Owen Riley" in a first_name column.
				case strings.Contains(lower, "first") && strings.Contains(lower, "name"):
					val = "gofakeit.FirstName()"
				case (strings.Contains(lower, "last") || strings.Contains(lower, "sur")) && strings.Contains(lower, "name"):
					val = "gofakeit.LastName()"
				// A person's name only where the resource is a person. On a
				// catalogue this put "Emily Gardner" in every product, which is
				// demo data nobody can demo with (grit#91).
				case strings.Contains(lower, "name"):
					if g.seedsPeople() {
						val = "gofakeit.Name()"
					} else {
						val = "gofakeit.ProductName()"
					}
				// A headline reads as one. gofakeit.Word() put "moreover" in
				// every title column, which is a word, and not a title.
				case lower == "title", strings.HasSuffix(lower, "_title"), strings.Contains(lower, "subject"), strings.Contains(lower, "headline"):
					val = "gofakeit.Sentence(6)"
				case strings.Contains(lower, "phone"):
					val = "gofakeit.Phone()"
				case strings.Contains(lower, "url"), strings.Contains(lower, "website"):
					val = "gofakeit.URL()"
				case strings.Contains(lower, "address"):
					val = "gofakeit.Street()"
				case strings.Contains(lower, "city"):
					val = "gofakeit.City()"
				case strings.Contains(lower, "country"):
					val = "gofakeit.Country()"
				case strings.Contains(lower, "company"):
					val = "gofakeit.Company()"
				case strings.Contains(lower, "color"), strings.Contains(lower, "colour"):
					val = "gofakeit.Color()"
				default:
					val = "gofakeit.Word()"
				}
			} else {
				if strings.Contains(lower, "email") {
					val = `"sample@example.com"`
				} else {
					val = `"Sample ` + label + `"`
				}
			}
		}
		b.WriteString("\t\t\t" + goField + ": " + val + ",\n")
	}
	return b.String(), pre.String(), needsTime, needsFiles, needsStrings, needsMoney, needsJSONTime, needsDatatypesSlice
}

// seederFormattedValue is the Go expression a seeder assigns to a formatted
// field. Faker mode mixes the row number i into every value, so a unique
// column seeds a thousand rows without a collision, and every value is one its
// own rule in internal/fieldtypes (or internal/phone) accepts: the samples are
// tested against the rules in the scaffolded project. Static mode writes one
// realistic example.
func seederFormattedValue(f Field, faker bool) string {
	switch FieldType(f.Type) {
	case FieldEmail:
		if faker {
			return "fieldtypes.SampleEmail(gofakeit.FirstName(), gofakeit.LastName(), gofakeit.DomainName(), i)"
		}
		return `"ada@example.com"`
	case FieldURL:
		if faker {
			return "fieldtypes.SampleURL(gofakeit.DomainName(), i)"
		}
		return `"https://example.com/pricing"`
	case FieldDomain:
		if faker {
			return "fieldtypes.SampleDomain(gofakeit.Word(), i)"
		}
		return `"example.co.ug"`
	case FieldTel:
		if faker {
			// Valid mobile numbers from twenty countries, built from each
			// country's own numbering metadata.
			return "phone.Sample(i)"
		}
		return `"+256772123456"`
	case FieldCountry:
		if faker {
			return "fieldtypes.SampleCountry(i)"
		}
		if f.DefaultCountry != "" {
			return strconv.Quote(f.DefaultCountry)
		}
		return `"UG"`
	case FieldColor:
		if faker {
			return "fieldtypes.SampleColor(i)"
		}
		return `"#6c5ce7"`
	case FieldPercent:
		if faker {
			return "fieldtypes.SamplePercent(i)"
		}
		return "12.5"
	case FieldRating:
		if faker {
			return fmt.Sprintf("fieldtypes.SampleRating(i, %d)", f.RatingMax())
		}
		return strconv.Itoa(f.RatingMax() - 1)
	case FieldTime:
		if faker {
			return "fieldtypes.SampleTime(i)"
		}
		return `"09:30"`
	case FieldJSON:
		if faker {
			return "fieldtypes.SampleJSON(i)"
		}
		return "datatypes.JSON(" + strconv.Quote(`{"plan":"pro","seats":5}`) + ")"
	}
	return `""`
}

// skuPrefix builds a short readable prefix from a field name, so a faked
// unique value reads as SKU-AB1234 rather than as pure noise.
func skuPrefix(fieldName string) string {
	name := strings.ToUpper(toSnakeCase(fieldName))
	name = strings.ReplaceAll(name, "_", "")
	if len(name) > 3 {
		name = name[:3]
	}
	if name == "" {
		name = "REF"
	}
	return name
}

// seederUsesRowIndex matches a field line that reads the row index i.
var seederUsesRowIndex = regexp.MustCompile(`\bi\b`)

// indentSeederLines moves the struct field lines one tab in, for the struct
// literal inside the row function.
func indentSeederLines(lines string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(lines, "\n") {
		if strings.TrimSpace(line) == "" {
			b.WriteString(line)
			continue
		}
		b.WriteString("\t" + line)
	}
	return b.String()
}
