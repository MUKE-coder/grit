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

// ChatAttachment is a file somebody brought into a conversation, kept whole.
//
// The file used to exist only as the first fifty rows of it, pasted into the
// question as text, and that was the whole of it: nothing was stored, so the
// file could not be downloaded later, and a 1,700-row contact list arrived at
// the model as fifty rows with a note saying there were more. Asked to import
// them it imported fifty, which is the worst possible outcome, because it
// looks like it worked.
//
// So the bytes are kept. The model still sees a sample, because a model does
// not need 1,700 rows to work out that "Phone 1 - Value" is the phone number;
// it needs the headers and a few lines. What it does with the rest is call
// import_rows with a mapping, and the server streams the whole file into the
// resource's own import.
//
// Content is the file as text in a column rather than an object in storage.
// A conversation's files should die with the conversation, and a row does
// that by foreign key while an object key needs a sweeper that will one day
// be wrong. MaxAttachment is the honest limit of that choice.
type ChatAttachment struct {
	ID        string    ` + backtick(`gorm:"primarykey;size:36" json:"id"`) + `
	CreatedAt time.Time ` + backtick(`json:"created_at"`) + `

	// SessionID and MessageID are empty between the upload and the question
	// being asked. A file chosen and then abandoned is an orphan, and
	// SweepOrphans is what collects it.
	SessionID string ` + backtick(`gorm:"size:36;index" json:"session_id,omitempty"`) + `
	MessageID string ` + backtick(`gorm:"size:36;index" json:"message_id,omitempty"`) + `

	// UserID is who uploaded it, and it is the only thing that authorises a
	// download. An attachment is as private as the conversation it is in.
	UserID         string ` + backtick(`gorm:"size:36;index;not null" json:"-"`) + `
	OrganizationID string ` + backtick(`gorm:"size:36;index" json:"-"`) + `

	Name string ` + backtick(`gorm:"size:255;not null" json:"name"`) + `
	// Kind is "sheet" for a spreadsheet or CSV, "text" for anything else.
	Kind string ` + backtick(`gorm:"size:16" json:"kind"`) + `
	Size int    ` + backtick(`json:"size"`) + `
	Rows int    ` + backtick(`json:"rows"`) + `

	// Headers is the sheet's header row as a JSON array, so a tool can map
	// columns without reading the file again.
	Headers string ` + backtick(`gorm:"type:text" json:"-"`) + `
	Content string ` + backtick(`gorm:"type:text" json:"-"`) + `
}

func (ChatAttachment) TableName() string { return "chat_attachments" }

func (a *ChatAttachment) BeforeCreate(tx *gorm.DB) error {
	if a.ID == "" {
		a.ID = ids.New()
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
	"encoding/csv"
	"encoding/json"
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

// ErrTooLarge is a file past MaxAttachment. Named rather than described,
// because the handler answers it with a 413 and a sentence about the import
// screen, and a database error must not get the same answer.
var ErrTooLarge = errors.New("that file is too large to keep in a conversation")

// MaxTitle is how much of the first question becomes the name in the list.
const MaxTitle = 120

// MaxListed is how many conversations the sidebar asks for. Older ones are
// still reachable by id; nobody scrolls past a hundred.
const MaxListed = 100

// MaxAttachment is the largest file a conversation will keep, in bytes.
//
// Eight megabytes of CSV is on the order of eighty thousand rows, which is
// past the point where a chat window is the right tool and the resource's own
// import screen is the right one. The limit exists because the file lives in
// a column: see the note on ChatAttachment for why that is the right trade
// and this is its price.
const MaxAttachment = 8 << 20

// SampleRows is how much of a sheet the model is shown.
//
// Not a budget, a sufficiency. A model works out that "Phone 1 - Value" holds
// a phone number from the header and two examples; it does not read better
// with fifty. The rest of the file is reachable by id, so showing more buys
// nothing and costs tokens on every turn of the conversation afterwards.
const SampleRows = 12

// MaxSampleChars caps the sample however few rows it is. One row of a hundred
// columns of prose is still a wall.
const MaxSampleChars = 8000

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
		if err := tx.Where("session_id = ?", id).Delete(&models.ChatMessage{}).Error; err != nil {
			return err
		}
		// And the files. This is the whole reason an attachment is a row
		// rather than an object in storage: deleting the conversation
		// deletes what was in it, here, now, with no sweeper to get wrong.
		return tx.Where("session_id = ?", id).Delete(&models.ChatAttachment{}).Error
	})
}

