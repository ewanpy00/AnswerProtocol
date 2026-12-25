package dispatch

import (
	"fmt"

	"github.com/ewanpy00/AnswerProtocol/server/combat"
)

// The wire format of combat responses and events is P6 in
// docs/protocol-decisions.md.

// attackReply is the response of a combat round. The first four fields are the
// ones of the RFC, the others are extensions.
type attackReply struct {
	AttackerHP int    `json:"attacker_hp"`
	TargetHP   int    `json:"target_hp"`
	Damage     int    `json:"damage"`
	Status     string `json:"status"`

	Target        string `json:"target"`
	CounterDamage int    `json:"counter_damage"`
	Critical      bool   `json:"critical"`
	First         string `json:"first"` // "player" or "enemy"
	// Room is where a defeated player respawned.
	Room string `json:"room,omitempty"`
}

type statusReply struct {
	HP     int    `json:"hp"`
	MaxHP  int    `json:"max_hp"`
	Status string `json:"status"`
	Target string `json:"target,omitempty"`
}

func handleAttack(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	roomID, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	round, err := c.router.combat.Attack(c.session.Name(), roomID, args)
	if err != nil {
		return "", err
	}
	return c.roundReply(round)
}

func handleStatus(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	s := c.router.combat.Status(c.session.Name())
	return toJSON(statusReply{HP: s.HP, MaxHP: s.MaxHP, Status: s.State, Target: s.Target})
}

// roundReply answers a combat round and moves a defeated player to the safe
// room.
func (c *connection) roundReply(round combat.Round) (string, error) {
	reply := attackReply{
		AttackerHP: round.PlayerHP, TargetHP: round.TargetHP, Damage: round.Damage,
		Status: string(round.Outcome), Target: round.NPC, CounterDamage: round.Counter,
		Critical: round.Critical, First: "player",
	}
	if round.EnemyFirst {
		reply.First = "enemy"
	}
	if round.Outcome == combat.Defeated {
		reply.Room = c.router.combat.SafeRoom()
		if _, ok := c.router.hub.Move(c.session.Name(), reply.Room); !ok {
			return "", ErrPlayerNotFound
		}
		c.router.log.Info("player_respawned", c.fields("room", reply.Room, "hp", combat.RespawnHP)...)
	}
	return toJSON(reply)
}

// onCombat logs a combat event and tells the players in the room, except the
// one who acted: they learn it from their response.
func (r *Router) onCombat(ev combat.Event) {
	var line, name string
	switch ev.Kind {
	case combat.EventAttack:
		name = "combat_attack"
		line = fmt.Sprintf("%s %s %d %d", ev.Player, ev.NPC, ev.Damage, ev.HP)
	case combat.EventCounter:
		name = "combat_counter"
		line = fmt.Sprintf("%s %s %d %d", ev.NPC, ev.Player, ev.Damage, ev.HP)
	case combat.EventVictory:
		name = "combat_victory"
		line = ev.Player + " " + ev.NPC
	case combat.EventDeath:
		name = "combat_death"
		line = ev.Player + " " + ev.NPC
	case combat.EventSpawn:
		name = "enemy_respawned"
		line = ev.NPC
	default:
		name = "combat_" + string(ev.Kind)
		line = ev.Player + " " + ev.NPC
	}
	fields := []any{"npc", ev.NPC, "room", ev.Room}
	if ev.Player != "" {
		fields = append(fields, "player", ev.Player)
	}
	if ev.Kind == combat.EventAttack || ev.Kind == combat.EventCounter {
		fields = append(fields, "damage", ev.Damage, "hp", ev.HP)
	}
	if ev.Kind == combat.EventVictory {
		fields = append(fields, "participants", ev.Participants)
	}
	r.log.Info(name, fields...)
	r.hub.SendRoom(ev.Room, "EVT ROOM COMBAT "+string(ev.Kind)+" "+line, ev.Player)
}
