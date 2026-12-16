package main

// Round 934: the scoped rules on the real server (this package's binary,
// -in-memory). -rules-file gives the boot value; a bad file stops the boot
// (exit 2); the rules read and change through /v1/settings, show in
// /v1/capabilities, refuse an exchange on the client's own wire with the
// client's code and a rule_refused event, let it through once cleared, and
// a change outlives a restart (the state file). NEGATIVE: before round 934
// the flag is unknown and the field is a 400.

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

func TestScoped934RulesFileFlag(t *testing.T) {
	saved := *rulesFile
	t.Cleanup(func() { *rulesFile = saved; settings.SetCatalog(nil); settings.Reset() })
	if saved != "" {
		t.Fatalf("the default %q", saved)
	}
	if s, err := operatorRulesFromFlags(); err != nil || s.Rules.Len() != 0 {
		t.Fatalf("no file: %d %v", s.Rules.Len(), err)
	}
	dir := t.TempDir()
	good := filepath.Join(dir, "rules.json")
	if err := os.WriteFile(good, []byte(`[{"id":"field-pk","what":{"actions":["PK"]},"where":{"town":false}}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	*rulesFile = good
	s, err := operatorRulesFromFlags()
	if err != nil || s.Rules.String() != `[{"id":"field-pk","what":{"actions":["pk"]},"where":{"town":false}}]` {
		t.Fatalf("the file: %s %v", s.Rules, err)
	}
	for body, want := range map[string]string{
		`[{"id":"x","what":{},"where":{}}]`:                                 "refuses nothing",
		`[{"id":"x","what":{"actions":["duel"]}}]`:                          `unknown action "duel"`,
		`[{"id":"x","what":{"actions":["pk"]},"where":{"fortress_war":1}}]`: "no fortress war",
		`{"id":"x"}`: "-rules-file",
	} {
		if err := os.WriteFile(good, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := operatorRulesFromFlags(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", body, err, want)
		}
	}
	*rulesFile = filepath.Join(dir, "missing.json")
	if _, err := operatorRulesFromFlags(); err == nil || !strings.Contains(err.Error(), "-rules-file") {
		t.Errorf("a missing file: %v", err)
	}
}

func TestScoped934RealServer(t *testing.T) {
	dir := t.TempDir()
	rules := filepath.Join(dir, "rules.json")
	if err := os.WriteFile(rules, []byte(`[{"id":"x","what":{"actions":["barter"]}}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := runServer906(t, "-in-memory -addr "+freePort(t)+" -rules-file "+rules)
	select {
	case err := <-bad.exited:
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 || !strings.Contains(bad.out.String(), `unknown action \"barter\"`) {
			t.Fatalf("a bad file: exit %v, log:\n%s", err, tail(bad.out.String(), 10))
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the server started with a bad rules file")
	}

	if err := os.WriteFile(rules, []byte(`[{"id":"boot-rule","what":{"actions":["stall"]},"where":{"town":true}}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startServer906(t, dir, "OPENSRO_RULES_FILE="+rules)
	ruleIDs := func(m map[string]any) []string {
		var ids []string
		fields, _ := m["settings"].(map[string]any)
		list, _ := fields["rules"].([]any)
		for _, r := range list {
			ids = append(ids, r.(map[string]any)["id"].(string))
		}
		return ids
	}
	if got := ruleIDs(s.must("GET", "/v1/settings", "")); strings.Join(got, ",") != "boot-rule" {
		t.Fatalf("the boot rules %v", got)
	}
	if c, _ := s.must("GET", "/v1/capabilities", "")["rules"].(map[string]any); c["count"] != 1.0 || c["max"] != 256.0 {
		t.Fatalf("capabilities %v", c)
	}
	if code, m := s.call("PATCH", "/v1/settings", `{"rules":[{"id":"x","what":{"actions":["pk"]},"where":{"arena":true}}]}`); code != 400 ||
		!strings.Contains(fmt.Sprint(m), "no battle arena") {
		t.Fatalf("an arena scope: %d %v", code, m)
	}

	var first page908
	if code, body := s.raw("GET", "/v1/events?after=latest"); code != 200 || json.Unmarshal([]byte(body), &first) != nil {
		t.Fatalf("the first page: %d %s", code, body)
	}
	a := dial906(t, s.gw, "Aria934")
	a.enter("aria934", true)
	b := dial906(t, s.gw, "Bram934")
	b.enter("bram934", true)
	waitPlayers906(t, s, 2)

	m := s.must("PATCH", "/v1/settings", `{"rules":[{"id":"no-deals","what":{"actions":["exchange"]},"message":"No deals today."}]}`)
	if ch, _ := m["changed"].([]any); len(ch) != 1 || ch[0] != "rules" {
		t.Fatalf("the change %v", m)
	}
	ask := func() {
		a.send(session.OpExchangeRequest, binary.LittleEndian.AppendUint32(nil, uint32(b.id)))
	}
	ask()
	refused := binary.LittleEndian.AppendUint16([]byte{2}, session.ScopedExchangeCode)
	a.wait("the refusal", func(p *proto.Packet) bool {
		return p.Opcode == session.OpExchangeRequestResult && bytes.Equal(p.Data, refused)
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
	var hit map[string]any
	for _, e := range feed.Events {
		if e["kind"] == "rule_refused" {
			hit = e
		}
	}
	if hit == nil || hit["rule"] != "no-deals" || hit["code"] != "scoped_rule" || hit["action"] != "exchange" ||
		hit["character"] != "Aria934" || hit["message"] != "No deals today." {
		t.Fatalf("the event %v", hit)
	}

	s.must("PATCH", "/v1/settings", `{"rules":[]}`)
	// Cleared: on to the engine's own checks -- the box, or the range
	// (where the two were put in the world decides which).
	ask()
	if r := a.waitFor("the engine's answer", 2*time.Second, true, op906(session.OpExchangeRequestResult)); r != nil {
		if !bytes.Equal(r.Data, binary.LittleEndian.AppendUint16([]byte{2}, session.ExchangeErrTooFar)) {
			t.Fatalf("cleared: % x, want the box or the engine's range refusal", r.Data)
		}
	} else {
		b.wait("the request box", func(p *proto.Packet) bool {
			return p.Opcode == session.OpRequestBox && bytes.Equal(p.Data, session.EncodeExchangeRequestBox(uint32(a.id)))
		})
	}

	// A change outlives a restart: the state file over the flag.
	s.must("PATCH", "/v1/settings", `{"rules":[{"id":"kept","what":{"actions":["party"]},"where":{"job_mode":true}}]}`)
	a.conn.Close()
	b.conn.Close()
	s.stop()
	s = startServer906(t, dir, "OPENSRO_RULES_FILE="+rules)
	if got := ruleIDs(s.must("GET", "/v1/settings", "")); strings.Join(got, ",") != "kept" {
		t.Fatalf("after the restart %v", got)
	}
	// null drops the override: the flag's again.
	s.must("PATCH", "/v1/settings", `{"rules":null}`)
	if got := ruleIDs(s.must("GET", "/v1/settings", "")); strings.Join(got, ",") != "boot-rule" {
		t.Fatalf("after null %v", got)
	}
}