// PutAttachment keeps a file somebody has chosen, before the question that
// will carry it has been asked.
//
// It is an orphan until SaveQuestion links it, because the conversation it
// belongs to may not exist yet: the first file of a new chat is chosen before
// anything has been typed.
func (s *Store) PutAttachment(ctx context.Context, who Owner, file models.ChatAttachment) (*models.ChatAttachment, error) {
	if who.UserID == "" {
		return nil, ErrNotFound
	}
	if len(file.Content) > MaxAttachment {
		return nil, ErrTooLarge
	}
	file.UserID = who.UserID
	file.OrganizationID = who.OrganizationID
	file.Size = len(file.Content)
	if err := s.DB.WithContext(ctx).Create(&file).Error; err != nil {
		return nil, err
	}
	return &file, nil
}

// Attachment reads one back, for the person who uploaded it and nobody else.
func (s *Store) Attachment(ctx context.Context, who Owner, id string) (*models.ChatAttachment, error) {
	var file models.ChatAttachment
	err := s.scoped(ctx, who).Where("id = ?", id).First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// AttachmentsFor is a conversation's files, without their contents.
//
// Without, because this draws the chips under each question and a thread of
// ten questions with a spreadsheet each would otherwise be eighty megabytes
// of JSON to render four file names.
func (s *Store) AttachmentsFor(ctx context.Context, who Owner, sessionID string) ([]models.ChatAttachment, error) {
	var files []models.ChatAttachment
	err := s.scoped(ctx, who).
		Model(&models.ChatAttachment{}).
		Select("id", "created_at", "session_id", "message_id", "name", "kind", "size", "rows").
		Where("session_id = ?", sessionID).
		Order("created_at").
		Find(&files).Error
	return files, err
}

// LinkAttachments attaches the files to the turn that carried them.
//
// Scoped to the uploader, so passing somebody else's id adopts nothing. It
// does not report how many it linked: an id that has already been swept is
// not worth failing a question over.
func (s *Store) LinkAttachments(ctx context.Context, who Owner, sessionID, messageID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.scoped(ctx, who).
		Model(&models.ChatAttachment{}).
		Where("id IN ?", ids).
		Where("session_id = ?", "").
		Updates(map[string]interface{}{
			"session_id": sessionID,
			"message_id": messageID,
		}).Error
}

// SweepOrphans deletes files chosen and never sent.
//
// Somebody attaches a spreadsheet, changes their mind and closes the tab. The
// row is already written, and nothing else will ever come for it.
func (s *Store) SweepOrphans(ctx context.Context, olderThan time.Duration) (int64, error) {
	result := s.DB.WithContext(ctx).
		Where("session_id = ?", "").
		Where("created_at < ?", time.Now().Add(-olderThan)).
		Delete(&models.ChatAttachment{})
	return result.RowsAffected, result.Error
}

// Sheet is what a file turns out to be once it has been read.
type Sheet struct {
	// Rows is the data rows in the whole file, not in the sample. A model
	// told it is looking at 12 of 1,766 asks what to do about the rest; one
	// shown 12 reports 12 and is believed.
	Rows      int
	Headers   []string
	Text      string
	Truncated bool
}

var sheetSuffixes = []string{".csv", ".tsv", ".xlsx", ".xls"}

// KindOf decides how a file is introduced to the model, which is the whole
// difference between rows read as rows and rows read as a paragraph.
func KindOf(name string) string {
	lower := strings.ToLower(name)
	for _, suffix := range sheetSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return "sheet"
		}
	}
	return "text"
}

// Sample is the part of a file the model is shown.
//
// For a sheet that is the header row and SampleRows of data, re-joined with
// tabs so a comma inside a quoted field cannot be read as a column boundary.
// For anything else it is the first MaxSampleChars of it.
//
// The point is that this is explicitly a sample. The file itself is kept, and
// import_rows works from the file, so showing more here would buy nothing and
// cost tokens on every turn of the conversation afterwards.
func Sample(kind, content string) Sheet {
	if kind != "sheet" {
		text := content
		truncated := false
		if len(text) > MaxSampleChars {
			text = text[:MaxSampleChars]
			truncated = true
		}
		return Sheet{Text: text, Truncated: truncated}
	}

	records, err := csv.NewReader(strings.NewReader(content)).ReadAll()
	if err != nil {
		// A file csv cannot parse is still a file, and its first lines are
		// still worth showing. Read as prose rather than refused: a model
		// that sees the mess can say what is wrong with it, which is more
		// use than an error that says only "could not read".
		return Sample("text", content)
	}
	if len(records) == 0 {
		return Sheet{}
	}

	headers := records[0]
	data := records[1:]
	lines := make([]string, 0, SampleRows+1)
	lines = append(lines, strings.Join(headers, "\t"))
	for i, row := range data {
		if i >= SampleRows {
			break
		}
		lines = append(lines, strings.Join(row, "\t"))
	}

	text := strings.Join(lines, "\n")
	if len(text) > MaxSampleChars {
		text = text[:MaxSampleChars]
	}
	return Sheet{
		Rows:      len(data),
		Headers:   headers,
		Text:      text,
		Truncated: len(data) > SampleRows,
	}
}

