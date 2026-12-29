package character

// Round 923 (OURS): the control API's character search (internal/control,
// GET /v1/characters; docs/CONTROL_API.md): the characters, online or not,
// whose name or account name holds a text, compared without case. A read:
// it writes nothing and holds no lock but the store's own for the query.

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// SearchRow is one character a search found.
type SearchRow struct {
	ID        int64
	AccountID int64
	// Account is the account's login name, "" when the store does not know
	// it.
	Account string
	Name    string
	Level   int
	Gender  string
	// DeletedAt is when the character was deleted, zero when it is not
	// pending deletion (Character.DeletedAt).
	DeletedAt time.Time
}

// Searcher finds characters by a part of their name or their account's.
// Both MemStore and SQLStore implement it.
type Searcher interface {
	// Search lists the characters whose name or account name contains q,
	// compared without case ("" matches every character): the names that
	// start with q first, then by name. total is every match, before limit
	// and offset.
	Search(ctx context.Context, q string, limit, offset int) (rows []SearchRow, total int, err error)
}

// SetAccountNames gives the MemStore its accounts' login names (the SQL
// store reads the accounts table): Search matches and shows them.
func (m *MemStore) SetAccountNames(names func(accountID int64) string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accountNames = names
}

// Search implements Searcher.
func (m *MemStore) Search(_ context.Context, q string, limit, offset int) ([]SearchRow, int, error) {
	q = strings.ToLower(q)
	m.mu.RLock()
	names := m.accountNames
	var all []SearchRow
	for _, c := range m.byID {
		r := SearchRow{ID: c.ID, AccountID: c.AccountID, Name: c.Name, Level: c.Level, Gender: c.Gender, DeletedAt: c.DeletedAt}
		if names != nil {
			r.Account = names(c.AccountID)
		}
		if strings.Contains(strings.ToLower(r.Name), q) || (r.Account != "" && strings.Contains(strings.ToLower(r.Account), q)) {
			all = append(all, r)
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

// searchWhere is the SQL store's match: $1 is the text. The accounts table
// is on the same database as the characters (cmd/server opens both stores on
// one pool); a character whose account row is gone still matches by name.
const searchWhere = `FROM characters c LEFT JOIN accounts a ON a.id = c.account_id
 WHERE c.purged_at IS NULL AND (strpos(lower(c.name), lower($1)) > 0 OR strpos(lower(COALESCE(a.username, '')), lower($1)) > 0)`

// Search implements Searcher.
func (s *SQLStore) Search(ctx context.Context, q string, limit, offset int) ([]SearchRow, int, error) {
	db := txn.Conn(ctx, s.db)
	var total int
	if err := db.QueryRowContext(ctx, `SELECT count(*) `+searchWhere, q).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("character: counting a search: %w", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT c.id, c.account_id, COALESCE(a.username, ''), c.name, c.level, c.gender, c.deleted_at `+
		searchWhere+` ORDER BY (strpos(lower(c.name), lower($1)) = 1) DESC, lower(c.name), c.id LIMIT $2 OFFSET $3`, q, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("character: searching: %w", err)
	}
	defer rows.Close()
	var out []SearchRow
	for rows.Next() {
		var r SearchRow
		var deleted sql.NullTime
		if err := rows.Scan(&r.ID, &r.AccountID, &r.Account, &r.Name, &r.Level, &r.Gender, &deleted); err != nil {
			return nil, 0, fmt.Errorf("character: reading a search row: %w", err)
		}
		if deleted.Valid {
			r.DeletedAt = deleted.Time
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("character: searching: %w", err)
	}
	return out, total, nil
}
