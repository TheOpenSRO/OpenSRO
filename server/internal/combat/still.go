package combat

import "time"

// A monster a script holds still (round 1037, a quest world's boss while it
// speaks, a soldier in a trap): it takes no step and swings at nobody, and
// with safe nothing hurts it.

type stillness struct {
	until time.Time
	safe  bool
}

// HoldStill holds monster id until the time given.
func (h *Hub) HoldStill(id int64, until time.Time, safe bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.byID[id]; !ok {
		return
	}
	if h.still == nil {
		h.still = map[int64]stillness{}
	}
	h.still[id] = stillness{until: until, safe: safe}
}

// Release ends a hold.
func (h *Hub) Release(id int64) {
	h.mu.Lock()
	delete(h.still, id)
	h.mu.Unlock()
}

// Still reports a held monster.
func (h *Hub) Still(id int64, now time.Time) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	s, ok := h.still[id]
	return ok && now.Before(s.until)
}

// AddStill puts every held monster's id in set.
func (h *Hub) AddStill(set map[int64]struct{}) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for id := range h.still {
		set[id] = struct{}{}
	}
}
