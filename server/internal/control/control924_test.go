package control

// Round 924: the write routes over httptest, their game hooks faked (the
// session layer's hooks are tested in internal/session control924_test.go):
// the opt-in model (three groups on, three off by default, the disabled
// list winning), each route's 200, 400, 403, 404 and 409, what reaches the
// hook, the events and the audit line, a request_id's replay and its reuse
// for another request, a disband retried after the guild is gone, and no
// token in any answer or log line.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// fakeWrites924 answers each hook from the request and keeps what it was
// asked; err, when set, is every hook's answer.
type fakeWrites924 struct {
	mu        sync.Mutex
	f         *fixture923
	chars     []CharacterPatch
	takes     []TakeRequest
	gives     []StorageGiveRequest
	guildPats []GuildPatch
	manages   []GuildManageRequest
	unions    []UnionManageRequest
	err       error
}

func (w *fakeWrites924) hooks() *Writes {
	return &Writes{
		Character: func(_ context.Context, r CharacterPatch) (CharacterPatchResult, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.chars = append(w.chars, r)
			if w.err != nil {
				return CharacterPatchResult{}, w.err
			}
			out := CharacterPatchResult{Source: "live", CharacterID: r.CharacterID, Name: r.Name, Account: "alice",
				Values: CharacterValues{Level: 12, Gold: 1234}}
			if r.Level != nil && r.Level.Set != nil {
				out.Values.Level = int(*r.Level.Set)
				out.Changes = []events.Change{{Field: "level", From: 12, To: out.Values.Level}}
			}
			return out, nil
		},
		TakeItem: func(_ context.Context, r TakeRequest) (TakeResult, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.takes = append(w.takes, r)
			if w.err != nil {
				return TakeResult{}, w.err
			}
			out := TakeResult{Container: r.Container, Slot: r.Slot, RefID: item923Potion, Code: "ITEM_TEST_POTION", Count: max(r.Count, 1),
				Gold: r.Gold, GoldLeft: 100}
			switch r.Container {
			case "inventory", "equipment":
				out.Character, out.Source = r.Owner, "stored"
			case "storage":
				out.Account = r.Owner
			case "guild_storage":
				out.Guild = &events.Ref{ID: r.GuildID, Name: r.Owner}
			}
			return out, nil
		},
		StorageGive: func(_ context.Context, r StorageGiveRequest) (StorageGiveResult, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.gives = append(w.gives, r)
			if w.err != nil {
				return StorageGiveResult{}, w.err
			}
			out := StorageGiveResult{Container: r.Container, RefID: item923Potion, Code: "ITEM_TEST_POTION", Count: r.Count, Plus: r.Plus,
				Slots: []int{0}, Gold: r.Gold, GoldAfter: 500 + r.Gold}
			if r.Container == "storage" {
				out.Account = r.Owner
			} else {
				out.Guild = &events.Ref{ID: r.GuildID, Name: r.Owner}
			}
			return out, nil
		},
		Guild: func(_ context.Context, r GuildPatch) (GuildPatchResult, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.guildPats = append(w.guildPats, r)
			if w.err != nil {
				return GuildPatchResult{}, w.err
			}
			out := GuildPatchResult{Guild: events.Ref{ID: r.GuildID, Name: "Lions"}, Values: GuildValues{Name: "Lions", Level: 1}, Told: 1}
			if r.Name != nil {
				out.Guild.Name, out.Values.Name = *r.Name, *r.Name
				out.Changes = []events.Change{{Field: "name", From: "Lions", To: *r.Name}}
			}
			return out, nil
		},
		GuildManage: func(ctx context.Context, r GuildManageRequest) (GuildManageResult, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.manages = append(w.manages, r)
			if w.err != nil {
				return GuildManageResult{}, w.err
			}
			out := GuildManageResult{Guild: events.Ref{ID: r.GuildID, Name: "Lions"}, Character: r.Character, Told: 1}
			switch r.Op {
			case OpMaster:
				out.From, out.To = "Aria", r.Character
			case OpDisband:
				// As the game does: the guild is gone after.
				was, err := w.f.guilds.Disband(ctx, r.GuildID)
				if err != nil {
					return out, err
				}
				out.Members, out.UnionID = len(was.Members), w.f.union
			}
			return out, nil
		},
		UnionManage: func(_ context.Context, r UnionManageRequest) (UnionManageResult, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.unions = append(w.unions, r)
			if w.err != nil {
				return UnionManageResult{}, w.err
			}
			out := UnionManageResult{UnionID: r.UnionID}
			switch r.Op {
			case OpRemove:
				out.Guild, out.Broken = &events.Ref{ID: r.GuildID, Name: "Tigers"}, true
			case OpLeader:
				out.From, out.To = &events.Ref{ID: 1, Name: "Lions"}, &events.Ref{ID: r.GuildID, Name: "Tigers"}
				out.Guilds = []events.Ref{*out.To, *out.From}
			case OpDisband:
				out.Broken = true
			}
			return out, nil
		},
	}
}

