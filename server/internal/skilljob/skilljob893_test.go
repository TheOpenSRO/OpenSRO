package skilljob

import (
	"context"
	"testing"
	"time"
)

// Round 893: Pause keeps what is left, Resume restarts on it, and a paused
// job is never "ended" by the clock.
func TestPauseResume893(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	j := Job{CharacterID: 1, SkillID: 10, Until: now.Add(90 * time.Second)}
	p, ok := j.Pause(now)
	if !ok || !p.Paused() || p.Left != 90*time.Second {
		t.Fatalf("pause = %+v %v", p, ok)
	}
	if _, ok := j.Pause(now.Add(90 * time.Second)); ok {
		t.Error("an ended job paused")
	}
	later := now.Add(48 * time.Hour)
	r := p.Resume(later)
	if r.Paused() || !r.Until.Equal(later.Add(90*time.Second)) {
		t.Errorf("resume = %+v", r)
	}
	if again := r.Resume(later.Add(time.Hour)); !again.Until.Equal(r.Until) {
		t.Errorf("resuming a running job moved it: %+v", again)
	}
	s := NewMemStore()
	_ = s.Put(ctx, p)
	_ = s.DeleteEnded(ctx, 1, later)
	if js, _ := s.List(ctx, 1); len(js) != 1 || js[0].Left != 90*time.Second {
		t.Errorf("a paused job was dropped as ended: %+v", js)
	}
}
