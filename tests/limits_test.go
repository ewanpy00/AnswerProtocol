package tests

import (
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
	"github.com/ewanpy00/AnswerProtocol/server/dispatch"
	"github.com/ewanpy00/AnswerProtocol/server/netio"
)

// fakeClock is a clock the test moves by hand.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestCommandFloodIsLimited(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1000, 0)}
	s := testserver.Start(t, testserver.Config{Router: dispatch.Options{
		Commands: netio.Limit{Rate: 1, Burst: 5},
		Now:      clock.now,
	}})
	c := dial(t, s)
	c.write(strings.Repeat("WHO\n", 8))
	for range 5 {
		c.expect("ERR 403 NOT_AUTHENTICATED")
	}
	for range 3 {
		c.expect("ERR 429 RATE_LIMITED")
	}

	clock.advance(2 * time.Second)
	c.do("WHO", "ERR 403 NOT_AUTHENTICATED")
}

func TestChatFloodIsLimitedSeparately(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1000, 0)}
	s := testserver.Start(t, testserver.Config{Router: dispatch.Options{
		Chat: netio.Limit{Rate: 1, Burst: 2},
		Now:  clock.now,
	}})
	c := login(t, s, "alice")
	for range 2 {
		c.do("CHAT GLOBAL hi", "OK")
		c.expect("EVT GLOBAL CHAT alice hi")
	}
	c.do("CHAT GLOBAL hi", "ERR 429 RATE_LIMITED")
	c.do("WHO", "OK players=1")
}

func TestAbusiveClientIsDisconnected(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1000, 0)}
	s := testserver.Start(t, testserver.Config{Router: dispatch.Options{
		Commands: netio.Limit{Rate: 1, Burst: 1},
		Now:      clock.now,
	}})
	c := dial(t, s)
	c.write(strings.Repeat("WHO\n", 300))
	c.expect("ERR 403 NOT_AUTHENTICATED") // the only line within the limit

	// Every other line is refused; after 100 within the window the server
	// hangs up.
	limited := 0
	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			break
		}
		if line != "ERR 429 RATE_LIMITED\n" {
			t.Fatalf("unexpected line %q", line)
		}
		limited++
	}
	if limited != 100 {
		t.Errorf("got %d refusals before the disconnect, want 100", limited)
	}
}

// TestChatFloodIsDisconnected checks that chat violations count towards the
// abuse threshold even though every line passes the command limit.
func TestChatFloodIsDisconnected(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1000, 0)}
	s := testserver.Start(t, testserver.Config{Router: dispatch.Options{
		Chat: netio.Limit{Rate: 1, Burst: 1},
		Now:  clock.now,
	}})
	c := login(t, s, "alice")
	c.write(strings.Repeat("CHAT GLOBAL spam\n", 150))
	c.expect("OK")
	c.expect("EVT GLOBAL CHAT alice spam")
	limited := 0
	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			break
		}
		if line != "ERR 429 RATE_LIMITED\n" {
			t.Fatalf("unexpected line %q", line)
		}
		limited++
	}
	if limited != 100 {
		t.Errorf("got %d refusals before the disconnect, want 100", limited)
	}
}

// TestViolationsExpire checks that refusals spread over more than the abuse
// window do not add up to a disconnect.
func TestViolationsExpire(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1000, 0)}
	s := testserver.Start(t, testserver.Config{Router: dispatch.Options{
		Commands: netio.Limit{Rate: 1, Burst: 1},
		Now:      clock.now,
	}})
	c := dial(t, s)
	for range 2 {
		c.write(strings.Repeat("WHO\n", 70))
		c.expect("ERR 403 NOT_AUTHENTICATED")
		for range 69 {
			c.expect("ERR 429 RATE_LIMITED")
		}
		clock.advance(11 * time.Second)
	}
	c.do("WHO", "ERR 403 NOT_AUTHENTICATED")
}

func TestRapidConnectionsAreRefused(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1000, 0)}
	s := testserver.Start(t, testserver.Config{ConnLimiter: netio.NewConnLimiter(3, time.Minute, clock.now)})

	for range 3 {
		dial(t, s)
	}
	conn, err := net.Dial("tcp", s.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 64)); n != 0 || err == nil {
		t.Fatalf("refused connection received %d bytes", n)
	}

	clock.advance(2 * time.Minute)
	dial(t, s)
}
