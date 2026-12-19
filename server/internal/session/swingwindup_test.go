package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Use the combat fixture's weapon with a timed base row. Distinct windup
// components catch dropping either one. Recovery extends the reuse floor.
func timedSwingRef() itemsAndSkills {
	ref := swordRef(500)
	base := ref.skills[2]
	base.Activity, base.PreparingTimeMs, base.CastingTimeMs, base.ActionDurationMs = 2, 135, 165, 350
	return ref
}

func TestBaseWindupAndReuse(t *testing.T) {
	monsters := combat.NewHub()
	m := monsters.Spawn("jangan", "Mangyang", 2, 0, 0, 100000, 0, 0, 0)
	f := startFight(t, timedSwingRef(), monsters)
	defer keepUp.Cancel(f.id)
	start := time.Now()
	f.attack(m.ID)
	ar, at, _ := f.result()
	if ar.Error != "" || ar.MonsterDamage <= 0 || at.Sub(start) < 300*time.Millisecond || at.Sub(start) > 550*time.Millisecond {
		t.Fatalf("first swing after %v: %+v", at.Sub(start), ar)
	}
	// The repeat must pass the cooldown gate, then wind up. Counting
	// windup twice would put the second hit 950ms after the first.
	ar, at2, _ := f.result()
	gap := at2.Sub(at)
	if ar.Error != "" || ar.MonsterDamage <= 0 || gap < 600*time.Millisecond || gap > 860*time.Millisecond {
		t.Fatalf("second swing after %v: %+v", gap, ar)
	}
}

func waitForSwing(t *testing.T, f *fightConn, target int64) {
	t.Helper()
	until := time.Now().Add(time.Second)
	for {
		if id, ok := keepUp.Target(f.id); ok && id == target {
			break
		}
		if time.Now().After(until) {
			t.Fatal("swing never armed")
		}
		time.Sleep(time.Millisecond)
	}
}

// Walking away once the shot is underway leaves that hit intact.
// The next swing still needs to approach the monster.
func TestBaseWindupReach(t *testing.T) {
	monsters := combat.NewHub()
	m := monsters.Spawn("jangan", "Mangyang", 2, 0, 0, 100000, 0, 0, 0)
	f := startFight(t, timedSwingRef(), monsters)
	defer keepUp.Cancel(f.id)
	f.attack(m.ID)
	waitForSwing(t, f, m.ID)
	monsters.SetMotion(m.ID, 100, 0, 1e9, 0)
	monsters.StepCells(1, nil, nil)
	if hit, _, _ := f.result(); hit.Error != "" || hit.MonsterDamage <= 0 {
		t.Fatalf("pending shot %+v", hit)
	}
	if repeat, _, _ := f.result(); repeat.Error != refusedTooFar {
		t.Fatalf("repeat %+v", repeat)
	}
}

func TestBaseWindupInterrupted(t *testing.T) {
	for _, stun := range []bool{false, true} {
		name := "cancel"
		if stun {
			name = "stun"
		}
		t.Run(name, func(t *testing.T) {
			monsters := combat.NewHub()
			m := monsters.Spawn("jangan", "Mangyang", 2, 0, 0, 100000, 0, 0, 0)
			f := startFight(t, timedSwingRef(), monsters)
			defer keepUp.Cancel(f.id)
			f.attack(m.ID)
			waitForSwing(t, f, m.ID)
			if stun {
				timingStates(t, f.id, statuseffect.SlotStun)
			} else {
				cancelActions(f.id)
			}
			time.Sleep(400 * time.Millisecond)
			if cur, ok := monsters.Get(m.ID); !ok || cur.HP != 100000 {
				t.Fatalf("damage after interruption: %v", cur.HP)
			}
			if _, ok := keepUp.Target(f.id); ok {
				t.Fatal("repeat survived interruption")
			}
		})
	}
}

func TestBaseWindupIdentity(t *testing.T) {
	pending := swingWindup{row: 2, caster: 7, target: 10}
	attacker := world.Entity{Arrival: 7, Zone: "jangan"}
	row := &refdata.Skill{ID: 2}
	here := attacker.Pos
	if !pending.valid(row, attacker, 10, here) {
		t.Fatal("unchanged swing refused")
	}
	if pending.valid(nil, attacker, 10, here) || pending.valid(&refdata.Skill{ID: 3}, attacker, 10, here) ||
		pending.valid(row, attacker, 11, here) {
		t.Fatal("lost or changed weapon or new target arrival passed")
	}
	attacker.Arrival++
	if pending.valid(row, attacker, 10, here) {
		t.Fatal("new caster arrival passed")
	}
}

func TestBaseWindupPvP(t *testing.T) {
	w := startFriendWorld(t)
	ctx := context.Background()
	for _, id := range []int64{w.aria.id, w.bram.id} {
		if err := w.chars.SetLeveling(ctx, id, 70, 0, 0, 120, 120); err != nil {
			t.Fatal(err)
		}
		w.hub.SetLevel(id, 70)
		if err := w.chars.ResetHP(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	jobStates.Store(w.aria.id, jobs.StateThief)
	jobStates.Store(w.bram.id, jobs.StateTrader)
	t.Cleanup(func() { cancelActions(w.aria.id); jobStates.Delete(w.aria.id); jobStates.Delete(w.bram.id) })
	e := entity(t, w.hub, w.aria.id)
	eq := fixedEquipment{worn: []equipment.Equipped{{Slot: equipment.SlotWeapon, ItemID: 100, Durability: 50}}}
	d := combatDeps{hub: w.hub, chars: w.chars, items: timedSwingRef(), eq: eq, skills: skill.NewMemStore()}
	hp := func() int {
		c, err := w.chars.GetByID(ctx, w.bram.id)
		if err != nil {
			t.Fatal(err)
		}
		return c.HP
	}
	before := hp()
	start := time.Now()
	for i := 0; i < 2; i++ {
		if err := handlePvPAttack(ctx, e.Session, d, e.CharacterID, PvPTargetCharacter, w.bram.id); err != nil {
			t.Fatal(err)
		}
	}
	if hp() != before {
		t.Fatal("PvP damage before release")
	}
	hit, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
	if err != nil || hit.Error != "" || hit.MonsterID != w.bram.id || hit.TargetType != TargetCharacter || time.Since(start) < 300*time.Millisecond {
		t.Fatalf("PvP swing after %v: %+v err=%v", time.Since(start), hit, err)
	}
}
