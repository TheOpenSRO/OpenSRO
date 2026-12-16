package main

// Round 924: the write routes on the real binary: the groups as the flags
// leave them (items.take turned on by its environment variable, the other
// two destructive groups off), a character in the world changed live and
// one that is not in its stores, a take refused on an empty slot, a guild
// management route 403 while off, and the token in no log line.

import (
	"strings"
	"testing"
)

func TestControl924RealServer(t *testing.T) {
	s := startServer906(t, t.TempDir(), "OPENSRO_CONTROL_ENABLED_ROUTES=items.take")
	a := dial906(t, s.gw, "Aria924")
	a.enter("aria924", true)
	b := dial906(t, s.gw, "Bram924")
	b.enter("bram924", true)
	waitPlayers906(t, s, 2)
	b.conn.Close()
	waitPlayers906(t, s, 1)

	m := s.must("GET", "/v1/capabilities", "")
	routes := m["routes"].(map[string]any)
	for g, want := range map[string]bool{"characters.write": true, "storage.write": true, "guilds.write": true,
		"items.take": true, "guilds.manage": false, "unions.manage": false} {
		if routes[g] != want {
			t.Errorf("%s: %v", g, routes[g])
		}
	}
	if e := m["enabled"].([]any); len(e) != 1 || e[0] != "items.take" {
		t.Fatalf("enabled %v", m["enabled"])
	}

	m = s.must("PATCH", "/v1/characters/Aria924", `{"gold":{"add":250},"sp":{"set":40},"request_id":"r924-1"}`)
	if m["source"] != "live" || m["values"].(map[string]any)["sp"] != 40.0 {
		t.Fatalf("live %v", m)
	}
	m = s.must("PATCH", "/v1/characters/Bram924", `{"gold":{"add":7}}`)
	if m["source"] != "stored" || len(m["changes"].([]any)) != 1 {
		t.Fatalf("stored %v", m)
	}
	if code, m := s.call("DELETE", "/v1/characters/Aria924/items/inventory/90", ""); code != 404 {
		t.Fatalf("an empty slot: %d %v", code, m)
	}
	if code, m := s.call("DELETE", "/v1/guilds/1/members/Bram924", ""); code != 403 {
		t.Fatalf("guilds.manage off: %d %v", code, m)
	}
	m = s.must("POST", "/v1/accounts/bram924/storage/items", `{"gold":300}`)
	if m["gold_after"] != 300.0 {
		t.Fatalf("storage gold %v", m)
	}
	m = s.must("POST", "/v1/accounts/bram924/storage/items", `{"gold":-100}`)
	if m["gold_left"] != 200.0 {
		t.Fatalf("storage gold take %v", m)
	}
	if strings.Contains(s.out.String(), strings.TrimPrefix(token906, "panel:")) {
		t.Fatal("the token is in the log")
	}
}
