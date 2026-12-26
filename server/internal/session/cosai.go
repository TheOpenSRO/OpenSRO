package session

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"os"
	"runtime/debug"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// What a COS does on its own (round 795; docs/protocol/pets.md, "Round
// 795", READ unless marked):
//
//   - It follows its owner (round 851, cosfollow.go): a ride or transport by
//     IDLE s:0x5485b0 (65.0) and FOLLOW s:0x549ac0 to a point beside the
//     owner (cosSidePoint), a growth or ability pet by IDLE s:0x5488b0 (66.0)
//     and FOLLOW s:0x549f80 to its slot round the owner at its owner's speed;
//     every leg straight, stopped at the first wall (cosLeg). A rider's COS is
//     where its rider is.
//   - An ability pet picks up what its owner's client points it at (0x70C5
//     command 8: the client chooses the nearest eligible item within 500,
//     c:0x8af7f0): it runs to the item, takes it within 10.0
//     (CAIState_PICKITEM s:0x55ac20, 0xb45b44), gives up past 1000.0, and
//     stands 3 s.
//   - A growth pet attacks what its owner's client names (0x70C5 command 2,
//     sent on the owner's own offensive cast in attack mode) with its row's
//     col-83 skill, until the target dies or it is told to follow.
//   - Hunger (growth pets), regeneration, and an ability pet's rent run on
//     their own clocks (cos.HungerPerSecond, cos.RegenPeriod,
//     cos.RentCheckPeriod).
//
// OURS, disclosed: the tick (cosTick; retail's FOLLOW runs on a 100 ms
// timer, s:0x55a930, its IDLE on a 30 ms one); a pet's blows are booked to
// its owner, whom the monster then answers. Since round 804 a monster whose
// tactics scan the COS (the NPC thieves' and hunters' rows) may take a
// transport or a growth pet as its target (mobcos.go). Round 851 removed
// round 795's 400-unit leash: no ride or transport is ever put back, and a
// pet only when its owner leaves the 3 x 3 regions round it (READ).

const (
	cosTick = 100 * time.Millisecond
	// ownerBCRadius is every player body's col 50 (MEASURED: 4 on all 77
	// CHAR_ rows).
	ownerBCRadius = 4.0
	cosPickReach  = 10.0
	cosPickGiveUp = 1000.0
	cosPickDwell  = 3 * time.Second
	// cosCorpse is how long a dead pet lies before it leaves (OURS: the
	// path that clears a dead COS was not found, OPEN).
	cosCorpse = 5 * time.Second
)

// cosTrace logs each target decision (OPENSRO_COS_TRACE=1, OURS: QA).
var cosTrace = os.Getenv("OPENSRO_COS_TRACE") != ""

// RunCOS steps every COS until ctx is done.
func RunCOS(ctx context.Context, logger *slog.Logger) {
	t := time.NewTicker(cosTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			func() {
				defer loopCOS.Tick(time.Now())
				defer func() {
					if r := recover(); r != nil {
						metrics.Panic("cos_tick")
						if logger != nil {
							logger.Error("cos: tick panicked", "panic", r, "stack", string(debug.Stack()))
						}
					}
				}()
				cosWorld.tick(ctx, now)
			}()
		}
	}
}

// cosAction is what one COS's tick decided, carried out after the lock.
type cosAction struct {
	o        *cosObj
	hub      *world.Hub // the owner's
	moveTo   *world.Position
	stop     bool
	warp     bool
	hgp      int // >= 0: the gauge to tell the owner
	starve   bool
	hp       int // >= 0: the HP to tell the owner
	expired  bool
	pickNow  bool
	pickFail uint16
	pickItem uint32
	swing    bool
	target   int64
	// pvpKind: the swing's target is player-side (round 899, cospvp.go).
	pvpKind byte
	dropTgt bool
	// giveUp: a target dropped because the pet cannot get to it (round
	// 1056), told to the owner's client, which else holds it as the pet's.
	giveUp      bool
	stunExpired bool
	corpse      bool
	// leash: the owner steps farther from its transport past the leash
	// (round 801, transportLeashed).
	leash bool
	// townVeto: a thief with this transport steps into a town (round 801,
	// thiefEntersTown).
	townVeto bool
	// speed: a pet's run speed matched to its owner's, told (0x30D0).
	speed float64
	// arrival is the o.arrival the decision was made at; a move/stop whose
	// arrival is stale is dropped before it is sent (round 1060).
	arrival uint64
}

