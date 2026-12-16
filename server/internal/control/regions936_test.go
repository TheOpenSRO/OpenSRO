package control

// Round 936: the region reads, the teleport rules' "to" and "when" and the
// server name through the control API (JSON over HTTP), and the name kept in
// the state file.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

func fakeRegions936() *Regions {
	yes, no := true, false
	x, y := 97, 168
	rows := []Region{
		{ID: 25000, X: &x, Y: &y, Zone: "jangan", Known: true, Continent: "C1", Area: "Town one", Town: &yes,
			PvP: RegionPvP{Battlefield: &no}, Players: 2, Rules: []RegionRule{{ID: "town-stalls", As: "where", Now: true}}},
		{ID: 25001, Zone: "jangan", Known: true, Continent: "C1", Area: "Field one", Town: &no, PvP: RegionPvP{Battlefield: &yes}},
		{ID: 32769, Dungeon: true, Zone: "dungeon_1", Town: &no},
	}
	return &Regions{
		Get: func(id int) Region {
			for _, r := range rows {
				if r.ID == id {
					return r
				}
			}
			return Region{ID: id, Zone: "z", Town: &no}
		},
		List: func() []Region { return append([]Region(nil), rows...) },
	}
}

func TestControl936Regions(t *testing.T) {
	f := newFixture923With(t, true, func(_ *fixture923, d *Deps) { d.Regions = fakeRegions936() })

	code, m := f.get("/v1/regions/25000")
	r, _ := m["region"].(map[string]any)
	if code != 200 || r["id"] != 25000.0 || r["town"] != true || r["area"] != "Town one" || r["players"] != 2.0 ||
		r["x"] != 97.0 || m["local_time"] == nil {
		t.Fatalf("one region %d %v", code, m)
	}
	pvp, _ := r["pvp"].(map[string]any)
	if pvp["battlefield"] != false || pvp["player_killing"] != false {
		t.Fatalf("pvp %v", pvp)
	}
	if rules, _ := r["rules"].([]any); len(rules) != 1 || rules[0].(map[string]any)["as"] != "where" {
		t.Fatalf("rules %v", r["rules"])
	}
	// A dungeon's id as a signed short is the same region.
	if code, m := f.get("/v1/regions/-32767"); code != 200 || m["region"].(map[string]any)["id"] != 32769.0 ||
		m["region"].(map[string]any)["dungeon"] != true {
		t.Fatalf("dungeon %d %v", code, m)
	}
	// A region nobody knows answers what can be said, rules as [].
	if code, m := f.get("/v1/regions/1"); code != 200 || !reflect.DeepEqual(m["region"].(map[string]any)["rules"], []any{}) {
		t.Fatalf("unknown %d %v", code, m)
	}
	for _, bad := range []string{"/v1/regions/70000", "/v1/regions/-40000", "/v1/regions/abc", "/v1/regions/1?x=1",
		"/v1/regions?town=maybe", "/v1/regions?limit=0", "/v1/regions?sort=id"} {
		if code, _ := f.get(bad); code != 400 {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}

	list := func(q string) (int, []float64) {
		t.Helper()
		code, m := f.get("/v1/regions" + q)
		if code != 200 {
			t.Fatalf("%s: %d %v", q, code, m)
		}
		var ids []float64
		for _, r := range m["regions"].([]any) {
			ids = append(ids, r.(map[string]any)["id"].(float64))
		}
		return int(m["count"].(float64)), ids
	}
	if n, ids := list(""); n != 3 || !reflect.DeepEqual(ids, []float64{25000, 25001, 32769}) {
		t.Fatalf("all %d %v", n, ids)
	}
	if n, ids := list("?town=true"); n != 1 || ids[0] != 25000 {
		t.Fatalf("towns %d %v", n, ids)
	}
	if n, ids := list("?occupied=true"); n != 1 || ids[0] != 25000 {
		t.Fatalf("occupied %d %v", n, ids)
	}
	if n, ids := list("?q=FIELD"); n != 1 || ids[0] != 25001 {
		t.Fatalf("q %d %v", n, ids)
	}
	if n, ids := list("?limit=1&offset=1"); n != 3 || !reflect.DeepEqual(ids, []float64{25001}) {
		t.Fatalf("page %d %v", n, ids)
	}
	if _, ids := list("?offset=10"); len(ids) != 0 {
		t.Fatalf("past the end %v", ids)
	}

	code, m = f.get("/v1/capabilities")
	routes, _ := m["routes"].(map[string]any)
	if code != 200 || routes["regions.read"] != true {
		t.Fatalf("capabilities %v", m["routes"])
	}
}

// Without the game side the routes are 503 and the capability false.
func TestControl936RegionsOff(t *testing.T) {
	f := newFixture923(t, true)
	if code, _ := f.get("/v1/regions/25000"); code != 503 {
		t.Fatalf("one: %d", code)
	}
	if code, _ := f.get("/v1/regions"); code != 503 {
		t.Fatalf("list: %d", code)
	}
	_, m := f.get("/v1/capabilities")
	if routes, _ := m["routes"].(map[string]any); routes["regions.read"] != false {
		t.Fatalf("capabilities %v", m["routes"])
	}
}

// "to" and "when" through PATCH, read back canonical; refused with the
// reason; the vocabulary and the clock in the capabilities.
func TestControl936TeleportRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control-state.json")
	f := newFixture(t, path)
	body := `{"rules":[{"id":"night-gates","what":{"actions":["teleport_gate"]},"where":{"zones":["Jangan"]},` +
		`"to":{"regions":[26265],"town":true},"when":{"hours":[[22,"6:00"]],"days":["Saturday"]},"message":"Gates sleep."}]}`
	code, m := f.do("PATCH", "/v1/settings", body)
	if code != 200 {
		t.Fatalf("patch %d %v", code, m)
	}
	const canon = `[{"id":"night-gates","what":{"actions":["teleport_gate"]},"where":{"zones":["jangan"]},` +
		`"to":{"regions":[26265],"town":true},"when":{"hours":[["22:00","06:00"]],"days":["sat"]},"message":"Gates sleep."}]`
	var want any
	must(t, json.Unmarshal([]byte(canon), &want))
	if now, _ := m["settings"].(map[string]any); !reflect.DeepEqual(now["rules"], want) || settings.Get().Rules.String() != canon {
		t.Fatalf("rules %v / %s", now["rules"], settings.Get().Rules.String())
	}
	before := settings.Get()
	for body, want := range map[string]string{
		`{"rules":[{"id":"x","what":{"actions":["stall"]},"to":{"zones":["jangan"]}}]}`:   "only a teleport rule has a destination",
		`{"rules":[{"id":"x","what":{"actions":["teleport"]},"when":{"hours":[[9,9]]}}]}`: "starts where it ends",
		`{"rules":[{"id":"x","what":{"actions":["teleport"]},"when":{"days":["xday"]}}]}`: `unknown day "xday"`,
		`{"rules":[{"id":"x","what":{"actions":["teleport"]},"to":{"moon":true}}]}`:       "moon",
	} {
		code, m := f.do("PATCH", "/v1/settings", body)
		if code != 400 || !strings.Contains(errMessage(m), want) {
			t.Errorf("%s: %d %v", body, code, m)
		}
		if settings.Get() != before {
			t.Fatalf("%s changed the registry", body)
		}
	}
	_, m = f.do("GET", "/v1/capabilities", "")
	rules, _ := m["rules"].(map[string]any)
	clock, _ := rules["server_time"].(map[string]any)
	if !reflect.DeepEqual(rules["to"], []any{"regions", "town", "worlds", "zones"}) ||
		!reflect.DeepEqual(rules["when"], []any{"days", "hours"}) || len(rules["days"].([]any)) != 7 ||
		clock["now"] == nil || clock["zone"] == nil {
		t.Fatalf("capabilities %v", rules)
	}
}

