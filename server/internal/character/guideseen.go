package character

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1157: which pages of the new player's guide a character has been
// shown, one bit a page (the engine's 64 bits at charData +0x11 of the
// character's guide record, s:0x516870).

// GuideStore keeps the guide pages a character has been shown.
type GuideStore interface {
	// GuideSeen returns the pages shown so far, bit n for page n+1.
	GuideSeen(ctx context.Context, characterID int64) (uint64, error)
	// MarkGuideSeen adds bits to them.
	MarkGuideSeen(ctx context.Context, characterID int64, bits uint64) error
}

// guideSeenSchema adds the column. OURS: a character made before the column
// existed has every bit set, so that nobody already playing is shown the
// first steps; one made afterwards starts at 0.
const guideSeenSchema = `
DO $$
BEGIN
	IF NOT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'characters' AND column_name = 'guide_seen') THEN
		ALTER TABLE characters ADD COLUMN guide_seen BIGINT NOT NULL DEFAULT -1;
		ALTER TABLE characters ALTER COLUMN guide_seen SET DEFAULT 0;
	END IF;
END $$;
`

// GuideSeen implements GuideStore.
func (m *MemStore) GuideSeen(_ context.Context, characterID int64) (uint64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.guideSeen[characterID], nil
}

// MarkGuideSeen implements GuideStore.
func (m *MemStore) MarkGuideSeen(_ context.Context, characterID int64, bits uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[characterID]; !ok {
		return ErrNotFound
	}
	if m.guideSeen == nil {
		m.guideSeen = map[int64]uint64{}
	}
	m.guideSeen[characterID] |= bits
	return nil
}

// GuideSeen implements GuideStore.
func (s *SQLStore) GuideSeen(ctx context.Context, characterID int64) (uint64, error) {
	var v int64
	err := txn.Conn(ctx, s.db).QueryRowContext(ctx, `SELECT guide_seen FROM characters WHERE id = $1`, characterID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("character: reading the guide's pages: %w", err)
	}
	return uint64(v), nil
}

// MarkGuideSeen implements GuideStore.
func (s *SQLStore) MarkGuideSeen(ctx context.Context, characterID int64, bits uint64) error {
	defer s.rows.Writing(ctx, characterID)()
	return s.serviceUpdate(ctx, `UPDATE characters SET guide_seen = guide_seen | $1 WHERE id = $2`, int64(bits), characterID)
}
