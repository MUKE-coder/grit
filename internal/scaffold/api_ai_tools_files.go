package scaffold

// Tool calling, added beside the existing completion helpers rather than
// inside them.
//
// ai.go sends a prompt and reads a string back, which is the whole of what
// most features want and is worth leaving alone. A conversation that can call
// tools needs two shapes that a plain Message cannot express: an assistant
// turn that asked for a tool instead of answering, and the result of running
// one. Bending Message to carry both would complicate every caller that never
// asks for a tool, so the wire shape lives here with the code that needs it.
//
// The gateway speaks the OpenAI chat-completions dialect, so these are the
// field names it expects and not an invention of ours.

// apiAIToolsGo emits internal/ai/tools.go.
func apiAIToolsGo() string {
	return `package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Tool is one thing the model may ask for, as it is described to the model.
//
// Schema is a JSON Schema object. The model reads Name first and Description
// second, so both are load-bearing: a tool called "get_data" with the
// description "gets data" will be chosen at random.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]interface{}
}

// ToolCall is the model asking for one.
type ToolCall struct {
	ID        string
	Name      string
	Arguments map[string]interface{}
}

// Turn is one reply. Either the model answered, or it asked for tools, and a
// well-behaved model does not do both, though nothing stops it, so both
// fields are read.
type Turn struct {
	Text      string
	ToolCalls []ToolCall
	Usage     *Usage
}

// WireMessage is one message as the gateway wants it.
//
// Role is "system", "user", "assistant" or "tool". An assistant turn that
// asked for tools carries ToolCalls and usually no Content; the result of
// running one is a "tool" message carrying ToolCallID and the output as
// Content. Sending a tool result without its id, or in the wrong order, is
// the commonest way this breaks: the model is matching them up by id.
type WireMessage struct {
	Role       string     ` + backtick(`json:"role"`) + `
	Content    string     ` + backtick(`json:"content,omitempty"`) + `
	ToolCalls  []wireCall ` + backtick(`json:"tool_calls,omitempty"`) + `
	ToolCallID string     ` + backtick(`json:"tool_call_id,omitempty"`) + `
}

type wireCall struct {
	ID       string       ` + backtick(`json:"id"`) + `
	Type     string       ` + backtick(`json:"type"`) + `
	Function wireFunction ` + backtick(`json:"function"`) + `
}

type wireFunction struct {
	Name string ` + backtick(`json:"name"`) + `
	// Arguments is a JSON document in a string, not an object. That is the
	// dialect, not a mistake: the model streams it as text and it may not
	// parse until the last chunk has arrived.
	Arguments string ` + backtick(`json:"arguments"`) + `
}

// AssistantTurn renders a Turn back into a message, for the next request.
//
// The conversation has to carry the model's own tool request forward or the
// tool results that follow it refer to nothing.
func AssistantTurn(turn *Turn) WireMessage {
	out := WireMessage{Role: "assistant", Content: turn.Text}
	for _, call := range turn.ToolCalls {
		encoded, err := json.Marshal(call.Arguments)
		if err != nil {
			encoded = []byte("{}")
		}
		out.ToolCalls = append(out.ToolCalls, wireCall{
			ID:       call.ID,
			Type:     "function",
			Function: wireFunction{Name: call.Name, Arguments: string(encoded)},
		})
	}
	return out
}

// ToolResult is the message that answers one call.
func ToolResult(callID, content string) WireMessage {
	return WireMessage{Role: "tool", ToolCallID: callID, Content: content}
}

// microsOf turns a gateway's reported cost into millionths, and nothing into
// nothing.
func microsOf(cost *float64) *int64 {
	if cost == nil {
		return nil
	}
	micros := int64(*cost * 1000000)
	return &micros
}

// Converse sends a conversation and returns one turn.
//
// One round trip, deliberately. The loop that runs tools and asks again lives
// above this, where it can be stopped, counted and audited; a helper that
// quietly made five model calls would hide the thing most worth watching.
func (a *AI) Converse(ctx context.Context, messages []WireMessage, tools []Tool, maxTokens int) (*Turn, error) {
	if maxTokens <= 0 {
		maxTokens = 1024
	}

	body := map[string]interface{}{
		"model":      a.model,
		"max_tokens": maxTokens,
		"messages":   messages,
	}
	if len(tools) > 0 {
		described := make([]map[string]interface{}, 0, len(tools))
		for _, tool := range tools {
			schema := tool.Schema
			if schema == nil {
				schema = map[string]interface{}{"type": "object", "properties": map[string]interface{}{}}
			}
			described = append(described, map[string]interface{}{
				"type": "function",
				"function": map[string]interface{}{
					"name":        tool.Name,
					"description": tool.Description,
					"parameters":  schema,
				},
			})
		}
		body["tools"] = described
		body["tool_choice"] = "auto"
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	// Through apply, so a provider that needs an extra header gets it here
	// too. Setting them inline is how the tool-calling path ends up being the
	// one that does not work on Cloudflare.
	a.apply(httpReq)

	// Inside our own outbound limit before the gateway's. Refuses rather than
	// waits past pacingBudget, because there is a person at the other end of a
	// completion and a 429 with a real number beats a spinner (grit#333).
	if err := a.paceOut(ctx); err != nil {
		return nil, err
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("calling %s: %w", a.Describe(), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("%s error (%d): %s", a.Describe(), resp.StatusCode, string(respBody))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content   string     ` + backtick(`json:"content"`) + `
				ToolCalls []wireCall ` + backtick(`json:"tool_calls"`) + `
			} ` + backtick(`json:"message"`) + `
		} ` + backtick(`json:"choices"`) + `
		Usage struct {
			PromptTokens     int ` + backtick(`json:"prompt_tokens"`) + `
			CompletionTokens int ` + backtick(`json:"completion_tokens"`) + `
			// OpenRouter reports this; the others leave it out, and a
			// missing key decodes to zero, which is why the field below is
			// a pointer rather than a comparison with zero.
			Cost *float64 ` + backtick(`json:"cost"`) + `
		} ` + backtick(`json:"usage"`) + `
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}
	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("the model returned no choices")
	}

	message := result.Choices[0].Message
	turn := &Turn{
		Text: message.Content,
		Usage: &Usage{
			InputTokens:  result.Usage.PromptTokens,
			OutputTokens: result.Usage.CompletionTokens,
			CostMicros:   microsOf(result.Usage.Cost),
		},
	}
	for _, call := range message.ToolCalls {
		args := map[string]interface{}{}
		if call.Function.Arguments != "" {
			// A model that produced invalid JSON here has made a mistake the
			// tool will report better than we can, so the call goes ahead with
			// what parsed rather than failing the whole turn.
			_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
		}
		turn.ToolCalls = append(turn.ToolCalls, ToolCall{
			ID:        call.ID,
			Name:      call.Function.Name,
			Arguments: args,
		})
	}
	return turn, nil
}
`
}
