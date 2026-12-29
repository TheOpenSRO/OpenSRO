package session

import (
	"encoding/binary"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// Moving by destination, as retail does (round 749; docs/protocol/
// crowd_scale.md C3, docs/rounds/r737.md "C3 as a spec", docs/protocol/
// opcodes/movement.md "0xB021 in full").
//
// READ, both binaries (round 737, re-read in round 749):
//
//   - The client sends one 0x7021 per accepted click: `01 | region u16 |
//     x i16 | y i16 | z i16`, the raw region-local coordinates truncated
//     (FUN_009ec570 -> 0x9ec240 -> 0x9ec080), or the heading form `00 |
//     command u8 | angle u16` for a click on the sky (FUN_009ebec0).
//   - GObjPC::FUN_004b0ea0 is the handler. It refuses silently: a dead
//     character, a running trade (interaction state other than 0 or 1), the
//     motion states 8, 0x10 and CHANGEMOTION (0x12), the abnormal-state bits
//     0xc1 / 0x4000, a kind other than 0 or 1, a destination outside the 3 x
//     3 regions around the mover (FUN_0048c2d0), and, while moving, a
//     destination within 5.0 (0xb45b28) of the one set.
//   - An accepted move sends 0xB021 to every PC in the mover's 3 x 3 blocks,
//     the mover included (0x484d90 -> CMsgBlockObject::FUN_00534150): `u32
//     uid | the movement | u8 flag | (flag 1) source region u16, x * 10 u16,
//     y f32, z * 10 u16`, and sets the motion state to WALK or RUN.
//   - The server steps the mover itself and sends nothing per step and
//     nothing on arrival. A stop that is sent -- GObjPC::FUN_004a9430 with its
//     send argument, the CGObjChar slot-300 stop -- broadcasts 0xB023 to the
//     3 x 3 (FUN_00430a00(0xb023), the uid, then FUN_00487c80: `u16 region,
//     f32 x, f32 y, f32 z, u16 angle`), and the client's 0xB023 reader
//     NetProcessInNavAndSkill::FUN_008a4f80 reads exactly that (4, 2, then
//     0xe bytes) and snaps the object there (FUN_009e00f0, FUN_009e11e0).
//     Both registered in the client's dispatch table (0xb021 ->
//     FUN_008a5750, 0xb023 -> FUN_008a4f80).
//
// OURS, disclosed (round 744; since round 812 the server walks a destination
// leg on its navigation mesh with -navmesh-dir and ends it at the first wall
// with a 0xB023, as retail's CGObjMoverByDest stops at a blocked step --
// navmesh.go, world.MoveOrder.Wall):
//
//   - The server does not step the mover: world.Mover keeps the leg and
//     computes the position, and moverPass refiles the movers whose position
//     crossed a block line (moverPassPeriod).
//   - A wall, an approach that arrived in reach, a sit or a stop short of the
//     destination is the client's to report: OpMove with the stop flag
//     (moveFlagStopped). A placement is OpMove with the relocated flag. Each
//     is a CLAIM (world.Hub.Claim, round 749's review F1): measured from the
//     server's own anchor -- the leg's travelled segment, or the last point
//     the server fixed -- with a free slack (claimSlack) and, beyond it, a
//     clocked allowance of at most a second of run banked while standing.
//     That is the speed bound: no chain of claims moves a character faster
//     than its run speed, beyond one slack and one banked second. A
//     placement may also land on a point the server named (an arrival, a GM
//     /tp or /goto), once, within landingGrace. A claim the server takes is
//     relayed to the window as retail's 0xB023; one it does not take puts
//     the character back on its anchor, and the window -- the mover
//     included -- hears that 0xB023. -trust-client-positions (QA) takes all.
//   - The accepted 0xB021 goes to the mover too, as retail's does; OpenSRO's
//     client walks its own click at once and takes its own echo as a receipt.
//     A stop the mover reported is relayed to the others only: its own
//     client is already there.

// OpMovementStop is retail's 0xB023 (READ above): u32 uid, u16 region, f32
// x, y, z region-local, u16 wire angle.
const OpMovementStop uint16 = 0xB023

// moveFlagStopped is the OpMove flags byte's bit 2 (OURS, round 749): the
// position is where the client's walk stopped short of what the server was
// told -- a wall, an approach in reach, a sit, a stop. An older server reads
// it as a walked position.
const moveFlagStopped byte = 4

// The claim's bounds (OURS, world.Bound). claimSlack is the free distance
// from the anchor: a click walk ends within its stop distance (2.39) of the
// destination the wire truncated (up to 1.42 away), and a click within 5.0 of
// the point being walked to is walked but not sent (the server would refuse
// it: READ 0xb45b28) -- 5 + 2.39 + 1.42 = 8.8 (round 749's review, F5).
// claimHeight bounds a claim's or a destination's height (F10) from the last
// height the client itself gave, plus the ground distance from where it gave
// it (world.Entity.HeightAllows; round 749's verification, FP1-FP3: never from
// a height the server only guesses -- an arrival's 0, a leg's straight line, a
// run's start -- which pinned honest players at Hotan in a correction loop).
// claimSanity is the absolute range every height must lie in: raw .m heights
// reach 4,056 (GATE_RC_MOUNTAIN_GATE, MEASURED by the verification), and a
// frame's anchor shifts them by a few hundred at most. Both OURS.
const (
	claimSlack  = 9.0
	claimHeight = 100.0
	claimSanity = 10000.0
)

// moverPassPeriod is how often the movers are refiled (OURS): a block
// crossing is seen within it -- 12.5 units at the base run speed of 50.
const moverPassPeriod = 250 * time.Millisecond

// trustPositions is cmd/server's -trust-client-positions (OURS, OFF by
// default): every position a client reports in OpMove is taken, as before
// round 749. The QA runs place their players anywhere (OPENSRO_QA_AT and its kin).
var trustPositions atomic.Bool

// SetTrustClientPositions is cmd/server's -trust-client-positions.
func SetTrustClientPositions(on bool) { trustPositions.Store(on) }

// regionLocalOf is pos of a character in zone (a hub bucket) as retail
// addresses it: the region and the local x, z there, in the frame the zone's
// client was given (entityFrame, as the spawn record's position). A zone with
// no frame -- none OpenSRO serves -- gives region 0 and the frame
// coordinates, as the record does.
func regionLocalOf(zone string, pos world.Position) (region uint16, lx, lz float64) {
	// A dungeon (round 773, dungeon.go): its rid and dungeon-space x, z.
	if rid, ok := dungeonOf(zone); ok {
		dx, dz := dungeonLocal(pos)
		return uint16(rid), dx, dz
	}
	if fx, fy, ok := entityFrame(zone); ok {
		rx, ry, x, z := worldmap.FromWorld(pos.X, pos.Z, fx, fy)
		return uint16(worldmap.RegionID(rx, ry)), x, z
	}
	return 0, pos.X, pos.Z
}

// worldOfRegionLocal is regionLocalOf's inverse.
func worldOfRegionLocal(zone string, region uint16, lx, lz float64) (x, z float64) {
	if _, ok := dungeonOf(zone); ok {
		wx, _, wz := worldmap.DungeonToWorld(lx, 0, lz)
		return wx, wz
	}
	if fx, fy, ok := entityFrame(zone); ok {
		rx, ry := worldmap.RegionXY(int(region))
		return worldmap.ToWorld(rx, ry, lx, lz, fx, fy)
	}
	return lx, lz
}

// regionsAdjacent is FUN_0048c2d0: each region byte within one of the other's.
func regionsAdjacent(a, b uint16) bool {
	d := func(x, y int) bool { return x-y <= 1 && y-x <= 1 }
	return d(int(a>>8), int(b>>8)) && d(int(a&0xff), int(b&0xff))
}

// encodeMoveEcho is 0xB021's payload (READ, asm 0x4b0ff8..0x4b1197): the uid,
// the movement as asked, flag 1 and the source -- where the server had the
// character when it took the move. Flag 1 is always safe: the client's reader
// takes it, and retail's own test for it is a defect (round 737, INFERRED).
// The source x and z are u16 ftol(x * 10) (0xb45c60). In a dungeon (source
// region with bit 15, round 773) they are i32 -- READ, the width -- of the
// dungeon-space x and z times 10 (the scale INFERRED from the field form's;
// OURS on both sides, client/scripts/net/dest_move_net.gd).
func encodeMoveEcho(uid uint32, movement []byte, srcRegion uint16, src world.Position, lx, lz float64) []byte {
	out := binary.LittleEndian.AppendUint32(nil, uid)
	out = append(out, movement...)
	out = append(out, 1)
	out = binary.LittleEndian.AppendUint16(out, srcRegion)
	if srcRegion&proto.MovementRegionWorldBit != 0 {
		out = binary.LittleEndian.AppendUint32(out, uint32(int32(lx*10)))
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(src.Y)))
		return binary.LittleEndian.AppendUint32(out, uint32(int32(lz*10)))
	}
	out = binary.LittleEndian.AppendUint16(out, uint16(int32(lx*10)))
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(src.Y)))
	out = binary.LittleEndian.AppendUint16(out, uint16(int32(lz*10)))
	return out
}

