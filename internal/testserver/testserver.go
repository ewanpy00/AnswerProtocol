// Package testserver starts a real server on a random port for tests.
package testserver

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/demoworld"
	"github.com/ewanpy00/AnswerProtocol/server/dispatch"
	"github.com/ewanpy00/AnswerProtocol/server/events"
	"github.com/ewanpy00/AnswerProtocol/server/logging"
	"github.com/ewanpy00/AnswerProtocol/server/netio"
	"github.com/ewanpy00/AnswerProtocol/server/session"
	"github.com/ewanpy00/AnswerProtocol/server/world"
)

// Config tunes the server. The zero value means no limits.
type Config struct {
	Router dispatch.Options
	// ConnLimiter, if set, limits connections per IP.
	ConnLimiter *netio.ConnLimiter
	// World is the world to play in; the demo world if nil.
	World *world.World
}

// Server is a running test server.
type Server struct {
	Addr    string
	Players *session.Registry
	Hub     *events.Hub
	Stop    func()
}

// Start runs a server with the demo world until the test ends or Stop is
// called.
func Start(t *testing.T, cfg Config) *Server {
	t.Helper()
	log := logging.New(io.Discard, io.Discard, logging.DefaultBuffer)
	players, hub := session.NewRegistry(), events.NewHub()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	w := cfg.World
	if w == nil {
		w = demoworld.New()
	}
	router := dispatch.NewRouter(log, players, hub, w, cfg.Router)
	server := netio.NewServer(router.Accept, func(err error) { t.Log(err) })
	if cfg.ConnLimiter != nil {
		server.Admit = cfg.ConnLimiter.Admit
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, listener) }()

	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("server did not stop")
		}
		log.Close()
	})
	t.Cleanup(stop)
	return &Server{Addr: listener.Addr().String(), Players: players, Hub: hub, Stop: stop}
}
