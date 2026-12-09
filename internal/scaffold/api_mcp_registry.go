package scaffold

// apiMCPResourcesGo emits internal/mcp/resources.go: the registry of what an
// agent may reach.
//
// Self-registering, like internal/routes/resources.go, and for the same
// reason that file gives: a generated resource owns one file and nothing else
// refers to it, so removing the resource is deleting the file. A registry with
// a marker in it would need an injection on generate and a matching removal on
// remove, and the removal is the half that gets forgotten. There is nothing to
// forget here.
func apiMCPResourcesGo() string {
	return `package mcp

// Resource is one generated resource, as the MCP tools see it.
type Resource struct {
	// Name is what an agent passes as "resource": the plural, lower-case,
	// underscored form, which is also the table name and the route segment.
	Name string

	// Path is the authenticated list route, with no trailing slash. One
	// record is Path + "/" + id.
	Path string

	// Description is one line for the agent, so list_resources is readable
	// without calling describe_resource on every entry.
	Description string

	// Sample is an empty value of the model, for describe to reflect over.
	// A function rather than a value so nothing can mutate a shared instance.
	Sample func() interface{}
}

var resources []Resource

// RegisterResource is called from a generated resource's own routes file, in
// its init, and from Setup for the ones the scaffold writes by hand.
//
// Idempotent by name, because Setup is called more than once in a test binary
// and a registry that grew on each call would hand an agent the same resource
// five times. Last registration wins, so a project may override one of the
// built-in entries by registering its own with the same name.
func RegisterResource(entry Resource) {
	for i, existing := range resources {
		if existing.Name == entry.Name {
			resources[i] = entry
			return
		}
	}
	resources = append(resources, entry)
}

// Registered returns the resources an agent may reach.
//
// A copy, so a tool cannot alter the registry while answering. The list is
// what exists, not what this caller may read: whether they may read it is
// decided by the route when they try, which is the only place that knows.
func Registered() []Resource {
	out := make([]Resource, len(resources))
	copy(out, resources)
	return out
}

// Lookup finds one resource by the name an agent passed.
func Lookup(name string) (Resource, bool) {
	for _, entry := range resources {
		if entry.Name == name {
			return entry, true
		}
	}
	return Resource{}, false
}
`
}

// apiMCPDescribeGo emits internal/mcp/describe.go.
//
// Reflection rather than a generated field list, because the model is already
// the single source of truth for the shape and a second copy of it in the
// registry is a second thing to keep in step. The cost is that this has to
// understand struct tags; the benefit is that it is right the moment somebody
// adds a field, with no regeneration.
func apiMCPDescribeGo() string {
	return `package mcp

import (
	"reflect"
	"strings"
)

type field struct {
	Name       string ` + backtick(`json:"name"`) + `
	Type       string ` + backtick(`json:"type"`) + `
	Required   bool   ` + backtick(`json:"required,omitempty"`) + `
	ReadOnly   bool   ` + backtick(`json:"read_only,omitempty"`) + `
	Note       string ` + backtick(`json:"note,omitempty"`) + `
}

type shape struct {
	Resource string  ` + backtick(`json:"resource"`) + `
	Path     string  ` + backtick(`json:"path"`) + `
	Fields   []field ` + backtick(`json:"fields"`) + `
	Note     string  ` + backtick(`json:"note,omitempty"`) + `
}

// serverSet are the fields the API fills in. An agent that sends them on a
// create is not wrong so much as ignored, and saying so here saves it the
// round trip.
var serverSet = map[string]bool{
	"id":         true,
	"created_at": true,
	"updated_at": true,
	"deleted_at": true,
}

func describe(entry Resource) (shape, error) {
	out := shape{Resource: entry.Name, Path: entry.Path}

	value := reflect.ValueOf(entry.Sample())
	for value.Kind() == reflect.Ptr {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return out, nil
	}

	out.Fields = fieldsOf(value.Type())
	out.Note = "Only fields listed here exist. A write containing anything else is rejected " +
		"whole rather than partially applied. Money is two values, <name>_amount and " +
		"<name>_currency, and the one you filter or sort on is <name>_amount."
	return out, nil
}

func fieldsOf(typed reflect.Type) []field {
	var out []field
	for i := 0; i < typed.NumField(); i++ {
		structField := typed.Field(i)

		// An embedded struct contributes its own fields, which is how a model
		// that embeds a base gets created_at and updated_at.
		if structField.Anonymous && structField.Type.Kind() == reflect.Struct {
			out = append(out, fieldsOf(structField.Type)...)
			continue
		}
		if structField.PkgPath != "" {
			continue // unexported
		}

		name, skip := jsonName(structField)
		if skip {
			continue
		}

		entry := field{
			Name:     name,
			Type:     readableType(structField.Type),
			Required: strings.Contains(structField.Tag.Get("binding"), "required"),
			ReadOnly: serverSet[name],
		}
		if strings.Contains(structField.Tag.Get("gorm"), "uniqueIndex") {
			entry.Note = "unique"
		}
		out = append(out, entry)
	}
	return out
}

// jsonName reads the json tag the API actually serialises by. A field tagged
// "-" is not in the API at all, so an agent must never be told about it: that
// is how a password hash ends up in a tool description.
func jsonName(structField reflect.StructField) (string, bool) {
	tag := structField.Tag.Get("json")
	if tag == "-" {
		return "", true
	}
	name := strings.Split(tag, ",")[0]
	if name == "" {
		name = structField.Name
	}
	return name, false
}

func readableType(typed reflect.Type) string {
	for typed.Kind() == reflect.Ptr {
		typed = typed.Elem()
	}
	switch typed.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		return "array of " + readableType(typed.Elem())
	case reflect.Struct:
		if typed.String() == "time.Time" {
			return "date-time (RFC 3339)"
		}
		return "object"
	case reflect.Map:
		return "object"
	}
	return typed.String()
}
`
}