// encodeMoveStop is 0xB023's payload for e as it stands.
func encodeMoveStop(e world.Entity) []byte {
	region, lx, lz := regionLocalOf(e.Zone, e.Pos)
	// A rider's stop is its COS's (round 795, moverUID).
	out := binary.LittleEndian.AppendUint32(nil, moverUID(e.CharacterID))
	out = binary.LittleEndian.AppendUint16(out, region)
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(lx)))
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(e.Pos.Y)))
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(lz)))
	return binary.LittleEndian.AppendUint16(out, proto.EncodeMovementAngle(world.WireAngle(e.Heading)))
}

// MoveStop is 0xB023 decoded (tests and tools).
type MoveStop struct {
	UID     uint32
	Region  uint16
	X, Y, Z float32
	Angle   uint16
}

// DecodeMoveStop reads a 0xB023 payload; ok false when it is short.
func DecodeMoveStop(b []byte) (MoveStop, bool) {
	if len(b) < 20 {
		return MoveStop{}, false
	}
	f := func(o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[o:])) }
	return MoveStop{UID: binary.LittleEndian.Uint32(b), Region: binary.LittleEndian.Uint16(b[4:]),
		X: f(6), Y: f(10), Z: f(14), Angle: binary.LittleEndian.Uint16(b[18:])}, true
}

