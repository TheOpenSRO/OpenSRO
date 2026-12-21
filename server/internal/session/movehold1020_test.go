package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A player who asks to walk off in the middle of a skill keeps fighting
// until it is over: the cancel is refused, the walk is dropped, every blow
// lands and the client is told when it may go.
func TestMoveDuringSkill(t *testing.T) {
	for _, during := range []string{"windup", "combo"} {
		t.Run(during, func(t *testing.T) {
			row := r785Rows()[r785Link]
			row.Activity, row.CastingTimeMs, row.ActionDurationMs = 2, 400, 200
			skillID := row.ID
			if during == "combo" {
				row = r785Rows()[r785Link]
				row.Activity, row.ActionDurationMs = 2, 200
				head := r785Rows()[r785Head]
				head.Activity, head.ActionDurationMs = 2, 900
				skillID = head.ID
				w := startR785World(t, head, row)
				moveDuringSkill(t, w, skillID, true)
				return
			}
			moveDuringSkill(t, startR785World(t, row), skillID, false)
		})
	}
}

func moveDuringSkill(t *testing.T, w *r785World, skillID int64, combo bool) {
	t.Helper()
	id := w.spawn(5, 0, 100000)
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: skillID, TargetMonsterID: id}).Encode())
	if combo {
		w.next(t, OpAttackResult)
	} else {
		w.next(t, OpSkillCast)
	}
	from := w.where(t)
	w.send(t, OpCharacterActionRequest, []byte{actionCancel})
	if got := w.next(t, OpCharacterActionResponse).Data; len(got) != 4 || got[0] != ActionResultError || got[1] != 1 || got[2] != 0x04 || got[3] != 0x40 {
		t.Fatalf("cancel answered % x", got)
	}
	w.send(t, proto.OpMovementRequest, clickTo(from.X-40, 0, from.Z))
	if combo {
		link, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
		if err != nil || link.Phase != CastPhaseStart || link.SkillID == skillID {
			t.Fatal("combo cut short", link, err)
		}
	} else if hit, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || hit.Error != "" || hit.MonsterDamage <= 0 {
		t.Fatal("blow lost to a move", hit, err)
	}
	if at := w.where(t); at != from {
		t.Fatalf("walked out of the skill: %+v -> %+v", from, at)
	}
	if got := w.next(t, OpCharacterActionResponse).Data; got[0] != ActionResultEnded {
		t.Fatalf("end reported as % x", got)
	}
	cancelActions(w.aria)
	w.send(t, proto.OpMovementRequest, clickTo(from.X-40, 0, from.Z))
	w.next(t, proto.OpMovementResponse)
}

// With a second command waiting, the cancel takes that one alone.
func TestCancelDropsWaitingCommand(t *testing.T) {
	row := r785Rows()[r785Link]
	row.Activity, row.CastingTimeMs, row.ActionDurationMs = 2, 400, 100
	w := startR785World(t, row)
	id := w.spawn(5, 0, 100000)
	for _, s := range []int64{row.ID, r785Knock} {
		w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: s, TargetMonsterID: id}).Encode())
	}
	w.next(t, OpSkillCast)
	w.send(t, OpCharacterActionRequest, []byte{actionCancel})
	if r, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || r.SkillID != r785Knock || r.Error != silentRefusal {
		t.Fatal(r, err)
	}
	if got := w.next(t, OpCharacterActionResponse).Data; got[0] != ActionResultEnded || got[1] != 1 {
		t.Fatalf("cancel answered % x", got)
	}
	if r, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || r.SkillID != row.ID || r.Error != "" || r.MonsterDamage <= 0 {
		t.Fatal("the running skill was lost", r, err)
	}
}

// A plain shot already drawn is released. The cancel only ends the repeats,
// and a new click on the same target takes them up again.
func TestCancelDuringPlainWindup(t *testing.T) {
	for _, again := range []bool{false, true} {
		monsters := combat.NewHub()
		m := monsters.Spawn("jangan", "Mangyang", 2, 0, 0, 100000, 0, 0, 0)
		f := startFight(t, timedSwingRef(), monsters)
		f.attack(m.ID)
		waitForSwing(t, f, m.ID)
		if !keepUp.windingUp(f.id) {
			t.Fatal("no windup")
		}
		if !keepUp.endAfterWindup(f.id) {
			t.Fatal("cancel refused")
		}
		if again {
			f.attack(m.ID)
		}
		if r, _, _ := f.result(); r.Error != "" || r.MonsterDamage <= 0 {
			t.Fatalf("shot lost: %+v", r)
		}
		time.Sleep(100 * time.Millisecond)
		if _, on := keepUp.Target(f.id); on != again {
			t.Fatalf("again=%v: still swinging=%v", again, on)
		}
		keepUp.Cancel(f.id)
	}
}

func (w *r785World) where(t *testing.T) world.Position {
	t.Helper()
	e, ok := w.hub.EntityByCharacterID(w.aria)
	if !ok {
		t.Fatal("not in the world")
	}
	return e.Pos
}
