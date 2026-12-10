package scaffold

// apiMCPToolsGo emits internal/mcp/tools.go.
//
// Five tools per resource plus three that stand alone, rather than a handful
// of generic ones that take a resource name. That is the more expensive shape
// in tool count and it is the right one, for a reason that only shows up once
// somebody tries to hand an agent limited access.
//
// "This agent may read clients but not create them" is a sentence about a
// tool. With generic tools it becomes a sentence about an argument to a tool,
// which no MCP client can express and no permission UI can tick. Naming the
// operation and the resource together is what makes the grant a checkbox.
//
// The cost, a long tool list, is paid by the grant rather than by the design:
// a key that was given eleven tools advertises eleven, whatever the project
// holds. A project with forty resources and an agent allowed to read two of
// them sends two tools' worth of schema, not two hundred.
//
// Names are snake_case and verb first, because the model reads the name before
// it reads the description and a bad name produces a bad choice.
func apiMCPToolsGo() string {
	return `package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"{{MODULE}}/internal/aiusage"
	"{{MODULE}}/internal/models"
)

// tool is one thing an agent can do.
//
// Method and Pattern are the gin route this tool reaches, written as the route
// pattern rather than a concrete path: "/api/v1/students/:id", not
// "/api/v1/students/01a2". That is what c.FullPath() returns inside the
// middleware, so it is what an API key's endpoint allowlist is matched
// against, so it is what a grant has to be written in.
//
// Meta tools leave both empty. They reach no route, so no grant can narrow
// them and none needs to.
type tool struct {
	Name        string
	Description string
	Method      string
	Pattern     string
	Writes      bool
	Schema      map[string]interface{}

	// Resource is the registry entry this tool belongs to, for grouping in a
	// permission UI. Empty on the meta tools.
	Resource string

	run func(*Server, *gin.Context, map[string]interface{}) map[string]interface{}
}

func objectSchema(props map[string]interface{}, required ...string) map[string]interface{} {
	schema := map[string]interface{}{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func stringProp(description string) map[string]interface{} {
	return map[string]interface{}{"type": "string", "description": description}
}

func intProp(description string) map[string]interface{} {
	return map[string]interface{}{"type": "integer", "description": description}
}

func arrayProp(description string) map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"description": description,
		"items":       map[string]interface{}{"type": "object"},
	}
}

func enumProp(description string, values ...string) map[string]interface{} {
	return map[string]interface{}{
		"type":        "string",
		"description": description,
		"enum":        values,
	}
}

// stringArg and intArg read an argument a model may have sent as the wrong
// JSON type.
//
// A model asked for a number sends 12, "12" or 12.0 depending on the day, and
// a tool that only accepts one of the three fails in a way nobody can act on.
func stringArg(args map[string]interface{}, key, fallback string) string {
	if value, ok := args[key].(string); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

func intArg(args map[string]interface{}, key string, fallback int) int {
	switch value := args[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			return parsed
		}
	}
	return fallback
}

// allTools is every tool this application could offer, before any grant is
// applied. Built fresh on each call because the registry is fixed at start-up
// and this is not a hot path.
func (s *Server) allTools() []tool {
	tools := []tool{
		{
			Name: "whoami",
			Description: "Who this session is acting as: the signed-in person, their role, and the " +
				"organisation their requests are scoped to. Call it first when anything depends " +
				"on permissions, because every other tool answers as this person and returns " +
				"only what they are allowed to see.",
			Schema: objectSchema(map[string]interface{}{}),
			run: func(s *Server, c *gin.Context, _ map[string]interface{}) map[string]interface{} {
				return s.proxy(c, http.MethodGet, "/api/" + apiVersion + "/auth/me", nil, nil)
			},
		},
		{
			Name: "list_resources",
			Description: "The kinds of record this application holds, with a line on each. Useful " +
				"when a question does not obviously map to one of the tools you have.",
			Schema: objectSchema(map[string]interface{}{}),
			run: func(s *Server, _ *gin.Context, _ map[string]interface{}) map[string]interface{} {
				return s.listResources()
			},
		},
	}

	// get_skill exists only where there is a skill to get.
	//
	// It used to be offered unconditionally, and a model that sees a tool
	// calls it: on a project with an empty .grit/skills every task began by
	// asking for the instructions, getting back a paragraph explaining how a
	// team could write one, and spending a turn on it. Twice, usually,
	// because the paragraph reads like something to act on. A tool whose only
	// possible answer is "there are none" is a tool that costs a turn and
	// returns nothing.
	//
	// The names go in the description too, so a model can tell whether any
	// of them bears on the question before spending a call to find out.
	if names := skillNames(); len(names) > 0 {
		tools = append(tools, tool{
			Name: "get_skill",
			Description: "This project's own written instructions for an agent working on it: " +
				"its domain rules, its conventions, the things a newcomer gets wrong. These " +
				"are written by the team that runs this system and are more specific than " +
				"anything you can infer from the data. Available: " + strings.Join(names, ", ") +
				". Call with no name to list them.",
			Schema: objectSchema(map[string]interface{}{
				"name": stringProp("One of: " + strings.Join(names, ", ") + ". Omit to list them."),
			}),
			run: func(s *Server, _ *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.getSkill(args)
			},
		})
	}

	tools = append(tools,
		tool{
			Name: "search_knowledge",
			Description: "Search what this organisation has written down: policies, handbooks, " +
				"notes, anything somebody put in the knowledge base. Keyword search, not " +
				"semantic: ask in the words the document would use. Returns passages with " +
				"the title they came from, so you can quote and say where it is from. Call " +
				"this before answering anything about how this business works, what a term " +
				"means here, or what the rule is - the tables hold the records, and this " +
				"holds the reasons.",
			Method:  http.MethodGet,
			Pattern: "/api/" + apiVersion + "/knowledge/search",
			Schema: objectSchema(map[string]interface{}{
				"query": stringProp("What to look for, in the document's own words."),
				"limit": intProp("How many passages. Default 6."),
			}, "query"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				query := url.Values{}
				query.Set("q", stringArg(args, "query", ""))
				query.Set("limit", strconv.Itoa(intArg(args, "limit", 6)))
				return s.proxy(c, http.MethodGet, "/api/"+apiVersion+"/knowledge/search", query, nil)
			},
		},
		tool{
			Name: "list_knowledge",
			Description: "The documents in the knowledge base, with their titles and sizes and " +
				"no text. Useful when a question names something that might be written down " +
				"and search_knowledge found nothing: the titles say what exists.",
			Method:  http.MethodGet,
			Pattern: "/api/" + apiVersion + "/knowledge",
			Schema:  objectSchema(map[string]interface{}{}),
			run: func(s *Server, c *gin.Context, _ map[string]interface{}) map[string]interface{} {
				return s.proxy(c, http.MethodGet, "/api/"+apiVersion+"/knowledge", nil, nil)
			},
		},
	)

	for _, entry := range Registered() {
		for _, candidate := range resourceTools(entry) {
			// A tool whose route does not exist is a tool that answers 404 to
			// every call, and an agent cannot tell that from a refusal. The
			// built-in blogs resource shipped three of those for a release:
			// registered at the published path, offered create, update and
			// delete, and 404ed on all three.
			//
			// Asked of the router rather than declared on the resource,
			// because the router is the thing that is right by construction.
			// It also means a read-only resource offers reads, a resource
			// without the grid endpoints offers no grid tools, and nobody has
			// to remember to say so.
			if candidate.Pattern != "" && !s.serves(candidate.Method, candidate.Pattern) {
				continue
			}
			tools = append(tools, candidate)
		}
	}

	// Last, because it is the only tool whose availability depends on the
	// resources above having been checked against the router.
	tools = append(tools, s.fileTools()...)
	tools = append(tools, s.importTools()...)
	return tools
}

// resourceTools is the five a generated resource gets.
//
// The one named thing worth noticing: delete says what kind of delete it is.
// An agent told only "delete" has to assume the worst and will reasonably
// refuse to use it on anything that matters.
func resourceTools(entry Resource) []tool {
	base := entry.Path
	detail := entry.Path + "/:id"
	singular := strings.TrimSuffix(entry.Name, "s")
	if singular == entry.Name {
		singular = entry.Name + "_record"
	}

	return []tool{
		{
			Name:     "list_" + entry.Name,
			Resource: entry.Name,
			Description: entry.Description + " Returns one page: data is the rows, meta carries " +
				"total, page, page_size and pages. Only rows this person may see are returned, " +
				"so a total smaller than expected is usually a permission or an organisation " +
				"scope rather than missing data.",
			Method:  http.MethodGet,
			Pattern: base,
			Schema: objectSchema(map[string]interface{}{
				"page":       intProp("1-based page number. Defaults to 1."),
				"page_size":  intProp("Rows per page. The server caps this, so asking for more does not get more."),
				"search":     stringProp("Free-text search across this resource's searchable fields."),
				"sort_by":    stringProp("A field to sort on. Must be one the resource allows."),
				"sort_order": stringProp("asc or desc."),
				"filters": map[string]interface{}{
					"type": "object",
					"description": "Exact-match filters, as field name to value. A field the resource " +
						"does not allow filtering on is ignored rather than refused.",
				},
			}),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.listRecords(c, entry, args)
			},
		},
		{
			Name:        "get_" + singular,
			Resource:    entry.Name,
			Description: "One record from " + entry.Name + ", by id, with the related records the API includes.",
			Method:      http.MethodGet,
			Pattern:     detail,
			Schema: objectSchema(map[string]interface{}{
				"id": stringProp("The record's id."),
			}, "id"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				id, bad := requireID(args)
				if bad != nil {
					return bad
				}
				return s.proxy(c, http.MethodGet, entry.Path+"/"+url.PathEscape(id), nil, nil)
			},
		},
		{
			Name:     "create_" + singular,
			Resource: entry.Name,
			Description: "Add a record to " + entry.Name + ". The field values go in a data object, " +
				"keyed by the JSON names describe_" + entry.Name + " lists, not as top-level " +
				"arguments. Returns the created record, including its id and anything the " +
				"server filled in.",
			Method:  http.MethodPost,
			Pattern: base,
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"data": map[string]interface{}{"type": "object", "description": "Field values, by JSON name."},
			}, "data"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				body, bad := requireData(args, ` + "`" + `create_` + "`" + ` + singular + ` + "`" + ` {"data": {"name": "Example"}}` + "`" + `)
				if bad != nil {
					return bad
				}
				return s.proxy(c, http.MethodPost, entry.Path, nil, body)
			},
		},
		{
			Name:     "update_" + singular,
			Resource: entry.Name,
			Description: "Change a record in " + entry.Name + ". Send only the fields that change: " +
				"anything left out is left alone.",
			Method:  http.MethodPut,
			Pattern: detail,
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"id":   stringProp("The record's id."),
				"data": map[string]interface{}{"type": "object", "description": "The fields to change, by JSON name."},
			}, "id", "data"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				id, bad := requireID(args)
				if bad != nil {
					return bad
				}
				body, badData := requireData(args, ` + "`" + `update_` + "`" + ` + singular + ` + "`" + ` {"id": "...", "data": {"name": "Example"}}` + "`" + `)
				if badData != nil {
					return badData
				}
				return s.proxy(c, http.MethodPut, entry.Path+"/"+url.PathEscape(id), nil, body)
			},
		},
		{
			Name:     "count_" + entry.Name,
			Resource: entry.Name,
			Description: "Counts rather than rows: how many " + entry.Name + " there are over " +
				"time, and how many per value of a column. This is what to call for " +
				"\"how many\", \"per month\" or \"by status\" - it counts in the database " +
				"rather than making you page through the rows and count them yourself, " +
				"and it counts only what this person may see.",
			Method:  http.MethodGet,
			Pattern: base,
			Schema: objectSchema(map[string]interface{}{
				"over":      stringProp("A date column to count over. Default created_at."),
				"unit":      enumProp("day, week or month. Default month.", "day", "week", "month"),
				"buckets":   intProp("How many periods back. Default 12."),
				"breakdown": stringProp("Comma-separated columns to count by value, such as status."),
				"search":    stringProp("Narrow to rows matching this first."),
			}),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				over := stringArg(args, "over", "created_at")
				unit := stringArg(args, "unit", "month")
				buckets := intArg(args, "buckets", 12)

				query := url.Values{}
				// One row back: the counts ride in meta, and the rows would be
				// a page of data nobody asked for.
				query.Set("page", "1")
				query.Set("page_size", "1")
				query.Set("series", over+":"+unit+":"+strconv.Itoa(buckets))
				if breakdown := stringArg(args, "breakdown", ""); breakdown != "" {
					query.Set("breakdown", breakdown)
				}
				if search := stringArg(args, "search", ""); search != "" {
					query.Set("search", search)
				}
				return s.proxy(c, http.MethodGet, entry.Path, query, nil)
			},
		},
		{
			Name:     "create_many_" + entry.Name,
			Resource: entry.Name,
			Description: "Add many " + entry.Name + " at once. Prefer this to calling create_" +
				singular + " in a loop: it is one request per 500 rows rather than one per " +
				"row, and each is a transaction, so a batch either lands whole or not at " +
				"all. Send as many rows as you have; the server splits them. If the rows " +
				"are in a file somebody attached, import_rows is the tool, not this one: " +
				"it reads the whole file on the server rather than the sample you saw.",
			Method:  http.MethodPost,
			Pattern: base + "/bulk-create",
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"items": arrayProp("The rows, each an object of field values by JSON name."),
			}, "items"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.postItems(c, "create_many_"+entry.Name, entry.Path+"/bulk-create", args)
			},
		},
		{
			Name:     "update_many_" + entry.Name,
			Resource: entry.Name,
			Description: "Change many " + entry.Name + ", a different patch for each. Every item " +
				"carries its own id and only the fields that change, and the server sends " +
				"them in batches, so the list can be any length. For the SAME change to " +
				"every row, change_many_" + entry.Name + " takes the ids once, and " +
				"change_matching_" + entry.Name + " takes a condition instead of ids.",
			Method:  http.MethodPost,
			Pattern: base + "/bulk-edit",
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"items": arrayProp("Each an object with id and the fields to change."),
			}, "items"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.postItems(c, "update_many_"+entry.Name, entry.Path+"/bulk-edit", args)
			},
		},
		{
			Name:     "change_many_" + entry.Name,
			Resource: entry.Name,
			Description: "Write the same values to many " + entry.Name + " at once: the ids, and " +
				"one patch applied to all of them. Say what you are about to change and " +
				"to how many records before calling it. When you can describe the records " +
				"but cannot list every id, change_matching_" + entry.Name + " takes the " +
				"description instead: do not page through the table collecting ids.",
			Method:  http.MethodPost,
			Pattern: base + "/bulk",
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"ids":   arrayProp("The ids to change."),
				"patch": map[string]interface{}{"type": "object", "description": "Field values applied to every id."},
			}, "ids", "patch"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.bulkAction(c, entry, "patch", args)
			},
		},
		{
			Name:     "change_matching_" + entry.Name,
			Resource: entry.Name,
			Description: "Write the same values to every " + entry.Name + " matching a " +
				"condition, however many that is. Use this instead of change_many_" +
				entry.Name + " whenever you can describe the records but not list them: " +
				"\"every contact with no group\", \"every order still pending\". You do " +
				"not have to find the ids first, and you must not try: list_" + entry.Name +
				" shows you a page at a time, so a table of any size cannot be enumerated " +
				"into a change_many call. The server resolves the condition against the " +
				"same list this key can read and writes in batches. Say what you are " +
				"about to change and to how many records before calling it, and when the " +
				"condition is a guess, call it with preview first.",
			Method:  http.MethodPost,
			Pattern: base + "/bulk",
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"where": stringProp("Which records to change, as " + conditionGrammar +
					". The field is one describe_" + entry.Name + " lists, and a dotted " +
					"path reaches into an included relation: group.name is not empty."),
				"patch": map[string]interface{}{
					"type":        "object",
					"description": "Field values written to every matching record.",
				},
				"preview": map[string]interface{}{
					"type": "boolean",
					"description": "Resolve the condition and report how many records it " +
						"selects without writing anything. Nothing is changed when this " +
						"is true.",
				},
				"search": stringProp("Narrow what is read before the condition is applied, " +
					"the same free-text search list_" + entry.Name + " takes. Worth " +
					"setting on a large table: it is the difference between reading the " +
					"rows that could match and reading all of them."),
				"filters": map[string]interface{}{
					"type": "object",
					"description": "Exact-match filters applied by the server before the " +
						"condition, as field name to value.",
				},
			}, "where"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.changeMatching(c, entry, args)
			},
		},
		{
			Name:     "delete_many_" + entry.Name,
			Resource: entry.Name,
			Description: "Remove many " + entry.Name + " at once. The same soft delete delete_" +
				singular + " performs: the rows are hidden rather than destroyed, and an " +
				"operator can bring them back from Trash in the admin. restore_many_" +
				entry.Name + " does NOT undo this - it unarchives, which is a different thing.",
			Method:  http.MethodPost,
			Pattern: base + "/bulk",
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"ids": arrayProp("The ids to remove."),
			}, "ids"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.bulkAction(c, entry, "delete", args)
			},
		},
		{
			Name:     "archive_many_" + entry.Name,
			Resource: entry.Name,
			Description: "Put many " + entry.Name + " away without deleting them: they leave the " +
				"default lists and keep every field. The pair to restore_many_" + entry.Name +
				". Ids already archived are skipped rather than counted.",
			Method:  http.MethodPost,
			Pattern: base + "/bulk",
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"ids": arrayProp("The ids to archive."),
			}, "ids"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.bulkAction(c, entry, "archive", args)
			},
		},
		{
			Name:     "restore_many_" + entry.Name,
			Resource: entry.Name,
			// Said exactly, because the obvious reading is wrong and a model
			// acting on the obvious reading reports an undo that did not
			// happen. Verified against the service: restore matches rows
			// where archived_at is not null, so a deleted row is not one.
			Description: "Bring archived " + entry.Name + " back into the default lists. This " +
				"undoes archive_many_" + entry.Name + ", not delete_many_" + entry.Name +
				": a deleted row is restored from Trash in the admin, and an id that was " +
				"not archived is skipped.",
			Method:      http.MethodPost,
			Pattern:     base + "/bulk",
			Writes:      true,
			Schema: objectSchema(map[string]interface{}{
				"ids": arrayProp("The ids to bring back."),
			}, "ids"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.bulkAction(c, entry, "restore", args)
			},
		},
		{
			Name:     "delete_" + singular,
			Resource: entry.Name,
			Description: "Remove a record from " + entry.Name + ". This is the same soft delete the " +
				"application performs, so the row is hidden rather than destroyed and an " +
				"operator can restore it.",
			Method:  http.MethodDelete,
			Pattern: detail,
			Writes:  true,
			Schema: objectSchema(map[string]interface{}{
				"id": stringProp("The record's id."),
			}, "id"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				id, bad := requireID(args)
				if bad != nil {
					return bad
				}
				return s.proxy(c, http.MethodDelete, entry.Path+"/"+url.PathEscape(id), nil, nil)
			},
		},
		{
			Name:     "describe_" + entry.Name,
			Resource: entry.Name,
			Description: "The fields of " + entry.Name + ": name, type, and whether the server fills it " +
				"in. Read this before writing, because a field that is not listed does not " +
				"exist and a write containing one is rejected whole.",
			// Gated on the list route although it reaches no route itself. A key
			// that may not read a resource should not be handed its field names
			// either: the shape of a table is information about the business, and
			// there is no reading of a grant under which it was included.
			Method:  http.MethodGet,
			Pattern: base,
			Schema:  objectSchema(map[string]interface{}{}),
			run: func(s *Server, _ *gin.Context, _ map[string]interface{}) map[string]interface{} {
				return s.describeResource(entry)
			},
		},
	}
}

// requireData reads the field values a write tool is given, and refuses
// clearly when they were passed the other obvious way.
//
// The schema says the values live under "data", and a caller reading only the
// tool name and the field list sends them at the top level instead. That used
// to marshal a nil into "null", which the API received as an empty body and
// answered "name is required" - naming a field that had in fact been given,
// which sends the caller off correcting the wrong thing. Found by connecting
// an agent and asking it to create twenty records.
func requireData(args map[string]interface{}, example string) ([]byte, map[string]interface{}) {
	raw, present := args["data"]
	fields, isObject := raw.(map[string]interface{})
	if !present || !isObject || len(fields) == 0 {
		// The keys they did send, named back, because "data is required" on
		// its own reads as a missing field rather than a misplaced one.
		var sent []string
		for key := range args {
			if key != "data" {
				sent = append(sent, key)
			}
		}
		sort.Strings(sent)
		message := "The field values go in a data object. "
		if len(sent) > 0 {
			message += "You sent " + strings.Join(sent, ", ") + " at the top level. "
		}
		message += "Call it like this: " + example
		return nil, text(message, true)
	}

	body, err := json.Marshal(fields)
	if err != nil {
		return nil, text("data is not valid JSON: "+err.Error(), true)
	}
	return body, nil
}

// itemsOf reads the rows a grid tool is given.
//
// Same shape of refusal as requireData: a caller that passed the rows at the
// top level is told where they go, with an example, rather than being handed
// the API's complaint about an empty body.
func itemsOf(args map[string]interface{}, tool string) ([]interface{}, map[string]interface{}) {
	raw, ok := args["items"].([]interface{})
	if !ok || len(raw) == 0 {
		return nil, text("The rows go in an items array. Call it like this: "+
			tool+" {\"items\": [{\"name\": \"Example\"}]}", true)
	}
	return raw, nil
}

// postItems sends rows to a /bulk-create or /bulk-edit route, in batches.
//
// The route caps items at 500, and a spreadsheet does not care. Before this,
// 600 rows was a VALIDATION_ERROR naming a limit the caller had no way to
// plan around; now it is two requests and one report. Each batch is still its
// own transaction, so the guarantee is per batch rather than over the whole
// call, and the answer says which batch stopped when one does: a half-applied
// result that admits it is half-applied can be finished, and one that reports
// success cannot.
func (s *Server) postItems(c *gin.Context, tool, path string, args map[string]interface{}) map[string]interface{} {
	items, bad := itemsOf(args, tool)
	if bad != nil {
		return bad
	}

	batches := chunkItems(items, bulkBatch)
	if len(batches) == 1 {
		body, err := json.Marshal(map[string]interface{}{"items": items})
		if err != nil {
			return text("the request could not be built: "+err.Error(), true)
		}
		return s.proxy(c, http.MethodPost, path, nil, body)
	}

	affected, done := 0, 0
	for _, batch := range batches {
		body, err := json.Marshal(map[string]interface{}{"items": batch})
		if err != nil {
			return text("the request could not be built: "+err.Error(), true)
		}
		status, out := s.dispatch(c, http.MethodPost, path, nil, body)
		if status < 200 || status > 299 {
			// Only said when it is true. A first batch that fails has saved
			// nothing, and telling the caller to send "the rest" would lose
			// every row it is holding.
			saved := ""
			if done > 0 {
				saved = " The rows before them are already saved, so send the rest " +
					"rather than the whole list again."
			}
			return jsonText(map[string]interface{}{
				"tool":      tool,
				"requested": len(items),
				"affected":  affected,
				"batches":   done,
				"error": fmt.Sprintf("rows %d to %d were refused with %d: %s.%s",
					done*bulkBatch+1, done*bulkBatch+len(batch), status, out, saved),
			})
		}
		done++
		affected += affectedCount(out, len(batch))
	}
	return jsonText(map[string]interface{}{
		"tool":      tool,
		"requested": len(items),
		"affected":  affected,
		"batches":   done,
	})
}

func chunkItems(items []interface{}, size int) [][]interface{} {
	if size < 1 {
		size = 1
	}
	var out [][]interface{}
	for start := 0; start < len(items); start += size {
		end := start + size
		if end > len(items) {
			end = len(items)
		}
		out = append(out, items[start:end])
	}
	return out
}

// bulkAction is the one request shape behind change_many, delete_many and
// restore_many.
//
// Three tools rather than one with an action argument, because a model
// choosing "delete" out of an enum is a model one token away from choosing it
// by accident, and a tool named delete_many is a tool somebody granted on
// purpose.
func (s *Server) bulkAction(c *gin.Context, entry Resource, action string, args map[string]interface{}) map[string]interface{} {
	raw, ok := args["ids"].([]interface{})
	if !ok || len(raw) == 0 {
		hint := "."
		if action == "patch" {
			hint = ". If you cannot list the ids because there are too many to see, " +
				"change_matching_" + entry.Name + " takes a condition instead."
		}
		return text("ids is required: the records to "+action+", as an array of ids"+hint, true)
	}
	ids := make([]string, 0, len(raw))
	for _, value := range raw {
		if id, ok := value.(string); ok && strings.TrimSpace(id) != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return text("ids must be strings.", true)
	}

	var patch map[string]interface{}
	if action == "patch" {
		patch, ok = args["patch"].(map[string]interface{})
		if !ok || len(patch) == 0 {
			return text("patch is required: the field values to write to every id.", true)
		}
	}

	// Split at the API's own cap rather than being refused by it. The cap is
	// right: an unbounded IN clause is a way to lock a table by accident. What
	// was wrong was making the caller discover it, which it could only do by
	// failing on a list it had already spent its budget assembling.
	batches := chunkIDs(ids, bulkBatch)
	if len(batches) == 1 {
		payload := map[string]interface{}{"action": action, "ids": ids}
		if action == "patch" {
			payload["patch"] = patch
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return text("the request could not be built: "+err.Error(), true)
		}
		return s.proxy(c, http.MethodPost, entry.Path+"/bulk", nil, body)
	}

	affected, done := 0, 0
	for _, batch := range batches {
		payload := map[string]interface{}{"action": action, "ids": batch}
		if action == "patch" {
			payload["patch"] = patch
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return text("the request could not be built: "+err.Error(), true)
		}
		status, out := s.dispatch(c, http.MethodPost, entry.Path+"/bulk", nil, body)
		if status < 200 || status > 299 {
			return jsonText(map[string]interface{}{
				"resource":  entry.Name,
				"action":    action,
				"requested": len(ids),
				"affected":  affected,
				"batches":   done,
				"error": fmt.Sprintf("batch %d of %d was refused with %d: %s",
					done+1, len(batches), status, out),
			})
		}
		done++
		affected += affectedCount(out, len(batch))
	}
	return jsonText(map[string]interface{}{
		"resource":  entry.Name,
		"action":    action,
		"requested": len(ids),
		"affected":  affected,
		"batches":   done,
	})
}

func requireID(args map[string]interface{}) (string, map[string]interface{}) {
	id, _ := args["id"].(string)
	if strings.TrimSpace(id) == "" {
		return "", text("id is required.", true)
	}
	return id, nil
}

// available is the tool list this caller may actually use.
//
// Two filters, and the second is the interesting one.
//
// Writes are off unless the server was started with them on. That is a
// deployment decision: reading your data through an agent and letting one
// change it are different risks and should be different choices.
//
// Then the key's own endpoint allowlist. An API key may be created narrowed to
// particular routes, and that allowlist is already enforced by the middleware
// on every request, this server's internal ones included. Filtering here does
// not add a rule: it means an agent is not shown eleven tools of which nine
// will refuse it. The filter is the courtesy; the middleware is the control.
func (s *Server) available(c *gin.Context) []tool {
	granted, narrowed := grantedEndpoints(c)

	var out []tool
	for _, candidate := range s.allTools() {
		if candidate.Writes && !s.writes {
			continue
		}
		if narrowed && candidate.Pattern != "" && !endpointAllowed(granted, candidate.Method, candidate.Pattern) {
			continue
		}
		out = append(out, candidate)
	}
	return out
}

// grantedEndpoints reads the allowlist the middleware put on the context.
//
// Absent means the caller is not using a narrowed key, which is the ordinary
// case for a person signed in with a session, and nothing is filtered.
func grantedEndpoints(c *gin.Context) ([]string, bool) {
	raw, ok := c.Get("api_key_endpoints")
	if !ok {
		return nil, false
	}
	list, ok := raw.([]string)
	if !ok || len(list) == 0 {
		return nil, false
	}
	return list, true
}

// endpointAllowed mirrors the model's own matcher: an exact "METHOD /path", or
// a pattern ending in * matching a prefix.
func endpointAllowed(patterns []string, method, path string) bool {
	want := strings.ToUpper(method) + " " + path
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if strings.HasSuffix(pattern, "*") {
			if strings.HasPrefix(want, strings.TrimSuffix(pattern, "*")) {
				return true
			}
			continue
		}
		if want == pattern {
			return true
		}
	}
	return false
}

func (s *Server) toolList(c *gin.Context) []map[string]interface{} {
	tools := s.available(c)
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })

	out := make([]map[string]interface{}, 0, len(tools))
	for _, entry := range tools {
		out = append(out, map[string]interface{}{
			"name":        entry.Name,
			"description": entry.Description,
			"inputSchema": entry.Schema,
		})
	}
	return out
}

// CallerID and CallerKeyID are who to attribute a call to.
//
// Exported because the assistant records the same pair for a question, and
// two copies of "how do you read the caller" is how one of them goes stale.
//
// Both, not one: a key acts as its owner, so the person is still the person,
// and the key is what says an agent did it rather than somebody typing. A
// screen that could not tell those apart would report every agent's work as
// the work of whoever created its key.
func CallerID(c *gin.Context) string {
	id, _ := c.Get("user_id")
	if value, ok := id.(string); ok {
		return value
	}
	return ""
}

func CallerKeyID(c *gin.Context) string {
	id, _ := c.Get("api_key_id")
	if value, ok := id.(string); ok {
		return value
	}
	return ""
}

func (s *Server) callTool(c *gin.Context, params map[string]interface{}) map[string]interface{} {
	name, _ := params["name"].(string)
	args := map[string]interface{}{}
	if raw, ok := params["arguments"].(map[string]interface{}); ok {
		args = raw
	}

	for _, candidate := range s.available(c) {
		if candidate.Name == name {
			// Timed here rather than inside run, because what matters is what
			// the caller waited for: the dispatch, the middleware, the
			// handler and the database, which is the whole of it.
			started := time.Now()
			result := candidate.run(s, c, args)
			failed, _ := result["isError"].(bool)
			aiusage.Record(models.AIUsage{
				Kind:         "tool",
				Tool:         name,
				OK:           !failed,
				DurationMS:   int(time.Since(started).Milliseconds()),
				UserID:       CallerID(c),
				APIKeyID:     CallerKeyID(c),
				Conversation: c.GetString("ai_conversation"),
			})
			return result
		}
	}

	// Say which of the three it is. An agent told only "no such tool" retries
	// the same call; one told the tool exists but writes are off, or that this
	// key was not given it, stops and says so to the person.
	for _, candidate := range s.allTools() {
		if candidate.Name != name {
			continue
		}
		if candidate.Writes && !s.writes {
			return text("The tool "+name+" exists but this server is read-only. Writing through "+
				"MCP stays off until an operator turns it on, which is deliberate: reading your "+
				"data through an agent is a different decision from letting one change it.", true)
		}
		return text("The tool "+name+" exists but this key was not given it. Whoever created the "+
			"key chose which tools it may use, and this is not one of them.", true)
	}
	return text("No tool is called "+name+". Call tools/list to see what this key may use.", true)
}

// proxy runs one internal request and turns it into a tool result.
//
// A non-2xx comes back as an error result carrying the API's own envelope,
// unchanged. That is deliberate: the agent should see FORBIDDEN or
// VALIDATION_ERROR and the field that caused it, because that is the part it
// can act on. Replacing it with a friendlier sentence throws that away.
func (s *Server) proxy(c *gin.Context, method, path string, query url.Values, body []byte) map[string]interface{} {
	status, out := s.dispatch(c, method, path, query, body)
	if status < 200 || status > 299 {
		return text(fmt.Sprintf("The API answered %d.\n\n%s", status, out), true)
	}
	return text(out, false)
}

func (s *Server) listResources() map[string]interface{} {
	entries := Registered()
	if len(entries) == 0 {
		return text("This application has no generated resources yet.", false)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })

	var b strings.Builder
	b.WriteString("Records this application holds:\n\n")
	for _, entry := range entries {
		fmt.Fprintf(&b, "- %s: %s\n", entry.Name, entry.Description)
	}
	return text(b.String(), false)
}

func (s *Server) describeResource(entry Resource) map[string]interface{} {
	described, err := describe(entry)
	if err != nil {
		return text("Could not read the shape of "+entry.Name+": "+err.Error(), true)
	}
	encoded, err := json.MarshalIndent(described, "", "  ")
	if err != nil {
		return text("Could not encode the shape of "+entry.Name+": "+err.Error(), true)
	}
	return text(string(encoded), false)
}

func (s *Server) listRecords(c *gin.Context, entry Resource, args map[string]interface{}) map[string]interface{} {
	query := url.Values{}
	if page, ok := numeric(args["page"]); ok {
		query.Set("page", strconv.Itoa(page))
	}
	if size, ok := numeric(args["page_size"]); ok {
		query.Set("page_size", strconv.Itoa(size))
	}
	for _, key := range []string{"search", "sort_by", "sort_order"} {
		if value, ok := args[key].(string); ok && value != "" {
			query.Set(key, value)
		}
	}
	if filters, ok := args["filters"].(map[string]interface{}); ok {
		for field, value := range filters {
			query.Set(field, fmt.Sprintf("%v", value))
		}
	}
	return s.proxy(c, http.MethodGet, entry.Path, query, nil)
}

func numeric(value interface{}) (int, bool) {
	switch typed := value.(type) {
	case float64:
		return int(typed), true
	case int:
		return typed, true
	case string:
		parsed, err := strconv.Atoi(typed)
		return parsed, err == nil
	}
	return 0, false
}
`
}