// MoveEcho is 0xB021 decoded (tests and tools): the movement and the source.
type MoveEcho struct {
	UID       uint32
	Move      *proto.Movement
	Angle     uint16 // the heading form's
	Flag      byte
	SrcRegion uint16
	SrcX      int32 // local x * 10 (a u16 on the wire in the field, an i32 in a dungeon)
	SrcY      float32
	SrcZ      int32 // local z * 10
}

// DecodeMoveEcho reads a 0xB021 payload: the field form, or a dungeon's
// (source region with bit 15: i32 x and z, round 773).
func DecodeMoveEcho(b []byte) (MoveEcho, bool) {
	if len(b) < 5 {
		return MoveEcho{}, false
	}
	e := MoveEcho{UID: binary.LittleEndian.Uint32(b)}
	m, a, err := proto.DecodeMovement(b[4:], false)
	if err != nil {
		return MoveEcho{}, false
	}
	e.Move, e.Angle = m, a
	n := 4 + len(m.Encode())
	if len(b) < n+1 {
		return MoveEcho{}, false
	}
	e.Flag = b[n]
	if e.Flag == 1 {
		if len(b) < n+3 {
			return MoveEcho{}, false
		}
		r := b[n+1:]
		e.SrcRegion = binary.LittleEndian.Uint16(r)
		if e.SrcRegion&proto.MovementRegionWorldBit != 0 {
			if len(r) < 14 {
				return MoveEcho{}, false
			}
			e.SrcX = int32(binary.LittleEndian.Uint32(r[2:]))
			e.SrcY = math.Float32frombits(binary.LittleEndian.Uint32(r[6:]))
			e.SrcZ = int32(binary.LittleEndian.Uint32(r[10:]))
			return e, true
		}
		if len(r) < 10 {
			return MoveEcho{}, false
		}
		e.SrcX = int32(binary.LittleEndian.Uint16(r[2:]))
		e.SrcY = math.Float32frombits(binary.LittleEndian.Uint32(r[4:]))
		e.SrcZ = int32(binary.LittleEndian.Uint16(r[8:]))
	}
	return e, true
}

// handleMovementRequest is 0x7021 (READ above; OURS where the comments say).
func handleMovementRequest(sess *gateway.Session, p *proto.Packet, hub *world.Hub, chars character.Store) error {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	// Round 795: a rider's own 0x7021 is dropped (s:0x4b0ea0, slot 0x540):
	// its client steers the COS with 0x70C5 instead (riderMove).
	if e, ok := hub.EntityBySession(sess.ID()); ok && riderMount(e.CharacterID) != nil {
		return nil
	}
	return moveByRequest(sess, p.Data, hub, chars)
}

// riderMove is a rider's 0x70C5 command 1: the movement body moves the COS,
// and its rider with it (round 795, cosride.go).
func riderMove(sess *gateway.Session, data []byte, hub *world.Hub, chars character.Store) error {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	return moveByRequest(sess, data, hub, chars)
}

