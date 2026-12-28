package character

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// PK is a character's murder (PK) record (round 897; docs/protocol/pvp.md
// 3.2): the _Char columns DailyPK (u8 +0xb0), TotalPK (i16 +0xb2) and
// PKPenaltyPoint (i32 +0xb4), and the PenaltyKeeper's seconds left
// (CTJ_PenaltyKeeper, the timed job category 2 id 0 the engine keeps in its
// timed-job table; OURS: a column beside the three, 0 for no keeper).
type PK struct {
	Daily   int
	Total   int
	Penalty int
	Keeper  int
}

// PKStore keeps PK records. A character with none reads the zero record.
type PKStore interface {
	PK(ctx context.Context, characterID int64) (PK, error)
	SetPK(ctx context.Context, characterID int64, pk PK) error
}

// PK implements PKStore.
func (m *MemStore) PK(_ context.Context, characterID int64) (PK, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.byID[characterID]; !ok {
		return PK{}, ErrNotFound
	}
	return m.pk[characterID], nil
}

// SetPK implements PKStore.
func (m *MemStore) SetPK(ctx context.Context, characterID int64, pk PK) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[characterID]; !ok {
		return ErrNotFound
	}
	if m.pk == nil {
		m.pk = make(map[int64]PK)
	}
	// Round 944: undone with the transaction it joins (the control API's
	// writes).
	before, had := m.pk[characterID]
	m.pk[characterID] = pk
	txn.OnRollback(ctx, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if had {
			m.pk[characterID] = before
		} else {
			delete(m.pk, characterID)
		}
	})
	return nil
}

// PK implements PKStore.
func (s *SQLStore) PK(ctx context.Context, characterID int64) (PK, error) {
	var pk PK
	err := txn.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT daily_pk, total_pk, pk_penalty, pk_keeper FROM characters WHERE id = $1`, characterID).
		Scan(&pk.Daily, &pk.Total, &pk.Penalty, &pk.Keeper)
	if errors.Is(err, sql.ErrNoRows) {
		return PK{}, ErrNotFound
	}
	if err != nil {
		return PK{}, fmt.Errorf("character: reading the PK record: %w", err)
	}
	return pk, nil
}

// SetPK implements PKStore.
func (s *SQLStore) SetPK(ctx context.Context, characterID int64, pk PK) error {
	defer s.rows.Writing(ctx, characterID)()
	res, err := txn.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE characters SET daily_pk = $1, total_pk = $2, pk_penalty = $3, pk_keeper = $4 WHERE id = $5`,
		pk.Daily, pk.Total, pk.Penalty, pk.Keeper, characterID)
	if err != nil {
		return fmt.Errorf("character: saving the PK record: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("character: checking update result: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