// DescribeAttachment records what reading the file found, so a later tool can
// map its columns without parsing it again.
func (s *Store) DescribeAttachment(ctx context.Context, id string, sheet Sheet) error {
	headers := ""
	if len(sheet.Headers) > 0 {
		if encoded, err := json.Marshal(sheet.Headers); err == nil {
			headers = string(encoded)
		}
	}
	return s.DB.WithContext(ctx).
		Model(&models.ChatAttachment{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{"rows": sheet.Rows, "headers": headers}).Error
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
	if err := db.AutoMigrate(&models.ChatSession{}, &models.ChatMessage{}, &models.ChatAttachment{}); err != nil {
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
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/chat"
	"{{MODULE}}/internal/models"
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

	files, err := h.store().AttachmentsFor(c.Request.Context(), chatOwner(c), session.ID)
	if err != nil {
		// Not fatal. A conversation whose file list cannot be read is still
		// a conversation worth reopening, and the chips are the smallest
		// part of it.
		log.Printf("[chat] reading the files of %s: %v", session.ID, err)
	}

	respond.OK(c, gin.H{
		"id":              session.ID,
		"title":           session.Title,
		"created_at":      session.CreatedAt,
		"last_message_at": session.LastMessageAt,
		"messages":        turns,
		"files":           files,
	})
}

// Upload is POST /api/v1/ai/chats/attachments.
//
// The file is kept whole and the caller is handed its id plus a sample. It
// used to be neither: the browser read fifty rows, pasted them into the
// question as text, and the file itself was never anywhere. So it could not
// be downloaded from the history, and a job that needed every row got fifty.
func (h *ChatHandler) Upload(c *gin.Context) {
	who := chatOwner(c)
	if who.UserID == "" {
		respond.Unauthorized(c, "Sign in to attach a file.")
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		respond.Fail(c, respond.CodeInvalidFile, "No file was sent.")
		return
	}
	defer file.Close()

	// One byte past the limit, so a file exactly at it is accepted and one
	// over is refused rather than silently cut in half.
	body, err := io.ReadAll(io.LimitReader(file, chat.MaxAttachment+1))
	if err != nil {
		respond.Fail(c, respond.CodeInvalidFile, "That file could not be read.")
		return
	}
	if len(body) > chat.MaxAttachment {
		respond.Fail(c, respond.CodePayloadTooLarge,
			"That file is larger than 8 MB. For a file that size, use the resource's own import screen: it validates every row before writing any of them and runs in the background.")
		return
	}
	if !utf8.Valid(body) {
		respond.Fail(c, respond.CodeInvalidFile,
			"That file is not text. Spreadsheets, CSV, JSON, Markdown and plain text can be read here.")
		return
	}

	stored, err := h.store().PutAttachment(c.Request.Context(), who, models.ChatAttachment{
		Name:    filepath.Base(header.Filename),
		Kind:    chat.KindOf(header.Filename),
		Content: string(body),
	})
	if errors.Is(err, chat.ErrTooLarge) {
		respond.Fail(c, respond.CodePayloadTooLarge, "That file is larger than 8 MB.")
		return
	}
	if err != nil {
		respond.ServerError(c, "DB_ERROR", err, "That file could not be kept.")
		return
	}

	// Parsed after it is stored, so a file whose shape surprises the reader
	// is still downloadable and still in the conversation.
	sample := chat.Sample(stored.Kind, stored.Content)
	if err := h.store().DescribeAttachment(c.Request.Context(), stored.ID, sample); err != nil {
		log.Printf("[chat] describing %s: %v", stored.ID, err)
	}

	c.JSON(http.StatusCreated, gin.H{"data": gin.H{
		"id":        stored.ID,
		"name":      stored.Name,
		"kind":      stored.Kind,
		"size":      stored.Size,
		"rows":      sample.Rows,
		"headers":   sample.Headers,
		"text":      sample.Text,
		"truncated": sample.Truncated,
	}})
}

// Download is GET /api/v1/ai/chats/attachments/:id, so a file in a
// conversation can be opened again months later.
func (h *ChatHandler) Download(c *gin.Context) {
	file, err := h.store().Attachment(c.Request.Context(), chatOwner(c), c.Param("id"))
	if errors.Is(err, chat.ErrNotFound) {
		respond.NotFound(c, "No such file.")
		return
	}
	if err != nil {
		respond.ServerError(c, "DB_ERROR", err, "That file could not be read.")
		return
	}
	// attachment, always. The content is whatever somebody uploaded, and
	// rendering it inline on this origin is how an HTML file somebody
	// attached becomes a script running as them.
	c.Header("Content-Disposition", "attachment; filename="+strconv.Quote(file.Name))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/octet-stream", []byte(file.Content))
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
