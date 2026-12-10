package scaffold

// The tools that read a file somebody attached.
//
// A file arrives in a conversation as a twelve-row sample, the real header
// row and the real row count. That is the right thing to put in a prompt: a
// 1,578-row contacts export is a quarter of a million tokens and the model
// does not need it to work out a mapping.
//
// It is the wrong thing to be the only thing. Asked why 861 of 1,578 rows had
// failed, the assistant answered: "I also can't read the full file, only the
// 12-row sample." It was right, and it had nothing to offer but a guess. The
// failures were phone numbers in local format, and the proportion of the file
// that was in local format is a fact about rows 13 to 1,578.
//
// So: read_file reads a window of the real file, with a filter, and
// file_column_report answers the question a window cannot, which is what the
// whole column looks like. Neither one can put the file in the prompt: the
// window is capped, and the report is counts rather than values. Both are
// read-only, and both are scoped by the same hook import_rows uses, so a file
// belonging to another conversation is not readable through either.

// apiMCPFileToolsGo emits internal/mcp/file_tools.go.
func apiMCPFileToolsGo() string {
	return `package mcp

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// maxFileWindow is the most rows read_file will return in one call.
//
// A cap rather than a page size: a model that asks for the whole file gets
// the first two hundred rows and is told how many there are, which is the
// honest answer. Two hundred rows of a contacts export is around 8,000
// tokens, which is affordable once and ruinous four times, and the filter is
// there so that four times is rarely the shape of the question.
const maxFileWindow = 200

// fileTools are offered only when something can read an attached file. A tool
// that answers "no such file" to every call is worse than a missing one.
func (s *Server) fileTools() []tool {
	if s.file == nil {
		return nil
	}

	return []tool{
		{
			Name: "read_file",
			Description: "Read rows from a file somebody attached. You were shown a SAMPLE " +
				"of the file in the conversation, not the file: this reads the real thing. " +
				"Use it when the sample is not enough to answer, when an import failed and " +
				"you need to see the rows that failed, or when somebody asks about rows you " +
				"were not shown. Returns at most " + strconv.Itoa(maxFileWindow) + " rows per call, " +
				"with their row numbers in the file. Narrow it with where and columns rather " +
				"than paging through a large file: to find out what a whole column looks " +
				"like, call file_column_report instead, which costs one call whatever the " +
				"size of the file.",
			Schema: objectSchema(map[string]interface{}{
				"file_id": stringProp("The file_id given with the attachment."),
				"offset": intProp("Which row of the file to start at, counting the first row " +
					"under the header as 1. Default 1."),
				"limit": intProp("How many rows to return. Default 25, most " +
					strconv.Itoa(maxFileWindow) + "."),
				"columns": stringProp("Which of the file's columns to return, comma separated, " +
					"using their names as given in the header. All of them if left out, which " +
					"on a wide export is a lot of text for no benefit."),
				"where": stringProp("Return only rows matching one condition, written as " +
					conditionGrammar + ". So: Phone 1 - Value is empty. Or: " +
					"E-mail 1 - Value contains @gmail.com. Or: Phone 1 - Value does not " +
					"start with +254."),
			}, "file_id"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.readFileRows(c, args)
			},
		},
		{
			Name: "file_column_report",
			Description: "What a whole column of an attached file actually holds, without " +
				"reading the rows: how many are filled, how many are blank, how many " +
				"different values there are, the commonest values, and the shapes the " +
				"values take with a count for each. The shapes are the useful part. A " +
				"phone column reported as 861 rows of 9999 999999 and 656 of " +
				"+999999999999 tells you, in one call, that most of the file is in local " +
				"format and exactly how many rows that is. Call this before an import " +
				"when a column has to be in a particular format, and after a failed one " +
				"to find out why.",
			Schema: objectSchema(map[string]interface{}{
				"file_id": stringProp("The file_id given with the attachment."),
				"columns": stringProp("Which columns to report on, comma separated. Every " +
					"column that has a value anywhere in the file if left out."),
			}, "file_id"),
			run: func(s *Server, c *gin.Context, args map[string]interface{}) map[string]interface{} {
				return s.reportFileColumns(c, args)
			},
		},
	}
}

// sheet is an attached file read as rows.
type sheet struct {
	Name    string
	Headers []string
	Rows    [][]string
}

// at returns one cell, or empty when the row stopped short. A Google Contacts
// export has rows with fewer trailing commas than the header, and refusing
// the file over that would be correct and useless.
func (sh *sheet) at(row []string, column int) string {
	if column < 0 || column >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[column])
}

// column finds a column by name, matched through punctuation and case, so
// "E-mail 1 - Value" and "email 1 value" are the same column.
func (sh *sheet) column(name string) int {
	want := normaliseHeader(name)
	for i, header := range sh.Headers {
		if normaliseHeader(header) == want {
			return i
		}
	}
	return -1
}

// readSheet parses an attached file. One reader for every tool that touches
// a file, so a file one tool can read is a file the others can read too.
func readSheet(file *AttachedFile) (*sheet, error) {
	reader := csv.NewReader(strings.NewReader(file.Content))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s could not be read as a spreadsheet: %w", file.Name, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("%s is empty", file.Name)
	}
	return &sheet{Name: file.Name, Headers: records[0], Rows: records[1:]}, nil
}

// openSheet is the two steps every file tool starts with: find the file this
// conversation is allowed to see, and read it.
func (s *Server) openSheet(c *gin.Context, args map[string]interface{}) (*sheet, map[string]interface{}) {
	id := strings.TrimSpace(stringArg(args, "file_id", ""))
	if id == "" {
		return nil, text("That needs the file_id given with the attachment.", true)
	}
	file, err := s.file(c, id)
	if err != nil || file == nil {
		return nil, text("There is no attached file with that id in this conversation. "+
			"Use the file_id exactly as it was given.", true)
	}
	sh, err := readSheet(file)
	if err != nil {
		return nil, text(err.Error(), true)
	}
	return sh, nil
}

func (s *Server) readFileRows(c *gin.Context, args map[string]interface{}) map[string]interface{} {
	sh, failure := s.openSheet(c, args)
	if failure != nil {
		return failure
	}

	wanted, unknown := sh.pick(stringArg(args, "columns", ""))
	if len(unknown) > 0 {
		return text("The file has no column called "+strings.Join(unknown, ", ")+
			". Its columns are: "+strings.Join(sh.Headers, " | "), true)
	}

	match, err := sh.parseWhere(stringArg(args, "where", ""))
	if err != nil {
		return text(err.Error(), true)
	}

	offset := intArg(args, "offset", 1)
	if offset < 1 {
		offset = 1
	}
	limit := intArg(args, "limit", 25)
	if limit < 1 {
		limit = 25
	}
	if limit > maxFileWindow {
		limit = maxFileWindow
	}

	matched := 0
	rows := []map[string]interface{}{}
	for number, record := range sh.Rows {
		if !match(sh, record) {
			continue
		}
		matched++
		if matched < offset {
			continue
		}
		if len(rows) >= limit {
			continue
		}
		row := map[string]interface{}{"_row": number + 1}
		for _, index := range wanted {
			row[sh.Headers[index]] = sh.at(record, index)
		}
		rows = append(rows, row)
	}

	names := make([]string, 0, len(wanted))
	for _, index := range wanted {
		names = append(names, sh.Headers[index])
	}

	answer := map[string]interface{}{
		"file":           sh.Name,
		"rows_in_file":   len(sh.Rows),
		"rows_matched":   matched,
		"rows_returned":  len(rows),
		"first_row_here": offset,
		"columns":        names,
		"rows":           rows,
	}
	if matched > offset-1+len(rows) {
		answer["more"] = "There are more matching rows. Call again with offset " +
			strconv.Itoa(offset+len(rows)) + ", or narrow it with where."
	}
	return jsonText(answer)
}

func (s *Server) reportFileColumns(c *gin.Context, args map[string]interface{}) map[string]interface{} {
	sh, failure := s.openSheet(c, args)
	if failure != nil {
		return failure
	}

	wanted, unknown := sh.pick(stringArg(args, "columns", ""))
	if len(unknown) > 0 {
		return text("The file has no column called "+strings.Join(unknown, ", ")+
			". Its columns are: "+strings.Join(sh.Headers, " | "), true)
	}
	asked := strings.TrimSpace(stringArg(args, "columns", "")) != ""

	reports := []map[string]interface{}{}
	for _, index := range wanted {
		report := sh.describeColumn(index)
		// A 39-column export is mostly empty columns, and listing forty
		// "0 filled" entries buries the three that matter. Asked for a
		// column by name, report it whatever is in it.
		if !asked && report["filled"] == 0 {
			continue
		}
		reports = append(reports, report)
	}

	return jsonText(map[string]interface{}{
		"file":         sh.Name,
		"rows_in_file": len(sh.Rows),
		"columns":      reports,
		"note": "shapes replace each digit with 9 and each letter with a, so two " +
			"rows written the same way count together.",
	})
}

// describeColumn is the counts for one column.
func (sh *sheet) describeColumn(index int) map[string]interface{} {
	filled, blank := 0, 0
	values := map[string]int{}
	shapes := map[string]int{}
	for _, record := range sh.Rows {
		value := sh.at(record, index)
		if value == "" {
			blank++
			continue
		}
		filled++
		values[value]++
		shapes[valueShape(value)]++
	}

	report := map[string]interface{}{
		"column":   sh.Headers[index],
		"filled":   filled,
		"blank":    blank,
		"distinct": len(values),
	}
	if filled > 0 {
		report["commonest"] = topCounts(values, 5)
		report["shapes"] = topCounts(shapes, 5)
	}
	return report
}

// valueShape is what a value looks like with its content taken out.
//
// Digits become 9 and letters become a, everything else stays, so
// "0782 531818" is 9999 999999 and "+256772123456" is +999999999999. Grouping
// a column by this is how "most of this file is in local format" becomes a
// number instead of an impression.
func valueShape(value string) string {
	var b strings.Builder
	runes := []rune(value)
	for i, r := range runes {
		if i >= 24 {
			b.WriteString("...")
			break
		}
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune('9')
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			b.WriteRune('a')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// topCounts is the commonest entries of a tally, most first, ties by value so
// two runs over the same file report the same thing.
func topCounts(tally map[string]int, most int) []map[string]interface{} {
	type entry struct {
		value string
		count int
	}
	entries := make([]entry, 0, len(tally))
	for value, count := range tally {
		entries = append(entries, entry{value: value, count: count})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].count != entries[j].count {
			return entries[i].count > entries[j].count
		}
		return entries[i].value < entries[j].value
	})
	if len(entries) > most {
		entries = entries[:most]
	}
	out := make([]map[string]interface{}, 0, len(entries))
	for _, e := range entries {
		value := e.value
		if len([]rune(value)) > 60 {
			value = string([]rune(value)[:60]) + "..."
		}
		out = append(out, map[string]interface{}{"value": value, "rows": e.count})
	}
	return out
}

// pick resolves a comma-separated list of column names to indexes. An empty
// list means every column, in the file's own order.
func (sh *sheet) pick(spec string) ([]int, []string) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		all := make([]int, 0, len(sh.Headers))
		for i := range sh.Headers {
			all = append(all, i)
		}
		return all, nil
	}

	var wanted []int
	var unknown []string
	seen := map[int]bool{}
	for _, name := range strings.Split(spec, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		index := sh.column(name)
		if index < 0 {
			unknown = append(unknown, name)
			continue
		}
		if !seen[index] {
			seen[index] = true
			wanted = append(wanted, index)
		}
	}
	return wanted, unknown
}

// whereTests are the conditions read_file accepts.
//
// This is conditionTests in match.go, over a spreadsheet instead of a table,
// and the two lists have to stay the same word for word: a model that has
// written a condition against a file writes the same sentence against the
// records, and a test that exists on one side only turns that into a refusal
// nobody can explain. A test in the scaffold reads both and fails if they
// drift.
var whereTests = conditionTests

// parseWhere turns "Phone 1 - Value is empty" into something to filter with.
//
// A tiny grammar on purpose. Anything bigger is a query language the model
// has to be taught, and anything smaller cannot express the one question
// worth asking of a file, which is which rows are not like the others.
func (sh *sheet) parseWhere(spec string) (func(*sheet, []string) bool, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return func(*sheet, []string) bool { return true }, nil
	}

	lower := strings.ToLower(spec)
	for _, test := range whereTests {
		at := strings.Index(lower, test)
		if at < 0 {
			continue
		}
		name := strings.TrimSpace(spec[:at])
		value := strings.TrimSpace(spec[at+len(test):])
		index := sh.column(name)
		if index < 0 {
			return nil, fmt.Errorf("the condition names a column called %q, which is not in %s. "+
				"Its columns are: %s", name, sh.Name, strings.Join(sh.Headers, " | "))
		}
		value = strings.Trim(value, "\"'")

		switch strings.TrimSpace(test) {
		case "is not empty":
			return func(sh *sheet, row []string) bool { return sh.at(row, index) != "" }, nil
		case "is empty":
			return func(sh *sheet, row []string) bool { return sh.at(row, index) == "" }, nil
		case "is not":
			return func(sh *sheet, row []string) bool {
				return !strings.EqualFold(sh.at(row, index), value)
			}, nil
		case "starts with":
			return func(sh *sheet, row []string) bool {
				return strings.HasPrefix(strings.ToLower(sh.at(row, index)), strings.ToLower(value))
			}, nil
		case "does not start with", "does not starts with":
			return func(sh *sheet, row []string) bool {
				return !strings.HasPrefix(strings.ToLower(sh.at(row, index)), strings.ToLower(value))
			}, nil
		case "contains":
			return func(sh *sheet, row []string) bool {
				return strings.Contains(strings.ToLower(sh.at(row, index)), strings.ToLower(value))
			}, nil
		case "does not contain", "does not contains":
			return func(sh *sheet, row []string) bool {
				return !strings.Contains(strings.ToLower(sh.at(row, index)), strings.ToLower(value))
			}, nil
		default:
			return func(sh *sheet, row []string) bool {
				return strings.EqualFold(sh.at(row, index), value)
			}, nil
		}
	}

	return nil, fmt.Errorf("%q is not a condition this understands. Write it as %s",
		spec, conditionGrammar)
}

// jsonText is an answer a model reads as JSON, falling back to the plainest
// thing that could be said if it somehow will not encode.
func jsonText(answer map[string]interface{}) map[string]interface{} {
	encoded, err := json.MarshalIndent(answer, "", "  ")
	if err != nil {
		return text(fmt.Sprintf("%v", answer), false)
	}
	return text(string(encoded), false)
}

`
}