func (w *cosRuntime) tick(ctx context.Context, now time.Time) {
	d := w.depsNow()
	if !d.enabled || d.hub == nil {
		return
	}
	cd, _ := skillDeps()
	var acts []cosAction
	w.mu.Lock()
	objs := make([]*cosObj, 0, len(w.byUID))
	for _, o := range w.byUID {
		objs = append(objs, o)
	}
	w.mu.Unlock()
	for _, o := range objs {
		// The owner's own world, an instance as much as the open one: every
		// kind but the ability pet stood still in there (round 1038).
		ownerHub := world.HubOf(d.hub, o.owner)
		cd := cosDepsIn(cd, ownerHub)
		owner, ok := ownerHub.EntityByCharacterID(o.owner)
		if !ok {
			continue
		}
		ownerPos := owner.Pos
		if owner.Move != nil {
			ownerPos, _ = owner.Move.At(now)
		}
		a := cosAction{o: o, hub: ownerHub, hgp: -1, hp: -1}
		fo := cosFollowOwner{pos: ownerPos, heading: owner.Heading, zone: owner.Zone, alive: owner.Life != world.LifeDead}
		if owner.Move != nil && !owner.Move.Heading {
			if _, arrived := owner.Move.At(now); !arrived {
				fo.moving, fo.dest = true, owner.Move.Dest
			}
		}
		if cos.WalksAsPet(o.kind) {
			fo.run, fo.current, fo.running = ownerSpeeds(o.owner)
		}
		// Round 899: a player target's place, read off the hub before the
		// registry's lock (cospvp.go).
		w.mu.Lock()
		tk, tid := o.targetKind, o.target
		w.mu.Unlock()
		var pt cosPvPSpot
		if tk == PvPTargetCharacter && tid != 0 {
			pt = characterSpot(ownerHub, tid, owner.Zone, now)
		}
		w.mu.Lock()
		dt := now.Sub(o.lastTick).Seconds()
		o.lastTick = now
		a.arrival = o.arrival
		if o.dead {
			if now.Sub(o.legStart) >= cosCorpse {
				a.corpse = true
			}
			w.mu.Unlock()
			acts = append(acts, a)
			continue
		}
		if o.ridden {
			o.pos, o.heading, o.zone, o.moving = ownerPos, owner.Heading, owner.Zone, false
		} else {
			o.settle(now)
		}
		// Hunger, a growth pet's (s:0x4d5e00).
		if o.kind == cos.KindGrowth && dt > 0 {
			o.hgpAcc += cos.HungerPerSecond() * dt
			if o.hgpAcc >= 1 {
				n := int(o.hgpAcc)
				o.hgpAcc -= float64(n)
				old := o.rec.HGP
				if n >= old {
					o.rec.HGP = 0
					a.starve = true
				} else {
					o.rec.HGP -= n
					if cos.HungerCrossedTen(old, o.rec.HGP) {
						a.hgp = o.rec.HGP
					}
				}
			}
		}
		// Regeneration (slot 362 on a 4 s timer), standing or sitting.
		if !now.Before(o.regenAt) {
			o.regenAt = now.Add(cos.RegenPeriod)
			if max := o.row.MaxHP; o.rec.HP < max && !o.moving {
				o.rec.HP = min(max, o.rec.HP+cos.RegenAmount(max))
				a.hp = o.rec.HP
			}
		}
		// An ability pet's rent (slot 368 every 30 s).
		if o.kind == cos.KindAbility && !now.Before(o.rentAt) {
			o.rentAt = now.Add(cos.RentCheckPeriod)
			if cos.RentSecondsLeft(o.rec.RentEnd, now) < 1 {
				a.expired = true
			}
		}
		if o.ridden || a.starve || a.expired {
			w.mu.Unlock()
			acts = append(acts, a)
			continue
		}
		pos := o.at(now)
		// A transport is not put back beside its owner (round 801): its
		// owner may not walk away from it instead (the leash, READ).
		if o.kind == cos.KindTransport && o.zone == owner.Zone {
			if owner.Move != nil && transportLeashed(ownerPos, owner.Move, pos, now) {
				a.leash = true
			}
			if owner.Move != nil && thiefEntersTown(ctx, owner, ownerPos, now) {
				a.townVeto = true
			}
		}
		if o.zone != owner.Zone {
			// A zone change brings every COS with its owner (cosArrived, the
			// arrival's spawn s:0x4fbae0); this catches one the arrival missed.
			a.warp = true
			o.zone, o.pos, o.moving, o.following, o.hasSlot = owner.Zone, cosSpawnPoint(ownerPos, o.kind), false, false, false
			w.mu.Unlock()
			acts = append(acts, a)
			continue
		}
		// A stun holds movement and attacks, not hunger, regeneration or
		// the relationship to the owner. Resume the same order at expiry.
		if !o.stunUntil.IsZero() {
			if o.stunUntil.After(now) {
				w.mu.Unlock()
				acts = append(acts, a)
				continue
			}
			o.stunUntil = time.Time{}
			a.stunExpired = true
		}
		var leg *cosFollowStep
		if o.pick != 0 || o.target != 0 {
			// Round 1056: a pet at work runs at its own row's speed at least
			// (s:0x548b6b, the states BATTLE and PICKITEM).
			if v := o.row.RunSpeed; v > o.runSpeedNow() {
				o.runSpeed, a.speed = v, v
				if o.moving {
					o.from, o.pos, o.legStart, o.legSpeed = pos, pos, now, v
				}
			}
			// OURS: an owner two regions on is not left without its pet.
			if !cosRegionsAdjacent(o.zone, pos, owner.Zone, ownerPos) {
				if o.pick != 0 {
					a.pickItem, a.pickFail = uint32(o.pick), cosPickBusy
				}
				a.giveUp = o.target != 0
				o.pick, o.target, o.targetKind, o.following = 0, 0, 0, true
			}
		}
		o.fighterAcquireLocked(cd, pos, now)
		switch {
		case o.pick != 0:
			a.pickItem = uint32(o.pick)
			it, ok := cosGroundItem(cd.ground, o.pick)
			if !ok || owner.Arrival != o.pickArrival || it.Zone != o.zone {
				a.pickFail, o.pick = cosPickBusy, 0
				break
			}
			ip := world.Position{X: float64(it.X), Y: float64(it.Y), Z: float64(it.Z)}
			dist := cosDistance(pos, ip)
			switch {
			case dist <= cosPickReach:
				a.pickNow = true
				o.moving, o.pos = false, pos
			case dist > cosPickGiveUp:
				a.pickFail, o.pick = cosPickBusy, 0
			case !o.moving || cosDistance(o.to, ip) > 1:
				leg = cosLegToward(pos, ip)
			}
		case o.target != 0 && o.targetKind != 0:
			// Round 899: a player or a COS, the owner's target (cospvp.go).
			if o.targetKind == PvPTargetCOS {
				pt = w.cosSpotLocked(uint32(o.target), o.zone, now)
			}
			if o.targetKind == PvPTargetCharacter && (o.target != tid || tk != PvPTargetCharacter) {
				break // a new target since the hub was read: the next tick
			}
			if !pt.ok {
				a.dropTgt, o.target, o.targetKind = true, 0, 0
				break
			}
			reach := float64(o.row.BCRadius+pt.bc) + cosAttackRange(o.row)
			if cosDistance(pos, pt.pos) <= reach {
				if o.moving {
					o.moving, o.pos = false, pos
					a.stop = true
				}
				if !now.Before(o.nextSwing) {
					a.swing, a.target, a.pvpKind = true, o.target, o.targetKind
					o.nextSwing = now.Add(cosAttackReuse(o.row))
				}
			} else if o.stalled() || !cosRegionsAdjacent(o.zone, pos, o.zone, pt.pos) {
				a.giveUp, o.target, o.targetKind, o.stalls = true, 0, 0, 0
			} else if !o.moving || cosDistance(o.to, pt.pos) > reach {
				leg = cosLegToward(pos, pt.pos)
			}
		case o.target != 0:
			m, ok := cd.monsters.Get(o.target)
			if cosTrace {
				d.logger.Info("cos: target", "cos", o.uid, "monster", o.target, "found", ok, "hp", m.HP, "zone", m.Zone, "own_zone", o.zone,
					"dist", cosDistance(pos, world.Position{X: m.X, Y: m.Y, Z: m.Z}), "reach", float64(o.row.BCRadius+m.BCRadius)+cosAttackRange(o.row))
			}
			if !ok || m.HP <= 0 || m.Zone != o.zone || !mayStrikeMonster(o.owner, m) {
				a.dropTgt, o.target = true, 0
				break
			}
			mp := world.Position{X: m.X, Y: m.Y, Z: m.Z}
			dist := cosDistance(pos, mp)
			if o.kind == cos.KindFighter && dist > fighterTrace {
				a.dropTgt, o.target, o.armed = true, 0, nil
				break
			}
			o.armLocked(m.BCRadius, dist)
			reach := float64(o.row.BCRadius+m.BCRadius) + o.attackRangeLocked()
			if dist <= reach {
				if o.moving {
					o.moving, o.pos = false, pos
					a.stop = true
				}
				if !now.Before(o.nextSwing) {
					a.swing, a.target = true, o.target
					o.nextSwing = now.Add(o.attackReuseLocked())
				}
			} else if o.stalled() || !cosRegionsAdjacent(o.zone, pos, m.Zone, mp) {
				a.giveUp, o.target, o.stalls = true, 0, 0
			} else if !o.moving || cosDistance(o.to, mp) > reach {
				leg = cosLegToward(pos, mp)
			}
		default:
			// IDLE and FOLLOW (round 851, cosfollow.go).
			st := cosFollowDecide(o, pos, fo, w.slotsTakenLocked, cosOnMesh(o.zone))
			switch {
			case st.warp:
				// A pet's FOLLOW puts it on its owner (s:0x541110's 0x7022).
				a.warp = true
				o.pos, o.moving = st.warpTo, false
			case st.leg:
				leg = &st
			}
			if st.speed > 0 {
				o.runSpeed = st.speed
				a.speed = st.speed
				if o.moving {
					// The leg walking on at the new speed (the recompute changes
					// the mover's speed at once, as the client's 0x30D0 does).
					o.from, o.pos, o.legStart, o.legSpeed = pos, pos, now, st.speed
				}
			}
		}
		if leg != nil && leg.leg {
			was := o.heading
			if end, ok := startCOSLeg(o, pos, leg.dir, leg.length, now); ok {
				a.moveTo = &end
			} else {
				// A blocked straight approach must finish the request too.
				// Otherwise one wall holds every later pick until item decay.
				if a.pickItem != 0 {
					a.pickFail, o.pick = cosPickBusy, 0
				}
				if math.Abs(math.Remainder(o.heading-was, 2*math.Pi)) > cosTurnShown {
					// Turned toward a wall it cannot step through: it stands,
					// facing the way it tried (OURS: retail's refused step).
					a.stop = true
				}
			}
		}
		w.mu.Unlock()
		acts = append(acts, a)
	}
	for _, a := range acts {
		w.act(ctx, cd, a, now)
	}
}

