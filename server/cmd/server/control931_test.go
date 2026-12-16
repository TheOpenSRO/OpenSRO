package main

// Round 931: the new character fields on the real server (this package's
// binary, -in-memory), with characters on the client's own wire: what main
// wires -- the title and PK stores, the berserk tracker, the buff book --
// answers for a character in the world (its PK book loaded at its arrival,
// so its state is there) and for one that left (the stored record, no
// state, nothing of the world); GET /v1/players carries the four fields.

import "testing"

func TestControl931RealServer(t *testing.T) {
	s := startServer906(t, t.TempDir())
	a := dial906(t, s.gw, "Aria931")
	a.enter("aria931", true)
	b := dial906(t, s.gw, "Bram931")
	b.enter("bram931", true)
	waitPlayers906(t, s, 2)
	b.conn.Close()
	waitPlayers906(t, s, 1)

	m := s.must("GET", "/v1/characters/Aria931", "")
	if m["source"] != "live" || m["hwan_level"] != 0.0 || m["custom_title"] != "" || m["job_suit"] != "none" {
		t.Fatalf("Aria: %v", m)
	}
	if bz, ok := m["berserk"].(map[string]any); !ok || bz["orbs"] != 0.0 || bz["active"] != false {
		t.Fatalf("Aria's berserk (the tracker main installs): %v", m["berserk"])
	}
	if pk, ok := m["pk"].(map[string]any); !ok || pk["state"] != "neutral" || pk["total"] != 0.0 {
		t.Fatalf("Aria's PK book: %v", m["pk"])
	}
	if buffs, ok := m["buffs"].([]any); !ok || len(buffs) != 0 {
		t.Fatalf("Aria's buffs: %v", m["buffs"])
	}

	m = s.must("GET", "/v1/characters/Bram931", "")
	if m["source"] != "stored" || m["hwan_level"] != 0.0 || m["berserk"] != nil || m["job_suit"] != nil || m["buffs"] != nil {
		t.Fatalf("Bram: %v", m)
	}
	if pk, ok := m["pk"].(map[string]any); !ok || pk["state"] != nil || pk["daily"] != 0.0 {
		t.Fatalf("Bram's stored PK: %v", m["pk"])
	}

	p := s.must("GET", "/v1/players", "")["players"].([]any)[0].(map[string]any)
	if p["name"] != "Aria931" || p["hwan_level"] != 0.0 || p["job_suit"] != "none" || p["pk_state"] != "neutral" || p["berserk"] != false {
		t.Fatalf("players: %v", p)
	}
}
