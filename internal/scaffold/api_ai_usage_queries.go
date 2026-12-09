package scaffold

// The analytics screen's numbers, counted in the database.
//
// Every figure here is a count or a sum over rows the application wrote
// itself. There is no rate card, no estimate and no figure taken from a
// model's own account of what it did: a model that 404s ten times reports ten
// successes, and the whole point of this screen is to be the thing that does
// not.
//
// Cost is the one figure that can be absent. It is reported by the gateway or
// it is not shown, because a spend figure somebody puts in a budget has to
// come from whoever is charging.

// apiAIUsageQueriesGo emits internal/aiusage/analytics.go.
func apiAIUsageQueriesGo() string {
	return `package aiusage

import (
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Window is the period a screen is asking about.
type Window struct {
	Days int
	From time.Time
}

// NewWindow clamps the request to something a chart can draw.
func NewWindow(days int) Window {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	return Window{Days: days, From: time.Now().AddDate(0, 0, -days).Truncate(24 * time.Hour)}
}

// Totals is the row of figures at the top of the screen.
type Totals struct {
	Questions     int    ` + backtick(`json:"questions"`) + `
	Conversations int    ` + backtick(`json:"conversations"`) + `
	ToolCalls     int    ` + backtick(`json:"tool_calls"`) + `
	ToolCallsOK   int    ` + backtick(`json:"tool_calls_ok"`) + `
	FromAgents    int    ` + backtick(`json:"from_agents"`) + `
	InputTokens   int64  ` + backtick(`json:"input_tokens"`) + `
	OutputTokens  int64  ` + backtick(`json:"output_tokens"`) + `
	MedianMS      int    ` + backtick(`json:"median_ms"`) + `
	SlowestMS     int    ` + backtick(`json:"slowest_ms"`) + `
	// CostMicros is nil when no gateway reported a cost in this window.
	CostMicros *int64 ` + backtick(`json:"cost_micros,omitempty"`) + `
}

// Day is one bar.
type Day struct {
	Day        string ` + backtick(`json:"day"`) + `
	Questions  int    ` + backtick(`json:"questions"`) + `
	ToolCalls  int    ` + backtick(`json:"tool_calls"`) + `
	CostMicros int64  ` + backtick(`json:"cost_micros"`) + `
}

// ToolRow is one line of the tools table.
type ToolRow struct {
	Tool       string ` + backtick(`json:"tool"`) + `
	Calls      int    ` + backtick(`json:"calls"`) + `
	OK         int    ` + backtick(`json:"ok"`) + `
	FromAgents int    ` + backtick(`json:"from_agents"`) + `
	MedianMS   int    ` + backtick(`json:"median_ms"`) + `
}

// PersonRow is one line of the people table.
type PersonRow struct {
	UserID     string ` + backtick(`json:"user_id"`) + `
	Name       string ` + backtick(`json:"name"`) + `
	Email      string ` + backtick(`json:"email"`) + `
	Questions  int    ` + backtick(`json:"questions"`) + `
	ToolCalls  int    ` + backtick(`json:"tool_calls"`) + `
	CostMicros int64  ` + backtick(`json:"cost_micros"`) + `
}

// Report is the whole screen in one answer.
//
// One request rather than six, because six requests is six spinners and a
// page that reflows four times while somebody reads it.
type Report struct {
	Days    int         ` + backtick(`json:"days"`) + `
	Totals  Totals      ` + backtick(`json:"totals"`) + `
	ByDay   []Day       ` + backtick(`json:"by_day"`) + `
	Tools   []ToolRow   ` + backtick(`json:"tools"`) + `
	People  []PersonRow ` + backtick(`json:"people"`) + `
	Models  []ModelRow  ` + backtick(`json:"models"`) + `
	HasCost bool        ` + backtick(`json:"has_cost"`) + `
}

// ModelRow is one model's share of the window.
type ModelRow struct {
	Model      string ` + backtick(`json:"model"`) + `
	Provider   string ` + backtick(`json:"provider"`) + `
	Questions  int    ` + backtick(`json:"questions"`) + `
	CostMicros int64  ` + backtick(`json:"cost_micros"`) + `
}

// Build reads the window and returns the screen.
func Build(db *gorm.DB, w Window) (Report, error) {
	report := Report{Days: w.Days}

	var asks []struct {
		DurationMS   int
		InputTokens  int
		OutputTokens int
		CostMicros   *int64
		Conversation string
		UserID       string
		Model        string
		Provider     string
	}
	if err := db.Table("ai_usage").
		Select("duration_ms, input_tokens, output_tokens, cost_micros, conversation, user_id, model, provider").
		Where("kind = ? AND created_at >= ?", "ask", w.From).
		Find(&asks).Error; err != nil {
		return report, err
	}

	conversations := map[string]bool{}
	durations := make([]int, 0, len(asks))
	var cost int64
	for _, ask := range asks {
		report.Totals.Questions++
		report.Totals.InputTokens += int64(ask.InputTokens)
		report.Totals.OutputTokens += int64(ask.OutputTokens)
		if ask.Conversation != "" {
			conversations[ask.Conversation] = true
		}
		if ask.CostMicros != nil {
			report.HasCost = true
			cost += *ask.CostMicros
		}
		if ask.DurationMS > 0 {
			durations = append(durations, ask.DurationMS)
		}
	}
	report.Totals.Conversations = len(conversations)
	if report.HasCost {
		total := cost
		report.Totals.CostMicros = &total
	}
	report.Totals.MedianMS, report.Totals.SlowestMS = middleAndWorst(durations)

	var calls []struct {
		Tool       string
		OK         bool
		APIKeyID   string
		DurationMS int
	}
	if err := db.Table("ai_usage").
		Select("tool, ok, api_key_id, duration_ms").
		Where("kind = ? AND created_at >= ?", "tool", w.From).
		Find(&calls).Error; err != nil {
		return report, err
	}

	perTool := map[string]*ToolRow{}
	perToolTimes := map[string][]int{}
	for _, call := range calls {
		report.Totals.ToolCalls++
		if call.OK {
			report.Totals.ToolCallsOK++
		}
		if call.APIKeyID != "" {
			report.Totals.FromAgents++
		}
		row, ok := perTool[call.Tool]
		if !ok {
			row = &ToolRow{Tool: call.Tool}
			perTool[call.Tool] = row
		}
		row.Calls++
		if call.OK {
			row.OK++
		}
		if call.APIKeyID != "" {
			row.FromAgents++
		}
		perToolTimes[call.Tool] = append(perToolTimes[call.Tool], call.DurationMS)
	}
	for name, row := range perTool {
		row.MedianMS, _ = middleAndWorst(perToolTimes[name])
		report.Tools = append(report.Tools, *row)
	}
	sortToolsByCalls(report.Tools)

	report.ByDay = byDay(db, w)
	report.People = byPerson(db, w)
	report.Models = byModel(asks)

	// Empty, never nil. A nil slice marshals to JSON null, and the screen
	// reads rows.length on every one of these: a window with no activity in
	// it crashed the whole page to its error boundary, which is the state a
	// new installation is in on the day somebody first opens the screen.
	if report.ByDay == nil {
		report.ByDay = []Day{}
	}
	if report.Tools == nil {
		report.Tools = []ToolRow{}
	}
	if report.People == nil {
		report.People = []PersonRow{}
	}
	if report.Models == nil {
		report.Models = []ModelRow{}
	}
	return report, nil
}

// byDay counts questions, tool calls and cost per calendar day.
//
// Grouped in Go rather than in SQL, because date truncation is spelled three
// ways across SQLite, Postgres and MySQL and this table is small: a busy
// installation writes a few thousand rows a month.
func byDay(db *gorm.DB, w Window) []Day {
	var rows []struct {
		CreatedAt  time.Time
		Kind       string
		CostMicros *int64
	}
	if err := db.Table("ai_usage").
		Select("created_at, kind, cost_micros").
		Where("created_at >= ?", w.From).
		Find(&rows).Error; err != nil {
		return nil
	}

	byKey := map[string]*Day{}
	for _, row := range rows {
		key := row.CreatedAt.Format("2006-01-02")
		day, ok := byKey[key]
		if !ok {
			day = &Day{Day: key}
			byKey[key] = day
		}
		if row.Kind == "ask" {
			day.Questions++
		} else {
			day.ToolCalls++
		}
		if row.CostMicros != nil {
			day.CostMicros += *row.CostMicros
		}
	}

	// Every day in the window, including the empty ones: a chart that skips
	// quiet days makes a busy Monday look like a trend.
	out := make([]Day, 0, w.Days)
	for day := w.From; !day.After(time.Now()); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		if found, ok := byKey[key]; ok {
			out = append(out, *found)
			continue
		}
		out = append(out, Day{Day: key})
	}
	return out
}

func byPerson(db *gorm.DB, w Window) []PersonRow {
	var rows []struct {
		UserID     string
		Kind       string
		CostMicros *int64
	}
	if err := db.Table("ai_usage").
		Select("user_id, kind, cost_micros").
		Where("created_at >= ? AND user_id <> ?", w.From, "").
		Find(&rows).Error; err != nil {
		return nil
	}

	byID := map[string]*PersonRow{}
	for _, row := range rows {
		person, ok := byID[row.UserID]
		if !ok {
			person = &PersonRow{UserID: row.UserID}
			byID[row.UserID] = person
		}
		if row.Kind == "ask" {
			person.Questions++
		} else {
			person.ToolCalls++
		}
		if row.CostMicros != nil {
			person.CostMicros += *row.CostMicros
		}
	}
	if len(byID) == 0 {
		return nil
	}

	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	var people []struct {
		ID        string
		FirstName string
		LastName  string
		Email     string
	}
	// Names in one query. A lookup per row is how a screen with twelve people
	// on it makes thirteen queries.
	if err := db.Table("users").Select("id, first_name, last_name, email").
		Where("id IN ?", ids).Find(&people).Error; err == nil {
		for _, person := range people {
			if row, ok := byID[person.ID]; ok {
				row.Name = strings.TrimSpace(person.FirstName + " " + person.LastName)
				row.Email = person.Email
			}
		}
	}

	out := make([]PersonRow, 0, len(byID))
	for _, row := range byID {
		if row.Name == "" {
			// An account that has since been deleted still asked the
			// questions, and dropping the row would make the totals disagree
			// with the table under them.
			row.Name = "A deleted account"
		}
		out = append(out, *row)
	}
	sortPeopleByQuestions(out)
	return out
}

func byModel(asks []struct {
	DurationMS   int
	InputTokens  int
	OutputTokens int
	CostMicros   *int64
	Conversation string
	UserID       string
	Model        string
	Provider     string
}) []ModelRow {
	byName := map[string]*ModelRow{}
	for _, ask := range asks {
		if ask.Model == "" {
			continue
		}
		row, ok := byName[ask.Model]
		if !ok {
			row = &ModelRow{Model: ask.Model, Provider: ask.Provider}
			byName[ask.Model] = row
		}
		row.Questions++
		if ask.CostMicros != nil {
			row.CostMicros += *ask.CostMicros
		}
	}
	out := make([]ModelRow, 0, len(byName))
	for _, row := range byName {
		out = append(out, *row)
	}
	return out
}

// middleAndWorst is the median and the maximum.
//
// The median rather than the mean, because one question that waited on a
// cold model moves a mean and tells nobody what a normal question costs.
func middleAndWorst(values []int) (int, int) {
	if len(values) == 0 {
		return 0, 0
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)
	return sorted[len(sorted)/2], sorted[len(sorted)-1]
}

func sortToolsByCalls(rows []ToolRow) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Calls != rows[j].Calls {
			return rows[i].Calls > rows[j].Calls
		}
		return rows[i].Tool < rows[j].Tool
	})
}

func sortPeopleByQuestions(rows []PersonRow) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Questions != rows[j].Questions {
			return rows[i].Questions > rows[j].Questions
		}
		return rows[i].Name < rows[j].Name
	})
}
`
}

