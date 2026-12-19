package session

import (
	"context"
	"testing"
	"time"
)

func TestAttackWindup(t *testing.T) {
	for _, mode := range []string{"release", "cancel", "target gone"} {
		t.Run(mode, func(t *testing.T) {
			row := r785Rows()[r785Link]
			row.ID, row.GroupID = 1003001, 1003001
			row.PreparingTimeMs, row.CastingTimeMs, row.ConsumeHP = 90, 150, 3
			w := startR785World(t, row)
			id := w.spawn(10, 0, 1000)
			hp := func() int {
				c, err := w.chars.GetByID(context.Background(), w.aria)
				if err != nil {
					t.Fatal(err)
				}
				return c.HP
			}
			before := hp()
			req := &UseSkillRequest{CharacterName: "Aria", SkillID: row.ID, TargetMonsterID: id}
			start := time.Now()
			w.send(t, OpUseSkill, req.Encode())
			sc, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
			if err != nil || sc.Phase != CastPhaseStart || sc.CastID == 0 || sc.SkillID != row.ID {
				t.Fatal(sc, err)
			}
			if m, _ := w.monsters.Get(id); m.HP != 1000 || hp() != before {
				t.Fatal("damage before release", m.HP, hp(), before)
			}
			if mode != "release" {
				if mode == "cancel" {
					cancelActions(w.aria)
				} else {
					w.monsters.Remove(id)
				}
				end, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
				if err != nil || end.Phase != CastPhaseCancel || end.CastID != sc.CastID {
					t.Fatal(end, err)
				}
			}
			res, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
			if err != nil {
				t.Fatal(err)
			}
			m, _ := w.monsters.Get(id)
			if mode == "release" {
				if time.Since(start) < 240*time.Millisecond || res.Error != "" || m.HP >= 1000 || hp() != before-3-int(res.PlayerDamageTaken) {
					t.Fatal(time.Since(start), res, m.HP, hp(), before)
				}
			} else if res.Error == "" || hp() != before || mode == "cancel" && m.HP != 1000 {
				t.Fatal(res, m.HP, hp(), before)
			}
		})
	}
}

func TestPvPAttackWindup(t *testing.T) {
	for _, peaceful := range []bool{false, true} {
		row := r785Rows()[r785Link]
		row.PreparingTimeMs, row.CastingTimeMs = 100, 120
		w := chainFighters(t, row)
		req := &UseSkillRequest{CharacterName: "Aria", SkillID: row.ID, TargetMonsterID: w.bram.id, TargetType: TargetCharacter, HasTargetType: true}
		started := time.Now()
		w.aria.send(t, OpUseSkill, req.Encode())
		a := w.expectCast(t, w.aria, CastPhaseStart)
		b := w.expectCast(t, w.bram, CastPhaseStart)
		if a.CastID != b.CastID || a.Action != nil && len(a.Action.Targets) > 0 {
			t.Fatalf("starts %+v / %+v", a, b)
		}
		if peaceful {
			old := playerKilling.Swap(true)
			t.Cleanup(func() { playerKilling.Store(old) })
			jobStates.Delete(w.aria.id)
			jobStates.Delete(w.bram.id)
			if w.expectCast(t, w.aria, CastPhaseCancel).CastID != a.CastID || w.expectCast(t, w.bram, CastPhaseCancel).CastID != a.CastID {
				t.Fatal("lost cancellation")
			}
			res, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
			if err != nil || res.Error == "" {
				t.Fatal(err, res)
			}
			continue
		}
		msg := w.bram.expect(t, OpPlayerStruck).Data
		if time.Since(started) < 220*time.Millisecond || msg[13]&64 == 0 {
			t.Fatal("early or unpaired skill")
		}
		act := w.expectCast(t, w.bram, CastPhaseAct)
		res, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
		if err != nil || res.Error != "" || act.CastID != a.CastID || act.Action == nil || res.Action == nil || len(act.Action.Targets) != 1 || len(res.Action.Targets) != 1 || act.Action.Targets[0].Hits[0].Damage != uint32(res.MonsterDamage) {
			t.Fatal(err, res, act)
		}
	}
}
