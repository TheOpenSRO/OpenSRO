package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func lifeDrainRow() *refdata.Skill {
	row := r785Rows()[r785Link]
	row.ID, row.GroupID = 1004031, 1004031
	row.AttackPercent, row.AttackType, row.DamageMin, row.DamageMax = 0, 0, 0, 0
	row.ZeroDamage = true
	row.ParamWords = words(0, run("lfst", 37), run("mwhs", 80))
	return row
}

func TestLifeDrainOnPlayer(t *testing.T) {
	ctx := context.Background()
	row := lifeDrainRow()
	row.CastingTimeMs = 90
	row.ConsumeHP = 3
	w := chainFighters(t, row)
	me, them := w.aria.id, w.bram.id
	// An untyped drain must neither reflect nor convert to MP.
	defenseRecord(t, 1004058, them, them, run("dmgr", 100, 100, 100, 150), run("dgmp", 50))
	t.Cleanup(func() { buffBooks.EndAll(them); forgetRows(false, them) })
	a, _, _ := w.chars.ApplyDamage(ctx, me, 100)
	b, _ := w.chars.GetByID(ctx, them)
	start := time.Now()
	result := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: them, TargetType: TargetCharacter, HasTargetType: true})
	if elapsed := time.Since(start); elapsed < 90*time.Millisecond || result.Error != "" || result.MonsterDamage != 37 || result.PlayerCritical || int(result.PlayerHP) != a-3+37 || int(result.MonsterRemainingHP) != b.HP-37 {
		t.Fatal(elapsed, result, a, b.HP)
	}
	for id, want := range map[int64]int{me: a - 3 + 37, them: b.HP - 37} {
		got, _ := w.chars.GetByID(ctx, id)
		if got.HP != want {
			t.Fatalf("character %d HP %d, want %d", id, got.HP, want)
		}
	}
}

func TestLifeDrainOnMonster(t *testing.T) {
	row := lifeDrainRow()
	row.ParamWords = words(0, run("lfst", 37), run("mwhs", 80), run("efr", 1, 2, 40, 3, 35, 24))
	w := startR785World(t, row)
	main, other := w.spawn(10, 0, 500), w.spawn(12, 0, 500)
	before, _, _ := w.chars.ApplyDamage(context.Background(), w.aria, 100)
	result := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: main})
	a, _ := w.monsters.Get(main)
	b, _ := w.monsters.Get(other)
	// First target full, second 65% (24 after truncating). Recovery
	// accounts for both hits and precedes any counter from the primary.
	want := before + 37 + 24 - int(result.PlayerDamageTaken)
	got, _ := w.chars.GetByID(context.Background(), w.aria)
	if a.HP != 500-37 || b.HP != 500-24 || got.HP != want || int(result.PlayerHP) != want || result.PlayerCritical {
		t.Fatal(a.HP, b.HP, got.HP, want, result)
	}
}

func TestLifeDrainGate(t *testing.T) {
	if !isLifeDrain(lifeDrainRow()) {
		t.Fatal("required-target drain must resolve")
	}
	for _, change := range []func(*refdata.Skill){
		func(r *refdata.Skill) { r.TargetRequired = false },
		func(r *refdata.Skill) { r.TargetAlly = true },
		func(r *refdata.Skill) { r.TargetSelf = true },
		func(r *refdata.Skill) { r.TargetParty = true },
		func(r *refdata.Skill) { r.TargetLand = true },
		func(r *refdata.Skill) { r.NoCombatParam = true },
		func(r *refdata.Skill) { r.ActionKind = 3 },
		func(r *refdata.Skill) { r.ParamWords = words(0, run("lfst", 0)) },
		func(r *refdata.Skill) { r.ParamWords = words(0, run("mwhs", 80)) },
	} {
		row := lifeDrainRow()
		change(row)
		if isLifeDrain(row) {
			t.Fatalf("unrelated row passed: %+v", row)
		}
	}
}