// apiAIUsageHandlerGo emits internal/handlers/ai_usage.go.
func apiAIUsageHandlerGo() string {
	return `package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/aiusage"
	"{{MODULE}}/internal/respond"
)

// AIUsageHandler serves the AI analytics screen.
type AIUsageHandler struct {
	DB *gorm.DB
}

// Report is GET /api/v1/ai/analytics?days=30.
//
// One request for the whole screen. Admin-only: it names who asked what and
// what it cost, which is the sort of thing a colleague should not be able to
// read about another colleague.
func (h *AIUsageHandler) Report(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	report, err := aiusage.Build(h.DB, aiusage.NewWindow(days))
	if err != nil {
		respond.Fail(c, respond.CodeInternalError, "The usage figures could not be read.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": report})
}
`
}

// apiAIUsageTestGo emits internal/aiusage/recorder_test.go.
func apiAIUsageTestGo() string {
	return `package aiusage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
)

func memoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	// Named after the test, because cache=shared makes one in-memory database
	// for the whole process: without the name the second test reads the first
	// one's rows and fails on numbers it never wrote. The name is needed for
	// the opposite reason too - a plain :memory: is per connection, so the
	// pool would let a write and a read land in different empty databases.
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	if err := db.AutoMigrate(&models.AIUsage{}); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	return db
}

// The screen's figures come from the rows, not from anybody's summary.
func TestBuildCountsWhatHappened(t *testing.T) {
	db := memoryDB(t)
	cost := int64(1500)

	rows := []models.AIUsage{
		{Kind: "ask", UserID: "u1", Conversation: "c1", DurationMS: 900, InputTokens: 100, OutputTokens: 20, CostMicros: &cost, Model: "anthropic/claude", Provider: "vercel", OK: true},
		{Kind: "ask", UserID: "u1", Conversation: "c1", DurationMS: 1100, InputTokens: 50, OutputTokens: 10, Model: "anthropic/claude", Provider: "vercel", OK: true},
		{Kind: "tool", UserID: "u1", Conversation: "c1", Tool: "list_blogs", OK: true, DurationMS: 12},
		{Kind: "tool", UserID: "u1", Conversation: "c1", Tool: "list_blogs", OK: true, DurationMS: 18},
		{Kind: "tool", APIKeyID: "k1", Tool: "create_blog", OK: false, Code: "FORBIDDEN", DurationMS: 5},
	}
	for i := range rows {
		rows[i].CreatedAt = time.Now()
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}

	report, err := Build(db, NewWindow(7))
	if err != nil {
		t.Fatalf("building: %v", err)
	}

	if report.Totals.Questions != 2 {
		t.Errorf("questions = %d, want 2", report.Totals.Questions)
	}
	if report.Totals.Conversations != 1 {
		t.Errorf("conversations = %d, want 1", report.Totals.Conversations)
	}
	if report.Totals.ToolCalls != 3 || report.Totals.ToolCallsOK != 2 {
		t.Errorf("tool calls = %d (%d ok), want 3 (2 ok)", report.Totals.ToolCalls, report.Totals.ToolCallsOK)
	}
	if report.Totals.FromAgents != 1 {
		t.Errorf("from agents = %d, want 1", report.Totals.FromAgents)
	}
	if report.Totals.InputTokens != 150 || report.Totals.OutputTokens != 30 {
		t.Errorf("tokens = %d in, %d out, want 150 and 30", report.Totals.InputTokens, report.Totals.OutputTokens)
	}

	// Cost is the gateway's figure for the one row that carried one, not an
	// estimate for the row that did not.
	if !report.HasCost || report.Totals.CostMicros == nil || *report.Totals.CostMicros != 1500 {
		t.Errorf("cost = %v, want 1500 micros", report.Totals.CostMicros)
	}

	if len(report.Tools) != 2 || report.Tools[0].Tool != "list_blogs" || report.Tools[0].Calls != 2 {
		t.Errorf("tools = %+v, want list_blogs first with 2 calls", report.Tools)
	}
	if len(report.People) != 1 || report.People[0].Questions != 2 {
		t.Errorf("people = %+v, want one person with 2 questions", report.People)
	}
}

// A window with nothing in it is a page of zeroes, not an error and not an
// empty chart: the days are still there.
func TestAnEmptyWindowStillHasItsDays(t *testing.T) {
	report, err := Build(memoryDB(t), NewWindow(7))
	if err != nil {
		t.Fatalf("building: %v", err)
	}
	if report.Totals.Questions != 0 {
		t.Errorf("questions = %d, want 0", report.Totals.Questions)
	}
	if len(report.ByDay) < 7 {
		t.Errorf("by day has %d entries, want at least 7 so the chart has an axis", len(report.ByDay))
	}
	if report.HasCost {
		t.Error("has_cost is true with no rows, so the screen would show a spend of zero as though it were measured")
	}
}

// The shape on the wire, not the shape in Go: the screen reads rows.length on
// every one of these lists, and a nil slice marshals to null rather than to
// an empty list. That crashed the whole page to its error boundary on any
// installation nobody had asked a question on yet, which is every one of them
// on the day the screen is first opened.
func TestAnEmptyWindowSendsEmptyListsNotNull(t *testing.T) {
	report, err := Build(memoryDB(t), NewWindow(7))
	if err != nil {
		t.Fatalf("building: %v", err)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}
	body := string(encoded)
	for _, key := range []string{"by_day", "tools", "people", "models"} {
		if strings.Contains(body, "\""+key+"\":null") {
			t.Errorf("%s is null in the JSON, want []: the screen reads its length and throws", key)
		}
	}
}
`
}
