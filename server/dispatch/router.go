package dispatch

import (
	"strings"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/logging"
	"github.com/ewanpy00/AnswerProtocol/server/netio"
	"github.com/ewanpy00/AnswerProtocol/server/session"
)

const greeting = "OK hello proto=1"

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
	routes  map[string]route
}

// NewRouter returns a router with every command registered.
func NewRouter(log *logging.Logger, players *session.Registry) *Router {
	r := &Router{log: log, players: players}
	r.routes = map[string]route{
		"CONNECT": {handle: handleConnect, public: true},
		"QUIT":    {handle: handleQuit, public: true},
	}
	// Known commands whose handlers belong to later phases.
	for _, name := range []string{
		"LOOK", "MOVE", "CHAT", "WHO", "GROUP", "TAKE", "DROP",
		"INVENTORY", "TALK", "ATTACK", "STATUS", "QUEST", "QUESTS",
	} {
		r.routes[name] = route{handle: handleNotImplemented}
	}
	return r
}

// connection is the netio.Conn of one client.
type connection struct {
	router  *Router
	client  *netio.Client
	session *session.Session
	opened  time.Time
}

// Accept greets a new client. It is a netio.Handler.
func (r *Router) Accept(client *netio.Client) netio.Conn {
	c := &connection{
		router:  r,
		client:  client,
		session: session.New(r.players),
		opened:  time.Now(),
	}
	r.log.Info("client_connected", "conn", client.ID(), "addr", client.RemoteAddr())
	c.send(greeting)
	return c
}

// Line implements netio.Conn. Every line gets exactly one response.
func (c *connection) Line(line string, lineErr error) {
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
		return
	}
	c.send(strings.TrimSuffix("OK "+data, " "))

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

// Closed implements netio.Conn.
func (c *connection) Closed() {
	// Player state is removed first; leave events must come after this.
	c.session.Terminate()
	c.router.log.Info("client_disconnected", c.fields(
		"addr", c.client.RemoteAddr(),
		"reason", c.client.CloseReason(),
		"duration_ms", time.Since(c.opened).Milliseconds(),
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
