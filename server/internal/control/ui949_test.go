package control

// Round 949: the UI hook's routes over HTTP against a fake game side -- the
// menu, a window and a HUD line to one player, the answers' shapes, the
// 400s naming a limit, the 409s, the groups, the capabilities, the audit.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/uihook"
)

// fakeUI949: Aria (alice) can show the hook, Bram (bob) cannot, nobody else
// is in the world.
type fakeUI949 struct {
	menu    []uihook.Entry
	windows map[string][]byte
	hud     map[string]uihook.HudLine
}

func (g *fakeUI949) find(character string) (UIWho, error) {
	switch strings.ToLower(character) {
	case "aria":
		return UIWho{Character: "Aria", Account: "alice"}, nil
	case "bram":
		return UIWho{Character: "Bram", Account: "bob"}, RefusedAs("ui_unsupported", "Bram's client cannot show the UI hook")
	}
	return UIWho{}, RefusedAs("not_in_world", "no character named "+character+" is in the world")
}

func (g *fakeUI949) hooks() *UI {
	return &UI{
		SetMenu: func(e []uihook.Entry) int { g.menu = e; return 1 },
		Menu:    func() []uihook.Entry { return g.menu },
		Clients: func() int { return 1 },
		Window: func(character, id string, doc *uihook.Doc, wire []byte) (UIWho, bool, error) {
			who, err := g.find(character)
			if err != nil {
				return who, false, err
			}
			_, had := g.windows[id]
			if !had && len(g.windows) >= uihook.MaxWindows {
				return who, false, OverLimit("limit windows_per_player: 8")
			}
			g.windows[id] = wire
			return who, had, nil
		},
		Close: func(character, id string) (UIWho, error) {
			who, err := g.find(character)
			if err != nil {
				return who, err
			}
			if _, ok := g.windows[id]; !ok {
				return who, NotFound("no window " + id)
			}
			delete(g.windows, id)
			return who, nil
		},
		Hud: func(character, id string, l uihook.HudLine) (UIWho, bool, error) {
			who, err := g.find(character)
			if err != nil {
				return who, false, err
			}
			_, had := g.hud[id]
			g.hud[id] = l
			return who, had, nil
		},
		HudOff: func(character, id string) (UIWho, error) {
			who, err := g.find(character)
			if err != nil {
				return who, err
			}
			if _, ok := g.hud[id]; !ok {
				return who, NotFound("no line " + id)
			}
			delete(g.hud, id)
			return who, nil
		},
		Player: func(character string) (UIPlayer, error) {
			who, err := g.find(character)
			if err != nil && who.Character == "" {
				return UIPlayer{}, err
			}
			p := UIPlayer{Character: who.Character, Account: who.Account}
			if err == nil {
				p.Version = 1
				for id := range g.windows {
					p.Windows = append(p.Windows, id)
				}
			}
			return p, nil
		},
	}
}

func newFixture949(t *testing.T) (*fixture924, *fakeUI949) {
	t.Helper()
	g := &fakeUI949{windows: map[string][]byte{}, hud: map[string]uihook.HudLine{}}
	f := newFixture923With(t, true, func(_ *fixture923, d *Deps) { d.UI = g.hooks() })
	return &fixture924{fixture923: f}, g
}

// raw sends a body as it is.
func (f *fixture924) raw(method, path, body string) (int, map[string]any) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.srv.URL+path, bytes.NewReader([]byte(body)))
	must(f.t, err)
	req.Header.Set("Authorization", "Bearer "+secret906)
	resp, err := http.DefaultClient.Do(req)
	must(f.t, err)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		f.t.Fatalf("%s %s: not a JSON object: %q", method, path, b)
	}
	return resp.StatusCode, m
}

func want949(t *testing.T, what string, code int, m map[string]any, status int, errCode string) {
	t.Helper()
	e, _ := m["error"].(map[string]any)
	if code != status || (errCode != "" && (e == nil || e["code"] != errCode)) {
		t.Fatalf("%s: %d %v, want %d %s", what, code, m, status, errCode)
	}
}

