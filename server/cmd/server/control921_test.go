package main

// Round 921: the grants and the game's events on the real server (this
// package's binary, -in-memory, a synthetic one-row item table), with
// characters on the client's own wire: each message kind reaches its one
// player on its packet, silk to an online account arrives at once (0x3154)
// and to an offline one changes its balance, an item lands in the bag (the
// bag list sent), a request_id's retry is the first answer, and a GM's
// /level 1 -> 5 is one level_up event; every grant is in the feed with the
// token's name. NEGATIVE: before round 921 the three paths are 401/404 to
// a client and the feed has no such kinds.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/mall"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// item921 is a synthetic stackable item (id 7001, stack 50, 3/3/1/1); the
// columns are refdata.LoadItemsCSV's.
const item921 = "7001,50,0,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,3,3,1,1,0,0,0,0\n"

func TestControl921RealServer(t *testing.T) {
	dir := t.TempDir()
	items := filepath.Join(dir, "items.csv")
	if err := os.WriteFile(items, []byte(item921), 0o600); err != nil {
		t.Fatal(err)
	}
	// A synthetic level table (levels 1-9), for /level.
	levelCSV := filepath.Join(dir, "leveldata.csv")
	lv := "level,exp,mastery_sp,exp_unit\n"
	for l := 1; l <= 9; l++ {
		lv += strconv.Itoa(l) + ",1000,1,100\n"
	}
	if err := os.WriteFile(levelCSV, []byte(lv), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startServer906(t, dir, "OPENSRO_ITEMS_CSV="+items, "OPENSRO_LEVELDATA_CSV="+levelCSV)
	var first page908
	if code, body := s.raw("GET", "/v1/events?after=latest"); code != 200 || json.Unmarshal([]byte(body), &first) != nil {
		t.Fatalf("the first page: %d %s", code, body)
	}
	after := strconv.FormatUint(first.Next, 10)

	a := dial906(t, s.gw, "Aria921")
	a.enter("aria921", true)
	// Bram921 exists but is not in the world.
	b := dial906(t, s.gw, "Bram921")
	if lr := b.login("bram921", true); !lr.OK {
		t.Fatalf("bram921: %+v", lr)
	}
	b.conn.Close()

	// The three kinds of line.
	s.must("POST", "/v1/message", `{"character":"Aria921","text":"Your reward is waiting."}`)
	a.wait("the system line", chat906(session.ChatNotice, "Your reward is waiting."))
	m := s.must("POST", "/v1/message", `{"account":"aria921","text":"psst","as":"whisper","request_id":"w1"}`)
	if m["from"] != "OpenSRO" || m["character"] != "Aria921" {
		t.Fatalf("whisper %v", m)
	}
	p := a.wait("the whisper", chat906(session.ChatWhisper, "psst"))
	if u, _ := session.DecodeChatUpdate(p.Data); u.Sender != "OpenSRO" {
		t.Fatalf("the whisper's sender %q", u.Sender)
	}
	s.must("POST", "/v1/message", `{"character":"Aria921","text":"Double drops tonight","as":"banner"}`)
	a.wait("the banner", func(p *proto.Packet) bool {
		return p.Opcode == session.OpBigNotice && string(p.Data) == string(session.EncodeBigNotice("Double drops tonight"))
	})
	if code, m := s.call("POST", "/v1/message", `{"character":"Bram921","text":"hi"}`); code != 404 {
		t.Fatalf("offline message: %d %v", code, m)
	}

	// Silk: online, at once; offline, the balance; a retry, the first
	// answer.
	m = s.must("POST", "/v1/silk", `{"character":"Aria921","amount":500,"reason":"QA","request_id":"s1"}`)
	if m["online"] != true || m["balance"] != 500.0 {
		t.Fatalf("Aria's silk %v", m)
	}
	a.wait("the silk change", func(p *proto.Packet) bool {
		return p.Opcode == mall.OpSilkChange && string(p.Data) == string(mall.EncodeSilkChange(2, 0, 500))
	})
	if again := s.must("POST", "/v1/silk", `{"character":"Aria921","amount":500,"reason":"QA","request_id":"s1"}`); again["balance"] != 500.0 {
		t.Fatalf("the retry %v", again)
	}
	m = s.must("POST", "/v1/silk", `{"account":"bram921","amount":75,"kind":"gift"}`)
	if m["online"] != false || m["balance"] != 75.0 {
		t.Fatalf("Bram's gift silk %v", m)
	}
	m = s.must("POST", "/v1/silk", `{"account":"bram921","amount":-100,"kind":"gift"}`)
	if m["balance"] != 0.0 || m["changed"] != -75.0 {
		t.Fatalf("Bram's gift silk taken %v", m)
	}

	// An item: into the bag, the bag sent.
	m = s.must("POST", "/v1/items", `{"character":"Aria921","item":7001,"count":10,"request_id":"i1"}`)
	if slots, _ := m["slots"].([]any); len(slots) != 1 {
		t.Fatalf("the item %v", m)
	}
	a.wait("the bag list", op906(session.OpInventoryListResult))
	if code, m := s.call("POST", "/v1/items", `{"character":"Aria921","item":7001,"count":51}`); code != 400 {
		t.Fatalf("over the stack: %d %v", code, m)
	}
	if code, m := s.call("POST", "/v1/items", `{"character":"Bram921","item":7001}`); code != 404 {
		t.Fatalf("offline item: %d %v", code, m)
	}

	// A GM's /level 1 -> 5: one level_up.
	g := dial906(t, s.gw, "Gale921")
	g.enter("gm906", true)
	g.send(session.OpGMCommand, (&session.GMCommandRequest{Name: "Gale921", Line: "/level 5"}).Encode())
	if r, err := session.DecodeGMCommandResult(g.wait("the GM answer", op906(session.OpGMCommandResult)).Data); err != nil || r.Refused {
		t.Fatalf("/level 5: %+v %v", r, err)
	}

	code, body := s.raw("GET", "/v1/events?after="+after+"&boot="+first.Boot+"&limit=1000")
	if code != 200 {
		t.Fatalf("the feed: %d %s", code, body)
	}
	var feed struct {
		Events []map[string]any `json:"events"`
	}
	if err := json.Unmarshal([]byte(body), &feed); err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	var levels []map[string]any
	for _, e := range feed.Events {
		k, _ := e["kind"].(string)
		count[k]++
		switch k {
		case "message_sent", "silk_granted", "item_granted":
			if e["by"] != "control:panel" {
				t.Errorf("%s by %v", k, e["by"])
			}
		case "level_up":
			levels = append(levels, e)
		}
	}
	if count["message_sent"] != 3 || count["silk_granted"] != 3 || count["item_granted"] != 1 {
		t.Fatalf("grant events %v\n%s", count, body)
	}
	if len(levels) != 1 || levels[0]["character"] != "Gale921" || levels[0]["account"] != "gm906" || levels[0]["from"] != 1.0 ||
		levels[0]["to"] != 5.0 {
		t.Fatalf("level_up %v", levels)
	}
	if strings.Contains(body, "Your reward") || strings.Contains(body, "test-secret") || strings.Contains(s.out.String(), "test-secret") {
		t.Fatal("a message's text or the token's secret reached the feed or the log")
	}
}