type fixture924 struct {
	*fixture923
	w  *fakeWrites924
	ev *events.Log
}

func newFixture924(t *testing.T) *fixture924 {
	t.Helper()
	w := &fakeWrites924{}
	ev := events.New(256)
	f := newFixture923With(t, true, func(f *fixture923, d *Deps) {
		w.f = f
		d.Writes, d.Events = w.hooks(), ev
	})
	return &fixture924{fixture923: f, w: w, ev: ev}
}

// do sends method path with body (nil: none) and the token.
func (f *fixture924) do(method, path string, body any) (int, map[string]any, http.Header) {
	f.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		must(f.t, err)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, f.srv.URL+path, rd)
	must(f.t, err)
	req.Header.Set("Authorization", "Bearer "+secret906)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	must(f.t, err)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(raw), secret906) {
		f.t.Fatalf("%s %s: the token is in the answer", method, path)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		f.t.Fatalf("%s %s: not a JSON object: %q", method, path, raw)
	}
	return resp.StatusCode, m, resp.Header
}

// events are the feed's events of kind.
func (f *fixture924) events(kind string) []events.Event {
	page, _ := f.ev.Read(0, "", 1000)
	var out []events.Event
	for _, e := range page.Events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func enable924(t *testing.T, groups ...string) {
	t.Helper()
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlEnabledRoutes = settings.RouteList(groups...) }); err != nil {
		t.Fatal(err)
	}
}

