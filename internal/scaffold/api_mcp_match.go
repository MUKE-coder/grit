package scaffold

// Changing the rows that match a condition, rather than the rows you can name.
//
// The tool that was missing. An assistant asked to put every contact whose
// phone starts with 254 into one group and the rest into another called
// list_contacts seven times, then change_many_contacts with no ids, and was
// refused: "ids is required". It tried twice more and gave up, and the
// conversation ends with four refused actions and an answer describing work
// that did not happen.
//
// Nothing was broken. change_many takes ids, the table holds 1,452 rows, and
// 1,452 ids is not something a model can carry: a page of a hundred is as far
// as it can see, so the selection it needs is one it can describe but never
// enumerate. The gap is not in the model, it is in the tool list. "Every
// contact with no group" is a sentence a person says and the server can
// answer; the only reason it could not be acted on is that no tool took it.
//
// So: the condition goes to the server, the server resolves it against the
// resource's own list route, and the write goes back through the resource's
// own bulk route in batches. Both halves keep the permissions, the
// organisation scope and the policy rules they already had, because neither
// half is new code against the table.
//
// Two phases, never interleaved. Every id is collected before anything is
// written, because a patch that changes whether a row still matches would
// otherwise move rows out from under the paging: patching page one of "group
// is empty" shifts page two up by a hundred, and the rows that slid past
// never get written. That bug reports a clean success over a job half done,
// which is the one outcome worth engineering against.
func apiMCPMatchGo() string {
	return `package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// bulkBatch is what one write request carries.
//
// The API caps ids at 500 a request, for the reason its own comment gives: an
// unbounded IN clause is a way to lock a table by accident. That cap is right
// and it stays. What was wrong was leaving the caller to discover it by being
// refused, so every tool that can exceed it now splits and loops.
const bulkBatch = 500

// scanCeiling is how many rows one condition may read before it stops.
//
// A guard rather than a limit anybody should hit: 10,000 rows is a hundred
// in-process requests, and a table bigger than that wants a narrower question.
// When it stops it says so, in the same answer as the count, because the
// failure to avoid is a model reading "changed 10,000" as "changed them all".
const scanCeiling = 10000

// condition is one test from the small where grammar.
//
// The same grammar read_file and import_rows take over a spreadsheet, applied
// to records instead of rows. One language in both places on purpose: a model
// that has written "Phone 1 - Value starts with +254" against a file should
// not have to learn a second spelling to write it against a table.
type condition struct {
	field string
	test  string
	value string
}

// conditionTests are matched longest first, so that "is not empty" is not read
// as "is" with "not empty" for a value.
//
// The negative forms are here because "the rest" is half of every real
// request. Somebody sorting contacts into two groups says "the ones starting
// 254, and the others", and without "does not start with" the second half has
// no spelling at all. Both the grammatical and the ungrammatical form are
// accepted, because a model writing "does not starts with" has said exactly
// what it meant and refusing it teaches nobody anything.
var conditionTests = []string{
	" does not start with ", " does not starts with ",
	" does not contain ", " does not contains ",
	" is not empty", " is empty", " is not ",
	" starts with ", " contains ", " is ",
}

// conditionGrammar is the one sentence every description quotes, so that the
// vocabulary cannot drift between the tools that offer it.
const conditionGrammar = "<field> <test> <value>, where the test is one of: is empty, " +
	"is not empty, is, is not, contains, starts with, does not contain, does not start with"

func parseCondition(spec string) (condition, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return condition{}, fmt.Errorf("the condition is empty. Write it as %s", conditionGrammar)
	}

	lower := strings.ToLower(spec)
	for _, test := range conditionTests {
		at := strings.Index(lower, test)
		if at < 0 {
			continue
		}
		name := strings.TrimSpace(spec[:at])
		if name == "" {
			continue
		}
		value := strings.Trim(strings.TrimSpace(spec[at+len(test):]), "\"'")
		return condition{
			field: name,
			test:  strings.TrimSpace(test),
			value: value,
		}, nil
	}
	return condition{}, fmt.Errorf("%q is not a condition this understands. Write it as %s",
		spec, conditionGrammar)
}

// matches runs the condition against one field's value, already flattened to
// text. Case is ignored throughout: a condition typed by a model against data
// typed by a person is never going to agree on it.
func (cond condition) matches(value string, present bool) bool {
	value = strings.TrimSpace(value)
	switch cond.test {
	case "is empty":
		return !present || value == ""
	case "is not empty":
		return present && value != ""
	case "is not":
		return !strings.EqualFold(value, cond.value)
	case "starts with":
		return strings.HasPrefix(strings.ToLower(value), strings.ToLower(cond.value))
	case "does not start with", "does not starts with":
		return !strings.HasPrefix(strings.ToLower(value), strings.ToLower(cond.value))
	case "contains":
		return strings.Contains(strings.ToLower(value), strings.ToLower(cond.value))
	case "does not contain", "does not contains":
		return !strings.Contains(strings.ToLower(value), strings.ToLower(cond.value))
	default:
		return strings.EqualFold(value, cond.value)
	}
}

// fieldText reads one field out of a record as text.
//
// A dotted path walks into an included relation, so "group.name is empty"
// works on a record whose group came back as an object. present is false when
// the path is not there at all, which is what lets "is empty" answer true for
// a field the API omitted rather than sent as null: a slice tagged omitempty
// sends no key, and a condition that could not see the difference would call
// a populated row empty.
func fieldText(record map[string]interface{}, path string) (string, bool) {
	var current interface{} = record
	for _, step := range strings.Split(path, ".") {
		step = strings.TrimSpace(step)
		holder, ok := current.(map[string]interface{})
		if !ok {
			return "", false
		}
		value, ok := holder[step]
		if !ok {
			return "", false
		}
		current = value
	}
	return valueText(current), true
}

func valueText(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		// An id or a count arrives as a float. Written back the way it was
		// typed, so 12 is "12" and not "12.000000".
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprintf("%v", typed)
		}
		return string(encoded)
	}
}

// scan collects the ids of every record matching the condition.
//
// It reads through the resource's own list route, which is what keeps the
// answer honest: rows this caller may not see are not in it, and an
// organisation scope applies without this code knowing there is one. search
// and filters are passed through so the server narrows first where it can,
// and the condition is applied to what comes back.
type scanResult struct {
	IDs       []string
	Scanned   int
	Total     int
	Truncated bool
}

func (s *Server) scan(c *gin.Context, entry Resource, cond condition, search string,
	filters map[string]interface{}) (scanResult, error) {

	var out scanResult
	seen := map[string]bool{}

	for page := 1; ; page++ {
		query := url.Values{}
		query.Set("page", strconv.Itoa(page))
		query.Set("page_size", "100")
		if search != "" {
			query.Set("search", search)
		}
		for name, value := range filters {
			query.Set(name, fmt.Sprintf("%v", value))
		}

		status, body := s.dispatch(c, http.MethodGet, entry.Path, query, nil)
		if status < 200 || status > 299 {
			return out, fmt.Errorf("reading %s answered %d: %s", entry.Name, status, body)
		}

		var envelope struct {
			Data []map[string]interface{} ` + backtick(`json:"data"`) + `
			Meta struct {
				Total int ` + backtick(`json:"total"`) + `
				Pages int ` + backtick(`json:"pages"`) + `
			} ` + backtick(`json:"meta"`) + `
		}
		if err := json.Unmarshal([]byte(body), &envelope); err != nil {
			return out, fmt.Errorf("reading %s: the list could not be understood: %w", entry.Name, err)
		}
		out.Total = envelope.Meta.Total

		for _, record := range envelope.Data {
			out.Scanned++
			value, present := fieldText(record, cond.field)
			if !cond.matches(value, present) {
				continue
			}
			id, _ := record["id"].(string)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			out.IDs = append(out.IDs, id)
		}

		if len(envelope.Data) == 0 || page >= envelope.Meta.Pages {
			return out, nil
		}
		if out.Scanned >= scanCeiling {
			out.Truncated = true
			return out, nil
		}
	}
}

// changeMatching is the runner behind change_matching_<resource>.
func (s *Server) changeMatching(c *gin.Context, entry Resource, args map[string]interface{}) map[string]interface{} {
	cond, err := parseCondition(stringArg(args, "where", ""))
	if err != nil {
		return text(err.Error(), true)
	}
	if known, ok := knownField(entry, cond.field); !ok {
		return text(fmt.Sprintf("%s has no field called %q. Its fields are: %s. "+
			"Call describe_%s to see their types.",
			entry.Name, cond.field, strings.Join(known, ", "), entry.Name), true)
	}

	preview, _ := args["preview"].(bool)

	patch, _ := args["patch"].(map[string]interface{})
	if len(patch) == 0 && !preview {
		return text("patch is required: the field values to write to every matching record. "+
			"To see what the condition selects without writing anything, call this with "+
			"preview set to true.", true)
	}

	search := stringArg(args, "search", "")
	filters, _ := args["filters"].(map[string]interface{})

	found, err := s.scan(c, entry, cond, search, filters)
	if err != nil {
		return text(err.Error(), true)
	}

	answer := map[string]interface{}{
		"resource": entry.Name,
		"where":    strings.TrimSpace(cond.field + " " + cond.test + " " + cond.value),
		"scanned":  found.Scanned,
		"matched":  len(found.IDs),
	}
	if found.Total > 0 {
		answer["in_table"] = found.Total
	}
	if found.Truncated {
		answer["warning"] = fmt.Sprintf("stopped after reading %d records, so there may be "+
			"matches this did not see. Narrow it with search or filters and run it again.",
			found.Scanned)
	}

	if len(found.IDs) == 0 {
		answer["changed"] = 0
		answer["note"] = "nothing matched, so nothing was written."
		return jsonText(answer)
	}

	if preview {
		answer["changed"] = 0
		answer["note"] = "preview only: nothing was written. Call again without preview to " +
			"write the patch to these records."
		answer["first_ids"] = firstFew(found.IDs, 5)
		return jsonText(answer)
	}

	// The write, in batches the API's own cap allows. A batch that fails stops
	// the run: the batches before it are already written and saying so is the
	// only honest answer, because a loop that carries on past an error reports
	// a total nobody can act on.
	changed := 0
	batches := 0
	for _, batch := range chunkIDs(found.IDs, bulkBatch) {
		body, err := json.Marshal(map[string]interface{}{
			"action": "patch",
			"ids":    batch,
			"patch":  patch,
		})
		if err != nil {
			return text("the request could not be built: "+err.Error(), true)
		}
		status, out := s.dispatch(c, http.MethodPost, entry.Path+"/bulk", nil, body)
		if status < 200 || status > 299 {
			answer["changed"] = changed
			answer["batches"] = batches
			answer["failed_after"] = changed
			answer["error"] = fmt.Sprintf("batch %d of %d was refused with %d: %s",
				batches+1, (len(found.IDs)+bulkBatch-1)/bulkBatch, status, out)
			return jsonText(answer)
		}
		batches++
		changed += affectedCount(out, len(batch))
	}

	answer["changed"] = changed
	answer["batches"] = batches
	if changed < len(found.IDs) {
		answer["note"] = fmt.Sprintf("%d of %d matching records were written. The rest were "+
			"skipped by the resource itself, usually because a value was already what the "+
			"patch sets.", changed, len(found.IDs))
	}
	return jsonText(answer)
}

// affectedCount reads the count out of a bulk response, falling back to the
// batch size. The fallback matters: a count that silently reads as zero turns
// a successful write into a report of nothing happening.
func affectedCount(body string, fallback int) int {
	var envelope struct {
		Data struct {
			Affected *int ` + backtick(`json:"affected"`) + `
		} ` + backtick(`json:"data"`) + `
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil || envelope.Data.Affected == nil {
		return fallback
	}
	return *envelope.Data.Affected
}

// knownField says whether a resource has this field, and lists what it does
// have when it does not. A dotted path is checked on its first step only,
// because what comes after it belongs to a related record this does not hold
// the shape of.
func knownField(entry Resource, path string) ([]string, bool) {
	described, err := describe(entry)
	if err != nil || len(described.Fields) == 0 {
		// No shape to check against is not a reason to refuse: the scan will
		// simply match nothing, which says the same thing with real data.
		return nil, true
	}
	head := strings.TrimSpace(strings.SplitN(path, ".", 2)[0])

	names := make([]string, 0, len(described.Fields))
	for _, f := range described.Fields {
		if strings.EqualFold(f.Name, head) {
			return nil, true
		}
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names, false
}

func chunkIDs(ids []string, size int) [][]string {
	if size < 1 {
		size = 1
	}
	var out [][]string
	for start := 0; start < len(ids); start += size {
		end := start + size
		if end > len(ids) {
			end = len(ids)
		}
		out = append(out, ids[start:end])
	}
	return out
}

func firstFew(ids []string, most int) []string {
	if len(ids) <= most {
		return ids
	}
	return ids[:most]
}
`
}