func TestControl949Menu(t *testing.T) {
	f, g := newFixture949(t)
	code, m := f.get("/v1/ui/menu")
	if code != 200 || len(m["entries"].([]any)) != 0 || m["clients"] != 1.0 {
		t.Fatalf("empty menu %d %v", code, m)
	}
	code, m, _ = f.do("PUT", "/v1/ui/menu", map[string]any{"entries": []map[string]string{{"id": "events", "label": "Events"}}})
	if code != 200 || m["reached"] != 1.0 || len(g.menu) != 1 || g.menu[0].Label != "Events" {
		t.Fatalf("put %d %v %v", code, m, g.menu)
	}
	if _, m := f.get("/v1/ui/menu"); len(m["entries"].([]any)) != 1 {
		t.Fatalf("get %v", m)
	}
	// The empty list takes it away; no list at all is a mistake.
	if code, _, _ := f.do("PUT", "/v1/ui/menu", map[string]any{"entries": []any{}}); code != 200 || len(g.menu) != 0 {
		t.Fatalf("clear %d %v", code, g.menu)
	}
	code, m, _ = f.do("PUT", "/v1/ui/menu", map[string]any{})
	want949(t, "no entries", code, m, 400, "bad_request")
	var many []map[string]string
	for i := 0; i < 17; i++ {
		many = append(many, map[string]string{"id": "e" + string(rune('a'+i)), "label": "E"})
	}
	code, m, _ = f.do("PUT", "/v1/ui/menu", map[string]any{"entries": many})
	want949(t, "17 entries", code, m, 400, "over_limit")
	if !strings.HasPrefix(m["error"].(map[string]any)["message"].(string), "limit menu_entries:") {
		t.Fatalf("the message names no limit: %v", m)
	}
	code, m, _ = f.do("PUT", "/v1/ui/menu", map[string]any{"entries": []map[string]string{{"id": "a", "label": "A", "icon": "x"}}})
	want949(t, "unknown field", code, m, 400, "bad_request")
}

const window949 = `{"title":"Events","blocks":[{"kind":"text","text":"Tonight"},{"kind":"buttons","buttons":[{"id":"join","label":"Join"}]}]}`

func TestControl949Windows(t *testing.T) {
	f, g := newFixture949(t)
	code, m := f.raw("PUT", "/v1/players/Aria/ui/windows/events", window949)
	if code != 200 || m["character"] != "Aria" || m["account"] != "alice" || m["replaced"] != false || m["window"] != "events" {
		t.Fatalf("put %d %v", code, m)
	}
	if !strings.HasPrefix(string(g.windows["events"]), `{"title":"Events","blocks":[{"kind":"text","text":"Tonight"}`) {
		t.Fatalf("wire %s", g.windows["events"])
	}
	if code, m = f.raw("PUT", "/v1/players/aria/ui/windows/events", window949); code != 200 || m["replaced"] != true {
		t.Fatalf("replace %d %v", code, m)
	}
	code, m = f.get("/v1/players/Aria/ui")
	if code != 200 || m["ui"] != true || m["version"] != 1.0 || len(m["windows"].([]any)) != 1 || len(m["hud"].([]any)) != 0 {
		t.Fatalf("player %d %v", code, m)
	}

	code, m = f.raw("PUT", "/v1/players/Bram/ui/windows/events", window949)
	want949(t, "Bram", code, m, 409, "ui_unsupported")
	code, m = f.raw("PUT", "/v1/players/Nobody/ui/windows/events", window949)
	want949(t, "Nobody", code, m, 409, "not_in_world")
	code, m = f.get("/v1/players/Nobody/ui")
	want949(t, "Nobody's ui", code, m, 409, "not_in_world")
	code, m = f.raw("PUT", "/v1/players/Aria/ui/windows/a%20b", window949)
	want949(t, "bad id", code, m, 400, "bad_request")
	code, m = f.raw("PUT", "/v1/players/Aria/ui/windows/events", `{"title":"t","blocks":[{"kind":"table","columns":["a"],"rows":[`+
		strings.TrimSuffix(strings.Repeat(`["x"],`, 201), ",")+`]}]}`)
	want949(t, "201 rows", code, m, 400, "over_limit")
	if !strings.HasPrefix(m["error"].(map[string]any)["message"].(string), "limit table_rows:") {
		t.Fatalf("message %v", m)
	}
	code, m = f.raw("PUT", "/v1/players/Aria/ui/windows/events", `{"title":"t","blocks":[{"kind":"input","id":"pw","password":true}]}`)
	want949(t, "a password input", code, m, 400, "bad_request")
	code, m = f.raw("PUT", "/v1/players/Aria/ui/windows/events", `{"title":"t","blocks":[{"kind":"text","text":"`+strings.Repeat("a", 17000)+`"}]}`)
	want949(t, "17000 bytes", code, m, 400, "over_limit")

	for i := 1; i < uihook.MaxWindows; i++ {
		if code, m := f.raw("PUT", "/v1/players/Aria/ui/windows/w"+string(rune('0'+i)), window949); code != 200 {
			t.Fatalf("window %d: %d %v", i, code, m)
		}
	}
	code, m = f.raw("PUT", "/v1/players/Aria/ui/windows/w9", window949)
	want949(t, "ninth", code, m, 400, "over_limit")

	if code, m = f.raw("DELETE", "/v1/players/Aria/ui/windows/events", ""); code != 200 || m["window"] != "events" {
		t.Fatalf("delete %d %v", code, m)
	}
	code, m = f.raw("DELETE", "/v1/players/Aria/ui/windows/events", "")
	want949(t, "delete again", code, m, 404, "not_found")
	code, m = f.raw("POST", "/v1/players/Aria/ui/windows/events", window949)
	if code != 405 {
		t.Fatalf("POST %d %v", code, m)
	}
	// The audit is DEBUG and never carries the window's text.
	log := f.log.String()
	if strings.Contains(log, "Tonight") || !strings.Contains(log, `msg="control API ui"`) {
		t.Fatalf("audit:\n%s", log)
	}
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "control API ui") && !strings.Contains(line, "level=DEBUG") {
			t.Fatalf("an audit line above DEBUG: %s", line)
		}
	}
}