// The opt-in model: characters.write, storage.write and guilds.write on;
// items.take, guilds.manage and unions.manage off until named in
// control_enabled_routes (403 naming the setting, the hook never called);
// control_disabled_routes wins; an unknown name is refused.
func TestControl924OptIn(t *testing.T) {
	f := newFixture924(t)
	code, m := f.get("/v1/capabilities")
	if code != 200 {
		t.Fatalf("capabilities %d %v", code, m)
	}
	routes, groups := m["routes"].(map[string]any), m["groups"].(map[string]any)
	want := map[string]string{"characters.write": "on", "storage.write": "on", "guilds.write": "on",
		"items.take": "off_by_default", "guilds.manage": "off_by_default", "unions.manage": "off_by_default"}
	for g, state := range want {
		gj := groups[g].(map[string]any)
		if gj["state"] != state || routes[g] != (state == "on") {
			t.Errorf("%s: %v / %v", g, gj, routes[g])
		}
		if def := map[bool]string{true: "on", false: "off"}[state == "on"]; gj["default"] != def {
			t.Errorf("%s default %v", g, gj["default"])
		}
	}
	if e := m["enabled"].([]any); len(e) != 0 {
		t.Fatalf("enabled %v", e)
	}
	off := []struct{ method, path string }{
		{"DELETE", "/v1/characters/Aria/items/inventory/1"},
		{"DELETE", "/v1/accounts/alice/storage/items/0"},
		{"DELETE", "/v1/guilds/Lions/storage/items/0"},
		{"DELETE", "/v1/guilds/Lions/members/Cyra"},
		{"POST", "/v1/guilds/Lions/master"},
		{"DELETE", "/v1/guilds/Lions"},
		{"DELETE", "/v1/unions/1/guilds/Tigers"},
		{"POST", "/v1/unions/1/leader"},
		{"DELETE", "/v1/unions/1"},
	}
	for _, r := range off {
		var body any
		if r.method == "POST" {
			body = map[string]any{}
		}
		if code, m, _ := f.do(r.method, r.path, body); code != 403 || errCode(m) != "disabled" ||
			!strings.Contains(errMessage(m), "control_enabled_routes") {
			t.Errorf("%s %s: %d %v", r.method, r.path, code, m)
		}
	}
	// A negative gold on a give route is a take: items.take's.
	if code, m, _ := f.do("POST", "/v1/accounts/alice/storage/items", map[string]any{"gold": -5}); code != 403 ||
		!strings.Contains(errMessage(m), "items.take") {
		t.Errorf("gold take while off: %d %v", code, m)
	}
	if len(f.w.takes)+len(f.w.manages)+len(f.w.unions) != 0 {
		t.Fatal("a hook ran for a route that is off")
	}
	// GET on a path a write shares stays the reads'.
	if code, _ := f.get("/v1/guilds/Lions"); code != 200 {
		t.Fatalf("GET /v1/guilds/Lions %d", code)
	}

	enable924(t, "items.take", "GUILDS.manage")
	_, m = f.get("/v1/capabilities")
	groups = m["groups"].(map[string]any)
	if groups["items.take"].(map[string]any)["state"] != "on" || groups["guilds.manage"].(map[string]any)["state"] != "on" ||
		groups["unions.manage"].(map[string]any)["state"] != "off_by_default" {
		t.Fatalf("after turning two on: %v", groups)
	}
	if e := m["enabled"].([]any); len(e) != 2 || e[0] != "guilds.manage" || e[1] != "items.take" {
		t.Fatalf("enabled %v", e)
	}
	if code, m, _ := f.do("DELETE", "/v1/characters/Aria/items/inventory/1", nil); code != 200 {
		t.Fatalf("take once on: %d %v", code, m)
	}
	// The disabled list wins.
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList("items.take") }); err != nil {
		t.Fatal(err)
	}
	if code, m, _ := f.do("DELETE", "/v1/characters/Aria/items/inventory/1", nil); code != 403 ||
		!strings.Contains(errMessage(m), "control_disabled_routes") {
		t.Fatalf("disabled and enabled: %d %v", code, m)
	}
	_, m = f.get("/v1/capabilities")
	if s := m["groups"].(map[string]any)["items.take"].(map[string]any)["state"]; s != "disabled" {
		t.Fatalf("state %v", s)
	}
	// A default-on group turned off.
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList("characters.write") }); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{"gold": map[string]any{"add": 1}}); code != 403 {
		t.Fatalf("characters.write off: %d", code)
	}
	if code, _ := f.get("/v1/characters/Aria"); code != 200 {
		t.Fatal("the read went with the write")
	}
	// Unknown names are refused, as the disabled list's are.
	for _, bad := range []string{"items.takes", "nope"} {
		if _, err := settings.Update(func(s *settings.Settings) { s.ControlEnabledRoutes = settings.RouteList(bad) }); err == nil ||
			!strings.Contains(err.Error(), "control enabled routes") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// PATCH /v1/characters/{name}: the hook gets the parsed change; the answer,
// the event and the audit; 400s naming the field; 404; a hook's 409; the
// replay of a request_id and its reuse for another body; a gold decrease
// marked as not allowed while items.take is off.
func TestControl924CharacterPatch(t *testing.T) {
	f := newFixture924(t)
	code, m, _ := f.do("PATCH", "/v1/characters/aria", map[string]any{"level": map[string]any{"set": 20},
		"gold": map[string]any{"add": -10}, "position": map[string]any{"region": 25000, "x": 10, "z": 20}, "request_id": "r-1"})
	if code != 200 || m["source"] != "live" || m["character"] != "Aria" || m["request_id"] != "r-1" {
		t.Fatalf("patch %d %v", code, m)
	}
	if v := m["values"].(map[string]any); v["level"] != 20.0 {
		t.Fatalf("values %v", v)
	}
	if len(f.w.chars) != 1 {
		t.Fatalf("%d calls", len(f.w.chars))
	}
	got := f.w.chars[0]
	if got.Name != "Aria" || *got.Level.Set != 20 || *got.Gold.Add != -10 || got.GoldTake || got.Position == nil ||
		got.Position.Region != 25000 || got.Position.HasY || got.Claim == "" {
		t.Fatalf("hook got %+v", got)
	}
	ev := f.events(events.KindCharacterChanged)
	if len(ev) != 1 || ev[0].By != "control:panel" || ev[0].RequestID != "r-1" || ev[0].Character != "Aria" ||
		ev[0].Source != "live" || len(ev[0].Changes) != 1 || ev[0].Changes[0].Field != "level" {
		t.Fatalf("events %+v", ev)
	}
	if !strings.Contains(f.log.String(), `what=character target="character Aria"`) {
		t.Fatalf("audit %q", f.log.String())
	}
	// The same request again: the first answer, the hook not called.
	code, m2, h := f.do("PATCH", "/v1/characters/aria", map[string]any{"level": map[string]any{"set": 20},
		"gold": map[string]any{"add": -10}, "position": map[string]any{"region": 25000, "x": 10, "z": 20}, "request_id": "r-1"})
	if code != 200 || h.Get("Idempotent-Replay") != "true" || len(f.w.chars) != 1 || m2["values"] == nil {
		t.Fatalf("replay %d %v %v", code, h, m2)
	}
	// The id with another request: refused.
	if code, m, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{"level": map[string]any{"set": 21}, "request_id": "r-1"}); code != 409 {
		t.Fatalf("reuse %d %v", code, m)
	}
	// items.take on: the hook is told a decrease may go.
	enable924(t, "items.take")
	f.do("PATCH", "/v1/characters/Aria", map[string]any{"gold": map[string]any{"set": 0}})
	if !f.w.chars[len(f.w.chars)-1].GoldTake {
		t.Fatal("GoldTake not set with items.take on")
	}
	position := map[string]any{"position": "town"}
	if code, _, _ := f.do("PATCH", "/v1/characters/Aria", position); code != 200 || !f.w.chars[len(f.w.chars)-1].Position.Town {
		t.Fatalf("town %d", code)
	}

	calls := len(f.w.chars)
	for _, c := range []struct {
		body  any
		field string
	}{
		{map[string]any{}, "at least one"},
		{map[string]any{"level": 5}, "level"},
		{map[string]any{"level": map[string]any{"set": 5, "add": 1}}, "level"},
		{map[string]any{"exp": map[string]any{}}, "exp"},
		{map[string]any{"sp": map[string]any{"set": -1}}, "sp"},
		{map[string]any{"gold": map[string]any{"set": "lots"}}, ""},
		{map[string]any{"stat_points": map[string]any{"add": 1.5}}, ""},
		{map[string]any{"position": "home"}, "position"},
		{map[string]any{"position": map[string]any{"region": 1, "x": 1}}, "position"},
		{map[string]any{"position": map[string]any{"region": 1, "x": 1, "z": 1, "w": 2}}, "position"},
		{map[string]any{"levels": map[string]any{"set": 1}}, "levels"},
		{map[string]any{"level": map[string]any{"set": 2}, "request_id": strings.Repeat("x", 300)}, "request_id"},
	} {
		code, m, _ := f.do("PATCH", "/v1/characters/Aria", c.body)
		if code != 400 || !strings.Contains(errMessage(m), c.field) {
			t.Errorf("%v: %d %v", c.body, code, m)
		}
	}
	if len(f.w.chars) != calls {
		t.Fatal("a 400 reached the hook")
	}
	if code, m, _ := f.do("PATCH", "/v1/characters/Nobody", map[string]any{"level": map[string]any{"set": 2}}); code != 404 {
		t.Fatalf("404: %d %v", code, m)
	}
	f.w.err = RefusedAs("position_not_kept", "this server keeps no position")
	code, m, _ = f.do("PATCH", "/v1/characters/Bram", map[string]any{"position": "town"})
	if code != 409 || errCode(m) != "position_not_kept" {
		t.Fatalf("409: %d %v", code, m)
	}
	if !strings.Contains(f.log.String(), "result=refused") {
		t.Fatalf("refusal not audited: %q", f.log.String())
	}
	f.w.err = errors.New("boom")
	if code, _, _ := f.do("PATCH", "/v1/characters/Bram", map[string]any{"position": "town"}); code != 500 {
		t.Fatalf("500: %d", code)
	}
	if strings.Contains(f.log.String(), secret906) {
		t.Fatal("the token is in the log")
	}
}

