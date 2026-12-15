package account

// Round 923 (OURS): the silk balances read without the starting grant, for
// the control API's read routes (internal/control; docs/CONTROL_API.md).
// Silk gives an account read for the first time its starting silk
// (SetStartingSilk); a tool looking at an account must not do that.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// SilkPeeker reads an account's balances and changes nothing: an account
// not yet given its starting grant reads without it. MemStore and SQLStore
// implement it.
type SilkPeeker interface {
	PeekSilk(ctx context.Context, accountID int64) (Silk, error)
}

// PeekSilk implements SilkPeeker.
func (m *MemStore) PeekSilk(_ context.Context, accountID int64) (Silk, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	acc := m.byID(accountID)
	if acc == nil {
		return Silk{}, ErrNoSuchAccount
	}
	return acc.silk, nil
}

// PeekSilk implements SilkPeeker.
func (s *SQLStore) PeekSilk(ctx context.Context, accountID int64) (Silk, error) {
	var b Silk
	err := s.db.QueryRowContext(ctx, `SELECT silk_own, silk_gift, silk_point FROM accounts WHERE id = $1`, accountID).
		Scan(&b.Own, &b.Gift, &b.Point)
	if errors.Is(err, sql.ErrNoRows) {
		return Silk{}, ErrNoSuchAccount
	}
	if err != nil {
		return Silk{}, fmt.Errorf("account: reading silk: %w", err)
	}
	return b, nil
}
