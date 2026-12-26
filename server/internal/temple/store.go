package temple

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
)

// MemStore is a Store in memory (the -in-memory server).
type MemStore struct {
	mu  sync.Mutex
	all [Count]Standing
}

// NewMemStore starts with no points, and no opening yet.
func NewMemStore() *MemStore { return &MemStore{} }

func (m *MemStore) Load(context.Context) ([Count]Standing, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.all, nil
}

func (m *MemStore) Save(_ context.Context, id ID, s Standing) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.all[id] = s
	return nil
}

// SQLStore keeps a row a temple (OURS: the original's _AssociationReputation
// has one for each side).
type SQLStore struct{ db *sql.DB }

// NewSQLStore opens the table, making it where there is none.
func NewSQLStore(db *sql.DB) (*SQLStore, error) {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS temple_reputation (
		temple TEXT PRIMARY KEY,
		side SMALLINT NOT NULL DEFAULT 0,
		merchant_hunters BIGINT NOT NULL DEFAULT 0,
		thieves BIGINT NOT NULL DEFAULT 0,
		opened BIGINT NOT NULL DEFAULT 0)`); err != nil {
		return nil, fmt.Errorf("temple: creating the table: %w", err)
	}
	return &SQLStore{db}, nil
}

func (s *SQLStore) Load(ctx context.Context) (all [Count]Standing, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT temple, side, merchant_hunters, thieves, opened FROM temple_reputation`)
	if err != nil {
		return all, fmt.Errorf("temple: loading: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var st Standing
		if err := rows.Scan(&code, &st.Side, &st.MerchantHunters, &st.Thieves, &st.Opened); err != nil {
			return all, fmt.Errorf("temple: loading: %w", err)
		}
		if id, ok := ByCode(code); ok {
			all[id] = st
		}
	}
	return all, rows.Err()
}

func (s *SQLStore) Save(ctx context.Context, id ID, st Standing) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO temple_reputation (temple, side, merchant_hunters, thieves, opened)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (temple) DO UPDATE SET side = EXCLUDED.side,
		merchant_hunters = EXCLUDED.merchant_hunters, thieves = EXCLUDED.thieves, opened = EXCLUDED.opened`,
		id.Code(), st.Side, st.MerchantHunters, st.Thieves, st.Opened); err != nil {
		return fmt.Errorf("temple: saving: %w", err)
	}
	return nil
}
