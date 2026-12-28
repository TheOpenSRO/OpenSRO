package guild

import (
	"context"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/rowcache"
)

// kept is who is in which guild and which guilds are allied, between reads
// (round 1252, as round 1245's character rows). A fortress war asks both of
// every fighter at every step, and they change when somebody joins or leaves.
// Each cache has one row, allRows: a guild's end takes all its members and
// its place in a union with it, so any such write drops the whole of both.
// The nil caches of a store without CacheRows keep nothing.
type kept struct {
	members *rowcache.Cache[map[int64]int64]  // guild id by character id
	unions  *rowcache.Cache[map[int64]*Union] // union by guild id
}

const allRows = 0

// CacheRows makes the store keep memberships and unions. Only for a process
// that alone writes them (package rowcache). Called before the store is used.
func (s *SQLStore) CacheRows() {
	s.kept = kept{
		members: rowcache.New(func(m map[int64]int64) map[int64]int64 { return m }),
		unions:  rowcache.New(func(m map[int64]*Union) map[int64]*Union { return m }),
	}
}

// changing is called by every write of guild_members' rows' guild, of a union
// or that deletes a guild, before it, and its answer after it.
func (s *SQLStore) changing(ctx context.Context) (done func()) {
	members, unions := s.kept.members.Writing(ctx, allRows), s.kept.unions.Writing(ctx, allRows)
	return func() { members(); unions() }
}

// guildIDs is every member's guild; ok false on a store that keeps nothing
// and while a write is under way. The map is not the caller's to change.
func (s *SQLStore) guildIDs(ctx context.Context) (ids map[int64]int64, ok bool, err error) {
	ids, ticket, hit := s.kept.members.Get(ctx, allRows)
	if hit || ticket == nil {
		return ids, hit, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT character_id, guild_id FROM guild_members`)
	if err != nil {
		return nil, false, fmt.Errorf("guild: reading memberships: %w", err)
	}
	defer rows.Close()
	ids = map[int64]int64{}
	for rows.Next() {
		var character, guild int64
		if err := rows.Scan(&character, &guild); err != nil {
			return nil, false, fmt.Errorf("guild: reading a membership: %w", err)
		}
		ids[character] = guild
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("guild: reading memberships: %w", err)
	}
	s.kept.members.Put(ticket, ids)
	return ids, true, nil
}

// unionsByGuild is every allied guild's union, as guildIDs.
func (s *SQLStore) unionsByGuild(ctx context.Context) (unions map[int64]*Union, ok bool, err error) {
	unions, ticket, hit := s.kept.unions.Get(ctx, allRows)
	if hit || ticket == nil {
		return unions, hit, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.crest_rev, m.guild_id, m.slot FROM guild_unions u JOIN guild_union_members m ON m.union_id = u.id`)
	if err != nil {
		return nil, false, fmt.Errorf("guild: reading the unions: %w", err)
	}
	defer rows.Close()
	unions = map[int64]*Union{}
	byID := map[int64]*Union{}
	for rows.Next() {
		var id, crest, guild int64
		var slot int
		if err := rows.Scan(&id, &crest, &guild, &slot); err != nil {
			return nil, false, fmt.Errorf("guild: reading a union guild: %w", err)
		}
		u := byID[id]
		if u == nil {
			u = &Union{ID: id, CrestRev: uint32(crest)}
			byID[id] = u
		}
		if slot >= 0 && slot < MaxAllianceGuilds {
			u.Slots[slot] = guild
		}
		unions[guild] = u
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("guild: reading the unions: %w", err)
	}
	s.kept.unions.Put(ticket, unions)
	return unions, true, nil
}