// cosTurnShown is the smallest turn of a COS a wall leaves standing that is
// sent as a stop (OURS: about one degree).
const cosTurnShown = 0.0175

// cosLegToward is a straight leg from pos to p (a pick's or an attack's
// approach).
func cosLegToward(pos, p world.Position) *cosFollowStep {
	L := math.Hypot(p.X-pos.X, p.Z-pos.Z)
	if L <= 0 {
		return nil
	}
	return &cosFollowStep{leg: true, dir: [2]float64{(p.X - pos.X) / L, (p.Z - pos.Z) / L}, length: L}
}

// slotsTakenLocked are the slots o's owner's other pets hold (the owner's
// +0x1cec table, s:0x555340; o's own is given back first, s:0x555460).
func (w *cosRuntime) slotsTakenLocked(o *cosObj) (t [8]bool) {
	for _, p := range w.byOwner[o.owner] {
		if p != o && p.hasSlot && p.slot >= 0 && p.slot < 8 {
			t[p.slot] = true
		}
	}
	return t
}

// act carries a tick's decision out.
func (w *cosRuntime) act(ctx context.Context, cd combatDeps, a cosAction, now time.Time) {
	o := a.o
	cd = cosDepsIn(cd, a.hub)
	switch {
	case a.corpse:
		o.settleMu.Lock()
		if w.remove(o) {
			cosVanish(o)
		}
		o.settleMu.Unlock()
		return
	case a.starve:
		// HGP 0: slot 219 (INFERRED: the pet is put away, not killed).
		sendToCOSOwner(o, cos.OpCOSUpdate, cos.HGPUpdate(o.uid, 0))
		releaseCOS(ctx, o, releaseStore)
		return
	case a.expired:
		releaseCOS(ctx, o, releaseDead)
		return
	}
	if a.townVeto {
		// CGObjPC::vslot_220 (s:0x4eb220): 0x300C {0x0c01} and the region
		// entry vetoed -- the step stopped where it stands.
		if e, ok := cosOwnerEntity(o.owner); ok && e.Session != nil {
			haltForState(a.hub, o.owner)
			_ = e.Session.Send(&proto.Packet{Opcode: OpUniqueNotice, Data: binary.LittleEndian.AppendUint16(nil, NoticeRobberCartTown)})
		}
	}
	if a.leash {
		// CGObjPC vslot_392 (s:0x4f1230 -> FUN_004fd1d0): 0x30E7 {1} and the
		// step stopped (slot +0x4b0, the 0xB023 stop).
		if e, ok := cosOwnerEntity(o.owner); ok && e.Session != nil {
			haltForState(a.hub, o.owner)
			_ = e.Session.Send(&proto.Packet{Opcode: OpTradeLeash, Data: []byte{1}})
		}
	}
	if a.hgp >= 0 {
		sendToCOSOwner(o, cos.OpCOSUpdate, cos.HGPUpdate(o.uid, a.hgp))
		cosSave(ctx, o)
	}
	if a.hp >= 0 {
		o.settleMu.Lock()
		w.mu.Lock()
		current := o.liveLocked() && o.rec.HP == a.hp
		w.mu.Unlock()
		if current {
			sendCOSHP(o, a.hp)
		}
		o.settleMu.Unlock()
	}
	if a.speed > 0 {
		sendCOSSpeed(o, o.row.WalkSpeed, a.speed)
	}
	if a.stunExpired {
		sendPetStatus(o, now)
	}
	// A hit can land between the decision above and its dispatch.
	if a.swing || a.moveTo != nil {
		w.mu.Lock()
		held := o.dead || o.stunUntil.After(now)
		w.mu.Unlock()
		if held {
			return
		}
	}
	// Round 1060: a zone change (cosArrived) since this decision leaves its
	// move in the old zone's coordinates: drop it instead of sending a leg
	// that would put the pet across town in the new zone.
	if a.warp || a.stop || a.moveTo != nil {
		w.mu.Lock()
		stale := o.arrival != a.arrival
		w.mu.Unlock()
		if stale {
			a.warp, a.stop, a.moveTo = false, false, nil
		}
		if a.warp || a.stop {
			sendCOSStop(o)
		}
		if a.moveTo != nil {
			sendCOSMove(o, *a.moveTo)
		}
	}
	if a.giveUp {
		sendToCOSOwner(o, cos.OpCOSCommandAck, cosAttackFail(o.uid, jobs.ErrWrongTarget))
	}
	if a.pickFail != 0 {
		sendToCOSOwner(o, cos.OpCOSCommandAck, pickFail(o.uid, a.pickItem, a.pickFail))
	}
	if a.pickNow {
		cosPick(ctx, cd, o, a.pickItem, now)
	}
	if a.swing {
		if a.pvpKind != 0 {
			cosStrikePlayerSide(ctx, cd, o, a.pvpKind, a.target)
		} else {
			cosStrike(ctx, cd, o, a.target)
		}
	}
}

