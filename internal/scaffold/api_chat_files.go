package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Saved conversations.
//
// The assistant answered one question at a time and forgot it. The panel drew
// a thread, so it looked like a conversation, but nothing was sent back: every
// question arrived at the model with no history, and the file somebody had
// attached on the turn before was gone. Asked to summarise a spreadsheet the
// assistant did it well, and asked on the next line to import the rows it had
// just read, it had never seen them.
//
// Two decisions worth stating.
//
// Attachments belong to the conversation, not to the turn. Once a file is in,
// it stays in, and every later question is answered with it still present.
// That is what somebody means by "import the contacts from that file", and it
// is the whole reason the second turn failed.
//
// History is the text, not the tool calls. A resumed conversation replays what
// was asked and what was answered, and not the tool_call and tool_result pairs
// in between. Replaying those would multiply the tokens on every turn, and the
// answer already says what the calls did: that sentence is what the next turn
// needs. The steps are stored anyway, because the screen draws them.

// apiChatModelGo emits internal/models/chat.go.
func apiChatModelGo() string {
	return `package models

import (
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/ids"
)

// ChatSession is one conversation with the assistant.
//
// Private to the person who had it. Not admin-readable, deliberately: a
// conversation holds whatever somebody typed or attached, and an admin screen
// that listed everybody's would be a surprise nobody consented to.
type ChatSession struct {
	ID        string    ` + backtick(`gorm:"primarykey;size:36" json:"id"`) + `
	CreatedAt time.Time ` + backtick(`json:"created_at"`) + `
	UpdatedAt time.Time ` + backtick(`json:"updated_at"`) + `

	// Title starts as the first question and can be renamed.
	Title string ` + backtick(`gorm:"size:200;not null" json:"title"`) + `

	UserID string ` + backtick(`gorm:"size:36;index;not null" json:"user_id"`) + `

	// OrganizationID scopes a conversation to one tenant where the
	// multitenant plugin is installed, and is empty everywhere else.
	OrganizationID string ` + backtick(`gorm:"size:36;index" json:"organization_id,omitempty"`) + `

	// LastMessageAt orders the list. Separate from UpdatedAt, which a rename
	// also moves: renaming a chat should not send it to the top.
	LastMessageAt time.Time ` + backtick(`gorm:"index" json:"last_message_at"`) + `

	Messages []ChatMessage ` + backtick(`gorm:"foreignKey:SessionID;constraint:OnDelete:CASCADE" json:"messages,omitempty"`) + `
}

func (ChatSession) TableName() string { return "chat_sessions" }

func (s *ChatSession) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = ids.New()
	}
	if s.LastMessageAt.IsZero() {
		s.LastMessageAt = time.Now()
	}
	return nil
}

// ChatMessage is one turn: a question, or the answer to one.
type ChatMessage struct {
	ID        string    ` + backtick(`gorm:"primarykey;size:36" json:"id"`) + `
	SessionID string    ` + backtick(`gorm:"size:36;index;not null" json:"session_id"`) + `
	CreatedAt time.Time ` + backtick(`json:"created_at"`) + `

	// Role is "user" or "assistant".
	Role string ` + backtick(`gorm:"size:16;not null" json:"role"`) + `

	Text string ` + backtick(`gorm:"type:text" json:"text"`) + `

	// Steps and Attachments are stored as JSON text rather than as typed
	// slices. A slice column with no gorm type tag migrates on SQLite, runs,
	// and comes back empty on Postgres, and the screen cannot tell that from
	// a question that called no tools.
	Steps       string ` + backtick(`gorm:"type:text" json:"-"`) + `
	Attachments string ` + backtick(`gorm:"type:text" json:"-"`) + `

	// Refused and Truncated are the assistant's own count of what did not
	// happen, kept so a reopened conversation shows the same warning it
	// showed when it was live.
	Refused   int  ` + backtick(`json:"refused"`) + `
	Truncated bool ` + backtick(`json:"truncated"`) + `
}

func (ChatMessage) TableName() string { return "chat_messages" }

func (m *ChatMessage) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = ids.New()
	}
	return nil
}
`
}

