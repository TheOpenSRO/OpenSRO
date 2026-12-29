package gameworld

import "testing"

// Round 1288: a barrier whose event zone the walk knows is shut both ways until
// it is opened, and its line stops nobody.
func TestABarrierOfTheMapsOwnCells(t *testing.T) {
	w := &World{}
	b := w.AddBarrier(DoorBlock{Zone: "z", X: 100, Z: 100, Event: "pos_door", Walked: true, Segs: [][4]float64{{40, 100, 160, 100}}})
	line := w.AddBarrier(DoorBlock{Zone: "z", X: 500, Z: 100, Segs: [][4]float64{{440, 100, 560, 100}}})
	near := func() bool { return w.WalkedDoorNear("z", 100, 50, 100, 150, 20) }
	stops := func(x float64) bool { _, _, s := w.DoorStop("z", x, 50, x, 150); return s }
	if !w.EventShut("pos_door", true) || !w.EventShut("pos_door", false) || w.EventShut("pos_other", true) || w.EventShut("", true) {
		t.Error("shut: who is stopped")
	}
	if !near() || w.WalkedDoorNear("other", 100, 50, 100, 150, 20) || w.WalkedDoorNear("z", 500, 50, 500, 150, 20) {
		t.Error("which doors the walk is asked for")
	}
	if stops(100) || !stops(500) {
		t.Error("the lines")
	}
	b.Open()
	line.Open()
	if w.EventShut("pos_door", true) || near() || stops(500) {
		t.Error("open")
	}
}