// apiMCPSkillsGo emits internal/mcp/skills.go.
//
// The idea is borrowed from Frappe, which is adding a get_skill command so an
// app can hand an agent its own instructions. It is the cheapest high-value
// thing in this whole server: the data tells an agent what rows exist, and
// nothing in the data tells it that a reversal must keep the original, or
// which of two statuses is the one finance cares about. Somebody has to write
// that down, and when they do, every agent that connects gets it.
func apiMCPSkillsGo() string {
	return `package mcp

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// skillRoot is where a project keeps the instructions it hands to agents.
// Relative to the process's working directory, which for the API is apps/api,
// so this resolves to the repository's .grit/skills.
var skillRoot = filepath.Join("..", "..", ".grit", "skills")

func (s *Server) getSkill(args map[string]interface{}) map[string]interface{} {
	name, _ := args["name"].(string)
	name = strings.TrimSpace(name)

	if name == "" {
		return text(listSkills(), false)
	}

	// The name comes from an agent, so it is untrusted input used in a path.
	// Base strips any directory part, which is what stops ../../.env.
	clean := filepath.Base(name)
	if clean != name || clean == "." || clean == ".." {
		return text("A skill name is a single name, with no path in it.", true)
	}

	body, err := os.ReadFile(filepath.Join(skillRoot, clean+".md"))
	if err != nil {
		return text("No skill is called "+clean+".\n\n"+listSkills(), true)
	}
	return text(string(body), false)
}

// skillNames is what .grit/skills holds, sorted, empty when it holds nothing.
//
// allTools calls this on every tools/list and offers get_skill only when the
// answer is not empty. Read each time rather than cached at boot, so a skill
// added while the server runs is picked up on the next listing: an agent
// reconnects far more often than an API restarts.
func skillNames() []string {
	entries, err := os.ReadDir(skillRoot)
	if err != nil {
		return nil
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), ".md"))
	}
	sort.Strings(names)
	return names
}

func listSkills() string {
	names := skillNames()
	if len(names) == 0 {
		// Unreachable through get_skill, which is not offered at all when this
		// is empty. Kept short and factual for the case where the last skill
		// file is deleted between a tools/list and the tools/call that follows.
		return "This project has no skills."
	}
	return "Skills this project ships:\n\n- " + strings.Join(names, "\n- ") +
		"\n\nCall get_skill with one of these names to read it."
}
`
}

// backtick wraps a struct tag so it survives being inside a Go raw string.
func backtick(tag string) string {
	return "`" + tag + "`"
}
