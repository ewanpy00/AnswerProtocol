// Command cli is the command-line TAP client.
//
// It accepts friendly commands ("n", "say hello", "take healing herbs") and
// translates them to RFC 42TAP commands; anything it does not recognise is sent
// as typed, so raw protocol commands work as well. Server events are printed as
// they arrive, even while the user is typing.
//
// Owner: Ivan.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ewanpy00/AnswerProtocol/client/protocol"
)

func main() {
	addr := flag.String("addr", "localhost:4242", "TAP server address")
	name := flag.String("name", "", "player name (asked for if empty)")
	flag.Parse()

	tty := isTerminal(os.Stdout)
	if err := run(os.Stdin, os.Stdout, tty, *addr, *name); err != nil {
		fmt.Fprintln(os.Stderr, "cli:", err)
		os.Exit(1)
	}
}

// console serialises output from the event printer and the input loop. On a
// terminal it wipes the half-typed prompt before printing and redraws it.
type console struct {
	mu  sync.Mutex
	out io.Writer
	tty bool
}

func (c *console) println(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tty {
		_, _ = fmt.Fprint(c.out, "\r\x1b[K")
	}
	_, _ = fmt.Fprintln(c.out, text)
	c.promptLocked()
}

func (c *console) prompt() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.promptLocked()
}

func (c *console) promptLocked() {
	if c.tty {
		_, _ = fmt.Fprint(c.out, "> ")
	}
}

func run(in io.Reader, out io.Writer, tty bool, addr, name string) error {
	con := &console{out: out, tty: tty}
	paint := newPainter(tty)
	lines := make(chan string)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(in)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()

	if name == "" {
		_, _ = fmt.Fprint(out, "Name: ")
		line, ok := <-lines
		if !ok {
			return nil
		}
		name = strings.TrimSpace(line)
	}
	client, err := protocol.Connect(addr, name)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	con.println(paint.paint(green, fmt.Sprintf("Connected as %s.", name)) + " Type help for commands.")

	// Events are printed by their own goroutine so that waiting for a response
	// can never stall the reader of the connection.
	printed := make(chan struct{})
	go func() {
		defer close(printed)
		for ev := range client.Events() {
			con.println(paint.event(ev, renderEvent(ev)))
		}
	}()

	commandLoop(client, con, paint, lines)
	select {
	case <-client.Done():
	case <-time.After(2 * time.Second):
	}
	_ = client.Close() // lets the event printer finish if the server is silent
	<-printed
	return client.Err()
}

func commandLoop(client *protocol.Client, con *console, paint painter, lines <-chan string) {
	for {
		select {
		case <-client.Done():
			con.println(paint.paint(red, "Connection closed by the server."))
			return
		case line, ok := <-lines:
			if !ok {
				// End of input: leave politely.
				_, _ = client.Send("QUIT")
				return
			}
			t := translate(line)
			switch t.Action {
			case actSkip:
				con.prompt()
			case actHelp:
				con.println(helpText)
			case actError:
				con.println(paint.paint(red, "! "+t.Message))
			case actSend:
				resp, err := client.Send(t.Command)
				if err != nil {
					con.println(paint.paint(red, "Connection lost."))
					return
				}
				if resp.OK && resp.Data == "[]" && strings.EqualFold(t.Command, "QUESTS") {
					con.println("No quests yet.")
				} else {
					con.println(paint.response(resp, renderResponse(resp)))
				}
				if resp.OK && strings.EqualFold(t.Command, "QUIT") {
					return
				}
			}
		}
	}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
