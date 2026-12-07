// Command gui is the graphical TAP client. Its toolkit is the web browser: this
// program serves a page on the local machine and relays between that page and
// the TAP server, so it needs nothing beyond the Go standard library.
package main

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "localhost:4242", "TAP server address shown in the login form")
	listen := flag.String("listen", "127.0.0.1:0", "local address of the user interface")
	noOpen := flag.Bool("no-open", false, "print the URL instead of opening a browser")
	flag.Parse()

	if err := run(*addr, *listen, !*noOpen); err != nil {
		fmt.Fprintln(os.Stderr, "gui:", err)
		os.Exit(1)
	}
}

func run(server, listen string, open bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", listen)
	if err != nil {
		return err
	}
	// Only this page may drive the connection: the URL carries a secret.
	b := newBridge(rand.Text(), listener.Addr().String(), server)
	defer b.disconnect()
	url := fmt.Sprintf("http://%s/#%s", listener.Addr(), b.token)
	fmt.Println("TAP GUI:", url, "(Ctrl-C to stop)")
	if open {
		openBrowser(url)
	}

	srv := &http.Server{Handler: b.handler(), ReadHeaderTimeout: 5 * time.Second}
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	if err := srv.Serve(listener); ctx.Err() == nil {
		return err
	}
	return nil
}

// openBrowser is best effort: the URL has been printed in any case.
func openBrowser(url string) {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	cmd := exec.Command(name, args...) //nolint:gosec // Fixed program, our own URL.
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}
