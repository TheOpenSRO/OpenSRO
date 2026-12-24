package siege

import (
	"context"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Posted is a guard a fortress's guild posted in peace (round 1065; the
// original's _SiegeFortressObject): it stays until it is killed or the fortress
// is taken, across restarts too.
type Posted struct {
	ID              int64
	Fortress, Guild int64
	Code            string // its object at its caller's level
	Zone            string
	X, Y, Z         float64
	HP              int // 0 for all of it
}

// Guards implements Store.
func (m *MemStore) Guards(context.Context) ([]Posted, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Posted, 0, len(m.guards))
	for id := int64(1); id <= m.lastGuard; id++ {
		if g, ok := m.guards[id]; ok {
			out = append(out, g)
		}
	}
	return out, nil
}

// AddGuard implements Store.
func (m *MemStore) AddGuard(_ context.Context, g Posted) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.guards == nil {
		m.guards = map[int64]Posted{}
	}
	m.lastGuard++
	g.ID = m.lastGuard
	m.guards[g.ID] = g
	return g.ID, nil
}

// SetGuardHP implements Store.
func (m *MemStore) SetGuardHP(_ context.Context, id int64, hp int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if g, ok := m.guards[id]; ok {
		g.HP = hp
		m.guards[id] = g
	}
	return nil
}

// RemoveGuard implements Store.
func (m *MemStore) RemoveGuard(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.guards, id)
	return nil
}

// Guards implements Store.
func (s *SQLStore) Guards(ctx context.Context) ([]Posted, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx, `SELECT id, fortress_id, guild_id, code, zone, x, y, z, hp FROM siege_guard ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("siege: reading the guards: %w", err)
	}
	defer rows.Close()
	var out []Posted
	for rows.Next() {
		var g Posted
		if err := rows.Scan(&g.ID, &g.Fortress, &g.Guild, &g.Code, &g.Zone, &g.X, &g.Y, &g.Z, &g.HP); err != nil {
			return nil, fmt.Errorf("siege: reading a guard: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// AddGuard implements Store.
func (s *SQLStore) AddGuard(ctx context.Context, g Posted) (id int64, err error) {
	err = txn.Conn(ctx, s.db).QueryRowContext(ctx, `INSERT INTO siege_guard (fortress_id, guild_id, code, zone, x, y, z, hp)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, g.Fortress, g.Guild, g.Code, g.Zone, g.X, g.Y, g.Z, g.HP).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("siege: keeping a guard: %w", err)
	}
	return id, nil
}

// SetGuardHP implements Store.
func (s *SQLStore) SetGuardHP(ctx context.Context, id int64, hp int) error {
	return s.exec(ctx, nil, `UPDATE siege_guard SET hp = $2 WHERE id = $1`, id, hp)
}

// RemoveGuard implements Store.
func (s *SQLStore) RemoveGuard(ctx context.Context, id int64) error {
	return s.exec(ctx, nil, `DELETE FROM siege_guard WHERE id = $1`, id)
}
