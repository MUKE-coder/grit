package scaffold

// The running app's MCP server.
//
// Not to be confused with `grit mcp serve`, which is the CLI's: that one reads
// the checkout and tells an agent where the code lives, at build time, for a
// developer. This one is the opposite end. It runs inside the deployed API and
// hands an agent the application's own data, as whoever is holding the
// credential, so somebody can point Claude or Cursor at their live system and
// ask it about their rows.
//
// The whole design rests on one decision: **the tools do not query the
// database.** They build an ordinary HTTP request and run it through the same
// gin engine that serves the public API, carrying the caller's own headers.
//
// That is worth stating plainly because the alternative is what most
// implementations do, and it is how an MCP endpoint becomes the hole in an
// otherwise careful permission system. A tool that reaches for the database
// has to re-implement authentication, the role checks, the row policies, the
// tenant scope, the confidential-resource rules, the activity log and the rate
// limit, and it has to keep re-implementing them every time one of those
// changes. One of them will be missed. Dispatching through the router cannot
// miss any of them, because there is no second path to keep in step: it is the
// first path, called from inside the process.
//
// What that buys, concretely, with no code of its own: a publishable key still
// cannot reach a protected route, a member of one organisation still cannot
// read another's rows, a resource generated --confidential is still invisible,
// a row the policy excludes is still excluded, and every write still lands in
// the activity log attributed to the right person.
//
// Writes are off by default. Reading your data through an agent is a different
// risk from letting one change it, and the second should be a decision
// somebody makes rather than a default they discover.

