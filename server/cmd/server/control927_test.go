package main

// Round 927: "local" on the real binary, with -full-map (one world frame)
// and positions kept: a stored character placed by PATCH reads back at the
// same local point, and a live character's local copied as it is into
// PATCH's position puts a stored one at the same point.

import (
	"encoding/json"
	"math"
	"testing"
)

func TestControl927RealServer(t *testing.T) {
	s := startServer906(t, t.TempDir(), "OPENSRO_FULL_MAP=1", "OPENSRO_PERSIST_POSITION=1")
	a := dial906(t, s.gw, "Aria927")
	a.enter("aria927", true)
	b := dial906(t, s.gw, "Bram927")
	b.enter("bram927", true)
	waitPlayers906(t, s, 2)
	b.conn.Close()
	waitPlayers906(t, s, 1)

	local := func(name string) map[string]any {
		t.Helper()
		m := s.must("GET", "/v1/characters/"+name, "")
		l, ok := m["local"].(map[string]any)
		if !ok {
			t.Fatalf("%s: no local: %v", name, m)
		}
		return l
	}
	near := func(got any, want float64) bool { f, ok := got.(float64); return ok && math.Abs(f-want) < 0.01 }

	// A stored character placed a half unit from two region edges.
	m := s.must("PATCH", "/v1/characters/Bram927", `{"position":{"region":25001,"x":0.5,"y":3,"z":1919.5}}`)
	if m["source"] != "stored" {
		t.Fatalf("stored: %v", m)
	}
	if l := local("Bram927"); l["region"] != 25001.0 || !near(l["x"], 0.5) || !near(l["y"], 3) || !near(l["z"], 1919.5) {
		t.Fatalf("Bram's local %v", l)
	}

	// Aria's live local, sent back unchanged for Bram.
	al := local("Aria927")
	if _, ok := al["region"].(float64); !ok || al["y"] == nil {
		t.Fatalf("Aria's local %v", al)
	}
	body, _ := json.Marshal(map[string]any{"position": al})
	if m = s.must("PATCH", "/v1/characters/Bram927", string(body)); m["source"] != "stored" {
		t.Fatalf("Bram from Aria's local: %v", m)
	}
	bl := local("Bram927")
	if bl["region"] != al["region"] || !near(bl["x"], al["x"].(float64)) || !near(bl["y"], al["y"].(float64)) || !near(bl["z"], al["z"].(float64)) {
		t.Fatalf("Bram at %v, Aria at %v", bl, al)
	}
	// GET /v1/players lists the same local for her.
	m = s.must("GET", "/v1/players", "")
	ps, _ := m["players"].([]any)
	if len(ps) != 1 {
		t.Fatalf("players %v", m)
	}
	pl, _ := ps[0].(map[string]any)["local"].(map[string]any)
	if pl == nil || pl["region"] != al["region"] || !near(pl["x"], al["x"].(float64)) || !near(pl["z"], al["z"].(float64)) {
		t.Fatalf("the players' local %v, the read's %v", pl, al)
	}
}
