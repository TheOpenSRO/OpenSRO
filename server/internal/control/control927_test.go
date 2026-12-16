package control

// Round 927: "local" in GET /v1/characters/{name} (stored: the row's point
// in its own frame; live: the world's) and in an event, sent back as it is
// in PATCH /v1/characters/{name}'s "position", reaches the game as the same
// region and point -- with y when it has one, without when it has none.

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

func TestControl927LocalSentBack(t *testing.T) {
	f := newFixture924(t)
	sendBack := func(what string, local any, want worldmap.Local) {
		t.Helper()
		before := len(f.w.chars)
		if code, m, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{"position": local}); code != 200 {
			t.Fatalf("%s: PATCH %d %v", what, code, m)
		}
		if len(f.w.chars) != before+1 {
			t.Fatalf("%s: the hook was not called", what)
		}
		got := f.w.chars[len(f.w.chars)-1].Position
		if got == nil || got.Town || got.Region != want.Region || got.X != want.X || got.Z != want.Z || got.HasY != (want.Y != nil) ||
			(want.Y != nil && got.Y != *want.Y) {
			t.Fatalf("%s: the game got %+v, want %+v", what, got, want)
		}
	}

	// Bram is stored at world (30, 1, 40) in 97/168's frame: local 990, 920.
	code, m := f.get("/v1/characters/Bram")
	y := 1.0
	bram := worldmap.Local{Region: 25000, X: 990, Y: &y, Z: 920}
	l, _ := m["local"].(map[string]any)
	if code != 200 || l["region"] != 25000.0 || l["x"] != 990.0 || l["y"] != 1.0 || l["z"] != 920.0 || m["x"] != 30.0 || m["z"] != 40.0 {
		t.Fatalf("Bram's local: %d %v", code, m)
	}
	sendBack("Bram's stored local", l, bram)

	// Aria is live: the world's local, whatever her row says.
	y2 := 2.0
	aria := worldmap.Local{Region: 25001, X: 5.5, Y: &y2, Z: 1900.25}
	lv := f.live[f.ids["Aria"]]
	lv.Local = &aria
	f.live[f.ids["Aria"]] = lv
	_, m = f.get("/v1/characters/Aria")
	l, _ = m["local"].(map[string]any)
	if l["region"] != 25001.0 || l["x"] != 5.5 || l["y"] != 2.0 || l["z"] != 1900.25 {
		t.Fatalf("Aria's live local: %v", m)
	}
	sendBack("Aria's live local", l, aria)
	// Live where a write could send no one (an instance): null.
	lv.Local = nil
	f.live[f.ids["Aria"]] = lv
	if _, m = f.get("/v1/characters/Aria"); m["local"] != nil {
		t.Fatalf("no local: %v", m["local"])
	}

	// An event's local, without a height: sent back with none.
	unique := worldmap.Local{Region: 25000, X: 1500.5, Z: 700.25}
	f.ev.Publish(events.Event{Kind: events.KindUniqueSpawned, Code: "gm", Monster: &events.Monster{ID: 1, RefID: 1954, Code: "MOB_TEST_UNIQUE"},
		Local: &unique})
	code, m, _ = f.do("GET", "/v1/events?after=0", nil)
	var got map[string]any
	for _, e := range list(m, "events") {
		if e["kind"] == events.KindUniqueSpawned {
			got, _ = e["local"].(map[string]any)
		}
	}
	if code != 200 || got == nil || got["region"] != 25000.0 || got["x"] != 1500.5 || got["z"] != 700.25 {
		t.Fatalf("the event's local: %d %v", code, m)
	}
	if _, has := got["y"]; has {
		t.Fatalf("a y the server does not keep: %v", got)
	}
	sendBack("the unique's local", got, unique)
}
