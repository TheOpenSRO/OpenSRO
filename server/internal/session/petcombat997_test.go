package session

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Register an actual world COS with a unique object id, separate from its
// owner's character id. Its health and its world position are its own.
func combatPet997(t *testing.T, owner world.Entity, kind int) *cosObj {
	t.Helper()
	o := &cosObj{owner: owner.CharacterID, kind: kind, zone: owner.Zone, pos: owner.Pos, lastTick: time.Now()}
	o.rec.HP, o.row.MaxHP, o.rec.HGP, o.row.Level = 50000, 50000, 10000, 1
	cosWorld.add(o)
	t.Cleanup(func() { cosWorld.remove(o) })
	return o
}

func petFight997(t *testing.T, rows ...*refdata.Skill) (*friendWorld, world.Entity, world.Entity) {
	t.Helper()
	ctx := context.Background()
	w := startFriendWorld(t, rows...)
	for _, id := range []int64{w.aria.id, w.bram.id} {
		if err := w.chars.SetLeveling(ctx, id, 70, 0, 0, 120, 120); err != nil {
			t.Fatal(err)
		}
		w.hub.SetLevel(id, 70)
		t.Cleanup(func() { jobStates.Delete(id); battleStates.Delete(id); battleTold.Delete(id) })
	}
	jobStates.Store(w.aria.id, jobs.StateThief)
	jobStates.Store(w.bram.id, jobs.StateTrader)
	b, _ := w.hub.EntityByCharacterID(w.bram.id)
	a, _ := w.hub.EntityByCharacterID(w.aria.id)
	return w, a, b
}

func TestPet997StandaloneStun(t *testing.T) {
	r := &refdata.Skill{ID: 997010, GroupID: 997010, BasicCode: "SKILL_TEST_STUN_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3,
		ActionKind: 0, Activity: 2, TargetRequired: true, NoCombatParam: true, ZeroDamage: true, ReqCastWeapon1: 255, ReqCastWeapon2: 255,
		StatusParams: "st:5000,100,3", ParamWords: words(0, run("st", 5000, 100, 3))}
	w, a, b := petFight997(t, r)
	prev := cosWorld.deps.Load()
	cosWorld.deps.Store(&cosDeps{hub: w.hub, enabled: true})
	t.Cleanup(func() { cosWorld.deps.Store(prev) })
	pet := combatPet997(t, b, cos.KindGrowth)
	cosWorld.mu.Lock()
	pet.pos = a.Pos
	cosWorld.mu.Unlock()
	ar := w.cast(t, &UseSkillRequest{SkillID: r.ID, TargetType: TargetEntity, TargetMonsterID: int64(pet.uid), HasTargetType: true})
	if ar.Error != "" {
		t.Fatal(ar.Error)
	}
	st, err := DecodeObjectStatus(w.bram.expect(t, OpObjectStatus).Data)
	if err != nil || st.Mask != 0x4000 || st.OwnerID != int64(pet.uid) || st.OwnerKind != OwnerCOS {
		t.Fatalf("pet status %+v %v", st, err)
	}
	if !statusFX.characterCanMove(b.CharacterID) || !inBattle(b.CharacterID, time.Now()) {
		t.Fatal("the owner should enter combat without being stunned")
	}
}

func TestPet997HawkOnTransport(t *testing.T) {
	ctx := context.Background()
	hawk := testHawk988()
	shot := r785Rows()[r785Link]
	w, a, b := petFight997(t, hawk, shot)
	o := combatPet997(t, b, cos.KindTransport)
	cosWorld.mu.Lock()
	o.pos = a.Pos
	cosWorld.mu.Unlock()
	before, _ := w.chars.GetByID(ctx, b.CharacterID)
	w.cast(t, &UseSkillRequest{SkillID: hawk.ID, TargetType: TargetNone, HasTargetType: true})
	ar := w.cast(t, &UseSkillRequest{SkillID: shot.ID, TargetType: TargetEntity, TargetMonsterID: int64(o.uid), HasTargetType: true})
	if ar.Error != "" || ar.MonsterDied {
		t.Fatalf("arrow %+v", ar)
	}
	for _, c := range []*friendClient{w.aria, w.bram} {
		for {
			h, err := DecodeSkillCast(c.expect(t, OpSkillCast).Data)
			if err != nil {
				t.Fatal(err)
			}
			if h.Phase == CastPhaseSummon {
				if h.TargetType != TargetEntity || h.TargetID != int64(o.uid) || h.SkillID != hawk.ID {
					t.Fatalf("wrong dive %+v", h)
				}
				break
			}
		}
		c.expect(t, OpPlayerStruck)
		p := c.expect(t, OpPlayerStruck).Data
		if p[4] != OwnerCOS || binary.LittleEndian.Uint32(p[5:]) != o.uid || p[13]&16 == 0 {
			t.Fatalf("hawk struck wrong target %x", p)
		}
	}
	after, _ := w.chars.GetByID(ctx, b.CharacterID)
	if after.HP != before.HP {
		t.Fatal("hawk damaged owner")
	}
}

