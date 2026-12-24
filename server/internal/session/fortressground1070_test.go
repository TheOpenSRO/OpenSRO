package session

import (
	"math"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A tower's square is walked round, in war and in peace, and hit from its edge.
func TestStructureGround1070(t *testing.T) {
	z := startItemField(t, rankSkills{})
	c := z.aria.Pos
	tower := &fortressStruct{fortress: 1, uid: fortressUIDBase + 9, zone: z.aria.Zone, pos: c,
		foot:   &combat.Footprint{{c.X - 60, c.Z - 60}, {c.X + 60, c.Z - 60}, {c.X + 60, c.Z + 60}, {c.X - 60, c.Z + 60}},
		Struct: siege.Struct{ID: 9, Kind: siege.GuardTower, Level: 1, HP: 5, MaxHP: 5}}
	z.f.structs = append(z.f.structs, tower)
	stop := func(x0, z0, x1, z1 float64) float64 {
		e := z.aria
		e.Pos = world.Position{X: c.X + x0, Y: c.Y, Z: c.Z + z0}
		x, zz, _ := doorStop(z.hub, e, e.Pos.X, e.Pos.Z, c.X+x1, c.Z+z1)
		return math.Hypot(x-c.X-x0, zz-c.Z-z0)
	}
	for _, war := range []bool{true, false} {
		if !war {
			delete(z.f.battles, 1)
			tower.State = siege.StateBroken
		}
		if d := stop(-100, 0, 100, 0); d < 39 || d > 40 {
			t.Errorf("war %v: walked %.1f through the tower, want 40", war, d)
		}
		if d := stop(-100, 0, -100, 200); d != 200 {
			t.Errorf("war %v: stopped %.1f beside it", war, d)
		}
		if d := stop(0, 0, 0, 100); d != 100 {
			t.Errorf("war %v: held on it at %.1f", war, d)
		}
	}
	m := tower.monster()
	for _, tc := range []struct {
		away   float64
		weapon int
		ok     bool
	}{
		{8, combat.WeaponCHSword, true}, {9, combat.WeaponCHSword, false}, {132, combat.WeaponCHBow, true}, {133, combat.WeaponCHBow, false},
		{102, combat.WeaponEUStaff, true}, {103, combat.WeaponEUStaff, false},
	} {
		at := world.Position{X: c.X - 60 - tc.away, Z: c.Z}
		if got := keepUpInReach(at, m, 6, func() int { return tc.weapon }); got != tc.ok {
			t.Errorf("weapon %d from %.0f: %v", tc.weapon, tc.away, got)
		}
	}
	if d := m.Footprint.Distance(c.X+63, c.Z+64); d != 5 {
		t.Errorf("from the corner %v, want 5", d)
	}
}
