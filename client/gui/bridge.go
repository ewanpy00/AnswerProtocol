package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/ewanpy00/AnswerProtocol/client/protocol"
)

//go:embed web
var webFiles embed.FS

const (
	responseTimeout = 15 * time.Second
	subscriberQueue = 256
	maxRequest      = 8 << 10
)

// bridge relays between one browser page and one TAP connection.
type bridge struct {
	token  string
	host   string // the address the page is served on
	server string // default TAP server

	mu     sync.Mutex
	client *protocol.Client
	pages  map[chan protocol.Event]struct{}
}

type result struct {
	OK      bool   `json:"ok"`
	Data    string `json:"data"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func newBridge(token, host, server string) *bridge {
	return &bridge{token: token, host: host, server: server, pages: map[chan protocol.Event]struct{}{}}
}

func (b *bridge) handler() http.Handler {
	static, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err) // the directory is embedded at build time
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /api/config", b.guard(b.config))
	mux.HandleFunc("GET /api/events", b.guard(b.events))
	mux.HandleFunc("POST /api/connect", b.guard(b.connect))
	mux.HandleFunc("POST /api/command", b.guard(b.command))
	return mux
}

// guard rejects requests that do not carry the secret, or that reached us
// under another host name (DNS rebinding).
func (b *bridge) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, port, _ := net.SplitHostPort(b.host)
		hostOK := r.Host == b.host || r.Host == "localhost:"+port
		token := r.URL.Query().Get("token")
		if !hostOK || subtle.ConstantTimeCompare([]byte(token), []byte(b.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxRequest)
		next(w, r)
	}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v) // the page has gone if this fails
}

func (b *bridge) config(w http.ResponseWriter, _ *http.Request) {
	reply(w, map[string]string{"server": b.server})
}

func (b *bridge) connect(w http.ResponseWriter, r *http.Request) {
	var req struct{ Server, Name string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	b.disconnect()
	client, err := protocol.Connect(req.Server, req.Name)
	if err != nil {
		reply(w, result{Message: err.Error()})
		return
	}
	b.mu.Lock()
	b.client = client
	b.mu.Unlock()
	// Events must always be drained, whether or not a page is listening.
	go func() {
		for ev := range client.Events() {
			b.publish(client, ev)
		}
		b.publish(client, protocol.Event{Category: "CLOSED"})
	}()
	reply(w, result{OK: true})
}

func (b *bridge) command(w http.ResponseWriter, r *http.Request) {
	var req struct{ Line string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resp, err := b.send(req.Line)
	if err != nil {
		reply(w, result{Message: err.Error()})
		return
	}
	reply(w, result{OK: resp.OK, Data: resp.Data, Code: resp.Code, Message: resp.Message})
}

func (b *bridge) send(line string) (protocol.Response, error) {
	b.mu.Lock()
	client := b.client
	b.mu.Unlock()
	if client == nil {
		return protocol.Response{}, protocol.ErrClosed
	}
	ch, err := client.SendAsync(line)
	if err != nil {
		return protocol.Response{}, err
	}
	select {
	case resp, ok := <-ch:
		if !ok {
			return protocol.Response{}, protocol.ErrClosed
		}
		return resp, nil
	case <-time.After(responseTimeout):
		// Responses can no longer be trusted to match, so start over.
		b.disconnect()
		return protocol.Response{}, protocol.ErrClosed
	}
}

func (b *bridge) disconnect() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client != nil {
		_ = b.client.Close()
		b.client = nil
	}
}

// publish hands an event to every open page, unless it belongs to a
// connection that has since been replaced.
func (b *bridge) publish(from *protocol.Client, ev protocol.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client != from {
		return
	}
	for page := range b.pages {
		select {
		case page <- ev:
		default: // a stuck page misses events rather than stall the game
		}
	}
}

// events streams server events to the page as Server-Sent Events.
func (b *bridge) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	page := make(chan protocol.Event, subscriberQueue)
	b.mu.Lock()
	b.pages[page] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.pages, page)
		b.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-page:
			data, err := json.Marshal(map[string]string{
				"category": ev.Category, "type": ev.Type, "data": ev.Data, "raw": ev.Raw,
			})
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
