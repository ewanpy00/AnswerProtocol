package netio

import (
	"net"
	"testing"
	"time"
)

func TestTokenBucket(t *testing.T) {
	now := time.Unix(0, 0)
	b := NewTokenBucket(Limit{Rate: 2, Burst: 3}, func() time.Time { return now })
	for i := range 3 {
		if !b.Allow() {
			t.Fatalf("burst request %d refused", i)
		}
	}
	if b.Allow() {
		t.Error("request beyond the burst allowed")
	}
	now = now.Add(500 * time.Millisecond) // one token
	if !b.Allow() || b.Allow() {
		t.Error("expected exactly one token after 500ms")
	}
	now = now.Add(time.Hour) // refill is capped at the burst
	for range 3 {
		b.Allow()
	}
	if b.Allow() {
		t.Error("bucket held more than its burst")
	}
}

func TestNilBucketAllowsEverything(t *testing.T) {
	b := NewTokenBucket(Limit{}, time.Now)
	if b != nil || !b.Allow() {
		t.Error("zero limit should not limit")
	}
}

func TestConnLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := NewConnLimiter(2, time.Minute, func() time.Time { return now })
	a := &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 1000}
	a2 := &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 2000}
	other := &net.TCPAddr{IP: net.ParseIP("10.0.0.2"), Port: 1000}

	if !l.Admit(a) || !l.Admit(a2) {
		t.Fatal("connections within the limit refused")
	}
	if l.Admit(a) {
		t.Error("third connection from one IP allowed")
	}
	if !l.Admit(other) {
		t.Error("another IP was refused")
	}
	now = now.Add(61 * time.Second)
	if !l.Admit(a) {
		t.Error("still refused after the window")
	}
	// The quiet address was forgotten, the active one is tracked.
	if len(l.seen) != 1 {
		t.Errorf("tracking %d addresses", len(l.seen))
	}
}