// moveByRequest is a 0x7021 body's move of sess's character.
func moveByRequest(sess *gateway.Session, data []byte, hub *world.Hub, chars character.Store) error {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	// Round 860: the scroll state 1 holds every move (scrollhold.go, READ
	// s:0x4296a0 group 11); OURS, the mover is told where it stands.
	// Round 878: who asked, for the refusal lines (movelog.go).
	who := int64(0)
	if e, ok := hub.EntityBySession(sess.ID()); ok {
		who = e.CharacterID
	}
	if scrollHolds(sess) {
		moveRefused(who, "scroll_hold")
		scrollHoldAnswer(sess, hub)
		return nil
	}
	// Round 749's review, F8 (OURS: retail's handler has no rate gate): a
	// click beyond the session's bucket is dropped, silently as every refusal
	// (its client takes a missing echo as a refusal: MoveOrderSync).
	if !moveBucketTake(sess, time.Now()) {
		moveRefused(who, "bucket", "rate", moveBucketRate, "burst", moveBucketBurst)
		return nil
	}
	m, angle, err := proto.DecodeMovement(data, false)
	if err != nil || (m.Kind != proto.MovementKindHeading && m.Kind != 1) {
		moveRefused(who, "malformed", "bytes", len(data))
		return nil // a kind other than 0 or 1 is refused
	}
	// A request sent exactly at expiry can arrive slightly early due to
	// jitter. Wait at most 25 ms on this connection before sampling the
	// character's position and life. No hub or character lock is held.
	left := ghostWalkRemaining(sess, time.Now())
	if left > 0 && left <= 25*time.Millisecond {
		time.Sleep(left)
		left = 0
	}
	e, ok := hub.EntityBySession(sess.ID())
	if !ok || e.Life == world.LifeDead {
		if ok {
			moveRefused(who, "dead", "x", e.Pos.X, "z", e.Pos.Z)
		}
		return nil
	}
	if left > 0 {
		moveRefused(who, "ghost_walk")
		return sess.Send(&proto.Packet{Opcode: OpMovementStop, Data: encodeMoveStop(e)})
	}
	// Round 800: a movement request cancels a pending suit change
	// (GObjPC::FUN_004b0ea0 s:0x4b0fe4 -> FUN_004e0c60(PC, 0)).
	cancelJobChange(hub, e.CharacterID)
	// Round 749's review, F4 (READ, GObjPC::FUN_004b0ea0): the abnormal
	// states that stop a move -- the bits 0xc1 | 0x4000 (`test al,0xc1` at
	// 0x4b0fa6), stun, freeze, sleep, root: statuseffect.Holder.CanMove --
	// and an established trade (interaction state 2; 0 and 1 pass).
	if !statusFX.characterCanMove(e.CharacterID) {
		moveRefused(who, "state", "x", e.Pos.X, "z", e.Pos.Z)
		return nil
	}
	if tradeEstablishedOn(hub, e.CharacterID) {
		moveRefused(who, "trade", "x", e.Pos.X, "z", e.Pos.Z)
		return nil
	}
	// Round 1020 (READ, slot 360): nobody walks out of a windup or a combo.
	if attackHoldsMove(sess, e.CharacterID) {
		moveRefused(who, "attack", "x", e.Pos.X, "z", e.Pos.Z)
		return nil
	}
	// The walk speed while the run flag is cleared (round 781, motionSpeed).
	order := world.MoveOrder{Speed: motionSpeed(e.CharacterID)}
	// Round 822: the leg starts at the height the server's walk has the
	// character at (world.LegGround: the leg in progress walked on the
	// navigation mesh from its origin), not the straight line's guess. A
	// heading run kept its start's height across a whole ride, so a click on
	// Jangan's west bridge (deck 82-107 over a river bed at 6-57) seeded the
	// walk on the river bed under it, whose wall ended the leg there and put
	// the rider under the bridge (MEASURED, round 822). Standing, the height
	// is the stored one (a checked claim's walked height).
	if navWorld.Load() != nil {
		order.Src, order.HasSrc = e.Pos, true
		if at, ok := world.LegGround(e); ok {
			order.Src = at
		}
	}
	if m.Kind == proto.MovementKindHeading {
		// The heading form steps only while the command's bit 0 is set
		// (READ, CGObjMoverByCmd::vslot_004). Round 808: the client's
		// 0x10 / 0x20 are its own turn bits and never reach the wire (READ,
		// c:0x9ebec0 writes command 1); a turn comes as 0x7024.
		if m.HeadingByte&proto.MovementCommandForward == 0 {
			return nil
		}
		order.Heading, order.HeadingRadians = true, world.HeadingFromWire(angle)
		order.Command, order.WireAngle = m.HeadingByte, angle
	} else {
		var x, y, z float64
		if m.Region&proto.MovementRegionWorldBit != 0 {
			// A dungeon's destination (round 773): taken only in the
			// dungeon the character is in; three i32 of dungeon space.
			rid, in := dungeonOf(e.Zone)
			if !in || uint16(rid) != m.Region {
				moveRefused(who, "region", "zone", e.Zone, "region", m.Region, "why", "a dungeon destination outside its dungeon")
				return nil
			}
			x, y, z = worldmap.DungeonToWorld(float64(m.X), float64(m.Y), float64(m.Z))
		} else {
			if _, in := dungeonOf(e.Zone); in {
				moveRefused(who, "region", "zone", e.Zone, "region", m.Region, "why", "a field destination from inside a dungeon")
				return nil // a field destination from inside a dungeon
			}
			here, _, _ := regionLocalOf(e.Zone, e.Pos)
			if !regionsAdjacent(here, m.Region) {
				moveRefused(who, "region", "zone", e.Zone, "here", here, "region", m.Region, "why", "outside the 3 x 3 regions")
				return nil // outside the 3 x 3 regions (FUN_0048c2d0)
			}
			x, z = worldOfRegionLocal(e.Zone, m.Region, float64(m.LocalX), float64(m.LocalZ))
			y = float64(m.LocalY)
		}
		order.Dest = world.Position{X: x, Y: y, Z: z}
		// Round 749's review, F10, and its verification, FP1 (OURS): a
		// destination's height is bounded as a claim's is, from the last
		// height the client gave (world.Entity.HeightAllows).
		// Round 1282: with a navigation mesh the clicked height decides nothing
		// -- the walk starts from the footing the server has the character on
		// and ends on the one it reaches (READ, vslot_012 never reads it) -- so
		// no click is refused for it. A mountainside clicked from its foot was.
		if navWorld.Load() == nil && !e.HeightAllows(x, y, z, claimHeight, claimSanity) {
			moveRefused(who, "height", "x", e.Pos.X, "y", e.Pos.Y, "z", e.Pos.Z, "to_x", x, "to_y", y, "to_z", z)
			return nil
		}
		order.Asked = order.Dest
		// Round 812: the server walks the leg on its navigation mesh (READ:
		// CGObjMoverByDest steps on the server's navmesh; a blocked step
		// stops the mover and sends 0xB023). The echo still names the
		// client's destination, as retail's does; the server's leg ends at
		// the wall (world.MoveOrder.Wall).
		start := e.Pos
		if order.HasSrc {
			start = order.Src
		}
		if walked, ok := navWalk(MoverPlayer, e.Zone, start, x, z); ok {
			// A field server with navigation must have checked the entire
			// route. Even a clear path ends on the server's chosen floor.
			if !walked.Checked || math.IsNaN(walked.Y) {
				correctMover(sess, hub, "unmapped")
				return nil
			}
			order.Dest.Y, order.Dest.Foot = walked.Y, walked.Foot
			if walked.Blocked {
				order.Dest.X, order.Dest.Z, order.Wall = walked.X, walked.Z, true
			}
			order.Asked.Y = walked.Y
			echo := *m
			echo.LocalY = int16(math.Round(walked.Y))
			if m.Region&proto.MovementRegionWorldBit != 0 {
				echo.Y = int32(math.Round(walked.Y))
			}
			m = &echo
		}
		// Round 869 (OURS, game_worlds.md 14 item 9) and 879: a leg into a
		// closed trigger door of the layer ends at the door's outline, as at
		// a wall (gameworld.DoorStop; the door model's own navigation mesh
		// where the export has it, a 40-unit disc at its point otherwise).
		// Round 1058: or at a fortress's gate.
		mover := e
		mover.Pos = start
		if sx, sz, blocked := doorStop(hub, mover, start.X, start.Z, order.Dest.X, order.Dest.Z); blocked {
			order.Dest = world.Position{X: sx, Y: e.Pos.Y, Z: sz}
			if at, _, ok := navGround(e.Zone, start, sx, sz); ok {
				order.Dest.Y, order.Dest.Foot = at.Y, at.Foot
			}
			order.Wall = true
			if m := ctfMatchOf(e.CharacterID); m != nil { // round 1041
				m.lockedDoor(e.CharacterID)
			}
		}
		traceMove("move: leg", "character_id", e.CharacterID, "from_x", e.Pos.X, "from_y", start.Y, "from_z", e.Pos.Z,
			"to_x", x, "to_z", z, "wall", order.Wall, "end_x", order.Dest.X, "end_z", order.Dest.Z)
		// Round 878: a leg the server's own walk cuts short at a wall is
		// logged -- the client walks the same mesh and should stop there too;
		// where it did not, this line and the stop that follows are the trace.
		if order.Wall {
			moveLog("move: leg cut at a wall", who, "wall", "from_x", e.Pos.X, "from_y", start.Y, "from_z", e.Pos.Z,
				"to_x", x, "to_z", z, "end_x", order.Dest.X, "end_y", order.Dest.Y, "end_z", order.Dest.Z,
				"cut", math.Hypot(x-order.Dest.X, z-order.Dest.Z))
		}
	}
	now := time.Now()
	// Round 640, OURS: a character its own protection wall holds does not
	// move; its client is told where it is held (walls.go).
	if wallRoots(e.CharacterID) {
		moveRefused(who, "wall_root", "x", e.Pos.X, "z", e.Pos.Z)
		rootedMoveAnswer(sess, e)
		return nil
	}
	// Round 1056: an owner at the end of its transport's leash does not step
	// farther (specialtytrade.go).
	if leashRefuses(e, order, now) {
		moveRefused(who, "transport_leash", "x", e.Pos.X, "z", e.Pos.Z)
		correctMover(sess, hub, "transport_leash")
		return sess.Send(&proto.Packet{Opcode: OpTradeLeash, Data: []byte{1}})
	}
	// CHANGEMOTION is refused; a sitter stands at once (motion.go).
	if accepted, _ := motions.movedUnrooted(e.CharacterID, now); !accepted {
		moveRefused(who, "motion", "x", e.Pos.X, "z", e.Pos.Z)
		return nil
	}
	r, st := hub.StartMove(sess, order)
	if st == world.MoveRefusedNear {
		// READ (0xb45b28): a destination within 5.0 of the one being walked
		// to, while moving. The client holds such a click back (round 846,
		// MoveOrderSync.held), so one reaching here is a timing miss.
		moveRefused(who, "near", "x", r.Entity.Pos.X, "z", r.Entity.Pos.Z, "to_x", order.Dest.X, "to_z", order.Dest.Z,
			"walking_to_x", r.Entity.Move.Dest.X, "walking_to_z", r.Entity.Move.Dest.Z)
	}
	if st != world.MoveAccepted {
		return nil
	}
	if r.WallStop {
		// Round 878: the leg this one replaces had already stopped at a wall
		// the server's walk met, before the pass told the window (the pass's
		// 0xB023, moverPass): this leg starts there. A client that did not
		// stop at that wall is that far off now.
		moveLog("move: a wall stop replaced before it was told", who, "wall_untold",
			"wall_x", r.WallAt.X, "wall_z", r.WallAt.Z, "heading", order.Heading)
	}
	if order.Heading {
		// Round 857: the run is walked on the server's mesh before anything
		// reads where it goes (world.Hub.WalkHeadingRun).
		hub.WalkHeadingRun(sess)
	}
	motions.walking(e.CharacterID, legEnd(r.Entity.Move, now))
	// A move is the player's own cancel of a running auto-attack (keepup.go);
	// not of a trace, whose walk this may be (round 832, trace.go).
	moveCancelsActions(e.CharacterID)
	region, lx, lz := regionLocalOf(r.Entity.Zone, r.Entity.Pos)
	// A rider's move is its COS's (round 795, moverUID).
	echo := encodeMoveEcho(moverUID(e.CharacterID), movementBytes(m, angle), region, r.Entity.Pos, lx, lz)
	afterRelocate(sess, r, true, gateway.MustFrame(&proto.Packet{Opcode: proto.OpMovementResponse, Data: echo}))
	ensureMoverPass(hub)
	// The periodic save is two Postgres writes: after the echo and the
	// watchers' 0xB021, not before (savePositionEvery).
	savePositionEvery(chars, sess, r.Entity, now)
	return nil
}

