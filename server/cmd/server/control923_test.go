package main

// Round 923: the control API's reads on the real server (this package's
// binary, -in-memory), with characters on the client's own wire: the
// capabilities with a group turned off by -control-disabled-routes (403),
// then turned on live through the setting; the search; a character in the
// world answered live (where the world has it, as GET /v1/players shows)
// and one that left answered stored; the items and the account storage.
// And the server refuses to start with a group it does not have.
// NEGATIVE: before round 923 the paths are 404 and the flag unknown.

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestControl923RealServer(t *testing.T) {
	s := startServer906(t, t.TempDir(), "TRUESRO_CONTROL_DISABLED_ROUTES=unions.read")
	a := dial906(t, s.gw, "Aria923")
	a.enter("aria923", true)
	b := dial906(t, s.gw, "Bram923")
	b.enter("bram923", true)
	waitPlayers906(t, s, 2)
	b.conn.Close()
	waitPlayers906(t, s, 1)

	m := s.must("GET", "/v1/capabilities", "")
	routes := m["routes"].(map[string]any)
	if routes["characters.read"] != true || routes["items.read"] != true || routes["storage.read"] != true ||
		routes["guilds.read"] != true || routes["unions.read"] != false {
		t.Fatalf("capabilities %v", m)
	}
	// Round 921's groups, wired by the real binary: on.
	if routes["message"] != true || routes["silk"] != true || routes["items"] != true || len(routes) != 18 { // round 924: six write groups more; round 936: regions.read; round 949: ui.read, ui.write; round 1181: characters.dress
		t.Fatalf("round 921's groups: %v", m)
	}
	if code, m := s.call("GET", "/v1/unions", ""); code != 403 {
		t.Fatalf("a group turned off: %d %v", code, m)
	}

	m = s.must("GET", "/v1/characters?q=923", "")
	rows := m["characters"].([]any)
	if m["total"] != 2.0 || len(rows) != 2 {
		t.Fatalf("search %v", m)
	}
	ra, rb := rows[0].(map[string]any), rows[1].(map[string]any)
	if ra["name"] != "Aria923" || ra["online"] != true || ra["account"] != "aria923" || rb["name"] != "Bram923" || rb["online"] != false {
		t.Fatalf("rows %v", rows)
	}

	p := s.must("GET", "/v1/players", "")["players"].([]any)[0].(map[string]any)
	m = s.must("GET", "/v1/characters/aria923", "")
	if m["source"] != "live" || m["online"] != true || m["x"] != p["x"] || m["z"] != p["z"] || m["region"] != p["region"] ||
		m["mp"] == nil || m["max_hp"] == nil || m["silk"] == nil || m["sp"] == nil {
		t.Fatalf("Aria (players says %v): %v", p, m)
	}
	m = s.must("GET", "/v1/characters/Bram923", "")
	if m["source"] != "stored" || m["online"] != false || m["mp"] != nil {
		t.Fatalf("Bram: %v", m)
	}
	m = s.must("GET", "/v1/characters/Aria923/items", "")
	if len(m["equipment"].([]any))+len(m["inventory"].([]any)) == 0 {
		t.Fatalf("Aria's starting kit is nowhere: %v", m)
	}
	if m := s.must("GET", "/v1/accounts/aria923/storage", ""); m["size"] != 150.0 || m["gold"] != 0.0 {
		t.Fatalf("storage %v", m)
	}
	if code, _ := s.call("GET", "/v1/characters/Nobody923", ""); code != 404 {
		t.Fatalf("unknown: %d", code)
	}

	// The setting turns it back on live; a group it does not have is refused.
	s.must("PATCH", "/v1/settings", `{"control_disabled_routes": []}`)
	if m := s.must("GET", "/v1/unions", ""); m["count"] != 0.0 {
		t.Fatalf("unions %v", m)
	}
	if code, m := s.call("PATCH", "/v1/settings", `{"control_disabled_routes": ["nope"]}`); code != 400 ||
		!strings.Contains(m["error"].(map[string]any)["message"].(string), "no such route group") {
		t.Fatalf("an unknown group: %d %v", code, m)
	}
}

func TestControl923RefusesUnknownGroup(t *testing.T) {
	dir := t.TempDir()
	s := runServer906(t, "-in-memory -addr "+freePort(t)+" -control-disabled-routes characters.read,nope -control-state-file "+
		filepath.Join(dir, "state.json"))
	select {
	case err := <-s.exited:
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 || !strings.Contains(s.out.String(), "no such route group") {
			t.Fatalf("exit %v, log:\n%s", err, tail(s.out.String(), 10))
		}
	case <-time.After(90 * time.Second):
		t.Fatal("the server started")
	}
}
