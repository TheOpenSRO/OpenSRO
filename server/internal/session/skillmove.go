package session

// The caster's move (round 785): Ghost Walk ('tele'), the Europe Teleport
// ('tel2') and the Warrior's Sprint ('tel3'), as FUN_005862e0 builds them --
// docs/protocol/skill_hit_block.md "Ghost Walk, Teleport and Sprint".

import (
	"math"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// Ghost Walk shares the original client's movement timer (+0x48,
// 0x81c572 -> 0x9eb130). OURS: enforce it on the session, counting from
// request receipt, so the slide and server processing consume the window.
// Only a successful 'tele' arms it. A new session has no previous deadline.
const ghostWalkUntil = "movement.ghostWalkUntil"
const ghostWalkWindow = 500 * time.Millisecond

func ghostWalkRemaining(sess *gateway.Session, now time.Time) time.Duration {
	v, ok := sess.Get(ghostWalkUntil)
	if !ok {
		return 0
	}
	until, _ := v.(time.Time)
	return max(0, until.Sub(now))
}

// groundMove is the move a 'tele' or 'tel2' row makes toward a ground point:
// its distance limit (value[1], world units) and the action flag it sets
// (8 for 'tele', 2 for 'tel2'; FUN_005862e0 0x58638b / 0x586473, READ). ok
// is false for a row with neither. FUN_005862e0 is called with EAX = 'tele'
// and tests EAX first (0x586ba4..0x586bd4), so a row with both is 'tele'.
func groundMove(ref *refdata.Skill) (limit float64, flag uint8, ok bool) {
	if ref == nil {
		return 0, 0, false
	}
	if ref.HasParams() {
		r := ref.Runs()
		if v, has := r.Values("tele"); has {
			return float64(uint32(valueAt(v, 1))), ActionFlagMove, true
		}
		if v, has := r.Values("tel2"); has {
			return float64(uint32(valueAt(v, 1))), ActionFlagSnap, true
		}
		return 0, 0, false
	}
	// An export before the Params column: only 'tele' was exported.
	if ref.HasTele() {
		return float64(uint32(int32(ref.Tele1))), ActionFlagMove, true
	}
	return 0, 0, false
}

// sprintLimit is a 'tel3' row's limit (value[1]); ok false without one.
func sprintLimit(ref *refdata.Skill) (float64, bool) {
	if ref == nil || !ref.HasParams() {
		return 0, false
	}
	v, has := ref.Runs().Values("tel3")
	if !has {
		return 0, false
	}
	return float64(uint32(valueAt(v, 1))), true
}

func valueAt(v []int32, i int) int32 {
	if i < 0 || i >= len(v) {
		return 0
	}
	return v[i]
}

// teleportDestination is FUN_005862e0's clamp for a ground point (READ,
// 0x5864e0..0x5865a0): within limit world units of from -- the full 3-D
// length, x²+y²+z² -- the point itself; beyond it, from + unit(offset) x
// limit. A nearer point is a shorter move: nothing pushes it to the limit.
func teleportDestination(from, to world.Position, limit float64) world.Position {
	dx, dy, dz := to.X-from.X, to.Y-from.Y, to.Z-from.Z
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist <= limit || dist == 0 {
		return to
	}
	k := limit / dist
	return world.Position{X: from.X + dx*k, Y: from.Y + dy*k, Z: from.Z + dz*k}
}

// sprintDestination is FUN_005862e0's 'tel3' branch (param_2 != 0, READ):
// the point is the target's position; within the limit the caster lands
// short of it by the two bodies' radii (vslot 0x560 of each) along the
// horizontal line from the target back toward the caster -- the y term is
// multiplied by the constant at 0xb45ab0 (INFERRED 0: a ground landing) --
// and beyond it at from + unit(offset) x limit.
func sprintDestination(from, target world.Position, radii, limit float64) world.Position {
	dx, dy, dz := target.X-from.X, target.Y-from.Y, target.Z-from.Z
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist == 0 {
		return from
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	if dist <= limit {
		_ = uy
		return world.Position{X: target.X - ux*radii, Y: target.Y, Z: target.Z - uz*radii}
	}
	return world.Position{X: from.X + ux*limit, Y: from.Y + uy*limit, Z: from.Z + uz*limit}
}

// sprintTarget is the point a sprint at monster m is measured to (round 956,
// OURS). A field monster's Y is its nest's 0 unless the record says it is
// the surface the monster stands on (combat.Monster.HasHeight); the client
// stands such a body on its own ground. Taken as a height, that 0 made the
// line from a caster on high ground point almost straight down: the 3-D
// distance was the caster's own height, beyond every sprint's limit, and
// sprintDestination's far branch put the caster the limit's length DOWN that
// line (a player's report at the bandits' den, ground about 1,386: a sprint
// from a roof at wire height 1,514 was sent to 1,274, 240 lower and 2
// units aside, through the roof). A monster without a height of its own is
// taken at the caster's.
func sprintTarget(from world.Position, m *combat.Monster) world.Position {
	y := m.Y
	if !m.HasHeight {
		y = from.Y
	}
	return world.Position{X: m.X, Y: y, Z: m.Z}
}

// sprintLandingOnSurface puts a sprint's landing on the walkable surface
// nearest its height (navArrivalHeight), where there is a navigation mesh.
// Round 873: the landing's height is the target's (sprintDestination, READ),
// and the original's monster stands on its navigation mesh (CGObj::EnterWorld
// s:0x485360 resolves an object's cell and height); OpenSRO's monsters keep
// their nest's height (the nest point, not the surface under the scattered
// spawn -- on the Wrecked Ship's sloping decks MEASURED 81 above the deck at
// the landing), so the landing is resolved here (INFERRED to be the
// original's result: the target's height on its surface). Without a mesh
// there, the point is kept.
func sprintLandingOnSurface(zone string, p world.Position) world.Position {
	if y, ok := navArrivalHeight(zone, p); ok {
		p.Y = y
	}
	return p
}

// skillMoveStop is where a sprint from the caster toward dest ends (round
// 1042): READ, FUN_005862e0 hands the landing it clamped to the navigation
// walk (CRegionManagerBody::vslot_012 s:0x98b300), which moves it back to the
// first wall on the way; and, as for a leg, a closed door of the layer. The
// landing is kept in whole units (truncatedLanding), which can carry a stop
// at a wall across it: the stop is then drawn back along the way until its
// whole-unit point is on the walk's own side (OURS). Without a mesh there dest
// is kept, and a caster off every floor stays where it is.
func skillMoveStop(gw *gameworld.World, caster world.Entity, dest world.Position) world.Position {
	from := caster.Pos
	if y, ok := world.LegGround(caster); ok {
		from.Y = y
	}
	limit := dest
	doored := false
	if gw != nil {
		if x, z, blocked := gw.DoorStop(caster.Zone, from.X, from.Z, dest.X, dest.Z); blocked {
			limit.X, limit.Z, doored = x, z, true
		}
	}
	walk, ok := skillWalk(caster.Zone, from, limit)
	if !ok {
		return limit
	}
	if !walk.Checked || math.IsNaN(walk.Y) {
		return from
	}
	if !walk.Blocked && !doored {
		return dest
	}
	stop := world.Position{X: walk.X, Y: walk.Y, Z: walk.Z}
	length := math.Hypot(stop.X-from.X, stop.Z-from.Z)
	for back := 0.0; back < length; back += 0.5 {
		k := (length - back) / length
		at, ok := skillWalk(caster.Zone, from, world.Position{X: from.X + (stop.X-from.X)*k, Z: from.Z + (stop.Z-from.Z)*k})
		if !ok || !at.Checked {
			break
		}
		p := world.Position{X: at.X, Y: at.Y, Z: at.Z}
		whole, _, _, _, _ := truncatedLanding(caster.Zone, p)
		if gw != nil {
			if _, _, blocked := gw.DoorStop(caster.Zone, from.X, from.Z, whole.X, whole.Z); blocked {
				continue
			}
		}
		if w, ok := skillWalk(caster.Zone, p, whole); ok && w.Checked && !w.Blocked {
			return p
		}
	}
	return from
}

// skillWalk is navWalk, and in a dungeon the walk over its rooms. Only a
// skill's move asks it in a dungeon: legs, claims and monsters still walk none
// there (OURS).
func skillWalk(zone string, from, to world.Position) (navmesh.WalkResult, bool) {
	rid, dungeon := dungeonOf(zone)
	if !dungeon {
		return navWalk(zone, from.X, from.Y, from.Z, to.X, to.Z)
	}
	w := navWorld.Load()
	if w == nil {
		return navmesh.WalkResult{}, false
	}
	d := w.Dungeon(rid)
	if d == nil {
		return navmesh.WalkResult{}, false
	}
	x, y, z := worldmap.WorldToDungeon(from.X, from.Y, from.Z)
	tx, _, tz := worldmap.WorldToDungeon(to.X, 0, to.Z)
	r := d.Walk(x, y, z, tx, tz)
	r.X, r.Y, r.Z = worldmap.DungeonToWorld(r.X, r.Y, r.Z)
	return r, true
}

// truncatedLanding is the landing as FUN_005862e0 stores it: region-local,
// each coordinate truncated toward zero (_ftol2, 0x5866c1..0x5866ea, READ),
// and the world position that truncated point is.
func truncatedLanding(zone string, p world.Position) (world.Position, uint16, int32, int32, int32) {
	region, ix, iy, iz := regionPoint(zone, p)
	x, z := worldOfRegionLocal(zone, region, float64(ix), float64(iz))
	return world.Position{X: x, Y: float64(iy), Z: z}, region, ix, iy, iz
}

// moveAction is the action block of a cast that moved its caster.
func moveAction(casterUID uint32, flag uint8, region uint16, ix, iy, iz int32) *ActionBlock {
	return &ActionBlock{Target: casterUID, TargetKind: ActionTargetCharacter, Flags: flag,
		MoveRegion: region, MoveX: ix, MoveY: iy, MoveZ: iz}
}
