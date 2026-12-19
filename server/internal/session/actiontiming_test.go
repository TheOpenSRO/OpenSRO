package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

// Replace only this fixture's holder. Leave any state another test
// installed for its own synthetic character intact.
func timingStates(t *testing.T, id int64, slots ...int) {
	t.Helper()
	h := new(statuseffect.Holder)
	for _, slot := range slots {
		h.Put(statuseffect.Record{Slot: slot})
	}
	statusFX.mu.Lock()
	old := statusFX.pcs[id]
	statusFX.pcs[id] = h
	statusFX.mu.Unlock()
	t.Cleanup(func() {
		statusFX.mu.Lock()
		defer statusFX.mu.Unlock()
		if old == nil {
			delete(statusFX.pcs, id)
		} else {
			statusFX.pcs[id] = old
		}
	})
}

func TestActionInterruption1002(t *testing.T) {
	w := startR785World(t)
	target := w.spawn(10, 0, 100000)
	req := &UseSkillRequest{CharacterName: "Aria", SkillID: r785Head, TargetMonsterID: target}
	for _, slot := range []int{statuseffect.SlotFreeze, statuseffect.SlotSleep, statuseffect.SlotStun} {
		timingStates(t, w.aria, slot)
		w.send(t, OpUseSkill, req.Encode())
		ar, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
		if err != nil || ar.Error != silentRefusal {
			t.Fatalf("cast during slot %d: %+v %v", slot, ar, err)
		}
		if _, used, err := w.skills.LastUsed(context.Background(), w.aria, r785Head); err != nil || used {
			t.Fatalf("refused cast recorded, used=%v err=%v", used, err)
		}
	}
	if m, _ := w.monsters.Get(target); m.HP != 100000 {
		t.Fatalf("damage while held: %+v", m)
	}
	timingStates(t, w.aria, statuseffect.SlotRoot)
	ar := w.cast(t, req)
	if ar.MonsterDamage <= 0 {
		t.Fatalf("root prevented an in-range attack: %+v", ar)
	}
	cancelActions(w.aria)
	// The head is resolved. The next link must not survive cancellation.
	time.Sleep(200 * time.Millisecond)
	if m, _ := w.monsters.Get(target); m.HP != int(ar.MonsterRemainingHP) {
		t.Fatalf("cancelled link landed: %d -> %d", ar.MonsterRemainingHP, m.HP)
	}
}

func TestActionReclick1002(t *testing.T) {
	monsters := combat.NewHub()
	m := monsters.Spawn("jangan", "Dummy", 2, 0, 0, 1, 0, 0, 0)
	f := startFight(t, swordRef(500), monsters)
	defer cancelActions(f.id)
	timingStates(t, f.id, statuseffect.SlotStun)
	f.attack(m.ID)
	if a, _, _ := f.result(); a.Error != silentRefusal || a.MonsterID != m.ID {
		t.Fatalf("stunned click %+v", a)
	}
	timingStates(t, f.id, statuseffect.SlotRoot)
	f.attack(m.ID)
	if a, _, _ := f.result(); a.Error != "" || !a.MonsterDied {
		t.Fatalf("rooted click %+v", a)
	}
}

func TestActionReuse1002(t *testing.T) {
	const id = 1002011
	r := &refdata.Skill{ID: 1002012, Activity: 2, PreparingTimeMs: 50, CastingTimeMs: 100, ActionDurationMs: 250, ReuseDelayMs: 1000, CooldownGroup: 153}
	now := time.Now()
	timingStates(t, id, statuseffect.SlotSlow)
	if extra := statusFX.extraReuse(id, r); extra != 100*time.Millisecond {
		t.Fatalf("slow added %v", extra)
	}
	timingStates(t, id, statuseffect.SlotSlow, statuseffect.SlotFrostbite)
	if extra := statusFX.extraReuse(id, r); extra != 400*time.Millisecond {
		t.Fatalf("frostbite added %v", extra)
	}
	armSkillReuse(id, r, skillReuse(r), now)
	t.Cleanup(func() {
		slowedReuse.Delete([2]int64{id, r.ID})
		skillGroupCooldowns.ClearGroup(id, skillCooldownGroup(r), now)
	})
	timingStates(t, id)
	// The fixed 600 ms tail is untouched. Check both the shared timer
	// and the independent deadline across removal of the abnormal state.
	at := now.Add(1399 * time.Millisecond)
	other := *r
	other.ID++
	if left := skillWait(id, &other, skillReuse(&other), time.Time{}, false, at); left != time.Millisecond {
		t.Fatalf("shared remaining %v", left)
	}
	copyRow := *r
	copyRow.CooldownGroup = 0
	if left := skillWait(id, &copyRow, skillReuse(r), now, true, at); left != time.Millisecond {
		t.Fatalf("individual remaining %v", left)
	}
	if left := skillWait(id, r, skillReuse(r), now, true, at.Add(time.Millisecond)); left != 0 {
		t.Fatalf("boundary remaining %v", left)
	}
	timingStates(t, id, statuseffect.SlotSlow)
	copyRow.Activity = 0
	if extra := statusFX.extraReuse(id, &copyRow); extra != 0 {
		t.Fatalf("passive extra %v", extra)
	}
	copyRow.Activity, copyRow.ReuseDelayMs = 2, 0
	if extra := statusFX.extraReuse(id, &copyRow); extra != 0 {
		t.Fatalf("zero reuse extra %v", extra)
	}
}

