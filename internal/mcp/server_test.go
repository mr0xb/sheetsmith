package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer() *Server {
	s := &Server{Name: "test", Version: "1", Token: "secret"}
	s.Add(Tool{
		Name: "echo", ReadOnly: true,
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"msg": map[string]any{"type": "string"}}},
		Handler: func(_ context.Context, args json.RawMessage) (*Result, error) {
			var a struct{ Msg string }
			json.Unmarshal(args, &a)
			if a.Msg == "fail" {
				return nil, errors.New("it failed")
			}
			if a.Msg == "panic" {
				panic("boom")
			}
			return JSON(map[string]string{"msg": a.Msg}), nil
		},
	})
	return s
}

func post(t *testing.T, h http.Handler, body string, mod func(*http.Request)) (*http.Response, map[string]any) {
	t.Helper()
	r := httptest.NewRequest("POST", "http://127.0.0.1:7345/mcp", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer secret")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	if mod != nil {
		mod(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	res := w.Result()
	b, _ := io.ReadAll(res.Body)
	var m map[string]any
	if res.StatusCode == 200 {
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("bad JSON %q: %v", b, err)
		}
	}
	return res, m
}

func TestInitializeNegotiatesVersion(t *testing.T) {
	s := testServer()
	for req, want := range map[string]string{"2025-06-18": "2025-06-18", "2024-11-05": ProtocolVersions[0], "": ProtocolVersions[0]} {
		_, m := post(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+req+`","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`, nil)
		res := m["result"].(map[string]any)
		if res["protocolVersion"] != want {
			t.Errorf("asked %q, got %v", req, res["protocolVersion"])
		}
		if _, ok := res["capabilities"].(map[string]any)["tools"]; !ok {
			t.Error("no tools capability")
		}
	}
}

func TestNotificationsAreAccepted(t *testing.T) {
	res, _ := post(t, testServer(), `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestToolsListAndCall(t *testing.T) {
	s := testServer()
	_, m := post(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, nil)
	tools := m["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "echo" ||
		tools[0].(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Fatalf("tools = %v", tools)
	}

	call := func(msg string) map[string]any {
		_, m := post(t, s, `{"jsonrpc":"2.0","id":"x","method":"tools/call","params":{"name":"echo","arguments":{"msg":"`+msg+`"}}}`, nil)
		if m["id"] != "x" {
			t.Fatalf("id = %v", m["id"])
		}
		return m["result"].(map[string]any)
	}
	r := call("hi")
	if r["structuredContent"].(map[string]any)["msg"] != "hi" || r["isError"] != nil {
		t.Fatalf("result = %v", r)
	}
	for msg, want := range map[string]string{"fail": "it failed", "panic": "internal error: boom"} {
		r = call(msg)
		if r["isError"] != true || r["content"].([]any)[0].(map[string]any)["text"] != want {
			t.Fatalf("%s: result = %v", msg, r)
		}
	}

	_, m = post(t, s, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"nope"}}`, nil)
	if m["error"].(map[string]any)["code"].(float64) != codeInvalidParams {
		t.Fatalf("unknown tool: %v", m)
	}
	_, m = post(t, s, `{"jsonrpc":"2.0","id":4,"method":"resources/list"}`, nil)
	if m["error"].(map[string]any)["code"].(float64) != codeMethodNotFound {
		t.Fatalf("unknown method: %v", m)
	}
	_, m = post(t, s, `[{"jsonrpc":"2.0","id":5,"method":"ping"}]`, nil)
	if m["error"] == nil {
		t.Fatal("batch accepted")
	}
}

func TestHTTPGuards(t *testing.T) {
	s := testServer()
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	cases := map[string]struct {
		mod  func(*http.Request)
		want int
	}{
		"ok":             {nil, 200},
		"localhost":      {func(r *http.Request) { r.Host = "localhost:7345"; r.Header.Set("Origin", "http://localhost:3000") }, 200},
		"no token":       {func(r *http.Request) { r.Header.Del("Authorization") }, 401},
		"wrong token":    {func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }, 401},
		"rebinding host": {func(r *http.Request) { r.Host = "evil.example:7345" }, 403},
		"web origin":     {func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403},
		"null origin":    {func(r *http.Request) { r.Header.Set("Origin", "null") }, 403},
		"get":            {func(r *http.Request) { r.Method = "GET" }, 405},
		"bad version":    {func(r *http.Request) { r.Header.Set("MCP-Protocol-Version", "1999-01-01") }, 400},
	}
	for name, c := range cases {
		res, _ := post(t, s, ping, c.mod)
		if res.StatusCode != c.want {
			t.Errorf("%s: status %d, want %d", name, res.StatusCode, c.want)
		}
	}
}

func TestAllowHostWidensHostAndOrigin(t *testing.T) {
	s := testServer()
	s.AllowHost = func(h string) bool { return h == "192.168.1.5" || h == "studio.local" }
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	cases := map[string]struct {
		mod  func(*http.Request)
		want int
	}{
		"loopback still ok": {nil, 200},
		"lan ip":            {func(r *http.Request) { r.Host = "192.168.1.5:7345" }, 200},
		"mdns name":         {func(r *http.Request) { r.Host = "studio.local.:7345" }, 200},
		"lan origin":        {func(r *http.Request) { r.Host = "192.168.1.5:7345"; r.Header.Set("Origin", "http://192.168.1.5:6274") }, 200},
		"other host":        {func(r *http.Request) { r.Host = "evil.example:7345" }, 403},
		"web origin":        {func(r *http.Request) { r.Host = "192.168.1.5:7345"; r.Header.Set("Origin", "https://evil.example") }, 403},
		"no token":          {func(r *http.Request) { r.Host = "192.168.1.5:7345"; r.Header.Del("Authorization") }, 401},
	}
	for name, c := range cases {
		res, _ := post(t, s, ping, c.mod)
		if res.StatusCode != c.want {
			t.Errorf("%s: status %d, want %d", name, res.StatusCode, c.want)
		}
	}
}

func TestListen(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "0.0.0.0:0"} {
		s := testServer()
		s.AllowHost = func(string) bool { return true }
		l, err := Listen(addr, s)
		if err != nil {
			t.Fatal(err)
		}
		_, port, _ := net.SplitHostPort(l.Addr())
		req, _ := http.NewRequest("POST", "http://127.0.0.1:"+port+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Authorization", "Bearer secret")
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: ping: %v %v", addr, res, err)
		}
		res.Body.Close()
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Listen("nonsense", testServer()); err == nil {
		t.Fatal("bad address accepted")
	}
}

func TestIsLoopback(t *testing.T) {
	for h, want := range map[string]bool{"127.0.0.1": true, "::1": true, "[::1]": true, "localhost": true, "0.0.0.0": false, "::": false, "192.168.1.5": false} {
		if IsLoopback(h) != want {
			t.Errorf("IsLoopback(%q) = %v", h, !want)
		}
	}
}