// The arrow keys (round 808; docs/protocol/opcodes/movement.md, "The arrow
// keys", READ unless marked): Up's release sends 0x7023 {u16 angle}, a turn
// 0x7024 {u16 angle}; a rider sends them as 0x70C5 {uid, 3 | 4, u16 angle}
// (c:0x9eb6e0 / 0x9eb470).
const (
	OpMovementStopRequest uint16 = 0x7023
	OpMovementTurnRequest uint16 = 0x7024
	// OpMovementTurn is 0xB024 {u32 uid, u16 angle}, to the 3 x 3, the mover
	// included (s:0x4b1360 -> FUN_00484d90); its client ignores its own.
	OpMovementTurn uint16 = 0xB024
)

// handleMovementStopRequest is 0x7023 (s:GObjPC::FUN_004b12a0): the angle,
// then the slot-300 stop FUN_004a9430(angle, 1) -- the leg ends where the
// server has it, the character faces the angle, and 0xB023 goes to the
// 3 x 3, the mover included, whose client snaps there. A rider's own 0x7023
// is dropped as its 0x7021 is (it sends 0x70C5 command 3). OURS: a dead
// character's is dropped (retail's slot-0x540 gate is not read).
func handleMovementStopRequest(sess *gateway.Session, p *proto.Packet, hub *world.Hub) error {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	e, ok := hub.EntityBySession(sess.ID())
	if !ok || riderMount(e.CharacterID) != nil {
		return nil
	}
	return arrowStop(sess, p.Data, hub)
}

