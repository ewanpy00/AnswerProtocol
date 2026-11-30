package logging

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func decode(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("not JSON: %q: %v", line, err)
	}
	return m
}

func TestFormatAndStreams(t *testing.T) {
	var out, errOut bytes.Buffer
	l := New(&out, &errOut, DefaultBuffer)
	l.Info("command", "player", "alice", "args", "line1\nline2")
	l.Warn("flood")
	l.Error("accept_failed")
	l.Close()
	l.Close()
	l.Info("after_close")

	info := decode(t, strings.TrimSpace(out.String()))
	if info["level"] != "INFO" || info["event"] != "command" || info["player"] != "alice" {
		t.Errorf("unexpected record: %v", info)
	}
	if _, err := time.Parse(time.RFC3339Nano, info["time"].(string)); err != nil {
		t.Errorf("bad timestamp: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(errOut.String()), "\n")
	if len(lines) != 2 || decode(t, lines[0])["level"] != "WARN" || decode(t, lines[1])["level"] != "ERROR" {
		t.Errorf("unexpected error stream: %q", lines)
	}
}

// gate blocks every write until it is opened.
type gate struct{ open chan struct{} }

func (g gate) Write(p []byte) (int, error) {
	<-g.open
	return len(p), nil
}

func TestBlockedOutputDoesNotBlockCaller(t *testing.T) {
	g := gate{make(chan struct{})}
	var errOut bytes.Buffer
	l := New(g, &errOut, 1)

	finished := make(chan struct{})
	go func() {
		for range 100 {
			l.Info("spam")
		}
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("caller blocked by a stalled output")
	}
	close(g.open)
	l.Close()
	if !strings.Contains(errOut.String(), "log_records_dropped") {
		t.Errorf("drops not reported: %q", errOut.String())
	}
}
