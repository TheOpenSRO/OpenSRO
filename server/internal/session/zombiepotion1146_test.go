package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

// A zombie's HP potion hurts by the whole HP amount at once (0x49b912 sends it
// to IGObj::ConsumeHpMp) and queues nothing.
func TestZombiePotionHurtsHP(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	timingStates(t, c.ID, statuseffect.SlotZombie)
	q := NewPotionQueue()
	newHP, _, gotHP, _, err := q.drink(ctx, chars, nil, c.ID, true, 100, 0, c.MaxHP(), c.MaxMP())
	if err != nil {
		t.Fatal(err)
	}
	if newHP != c.HP-100 || gotHP != -100 {
		t.Fatalf("zombie potion: HP %d -> %d (restored %d), want -100", c.HP, newHP, gotHP)
	}
	if c2, changed, err := q.step(ctx, chars, nil, c.ID); err != nil || changed || c2 != nil {
		t.Fatalf("zombie potion queued a step: c=%+v changed=%v err=%v", c2, changed, err)
	}
}

// ConsumeHpMp keeps one HP when the amount is at or above the pool.
func TestZombiePotionClampsAtOneHP(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := chars.ApplyDamage(ctx, c.ID, c.HP-60); err != nil {
		t.Fatal(err)
	}
	timingStates(t, c.ID, statuseffect.SlotZombie)
	q := NewPotionQueue()
	newHP, _, _, _, err := q.drink(ctx, chars, nil, c.ID, true, 125, 0, c.MaxHP(), c.MaxMP())
	if err != nil {
		t.Fatal(err)
	}
	if newHP != 1 {
		t.Fatalf("a lethal zombie potion left HP %d, want 1", newHP)
	}
}

// The state is tested at the drink only: steps queued before the state still
// heal when it lands.
func TestPotionStepsQueuedBeforeZombieStillHeal(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := chars.ApplyDamage(ctx, c.ID, 100); err != nil {
		t.Fatal(err)
	}
	q := NewPotionQueue()
	newHP, _, _, _, err := q.drink(ctx, chars, nil, c.ID, true, 100, 0, c.MaxHP(), c.MaxMP())
	if err != nil {
		t.Fatal(err)
	}
	if newHP != c.HP-80 {
		t.Fatalf("the first normal step left HP %d, want %d", newHP, c.HP-80)
	}
	timingStates(t, c.ID, statuseffect.SlotZombie)
	for i := 0; i < 4; i++ {
		if _, _, err := q.step(ctx, chars, nil, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if fresh, _ := chars.GetByID(ctx, c.ID); fresh.HP != c.HP {
		t.Fatalf("steps queued before the zombie still heal: HP %d, want %d", fresh.HP, c.HP)
	}
}

// The MP side of a zombie's drink: an HP potion leaves the MP as it was, and
// an MP amount lands whole, at once.
func TestZombiePotionMP(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	timingStates(t, c.ID, statuseffect.SlotZombie)
	mp, q, start := mana.NewTracker(), NewPotionQueue(), c.MaxMP()-60
	mp.Set(c.ID, start)
	for _, tc := range []struct{ hp, mp, wantMP int }{{50, 0, start}, {0, 50, start + 50}} {
		mp.Set(c.ID, start)
		_, newMP, _, gotMP, err := q.drink(ctx, chars, mp, c.ID, true, tc.hp, tc.mp, c.MaxHP(), c.MaxMP())
		if err != nil {
			t.Fatal(err)
		}
		if newMP != tc.wantMP || gotMP != tc.wantMP-start {
			t.Errorf("a drink of %d HP and %d MP left MP %d (%+d), want %d (%+d)", tc.hp, tc.mp, newMP, gotMP, tc.wantMP, tc.wantMP-start)
		}
	}
	if ids := q.characters(); len(ids) != 0 {
		t.Errorf("a zombie's drinks queued steps for %v", ids)
	}
}
