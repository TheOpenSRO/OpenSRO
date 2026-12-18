package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Like the exported table, omit the trailing zero magical-damage word.
func testHawk988() *refdata.Skill {
	return &refdata.Skill{ID: 988220, GroupID: 988221, BasicCode: "SKILL_TEST_HAWK_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 259, ActionKind: 3, Activity: 2, DuraMs: 25000, ReqCastWeapon1: 255, ReqCastWeapon2: 255, ParamWords: words(3, run("dura", 25000), run("summ", 25000, 10, 3500, 800))}
}

func TestHawk988TimerAndBonuses(t *testing.T) {
	b := buff.NewBooks(1)
	row := testHawk988()
	now := time.Now()
	rec, _, _, _ := b.Start(1, buffSpec(row, 1), now)
	tok, wait := b.MarkSummon(1, 201, false, now)
	if tok == 0 || wait != 0 || tok != rec.Token {
		t.Fatalf("first request %v %v", tok, wait)
	}
	if sk, id, player := b.TakeSummon(1, tok, now); sk != row.ID || id != 201 || player {
		t.Fatalf("first target %v %v %v", sk, id, player)
	}
	if t2, wait := b.MarkSummon(1, 202, false, now.Add(time.Second)); t2 != tok || wait != 2500*time.Millisecond {
		t.Fatalf("cooldown was %v %v", t2, wait)
	}
	if t3, _ := b.MarkSummon(1, 203, true, now.Add(2*time.Second)); t3 != 0 {
		t.Fatal("scheduled twice")
	}
	if _, id, player := b.TakeSummon(1, tok, now.Add(3500*time.Millisecond)); id != 203 || !player {
		t.Fatal("target did not update")
	}
	b.MarkSummon(1, 204, false, now.Add(time.Second*4))
	b.EndAll(1)
	if _, id, _ := b.TakeSummon(1, tok, now.Add(time.Second*7)); id != 0 {
		t.Fatal("cancelled bird hit")
	}
	row.ParamWords = words(3, run("dura", 25000), run("hr", 22))
	b.Start(1, buffSpec(row, 1), now)
	if t4, _ := b.MarkSummon(1, 204, false, now); t4 != 0 || b.ParamTotals(1)[buff.ParamHitRate].Flat != 22 {
		t.Fatal("accuracy bird attacked or lost its bonus")
	}
}

func TestHawk988Hit(t *testing.T) {
	row := testHawk988()
	w := startR785World(t, row)
	w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetNone, HasTargetType: true})
	p := w.spawn(5, 0, 100000)
	q := w.spawn(9, 0, 100000)
	ar := w.cast(t, &UseSkillRequest{SkillID: r785AoE, TargetMonsterID: p})
	pkt := w.next(t, OpSkillCast)
	start, err := DecodeSkillCast(pkt.Data)
	if err != nil || start.Phase != CastPhaseSummon || start.Action != nil || start.TargetID != p {
		t.Fatalf("takeoff %+v %v", start, err)
	}
	if m, _ := w.monsters.Get(p); m.HP != int(ar.MonsterRemainingHP) {
		t.Fatal("landed at takeoff")
	}
	hit, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
	if err == nil && start.CastID != hit.CastID {
		t.Fatal("lost flight id")
	}
	if err != nil || hit.Phase != CastPhaseSummon || hit.SkillID != row.ID || hit.TargetID != p || hit.Action == nil || len(hit.Action.Targets) != 1 || len(hit.Action.Targets[0].Hits) != 1 {
		t.Fatalf("wrong summon action %+v %v", hit, err)
	}
	damage := hit.Action.Targets[0].Hits[0].Damage
	m, _ := w.monsters.Get(p)
	if damage == 0 || int(ar.MonsterRemainingHP)-int(damage) != m.HP {
		t.Fatalf("summon damage %v against %v got %v", damage, ar.MonsterRemainingHP, m.HP)
	}
	second, _ := w.monsters.Get(q)
	var loss uint32
	for _, target := range ar.Action.Targets {
		if int64(target.UID) == q {
			for _, h := range target.Hits {
				loss += h.Damage
			}
		}
	}
	if second.HP != 100000-int(loss) {
		t.Fatal("hawk struck secondary target")
	}
}

