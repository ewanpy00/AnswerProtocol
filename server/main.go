// Command server runs the TAP game server.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/combat"
	"github.com/ewanpy00/AnswerProtocol/server/demoworld"
	"github.com/ewanpy00/AnswerProtocol/server/dispatch"
	"github.com/ewanpy00/AnswerProtocol/server/events"
	"github.com/ewanpy00/AnswerProtocol/server/game"
	"github.com/ewanpy00/AnswerProtocol/server/logging"
	"github.com/ewanpy00/AnswerProtocol/server/netio"
	"github.com/ewanpy00/AnswerProtocol/server/session"
	"github.com/ewanpy00/AnswerProtocol/server/world"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", ":4242", "TCP address to listen on")
	worldPath := flag.String("world", "world/world.yaml", `world to load: a YAML file, or "demo" for the small built-in test world`)
	logFile := flag.String("log-file", "", "also append all log records to this file")
	connsPerMin := flag.Int("conns-per-min", 30, "new connections allowed per IP per minute")
	noLimits := flag.Bool("no-limits", false, "disable all rate limits (for load tests)")
	flag.Parse()

	var out, errOut io.Writer = os.Stdout, os.Stderr
	if *logFile != "" {
		f, err := os.OpenFile(*logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("open log file: %w", err)
		}
		defer func() { _ = f.Close() }()
		out, errOut = io.MultiWriter(out, f), io.MultiWriter(errOut, f)
	}
	log := logging.New(out, errOut, logging.DefaultBuffer)
	defer log.Close()

	gameWorld, err := loadWorld(*worldPath, log)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	log.Info("server_started", "addr", listener.Addr().String(), "world", *worldPath, "limits", !*noLimits)

	opts := dispatch.Options{}
	if !*noLimits {
		opts.Commands, opts.Chat = dispatch.DefaultCommandLimit, dispatch.DefaultChatLimit
	}
	if w, ok := gameWorld.(combat.World); ok {
		opts.Combat = combat.New(w, combat.Options{})
	}
	router := dispatch.NewRouter(log, session.NewRegistry(), events.NewHub(), gameWorld, opts)
	server := netio.NewServer(router.Accept, func(err error) {
		log.Error("accept_failed", "error", err.Error())
	})
	if !*noLimits && *connsPerMin > 0 {
		server.Admit = netio.NewConnLimiter(*connsPerMin, time.Minute, time.Now).Admit
		server.OnReject = func(a net.Addr) {
			log.Warn("abuse_detected", "kind", "rapid_connections", "addr", a.String(), "action", "refused")
		}
	}
	err = server.Serve(ctx, listener)
	log.Info("server_stopped")
	return err
}

// loadWorld returns the world to play in: the YAML file at path, or the
// built-in demo world. A world file that fails validation stops the server.
func loadWorld(path string, log *logging.Logger) (game.World, error) {
	if path == "demo" {
		return demoworld.New(), nil
	}
	w, err := world.Load(path)
	if err != nil {
		return nil, err
	}
	s := w.Summary()
	log.Info("world_loaded", "path", path, "name", w.Name(), "rooms", s.Rooms,
		"item_types", s.ItemTypes, "items", s.Items, "npcs", s.NPCs, "quests", s.Quests)
	if err := w.CheckRequirements(); err != nil {
		log.Warn("world_below_requirements", "path", path, "error", err.Error())
	}
	return w, nil
}
