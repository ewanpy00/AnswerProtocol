package netio

import (
	"net"
	"testing"
	"time"
)

func TestSlowClientIsDroppedWithoutBlocking(t *testing.T) {
	// Nothing reads from the other end of the pipe, so every write stalls.
	server, peer := net.Pipe()
	defer func() { _ = peer.Close() }()
	c := newClient(1, server)
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.writeLoop()
	}()

	sent := 0
	for c.Send("EVT GLOBAL CHAT bob hi") {
		if sent++; sent > QueueSize+1 {
			t.Fatal("queue never filled up")
		}
	}
	if got := c.CloseReason(); got != ReasonQueueFull {
		t.Errorf("reason = %q, want %q", got, ReasonQueueFull)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("writer still blocked")
	}
}
