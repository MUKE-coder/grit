package scaffold

// The import tool.
//
// A spreadsheet somebody attaches to a conversation is usually not shaped
// like the table they want it in. A Google Contacts export is 39 columns
// called things like "E-mail 1 - Value" and "Phone 1 - Value", and the table
// has three called name, email and phone. Somebody attaching that file and
// saying "import these" is asking for exactly one thing to be worked out,
// the mapping, and that is the one part of the job a model is good at.
//
// Everything after the mapping is the part a model is bad at. 1,766 rows is
// 1,766 tool calls against a twenty-step budget, so it cannot finish; what it
// does instead is import the dozen rows it was shown and report success,
// which is worse than failing. So the rows never go near it. The model writes
// a mapping, and the server streams the whole file through the resource's own
// CSV import: the same route the import screen posts to, with the same
// validation, the same organisation scope, the same per-row errors and the
// same background job.

// apiMCPImportGo emits internal/mcp/import.go.
func apiMCPImportGo() string {
	return `package mcp

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
)

// importTools are offered only when both halves are present: something that
// can read an attached file, and at least one resource with an import route.
// A tool that cannot work is worse than a missing one, because an agent
// cannot tell a broken tool from a refusal.
func (s *Server) importTools() []tool {
	if s.file == nil {
		return nil
	}

	var importable []Resource
	for _, entry := range Registered() {
		if s.serves(http.MethodPost, entry.Path+"/import") {
			importable = append(importable, entry)
		}
	}
	if len(importable) == 0 {
		return nil
	}
	sort.Slice(importable, func(i, j int) bool { return importable[i].Name < importable[j].Name })

	names := make([]string, 0, len(importable))
	for _, entry := range importable {
		names = append(names, entry.Name)
	}

	return []tool{
		{
			Name: "import_rows",
			Description: "Put every row of an attached spreadsheet into a table, in one call. " +
				"Use this whenever somebody attaches a file and asks for its rows to be " +
				"added, imported, loaded or saved. You were shown a SAMPLE of the file, not " +
				"the file: creating records one at a time from the sample imports only the " +
				"rows you saw and looks like it worked. This reads the whole file on the " +
				"server. Work out the mapping from the sample, because the file's column " +
				"names will not match the table's: call describe_<resource> first to see " +
				"what the table wants. The import validates every row and runs in the " +
				"background, so this returns a job id, not a result; call import_status " +
				"with it. A column in the wrong format is not a reason to give up: the " +
				"mapping can transform a value on its way in, and read_file and " +
				"file_column_report show you the real file rather than the sample. " +
				"To put every imported row into something that already exists, a group " +
				"or a category, pass its id in set rather than importing first and " +
				"patching after. " +
				"Tables: " + strings.Join(names, ", ") + ".",
			Writes: true,
			Schema: objectSchema(map[string]interface{}{
				"file_id": stringProp("The file_id given with the attachment."),
				"resource": stringProp("Which table. One of: " +
					strings.Join(names, ", ") + "."),
				"mapping": map[string]interface{}{
					"type": "object",
					"description": "The table's own column names, each set to the " +
						"spreadsheet column it comes from. Join two or more with + and " +
						"they are combined with a space, so a mapping of " +
						"{\"name\": \"First Name + Last Name\", \"phone\": \"Phone 1 - Value\"} " +
						"makes one name out of two columns. Quote a part to use it " +
						"literally. Leave a table column out and it is left empty. " +
						"Use the spreadsheet's column names exactly as given. " +
						"Add | and a transform to change the value on its way in, as many " +
						"as you like, applied in order: " +
						"{\"phone\": \"Phone 1 - Value | phone:+256\", " +
						"\"email\": \"E-mail 1 - Value | lower\", " +
						"\"name\": \"First Name + Last Name | title\"}. " +
						"The transforms are: " +
						"trim; lower; upper; title; digits (keep only 0-9); slug; " +
						"prefix:text; suffix:text; replace:old=new; default:text (when the " +
						"value is empty); truncate:30; " +
						"phone:+256 (rewrite a number as +<country><subscriber>, so " +
						"0782 531818 becomes +256782531818, leaving a number that already " +
						"has its own + alone); " +
						"date (read a date and write it as the API wants it), or " +
						"date:DD/MM/YYYY when the file's spelling could be read two ways. " +
						"Use these rather than apologising for a column being in the wrong " +
						"format: a whole column of local phone numbers is one transform, " +
						"and file_column_report will tell you how many rows are in which " +
						"shape before you try.",
					"additionalProperties": map[string]interface{}{"type": "string"},
				},
				"rows": stringProp("Which rows of the file to send, as numbers and ranges: " +
					"1-120, or 340, or 900- for everything from row 900 on. Rows are " +
					"numbered from 1 under the header, the same way read_file reports " +
					"them. Every row if left out. Use it when part of the file is already " +
					"in the table and sending it again would duplicate those rows."),
				"where": stringProp("Send only rows matching one condition, written the same " +
					"way as read_file's: " + conditionGrammar + "."),
				"set": map[string]interface{}{
					"type": "object",
					"description": "The same value written into every imported row, as " +
						"table column to value. This is how rows go in already belonging " +
						"to something: create the group first, then import with " +
						"{\"group_id\": \"<the new id>\"} here, and every row lands in " +
						"it. Without it the rows arrive unattached and have to be found " +
						"and patched afterwards. A column here does not come from the " +
						"file, so it needs no column in it.",
					"additionalProperties": map[string]interface{}{"type": "string"},
				},
			}, "file_id", "resource", "mapping"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.importRows(c, importable, args)
			},
		},
		{
			Name: "import_status",
			Description: "How an import started by import_rows is getting on: how many rows " +
				"have been processed, created, skipped and failed, and the first errors if " +
				"any row was rejected. An import of a few thousand rows takes seconds, so " +
				"it is usually worth one call before answering.",
			Method:  http.MethodGet,
			Pattern: "/api/" + apiVersion + "/imports/:id",
			Schema: objectSchema(map[string]interface{}{
				"job_id": stringProp("The job id import_rows returned."),
			}, "job_id"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				id := strings.TrimSpace(stringArg(args, "job_id", ""))
				if id == "" {
					return text("import_status needs the job_id that import_rows returned.", true)
				}
				return s.proxy(c, http.MethodGet, "/api/"+apiVersion+"/imports/"+id, nil, nil)
			},
		},
	}
}

func (s *Server) importRows(c *gin.Context, importable []Resource, args map[string]interface{}) map[string]interface{} {
	wanted := strings.TrimSpace(stringArg(args, "resource", ""))
	var entry Resource
	for _, candidate := range importable {
		if strings.EqualFold(candidate.Name, wanted) {
			entry = candidate
			break
		}
	}
	if entry.Name == "" {
		names := make([]string, 0, len(importable))
		for _, candidate := range importable {
			names = append(names, candidate.Name)
		}
		return text(fmt.Sprintf("There is no table called %q to import into. There is: %s.",
			wanted, strings.Join(names, ", ")), true)
	}

	fileID := strings.TrimSpace(stringArg(args, "file_id", ""))
	if fileID == "" {
		return text("import_rows needs the file_id given with the attachment.", true)
	}
	file, err := s.file(c, fileID)
	if err != nil || file == nil {
		return text("There is no attached file with that id in this conversation. "+
			"Use the file_id exactly as it was given.", true)
	}

	mapping, ok := args["mapping"].(map[string]interface{})
	if !ok || len(mapping) == 0 {
		return text("import_rows needs a mapping from the table's columns to the "+
			"spreadsheet's. Call describe_"+entry.Name+" to see what the table wants, "+
			"then map each column you can fill.", true)
	}

	// The resource's own template says what the import expects, so the
	// mapping is checked against the thing that will actually read the file
	// rather than against a list kept here.
	status, body := s.dispatch(c, http.MethodGet, entry.Path+"/import/template", nil, nil)
	if status < 200 || status > 299 {
		return text(fmt.Sprintf("Could not read what the %s import expects (the API answered %d).",
			entry.Name, status), true)
	}
	targets := splitCSVLine(body)
	if len(targets) == 0 {
		return text("The "+entry.Name+" import has no columns, which should not happen.", true)
	}

	selector := strings.TrimSpace(stringArg(args, "rows", ""))
	where := strings.TrimSpace(stringArg(args, "where", ""))

	// set is folded into the mapping as a quoted literal, which the mapping
	// language already understands. One code path rather than two: a constant
	// column and a column copied from the file are the same thing by the time
	// the CSV is written, and the report counts both the same way.
	constants, bad := foldConstants(args, mapping, targets)
	if bad != nil {
		return bad
	}

	built, report, err := buildImportCSV(file, targets, mapping, selector, where)
	if err != nil {
		return text(err.Error(), true)
	}
	if report.Rows == 0 {
		if report.Unselected > 0 && report.Unselected == report.Total {
			return text("No row of "+file.Name+" is both in rows and matched by where, so "+
				"nothing was imported. The file has "+strconv.Itoa(report.Total)+" rows "+
				"under its header.", true)
		}
		return text("Every row of "+file.Name+" came out empty under that mapping, so "+
			"nothing was imported. The mapping names columns that are not in the file, "+
			"or the columns it names have no values. The file's columns are: "+
			strings.Join(file.Headers, " | "), true)
	}

	status, body = s.dispatchUpload(c, entry.Path+"/import", "file", "mapped.csv", built)
	if status < 200 || status > 299 {
		return text(fmt.Sprintf("The %s import answered %d.\n\n%s", entry.Name, status, body), true)
	}

	// The job envelope, plus what was actually sent. A model that is told
	// only "started" reports that the whole file went in; one told 1,766 of
	// 1,766 rows and which columns were filled can say something true.
	summary := map[string]interface{}{
		"started":          true,
		"file":             file.Name,
		"resource":         entry.Name,
		"rows_sent":        report.Rows,
		"rows_in_file":     report.Total,
		"rows_empty":       report.Empty,
		"columns_filled":   report.Filled,
		"columns_unmapped": report.Unmapped,
		"job":              json.RawMessage(body),
	}
	if len(report.Missing) > 0 {
		summary["mapping_columns_not_in_file"] = report.Missing
	}
	if len(report.Applied) > 0 {
		summary["transforms_applied"] = report.Applied
	}
	if len(constants) > 0 {
		summary["same_in_every_row"] = constants
	}
	if report.Unselected > 0 {
		summary["rows_not_selected"] = report.Unselected
	}
	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return text(body, false)
	}
	return text(string(encoded), false)
}

// foldConstants turns the set argument into literal mapping entries.
//
// "Create a group called google contacts and import all contacts into it"
// used to be two steps with nothing joining them: the group was created, the
// rows went in with no group, and the follow-up that would have fixed it is
// the one that needed a condition it had no tool for. A constant column makes
// it one step, which is the step the person actually asked for.
//
// A value set on a column the import does not have is reported rather than
// dropped, because a row that quietly does not belong to the thing somebody
// named is the failure this exists to end.
func foldConstants(args map[string]interface{}, mapping map[string]interface{},
	targets []string) (map[string]string, map[string]interface{}) {

	raw, ok := args["set"].(map[string]interface{})
	if !ok || len(raw) == 0 {
		return nil, nil
	}

	known := map[string]string{}
	for _, target := range targets {
		known[normaliseHeader(target)] = target
	}

	applied := map[string]string{}
	var unknown []string
	for name, value := range raw {
		target, ok := known[normaliseHeader(name)]
		if !ok {
			unknown = append(unknown, name)
			continue
		}
		literal := strings.TrimSpace(fmt.Sprintf("%v", value))
		quoted, err := quoteLiteral(literal)
		if err != nil {
			return nil, text(fmt.Sprintf("the value set for %s cannot be used: %v",
				target, err), true)
		}
		mapping[target] = quoted
		applied[target] = literal
	}

	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, text(fmt.Sprintf("set names %s, which the import has no column "+
			"for. Its columns are: %s.",
			strings.Join(unknown, ", "), strings.Join(targets, ", ")), true)
	}
	return applied, nil
}

// quoteLiteral wraps a constant for the mapping language, which reads a part
// wrapped in matching quotes as a literal.
func quoteLiteral(value string) (string, error) {
	switch {
	case !strings.Contains(value, "'"):
		return "'" + value + "'", nil
	case !strings.Contains(value, "\""):
		return "\"" + value + "\"", nil
	default:
		return "", fmt.Errorf("it contains both kinds of quote, and the mapping language " +
			"has no way to write that")
	}
}

// importReport is what to tell the model about a file it never saw.
type importReport struct {
	Total      int
	Rows       int
	Empty      int
	Unselected int
	Filled     []string
	Unmapped   []string
	Missing    []string
	Applied    []string
}

// buildImportCSV rewrites the attached file into the shape the resource's own
// import reads.
//
// Column by column rather than row by row: every output row has exactly the
// target headers in exactly their order, whatever the source had, so a file
// with 39 columns in an order nobody chose becomes three in the order the
// import expects.
//
// selector and where narrow which source rows are sent. Both default to
// everything. They exist because the second attempt at an import is never the
// same as the first: 656 rows went in, 861 were rejected, and sending the
// file again would duplicate the 656.
func buildImportCSV(file *AttachedFile, targets []string, mapping map[string]interface{}, selector, where string) ([]byte, importReport, error) {
	var report importReport

	sh, err := readSheet(file)
	if err != nil {
		return nil, report, err
	}
	if len(sh.Rows) == 0 {
		return nil, report, fmt.Errorf("%s has no rows under its header", file.Name)
	}
	headers := sh.Headers

	chosen, err := parseRowSelector(selector)
	if err != nil {
		return nil, report, err
	}
	match, err := sh.parseWhere(where)
	if err != nil {
		return nil, report, err
	}

	// Resolve the mapping once, against the real header row, so a column the
	// model invented is reported rather than silently filling with nothing.
	type plan struct {
		target     string
		parts      []importPart
		transforms []transform
	}
	var plans []plan
	seenMissing := map[string]bool{}
	seenTransform := map[string]bool{}
	for _, target := range targets {
		raw, ok := mapping[target]
		if !ok {
			// Case and spacing differ often enough to be worth a second look
			// before giving up on a column.
			for key, value := range mapping {
				if normaliseHeader(key) == normaliseHeader(target) {
					raw, ok = value, true
					break
				}
			}
		}
		spec, _ := raw.(string)
		if !ok || strings.TrimSpace(spec) == "" {
			report.Unmapped = append(report.Unmapped, target)
			plans = append(plans, plan{target: target})
			continue
		}

		parts, transforms, err := parseMapping(spec)
		if err != nil {
			return nil, report, fmt.Errorf("the mapping for %s: %w", target, err)
		}
		resolved := make([]importPart, 0, len(parts))
		usable := false
		for _, part := range parts {
			if part.literal {
				resolved = append(resolved, part)
				usable = true
				continue
			}
			column := sh.column(part.text)
			if column < 0 {
				if !seenMissing[part.text] {
					seenMissing[part.text] = true
					report.Missing = append(report.Missing, part.text)
				}
				continue
			}
			resolved = append(resolved, importPart{column: column})
			usable = true
		}
		// A transform with nothing to work on is not a filled column: a
		// target mapped only to a column that is not in the file stays
		// unmapped even when it names three transforms.
		if !usable {
			report.Unmapped = append(report.Unmapped, target)
		} else {
			report.Filled = append(report.Filled, target)
			for _, t := range transforms {
				label := target + ": " + t.name
				if !seenTransform[label] {
					seenTransform[label] = true
					report.Applied = append(report.Applied, label)
				}
			}
		}
		plans = append(plans, plan{target: target, parts: resolved, transforms: transforms})
	}
	if len(report.Filled) == 0 {
		return nil, report, fmt.Errorf(
			"none of the mapping's columns are in %s. Its columns are: %s",
			file.Name, strings.Join(headers, " | "))
	}

	var out strings.Builder
	writer := csv.NewWriter(&out)
	if err := writer.Write(targets); err != nil {
		return nil, report, err
	}

	row := make([]string, len(targets))
	for number, record := range sh.Rows {
		report.Total++
		if !chosen(number+1) || !match(sh, record) {
			report.Unselected++
			continue
		}
		anything := false
		for i, p := range plans {
			pieces := make([]string, 0, len(p.parts))
			for _, part := range p.parts {
				piece := part.text
				if !part.literal {
					piece = sh.at(record, part.column)
				}
				if piece = strings.TrimSpace(piece); piece != "" {
					pieces = append(pieces, piece)
				}
			}
			value := strings.Join(pieces, " ")
			for _, t := range p.transforms {
				value = t.apply(value)
			}
			row[i] = value
			if value != "" {
				anything = true
			}
		}
		// A spreadsheet exported from an address book has blank rows in it,
		// and a row that maps to nothing is a row the import would reject
		// one at a time and report as a failure. Dropping it here is the
		// difference between "1,766 imported" and "1,766 imported, 212
		// failed" for a file that had 212 blank lines.
		if !anything {
			report.Empty++
			continue
		}
		if err := writer.Write(row); err != nil {
			return nil, report, err
		}
		report.Rows++
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, report, err
	}
	return []byte(out.String()), report, nil
}

// importPart is one piece of a mapping: a source column, or a literal.
type importPart struct {
	literal bool
	text    string
	column  int
}

// transform is one step applied to a value after its pieces are joined.
type transform struct {
	name string
	arg  string
}

// parseMapping reads: First Name + Last Name | title
//
// Everything before the first pipe says where the value comes from: columns
// and quoted literals joined with +, combined with a single space, empty
// pieces dropped, so a row with no middle name does not come out with two
// spaces in it. Everything after a pipe is a transform, applied in order.
//
// The transforms are the part added after the assistant, asked to fix 861
// rows of phone numbers in local format, answered that import_rows "only
// copies a column across as it is, with no way to reformat it". It was right.
// A mapping language that can only move a column can only import files that
// are already correct, which is not the kind of file anybody has.
func parseMapping(spec string) ([]importPart, []transform, error) {
	segments := strings.Split(spec, "|")

	var parts []importPart
	for _, piece := range strings.Split(segments[0], "+") {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		if len(piece) >= 2 {
			first, last := piece[0], piece[len(piece)-1]
			if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
				parts = append(parts, importPart{literal: true, text: piece[1 : len(piece)-1]})
				continue
			}
		}
		parts = append(parts, importPart{text: piece})
	}

	var transforms []transform
	for _, step := range segments[1:] {
		step = strings.TrimSpace(step)
		if step == "" {
			continue
		}
		name, arg := step, ""
		if at := strings.Index(step, ":"); at >= 0 {
			name, arg = strings.TrimSpace(step[:at]), strings.TrimSpace(step[at+1:])
		}
		name = strings.ToLower(name)
		if !knownTransform(name) {
			return nil, nil, fmt.Errorf("%q is not a transform. They are: %s",
				name, strings.Join(transformNames, ", "))
		}
		transforms = append(transforms, transform{name: name, arg: strings.Trim(arg, "\"'")})
	}
	return parts, transforms, nil
}

// transformNames is the whole list, in the order the description lists them.
var transformNames = []string{
	"trim", "lower", "upper", "title", "digits", "slug",
	"prefix", "suffix", "replace", "default", "truncate", "phone", "date",
}

func knownTransform(name string) bool {
	for _, known := range transformNames {
		if known == name {
			return true
		}
	}
	return false
}

// apply runs one transform. A transform never fails: a value it cannot make
// sense of is left as it is, and the import's own validation then rejects
// that row with a message about the value rather than about the mapping.
func (t transform) apply(value string) string {
	switch t.name {
	case "trim":
		return strings.TrimSpace(value)
	case "lower":
		return strings.ToLower(value)
	case "upper":
		return strings.ToUpper(value)
	case "title":
		return titleCase(value)
	case "digits":
		return keepDigits(value)
	case "slug":
		return slugify(value)
	case "prefix":
		if value == "" {
			return value
		}
		return t.arg + value
	case "suffix":
		if value == "" {
			return value
		}
		return value + t.arg
	case "replace":
		old, now, found := strings.Cut(t.arg, "=")
		if !found {
			return value
		}
		return strings.ReplaceAll(value, old, now)
	case "default":
		if value == "" {
			return t.arg
		}
		return value
	case "truncate":
		limit, err := strconv.Atoi(t.arg)
		if err != nil || limit < 0 {
			return value
		}
		runes := []rune(value)
		if len(runes) <= limit {
			return value
		}
		return string(runes[:limit])
	case "phone":
		return internationalPhone(value, t.arg)
	case "date":
		return isoDate(value, t.arg)
	}
	return value
}

// internationalPhone rewrites a number into +<country><subscriber>.
//
// The one transform this was all built for. A Ugandan contacts export holds
// "0782 531818", "(070) 227-0589", "+256772123456" and "+905321112233" in one
// column, and a table that wants E.164 rejects two of those four. The country
// code is the one thing that cannot be worked out from the value, so it is
// the argument: phone:+256.
//
// A number that already carries a + is left with its own country code, so a
// foreign number in the file is not rewritten into the local one.
func internationalPhone(value, code string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	digits := keepDigits(value)
	if digits == "" {
		return value
	}

	code = strings.TrimSpace(code)
	code = strings.TrimPrefix(code, "+")
	code = keepDigits(code)

	// A + is a + wherever the brackets fall around it. A real export holds
	// "(+25471)3411817", and reading that as a local number would move it to
	// the wrong country rather than leave it alone.
	opening := strings.TrimLeft(value, " \t()[]-.")
	switch {
	case strings.HasPrefix(opening, "+"):
		return "+" + digits
	case strings.HasPrefix(digits, "00"):
		return "+" + strings.TrimPrefix(digits, "00")
	}
	if code == "" {
		// Nothing to prefix with, and inventing one would be worse than
		// leaving the row to be rejected with its own value in the message.
		return value
	}
	switch {
	case strings.HasPrefix(digits, "0"):
		return "+" + code + digits[1:]
	case strings.HasPrefix(digits, code):
		return "+" + digits
	}
	return "+" + code + digits
}

// isoDate parses a date and writes it back the way an API reads it.
//
// With no argument it accepts only the spellings that cannot be read two
// ways. With one it is told the spelling, in the tokens somebody can see in
// the sample: DD/MM/YYYY, YYYY-MM-DD HH:mm:ss. That is the whole reason the
// argument exists: 03/04/2026 is two different days and no amount of guessing
// settles which, so the file's own header and sample have to settle it.
func isoDate(value, format string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"2006/01/02",
	}
	withTime := false
	if format != "" {
		layout, hasTime := dateLayout(format)
		if layout == "" {
			return value
		}
		layouts = []string{layout}
		withTime = hasTime
	}

	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err != nil {
			continue
		}
		if withTime || strings.Contains(layout, "15:04") {
			return parsed.Format(time.RFC3339)
		}
		return parsed.Format("2006-01-02")
	}
	return value
}

// dateTokens are what somebody writes a date format with, longest first so
// YYYY is not read as two YYs and MMM is not read as MM followed by M.
var dateTokens = []struct {
	token  string
	layout string
	clock  bool
}{
	{"YYYY", "2006", false},
	{"MMMM", "January", false},
	{"MMM", "Jan", false},
	{"DDDD", "Monday", false},
	{"DDD", "Mon", false},
	{"YY", "06", false},
	{"MM", "01", false},
	{"DD", "02", false},
	{"HH", "15", true},
	{"hh", "03", true},
	{"mm", "04", true},
	{"ss", "05", true},
	{"A", "PM", true},
}

// dateLayout turns DD/MM/YYYY into Go's own 02/01/2006. Anything that is not
// a token is copied across, so separators, commas and the word "of" survive.
func dateLayout(format string) (string, bool) {
	var b strings.Builder
	clock := false
	for i := 0; i < len(format); {
		matched := false
		for _, t := range dateTokens {
			if strings.HasPrefix(format[i:], t.token) {
				b.WriteString(t.layout)
				clock = clock || t.clock
				i += len(t.token)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(format[i])
			i++
		}
	}
	return b.String(), clock
}

// parseRowSelector reads "1-120,340,900-" as a test on a row number.
//
// Rows are numbered from 1, counting the first row under the header, which is
// how read_file reports them. An open end means "to the end of the file".
func parseRowSelector(spec string) (func(int) bool, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return func(int) bool { return true }, nil
	}

	type span struct{ from, to int }
	var spans []span
	for _, piece := range strings.Split(spec, ",") {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		from, to, ranged := strings.Cut(piece, "-")
		start, err := strconv.Atoi(strings.TrimSpace(from))
		if err != nil || start < 1 {
			return nil, fmt.Errorf("%q is not a row number. Write rows as 1-120, or "+
				"340, or 900- for everything from 900 on, separated by commas", piece)
		}
		end := start
		if ranged {
			to = strings.TrimSpace(to)
			if to == "" {
				end = 0 // open
			} else {
				end, err = strconv.Atoi(to)
				if err != nil || end < start {
					return nil, fmt.Errorf("%q is not a range of rows: its end is before "+
						"its start, or is not a number", piece)
				}
			}
		}
		spans = append(spans, span{from: start, to: end})
	}
	if len(spans) == 0 {
		return func(int) bool { return true }, nil
	}

	return func(number int) bool {
		for _, s := range spans {
			if number >= s.from && (s.to == 0 || number <= s.to) {
				return true
			}
		}
		return false
	}, nil
}

// keepDigits drops everything that is not 0-9.
func keepDigits(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// titleCase upper-cases the first letter of each word and lowers the rest, so
// a column of SHOUTED names comes out readable. Deliberately simple: it is
// for names and place names, and it will get McDonald wrong.
func titleCase(value string) string {
	words := strings.Fields(strings.ToLower(value))
	for i, word := range words {
		runes := []rune(word)
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

// slugify is lowercase, with runs of anything that is not a letter or a digit
// becoming a single hyphen.
func slugify(value string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(value) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteRune('-')
				dash = true
			}
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// normaliseHeader is how two spellings of one column name are matched.
//
// "E-mail 1 - Value" and "email 1 value" are the same column. A model asked
// to quote a header back exactly does it most of the time, and the times it
// does not are punctuation and case.
func normaliseHeader(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// splitCSVLine reads the header row out of a template response.
func splitCSVLine(body string) []string {
	line := strings.TrimSpace(body)
	if i := strings.IndexAny(line, "\r\n"); i != -1 {
		line = line[:i]
	}
	if line == "" {
		return nil
	}
	record, err := csv.NewReader(strings.NewReader(line)).Read()
	if err != nil {
		return nil
	}
	for i := range record {
		record[i] = strings.TrimSpace(record[i])
	}
	return record
}
`
}