// apiMCPServerGo emits internal/mcp/server.go: the protocol and the handler.
//
// No struct tags anywhere in this file, deliberately. JSON-RPC is decoded into
// maps and encoded from maps, which costs a little type safety in a protocol
// shim and saves every tag in the file from being written as a backtick
// escaped inside a Go raw string, which is where this kind of template
// usually acquires its first bug.
func apiMCPServerGo() string {
	return `package mcp

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// The MCP revision this server implements. A client that asks for another one
// gets its own version echoed back when we can speak it, which is what the
// specification asks for and what every current client sends.
const defaultProtocolVersion = "2025-06-18"

// apiVersion is the API prefix the meta tools reach, kept here rather than
// imported so this package depends on nothing in the project.
var apiVersion = "v1"

// Server answers MCP over HTTP, as JSON-RPC 2.0 on a single endpoint.
//
// It holds the engine it is mounted on, because every tool answers by making
// a request to it. See the package that writes this file for why that is the
// whole point rather than a shortcut.
type Server struct {
	engine  *gin.Engine
	name    string
	version string

	// instructions is shown to the agent once, on connect. It is where an
	// operator says what this system is for and how their team uses it, which
	// is the difference between an agent that guesses at your domain and one
	// that is told. Set with MCP_INSTRUCTIONS.
	instructions string

	// writes gates every tool that changes anything. Off unless
	// MCP_WRITE_ENABLED is true.
	writes bool

	// routes is gin's table, as a set, so a tool can be checked against the
	// routes that exist. Built once: the router is fixed by the time the
	// first request arrives.
	once   sync.Once
	routes map[string]bool

	// live, when set, is asked for the instructions on every connect, so an
	// operator editing them in the admin does not need a deploy to change
	// what the next agent is told. The field above is the fallback: what the
	// environment said when the process started.
	live func(*gin.Context) string

	// file reads a file somebody attached to a conversation, when the
	// assistant is wired up. A hook rather than a database handle, for the
	// same reason as live: this package reaches the application through the
	// router and through functions handed to it, and depends on none of it.
	// Nil in an installation with no assistant, and import_rows is then not
	// offered rather than offered and broken.
	file func(*gin.Context, string) (*AttachedFile, error)
}

// AttachedFile is a file from a conversation, as the tools see it.
type AttachedFile struct {
	Name    string
	Headers []string
	Content string
}

// WithFiles wires up the attachment reader. Called from routes.go, where the
// chat store is already built.
func (s *Server) WithFiles(read func(*gin.Context, string) (*AttachedFile, error)) *Server {
	s.file = read
	return s
}

// serves reports whether the engine has this exact route.
//
// Built once from gin's own table, which is the thing that is right by
// construction: a tool whose route does not exist answers 404 to every call,
// and an agent cannot tell that from a refusal. The built-in blog tools did
// exactly that for a release.
//
// Compared on the route pattern, not a concrete path, because that is what
// both sides speak: "/api/v1/contacts/:id" is what gin registered and what a
// tool declares.
func (s *Server) serves(method, pattern string) bool {
	s.once.Do(func() {
		s.routes = map[string]bool{}
		for _, route := range s.engine.Routes() {
			s.routes[strings.ToUpper(route.Method)+" "+route.Path] = true
		}
	})
	return s.routes[strings.ToUpper(method)+" "+pattern]
}

// InstructionsFrom makes the server read its instructions per request.
//
// A function rather than a value because the point is that the value changes:
// somebody writes a paragraph about their domain in the admin, and the next
// agent to connect is told it. Nil leaves the environment's copy in place,
// which is what a project that has not wired a settings store gets.
func (s *Server) InstructionsFrom(read func(*gin.Context) string) {
	s.live = read
}

// instructionsFor is the text this caller should be shown.
func (s *Server) instructionsFor(c *gin.Context) string {
	if s.live != nil {
		if text := strings.TrimSpace(s.live(c)); text != "" {
			return text
		}
	}
	return s.instructions
}

func New(engine *gin.Engine, name, version, instructions string, writes bool) *Server {
	apiVersion = version
	return &Server{
		engine:       engine,
		name:         name,
		version:      version,
		instructions: instructions,
		writes:       writes,
	}
}

// Handle is the gin handler. Mount it behind the same authentication the rest
// of the API uses: by the time this runs, the caller is already whoever their
// credential says they are, and every tool below inherits that.
func (s *Server) Handle(c *gin.Context) {
	var req map[string]interface{}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusOK, errorFor(nil, -32700, "the request body is not JSON"))
		return
	}

	id, _ := req["id"]
	method, _ := req["method"].(string)

	// A notification has no id and expects no answer. "initialized" is the
	// one every client sends after the handshake.
	if id == nil && strings.HasPrefix(method, "notifications/") {
		c.Status(http.StatusAccepted)
		return
	}

	params := map[string]interface{}{}
	if raw, ok := req["params"].(map[string]interface{}); ok {
		params = raw
	}

	switch method {
	case "initialize":
		c.JSON(http.StatusOK, resultFor(id, s.initialize(c, params)))
	case "ping":
		c.JSON(http.StatusOK, resultFor(id, map[string]interface{}{}))
	case "tools/list":
		c.JSON(http.StatusOK, resultFor(id, map[string]interface{}{"tools": s.toolList(c)}))
	case "tools/call":
		c.JSON(http.StatusOK, resultFor(id, s.callTool(c, params)))
	default:
		c.JSON(http.StatusOK, errorFor(id, -32601, "this server does not implement "+method))
	}
}

func (s *Server) initialize(c *gin.Context, params map[string]interface{}) map[string]interface{} {
	version := defaultProtocolVersion
	if asked, ok := params["protocolVersion"].(string); ok && asked != "" {
		version = asked
	}
	out := map[string]interface{}{
		"protocolVersion": version,
		"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
		"serverInfo":      map[string]interface{}{"name": s.name, "version": s.version},
	}
	if text := s.instructionsFor(c); text != "" {
		out["instructions"] = text
	}
	return out
}

func resultFor(id interface{}, result interface{}) map[string]interface{} {
	return map[string]interface{}{"jsonrpc": "2.0", "id": id, "result": result}
}

func errorFor(id interface{}, code int, message string) map[string]interface{} {
	return map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   map[string]interface{}{"code": code, "message": message},
	}
}

// text is a tool result in the shape MCP expects. isError does not fail the
// JSON-RPC call: it tells the agent the tool itself refused, which is what an
// HTTP 403 from the API below is, and the agent is expected to read it and
// adjust rather than retry.
func text(body string, isError bool) map[string]interface{} {
	return map[string]interface{}{
		"content": []map[string]interface{}{{"type": "text", "text": body}},
		"isError": isError,
	}
}
`
}

