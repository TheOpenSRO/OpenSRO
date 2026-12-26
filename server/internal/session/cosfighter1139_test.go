package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// fight1139 is Bram with a companion of kind dist from a monster, and a tick
// function of 100 ms passes.
func fight1139(t *testing.T, kind int, dist float64) (w *friendWorld, owner world.Entity, o *cosObj, hp func() int, ticks func(n int)) {
	t.Helper()
	w, _, owner = petFight997(t)
	prev := cosWorld.deps.Load()
	cosWorld.deps.Store(&cosDeps{hub: w.hub, enabled: true, skillLookup: func(id int64) (species.SkillRow, bool) {
		// The first skill has no chance to be drawn, the second has.
		r := species.SkillRow{ReuseMs: 1000, Range: 10, AttMin: 1, AttMax: 1, ChanceKnown: true}
		if id == 2 {
			r.Range, r.AttMin, r.AttMax, r.Chance = 40, 30, 30, 100
		}
		return r, id == 1 || id == 2
	}})
	t.Cleanup(func() { cosWorld.deps.Store(prev) })
	m, ok := w.monsters.Get(w.monster)
	if !ok {
		t.Fatal("no monster")
	}
	o = add1056(t, owner, kind, m.X+dist, m.Z)
	o.row.Skills[0], o.row.Skills[1] = 1, 2
	now := time.Now()
	hp = func() int {
		m, _ := w.monsters.Get(w.monster)
		return m.HP
	}
	ticks = func(n int) { now = ticks1056(now, n) }
	return w, owner, o, hp, ticks
}

func struck1139(t *testing.T, w *friendWorld, owner int64) {
	t.Helper()
	m, _ := w.monsters.Get(w.monster)
	if _, err := landMonsterBlow(context.Background(), strikeDeps{chars: w.chars, hub: w.hub}, m, owner, monsterStrikeOutcome{damage: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestFighter1139StrikesWhatStruckItsOwner(t *testing.T) {
	w, owner, o, hp, ticks := fight1139(t, cos.KindFighter, 20)
	full := hp()
	ticks(20)
	if o.target != 0 || hp() != full {
		t.Fatalf("it started a fight: target %d, the monster at %d of %d", o.target, hp(), full)
	}
	struck1139(t, w, owner.CharacterID)
	ticks(20)
	if hp() >= full {
		t.Fatalf("the monster that struck its owner is unhurt (target %d)", o.target)
	}
}

func TestFighter1139Limits(t *testing.T) {
	t.Run("an escort does not fight", func(t *testing.T) {
		w, owner, o, hp, ticks := fight1139(t, cos.KindEscort, 20)
		full := hp()
		struck1139(t, w, owner.CharacterID)
		ticks(20)
		if o.target != 0 || hp() != full {
			t.Fatalf("target %d, the monster at %d of %d", o.target, hp(), full)
		}
	})
	t.Run("out of sight", func(t *testing.T) {
		w, _, o, _, _ := fight1139(t, cos.KindFighter, fighterSight+20)
		cd := combatDeps{hub: w.hub, monsters: w.monsters}
		o.ownerFoe = w.monster
		o.fighterAcquireLocked(cd, o.pos, time.Now())
		if o.target != 0 {
			t.Fatal("it saw a monster past its sight")
		}
		o.scanAt, o.following = time.Time{}, true
		near := o.pos
		near.X -= 100
		o.fighterAcquireLocked(cd, near, time.Now())
		if o.target != 0 {
			t.Fatal("it looked while it walks after its owner")
		}
		o.following = false
		o.fighterAcquireLocked(cd, near, time.Now())
		if o.target != w.monster {
			t.Fatal("it does not see a monster within its sight")
		}
	})
	t.Run("past its trace", func(t *testing.T) {
		w, _, o, _, ticks := fight1139(t, cos.KindFighter, fighterTrace+20)
		o.target = w.monster
		ticks(1)
		if o.target != 0 {
			t.Fatal("it still goes for a monster past its trace")
		}
	})
	t.Run("a state's tick and a revive", func(t *testing.T) {
		w, owner, o, _, _ := fight1139(t, cos.KindFighter, 20)
		struck1139(t, w, owner.CharacterID)
		if _, err := landMonsterBlow(context.Background(), strikeDeps{chars: w.chars, hub: w.hub}, combat.Monster{}, owner.CharacterID, monsterStrikeOutcome{damage: 1}); err != nil {
			t.Fatal(err)
		}
		if o.ownerFoe != w.monster {
			t.Fatalf("a state's tick changed the foe to %d", o.ownerFoe)
		}
		deadStateForTest(t, false)
		m, _ := w.monsters.Get(w.monster)
		if out, err := landMonsterBlow(context.Background(), strikeDeps{chars: w.chars, hub: w.hub}, m, owner.CharacterID, monsterStrikeOutcome{damage: 1 << 30}); err != nil || !out.died {
			t.Fatalf("the kill %+v %v", out, err)
		}
		if o.ownerFoe != 0 {
			t.Fatal("the respawn did not forget the foe")
		}
	})
}

func TestFighter1139DrawsFromItsList(t *testing.T) {
	_, _, o, _, _ := fight1139(t, cos.KindFighter, 20)
	o.armLocked(0, 20)
	if o.armed == nil || o.armed.ID != 2 || o.attackRangeLocked() != 40 {
		t.Fatalf("armed %+v, want the one skill with a chance", o.armed)
	}
	if p := o.attackSnapshot(); p.skill.AttMin != 30 {
		t.Fatalf("it swings %+v", p.skill)
	}
	if o.armed != nil {
		t.Fatal("the swing did not spend the draw")
	}
}

func TestFighter1139WaitsFartherOff(t *testing.T) {
	_, owner, o, _, _ := fight1139(t, cos.KindFighter, 0)
	for _, c := range []struct {
		dist float64
		want bool
	}{{0, false}, {150, false}, {199, false}, {200, true}} {
		o.following = false
		pos := owner.Pos
		pos.X += c.dist
		st := cosFollowDecide(o, pos, cosFollowOwner{pos: owner.Pos, zone: owner.Zone, alive: true}, func(*cosObj) [8]bool { return [8]bool{} }, nil)
		if o.following != c.want || st.stepOut {
			t.Errorf("%v from its owner: following %v (step out %v), want %v", c.dist, o.following, st.stepOut, c.want)
		}
	}
}
