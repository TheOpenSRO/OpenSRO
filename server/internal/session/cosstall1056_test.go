package session

import (
	"context"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// wall1056 puts partWallRegion's wall at world x 30, z -60..60 of Jangan's
// frame.
func wall1056(t *testing.T) {
	t.Helper()
	SetNavmesh(navmesh.NewWorld(nil, map[int]*navmesh.Region{worldmap.RegionID(97, 168): partWallRegion(990)}))
	t.Cleanup(func() { SetNavmesh(nil) })
}

// stand1056 puts owner at (x, z), standing.
func stand1056(t *testing.T, hub *world.Hub, owner int64, x, z float64) world.Entity {
	t.Helper()
	e, ok := hub.EntityByCharacterID(owner)
	if !ok {
		t.Fatal("the owner is not in the world")
	}
	if _, ok := hub.Relocate(e.Session, world.Position{X: x, Z: z}, world.MoveRelocate, 0); !ok {
		t.Fatal("the owner did not move")
	}
	e, _ = hub.EntityByCharacterID(owner)
	return e
}

// ticks1056 runs n COS passes from now and answers the time after them.
func ticks1056(now time.Time, n int) time.Time {
	for i := 0; i < n; i++ {
		now = now.Add(cosTick)
		cosWorld.tick(context.Background(), now)
	}
	return now
}

func add1056(t *testing.T, owner world.Entity, kind int, x, z float64) *cosObj {
	t.Helper()
	o := combatPet997(t, owner, kind)
	o.row.BCRadius, o.row.RunSpeed, o.row.WalkSpeed = 5, 60, 20
	o.pos = world.Position{X: x, Z: z}
	o.rec.RentEnd = time.Now().Add(24 * time.Hour)
	o.regenAt, o.rentAt = time.Now().Add(time.Hour), time.Now().Add(time.Hour)
	return o
}

// Round 1056: a pet a wall holds is put on its owner after ten moves that got
// it nowhere (s:0x559010 -> 0x5599c0); a transport stays at the wall.
func TestRound1056PetComesBackFromAWall(t *testing.T) {
	for _, kind := range []int{cos.KindGrowth, cos.KindAbility, cos.KindTransport} {
		rig := newCOSRig(t, 20)
		wall1056(t)
		owner := stand1056(t, cosWorld.depsNow().hub, rig.charID, -60, 0)
		o := add1056(t, owner, kind, 31, 0)
		now := ticks1056(time.Now(), 8)
		if o.pos.X < 30 {
			t.Fatalf("kind %d went through the wall: %+v", kind, o.pos)
		}
		now = ticks1056(now, 12)
		through := cosDistance(o.pos, owner.Pos) < 1
		if want := cos.WalksAsPet(kind); through != want {
			t.Fatalf("kind %d after two seconds at the wall: at %+v, back with its owner %v, want %v", kind, o.pos, through, want)
		}
		if kind == cos.KindTransport {
			ticks1056(now, 300)
			if o.pos.X < 30 {
				t.Fatalf("the transport left its wall: %+v", o.pos)
			}
			continue
		}
		if len(rig.drain()[OpMovementStop]) == 0 {
			t.Fatalf("kind %d: its owner's client was not told where it is", kind)
		}
	}
}

// Round 1056: a pet with a clear way is never put on its owner, however long
// it follows.
func TestRound1056ClearWayIsWalked(t *testing.T) {
	rig := newCOSRig(t, 20)
	wall1056(t)
	hub := cosWorld.depsNow().hub
	owner := stand1056(t, hub, rig.charID, 300, 300)
	o := add1056(t, owner, cos.KindGrowth, 100, 300)
	now, last := time.Now(), o.pos
	for i := 0; i < 200; i++ {
		if i%40 == 20 {
			owner = stand1056(t, hub, rig.charID, 300+float64(i), 300)
		}
		now = ticks1056(now, 1)
		if d := cosDistance(last, o.at(now)); d > 12 {
			t.Fatalf("pass %d: the pet jumped %.1f", i, d)
		}
		last = o.at(now)
	}
	if d := cosDistance(last, owner.Pos); d > petIdleLeave {
		t.Fatalf("the pet is %.1f behind", d)
	}
}

// Round 1056: the count. Twenty units from where it set out is somewhere; a
// move begun while walking keeps the older place.
func TestRound1056StallCount(t *testing.T) {
	o := &cosObj{}
	for i := 0; i < 9; i++ {
		o.moveBegins(world.Position{})
		o.moveEnded(world.Position{X: 19.9})
	}
	if o.stalled() {
		t.Fatal("nine: not yet")
	}
	o.moveBegins(world.Position{})
	o.moveEnded(world.Position{X: 20})
	if o.stalled() {
		t.Fatal("20 away does not count")
	}
	o.moving = true
	o.moveBegins(world.Position{X: 500})
	if o.stallFrom != (world.Position{}) {
		t.Fatal("a walking COS keeps where it set out from")
	}
	o.moveEnded(world.Position{X: 1})
	if !o.stalled() {
		t.Fatal("ten: stalled")
	}
}

// Round 1056 (OURS): an attack pet that cannot get to its target gives it up,
// tells its owner's client, and comes back.
func TestRound1056AttackPetGivesUp(t *testing.T) {
	w := startFriendWorld(t)
	SetCOSDeps(cos.NewMemStore(), nil, cosFixtureTable(t), nil, nil, nil, w.chars, w.hub, nil, nil)
	t.Cleanup(func() { cosWorld.deps.Store(nil) })
	wall1056(t)
	owner := stand1056(t, w.hub, w.aria.id, 60, 0)
	m := w.monsters.Spawn(owner.Zone, "Dummy", -60, 0, 0, 5000, 0, 0, 0)
	o := add1056(t, owner, cos.KindGrowth, 60, 0)
	o.runSpeed = 16 // matched to a walking owner
	o.target = m.ID
	now := ticks1056(time.Now(), 1)
	if o.runSpeedNow() != 60 {
		t.Fatalf("a fighting pet runs at %v, want its own 60", o.runSpeedNow())
	}
	now = ticks1056(now, 25)
	if o.target != 0 || o.pos.X < 30 {
		t.Fatalf("still after the target %d at %+v", o.target, o.pos)
	}
	// Its owner beyond the wall as well: it comes there.
	owner = stand1056(t, w.hub, w.aria.id, -60, 0)
	ticks1056(now, 25)
	if cosDistance(o.pos, owner.Pos) > petIdleLeave {
		t.Fatalf("the pet is at %+v, its owner at %+v", o.pos, owner.Pos)
	}
}

// Round 1056 (OURS): a pet at work is not left two regions behind.
func TestRound1056BusyPetFollowsAcrossRegions(t *testing.T) {
	w := startFriendWorld(t)
	SetCOSDeps(cos.NewMemStore(), nil, cosFixtureTable(t), nil, nil, nil, w.chars, w.hub, nil, nil)
	t.Cleanup(func() { cosWorld.deps.Store(nil) })
	owner := stand1056(t, w.hub, w.aria.id, 6000, 0)
	m := w.monsters.Spawn(owner.Zone, "Dummy", 0, 0, 0, 5000, 0, 0, 0)
	o := add1056(t, owner, cos.KindGrowth, 100, 0)
	o.target = m.ID
	ticks1056(time.Now(), 2)
	if o.target != 0 || cosDistance(o.pos, owner.Pos) > 1 {
		t.Fatalf("target %d at %+v, want with its owner", o.target, o.pos)
	}
}

// Round 1056: past 1000 from its transport an owner's step away is refused as
// it is asked for, one back toward it is taken; inside, both are.
func TestRound1056LeashRefusesTheStep(t *testing.T) {
	rig := newCOSRig(t, 20)
	hub := cosWorld.depsNow().hub
	owner := stand1056(t, hub, rig.charID, 1001, 0)
	cart := add1056(t, owner, cos.KindTransport, 0, 0)
	now := time.Now()
	away := world.MoveOrder{Dest: world.Position{X: 1500}}
	back := world.MoveOrder{Dest: world.Position{X: 500}}
	if !leashRefuses(owner, away, now) || leashRefuses(owner, back, now) {
		t.Fatal("past the leash: away refused, back taken")
	}
	if !leashRefuses(owner, world.MoveOrder{Heading: true, HeadingRadians: math.Pi / 2}, now) ||
		leashRefuses(owner, world.MoveOrder{Heading: true, HeadingRadians: 3 * math.Pi / 2}, now) {
		t.Fatal("the arrow keys: away refused, back taken")
	}
	cart.pos.X = 2
	if leashRefuses(owner, away, now) {
		t.Fatal("999 away: taken")
	}
	cart.pos.X = 0

	// Through the client's own request: 0x30E7 {1}, and nobody moves.
	rig.drain()
	region, lx, lz := regionLocalOf(owner.Zone, world.Position{X: 1300})
	req := []byte{1}
	req = binary.LittleEndian.AppendUint16(req, region)
	req = binary.LittleEndian.AppendUint16(req, uint16(int16(lx)))
	req = binary.LittleEndian.AppendUint16(req, 0)
	req = binary.LittleEndian.AppendUint16(req, uint16(int16(lz)))
	e, _ := hub.EntityByCharacterID(rig.charID)
	if err := moveByRequest(e.Session, req, hub, nil); err != nil {
		t.Fatal(err)
	}
	got := rig.drain()
	if len(got[OpTradeLeash]) != 1 || len(got[OpMovementStop]) != 1 {
		t.Fatalf("answers: %d leash notices, %d stops, want one each", len(got[OpTradeLeash]), len(got[OpMovementStop]))
	}
	if e, _ = hub.EntityByCharacterID(rig.charID); e.Move != nil || e.Pos.X != 1001 {
		t.Fatalf("the owner moved: %+v %+v", e.Pos, e.Move)
	}

	// A pet has no leash on its owner.
	cart.kind = cos.KindGrowth
	if leashRefuses(owner, away, now) {
		t.Fatal("a pet holds nobody")
	}
}
