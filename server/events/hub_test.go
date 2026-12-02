package events

import (
	"errors"
	"slices"
	"sync"
	"testing"
)

// recorder is a Sender that remembers what it was sent.
type recorder struct {
	mu    sync.Mutex
	lines []string
}

func (r *recorder) Send(line string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	return true
}

func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.lines
	r.lines = nil
	return out
}

func expect(t *testing.T, who string, r *recorder, want ...string) {
	t.Helper()
	if got := r.take(); !slices.Equal(got, want) {
		t.Errorf("%s got %q, want %q", who, got, want)
	}
}

func TestJoinMoveLeave(t *testing.T) {
	h := NewHub()
	a, b := &recorder{}, &recorder{}
	if n := h.Join("Alice", a, "r1"); n != 1 {
		t.Errorf("count = %d", n)
	}
	h.Join("bob", b, "r1")
	expect(t, "alice", a, "EVT ROOM PRESENCE ENTER bob", "EVT STATS players=2")
	expect(t, "bob", b)

	if from, ok := h.Move("ALICE", "r2"); !ok || from != "r1" {
		t.Errorf("Move = %q, %v", from, ok)
	}
	expect(t, "bob", b, "EVT ROOM PRESENCE LEAVE Alice")
	expect(t, "alice", a)
	if room, _ := h.Room("alice"); room != "r2" {
		t.Errorf("room = %q", room)
	}

	h.Leave("alice")
	h.Leave("alice")
	expect(t, "bob", b, "EVT STATS players=1")
	if _, ok := h.Move("alice", "r1"); ok {
		t.Error("moved a player who left")
	}
}

func TestChatScopes(t *testing.T) {
	h := NewHub()
	a, b, c := &recorder{}, &recorder{}, &recorder{}
	h.Join("a", a, "r1")
	h.Join("b", b, "r1")
	h.Join("c", c, "r2")
	a.take()
	b.take()
	c.take()

	if err := h.Chat("a", "ROOM", "hi"); err != nil {
		t.Fatal(err)
	}
	expect(t, "a", a, "EVT ROOM CHAT a hi")
	expect(t, "b", b, "EVT ROOM CHAT a hi")
	expect(t, "c", c)

	if err := h.Chat("a", "GLOBAL", "yo"); err != nil {
		t.Fatal(err)
	}
	for _, r := range []*recorder{a, b, c} {
		expect(t, "all", r, "EVT GLOBAL CHAT a yo")
	}
	if err := h.Chat("a", "GROUP", "x"); !errors.Is(err, ErrNotInGroup) {
		t.Errorf("group chat without group: %v", err)
	}
	if err := h.Chat("a", "NOPE", "x"); !errors.Is(err, ErrBadScope) {
		t.Errorf("bad scope: %v", err)
	}
}

func TestGroupLeaderTransfer(t *testing.T) {
	h := NewHub()
	a, b, c, d := &recorder{}, &recorder{}, &recorder{}, &recorder{}
	h.Join("a", a, "r")
	h.Join("b", b, "r")
	h.Join("c", c, "r")
	h.Join("d", d, "r")

	id, err := h.CreateGroup("a")
	if err != nil || id != "g1" {
		t.Fatalf("CreateGroup = %q, %v", id, err)
	}
	for _, name := range []string{"b", "c"} {
		if err := h.Invite("a", name); err != nil {
			t.Fatal(err)
		}
		if _, err := h.JoinGroup(name, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Invite("a", "d"); err != nil {
		t.Fatal(err)
	}

	// The leader goes: b, the longest-standing member, leads; d's invitation
	// from the old leader is cancelled.
	if err := h.LeaveGroup("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.JoinGroup("d", "b"); !errors.Is(err, ErrNotInvited) {
		t.Errorf("stale invitation accepted: %v", err)
	}
	if err := h.Invite("c", "d"); !errors.Is(err, ErrNotLeader) {
		t.Errorf("non-leader invited: %v", err)
	}
	if err := h.Invite("b", "d"); err != nil {
		t.Errorf("new leader cannot invite: %v", err)
	}

	// Everyone leaves: the group disappears.
	_ = h.LeaveGroup("b")
	h.Leave("c")
	if len(h.groups) != 0 {
		t.Errorf("groups left: %d", len(h.groups))
	}
	if _, err := h.JoinGroup("d", "b"); !errors.Is(err, ErrNotInvited) {
		t.Errorf("joined a dissolved group: %v", err)
	}
}

func TestInviteErrors(t *testing.T) {
	h := NewHub()
	h.Join("a", &recorder{}, "r")
	h.Join("b", &recorder{}, "r")
	if err := h.Invite("a", "b"); !errors.Is(err, ErrNotInGroup) {
		t.Errorf("no group: %v", err)
	}
	_, _ = h.CreateGroup("a")
	if err := h.Invite("a", "a"); !errors.Is(err, ErrSelfTarget) {
		t.Errorf("self: %v", err)
	}
	if err := h.Invite("a", "zed"); !errors.Is(err, ErrPlayerNotFound) {
		t.Errorf("unknown: %v", err)
	}
	_, _ = h.CreateGroup("b")
	if err := h.Invite("a", "b"); !errors.Is(err, ErrAlreadyInGroup) {
		t.Errorf("target in group: %v", err)
	}
}
