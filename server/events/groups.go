package events

import "fmt"

// CreateGroup makes the player the leader of a new group and returns its ID.
func (h *Hub) CreateGroup(name string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok {
		return "", ErrPlayerNotFound
	}
	if m.group != nil {
		return "", ErrAlreadyInGroup
	}
	h.nextGroup++
	g := &group{
		id:      fmt.Sprintf("g%d", h.nextGroup),
		leader:  m,
		members: []*member{m},
		invited: make(map[string]struct{}),
	}
	h.groups[g.id] = g
	m.group = g
	return g.id, nil
}

// Invite lets the leader of a group invite another player, who is told with
// EVT GROUP INVITE.
func (h *Hub) Invite(leader, target string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(leader)]
	if !ok {
		return ErrPlayerNotFound
	}
	if m.group == nil {
		return ErrNotInGroup
	}
	if m.group.leader != m {
		return ErrNotLeader
	}
	t, ok := h.members[key(target)]
	switch {
	case !ok:
		return ErrPlayerNotFound
	case t == m:
		return ErrSelfTarget
	case t.group != nil:
		return ErrAlreadyInGroup
	}
	m.group.invited[key(target)] = struct{}{}
	t.out.Send("EVT GROUP INVITE " + m.name)
	return nil
}

// JoinGroup adds the player to the group of the player called other, if the
// group has invited them. The other members are told with EVT GROUP JOIN; the
// caller tells the newcomer, after the response. It returns the group ID.
func (h *Hub) JoinGroup(name, other string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok {
		return "", ErrPlayerNotFound
	}
	if m.group != nil {
		return "", ErrAlreadyInGroup
	}
	o, ok := h.members[key(other)]
	if !ok {
		return "", ErrPlayerNotFound
	}
	g := o.group
	if g == nil {
		return "", ErrNotInvited
	}
	if _, invited := g.invited[key(name)]; !invited {
		return "", ErrNotInvited
	}
	delete(g.invited, key(name))
	g.members = append(g.members, m)
	m.group = g
	h.sendGroup(g, "EVT GROUP JOIN "+m.name, m)
	return g.id, nil
}

// LeaveGroup removes the player from their group. The others are told with
// EVT GROUP LEAVE.
func (h *Hub) LeaveGroup(name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.members[key(name)]
	if !ok {
		return ErrPlayerNotFound
	}
	if m.group == nil {
		return ErrNotInGroup
	}
	h.removeFromGroup(m)
	return nil
}

// removeFromGroup must be called with the lock held. A group without members
// is deleted. When the leader goes, the longest-standing member takes over and
// pending invitations are cancelled.
func (h *Hub) removeFromGroup(m *member) {
	g := m.group
	if g == nil {
		return
	}
	m.group = nil
	for i, other := range g.members {
		if other == m {
			g.members = append(g.members[:i], g.members[i+1:]...)
			break
		}
	}
	if len(g.members) == 0 {
		delete(h.groups, g.id)
		return
	}
	if g.leader == m {
		g.leader = g.members[0]
		g.invited = make(map[string]struct{})
	}
	h.sendGroup(g, "EVT GROUP LEAVE "+m.name, nil)
}
