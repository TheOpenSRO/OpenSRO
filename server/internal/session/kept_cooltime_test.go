package session

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
)

// TestLongCoolTimesAreKept (round 1150): a re-use time of 300 s or more is a
// category-6 job, an item's or a skill's, and a world entry re-arms it and
// names what is left; a shorter one lives in memory only.
func TestLongCoolTimesAreKept(t *testing.T) {
	st := timedjob.NewMemStore()
	was := gwDeps.Load()
	SetGameWorldDeps(GameWorldDeps{Timed: st})
	defer gwDeps.Store(was)
	const who = 990115001
	ctx, now := context.Background(), time.Now()
	forget := func() { itemCooldowns.clearCharacter(who) }
	defer forget()

	long := &refdata.Item{ID: 71, CooltimeMs: 600_000, CooltimeGroup: 0xC9}
	short := &refdata.Item{ID: 72, CooltimeMs: 299_999, CooltimeGroup: 0xC8}
	own := &refdata.Item{ID: 73, CooltimeMs: 300_000}
	for _, it := range []*refdata.Item{long, short, own} {
		armItemCoolTime(ctx, who, it, now)
	}
	armSkillReuse(who, &refdata.Skill{ID: 81, CooldownGroup: 90, ReuseDelayMs: 1_200_000}, 20*time.Minute, now)
	armSkillReuse(who, &refdata.Skill{ID: 82, CooldownGroup: 92, ReuseDelayMs: 60_000}, time.Minute, now)
	jobs, _ := st.List(ctx, who)
	if len(jobs) != 3 {
		t.Fatalf("kept %+v, want items 71 and 73 and skill 81", jobs)
	}

	forget() // the server was restarted; five minutes and a second went by
	later := now.Add(301 * time.Second)
	items, skills := restoreCoolTimes(ctx, who, later)
	if fmt.Sprint(items) != "[{71 299000}]" || fmt.Sprint(skills) != "[{81 899000}]" {
		t.Errorf("restored items %v, skills %v", items, skills)
	}
	if itemCooldowns.ReadyItem(who, 99, 0xC9, later) || !itemCooldowns.ReadyItem(who, 73, 0, later) {
		t.Error("the item's whole group waits, and a time that ran out is free")
	}
	if left := skillGroupCooldowns.remaining(who, 90, later); left != 899*time.Second {
		t.Errorf("the skill's group waits %s, want 899 s", left)
	}
	if jobs, _ = st.List(ctx, who); len(jobs) != 2 {
		t.Errorf("the job that ran out stays: %+v", jobs)
	}
	if got := fmt.Sprintf("% x", EncodeCoolTimes(items, skills)); got != "01 47 00 00 00 f8 8f 04 00 01 51 00 00 00 b8 b7 0d 00" {
		t.Errorf("0x3077 %s", got)
	}
}

// TestGuildRecallWaitIsKept (round 1150): the recall's hour is read from its
// job when the server no longer has it in memory.
func TestGuildRecallWaitIsKept(t *testing.T) {
	st := timedjob.NewMemStore()
	was := gwDeps.Load()
	SetGameWorldDeps(GameWorldDeps{Timed: st})
	defer gwDeps.Store(was)
	const who = 990115002
	ctx, now := context.Background(), time.Now()
	if left := recallWait(ctx, who, now); left != 0 {
		t.Fatalf("nothing used, %s left", left)
	}
	for _, j := range []timedjob.Job{{Type: timedjob.TypePenalty, Ref: 7, End: now.Add(9 * time.Hour)},
		{Type: timedjob.TypePenalty, Ref: penaltyGuildRecall, End: now.Add(20*time.Minute - 200*time.Millisecond)}} {
		j.CharID = who
		if err := st.Put(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	left := recallWait(ctx, who, now)
	if got := fmt.Sprintf("% x", encodeRecallWait(left)); got != "02 03 b0 04 00 00" {
		t.Errorf("0x320C %s after %s, want job (2, 3) with 1200 s", got, left)
	}
	if left := recallWait(ctx, who, now.Add(time.Hour)); left != 0 {
		t.Errorf("an hour later %s left", left)
	}
}
