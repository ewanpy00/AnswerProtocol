package netio

import (
	"net"
	"sync"
	"time"
)

// Limit describes a token bucket: Burst actions at once, then Rate per second.
// The zero value means no limit.
type Limit struct {
	Rate  float64
	Burst int
}

// TokenBucket limits how often something may happen. It is not safe for
// concurrent use; each connection has its own, used from its reader goroutine.
// A nil *TokenBucket allows everything.
type TokenBucket struct {
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
	now    func() time.Time
}

// NewTokenBucket returns a full bucket, or nil if the limit is the zero value.
// now is the clock, time.Now outside tests.
func NewTokenBucket(l Limit, now func() time.Time) *TokenBucket {
	if l.Rate <= 0 || l.Burst <= 0 {
		return nil
	}
	return &TokenBucket{
		rate:   l.Rate,
		burst:  float64(l.Burst),
		tokens: float64(l.Burst),
		last:   now(),
		now:    now,
	}
}

// Allow takes one token if there is one.
func (b *TokenBucket) Allow() bool {
	if b == nil {
		return true
	}
	t := b.now()
	b.tokens = min(b.burst, b.tokens+t.Sub(b.last).Seconds()*b.rate)
	b.last = t
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// ConnLimiter limits how many connections one IP address may open per window.
// It is safe for concurrent use.
type ConnLimiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu    sync.Mutex
	seen  map[string][]time.Time
	sweep time.Time
}

// NewConnLimiter allows max connections per IP in each window. now is the
// clock, time.Now outside tests.
func NewConnLimiter(maxConns int, window time.Duration, now func() time.Time) *ConnLimiter {
	return &ConnLimiter{max: maxConns, window: window, now: now, seen: make(map[string][]time.Time)}
}

// Admit records a connection from addr and reports whether it is allowed.
func (l *ConnLimiter) Admit(addr net.Addr) bool {
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		host = addr.String()
	}
	t := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	recent := pruneBefore(l.seen[host], t.Add(-l.window))
	allowed := len(recent) < l.max
	if allowed {
		recent = append(recent, t)
	}
	l.seen[host] = recent

	// Forget addresses that have been quiet, so the map cannot grow forever.
	if t.Sub(l.sweep) > l.window {
		l.sweep = t
		for ip, times := range l.seen {
			if len(pruneBefore(times, t.Add(-l.window))) == 0 {
				delete(l.seen, ip)
			}
		}
	}
	return allowed
}

func pruneBefore(times []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(times) && !times[i].After(cutoff) {
		i++
	}
	return times[i:]
}
