package gameworld

import (
	"context"
	"testing"
)

// TestDoorStopsInItsOwnSpace (round 1039): a layer with a hall and dungeon
// rooms has several spaces; a door of one stops nobody in another.
func TestDoorStopsInItsOwnSpace(t *testing.T) {
	m := NewManager(ManagerConfig{Ref: doorRef(t)})
	m.SetZonePlaces(map[string]ZonePlace{"POS_STRUCTURE_GOD_BIG_GATE_TOGUI_3": {Region: 0x7EE4, X: 500, Z: 500}})
	w, err := m.Open(context.Background(), 63, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close(CloseManual)
	w.Zone("POS_STRUCTURE_GOD_BIG_GATE_TOGUI_3").Block = &DoorBlock{Zone: "125/236", X: 500, Z: 500}
	if _, _, blocked := w.DoorStop("dungeon/32787", 400, 500, 600, 500); blocked {
		t.Fatal("the hall's door stops a walk in the boss room")
	}
	if _, _, blocked := w.DoorStop("125/236", 400, 500, 600, 500); !blocked {
		t.Fatal("the hall's door lets a walk in the hall through")
	}
	if len(w.WatchedZones()) != 0 {
		t.Fatal("a door no trigger listens at is watched")
	}
}
