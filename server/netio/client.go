package netio

import (
	"net"
	"sync"
	"time"
)

const (
	// QueueSize is the number of outgoing lines that may wait for a client.
	QueueSize    = 1024
	writeTimeout = 10 * time.Second
	// lingerTimeout is how long a client has to close its side after us.
	lingerTimeout = time.Second
)

// Reasons for the end of a connection, as written to the log.
const (
	ReasonEOF       = "eof"
	ReasonReadError = "read_error"
	ReasonWrite     = "write_error"
	ReasonQueueFull = "send_queue_full"
	ReasonShutdown  = "server_shutdown"
)

// Client is one connection. Send and Close never block, so a slow or dead
// client cannot delay anyone else.
type Client struct {
	id   uint64
	conn net.Conn
	out  chan string

	mu     sync.Mutex
	closed bool
	reason string
}

func newClient(id uint64, conn net.Conn) *Client {
	return &Client{id: id, conn: conn, out: make(chan string, QueueSize)}
}

// ID returns the number that identifies the connection in the logs.
func (c *Client) ID() uint64 { return c.id }

// RemoteAddr returns the address of the peer.
func (c *Client) RemoteAddr() string { return c.conn.RemoteAddr().String() }

// Send queues one line, without its terminator. It returns false if the
// connection is closing. A client whose queue is full is disconnected.
func (c *Client) Send(line string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.out <- line:
		return true
	default:
		c.closeLocked(ReasonQueueFull)
		// Unblocks the writer, which is stuck on this client.
		_ = c.conn.Close()
		return false
	}
}

// Close ends the connection after the queued lines have been written. Only the
// first reason is kept.
func (c *Client) Close(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked(reason)
}

func (c *Client) closeLocked(reason string) {
	if c.closed {
		return
	}
	c.closed = true
	c.reason = reason
	close(c.out)
}

// Closing reports whether Close has been called.
func (c *Client) Closing() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// CloseReason returns why the connection ended.
func (c *Client) CloseReason() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reason
}

// writeLoop is the only goroutine that writes to the connection.
func (c *Client) writeLoop() {
	for line := range c.out {
		err := c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		if err == nil {
			_, err = c.conn.Write([]byte(line + "\n"))
		}
		if err != nil {
			c.Close(ReasonWrite)
			_ = c.conn.Close()
			return
		}
	}
	c.finish()
}

// finish closes our side first and lets the read loop wait for the peer.
// Closing outright with unread input would reset the connection and could lose
// the last response.
func (c *Client) finish() {
	if tcp, ok := c.conn.(*net.TCPConn); ok {
		if tcp.CloseWrite() == nil && tcp.SetReadDeadline(time.Now().Add(lingerTimeout)) == nil {
			return
		}
	}
	_ = c.conn.Close()
}
