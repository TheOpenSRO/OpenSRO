package session

import (
	"context"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// Aria's guild holds fortress 1 at the war's end; Bram stands there without one.
func TestFortressRewards1061(t *testing.T) {
	ctx := context.Background()
	tbl, err := leveldata.ParseCSV(strings.NewReader("level,exp,mastery_sp,exp_unit\n1,100000,1,24\n2,100000,1,47\n"))
	if err != nil {
		t.Fatal(err)
	}
	prev := levelTable
	SetLevelTable(tbl)
	z := startStrikeZone(t)
	guilds := guild.NewMemStore()
	old, oldHub := guildPlateStore.Load(), clusterOpenHub.Load()
	SetClusterOpenHub(z.hub)
	SetGuildPlateStore(guilds)
	t.Cleanup(func() {
		SetLevelTable(prev)
		SetClusterOpenHub(oldHub)
		SetGuildPlateStore(nil)
		guildPlateStore.Store(old)
		fortressRT.Store(nil)
		fortressStanding.Store(nil)
	})
	g, err := guilds.Create(ctx, "Holders", z.ariaChar, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	fortressRT.Store(&fortressRuntime{store: siege.NewMemStore(siege.Fortress{ID: 1}), chars: z.chars, hub: z.hub})

	worlds := reftable.New("ID", "WorldCodeName128", "Type", "WorldMaxCount", "WorldMaxUserCount")
	worlds.Append("2", siege.Defs[0].World, "0", "1", "300")
	regions := reftable.New("WorldID", "RegionID")
	regions.Append("2", "25000")
	rewards := reftable.New("Service", "FortressID", "RewardTypeID", "RewardValue", "RewardCount")
	rewards.Append("1", "1", "1", "500", "1")
	rewards.Append("1", "1", "5", "60", "0")
	rewards.Append("0", "1", "1", "501", "1") // not in service
	rewards.Append("1", "3", "1", "502", "1") // another fortress's
	tables := map[string]*reftable.Table{gameworld.TableWorld: worlds, gameworld.TableRegion: regions, gameworld.TableFortressRewards: rewards}
	ref, err := gameworld.Build(func(name string) *reftable.Table { return tables[name] })
	if err != nil {
		t.Fatal(err)
	}
	fortressStanding.Store(&fortressField{hub: z.hub, monsters: combat.NewHub(), battles: map[int64]*siege.Battle{},
		worlds: map[int64]*gameworld.WorldRef{1: ref.WorldByCode(siege.Defs[0].World)}, rewards: ref.FortressRewards})

	bram, _ := z.hub.FindByName("Bram")
	expOf := func(id int64) int64 {
		c, err := z.chars.GetByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return c.Exp
	}
	was, his := expOf(z.ariaChar), expOf(bram.CharacterID)
	news := func(kind byte) {
		t.Helper()
		for {
			if p := z.aria.read(t); p.Opcode == siege.OpInfo && len(p.Data) > 0 && p.Data[0] == kind {
				return
			}
		}
	}
	bag := inventory.NewMemStore(nil)
	d := FortressDeps{Bag: bag}
	payFortressRewards(ctx, d, 1, 0) // nobody holds it
	if expOf(z.ariaChar) != was {
		t.Error("paid without a holder")
	}
	payFortressRewards(ctx, d, 1, g.ID)
	if got := expOf(z.ariaChar) - was; got != 60*24 {
		t.Errorf("the holder's experience: %d, want %d", got, 60*24)
	}
	if got := expOf(bram.CharacterID); got != his {
		t.Errorf("the outsider was paid %d", got-his)
	}
	slots, _ := bag.List(ctx, z.ariaChar)
	if len(slots) != 1 || slots[0].ItemID != 500 || slots[0].Quantity != 1 {
		t.Errorf("the master's bag: %+v", slots)
	}
	news(siege.InfoRewarded)

	bag.SetCapacity(1)
	payFortressRewards(ctx, d, 1, g.ID)
	news(siege.InfoRewardLost)
}
