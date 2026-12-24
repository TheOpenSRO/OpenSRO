package combat

// Round 1058: a fortress's structure in the hub. It is hit by id as a monster
// is, but it is filed under no cell: the monster lists, the AI and the area
// skills never meet it. At 0 health it stays, broken.

// SpawnStructure puts m in the hub under its own ID, which must lie outside
// the monsters' (the id its spawn record gives the client).
func (h *Hub) SpawnStructure(m Monster) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m.Structure = true
	h.byID[m.ID] = &m
	h.facing[m.ID] = m.Heading
}

// SetStructureHP restores structure id, or empties it, and forgets who hit it.
func (h *Hub) SetStructureHP(id int64, hp, maxHP int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.byID[id]
	if m == nil || !m.Structure {
		return false
	}
	m.HP, m.MaxHP = hp, maxHP
	delete(h.hits, id)
	return true
}

// RemoveStructure takes structure id out of the hub.
func (h *Hub) RemoveStructure(id int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m := h.byID[id]; m == nil || !m.Structure {
		return
	}
	delete(h.byID, id)
	delete(h.facing, id)
	delete(h.lastBlow, id)
	delete(h.hits, id)
}
