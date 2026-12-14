package session

import (
	"testing"
	"time"
)

// Round 893: an item buff's time does not run while its owner is offline.
// The logout pauses the job with what is left; the next entry, however
// much later, restarts the buff on that.
func TestSkillJobPausedOffline893(t *testing.T) {
	freshSkillJobs(t)
	f := newSkillItemFixture(t)
	slot, _ := f.slotOf(tsWing)
	if res := f.use(slot); res.Error != "" {
		t.Fatalf("wing: %q", res.Error)
	}
	full := 2419200 * time.Second
	// Online for an hour, then the logout.
	out := f.clock.Add(time.Hour)
	pauseSkillJobs(f.ctx, f.charID, out)
	buffBooks.EndAll(f.charID)
	jobs, _ := jobStore().List(f.ctx, f.charID)
	if len(jobs) != 1 || !jobs[0].Paused() || jobs[0].Left != full-time.Hour {
		t.Fatalf("paused jobs: %+v", jobs)
	}
	// Back 40 days later -- past the job's wall-clock end: still there,
	// with what it had at the logout.
	back := out.Add(40 * 24 * time.Hour)
	if n := restoreSkillJobs(f.ctx, f.charID, back); n != 1 {
		t.Fatalf("restored %d, want 1", n)
	}
	rec, ok := f.record(tsSkWing)
	if !ok {
		t.Fatal("not restored")
	}
	if left := rec.Remaining(back); left != full-time.Hour {
		t.Errorf("restored with %v left, want %v", left, full-time.Hour)
	}
	jobs, _ = jobStore().List(f.ctx, f.charID)
	if len(jobs) != 1 || jobs[0].Paused() || !jobs[0].Until.Equal(back.Add(full-time.Hour)) {
		t.Fatalf("resumed jobs: %+v", jobs)
	}
	// A stale second pause while online (a late leaving) is redone from the
	// job's end at the real logout, so no online time comes back.
	pauseSkillJobs(f.ctx, f.charID, back.Add(time.Minute))
	out2 := back.Add(2 * time.Hour)
	pauseSkillJobs(f.ctx, f.charID, out2)
	buffBooks.EndAll(f.charID)
	jobs, _ = jobStore().List(f.ctx, f.charID)
	if len(jobs) != 1 || jobs[0].Left != full-3*time.Hour {
		t.Fatalf("after the second session: %+v, want %v left", jobs, full-3*time.Hour)
	}
	// A job that ran out while online is dropped at the logout.
	if n := restoreSkillJobs(f.ctx, f.charID, out2); n != 1 {
		t.Fatalf("second restore %d", n)
	}
	pauseSkillJobs(f.ctx, f.charID, out2.Add(full))
	if jobs, _ := jobStore().List(f.ctx, f.charID); len(jobs) != 0 {
		t.Errorf("an ended job was paused: %+v", jobs)
	}
}
