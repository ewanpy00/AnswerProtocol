package dispatch

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/combat"
	"github.com/ewanpy00/AnswerProtocol/server/events"
	"github.com/ewanpy00/AnswerProtocol/server/game"
	"github.com/ewanpy00/AnswerProtocol/server/logging"
	"github.com/ewanpy00/AnswerProtocol/server/netio"
	"github.com/ewanpy00/AnswerProtocol/server/quest"
	"github.com/ewanpy00/AnswerProtocol/server/session"
	"github.com/ewanpy00/AnswerProtocol/server/world"
)

const (
	greeting = "OK hello proto=1"

	// abuseThreshold is the number of rate-limit violations within
	// abuseWindow after which a client is disconnected. Command and chat
	// violations count together, and an accepted command does not reset the
	// count, so a flood that stays just above a limit is still caught.
	abuseThreshold = 100
	abuseWindow    = 10 * time.Second
	// limitedLogInterval keeps a flood from flooding the log as well.
	limitedLogInterval = time.Second
)

// Default limits, see docs/protocol-decisions.md (P10).
var (
	DefaultCommandLimit = netio.Limit{Rate: 10, Burst: 20}
	DefaultChatLimit    = netio.Limit{Rate: 1, Burst: 5}
)

// Options configures a Router. The zero value means no rate limits.
type Options struct {
	Commands netio.Limit
	Chat     netio.Limit
	// Now is the clock; time.Now if nil.
	Now func() time.Time
	// Roll returns a number in [0,n) for combat; random if nil.
	Roll func(n int) int
	// Combat overrides the engine built from the world and Roll, for tests.
	Combat *combat.Engine
}

// handlerFunc executes a command and returns the data of the OK response.
type handlerFunc func(c *connection, args string) (string, error)

type route struct {
	handle handlerFunc
	// public commands are allowed before CONNECT.
	public bool
}

// Router executes the commands of all connections.
type Router struct {
	log     *logging.Logger
	players *session.Registry
	hub     *events.Hub
	world   *world.World
	combat  *combat.Engine
	quests  *quest.System
	opts    Options
	routes  map[string]route

	// mu makes commands and disconnects run one at a time, so game rules never
	// see a half-applied change. Nothing under it blocks: sends and log
	// records are only queued.
	mu sync.Mutex
	// victory is the enemy that fell during the current command, if any.
	victory *combat.Event
}

// NewRouter returns a router with every command registered.
func NewRouter(log *logging.Logger, players *session.Registry, hub *events.Hub, w *world.World, opts Options) *Router {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Combat == nil {
		opts.Combat = combat.New(w, combat.Options{Roll: opts.Roll})
	}
	r := &Router{
		log: log, players: players, hub: hub, world: w, opts: opts,
		combat: opts.Combat, quests: quest.New(w),
	}
	r.routes = map[string]route{
		"CONNECT":   {handle: handleConnect, public: true},
		"QUIT":      {handle: handleQuit, public: true},
		"LOOK":      {handle: handleLook},
		"MOVE":      {handle: handleMove},
		"CHAT":      {handle: handleChat},
		"WHO":       {handle: handleWho},
		"GROUP":     {handle: handleGroup},
		"TAKE":      {handle: handleTake},
		"DROP":      {handle: handleDrop},
		"INVENTORY": {handle: handleInventory},
		"TALK":      {handle: handleTalk},
		"ATTACK":    {handle: handleAttack},
		"DEFEND":    {handle: handleDefend},
		"FLEE":      {handle: handleFlee},
		"REST":      {handle: handleRest},
		"USE":       {handle: handleUse},
		"STATUS":    {handle: handleStatus},
		"QUEST":     {handle: handleQuest},
		"QUESTS":    {handle: handleQuests},
	}
	r.combat.Listen(r.onCombat)
	return r
}

// connection is the netio.Conn of one client.
type connection struct {
	router  *Router
	client  *netio.Client
	session *session.Session
	opened  time.Time

	joined bool // present in the hub
	left   bool

	commandBucket *netio.TokenBucket
	chatBucket    *netio.TokenBucket
	violations    int       // within the current abuse window
	windowStart   time.Time // start of the current abuse window
	abusive       bool
	lastLimitedAt time.Time

	// after holds work to do once the response to the current command has been
	// queued, so that a client reads its response before related events.
	after []func()
}

// Accept greets a new client. It is a netio.Handler.
func (r *Router) Accept(client *netio.Client) netio.Conn {
	c := &connection{
		router:        r,
		client:        client,
		session:       session.New(r.players),
		opened:        r.opts.Now(),
		commandBucket: netio.NewTokenBucket(r.opts.Commands, r.opts.Now),
		chatBucket:    netio.NewTokenBucket(r.opts.Chat, r.opts.Now),
	}
	r.log.Info("client_connected", "conn", client.ID(), "addr", client.RemoteAddr())
	c.send(greeting)
	return c
}

