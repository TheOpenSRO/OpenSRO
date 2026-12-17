package berserk

import "time"

// ActiveIDs snapshots only running timers. Callers release the tracker
// before consulting party membership or taking a character's turn.
func (t *Tracker) ActiveIDs(now time.Time) []int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	var ids []int64
	for id, until := range t.activeUntil {
		if now.Before(until) {
			ids = append(ids, id)
		}
	}
	return ids
}

// SetLinked changes the damage bonus without spending orbs or touching
// the original deadline. The caller holds this player's turn.
func (t *Tracker) SetLinked(id int64, linked bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !time.Now().Before(t.activeUntil[id]) || t.linked[id] == linked {
		return false
	}
	t.linked[id] = linked
	return true
}

func (t *Tracker) Linked(id int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.linked[id] && time.Now().Before(t.activeUntil[id])
}

// Finish retires only the activation that scheduled this timer.
func (t *Tracker) Finish(id int64, until time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if until.IsZero() || !until.Equal(t.activeUntil[id]) {
		return false
	}
	delete(t.activeUntil, id)
	delete(t.linked, id)
	return true
}
