package character

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// liveHP is the hit points of the characters being played, kept in memory and
// written behind (round 1258). OURS: every blow, potion step and regen tick
// was an UPDATE of its own, committed to disk, and at 6,500 hunting players
// they filled every connection of the pool (MEASURED).
//
// A loaded entry is the character's hit points; the row's hp column follows
// within LiveHPFlush. A server that dies loses that much of them and nothing
// else: they are no part of any transaction. As package rowcache, only for a
// process that alone writes these rows.
type liveHP struct {
	db *sql.DB

	mu    sync.Mutex
	chars map[int64]*hpEntry
	dirty map[int64]*hpEntry
	swept time.Time
	now   func() time.Time

	// flushing lets one flush run at a time, so an older value is never
	// written after a newer one.
	flushing sync.Mutex
}

type hpEntry struct {
	mu     sync.Mutex
	loaded bool
	gone   bool // no longer in chars: look the character up again
	hp     int
	gen    uint64 // counts the changes
	saved  uint64 // the gen the row holds
	missed int    // flushes that found no row to write
	at     time.Time
}

// LiveHPFlush is how often changed hit points are written.
const LiveHPFlush = 2 * time.Second

// liveHPIdle is how long an entry nobody asks for is kept.
const liveHPIdle = time.Minute

// liveHPBatch is the most rows one statement writes.
const liveHPBatch = 500

// liveHPMisses is how many flushes may find a character's row missing or
// held by another transaction before the entry is given up.
const liveHPMisses = 30

func newLiveHP(db *sql.DB) *liveHP {
	return &liveHP{db: db, chars: map[int64]*hpEntry{}, dirty: map[int64]*hpEntry{}, now: time.Now}
}

// with runs do on id's loaded entry, under its lock.
func (l *liveHP) with(ctx context.Context, id int64, do func(e *hpEntry)) error {
	for {
		l.mu.Lock()
		e := l.chars[id]
		if e == nil {
			e = &hpEntry{at: l.now()}
			l.chars[id] = e
		}
		l.mu.Unlock()
		e.mu.Lock()
		if e.gone {
			e.mu.Unlock()
			continue
		}
		if !e.loaded {
			err := l.db.QueryRowContext(ctx, `SELECT hp FROM characters WHERE id = $1`, id).Scan(&e.hp)
			if err != nil {
				l.dropLocked(id, e)
				e.mu.Unlock()
				if err == sql.ErrNoRows {
					return ErrNotFound
				}
				return fmt.Errorf("character: reading hp: %w", err)
			}
			e.loaded = true
		}
		e.at = l.now()
		before := e.hp
		do(e)
		if e.hp != before {
			e.gen++
			l.mu.Lock()
			l.dirty[id] = e
			l.mu.Unlock()
		}
		e.mu.Unlock()
		return nil
	}
}

// dropLocked forgets the entry. Caller holds e.mu, not l.mu.
func (l *liveHP) dropLocked(id int64, e *hpEntry) {
	e.gone = true
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.chars[id] == e {
		delete(l.chars, id)
	}
	if l.dirty[id] == e {
		delete(l.dirty, id)
	}
}

// over puts c's hit points as they are now over those its row was read with.
func (l *liveHP) over(c *Character) {
	if l == nil {
		return
	}
	l.mu.Lock()
	e := l.chars[c.ID]
	l.mu.Unlock()
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.loaded && !e.gone {
		c.HP = e.hp
	}
}

// forget writes id's hit points if they are owed and drops the entry, so the
// next use reads the row.
func (l *liveHP) forget(ctx context.Context, id int64) {
	if l == nil {
		return
	}
	l.flushing.Lock()
	defer l.flushing.Unlock()
	l.mu.Lock()
	e := l.chars[id]
	l.mu.Unlock()
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.gone {
		return
	}
	if e.loaded && e.gen != e.saved {
		if done, err := l.write(ctx, []int64{id}, []int64{int64(e.hp)}); err != nil || !done[id] {
			return // still owed; the next flush writes it
		}
	}
	l.dropLocked(id, e)
}

