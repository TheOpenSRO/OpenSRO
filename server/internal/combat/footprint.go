package combat

import "math"

// Footprint is the ground a fortress's structure covers: its model's
// navigation mesh, four corners in order in the hub's frame (round 1070).
type Footprint [4][2]float64

// Inside reports whether (x, z) lies within it.
func (f *Footprint) Inside(x, z float64) bool {
	side := 0.0
	for i, a := range f {
		b := f[(i+1)%4]
		cross := (b[0]-a[0])*(z-a[1]) - (b[1]-a[1])*(x-a[0])
		if cross*side < 0 {
			return false
		}
		if cross != 0 {
			side = cross
		}
	}
	return true
}

// Distance is how far (x, z) is from its outline (READ s:0x98d660, s:0x9b5e40:
// the attacker's reach is measured to the nearest point of the outline). OURS:
// 0 from inside, where the line of a gate or a barricade lets one stand.
func (f *Footprint) Distance(x, z float64) float64 {
	if f.Inside(x, z) {
		return 0
	}
	best := math.Inf(1)
	for i, a := range f {
		b := f[(i+1)%4]
		dx, dz := b[0]-a[0], b[1]-a[1]
		t := 0.0
		if l := dx*dx + dz*dz; l > 0 {
			t = max(0, min(1, ((x-a[0])*dx+(z-a[1])*dz)/l))
		}
		best = min(best, math.Hypot(x-a[0]-t*dx, z-a[1]-t*dz))
	}
	return best
}

// StructureBand is ApproachBand against a structure: no body radii, and a pair
// of its own for bows and for staffs, wands and harps (READ s:0x4ad8e0,
// s:0x4af3c0).
func StructureBand(weapon int, rangeUnits float64) (stop, reach float64) {
	switch weapon {
	case WeaponCHBow, WeaponEUCrossbow:
		return 91, 130
	case WeaponEUDarkStaff, WeaponEUTStaff, WeaponEUHarp, WeaponEUStaff:
		return 70, 100
	}
	return ApproachBand(0, 0, rangeUnits)
}
