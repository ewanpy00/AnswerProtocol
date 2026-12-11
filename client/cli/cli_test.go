package main

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/client/protocol"
	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
)

func TestTranslate(t *testing.T) {
	tests := map[string]string{
		"n":                    "MOVE north",
		"E":                    "MOVE east",
		"go west":              "MOVE west",
		"move Up":              "MOVE up",
		"look":                 "LOOK",
		"inv":                  "INVENTORY",
		"say hello  there":     "CHAT ROOM hello  there",
		"shout hi":             "CHAT GLOBAL hi",
		"party hi":             "CHAT GROUP hi",
		"take healing herbs":   "TAKE healing herbs",
		"invite bob":           "GROUP INVITE bob",
		"join alice":           "GROUP JOIN alice",
		"leave":                "GROUP LEAVE",
		"exit":                 "QUIT",
		"GROUP CREATE":         "GROUP CREATE",
		"CHAT GLOBAL raw text": "CHAT GLOBAL raw text",
		"status":               "status",
	}
	for in, want := range tests {
		got := translate(in)
		if got.Action != actSend || got.Command != want {
			t.Errorf("translate(%q) = %+v, want send %q", in, got, want)
		}
	}
	if translate("  ").Action != actSkip || translate("help").Action != actHelp || translate("go").Action != actError {
		t.Error("special inputs mis-translated")
	}
	// A direction word with arguments is not a move.
	if got := translate("north pole"); got.Command != "north pole" {
		t.Errorf("translate(north pole) = %+v", got)
	}
}

func TestRender(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{renderEvent(protocol.Event{Category: "ROOM", Type: "PRESENCE", Data: "ENTER bob"}), "* bob entered the room"},
		{renderEvent(protocol.Event{Category: "GLOBAL", Type: "CHAT", Data: "bob hi all"}), "[global] bob: hi all"},
		{renderEvent(protocol.Event{Category: "GROUP", Type: "INVITE", Data: "bob"}), "* bob invited you to a group (type: join bob)"},
		{renderEvent(protocol.Event{Category: "STATS", Type: "players=4"}), "* players online: 4"},
		{renderEvent(protocol.Event{Category: "X", Type: "Y", Raw: "EVT X Y"}), "< EVT X Y"},
		{renderResponse(protocol.Response{Code: 301, Message: "NO_EXIT"}), "! error 301: no exit"},
		{renderResponse(protocol.Response{OK: true}), "OK"},
		{renderResponse(protocol.Response{OK: true, Data: `["item.a","item.b"]`}), "You carry: item.a, item.b"},
		{renderResponse(protocol.Response{OK: true, Data: "[]"}), "You carry nothing."},
		{renderResponse(protocol.Response{OK: true, Data: "room=loc.x"}), "room=loc.x"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
	room := renderResponse(protocol.Response{OK: true, Data: `{"room":{"id":"loc.a","name":"A","description":"d","exits":{"north":"loc.b"}},"players":["x"],"items":[],"npcs":[]}`})
	for _, part := range []string{"== A (loc.a) ==", "north -> loc.b", "Players: x", "Items:   -"} {
		if !strings.Contains(room, part) {
			t.Errorf("room view lacks %q:\n%s", part, room)
		}
	}
}

// syncBuffer is a bytes.Buffer that can be read while the CLI writes to it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestSession drives the whole CLI against a real server.
func TestSession(t *testing.T) {
	s := testserver.Start(t, testserver.Config{})
	other, err := protocol.Connect(s.Addr, "bob")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()

	pr, pw := io.Pipe()
	var out syncBuffer
	done := make(chan error, 1)
	go func() { done <- run(pr, &out, false, s.Addr, "alice") }()

	write := func(line string) {
		if _, err := io.WriteString(pw, line+"\n"); err != nil {
			t.Error(err)
		}
	}
	write("look")
	write("take herbs") // not in the square
	write("n")
	// An event arrives while the CLI waits for input.
	if _, err := other.Send("CHAT GLOBAL hello alice"); err != nil {
		t.Fatal(err)
	}
	waitForOutput(t, &out, "[global] bob: hello alice")
	write("quit")

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("CLI did not exit")
	}
	for _, want := range []string{"Connected as alice", "== Village Square (loc.square) ==", "! error 404: item not found", "room=loc.tavern", "players online: 2"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func waitForOutput(t *testing.T, out *syncBuffer, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("output never contained %q:\n%s", want, out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPainter(t *testing.T) {
	off := painter{}
	on := painter{on: true}
	errResp := protocol.Response{Code: 301, Message: "NO_EXIT"}
	if got := off.response(errResp, "! error 301: no exit"); got != "! error 301: no exit" {
		t.Errorf("colour without a terminal: %q", got)
	}
	if got := on.response(errResp, "x"); got != red+"x"+reset {
		t.Errorf("error = %q", got)
	}
	chat := protocol.Event{Category: "ROOM", Type: "CHAT", Data: "bob hi: there"}
	if got := on.event(chat, renderEvent(chat)); got != green+"[room]"+reset+" "+bold+"bob:"+reset+" hi: there" {
		t.Errorf("chat = %q", got)
	}
	died := protocol.Event{Category: "COMBAT", Type: "DIED", Data: "bob"}
	if got := on.event(died, "* combat: died bob"); !strings.HasPrefix(got, bold+red) {
		t.Errorf("died = %q", got)
	}
	room := on.response(protocol.Response{OK: true}, "== Square (loc.square) ==\nA square.")
	if room != bold+cyan+"== Square (loc.square) =="+reset+"\nA square." {
		t.Errorf("room = %q", room)
	}
}
