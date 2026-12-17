package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

func writeAIFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		filepath.Join(apiRoot, "internal", "ai", "ai.go"):       aiServiceGo(),
		filepath.Join(apiRoot, "internal", "handlers", "ai.go"): aiHandlerGo(),
	}

	for path, content := range files {
		content = strings.ReplaceAll(content, "{{MODULE}}", module)
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

func aiServiceGo() string {
	return `package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"{{MODULE}}/internal/pace"
)

// Message represents a chat message.
type Message struct {
	Role    string ` + "`" + `json:"role"` + "`" + `
	Content string ` + "`" + `json:"content"` + "`" + `
}

// CompletionRequest holds the input for a completion.
type CompletionRequest struct {
	Prompt      string    ` + "`" + `json:"prompt"` + "`" + `
	Messages    []Message ` + "`" + `json:"messages,omitempty"` + "`" + `
	MaxTokens   int       ` + "`" + `json:"max_tokens,omitempty"` + "`" + `
	Temperature float64   ` + "`" + `json:"temperature,omitempty"` + "`" + `
}

// CompletionResponse holds the AI response.
type CompletionResponse struct {
	Content string ` + "`" + `json:"content"` + "`" + `
	Model   string ` + "`" + `json:"model"` + "`" + `
	Usage   *Usage ` + "`" + `json:"usage,omitempty"` + "`" + `
}

// Usage contains token usage information.
type Usage struct {
	InputTokens  int ` + "`" + `json:"input_tokens"` + "`" + `
	OutputTokens int ` + "`" + `json:"output_tokens"` + "`" + `

	// CostMicros is what the gateway says this call cost, in millionths of
	// its currency, and nil when it says nothing.
	//
	// Reported rather than calculated. OpenRouter returns a cost on every
	// response; the others do not, and working one out here from a rate card
	// copied into a template would produce a number people put in budgets
	// and nobody could check.
	CostMicros *int64 ` + "`" + `json:"cost_micros,omitempty"` + "`" + `
}

// StreamHandler is called for each chunk of a streamed response.
type StreamHandler func(chunk string) error

// Gateways this talks to, by the name you put in AI_PROVIDER.
//
// All three speak the OpenAI chat-completions dialect, which is the whole
// reason one client covers them: the differences are the address, one header,
// and what the key is called. Anything that needed a different request shape
// would be a second client, not a case in a switch.
const (
	// Vercel AI Gateway. One key, hundreds of models, "creator/model" ids.
	ProviderVercel = "vercel"
	// OpenRouter. One key, "org/model" ids, standard tool calling.
	ProviderOpenRouter = "openrouter"
	// Cloudflare AI Gateway, through its REST API. The key is a Cloudflare
	// API token rather than a provider key, and the account id is part of the
	// address, which is why this one needs more than a URL.
	ProviderCloudflare = "cloudflare"
)

// Options is how the service is built.
//
// A struct rather than six positional arguments, because two of them only
// apply to one provider and a call site passing "" twice tells a reader
// nothing about why.
type Options struct {
	// Provider is one of the constants above. Empty means Vercel, which is
	// what every project scaffolded before this had.
	Provider string
	APIKey   string
	Model    string
	// BaseURL overrides the provider's own address. Set it for a self-hosted
	// or proxied endpoint; leave it empty and the provider decides.
	BaseURL string
	// AccountID is the Cloudflare account the gateway belongs to. Required
	// for Cloudflare, ignored elsewhere, and it is in the URL rather than a
	// header.
	AccountID string
	// GatewayID names a Cloudflare gateway. Workers AI models require it;
	// third-party models fall back to the account's "default" gateway.
	GatewayID string
	// RPS paces calls to the gateway, to stay inside the limit it enforces
	// instead of discovering it as a 429. Zero reads AI_GATEWAY_RPS from the
	// environment, and nothing set there means unpaced, which is what every
	// project had before (grit#333).
	RPS   float64
	Burst int
}

// AI provides text generation through an OpenAI-compatible gateway.
type AI struct {
	provider string
	apiKey   string
	model    string
	baseURL  string
	headers  map[string]string
	client   *http.Client
	pace     *pace.Limiter
}

// New creates a service backed by Vercel AI Gateway.
//
// Kept as it was, because projects call it and a signature change would break
// them for no benefit. Anything other than Vercel goes through NewWithOptions.
func New(apiKey, model, baseURL string) *AI {
	return NewWithOptions(Options{Provider: ProviderVercel, APIKey: apiKey, Model: model, BaseURL: baseURL})
}

// NewWithOptions creates a service for any supported gateway.
func NewWithOptions(o Options) *AI {
	provider := strings.ToLower(strings.TrimSpace(o.Provider))
	if provider == "" {
		provider = ProviderVercel
	}

	baseURL := strings.TrimRight(strings.TrimSpace(o.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL(provider, o.AccountID)
	}

	headers := map[string]string{}
	if provider == ProviderCloudflare && strings.TrimSpace(o.GatewayID) != "" {
		// Named rather than always sent: Cloudflare routes to the account's
		// "default" gateway without it, and a wrong id is a 404 that reads
		// like a missing model.
		headers["cf-aig-gateway-id"] = strings.TrimSpace(o.GatewayID)
	}

	limiter := pace.New("the AI gateway", o.RPS, o.Burst)
	if limiter == nil {
		limiter = pace.FromEnv("the AI gateway", "AI_GATEWAY_RPS", "AI_GATEWAY_BURST")
	}

	return &AI{
		provider: provider,
		apiKey:   o.APIKey,
		model:    o.Model,
		baseURL:  baseURL,
		headers:  headers,
		client:   &http.Client{Timeout: 120 * time.Second},
		pace:     limiter,
	}
}

// Pace is the outbound limiter, for a startup line that says what it is set
// to. Nil means unpaced, and Describe says so.
func (a *AI) Pace() *pace.Limiter { return a.pace }

// pacingBudget is how long a completion may be held to stay inside our own
// outbound limit before the caller is told instead.
//
// Two seconds because that is roughly where a person stops reading a spinner
// as "working" and starts reading it as "broken", and a completion is usually
// several seconds anyway, so two more is inside the noise. Past it, the honest
// answer is the number: see paceOut. A variable so a test need not wait.
var pacingBudget = 2 * time.Second

// paceOut holds this call inside the application's own outbound limit, or
// refuses it when the wait would be long enough that a person would rather be
// told how long.
//
// The refusal is reported as *RateLimited, the same type a provider's 429
// produces, because to everything downstream it is the same fact: too many
// calls, and here is how long to leave it. The difference is that the gateway
// was never asked, which is the point of pacing, and that the number is
// computed from our own bucket rather than read off a header.
func (a *AI) paceOut(ctx context.Context) error {
	err := a.pace.Within(ctx, pacingBudget)
	if err == nil {
		return nil
	}
	var delayed *pace.Delayed
	if errors.As(err, &delayed) {
		return &RateLimited{
			Provider:   a.Describe(),
			Body:       delayed.Error(),
			RetryAfter: delayed.RetryAfter,
			Local:      true,
		}
	}
	return err
}

func defaultBaseURL(provider, accountID string) string {
	switch provider {
	case ProviderOpenRouter:
		return "https://openrouter.ai/api/v1"
	case ProviderCloudflare:
		// The REST route, which Cloudflare documents as the current one. The
		// gateway.ai.cloudflare.com/compat endpoint is marked deprecated for
		// single-model calls, so it is not what a new project should be
		// pointed at.
		return "https://api.cloudflare.com/client/v4/accounts/" + strings.TrimSpace(accountID) + "/ai/v1"
	default:
		return "https://ai-gateway.vercel.sh/v1"
	}
}

// Provider is which gateway this is talking to, for an error message that
// names the right thing to go and check.
func (a *AI) Provider() string { return a.provider }

// Model is the model id as configured.
func (a *AI) Model() string { return a.model }

// Describe names the gateway the way an operator would say it.
func (a *AI) Describe() string {
	switch a.provider {
	case ProviderOpenRouter:
		return "OpenRouter"
	case ProviderCloudflare:
		return "Cloudflare AI Gateway"
	default:
		return "Vercel AI Gateway"
	}
}

// apply sets the headers every request to this provider needs.
func (a *AI) apply(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	for name, value := range a.headers {
		req.Header.Set(name, value)
	}
}

// Ping makes the smallest real call this gateway accepts and reports what
// came back.
//
// Worth having as its own method rather than a documented curl: the failure
// everybody actually hits is configuration, and the difference between a key
// the gateway refused, a model it has never heard of and a network that never
// reached it is three different afternoons.
func (a *AI) Ping(ctx context.Context) error {
	_, err := a.Complete(ctx, CompletionRequest{
		Prompt:    "Reply with the single word: ok",
		MaxTokens: 5,
	})
	return err
}

// RateLimited is a provider's 429, with whatever it said about how long to
// wait. The message keeps the "(429)" spelling every caller classifies on, so
// nothing that reads the text has to change; what is new is RetryAfter, which
// lets the API answer with the provider's own number instead of inventing
// "try again shortly" (grit#333).
//
// Nothing here waits. A completion is on a request path with a person at the
// other end of it, and holding their browser open for twenty seconds is worse
// than telling them the truth about how long the gateway wants.
type RateLimited struct {
	Provider string
	Body     string

	// RetryAfter is what the provider asked for, and zero when it sent no
	// Retry-After at all. Zero means "the provider did not say", which is why
	// a caller checks for it rather than printing it.
	RetryAfter time.Duration

	// Local marks a refusal by this application's own outbound limiter rather
	// than by the gateway, which was never asked. The same type on purpose,
	// because downstream it is the same fact and answers the same 429, but an
	// operator told "the gateway is rate limiting this key" about a limit they
	// set themselves goes and looks in the wrong place, which is the dishonesty
	// this whole feature exists to remove (grit#333).
	Local bool
}

func (e *RateLimited) Error() string {
	return fmt.Sprintf("%s error (429): %s", e.Provider, e.Body)
}

// parseRetryAfter reads RFC 9110's Retry-After in both of its spellings:
// delta-seconds, which is what every provider actually sends, and an HTTP-date,
// which the grammar allows and a few proxies emit. Reports false when the
// header is absent or is neither, so a caller can tell "the provider said
// nothing" from "the provider said zero".
//
// It never returns a negative duration: a date already in the past means wait
// no longer, not wait backwards.
func parseRetryAfter(h http.Header, now time.Time) (time.Duration, bool) {
	raw := strings.TrimSpace(h.Get("Retry-After"))
	if raw == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs <= 0 {
			return 0, true
		}
		return time.Duration(secs) * time.Second, true
	}
	at, err := http.ParseTime(raw)
	if err != nil {
		return 0, false
	}
	if d := at.Sub(now); d > 0 {
		return d, true
	}
	return 0, true
}

// httpError turns a non-2xx answer into an error. A 429 gets its own type so
// the caller can read the provider's own Retry-After; everything else keeps
// the formatted string every classifier already matches on.
func (a *AI) httpError(resp *http.Response) error {
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusTooManyRequests {
		wait, _ := parseRetryAfter(resp.Header, time.Now())
		return &RateLimited{Provider: a.Describe(), Body: string(respBody), RetryAfter: wait}
	}
	return fmt.Errorf("%s error (%d): %s", a.Describe(), resp.StatusCode, string(respBody))
}

// Complete generates a response from a single prompt or conversation.
func (a *AI) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	messages := req.Messages
	if len(messages) == 0 && req.Prompt != "" {
		messages = []Message{{Role: "user", Content: req.Prompt}}
	}

	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 1024
	}

	body := map[string]interface{}{
		"model":      a.model,
		"max_tokens": maxTokens,
		"messages":   messages,
	}
	if req.Temperature > 0 {
		body["temperature"] = req.Temperature
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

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
		return nil, a.httpError(resp)
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string ` + "`" + `json:"content"` + "`" + `
			} ` + "`" + `json:"message"` + "`" + `
		} ` + "`" + `json:"choices"` + "`" + `
		Model string ` + "`" + `json:"model"` + "`" + `
		Usage struct {
			PromptTokens     int ` + "`" + `json:"prompt_tokens"` + "`" + `
			CompletionTokens int ` + "`" + `json:"completion_tokens"` + "`" + `
		} ` + "`" + `json:"usage"` + "`" + `
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	content := ""
	if len(result.Choices) > 0 {
		content = result.Choices[0].Message.Content
	}

	return &CompletionResponse{
		Content: content,
		Model:   result.Model,
		Usage: &Usage{
			InputTokens:  result.Usage.PromptTokens,
			OutputTokens: result.Usage.CompletionTokens,
		},
	}, nil
}

// Stream generates a streaming response, calling handler for each chunk.
func (a *AI) Stream(ctx context.Context, req CompletionRequest, handler StreamHandler) error {
	messages := req.Messages
	if len(messages) == 0 && req.Prompt != "" {
		messages = []Message{{Role: "user", Content: req.Prompt}}
	}

	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 1024
	}

	body := map[string]interface{}{
		"model":      a.model,
		"max_tokens": maxTokens,
		"messages":   messages,
		"stream":     true,
	}
	if req.Temperature > 0 {
		body["temperature"] = req.Temperature
	}

	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshaling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}

	a.apply(httpReq)

	// Inside our own outbound limit before the gateway's. Refuses rather than
	// waits past pacingBudget, because there is a person at the other end of a
	// completion and a 429 with a real number beats a spinner (grit#333).
	if err := a.paceOut(ctx); err != nil {
		return err
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("calling %s: %w", a.Describe(), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return a.httpError(resp)
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var event struct {
			Choices []struct {
				Delta struct {
					Content string ` + "`" + `json:"content"` + "`" + `
				} ` + "`" + `json:"delta"` + "`" + `
			} ` + "`" + `json:"choices"` + "`" + `
		}

		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}

		if len(event.Choices) > 0 && event.Choices[0].Delta.Content != "" {
			if err := handler(event.Choices[0].Delta.Content); err != nil {
				return err
			}
		}
	}

	return scanner.Err()
}
`
}

func aiHandlerGo() string {
	return `package handlers

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"{{MODULE}}/internal/ai"
	"{{MODULE}}/internal/respond"
)

// aiFailure turns an error from the ai package into something the caller can
// act on, and logs the rest.
//
// These cases need different responses from whoever hits them and used to be
// one message: a key the gateway rejected, a rate limit, a model that does not
// exist, and everything else. The gateway's own reply is logged rather than
// returned, since it is somebody else's error text and may quote the request
// back.
//
// Worth having because the generic version cost real time: the API said
// "Failed to generate completion" while the gateway had said "Authentication
// failed. Create an API key and set in AI_GATEWAY_API_KEY", which is the whole
// answer.
// isUnreachable says the request never got an answer.
//
// Matched on the words Go's own transport uses, because the alternative is
// threading a typed error through four layers to answer one question.
func isUnreachable(msg string) bool {
	for _, mark := range []string{
		"i/o timeout",
		"no such host",
		"connection refused",
		"network is unreachable",
		"context deadline exceeded",
		"TLS handshake timeout",
		"actively refused",
	} {
		if strings.Contains(msg, mark) {
			return true
		}
	}
	return false
}

// pacedLocally reports a refusal by this application's own outbound limiter,
// with how long it would have waited. The wait is always set on one of these,
// because it is computed from our own bucket rather than read off a header.
// localWait is pacedLocally as a predicate, for the switch above: a case that
// calls a two-result function cannot also bind its first result.
func localWait(err error) bool {
	_, ok := pacedLocally(err)
	return ok
}

func pacedLocally(err error) (time.Duration, bool) {
	var limited *ai.RateLimited
	if errors.As(err, &limited) && limited.Local {
		return limited.RetryAfter, true
	}
	return 0, false
}

// retryAfterOf reports what the gateway asked for, when it was a 429 and it
// said. False covers both "not a rate limit" and "it did not say", because
// there is nothing to print in either case.
func retryAfterOf(err error) (time.Duration, bool) {
	var limited *ai.RateLimited
	if errors.As(err, &limited) && limited.RetryAfter > 0 {
		return limited.RetryAfter, true
	}
	return 0, false
}

func aiFailure(c *gin.Context, op string, err error) {
	log.Printf("[ai] %s: %v", op, err)

	msg := err.Error()
	switch {
	case isUnreachable(msg):
		// No status code, because nothing answered. Worth its own case: the
		// generic message sends somebody to check a key that is fine, and the
		// cause is usually their own network or a provider outage.
		respond.Fail(c, respond.CodeAIError, "The AI gateway could not be reached, so nothing was sent. This is a "+
			"network problem rather than a key or a model: check this machine's "+
			"connection, then the provider's status.")
	case strings.Contains(msg, "(401)"):
		respond.Fail(c, respond.CodeAIUnauthorized, "The AI gateway rejected the API key. Check AI_GATEWAY_API_KEY " + "in your .env, and that it is a gateway key rather than a provider key.")
	case strings.Contains(msg, "(403)"):
		// 403 from the gateway is usually entitlement rather than identity:
		// the key is real and the plan does not cover the model. The default
		// AI_GATEWAY_MODEL is a large one, so this is what a free-tier key
		// meets first, and "rejected the key" sends people to look in the
		// wrong place.
		respond.Fail(c, respond.CodeAIForbidden, "The AI gateway accepted the key but refused the request. This is " + "usually the plan not covering AI_GATEWAY_MODEL. The server log has " + "the gateway's own words.")
	case localWait(err):
		// Our own limiter, not theirs. Answered as 429 with a Retry-After
		// because that is what it is, and worded so nobody goes to check a
		// gateway that never saw the request.
		wait, _ := pacedLocally(err)
		secs := int((wait + time.Second - 1) / time.Second)
		if secs < 1 {
			secs = 1
		}
		c.Header("Retry-After", strconv.Itoa(secs))
		respond.Fail(c, respond.CodeAIRateLimited, fmt.Sprintf(
			"This application is pacing its own calls to the AI gateway and is at its limit. "+
				"Try again in %d seconds, or raise AI_GATEWAY_RPS in .env.", secs))
	case strings.Contains(msg, "(429)"):
		// The gateway usually says how long to wait, and its own number beats
		// "shortly". AI_RATE_LIMITED answers 429, so Retry-After on the way
		// back out is the standard spelling of the same thing and a client can
		// act on it without reading the sentence (grit#333).
		if wait, ok := retryAfterOf(err); ok {
			secs := int((wait + time.Second - 1) / time.Second)
			c.Header("Retry-After", strconv.Itoa(secs))
			respond.Fail(c, respond.CodeAIRateLimited, fmt.Sprintf(
				"The AI gateway is rate limiting this key. It asked to be left for %d seconds.", secs))
			return
		}
		respond.Fail(c, respond.CodeAIRateLimited, "The AI gateway is rate limiting this key "+
			"and did not say for how long. Try again shortly.")
	case strings.Contains(msg, "(404)"):
		respond.Fail(c, respond.CodeAIModelNotFound, "The AI gateway does not know that model. Check AI_GATEWAY_MODEL " + "in your .env.")
	default:
		respond.Fail(c, respond.CodeAIError, "The AI gateway did not answer. The server log has the detail.")
	}
}

// AIHandler handles AI completion endpoints.
type AIHandler struct {
	AI *ai.AI
}

type CompleteRequest struct {
	Prompt      string  ` + "`" + `json:"prompt" binding:"required"` + "`" + `
	MaxTokens   int     ` + "`" + `json:"max_tokens"` + "`" + `
	Temperature float64 ` + "`" + `json:"temperature"` + "`" + `
}

type ChatRequest struct {
	Messages    []ai.Message ` + "`" + `json:"messages" binding:"required"` + "`" + `
	MaxTokens   int          ` + "`" + `json:"max_tokens"` + "`" + `
	Temperature float64      ` + "`" + `json:"temperature"` + "`" + `
}

// Status says whether a model is configured and, when asked to, whether it
// answers.
//
// GET without ?check=1 reports configuration only and costs nothing. With it,
// one five-token call goes out, which is the difference between a screen that
// claims to be connected and a screen that has checked.
//
// It exists because every AI failure in a new project is configuration, and
// the three causes look identical from the outside: a key the gateway refused,
// a model it has never heard of, and a network that never reached it. The
// first person to find out should not be somebody asking a question.
func (h *AIHandler) Status(c *gin.Context) {
	if h.AI == nil {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{
			"configured": false,
			"reason":     "No AI_GATEWAY_API_KEY is set, so no model is configured.",
		}})
		return
	}

	out := gin.H{
		"configured": true,
		"provider":   h.AI.Provider(),
		"gateway":    h.AI.Describe(),
		"model":      h.AI.Model(),
	}
	if c.Query("check") != "1" {
		c.JSON(http.StatusOK, gin.H{"data": out})
		return
	}

	if err := h.AI.Ping(c.Request.Context()); err != nil {
		// Not an HTTP error: the request to this endpoint worked, and what it
		// found out is the answer. A 500 here would be read as this endpoint
		// being broken.
		log.Printf("[ai] status check: %v", err)
		out["reachable"] = false
		out["detail"] = pingDetail(err)
		c.JSON(http.StatusOK, gin.H{"data": out})
		return
	}
	out["reachable"] = true
	c.JSON(http.StatusOK, gin.H{"data": out})
}

// pingDetail is the same classification aiFailure makes, as a sentence for a
// screen rather than an error envelope.
func pingDetail(err error) string {
	msg := err.Error()
	switch {
	case isUnreachable(msg):
		return "The gateway could not be reached, so nothing was sent. That is this machine's " +
			"network or the provider being down, not your key or your model."
	case strings.Contains(msg, "(401)"):
		return "The gateway refused the key. Check AI_GATEWAY_API_KEY, and that it is a key for " +
			"the provider named above."
	case strings.Contains(msg, "(403)"):
		return "The key was accepted and the request refused. Usually the plan does not cover " +
			"this model."
	case strings.Contains(msg, "(404)"):
		return "The gateway does not know that model. Check AI_GATEWAY_MODEL against the " +
			"provider's own list."
	case localWait(err):
		// The ping never left this process, so nothing about the gateway was
		// established. Saying it is configured correctly here would be a claim
		// the check did not make.
		wait, _ := pacedLocally(err)
		return fmt.Sprintf("This application paced the check and did not send it: it is at the "+
			"AI_GATEWAY_RPS limit set in .env. Try again in %d seconds.",
			int((wait+time.Second-1)/time.Second))
	case strings.Contains(msg, "(429)"):
		if wait, ok := retryAfterOf(err); ok {
			return fmt.Sprintf("The gateway is rate limiting this key. It is configured correctly; "+
				"it asked to be left for %d seconds.", int((wait+time.Second-1)/time.Second))
		}
		return "The gateway is rate limiting this key. It is configured correctly; try again " +
			"shortly."
	default:
		return "The gateway answered with an error. The server log has its own words."
	}
}

// Complete handles a single prompt completion.
func (h *AIHandler) Complete(c *gin.Context) {
	if h.AI == nil {
		respond.Fail(c, respond.CodeAIUnavailable, "AI service is not configured")
		return
	}

	var req CompleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond.Invalid(c, err)
		return
	}

	resp, err := h.AI.Complete(c.Request.Context(), ai.CompletionRequest{
		Prompt:      req.Prompt,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
	})
	if err != nil {
		aiFailure(c, "complete", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": resp,
	})
}

// Chat handles a multi-turn conversation.
func (h *AIHandler) Chat(c *gin.Context) {
	if h.AI == nil {
		respond.Fail(c, respond.CodeAIUnavailable, "AI service is not configured")
		return
	}

	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond.Invalid(c, err)
		return
	}

	resp, err := h.AI.Complete(c.Request.Context(), ai.CompletionRequest{
		Messages:    req.Messages,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
	})
	if err != nil {
		aiFailure(c, "chat", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": resp,
	})
}

// Stream handles a streaming completion via SSE.
func (h *AIHandler) Stream(c *gin.Context) {
	if h.AI == nil {
		respond.Fail(c, respond.CodeAIUnavailable, "AI service is not configured")
		return
	}

	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond.Invalid(c, err)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")

	err := h.AI.Stream(c.Request.Context(), ai.CompletionRequest{
		Messages:    req.Messages,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
	}, func(chunk string) error {
		c.SSEvent("message", chunk)
		c.Writer.Flush()
		return nil
	})

	if err != nil {
		c.SSEvent("error", fmt.Sprintf("Stream error: %v", err))
		c.Writer.Flush()
	}

	c.SSEvent("done", "[DONE]")
	c.Writer.Flush()
}
`
}
