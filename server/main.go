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

	"github.com/ewanpy00/AnswerProtocol/server/dispatch"
	"github.com/ewanpy00/AnswerProtocol/server/logging"
	"github.com/ewanpy00/AnswerProtocol/server/netio"
	"github.com/ewanpy00/AnswerProtocol/server/session"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", ":4242", "TCP address to listen on")
	worldPath := flag.String("world", "world/world.yaml", "path to the world data file")
	logFile := flag.String("log-file", "", "also append all log records to this file")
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	log.Info("server_started", "addr", listener.Addr().String())
	log.Warn("world_not_loaded", "path", *worldPath, "reason", "world loader not implemented yet")

	router := dispatch.NewRouter(log, session.NewRegistry())
	server := netio.NewServer(router.Accept, func(err error) {
		log.Error("accept_failed", "error", err.Error())
	})
	err = server.Serve(ctx, listener)
	log.Info("server_stopped")
	return err
}
