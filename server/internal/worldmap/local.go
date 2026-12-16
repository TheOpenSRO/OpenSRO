package worldmap

// Round 927 (OURS): the region-local point the control API reports
// (docs/CONTROL_API.md, "Region-local positions"), from a world point the
// server holds. This file is the one world-to-local conversion of the
// server's places: the control API's reads, its events and its writes'
// answers all take theirs from LocalOf, and PATCH /v1/characters/{name}
// takes a Local back unchanged as its "position" (ToWorld is the way back).

// Local is a point as the game's own warps and teleports name one: the
// 16-bit region id and the x, y, z inside that region. In the field x and z
// run [0, RegionSpan); in a dungeon the region is its id with bit 15 set
// (DungeonFlag) and x, y, z are the dungeon's own space (WorldToDungeon).
// Y is nil when the server keeps no height for the point (a field monster
// stands where the client puts it on its terrain): sent back so, the write
// takes the navigation mesh's height there.
type Local struct {
	Region int      `json:"region"`
	X      float64  `json:"x"`
	Y      *float64 `json:"y,omitempty"`
	Z      float64  `json:"z"`
}

// BucketFrame is the region a zone label's or hub bucket's world points are
// relative to: WorldOrigin for the -single-frame bucket (WorldBucket), else
// the label's own (FrameFor). ok is false for a label with no frame -- a
// dungeon (its own space) or anything else FrameFor refuses.
func BucketFrame(zone string) (rx, ry int, ok bool) {
	if zone == WorldBucket {
		return WorldOrigin[0], WorldOrigin[1], true
	}
	return FrameFor(zone)
}

// LocalOf is a world point (x, y, z) in zone as a Local. zone is a zone
// label or a hub bucket. frame is the "x/y" FrameRegion the point was given
// in when that is not the zone's own (a stored row's Character.Frame, which
// under -single-frame is WorldOrigin's for every framed label); "" keeps the
// zone's. A dungeon label ("dungeon/<rid>") gives its region id and the
// dungeon-space point. ok is false for a zone with no frame and no dungeon.
//
// FromWorld's local x and z are [0, RegionSpan) on paper; a float's rounding
// of a point on a region's edge can leave a rounding error below 0 (far from
// the frame, a hundred-thousandth of a unit at most). That is read as the
// edge itself, 0, so a write, which refuses a coordinate below 0, takes the
// point back.
func LocalOf(zone, frame string, x, y, z float64) (Local, bool) {
	if rid, ok := ParseDungeonZone(zone); ok {
		dx, dy, dz := WorldToDungeon(x, y, z)
		return Local{Region: rid, X: dx, Y: &dy, Z: dz}, true
	}
	ox, oy, ok := BucketFrame(zone)
	if !ok {
		return Local{}, false
	}
	if fx, fy, ok := ParseRegionLabel(frame); ok {
		ox, oy = fx, fy
	}
	rx, ry, lx, lz := FromWorld(x, z, ox, oy)
	return Local{Region: RegionID(rx, ry), X: max(lx, 0), Y: &y, Z: max(lz, 0)}, true
}
