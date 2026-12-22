package session

import (
	"context"
	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestDivisionHeal998(t *testing.T) {
	ctx := context.Background()
	row := &refdata.Skill{ID: 998001, GroupID: 998001, BasicLevel: 1, Mastery1: 257, ReqLearnSP: 1, ReqLearnRace: 3, Activity: 2, NoCombatParam: true, ZeroDamage: true, ParamWords: words(0, run("efr", 1, 6, 300, 2, 50, 5), run("eshp"), run("heal", 20, 0, 0, 0))}
	w := startFriendWorld(t, row)
	a, b := w.aria.id, w.bram.id
	if _, err := w.parties.Form(party.Member{CharacterID: a}, party.Member{CharacterID: b}, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.parties.Remove(a, 0) })
	if err := w.chars.SetLeveling(ctx, b, 50, 0, 0, 100, 20); err != nil {
		t.Fatal(err)
	}
	// The least injured has the fewest absolute HP. A raw HP sort,
	// selecting the caster first or applying two heals will all fail.
	setHP := func(id int64, hp int) {
		c, _ := w.chars.GetByID(ctx, id)
		if _, err := w.chars.Heal(ctx, id, c.MaxHP(), c.MaxHP()); err != nil {
			t.Fatal(err)
		}
		if _, _, err := w.chars.ApplyDamage(ctx, id, c.MaxHP()-hp); err != nil {
			t.Fatal(err)
		}
	}
	setHP(a, 35)
	setHP(b, 45)
	ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, HasTargetType: true, TargetType: TargetNone})
	if ar.Error != "" {
		t.Fatal(ar.Error)
	}
	check := func(x, y int) {
		t.Helper()
		ca, _ := w.chars.GetByID(ctx, a)
		cb, _ := w.chars.GetByID(ctx, b)
		if ca.HP != x || cb.HP != y {
			t.Fatalf("division heal HP %d/%d, want %d/%d", ca.HP, cb.HP, x, y)
		}
	}
	check(45, 65)
	caster, _ := w.hub.EntityByCharacterID(a)
	d := combatDeps{hub: w.hub, chars: w.chars, parties: w.parties}
	named := *row
	named.ParamWords = words(0, run("efr", 1, 6, 300, 2, 50, 7), run("eshp"), run("heal", 20, 0, 0, 0))
	applySupport(ctx, d, a, &named, &caster)
	check(65, 75)
	remote, _ := w.hub.EntityByCharacterID(b)
	pos := caster.Pos
	pos.Y += 301
	if _, ok := w.hub.Relocate(remote.Session, pos, world.MoveRelocate, 0); !ok {
		t.Fatal("move")
	}
	applySupport(ctx, d, a, row, nil)
	check(85, 75)
}

func TestSnowShield998(t *testing.T) {
	ctx := context.Background()
	z, d := defenseWorld(t)
	a, b := z.ariaChar, z.bramChar
	defenseRecord(t, 998002, b, b, run("dgmp", 50))
	actor, _ := d.hub.EntityByCharacterID(a)
	target, _ := d.hub.EntityByCharacterID(b)
	d.mp.Set(b, 10)
	before, _ := d.chars.GetByID(ctx, b)
	// 11 -> 5 absorbed costs 7; another 11 costs the last 3,
	// leaving floor(4/1.5) = 2 extra HP damage. Block costs nothing.
	out := pvpApply(ctx, d, actor, pcTarget(target), []pvpHit{{damage: 11}, {blocked: true}, {damage: 11, magical: true}})
	after, _ := d.chars.GetByID(ctx, b)
	if out.total != 14 || before.HP-after.HP != 14 || d.mp.Current(b, before.MaxMP()) != 0 {
		t.Fatalf("Snow Shield result %+v, HP %d/%d, MP %d", out, before.HP, after.HP, d.mp.Current(b, before.MaxMP()))
	}
	seen := 0
	for _, pkt := range z.bram.barrier(t) {
		if pkt.Opcode == OpCharacterStatsResult {
			s, err := DecodeCharacterStatsResult(pkt.Data)
			if err != nil || s.MP != 0 || int(s.HP) != after.HP {
				t.Fatalf("shield stats %+v %v", s, err)
			}
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("MP pushes %d", seen)
	}
	d.mp.Set(b, 20)
	m := z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x, 0, z.aria.z, 100, 0, 0, 0)
	sd := strikeDeps{hub: d.hub, chars: d.chars, mp: d.mp, eq: d.eq, items: d.items}
	var hits StrikeHits
	hits.add(StrikeHit{Damage: 20})
	got, spent := defendMonster(ctx, sd, b, *m, true, &hits, 20, 0)
	if !spent || got != 10 || hits.Blows[0].Damage != 10 || d.mp.Current(b, before.MaxMP()) != 5 {
		t.Fatalf("monster damage %d MP %d", got, d.mp.Current(b, before.MaxMP()))
	}
	buffBooks.EndAll(b)
	hits.Blows[0].Damage = 20
	if got, spent := defendMonster(ctx, sd, b, *m, true, &hits, 20, 0); spent || got != 20 {
		t.Fatal("expired shield")
	}
}

