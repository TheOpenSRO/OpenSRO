package character

import (
	"context"
	"fmt"
	"sort"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// QuickSlot is one quick slot of a character's bar (round 1151).
//
// READ: the original keeps the bar on the server, in the character's
// _ClientConfig. Its client sends 0x7158 {u8 1, u8 slot, u8 kind, u32 data} on
// every change (c:0x60bea0) and reads {u8 slot, u8 kind, u32 data} records
// back at the entry (c:0x8a7c50); the server stores them unchecked but for
// the slot (s:0x407e00).
type QuickSlot struct {
	Slot byte
	// Kind is the slot's window kind, 0 for an empty slot.
	Kind byte
	// Data is what the kind makes of it: a skill's or an action's id, or an
	// item.
	Data uint32
}

// QuickSlotStore keeps each character's bar.
type QuickSlotStore interface {
	// QuickSlots returns characterID's bar by slot, emptied slots included:
	// none at all means it was never saved.
	QuickSlots(ctx context.Context, characterID int64) ([]QuickSlot, error)
	// SetQuickSlot saves one slot.
	SetQuickSlot(ctx context.Context, characterID int64, q QuickSlot) error
}

// QuickSlots implements QuickSlotStore.
func (m *MemStore) QuickSlots(_ context.Context, characterID int64) ([]QuickSlot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]QuickSlot, 0, len(m.quickSlots[characterID]))
	for _, q := range m.quickSlots[characterID] {
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out, nil
}

// SetQuickSlot implements QuickSlotStore.
func (m *MemStore) SetQuickSlot(_ context.Context, characterID int64, q QuickSlot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[characterID]; !ok {
		return ErrNotFound
	}
	if m.quickSlots == nil {
		m.quickSlots = map[int64]map[byte]QuickSlot{}
	}
	if m.quickSlots[characterID] == nil {
		m.quickSlots[characterID] = map[byte]QuickSlot{}
	}
	m.quickSlots[characterID][q.Slot] = q
	return nil
}

// QuickSlots implements QuickSlotStore.
func (s *SQLStore) QuickSlots(ctx context.Context, characterID int64) ([]QuickSlot, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx,
		`SELECT slot, kind, data FROM character_quick_slots WHERE character_id = $1 ORDER BY slot`, characterID)
	if err != nil {
		return nil, fmt.Errorf("character: reading the quick slots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []QuickSlot
	for rows.Next() {
		var q QuickSlot
		var data int64
		if err := rows.Scan(&q.Slot, &q.Kind, &data); err != nil {
			return nil, fmt.Errorf("character: reading a quick slot: %w", err)
		}
		q.Data = uint32(data)
		out = append(out, q)
	}
	return out, rows.Err()
}

// SetQuickSlot implements QuickSlotStore.
func (s *SQLStore) SetQuickSlot(ctx context.Context, characterID int64, q QuickSlot) error {
	if _, err := txn.Conn(ctx, s.db).ExecContext(ctx, `INSERT INTO character_quick_slots (character_id, slot, kind, data)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (character_id, slot) DO UPDATE SET kind = EXCLUDED.kind, data = EXCLUDED.data`,
		characterID, int(q.Slot), int(q.Kind), int64(q.Data)); err != nil {
		return fmt.Errorf("character: saving a quick slot: %w", err)
	}
	return nil
}
