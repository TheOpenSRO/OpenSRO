package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// A mask requires a dead monster. A live target, a retired monster ID
// and a player must never fall through to a successful zero-damage cast.
func TestMonsterMask999(t *testing.T) {
	ctx := context.Background()
	row := &refdata.Skill{ID: 999015, GroupID: 999015, BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257,
		Activity: 2, TargetRequired: true, NoCombatParam: true, ZeroDamage: true, ReuseDelayMs: 600000, ConsumeMP: 11,
		ParamWords: words(0, run("mcap", 20, 999016))}
	w := startR785World(t, row)
	live := w.spawn(1, 0, 1000)
	gone := w.spawn(2, 0, 1)
	if _, dead, ok := w.monsters.ApplyDamage(gone, 1); !ok || !dead {
		t.Fatal("fixture kill")
	}
	c, err := w.chars.GetByID(ctx, w.aria)
	if err != nil {
		t.Fatal(err)
	}
	before := w.mp.Current(w.aria, c.MaxMP())
	for _, target := range []struct {
		kind uint8
		id   int64
		want string
	}{
		{TargetEntity, live, invalidTargetRefusal},
		{TargetEntity, gone, invalidTargetRefusal},
		{TargetCharacter, w.aria, invalidTargetRefusal},
		{TargetNone, 0, noTargetRefusal},
	} {
		req := &UseSkillRequest{CharacterName: "Aria", SkillID: row.ID, TargetMonsterID: target.id, TargetType: target.kind, HasTargetType: true}
		w.send(t, OpUseSkill, req.Encode())
		ar, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
		if err != nil || ar.Error != target.want {
			t.Errorf("mask at %d/%d: %+v, %v", target.kind, target.id, ar, err)
		}
		if got := w.mp.Current(w.aria, c.MaxMP()); got != before {
			t.Fatalf("refused mask consumed MP: %d to %d", before, got)
		}
		if _, used, err := w.skills.LastUsed(ctx, w.aria, row.ID); err != nil || used {
			t.Fatalf("mask timer started: %t, %v", used, err)
		}
	}
	if ar := w.cast(t, &UseSkillRequest{SkillID: r785Link, TargetMonsterID: live}); ar.MonsterDamage == 0 {
		t.Fatal("normal cast failed")
	}
}
