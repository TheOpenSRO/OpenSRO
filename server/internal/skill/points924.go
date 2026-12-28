package skill

// Round 924: the skill points changed inside a transaction (the control
// API's character change, which writes them with the level, the gold and
// its request's ledger key as one action). AddSkillPoints itself keeps
// running on the pool, as its callers expect.

import (
	"context"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// PointsTxer changes the skill points within the context's transaction.
type PointsTxer interface {
	AddSkillPointsTx(ctx context.Context, characterID int64, delta int) (int, error)
}

// AddSkillPointsTx implements PointsTxer: AddSkillPoints' statement on the
// context's transaction.
func (s *SQLStore) AddSkillPointsTx(ctx context.Context, characterID int64, delta int) (int, error) {
	defer s.kept.points.Writing(ctx, characterID)()
	var total int
	err := txn.Conn(ctx, s.db).QueryRowContext(ctx,
		`INSERT INTO character_skill_points (character_id, points) VALUES ($1, GREATEST($2, 0))
		 ON CONFLICT (character_id) DO UPDATE SET points = GREATEST(character_skill_points.points + $2, 0)
		 RETURNING points`, characterID, delta).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("skill: adding skill points: %w", err)
	}
	return total, nil
}

// AddSkillPointsTx implements PointsTxer: undone when the action rolls back.
func (m *MemStore) AddSkillPointsTx(ctx context.Context, characterID int64, delta int) (int, error) {
	before, err := m.SkillPoints(ctx, characterID)
	if err != nil {
		return 0, err
	}
	total, err := m.AddSkillPoints(ctx, characterID, delta)
	if err != nil {
		return 0, err
	}
	txn.OnRollback(ctx, func() { _, _ = m.AddSkillPoints(context.Background(), characterID, before-total) })
	return total, nil
}
