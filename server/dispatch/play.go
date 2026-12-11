package dispatch

import (
	"fmt"
	"slices"

	"github.com/ewanpy00/AnswerProtocol/server/combat"
)

// Handlers of the combat and quest systems. The systems decide what happens;
// the replies, events and log records are made here.

type attackReply struct {
	AttackerHP    int    `json:"attacker_hp"`
	TargetHP      int    `json:"target_hp"`
	Damage        int    `json:"damage"`
	Status        string `json:"status"`
	Target        string `json:"target"`
	CounterDamage int    `json:"counter_damage"`
	Critical      bool   `json:"critical"`
}

func reply(r combat.Round) attackReply {
	return attackReply{
		AttackerHP: r.PlayerHP, TargetHP: r.EnemyHP, Damage: r.Damage, Status: r.Status(),
		Target: r.Enemy.ID, CounterDamage: r.CounterDamage, Critical: r.Critical,
	}
}

func handleAttack(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	room, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	name := c.session.Name()
	r, err := c.router.combat.Attack(name, room, args)
	if err != nil {
		return "", err
	}
	c.logRound("attack", room, r)
	c.announce(room, fmt.Sprintf("EVT COMBAT ATTACK %s %s %d %d", name, r.Enemy.ID, r.Damage, r.EnemyHP))
	if r.Killed {
		c.announce(room, fmt.Sprintf("EVT COMBAT DEFEATED %s %s", r.Enemy.ID, name))
		// Group members who are present share the credit.
		for _, who := range append(c.router.hub.Companions(name), name) {
			c.router.quests.Defeated(who, r.Enemy.Type)
			c.reportProgress(who)
		}
	}
	c.afterRound(room, r)
	return toJSON(reply(r))
}

func handleDefend(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	room, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	r, err := c.router.combat.Defend(c.session.Name(), room)
	if err != nil {
		return "", err
	}
	c.logRound("defend", room, r)
	c.announce(room, "EVT COMBAT DEFEND "+c.session.Name())
	c.afterRound(room, r)
	return toJSON(reply(r))
}

func handleFlee(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	room, view, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	name := c.session.Name()
	escaped, r, err := c.router.combat.Flee(name, room)
	if err != nil {
		return "", err
	}
	c.logRound("flee", room, r)
	if !escaped {
		c.afterRound(room, r)
		return toJSON(map[string]any{"escaped": false, "hp": r.PlayerHP, "counter_damage": r.CounterDamage})
	}
	// Escape through a random exit.
	directions := make([]string, 0, len(view.Exits))
	for dir := range view.Exits {
		directions = append(directions, dir)
	}
	slices.Sort(directions)
	dest := view.Exits[directions[c.router.opts.Roll(len(directions))]]
	c.announce(room, "EVT COMBAT FLED "+name)
	// The move is queued after the FLED event, so the room hears why the
	// player left before it sees PRESENCE LEAVE.
	c.after = append(c.after, func() { c.router.hub.Move(name, dest) })
	c.router.log.Info("player_moved", c.fields("from", room, "to", dest, "cause", "flee")...)
	return toJSON(map[string]any{"escaped": true, "hp": r.PlayerHP, "room": dest})
}

func handleUse(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	room, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	name := c.session.Name()
	item, power, err := c.router.world.Use(name, args)
	if err != nil {
		return "", err
	}
	healed := c.router.combat.Heal(name, power)
	c.router.log.Info("item_used", c.fields("item", item, "healed", healed)...)
	// In a fight, using an item costs the turn.
	if r, fighting := c.router.combat.EnemyTurn(name, room); fighting {
		c.logRound("use", room, r)
		c.afterRound(room, r)
	}
	c.reportProgress(name)
	return toJSON(map[string]any{"used": item, "healed": healed, "hp": c.router.combat.HP(name)})
}

func handleStatus(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	room, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	name := c.session.Name()
	out := struct {
		HP       int    `json:"hp"`
		MaxHP    int    `json:"max_hp"`
		Status   string `json:"status"`
		Target   string `json:"target,omitempty"`
		TargetHP int    `json:"target_hp,omitempty"`
	}{HP: c.router.combat.HP(name), MaxHP: combat.MaxHP, Status: c.router.combat.Status(name, room)}
	if enemy, ok := c.router.combat.Opponent(name, room); ok {
		out.Target, out.TargetHP = enemy.ID, enemy.HP
	}
	return toJSON(out)
}

func handleQuest(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	room, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	name := c.session.Name()
	info, err := c.router.quests.Request(name, room, args)
	if err != nil {
		return "", err
	}
	c.router.log.Info("quest_"+info.Status, c.fields("quest", info.ID, "progress", info.Progress)...)
	if info.RewardItem != "" {
		c.router.log.Info("item_rewarded", c.fields("quest", info.ID, "item", info.RewardItem)...)
		c.after = append(c.after, func() {
			c.router.hub.Send(name, fmt.Sprintf("EVT QUEST COMPLETE %s reward=%s", info.ID, info.RewardItem))
		})
	}
	return toJSON(info)
}

func handleQuests(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	return toJSON(c.router.quests.List(c.session.Name()))
}

// announce sends an event to the others in the room once the response is out.
func (c *connection) announce(room, line string) {
	name := c.session.Name()
	c.after = append(c.after, func() { c.router.hub.Announce(room, line, name) })
}

// afterRound handles the enemy's side of a turn: its counter-attack and, if
// the player fell, the respawn in the safe room.
func (c *connection) afterRound(room string, r combat.Round) {
	name := c.session.Name()
	if r.Killed {
		return
	}
	c.announce(room, fmt.Sprintf("EVT COMBAT COUNTER %s %s %d %d", r.Enemy.ID, name, r.CounterDamage, r.PlayerHP))
	if !r.Died {
		return
	}
	safe := c.router.world.SafeRoom()
	c.announce(room, "EVT COMBAT DIED "+name)
	c.router.log.Info("player_died", c.fields("room", room, "respawn", safe, "hp", combat.RespawnHP)...)
	// The room sees COUNTER and DIED before PRESENCE LEAVE: the move is queued
	// after those events, like the respawn notice to the player.
	c.after = append(c.after, func() {
		c.router.hub.Move(name, safe)
		c.router.hub.Send(name, fmt.Sprintf("EVT COMBAT RESPAWN %s %d", safe, combat.RespawnHP))
	})
}

func (c *connection) logRound(action, room string, r combat.Round) {
	c.router.log.Info("combat_round", c.fields(
		"action", action, "room", room, "target", r.Enemy.ID, "damage", r.Damage, "critical", r.Critical,
		"target_hp", r.EnemyHP, "counter_damage", r.CounterDamage, "hp", r.PlayerHP,
		"killed", r.Killed, "died", r.Died)...)
}

// reportProgress tells a player about quest objectives that changed.
func (c *connection) reportProgress(player string) {
	for _, u := range c.router.quests.Refresh(player) {
		c.router.log.Info("quest_progress", "player", player, "quest", u.ID, "progress", u.Progress)
		line := fmt.Sprintf("EVT QUEST PROGRESS %s %s", u.ID, u.Progress)
		c.after = append(c.after, func() { c.router.hub.Send(player, line) })
	}
}