// apiChatStoreGo emits internal/chat/chat.go.
func apiChatStoreGo() string {
	return `// Package chat stores conversations with the assistant so they can be
// reopened, and so the next question in one is answered with the last one in
// view.
package chat

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
)

// ErrNotFound is returned for a conversation that does not exist, and for one
// that belongs to somebody else.
//
// The same error for both on purpose: telling a caller that a conversation
// exists but is not theirs is telling them something about another person's
// use of the system.
var ErrNotFound = errors.New("no such conversation")

// ErrNoTitle is a blank rename, which is the caller's fault rather than the
// server's. Without a sentinel the handler cannot tell it apart from a
// database failure, and it answered both by sending the error's own text to
// the browser.
var ErrNoTitle = errors.New("a conversation needs a name")

// MaxTitle is how much of the first question becomes the name in the list.
const MaxTitle = 120

// MaxListed is how many conversations the sidebar asks for. Older ones are
// still reachable by id; nobody scrolls past a hundred.
const MaxListed = 100

// Store is the conversations of everybody using this installation.
type Store struct {
	DB *gorm.DB
}

// Owner is who is asking. Both fields come from the request, never from the
// body: a conversation is scoped to a person and to their tenant.
type Owner struct {
	UserID         string
	OrganizationID string
}

func (s *Store) scoped(ctx context.Context, who Owner) *gorm.DB {
	q := s.DB.WithContext(ctx).Where("user_id = ?", who.UserID)
	if who.OrganizationID != "" {
		q = q.Where("organization_id = ?", who.OrganizationID)
	}
	return q
}

// List is the person's conversations, most recently spoken to first.
//
// Without their messages: the sidebar needs a title and a date, and loading
// every turn of every conversation to draw a list of names is the kind of
// query that is fine with four and ruinous with four hundred.
func (s *Store) List(ctx context.Context, who Owner) ([]models.ChatSession, error) {
	var sessions []models.ChatSession
	err := s.scoped(ctx, who).
		Model(&models.ChatSession{}).
		// The id breaks the tie, and ties are the normal case rather than the
		// rare one: the column is stored at the driver's precision, and two
		// chats started in the same second compare equal. Without this the
		// sidebar reordered itself between two loads that changed nothing.
		// ids.New is time-ordered, so id DESC means most recently started.
		Order("last_message_at DESC, id DESC").
		Limit(MaxListed).
		Find(&sessions).Error
	return sessions, err
}

// Get is one conversation and every turn in it, oldest first.
func (s *Store) Get(ctx context.Context, who Owner, id string) (*models.ChatSession, []models.ChatMessage, error) {
	var session models.ChatSession
	err := s.scoped(ctx, who).First(&session, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}

	var messages []models.ChatMessage
	if err := s.DB.WithContext(ctx).
		Where("session_id = ?", session.ID).
		Order("created_at ASC, id ASC").
		Find(&messages).Error; err != nil {
		return nil, nil, err
	}
	return &session, messages, nil
}

// Start opens a conversation named after its first question.
func (s *Store) Start(ctx context.Context, who Owner, firstQuestion string) (*models.ChatSession, error) {
	session := models.ChatSession{
		Title:          Title(firstQuestion),
		UserID:         who.UserID,
		OrganizationID: who.OrganizationID,
		LastMessageAt:  time.Now(),
	}
	if err := s.DB.WithContext(ctx).Create(&session).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

// Add writes one turn and moves the conversation to the top of the list.
func (s *Store) Add(ctx context.Context, sessionID string, message models.ChatMessage) error {
	message.SessionID = sessionID
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&message).Error; err != nil {
			return err
		}
		// Updates with a map, not Save with a struct: Save writes every
		// column, which would put a stale Title back over a rename that
		// landed between the question and the answer.
		return tx.Model(&models.ChatSession{}).
			Where("id = ?", sessionID).
			Update("last_message_at", time.Now()).Error
	})
}

// Rename changes the name in the list and nothing else.
func (s *Store) Rename(ctx context.Context, who Owner, id, title string) error {
	title = Title(title)
	if title == "" {
		return ErrNoTitle
	}
	result := s.scoped(ctx, who).
		Model(&models.ChatSession{}).
		Where("id = ?", id).
		Update("title", title)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a conversation and its turns.
//
// The messages go explicitly rather than by cascade: the constraint is
// declared, and SQLite enforces it only when foreign keys are switched on for
// the connection, which is not something this should depend on.
func (s *Store) Delete(ctx context.Context, who Owner, id string) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("user_id = ?", who.UserID)
		if who.OrganizationID != "" {
			q = q.Where("organization_id = ?", who.OrganizationID)
		}
		result := q.Where("id = ?", id).Delete(&models.ChatSession{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return tx.Where("session_id = ?", id).Delete(&models.ChatMessage{}).Error
	})
}

// Title trims a question down to something that fits a sidebar.
//
// Cut on a word boundary where there is one near the end, because a name
// ending mid-word reads as a bug rather than as a truncation.
func Title(question string) string {
	title := strings.Join(strings.Fields(question), " ")
	if len(title) <= MaxTitle {
		return title
	}
	cut := title[:MaxTitle]
	if space := strings.LastIndex(cut, " "); space > MaxTitle/2 {
		cut = cut[:space]
	}
	return strings.TrimRight(cut, " ,.;:") + "..."
}
`
}

