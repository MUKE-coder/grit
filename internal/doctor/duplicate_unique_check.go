package doctor

import (
	"fmt"
	"regexp"
	"strings"
)

// One unique index declared twice on the same column.
//
// `--fields "reference:string:unique" --unique reference` wrote both forms of
// the same constraint onto one field:
//
//	Reference string `gorm:"size:255;uniqueIndex;uniqueIndex:idx_payment_unique,priority:1"`
//
// `uniqueIndex` is the field modifier; `uniqueIndex:idx_payment_unique` is the
// named composite. With one column in it, those are the same index under two
// names, and AutoMigrate creates both. Nothing fails. The cost is a second
// B-tree written on every insert, and the tables where a human-readable unique
// reference is wanted are usually a product's highest-insert tables: it hit
// four at once in the project that found it, the four that take the most
// writes (grit#319).
//
// The generator stopped emitting it in v3.621.0. This is for the models that
// already have it, because AutoMigrate is additive and never drops an index,
// so the fix is a hand edit and a migration and nobody will make it without
// being told which models.
//
// Read from the model source, which is what keeps `grit doctor` offline: the
// duplicate is visible in the tag, and asking the database would mean this
// check needs a connection and the other thirty do not.

// modelField matches a struct field and its tag: the name, and the whole
// backquoted tag after it. Loose on the type on purpose, because the field
// may be a string, a pointer or a named type and none of that matters here.
var modelField = regexp.MustCompile("(?m)^\\s*([A-Z]\\w*)\\s+[^`\\n]+`([^`]*)`")

func checkDuplicateUniqueIndex(p *project) []Finding {
	var out []Finding
	for _, name := range p.resources {
		m := p.models[name]
		if m == nil || m.Source == "" {
			continue
		}
		fields := modelField.FindAllStringSubmatch(m.Source, -1)

		// How many columns each named index covers. A composite over two or
		// more is a different index from a single-column one and both are
		// legitimate; it is the one-column case that is the same index twice.
		covered := map[string]int{}
		for _, f := range fields {
			for _, index := range namedUniqueIndexes(f[2]) {
				covered[index]++
			}
		}

		for _, f := range fields {
			gorm := gormTagOf(f[2])
			if !hasBareUniqueIndex(gorm) {
				continue
			}
			for _, index := range namedUniqueIndexes(f[2]) {
				if covered[index] != 1 {
					continue
				}
				out = append(out, Finding{
					Level:    "warning",
					Resource: name + "." + f[1],
					Message: fmt.Sprintf("declares one unique index twice: uniqueIndex from the field, "+
						"and uniqueIndex:%s, which covers this column alone. AutoMigrate creates both, "+
						"so every insert into this table writes a redundant B-tree", index),
					Fix: fmt.Sprintf("drop uniqueIndex:%s,priority:1 from the tag, then drop the "+
						"index in a migration: AutoMigrate is additive and never drops one", index),
				})
			}
		}
	}
	return out
}

// gormTagOf pulls the gorm tag's value out of a whole struct tag.
func gormTagOf(tag string) string {
	const key = `gorm:"`
	at := strings.Index(tag, key)
	if at < 0 {
		return ""
	}
	rest := tag[at+len(key):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// hasBareUniqueIndex reports whether the gorm tag carries `uniqueIndex` with
// no index name after it, which is the field modifier's spelling.
func hasBareUniqueIndex(gorm string) bool {
	for _, part := range strings.Split(gorm, ";") {
		if strings.TrimSpace(part) == "uniqueIndex" {
			return true
		}
	}
	return false
}

// namedUniqueIndexes lists the index names a field joins by name.
func namedUniqueIndexes(tag string) []string {
	var out []string
	for _, part := range strings.Split(gormTagOf(tag), ";") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "uniqueIndex:") {
			continue
		}
		name := strings.TrimPrefix(part, "uniqueIndex:")
		if comma := strings.Index(name, ","); comma >= 0 {
			name = name[:comma]
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}
