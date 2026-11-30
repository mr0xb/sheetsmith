// Package mcp is a small Model Context Protocol server (tools only) over
// the Streamable HTTP transport, for local use: it answers each JSON-RPC
// request with a single JSON response and never opens an SSE stream, which
// the transport allows. It has no knowledge of Sheetsmith; the app registers
// its tools (see app_mcp.go).
//
// Security: requests must carry the bearer token, and Host/Origin headers
// that aren't local are refused, so web pages can't reach the server through
// the browser (DNS rebinding). A server that listens on the network sets
// AllowHost to also accept the names other machines use to reach it.
package mcp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// ProtocolVersions are the MCP revisions this server speaks, newest first.
var ProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// MaxBody limits a request's size.
const MaxBody = 8 << 20

// Tool is one callable tool.
type Tool struct {
	Name        string
	Title       string
	Description string
	// InputSchema is a JSON Schema object for the arguments.
	InputSchema map[string]any
	// ReadOnly tools don't change anything; Destructive ones may discard
	// or overwrite work. Both are hints for the client's approval UI.
	ReadOnly    bool
	Destructive bool
	Handler     func(ctx context.Context, args json.RawMessage) (*Result, error)
}

// Content is one item of a tool result.
type Content struct {
	Type     string `json:"type"` // "text" or "image"
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"` // base64, for images
	MimeType string `json:"mimeType,omitempty"`
}

// Result is a tool's output.
type Result struct {
	Content    []Content `json:"content"`
	Structured any       `json:"structuredContent,omitempty"`
	IsError    bool      `json:"isError,omitempty"`
}

// Text makes a plain text result.
func Text(format string, args ...any) *Result {
	return &Result{Content: []Content{{Type: "text", Text: fmt.Sprintf(format, args...)}}}
}

// JSON makes a result holding v, both as structured content and as
// indented JSON text (for clients that only read text).
func JSON(v any) *Result {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return &Result{Content: []Content{{Type: "text", Text: err.Error()}}, IsError: true}
	}
	r := &Result{Content: []Content{{Type: "text", Text: string(b)}}}
	// structuredContent must be an object.
	if b[0] == '{' {
		r.Structured = json.RawMessage(b)
	}
	return r
}

// Server holds the tools and serves them over HTTP.
type Server struct {
	Name         string
	Version      string
	Instructions string
	// Token, when set, must be sent as "Authorization: Bearer <token>".
	Token string
	// Log, if set, is told about each tool call.
	Log func(format string, args ...any)
	// AllowHost, if set, accepts Host and Origin host names besides the
	// loopback ones (always accepted). It gets the bare name or IP.
	AllowHost func(host string) bool

	mu    sync.RWMutex
	tools []Tool
}

// Add registers tools.
func (s *Server) Add(tools ...Tool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tools = append(s.tools, tools...)
}

func (s *Server) tool(name string) (Tool, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

// ---- JSON-RPC ----

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	// Set on responses from the client (which this server never asks for).
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

// handle answers one request. It returns nil for notifications.
func (s *Server) handle(ctx context.Context, req request) *response {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return nil // notification (e.g. notifications/initialized)
	}
	res := &response{JSONRPC: "2.0", ID: req.ID}
	fail := func(code int, msg string) *response {
		res.Error = &rpcError{Code: code, Message: msg}
		return res
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := ProtocolVersions[0]
		if slices.Contains(ProtocolVersions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		res.Result = map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
			"instructions":    s.Instructions,
		}
	case "ping":
		res.Result = map[string]any{}
	case "tools/list":
		s.mu.RLock()
		list := make([]map[string]any, 0, len(s.tools))
		for _, t := range s.tools {
			schema := t.InputSchema
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			item := map[string]any{"name": t.Name, "description": t.Description, "inputSchema": schema}
			ann := map[string]any{"readOnlyHint": t.ReadOnly, "destructiveHint": t.Destructive, "openWorldHint": false}
			if t.Title != "" {
				item["title"] = t.Title
				ann["title"] = t.Title
			}
			item["annotations"] = ann
			list = append(list, item)
		}
		s.mu.RUnlock()
		res.Result = map[string]any{"tools": list}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return fail(codeInvalidParams, "invalid params: "+err.Error())
		}
		t, ok := s.tool(p.Name)
		if !ok {
			return fail(codeInvalidParams, fmt.Sprintf("unknown tool %q", p.Name))
		}
		if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
			p.Arguments = json.RawMessage("{}")
		}
		res.Result = s.call(ctx, t, p.Arguments)
	default:
		return fail(codeMethodNotFound, "method not found: "+req.Method)
	}
	return res
}

