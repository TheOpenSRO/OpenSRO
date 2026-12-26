package control

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
)

// Round 1181: the route's defaults, what it refuses, its answer, its group.
func TestControl1181AutoEquip(t *testing.T) {
	var got []AutoEquipRequest
	f := &fixture924{fixture923: newFixture923With(t, true, func(_ *fixture923, d *Deps) {
		d.Writes = &Writes{AutoEquip: func(_ context.Context, r AutoEquipRequest) (AutoEquipResult, error) {
			got = append(got, r)
			if r.Character == "Bram" {
				return AutoEquipResult{}, RefusedAs("no_room", "full")
			}
			return AutoEquipResult{Character: "Aria", Account: "alice", Degree: 10,
				Worn: []AutoEquipPiece{{Slot: 6, Item: events.Item{ID: 7, Code: "ITEM_X", Plus: 5}}}}, nil
		}}
	})}
	const path = "/v1/characters/Aria/autoequip"
	code, m, _ := f.do("POST", path, map[string]any{"mode": "all"})
	if code != 200 || len(got) != 1 || got[0] != (AutoEquipRequest{Character: "Aria", Mode: "all", Grade: "star", Plus: 5, Stats: 80, BelowTop: 1, ClericRod: true}) {
		t.Fatalf("the defaults: %d %v %+v", code, m, got)
	}
	if m["degree"] != 10.0 || len(m["worn"].([]any)) != 1 || len(m["bag"].([]any)) != 0 {
		t.Fatalf("the answer %v", m)
	}
	code, m, _ = f.do("POST", path, map[string]any{"mode": "upgrade", "plus": 0, "stats": 100, "grade": "sun", "below_top": 0, "cleric_rod": false})
	if code != 200 || got[1] != (AutoEquipRequest{Character: "Aria", Mode: "upgrade", Grade: "sun", Stats: 100}) {
		t.Fatalf("all of them: %d %v %+v", code, m, got[1])
	}
	for _, bad := range []map[string]any{{}, {"mode": "both"}, {"mode": "all", "plus": -1}, {"mode": "all", "plus": 251},
		{"mode": "all", "stats": 101}, {"mode": "all", "grade": "gold"}, {"mode": "all", "below_top": -1}, {"mode": "all", "colour": 1}} {
		if code, m, _ = f.do("POST", path, bad); code != 400 {
			t.Fatalf("%v: %d %v", bad, code, m)
		}
	}
	if code, m, _ = f.do("POST", "/v1/characters/Bram/autoequip", map[string]any{"mode": "all"}); code != 409 {
		t.Fatalf("no room: %d %v", code, m)
	}
	if len(got) != 3 {
		t.Fatalf("a refused request reached the game: %d", len(got))
	}
	_, m = f.get("/v1/capabilities")
	if m["routes"].(map[string]any)["characters.dress"] != true {
		t.Fatalf("capabilities %v", m["routes"])
	}
}
