package character

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1094: the beginner's mark, bit 1 of the engine's _CHAR.AutoInvestExp
// (charData +0xa8), which the option window's "beginner's mark" row sets and
// the spawn record carries.

// BeginnerStore keeps the two bits of _CHAR.AutoInvestExp the option window
// owns: the beginner's mark and the helper mark.
type BeginnerStore interface {
	BeginnerMark(ctx context.Context, characterID int64) (bool, error)
	SetBeginnerMark(ctx context.Context, characterID int64, on bool) error
	HelperMark(ctx context.Context, characterID int64) (bool, error)
	SetHelperMark(ctx context.Context, characterID int64, on bool) error
}

const beginnerSchema = `
ALTER TABLE characters ADD COLUMN IF NOT EXISTS beginner_mark BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE characters ADD COLUMN IF NOT EXISTS helper_mark BOOLEAN NOT NULL DEFAULT FALSE;
`

// HelperMark implements BeginnerStore.
func (m *MemStore) HelperMark(_ context.Context, characterID int64) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.helpers[characterID], nil
}

// SetHelperMark implements BeginnerStore.
func (m *MemStore) SetHelperMark(_ context.Context, characterID int64, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[characterID]; !ok {
		return ErrNotFound
	}
	if m.helpers == nil {
		m.helpers = map[int64]bool{}
	}
	m.helpers[characterID] = on
	return nil
}

// BeginnerMark implements BeginnerStore.
func (m *MemStore) BeginnerMark(_ context.Context, characterID int64) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.beginners[characterID], nil
}

// SetBeginnerMark implements BeginnerStore.
func (m *MemStore) SetBeginnerMark(_ context.Context, characterID int64, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[characterID]; !ok {
		return ErrNotFound
	}
	if m.beginners == nil {
		m.beginners = map[int64]bool{}
	}
	m.beginners[characterID] = on
	return nil
}

// BeginnerMark implements BeginnerStore.
func (s *SQLStore) BeginnerMark(ctx context.Context, characterID int64) (on bool, err error) {
	err = txn.Conn(ctx, s.db).QueryRowContext(ctx, `SELECT beginner_mark FROM characters WHERE id = $1`, characterID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("character: reading the beginner's mark: %w", err)
	}
	return on, nil
}

// SetBeginnerMark implements BeginnerStore.
func (s *SQLStore) SetBeginnerMark(ctx context.Context, characterID int64, on bool) error {
	defer s.rows.Writing(ctx, characterID)()
	return s.serviceUpdate(ctx, `UPDATE characters SET beginner_mark = $1 WHERE id = $2`, on, characterID)
}

// HelperMark implements BeginnerStore.
func (s *SQLStore) HelperMark(ctx context.Context, characterID int64) (on bool, err error) {
	err = txn.Conn(ctx, s.db).QueryRowContext(ctx, `SELECT helper_mark FROM characters WHERE id = $1`, characterID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("character: reading the helper mark: %w", err)
	}
	return on, nil
}

// SetHelperMark implements BeginnerStore.
func (s *SQLStore) SetHelperMark(ctx context.Context, characterID int64, on bool) error {
	defer s.rows.Writing(ctx, characterID)()
	return s.serviceUpdate(ctx, `UPDATE characters SET helper_mark = $1 WHERE id = $2`, on, characterID)
}
