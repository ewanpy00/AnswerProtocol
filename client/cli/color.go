package main

import (
	"os"
	"strings"

	"github.com/ewanpy00/AnswerProtocol/client/protocol"
)

// ANSI styles. Colour is a light touch: it marks what kind of line it is
// (chat, combat, quest, error) and leaves the text itself plain.
const (
	reset   = "\x1b[0m"
	bold    = "\x1b[1m"
	dim     = "\x1b[2m"
	red     = "\x1b[31m"
	green   = "\x1b[32m"
	yellow  = "\x1b[33m"
	magenta = "\x1b[35m"
	cyan    = "\x1b[36m"
)

// painter adds colour to rendered lines. It is off when the output is not a
// terminal or when NO_COLOR is set (https://no-color.org), so pipes, logs and
// tests get plain text.
type painter struct{ on bool }

func newPainter(tty bool) painter {
	_, noColor := os.LookupEnv("NO_COLOR")
	return painter{on: tty && !noColor}
}

func (p painter) paint(style, text string) string {
	if !p.on || text == "" {
		return text
	}
	return style + text + reset
}

// event colours a line made by renderEvent.
func (p painter) event(ev protocol.Event, text string) string {
	if !p.on {
		return text
	}
	switch {
	case ev.Type == "CHAT":
		return p.chat(text)
	case ev.Category == "ROOM" && ev.Type == "COMBAT":
		switch kind, _, _ := strings.Cut(ev.Data, " "); kind {
		case "DEATH":
			return p.paint(bold+red, text)
		case "VICTORY":
			return p.paint(bold+green, text)
		}
		return p.paint(yellow, text)
	case ev.Category == "COMBAT":
		switch ev.Type {
		case "DIED":
			return p.paint(bold+red, text)
		case "DEFEATED":
			return p.paint(bold+green, text)
		}
		return p.paint(yellow, text)
	case ev.Category == "QUEST":
		if ev.Type == "COMPLETE" {
			return p.paint(bold+green, text)
		}
		return p.paint(magenta, text)
	case ev.Category == "GROUP" && ev.Type == "INVITE":
		return p.paint(bold+magenta, text)
	case strings.HasPrefix(text, "* "):
		return p.paint(dim, text)
	}
	return text
}

// chat colours the "[scope] name:" part of a chat line and leaves the message
// as the player wrote it.
func (p painter) chat(text string) string {
	head, message, ok := strings.Cut(text, ": ")
	if !ok {
		return text
	}
	scope, name, ok := strings.Cut(head, " ")
	if !ok {
		return text
	}
	color := cyan
	switch scope {
	case "[room]":
		color = green
	case "[group]":
		color = magenta
	}
	return p.paint(color, scope) + " " + p.paint(bold, name+":") + " " + message
}

// response colours a line made by renderResponse.
func (p painter) response(resp protocol.Response, text string) string {
	if !p.on {
		return text
	}
	if !resp.OK {
		return p.paint(red, text)
	}
	// The room view: highlight its title line.
	if strings.HasPrefix(text, "== ") {
		title, rest, found := strings.Cut(text, "\n")
		if !found {
			return p.paint(bold+cyan, title)
		}
		return p.paint(bold+cyan, title) + "\n" + rest
	}
	// The outcome of a fight.
	switch {
	case strings.Contains(resp.Data, `"status":"victory"`):
		return p.paint(bold+green, text)
	case strings.Contains(resp.Data, `"status":"defeated"`):
		return p.paint(bold+red, text)
	case strings.Contains(resp.Data, `"status":"completed"`):
		return p.paint(bold+green, text)
	}
	return text
}