// arrowStop is a stop request's body (u16 angle) for sess's character.
func arrowStop(sess *gateway.Session, data []byte, hub *world.Hub) error {
	if ghostWalkRemaining(sess, time.Now()) > 0 {
		return nil
	}
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	if len(data) < 2 {
		return nil
	}
	if scrollHolds(sess) { // round 860, scrollhold.go
		scrollHoldAnswer(sess, hub)
		return nil
	}
	e, ok := hub.EntityBySession(sess.ID())
	if !ok || e.Life == world.LifeDead {
		return nil
	}
	heading := world.HeadingFromWire(binary.LittleEndian.Uint16(data))
	r, _, ok := hub.Halt(sess)
	if !ok {
		return nil
	}
	hub.SetHeading(sess, heading)
	r.Entity.Heading = heading
	traceMove("move: stop request", "character_id", e.CharacterID, "x", r.Entity.Pos.X, "y", r.Entity.Pos.Y, "z", r.Entity.Pos.Z)
	motions.walking(e.CharacterID, time.Now())
	stopRelay(sess, r, true)
	return nil
}

// handleMovementTurnRequest is 0x7024 (s:GObjPC::FUN_004b1360): the
// character's heading is the angle, a heading run bends there (Hub.Turn),
// and 0xB024 {uid, the angle as received} goes to the 3 x 3, the mover
// included. A rider's own is dropped (it sends 0x70C5 command 4). OURS: a
// dead character's is dropped.
func handleMovementTurnRequest(sess *gateway.Session, p *proto.Packet, hub *world.Hub) error {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	e, ok := hub.EntityBySession(sess.ID())
	if !ok || riderMount(e.CharacterID) != nil {
		return nil
	}
	return arrowTurn(sess, p.Data, hub)
}

// arrowTurn is a turn request's body (u16 angle) for sess's character.
func arrowTurn(sess *gateway.Session, data []byte, hub *world.Hub) error {
	if ghostWalkRemaining(sess, time.Now()) > 0 {
		return nil
	}
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	if len(data) < 2 {
		return nil
	}
	if scrollHolds(sess) { // round 860, scrollhold.go
		scrollHoldAnswer(sess, hub)
		return nil
	}
	e, ok := hub.EntityBySession(sess.ID())
	if !ok || e.Life == world.LifeDead {
		return nil
	}
	angle := binary.LittleEndian.Uint16(data)
	if _, ok := hub.Turn(sess, world.HeadingFromWire(angle), angle); !ok {
		return nil
	}
	hub.WalkHeadingRun(sess) // round 857: the bent run is walked again
	sendAboutPlayerPacket(hub, e.CharacterID, true, OpMovementTurn, encodeMoveTurn(moverUID(e.CharacterID), angle))
	return nil
}

// encodeMoveTurn is 0xB024's payload.
func encodeMoveTurn(uid uint32, angle uint16) []byte {
	return binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint32(nil, uid), angle)
}

// movementBytes is the 0x48bad0 serialiser's output for m with no extra byte,
// the heading form carrying the wire angle as it came (Movement.Encode takes
// radians).
func movementBytes(m *proto.Movement, angle uint16) []byte {
	if m.Kind == proto.MovementKindHeading {
		return []byte{proto.MovementKindHeading, m.HeadingByte, byte(angle), byte(angle >> 8)}
	}
	c := *m
	c.HasExtra = false
	return c.Encode()
}

// legEnd is when leg m arrives, or the far future for a heading run.
func legEnd(m *world.Mover, now time.Time) time.Time {
	if m == nil {
		return now
	}
	if m.Heading || m.Speed <= 0 {
		return now.Add(24 * time.Hour)
	}
	return m.Start.Add(time.Duration(m.Length() / m.Speed * float64(time.Second)))
}

