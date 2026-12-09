package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// What the assistant and the agents actually did, recorded as it happens.
//
// Everything on the analytics screen is counted from this table. Nothing on
// it is estimated, and nothing is priced: a figure a model reported about
// itself, or a cost computed from a rate card copied into this repository, is
// a number somebody would act on and nobody could check. Tokens are what the
// gateway returned. Cost appears only where the gateway itself reported one.
//
// Two shapes in one table, because every question people ask spans both: a
// question costs tokens and makes tool calls, and "what did this cost" and
// "which tools does it use" are the same screen. Kind separates them.
//
// Writes go through a buffer. A tool call is on the request path of every
// agent action, and an INSERT per call turns a read of twenty rows into
// twenty-one writes.

// apiAIUsageModelGo emits internal/models/ai_usage.go.
func apiAIUsageModelGo() string {
	return `package models

import (
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/ids"
)

// AIUsage is one thing the assistant or an agent did.
//
// Kind "ask" is one question answered: the loop from the question to the
// sentence, including every tool it called. Kind "tool" is one tool call,
// whether it came from the Ask panel or from an agent over MCP.
//
// An ask row and its tool rows share Conversation, so the screen can say
// "this question made nine calls" without a join table.
type AIUsage struct {
	ID        string    ` + backtick(`gorm:"primarykey;size:36" json:"id"`) + `
	CreatedAt time.Time ` + backtick(`gorm:"index" json:"created_at"`) + `

	Kind string ` + backtick(`gorm:"size:8;index" json:"kind"`) + `

	// Who asked. Empty for an agent acting on a key whose owner has been
	// deleted, which is why the screen reads the key's label too.
	UserID string ` + backtick(`gorm:"size:36;index" json:"user_id,omitempty"`) + `
	// APIKeyID is set when the caller arrived with a key rather than a
	// session: that is what separates "an agent did this" from "a person did".
	APIKeyID string ` + backtick(`gorm:"size:36;index" json:"api_key_id,omitempty"`) + `

	// Conversation ties one question's tool calls to the question.
	Conversation string ` + backtick(`gorm:"size:36;index" json:"conversation,omitempty"`) + `

	// Tool is the tool's name on a "tool" row, and empty on an "ask" row.
	Tool string ` + backtick(`gorm:"size:80;index" json:"tool,omitempty"`) + `

	// OK is whether it worked. A refused tool call is a row with OK false and
	// a Code saying why, because "which tools fail, and why" is the question
	// an operator actually has.
	OK   bool   ` + backtick(`gorm:"index" json:"ok"`) + `
	Code string ` + backtick(`gorm:"size:40" json:"code,omitempty"`) + `

	// DurationMS is wall time: for an ask, the whole loop including the
	// model's own thinking, which is what the person waited.
	DurationMS int ` + backtick(`gorm:"index" json:"duration_ms"`) + `

	// Steps and Refused are the shape of one answer: how many model turns it
	// took, and how many of its tool calls were refused.
	Steps   int ` + backtick(`json:"steps,omitempty"`) + `
	Refused int ` + backtick(`json:"refused,omitempty"`) + `

	// Tokens as the gateway reported them. Zero on a tool row.
	InputTokens  int ` + backtick(`json:"input_tokens,omitempty"`) + `
	OutputTokens int ` + backtick(`json:"output_tokens,omitempty"`) + `

	// CostMicros is the gateway's own figure, in millionths of its currency,
	// and absent when the gateway did not report one.
	//
	// A pointer so "nothing was reported" and "it was free" are different
	// answers. Computing this from a rate card here would be inventing a
	// number people would put in a budget.
	CostMicros *int64 ` + backtick(`json:"cost_micros,omitempty"`) + `

	Provider string ` + backtick(`gorm:"size:24" json:"provider,omitempty"`) + `
	Model    string ` + backtick(`gorm:"size:80;index" json:"model,omitempty"`) + `
}

func (AIUsage) TableName() string { return "ai_usage" }

func (u *AIUsage) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = ids.New()
	}
	return nil
}
`
}

