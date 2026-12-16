package control

// Round 934: the scoped rules through the control API -- read as an array,
// changed live, refused with the reason, kept in the state file and put back
// over the flags at the next boot, and their vocabulary in the capabilities.
// NEGATIVE: before round 934 the name "rules" is unknown (400).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

func TestControl934Rules(t *testing.T) {
	settings.SetCatalog(catalog913{})
	t.Cleanup(func() { settings.SetCatalog(nil) })
	path := filepath.Join(t.TempDir(), "control-state.json")
	f := newFixture(t, path)

	code, m := f.do("GET", "/v1/settings", "")
	all, _ := m["settings"].(map[string]any)
	if code != 200 || !reflect.DeepEqual(all["rules"], []any{}) {
		t.Fatalf("get %d %v", code, all["rules"])
	}
	body := `{"rules":[{"id":"no-pk-town","what":{"actions":["PK","exchange"]},"where":{"town":true},"message":"Not in town."},` +
		`{"id":"spear-in-cave","what":{"skills":["skill_test_spear_a_02"],"items":[7001]},"where":{"regions":[-32767],"job_mode":false}}]}`
	code, m = f.do("PATCH", "/v1/settings", body)
	if code != 200 {
		t.Fatalf("patch %d %v", code, m)
	}
	if changed, _ := m["changed"].([]any); !reflect.DeepEqual(changed, []any{"rules"}) {
		t.Fatalf("changed %v", m["changed"])
	}
	const canon = `[{"id":"no-pk-town","what":{"actions":["pk","exchange"]},"where":{"town":true},"message":"Not in town."},` +
		`{"id":"spear-in-cave","what":{"skills":["SKILL_TEST_SPEAR_A_02"],"items":["7001"]},"where":{"regions":[32769],"job_mode":false}}]`
	now, _ := m["settings"].(map[string]any)
	var wantRules any
	if err := json.Unmarshal([]byte(canon), &wantRules); err != nil || !reflect.DeepEqual(now["rules"], wantRules) {
		t.Fatalf("the answer's rules\n%v\nwant\n%s", now["rules"], canon)
	}
	if g := settings.Get().Rules; g.Len() != 2 || g.String() != canon {
		t.Fatalf("the registry %q", g.String())
	}
	if log := f.log.String(); !strings.Contains(log, `what=settings`) || !strings.Contains(log, `no-pk-town`) {
		t.Fatalf("audit:\n%s", log)
	}
	// The same rules again change nothing.
	if code, m := f.do("PATCH", "/v1/settings", `{"rules":`+canon+`}`); code != 200 || !reflect.DeepEqual(m["changed"], []any{}) {
		t.Fatalf("same again %d %v", code, m["changed"])
	}

	// Refused with the reason; nothing changes.
	before := settings.Get()
	for body, want := range map[string]string{
		`{"rules":[{"id":"x","what":{"actions":["pk"]},"where":{"fortress_war":true}}]}`:        "OpenSRO has no fortress war",
		`{"rules":[{"id":"x","what":{"actions":["duel"]}}]}`:                                    `unknown action "duel"`,
		`{"rules":[{"id":"x","what":{"skills":["SKILL_GONE"]}}]}`:                               `no such skill: "SKILL_GONE"`,
		`{"rules":[{"id":"x","what":{}}]}`:                                                      "what refuses nothing",
		`{"rules":[{"id":"x","what":{"actions":["pk"]}},{"id":"x","what":{"actions":["pk"]}}]}`: "the same id as rule 0",
		`{"rules":{"id":"x"}}`: "want an array of rules",
	} {
		code, m := f.do("PATCH", "/v1/settings", body)
		if code != 400 || !strings.Contains(errMessage(m), want) {
			t.Errorf("%s: %d %v", body, code, m)
		}
		if settings.Get() != before {
			t.Fatalf("%s changed the registry", body)
		}
	}

	// The capabilities: the vocabulary and the count.
	code, m = f.do("GET", "/v1/capabilities", "")
	rules, _ := m["rules"].(map[string]any)
	if code != 200 || rules["count"] != 2.0 || rules["max"] != float64(settings.MaxRules) ||
		!reflect.DeepEqual(rules["actions"], []any{"alchemy", "berserk", "drop", "exchange", "exit", "party", "pk", "restart", "ride",
			"stall", "teleport", "teleport_gate", "teleport_portal", "teleport_recall", "teleport_scroll", "teleport_walk_in",
			"trace", "trade"}) ||
		!reflect.DeepEqual(rules["what"], []any{"actions", "items", "skills"}) ||
		!reflect.DeepEqual(rules["where"], []any{"job_mode", "regions", "town", "worlds", "zones"}) {
		t.Fatalf("capabilities %d %v", code, m["rules"])
	}

	// The file keeps them as sent; a restart over other flags puts them back.
	b, _ := os.ReadFile(path)
	var file stateFile
	if err := json.Unmarshal(b, &file); err != nil || file.Settings["rules"] == nil {
		t.Fatalf("the file: %v\n%s", err, b)
	}
	settings.Reset()
	other, _ := settings.ParseRules([]byte(`[{"id":"from-the-flag","what":{"actions":["stall"]}}]`))
	if _, err := settings.Update(func(s *settings.Settings) { s.Rules = other }); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenState(path); err != nil {
		t.Fatal(err)
	}
	if g := settings.Get().Rules; g.String() != canon {
		t.Fatalf("after the restart %q", g.String())
	}
	// null drops the override and puts the flag's rules back; [] clears.
	settings.Reset()
	if _, err := settings.Update(func(s *settings.Settings) { s.Rules = other }); err != nil {
		t.Fatal(err)
	}
	f2 := newFixtureKeep(t, path)
	if g := settings.Get().Rules; g.String() != canon {
		t.Fatalf("the second boot %q", g.String())
	}
	if code, m := f2.do("PATCH", "/v1/settings", `{"rules":null}`); code != 200 || settings.Get().Rules != other {
		t.Fatalf("null %d %v", code, m)
	}
	if code, m := f2.do("PATCH", "/v1/settings", `{"rules":[]}`); code != 200 || settings.Get().Rules.Len() != 0 {
		t.Fatalf("[] %d %v", code, m)
	}
	// A file naming a skill the tables no longer have stops the boot.
	if err := os.WriteFile(path, []byte(`{"version":1,"settings":{"rules":[{"id":"x","what":{"skills":["SKILL_GONE"]}}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenState(path); err == nil || !strings.Contains(err.Error(), `no such skill: "SKILL_GONE"`) {
		t.Fatalf("bad file: %v", err)
	}
}
