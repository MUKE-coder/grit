package scaffold

// apiMCPMatchTestGo emits internal/mcp/match_test.go.
//
// The cases are the ones from the conversation that produced the tool: a
// phone column sorted into two countries, a group that is empty on some rows
// and set on others, and a list long enough to need more than one batch.
func apiMCPMatchTestGo() string {
	return `package mcp

import (
	"strings"
	"testing"
)

// contact is one record as the list route returns it: JSON names, a nil for
// a relation that is not set, and a nested object for one that is.
func contact(name, phone string, group interface{}) map[string]interface{} {
	return map[string]interface{}{
		"id":       "id-" + name,
		"name":     name,
		"phone":    phone,
		"group_id": group,
	}
}

func matchOne(t *testing.T, spec string, record map[string]interface{}) bool {
	t.Helper()
	cond, err := parseCondition(spec)
	if err != nil {
		t.Fatalf("parseCondition(%q): %v", spec, err)
	}
	value, present := fieldText(record, cond.field)
	return cond.matches(value, present)
}

func TestTheConditionSortsTwoCountries(t *testing.T) {
	kenyan := contact("Alvin", "+254770351630", nil)
	ugandan := contact("Mary", "+256702895705", nil)

	if !matchOne(t, "phone starts with +254", kenyan) {
		t.Error("a +254 number should start with +254")
	}
	if matchOne(t, "phone starts with +254", ugandan) {
		t.Error("a +256 number should not start with +254")
	}

	// The half of the request that had no spelling before: the rest.
	if matchOne(t, "phone does not start with +254", kenyan) {
		t.Error("a +254 number is not one of the rest")
	}
	if !matchOne(t, "phone does not start with +254", ugandan) {
		t.Error("a +256 number is one of the rest")
	}
}

func TestEmptyIsAbsentOrNullOrBlank(t *testing.T) {
	for _, record := range []map[string]interface{}{
		contact("A", "+254700000000", nil),
		contact("B", "+254700000000", ""),
		{"id": "id-C", "name": "C"},
	} {
		if !matchOne(t, "group_id is empty", record) {
			t.Errorf("%v should read as having no group", record)
		}
		if matchOne(t, "group_id is not empty", record) {
			t.Errorf("%v should not read as having a group", record)
		}
	}

	set := contact("D", "+254700000000", "01a25f51")
	if matchOne(t, "group_id is empty", set) {
		t.Error("a record with a group is not empty")
	}
	if !matchOne(t, "group_id is not empty", set) {
		t.Error("a record with a group is not empty")
	}
}

func TestADottedPathReachesIntoARelation(t *testing.T) {
	record := contact("E", "+254700000000", nil)
	record["group"] = map[string]interface{}{"id": "01a2", "name": "Kenyan Friends"}

	if !matchOne(t, "group.name is Kenyan Friends", record) {
		t.Error("the dotted path should read the related record's name")
	}
	if !matchOne(t, "group.name contains kenyan", record) {
		t.Error("the comparison ignores case")
	}
	if matchOne(t, "group.missing is not empty", record) {
		t.Error("a path that is not there reads as empty, not as a match")
	}
}

func TestTheGrammarRefusesWhatItCannotRead(t *testing.T) {
	if _, err := parseCondition("phone"); err == nil {
		t.Fatal("a condition with no test should be refused")
	}
	if _, err := parseCondition("phone matches /254/"); err == nil {
		t.Fatal("a test this does not have should be refused")
	}
	// The refusal has to teach the next attempt, so it names the tests.
	_, err := parseCondition("phone matches /254/")
	for _, want := range []string{"is empty", "starts with", "does not contain"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not mention %q: %s", want, err)
		}
	}
}

func TestValuesBecomeTextTheWayTheyWereTyped(t *testing.T) {
	cases := []struct {
		value interface{}
		want  string
	}{
		{nil, ""},
		{"text", "text"},
		{true, "true"},
		{float64(12), "12"},
		{float64(12.5), "12.5"},
	}
	for _, tc := range cases {
		if got := valueText(tc.value); got != tc.want {
			t.Errorf("valueText(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

// A quoted value keeps its spaces and loses its quotes, because a group
// called "Kenyan Friends" is two words and a model will quote it.
func TestAQuotedValueKeepsItsSpaces(t *testing.T) {
	cond, err := parseCondition(` + "`" + `group.name is "Kenyan Friends"` + "`" + `)
	if err != nil {
		t.Fatal(err)
	}
	if cond.value != "Kenyan Friends" {
		t.Errorf("value = %q, want %q", cond.value, "Kenyan Friends")
	}
}

func TestTheBatcherCoversEveryID(t *testing.T) {
	ids := make([]string, 1452)
	for i := range ids {
		ids[i] = "id-" + strings.Repeat("x", i%3)
	}

	batches := chunkIDs(ids, bulkBatch)
	if len(batches) != 3 {
		t.Fatalf("1,452 ids in batches of %d should be 3 requests, got %d", bulkBatch, len(batches))
	}

	total := 0
	for _, batch := range batches {
		if len(batch) > bulkBatch {
			t.Errorf("a batch of %d is over the API's cap of %d", len(batch), bulkBatch)
		}
		total += len(batch)
	}
	if total != len(ids) {
		t.Errorf("the batches hold %d ids, not %d: some would never be written", total, len(ids))
	}

	if got := chunkIDs(nil, bulkBatch); got != nil {
		t.Errorf("no ids should be no batches, got %v", got)
	}
}

func TestTheItemBatcherCoversEveryRow(t *testing.T) {
	items := make([]interface{}, 1201)
	for i := range items {
		items[i] = map[string]interface{}{"name": "row"}
	}
	batches := chunkItems(items, bulkBatch)
	if len(batches) != 3 {
		t.Fatalf("1,201 rows should be 3 requests, got %d", len(batches))
	}
	total := 0
	for _, batch := range batches {
		total += len(batch)
	}
	if total != len(items) {
		t.Errorf("the batches hold %d rows, not %d", total, len(items))
	}
}

// A bulk response that cannot be read counts as the whole batch rather than
// as nothing: reporting zero for a write that happened is the worse error.
func TestTheAffectedCountFallsBackToTheBatch(t *testing.T) {
	if got := affectedCount(` + "`" + `{"data":{"affected":7}}` + "`" + `, 500); got != 7 {
		t.Errorf("affected = %d, want 7", got)
	}
	if got := affectedCount("not json", 500); got != 500 {
		t.Errorf("an unreadable answer should count the batch, got %d", got)
	}
	if got := affectedCount(` + "`" + `{"data":{}}` + "`" + `, 500); got != 500 {
		t.Errorf("an answer with no count should count the batch, got %d", got)
	}
	if got := affectedCount(` + "`" + `{"data":{"affected":0}}` + "`" + `, 500); got != 0 {
		t.Errorf("an explicit zero is a real zero, got %d", got)
	}
}
`
}
