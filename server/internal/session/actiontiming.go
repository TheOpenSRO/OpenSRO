package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

// Applying freeze, stun or sleep cancels the current action (slot 348).
// Treat the remaining motion lock like the monster's: don't let a repeated
// command start a new action during it, including the thaw. Root only stops movement.
func (s *statusRuntime) characterCanAct(id int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	h := s.pcs[id]
	return h == nil || h.CanActAt(s.ms(time.Now()))
}

// 0x64c700 scales only the active interval by param 140, leaving any
// additional fixed cooldown alone. The movement multiplier is separate.
func (s *statusRuntime) extraReuse(id int64, row *refdata.Skill) time.Duration {
	if row == nil || row.ReuseDelayMs <= 0 || row.Activity != 2 || row.ActionDurationMs <= 0 {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	h := s.pcs[id]
	if h == nil {
		return 0
	}
	ms := row.PreparingTimeMs + row.CastingTimeMs + row.ActionDurationMs
	switch {
	case h.Holds(statuseffect.SlotFrostbite): // 200%
		return time.Duration(ms) * time.Millisecond
	case h.Holds(statuseffect.SlotSlow): // 125%, rounded to milliseconds
		return time.Duration((ms+2)/4) * time.Millisecond
	}
	return 0
}

// Snapshot the slowdown when the timer is armed. A cleanse or a later
// frostbite must not retroactively change it. Keep LastUsed the real time of
// use; only the transient extension needs a separate deadline.
var slowedReuse sync.Map // [2]int64{character, skill} -> time.Time

func armSkillReuse(id int64, row *refdata.Skill, base time.Duration, now time.Time) {
	if row == nil || base <= 0 {
		return
	}
	extra := statusFX.extraReuse(id, row)
	if extra > 0 {
		key := [2]int64{id, row.ID}
		until := now.Add(base + extra)
		slowedReuse.Store(key, until)
		time.AfterFunc(base+extra, func() { slowedReuse.CompareAndDelete(key, until) })
	}
	if g := skillCooldownGroup(row); g != 0 {
		skillGroupCooldowns.Arm(id, g, base+extra, now)
	}
	keepCoolTime(context.Background(), id, keptSkillSub, row.ID, skillCooldownGroup(row), base+extra, now)
}

func skillWait(id int64, row *refdata.Skill, base time.Duration, last time.Time, ever bool, now time.Time) time.Duration {
	if base <= 0 {
		return 0
	}
	var wait time.Duration
	if ever {
		wait = max(wait, last.Add(base).Sub(now))
	}
	if row != nil {
		if until, ok := slowedReuse.Load([2]int64{id, row.ID}); ok {
			wait = max(wait, until.(time.Time).Sub(now))
		}
		if g := skillCooldownGroup(row); g != 0 {
			wait = max(wait, skillGroupCooldowns.remaining(id, g, now))
		}
	}
	return wait
}

// A click and a scheduled repeat can race. Serialize the read and arm
// for one character without putting all database lookups behind one lock.
var swingLocks [256]sync.Mutex

// automaticWait reserves a ready swing or chain link once. Base attacks
// and implicit links need not be learned: use the existing independent
// cooldown store when the learned-skill table has no row. This never
// grants a skill or bypasses the ordinary cast's ownership check.
func automaticWait(ctx context.Context, id int64, row *refdata.Skill, store skill.Store, now time.Time) time.Duration {
	if store == nil || row == nil || row.ReuseDelayMs <= 0 {
		return 0
	}
	lock := &swingLocks[uint8(id)]
	lock.Lock()
	defer lock.Unlock()
	base := skillReuse(row)
	record := store.RecordUse
	last, ever, err := store.LastUsed(ctx, id, row.ID)
	if errors.Is(err, skill.ErrNotKnown) {
		last, ever, err = store.LastGrantedUse(ctx, id, row.ID)
		record = store.RecordGrantedUse
	}
	if err != nil {
		return base
	}
	if remaining := skillWait(id, row, base, last, ever, now); remaining > 0 {
		return remaining
	}
	if err := record(ctx, id, row.ID, now); err != nil {
		return base
	}
	armSkillReuse(id, row, base, now)
	return 0
}