func TestControl949Hud(t *testing.T) {
	f, g := newFixture949(t)
	until := time.Now().Unix() + 600
	code, m, _ := f.do("PUT", "/v1/players/Aria/ui/hud/event", map[string]any{"text": "Event ends in {time}", "until": until})
	if code != 200 || m["hud"] != "event" || m["replaced"] != false || g.hud["event"].Until == nil || *g.hud["event"].Until != until {
		t.Fatalf("put %d %v", code, m)
	}
	code, m, _ = f.do("PUT", "/v1/players/Aria/ui/hud/event", map[string]any{"text": strings.Repeat("h", 81)})
	want949(t, "81 chars", code, m, 400, "over_limit")
	code, m, _ = f.do("PUT", "/v1/players/Aria/ui/hud/event", map[string]any{"text": "x", "until": until + 40*86400})
	want949(t, "40 days", code, m, 400, "over_limit")
	code, m, _ = f.do("PUT", "/v1/players/Aria/ui/hud/event", map[string]any{"text": "x", "colour": "red"})
	want949(t, "unknown field", code, m, 400, "bad_request")
	code, m, _ = f.do("PUT", "/v1/players/Bram/ui/hud/event", map[string]any{"text": "x"})
	want949(t, "Bram", code, m, 409, "ui_unsupported")
	if code, m, _ = f.do("DELETE", "/v1/players/Aria/ui/hud/event", nil); code != 200 {
		t.Fatalf("delete %d %v", code, m)
	}
	code, m, _ = f.do("DELETE", "/v1/players/Aria/ui/hud/event", nil)
	want949(t, "delete again", code, m, 404, "not_found")
}

// The groups: ui.read and ui.write, on by default and listed; ui.write
// turned off answers 403 and leaves the reads.
func TestControl949Groups(t *testing.T) {
	f, _ := newFixture949(t)
	_, m := f.get("/v1/capabilities")
	routes := m["routes"].(map[string]any)
	if routes["ui.read"] != true || routes["ui.write"] != true {
		t.Fatalf("routes %v", routes)
	}
	ui := m["ui"].(map[string]any)
	if ui["version"] != 1.0 || len(ui["kinds"].([]any)) != 6 || ui["clients"] != 1.0 ||
		ui["limits"].(map[string]any)["table_rows"] != 200.0 || ui["limits"].(map[string]any)["hud_lines"] != 4.0 {
		t.Fatalf("ui %v", ui)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList("ui.write") }); err != nil {
		t.Fatal(err)
	}
	code, m := f.raw("PUT", "/v1/players/Aria/ui/windows/events", window949)
	want949(t, "ui.write off", code, m, 403, "")
	code, m, _ = f.do("PUT", "/v1/ui/menu", map[string]any{"entries": []any{}})
	want949(t, "ui.write off, menu", code, m, 403, "")
	if code, _ := f.get("/v1/ui/menu"); code != 200 {
		t.Fatalf("ui.read with ui.write off: %d", code)
	}
	// Without the game side the groups are not offered.
	g := newFixture923With(t, true, nil)
	_, m = g.get("/v1/capabilities")
	if routes := m["routes"].(map[string]any); routes["ui.read"] != false || routes["ui.write"] != false {
		t.Fatalf("no hooks: %v", routes)
	}
	if code, _ := g.get("/v1/ui/menu"); code != 503 && code != 404 {
		t.Fatalf("no hooks: %d", code)
	}
}

func TestControl949AutoEquipMenu(t *testing.T) {
	f, g := newFixture949(t)
	if _, m := f.get("/v1/ui/menu"); m["auto_equip_visibility"] != true {
		t.Fatal(m)
	}
	policy := map[string]any{"grade": "moon", "below_top": 2, "plus": 6, "cleric_rod": true}
	put := func() int {
		code, _, _ := f.do("PUT", "/v1/ui/menu", map[string]any{"entries": []any{map[string]any{"id": "gear", "label": "Gear", "auto_equip": policy}}})
		return code
	}
	if put() != 200 || len(g.menu) != 1 || g.menu[0].AutoEquip == nil || g.menu[0].AutoEquip.BelowTop != 2 {
		t.Fatal(g.menu)
	}
	for key, bad := range map[string]any{"grade": "invalid", "below_top": -1, "plus": 251} {
		old := policy[key]
		policy[key] = bad
		if put() != 400 {
			t.Fatal(key)
		}
		policy[key] = old
	}
}