// The takes: each container's path and what reaches the hook (job_slot is
// equipment slot 8), the answer and the event (item_taken for a
// character's, storage_changed for a storage's), the 400s, 404s, a hook's
// 409, the replay of a ?request_id, and a negative gold give as a take.
func TestControl924Takes(t *testing.T) {
	f := newFixture924(t)
	enable924(t, "items.take")
	code, m, _ := f.do("DELETE", "/v1/characters/Aria/items/inventory/13?count=2&request_id=t-1", nil)
	if code != 200 || m["container"] != "inventory" || m["character"] != "Aria" || m["slot"] != 13.0 {
		t.Fatalf("bag take %d %v", code, m)
	}
	rm := m["removed"].(map[string]any)
	if rm["ref_id"] != float64(item923Potion) || rm["code"] != "ITEM_TEST_POTION" || rm["count"] != 2.0 {
		t.Fatalf("removed %v", rm)
	}
	if r := f.w.takes[0]; r.Container != "inventory" || r.Slot != 13 || r.Count != 2 || r.Owner != "Aria" || r.Claim == "" {
		t.Fatalf("hook got %+v", r)
	}
	ev := f.events(events.KindItemTaken)
	if len(ev) != 1 || ev[0].Item == nil || ev[0].Item.Count != 2 || ev[0].Slot == nil || *ev[0].Slot != 13 ||
		ev[0].RequestID != "t-1" || ev[0].By != "control:panel" || ev[0].Container != "inventory" {
		t.Fatalf("event %+v", ev)
	}
	if _, _, h := f.do("DELETE", "/v1/characters/Aria/items/inventory/13?count=2&request_id=t-1", nil); h.Get("Idempotent-Replay") != "true" ||
		len(f.w.takes) != 1 {
		t.Fatal("the take ran twice")
	}
	// The job slot, equipment, the bag's other name.
	f.do("DELETE", "/v1/characters/Aria/items/job_slot/8", nil)
	f.do("DELETE", "/v1/characters/Aria/items/equipment/6", nil)
	f.do("DELETE", "/v1/characters/Aria/items/bag/14", nil)
	if r := f.w.takes[1:]; len(r) != 3 || r[0].Container != "equipment" || r[0].Slot != 8 || r[1].Container != "equipment" ||
		r[1].Slot != 6 || r[2].Container != "inventory" || r[2].Count != 0 {
		t.Fatalf("hook got %+v", r)
	}
	// Account and guild storage.
	code, m, _ = f.do("DELETE", "/v1/accounts/alice/storage/items/0", nil)
	if code != 200 || m["account"] != "alice" || m["refreshed"] != 0.0 {
		t.Fatalf("storage take %d %v", code, m)
	}
	code, m, _ = f.do("DELETE", "/v1/guilds/"+itoa(f.ids["Lions"])+"/storage/items/0?count=1", nil)
	if code != 200 || m["guild"].(map[string]any)["name"] != "Lions" {
		t.Fatalf("guild storage take %d %v", code, m)
	}
	st := f.events(events.KindStorageChanged)
	if len(st) != 2 || st[0].Action != "take" || st[0].Container != "storage" || st[1].Guild == nil || st[1].Guild.Name != "Lions" {
		t.Fatalf("storage events %+v", st)
	}
	// Gold out of a storage: a negative give.
	code, m, _ = f.do("POST", "/v1/guilds/Lions/storage/items", map[string]any{"gold": -40, "request_id": "g-1"})
	last := f.w.takes[len(f.w.takes)-1]
	if code != 200 || m["gold"] != 40.0 || m["gold_left"] != 100.0 || last.Gold != 40 || last.Container != "guild_storage" {
		t.Fatalf("gold take %d %v %+v", code, m, last)
	}
	if st := f.events(events.KindStorageChanged); *st[len(st)-1].Gold != -40 {
		t.Fatalf("gold event %+v", st[len(st)-1])
	}

	calls := len(f.w.takes)
	for _, p := range []string{
		"/v1/characters/Aria/items/pet/1",
		"/v1/characters/Aria/items/avatar/1",
		"/v1/characters/Aria/items/inventory/x",
		"/v1/characters/Aria/items/inventory/256",
		"/v1/characters/Aria/items/inventory/1?count=0",
		"/v1/characters/Aria/items/inventory/1?count=-1",
		"/v1/characters/Aria/items/inventory/1?amount=1",
		"/v1/characters/Aria/items/inventory/1?count=1&count=2",
		"/v1/characters/Aria/items/job_slot/7",
		"/v1/characters/Aria/items/equipment/8",
		"/v1/characters/Aria/items/equipment/13",
		"/v1/accounts/alice/storage/items/-1",
		"/v1/guilds/0/storage/items/1",
	} {
		if code, m, _ := f.do("DELETE", p, nil); code != 400 {
			t.Errorf("%s: %d %v", p, code, m)
		}
	}
	for _, p := range []string{"/v1/characters/Nobody/items/inventory/1", "/v1/accounts/nobody/storage/items/1",
		"/v1/guilds/Nobody/storage/items/1"} {
		if code, m, _ := f.do("DELETE", p, nil); code != 404 {
			t.Errorf("%s: %d %v", p, code, m)
		}
	}
	if len(f.w.takes) != calls {
		t.Fatal("a 400 or 404 reached the hook")
	}
	f.w.err = NotFound("Aria's bag slot 40 is empty")
	if code, _, _ := f.do("DELETE", "/v1/characters/Aria/items/inventory/40", nil); code != 404 {
		t.Fatalf("empty slot %d", code)
	}
	f.w.err = RefusedAs("storage_in_use", "Bram has Lions's guild storage open")
	if code, m, _ := f.do("DELETE", "/v1/guilds/Lions/storage/items/1", nil); code != 409 || errCode(m) != "storage_in_use" {
		t.Fatalf("409 %d %v", code, m)
	}
}

