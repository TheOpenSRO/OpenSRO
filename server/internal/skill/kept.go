package skill

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/rowcache"
)

// kept is what the store keeps of its characters between reads (round 1250,
// as round 1245's character rows and worn sets): every cast asks whether the
// skill is known, when it was last used and how far its mastery is. The nil
// caches of a store without CacheRows keep nothing.
//
// The maps kept are never changed once kept, so readers share them; what
// leaves the package is a copy.
type kept struct {
	known     *rowcache.Cache[map[int64]time.Time] // each known skill's last use, zero: never
	masteries *rowcache.Cache[map[int64]int]
	points    *rowcache.Cache[int]
	uses      *pendingUses // the last uses not in the rows yet; nil with known
}

// CacheRows makes the store keep its characters' rows. Only for a process
// that alone writes them (package rowcache). Called before the store is used.
func (s *SQLStore) CacheRows() {
	s.kept = kept{
		known:     rowcache.New(func(m map[int64]time.Time) map[int64]time.Time { return m }),
		masteries: rowcache.New(func(m map[int64]int) map[int64]int { return m }),
		points:    rowcache.New(func(n int) int { return n }),
		uses:      &pendingUses{db: s.db, m: map[int64]map[int64]time.Time{}},
	}
}

// ForgetRow drops what is kept of a character.
func (s *SQLStore) ForgetRow(characterID int64) {
	s.kept.known.Forget(characterID)
	s.kept.masteries.Forget(characterID)
	s.kept.points.Forget(characterID)
}

// knownUses is every skill a character knows with its last use; ok false on
// a store that keeps nothing, whose callers ask for the one row they need.
// The map is not the caller's to change.
func (s *SQLStore) knownUses(ctx context.Context, characterID int64) (uses map[int64]time.Time, ok bool, err error) {
	if s.kept.known == nil {
		return nil, false, nil
	}
	uses, ticket, hit := s.kept.known.Get(ctx, characterID)
	if hit {
		return uses, true, nil
	}
	// Copied before the read: a use written meanwhile is in one of the two.
	pending := s.kept.uses.of(characterID)
	rows, err := s.db.QueryContext(ctx,
		`SELECT skill_id, last_used_at FROM character_skills WHERE character_id = $1`, characterID)
	if err != nil {
		return nil, false, fmt.Errorf("skill: reading known skills: %w", err)
	}
	defer rows.Close()
	uses = map[int64]time.Time{}
	for rows.Next() {
		var id int64
		var used sql.NullTime
		if err := rows.Scan(&id, &used); err != nil {
			return nil, false, fmt.Errorf("skill: scanning known skill: %w", err)
		}
		uses[id] = used.Time
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("skill: reading known skills: %w", err)
	}
	for id, at := range pending {
		if _, known := uses[id]; known {
			uses[id] = at
		}
	}
	s.kept.known.Put(ticket, uses) // nothing without a ticket: a write is under way
	return uses, true, nil
}

// withUse is uses with skillID last used at usedAt, as the database keeps it
// (microseconds).
func withUse(uses map[int64]time.Time, skillID int64, usedAt time.Time) map[int64]time.Time {
	uses = maps.Clone(uses)
	uses[skillID] = time.UnixMicro(usedAt.UnixMicro())
	return uses
}

func sortedSkills(uses map[int64]time.Time) []int64 {
	return slices.Sorted(maps.Keys(uses))
}