// server_name: today's default, changed live, refused when bad, shown in the
// capabilities' "login" (no captcha), kept in the state file over the flag,
// and null puts the flag's back.
func TestControl936ServerName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control-state.json")
	f := newFixture(t, path)
	code, m := f.do("GET", "/v1/settings", "")
	if all, _ := m["settings"].(map[string]any); code != 200 || all["server_name"] != "OpenSRO" {
		t.Fatalf("default %d %v", code, all["server_name"])
	}
	if code, m := f.do("PATCH", "/v1/settings", `{"server_name":"Test Shard"}`); code != 200 ||
		!reflect.DeepEqual(m["changed"], []any{"server_name"}) || settings.Get().ServerName != "Test Shard" {
		t.Fatalf("patch %d %v", code, m)
	}
	_, m = f.do("GET", "/v1/capabilities", "")
	if login, _ := m["login"].(map[string]any); login["server_name"] != "Test Shard" || login["captcha"] != false {
		t.Fatalf("login %v", m["login"])
	}
	// The whisper's default sender is the live name when no hook is given.
	if got := (&Server{}).serverName(); got != "Test Shard" {
		t.Fatalf("default sender %q", got)
	}
	if got := (&Server{deps: Deps{ServerName: func() string { return "Hooked" }}}).serverName(); got != "Hooked" {
		t.Fatalf("hooked sender %q", got)
	}
	before := settings.Get()
	for _, bad := range []string{`""`, `" x"`, `"a\u0007b"`, `"` + strings.Repeat("n", settings.MaxServerNameBytes+1) + `"`, `7`} {
		if code, _ := f.do("PATCH", "/v1/settings", `{"server_name":`+bad+`}`); code != 400 || settings.Get() != before {
			t.Errorf("%s: %d", bad, code)
		}
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"server_name": "Test Shard"`) && !strings.Contains(string(b), `"server_name":"Test Shard"`) {
		t.Fatalf("the file:\n%s", b)
	}
	// A restart over another flag value: the file's name wins.
	settings.Reset()
	if _, err := settings.Update(func(s *settings.Settings) { s.ServerName = "From Flag" }); err != nil {
		t.Fatal(err)
	}
	f2 := newFixtureKeep(t, path)
	if g := settings.Get().ServerName; g != "Test Shard" {
		t.Fatalf("after the restart %q", g)
	}
	if code, m := f2.do("PATCH", "/v1/settings", `{"server_name":null}`); code != 200 || settings.Get().ServerName != "From Flag" {
		t.Fatalf("null %d %v %q", code, m, settings.Get().ServerName)
	}
}
