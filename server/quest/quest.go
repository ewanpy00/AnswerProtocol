package quest

import (
	"errors"
	"fmt"

	"github.com/ewanpy00/AnswerProtocol/server/world"
)

// ErrNoQuest means the NPC has nothing to offer or to accept.
var ErrNoQuest = errors.New("no quest available")

// Status words of QUEST and QUESTS replies.
const (
	StatusAvailable = "available" // just accepted, as in the RFC example
	StatusActive    = "active"
	StatusCompleted = "completed"
)

// Info is the reply to QUEST.
type Info struct {
	ID          string `json:"quest_id"`
	Description string `json:"description"`
	Reward      string `json:"reward"`
	Status      string `json:"status"`
	Progress    string `json:"progress,omitempty"`
	// RewardItem is the instance handed out on completion.
	RewardItem string `json:"reward_item,omitempty"`
}

// Entry is one element of the reply to QUESTS.
type Entry struct {
	ID       string `json:"quest_id"`
	Status   string `json:"status"`
	Progress string `json:"progress,omitempty"`
}

// Update reports that the progress of an active quest changed.
type Update struct {
	ID       string
	Progress string
}

type state struct {
	id       string
	done     bool
	defeated bool   // the target of a defeat quest has fallen
	reported string // last progress told to the player
}

// System tracks the quests of every player. It is not safe for concurrent use:
// the router runs one command at a time.
type System struct {
	world   *world.World
	players map[string][]*state // in the order accepted
}

// New returns an empty system.
func New(w *world.World) *System {
	return &System{world: w, players: map[string][]*state{}}
}

// Remove forgets a player who leaves.
func (s *System) Remove(player string) { delete(s.players, player) }

// Request handles QUEST <npc>. In order of preference it completes a quest
// that can be handed in to this NPC, shows an unfinished one, or gives a new
// one.
func (s *System) Request(player, room, ref string) (Info, error) {
	npc, err := s.world.FindNPC(room, ref)
	if err != nil {
		return Info{}, err
	}
	var pending *state
	for _, st := range s.players[player] {
		q, _ := s.world.Quest(st.id)
		if st.done || (q.Giver != npc.Type && turnIn(q) != npc.Type) {
			continue
		}
		if turnIn(q) == npc.Type && s.ready(player, st, q) {
			return s.complete(player, st, q)
		}
		if pending == nil {
			pending = st
		}
	}
	if pending != nil {
		q, _ := s.world.Quest(pending.id)
		info := describe(q, StatusActive)
		info.Progress = s.progress(player, pending, q)
		return info, nil
	}
	for _, q := range s.world.QuestsFrom(npc.Type) {
		if s.find(player, q.ID) != nil {
			continue
		}
		st := &state{id: q.ID}
		st.reported = s.progress(player, st, q)
		s.players[player] = append(s.players[player], st)
		info := describe(q, StatusAvailable)
		info.Progress = st.reported
		return info, nil
	}
	return Info{}, ErrNoQuest
}

// List handles QUESTS.
func (s *System) List(player string) []Entry {
	out := []Entry{}
	for _, st := range s.players[player] {
		q, _ := s.world.Quest(st.id)
		e := Entry{ID: st.id, Status: StatusCompleted}
		if !st.done {
			e.Status, e.Progress = StatusActive, s.progress(player, st, q)
		}
		out = append(out, e)
	}
	return out
}

// Defeated records that the player took part in defeating an NPC of the type.
func (s *System) Defeated(player, npcType string) {
	for _, st := range s.players[player] {
		q, _ := s.world.Quest(st.id)
		if !st.done && q.Objective.Type == world.ObjectiveDefeat && q.Objective.NPC == npcType {
			st.defeated = true
		}
	}
}

// Refresh returns the active quests whose progress changed since the player
// was last told. Call it after anything that may move an objective.
func (s *System) Refresh(player string) []Update {
	var out []Update
	for _, st := range s.players[player] {
		if st.done {
			continue
		}
		q, _ := s.world.Quest(st.id)
		if now := s.progress(player, st, q); now != st.reported {
			st.reported = now
			out = append(out, Update{ID: st.id, Progress: now})
		}
	}
	return out
}

func (s *System) find(player, id string) *state {
	for _, st := range s.players[player] {
		if st.id == id {
			return st
		}
	}
	return nil
}

// counts returns how far the objective is. Items are counted as held right
// now, so dropping one lowers the progress again.
func (s *System) counts(player string, st *state, q world.Quest) (have, need int) {
	switch q.Objective.Type {
	case world.ObjectiveFetch:
		need = q.Objective.Count
		return min(s.world.Count(player, q.Objective.Item), need), need
	case world.ObjectiveDeliver:
		return min(s.world.Count(player, q.Objective.Item), 1), 1
	case world.ObjectiveDefeat:
		if st.defeated {
			return 1, 1
		}
	}
	return 0, 1
}

func (s *System) progress(player string, st *state, q world.Quest) string {
	have, need := s.counts(player, st, q)
	return fmt.Sprintf("%d/%d", have, need)
}

func (s *System) ready(player string, st *state, q world.Quest) bool {
	have, need := s.counts(player, st, q)
	return have >= need
}

func (s *System) complete(player string, st *state, q world.Quest) (Info, error) {
	switch q.Objective.Type {
	case world.ObjectiveFetch:
		if _, err := s.world.Consume(player, q.Objective.Item, q.Objective.Count); err != nil {
			return Info{}, err
		}
	case world.ObjectiveDeliver:
		if _, err := s.world.Consume(player, q.Objective.Item, 1); err != nil {
			return Info{}, err
		}
	case world.ObjectiveDefeat:
	}
	reward, err := s.world.Give(player, q.Reward)
	if err != nil {
		return Info{}, err
	}
	st.done = true
	info := describe(q, StatusCompleted)
	info.RewardItem = reward
	return info, nil
}

// turnIn is the NPC type that accepts the finished quest.
func turnIn(q world.Quest) string {
	if q.Objective.Type == world.ObjectiveDeliver {
		return q.Objective.To
	}
	return q.Giver
}

func describe(q world.Quest, status string) Info {
	return Info{ID: q.ID, Description: q.Description, Reward: "item." + q.Reward, Status: status}
}
