package protocol

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	eventBuffer      = 256
	maxLine          = 1 << 20
	handshakeTimeout = 10 * time.Second
)

// Errors returned by the client.
var (
	ErrClosed        = errors.New("connection closed")
	ErrBadCommand    = errors.New("command contains a line break")
	ErrBadGreeting   = errors.New("unexpected server greeting")
	ErrUnsupportedV  = errors.New("unsupported protocol version")
	errConnectFailed = errors.New("CONNECT failed")
)

// Client is a connection to a TAP server. A background goroutine reads the
// connection, so events arrive while the caller is busy.
//
// Responses come back in the order the commands were sent, which is how Send
// pairs them. Events must be consumed from Events: if the program stops
// reading them for long, the connection stalls and the server drops it.
type Client struct {
	conn   net.Conn
	events chan Event
	done   chan struct{}

	mu      sync.Mutex // guards pending, err and the order of writes
	pending []chan Response
	err     error
}

// Dial connects to addr and reads the greeting, but does not log in.
func Dial(addr string) (*Client, error) {
	conn, err := net.DialTimeout("tcp", addr, handshakeTimeout)
	if err != nil {
		return nil, err
	}
	r := bufio.NewScanner(conn)
	r.Buffer(make([]byte, 0, 4096), maxLine)
	if err := conn.SetReadDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if !r.Scan() {
		_ = conn.Close()
		return nil, fmt.Errorf("reading greeting: %w", firstNonNil(r.Err(), io.EOF))
	}
	if err := checkGreeting(r.Text()); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return nil, err
	}

	c := &Client{conn: conn, events: make(chan Event, eventBuffer), done: make(chan struct{})}
	go c.readLoop(r)
	return c, nil
}

// Connect dials addr and logs in as name.
func Connect(addr, name string) (*Client, error) {
	c, err := Dial(addr)
	if err != nil {
		return nil, err
	}
	resp, err := c.Send("CONNECT " + name)
	if err == nil {
		err = resp.Err()
	}
	if err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("%w: %w", errConnectFailed, err)
	}
	return c, nil
}

func checkGreeting(line string) error {
	resp, ok := ParseResponse(line)
	if !ok || !resp.OK || !strings.HasPrefix(resp.Data, "hello") {
		return fmt.Errorf("%w: %q", ErrBadGreeting, line)
	}
	for _, field := range strings.Fields(resp.Data) {
		if v, found := strings.CutPrefix(field, "proto="); found && v != "1" {
			return fmt.Errorf("%w: %s", ErrUnsupportedV, v)
		}
	}
	return nil
}

// SendAsync writes a command and returns a channel that receives its response.
// The channel is closed without a value if the connection ends first.
func (c *Client) SendAsync(command string) (<-chan Response, error) {
	if strings.ContainsAny(command, "\r\n") {
		return nil, ErrBadCommand
	}
	ch := make(chan Response, 1)

	// Queueing and writing under one lock keeps responses paired with commands.
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return nil, ErrClosed
	}
	c.pending = append(c.pending, ch)
	if _, err := io.WriteString(c.conn, command+"\n"); err != nil {
		c.pending = c.pending[:len(c.pending)-1]
		return nil, fmt.Errorf("%w: %w", ErrClosed, err)
	}
	return ch, nil
}

// Send writes a command and waits for its response. An ERR response is
// returned as a Response; use Response.Err to turn it into an error.
func (c *Client) Send(command string) (Response, error) {
	ch, err := c.SendAsync(command)
	if err != nil {
		return Response{}, err
	}
	resp, ok := <-ch
	if !ok {
		return Response{}, ErrClosed
	}
	return resp, nil
}

// Events returns the channel of server events. It is closed when the
// connection ends.
func (c *Client) Events() <-chan Event { return c.events }

// Done is closed when the connection has ended.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err returns why the connection ended: nil for a clean close by the server.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if errors.Is(c.err, io.EOF) {
		return nil
	}
	return c.err
}

// Close drops the connection.
func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) readLoop(r *bufio.Scanner) {
	for r.Scan() {
		line := r.Text()
		if ev, ok := ParseEvent(line); ok {
			c.events <- ev
		} else if resp, ok := ParseResponse(line); ok {
			c.deliver(resp)
		} else {
			c.events <- Event{Category: "UNKNOWN", Raw: line}
		}
	}

	c.mu.Lock()
	c.err = firstNonNil(r.Err(), io.EOF)
	for _, ch := range c.pending {
		close(ch)
	}
	c.pending = nil
	c.mu.Unlock()
	_ = c.conn.Close()
	close(c.events)
	close(c.done)
}

func (c *Client) deliver(resp Response) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		// A response nobody asked for. Surface it instead of dropping it.
		line := "OK " + resp.Data
		if !resp.OK {
			line = fmt.Sprintf("ERR %d %s", resp.Code, resp.Message)
		}
		select {
		case c.events <- Event{Category: "UNKNOWN", Raw: line}:
		default:
		}
		return
	}
	ch := c.pending[0]
	c.pending = c.pending[1:]
	ch <- resp
}

func firstNonNil(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
