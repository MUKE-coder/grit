package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// The knowledge base: what the assistant should know that is not in a table.
//
// A business application knows its rows and nothing else. The things people
// actually need an assistant to know - the refund policy, what the status
// codes mean, how your team words things, last quarter's board note - live in
// documents, and until now the only way to tell it any of that was to paste
// the text into every question.
//
// Three decisions worth stating, because each had an obvious alternative.
//
// Text, not files. A document is stored as the text somebody extracted from
// it, in the browser, by the same readers the import screen and the chat
// composer already use. The server never parses a PDF, so there is no new
// dependency on the API side and no untrusted binary in the request path, and
// the person can see what was read before they save it.
//
// Keyword search, not embeddings. Embeddings would answer better on a
// paraphrase, and they would also mean a second provider, a cost per
// document, a re-embedding job whenever the model changes, and a vector
// column that every dialect spells differently. Keyword search over chunks
// answers "what does the refund policy say" perfectly well, it is honest
// about what it does, and the schema does not foreclose embeddings later.
//
// Chunks, not whole documents. A tool that answered with a 40-page document
// would spend the model's whole context on one call. A chunk is a few hundred
// words with its document's title attached, which is what a model needs to
// quote the relevant paragraph and say where it came from.

// apiKnowledgeModelGo emits internal/models/knowledge.go.
func apiKnowledgeModelGo() string {
	return `package models

import (
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/ids"
)

// KnowledgeDocument is one thing the assistant has been told.
type KnowledgeDocument struct {
	ID        string    ` + backtick(`gorm:"primarykey;size:36" json:"id"`) + `
	CreatedAt time.Time ` + backtick(`json:"created_at"`) + `
	UpdatedAt time.Time ` + backtick(`json:"updated_at"`) + `

	Title string ` + backtick(`gorm:"size:200;not null" json:"title"`) + `

	// Kind is "file" or "note": something uploaded, or something typed. It
	// changes nothing about how the text is used and everything about how the
	// list reads, because "the handbook, uploaded in March" and "a note
	// somebody wrote" deserve different trust.
	Kind string ` + backtick(`gorm:"size:8;not null;default:note" json:"kind"`) + `

	// Source is the file's name, for a document that came from one.
	Source string ` + backtick(`gorm:"size:255" json:"source,omitempty"`) + `

	// Text is the whole document, as extracted. Kept beside the chunks so a
	// person can read what the assistant was actually given: a PDF that
	// extracted as nothing is invisible otherwise, and that is the commonest
	// thing to go wrong with a scanned one.
	Text  string ` + backtick(`gorm:"type:text" json:"text"`) + `
	Bytes int    ` + backtick(`json:"bytes"`) + `

	// OrganizationID scopes a document to one tenant where the multitenant
	// plugin is installed, and is empty everywhere else.
	OrganizationID string ` + backtick(`gorm:"size:36;index" json:"organization_id,omitempty"`) + `

	CreatedBy string ` + backtick(`gorm:"size:36;index" json:"created_by,omitempty"`) + `

	Chunks []KnowledgeChunk ` + backtick(`gorm:"foreignKey:DocumentID;constraint:OnDelete:CASCADE" json:"-"`) + `
}

func (KnowledgeDocument) TableName() string { return "knowledge_documents" }

func (d *KnowledgeDocument) BeforeCreate(tx *gorm.DB) error {
	if d.ID == "" {
		d.ID = ids.New()
	}
	return nil
}

// KnowledgeChunk is a searchable piece of one document.
//
// A separate table rather than a column, because search returns passages and
// a passage needs its own row to be found, ordered and quoted.
type KnowledgeChunk struct {
	ID         string ` + backtick(`gorm:"primarykey;size:36" json:"id"`) + `
	DocumentID string ` + backtick(`gorm:"size:36;index;not null" json:"document_id"`) + `
	Ordinal    int    ` + backtick(`json:"ordinal"`) + `
	Text       string ` + backtick(`gorm:"type:text" json:"text"`) + `

	// Title is the document's, copied here so a search result can say where
	// it came from without a join on every row.
	Title string ` + backtick(`gorm:"size:200" json:"title"`) + `

	OrganizationID string ` + backtick(`gorm:"size:36;index" json:"organization_id,omitempty"`) + `
}

func (KnowledgeChunk) TableName() string { return "knowledge_chunks" }

func (c *KnowledgeChunk) BeforeCreate(tx *gorm.DB) error {
	if c.ID == "" {
		c.ID = ids.New()
	}
	return nil
}
`
}

