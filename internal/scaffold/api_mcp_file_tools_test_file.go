package scaffold

// apiMCPFileToolsTestGo emits internal/mcp/file_tools_test.go.
//
// The window, the filter and the shape report, tested against a file with
// the two things that made the real one hard: a header nobody would quote
// back exactly, and one column holding the same kind of value written three
// different ways.
func apiMCPFileToolsTestGo() string {
	return `package mcp

import (
	"strings"
	"testing"
)

// Four rows, phones in three shapes, one blank email. Small enough to assert
// on, shaped like the 1,578-row export that prompted all of this.
const mixedExport = "First Name,Last Name,E-mail 1 - Value,Phone 1 - Value\n" +
	"Ada,Lovelace,ada@example.com,0782 531818\n" +
	"Alan,Turing,,+256772123456\n" +
	"Grace,Hopper,grace@example.com,(070) 227-0589\n" +
	"Edsger,Dijkstra,ed@example.com,0712 000111\n"

func mixed() *AttachedFile {
	return &AttachedFile{Name: "mixed.csv", Content: mixedExport}
}

func TestTheSheetReadsEveryRowUnderTheHeader(t *testing.T) {
	sh, err := readSheet(mixed())
	if err != nil {
		t.Fatal(err)
	}
	if len(sh.Rows) != 4 {
		t.Fatalf("read %d rows, want 4", len(sh.Rows))
	}
	if len(sh.Headers) != 4 {
		t.Fatalf("read %d headers, want 4", len(sh.Headers))
	}
}

// The header a model will not quote back exactly. Matching has to survive
// punctuation and case or every tool here refuses a file it can read.
func TestAColumnIsFoundThroughItsPunctuation(t *testing.T) {
	sh, err := readSheet(mixed())
	if err != nil {
		t.Fatal(err)
	}
	for _, spelling := range []string{"E-mail 1 - Value", "email 1 value", "EMAIL1VALUE"} {
		if sh.column(spelling) != 2 {
			t.Errorf("%q did not find the email column", spelling)
		}
	}
	if sh.column("Mobile") != -1 {
		t.Error("a column that is not in the file was found")
	}
}

func TestAShortRowReadsAsEmptyRatherThanPanicking(t *testing.T) {
	sh, err := readSheet(&AttachedFile{Name: "ragged.csv", Content: "a,b,c\none\n"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sh.at(sh.Rows[0], 2); got != "" {
		t.Errorf("a column past the end of the row gave %q", got)
	}
	if got := sh.at(sh.Rows[0], 0); got != "one" {
		t.Errorf("the first column gave %q", got)
	}
}

func TestEveryConditionSelectsWhatItSays(t *testing.T) {
	sh, err := readSheet(mixed())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		where string
		want  int
	}{
		{"", 4},
		{"E-mail 1 - Value is empty", 1},
		{"E-mail 1 - Value is not empty", 3},
		{"First Name is Ada", 1},
		{"First Name is not Ada", 3},
		{"Phone 1 - Value starts with +", 1},
		{"E-mail 1 - Value contains @example.com", 3},
		// Case is not part of the question anybody is asking.
		{"first name is ada", 1},
	}
	for _, c := range cases {
		match, err := sh.parseWhere(c.where)
		if err != nil {
			t.Errorf("%q: %v", c.where, err)
			continue
		}
		got := 0
		for _, row := range sh.Rows {
			if match(sh, row) {
				got++
			}
		}
		if got != c.want {
			t.Errorf("%q matched %d rows, want %d", c.where, got, c.want)
		}
	}
}

// "is not empty" must not be read as "is" with a value of "not empty", which
// is what a shortest-first match does and what makes the filter quietly
// return nothing.
func TestIsNotEmptyIsNotReadAsIs(t *testing.T) {
	sh, _ := readSheet(mixed())
	match, err := sh.parseWhere("E-mail 1 - Value is not empty")
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	for _, row := range sh.Rows {
		if match(sh, row) {
			got++
		}
	}
	if got != 3 {
		t.Errorf("matched %d rows, want 3", got)
	}
}

func TestAConditionThisCannotParseSaysSo(t *testing.T) {
	sh, _ := readSheet(mixed())
	if _, err := sh.parseWhere("First Name ~= Ada"); err == nil {
		t.Fatal("a condition with no recognised test was accepted")
	}
	if _, err := sh.parseWhere("Mobile is empty"); err == nil {
		t.Fatal("a condition on a column that is not in the file was accepted")
	}
}

// The reason file_column_report exists. One call has to be able to say that
// three of four phones are in local format, on a file of any size.
func TestTheShapeReportSeparatesLocalFromInternational(t *testing.T) {
	sh, err := readSheet(mixed())
	if err != nil {
		t.Fatal(err)
	}
	report := sh.describeColumn(3)
	if report["filled"] != 4 || report["blank"] != 0 {
		t.Errorf("filled=%v blank=%v, want 4 and 0", report["filled"], report["blank"])
	}
	shapes, ok := report["shapes"].([]map[string]interface{})
	if !ok || len(shapes) == 0 {
		t.Fatalf("no shapes reported: %+v", report)
	}
	counts := map[string]interface{}{}
	for _, shape := range shapes {
		counts[shape["value"].(string)] = shape["rows"]
	}
	if counts["9999 999999"] != 2 {
		t.Errorf("the two local numbers written the same way did not group: %+v", counts)
	}
	if counts["+999999999999"] != 1 {
		t.Errorf("the international number was not its own shape: %+v", counts)
	}
}

func TestABlankCellCountsAsBlankNotAsAShape(t *testing.T) {
	sh, _ := readSheet(mixed())
	report := sh.describeColumn(2)
	if report["filled"] != 3 || report["blank"] != 1 {
		t.Errorf("filled=%v blank=%v, want 3 and 1", report["filled"], report["blank"])
	}
}

func TestAShapeIsCutRatherThanRunningOn(t *testing.T) {
	long := strings.Repeat("a", 60)
	if got := valueShape(long); !strings.HasSuffix(got, "...") || len(got) > 32 {
		t.Errorf("a long value became a %d character shape: %q", len(got), got)
	}
}

func TestPickTakesTheNamedColumnsAndReportsTheRest(t *testing.T) {
	sh, _ := readSheet(mixed())

	all, unknown := sh.pick("")
	if len(all) != 4 || len(unknown) != 0 {
		t.Errorf("no list should mean every column: %v %v", all, unknown)
	}

	some, unknown := sh.pick("First Name, Phone 1 - Value")
	if len(some) != 2 || some[0] != 0 || some[1] != 3 {
		t.Errorf("the named columns came back as %v", some)
	}
	if len(unknown) != 0 {
		t.Errorf("nothing should be unknown: %v", unknown)
	}

	// Named twice is asked for once, in the order first given.
	twice, _ := sh.pick("Last Name, last name")
	if len(twice) != 1 {
		t.Errorf("a column named twice came back %d times", len(twice))
	}

	_, unknown = sh.pick("Mobile, Fax")
	if len(unknown) != 2 {
		t.Errorf("two unknown columns were reported as %v", unknown)
	}
}

// The counts are a report, so two runs over one file have to agree. A map
// iterated without sorting gives a different order every time, and a model
// told a different story twice stops trusting the tool.
func TestTheCommonestValuesAreStable(t *testing.T) {
	tally := map[string]int{"a": 2, "b": 2, "c": 9, "d": 1}
	first := topCounts(tally, 3)
	for i := 0; i < 20; i++ {
		again := topCounts(tally, 3)
		for n := range first {
			if first[n]["value"] != again[n]["value"] {
				t.Fatalf("the order changed between runs: %v then %v", first, again)
			}
		}
	}
	if first[0]["value"] != "c" {
		t.Errorf("the commonest value is not first: %v", first)
	}
	if first[1]["value"] != "a" || first[2]["value"] != "b" {
		t.Errorf("a tie was not broken by value: %v", first)
	}
}
`
}