// cosSave writes o's record.
func cosSave(ctx context.Context, o *cosObj) {
	o.settleMu.Lock()
	defer o.settleMu.Unlock()
	cosSaveLocked(ctx, o)
}

// Caller holds o.settleMu. A delayed tick must not save a dismissed pet.
func cosSaveLocked(ctx context.Context, o *cosObj) {
	d := cosWorld.depsNow()
	if d.store == nil {
		return
	}
	cosWorld.mu.Lock()
	rec, live := o.rec, o.liveLocked()
	cosWorld.mu.Unlock()
	if live {
		_ = d.store.Save(ctx, rec)
	}
}

// sendCOSMove is the 0xB021 of o's leg to dest, to everyone who holds its
// owner.
func sendCOSMove(o *cosObj, dest world.Position) {
	cosWorld.mu.Lock()
	zone, src := o.zone, o.from
	cosWorld.mu.Unlock()
	region, lx, lz := regionLocalOf(zone, dest)
	m := proto.Movement{Kind: 1, Region: region}
	if region&proto.MovementRegionWorldBit != 0 {
		m.X, m.Y, m.Z = int32(lx), int32(dest.Y), int32(lz)
	} else {
		m.LocalX, m.LocalY, m.LocalZ = int16(lx), int16(dest.Y), int16(lz)
	}
	sr, sx, sz := regionLocalOf(zone, src)
	sendAboutCOS(o, proto.OpMovementResponse, encodeMoveEcho(o.uid, m.Encode(), sr, src, sx, sz))
}

