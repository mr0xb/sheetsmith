//go:build browserdev

// Browser development mode: runs the real Go backend behind a plain HTTP
// server so the UI can be developed and tested in any browser, without
// Wails or WebKitGTK.
//
//	cd frontend && npm run build && cd .. && go run -tags browserdev . [-addr :34115]
//
// Bound App methods are called through POST /call/{Method}; events stream
// over /events (SSE). Native dialogs are unavailable, so use drag-free
// alternatives (e.g. ImportPaths) in this mode.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"reflect"
	"strings"
	"sync"
)

var noDialogs = map[string]bool{
	"OpenProject": true, "SaveProjectAs": true, "ImportDialog": true, "Export": true, "SaveProject": true, "PickFile": true, "Print": true, "OpenTestPage": true,
}

const shim = `<script>
(() => {
  const call = (name) => (...args) => fetch('/call/' + name, { method: 'POST', body: JSON.stringify(args) })
    .then(r => r.ok ? r.json() : r.text().then(t => Promise.reject(new Error(t))))
  window.go = { main: { App: new Proxy({}, { get: (_, n) => call(n) }) } }
  const listeners = {}
  const es = new EventSource('/events')
  es.onmessage = (m) => { const { name, data } = JSON.parse(m.data); (listeners[name] || []).forEach(cb => cb(...data)) }
  const rt = {
    EventsOnMultiple: (n, cb) => { (listeners[n] ||= []).push(cb); return () => {} },
    EventsOff: (n) => { delete listeners[n] },
    Environment: () => Promise.resolve({ buildType: 'dev', platform: 'browser', arch: '' }),
    BrowserOpenURL: (u) => window.open(u, '_blank', 'noopener'),
  }
  window.runtime = new Proxy(rt, { get: (t, n) => t[n] || (() => {}) })
  window.wails = { flags: {} }
})()
</script>`

func main() {
	addr := flag.String("addr", "127.0.0.1:34115", "listen address")
	flag.Parse()

	app := NewApp()
	var mu sync.Mutex
	clients := map[chan []byte]bool{}
	app.emit = func(name string, data ...any) {
		if data == nil {
			data = []any{}
		}
		b, _ := json.Marshal(map[string]any{"name": name, "data": data})
		mu.Lock()
		for c := range clients {
			select {
			case c <- b:
			default:
			}
		}
		mu.Unlock()
	}

	dist, _ := fs.Sub(assets, "frontend/dist")
	files := http.FileServer(http.FS(dist))
	mux := http.NewServeMux()
	mux.Handle("/preview/", app.previewHandler())
	mux.Handle("/cut/", app.cutHandler())
	mux.HandleFunc("/call/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/call/")
		res, err := invoke(app, name, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(res)
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		c := make(chan []byte, 16)
		mu.Lock()
		clients[c] = true
		mu.Unlock()
		defer func() { mu.Lock(); delete(clients, c); mu.Unlock() }()
		flusher, _ := w.(http.Flusher)
		for {
			select {
			case b := <-c:
				fmt.Fprintf(w, "data: %s\n\n", b)
				if flusher != nil {
					flusher.Flush()
				}
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			files.ServeHTTP(w, r)
			return
		}
		b, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, "build the frontend first: cd frontend && npm run build", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(strings.Replace(string(b), "<head>", "<head>"+shim, 1)))
	})
	log.Printf("Sheetsmith browser dev mode on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// invoke calls an exported App method with JSON-array arguments.
func invoke(app *App, name string, r *http.Request) (any, error) {
	if noDialogs[name] {
		return nil, fmt.Errorf("%s needs a native dialog, which is unavailable in browser mode", name)
	}
	m := reflect.ValueOf(app).MethodByName(name)
	if !m.IsValid() || name == "" || strings.ToLower(name[:1]) == name[:1] {
		return nil, fmt.Errorf("unknown method %q", name)
	}
	var raw []json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		return nil, err
	}
	t := m.Type()
	if len(raw) != t.NumIn() {
		return nil, fmt.Errorf("%s takes %d arguments, got %d", name, t.NumIn(), len(raw))
	}
	args := make([]reflect.Value, len(raw))
	for i := range raw {
		p := reflect.New(t.In(i))
		if err := json.Unmarshal(raw[i], p.Interface()); err != nil {
			return nil, fmt.Errorf("argument %d: %w", i, err)
		}
		args[i] = p.Elem()
	}
	out := m.Call(args)
	errType := reflect.TypeOf((*error)(nil)).Elem()
	var result any
	for _, o := range out {
		if o.Type().Implements(errType) {
			if !o.IsNil() {
				return nil, o.Interface().(error)
			}
			continue
		}
		result = o.Interface()
	}
	return result, nil // nil encodes as JSON null for void methods
}