func TestAutomaticReuseSQL1002(t *testing.T) {
	store, err := skill.OpenSQLStore(inventoryTestDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := store.TruncateForTest(ctx); err != nil {
		t.Fatal(err)
	}
	const id = 1002033
	row := &refdata.Skill{ID: 1002034, Activity: 2, PreparingTimeMs: 100, CastingTimeMs: 200, ActionDurationMs: 300, ReuseDelayMs: 400}
	now := time.Now().Truncate(time.Millisecond)
	// Manual click and scheduled repeat both see the same instant.
	replies := make(chan time.Duration, 2)
	for range 2 {
		go func() { replies <- automaticWait(ctx, id, row, store, now) }()
	}
	a, b := <-replies, <-replies
	if min(a, b) != 0 || max(a, b) != 600*time.Millisecond {
		t.Fatalf("duplicate swing %v / %v", a, b)
	}
	if learned, err := store.Knows(ctx, id, row.ID); err != nil || learned {
		t.Fatalf("automatic row learned=%v err=%v", learned, err)
	}
	if left := automaticWait(ctx, id, row, store, now.Add(599*time.Millisecond)); left != time.Millisecond {
		t.Fatalf("premature repeat %v", left)
	}
	if left := automaticWait(ctx, id, row, store, now.Add(600*time.Millisecond)); left != 0 {
		t.Fatalf("ready attack delayed by %v", left)
	}
	if last, used, err := store.LastGrantedUse(ctx, id, row.ID); err != nil || !used || !last.Equal(now.Add(600*time.Millisecond)) {
		t.Fatalf("automatic timer %v %v %v", last, used, err)
	}
}

func TestActionPvPHandOff1002(t *testing.T) {
	row := r785Rows()[r785Link]
	row.AutoAttackType, row.PreparingTimeMs, row.CastingTimeMs, row.ActionDurationMs = 1, 50, 50, 100
	w := startFriendWorld(t, row)
	ctx := context.Background()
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
	t.Cleanup(func() { jobStates.Delete(w.aria.id); jobStates.Delete(w.bram.id); cancelActions(w.aria.id) })
	start := time.Now()
	ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetCharacter, TargetMonsterID: w.bram.id, HasTargetType: true})
	if ar.Error != "" || ar.MonsterDied {
		t.Fatalf("opening skill: %+v", ar)
	}
	hit, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
	if err != nil || hit.Error != "" || hit.MonsterID != w.bram.id || hit.TargetType != TargetCharacter || hit.SkillID == row.ID || time.Since(start) < handOffDelay(row) {
		t.Fatalf("plain swing %+v err=%v", hit, err)
	}
	cancelActions(w.aria.id)
	if _, ok := pvpKeepUp.Target(w.aria.id); ok {
		t.Fatal("repeat survived cancellation")
	}
}

func TestActionChainOrder1002(t *testing.T) {
	head, first, last := r785Rows()[r785Head], r785Rows()[r785Link], r785Rows()[r785Link]
	last.ID, last.GroupID = 1002022, 1002022
	head.ActionDurationMs, first.ActionDurationMs, first.BasicChainCode = 100, 100, last.ID
	w := startR785World(t, head, first, last)
	target := w.spawn(10, 0, 100000)
	w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetMonsterID: target})
	// Both links fall inside the 500 ms budget and are due together.
	for _, link := range []*refdata.Skill{first, last} {
		for _, phase := range []uint8{CastPhaseStart, CastPhaseAct} {
			cast, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
			if err != nil || cast.SkillID != link.ID || cast.Phase != phase {
				t.Fatalf("wanted %d phase %d, got %+v %v", link.ID, phase, cast, err)
			}
		}
	}
}
