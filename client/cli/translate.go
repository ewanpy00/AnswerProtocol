package main

import "strings"

// action is what to do with one line typed by the user.
type action int

const (
	actSend  action = iota // send Command to the server
	actHelp                // show the help text
	actSkip                // empty input
	actError               // Message explains what is wrong
)

type translation struct {
	Action  action
	Command string
	Message string
}

var directions = map[string]string{
	"n": "north", "north": "north",
	"s": "south", "south": "south",
	"e": "east", "east": "east",
	"w": "west", "west": "west",
	"u": "up", "up": "up",
	"d": "down", "down": "down",
}

// aliases maps a friendly word to the RFC command it starts. The rest of the
// line is passed on unchanged.
var aliases = map[string]string{
	"l":       "LOOK",
	"look":    "LOOK",
	"i":       "INVENTORY",
	"inv":     "INVENTORY",
	"say":     "CHAT ROOM",
	"shout":   "CHAT GLOBAL",
	"global":  "CHAT GLOBAL",
	"party":   "CHAT GROUP",
	"get":     "TAKE",
	"take":    "TAKE",
	"drop":    "DROP",
	"talk":    "TALK",
	"attack":  "ATTACK",
	"kill":    "ATTACK",
	"defend":  "DEFEND",
	"block":   "DEFEND",
	"flee":    "FLEE",
	"run":     "FLEE",
	"use":     "USE",
	"drink":   "USE",
	"hp":      "STATUS",
	"ask":     "QUEST",
	"journal": "QUESTS",
	"invite":  "GROUP INVITE",
	"join":    "GROUP JOIN",
	"leave":   "GROUP LEAVE",
	"exit":    "QUIT",
}

// translate turns what the user typed into an RFC command. Anything it does not
// recognise is sent as typed, so raw RFC commands work too.
func translate(line string) translation {
	line = strings.TrimSpace(line)
	if line == "" {
		return translation{Action: actSkip}
	}
	word, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	lower := strings.ToLower(word)

	switch lower {
	case "help", "?":
		return translation{Action: actHelp}
	case "go", "move":
		if dir, ok := directions[strings.ToLower(rest)]; ok {
			return translation{Action: actSend, Command: "MOVE " + dir}
		}
		return translation{Action: actError, Message: "usage: go <north|south|east|west|up|down>"}
	}
	if dir, ok := directions[lower]; ok && rest == "" {
		return translation{Action: actSend, Command: "MOVE " + dir}
	}
	if cmd, ok := aliases[lower]; ok {
		return translation{Action: actSend, Command: strings.TrimSpace(cmd + " " + rest)}
	}
	return translation{Action: actSend, Command: line}
}

const helpText = `Movement:  n s e w u d   or   go <direction>
Look:      look (l)            Inventory: inv (i)
Items:     take <item>         drop <item>
People:    talk <npc>          who
Chat:      say <text> (room)   shout <text> (global)   party <text> (group)
Groups:    group create        invite <player>   join <leader>   leave
Combat:    attack <npc>   defend (block)   flee (run)   status (hp)
Recovery:  rest (in the safe room)   use <item> (drink)
Quests:    quest <npc> (ask): accept or hand in   quests (journal)
Other:     quit
Anything else is sent to the server as a raw RFC 42TAP command.`
