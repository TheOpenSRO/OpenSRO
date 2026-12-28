package buff

import (
	"slices"
	"time"
)

// A summon follows its owner's most recent direct attack. READ at
// 0x582750: it has a separate last-attack clock and target stamp. The
// target is fresh for summ[2] ms, also the minimum interval between hits.
// Keep both under the book lock. Ending this record drops any pending hit.
type summonState struct {
	interval        time.Duration
	last, marked    time.Time
	target          int64
	player, pending bool
}

func newSummon(interval time.Duration) *summonState {
	if interval <= 0 {
		return nil
	}
	return &summonState{interval: interval}
}

// MarkSummon returns a wake-up time only for the first hit. Further blows
// before that time replace its target, including clearing a dead target.
func (b *Books) MarkSummon(owner, target int64, player bool, now time.Time) (token uint32, wait time.Duration) {
	b.mu.RLock()
	none := !b.summonsLocked(owner, now)
	b.mu.RUnlock()
	if none {
		return 0, 0 // most attackers have no summon (round 1265)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	bk := b.books[owner]
	if bk == nil {
		return 0, 0
	}
	for _, r := range bk.records {
		s := r.summon
		if s == nil || r.Expired(now) {
			continue
		}
		s.marked, s.target, s.player = now, target, player
		if s.pending || target == 0 {
			return 0, 0
		}
		s.pending = true
		return r.Token, max(0, s.last.Add(s.interval).Sub(now))
	}
	return 0, 0
}

// summonsLocked reports whether owner has a summon out. The caller holds the
// lock, shared or not.
func (b *Books) summonsLocked(owner int64, now time.Time) bool {
	bk := b.books[owner]
	return bk != nil && slices.ContainsFunc(bk.records, func(r Record) bool { return r.summon != nil && !r.Expired(now) })
}

// TakeSummon consumes a queued strike only on the original, live token.
func (b *Books) TakeSummon(owner int64, token uint32, now time.Time) (skill, target int64, player bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	bk := b.books[owner]
	if bk == nil {
		return
	}
	for _, r := range bk.records {
		s := r.summon
		if r.Token != token || s == nil || !s.pending || r.Expired(now) {
			continue
		}
		s.pending = false
		if s.target == 0 || now.Sub(s.marked) > s.interval || now.Sub(s.last) < s.interval {
			return
		}
		s.last = now
		return r.SkillID, s.target, s.player
	}
	return
}
