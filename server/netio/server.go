package netio

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// Conn handles the traffic of one connection. All calls for a connection are
// made from a single goroutine.
type Conn interface {
	// Line receives either a valid line or a line error (see IsLineError).
	Line(line string, err error)
	// Closed is called once, after the last call to Line.
	Closed()
}

// Handler is called for every accepted connection.
type Handler func(*Client) Conn

// Server accepts TCP connections and runs a reader and a writer for each.
type Server struct {
	// Admit, if set, is asked about every new connection. A connection it
	// refuses is closed at once. Set it before Serve.
	Admit func(net.Addr) bool
	// OnReject, if set, is told about every refused connection.
	OnReject func(net.Addr)

	handler Handler
	onError func(error)

	mu      sync.Mutex
	clients map[*Client]struct{}
	nextID  uint64
	wg      sync.WaitGroup
}

// NewServer returns a server. onError receives temporary accept failures.
func NewServer(handler Handler, onError func(error)) *Server {
	return &Server{
		handler: handler,
		onError: onError,
		clients: make(map[*Client]struct{}),
	}
}

// Serve accepts connections on l until ctx is cancelled, then closes every
// connection and waits for them to finish.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	defer s.shutdown()

	var delay time.Duration
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return err
			}
			// Typically a lack of file descriptors: back off and retry.
			s.onError(err)
			delay = min(max(2*delay, 5*time.Millisecond), time.Second)
			time.Sleep(delay)
			continue
		}
		delay = 0
		if s.Admit != nil && !s.Admit(conn.RemoteAddr()) {
			if s.OnReject != nil {
				s.OnReject(conn.RemoteAddr())
			}
			_ = conn.Close()
			continue
		}
		s.start(conn)
	}
}

func (s *Server) start(conn net.Conn) {
	s.mu.Lock()
	s.nextID++
	c := newClient(s.nextID, conn)
	s.clients[c] = struct{}{}
	s.mu.Unlock()

	s.wg.Add(2)
	go func() {
		defer s.wg.Done()
		c.writeLoop()
	}()
	go func() {
		defer s.wg.Done()
		s.readLoop(c)
	}()
}

func (s *Server) readLoop(c *Client) {
	h := s.handler(c)
	r := NewLineReader(c.conn)
	for {
		line, err := r.ReadLine()
		if err != nil && !IsLineError(err) {
			if errors.Is(err, io.EOF) {
				c.Close(ReasonEOF)
			} else {
				c.Close(ReasonReadError)
			}
			break
		}
		// Input that follows QUIT is read and ignored.
		if !c.Closing() {
			h.Line(line, err)
		}
	}
	_ = c.conn.Close()

	s.mu.Lock()
	delete(s.clients, c)
	s.mu.Unlock()
	h.Closed()
}

func (s *Server) shutdown() {
	s.mu.Lock()
	for c := range s.clients {
		c.Close(ReasonShutdown)
	}
	s.mu.Unlock()
	s.wg.Wait()
}
