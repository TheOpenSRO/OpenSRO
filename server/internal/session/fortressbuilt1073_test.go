package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// A barricade, a headquarters, a flag and a called guard stand again after a
// restart in a war, with their health and their time.
func TestFortressBuilt1073(t *testing.T) {
	ctx := context.Background()
	z := startItemField(t, rankSkills{})
	store := siege.NewMemStore()
	fortressRT.Load().store = store
	SetFortressGuards(func(code string) *combat.MinionSpec {
		return &combat.MinionSpec{Species: combat.Species{Name: "Guard", CodeName: code}, MaxHP: 10}
	}, func(string) *combat.MinionSpec { return nil })
	site := func(id int) UseItemRequest {
		return UseItemRequest{Option: UseOptionFortSite, Place: siege.Place{Fortress: 1, Zone: id}}
	}
	z.want(t, "a headquarters", z.use(z.aria, z.ours, campItem, site(2)), 0)
	z.want(t, "a barricade", z.use(z.bram, z.theirs, wallItem, site(3)), 0)
	z.want(t, "a flag", z.use(z.bram, z.theirs, flagItem, z.point(z.bram)), 0)
	z.want(t, "a tablet", z.use(z.bram, z.theirs, tabletItem, z.point(z.bram)), 0)
	z.f.structs[2].HP = 5
	z.f.keepWar(ctx, time.Now())
	kept, _ := store.Built(ctx, 1)
	if len(kept) != 4 {
		t.Fatalf("kept %v", kept)
	}

	down := func() {
		z.f.clearItems(1)
		if n := len(z.f.builtOn(1)); n != 0 {
			t.Fatalf("%d things are left", n)
		}
	}
	down()
	z.f.rebuild(ctx, 1)
	got := z.f.builtOn(1)
	if len(got) != 4 {
		t.Fatalf("after the restart: %v", got)
	}
	for i := range got {
		if got[i] != kept[i] {
			t.Errorf("after the restart: %+v, want %+v", got[i], kept[i])
		}
	}
	camp, wall := z.f.structs[1], z.f.structs[2]
	if camp.guildName != "One" || len(z.f.battles[1].Structs) != 3 {
		t.Errorf("the headquarters is %q's, %d structures in the war", camp.guildName, len(z.f.battles[1].Structs))
	}
	if m, ok := z.monsters.Get(int64(wall.uid)); !ok || m.HP != 5 {
		t.Error("the barricade does not stand with its health")
	}

	// Whose time ran out meanwhile stays away, as does a guild's that is gone.
	down()
	for i := range kept {
		kept[i].Until = time.Now().Add(-time.Second).Unix()
	}
	kept[0].Guild = 999
	_ = store.SaveBuilt(ctx, 1, kept)
	z.f.rebuild(ctx, 1)
	if got := z.f.builtOn(1); len(got) != 1 || got[0].Kind != siege.Barricade {
		t.Errorf("too late: %v", got)
	}
}
