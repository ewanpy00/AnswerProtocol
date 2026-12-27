package dispatch

import (
	"fmt"
	"slices"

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

type useReply struct {
	Used          string `json:"used"`
	HP            int    `json:"hp"`
	MaxHP         int    `json:"max_hp"`
	Status        string `json:"status"`
	CounterDamage int    `json:"counter_damage"`
	Room          string `json:"room,omitempty"`
}

func handleDefend(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	round, err := c.router.combat.Defend(c.session.Name())
	if err != nil {
		return "", err
	}
	return c.roundReply(round)
}

func handleFlee(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	round, err := c.router.combat.Flee(c.session.Name())
	if err != nil {
		return "", err
	}
	return c.roundReply(round)
}

func handleRest(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	roomID, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	s, err := c.router.combat.Rest(c.session.Name(), roomID)
	if err != nil {
		return "", err
	}
	c.router.log.Info("player_rested", c.fields("room", roomID, "hp", s.HP)...)
	return toJSON(statusReply{HP: s.HP, MaxHP: s.MaxHP, Status: s.State})
}

func handleUse(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	id, round, err := c.router.combat.Use(c.session.Name(), args)
	if err != nil {
		return "", err
	}
	c.router.log.Info("item_used", c.fields("item", id, "hp", round.PlayerHP)...)
	c.reportProgress(c.session.Name())
	s := c.router.combat.Status(c.session.Name())
	reply := useReply{Used: id, HP: s.HP, MaxHP: s.MaxHP, Status: s.State, CounterDamage: round.Counter}
	if round.Outcome == combat.Defeated {
		reply.HP, reply.Status = 0, string(combat.Defeated)
		if reply.Room, err = c.respawn(); err != nil {
			return "", err
		}
	}
	return toJSON(reply)
}

// respawn moves a defeated player to the safe room and returns it.
func (c *connection) respawn() (string, error) {
	room := c.router.combat.SafeRoom()
	if _, ok := c.router.hub.Move(c.session.Name(), room); !ok {
		return "", ErrPlayerNotFound
	}
	c.router.log.Info("player_respawned", c.fields("room", room, "hp", combat.RespawnHP)...)
	return room, nil
}

// roundReply answers a combat round and moves a defeated player to the safe
// room.
func (c *connection) roundReply(round combat.Round) (string, error) {
	reply := attackReply{
		AttackerHP: round.PlayerHP, TargetHP: round.TargetHP, Damage: round.Damage,
		Status: string(round.Outcome), Target: round.NPC, CounterDamage: round.Counter,
		Critical: round.Critical, First: "player",
	}
	c.creditVictory()
	if round.EnemyFirst {
		reply.First = "enemy"
	}
	if round.Outcome == combat.Defeated {
		room, err := c.respawn()
		if err != nil {
			return "", err
		}
		reply.Room = room
	}
	return toJSON(reply)
}

// creditVictory gives quest credit for the enemy that fell in this round to
// everyone who fought it and to the actor's group members in the room.
func (c *connection) creditVictory() {
	ev := c.router.victory
	if ev == nil {
		return
	}
	c.router.victory = nil
	credited := append(c.router.hub.Companions(c.session.Name()), ev.Participants...)
	slices.Sort(credited)
	for _, who := range slices.Compact(credited) {
		c.router.quests.Defeated(who, ev.NPCType)
		c.reportProgress(who)
	}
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
		// Only commands defeat enemies, so the router lock is held here.
		r.victory = &ev
		line = ev.Player + " " + ev.NPC
	case combat.EventDefend:
		name = "combat_defend"
		line = ev.Player + " " + ev.NPC
	case combat.EventFlee:
		name = "combat_flee"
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