// flush writes every changed value. A row another transaction holds is left
// for the next flush: a flush of many rows must never wait for one, or it
// and a trade could each hold what the other waits for.
func (l *liveHP) flush(ctx context.Context) error {
	if l == nil {
		return nil
	}
	l.flushing.Lock()
	defer l.flushing.Unlock()
	type owed struct {
		e   *hpEntry
		gen uint64
	}
	l.mu.Lock()
	entries := make(map[int64]*hpEntry, len(l.dirty))
	for id, e := range l.dirty {
		entries[id] = e
	}
	l.mu.Unlock()
	batch := map[int64]owed{}
	var ids, hps []int64
	write := func() error {
		if len(ids) == 0 {
			return nil
		}
		done, err := l.write(ctx, ids, hps)
		if err != nil {
			return err
		}
		for id, o := range batch {
			o.e.mu.Lock()
			switch {
			case done[id]:
				o.e.saved, o.e.missed = o.gen, 0
				if o.e.gen == o.gen {
					l.mu.Lock()
					if l.dirty[id] == o.e {
						delete(l.dirty, id)
					}
					l.mu.Unlock()
				}
			default:
				if o.e.missed++; o.e.missed >= liveHPMisses && !o.e.gone {
					l.dropLocked(id, o.e)
				}
			}
			o.e.mu.Unlock()
		}
		clear(batch)
		ids, hps = ids[:0], hps[:0]
		return nil
	}
	for id, e := range entries {
		e.mu.Lock()
		if !e.gone && e.gen != e.saved {
			batch[id] = owed{e, e.gen}
			ids, hps = append(ids, id), append(hps, int64(e.hp))
		}
		e.mu.Unlock()
		if len(ids) == liveHPBatch {
			if err := write(); err != nil {
				return err
			}
		}
	}
	if err := write(); err != nil {
		return err
	}
	l.sweep()
	return nil
}

// write is one statement; it answers the characters it wrote.
func (l *liveHP) write(ctx context.Context, ids, hps []int64) (map[int64]bool, error) {
	rows, err := l.db.QueryContext(ctx, `
		WITH v AS (SELECT * FROM unnest($1::bigint[], $2::bigint[]) AS t(id, hp)),
		free AS (SELECT id FROM characters WHERE id = ANY($1::bigint[]) FOR NO KEY UPDATE SKIP LOCKED)
		UPDATE characters c SET hp = v.hp FROM v, free WHERE c.id = v.id AND c.id = free.id RETURNING c.id`, ids, hps)
	if err != nil {
		return nil, fmt.Errorf("character: writing hp: %w", err)
	}
	defer rows.Close()
	done := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("character: writing hp: %w", err)
		}
		done[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("character: writing hp: %w", err)
	}
	return done, nil
}

// sweep drops the written entries nobody has asked for in a while.
func (l *liveHP) sweep() {
	now := l.now()
	l.mu.Lock()
	if now.Sub(l.swept) < liveHPIdle/2 {
		l.mu.Unlock()
		return
	}
	l.swept = now
	entries := make(map[int64]*hpEntry, len(l.chars))
	for id, e := range l.chars {
		entries[id] = e
	}
	l.mu.Unlock()
	for id, e := range entries {
		e.mu.Lock()
		if !e.gone && e.gen == e.saved && now.Sub(e.at) >= liveHPIdle {
			l.dropLocked(id, e)
		}
		e.mu.Unlock()
	}
}

// setHP gives the character hp of its row as ctx sees it (a level just set
// in ctx's transaction included).
func (s *SQLStore) setHP(ctx context.Context, characterID int64, hp func(*Character) int) error {
	c, err := s.GetByID(ctx, characterID)
	if err != nil {
		return err
	}
	full := hp(c)
	return s.live.with(ctx, characterID, func(e *hpEntry) { e.hp = full })
}

// FlushHP writes the hit points still owed to the database: on a tick while
// the server runs, and once more when it stops.
func (s *SQLStore) FlushHP(ctx context.Context) error { return s.live.flush(ctx) }

// respawnHP is RespawnFraction of a maximum, never 0.
func respawnHP(maxHP int) int { return max(1, int(float64(maxHP)*RespawnFraction)) }
