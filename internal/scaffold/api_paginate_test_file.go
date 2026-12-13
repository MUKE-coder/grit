package scaffold

// apiPaginateTestGo emits internal/paginate/paginate_test.go.
//
// Cursor pagination shipped once before without working. The machinery was
// there, but nothing could reach it: cursor mode was a compile-time Config
// field no handler set, so the code was never run and the fact that page two
// came back identical to page one went unnoticed. These tests exist so that
// cannot happen quietly again.
func apiPaginateTestGo() string {
	return `package paginate

import (
	"fmt"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type widget struct {
	ID        string ` + "`" + `gorm:"primarykey;size:36"` + "`" + `
	Name      string
	Rank      int
	CreatedAt time.Time
}

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	// One connection. Every connection to ":memory:" gets its own empty
	// database, so a second one would silently see no rows at all.
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&widget{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// A page-numbered list repeated rows and skipped others once the table was
// big enough.
//
// The page query sorted by the requested column and stopped there, so rows
// sharing a value had no defined order and the database was free to return
// them differently for each query. Postgres does exactly that as soon as it
// plans a parallel external sort: the order of tied rows depends on which
// worker finished first. Measured on 500,000 rows with repeating names, the
// same row came back on two pages while another never appeared, with no error
// anywhere.
//
// Asserted on the SQL rather than on the rows, deliberately. SQLite returns
// ties in insertion order, so a test that walks the pages passes whether or
// not the tiebreaker is there, and would have gone on passing through the
// whole of this bug.
func TestPagesBreakTiesOnID(t *testing.T) {
	db := newDB(t)
	seed(t, db, 3)

	var orders []string
	if err := db.Callback().Query().After("gorm:query").Register("test:order", func(tx *gorm.DB) {
		sql := tx.Statement.SQL.String()
		if strings.Contains(sql, "LIMIT") && strings.Contains(sql, "ORDER BY") {
			orders = append(orders, sql[strings.Index(sql, "ORDER BY"):])
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	cfg := Config{Sortable: map[string]bool{"rank": true}}
	if _, err := List[widget](db.Model(&widget{}), Params{
		Page: 2, PageSize: 1, SortBy: "rank", SortOrder: "asc",
	}, cfg); err != nil {
		t.Fatalf("list: %v", err)
	}

	if len(orders) != 1 {
		t.Fatalf("expected one page query, saw %d: %q", len(orders), orders)
	}
	if !strings.HasPrefix(orders[0], "ORDER BY rank asc,id asc") {
		t.Errorf("page query ordered %q, want rank then id: without the second\n"+
			"column, tied rows have no defined order and pages repeat and skip", orders[0])
	}
}

// And sorting by id does not ask for it twice.
func TestSortingByIDDoesNotRepeatTheTiebreaker(t *testing.T) {
	db := newDB(t)
	seed(t, db, 3)

	var orders []string
	if err := db.Callback().Query().After("gorm:query").Register("test:order:id", func(tx *gorm.DB) {
		sql := tx.Statement.SQL.String()
		if strings.Contains(sql, "LIMIT") && strings.Contains(sql, "ORDER BY") {
			orders = append(orders, sql[strings.Index(sql, "ORDER BY"):])
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	cfg := Config{Sortable: map[string]bool{"id": true}}
	if _, err := List[widget](db.Model(&widget{}), Params{
		Page: 1, PageSize: 1, SortBy: "id", SortOrder: "asc",
	}, cfg); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(orders) == 1 && strings.Contains(orders[0], "id asc,id asc") {
		t.Errorf("ordered %q: id is already unique", orders[0])
	}
}

// seed inserts n rows with distinct, increasing created_at values.
//
// Distinct on purpose: rows written in the same instant are the case the id
// tiebreaker exists for, and TestCursorWalksTiedTimestamps covers that
// separately.
func seed(t *testing.T, db *gorm.DB, n int) {
	t.Helper()
	base := time.Now().Add(-time.Duration(n) * time.Minute)
	for i := 0; i < n; i++ {
		w := widget{
			ID:        pad(i),
			Name:      "w" + pad(i),
			Rank:      (i * 37) % 100,
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}
		if err := db.Create(&w).Error; err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
}

func pad(i int) string {
	s := "000" + itoa(i)
	return s[len(s)-4:]
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	out := ""
	for i > 0 {
		out = string(rune('0'+i%10)) + out
		i /= 10
	}
	return out
}

// walk pages all the way through with a cursor and returns what it saw.
func walk(t *testing.T, db *gorm.DB, cfg Config, p Params) []string {
	t.Helper()
	var seen []string
	cursor := ""
	for pages := 0; ; pages++ {
		if pages > 50 {
			t.Fatal("cursor never reported has_more=false; it is not advancing")
		}
		q := p
		q.Cursor = cursor
		q.CursorMode = true
		res, err := List[widget](db.Model(&widget{}), q, cfg)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		for _, w := range res.Data {
			seen = append(seen, w.Name)
		}
		if !res.Meta.HasMore {
			return seen
		}
		if res.Meta.NextCursor == "" {
			t.Fatal("has_more is true with no next_cursor: the walk cannot continue")
		}
		if res.Meta.NextCursor == cursor {
			t.Fatal("next_cursor did not change between pages")
		}
		cursor = res.Meta.NextCursor
	}
}

func assertUnique(t *testing.T, seen []string, want int) {
	t.Helper()
	if len(seen) != want {
		t.Errorf("saw %d rows, want %d", len(seen), want)
	}
	uniq := map[string]bool{}
	for _, s := range seen {
		if uniq[s] {
			t.Errorf("row %q came back on more than one page", s)
		}
		uniq[s] = true
	}
	if len(uniq) != want {
		t.Errorf("saw %d distinct rows, want %d", len(uniq), want)
	}
}

// The default sort is a timestamp, which is where this broke: the cursor
// encodes an RFC3339 string, and comparing a datetime column against text
// matches every row in SQLite, so page two was page one forever.
func TestCursorWalksEveryRowOnce(t *testing.T) {
	db := newDB(t)
	seed(t, db, 47)

	cfg := Config{Sortable: map[string]bool{"created_at": true, "rank": true}}
	seen := walk(t, db, cfg, Params{PageSize: 10, SortBy: "created_at", SortOrder: "desc"})
	assertUnique(t, seen, 47)
}

// A non-unique sort column: without the id tiebreaker in the WHERE and the
// ORDER BY, rows sharing a rank get skipped or repeated at page boundaries.
func TestCursorHandlesDuplicateSortValues(t *testing.T) {
	db := newDB(t)
	base := time.Now()
	for i := 0; i < 40; i++ {
		w := widget{ID: pad(i), Name: "w" + pad(i), Rank: i / 10, CreatedAt: base}
		if err := db.Create(&w).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	cfg := Config{Sortable: map[string]bool{"rank": true}}
	seen := walk(t, db, cfg, Params{PageSize: 7, SortBy: "rank", SortOrder: "asc"})
	assertUnique(t, seen, 40)
}

// Every row written in the same instant, which is what a seeder or an import
// produces. The timestamp alone cannot order these at all.
func TestCursorWalksTiedTimestamps(t *testing.T) {
	db := newDB(t)
	at := time.Now()
	for i := 0; i < 25; i++ {
		w := widget{ID: pad(i), Name: "w" + pad(i), Rank: i, CreatedAt: at}
		if err := db.Create(&w).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	cfg := Config{Sortable: map[string]bool{"created_at": true}}
	seen := walk(t, db, cfg, Params{PageSize: 6, SortBy: "created_at", SortOrder: "desc"})
	assertUnique(t, seen, 25)
}

// The reason to prefer a cursor: rows arriving mid-walk do not shift the
// window. With an offset, inserting five rows at the top makes page two repeat
// five rows page one already showed.
func TestCursorIsStableWhileRowsAreInserted(t *testing.T) {
	db := newDB(t)
	seed(t, db, 30)

	cfg := Config{Sortable: map[string]bool{"created_at": true}}
	p := Params{PageSize: 10, SortBy: "created_at", SortOrder: "desc", CursorMode: true}

	first, err := List[widget](db.Model(&widget{}), p, cfg)
	if err != nil {
		t.Fatalf("first page: %v", err)
	}

	later := time.Now().Add(time.Hour)
	for i := 0; i < 5; i++ {
		w := widget{ID: "new" + itoa(i), Name: "new" + itoa(i), CreatedAt: later}
		if err := db.Create(&w).Error; err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	p.Cursor = first.Meta.NextCursor
	second, err := List[widget](db.Model(&widget{}), p, cfg)
	if err != nil {
		t.Fatalf("second page: %v", err)
	}

	onFirst := map[string]bool{}
	for _, w := range first.Data {
		onFirst[w.Name] = true
	}
	for _, w := range second.Data {
		if onFirst[w.Name] {
			t.Errorf("row %q appeared on both pages", w.Name)
		}
		if len(w.Name) > 3 && w.Name[:3] == "new" {
			t.Errorf("row %q was inserted after the cursor was issued and still appeared", w.Name)
		}
	}
}

// Offset stays the default and keeps answering "how many pages", which the
// admin table needs and a cursor cannot give.
func TestOffsetRemainsTheDefault(t *testing.T) {
	db := newDB(t)
	seed(t, db, 25)

	cfg := Config{Sortable: map[string]bool{"created_at": true}}
	res, err := List[widget](db.Model(&widget{}), Params{Page: 1, PageSize: 10}, cfg)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Meta.Total != 25 {
		t.Errorf("total = %d, want 25", res.Meta.Total)
	}
	if res.Meta.Pages != 3 {
		t.Errorf("pages = %d, want 3", res.Meta.Pages)
	}
	if res.Meta.Mode != "" {
		t.Errorf("mode = %q on an offset response, want empty", res.Meta.Mode)
	}
	if res.Meta.NextCursor != "" {
		t.Error("an offset response handed back a cursor")
	}
}

// A cursor response says so, because its total and pages are both zero and
// that is otherwise indistinguishable from an empty table.
func TestCursorResponseIsLabelled(t *testing.T) {
	db := newDB(t)
	seed(t, db, 5)

	cfg := Config{Sortable: map[string]bool{"created_at": true}}
	res, err := List[widget](db.Model(&widget{}), Params{PageSize: 2, CursorMode: true}, cfg)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Meta.Mode != "cursor" {
		t.Errorf("mode = %q, want cursor", res.Meta.Mode)
	}
}

func TestTypedCursorValue(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	if got := typedCursorValue(now.Format(time.RFC3339Nano)); !got.(time.Time).Equal(now) {
		t.Errorf("a timestamp did not survive the round trip: %v", got)
	}
	if got := typedCursorValue("1999"); got != int64(1999) {
		t.Errorf("integer: got %v (%T), want int64", got, got)
	}
	if got := typedCursorValue("19.99"); got != 19.99 {
		t.Errorf("float: got %v (%T), want float64", got, got)
	}
	if got := typedCursorValue("draft"); got != "draft" {
		t.Errorf("string: got %v, want draft", got)
	}
}

// ── The deferred join ────────────────────────────────────────────────────
//
// Past deepPageOffset, List fetches a page in two queries: the primary keys
// from the index, then the rows by key. It is an optimisation, so the only
// thing that matters is that nobody can tell. These drive List across the
// boundary on a table big enough to cross it, with ties on the sort column
// (where an unstable order shows up as a repeated or missing row) and with a
// preload (which the key query has to skip and the row query has to run).
//
// The preload test is not hypothetical: the first implementation shared the
// caller's Statement, so clearing preloads for the key query cleared them for
// the row query too and every association came back empty. This caught it.

type djAuthor struct {
	ID   uint   ` + "`" + `gorm:"primarykey"` + "`" + `
	Name string
}

type djPost struct {
	ID       uint   ` + "`" + `gorm:"primarykey"` + "`" + `
	Title    string ` + "`" + `gorm:"index"` + "`" + `
	AuthorID uint
	Author   djAuthor
}

const (
	djRows     = 3000 // comfortably past deepPageOffset
	djPageSize = 25
)

func newDeferredJoinDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&djAuthor{}, &djPost{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	authors := []djAuthor{{Name: "Ada"}, {Name: "Grace"}, {Name: "Alan"}}
	if err := db.Create(&authors).Error; err != nil {
		t.Fatalf("authors: %v", err)
	}

	// Titles repeat every 10 rows on purpose: 300 groups of ties.
	posts := make([]djPost, 0, djRows)
	for i := 0; i < djRows; i++ {
		posts = append(posts, djPost{
			Title:    fmt.Sprintf("title-%04d", i/10),
			AuthorID: authors[i%len(authors)].ID,
		})
	}
	if err := db.CreateInBatches(&posts, 500).Error; err != nil {
		t.Fatalf("posts: %v", err)
	}
	return db
}

func djConfig() Config {
	return Config{
		Sortable:    map[string]bool{"title": true, "id": true},
		DefaultSort: "id",
	}
}

func djIDs(rows []djPost) []uint {
	out := make([]uint, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

// TestDeepPageMatchesPlainOffset: the optimisation returns the same page.
func TestDeepPageMatchesPlainOffset(t *testing.T) {
	db := newDeferredJoinDB(t)

	for _, sort := range []struct{ by, order string }{
		{"title", "asc"},
		{"title", "desc"},
		{"id", "asc"},
	} {
		for _, page := range []int{1, 40, 41, 80, 120} {
			offset := (page - 1) * djPageSize

			got, err := List[djPost](db.Model(&djPost{}), Params{
				Page: page, PageSize: djPageSize, SortBy: sort.by, SortOrder: sort.order,
			}, djConfig())
			if err != nil {
				t.Fatalf("List page %d: %v", page, err)
			}

			var want []djPost
			if err := orderStably(db.Model(&djPost{}), sort.by, sort.order).
				Offset(offset).Limit(djPageSize).Find(&want).Error; err != nil {
				t.Fatalf("plain offset: %v", err)
			}

			gotIDs, wantIDs := djIDs(got.Data), djIDs(want)
			if len(gotIDs) != len(wantIDs) {
				t.Fatalf("sort=%s %s page %d: got %d rows, plain OFFSET gives %d",
					sort.by, sort.order, page, len(gotIDs), len(wantIDs))
			}
			for i := range gotIDs {
				if gotIDs[i] != wantIDs[i] {
					t.Fatalf("sort=%s %s page %d: row %d is id %d, plain OFFSET gives id %d",
						sort.by, sort.order, page, i, gotIDs[i], wantIDs[i])
				}
			}
		}
	}
}

// TestDeepPagesPartitionTheTable walks every page across the shallow/deep
// boundary: each row exactly once, none missing, none twice.
func TestDeepPagesPartitionTheTable(t *testing.T) {
	db := newDeferredJoinDB(t)

	seen := map[uint]int{}
	for page := 1; page <= djRows/djPageSize; page++ {
		res, err := List[djPost](db.Model(&djPost{}), Params{
			Page: page, PageSize: djPageSize, SortBy: "title", SortOrder: "asc",
		}, djConfig())
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		for _, r := range res.Data {
			seen[r.ID]++
		}
	}

	if len(seen) != djRows {
		t.Errorf("walked every page and saw %d distinct rows, want %d", len(seen), djRows)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("row %d appeared %d times across the pages", id, n)
		}
	}
}

// TestPreloadsRunOnADeepPage: the key query drops preloads, the row query
// has to still run them.
func TestPreloadsRunOnADeepPage(t *testing.T) {
	db := newDeferredJoinDB(t)

	res, err := List[djPost](db.Model(&djPost{}).Preload("Author"), Params{
		Page: 80, PageSize: djPageSize, SortBy: "title", SortOrder: "asc",
	}, djConfig())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(res.Data) == 0 {
		t.Fatal("deep page is empty")
	}
	for _, r := range res.Data {
		if r.Author.ID == 0 || r.Author.Name == "" {
			t.Fatalf("row %d came back with no Author: the deferred join dropped "+
				"the preload instead of running it on the row query", r.ID)
		}
	}
}

// TestDeepPageFiltersApplyToBothQueries: the caller's WHERE has to reach
// both, or a deep page returns rows the filter excluded.
func TestDeepPageFiltersApplyToBothQueries(t *testing.T) {
	db := newDeferredJoinDB(t)

	res, err := List[djPost](db.Model(&djPost{}).Where("id % 2 = 0"), Params{
		Page: 50, PageSize: djPageSize, SortBy: "id", SortOrder: "asc",
	}, djConfig())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(res.Data) == 0 {
		t.Fatal("deep filtered page is empty")
	}
	for _, r := range res.Data {
		if r.ID%2 != 0 {
			t.Fatalf("row %d is not in the filtered set: the deferred join lost "+
				"the caller's WHERE on one of its two queries", r.ID)
		}
	}
}

// TestDeepPagePastTheEndIsEmpty: no error, and no WHERE id IN ().
func TestDeepPagePastTheEndIsEmpty(t *testing.T) {
	db := newDeferredJoinDB(t)

	res, err := List[djPost](db.Model(&djPost{}), Params{
		Page: 9999, PageSize: djPageSize, SortBy: "title", SortOrder: "asc",
	}, djConfig())
	if err != nil {
		t.Fatalf("a page past the end errored: %v", err)
	}
	if len(res.Data) != 0 {
		t.Errorf("a page past the end returned %d rows", len(res.Data))
	}
	if res.Meta.Total != djRows {
		t.Errorf("total is %d, want %d", res.Meta.Total, djRows)
	}
}

// TestDeepPageDefersWithTheCountCacheInstalled: a deep page takes the
// deferred join every time, not only the first.
//
// The deferred join needs the statement's Schema, and a statement's Schema is
// filled when something runs on it. countTotal used to fill it incidentally,
// by counting on the caller's statement. With the count cache installed, which
// is what database.Connect does on every real project, a cache HIT counts on a
// dry-run copy and nothing touches the caller's statement: the schema was still
// nil, fetchPage fell back to a plain OFFSET, and the same deep page was fast
// once and slow every time after.
//
// Every other test here runs without Install, which is the configuration no
// project runs, and that is why they all passed.
func TestDeepPageDefersWithTheCountCacheInstalled(t *testing.T) {
	db := newDeferredJoinDB(t)
	if err := Install(db); err != nil {
		t.Fatalf("installing the count cache: %v", err)
	}

	var ran []string
	db.Callback().Query().After("gorm:query").Register("test:deep_cache", func(tx *gorm.DB) {
		ran = append(ran, tx.Statement.SQL.String())
	})
	defer db.Callback().Query().Remove("test:deep_cache")

	p := Params{
		Page: deepPageOffset/djPageSize + 1, PageSize: djPageSize,
		SortBy: "title", SortOrder: "asc",
	}
	// Twice: the second is answered from the cached total.
	for i := 1; i <= 2; i++ {
		ran = nil
		if _, err := List[djPost](db.Model(&djPost{}), p, djConfig()); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		var walk string
		for _, q := range ran {
			if strings.Contains(q, "OFFSET") {
				walk = q
			}
		}
		if !strings.Contains(walk, "SELECT dj_posts.id FROM") {
			t.Fatalf("run %d took a plain OFFSET rather than the deferred join, "+
				"so a deep page is slow on every view after the first: %q", i, walk)
		}
	}
}

// List applies the invariants its doc comment claims, and not only when the
// Params came from Bind.
//
// Bind clamps page and page size out of the query string, and that used to be
// the only copy, while List's comment claimed them as its own. Nothing
// generated noticed, because everything generated goes through Bind. Anything
// hand-written that builds Params itself got no clamp: a negative PageSize is
// a negative LIMIT, which means no limit, so the whole table came back in one
// response, and a page below 1 reached the database as a negative OFFSET.
//
// Asserted through List rather than through Bind, because Bind was never the
// side that was wrong.
func TestListClampsPageAndPageSizeWhateverTheCaller(t *testing.T) {
	db := newDB(t)
	seed(t, db, 60)
	cfg := Config{Sortable: map[string]bool{"id": true}, DefaultSort: "id"}

	cases := []struct {
		name     string
		in       Params
		wantPage int
		wantSize int
	}{
		{"a good page is left alone", Params{Page: 2, PageSize: 10}, 2, 10},
		{"page zero", Params{Page: 0, PageSize: 10}, DefaultPage, 10},
		{"a negative page", Params{Page: -3, PageSize: 10}, DefaultPage, 10},
		{"page size zero", Params{Page: 1, PageSize: 0}, 1, DefaultPageSize},
		{"a negative page size", Params{Page: 1, PageSize: -5}, 1, DefaultPageSize},
		{"the cap itself is allowed", Params{Page: 1, PageSize: MaxPageSize}, 1, MaxPageSize},
		{"one past the cap", Params{Page: 1, PageSize: MaxPageSize + 1}, 1, DefaultPageSize},
		{"far past the cap", Params{Page: 1, PageSize: 100000}, 1, DefaultPageSize},
		{"both wrong at once", Params{Page: 0, PageSize: -1}, DefaultPage, DefaultPageSize},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := List[widget](db.Model(&widget{}), tc.in, cfg)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if res.Meta.Page != tc.wantPage {
				t.Errorf("page %d came back as meta.page %d, want %d; a client that carries meta.page forward would page from there for the rest of the session",
					tc.in.Page, res.Meta.Page, tc.wantPage)
			}
			if res.Meta.PageSize != tc.wantSize {
				t.Errorf("page_size %d came back as meta.page_size %d, want %d",
					tc.in.PageSize, res.Meta.PageSize, tc.wantSize)
			}
			if len(res.Data) > tc.wantSize {
				t.Errorf("page_size %d returned %d rows, past the %d it is capped to; a negative or huge page size is the whole table in one response",
					tc.in.PageSize, len(res.Data), tc.wantSize)
			}
		})
	}
}

// bindQuery runs Bind over a query string, the way a request would.
func bindQuery(t *testing.T, query string) Params {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/?"+query, nil)
	return Bind(c)
}

// Bind clamps page and page size, at the boundaries and not only past them.
//
// Bind had no test at all until v3.601.0, which a gap check found: mutating
// its "page_size < 1" to "page_size <= 1" and its "page_size > MaxPageSize" to
// ">= MaxPageSize" changed nothing any test noticed. Both are off-by-one
// mistakes a reader could make, and both are silent: the first turns
// ?page_size=1 into a twenty-row page, and the second turns ?page_size=100,
// the documented maximum, into a twenty-row page. A caller asking for the
// maximum is exactly the caller who would notice last, because twenty rows
// still look like a page.
//
// The boundary values are the point. Testing 0 and 101 alone leaves both
// mutations alive, because 1 and MaxPageSize are the only inputs that tell
// the two versions apart.
func TestBindClampsPageAndPageSizeAtTheBoundaries(t *testing.T) {
	cases := []struct {
		query    string
		wantPage int
		wantSize int
	}{
		{"", DefaultPage, DefaultPageSize},
		{"page=2&page_size=10", 2, 10},
		{"page_size=1", DefaultPage, 1},
		{"page_size=0", DefaultPage, DefaultPageSize},
		{"page_size=-1", DefaultPage, DefaultPageSize},
		{fmt.Sprintf("page_size=%d", MaxPageSize), DefaultPage, MaxPageSize},
		{fmt.Sprintf("page_size=%d", MaxPageSize-1), DefaultPage, MaxPageSize - 1},
		{fmt.Sprintf("page_size=%d", MaxPageSize+1), DefaultPage, DefaultPageSize},
		{"page=1", 1, DefaultPageSize},
		{"page=0", DefaultPage, DefaultPageSize},
		{"page=-7", DefaultPage, DefaultPageSize},
		{"page=abc&page_size=xyz", DefaultPage, DefaultPageSize},
	}

	for _, tc := range cases {
		name := tc.query
		if name == "" {
			name = "no query at all"
		}
		t.Run(name, func(t *testing.T) {
			got := bindQuery(t, tc.query)
			if got.Page != tc.wantPage {
				t.Errorf("?%s gave page %d, want %d", tc.query, got.Page, tc.wantPage)
			}
			if got.PageSize != tc.wantSize {
				t.Errorf("?%s gave page_size %d, want %d", tc.query, got.PageSize, tc.wantSize)
			}
		})
	}
}

// Parent slugs, run against a real database rather than asserted on the SQL.
//
// Every other filter list here is a map lookup and a Where, and this one is a
// subquery, which is the only one that can be the wrong SQL rather than the
// wrong column. The generator writes the table and column names, so a test on
// the emitted handler can only check the names it chose: whether the query it
// builds from them selects the right rows is a question only a database
// answers.
type slugParent struct {
	ID   string ` + "`" + `gorm:"primarykey;size:36"` + "`" + `
	Slug string
}

type slugChild struct {
	ID        string ` + "`" + `gorm:"primarykey;size:36"` + "`" + `
	Name      string
	ParentID  string ` + "`" + `gorm:"size:36"` + "`" + `
	CreatedAt time.Time
}

func slugFilterDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	// One connection, for the reason newDB gives: a second connection to
	// ":memory:" is a second empty database.
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&slugParent{}, &slugChild{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	parents := []slugParent{
		{ID: "p1", Slug: "cameras"},
		{ID: "p2", Slug: "lenses"},
		{ID: "p3", Slug: "tripods"},
	}
	if err := db.Create(&parents).Error; err != nil {
		t.Fatalf("parents: %v", err)
	}
	children := []slugChild{
		{ID: "c1", Name: "Alpha Body", ParentID: "p1", CreatedAt: time.Now()},
		{ID: "c2", Name: "Beta Body", ParentID: "p1", CreatedAt: time.Now()},
		{ID: "c3", Name: "50mm Prime", ParentID: "p2", CreatedAt: time.Now()},
		// A row with no parent at all, which must never be swept into a
		// filtered page: "" matches nothing, not everything.
		{ID: "c4", Name: "Loose Cap", CreatedAt: time.Now()},
	}
	if err := db.Create(&children).Error; err != nil {
		t.Fatalf("children: %v", err)
	}
	return db
}

func slugFilterConfig() Config {
	return Config{
		Sortable:    map[string]bool{"id": true},
		DefaultSort: "id",
		SlugFilterable: map[string]SlugFilter{
			"parent": {Column: "parent_id", Table: "slug_parents", Slug: "slug"},
		},
	}
}

func slugFilterNames(t *testing.T, db *gorm.DB, value string) []string {
	t.Helper()
	p := Params{Page: 1, PageSize: 50, QueryFilters: map[string]string{"parent": value}}
	res, err := List[slugChild](db.Model(&slugChild{}), p, slugFilterConfig())
	if err != nil {
		t.Fatalf("list ?parent=%q: %v", value, err)
	}
	if res.Meta.Total != int64(len(res.Data)) {
		t.Errorf("?parent=%q returned %d rows and a total of %d; the count query did not get the filter, so every page number is wrong",
			value, len(res.Data), res.Meta.Total)
	}
	out := make([]string, 0, len(res.Data))
	for _, row := range res.Data {
		out = append(out, row.Name)
	}
	// Sorted, because this test is about which rows the subquery selects and
	// not the order they come back in: the default sort here is id descending,
	// and ordering has its own tests above.
	sort.Strings(out)
	return out
}

func TestAParentSlugSelectsThatParentsRows(t *testing.T) {
	db := slugFilterDB(t)

	cases := []struct {
		value string
		want  []string
	}{
		{"cameras", []string{"Alpha Body", "Beta Body"}},
		{"lenses", []string{"50mm Prime"}},
		// A comma-separated list, the same as the id filter accepts.
		{"cameras,lenses", []string{"50mm Prime", "Alpha Body", "Beta Body"}},
		// A parent that exists and owns nothing.
		{"tripods", nil},
		// A slug nobody has. The empty page is the right answer for
		// /category/typo: not the whole table, and not an error.
		{"no-such-slug", nil},
		// Whitespace and empty entries are dropped, not sent as values.
		{" cameras , , lenses ", []string{"50mm Prime", "Alpha Body", "Beta Body"}},
		// Values reach the SQL bound, so a quote is a slug nobody has rather
		// than a syntax error or a filter that matches everything.
		{"cameras' OR '1'='1", nil},
		{"') OR 1=1--", nil},
	}

	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			got := slugFilterNames(t, db, tc.value)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("?parent=%q gave %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

// An empty value means the parameter was not supplied, which is the convention
// every other filter here follows. Treating it as a value would turn a cleared
// filter in a sidebar into an empty page.
func TestAnEmptyParentSlugFiltersNothing(t *testing.T) {
	db := slugFilterDB(t)
	got := slugFilterNames(t, db, "")
	if len(got) != 4 {
		t.Errorf("?parent= gave %v, want every row", got)
	}
}

// An entry the generator did not finish would build
// "parent_id IN (SELECT id FROM  WHERE  IN ?)", which is a syntax error on
// every request rather than a wrong answer. The filter does nothing instead.
func TestAnIncompleteSlugFilterIsSkippedRatherThanRun(t *testing.T) {
	db := slugFilterDB(t)
	for name, f := range map[string]SlugFilter{
		"no column": {Table: "slug_parents", Slug: "slug"},
		"no table":  {Column: "parent_id", Slug: "slug"},
		"no slug":   {Column: "parent_id", Table: "slug_parents"},
		"empty":     {},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := slugFilterConfig()
			cfg.SlugFilterable = map[string]SlugFilter{"parent": f}
			p := Params{Page: 1, PageSize: 50, QueryFilters: map[string]string{"parent": "cameras"}}
			res, err := List[slugChild](db.Model(&slugChild{}), p, cfg)
			if err != nil {
				t.Fatalf("an incomplete filter should be skipped, not run: %v", err)
			}
			if len(res.Data) != 4 {
				t.Errorf("got %d rows, want every row: a skipped filter filters nothing", len(res.Data))
			}
		})
	}
}

// A parameter not in the map is ignored rather than rejected, which is what
// lets a client send one query string to several endpoints.
func TestAnUndeclaredParameterIsNotASlugFilter(t *testing.T) {
	db := slugFilterDB(t)
	p := Params{Page: 1, PageSize: 50, QueryFilters: map[string]string{"grandparent": "cameras"}}
	res, err := List[slugChild](db.Model(&slugChild{}), p, slugFilterConfig())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(res.Data) != 4 {
		t.Errorf("an undeclared parameter changed the result: got %d rows, want 4", len(res.Data))
	}
}
`
}
