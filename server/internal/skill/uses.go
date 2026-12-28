package skill

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// pendingUses is the last uses of skills not written yet (round 1258). OURS:
// every cast was an UPDATE of its own, committed to disk; now a batch goes
// out every UsesFlush, and a server that dies forgets the cooldowns begun
// since. Only for a process that alone writes these rows (CacheRows).
type pendingUses struct {
	db *sql.DB
	mu sync.Mutex
	m  map[int64]map[int64]time.Time // character -> skill -> last use
	// flushing lets one flush run at a time, so an older use is never
	// written after a newer one.
	flushing sync.Mutex
}

// UsesFlush is how often the last uses are written.
const UsesFlush = 2 * time.Second

// usesBatch is the most rows one statement writes.
const usesBatch = 500

func (p *pendingUses) add(characterID, skillID int64, at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m[characterID] == nil {
		p.m[characterID] = map[int64]time.Time{}
	}
	p.m[characterID][skillID] = at
}

// of is a copy of the character's uses not written yet.
func (p *pendingUses) of(characterID int64) map[int64]time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[int64]time.Time, len(p.m[characterID]))
	for id, at := range p.m[characterID] {
		out[id] = at
	}
	return out
}

// flush writes them. A use leaves the list once its statement is done, so a
// read beside the flush finds it in one place or the other. A skill the
// character no longer has takes its use with it.
func (p *pendingUses) flush(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.flushing.Lock()
	defer p.flushing.Unlock()
	var chars, skills, ats []int64
	p.mu.Lock()
	for c, uses := range p.m {
		for s, at := range uses {
			chars, skills, ats = append(chars, c), append(skills, s), append(ats, at.UnixMicro())
		}
	}
	p.mu.Unlock()
	for len(chars) > 0 {
		n := min(usesBatch, len(chars))
		// Only casts write these rows, and only one flush runs, so the rows
		// of a batch wait for nobody who waits for them.
		if _, err := p.db.ExecContext(ctx, `
			UPDATE character_skills k SET last_used_at = 'epoch'::timestamptz + v.at * interval '1 microsecond'
			FROM unnest($1::bigint[], $2::bigint[], $3::bigint[]) AS v(character_id, skill_id, at)
			WHERE k.character_id = v.character_id AND k.skill_id = v.skill_id`, chars[:n], skills[:n], ats[:n]); err != nil {
			return fmt.Errorf("skill: writing last uses: %w", err)
		}
		p.mu.Lock()
		for i := range n {
			uses := p.m[chars[i]]
			if at, ok := uses[skills[i]]; ok && at.UnixMicro() == ats[i] {
				if delete(uses, skills[i]); len(uses) == 0 {
					delete(p.m, chars[i])
				}
			}
		}
		p.mu.Unlock()
		chars, skills, ats = chars[n:], skills[n:], ats[n:]
	}
	return nil
}

// FlushUses writes the last uses still owed to the database: on a tick while
// the server runs, and once more when it stops.
func (s *SQLStore) FlushUses(ctx context.Context) error { return s.kept.uses.flush(ctx) }
