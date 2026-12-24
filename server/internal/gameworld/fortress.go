package gameworld

import (
	"cmp"
	"slices"
)

// FortressZone is an event zone that holds a structure of a fortress (round
// 1058, READ eventzonedata: strParam1 the structure's object, strParam2 the
// fortress's world).
type FortressZone struct {
	*EventZone
	Place ZonePlace
}

// Structure is the object that stands in the zone at the lowest upgrade level.
func (z FortressZone) Structure() string { return z.Str[0] }

// ofFortress reports a zone that names a fortress's world.
func (z *EventZone) ofFortress() bool { return z.Str[1] != "" && z.Str[1] != "xxx" }

// FortressZones is the zones of the fortress whose world is named world, by
// id, and the names of those without a place in the map.
func (r *Ref) FortressZones(world string) (placed []FortressZone, lost []string) {
	if r == nil || world == "" {
		return nil, nil
	}
	for name, z := range r.EventZones {
		if z.Str[1] != world {
			continue
		}
		if p, ok := r.ZonePlaces[name]; ok {
			placed = append(placed, FortressZone{z, p})
		} else {
			lost = append(lost, name)
		}
	}
	slices.SortFunc(placed, func(a, b FortressZone) int { return cmp.Compare(a.ID, b.ID) })
	slices.Sort(lost)
	return placed, lost
}