func TestShieldTrade998(t *testing.T) {
	const id int64 = 998003
	eq := &wornEq882{worn: map[equipment.Slot]equipment.Equipped{}}
	items := stubCombatItems{101: {ID: 101, PhysDefenseMin: 53, PhysDefenseMax: 53, PlusIncPhysDef: 2, MagDefenseMax: 1000}}
	d := combatDeps{eq: eq, items: items}
	trade := []int32{17, 27}
	for _, dur := range []int{30, 0} {
		eq.worn[equipment.SlotShield] = equipment.Equipped{Slot: equipment.SlotShield, ItemID: 101, OptLevel: 3, Durability: dur}
		var spec buff.Spec
		shieldTrade(context.Background(), d, id, trade, &spec)
		if dur == 0 {
			if len(spec.Stats) != 0 {
				t.Fatalf("broken shield buff %+v", spec.Stats)
			}
			continue
		}
		got := map[int]float64{}
		for _, x := range spec.Stats {
			got[x.Param] += x.Value
		}
		if got[buff.ParamPhysDefFlat] != -10 || got[buff.ParamPhysAtkMin] != 15 || got[buff.ParamPhysAtkMax] != 15 {
			t.Fatalf("trade %+v", got)
		}
	}
}

func TestBardManaDance998(t *testing.T) {
	const id int64 = 998004
	grant988(t, id, map[skillparam.Code]int{"BDMD": 20})
	defenseRecord(t, 998004, id, id, run("dcmp", 22))
	defer buffBooks.EndAll(id)
	row := &refdata.Skill{ConsumeMP: 101, ParamWords: words(0, get988("BDMD"))}
	if got := passiveSkillCost(id, row); got != 62 {
		t.Fatalf("discounted cost %d", got)
	}
	if got := passiveSkillCost(id, &refdata.Skill{ConsumeMP: 101}); got != 78 {
		t.Fatalf("legacy cost %d", got)
	}
	buffBooks.EndAll(id)
	if got := passiveSkillCost(id, row); got != 80 {
		t.Fatalf("after dance end %d", got)
	}
}

func TestQuietScan998(t *testing.T) {
	battleForTest(t, true)
	deadStateForTest(t, true)
	aggroForTest(t, true)
	f := startBattleFixture(t, 31, 50, 0)
	id := f.aria
	t.Cleanup(func() { buffBooks.EndAll(id); forgetRows(false, id); f.hub.Leave(f.ariaSession(t)) })
	defenseRecord(t, 998005, id, id, run("pola", 1, 30))
	if quietForMob(combat.Monster{Level: 31}, id) || quietForMob(combat.Monster{Rarity: 1, Level: 30}, id) || !quietForMob(combat.Monster{Level: 30, Party: true}, id) {
		t.Fatal("Noise rank or level boundary")
	}
	m := f.monsters.SpawnSpecies("jangan", chaseMangyang, 0, 0, 0, 1000, 0, 15, 0)
	now, noticed := tickUntilBattle(t, f.a, m.ID, aiT0, 25)
	if noticed {
		t.Fatal("noticed a protected player")
	}
	defenseRecord(t, 998006, id, id, run("pola", 3, 73))
	if !quietForMob(combat.Monster{Rarity: 1, Level: 73}, id) || quietForMob(combat.Monster{Rarity: 4, Level: 1}, id) {
		t.Fatal("Harmony rank boundary")
	}
	buffBooks.EndAll(id)
	now, noticed = tickUntilBattle(t, f.a, m.ID, now, 18)
	if !noticed {
		t.Fatal("monster did not notice player after Noise ended")
	}
	defenseRecord(t, 998007, id, id, run("pola", 1, 30))
	monsterAITick(now)
	if stateOf(t, f.a, m.ID) != ai.StateBattle {
		t.Fatal("Noise cleared an engaged target")
	}
}

func TestWarlockBerserkGain998(t *testing.T) {
	const id int64 = 998008
	ctx := context.Background()
	skills := skill.NewMemStore()
	if err := skills.Learn(ctx, id, id); err != nil {
		t.Fatal(err)
	}
	ref := mapSkillRef{id: {ID: id, GroupID: id, BasicLevel: 1, ActionKind: 4, Activity: 0, ReqCastListCount: 1, ReqCastList: "6:10", ParamWords: words(4, run("hwir", 200))}}
	st := computePassives(ctx, skills, ref, id, gearOf(wornKind{slot: equipment.SlotWeapon, typeID3: 6, typeID4: 10}))
	gain := int(st.totals[buff.ParamBerserkGain].Flat)
	ch, amount := berserk.GainChance(berserk.Kill{KillerLevel: 30, VictimLevel: 30, VictimIsMonster: true, GainPercent: gain})
	if ch != 1600 || amount != 1 {
		t.Fatalf("orb chance %d amount %d", ch, amount)
	}
	if no := computePassives(ctx, skills, ref, id, gearOf()); no.totals[buff.ParamBerserkGain].Flat != 0 {
		t.Fatal("gain without rod")
	}
}
