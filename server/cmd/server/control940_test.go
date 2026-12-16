package main

// Round 940: the scoped rules' new actions on the real server (this
// package's binary, -in-memory): the vocabulary in /v1/capabilities, a rule
// naming them through PATCH /v1/settings as JSON, an unknown one refused,
// and two of them refused on the client's own wire -- the exit countdown
// (0xB005 {2, 0xf934}) and a gold drop (0xB034 {2, 0x1838}) -- with their
// rule_refused events, and let through once the rules are cleared.
// NEGATIVE: before round 940 the PATCH is a 400 (unknown action).

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

func TestScoped940RealServer(t *testing.T) {
	dir := t.TempDir()
	s := startServer906(t, dir)
	c, _ := s.must("GET", "/v1/capabilities", "")["rules"].(map[string]any)
	if !reflect.DeepEqual(c["actions"], []any{"alchemy", "berserk", "drop", "exchange", "exit", "party", "pk", "restart", "ride",
		"stall", "teleport", "teleport_gate", "teleport_portal", "teleport_recall", "teleport_scroll", "teleport_walk_in",
		"trace", "trade"}) {
		t.Fatalf("the vocabulary %v", c["actions"])
	}
	if code, m := s.call("PATCH", "/v1/settings", `{"rules":[{"id":"x","what":{"actions":["mount"]}}]}`); code != 400 ||
		!strings.Contains(fmt.Sprint(m), `unknown action \"mount\"`) && !strings.Contains(fmt.Sprint(m), `unknown action "mount"`) {
		t.Fatalf("an unknown action: %d %v", code, m)
	}

	var first page908
	if code, body := s.raw("GET", "/v1/events?after=latest"); code != 200 || json.Unmarshal([]byte(body), &first) != nil {
		t.Fatalf("the first page: %d %s", code, body)
	}
	a := dial906(t, s.gw, "Aria940")
	a.enter("aria940", true)
	waitPlayers906(t, s, 1)

	m := s.must("PATCH", "/v1/settings", `{"rules":[{"id":"stay-and-keep","what":{"actions":["EXIT","drop","berserk","alchemy"]},`+
		`"message":"Not here."}]}`)
	if ch, _ := m["changed"].([]any); len(ch) != 1 || ch[0] != "rules" {
		t.Fatalf("the change %v", m)
	}
	got := s.must("GET", "/v1/settings", "")
	fields, _ := got["settings"].(map[string]any)
	list, _ := fields["rules"].([]any)
	if len(list) != 1 || !reflect.DeepEqual(list[0].(map[string]any)["what"], map[string]any{"actions": []any{"exit", "drop", "berserk", "alchemy"}}) {
		t.Fatalf("the rules as stored %v", fields["rules"])
	}

	refused := func(code uint16) []byte { return binary.LittleEndian.AppendUint16([]byte{2}, code) }
	a.send(proto.OpLogoutRequest, []byte{session.LogoutModeExit})
	a.wait("the exit's refusal", func(p *proto.Packet) bool {
		return p.Opcode == proto.OpLogoutResponse && bytes.Equal(p.Data, refused(session.RuleErrScoped))
	})
	gold := binary.LittleEndian.AppendUint64([]byte{session.ItemMoveDropGold}, 1)
	a.send(session.OpItemMove, gold)
	a.wait("the drop's refusal", func(p *proto.Packet) bool {
		return p.Opcode == session.OpItemMoveResult && bytes.Equal(p.Data, refused(session.ScopedDropCode))
	})

	code, body := s.raw("GET", "/v1/events?after="+strconv.FormatUint(first.Next, 10)+"&boot="+first.Boot+"&limit=1000")
	if code != 200 {
		t.Fatalf("the feed: %d %s", code, body)
	}
	var feed struct {
		Events []map[string]any `json:"events"`
	}
	if err := json.Unmarshal([]byte(body), &feed); err != nil {
		t.Fatal(err)
	}
	seen := map[string]map[string]any{}
	for _, e := range feed.Events {
		if e["kind"] == "rule_refused" && e["code"] == "scoped_rule" {
			seen[e["action"].(string)] = e
		}
	}
	if e := seen["exit"]; e == nil || e["rule"] != "stay-and-keep" || e["character"] != "Aria940" || e["message"] != "Not here." {
		t.Fatalf("the exit's event %v", e)
	}
	if e := seen["drop"]; e == nil || e["subject"] != session.ScopedGoldSubject || e["message_key"] != session.ScopedDropKey {
		t.Fatalf("the drop's event %v", e)
	}

	// Cleared: the engine's own answers again.
	s.must("PATCH", "/v1/settings", `{"rules":[]}`)
	a.send(session.OpItemMove, gold)
	if p := a.wait("the drop's answer", func(p *proto.Packet) bool { return p.Opcode == session.OpItemMoveResult }); bytes.Equal(p.Data, refused(session.ScopedDropCode)) {
		t.Fatalf("cleared, the drop is still refused: % x", p.Data)
	}
	a.send(proto.OpLogoutRequest, []byte{session.LogoutModeExit})
	if p := a.wait("the countdown", func(p *proto.Packet) bool { return p.Opcode == proto.OpLogoutResponse }); len(p.Data) < 3 || p.Data[0] != 1 ||
		p.Data[2] != session.LogoutModeExit {
		t.Fatalf("cleared, the exit: % x", p.Data)
	}
	a.send(session.OpLogoutCancel, nil)
	a.waitFor("the cancel", 3*time.Second, true, op906(session.OpLogoutCancelResponse))
}
