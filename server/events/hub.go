package events

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Errors returned by Hub operations. The dispatcher maps them to protocol
// errors.
var (
	ErrNotInGroup     = errors.New("not in a group")
	ErrAlreadyInGroup = errors.New("already in a group")
	ErrNotLeader      = errors.New("not the group leader")
	ErrPlayerNotFound = errors.New("player not found")
	ErrNotInvited     = errors.New("no invitation")
	ErrSelfTarget     = errors.New("cannot target yourself")
	ErrBadScope       = errors.New("unknown chat scope")
)

// Sender delivers one line to a client without blocking.
type Sender interface {
	Send(line string) bool
}

// Hub knows where every player is and which group they belong to, and delivers
// events to the right audience. All state is behind one lock, so an event is
// always sent to a consistent audience, in the same order for everyone.
type Hub struct {
	mu        sync.Mutex
	members   map[string]*member
	groups    map[string]*group
	nextGroup int
}

type member struct {
	name  string
	out   Sender
	room  string
	group *group
}

type group struct {
	id      string
	leader  *member
	members []*member // in joining order
	invited map[string]struct{}
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{members: make(map[string]*member), groups: make(map[string]*group)}
}

func key(name string) string { return strings.ToLower(name) }

// StatsLine is the event that announces the number of connected players.
func StatsLine(players int) string { return fmt.Sprintf("EVT STATS players=%d", players) }

// Join adds an authenticated player to room and tells the others. It returns
// the number of players now connected.
func (h *Hub) Join(name string, out Sender, room string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := &member{name: name, out: out, room: room}
	h.members[key(name)] = m
	h.sendRoom(room, "EVT ROOM PRESENCE ENTER "+name, m)
	h.sendAll(StatsLine(len(h.members)), m)
	return len(h.members)
}

// Leave removes a player and then announces it. It does nothing for an unknown
// player. The state is gone before any event is sent, as the subject requires.
func (h *Hub) Leave(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok {
		return
	}
	delete(h.members, key(name))
	for _, g := range h.groups {
		delete(g.invited, key(name))
	}
	h.removeFromGroup(m)
	h.sendRoom(m.room, "EVT ROOM PRESENCE LEAVE "+m.name, nil)
	h.sendAll(StatsLine(len(h.members)), nil)
}

// Move puts the player into room and announces it to both rooms. It returns
// the room that was left.
func (h *Hub) Move(name, room string) (from string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok {
		return "", false
	}
	from = m.room
	m.room = room
	h.sendRoom(from, "EVT ROOM PRESENCE LEAVE "+m.name, m)
	h.sendRoom(room, "EVT ROOM PRESENCE ENTER "+m.name, m)
	return from, true
}

// Room returns the room of a player.
func (h *Hub) Room(name string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok {
		return "", false
	}
	return m.room, true
}

// RoomPlayers returns the names of the players in room, sorted.
func (h *Hub) RoomPlayers(room string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	names := []string{}
	for _, m := range h.members {
		if m.room == room {
			names = append(names, m.name)
		}
	}
	slices.Sort(names)
	return names
}

// Count returns the number of connected players.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.members)
}

// Chat delivers a message to the scope (ROOM, GLOBAL or GROUP) of the sender,
// the sender included.
func (h *Hub) Chat(name, scope, message string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok {
		return ErrPlayerNotFound
	}
	switch scope {
	case "ROOM":
		h.sendRoom(m.room, fmt.Sprintf("EVT ROOM CHAT %s %s", m.name, message), nil)
	case "GLOBAL":
		h.sendAll(fmt.Sprintf("EVT GLOBAL CHAT %s %s", m.name, message), nil)
	case "GROUP":
		if m.group == nil {
			return ErrNotInGroup
		}
		h.sendGroup(m.group, fmt.Sprintf("EVT GROUP CHAT %s %s", m.name, message), nil)
	default:
		return ErrBadScope
	}
	return nil
}

// SendRoom delivers a line to everybody in the room, except the player with the
// given name if there is one.
func (h *Hub) SendRoom(room, line, except string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendRoom(room, line, h.members[key(except)])
}

// Send delivers a line to one player.
func (h *Hub) Send(name, line string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	return ok && m.out.Send(line)
}

// Companions returns the names of the player's group members who are in the
// same room, the player excluded.
func (h *Hub) Companions(name string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok || m.group == nil {
		return nil
	}
	var names []string
	for _, other := range m.group.members {
		if other != m && other.room == m.room {
			names = append(names, other.name)
		}
	}
	return names
}

// The send helpers must be called with the lock held. Sender.Send never
// blocks, so the lock is never held for long.

func (h *Hub) sendRoom(room, line string, except *member) {
	for _, m := range h.members {
		if m.room == room && m != except {
			m.out.Send(line)
		}
	}
}

func (h *Hub) sendAll(line string, except *member) {
	for _, m := range h.members {
		if m != except {
			m.out.Send(line)
		}
	}
}

func (h *Hub) sendGroup(g *group, line string, except *member) {
	for _, m := range g.members {
		if m != except {
			m.out.Send(line)
		}
	}
}

// InGroup returns ErrNotInGroup unless the player belongs to a group.
func (h *Hub) InGroup(name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	switch {
	case !ok:
		return ErrPlayerNotFound
	case m.group == nil:
		return ErrNotInGroup
	}
	return nil
}