// The gives: an item or gold into an account's and a guild's storage, the
// event, the 400s and 404s, a hook's 409.
func TestControl924Gives(t *testing.T) {
	f := newFixture924(t)
	code, m, _ := f.do("POST", "/v1/accounts/alice/storage/items", map[string]any{"item": "ITEM_TEST_POTION", "count": 5, "request_id": "s-1"})
	if code != 200 || m["account"] != "alice" || m["container"] != "storage" {
		t.Fatalf("give %d %v", code, m)
	}
	if r := f.w.gives[0]; r.Item != "ITEM_TEST_POTION" || r.Count != 5 || r.AccountID == 0 || r.Claim == "" {
		t.Fatalf("hook got %+v", r)
	}
	code, m, _ = f.do("POST", "/v1/guilds/Lions/storage/items", map[string]any{"item": item923Sword, "plus": 3})
	if code != 200 || m["guild"].(map[string]any)["name"] != "Lions" || f.w.gives[1].Item != itoa(item923Sword) ||
		f.w.gives[1].Count != 1 || f.w.gives[1].Plus != 3 {
		t.Fatalf("guild give %d %v %+v", code, m, f.w.gives[1])
	}
	code, m, _ = f.do("POST", "/v1/accounts/alice/storage/items", map[string]any{"gold": 250})
	if code != 200 || m["gold"] != 250.0 || m["gold_after"] != 750.0 {
		t.Fatalf("gold give %d %v", code, m)
	}
	ev := f.events(events.KindStorageChanged)
	if len(ev) != 3 || ev[0].Action != "give" || ev[0].Item == nil || ev[0].Item.Count != 5 || ev[0].RequestID != "s-1" ||
		ev[2].Gold == nil || *ev[2].Gold != 250 {
		t.Fatalf("events %+v", ev)
	}
	if !strings.Contains(f.log.String(), `what=give target="account alice"`) {
		t.Fatalf("audit %q", f.log.String())
	}
	calls := len(f.w.gives)
	for _, b := range []any{
		map[string]any{},
		map[string]any{"item": 0},
		map[string]any{"item": "X", "count": 0},
		map[string]any{"item": "X", "plus": -1},
		map[string]any{"item": "X", "gold": 5},
		map[string]any{"gold": 0},
		map[string]any{"gold": "5"},
	} {
		if code, m, _ := f.do("POST", "/v1/accounts/alice/storage/items", b); code != 400 {
			t.Errorf("%v: %d %v", b, code, m)
		}
	}
	if code, _, _ := f.do("POST", "/v1/accounts/nobody/storage/items", map[string]any{"gold": 1}); code != 404 {
		t.Errorf("no account: %d", code)
	}
	if code, _, _ := f.do("POST", "/v1/guilds/Nobody/storage/items", map[string]any{"gold": 1}); code != 404 {
		t.Errorf("no guild: %d", code)
	}
	if len(f.w.gives) != calls {
		t.Fatal("a 400 or 404 reached the hook")
	}
	f.w.err = RefusedAs("storage_full", "no room")
	if code, m, _ := f.do("POST", "/v1/accounts/alice/storage/items", map[string]any{"item": "X"}); code != 409 || errCode(m) != "storage_full" {
		t.Fatalf("409 %d %v", code, m)
	}
	// storage.write turned off.
	f.w.err = nil
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList("storage.write") }); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := f.do("POST", "/v1/accounts/alice/storage/items", map[string]any{"gold": 1}); code != 403 {
		t.Fatalf("storage.write off %d", code)
	}
}