// apiKnowledgeServiceGo emits internal/knowledge/knowledge.go.
func apiKnowledgeServiceGo() string {
	return `// Package knowledge stores what the assistant has been told, and finds it
// again.
//
// Search is keyword matching over chunks, scored by how many of the asked
// words a chunk contains and how often. It is not embeddings, and the tool
// description says so: a model told it is searching by keyword asks its
// question in the document's words, and one told it has semantic search
// assumes a paraphrase will do.
package knowledge

import (
	"context"
	"sort"
	"strings"
	"unicode"

	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
)

// Chunking, in characters.
//
// About 1,200 characters is a few paragraphs: large enough to carry an
// argument, small enough that six of them fit in a model's working space
// beside the question. The overlap keeps a sentence that straddles a boundary
// findable from either side.
const (
	chunkSize    = 1200
	chunkOverlap = 150
	// A document larger than this is refused rather than silently truncated.
	// Refusing says what happened; truncating produces an assistant that is
	// confidently wrong about the end of your handbook.
	MaxDocumentBytes = 400000
)

// Store is the knowledge base.
type Store struct{ DB *gorm.DB }

// Save writes a document and its chunks in one transaction.
//
// Replacing a document replaces its chunks: a document saved twice with the
// text corrected would otherwise be findable at both versions, and the older
// one would win about half the time.
func (s Store) Save(ctx context.Context, doc *models.KnowledgeDocument) error {
	doc.Text = strings.TrimSpace(doc.Text)
	doc.Bytes = len(doc.Text)

	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if doc.ID != "" {
			if err := tx.Where("document_id = ?", doc.ID).Delete(&models.KnowledgeChunk{}).Error; err != nil {
				return err
			}
			if err := tx.Save(doc).Error; err != nil {
				return err
			}
		} else if err := tx.Create(doc).Error; err != nil {
			return err
		}

		pieces := Split(doc.Text)
		chunks := make([]models.KnowledgeChunk, 0, len(pieces))
		for index, piece := range pieces {
			chunks = append(chunks, models.KnowledgeChunk{
				DocumentID:     doc.ID,
				Ordinal:        index,
				Text:           piece,
				Title:          doc.Title,
				OrganizationID: doc.OrganizationID,
			})
		}
		if len(chunks) == 0 {
			return nil
		}
		return tx.Create(&chunks).Error
	})
}

// Delete removes a document and everything found through it.
func (s Store) Delete(ctx context.Context, id string) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("document_id = ?", id).Delete(&models.KnowledgeChunk{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&models.KnowledgeDocument{}).Error
	})
}

// Hit is one passage, with where it came from.
type Hit struct {
	DocumentID string ` + backtick(`json:"document_id"`) + `
	Title      string ` + backtick(`json:"title"`) + `
	Ordinal    int    ` + backtick(`json:"ordinal"`) + `
	Text       string ` + backtick(`json:"text"`) + `
	Score      int    ` + backtick(`json:"score"`) + `
}

// Search finds the passages that best match a question.
//
// Two passes on purpose. SQL narrows to the chunks that contain any of the
// words, which is what an index can do; the scoring happens here, because
// "how many of the asked words, how often" is three lines in Go and a
// dialect-specific expression in SQL.
func (s Store) Search(ctx context.Context, orgID, query string, limit int) ([]Hit, error) {
	words := Words(query)
	if len(words) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 20 {
		limit = 6
	}

	db := s.DB.WithContext(ctx).Model(&models.KnowledgeChunk{})
	if orgID != "" {
		db = db.Where("organization_id = ? OR organization_id = ?", orgID, "")
	}

	// One OR per word, lowercased on both sides so the match does not depend
	// on how somebody typed it.
	conditions := s.DB.Session(&gorm.Session{NewDB: true})
	for index, word := range words {
		like := "%" + word + "%"
		if index == 0 {
			conditions = conditions.Where("LOWER(text) LIKE ?", like)
			continue
		}
		conditions = conditions.Or("LOWER(text) LIKE ?", like)
	}

	var rows []models.KnowledgeChunk
	// A cap well above the limit: the best passage is often not the first
	// row the database happens to return, and scoring needs candidates.
	if err := db.Where(conditions).Limit(200).Find(&rows).Error; err != nil {
		return nil, err
	}

	hits := make([]Hit, 0, len(rows))
	for _, row := range rows {
		lower := strings.ToLower(row.Text)
		score := 0
		matched := 0
		for _, word := range words {
			count := strings.Count(lower, word)
			if count > 0 {
				matched++
				score += count
			}
		}
		if matched == 0 {
			continue
		}
		// A chunk with all the words beats one with many repeats of a single
		// word, which is what a bare count would reward.
		score += matched * 10
		hits = append(hits, Hit{
			DocumentID: row.DocumentID,
			Title:      row.Title,
			Ordinal:    row.Ordinal,
			Text:       row.Text,
			Score:      score,
		})
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Ordinal < hits[j].Ordinal
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// Words is the searchable words of a question.
//
// Short words are dropped because "the" matches every chunk and tells the
// ranking nothing. Everything else is kept as typed, lowercased: no stemming,
// because a stemmer that is wrong about one word in twenty is worse than none
// when somebody is searching for a product name.
func Words(query string) []string {
	fields := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	seen := map[string]bool{}
	var out []string
	for _, field := range fields {
		if len(field) < 3 || seen[field] {
			continue
		}
		seen[field] = true
		out = append(out, field)
		if len(out) == 12 {
			break
		}
	}
	return out
}

// Split cuts text into overlapping chunks, preferring a paragraph break.
//
// Cutting mid-sentence costs a passage its meaning, and the cheapest way to
// avoid it is to look backwards from the limit for a blank line, then a full
// stop, and only then give up and cut where the limit falls.
func Split(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if len(text) <= chunkSize {
		return []string{text}
	}

	var chunks []string
	for start := 0; start < len(text); {
		end := start + chunkSize
		if end >= len(text) {
			chunks = append(chunks, strings.TrimSpace(text[start:]))
			break
		}

		cut := end
		if at := strings.LastIndex(text[start:end], "\n\n"); at > chunkSize/2 {
			cut = start + at
		} else if at := strings.LastIndex(text[start:end], ". "); at > chunkSize/2 {
			cut = start + at + 1
		}

		chunks = append(chunks, strings.TrimSpace(text[start:cut]))
		next := cut - chunkOverlap
		if next <= start {
			next = cut
		}
		start = next
	}

	out := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk != "" {
			out = append(out, chunk)
		}
	}
	return out
}
`
}

