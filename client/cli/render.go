package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ewanpy00/AnswerProtocol/client/protocol"
)

// renderEvent turns an event into one line for the user.
func renderEvent(ev protocol.Event) string {
	switch ev.Category + " " + ev.Type {
	case "ROOM COMBAT":
		if text, ok := renderCombatEvent(ev.Data); ok {
			return text
		}
	case "ROOM PRESENCE":
		action, who, _ := strings.Cut(ev.Data, " ")
		switch action {
		case "ENTER":
			return "* " + who + " entered the room"
		case "LEAVE":
			return "* " + who + " left the room"
		}
	case "ROOM CHAT":
		return chatLine("room", ev.Data)
	case "GLOBAL CHAT":
		return chatLine("global", ev.Data)
	case "GROUP CHAT":
		return chatLine("group", ev.Data)
	case "GROUP INVITE":
		return fmt.Sprintf("* %s invited you to a group (type: join %s)", ev.Data, ev.Data)
	case "GROUP JOIN":
		return "* " + ev.Data + " joined the group"
	case "GROUP LEAVE":
		return "* " + ev.Data + " left the group"
	}
	if ev.Category == "STATS" {
		if n, ok := strings.CutPrefix(ev.Type, "players="); ok {
			return "* players online: " + n
		}
	}
	return "< " + ev.Raw
}

func chatLine(scope, data string) string {
	who, message, _ := strings.Cut(data, " ")
	return fmt.Sprintf("[%s] %s: %s", scope, who, message)
}

// renderResponse turns a response into text for the user.
func renderResponse(resp protocol.Response) string {
	if !resp.OK {
		return fmt.Sprintf("! error %d: %s", resp.Code, strings.ReplaceAll(strings.ToLower(resp.Message), "_", " "))
	}
	switch {
	case strings.HasPrefix(resp.Data, "{"):
		if text, ok := renderRoom(resp); ok {
			return text
		}
		if text, ok := renderCombat(resp); ok {
			return text
		}
	case strings.HasPrefix(resp.Data, "["):
		var list []string
		if resp.JSON(&list) == nil {
			if len(list) == 0 {
				return "You carry nothing."
			}
			return "You carry: " + strings.Join(list, ", ")
		}
	case resp.Data == "":
		return "OK"
	}
	return resp.Data
}

func renderRoom(resp protocol.Response) (string, bool) {
	var look struct {
		Room struct {
			ID, Name, Description string
			Exits                 map[string]string
		}
		Players, Items, NPCs []string
	}
	if resp.JSON(&look) != nil || look.Room.ID == "" {
		return "", false
	}
	exits := make([]string, 0, len(look.Room.Exits))
	for dir, to := range look.Room.Exits {
		exits = append(exits, dir+" -> "+to)
	}
	sort.Strings(exits)
	var b strings.Builder
	fmt.Fprintf(&b, "== %s (%s) ==\n%s\n", look.Room.Name, look.Room.ID, look.Room.Description)
	fmt.Fprintf(&b, "Exits:   %s\n", orNone(exits))
	fmt.Fprintf(&b, "Players: %s\n", orNone(look.Players))
	fmt.Fprintf(&b, "Items:   %s\n", orNone(look.Items))
	fmt.Fprintf(&b, "NPCs:    %s", orNone(look.NPCs))
	return b.String(), true
}

func orNone(list []string) string {
	if len(list) == 0 {
		return "-"
	}
	return strings.Join(list, ", ")
}