// apiMCPCallGo emits internal/mcp/call.go: the dispatch into the engine.
func apiMCPCallGo() string {
	return `package mcp

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// recorder is the ResponseWriter the internal request writes into.
//
// Written out rather than borrowing httptest.ResponseRecorder, which lives in
// a testing package and does not belong in a binary that serves traffic.
type recorder struct {
	status int
	header http.Header
	body   bytes.Buffer
}

func newRecorder() *recorder {
	return &recorder{status: http.StatusOK, header: http.Header{}}
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
func (r *recorder) WriteHeader(status int)      { r.status = status }

// headersCarriedInward are the request headers an internal call inherits.
//
// Authorization and the API key are what make the call run as the person who
// opened the MCP session rather than as nobody. X-Organization-ID carries the
// active organisation, so an agent working in one organisation stays in it.
//
// Cookie and X-CSRF-Token are here for the other caller. An outside agent
// arrives with a key; somebody using the Ask panel arrives with a browser
// session, and without the cookie every tool they called ran signed out and
// came back "Authentication required". It looked like it worked, because the
// only read anybody tried first was a public route.
//
// The CSRF token rides along because the same middleware that checks it for a
// browser checks it here: the pair is the token the caller already sent, so
// the inward request is as entitled as the outward one and no less.
//
// Nothing else is copied: a Content-Type is set below, and anything else the
// client sent is its business with the MCP endpoint and not with the API.
var headersCarriedInward = []string{
	"Authorization",
	"X-API-Key",
	"X-Organization-ID",
	"Accept-Language",
	"Cookie",
	"X-CSRF-Token",
}

// dispatch runs method and path through the engine this server is mounted on,
// as the caller, and returns the status and body the API produced.
//
// This is the only way any tool reaches data. See the package comment in the
// generator for why: every middleware on the route runs, so the answer is
// exactly the answer the same request would have got over the network, and
// there is no permission rule to keep in step because none is re-implemented.
func (s *Server) dispatch(c *gin.Context, method, path string, query url.Values, body []byte) (int, string) {
	// Guard against a tool reaching back into this endpoint. Nothing below
	// constructs such a path today; this is here so that nothing later can.
	if strings.Contains(path, "/mcp") {
		return http.StatusBadRequest, "the MCP endpoint cannot call itself"
	}

	target := path
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}

	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), method, target, reader)
	if err != nil {
		return http.StatusBadRequest, err.Error()
	}
	for _, name := range headersCarriedInward {
		if value := c.GetHeader(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	// The real client's address, so a rate limit counts the person rather
	// than the loopback this request appears to come from.
	req.Header.Set("X-Forwarded-For", c.ClientIP())
	req.RemoteAddr = c.Request.RemoteAddr

	rec := newRecorder()
	s.engine.ServeHTTP(rec, req)
	return rec.status, rec.body.String()
}

// dispatchUpload is dispatch with a file instead of a JSON body.
//
// One route needs it: a resource's own CSV import, which is a multipart form
// because that is what the import screen posts. Reusing that route rather
// than writing a second import path is the whole point. A tool that inserted
// rows itself would have to re-implement the validation, the organisation
// scope, the per-row error collection and the background job, and would get
// one of them wrong.
func (s *Server) dispatchUpload(c *gin.Context, path, field, filename string, content []byte) (int, string) {
	if strings.Contains(path, "/mcp") {
		return http.StatusBadRequest, "the MCP endpoint cannot call itself"
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile(field, filename)
	if err != nil {
		return http.StatusInternalServerError, err.Error()
	}
	if _, err := part.Write(content); err != nil {
		return http.StatusInternalServerError, err.Error()
	}
	if err := form.Close(); err != nil {
		return http.StatusInternalServerError, err.Error()
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, path, &body)
	if err != nil {
		return http.StatusBadRequest, err.Error()
	}
	for _, name := range headersCarriedInward {
		if value := c.GetHeader(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Forwarded-For", c.ClientIP())
	req.RemoteAddr = c.Request.RemoteAddr

	rec := newRecorder()
	s.engine.ServeHTTP(rec, req)
	return rec.status, rec.body.String()
}
`
}
