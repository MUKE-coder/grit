package scaffold

// The in-app assistant: somebody asks a question in their own words, and the
// answer comes from the database rather than from the model's memory.
//
// It shares the MCP tool layer rather than growing one of its own, which is
// the whole reason this file is short. The same tools, the same dispatch
// through the router, the same permissions. An external agent over MCP and a
// person typing in the app are two callers of one thing, and if they were two
// things they would drift: a tool added for the assistant would be invisible
// to agents, a permission fixed for agents would still be wrong here.
//
// The rule the system prompt exists to enforce: the model never states a
// figure it did not get from a tool. That is not a stylistic preference. A
// model asked how many orders are overdue will produce a number whether or
// not it knows, and a plausible wrong number in a business tool is worse than
// a refusal, because nobody checks it.

// apiMCPExportsGo emits internal/mcp/exports.go: the tool layer, for callers
// inside this application.
//
// Separate from the MCP handler because the two audiences differ. The handler
// speaks JSON-RPC to something outside; this speaks Go to the assistant, and
// neither should have to know about the other's envelope.
func apiMCPExportsGo() string {
	return `package mcp

import "github.com/gin-gonic/gin"

// ToolSpec is one tool, as a model is told about it.
type ToolSpec struct {
	Name        string
	Description string
	Schema      map[string]interface{}
	Writes      bool
}

// ToolSpecs is what this caller may use, already filtered by the server's
// write switch and by any narrowing on the key they are holding.
func (s *Server) ToolSpecs(c *gin.Context) []ToolSpec {
	available := s.available(c)
	out := make([]ToolSpec, 0, len(available))
	for _, entry := range available {
		out = append(out, ToolSpec{
			Name:        entry.Name,
			Description: entry.Description,
			Schema:      entry.Schema,
			Writes:      entry.Writes,
		})
	}
	return out
}

// WritesEnabled says whether the write tools are in this caller's list at all.
//
// Worth answering to a client, because a panel that offers to change something
// it will be refused is worse than one that says up front it only reads.
func (s *Server) WritesEnabled() bool {
	return s.writes
}

// Invoke runs one tool and returns what it produced, and whether that was a
// refusal.
//
// The text is handed to the model unchanged, errors included, because an API
// answering FORBIDDEN or VALIDATION_ERROR with the offending field is telling
// the model exactly what to do differently. Replacing it with a friendlier
// sentence throws away the only part that was actionable.
func (s *Server) Invoke(c *gin.Context, name string, args map[string]interface{}) (string, bool) {
	result := s.callTool(c, map[string]interface{}{"name": name, "arguments": args})

	isError, _ := result["isError"].(bool)
	content, _ := result["content"].([]map[string]interface{})
	if len(content) == 0 {
		return "", isError
	}
	text, _ := content[0]["text"].(string)
	return text, isError
}
`
}