// sendCOSStop is the 0xB023 of o where it stands.
func sendCOSStop(o *cosObj) {
	cosWorld.mu.Lock()
	e := world.Entity{CharacterID: int64(o.uid), Zone: o.zone, Pos: o.pos, Heading: o.heading}
	cosWorld.mu.Unlock()
	region, lx, lz := regionLocalOf(e.Zone, e.Pos)
	out := binary.LittleEndian.AppendUint32(nil, o.uid)
	out = binary.LittleEndian.AppendUint16(out, region)
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(lx)))
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(e.Pos.Y)))
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(lz)))
	out = binary.LittleEndian.AppendUint16(out, proto.EncodeMovementAngle(world.WireAngle(e.Heading)))
	sendAboutCOS(o, OpMovementStop, out)
}

// OwnerCOS is OpObjectStatus's owner kind for a COS (round 795, OURS beside
// OwnerCharacter and OwnerMonster): the id is its u32 uid.
const OwnerCOS uint8 = 2

// sendCOSHP is a COS's HP, retail 0x3057's flag 1 (c:0x8a9e30 writes it to
// the COS record +8 whether or not the COS is in view), under OpenSRO's
// head: u8 OwnerCOS, i64 uid, u16 0, u8 1, u32 HP.
func sendCOSHP(o *cosObj, hp int) {
	out := []byte{OwnerCOS}
	out = binary.LittleEndian.AppendUint64(out, uint64(o.uid))
	out = binary.LittleEndian.AppendUint16(out, 0)
	out = append(out, 1)
	out = binary.LittleEndian.AppendUint32(out, uint32(max(0, hp)))
	sendAboutCOS(o, OpObjectStatus, out)
}

