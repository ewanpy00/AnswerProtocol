package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
)

func TestResponses(t *testing.T) {
	c := dial(t, testserver.Start(t, testserver.Config{}))
	for _, step := range [][2]string{
		{"LOOK", "ERR 403 NOT_AUTHENTICATED"},
		{"DANCE", "ERR 400 UNKNOWN_COMMAND"},
		{"", "ERR 400 BAD_SYNTAX"},
		{"CONNECT", "ERR 400 BAD_SYNTAX"},
		{"CONNECT two words", "ERR 400 BAD_SYNTAX"},
		{"CONNECT a=b", "ERR 202 INVALID_NAME"},
		{strings.Repeat("x", 2000), "ERR 400 BAD_SYNTAX"},
		{"connect alice", "OK connected"},
	} {
		c.do(step[0], step[1])
	}
	c.expectPrefix("EVT STATS players=1")
	for _, step := range [][2]string{
		{"CONNECT bob", "ERR 403 ALREADY_AUTHENTICATED"},
		{"ATTACK goblin", "ERR 501 NOT_IMPLEMENTED"},
		{"QUIT now", "ERR 400 BAD_SYNTAX"},
		{"QUIT", "OK bye"},
	} {
		c.do(step[0], step[1])
	}
	c.expectEOF()
}

func TestNameUniquenessAndRelease(t *testing.T) {
	s := testserver.Start(t, testserver.Config{})
	alice, other := dial(t, s), dial(t, s)
	alice.do("CONNECT alice", "OK connected")
	other.do("CONNECT alice", "ERR 201 NAME_IN_USE")

	alice.expectPrefix("EVT STATS")
	alice.do("QUIT", "OK bye")
	other.do("CONNECT alice", "OK connected")

	// An abrupt disconnect frees the name too.
	if err := other.conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "player state removed", func() bool { return s.Hub.Count() == 0 && s.Players.Count() == 0 })
}

func TestFragmentationAndCoalescing(t *testing.T) {
	c := dial(t, testserver.Start(t, testserver.Config{}))
	for _, part := range []string{"CON", "NECT al", "ice\n"} {
		c.write(part)
		time.Sleep(10 * time.Millisecond)
	}
	c.expect("OK connected")
	c.expectPrefix("EVT STATS")

	// Input after QUIT is ignored and must not cost us the last response.
	c.write("WHO\nQUIT\nWHO\nWHO\n")
	c.expect("OK players=1")
	c.expect("OK bye")
	c.expectEOF()
}

func TestShutdownClosesClients(t *testing.T) {
	s := testserver.Start(t, testserver.Config{})
	c := dial(t, s)
	go s.Stop()
	c.expectEOF()
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
