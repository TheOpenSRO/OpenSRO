package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestThreatWeaponTerms(t *testing.T) {
	eq := &wornEq882{worn: map[equipment.Slot]equipment.Equipped{}}
	items := items882()
	item := items[weapon882(15)]
	item.MagAttackMin, item.MagAttackMax, item.PlusIncMagAtk = 12.5, 18.5, 2
	item.PhysAttackMin, item.PhysAttackMax, item.PlusIncPhysAtk = 31, 39, 1.5
	eq.worn[equipment.SlotWeapon] = equipment.Equipped{Slot: equipment.SlotWeapon, ItemID: item.ID, Durability: 30, OptLevel: 2}
	row := &refdata.Skill{ParamWords: words(0, run("pwtt", 2000), run("mwtt", 150), run("pwdt", 50), run("mwdt", 567), run("dtnt", 30, 20))}
	c := castContext{casterID: 99701, row: row, d: combatDeps{eq: eq, items: items}}
	// Level 1, STR 32 and INT 32 give both ratios 1.0. Physical
	// average 38, magical average 19.5. Each term truncates separately.
	c.weaponHate = castWeaponThreat(context.Background(), c.d, c.casterID, row, 32, 32, 1)
	if got := c.weaponHate; got != (weaponThreat{perHit: 789, reduction: 129}) {
		t.Fatalf("weapon terms %+v", got)
	}
	hit := ActionHit{Kind: HitKindDamage, Damage: 10}
	rec := c.blowRecordFor(targetOutcome{total: 20, hits: []ActionHit{hit, {Kind: HitKindBlocked}, {Kind: HitKindAbsorbed}, hit}})
	if rec.hate != 2*799-30-129 || rec.damage != 20 || rec.pct != -20 {
		t.Fatalf("record %+v", rec)
	}
	delete(eq.worn, equipment.SlotWeapon)
	if got := castWeaponThreat(context.Background(), c.d, c.casterID, row, 32, 32, 1); got != (weaponThreat{}) {
		t.Fatal(got)
	}
}

func TestThreatTauntCast(t *testing.T) {
	row := &refdata.Skill{ID: 99721, GroupID: 99721, BasicCode: "SKILL_TEST_TAUNT_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257, Range: 100, TargetRequired: true, ZeroDamage: true, ReqCastWeapon1: 255, ReqCastWeapon2: 255, ParamWords: words(0, run("efr", 1, 2, 30, 2, 0, 16), run("tnt2", 650, 0), run("pwtt", 2000))}
	w := startR785World(t, row)
	a := installMonsterAIForTest(t, w.hub, w.monsters, 997, nil)
	primary := w.spawn(30, 0, 1000)
	near := w.spawn(31, 0, 1000)
	extra := w.spawn(37, 0, 1000)
	far := w.spawn(900, 0, 1000)
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: row.ID, TargetMonsterID: far}).Encode())
	if result, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || result.Error != "too far away" {
		t.Fatalf("range %+v %v", result, err)
	}
	w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: primary})
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, id := range []int64{primary, near} {
		m, _ := w.monsters.Get(id)
		got := a.struck[id].blows
		if m.HP != 1000 || len(got) != 1 || got[0].attacker != w.aria || got[0].hate != 650 || got[0].damage != 0 {
			t.Fatalf("monster %d hp %d records %+v", id, m.HP, got)
		}
	}
	if len(a.struck[extra].blows) != 0 || len(a.struck[far].blows) != 0 {
		t.Fatal("taunt exceeded its target count or reach")
	}
}

func TestThreatSupportCentersOnAlly(t *testing.T) {
	s := startThreatStage(t, 99703, 180, 0, 5, 0)
	d := combatDeps{chars: s.f.chars, monsters: s.f.monsters, hub: s.f.hub}
	actor, _ := d.hub.EntityByCharacterID(s.f.aria)
	ally, _ := d.hub.EntityByCharacterID(s.bram)
	s.blow(s.bram, 100)
	s.tick()
	before, _, _ := s.seats(t)
	row := &refdata.Skill{TargetRequired: true, TargetAlly: true, ZeroDamage: true, ParamWords: words(0, run("efr", 1, 2, 30, 4, 0, 16), run("dtnt", 25, 0), run("mwdt", 100))}
	castThreat(context.Background(), d, actor, ally, 0, row, 200)
	s.tick()
	after, _, _ := s.seats(t)
	if after.Target.ID != s.bram || after.Target.Hate != before.Target.Hate-25 || after.TotalDamage != 100 || after.Challenger.ID != 0 {
		t.Fatalf("ally before %+v after %+v", before, after)
	}
	// An untargeted reduction is centered on its caster, outside the radius.
	row.TargetRequired = false
	castThreat(context.Background(), d, actor, world.Entity{}, s.m.ID, row, 0)
	s.tick()
	last, _, _ := s.seats(t)
	if last.Target.Hate != after.Target.Hate || last.Challenger.ID != 0 {
		t.Fatalf("unrelated target affected %+v", last)
	}
}

func TestThreatSelfArea(t *testing.T) {
	row := &refdata.Skill{ID: 99722, GroupID: 99722, BasicCode: "SKILL_TEST_AREA_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257, ZeroDamage: true, ReqCastWeapon1: 255, ReqCastWeapon2: 255, ParamWords: words(0, run("efr", 1, 1, 80, 3, 0, 16), run("tnt2", 500, 0), run("pwtt", 100))}
	w := startR785World(t, row)
	a := installMonsterAIForTest(t, w.hub, w.monsters, 998, nil)
	m := w.spawn(15, 0, 1000)
	far := w.spawn(900, 0, 1000)
	w.cast(t, &UseSkillRequest{SkillID: row.ID, HasTargetType: true, TargetType: TargetNone})
	a.mu.Lock()
	defer a.mu.Unlock()
	if got := a.struck[m].blows; len(got) != 1 || got[0].hate != 500 || len(a.struck[far].blows) != 0 {
		t.Fatalf("caster-centered taunt %+v", got)
	}
}