// apiKnowledgeHandlerGo emits internal/handlers/knowledge.go.
func apiKnowledgeHandlerGo() string {
	return `package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/knowledge"
	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/respond"
)

// KnowledgeHandler serves the knowledge base.
type KnowledgeHandler struct {
	DB *gorm.DB
}

func (h *KnowledgeHandler) store() knowledge.Store { return knowledge.Store{DB: h.DB} }

// List is GET /api/v1/knowledge: the documents, newest first, without their
// text.
//
// Without the text on purpose: a list of forty handbooks is a megabyte of
// prose nobody on that screen is reading.
func (h *KnowledgeHandler) List(c *gin.Context) {
	var docs []models.KnowledgeDocument
	query := h.DB.WithContext(c.Request.Context()).
		Select("id, created_at, updated_at, title, kind, source, bytes, created_by, organization_id").
		Order("created_at DESC")
	if org := c.GetString("organization_id"); org != "" {
		query = query.Where("organization_id = ? OR organization_id = ?", org, "")
	}
	if err := query.Find(&docs).Error; err != nil {
		respond.Fail(c, respond.CodeInternalError, "The knowledge base could not be read.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": docs})
}

// Get is GET /api/v1/knowledge/:id, with the text.
func (h *KnowledgeHandler) Get(c *gin.Context) {
	var doc models.KnowledgeDocument
	if err := h.DB.WithContext(c.Request.Context()).First(&doc, "id = ?", c.Param("id")).Error; err != nil {
		respond.Fail(c, respond.CodeNotFound, "No such document.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": doc})
}

type saveKnowledgeRequest struct {
	Title string ` + backtick(`json:"title" binding:"required"`) + `
	Text  string ` + backtick(`json:"text" binding:"required"`) + `
	// Kind is "file" or "note". Anything else is stored as a note.
	Kind   string ` + backtick(`json:"kind"`) + `
	Source string ` + backtick(`json:"source"`) + `
}

// Create is POST /api/v1/knowledge.
//
// The text arrives already extracted, because the browser has readers for
// spreadsheets and PDFs and the server has none. See the package comment.
func (h *KnowledgeHandler) Create(c *gin.Context) {
	var req saveKnowledgeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond.Validation(c, respond.ValidationMessage(err), respond.ValidationFields(err))
		return
	}
	if len(req.Text) > knowledge.MaxDocumentBytes {
		respond.Validation(c,
			"That document is larger than the knowledge base takes in one piece. Split it, or "+
				"save the part the assistant needs.",
			map[string]string{"text": strconv.Itoa(len(req.Text)) + " characters, the limit is " +
				strconv.Itoa(knowledge.MaxDocumentBytes)})
		return
	}

	kind := req.Kind
	if kind != "file" {
		kind = "note"
	}
	doc := &models.KnowledgeDocument{
		Title:          req.Title,
		Kind:           kind,
		Source:         req.Source,
		Text:           req.Text,
		CreatedBy:      c.GetString("user_id"),
		OrganizationID: c.GetString("organization_id"),
	}
	if err := h.store().Save(c.Request.Context(), doc); err != nil {
		respond.Fail(c, respond.CodeInternalError, "The document could not be saved.")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": doc, "message": "Saved. The assistant can read it now."})
}

// Delete is DELETE /api/v1/knowledge/:id.
func (h *KnowledgeHandler) Delete(c *gin.Context) {
	if err := h.store().Delete(c.Request.Context(), c.Param("id")); err != nil {
		respond.Fail(c, respond.CodeInternalError, "The document could not be removed.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Removed. The assistant can no longer read it."})
}

// Search is GET /api/v1/knowledge/search?q=...
//
// Readable by anyone signed in, because it is what the assistant's tool
// calls: narrowing it to administrators would mean the assistant could only
// answer for them.
func (h *KnowledgeHandler) Search(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "6"))
	hits, err := h.store().Search(c.Request.Context(), c.GetString("organization_id"), c.Query("q"), limit)
	if err != nil {
		respond.Fail(c, respond.CodeInternalError, "The knowledge base could not be searched.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": hits, "meta": gin.H{"total": len(hits)}})
}
`
}