// cosDepsIn is cd with h's own monsters and ground.
func cosDepsIn(cd combatDeps, h *world.Hub) combatDeps {
	cd.hub, cd.ground = h, petGround(h, cd.ground)
	if w := unitOf(h); w != nil {
		cd.monsters = w.Monsters
	}
	return cd
}

// A cast in another world may have installed that world's combat deps.
// Only a bare hub without a world uses the fallback ground store.
func petGround(h *world.Hub, fallback *grounditem.Hub) *grounditem.Hub {
	if w := unitOf(h); w != nil {
		return w.Ground
	}
	return fallback
}

// cosGroundItem is the ground item id, ok false when it is gone.
func cosGroundItem(ground *grounditem.Hub, id int64) (grounditem.Item, bool) {
	if ground == nil {
		return grounditem.Item{}, false
	}
	return ground.Get(id)
}

// A different member receives a shared drop in their character bag if
// it has a free slot (even for a stackable item), otherwise in their
// summoned grab pet (READ 0x4d570c). Do not hold the world lock across IO.
func partyPickupPet(ctx context.Context, inv inventory.Store, recipient int64, zone string, now time.Time) (*cosObj, int64, error) {
	slots, err := inv.List(ctx, recipient)
	if err != nil {
		return nil, 0, err
	}
	limit := inventory.PlacementCapacityOf(ctx, inv, recipient)
	free := limit
	for _, slot := range slots {
		if slot.Index >= 0 && slot.Index < limit {
			free--
		}
	}
	if free > 0 {
		return nil, 0, nil
	}
	cosWorld.mu.Lock()
	defer cosWorld.mu.Unlock()
	for _, pet := range cosWorld.byOwner[recipient] {
		if pet.kind == cos.KindAbility && pet.zone == zone && !pet.dead && cos.RentSecondsLeft(pet.rec.RentEnd, now) > 0 {
			return pet, pet.rec.ID, nil
		}
	}
	return nil, 0, inventory.ErrNoRoom
}

