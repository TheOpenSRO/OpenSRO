package siege

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Built is what a guild put on a fortress's ground in a running war: a
// barricade, a headquarters, a flag or, without a kind, a called guard. The
// original stores them too (READ s:0x49ea20, s:0x634e30, s:0x49dc80,
// s:0x49e0b0).
type Built struct {
	Kind    StructKind
	ID      int    // a barricade's or a headquarters' place
	Code    string // a flag's or a guard's
	Guild   int64
	HP      int
	Zone    string // where a flag or a guard stands
	X, Y, Z float64
	Until   int64 // when it goes, in Unix seconds
}

const builtSchema = `
CREATE TABLE IF NOT EXISTS siege_built (
	fortress_id BIGINT PRIMARY KEY,
	things      JSONB NOT NULL
);
`

// Ends is when a flag or a guard goes.
func (b Built) Ends() time.Time { return time.Unix(b.Until, 0) }

// SaveBuilt implements Store.
func (m *MemStore) SaveBuilt(_ context.Context, fortress int64, all []Built) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.built == nil {
		m.built = map[int64][]Built{}
	}
	m.built[fortress] = slices.Clone(all)
	return nil
}

// Built implements Store.
func (m *MemStore) Built(_ context.Context, fortress int64) ([]Built, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.built[fortress]), nil
}

// SaveBuilt implements Store.
func (s *SQLStore) SaveBuilt(ctx context.Context, fortress int64, all []Built) error {
	if all == nil {
		all = []Built{}
	}
	data, err := json.Marshal(all)
	if err != nil {
		return fmt.Errorf("siege: writing what was built: %w", err)
	}
	return s.exec(ctx, ErrNoFortress, `INSERT INTO siege_built (fortress_id, things) VALUES ($1, $2)
ON CONFLICT (fortress_id) DO UPDATE SET things = $2`, fortress, string(data))
}

// Built implements Store.
func (s *SQLStore) Built(ctx context.Context, fortress int64) ([]Built, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx, `SELECT things FROM siege_built WHERE fortress_id = $1`, fortress)
	if err != nil {
		return nil, fmt.Errorf("siege: reading what was built: %w", err)
	}
	defer rows.Close()
	var out []Built
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, fmt.Errorf("siege: reading what was built: %w", err)
		}
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, fmt.Errorf("siege: what was built: %w", err)
		}
	}
	return out, rows.Err()
}