// claimBound is a stop's or a placement's world.Bound for characterID now:
// its run speed, the slack, the height, -trust-client-positions, and for a
// placement the points the server named (used up when one is taken).
func claimBound(characterID int64, placement bool, now time.Time) world.Bound {
	speed := float64(buffBooks.RunSpeed(characterID))
	if _, run, riding := riderSpeeds(characterID); riding {
		speed = run // round 795: a rider moves at its COS's speed
	}
	b := world.Bound{Speed: speed, Slack: claimSlack, Height: claimHeight,
		Sanity: claimSanity, Trust: trustPositions.Load()}
	if placement {
		b.Named = func(x, z float64) bool { return landingTake(characterID, x, z, now) }
	}
	return b
}

// stopRelay is the 0xB023 of r's entity, to its watchers that hold it (and
// to the mover with self), with what a crossing owes.
func stopRelay(sess *gateway.Session, r world.MoveResult, self bool) {
	afterRelocate(sess, r, self, gateway.MustFrame(&proto.Packet{Opcode: OpMovementStop, Data: encodeMoveStop(r.Entity)}))
}

// correctMover ends sess's character's leg where the server has it and tells
// the window, the mover included: a report or relocation the server did not
// take. The client snaps there (FUN_008a4f80).
// Round 878: logged at INFO with the rule that refused and args (slog pairs:
// the claim, the anchor), and where the client is put.
func correctMover(sess *gateway.Session, hub *world.Hub, rule string, args ...any) {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	r, ok := hub.Correct(sess)
	if !ok {
		return
	}
	moveLog("move: corrected", r.Entity.CharacterID, rule, append(args,
		"put_x", r.Entity.Pos.X, "put_y", r.Entity.Pos.Y, "put_z", r.Entity.Pos.Z)...)
	metrics.MoveCorrection()
	motions.walking(r.Entity.CharacterID, time.Now())
	stopRelay(sess, r, true)
}

// haltForSit ends a leg still running when its character sits or dies (OURS: the
// engine stops a walker before it sits, slot 0x4b0, which sends 0xB023): its
// client stopped before it asked, so only the window is told.
func haltForSit(sess *gateway.Session, hub *world.Hub) {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	r, moved, ok := hub.Halt(sess)
	if !ok || !moved {
		return
	}
	motions.walking(r.Entity.CharacterID, time.Now())
	stopRelay(sess, r, false)
}

// landings holds, per character, the points the server itself named for it
// to stand at (OURS): an arrival's (the world entry's, a zone change's, a
// teleport's, a return's) and the client's spawn spot in that region, and a
// GM's /tp or /goto point. Round 749's review, F2: each point is taken ONCE
// and only within landingGrace of being named -- the arrival's placement on
// its ground -- so a logout spot is no free recall.
var (
	landingsMu sync.Mutex
	landings   = map[int64][]landingPoint{}
)

type landingPoint struct {
	x, z     float64
	deadline time.Time
}

// landingGrace is how long a named point is taken (warpLandingGrace's reason:
// a slow machine's zone load).
const landingGrace = warpLandingGrace

// noteLandings names pts for characterID until now + landingGrace. An
// arrival replaces the points named before it; a GM's point is added.
func noteLandings(characterID int64, now time.Time, replace bool, pts ...[2]float64) {
	landingsMu.Lock()
	defer landingsMu.Unlock()
	if replace {
		delete(landings, characterID)
	}
	for _, p := range pts {
		landings[characterID] = append(landings[characterID], landingPoint{x: p[0], z: p[1], deadline: now.Add(landingGrace)})
	}
}

// noteArrivalLanding names an arrival at pos in zone (a world entry, a zone
// change, a teleport, a return): the point and the client's spawn spot there.
func noteArrivalLanding(characterID int64, zone string, pos world.Position) {
	pts := [][2]float64{{pos.X, pos.Z}}
	if x, z, ok := zoneLandingSpot(zone); ok && (x != pos.X || z != pos.Z) {
		pts = append(pts, [2]float64{x, z})
	}
	noteLandings(characterID, time.Now(), true, pts...)
}

// zoneLandingSpot is zone's LandingSpot in the frame arrival names the zone
// in -- measured from the zone's middle, not from the arrival's point (round
// 764: a zone change now lands AT the spot, or at a requested one, and the
// spot measured from there was a point 70 units off it).
func zoneLandingSpot(zone string) (x, z float64, ok bool) {
	_, mid, _, _ := arrival(zone)
	return worldmap.LandingSpotFor(zone, mid.X, mid.Z)
}

// noteGMLanding names a GM /tp or /goto point.
func noteGMLanding(characterID int64, now time.Time, x, z float64) {
	noteLandings(characterID, now, false, [2]float64{x, z})
}

func forgetLandings(characterID int64) {
	landingsMu.Lock()
	defer landingsMu.Unlock()
	delete(landings, characterID)
}

