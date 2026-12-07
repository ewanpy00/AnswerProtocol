package dispatch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ewanpy00/AnswerProtocol/server/events"
)

func handleConnect(c *connection, args string) (string, error) {
	if args == "" || strings.Contains(args, " ") {
		return "", ErrBadSyntax
	}
	if err := c.session.Authenticate(args); err != nil {
		return "", err
	}
	r := c.router
	count := r.hub.Join(args, c.client, r.world.SpawnRoom())
	c.joined = true
	r.log.Info("player_authenticated", c.fields("players", count)...)
	// The newcomer learns the player count after the OK, like any later update.
	c.after = append(c.after, func() { c.client.Send(events.StatsLine(r.hub.Count())) })
	return "connected", nil
}

// handleQuit frees the name before the response is sent, so that the player can
// reconnect as soon as they read it.
func handleQuit(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	c.leave()
	return "bye", nil
}

type lookRoom struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Exits       map[string]string `json:"exits"`
}

type lookReply struct {
	Room    lookRoom `json:"room"`
	Players []string `json:"players"`
	Items   []string `json:"items"`
	NPCs    []string `json:"npcs"`
}

func handleLook(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	roomID, view, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	return toJSON(lookReply{
		Room:    lookRoom{ID: view.ID, Name: view.Name, Description: view.Description, Exits: nonNil(view.Exits)},
		Players: c.router.hub.RoomPlayers(roomID),
		Items:   nonNilList(view.Items),
		NPCs:    nonNilList(view.NPCs),
	})
}

func handleMove(c *connection, args string) (string, error) {
	if args == "" || strings.Contains(args, " ") {
		return "", ErrBadSyntax
	}
	_, view, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	dest, ok := view.Exits[strings.ToLower(args)]
	if !ok {
		return "", ErrNoExit
	}
	if c.router.combat.InCombat(c.session.Name(), view.ID) {
		return "", ErrInCombat
	}
	if _, exists := c.router.world.Room(dest); !exists {
		return "", fmt.Errorf("room %q has an exit to unknown room %q", view.ID, dest)
	}
	if _, ok := c.router.hub.Move(c.session.Name(), dest); !ok {
		return "", ErrPlayerNotFound
	}
	c.router.log.Info("player_moved", c.fields("from", view.ID, "to", dest)...)
	return "room=" + dest, nil
}

func handleChat(c *connection, args string) (string, error) {
	scope, message, _ := strings.Cut(args, " ")
	message = strings.TrimLeft(message, " ")
	if scope == "" || message == "" {
		return "", ErrBadSyntax
	}
	scope = strings.ToUpper(scope)
	if scope != "ROOM" && scope != "GLOBAL" && scope != "GROUP" {
		return "", ErrBadSyntax
	}
	if err := c.limitChat(); err != nil {
		return "", err
	}
	// Validate before answering, deliver after, so the sender reads OK first.
	if scope == "GROUP" {
		if err := c.router.hub.InGroup(c.session.Name()); err != nil {
			return "", err
		}
	}
	c.after = append(c.after, func() {
		if err := c.router.hub.Chat(c.session.Name(), scope, message); err != nil {
			c.router.log.Warn("chat_not_delivered", c.fields("scope", scope, "error", err.Error())...)
		}
	})
	return "", nil
}

func handleWho(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	return fmt.Sprintf("players=%d", c.router.hub.Count()), nil
}

func handleGroup(c *connection, args string) (string, error) {
	sub, rest, _ := strings.Cut(args, " ")
	rest = strings.TrimSpace(rest)
	name, hub := c.session.Name(), c.router.hub
	switch strings.ToUpper(sub) {
	case "CREATE":
		if rest != "" {
			return "", ErrBadSyntax
		}
		id, err := hub.CreateGroup(name)
		if err != nil {
			return "", err
		}
		c.router.log.Info("group_created", c.fields("group", id)...)
		return "group=" + id, nil
	case "INVITE":
		if rest == "" || strings.Contains(rest, " ") {
			return "", ErrBadSyntax
		}
		if err := hub.Invite(name, rest); err != nil {
			return "", err
		}
		c.router.log.Info("group_invite", c.fields("target", rest)...)
		return "", nil
	case "JOIN":
		if rest == "" || strings.Contains(rest, " ") {
			return "", ErrBadSyntax
		}
		id, err := hub.JoinGroup(name, rest)
		if err != nil {
			return "", err
		}
		c.router.log.Info("group_joined", c.fields("group", id)...)
		c.after = append(c.after, func() { c.client.Send("EVT GROUP JOIN " + name) })
		return "group=" + id, nil
	case "LEAVE":
		if rest != "" {
			return "", ErrBadSyntax
		}
		if err := hub.LeaveGroup(name); err != nil {
			return "", err
		}
		c.router.log.Info("group_left", c.fields()...)
		return "", nil
	}
	return "", ErrBadSyntax
}

func handleTake(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	roomID, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	id, err := c.router.world.Take(c.session.Name(), roomID, args)
	if err != nil {
		return "", err
	}
	c.router.log.Info("item_taken", c.fields("item", id, "room", roomID)...)
	c.reportProgress(c.session.Name())
	return "taken=" + id, nil
}

func handleDrop(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	roomID, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	id, err := c.router.world.Drop(c.session.Name(), roomID, args)
	if err != nil {
		return "", err
	}
	c.router.log.Info("item_dropped", c.fields("item", id, "room", roomID, "cause", "drop")...)
	c.reportProgress(c.session.Name())
	return "dropped=" + id, nil
}

func handleInventory(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	return toJSON(nonNilList(c.router.world.Inventory(c.session.Name())))
}

func handleTalk(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	roomID, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	text, err := c.router.world.Talk(roomID, args)
	if err != nil {
		return "", err
	}
	c.router.log.Info("npc_talk", c.fields("npc", args, "room", roomID)...)
	if npc, err := c.router.world.FindNPC(roomID, args); err == nil && npc.Heals {
		c.router.combat.Restore(c.session.Name())
		c.router.log.Info("player_healed", c.fields("by", npc.ID)...)
	}
	return text, nil
}

func nonNil(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

func nonNilList(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// toJSON encodes v on one line, without escaping <, > and &.
func toJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