// apiAIUsageRecorderGo emits internal/aiusage/recorder.go.
func apiAIUsageRecorderGo() string {
	return `// Package aiusage records what the assistant and connected agents did.
//
// Buffered, because the caller is on a request path. A tool call is a few
// milliseconds of work, and an INSERT in front of it would make the slowest
// part of an agent's loop the part that writes down how fast it was.
package aiusage

import (
	"log"
	"sync"
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
)

// Capacity of the queue, and how often it drains.
//
// 512 is about a minute of a busy agent. Full means something is wrong with
// the database rather than with the load, and the right answer then is to
// drop the measurement and keep serving: the one thing a usage log must never
// do is become the reason a request failed.
const (
	queueSize     = 512
	flushEvery    = 2 * time.Second
	flushAtLeast  = 50
	warnEveryDrop = 100
)

type recorder struct {
	db      *gorm.DB
	queue   chan models.AIUsage
	dropped int
	mu      sync.Mutex
	once    sync.Once
}

var shared = &recorder{}

// Init starts the writer. Called once at boot, after the database is up.
func Init(db *gorm.DB) {
	shared.db = db
	shared.queue = make(chan models.AIUsage, queueSize)
	shared.once.Do(func() { go shared.run() })
}

// Record queues one row. It never blocks and never returns an error: a
// caller that had to handle one would handle it by ignoring it.
func Record(row models.AIUsage) {
	if shared.db == nil || shared.queue == nil {
		return
	}
	if row.CreatedAt.IsZero() {
		row.CreatedAt = time.Now()
	}
	select {
	case shared.queue <- row:
	default:
		shared.mu.Lock()
		shared.dropped++
		dropped := shared.dropped
		shared.mu.Unlock()
		// Said out loud, periodically: a screen quietly missing rows is worse
		// than a screen that is honestly behind.
		if dropped%warnEveryDrop == 1 {
			log.Printf("[aiusage] the usage queue is full; %d measurements dropped so far", dropped)
		}
	}
}

// Flush writes whatever is queued. For tests, and for a clean shutdown.
func Flush() {
	if shared.queue == nil {
		return
	}
	batch := drain(shared.queue)
	shared.write(batch)
}

func (r *recorder) run() {
	ticker := time.NewTicker(flushEvery)
	defer ticker.Stop()

	batch := make([]models.AIUsage, 0, flushAtLeast)
	for {
		select {
		case row := <-r.queue:
			batch = append(batch, row)
			if len(batch) >= flushAtLeast {
				r.write(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				r.write(batch)
				batch = batch[:0]
			}
		}
	}
}

func (r *recorder) write(batch []models.AIUsage) {
	if len(batch) == 0 || r.db == nil {
		return
	}
	if err := r.db.Create(&batch).Error; err != nil {
		// Logged and dropped. Retrying would mean holding rows that may be
		// the reason the write failed.
		log.Printf("[aiusage] could not write %d measurement(s): %v", len(batch), err)
	}
}

func drain(queue chan models.AIUsage) []models.AIUsage {
	var batch []models.AIUsage
	for {
		select {
		case row := <-queue:
			batch = append(batch, row)
		default:
			return batch
		}
	}
}
`
}

// writeAIUsageFiles delivers the model and the recorder.
//
// Its own writer, called from the scaffold and from the upgrade, for the
// reason the agent layer has one: a file written only at scaffold time is a
// fix that reaches new projects only.
func writeAIUsageFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		filepath.Join(apiRoot, "internal", "models", "ai_usage.go"):     apiAIUsageModelGo(),
		filepath.Join(apiRoot, "internal", "aiusage", "recorder.go"):    apiAIUsageRecorderGo(),
		filepath.Join(apiRoot, "internal", "handlers", "ai_usage.go"):   apiAIUsageHandlerGo(),
		filepath.Join(apiRoot, "internal", "aiusage", "analytics.go"):   apiAIUsageQueriesGo(),
		filepath.Join(apiRoot, "internal", "aiusage", "recorder_test.go"): apiAIUsageTestGo(),
	}

	for path, content := range files {
		if err := writeFile(path, strings.ReplaceAll(content, "{{MODULE}}", module)); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}