// apiChatStoreTestGo emits internal/chat/chat_test.go.
func apiChatStoreTestGo() string {
	return `package chat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	// Named after the test: cache=shared makes one in-memory database per
	// name for the whole process, and a plain :memory: is per connection, so
	// the pool would let a write and a read land in different empty ones.
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	if err := db.AutoMigrate(&models.ChatSession{}, &models.ChatMessage{}); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	return &Store{DB: db}
}

var alice = Owner{UserID: "user-alice"}
var bob = Owner{UserID: "user-bob"}

func TestAConversationReopensInOrder(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	session, err := store.Start(ctx, alice, "What did we sell last week?")
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	if session.Title != "What did we sell last week?" {
		t.Errorf("title = %q, want the first question", session.Title)
	}

	for _, turn := range []models.ChatMessage{
		{Role: "user", Text: "What did we sell last week?"},
		{Role: "assistant", Text: "Four orders."},
		{Role: "user", Text: "And the week before?"},
		{Role: "assistant", Text: "Nine."},
	} {
		if err := store.Add(ctx, session.ID, turn); err != nil {
			t.Fatalf("adding a turn: %v", err)
		}
	}

	_, messages, err := store.Get(ctx, alice, session.ID)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	if len(messages) != 4 {
		t.Fatalf("got %d turns, want 4", len(messages))
	}
	if messages[0].Text != "What did we sell last week?" || messages[3].Text != "Nine." {
		t.Errorf("turns came back out of order: %q then %q", messages[0].Text, messages[3].Text)
	}
}

// A conversation holds whatever somebody typed or attached, so the scope is
// the point of the feature and not a detail of it.
func TestSomebodyElsesConversationIsNotFound(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	session, err := store.Start(ctx, alice, "A private question")
	if err != nil {
		t.Fatalf("starting: %v", err)
	}

	if _, _, err := store.Get(ctx, bob, session.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get as another person = %v, want ErrNotFound", err)
	}
	if err := store.Delete(ctx, bob, session.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete as another person = %v, want ErrNotFound", err)
	}
	if err := store.Rename(ctx, bob, session.ID, "Renamed"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Rename as another person = %v, want ErrNotFound", err)
	}

	// And it is still there, and still Alice's.
	if _, _, err := store.Get(ctx, alice, session.ID); err != nil {
		t.Errorf("the owner can no longer read it: %v", err)
	}

	listed, err := store.List(ctx, bob)
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if len(listed) != 0 {
		t.Errorf("another person's list has %d conversations in it, want 0", len(listed))
	}
}

// spokenAt backdates a conversation, so an ordering test does not depend on
// the clock being finer than the test is fast.
//
// It is not: three consecutive calls to time.Now on Windows routinely return
// the same instant, which made an ordering test fail against code that orders
// correctly over any interval a person could produce. A test that races the
// clock is a test that fails on somebody else's machine.
func spokenAt(t *testing.T, store *Store, id string, when time.Time) {
	t.Helper()
	if err := store.DB.Model(&models.ChatSession{}).
		Where("id = ?", id).
		Update("last_message_at", when).Error; err != nil {
		t.Fatalf("backdating: %v", err)
	}
}

func TestTheListIsMostRecentlySpokenToFirst(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	first, _ := store.Start(ctx, alice, "The older one")
	second, _ := store.Start(ctx, alice, "The newer one")
	spokenAt(t, store, first.ID, time.Now().Add(-2*time.Hour))
	spokenAt(t, store, second.ID, time.Now().Add(-1*time.Hour))

	// Speaking in the older conversation moves it to the top.
	if err := store.Add(ctx, first.ID, models.ChatMessage{Role: "user", Text: "Still here"}); err != nil {
		t.Fatalf("adding: %v", err)
	}

	listed, err := store.List(ctx, alice)
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("got %d conversations, want 2", len(listed))
	}
	if listed[0].ID != first.ID {
		t.Errorf("the conversation just spoken to is not first: got %q", listed[0].Title)
	}
}

// Renaming must not reorder the list: somebody tidying up their titles should
// not find every chat they touched jump to the top.
func TestRenamingDoesNotReorder(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	older, _ := store.Start(ctx, alice, "The older one")
	newer, _ := store.Start(ctx, alice, "The newer one")
	spokenAt(t, store, older.ID, time.Now().Add(-2*time.Hour))
	spokenAt(t, store, newer.ID, time.Now().Add(-1*time.Hour))

	if err := store.Rename(ctx, alice, older.ID, "A better name"); err != nil {
		t.Fatalf("renaming: %v", err)
	}

	listed, _ := store.List(ctx, alice)
	if listed[0].ID != newer.ID {
		t.Errorf("renaming moved a conversation to the top of the list")
	}
	if listed[1].Title != "A better name" {
		t.Errorf("title = %q, want the new one", listed[1].Title)
	}
}

func TestDeleteTakesTheTurnsWithIt(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	session, _ := store.Start(ctx, alice, "Throwaway")
	if err := store.Add(ctx, session.ID, models.ChatMessage{Role: "user", Text: "hello"}); err != nil {
		t.Fatalf("adding: %v", err)
	}

	if err := store.Delete(ctx, alice, session.ID); err != nil {
		t.Fatalf("deleting: %v", err)
	}

	var left int64
	store.DB.Model(&models.ChatMessage{}).Where("session_id = ?", session.ID).Count(&left)
	if left != 0 {
		t.Errorf("%d turns outlived the conversation they belonged to", left)
	}
}

func TestTitleCutsOnAWord(t *testing.T) {
	long := strings.Repeat("alpha beta ", 40)
	title := Title(long)
	if len(title) > MaxTitle+3 {
		t.Errorf("title is %d characters, want at most %d", len(title), MaxTitle+3)
	}
	if strings.HasSuffix(strings.TrimSuffix(title, "..."), " ") {
		t.Error("the title ends in a space before its ellipsis")
	}

	if got := Title("  spaced   out  "); got != "spaced out" {
		t.Errorf("Title(%q) = %q, want the runs of space collapsed", "  spaced   out  ", got)
	}
}
`
}

