// Package tests runs scripted TCP sessions against the real server.
package tests

import (
	"bufio"
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/dispatch"
	"github.com/ewanpy00/AnswerProtocol/server/logging"
	"github.com/ewanpy00/AnswerProtocol/server/netio"
	"github.com/ewanpy00/AnswerProtocol/server/session"
)

type testServer struct {
	addr    string
	players *session.Registry
	stop    func()
}

func startServer(t *testing.T) testServer {
	t.Helper()
	log := logging.New(io.Discard, io.Discard, logging.DefaultBuffer)
	players := session.NewRegistry()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := netio.NewServer(dispatch.NewRouter(log, players).Accept, func(err error) { t.Log(err) })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, listener) }()

	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("server did not stop")
		}
		log.Close()
	})
	t.Cleanup(stop)
	return testServer{addr: listener.Addr().String(), players: players, stop: stop}
}

type client struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

// dial connects and consumes the greeting.
func dial(t *testing.T, s testServer) *client {
	t.Helper()
	conn, err := net.Dial("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, conn: conn, r: bufio.NewReader(conn)}
	c.expect("OK hello proto=1")
	return c
}

func (c *client) write(s string) {
	c.t.Helper()
	if _, err := io.WriteString(c.conn, s); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) expect(want string) {
	c.t.Helper()
	line, err := c.r.ReadString('\n')
	if err != nil {
		c.t.Fatalf("waiting for %q: %v", want, err)
	}
	if got := strings.TrimSuffix(line, "\n"); got != want {
		c.t.Fatalf("got %q, want %q", got, want)
	}
}

func (c *client) expectEOF() {
	c.t.Helper()
	if line, err := c.r.ReadString('\n'); err != io.EOF {
		c.t.Fatalf("expected EOF, got %q, %v", line, err)
	}
}

func TestResponses(t *testing.T) {
	s := startServer(t)
	c := dial(t, s)
	for _, step := range [][2]string{
		{"LOOK", "ERR 403 NOT_AUTHENTICATED"},
		{"DANCE", "ERR 400 UNKNOWN_COMMAND"},
		{"", "ERR 400 BAD_SYNTAX"},
		{"CONNECT", "ERR 400 BAD_SYNTAX"},
		{"CONNECT two words", "ERR 400 BAD_SYNTAX"},
		{"CONNECT a=b", "ERR 202 INVALID_NAME"},
		{strings.Repeat("x", 2000), "ERR 400 BAD_SYNTAX"},
		{"connect alice", "OK connected"},
		{"CONNECT bob", "ERR 403 ALREADY_AUTHENTICATED"},
		{"LOOK", "ERR 501 NOT_IMPLEMENTED"},
		{"QUIT now", "ERR 400 BAD_SYNTAX"},
		{"QUIT", "OK bye"},
	} {
		c.write(step[0] + "\n")
		c.expect(step[1])
	}
	c.expectEOF()
}

func TestNameUniquenessAndRelease(t *testing.T) {
	s := startServer(t)
	alice, other := dial(t, s), dial(t, s)
	alice.write("CONNECT alice\n")
	alice.expect("OK connected")
	other.write("CONNECT alice\n")
	other.expect("ERR 201 NAME_IN_USE")

	alice.write("QUIT\n")
	alice.expect("OK bye")
	other.write("CONNECT alice\n")
	other.expect("OK connected")

	// An abrupt disconnect frees the name too.
	if err := other.conn.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for s.players.Count() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("player state not removed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFragmentationAndCoalescing(t *testing.T) {
	c := dial(t, startServer(t))
	for _, part := range []string{"CON", "NECT al", "ice\n"} {
		c.write(part)
		time.Sleep(10 * time.Millisecond)
	}
	c.expect("OK connected")

	// Input after QUIT is ignored and must not cost us the last response.
	c.write("WHO\nQUIT\nWHO\nWHO\n")
	c.expect("ERR 501 NOT_IMPLEMENTED")
	c.expect("OK bye")
	c.expectEOF()
}

func TestShutdownClosesClients(t *testing.T) {
	s := startServer(t)
	c := dial(t, s)
	go s.stop()
	c.expectEOF()
}