func TestHawk988Damage(t *testing.T) {
	row := testHawk988()
	row.MasteryLevel1 = 35
	row.ParamWords = words(3, run("dura", 25000), run("summ", 25000, 10, 3500, 800, 400))
	phys := hawkDefence{100, 25, 0.75}
	mag := hawkDefence{50, 50, 1}
	// 800*1.35/1.25 - 100 = 764. 764*0.75*1.1 = 630.3.
	// 400*1.35/1.50 - 50 = 310. 310*1.1 = 341.
	if got := hawkDamage(row, phys, mag, 1.1); got != 971 {
		t.Fatalf("mixed damage %d", got)
	}
	row = testHawk988()
	if got := hawkDamage(row, hawkDefence{900, 0, 1}, mag, 1); got < 1 || got > 80 {
		t.Fatalf("floor damage %d", got)
	}
}

// Two hostile players each see a single strike from the caster and one
// from the summon. The summon phase carries no duplicate damage block.
func TestHawk988PvP(t *testing.T) {
	ctx := context.Background()
	row := testHawk988()
	arrow := r785Rows()[r785Link]
	w := startFriendWorld(t, row, arrow)
	for _, id := range []int64{w.aria.id, w.bram.id} {
		if err := w.chars.SetLeveling(ctx, id, 70, 0, 0, 120, 120); err != nil {
			t.Fatal(err)
		}
		w.hub.SetLevel(id, 70)
		if err := w.chars.ResetHP(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	jobStates.Store(w.aria.id, jobs.StateThief)
	jobStates.Store(w.bram.id, jobs.StateTrader)
	t.Cleanup(func() {
		jobStates.Delete(w.aria.id)
		jobStates.Delete(w.bram.id)
		pvpKeepUp.cancel(w.aria.id)
	})
	v, _ := w.hub.EntityByCharacterID(w.bram.id)
	a, _ := w.hub.EntityByCharacterID(w.aria.id)
	to := a.Pos
	to.X += 8
	if _, ok := w.hub.Relocate(v.Session, to, world.MoveRelocate, 0); !ok {
		t.Fatal("move failed")
	}
	w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetNone, HasTargetType: true})
	ar := w.cast(t, &UseSkillRequest{SkillID: arrow.ID, TargetType: TargetCharacter, TargetMonsterID: w.bram.id, HasTargetType: true})
	if ar.Error != "" || ar.MonsterDied {
		t.Fatalf("arrow %+v", ar)
	}
	for _, c := range []*friendClient{w.aria, w.bram} {
		c.expect(t, OpPlayerStruck)
		for {
			h, err := DecodeSkillCast(c.expect(t, OpSkillCast).Data)
			if err != nil {
				t.Fatal(err)
			}
			if h.Phase == CastPhaseSummon {
				if h.Action != nil || h.TargetType != TargetCharacter || h.TargetID != v.CharacterID || h.SkillID != row.ID {
					t.Fatalf("hawk %+v", h)
				}
				break
			}
		}
		if c.expect(t, OpPlayerStruck).Data[13]&16 == 0 {
			t.Fatal("hawk strike would replay the owner's swing")
		}
	}
}

func TestHawk988CancelInFlight(t *testing.T) {
	row := testHawk988()
	w := startR785World(t, row)
	w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetNone, HasTargetType: true})
	id := w.spawn(8, 0, 100000)
	ar := w.cast(t, &UseSkillRequest{SkillID: r785AoE, TargetMonsterID: id})
	start, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
	if err != nil || start.Phase != CastPhaseSummon || start.Action != nil {
		t.Fatal(start, err)
	}
	buffBooks.EndAll(w.aria)
	time.Sleep(hawkContact + 2*buffPoll)
	if m, _ := w.monsters.Get(id); m.HP != int(ar.MonsterRemainingHP) {
		t.Fatal("dismissed hawk still hit")
	}
}