func (s *Server) call(ctx context.Context, t Tool, args json.RawMessage) (out *Result) {
	start := time.Now()
	defer func() {
		if r := recover(); r != nil {
			out = &Result{Content: []Content{{Type: "text", Text: fmt.Sprintf("internal error: %v", r)}}, IsError: true}
		}
		if s.Log != nil {
			status := "ok"
			if out.IsError {
				status = "error: " + firstText(out)
			}
			s.Log("%s (%v) %s", t.Name, time.Since(start).Round(time.Millisecond), status)
		}
	}()
	r, err := t.Handler(ctx, args)
	if err != nil {
		// Tool failures go back to the model as results it can read and
		// act on, not as protocol errors.
		return &Result{Content: []Content{{Type: "text", Text: err.Error()}}, IsError: true}
	}
	if r == nil {
		r = Text("done")
	}
	if r.Content == nil {
		r.Content = []Content{}
	}
	return r
}

func firstText(r *Result) string {
	for _, c := range r.Content {
		if c.Type == "text" {
			return c.Text
		}
	}
	return ""
}

// ---- HTTP ----

// ServeHTTP implements the Streamable HTTP transport (POST only).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.allowedHost(r.Host) {
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && !s.allowedOrigin(o) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	if s.Token != "" {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(s.Token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="sheetsmith"`)
			http.Error(w, "missing or wrong token (see Sheetsmith › Settings › MCP Server)", http.StatusUnauthorized)
			return
		}
	}
	if r.Method != http.MethodPost {
		// No server-initiated stream (GET) and no sessions to end (DELETE).
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if v := r.Header.Get("MCP-Protocol-Version"); v != "" && !slices.Contains(ProtocolVersions, v) {
		http.Error(w, "unsupported MCP-Protocol-Version "+v, http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(body) > MaxBody {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	body = []byte(strings.TrimSpace(string(body)))
	if len(body) > 0 && body[0] == '[' {
		writeJSON(w, response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeInvalidRequest, "batches are not supported"}})
		return
	}
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeParse, "parse error: " + err.Error()}})
		return
	}
	if req.Method == "" {
		// A response or notification: nothing to send back.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	res := s.handle(r.Context(), req)
	if res == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, res)
}

func writeJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeInternal, err.Error()}})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func isLoopbackName(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) allowedName(h string) bool {
	h = strings.TrimSuffix(strings.Trim(h, "[]"), ".")
	if h == "" {
		return false
	}
	return isLoopbackName(h) || (s.AllowHost != nil && s.AllowHost(h))
}

func (s *Server) allowedHost(hostport string) bool {
	h := hostport
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		h = host
	}
	return s.allowedName(h)
}

func (s *Server) allowedOrigin(o string) bool {
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return false
	}
	return s.allowedName(u.Hostname())
}

// IsLoopback reports whether a listen host (an IP or "localhost") only
// accepts connections from this computer.
func IsLoopback(host string) bool { return isLoopbackName(strings.Trim(host, "[]")) }

// ---- Listener ----

// Listener runs the server on one address until stopped.
type Listener struct {
	srv  *http.Server
	ln   net.Listener
	done chan struct{}
}

// Listen starts serving s at http://addr/mcp, such as 127.0.0.1:7345 for
// this computer only. On any other address, set s.AllowHost too, or only
// requests that name a loopback Host get through.
func Listen(addr string, s *Server) (*Listener, error) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", s)
	l := &Listener{
		srv:  &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second},
		ln:   ln,
		done: make(chan struct{}),
	}
	go func() {
		defer close(l.done)
		l.srv.Serve(ln)
	}()
	return l, nil
}

// Addr is the address actually listened on.
func (l *Listener) Addr() string { return l.ln.Addr().String() }

// Close stops the server, waiting briefly for calls in progress.
func (l *Listener) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := l.srv.Shutdown(ctx)
	<-l.done
	return err
}
