package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func TestTrap985(t *testing.T) {
	row := &refdata.Skill{ID: 980005, GroupID: 980005, BasicCode: "SKILL_TEST_TRAP_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257,
		ActionKind: 3, Activity: 2, Trap: true, Lnks: true, Efr3: true, Efr1: true, LnksGroup: 17, LnksMax: 1, DuraMs: 4000,
		AttackType: 8, DamageMin: 80, DamageMax: 80, AttackPercent: 150, ReqCastWeapon1: 255, ReqCastWeapon2: 255,
		ParamWords: words(3, run("dura", 4000), run("lnks", 17, 300, 1, 1), run("trap"), run("efr", 3, 1, 30, 1, 0, 24), run("att", 8, 150, 80, 80, 0), run("efr", 1, 1, 80, 2, 35, 24), run("hide", 4, 1, 50))}
	w := startR785World(t, row)
	w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetNone, HasTargetType: true})
	if buffBooks.Sight(w.aria).Hide != 0 {
		t.Fatal("trap hid its caster")
	}
	outer := w.spawn(65, 0, 10000)
	time.Sleep(2 * buffPoll)
	if m, _ := w.monsters.Get(outer); m.HP != 10000 {
		t.Fatal("damage circle triggered the trap")
	}
	far := w.spawn(130, 0, 10000)
	inner := w.spawn(5, 0, 10000)
	if !waitFor(t, time.Second, func() bool { m, _ := w.monsters.Get(outer); return m.HP < 10000 }) {
		t.Fatalf("no area damage, records: %+v", buffBooks.Active(w.aria))
	}
	one, _ := w.monsters.Get(inner)
	two, _ := w.monsters.Get(outer)
	three, _ := w.monsters.Get(far)
	if one.HP >= two.HP || three.HP != 10000 {
		t.Fatalf("trap health %d %d %d", one.HP, two.HP, three.HP)
	}
	time.Sleep(2 * buffPoll)
	if m, _ := w.monsters.Get(inner); m.HP != one.HP {
		t.Fatal("trap triggered twice")
	}
}
