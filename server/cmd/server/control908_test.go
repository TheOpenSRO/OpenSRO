package main

// Round 908: the event feed on the real server (this package's binary run
// as the server, -in-memory, round 906's helpers), characters on the
// client's own wire. A long poll that waits before the mute returns with
// it; a muted player's three lines make one chat_dropped event; the API's
// kick makes one kicked event with the address and who; a banned account's
// login makes one login_refused event with the reason; a stall under a
// level minimum makes one rule_refused event with the line the player saw.
// The token's secret appears nowhere.

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// raw is one API request with the token, the body as text.
func (s *server906) raw(method, path string) (int, string) {
	s.t.Helper()
	req, _ := http.NewRequest(method, "http://"+s.api+path, nil)
	req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(token906, "panel:"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

type event908 struct {
	ID         uint64 `json:"id"`
	Time       string `json:"time"`
	Kind       string `json:"kind"`
	Code       string `json:"code"`
	Action     string `json:"action"`
	Character  string `json:"character"`
	Account    string `json:"account"`
	AccountID  int64  `json:"account_id"`
	IP         string `json:"ip"`
	Device     string `json:"device"`
	Message    string `json:"message"`
	Reason     string `json:"reason"`
	Until      string `json:"until"`
	Forever    bool   `json:"forever"`
	By         string `json:"by"`
	Suppressed int    `json:"suppressed"`
}

type page908 struct {
	Boot   string     `json:"boot"`
	Events []event908 `json:"events"`
	Next   uint64     `json:"next"`
	Reset  bool       `json:"reset"`
	Missed uint64     `json:"missed"`
}

func TestControl908EventsRealServer(t *testing.T) {
	dir := t.TempDir()
	s := startServer906(t, dir)
	var first page908
	if code, body := s.raw("GET", "/v1/events?after=latest"); code != 200 || json.Unmarshal([]byte(body), &first) != nil || len(first.Boot) != 16 {
		t.Fatalf("the first page: %d %s", code, body)
	}
	after := strconv.FormatUint(first.Next, 10)

	a := dial906(t, s.gw, "Aria908")
	a.enter("aria908", true)
	b := dial906(t, s.gw, "Bram908")
	b.enter("bram908", true)

	// A long poll, waiting before the mute; the mute wakes it.
	type answer struct {
		code int
		body string
		took time.Duration
	}
	polled := make(chan answer, 1)
	go func() {
		start := time.Now()
		code, body := s.raw("GET", "/v1/events?wait=25&after="+after+"&boot="+first.Boot)
		polled <- answer{code, body, time.Since(start)}
	}()
	time.Sleep(500 * time.Millisecond)
	select {
	case p := <-polled:
		t.Fatalf("the long poll answered with no event: %+v", p)
	default:
	}
	muted := time.Now()
	s.must("POST", "/v1/mute", `{"character":"Bram908","minutes":10,"reason":"spam"}`)
	select {
	case p := <-polled:
		if p.code != 200 || !strings.Contains(p.body, `"kind":"muted"`) || time.Since(muted) > 5*time.Second {
			t.Fatalf("the long poll: %+v", p)
		}
		t.Logf("the long poll returned %v after the mute (waited %v in all)", time.Since(muted).Round(time.Millisecond), p.took.Round(time.Millisecond))
	case <-time.After(15 * time.Second):
		t.Fatal("the long poll did not return after the mute")
	}

	// Three muted lines: three 0x3405, one event.
	for i := 0; i < 3; i++ {
		b.whisper("Aria908", "line "+strconv.Itoa(i))
		b.wait("the restriction", op906(session.OpRestriction))
	}

	// A level minimum: the stall refused with its line.
	s.must("PATCH", "/v1/settings", `{"stall_min_level":20}`)
	title := append(binary.LittleEndian.AppendUint16(nil, 9), "QA stall!"...)
	a.send(session.OpStallOpen, title)
	a.wait("the refusal line", op906(session.OpServiceLine))
	s.must("PATCH", "/v1/settings", `{"stall_min_level":null}`)

	// The API's kick.
	s.must("POST", "/v1/kick", `{"character":"Bram908"}`)
	select {
	case <-b.gone:
	case <-time.After(10 * time.Second):
		t.Fatal("the kicked connection is still open")
	}
	waitPlayers906(t, s, 1)
	// The player leaves the list before the session ends; a ban in between
	// kicks it again.
	for deadline := time.Now().Add(10 * time.Second); !strings.Contains(s.out.String(), `msg="session disconnected"`); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the kicked session never ended")
		}
	}

	// A ban (offline: no kick), then the refused login.
	s.must("POST", "/v1/ban", `{"account":"bram908","forever":true,"reason":"botting"}`)
	b2 := dial906(t, s.gw, "Bram908")
	if lr := b2.login("bram908", false); lr.OK {
		t.Fatal("the banned login went in")
	}

	code, body := s.raw("GET", "/v1/events?after="+after+"&boot="+first.Boot+"&limit=1000")
	var p page908
	if code != 200 || json.Unmarshal([]byte(body), &p) != nil || p.Reset || p.Missed != 0 {
		t.Fatalf("the feed: %d %s", code, body)
	}
	byKind := map[string][]event908{}
	var kinds []string
	for _, e := range p.Events {
		byKind[e.Kind] = append(byKind[e.Kind], e)
		kinds = append(kinds, e.Kind)
		if _, err := time.Parse(time.RFC3339, e.Time); err != nil || e.ID == 0 {
			t.Errorf("event %+v: time %v", e, err)
		}
	}
	t.Logf("the feed: %s", strings.Join(kinds, " "))
	if got := strings.Join(kinds, " "); got != "muted chat_dropped rule_refused kicked banned login_refused" {
		t.Fatalf("kinds %q, want each once in order\n%s", got, body)
	}
	if e := byKind["muted"][0]; e.Character != "Bram908" || e.Account != "bram908" || e.By != "control:panel" || e.Reason != "spam" || e.Until == "" {
		t.Errorf("muted %+v", e)
	}
	if e := byKind["chat_dropped"][0]; e.Code != "chat_ban" || e.Action != "chat" || e.Character != "Bram908" || e.Account != "bram908" ||
		e.IP != "127.0.0.1" || e.Until == "" || strings.Contains(body, "line 0") {
		t.Errorf("chat_dropped %+v", e)
	}
	if e := byKind["rule_refused"][0]; e.Code != "level_min" || e.Action != "stall" || e.Character != "Aria908" ||
		e.Message != "You must be level 20 or higher to open a stall." {
		t.Errorf("rule_refused %+v", e)
	}
	if e := byKind["kicked"][0]; e.Code != "kick" || e.By != "control:panel" || e.Character != "Bram908" || e.Account != "bram908" ||
		e.IP != "127.0.0.1" || e.AccountID == 0 {
		t.Errorf("kicked %+v", e)
	}
	if e := byKind["banned"][0]; e.Code != "account" || !e.Forever || e.Reason != "botting" || e.By != "control:panel" {
		t.Errorf("banned %+v", e)
	}
	if e := byKind["login_refused"][0]; e.Code != "blocked" || e.Account != "bram908" || e.IP != "127.0.0.1" || e.Reason != "botting" ||
		!e.Forever || !strings.Contains(e.Message, "botting") {
		t.Errorf("login_refused %+v", e)
	}

	// The secret: in no answer, not in the log.
	secret := strings.TrimPrefix(token906, "panel:")
	if strings.Contains(body, secret) || strings.Contains(s.out.String(), secret) {
		t.Fatal("the secret reached the feed or the log")
	}
}
