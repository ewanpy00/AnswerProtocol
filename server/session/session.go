package session

import "errors"

// State is the position of a connection in the protocol state machine. A
// connection that does not exist yet is DISCONNECTED and has no Session.
type State int

// States of RFC 42TAP section 2.2.
const (
	Connected State = iota
	Authenticated
	Terminated
)

// Errors returned by Authenticate.
var (
	ErrInvalidName          = errors.New("invalid username")
	ErrNameInUse            = errors.New("username already taken")
	ErrAlreadyAuthenticated = errors.New("already authenticated")
	ErrTerminated           = errors.New("session terminated")
)

// Session is the protocol state of one connection. It must be used from a
// single goroutine.
type Session struct {
	registry *Registry
	state    State
	name     string
}

// New returns a session in the Connected state.
func New(r *Registry) *Session {
	return &Session{registry: r, state: Connected}
}

// State returns the current state.
func (s *Session) State() State { return s.state }

// Name returns the player name, empty before authentication. It is kept after
// termination, for logging.
func (s *Session) Name() string { return s.name }

// Authenticate reserves name for this session.
func (s *Session) Authenticate(name string) error {
	switch {
	case s.state == Terminated:
		return ErrTerminated
	case s.state == Authenticated:
		return ErrAlreadyAuthenticated
	case !ValidName(name):
		return ErrInvalidName
	case !s.registry.claim(name, s):
		return ErrNameInUse
	}
	s.name = name
	s.state = Authenticated
	return nil
}

// Terminate removes the player's state. It is safe to call more than once. Any
// leave event must be broadcast only after it returns.
func (s *Session) Terminate() {
	if s.state == Authenticated {
		s.registry.release(s.name)
	}
	s.state = Terminated
}
