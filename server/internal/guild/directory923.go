package guild

// Round 923 (OURS): the guild and union directory the control API's read
// routes list (internal/control, GET /v1/guilds and /v1/unions;
// docs/CONTROL_API.md). Reads only: nothing here writes or locks a row.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Summary is one guild as a list shows it.
type Summary struct {
	ID         int64
	Name       string
	Level      int
	GatheredSP int64
	Members    int
	LeaderID   int64
	// LeaderName is the master's name as the roster keeps it, "" when the
	// master is not on it.
	LeaderName string
	// UnionID is the guild's union, 0 for none.
	UnionID int64
}

// Ref names a guild.
type Ref struct {
	ID   int64
	Name string
}

// Directory lists the guilds and the unions. MemStore and SQLStore
// implement it.
type Directory interface {
	// SearchGuilds lists the guilds whose name contains q, compared without
	// case ("" matches every guild): the names that start with q first, then
	// by name. total is every match, before limit and offset.
	SearchGuilds(ctx context.Context, q string, limit, offset int) (rows []Summary, total int, err error)
	// GuildsOf is the guild of each character in ids that has one.
	GuildsOf(ctx context.Context, ids []int64) (map[int64]Ref, error)
	// Unions lists every union, by id.
	Unions(ctx context.Context) ([]*Union, error)
	// UnionByID is one union, ErrUnionNotFound when there is none with id.
	UnionByID(ctx context.Context, id int64) (*Union, error)
}

// ErrUnionNotFound is UnionByID's answer for an id no union has.
var ErrUnionNotFound = errors.New("guild: no such union")

func (m *MemStore) summaryLocked(g *Guild) Summary {
	s := Summary{ID: g.ID, Name: g.Name, Level: g.Level, GatheredSP: g.GatheredSP, Members: len(g.Members),
		LeaderID: g.LeaderID, UnionID: m.unionOf[g.ID]}
	for _, mem := range g.Members {
		if mem.CharacterID == g.LeaderID {
			s.LeaderName = mem.Name
		}
	}
	return s
}

// SearchGuilds implements Directory.
func (m *MemStore) SearchGuilds(_ context.Context, q string, limit, offset int) ([]Summary, int, error) {
	q = strings.ToLower(q)
	m.mu.RLock()
	var all []Summary
	for _, g := range m.byID {
		if strings.Contains(strings.ToLower(g.Name), q) {
			all = append(all, m.summaryLocked(g))
		}
	}
	m.mu.RUnlock()
	sort.Slice(all, func(i, j int) bool {
		pi, pj := strings.HasPrefix(strings.ToLower(all[i].Name), q), strings.HasPrefix(strings.ToLower(all[j].Name), q)
		if pi != pj {
			return pi
		}
		if li, lj := strings.ToLower(all[i].Name), strings.ToLower(all[j].Name); li != lj {
			return li < lj
		}
		return all[i].ID < all[j].ID
	})
	total := len(all)
	if offset >= total {
		return nil, total, nil
	}
	all = all[offset:]
	if len(all) > limit {
		all = all[:limit]
	}
	return all, total, nil
}

// GuildsOf implements Directory.
func (m *MemStore) GuildsOf(_ context.Context, ids []int64) (map[int64]Ref, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[int64]Ref{}
	for _, id := range ids {
		if gid, ok := m.ofChar[id]; ok {
			if g := m.byID[gid]; g != nil {
				out[id] = Ref{ID: g.ID, Name: g.Name}
			}
		}
	}
	return out, nil
}

// Unions implements Directory.
func (m *MemStore) Unions(_ context.Context) ([]*Union, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Union, 0, len(m.unions))
	for _, u := range m.unions {
		out = append(out, copyUnion(u))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// UnionByID implements Directory.
func (m *MemStore) UnionByID(_ context.Context, id int64) (*Union, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.unions[id]
	if !ok {
		return nil, ErrUnionNotFound
	}
	return copyUnion(u), nil
}

// guildSearchWhere is the SQL store's match: $1 is the text.
const guildSearchWhere = ` FROM guilds g WHERE strpos(lower(g.name), lower($1)) > 0`

// SearchGuilds implements Directory.
func (s *SQLStore) SearchGuilds(ctx context.Context, q string, limit, offset int) ([]Summary, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*)`+guildSearchWhere, q).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("guild: counting a search: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT g.id, g.name, g.lvl, g.gathered_sp, g.leader_id,
		(SELECT count(*) FROM guild_members m WHERE m.guild_id = g.id),
		COALESCE((SELECT m.character_name FROM guild_members m WHERE m.guild_id = g.id AND m.character_id = g.leader_id), ''),
		COALESCE((SELECT u.union_id FROM guild_union_members u WHERE u.guild_id = g.id), 0)`+guildSearchWhere+`
		ORDER BY (strpos(lower(g.name), lower($1)) = 1) DESC, lower(g.name), g.id LIMIT $2 OFFSET $3`, q, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("guild: searching: %w", err)
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var r Summary
		if err := rows.Scan(&r.ID, &r.Name, &r.Level, &r.GatheredSP, &r.LeaderID, &r.Members, &r.LeaderName, &r.UnionID); err != nil {
			return nil, 0, fmt.Errorf("guild: reading a search row: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("guild: searching: %w", err)
	}
	return out, total, nil
}

// GuildsOf implements Directory.
func (s *SQLStore) GuildsOf(ctx context.Context, ids []int64) (map[int64]Ref, error) {
	out := map[int64]Ref{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.character_id, g.id, g.name FROM guild_members m JOIN guilds g ON g.id = m.guild_id
		WHERE m.character_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("guild: reading the characters' guilds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int64
		var r Ref
		if err := rows.Scan(&cid, &r.ID, &r.Name); err != nil {
			return nil, fmt.Errorf("guild: reading a character's guild: %w", err)
		}
		out[cid] = r
	}
	return out, rows.Err()
}

// Unions implements Directory.
func (s *SQLStore) Unions(ctx context.Context) ([]*Union, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM guild_unions ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("guild: listing the unions: %w", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("guild: reading a union id: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("guild: listing the unions: %w", err)
	}
	out := make([]*Union, 0, len(ids))
	for _, id := range ids {
		u, err := readUnion(ctx, s.db, id)
		if err != nil {
			return nil, err
		}
		if u != nil {
			out = append(out, u)
		}
	}
	return out, nil
}

// UnionByID implements Directory.
func (s *SQLStore) UnionByID(ctx context.Context, id int64) (*Union, error) {
	u, err := readUnion(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrUnionNotFound
	}
	return u, nil
}