// apiKnowledgeTestGo emits internal/knowledge/knowledge_test.go.
func apiKnowledgeTestGo() string {
	return `package knowledge

import (
	"context"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
)

func testStore(t *testing.T) Store {
	t.Helper()
	// Named after the test: cache=shared makes one in-memory database for the
	// whole process, so without the name one test reads another's rows.
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	if err := db.AutoMigrate(&models.KnowledgeDocument{}, &models.KnowledgeChunk{}); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	return Store{DB: db}
}

// A document comes back by the words that are in it.
func TestSearchFindsThePassage(t *testing.T) {
	store := testStore(t)
	doc := &models.KnowledgeDocument{
		Title: "Refund policy",
		Kind:  "note",
		Text: "Orders may be returned within 30 days.\n\n" +
			"A refund is issued to the original payment method within five working days " +
			"of the return arriving at the warehouse.\n\n" +
			"Shipping is not refunded unless the item was faulty.",
	}
	if err := store.Save(context.Background(), doc); err != nil {
		t.Fatalf("saving: %v", err)
	}

	hits, err := store.Search(context.Background(), "", "how long does a refund take", 5)
	if err != nil {
		t.Fatalf("searching: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("no hits for words that are in the document")
	}
	if !strings.Contains(hits[0].Text, "five working days") {
		t.Errorf("the best hit is not the passage that answers it:\n%s", hits[0].Text)
	}
	if hits[0].Title != "Refund policy" {
		t.Errorf("a hit does not say which document it came from: %q", hits[0].Title)
	}
}

// Saving the same document again replaces its passages.
//
// Without this a correction leaves both versions findable, and the older one
// wins about half the time, which is the worst kind of wrong: the assistant
// quotes a real document that no longer says that.
func TestSavingAgainReplacesTheChunks(t *testing.T) {
	store := testStore(t)
	doc := &models.KnowledgeDocument{Title: "Hours", Text: "We open at eight."}
	if err := store.Save(context.Background(), doc); err != nil {
		t.Fatalf("saving: %v", err)
	}
	doc.Text = "We open at nine."
	if err := store.Save(context.Background(), doc); err != nil {
		t.Fatalf("saving again: %v", err)
	}

	hits, err := store.Search(context.Background(), "", "open", 10)
	if err != nil {
		t.Fatalf("searching: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("got %d passages, want 1: the old text is still findable", len(hits))
	}
	if !strings.Contains(hits[0].Text, "nine") {
		t.Errorf("the old version won: %q", hits[0].Text)
	}
}

// Deleting a document takes its passages with it.
func TestDeleteRemovesThePassages(t *testing.T) {
	store := testStore(t)
	doc := &models.KnowledgeDocument{Title: "Old", Text: "Something that is no longer true."}
	if err := store.Save(context.Background(), doc); err != nil {
		t.Fatalf("saving: %v", err)
	}
	if err := store.Delete(context.Background(), doc.ID); err != nil {
		t.Fatalf("deleting: %v", err)
	}
	hits, _ := store.Search(context.Background(), "", "longer true", 5)
	if len(hits) != 0 {
		t.Errorf("a deleted document is still searchable: %+v", hits)
	}
}

// Long text is cut on a paragraph where there is one.
func TestSplitPrefersAParagraphBreak(t *testing.T) {
	first := strings.Repeat("a sentence about invoices. ", 40)
	second := strings.Repeat("a sentence about refunds. ", 40)
	chunks := Split(first + "\n\n" + second)

	if len(chunks) < 2 {
		t.Fatalf("got %d chunks, want at least 2", len(chunks))
	}
	// The first chunk should not run into the second subject.
	if strings.Contains(chunks[0], "refunds") {
		t.Error("the first chunk crossed the paragraph break, so a passage mixes two subjects")
	}
}

// Short words are not searched on: "the" matches everything and ranks nothing.
func TestWordsDropsTheShortOnes(t *testing.T) {
	words := Words("What is the fee for a late return?")
	for _, word := range words {
		if len(word) < 3 {
			t.Errorf("kept %q, which matches almost every passage", word)
		}
	}
	found := false
	for _, word := range words {
		if word == "return" {
			found = true
		}
	}
	if !found {
		t.Errorf("dropped the word the question is about: %v", words)
	}
}
`
}

// writeKnowledgeFiles delivers the knowledge base.
//
// Its own writer, called from the scaffold and the upgrade, for the reason
// the agent layer has one: a file written only at scaffold time is a fix that
// reaches new projects only.
func writeKnowledgeFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		filepath.Join(apiRoot, "internal", "models", "knowledge.go"):            apiKnowledgeModelGo(),
		filepath.Join(apiRoot, "internal", "knowledge", "knowledge.go"):         apiKnowledgeServiceGo(),
		filepath.Join(apiRoot, "internal", "knowledge", "knowledge_test.go"):    apiKnowledgeTestGo(),
		filepath.Join(apiRoot, "internal", "handlers", "knowledge.go"):          apiKnowledgeHandlerGo(),
	}

	for path, content := range files {
		if err := writeFile(path, strings.ReplaceAll(content, "{{MODULE}}", module)); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}
