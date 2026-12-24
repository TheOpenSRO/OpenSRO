package session

import (
	"encoding/binary"
	"io"
	"log/slog"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestStandFortresses1058(t *testing.T) {
	t.Cleanup(func() { fortressStanding.Store(nil) })
	zone := func(id int, name, code string) *gameworld.EventZone {
		return &gameworld.EventZone{ID: id, Zone: name, Str: [5]string{code, siege.Defs[0].World}}
	}
	at := gameworld.ZonePlace{Region: 0x61a8, X: 100, Y: 5, Z: 200, Angle: 0x4000}
	ref := &gameworld.Ref{
		EventZones: map[string]*gameworld.EventZone{"HEART": zone(1, "HEART", "H_01"), "BARE": zone(2, "BARE", "P_00"),
			"WALL": zone(3, "WALL", "B_01"), "UNKNOWN": zone(4, "UNKNOWN", "X_01")},
		ZonePlaces: map[string]gameworld.ZonePlace{"HEART": at, "BARE": at, "WALL": at, "UNKNOWN": at},
		FortressObjects: map[string]gameworld.FortressObject{"H_01": {ID: 11, Code: "H_01", Kind: 1, MaxHP: 900},
			"P_00": {ID: 12, Code: "P_00", Kind: 4}, "B_01": {ID: 13, Code: "B_01", Kind: 6, MaxHP: 80}},
	}
	hub := world.NewHub()
	StandFortresses(hub, combat.NewHub(), ref, slog.New(slog.NewTextHandler(io.Discard, nil)))
	got := standingStructs(hub)
	if len(got) != 2 || got[0].structure.Kind != siege.Heart || got[0].structure.HP != 900 || got[1].structure.Level != 0 {
		t.Fatalf("%d structures stand: %+v", len(got), got)
	}
	if got[0].reach() <= (doorView{}).reach() {
		t.Error("a structure is seen no further than a door")
	}
	if standingStructs(world.NewHub()) != nil {
		t.Error("they stand in another world too")
	}
	b := got[0].single()
	if u := binary.LittleEndian.Uint32; u(b) != 11 || u(b[4:]) != 900 || u(b[8:]) != 1 || u(b[14:]) != fortressUIDBase+1 || !isDoorUID(u(b[14:])) {
		t.Errorf("the spawn %x", b)
	}
	if got[0].zone == "" || got[0].pos.Y != 5 {
		t.Errorf("it stands at %q %+v", got[0].zone, got[0].pos)
	}
}
