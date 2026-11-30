package netio

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

type result struct {
	line string
	err  error
}

func readAll(t *testing.T, r io.Reader) []result {
	t.Helper()
	lr := NewLineReader(r)
	var got []result
	for {
		line, err := lr.ReadLine()
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil && !IsLineError(err) {
			t.Fatalf("unexpected error: %v", err)
		}
		got = append(got, result{line, err})
	}
}

func TestReadLine(t *testing.T) {
	longest := strings.Repeat("a", MaxLineLength-1)
	tests := []struct {
		name  string
		input string
		want  []result
	}{
		{"coalesced", "LOOK\nWHO\n", []result{{line: "LOOK"}, {line: "WHO"}}},
		{"crlf", "LOOK\r\n", []result{{line: "LOOK"}}},
		{"unterminated tail", "LOOK\nWH", []result{{line: "LOOK"}}},
		{"unicode", "CONNECT Алиса\n", []result{{line: "CONNECT Алиса"}}},
		{"longest line", longest + "\n", []result{{line: longest}}},
		{"too long", longest + "a\nWHO\n", []result{{err: ErrLineTooLong}, {line: "WHO"}}},
		{"far too long", strings.Repeat("a", 5000) + "\nWHO\n", []result{{err: ErrLineTooLong}, {line: "WHO"}}},
		{"bad utf8", "\xff\xfe\nWHO\n", []result{{err: ErrInvalidUTF8}, {line: "WHO"}}},
		{"escape sequence", "CHAT ROOM \x1b[2J\n", []result{{err: ErrControlChar}}},
	}
	for _, tt := range tests {
		// Whole input at once, then one byte per read (fragmentation).
		readers := map[string]io.Reader{
			"whole":      strings.NewReader(tt.input),
			"fragmented": iotest.OneByteReader(strings.NewReader(tt.input)),
		}
		for mode, r := range readers {
			t.Run(tt.name+"/"+mode, func(t *testing.T) {
				got := readAll(t, r)
				if len(got) != len(tt.want) {
					t.Fatalf("got %d results %v, want %d", len(got), got, len(tt.want))
				}
				for i, w := range tt.want {
					if got[i].line != w.line || !errors.Is(got[i].err, w.err) {
						t.Errorf("result %d = %q, %v; want %q, %v", i, got[i].line, got[i].err, w.line, w.err)
					}
				}
			})
		}
	}
}