// apiMCPImportTestGo is the mapping builder's own test, shipped into the
// project because what it protects is a silent wrong answer: a mapping
// naming a column the file does not have used to fill that column with
// nothing and report the import as having worked.
func apiMCPImportTestGo() string {
	return `package mcp

import (
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
)

// A Google Contacts export: columns in an order nobody chose, a name split in
// two, punctuation in the header a model will not quote back exactly, and a
// blank row at the end, which every real export has.
const contactsExport = "First Name,Middle Name,Last Name,E-mail 1 - Value,Phone 1 - Value,Organization Name\n" +
	"Ada,,Lovelace,ada@example.com,+256700000001,Analytical Engines\n" +
	"Alan,Mathison,Turing,alan@example.com,,\n" +
	",,,,,\n"

func contacts() *AttachedFile {
	return &AttachedFile{Name: "contacts.csv", Content: contactsExport}
}

// build is every test that does not care about row selection. The two empty
// strings are "every row" and "no condition".
func build(file *AttachedFile, targets []string, mapping map[string]interface{}) ([]byte, importReport, error) {
	return buildImportCSV(file, targets, mapping, "", "")
}

func TestTwoColumnsAreJoinedIntoOne(t *testing.T) {
	built, report, err := build(contacts(), []string{"name", "email"}, map[string]interface{}{
		"name":  "First Name + Last Name",
		"email": "E-mail 1 - Value",
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(built)), "\n")
	if len(rows) != 3 {
		t.Fatalf("expected a header and two rows, got %d: %q", len(rows), rows)
	}
	if rows[0] != "name,email" {
		t.Errorf("the header is not the target columns in order: %q", rows[0])
	}
	if rows[1] != "Ada Lovelace,ada@example.com" {
		t.Errorf("the two name columns were not joined: %q", rows[1])
	}
	if report.Empty != 1 {
		t.Errorf("the all-empty row should have been skipped, Empty=%d", report.Empty)
	}
	if report.Total != 3 || report.Rows != 2 {
		t.Errorf("Total=%d Rows=%d: the file has three rows, two of them with something in", report.Total, report.Rows)
	}
}

// The middle name is empty on row one and present on row two. Joining with a
// single space means row one must not come out with two.
func TestAnEmptyPieceDoesNotLeaveTwoSpaces(t *testing.T) {
	built, _, err := build(contacts(), []string{"name"}, map[string]interface{}{
		"name": "First Name + Middle Name + Last Name",
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(built)
	if !strings.Contains(text, "Ada Lovelace") {
		t.Errorf("the empty middle name was not dropped: %q", text)
	}
	if strings.Contains(text, "Ada  Lovelace") {
		t.Error("the empty middle name left two spaces in the name")
	}
	if !strings.Contains(text, "Alan Mathison Turing") {
		t.Errorf("all three pieces were not joined: %q", text)
	}
}

// The fault this file exists for. A column the model invented used to fill
// with nothing and be reported as filled, so a mapping that was wrong looked
// like an import that worked.
func TestAColumnTheFileDoesNotHaveIsReported(t *testing.T) {
	_, report, err := build(contacts(), []string{"name", "phone"}, map[string]interface{}{
		"name":  "First Name + Last Name",
		"phone": "Mobile Number",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Missing) != 1 || report.Missing[0] != "Mobile Number" {
		t.Errorf("the invented column was not reported: %v", report.Missing)
	}
	for _, filled := range report.Filled {
		if filled == "phone" {
			t.Error("phone was reported filled from a column the file does not have")
		}
	}
	unmapped := false
	for _, target := range report.Unmapped {
		if target == "phone" {
			unmapped = true
		}
	}
	if !unmapped {
		t.Errorf("phone should be unmapped: %v", report.Unmapped)
	}
}

func TestAMappingWithNothingInTheFileIsRefused(t *testing.T) {
	_, _, err := build(contacts(), []string{"name"}, map[string]interface{}{
		"name": "Full Name",
	})
	if err == nil {
		t.Fatal("a mapping naming no real column was accepted, so the import would have run on blank rows")
	}
	if !strings.Contains(err.Error(), "First Name") {
		t.Errorf("the refusal does not list the file's own columns, so the model cannot correct itself: %v", err)
	}
}

func TestATargetWithNoMappingIsLeftEmptyRatherThanRefused(t *testing.T) {
	built, report, err := build(contacts(), []string{"name", "notes"}, map[string]interface{}{
		"name": "First Name + Last Name",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(built), "name,notes\n") {
		t.Errorf("the unmapped target is not in the header, so the import's columns would not line up: %q", string(built))
	}
	if len(report.Unmapped) != 1 || report.Unmapped[0] != "notes" {
		t.Errorf("the unmapped target was not reported: %v", report.Unmapped)
	}
}

func TestAQuotedPieceIsUsedAsWritten(t *testing.T) {
	built, _, err := build(contacts(), []string{"name"}, map[string]interface{}{
		"name": "\"Dr\" + Last Name",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(built), "Dr Lovelace") {
		t.Errorf("the literal was treated as a column name: %q", string(built))
	}
}

// A model asked to quote a header back exactly does it most of the time, and
// the times it does not are punctuation and case.
func TestAHeaderIsMatchedThroughPunctuationAndCase(t *testing.T) {
	for _, spelling := range []string{"E-mail 1 - Value", "email 1 value", "EMAIL1VALUE", "e mail 1 - value"} {
		built, report, err := build(contacts(), []string{"email"}, map[string]interface{}{
			"email": spelling,
		})
		if err != nil {
			t.Errorf("%q: %v", spelling, err)
			continue
		}
		if len(report.Filled) != 1 {
			t.Errorf("%q did not match the column", spelling)
		}
		if !strings.Contains(string(built), "ada@example.com") {
			t.Errorf("%q matched but read nothing: %q", spelling, string(built))
		}
	}
}

// The mapping's key gets the same treatment, because a model writes "E-Mail"
// where the table says "email" often enough to matter.
func TestTheMappingKeyIsMatchedTheSameWay(t *testing.T) {
	_, report, err := build(contacts(), []string{"email"}, map[string]interface{}{
		"E-Mail": "E-mail 1 - Value",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Filled) != 1 || report.Filled[0] != "email" {
		t.Errorf("the key was not matched through its punctuation: %+v", report)
	}
}

func TestAFileWithOnlyAHeaderIsRefused(t *testing.T) {
	only := &AttachedFile{Name: "empty.csv", Content: "First Name,Last Name\n"}
	if _, _, err := build(only, []string{"name"}, map[string]interface{}{"name": "First Name"}); err == nil {
		t.Fatal("a file with no rows under its header was accepted")
	}
}

// A real export has rows with fewer trailing commas than the header. Refusing
// the file over that would be correct and useless.
func TestARaggedRowIsReadRatherThanRefused(t *testing.T) {
	ragged := &AttachedFile{Name: "ragged.csv", Content: "a,b,c\none,two\n"}
	built, report, err := build(ragged, []string{"first"}, map[string]interface{}{"first": "a"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Rows != 1 || !strings.Contains(string(built), "one") {
		t.Errorf("the short row was not read: rows=%d built=%q", report.Rows, string(built))
	}
}

// The transforms, and the fault they were written for.
//
// Asked why 861 of 1,578 rows had failed, the assistant answered that
// import_rows "only copies a column across as it is, with no way to reformat
// it or add a +256 prefix". Every case below is a column a real export had in
// a shape the table would not take.

func TestAPhoneInLocalFormatIsMadeInternational(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"0782 531818", "+256782531818"},
		{"(070) 227-0589", "+256702270589"},
		{"+256772123456", "+256772123456"},
		{"256772123456", "+256772123456"},
		{"00256772123456", "+256772123456"},
		// A foreign number keeps its own country code rather than being
		// rewritten into the local one.
		{"+90 532 111 2233", "+905321112233"},
		// A real export holds this. The + is behind a bracket, and reading
		// it as a local number would move it to the wrong country.
		{"(+25471)3411817", "+254713411817"},
		{"", ""},
		// Nothing to work with: left alone, so the import rejects the row
		// with a message about the value rather than about the mapping.
		{"n/a", "n/a"},
	}
	for _, c := range cases {
		got := transform{name: "phone", arg: "+256"}.apply(c.in)
		if got != c.want {
			t.Errorf("phone:+256 on %q gave %q, want %q", c.in, got, c.want)
		}
	}
}

func TestEachTransformDoesItsOneThing(t *testing.T) {
	cases := []struct {
		name, arg, in, want string
	}{
		{"trim", "", "  Ada  ", "Ada"},
		{"lower", "", "ADA@Example.COM", "ada@example.com"},
		{"upper", "", "ug", "UG"},
		{"title", "", "ADA LOVELACE", "Ada Lovelace"},
		{"digits", "", "(070) 227-0589", "0702270589"},
		{"slug", "", "Analytical Engines Ltd.", "analytical-engines-ltd"},
		{"prefix", "ACME-", "001", "ACME-001"},
		// A prefix on nothing is still nothing: an empty cell must not come
		// out as a value that was never in the file.
		{"prefix", "ACME-", "", ""},
		{"suffix", " Ltd", "Analytical Engines", "Analytical Engines Ltd"},
		{"replace", "Ltd=Limited", "Engines Ltd", "Engines Limited"},
		{"default", "unknown", "", "unknown"},
		{"default", "unknown", "Ada", "Ada"},
		{"truncate", "3", "Lovelace", "Lov"},
		{"truncate", "30", "Lovelace", "Lovelace"},
	}
	for _, c := range cases {
		got := transform{name: c.name, arg: c.arg}.apply(c.in)
		if got != c.want {
			t.Errorf("%s:%s on %q gave %q, want %q", c.name, c.arg, c.in, got, c.want)
		}
	}
}

func TestADateIsReadWithTheSpellingItWasGiven(t *testing.T) {
	// The whole reason the argument exists: this is the fourth of March in
	// one country and the third of April in another, and no guess settles it.
	day := transform{name: "date", arg: "DD/MM/YYYY"}.apply("03/04/2026")
	if day != "2026-04-03" {
		t.Errorf("DD/MM/YYYY read 03/04/2026 as %q", day)
	}
	month := transform{name: "date", arg: "MM/DD/YYYY"}.apply("03/04/2026")
	if month != "2026-03-04" {
		t.Errorf("MM/DD/YYYY read 03/04/2026 as %q", month)
	}
	// With no argument, only the spellings that cannot be read two ways.
	iso := transform{name: "date"}.apply("2026-04-03")
	if iso != "2026-04-03" {
		t.Errorf("an ISO date came back as %q", iso)
	}
	// A clock in the format means a timestamp comes out.
	stamp := transform{name: "date", arg: "DD/MM/YYYY HH:mm"}.apply("03/04/2026 14:30")
	if !strings.HasPrefix(stamp, "2026-04-03T14:30") {
		t.Errorf("a date with a time came back as %q", stamp)
	}
	// Something that is not a date at all is left alone rather than turned
	// into the zero time, which would be a date nobody put in the file.
	words := transform{name: "date"}.apply("sometime")
	if words != "sometime" {
		t.Errorf("an unparseable date was rewritten to %q", words)
	}
}

func TestTransformsRunInTheOrderTheyAreWritten(t *testing.T) {
	parts, transforms, err := parseMapping("Phone 1 - Value | digits | prefix:+256")
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].text != "Phone 1 - Value" {
		t.Fatalf("the source column was not read off the mapping: %+v", parts)
	}
	if len(transforms) != 2 || transforms[0].name != "digits" || transforms[1].name != "prefix" {
		t.Fatalf("the transforms are not in order: %+v", transforms)
	}
	value := "(070) 227-0589"
	for _, step := range transforms {
		value = step.apply(value)
	}
	if value != "+2560702270589" {
		t.Errorf("the pipeline gave %q", value)
	}
}

// A transform nobody implemented must be refused by name, not ignored. A
// mapping silently dropping a step produces a column that looks imported and
// is wrong in every row.
func TestAnUnknownTransformIsRefused(t *testing.T) {
	if _, _, err := parseMapping("First Name | capitalise"); err == nil {
		t.Fatal("an unknown transform was accepted")
	} else if !strings.Contains(err.Error(), "title") {
		t.Errorf("the error does not list the transforms that do exist: %v", err)
	}
	_, report, err := build(contacts(), []string{"name"}, map[string]interface{}{
		"name": "First Name | capitalise",
	})
	if err == nil {
		t.Fatalf("buildImportCSV accepted it: %+v", report)
	}
}

func TestATransformedColumnIsReportedAsApplied(t *testing.T) {
	built, report, err := build(contacts(), []string{"phone"}, map[string]interface{}{
		"phone": "Phone 1 - Value | phone:+256",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(built), "+256700000001") {
		t.Errorf("the phone did not survive the transform: %q", string(built))
	}
	found := false
	for _, applied := range report.Applied {
		if applied == "phone: phone" {
			found = true
		}
	}
	if !found {
		t.Errorf("the transform was not reported back: %+v", report.Applied)
	}
}

// Sending the file again after a partial import duplicates the rows that
// already went in. rows and where are the two ways of not doing that.

func TestOnlyTheSelectedRowsAreSent(t *testing.T) {
	built, report, err := buildImportCSV(contacts(), []string{"name"}, map[string]interface{}{
		"name": "First Name",
	}, "2", "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Rows != 1 {
		t.Fatalf("rows=2 sent %d rows", report.Rows)
	}
	if strings.Contains(string(built), "Ada") {
		t.Errorf("row 1 was sent although only row 2 was asked for: %q", string(built))
	}
	if !strings.Contains(string(built), "Alan") {
		t.Errorf("row 2 was not sent: %q", string(built))
	}
	if report.Unselected != 2 {
		t.Errorf("two rows should have been left out, Unselected=%d", report.Unselected)
	}
}

func TestARangeAndAnOpenEndAreBothRead(t *testing.T) {
	chosen, err := parseRowSelector("1-2,5,900-")
	if err != nil {
		t.Fatal(err)
	}
	for _, number := range []int{1, 2, 5, 900, 5000} {
		if !chosen(number) {
			t.Errorf("row %d should be selected", number)
		}
	}
	for _, number := range []int{3, 4, 6, 899} {
		if chosen(number) {
			t.Errorf("row %d should not be selected", number)
		}
	}
	if _, err := parseRowSelector("ten"); err == nil {
		t.Error("a row selector that is not numbers was accepted")
	}
	if _, err := parseRowSelector("9-2"); err == nil {
		t.Error("a range ending before it starts was accepted")
	}
}

func TestWhereNarrowsWhatIsSent(t *testing.T) {
	built, report, err := buildImportCSV(contacts(), []string{"name", "phone"}, map[string]interface{}{
		"name":  "First Name",
		"phone": "Phone 1 - Value",
	}, "", "Phone 1 - Value is empty")
	if err != nil {
		t.Fatal(err)
	}
	if report.Rows != 1 || !strings.Contains(string(built), "Alan") {
		t.Errorf("the row with no phone was not the one sent: rows=%d %q", report.Rows, string(built))
	}
}

// A condition naming a column the file does not have is a mistake worth
// stopping for: the alternative is an import of nothing, reported as an
// import of nothing, with no clue why.
func TestAConditionOnAnUnknownColumnIsRefused(t *testing.T) {
	_, _, err := buildImportCSV(contacts(), []string{"name"}, map[string]interface{}{
		"name": "First Name",
	}, "", "Mobile is empty")
	if err == nil {
		t.Fatal("a condition on a column that is not in the file was accepted")
	}
	if !strings.Contains(err.Error(), "Phone 1 - Value") {
		t.Errorf("the error does not say what the columns are: %v", err)
	}
}

// The second reported failure: a group created first, then an import that
// put every row in with no group. set is the column the file does not have.
func TestSetPutsTheSameValueInEveryRow(t *testing.T) {
	targets := []string{"name", "email", "group_id"}
	mapping := map[string]interface{}{
		"name":  "First Name + Last Name",
		"email": "E-mail 1 - Value",
	}
	args := map[string]interface{}{
		"set": map[string]interface{}{"group_id": "01a25f51-cc91-79bb"},
	}

	applied, bad := foldConstants(args, mapping, targets)
	if bad != nil {
		t.Fatalf("foldConstants refused a plain id: %v", bad)
	}
	if applied["group_id"] != "01a25f51-cc91-79bb" {
		t.Errorf("the report does not name the value: %v", applied)
	}

	built, report, err := build(contacts(), targets, mapping)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(built))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 2 {
		t.Fatal("no rows were written")
	}
	for i, row := range rows[1:] {
		if row[2] != "01a25f51-cc91-79bb" {
			t.Fatalf("row %d went in with group_id %q, so it would land unattached", i+1, row[2])
		}
	}
	// And it counts as a filled column, not an unmapped one, because the
	// summary is what the model reports back to the person.
	for _, name := range report.Unmapped {
		if name == "group_id" {
			t.Error("group_id is reported unmapped although set filled it")
		}
	}
}

// A value set on a column the import has no place for is the whole failure
// this guards: the rows would go in, and quietly not belong to anything.
func TestSetOnAColumnTheImportDoesNotHaveIsRefused(t *testing.T) {
	mapping := map[string]interface{}{"name": "First Name"}
	_, bad := foldConstants(map[string]interface{}{
		"set": map[string]interface{}{"group": "01a2"},
	}, mapping, []string{"name", "email"})
	if bad == nil {
		t.Fatal("set named a column the import has no place for and was accepted")
	}
	message := fmt.Sprintf("%v", bad)
	if !strings.Contains(message, "group") || !strings.Contains(message, "email") {
		t.Errorf("the refusal names neither the bad column nor the real ones: %s", message)
	}
}

// Header spelling is matched the same way a mapping key is, so "Group ID"
// and "group_id" are one column.
func TestSetMatchesAColumnThroughSpelling(t *testing.T) {
	mapping := map[string]interface{}{}
	applied, bad := foldConstants(map[string]interface{}{
		"set": map[string]interface{}{"Group ID": "01a2"},
	}, mapping, []string{"name", "group_id"})
	if bad != nil {
		t.Fatalf("refused a differently spelled column: %v", bad)
	}
	if applied["group_id"] != "01a2" {
		t.Errorf("Group ID did not resolve to group_id: %v", applied)
	}
	if mapping["group_id"] != "'01a2'" {
		t.Errorf("the mapping entry is %q, not a quoted literal", mapping["group_id"])
	}
}

func TestAValueWithAQuoteStillGoesIn(t *testing.T) {
	cases := map[string]string{
		"plain":       "'plain'",
		"it's":        "\"it's\"",
		` + "`" + `say "hi"` + "`" + `: ` + "`" + `'say "hi"'` + "`" + `,
	}
	for value, want := range cases {
		got, err := quoteLiteral(value)
		if err != nil {
			t.Errorf("quoteLiteral(%q): %v", value, err)
			continue
		}
		if got != want {
			t.Errorf("quoteLiteral(%q) = %q, want %q", value, got, want)
		}
	}
	if _, err := quoteLiteral(` + "`" + `it's "both"` + "`" + `); err == nil {
		t.Error("a value with both kinds of quote should be refused, not mangled")
	}
}

// set and a mapping for the same column: set wins, because it is the more
// specific instruction and a silent tie would be unexplainable.
func TestSetOverridesAMappingForTheSameColumn(t *testing.T) {
	mapping := map[string]interface{}{"group_id": "Group Membership"}
	if _, bad := foldConstants(map[string]interface{}{
		"set": map[string]interface{}{"group_id": "01a2"},
	}, mapping, []string{"group_id"}); bad != nil {
		t.Fatal(bad)
	}
	if mapping["group_id"] != "'01a2'" {
		t.Errorf("the mapping still reads %q", mapping["group_id"])
	}
}
`
}
