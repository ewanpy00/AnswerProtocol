package dispatch

import (
	"errors"
	"fmt"

	"github.com/ewanpy00/AnswerProtocol/server/session"
)

// ProtocolError is an error that is reported to the client as an ERR line.
type ProtocolError struct {
	Code    int
	Message string
}

// Error implements error.
func (e *ProtocolError) Error() string { return fmt.Sprintf("%d %s", e.Code, e.Message) }

// Line returns the wire form of the error.
func (e *ProtocolError) Line() string { return "ERR " + e.Error() }

// Errors of RFC 42TAP and the extensions listed in docs/protocol-decisions.md.
var (
	ErrNameInUse = &ProtocolError{201, "NAME_IN_USE"}

	ErrInvalidName          = &ProtocolError{202, "INVALID_NAME"}
	ErrUnknownCommand       = &ProtocolError{400, "UNKNOWN_COMMAND"}
	ErrBadSyntax            = &ProtocolError{400, "BAD_SYNTAX"}
	ErrNotAuthenticated     = &ProtocolError{403, "NOT_AUTHENTICATED"}
	ErrAlreadyAuthenticated = &ProtocolError{403, "ALREADY_AUTHENTICATED"}
	ErrInternal             = &ProtocolError{500, "INTERNAL_ERROR"}
	// ErrNotImplemented is temporary, until every RFC command has a handler.
	ErrNotImplemented = &ProtocolError{501, "NOT_IMPLEMENTED"}
)

// toProtocolError maps any error to the one sent to the client. The second
// result is false for unexpected errors, which should be logged.
func toProtocolError(err error) (*ProtocolError, bool) {
	var pe *ProtocolError
	switch {
	case errors.As(err, &pe):
		return pe, true
	case errors.Is(err, session.ErrNameInUse):
		return ErrNameInUse, true
	case errors.Is(err, session.ErrInvalidName):
		return ErrInvalidName, true
	case errors.Is(err, session.ErrAlreadyAuthenticated):
		return ErrAlreadyAuthenticated, true
	}
	return ErrInternal, false
}
