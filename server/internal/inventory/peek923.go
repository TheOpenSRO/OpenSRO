package inventory

// Round 923 (OURS): a container read that writes nothing, for the control
// API's read routes (internal/control; docs/CONTROL_API.md). List gives a
// row from before durability existed its instance on first read and stores
// it; Peek shows the row as stored (Durability durability.Untracked), so a
// tool looking at a bag never changes it.

import (
	"context"
	"fmt"
	"sort"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Peeker lists a container's slots without writing. MemStore and SQLStore
// implement it.
type Peeker interface {
	Peek(ctx context.Context, owner int64) ([]Slot, error)
}

// Peek implements Peeker.
func (m *MemStore) Peek(_ context.Context, owner int64) ([]Slot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Slot
	for _, sl := range m.slots[owner] {
		cp := *sl
		cp.MagParams = cloneParams(sl.MagParams)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out, nil
}

// Peek implements Peeker: List's query, without the legacy rows' write.
func (s *SQLStore) Peek(ctx context.Context, owner int64) ([]Slot, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx,
		s.q(`SELECT slot, item_id, quantity, variance, durability, opt_level, mag_params, adv_elixir, creator, model_item_id, sockets FROM %s WHERE character_id = $1 ORDER BY slot`),
		owner)
	if err != nil {
		return nil, fmt.Errorf("inventory: listing slots: %w", err)
	}
	defer rows.Close()
	var out []Slot
	for rows.Next() {
		var sl Slot
		var variance int64
		var opt, adv int
		var params, sockets []byte
		if err := rows.Scan(&sl.Index, &sl.ItemID, &sl.Quantity, &variance, &sl.Durability, &opt, &params, &adv, &sl.Creator, &sl.Model, &sockets); err != nil {
			return nil, fmt.Errorf("inventory: scanning slot: %w", err)
		}
		sl.Variance = uint64(variance)
		sl.OptLevel, sl.MagParams, sl.AdvElixir = uint8(opt), DecodeMagParams(params), uint8(adv)
		sl.Sockets = DecodeSockets(sockets)
		out = append(out, sl)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inventory: iterating slots: %w", err)
	}
	return out, nil
}
