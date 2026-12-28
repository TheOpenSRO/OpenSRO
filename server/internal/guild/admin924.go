package guild

// Round 924 (OURS): the control API's guild changes an operator makes -- a
// rename, the level and GP set outright, and a union's leading guild moved
// -- which no player request makes. MemStore and SQLStore implement
// AdminStore; the SQL methods join the context's transaction (txn.Conn), so
// a change and its request's ledger key commit together.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// AdminStore is the operator's guild changes.
type AdminStore interface {
	// RenameGuild gives guildID name: ErrInvalidNameLength outside ValidName,
	// ErrNameTaken when another guild has it (any case), ErrGuildNotFound.
	// The caller checks the name filter.
	RenameGuild(ctx context.Context, guildID int64, name string) (*Guild, error)
	// SetLevelGP writes guildID's level (FoundingLevel..MaxLevel) and GP.
	SetLevelGP(ctx context.Context, guildID int64, level int, gp int64) (*Guild, error)
	// SetGuildNotice is ManageStore.SetNotice joining the context's
	// transaction.
	SetGuildNotice(ctx context.Context, guildID int64, title, body string) (*Guild, error)
	// SetUnionLeader moves guildID into unionID's slot 0 -- the leading
	// guild's (Union.LeaderGuildID) -- and the guild that held it into
	// guildID's slot. ErrNoSuchUnion, ErrNotInThatUnion.
	SetUnionLeader(ctx context.Context, unionID, guildID int64) (*Union, error)
}

// ErrNotInThatUnion is a guild that is not in the union named.
var ErrNotInThatUnion = errors.New("guild: the guild is not in that union")

// ErrBadLevel is a level outside FoundingLevel..MaxLevel.
var ErrBadLevel = errors.New("guild: the level must be 1 to 5")

// RenameGuild implements AdminStore.
func (m *MemStore) RenameGuild(ctx context.Context, guildID int64, name string) (*Guild, error) {
	if !ValidName(name) {
		return nil, ErrInvalidNameLength
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.byID[guildID]
	if g == nil {
		return nil, ErrGuildNotFound
	}
	key := strings.ToLower(name)
	if id, taken := m.names[key]; taken && id != guildID {
		return nil, ErrNameTaken
	}
	old := g.Name
	delete(m.names, strings.ToLower(old))
	m.names[key] = guildID
	g.Name = name
	txn.OnRollback(ctx, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.names, key)
		m.names[strings.ToLower(old)] = guildID
		g.Name = old
	})
	return m.copy(g), nil
}

// SetLevelGP implements AdminStore.
func (m *MemStore) SetLevelGP(ctx context.Context, guildID int64, level int, gp int64) (*Guild, error) {
	if level < FoundingLevel || level > MaxLevel {
		return nil, ErrBadLevel
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.byID[guildID]
	if g == nil {
		return nil, ErrGuildNotFound
	}
	wasLevel, wasGP := g.Level, g.GatheredSP
	g.Level, g.GatheredSP = level, gp
	txn.OnRollback(ctx, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		g.Level, g.GatheredSP = wasLevel, wasGP
	})
	return m.copy(g), nil
}

// SetUnionLeader implements AdminStore.
func (m *MemStore) SetUnionLeader(_ context.Context, unionID, guildID int64) (*Union, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.unions[unionID]
	if u == nil {
		return nil, ErrNoSuchUnion
	}
	if !swapLeader(u, guildID) {
		return nil, ErrNotInThatUnion
	}
	return copyUnion(u), nil
}

// swapLeader moves guildID into slot 0 and slot 0's guild into guildID's
// slot; false when guildID is in no slot.
func swapLeader(u *Union, guildID int64) bool {
	for i, id := range u.Slots {
		if id == guildID {
			u.Slots[0], u.Slots[i] = u.Slots[i], u.Slots[0]
			return true
		}
	}
	return false
}

// RenameGuild implements AdminStore.
func (s *SQLStore) RenameGuild(ctx context.Context, guildID int64, name string) (*Guild, error) {
	if !ValidName(name) {
		return nil, ErrInvalidNameLength
	}
	q := txn.Conn(ctx, s.db)
	var other int64
	err := q.QueryRowContext(ctx, `SELECT id FROM guilds WHERE LOWER(name) = LOWER($1) AND id <> $2`, name, guildID).Scan(&other)
	if err == nil {
		return nil, ErrNameTaken
	}
	res, err := q.ExecContext(ctx, `UPDATE guilds SET name = $1 WHERE id = $2`, name, guildID)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrNameTaken
		}
		return nil, fmt.Errorf("guild: renaming: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrGuildNotFound
	}
	return getGuild(ctx, q, guildID)
}

// SetLevelGP implements AdminStore.
func (s *SQLStore) SetLevelGP(ctx context.Context, guildID int64, level int, gp int64) (*Guild, error) {
	if level < FoundingLevel || level > MaxLevel {
		return nil, ErrBadLevel
	}
	q := txn.Conn(ctx, s.db)
	res, err := q.ExecContext(ctx, `UPDATE guilds SET lvl = $1, gathered_sp = $2 WHERE id = $3`, level, gp, guildID)
	if err != nil {
		return nil, fmt.Errorf("guild: setting level and GP: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrGuildNotFound
	}
	return getGuild(ctx, q, guildID)
}

// SetGuildNotice implements AdminStore.
func (s *SQLStore) SetGuildNotice(ctx context.Context, guildID int64, title, body string) (*Guild, error) {
	q := txn.Conn(ctx, s.db)
	res, err := q.ExecContext(ctx, `UPDATE guilds SET notice_title = $1, notice_body = $2 WHERE id = $3`, title, body, guildID)
	if err != nil {
		return nil, fmt.Errorf("guild: setting notice: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrGuildNotFound
	}
	return getGuild(ctx, q, guildID)
}

// SetGuildNotice implements AdminStore.
func (m *MemStore) SetGuildNotice(ctx context.Context, guildID int64, title, body string) (*Guild, error) {
	return m.SetNotice(ctx, guildID, title, body)
}

// SetUnionLeader implements AdminStore: the two rows swap slots through a
// free one (the (union_id, slot) pair is unique).
func (s *SQLStore) SetUnionLeader(ctx context.Context, unionID, guildID int64) (*Union, error) {
	defer s.changing(ctx)()
	var out *Union
	err := txn.Runner{DB: s.db}.Run(ctx, func(ctx context.Context) error {
		q := txn.Conn(ctx, s.db)
		var one int
		if err := q.QueryRowContext(ctx, `SELECT 1 FROM guild_unions WHERE id = $1 FOR UPDATE`, unionID).Scan(&one); err != nil {
			return ErrNoSuchUnion
		}
		u, err := readUnion(ctx, q, unionID)
		if err != nil {
			return err
		}
		if u == nil {
			return ErrNoSuchUnion
		}
		at := -1
		for i, id := range u.Slots {
			if id == guildID {
				at = i
			}
		}
		if at < 0 {
			return ErrNotInThatUnion
		}
		if at > 0 {
			old := u.Slots[0]
			for _, st := range []struct {
				slot int
				id   int64
			}{{-1, old}, {0, guildID}, {at, old}} {
				if _, err := q.ExecContext(ctx, `UPDATE guild_union_members SET slot = $1 WHERE union_id = $2 AND guild_id = $3`,
					st.slot, unionID, st.id); err != nil {
					return fmt.Errorf("guild: moving the union's leading guild: %w", err)
				}
			}
			swapLeader(u, guildID)
		}
		out = u
		return nil
	})
	return out, err
}
