package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Both casts rolled against 100 HP. Only two of the second cast's three
// contacts reach the monster. The third cannot change the kill credit.
func TestSimultaneousMonsterCasts(t *testing.T) {
	d := combatDeps{monsters: combat.NewHub(), hub: world.NewHub()}
	m := *d.monsters.Spawn("field", "target", 0, 0, 0, 100, 0, 0, 0)
	results := make(chan targetOutcome, 2)
	start := make(chan struct{})
	for _, id := range []int64{811, 812} {
		go func() {
			c := castContext{ctx: context.Background(), d: d, casterID: id, now: time.Now()}
			hit := ActionHit{Kind: HitKindDamage, Damage: 20, Flags: HitFlagNormal}
			roll := []targetOutcome{{before: m, ok: true, total: 60, hits: []ActionHit{hit, hit, hit}}}
			<-start
			c.applyAttack(roll, &ActionBlock{})
			results <- roll[0]
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.died {
		a, b = b, a
	}
	if !a.ok || !b.ok || a.died || !b.died || a.updated.HP != 40 || b.updated.HP != 0 || b.total != 40 {
		t.Fatalf("applied damage %d/%d, remaining %d/%d, died %v/%v", a.total, b.total, a.updated.HP, b.updated.HP, a.died, b.died)
	}
	if b.hits[0].Kind != HitKindDamage || b.hits[1].Kind != HitKindDamage|HitDied || b.hits[2] != (ActionHit{Kind: HitKindAbsorbed}) {
		t.Fatalf("settled hits %+v", b.hits)
	}
	if len(b.killHits) != 2 || b.killHits[0].Damage != 60 || b.killHits[1].Damage != 40 || b.killHits[0].AttackerID == b.killHits[1].AttackerID {
		t.Fatalf("damage list %+v", b.killHits)
	}
}

func TestMonsterCastLostPrimary(t *testing.T) {
	d := combatDeps{monsters: combat.NewHub(), hub: world.NewHub()}
	first := *d.monsters.Spawn("field", "first", 0, 0, 0, 30, 0, 0, 0)
	second := *d.monsters.Spawn("field", "second", 4, 0, 0, 30, 0, 0, 0)
	c := castContext{ctx: context.Background(), d: d, casterID: 901, now: time.Now()}
	roll := []targetOutcome{{before: first, ok: true, total: 30}, {before: second, ok: true, total: 30}}
	d.monsters.Remove(first.ID)
	action := &ActionBlock{}
	if c.applyAttack(roll, action) || len(action.Targets) != 0 {
		t.Fatalf("lost primary hit %+v", action.Targets)
	}
	if live, ok := d.monsters.Get(second.ID); !ok || live.HP != second.HP {
		t.Fatal("orphaned secondary took damage")
	}
}

func TestMonsterDrainAtImpact(t *testing.T) {
	z, d := defenseWorld(t)
	from := entity(t, d.hub, z.bramChar)
	for _, left := range []int{36, 37, 38} {
		m := z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x, 0, z.aria.z, 100, 0, 15, 0)
		c := castContext{ctx: context.Background(), d: d, casterID: from.CharacterID, attacker: from, row: lifeDrainRow(), level: 110, now: time.Now(), terms: skillBlowTerms{hits: 1}}
		o, err := c.strike(skillTarget{ID: m.ID, Share: 65})
		if err != nil || o.total != 24 {
			t.Fatalf("initial roll %d, %v", o.total, err)
		}
		roll := []targetOutcome{o}
		damageMonsterWatched(d.hub, d.monsters, m.ID, z.ariaChar, 100-left)
		c.applyAttack(roll, &ActionBlock{})
		want := 24
		if left < 37 {
			want = left
		}
		if roll[0].total != want || drainedBy(roll) != want || roll[0].updated.HP != left-want || roll[0].died != (left == want) {
			t.Fatalf("HP %d, damage %d, recovered %d, died %v", left, roll[0].total, drainedBy(roll), roll[0].died)
		}
	}
}

func TestMonsterKnockAtImpact(t *testing.T) {
	z, d := defenseWorld(t)
	from := entity(t, d.hub, z.bramChar)
	m := *z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x+10, 0, z.aria.z, 100000, 0, 15, 0)
	forgetKnock(m.ID)
	defer forgetKnock(m.ID)
	c := newCastContext(context.Background(), d, from.CharacterID, from, r785Rows()[r785Knock], skillBlowTerms{hits: 1, damagePercent: 100, attackType: 5})
	o, err := c.strike(skillTarget{ID: m.ID, Share: 100})
	if err != nil || o.knock == nil {
		t.Fatalf("missing roll %v %+v", err, o.hits)
	}
	if live, _ := d.monsters.Get(m.ID); live.X != m.X || live.Z != m.Z {
		t.Fatal("knock moved target before the blow was accepted")
	}
	damageMonsterWatched(d.hub, d.monsters, m.ID, z.ariaChar, m.HP-1)
	action := &ActionBlock{}
	if !c.applyAttack([]targetOutcome{o}, action) || action.Targets[0].Hits[0].Kind != HitKindDamage|HitDied {
		t.Fatalf("lethal hit %+v", action)
	}
	if _, ok := knockOf(m.ID, time.Now()); ok {
		t.Fatal("killing blow still started a hold")
	}
}

func TestMonsterImbueExtraStates(t *testing.T) {
	z, d := defenseWorld(t)
	from := entity(t, d.hub, z.bramChar)
	m := z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x+10, 0, z.aria.z, 100000, 0, 15, 0)
	row := r785Rows()[r785Link]
	row.StatusParams = "se:4000,100,11"
	c := newCastContext(context.Background(), d, from.CharacterID, from, row, skillBlowTerms{hits: 1, damagePercent: 100, attackType: 5})
	c.imbue = &imbueTerms{row: &refdata.Skill{StatusParams: "rt:4000,100,11"}, scale: 100}
	o, err := c.strike(skillTarget{ID: m.ID, Share: 20, Role: 1})
	if err != nil || !o.ok {
		t.Fatalf("imbue roll %v", err)
	}
	action := &ActionBlock{}
	c.apply([]targetOutcome{o}, action)
	if got := action.Targets[0].Hits[0].Status; got != 0x80 || statusFX.monsterMask(m.ID) != got {
		t.Fatalf("imbue-only jump status %#x", got)
	}
}
