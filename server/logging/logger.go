package logging

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultBuffer is the number of records that may wait to be written.
const DefaultBuffer = 4096

// Logger writes one JSON object per line. INFO records go to one stream, WARN
// and ERROR records to another. Writing happens on a background goroutine, so a
// slow output never blocks the caller: when the buffer is full the record is
// dropped and counted.
type Logger struct {
	info    *slog.Logger
	problem *slog.Logger

	queue    chan record
	done     chan struct{}
	dropped  atomic.Uint64
	reported uint64 // owned by the writer goroutine
	errOut   io.Writer

	mu     sync.RWMutex
	closed bool
}

type record struct {
	dst  io.Writer
	line []byte
}

// asyncWriter queues the records produced by a slog handler.
type asyncWriter struct {
	logger *Logger
	dst    io.Writer
}

// Write implements io.Writer. slog calls it exactly once per record.
func (w asyncWriter) Write(p []byte) (int, error) {
	w.logger.mu.RLock()
	defer w.logger.mu.RUnlock()
	if w.logger.closed {
		return len(p), nil
	}
	// slog reuses p, so the record has to be copied.
	r := record{dst: w.dst, line: append([]byte(nil), p...)}
	select {
	case w.logger.queue <- r:
	default:
		w.logger.dropped.Add(1)
	}
	return len(p), nil
}

// New starts a logger. Close must be called to flush it.
func New(out, errOut io.Writer, buffer int) *Logger {
	l := &Logger{
		queue:  make(chan record, buffer),
		done:   make(chan struct{}),
		errOut: errOut,
	}
	opts := &slog.HandlerOptions{ReplaceAttr: renameMessage}
	l.info = slog.New(slog.NewJSONHandler(asyncWriter{l, out}, opts))
	l.problem = slog.New(slog.NewJSONHandler(asyncWriter{l, errOut}, opts))
	go l.run()
	return l
}

func renameMessage(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 && a.Key == slog.MessageKey {
		a.Key = "event"
	}
	return a
}

// Info logs a normal event. args are alternating keys and values.
func (l *Logger) Info(event string, args ...any) {
	l.info.Log(context.Background(), slog.LevelInfo, event, args...)
}

// Warn logs a suspicious or degraded condition.
func (l *Logger) Warn(event string, args ...any) {
	l.problem.Log(context.Background(), slog.LevelWarn, event, args...)
}

// Error logs a failure.
func (l *Logger) Error(event string, args ...any) {
	l.problem.Log(context.Background(), slog.LevelError, event, args...)
}

// Close writes all queued records and stops the logger. Later records are
// ignored. It is safe to call more than once.
func (l *Logger) Close() {
	l.mu.Lock()
	if !l.closed {
		l.closed = true
		close(l.queue)
	}
	l.mu.Unlock()
	<-l.done
}

func (l *Logger) run() {
	defer close(l.done)
	for r := range l.queue {
		// There is nowhere to report a failing log output.
		_, _ = r.dst.Write(r.line)
		l.reportDropped()
	}
	l.reportDropped()
}

// reportDropped writes directly to the error stream, bypassing the full queue.
func (l *Logger) reportDropped() {
	total := l.dropped.Load()
	if total == l.reported {
		return
	}
	direct := slog.NewJSONHandler(l.errOut, &slog.HandlerOptions{ReplaceAttr: renameMessage})
	r := slog.NewRecord(time.Now(), slog.LevelWarn, "log_records_dropped", 0)
	r.AddAttrs(slog.Uint64("count", total-l.reported))
	_ = direct.Handle(context.Background(), r)
	l.reported = total
}
