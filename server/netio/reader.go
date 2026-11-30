package netio

import (
	"bufio"
	"errors"
	"io"
	"unicode"
	"unicode/utf8"
)

// MaxLineLength is the longest accepted line in bytes, including the '\n'.
const MaxLineLength = 1024

// Errors reported for a line that cannot be processed. The connection stays
// usable after any of them.
var (
	ErrLineTooLong = errors.New("line too long")
	ErrInvalidUTF8 = errors.New("invalid UTF-8")
	ErrControlChar = errors.New("control character in line")
)

// LineReader splits a byte stream into protocol lines. It copes with lines
// split over several packets and with several lines in one packet.
type LineReader struct {
	r          *bufio.Reader
	discarding bool
}

// NewLineReader returns a reader of lines from r.
func NewLineReader(r io.Reader) *LineReader {
	return &LineReader{r: bufio.NewReaderSize(r, MaxLineLength)}
}

// ReadLine returns the next line without its terminator. A trailing '\r' is
// removed as well, for telnet compatibility. An unterminated line at the end of
// the stream is discarded.
func (lr *LineReader) ReadLine() (string, error) {
	for {
		chunk, err := lr.r.ReadSlice('\n')
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			if lr.discarding {
				continue
			}
			// Report at once: the end of the line may never arrive.
			lr.discarding = true
			return "", ErrLineTooLong
		case err != nil:
			return "", err
		case lr.discarding:
			// This is the tail of an oversized line.
			lr.discarding = false
			continue
		}
		return validate(chunk[:len(chunk)-1])
	}
}

func validate(line []byte) (string, error) {
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	if !utf8.Valid(line) {
		return "", ErrInvalidUTF8
	}
	s := string(line)
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", ErrControlChar
		}
	}
	return s, nil
}

// IsLineError reports whether err concerns a single line rather than the
// connection.
func IsLineError(err error) bool {
	return errors.Is(err, ErrLineTooLong) ||
		errors.Is(err, ErrInvalidUTF8) ||
		errors.Is(err, ErrControlChar)
}
