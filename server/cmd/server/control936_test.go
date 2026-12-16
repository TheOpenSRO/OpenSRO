package main

// Round 936 on the real server (this package's binary, -in-memory): the
// server name's boot value is -retail-shard-name (OPENSRO_RETAIL_SHARD_NAME),
// a bad one stops the boot (exit 2), a change through /v1/settings outlives
// a restart and null puts the flag's back; teleport rules with "to" and
// "when" read back canonical; the region reads answer, a character counted
// where it stands.

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestControl936RealServer(t *testing.T) {
	bad := runServer906(t, "-in-memory -addr "+freePort(t), "OPENSRO_RETAIL_SHARD_NAME= Spaced")
	select {
	case err := <-bad.exited:
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 || !strings.Contains(bad.out.String(), "server name") {
			t.Fatalf("a bad name: exit %v, log:\n%s", err, tail(bad.out.String(), 10))
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the server started with a bad name")
	}

	dir := t.TempDir()
	s := startServer906(t, dir, "OPENSRO_RETAIL_SHARD_NAME=Boot Shard")
	name := func() any {
		fields, _ := s.must("GET", "/v1/settings", "")["settings"].(map[string]any)
		return fields["server_name"]
	}
	if got := name(); got != "Boot Shard" {
		t.Fatalf("the boot name %v", got)
	}
	if login, _ := s.must("GET", "/v1/capabilities", "")["login"].(map[string]any); login["server_name"] != "Boot Shard" || login["captcha"] != false {
		t.Fatalf("capabilities login %v", login)
	}

	const rules = `[{"id":"night-gates","what":{"actions":["teleport_gate","teleport_scroll"]},"to":{"zones":["donwhang"]},` +
		`"when":{"hours":[["22:00","06:00"]],"days":["sat","sun"]}}]`
	s.must("PATCH", "/v1/settings", `{"rules":`+rules+`,"server_name":"Live Shard"}`)
	if got := name(); got != "Live Shard" {
		t.Fatalf("the live name %v", got)
	}
	fields, _ := s.must("GET", "/v1/settings", "")["settings"].(map[string]any)
	if got := fmt.Sprint(fields["rules"]); !strings.Contains(got, "to:map[zones:[donwhang]]") || !strings.Contains(got, "hours:[[22:00 06:00]]") {
		t.Fatalf("the rules %s", got)
	}

	// The region reads: a character in the world is counted where it stands.
	a := dial906(t, s.gw, "Aria936")
	a.enter("aria936", true)
	waitPlayers906(t, s, 1)
	m := s.must("GET", "/v1/regions?occupied=true", "")
	list, _ := m["regions"].([]any)
	if m["count"] != 1.0 || len(list) != 1 || m["local_time"] == nil {
		t.Fatalf("occupied regions %v", m)
	}
	r := list[0].(map[string]any)
	if r["players"] != 1.0 || r["zone"] == "" {
		t.Fatalf("the region %v", r)
	}
	one := s.must("GET", fmt.Sprintf("/v1/regions/%v", r["id"]), "")
	if got, _ := one["region"].(map[string]any); got["players"] != 1.0 {
		t.Fatalf("the region by id %v", one)
	}
	if code, _ := s.call("GET", "/v1/regions/70000", ""); code != 400 {
		t.Fatalf("a bad id: %d", code)
	}

	// The name outlives a restart (the state file over the flag); null puts
	// the flag's back.
	a.conn.Close()
	s.stop()
	s = startServer906(t, dir, "OPENSRO_RETAIL_SHARD_NAME=Boot Shard")
	if got := name(); got != "Live Shard" {
		t.Fatalf("after the restart %v", got)
	}
	s.must("PATCH", "/v1/settings", `{"server_name":null}`)
	if got := name(); got != "Boot Shard" {
		t.Fatalf("after null %v", got)
	}
}
