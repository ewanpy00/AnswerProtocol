package dispatch

import (
	"errors"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/server/session"
)

func TestParse(t *testing.T) {
	tests := []struct {
		line string
		want Command
		err  error
	}{
		{line: "look", want: Command{Name: "LOOK"}},
		{line: "  QuIt  ", want: Command{Name: "QUIT"}},
		{line: "take Healing  Potion", want: Command{Name: "TAKE", Args: "Healing  Potion"}},
		{line: "CHAT ROOM Hello there", want: Command{Name: "CHAT", Args: "ROOM Hello there"}},
		{line: "", err: ErrBadSyntax},
		{line: "   ", err: ErrBadSyntax},
		{line: "L00K", err: ErrUnknownCommand},
		{line: "queſt", err: ErrUnknownCommand},
	}
	for _, tt := range tests {
		got, err := Parse(tt.line)
		if got != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("Parse(%q) = %+v, %v; want %+v, %v", tt.line, got, err, tt.want, tt.err)
		}
	}
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		err      error
		line     string
		expected bool
	}{
		{session.ErrNameInUse, "ERR 201 NAME_IN_USE", true},
		{session.ErrInvalidName, "ERR 202 INVALID_NAME", true},
		{session.ErrAlreadyAuthenticated, "ERR 403 ALREADY_AUTHENTICATED", true},
		{ErrBadSyntax, "ERR 400 BAD_SYNTAX", true},
		{errors.New("boom"), "ERR 500 INTERNAL_ERROR", false},
	}
	for _, tt := range tests {
		pe, expected := toProtocolError(tt.err)
		if pe.Line() != tt.line || expected != tt.expected {
			t.Errorf("toProtocolError(%v) = %q, %v", tt.err, pe.Line(), expected)
		}
	}
}