// The owner's purse handles gold. Bound items go to the owner. For
// tradable items the party rotates from the pet's position, with the
// collecting pet keeping its owner's turn (READ 0x4d5510).
func cosPick(ctx context.Context, cd combatDeps, o *cosObj, itemUID uint32, now time.Time) {
	cosWorld.mu.Lock()
	// A Follow can cancel the request between decision and dispatch.
	// Never pick the cancelled item or clear its replacement.
	if o.pick != int64(itemUID) {
		cosWorld.mu.Unlock()
		return
	}
	arrival := o.pickArrival
	o.pick = 0
	o.nextSwing = now.Add(cosPickDwell)
	pos, owner, recID, zone := o.pos, o.owner, o.rec.ID, o.zone
	cosWorld.mu.Unlock()
	fail := func(code uint16) {
		sendToCOSOwner(o, cos.OpCOSCommandAck, pickFail(o.uid, itemUID, code))
	}
	d := cosWorld.depsNow()
	e, present := cd.hub.EntityByCharacterID(owner)
	if !present || e.Arrival != arrival || e.Zone != zone || cd.ground == nil || d.bags == nil {
		fail(cosPickBusy)
		return
	}
	probe, ok := cd.ground.Get(int64(itemUID))
	if !ok || probe.Zone != zone || math.Hypot(float64(probe.X)-pos.X, float64(probe.Z)-pos.Z) > cosPickReach {
		fail(cosPickBusy)
		return
	}
	// The owner's ground rules from where the item lies (the 10-unit reach
	// was the pet's own).
	it, code := cd.ground.PickCheck(int64(itemUID), owner, probe.X, probe.Y, probe.Z, samePartyFunc(cd.parties))
	if code != 0 {
		fail(uint16(code))
		return
	}
	// A specialty good can only enter a transport (0x4bc070).
	ownerBag := it.OwnerOnly()
	if !it.Gold {
		ref, err := d.items.GetItem(ctx, it.ItemID)
		if err == nil && isSpecialtyItem(ref) {
			cd.ground.Release(it.ID)
			fail(tradeErrCantStore)
			return
		}
		ownerBag = ownerBag || err != nil || ref == nil || !ref.CanTrade || !ref.CanDrop
	}
	sharing := itemSharePartyOf(cd.parties, owner)
	recipient, bagPet := owner, o
	var shares []goldShare
	if it.Gold {
		shares = pickupGoldShares(cd.hub, sharing, e, it.Quantity)
		bagPet = nil
	} else if ownerBag {
		bagPet = nil
	} else if sharing != nil {
		anchor := e
		anchor.Pos = pos
		recipient = roundRobinRecipient(cd.hub, cd.parties, sharing, anchor)
		if recipient != owner {
			var routeErr error
			bagPet, recID, routeErr = partyPickupPet(ctx, cd.inv, recipient, zone, now)
			if routeErr != nil {
				cd.ground.Release(it.ID)
				if errors.Is(routeErr, inventory.ErrNoRoom) {
					fail(0x1807)
				} else {
					fail(cosPickBusy)
				}
				return
			}
		}
	}
	if !it.Gold && it.Instance == nil {
		if inst, ok := freshDropInstance(ctx, it.ItemID); ok {
			it.Instance = &inst
		}
	}
	key := pickupLedgerKey(it)
	var before []inventory.Slot
	var err error
	if bagPet == nil {
		err = applyPickup(ctx, txn.For(cd.chars, cd.inv), cd.chars, cd.inv, it, key, recipient, shares)
	} else {
		before, err = d.bags.List(ctx, recID)
		if err == nil {
			err = applyPickup(ctx, txn.For(cd.chars, d.bags), cd.chars, d.bags, it, key, recID, nil)
		}
	}
	if errors.Is(err, txn.ErrAlreadyApplied) {
		if gone, ok := cd.ground.Remove(it.ID); ok {
			broadcastGroundRemoval(cd.hub, gone, 0)
		}
		fail(cosPickBusy)
		return
	}
	if err != nil {
		cd.ground.Release(it.ID)
		switch {
		case errors.Is(err, inventory.ErrNoRoom) && recipient != owner:
			fail(0x1807)
		case errors.Is(err, inventory.ErrNoRoom) && bagPet == nil:
			fail(0x18b5) // COSPETERR_CANT_PICKITEM2: the owner's bag is full
		case errors.Is(err, inventory.ErrNoRoom):
			fail(0x18b4) // COSPETERR_CANT_PICKITEM1: the pet's bag is full
		default:
			fail(cosPickBusy)
		}
		return
	}
	cd.ground.Remove(it.ID)
	metrics.ItemPicked("pet", it.Gold)
	e, inWorld := cd.hub.EntityByCharacterID(owner)
	if bagPet == nil {
		qty := it.Quantity
		if it.Gold {
			for _, g := range shares {
				tellGold(ctx, cd.chars, cd.hub, g.characterID, sharing != nil)
			}
			qty = int32(shares[0].amount)
		}
		sendPickupCredit(cd.hub, recipient, it, qty)
		sendToCOSOwner(o, cos.OpCOSCommandAck, pickOK(o.uid, itemUID))
	} else {
		// A grant can fill an existing stack and start another one.
		changes := cosPickedSlots(ctx, d, recID, it.ItemID, before)
		for _, item := range changes {
			out := binary.LittleEndian.AppendUint32([]byte{itemOpOK, 0x11}, bagPet.uid)
			out = append(out, item.Slot)
			out = append(out, item.Record...)
			sendToCOSOwner(bagPet, OpItemMoveResult, out)
		}
		if bagPet != o || len(changes) == 0 {
			// The collecting pet received no slot update to finish its order.
			sendToCOSOwner(o, cos.OpCOSCommandAck, pickOK(o.uid, itemUID))
		}
	}
	notifyItemShare(cd.hub, sharing, recipient, it)
	if inWorld {
		broadcastPickUpMotion(cd.hub, e.Zone, int64(o.uid), pos.X, pos.Z, it)
	}
	broadcastGroundRemoval(cd.hub, it, owner)
}

func cosPickedSlots(ctx context.Context, d cosDeps, recID, itemID int64, before []inventory.Slot) []cos.DataItem {
	after, err := d.bags.List(ctx, recID)
	if err != nil {
		return nil
	}
	counts := make(map[int]int)
	for _, sl := range before {
		if sl.ItemID == itemID {
			counts[sl.Index] = sl.Quantity
		}
	}
	var changed []inventory.Slot
	for _, sl := range after {
		if sl.ItemID == itemID && sl.Quantity > counts[sl.Index] {
			// BAG_PICK adds to the client's stack (0x87eb50 case 0x11).
			sl.Quantity -= counts[sl.Index]
			changed = append(changed, sl)
		}
	}
	return cosBagRecords(ctx, d, changed)
}

// cosAttack is the row's col-83 skill as the monsters' table reads it.
func cosAttack(row species.Row) (combat.MonsterSkill, bool) {
	l := cosWorld.depsNow().skillLookup
	if l == nil {
		return combat.MonsterSkill{}, false
	}
	a := row.Attacks(l)
	return a.Primary, a.HasPrimary
}

