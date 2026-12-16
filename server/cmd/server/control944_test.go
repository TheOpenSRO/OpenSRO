package main

// Round 944: the new PATCH fields on the real server (this package's binary,
// -in-memory), with characters on the client's own wire: what main wires --
// the title and PK stores, the berserk tracker and its notifier, the PK book
// loaded at the arrival, the buff book -- changes a character in the world
// (its client is sent the title and the orbs) and one that left (its stored
// record; the world-only fields refused with not_in_world), and the reads
// agree after.

import (
	"bytes"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

func TestControl944RealServer(t *testing.T) {
	s := startServer906(t, t.TempDir())
	a := dial906(t, s.gw, "Aria944")
	a.enter("aria944", true)
	b := dial906(t, s.gw, "Bram944")
	b.enter("bram944", true)
	waitPlayers906(t, s, 2)
	b.conn.Close()
	waitPlayers906(t, s, 1)

	m := s.must("PATCH", "/v1/characters/Aria944",
		`{"hwan_level":{"set":21},"berserk":{"orbs":{"set":5}},"pk":{"penalty":{"set":1200},"daily":{"set":2}},"buffs":{"clear":true},"request_id":"r944-real"}`)
	if m["source"] != "live" {
		t.Fatalf("live %v", m)
	}
	fields := map[string]bool{}
	for _, c := range m["changes"].([]any) {
		fields[c.(map[string]any)["field"].(string)] = true
	}
	for _, f := range []string{"hwan_level", "berserk.orbs", "pk.penalty", "pk.daily", "pk.state"} {
		if !fields[f] {
			t.Errorf("no %s in %v", f, m["changes"])
		}
	}
	a.wait("0x30DF", func(p *proto.Packet) bool {
		return p.Opcode == session.OpHwanLevel && len(p.Data) == 5 && p.Data[4] == 21
	})
	a.wait("0x304E kind 4", func(p *proto.Packet) bool {
		return p.Opcode == charmsg.OpCharInfo && bytes.Equal(p.Data, charmsg.EncodeHwan(5, 0))
	})
	a.wait("0x30CD", func(p *proto.Packet) bool { return p.Opcode == session.OpPKPenalty })

	m = s.must("GET", "/v1/characters/Aria944", "")
	if m["hwan_level"] != 21.0 || m["berserk"].(map[string]any)["orbs"] != 5.0 || m["pk"].(map[string]any)["state"] != "murderer" {
		t.Fatalf("read after: %v", m)
	}
	// Cleared again.
	m = s.must("PATCH", "/v1/characters/Aria944", `{"pk":{"state":"neutral"}}`)
	if m["values"].(map[string]any)["pk"].(map[string]any)["state"] != "neutral" {
		t.Fatalf("cleared %v", m)
	}

	m = s.must("PATCH", "/v1/characters/Bram944", `{"hwan_level":{"set":9},"berserk":{"orbs":{"set":2}},"pk":{"total":{"set":3}}}`)
	if m["source"] != "stored" || len(m["changes"].([]any)) != 3 {
		t.Fatalf("stored %v", m)
	}
	m = s.must("GET", "/v1/characters/Bram944", "")
	if m["hwan_level"] != 9.0 || m["berserk_orbs"] != 2.0 || m["pk"].(map[string]any)["total"] != 3.0 {
		t.Fatalf("Bram read %v", m)
	}
	for _, body := range []string{`{"buffs":{"clear":true}}`, `{"pk":{"state":"neutral"}}`} {
		if code, m := s.call("PATCH", "/v1/characters/Bram944", body); code != 409 || m["error"].(map[string]any)["code"] != "not_in_world" {
			t.Fatalf("%s: %d %v", body, code, m)
		}
	}
}
