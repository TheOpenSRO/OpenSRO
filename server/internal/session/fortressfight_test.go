package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

type rankSkills map[int64]*refdata.Skill

func (r rankSkills) GetSkill(_ context.Context, id int64) (*refdata.Skill, error) { return r[id], nil }

// Two guilds that attack are enemies on the fortress's ground while the war is
// on, a kill there counts, and the ranks' buffs take each other's place.
func TestFortressFight1058(t *testing.T) {
	ctx := context.Background()
	z := startStrikeZone(t)
	guilds := guild.NewMemStore()
	old, refs := guildPlateStore.Load(), skillJobRefs.Load()
	SetGuildPlateStore(guilds)
	t.Cleanup(func() {
		SetGuildPlateStore(nil)
		guildPlateStore.Store(old)
		skillJobRefs.Store(refs)
		buffBooks.EndAll(z.ariaChar)
		fortressStanding.Store(nil)
	})
	skillJobRefs.Store(&skillRefHolder{r: rankSkills{51: {ID: 51, BasicCode: "R1", DuraMs: 60000}, 52: {ID: 52, BasicCode: "R2", DuraMs: 60000}}})
	d := combatDeps{hub: z.hub, chars: z.chars, parties: party.NewHub()}
	aria, _ := z.hub.EntityByCharacterID(z.ariaChar)
	bram, _ := z.hub.FindByName("Bram")
	region, _, _ := regionLocalOf(aria.Zone, aria.Pos)

	worlds := reftable.New("ID", "WorldCodeName128")
	worlds.Append("2", siege.Defs[0].World)
	regions := reftable.New("WorldID", "RegionID")
	regions.Append("2", itoa(int(region)))
	tables := map[string]*reftable.Table{gameworld.TableWorld: worlds, gameworld.TableRegion: regions}
	ref, err := gameworld.Build(func(name string) *reftable.Table { return tables[name] })
	if err != nil {
		t.Fatal(err)
	}
	f := &fortressField{hub: z.hub, battles: map[int64]*siege.Battle{}, worlds: map[int64]*gameworld.WorldRef{1: ref.Worlds[2]},
		ranks: []siege.Rank{{Kills: 1, Skill: 51}, {Kills: 2, Skill: 52}}}
	fortressStanding.Store(f)

	want := func(what string, code uint16, in bool) {
		t.Helper()
		if c, ok := groundAttack(ctx, d, aria, bram); c != code || ok != in {
			t.Errorf("%s: %#x %v, want %#x %v", what, c, ok, code, in)
		}
	}
	_, err = guilds.Create(ctx, "One", aria.CharacterID, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	battle := siege.NewBattle(siege.Fortress{ID: 1}, nil, nil, nil, guildsAllied)
	want("no war", 0, false)
	f.battles[1] = battle
	want("no guild", 0, false)
	if _, err := guilds.Create(ctx, "Two", bram.CharacterID, "Bram"); err != nil {
		t.Fatal(err)
	}
	want("another guild", 0, true)
	if !fortressDeath(z.hub, bram.CharacterID) {
		t.Error("a death on the ground is not the war's")
	}
	away := bram
	away.Zone = "elsewhere"
	if _, in := groundAttack(ctx, d, aria, away); in {
		t.Error("one side is off the ground")
	}

	worn := func() (got []int64) {
		for _, r := range buffBooks.Active(aria.CharacterID) {
			if r.SkillID == 51 || r.SkillID == 52 {
				got = append(got, r.SkillID)
			}
		}
		return got
	}
	for i, skill := range []int64{51, 52, 52} {
		fortressKill(ctx, d, aria, bram)
		if got := worn(); len(got) != 1 || got[0] != skill {
			t.Errorf("kill %d: buffs %v, want %d alone", i+1, got, skill)
		}
	}
	for id, want := range map[int64]siege.Record{aria.CharacterID: {Fortress: 1, Character: aria.CharacterID, Kills: 3},
		bram.CharacterID: {Fortress: 1, Character: bram.CharacterID, Deaths: 3}} {
		if r, _ := battle.Record(id); r != want {
			t.Errorf("record %+v, want %+v", r, want)
		}
	}
	// The next war's start takes the buff from whoever is on the ground.
	f.dropOldRanks()
	if got := worn(); len(got) != 0 {
		t.Errorf("at the next war's start: buffs %v", got)
	}
}