// cosParryRate is a COS's parry rate (param 9): its characterdata row's col
// 75 (species.Row.ParryRate). INFERRED from the monster publisher (a COS's
// own stat publisher was not read in round 894); a row carrying 0 takes
// combat.MonsterRate(level), the fallback a monster row with 0 takes (OPEN,
// combat.MonsterRate).
func cosParryRate(row species.Row) float64 {
	if row.ParryRate() > 0 {
		return float64(row.ParryRate())
	}
	return combat.MonsterRate(row.Level)
}

// cosAttackRange is the reach of the row's attack (its skill's range; 10
// without one, OURS).
func cosAttackRange(row species.Row) float64 {
	if s, ok := cosAttack(row); ok && s.Range > 0 {
		return float64(s.Range)
	}
	return 10
}

// cosAttackReuse is the row's attack cadence (its skill's reuse; 2 s
// without one, OURS).
func cosAttackReuse(row species.Row) time.Duration {
	if s, ok := cosAttack(row); ok && s.ReuseMs > 0 {
		return time.Duration(s.ReuseMs) * time.Millisecond
	}
	return 2 * time.Second
}

// cosStrike is a growth pet's blow on monster id: its skill's damage range,
// halved below 30 % HGP (s:0x4d60a0's 50 on the damage params), resolved
// against the monster's defence, booked to the owner.
func cosStrike(ctx context.Context, cd combatDeps, o *cosObj, id int64) {
	if cd.monsters == nil {
		return
	}
	m, ok := cd.monsters.Get(id)
	if !ok || m.HP <= 0 {
		return
	}
	cosWorld.mu.Lock()
	owner := o.owner
	cosWorld.mu.Unlock()
	if !mayStrikeMonster(owner, m) {
		return
	}
	pet := o.attackSnapshot()
	defender := monsterDefence(m)
	at := combat.AttackType(pet.skill.AttType)
	magical := !at.IsPhysical()
	flat, pct, factor := defender.armour(magical, at)
	mods := combat.NeutralModifiers()
	mods.Magical = magical
	mods.Power = factor
	mods.Final = defender.taken
	hitsByPet := pet.strike(m.Level, defender.parry, combat.Mitigation{Flat: flat, Percent: pct}, monsterBlockChance(m, at, monsterEvasion), monsterEvasion, m.ID, mods)
	dmg := 0
	for _, h := range hitsByPet {
		dmg += h.damage
	}
	if dmg <= 0 {
		return
	}
	updated, died, ok, watchers, hits := damageMonsterWatched(cd.hub, cd.monsters, id, owner, dmg)
	if !ok {
		return
	}
	if cosTrace {
		cosWorld.depsNow().logger.Info("cos: a pet struck", "cos", o.uid, "monster", id, "damage", dmg, "hp", updated.HP, "died", died)
	}
	// Round 1078: the blow names the pet that struck (Striker), to every
	// watcher in view and on the killing blow too, so each client can play
	// the pet's swing -- a player's blow carries no striker.
	msg := &MonsterDamaged{MonsterID: id, Damage: int32(dmg), RemainingHP: int32(updated.HP), Striker: uint32(o.uid)}
	for _, e := range watchers {
		sendMonsterPush(e.Session, &proto.Packet{Opcode: OpMonsterDamaged, Data: msg.Encode()})
	}
	if !died {
		// Round 894: the record names the pet itself, not its owner -- the
		// damage pass's record carries the actor's own id (param_2[2],
		// Combat_ApplyActionEffects s:0x593800, READ), and the actor of a
		// pet's blow is the pet (INFERRED: the pet's swing path is not
		// traced). The AI can face a COS (targetEntity, round 804). Its hate
		// is the blow's damage: one hit, no tant row, no p187 of a pet's own.
		noteBlow(cd.monsters, id, owner, blowRecord{attacker: int64(o.uid), damage: dmg, hate: dmg})
		return
	}
	cosWorld.mu.Lock()
	o.target = 0
	cosWorld.mu.Unlock()
	noteMonsterKilled(cd.hub, cd.parties, hits, updated)
	statusFX.forgetMonster(id)
	if err := statusFX.settleKill(ctx, cd, statusKill{monster: m, killer: owner, damage: dmg, updated: updated, hits: hits}, watchers); err != nil {
		cosWorld.depsNow().logger.Warn("cos: a pet's kill did not settle", "cos", o.uid, "monster", id, "err", err)
		return
	}
	if cosTrace {
		cosWorld.depsNow().logger.Info("cos: a pet killed", "cos", o.uid, "monster", id, "owner", owner, "watchers", len(watchers))
	}
}