// The guild routes: the PATCH and its event; the member kick, the master
// change and the disband with guilds.manage on, their events; a disband
// retried after the guild is gone answers the first answer; the 400s, 404s
// and a hook's 409.
func TestControl924Guilds(t *testing.T) {
	f := newFixture924(t)
	code, m, _ := f.do("PATCH", "/v1/guilds/Lions", map[string]any{"name": "  Pumas ", "notice": map[string]any{"title": "a", "body": "b"},
		"level": map[string]any{"add": 1}, "gp": map[string]any{"set": 10}, "storage_gold": map[string]any{"add": -5}})
	if code != 200 || m["guild"].(map[string]any)["name"] != "Pumas" || m["told"] != 1.0 {
		t.Fatalf("patch %d %v", code, m)
	}
	if r := f.w.guildPats[0]; *r.Name != "Pumas" || r.Notice.Title != "a" || *r.Level.Add != 1 || *r.GP.Set != 10 ||
		*r.StorageGold.Add != -5 || r.GoldTake {
		t.Fatalf("hook got %+v", r)
	}
	if ev := f.events(events.KindGuildChanged); len(ev) != 1 || ev[0].Guild == nil || ev[0].Guild.Name != "Pumas" ||
		ev[0].Changes[0].Field != "name" {
		t.Fatalf("events %+v", ev)
	}
	for _, b := range []any{map[string]any{}, map[string]any{"name": " "}, map[string]any{"level": 3},
		map[string]any{"gp": map[string]any{"set": 1, "add": 1}}, map[string]any{"leader": "x"}} {
		if code, m, _ := f.do("PATCH", "/v1/guilds/Lions", b); code != 400 {
			t.Errorf("%v: %d %v", b, code, m)
		}
	}
	if code, _, _ := f.do("PATCH", "/v1/guilds/Nobody", map[string]any{"name": "Abc"}); code != 404 {
		t.Errorf("404 %d", code)
	}
	f.w.err = RefusedAs("name_taken", "another guild is named Tigers")
	if code, m, _ := f.do("PATCH", "/v1/guilds/Lions", map[string]any{"name": "Tigers"}); code != 409 || errCode(m) != "name_taken" {
		t.Fatalf("409 %d %v", code, m)
	}
	f.w.err = nil

	enable924(t, "guilds.manage")
	lions := itoa(f.ids["Lions"])
	code, m, _ = f.do("DELETE", "/v1/guilds/"+lions+"/members/Cyra?request_id=k-1", nil)
	if code != 200 || m["op"] != "kick" || m["character"] != "Cyra" {
		t.Fatalf("kick %d %v", code, m)
	}
	if r := f.w.manages[0]; r.Op != OpKick || r.CharacterID != f.ids["Cyra"] || r.GuildID != f.ids["Lions"] {
		t.Fatalf("hook got %+v", r)
	}
	if ev := f.events(events.KindGuildMemberKicked); len(ev) != 1 || ev[0].Character != "Cyra" || ev[0].RequestID != "k-1" {
		t.Fatalf("kick events %+v", ev)
	}
	code, m, _ = f.do("POST", "/v1/guilds/Lions/master", map[string]any{"character": "cyra"})
	if code != 200 || m["from"] != "Aria" || m["to"] != "Cyra" {
		t.Fatalf("master %d %v", code, m)
	}
	if ev := f.events(events.KindGuildMasterChanged); len(ev) != 1 || ev[0].Changes[0].To != "Cyra" {
		t.Fatalf("master events %+v", ev)
	}
	for _, b := range []any{map[string]any{}, map[string]any{"character": " "}, map[string]any{"character": 5}} {
		if code, m, _ := f.do("POST", "/v1/guilds/Lions/master", b); code != 400 {
			t.Errorf("%v: %d %v", b, code, m)
		}
	}
	if code, _, _ := f.do("POST", "/v1/guilds/Lions/master", map[string]any{"character": "Nobody"}); code != 404 {
		t.Errorf("404 %d", code)
	}
	if code, _, _ := f.do("DELETE", "/v1/guilds/Lions/members/Nobody", nil); code != 404 {
		t.Errorf("404 %d", code)
	}
	f.w.err = RefusedAs("is_master", "Aria is the master")
	if code, m, _ := f.do("DELETE", "/v1/guilds/Lions/members/Aria", nil); code != 409 || errCode(m) != "is_master" {
		t.Fatalf("409 %d %v", code, m)
	}
	f.w.err = nil

	// The disband, then its retry once the guild is gone.
	code, m, _ = f.do("DELETE", "/v1/guilds/Lions?request_id=d-1", nil)
	if code != 200 || m["op"] != "disband" || m["members"] != 2.0 || m["union_id"] != float64(f.union) {
		t.Fatalf("disband %d %v", code, m)
	}
	code, m2, h := f.do("DELETE", "/v1/guilds/Lions?request_id=d-1", nil)
	if code != 200 || h.Get("Idempotent-Replay") != "true" || m2["members"] != 2.0 {
		t.Fatalf("disband retry %d %v", code, m2)
	}
	if code, _, _ := f.do("DELETE", "/v1/guilds/Lions?request_id=d-2", nil); code != 404 {
		t.Fatalf("another id for a gone guild: %d", code)
	}
	if ev := f.events(events.KindGuildDisbanded); len(ev) != 1 || ev[0].UnionID != f.union || ev[0].Guild.Name != "Lions" {
		t.Fatalf("disband events %+v", ev)
	}
}

