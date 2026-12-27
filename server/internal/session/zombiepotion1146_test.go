package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

// A zombie's HP potion hurts by the HP amount (0x49b912 sends it to
// IGObj::ConsumeHpMp) instead of healing; its MP amount still lands.
func TestZombiePotionHurtsHP(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	timingStates(t, c.ID, statuseffect.SlotZombie)
	q := NewPotionQueue()
	newHP, _, gotHP, _, err := q.drink(ctx, chars, nil, nil, c.ID, true, 100, 0, c.MaxHP(), c.MaxMP())
	if err != nil {
		t.Fatal(err)
	}
	if newHP != c.HP-20 || gotHP != -20 {
		t.Fatalf("zombie potion's first step: HP %d -> %d (restored %d), want -20", c.HP, newHP, gotHP)
	}
	for i := 0; i < 4; i++ {
		if _, _, err := q.step(ctx, chars, nil, nil, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if fresh, _ := chars.GetByID(ctx, c.ID); fresh.HP != c.HP-100 {
		t.Fatalf("zombie potion's five steps left HP %d, want %d", fresh.HP, c.HP-100)
	}
}

// A lethal zombie potion goes through the ordinary death path rather than
// leaving the character alive at 0 HP; with the dead-state flag off she
// respawns at the normal fraction.
func TestZombiePotionLethalRespawns(t *testing.T) {
	battleForTest(t, true)
	f := startBattleFixture(t, 1146, 0, 0)
	timingStates(t, f.aria, statuseffect.SlotZombie)
	c, err := f.chars.GetByID(context.Background(), f.aria)
	if err != nil {
		t.Fatal(err)
	}
	q := NewPotionQueue()
	newHP, _, _, _, err := q.drink(context.Background(), f.chars, nil, f.hub, f.aria, true, 1_000_000, 0, c.MaxHP(), c.MaxMP())
	if err != nil {
		t.Fatal(err)
	}
	if newHP <= 0 {
		t.Fatalf("a lethal zombie potion left HP %d, want the respawn's HP", newHP)
	}
}
