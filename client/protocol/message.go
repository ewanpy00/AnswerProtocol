package protocol

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Response is the server's answer to one command: "OK [data]" or
// "ERR <code> <message>".
type Response struct {
	OK bool
	// Data is everything after "OK", for example `room=loc.bakery` or a JSON
	// document. Empty for a bare "OK".
	Data string
	// Code and Message are set for an error.
	Code    int
	Message string
}

// ServerError is the error form of a failed Response.
type ServerError struct {
	Code    int
	Message string
}

// Error implements error.
func (e *ServerError) Error() string { return fmt.Sprintf("%d %s", e.Code, e.Message) }

// Err returns nil for a successful response and a *ServerError otherwise.
func (r Response) Err() error {
	if r.OK {
		return nil
	}
	return &ServerError{Code: r.Code, Message: r.Message}
}

// JSON decodes the data of the response into v.
func (r Response) JSON(v any) error {
	return json.Unmarshal([]byte(r.Data), v)
}

// Event is an asynchronous server message: "EVT <category> <type> <data>".
//
//	EVT ROOM PRESENCE ENTER alice  -> ROOM, PRESENCE, "ENTER alice"
//	EVT GLOBAL CHAT alice hi all   -> GLOBAL, CHAT, "alice hi all"
//	EVT STATS players=3            -> STATS, "players=3", ""
//
// A line the library cannot make sense of becomes an event with the category
// UNKNOWN, so nothing the server says is lost.
type Event struct {
	Category string
	Type     string
	Data     string
	// Raw is the complete line.
	Raw string
}

// ParseResponse parses an OK or ERR line.
func ParseResponse(line string) (Response, bool) {
	word, rest, _ := strings.Cut(line, " ")
	switch word {
	case "OK":
		return Response{OK: true, Data: rest}, true
	case "ERR":
		codeText, message, _ := strings.Cut(rest, " ")
		code, err := strconv.Atoi(codeText)
		if err != nil {
			// Not an RFC error line; keep the text rather than drop it.
			return Response{Message: rest}, true
		}
		return Response{Code: code, Message: message}, true
	}
	return Response{}, false
}

// ParseEvent parses an EVT line.
func ParseEvent(line string) (Event, bool) {
	rest, ok := strings.CutPrefix(line, "EVT ")
	if !ok {
		return Event{}, false
	}
	category, rest, _ := strings.Cut(rest, " ")
	typ, data, _ := strings.Cut(rest, " ")
	return Event{Category: category, Type: typ, Data: data, Raw: line}, true
}