// landingTake reports whether (x, z) is one of characterID's named points,
// within warpLandingTolerance on x and z (the height is the client's) and
// inside its grace, and uses it up when it is. Expired points are dropped.
func landingTake(characterID int64, x, z float64, now time.Time) bool {
	landingsMu.Lock()
	defer landingsMu.Unlock()
	pts := landings[characterID]
	kept := pts[:0]
	took := false
	for _, p := range pts {
		if now.After(p.deadline) {
			continue
		}
		if !took && math.Abs(x-p.x) <= warpLandingTolerance && math.Abs(z-p.z) <= warpLandingTolerance {
			took = true
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		delete(landings, characterID)
	} else {
		landings[characterID] = kept
	}
	return took
}

// The mover pass: one goroutine per hub while it has movers (OURS).
var (
	moverPasses   sync.Map // *world.Hub -> *atomic.Bool (running)
	moverPassAuto atomic.Bool
)

func init() { moverPassAuto.Store(true) }

// ensureMoverPass starts hub's pass if it is not running. The pass ends
// itself when no character has a leg, and the next accepted move starts it
// again, so an idle hub (and a test's) holds no goroutine.
func ensureMoverPass(hub *world.Hub) {
	if !moverPassAuto.Load() {
		return
	}
	v, _ := moverPasses.LoadOrStore(hub, new(atomic.Bool))
	running := v.(*atomic.Bool)
	if !running.CompareAndSwap(false, true) {
		return
	}
	go func() {
		t := time.NewTicker(moverPassPeriod)
		defer t.Stop()
		for range t.C {
			start := time.Now()
			moverPass(hub)
			loopMover.Tick(start)
			if hub.Moving() > 0 {
				continue
			}
			running.Store(false)
			// A move accepted between the count and the store found the
			// pass still running and did not start one: take it back.
			if hub.Moving() == 0 || !running.CompareAndSwap(false, true) {
				return
			}
		}
	}()
}

// moverPass refiles every mover whose position crossed a block line and
// delivers what each crossing owes (afterRelocate with no move message): the
// mover the group spawns and despawns, those players its 0x3015 / 0x3016.
func moverPass(hub *world.Hub) {
	// Round 857: every heading run is walked ahead of where it is going.
	hub.WalkHeadingRuns()
	pass := hub.AdvanceMovers(moverSpeed)
	// The walk-in zones along each mover's path (round 773, walkin.go).
	walkInPass(hub, pass.Moved)
	doorZonePass(hub, pass.Moved, walkInJump)
	for _, r := range pass.Crossings {
		afterRelocate(r.Entity.Session, r, false, nil)
	}
	// A heading run past world.HeadingRunLimit ended (round 749's review,
	// F10), or a leg its navigation-mesh wall ended (round 812): the window
	// and the mover hear where the server stopped it.
	for _, r := range pass.Ended {
		// Round 878: at INFO -- this 0xB023 puts the mover's own client
		// there (World3D._apply_own_correction).
		moveLog("move: stopped by the server", r.Entity.CharacterID, r.EndedBy,
			"x", r.Entity.Pos.X, "y", r.Entity.Pos.Y, "z", r.Entity.Pos.Z,
			"leg_from_x", r.EndedLeg.Src.X, "leg_from_z", r.EndedLeg.Src.Z, "heading", r.EndedLeg.Heading)
		motions.walking(r.Entity.CharacterID, time.Now())
		stopRelay(r.Entity.Session, r, true)
	}
}

// moverSpeed is a mover's speed now (the buff book's run speed, a GM's
// /speed included, or the walk speed while its run flag is cleared, round
// 781): the pass re-bases a leg whose speed a buff or a Walk/Run changed.
func moverSpeed(characterID int64) float64 {
	return motionSpeed(characterID)
}

// The 0x7021 bucket (round 749's review, F8; OURS -- retail's handler has
// none, READ). An honest client sends one 0x7021 per click and, for an
// approach re-aimed every tick at a target on the move, one per 5.0 units the
// target's point moves: at most about (75 + 50) / 5 = 25 a second against the
// fastest roster monster (Earth Ghost's run 75, characterdata col 47) at the
// base run speed. moveBucketRate is above that, moveBucketBurst holds two
// seconds of it; a session past them has its clicks dropped.
const (
	moveBucketRate  = 30.0
	moveBucketBurst = 60.0
	moveBucketKey   = "session.move.bucket"
)

type moveBucket struct {
	tokens float64
	at     time.Time
}

// moveBucketTake takes one token from sess's bucket, refilled at
// moveBucketRate up to moveBucketBurst; false when it is empty. Only the
// session's own read loop calls it.
func moveBucketTake(sess *gateway.Session, now time.Time) bool {
	v, _ := sess.Get(moveBucketKey)
	b, _ := v.(*moveBucket)
	if b == nil {
		b = &moveBucket{tokens: moveBucketBurst, at: now}
		sess.Set(moveBucketKey, b)
	}
	b.tokens = math.Min(moveBucketBurst, b.tokens+now.Sub(b.at).Seconds()*moveBucketRate)
	b.at = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// moveTrades is each hub's trade hub (round 749's review, F4), registered by
// TradeHandler, for the move's established-trade gate.
var moveTrades sync.Map // *world.Hub -> *trade.Hub

func tradeEstablishedOn(hub *world.Hub, characterID int64) bool {
	v, ok := moveTrades.Load(hub)
	return ok && v.(*trade.Hub).Established(characterID)
}

// haltForState ends characterID's leg where the server has it when a state
// that stops a move lands on it (READ: freeze, stun and sleep call vslot
// 0x570 on apply, GObjPC::FUN_004aa340, which stops the move; the slot-300
// stop sends 0xB023 to the 3 x 3, the mover included -- round 749's review,
// F4). Its client snaps there (FUN_008a4f80).
func haltForState(hub *world.Hub, characterID int64) {
	e, ok := hub.EntityByCharacterID(characterID)
	if !ok || e.Session == nil {
		return
	}
	r, moved, ok := hub.Halt(e.Session)
	if !ok || !moved {
		return
	}
	motions.walking(characterID, time.Now())
	stopRelay(e.Session, r, true)
}
