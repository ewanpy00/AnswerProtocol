package tests

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/client/protocol"
	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
)

// TestLoad connects many clients that all chat and move at once. Run with
// -race to check the server under contention.
func TestLoad(t *testing.T) {
	if testing.Short() {
		t.Skip("load test")
	}
	const players = 200
	s := testserver.Start(t, testserver.Config{})

	// Each client's events are read from the moment it connects: the early
	// clients receive hundreds of PRESENCE and STATS events while the others
	// join, and a client that does not read them is rightly dropped as slow.
	clients := make([]*protocol.Client, players)
	received := make([]atomic.Int64, players)
	var readers sync.WaitGroup
	for i := range clients {
		c, err := protocol.Connect(s.Addr, fmt.Sprintf("p%d", i))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		clients[i] = c
		readers.Add(1)
		go func() {
			defer readers.Done()
			for ev := range c.Events() {
				if ev.Category == "GLOBAL" && ev.Type == "CHAT" {
					received[i].Add(1)
				}
			}
		}()
	}

	var senders sync.WaitGroup
	for i, c := range clients {
		senders.Add(1)
		go func() {
			defer senders.Done()
			for _, cmd := range []string{"MOVE north", "MOVE south", "CHAT GLOBAL hello", "WHO", "LOOK", "MOVE east"} {
				if _, err := c.Send(cmd); err != nil {
					t.Errorf("p%d %s: %v", i, cmd, err)
					return
				}
			}
		}()
	}
	senders.Wait()

	waitFor(t, "all chat events delivered", func() bool {
		for i := range received {
			if received[i].Load() != players {
				return false
			}
		}
		return true
	})
	for _, c := range clients {
		_ = c.Close()
	}
	readers.Wait()
	waitFor(t, "everyone gone", func() bool { return s.Hub.Count() == 0 && s.Players.Count() == 0 })
}
