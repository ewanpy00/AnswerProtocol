// Package tests runs scripted TCP sessions against the real server.
package tests

import (
	"bufio"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
)

type client struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

// dial connects and consumes the greeting.
func dial(t *testing.T, s *testserver.Server) *client {
	t.Helper()
	conn, err := net.Dial("tcp", s.Addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, conn: conn, r: bufio.NewReader(conn)}
	c.expect("OK hello proto=1")
	return c
}

// login connects as name and consumes the OK and the first STATS event.
func login(t *testing.T, s *testserver.Server, name string) *client {
	t.Helper()
	c := dial(t, s)
	c.do("CONNECT "+name, "OK connected")
	c.expectPrefix("EVT STATS players=")
	return c
}

func (c *client) write(s string) {
	c.t.Helper()
	if _, err := io.WriteString(c.conn, s); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) line() string {
	c.t.Helper()
	line, err := c.r.ReadString('\n')
	if err != nil {
		c.t.Fatalf("reading a line: %v", err)
	}
	return strings.TrimSuffix(line, "\n")
}

func (c *client) expect(want string) {
	c.t.Helper()
	if got := c.line(); got != want {
		c.t.Fatalf("got %q, want %q", got, want)
	}
}

func (c *client) expectPrefix(prefix string) string {
	c.t.Helper()
	got := c.line()
	if !strings.HasPrefix(got, prefix) {
		c.t.Fatalf("got %q, want prefix %q", got, prefix)
	}
	return got
}

// do sends a command and expects exactly the given response next.
func (c *client) do(command, want string) {
	c.t.Helper()
	c.write(command + "\n")
	c.expect(want)
}

func (c *client) expectEOF() {
	c.t.Helper()
	if line, err := c.r.ReadString('\n'); err != io.EOF {
		c.t.Fatalf("expected EOF, got %q, %v", line, err)
	}
}

// expectSilence checks that nothing arrives for a short while.
func (c *client) expectSilence() {
	c.t.Helper()
	if err := c.conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond)); err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = c.conn.SetReadDeadline(time.Now().Add(10 * time.Second)) }()
	if line, err := c.r.ReadString('\n'); err == nil {
		c.t.Fatalf("unexpected line %q", line)
	}
}
