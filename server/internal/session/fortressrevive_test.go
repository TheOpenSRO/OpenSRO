package session

import (
	"slices"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestFortressDeadLieDown1058(t *testing.T) {
	z := startStrikeZone(t)
	worlds := reftable.New("ID", "WorldCodeName128", "Type", "WorldMaxCount", "WorldMaxUserCount")
	worlds.Append("2", siege.Defs[0].World, "0", "1", "300")
	regions := reftable.New("WorldID", "RegionID")
	regions.Append("2", "25000")
	tables := map[string]*reftable.Table{gameworld.TableWorld: worlds, gameworld.TableRegion: regions}
	ref, err := gameworld.Build(func(name string) *reftable.Table { return tables[name] })
	if err != nil {
		t.Fatal(err)
	}
	battle := siege.NewBattle(siege.Fortress{ID: 1, GuildID: 5}, nil,
		[]siege.Request{{Fortress: 1, GuildID: 6}, {Fortress: 1, GuildID: 7, AsUnion: true}, {Fortress: 3, GuildID: 8}}, nil, nil)
	f := &fortressField{hub: z.hub, worlds: map[int64]*gameworld.WorldRef{1: ref.WorldByCode(siege.Defs[0].World)},
		battles: map[int64]*siege.Battle{1: battle}}
	old := fortressStanding.Swap(f)
	t.Cleanup(func() { fortressStanding.Store(old) })

	aria, ok := z.hub.EntityByCharacterID(z.ariaChar)
	if !ok || f.fightingAt(aria) != 1 {
		t.Fatal("Aria is not on the ground")
	}
	alive, dead := aria, aria
	alive.CharacterID, dead.Life = 99, world.LifeDead
	for second := 1; second <= fortressDeadSeconds; second++ {
		if early := second <= fortressReviveSeconds; f.mustLie(dead) != early {
			t.Fatalf("second %d: must lie %v", second, !early)
		}
		if due := f.countDead([]world.Entity{alive, dead}); (len(due) == 1) != (second == fortressDeadSeconds) {
			t.Fatalf("second %d: %d due", second, len(due))
		}
	}
	f.countDead([]world.Entity{aria})
	if !f.mustLie(dead) {
		t.Error("the next death does not start anew")
	}
	if !fortressForbidsScroll(z.hub, z.ariaChar) {
		t.Error("a return scroll works on the ground")
	}
	for guild, want := range map[int64]bool{5: true, 6: true, 7: true, 8: false, 0: false} {
		if guildFrozen(guild) != want {
			t.Errorf("guild %d frozen %v", guild, !want)
		}
	}
	if g := fortressGrounds(); len(g) != 1 || g[0].Fortress != 1 || !slices.Equal(g[0].Regions, []uint16{25000}) {
		t.Errorf("grounds %v", g)
	}
	delete(f.battles, 1)
	if f.mustLie(dead) || guildFrozen(5) || fortressForbidsScroll(z.hub, z.ariaChar) {
		t.Error("the war's rules outlive it")
	}
}
