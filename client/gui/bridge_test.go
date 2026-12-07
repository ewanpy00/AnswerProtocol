package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ewanpy00/AnswerProtocol/internal/testserver"
)

func TestBridge(t *testing.T) {
	tap := testserver.Start(t, testserver.Config{})
	b := newBridge("secret", "", tap.Addr)
	web := httptest.NewServer(b.handler())
	t.Cleanup(web.Close)
	t.Cleanup(b.disconnect)
	b.host = strings.TrimPrefix(web.URL, "http://")

	post := func(path, body string) result {
		t.Helper()
		resp, err := http.Post(web.URL+path+"?token=secret", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out result
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	resp, err := http.Get(web.URL + "/api/config?token=wrong")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong token: %s", resp.Status)
	}

	stream, err := http.Get(web.URL + "/api/events?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stream.Body.Close() })

	if got := post("/api/connect", `{"server":"`+tap.Addr+`","name":"gina"}`); !got.OK {
		t.Fatalf("connect: %+v", got)
	}
	if got := post("/api/command", `{"line":"WHO"}`); got.Data != "players=1" {
		t.Fatalf("who: %+v", got)
	}
	if got := post("/api/command", `{"line":"MOVE sideways"}`); got.OK || got.Code != 301 {
		t.Fatalf("bad move: %+v", got)
	}
	line, err := bufio.NewReader(stream.Body).ReadString('\n')
	if err != nil || !strings.Contains(line, "STATS") {
		t.Fatalf("event: %q %v", line, err)
	}
}
