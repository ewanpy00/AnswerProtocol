package protocol

import (
	"bufio"
	"errors"
	"net"
	"testing"
	"time"
)

func TestParseResponse(t *testing.T) {
	tests := []struct {
		line string
		want Response
		ok   bool
	}{
		{"OK", Response{OK: true}, true},
		{"OK room=loc.bakery", Response{OK: true, Data: "room=loc.bakery"}, true},
		{`OK {"a": 1}`, Response{OK: true, Data: `{"a": 1}`}, true},
		{"ERR 201 NAME_IN_USE", Response{Code: 201, Message: "NAME_IN_USE"}, true},
		{"ERR 404 ITEM NOT FOUND", Response{Code: 404, Message: "ITEM NOT FOUND"}, true},
		{"ERR oops", Response{Message: "oops"}, true},
		{"EVT ROOM CHAT a b", Response{}, false},
		{"hello", Response{}, false},
	}
	for _, tt := range tests {
		got, ok := ParseResponse(tt.line)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ParseResponse(%q) = %+v, %v", tt.line, got, ok)
		}
	}
}

func TestParseEvent(t *testing.T) {
	tests := []struct {
		line string
		want Event
	}{
		{"EVT ROOM PRESENCE ENTER alice", Event{"ROOM", "PRESENCE", "ENTER alice", "EVT ROOM PRESENCE ENTER alice"}},
		{"EVT GLOBAL CHAT alice hi  all", Event{"GLOBAL", "CHAT", "alice hi  all", "EVT GLOBAL CHAT alice hi  all"}},
		{"EVT STATS players=3", Event{"STATS", "players=3", "", "EVT STATS players=3"}},
	}
	for _, tt := range tests {
		if got, ok := ParseEvent(tt.line); !ok || got != tt.want {
			t.Errorf("ParseEvent(%q) = %+v, %v", tt.line, got, ok)
		}
	}
	if _, ok := ParseEvent("OK"); ok {
		t.Error("OK parsed as an event")
	}
}

// fakeServer accepts one connection, greets, and lets the test script it.
func fakeServer(t *testing.T, greeting string, script func(r *bufio.Reader, w net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = conn.Write([]byte(greeting + "\n"))
		script(bufio.NewReader(conn), conn)
	}()
	return l.Addr().String()
}

func TestResponsesArePairedWithCommandsAmidEvents(t *testing.T) {
	addr := fakeServer(t, "OK hello proto=1", func(r *bufio.Reader, w net.Conn) {
		for range 2 {
			cmd, _ := r.ReadString('\n')
			// Events may arrive at any point, including before a response.
			_, _ = w.Write([]byte("EVT GLOBAL CHAT bob hi\n"))
			_, _ = w.Write([]byte("OK echo:" + cmd))
		}
	})
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()

	first, err := c.SendAsync("ONE")
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.SendAsync("TWO")
	if err != nil {
		t.Fatal(err)
	}
	if r := <-first; r.Data != "echo:ONE" {
		t.Errorf("first = %+v", r)
	}
	if r := <-second; r.Data != "echo:TWO" {
		t.Errorf("second = %+v", r)
	}
	for range 2 {
		if ev := <-c.Events(); ev.Category != "GLOBAL" || ev.Data != "bob hi" {
			t.Errorf("event = %+v", ev)
		}
	}
}

func TestConnectRejectedAndErrors(t *testing.T) {
	addr := fakeServer(t, "OK hello proto=1", func(r *bufio.Reader, w net.Conn) {
		_, _ = r.ReadString('\n')
		_, _ = w.Write([]byte("ERR 201 NAME_IN_USE\n"))
	})
	_, err := Connect(addr, "alice")
	var se *ServerError
	if !errors.As(err, &se) || se.Code != 201 {
		t.Errorf("Connect error = %v", err)
	}
}

func TestBadGreetingAndVersion(t *testing.T) {
	for _, greeting := range []string{"hello", "OK hello proto=2", "ERR 500 X"} {
		addr := fakeServer(t, greeting, func(*bufio.Reader, net.Conn) {})
		if c, err := Dial(addr); err == nil {
			_ = c.Close()
			t.Errorf("greeting %q accepted", greeting)
		}
	}
}

func TestDisconnectUnblocksSend(t *testing.T) {
	addr := fakeServer(t, "OK hello proto=1", func(r *bufio.Reader, _ net.Conn) {
		_, _ = r.ReadString('\n') // read the command, then hang up
	})
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send("WHO"); !errors.Is(err, ErrClosed) {
		t.Errorf("Send error = %v", err)
	}
	select {
	case <-c.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Done not closed")
	}
	if _, ok := <-c.Events(); ok {
		t.Error("events channel still open")
	}
	if _, err := c.Send("WHO"); !errors.Is(err, ErrClosed) {
		t.Errorf("Send after close = %v", err)
	}
}

func TestSendRejectsLineBreaks(t *testing.T) {
	addr := fakeServer(t, "OK hello proto=1", func(r *bufio.Reader, _ net.Conn) { _, _ = r.ReadString('\n') })
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.Send("WHO\nQUIT"); !errors.Is(err, ErrBadCommand) {
		t.Errorf("err = %v", err)
	}
}