// The union routes with unions.manage on: a guild put out (by id or name),
// the leader change (the guild by id or by name), the disband; their
// union_changed events; the 400s and 404s.
func TestControl924Unions(t *testing.T) {
	f := newFixture924(t)
	enable924(t, "unions.manage")
	u := itoa(f.union)
	code, m, _ := f.do("DELETE", "/v1/unions/"+u+"/guilds/Tigers", nil)
	if code != 200 || m["op"] != "remove" || m["broken"] != true || !strings.Contains(m["message"].(string), "broken") {
		t.Fatalf("remove %d %v", code, m)
	}
	code, m, _ = f.do("POST", "/v1/unions/"+u+"/leader", map[string]any{"guild": "Tigers", "request_id": "l-1"})
	if code != 200 || m["to"].(map[string]any)["name"] != "Tigers" || len(m["guilds"].([]any)) != 2 {
		t.Fatalf("leader %d %v", code, m)
	}
	f.do("POST", "/v1/unions/"+u+"/leader", map[string]any{"guild": f.ids["Tigers"]})
	if r := f.w.unions; len(r) != 3 || r[1].GuildID != f.ids["Tigers"] || r[2].GuildID != f.ids["Tigers"] || r[1].Op != OpLeader {
		t.Fatalf("hook got %+v", r)
	}
	code, m, _ = f.do("DELETE", "/v1/unions/"+u, nil)
	if code != 200 || m["op"] != "disband" || m["broken"] != true {
		t.Fatalf("disband %d %v", code, m)
	}
	ev := f.events(events.KindUnionChanged)
	if len(ev) != 4 || ev[0].Code != "guild_removed" || ev[1].Code != "leader_changed" || ev[1].RequestID != "l-1" ||
		ev[1].Changes[0].Field != "leader" || ev[3].Code != "disbanded" || ev[3].UnionID != f.union {
		t.Fatalf("events %+v", ev)
	}
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"DELETE", "/v1/unions/0", nil},
		{"DELETE", "/v1/unions/x/guilds/Tigers", nil},
		{"POST", "/v1/unions/" + u + "/leader", map[string]any{}},
		{"POST", "/v1/unions/" + u + "/leader", map[string]any{"guild": true}},
		{"DELETE", "/v1/unions/" + u + "?force=1", nil},
	} {
		if code, m, _ := f.do(c.method, c.path, c.body); code != 400 {
			t.Errorf("%s %s: %d %v", c.method, c.path, code, m)
		}
	}
	if code, _, _ := f.do("POST", "/v1/unions/"+u+"/leader", map[string]any{"guild": "Nobody"}); code != 404 {
		t.Errorf("404 %d", code)
	}
	if code, _, _ := f.do("DELETE", "/v1/unions/"+u+"/guilds/Nobody", nil); code != 404 {
		t.Errorf("404 %d", code)
	}
	f.w.err = RefusedAs("union_leader_guild", "Lions leads the union")
	if code, m, _ := f.do("DELETE", "/v1/unions/"+u+"/guilds/Lions", nil); code != 409 || errCode(m) != "union_leader_guild" {
		t.Fatalf("409 %d %v", code, m)
	}
	if strings.Contains(f.log.String(), secret906) {
		t.Fatal("the token is in the log")
	}
}

// Without hooks (a build that wires none) the write routes answer 503 and
// the capabilities say false.
func TestControl924NoHooks(t *testing.T) {
	f := newFixture923(t, true)
	enable924(t, "items.take", "guilds.manage", "unions.manage")
	_, m := f.get("/v1/capabilities")
	routes := m["routes"].(map[string]any)
	for _, g := range []string{"characters.write", "storage.write", "guilds.write", "items.take", "guilds.manage", "unions.manage"} {
		if routes[g] != false || m["groups"].(map[string]any)[g].(map[string]any)["state"] != "unavailable" {
			t.Errorf("%s: %v", g, m["groups"].(map[string]any)[g])
		}
	}
	f4 := &fixture924{fixture923: f}
	if code, m, _ := f4.do("PATCH", "/v1/characters/Aria", map[string]any{"level": map[string]any{"set": 2}}); code != 503 {
		t.Fatalf("no hook %d %v", code, m)
	}
	if code, _, _ := f4.do("DELETE", "/v1/unions/1", nil); code != 503 {
		t.Fatalf("no hook %d", code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
