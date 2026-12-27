package dispatch

import (
	"errors"
	"fmt"

	"github.com/ewanpy00/AnswerProtocol/server/combat"
	"github.com/ewanpy00/AnswerProtocol/server/events"
	"github.com/ewanpy00/AnswerProtocol/server/game"
	"github.com/ewanpy00/AnswerProtocol/server/quest"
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
	ErrNameInUse        = &ProtocolError{201, "NAME_IN_USE"}
	ErrNoExit           = &ProtocolError{301, "NO_EXIT"}
	ErrNotInGroup       = &ProtocolError{401, "NOT_IN_GROUP"}
	ErrAlreadyInGroup   = &ProtocolError{402, "ALREADY_IN_GROUP"}
	ErrItemNotFound     = &ProtocolError{404, "ITEM_NOT_FOUND"}
	ErrNotInInventory   = &ProtocolError{404, "ITEM_NOT_IN_INVENTORY"}
	ErrNPCNotFound      = &ProtocolError{404, "NPC_NOT_FOUND"}
	ErrConnectionFailed = &ProtocolError{900, "CONNECTION_FAILED"}

	ErrNPCNotHostile = &ProtocolError{405, "NPC_NOT_HOSTILE"}
	ErrNoQuest       = &ProtocolError{406, "NO_QUEST_AVAILABLE"}

	// Extensions.
	ErrInvalidName          = &ProtocolError{202, "INVALID_NAME"}
	ErrUnknownCommand       = &ProtocolError{400, "UNKNOWN_COMMAND"}
	ErrBadSyntax            = &ProtocolError{400, "BAD_SYNTAX"}
	ErrNotAuthenticated     = &ProtocolError{403, "NOT_AUTHENTICATED"}
	ErrAlreadyAuthenticated = &ProtocolError{403, "ALREADY_AUTHENTICATED"}
	ErrNotLeader            = &ProtocolError{403, "NOT_GROUP_LEADER"}
	ErrNotInvited           = &ProtocolError{403, "NOT_INVITED"}
	ErrPlayerNotFound       = &ProtocolError{404, "PLAYER_NOT_FOUND"}
	ErrRateLimited          = &ProtocolError{429, "RATE_LIMITED"}
	ErrInternal             = &ProtocolError{500, "INTERNAL_ERROR"}
	ErrInCombat             = &ProtocolError{409, "IN_COMBAT"}
	ErrNotInCombat          = &ProtocolError{409, "NOT_IN_COMBAT"}
	ErrNotSafeRoom          = &ProtocolError{409, "NOT_SAFE_ROOM"}
	ErrNotUsable            = &ProtocolError{409, "ITEM_NOT_USABLE"}
)

var errorMap = []struct {
	from error
	to   *ProtocolError
}{
	{session.ErrNameInUse, ErrNameInUse},
	{session.ErrInvalidName, ErrInvalidName},
	{session.ErrAlreadyAuthenticated, ErrAlreadyAuthenticated},
	{events.ErrNotInGroup, ErrNotInGroup},
	{events.ErrAlreadyInGroup, ErrAlreadyInGroup},
	{events.ErrNotLeader, ErrNotLeader},
	{events.ErrNotInvited, ErrNotInvited},
	{events.ErrPlayerNotFound, ErrPlayerNotFound},
	{events.ErrSelfTarget, ErrBadSyntax},
	{events.ErrBadScope, ErrBadSyntax},
	{game.ErrItemNotFound, ErrItemNotFound},
	{game.ErrNotInInventory, ErrNotInInventory},
	{game.ErrNPCNotFound, ErrNPCNotFound},
	{game.ErrNotUsable, ErrNotUsable},
	{combat.ErrNotHostile, ErrNPCNotHostile},
	{combat.ErrInCombat, ErrInCombat},
	{combat.ErrNotInCombat, ErrNotInCombat},
	{combat.ErrNotSafe, ErrNotSafeRoom},
	{quest.ErrNoQuest, ErrNoQuest},
}

// toProtocolError maps any error to the one sent to the client. The second
// result is false for unexpected errors, which should be logged.
func toProtocolError(err error) (*ProtocolError, bool) {
	var pe *ProtocolError
	if errors.As(err, &pe) {
		return pe, true
	}
	for _, m := range errorMap {
		if errors.Is(err, m.from) {
			return m.to, true
		}
	}
	return ErrInternal, false
}
