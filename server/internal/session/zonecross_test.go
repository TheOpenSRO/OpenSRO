package session

import (
	"reflect"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// Round 1288: a walk raises an event zone at its own cells, coming in and going
// out, and a walk-in teleport hears it there and nowhere nearer.
func TestRound1288AWalkRaisesAZoneAtItsCells(t *testing.T) {
	SetNavmesh(gateYard())
	t.Cleanup(func() { SetNavmesh(nil) })
	const zone, event = "jangan", "pos_gate_1"
	at := func(lx, lz float64) world.Position {
		x, z := worldOfRegionLocal(zone, uint16(worldmap.RegionID(97, 168)), lx, lz)
		return world.Position{X: x, Z: z, Y: SurfaceNear(zone, x, 2, z)}
	}
	in, out := zoneCrossing{event, true}, zoneCrossing{event, false}
	for _, c := range []struct {
		what   string
		a, b   world.Position
		raised []zoneCrossing
	}{
		{"in", at(1010, 970), at(1010, 1020), []zoneCrossing{in}},
		{"out", at(1010, 1020), at(1010, 1070), []zoneCrossing{out}},
		{"right across", at(1010, 970), at(1010, 1070), []zoneCrossing{in, out}},
		{"about in it", at(980, 1030), at(1040, 1010), nil},
		{"up to it", at(1010, 970), at(1010, 998), nil},
		{"past its side", at(955, 970), at(955, 1070), nil},
	} {
		if got := zonesCrossed(zone, c.a, c.b); !reflect.DeepEqual(got, c.raised) {
			t.Errorf("%s: %v, want %v", c.what, got, c.raised)
		}
	}

	walkIns.Lock()
	defer walkIns.Unlock()
	was := walkIns.byBucket
	defer func() { walkIns.byBucket = was }()
	walkIns.byBucket = map[string][]walkInZone{}
	zones := zonesInLocked(&teleport.Table{WalkIns: []teleport.WalkIn{
		{Code: "POS_GATE_1", Region: worldmap.RegionID(97, 168), X: 1010, Y: 2, Z: 1020},
		{Code: "GATE_WITHOUT_CELLS", Region: worldmap.RegionID(97, 168), X: 1010, Y: 2, Z: 1020}}}, zone)
	if len(zones) != 2 || zones[0].event != event || zones[1].event != "" {
		t.Fatalf("the zones' events: %+v", zones)
	}
	z := zones[0]
	corner := at(964, 1004)
	if z.crossed(at(964, 990), corner) || !z.met(zone, at(964, 990), corner) {
		t.Error("a corner of the cells, outside the old circle, is not heard")
	}
	if z.met(zone, at(1010, 900), at(1010, 998)) || !z.met(zone, at(1010, 1020), at(1010, 1050)) || z.met(zone, at(400, 400), at(420, 400)) {
		t.Error("short of it, out of it or far from it")
	}
}