func TestPet997HawkRetests(t *testing.T) {
	z, d := defenseWorld(t)
	a, _ := d.hub.EntityByCharacterID(z.ariaChar)
	b, _ := d.hub.EntityByCharacterID(z.bramChar)
	jobStates.Store(a.CharacterID, jobs.StateThief)
	jobStates.Store(b.CharacterID, jobs.StateTrader)
	t.Cleanup(func() { jobStates.Delete(a.CharacterID); jobStates.Delete(b.CharacterID) })
	o := combatPet997(t, b, cos.KindGrowth)
	hit := func() int {
		hawkStrike(d, a, testHawk988(), int64(o.uid), true, 72)
		cosWorld.mu.Lock()
		defer cosWorld.mu.Unlock()
		return o.rec.HP
	}
	hp := hit()
	if hp >= 50000 {
		t.Fatal("legal hawk hit missed pet")
	}
	jobStates.Store(a.CharacterID, jobs.StateHunter)
	if hit() != hp {
		t.Fatal("hit after relation changed")
	}
	jobStates.Store(a.CharacterID, jobs.StateThief)
	cosWorld.mu.Lock()
	o.pos.X += 20000
	cosWorld.mu.Unlock()
	if hit() != hp {
		t.Fatal("used owner distance instead of pet distance")
	}
	cosWorld.mu.Lock()
	o.pos = a.Pos
	cosWorld.mu.Unlock()
	cosWorld.remove(o)
	if hit() != hp {
		t.Fatal("hit after dismissal")
	}
}

func TestPet997StunAndRecovery(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	a, _ := d.hub.EntityByCharacterID(z.ariaChar)
	b, _ := d.hub.EntityByCharacterID(z.bramChar)
	prev := cosWorld.deps.Load()
	cosWorld.deps.Store(&cosDeps{hub: d.hub, enabled: true})
	t.Cleanup(func() { cosWorld.deps.Store(prev) })
	o := combatPet997(t, a, cos.KindGrowth)
	cosWorld.mu.Lock()
	o.moving, o.legStart, o.from, o.to, o.legSpeed = true, time.Now().Add(-time.Second), a.Pos, a.Pos, 5
	o.to.X += 100
	o.targetKind, o.target = PvPTargetCharacter, b.CharacterID
	cosWorld.mu.Unlock()
	defenseRecord(t, 99709, z.bramChar, z.ariaChar, run("abnb", 150), run("st", 5000, 100, 3))
	defendPlayer(ctx, d, a, o.uid, pcTarget(b), []pvpHit{{damage: 8}})
	if !statusFX.characterCanMove(a.CharacterID) || o.moving || o.pos.X <= o.from.X || o.pos.X >= o.to.X {
		t.Fatal("pet stun did not stop only the attacker")
	}
	now := time.Now()
	st := petStatus(o, now)
	if st.Mask != 0x4000 || len(st.Levels) != 1 || st.Levels[0] != 3 || len(cosSpawnFrames(a.CharacterID, now)) != 2 {
		t.Fatalf("missing stun %+v", st)
	}
	check := func(want uint32) {
		t.Helper()
		for _, packet := range z.aria.barrier(t) {
			if packet.Opcode != OpObjectStatus {
				continue
			}
			msg, err := DecodeObjectStatus(packet.Data)
			if err != nil || msg.OwnerKind != OwnerCOS || msg.OwnerID != int64(o.uid) || msg.Mask != want {
				t.Fatalf("bad status %+v %v", msg, err)
			}
			return
		}
		t.Fatalf("missing status %#x", want)
	}
	check(0x4000)
	cosWorld.tick(ctx, now.Add(100*time.Millisecond))
	if o.moving || !o.nextSwing.IsZero() || o.target != b.CharacterID {
		t.Fatal("stun lost target or let pet attack")
	}
	cosWorld.mu.Lock()
	o.nextSwing = now.Add(time.Hour)
	cosWorld.mu.Unlock()
	cosWorld.tick(ctx, o.stunUntil)
	if !o.stunUntil.IsZero() || len(cosSpawnFrames(a.CharacterID, time.Now())) != 1 {
		t.Fatal("stun did not expire")
	}
	check(0)
	vehicle := combatPet997(t, a, cos.KindTransport)
	row := &refdata.Skill{StatusParams: "st:2000,100,3"}
	for _, obj := range []*cosObj{vehicle, o} {
		target, ok := resolvePvPTarget(d.hub, b, PvPTargetCOS, int64(obj.uid))
		if !ok {
			t.Fatal("missing target")
		}
		playerStates(ctx, d, b.CharacterID, target, row)
	}
	if !vehicle.stunUntil.IsZero() || o.stunUntil.IsZero() {
		t.Fatal("direct stun must affect growth pets only")
	}
}
