package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A kill pays who did the most damage, or that player's party near them.
func TestFortressQuests1076(t *testing.T) {
	ctx := context.Background()
	z := startItemField(t, rankSkills{})
	tbl, err := leveldata.ParseCSV(strings.NewReader("level,exp,mastery_sp,exp_unit\n1,100000,1,4000\n"))
	if err != nil {
		t.Fatal(err)
	}
	prev := levelTable
	SetLevelTable(tbl)
	bag, skills := inventory.NewMemStore(nil), skill.NewMemStore()
	fortressPay.Store(&FortressDeps{Bag: bag, Regen: RegenDeps{Skills: skills}})
	t.Cleanup(func() { SetLevelTable(prev); fortressPay.Store(nil) })

	quests := reftable.New("Service", "QuestID", "QuestName", "QuestType", "RewardConditionTargetCount", "IsAccumulation")
	quests.Append("1", "1", "A HEART", "3", "1", "0")
	quests.Append("1", "2", "A GUARD", "6", "1", "0")
	quests.Append("1", "3", "TWO PLAYERS", "7", "2", "1")
	quests.Append("0", "4", "OUT OF SERVICE", "7", "1", "0")
	rewards := reftable.New("Service", "QuestID", "RewardType", "RewardRefID", "RewardValue")
	rewards.Append("1", "1", "2", "0", "5")
	rewards.Append("1", "2", "2", "0", "3")
	rewards.Append("1", "3", "1", "700", "2")
	rewards.Append("1", "4", "1", "701", "1")
	tables := map[string]*reftable.Table{gameworld.TableFortressQuests: quests, gameworld.TableFortressQuestRewards: rewards,
		gameworld.TableWorld: reftable.New("ID", "WorldCodeName128")}
	ref, err := gameworld.Build(func(name string) *reftable.Table { return tables[name] })
	if err != nil {
		t.Fatal(err)
	}
	z.f.quests.SetRewards(ref.FortressQuests)

	fortressRT.Load().store = siege.NewMemStore()
	d := combatDeps{hub: z.hub, chars: z.chars, parties: party.NewHub()}
	aria, bram := z.aria.CharacterID, z.bram.CharacterID
	paid := map[int64]int64{}
	expWas := func(who int64, want int64, what string) {
		t.Helper()
		_, points, err := skills.AddSkillExp(ctx, who, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := int64(points) - paid[who]; got != want {
			t.Errorf("%s: %d skill points, want %d", what, got, want)
		}
		paid[who] = int64(points)
	}
	heart := questVictim(int64(z.f.structs[0].uid))

	// Alone: the most damage has it, not the last blow.
	questBlow(heart, bram, 9)
	questBlow(heart, aria, 1)
	questKill(ctx, d, aria, heart, siege.QuestHeart)
	expWas(bram, 50, "who did the most")
	expWas(aria, 0, "whose blow was the last")
	// Who did the most has left: the killer is paid.
	questBlow(heart, 9999, 9)
	questBlow(heart, aria, 1)
	questKill(ctx, d, aria, heart, siege.QuestHeart)
	expWas(aria, 50, "the killer of one whose victor left")

	// A guard counts in the war alone.
	z.f.guards[-77] = &fortressGuard{fortress: 1}
	z.f.countGuards()
	hits := []combat.Hit{{AttackerID: aria, Damage: 5}}
	guardKill(ctx, d, aria, combat.Monster{ID: -78}, hits)
	expWas(aria, 0, "a common monster")
	clock := fortressAt(t, "01:00")
	guardKill(ctx, d, aria, combat.Monster{ID: -77}, hits)
	expWas(aria, 0, "a guard in peace")
	clock("14:00")
	guardKill(ctx, d, aria, combat.Monster{ID: -77}, hits)
	expWas(aria, 30, "a guard")

	// Players: the second kill pays the item, a pet's blows count for nobody.
	blow := func(striker uint32) {
		t.Helper()
		c, err := z.chars.GetByID(ctx, bram)
		if err != nil {
			t.Fatal(err)
		}
		if err := z.chars.ResetHP(ctx, bram); err != nil {
			t.Fatal(err)
		}
		z.hub.SetLifeState(bram, world.LifeDead, world.LifeAlive, time.Now())
		e, _ := z.hub.EntityByCharacterID(bram)
		if o := settlePvP(ctx, d, z.aria, striker, pcTarget(e), []pvpHit{{damage: c.MaxHP() + 100000}}); !o.died {
			t.Fatal("no kill")
		}
	}
	held := func(who int64) (n int) {
		slots, _ := bag.List(ctx, who)
		for _, s := range slots {
			if s.ItemID != 700 {
				t.Errorf("item %d", s.ItemID)
			}
			n += s.Quantity
		}
		return n
	}
	blow(12345)
	blow(uint32(aria))
	if n := held(aria); n != 0 {
		t.Errorf("%d after one kill", n)
	}
	blow(uint32(aria))
	if n := held(aria); n != 2 {
		t.Errorf("%d after two kills, want 2", n)
	}
	blow(uint32(aria))
	if n := held(aria); n != 2 {
		t.Errorf("%d after three kills: it paid again", n)
	}

	// A party: everybody alive and near, the experience shared by all.
	z.hub.SetLifeState(bram, world.LifeDead, world.LifeAlive, time.Now())
	if _, err := d.parties.Form(party.Member{CharacterID: aria, Level: 1}, party.Member{CharacterID: bram, Level: 1}, 0); err != nil {
		t.Fatal(err)
	}
	questBlow(heart, aria, 1)
	questKill(ctx, d, aria, heart, siege.QuestHeart)
	expWas(aria, 25, "in a party")
	expWas(bram, 25, "in a party, the other")

	// The war's end begins the counts again.
	z.f.quests.Clear()
	bag.SetCapacity(1)
	if err := bag.AddItem(ctx, bram, 700, 1); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		questBlow(bram, aria, 1)
		questKill(ctx, d, aria, bram, siege.QuestPlayer)
	}
	if n := held(bram); n != 1 {
		t.Errorf("a full bag took %d", n)
	}
	for {
		if p := z.strikeZone.aria.read(t); p.Opcode == siege.OpInfo && len(p.Data) == 1 && p.Data[0] == siege.InfoQuestLost {
			return
		}
	}
}