// Line implements netio.Conn. Every line gets exactly one response.
func (c *connection) Line(line string, lineErr error) {
	c.router.mu.Lock()
	defer c.router.mu.Unlock()
	c.after = nil
	if !c.commandBucket.Allow() {
		c.router.log.Info("command_refused", c.fields("line", line, "response", ErrRateLimited.Line())...)
		c.rejectFlood()
		return
	}

	if lineErr != nil {
		c.router.log.Warn("invalid_input", c.fields("reason", lineErr.Error())...)
		c.send(ErrBadSyntax.Line())
		return
	}

	data, err := c.execute(line)
	if err != nil {
		pe, expected := toProtocolError(err)
		if !expected {
			c.router.log.Error("handler_failed", c.fields("line", line, "error", err.Error())...)
		}
		c.send(pe.Line())
		c.closeIfAbusive()
		return
	}
	c.send(strings.TrimSuffix("OK "+data, " "))
	for _, f := range c.after {
		f()
	}

	// The connection closes once the response is queued.
	if c.session.State() == session.Terminated {
		c.client.Close("quit")
	}
}

func (c *connection) execute(line string) (string, error) {
	cmd, err := Parse(line)
	if err != nil {
		c.router.log.Warn("malformed_command", c.fields("line", line)...)
		return "", err
	}
	c.router.log.Info("command", c.fields("command", cmd.Name, "args", cmd.Args)...)

	rt, known := c.router.routes[cmd.Name]
	switch {
	case !known:
		return "", ErrUnknownCommand
	case !rt.public && c.session.State() != session.Authenticated:
		return "", ErrNotAuthenticated
	}
	return rt.handle(c, cmd.Args)
}

// rejectFlood answers a line that exceeds the command rate limit. The line is
// not parsed or logged individually.
func (c *connection) rejectFlood() {
	c.client.Send(ErrRateLimited.Line())
	c.noteViolation("commands")
	c.closeIfAbusive()
}

// limitChat is called by the chat handler; it returns the error to report.
func (c *connection) limitChat() error {
	if c.chatBucket.Allow() {
		return nil
	}
	c.noteViolation("chat")
	return ErrRateLimited
}

func (c *connection) noteViolation(kind string) {
	now := c.router.opts.Now()
	if c.windowStart.IsZero() || now.Sub(c.windowStart) >= abuseWindow {
		c.windowStart, c.violations = now, 0
	}
	c.violations++
	if c.lastLimitedAt.IsZero() || now.Sub(c.lastLimitedAt) >= limitedLogInterval {
		c.lastLimitedAt = now
		c.router.log.Warn("rate_limited", c.fields("limit", kind, "violations", c.violations)...)
	}
	if c.violations >= abuseThreshold {
		c.abusive = true
	}
}

func (c *connection) closeIfAbusive() {
	if c.abusive {
		c.router.log.Warn("abuse_detected", c.fields("kind", "flooding", "action", "disconnect", "violations", c.violations)...)
		c.client.Close("abuse")
	}
}

// leave removes the player's state: game state and items first, and last the
// hub, which forgets the player before it sends the leave events. The caller
// holds the router lock, so nobody can take over the name halfway.
func (c *connection) leave() {
	if c.left {
		return
	}
	c.left = true
	c.session.Terminate()
	if !c.joined {
		return
	}
	name := c.session.Name()
	room, _ := c.router.hub.Room(name)
	c.router.combat.Remove(name)
	c.router.quests.Remove(name)
	for _, id := range c.router.world.RemovePlayer(name, room) {
		c.router.log.Info("item_dropped", "player", name, "item", id, "room", room, "cause", "disconnect")
	}
	c.router.hub.Leave(name)
}

// Closed implements netio.Conn.
func (c *connection) Closed() {
	c.router.mu.Lock()
	defer c.router.mu.Unlock()
	c.leave()
	c.router.log.Info("client_disconnected", c.fields(
		"addr", c.client.RemoteAddr(),
		"reason", c.client.CloseReason(),
		"duration_ms", c.router.opts.Now().Sub(c.opened).Milliseconds(),
	)...)
	if c.client.CloseReason() == netio.ReasonQueueFull {
		c.router.log.Warn("slow_client_dropped", c.fields()...)
	}
}

func (c *connection) send(line string) {
	if !c.client.Send(line) {
		c.router.log.Warn("response_not_sent", c.fields("line", line)...)
		return
	}
	if strings.HasPrefix(line, "ERR ") {
		c.router.log.Warn("response", c.fields("line", line)...)
		return
	}
	c.router.log.Info("response", c.fields("line", line)...)
}

// fields prefixes log arguments with the identity of the connection.
func (c *connection) fields(args ...any) []any {
	return append([]any{"conn", c.client.ID(), "player", c.session.Name()}, args...)
}

// currentRoom returns the room of the player and its snapshot.
func (c *connection) currentRoom() (string, game.RoomView, error) {
	id, ok := c.router.hub.Room(c.session.Name())
	if !ok {
		return "", game.RoomView{}, ErrPlayerNotFound
	}
	view, ok := c.router.world.Room(id)
	if !ok {
		return "", game.RoomView{}, fmt.Errorf("player %q is in unknown room %q", c.session.Name(), id)
	}
	return id, view, nil
}