// writeChatFiles writes the conversation store, its model, its handler and
// its tests.
//
// One function, called from the new-project map and from the upgrade writer,
// so a fix reaches both. A framework file written in only one of the two
// reaches new projects alone, which is the hardest kind of gap to notice:
// everything works on the machine where it was built.
func writeChatFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		filepath.Join(apiRoot, "internal", "models", "chat.go"):    apiChatModelGo(),
		filepath.Join(apiRoot, "internal", "chat", "chat.go"):      apiChatStoreGo(),
		filepath.Join(apiRoot, "internal", "chat", "chat_test.go"): apiChatStoreTestGo(),
		filepath.Join(apiRoot, "internal", "handlers", "chat.go"):  apiChatHandlerGo(),
	}

	for path, content := range files {
		if err := writeFile(path, strings.ReplaceAll(content, "{{MODULE}}", module)); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}

// apiChatHandlerGo emits internal/handlers/chat.go.
func apiChatHandlerGo() string {
	return `package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/chat"
	"{{MODULE}}/internal/respond"
)

// ChatHandler serves the signed-in person's own conversations.
type ChatHandler struct {
	DB *gorm.DB
}

func (h *ChatHandler) store() *chat.Store { return &chat.Store{DB: h.DB} }

// chatOwner is who is asking, taken from the request and never from the body.
func chatOwner(c *gin.Context) chat.Owner {
	return chat.Owner{
		UserID:         c.GetString("user_id"),
		OrganizationID: c.GetString("organization_id"),
	}
}

// chatTurn is one turn as the screen draws it.
//
// Steps and Attachments are stored as JSON text and sent back as JSON, not as
// a string holding JSON: re-parsing it in the browser would be a second place
// the shape has to be known.
type chatTurn struct {
	ID          string      ` + backtick(`json:"id"`) + `
	Role        string      ` + backtick(`json:"role"`) + `
	Text        string      ` + backtick(`json:"text"`) + `
	Steps       interface{} ` + backtick(`json:"steps,omitempty"`) + `
	Attachments interface{} ` + backtick(`json:"attachments,omitempty"`) + `
	Refused     int         ` + backtick(`json:"refused"`) + `
	Truncated   bool        ` + backtick(`json:"truncated"`) + `
	CreatedAt   string      ` + backtick(`json:"created_at"`) + `
}

// List is GET /api/v1/ai/chats.
func (h *ChatHandler) List(c *gin.Context) {
	sessions, err := h.store().List(c.Request.Context(), chatOwner(c))
	if err != nil {
		respond.ServerError(c, "DB_ERROR", err, "Your conversations could not be read.")
		return
	}
	respond.OK(c, sessions)
}

// Get is GET /api/v1/ai/chats/:id.
func (h *ChatHandler) Get(c *gin.Context) {
	session, messages, err := h.store().Get(c.Request.Context(), chatOwner(c), c.Param("id"))
	if errors.Is(err, chat.ErrNotFound) {
		respond.NotFound(c, "No such conversation.")
		return
	}
	if err != nil {
		respond.ServerError(c, "DB_ERROR", err, "That conversation could not be read.")
		return
	}

	turns := make([]chatTurn, 0, len(messages))
	for _, m := range messages {
		turns = append(turns, chatTurn{
			ID:          m.ID,
			Role:        m.Role,
			Text:        m.Text,
			Steps:       rawJSON(m.Steps),
			Attachments: rawJSON(m.Attachments),
			Refused:     m.Refused,
			Truncated:   m.Truncated,
			CreatedAt:   m.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	respond.OK(c, gin.H{
		"id":              session.ID,
		"title":           session.Title,
		"created_at":      session.CreatedAt,
		"last_message_at": session.LastMessageAt,
		"messages":        turns,
	})
}

type renameChat struct {
	Title string ` + backtick(`json:"title" binding:"required"`) + `
}

// Rename is PATCH /api/v1/ai/chats/:id.
func (h *ChatHandler) Rename(c *gin.Context) {
	var req renameChat
	if err := c.ShouldBindJSON(&req); err != nil {
		respond.Validation(c, respond.ValidationMessage(err), respond.ValidationFields(err))
		return
	}
	err := h.store().Rename(c.Request.Context(), chatOwner(c), c.Param("id"), req.Title)
	if errors.Is(err, chat.ErrNotFound) {
		respond.NotFound(c, "No such conversation.")
		return
	}
	if errors.Is(err, chat.ErrNoTitle) {
		respond.Validation(c, "A conversation needs a name.", map[string]string{
			"title": "This field is required",
		})
		return
	}
	if err != nil {
		// Anything left is this server's problem, and its text belongs in the
		// log rather than in the browser. ServerError writes the log line.
		respond.ServerError(c, "DB_ERROR", err, "The conversation could not be renamed.")
		return
	}
	respond.OK(c, gin.H{"id": c.Param("id")}, "Renamed.")
}

// Delete is DELETE /api/v1/ai/chats/:id.
func (h *ChatHandler) Delete(c *gin.Context) {
	err := h.store().Delete(c.Request.Context(), chatOwner(c), c.Param("id"))
	if errors.Is(err, chat.ErrNotFound) {
		respond.NotFound(c, "No such conversation.")
		return
	}
	if err != nil {
		respond.ServerError(c, "DB_ERROR", err, "That conversation could not be deleted.")
		return
	}
	c.Status(http.StatusNoContent)
}

// rawJSON hands stored JSON straight back out, and nil for the empty case.
//
// A column that was never written holds "" , which is not valid JSON: sending
// it would make the whole response unparseable, so the field is dropped by
// omitempty instead.
func rawJSON(stored string) interface{} {
	if stored == "" || stored == "null" {
		return nil
	}
	return json.RawMessage(stored)
}
`
}
