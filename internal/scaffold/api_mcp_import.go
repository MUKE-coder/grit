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
	"strings"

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
				"with it. Tables: " + strings.Join(names, ", ") + ".",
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
						"Use the spreadsheet's column names exactly as given.",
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

	built, report, err := buildImportCSV(file, targets, mapping)
	if err != nil {
		return text(err.Error(), true)
	}
	if report.Rows == 0 {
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
	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return text(body, false)
	}
	return text(string(encoded), false)
}

// importReport is what to tell the model about a file it never saw.
type importReport struct {
	Total    int
	Rows     int
	Empty    int
	Filled   []string
	Unmapped []string
	Missing  []string
}

// buildImportCSV rewrites the attached file into the shape the resource's own
// import reads.
//
// Column by column rather than row by row: every output row has exactly the
// target headers in exactly their order, whatever the source had, so a file
// with 39 columns in an order nobody chose becomes three in the order the
// import expects.
func buildImportCSV(file *AttachedFile, targets []string, mapping map[string]interface{}) ([]byte, importReport, error) {
	var report importReport

	reader := csv.NewReader(strings.NewReader(file.Content))
	// A Google Contacts export has rows with fewer trailing commas than the
	// header. Refusing the file over that would be correct and useless.
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, report, fmt.Errorf("%s could not be read as a spreadsheet: %w", file.Name, err)
	}
	if len(records) < 2 {
		return nil, report, fmt.Errorf("%s has no rows under its header", file.Name)
	}

	headers := records[0]
	index := make(map[string]int, len(headers))
	for i, name := range headers {
		index[normaliseHeader(name)] = i
	}

	// Resolve the mapping once, against the real header row, so a column the
	// model invented is reported rather than silently filling with nothing.
	type plan struct {
		target string
		parts  []importPart
	}
	var plans []plan
	seenMissing := map[string]bool{}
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

		parts := parseMapping(spec)
		resolved := make([]importPart, 0, len(parts))
		usable := false
		for _, part := range parts {
			if part.literal {
				resolved = append(resolved, part)
				usable = true
				continue
			}
			column, found := index[normaliseHeader(part.text)]
			if !found {
				if !seenMissing[part.text] {
					seenMissing[part.text] = true
					report.Missing = append(report.Missing, part.text)
				}
				continue
			}
			resolved = append(resolved, importPart{column: column})
			usable = true
		}
		if !usable {
			report.Unmapped = append(report.Unmapped, target)
		} else {
			report.Filled = append(report.Filled, target)
		}
		plans = append(plans, plan{target: target, parts: resolved})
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
	for _, record := range records[1:] {
		report.Total++
		anything := false
		for i, p := range plans {
			value := ""
			pieces := make([]string, 0, len(p.parts))
			for _, part := range p.parts {
				piece := part.text
				if !part.literal {
					if part.column < len(record) {
						piece = record[part.column]
					} else {
						piece = ""
					}
				}
				if piece = strings.TrimSpace(piece); piece != "" {
					pieces = append(pieces, piece)
				}
			}
			value = strings.Join(pieces, " ")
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

// parseMapping reads: First Name + Last Name, and: "Mr" + Last Name
//
// Split on +, trim, and a quoted piece is used as written. Pieces are joined
// with a single space and empty ones are dropped, so a row with no middle
// name does not come out with two spaces in it.
func parseMapping(spec string) []importPart {
	var parts []importPart
	for _, piece := range strings.Split(spec, "+") {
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
	return parts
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

func sheet() *AttachedFile {
	return &AttachedFile{Name: "contacts.csv", Content: contactsExport}
}

func TestTwoColumnsAreJoinedIntoOne(t *testing.T) {
	built, report, err := buildImportCSV(sheet(), []string{"name", "email"}, map[string]interface{}{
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
	built, _, err := buildImportCSV(sheet(), []string{"name"}, map[string]interface{}{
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
	_, report, err := buildImportCSV(sheet(), []string{"name", "phone"}, map[string]interface{}{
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
	_, _, err := buildImportCSV(sheet(), []string{"name"}, map[string]interface{}{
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
	built, report, err := buildImportCSV(sheet(), []string{"name", "notes"}, map[string]interface{}{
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
	built, _, err := buildImportCSV(sheet(), []string{"name"}, map[string]interface{}{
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
		built, report, err := buildImportCSV(sheet(), []string{"email"}, map[string]interface{}{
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
	_, report, err := buildImportCSV(sheet(), []string{"email"}, map[string]interface{}{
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
	if _, _, err := buildImportCSV(only, []string{"name"}, map[string]interface{}{"name": "First Name"}); err == nil {
		t.Fatal("a file with no rows under its header was accepted")
	}
}

// A real export has rows with fewer trailing commas than the header. Refusing
// the file over that would be correct and useless.
func TestARaggedRowIsReadRatherThanRefused(t *testing.T) {
	ragged := &AttachedFile{Name: "ragged.csv", Content: "a,b,c\none,two\n"}
	built, report, err := buildImportCSV(ragged, []string{"first"}, map[string]interface{}{"first": "a"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Rows != 1 || !strings.Contains(string(built), "one") {
		t.Errorf("the short row was not read: rows=%d built=%q", report.Rows, string(built))
	}
}
`
}