// apiAssistantGo emits internal/assistant/assistant.go.
func apiAssistantGo(module string) string {
	return `package assistant

import (
	"context"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"` + module + `/internal/ai"
	"` + module + `/internal/mcp"
)

// maxSteps caps the model, tool, model, tool loop.
//
// Six is enough for ask, read, maybe read again, answer, and short enough
// that a model which has started going in circles stops costing money. A loop
// with no cap is the one bug in an agent that bills you while it happens.
const maxSteps = 6

// Step is one thing that happened, for the caller to show.
//
// The tool calls are returned rather than summarised because the client
// renders them: a list tool's output is a table, a count is a figure. The
// model writes the sentence; the application draws the data.
type Step struct {
	Tool   string                 ` + backtick(`json:"tool"`) + `
	Args   map[string]interface{} ` + backtick(`json:"args,omitempty"`) + `
	Output string                 ` + backtick(`json:"output,omitempty"`) + `
	Failed bool                   ` + backtick(`json:"failed,omitempty"`) + `
}

// Answer is one reply to one question.
type Answer struct {
	Text  string ` + backtick(`json:"text"`) + `
	Steps []Step ` + backtick(`json:"steps"`) + `

	// Truncated says the loop hit maxSteps with the model still working, so
	// Text is whatever it had said by then. Worth showing: silently returning
	// a partial answer as a whole one is how somebody acts on half an answer.
	Truncated bool ` + backtick(`json:"truncated"`) + `

	InputTokens  int ` + backtick(`json:"input_tokens"`) + `
	OutputTokens int ` + backtick(`json:"output_tokens"`) + `
}

// Assistant answers questions by calling this application's own tools.
type Assistant struct {
	model *ai.AI
	tools *mcp.Server
	app   string
	extra string
}

func New(model *ai.AI, tools *mcp.Server, appName, instructions string) *Assistant {
	return &Assistant{model: model, tools: tools, app: appName, extra: instructions}
}

// systemPrompt is the only thing standing between a question and an invented
// answer, so it is written as rules rather than as encouragement.
func (a *Assistant) systemPrompt() string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are an assistant inside %s, a business application. ", a.app)
	b.WriteString("You are talking to somebody who works here.\n\n")

	b.WriteString("Rules, in order of importance:\n")
	b.WriteString("1. NEVER state a figure, a name, a date or a status you did not get from a tool ")
	b.WriteString("in this conversation. Not an estimate, not a recollection, not an example. ")
	b.WriteString("If a tool has not told you, you do not know it.\n")
	b.WriteString("2. To answer anything about this application's data, call a tool. The tools ")
	b.WriteString("run as the person asking, so what comes back is what they are allowed to see. ")
	b.WriteString("A smaller number than they expected is usually a permission, not missing data.\n")
	b.WriteString("3. If no tool can answer, say so plainly and say what you would need. ")
	b.WriteString("Do not apologise at length and do not guess.\n")
	b.WriteString("4. Answer in one or two short sentences. The data is shown beside your answer, ")
	b.WriteString("so do not repeat rows back: say what they mean.\n")
	b.WriteString("5. Before changing anything, say what you are about to change and why.\n")

	if strings.TrimSpace(a.extra) != "" {
		b.WriteString("\nAbout this installation:\n")
		b.WriteString(a.extra)
		b.WriteString("\n")
	}
	return b.String()
}

// Reach is how many tools this caller has and whether any of them change
// anything. The client asks before showing the panel: a question box that can
// only ever refuse is worth not drawing.
func (a *Assistant) Reach(c *gin.Context) (int, bool) {
	return len(a.tools.ToolSpecs(c)), a.tools.WritesEnabled()
}

// Ask runs the loop for one question.
//
// c carries the caller, and every tool is dispatched through it, so the
// assistant can reach exactly what that person can reach and nothing else.
func (a *Assistant) Ask(ctx context.Context, c *gin.Context, question string, history []ai.WireMessage) (*Answer, error) {
	specs := a.tools.ToolSpecs(c)
	tools := make([]ai.Tool, 0, len(specs))
	for _, spec := range specs {
		tools = append(tools, ai.Tool{Name: spec.Name, Description: spec.Description, Schema: spec.Schema})
	}

	messages := []ai.WireMessage{{Role: "system", Content: a.systemPrompt()}}
	messages = append(messages, history...)
	messages = append(messages, ai.WireMessage{Role: "user", Content: question})

	answer := &Answer{}

	for step := 0; step < maxSteps; step++ {
		turn, err := a.model.Converse(ctx, messages, tools, 1024)
		if err != nil {
			return nil, err
		}
		if turn.Usage != nil {
			answer.InputTokens += turn.Usage.InputTokens
			answer.OutputTokens += turn.Usage.OutputTokens
		}

		if len(turn.ToolCalls) == 0 {
			answer.Text = turn.Text
			return answer, nil
		}

		// The model's own request has to go back into the conversation, or the
		// results below answer a question it has no record of asking.
		messages = append(messages, ai.AssistantTurn(turn))

		for _, call := range turn.ToolCalls {
			output, failed := a.tools.Invoke(c, call.Name, call.Arguments)
			answer.Steps = append(answer.Steps, Step{
				Tool:   call.Name,
				Args:   call.Arguments,
				Output: output,
				Failed: failed,
			})
			messages = append(messages, ai.ToolResult(call.ID, output))
		}

		// Keep whatever it said alongside the tool request, so a loop that
		// runs out of steps still has something to show.
		if strings.TrimSpace(turn.Text) != "" {
			answer.Text = turn.Text
		}
	}

	answer.Truncated = true
	if strings.TrimSpace(answer.Text) == "" {
		answer.Text = "I called several tools and did not reach an answer. Try asking for one thing at a time."
	}
	return answer, nil
}
`
}

// apiAssistantHandlerGo emits internal/handlers/assistant.go.
func apiAssistantHandlerGo(module string) string {
	return `package handlers

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"` + module + `/internal/ai"
	"` + module + `/internal/assistant"
	"` + module + `/internal/respond"
)

// AssistantHandler answers a question from the signed-in person.
type AssistantHandler struct {
	Assistant *assistant.Assistant
}

type askRequest struct {
	Question string ` + backtick(`json:"question" binding:"required"`) + `

	// History is the conversation so far, as it was returned. Optional: a
	// question with no history is a fresh conversation, which is the common
	// case and should not require the client to send an empty array.
	History []ai.WireMessage ` + backtick(`json:"history,omitempty"`) + `
}

// AssistantCapability is GET /api/v1/ai/ask: is there an assistant here, and
// what can this caller reach with it.
//
// Registered whether or not the assistant was built, and h is nil in the
// second case. That is deliberate: a client otherwise has to read a 404 as
// "switched off", which is also what a 404 means when the route has moved, and
// the two want different handling.
func AssistantCapability(h *AssistantHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h == nil || h.Assistant == nil {
			c.JSON(http.StatusOK, gin.H{"data": gin.H{"enabled": false, "tools": 0, "writes": false}})
			return
		}
		tools, writes := h.Assistant.Reach(c)
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"enabled": true, "tools": tools, "writes": writes}})
	}
}

// Ask is POST /api/v1/ai/ask.
//
// Not streamed. A streaming version is worth having and is a different
// endpoint: this one runs tools between model turns, so there is nothing to
// stream for most of its life, and a half-written answer that then calls a
// tool and changes its mind is worse to watch than a pause.
func (h *AssistantHandler) Ask(c *gin.Context) {
	if h.Assistant == nil {
		respond.Fail(c, respond.CodeNotFound, "The assistant is not switched on for this installation.")
		return
	}

	var req askRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond.Validation(c, respond.ValidationMessage(err), respond.ValidationFields(err))
		return
	}

	answer, err := h.Assistant.Ask(c.Request.Context(), c, req.Question, req.History)
	if err != nil {
		// The model or the gateway failed, which is not the caller's fault and
		// not something they can fix by rephrasing.
		//
		// The detail goes to the log, not to the screen. err here is a Go dial
		// error carrying the gateway's URL and port, which tells the person
		// reading it nothing they can act on and tells anybody with an account
		// where your infrastructure is.
		log.Printf("[assistant] %v", err)
		respond.Fail(c, respond.CodeInternalError, "The assistant could not be reached just now. Nothing was changed. Try again in a moment.")
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": answer})
}
`
}
