package character

// Round 950: a renamed character's old name is retired for good.
//
// READ, the shard database's `_RenameCharNameByID` (the procedure the
// character select's rename runs; `_RenameCharName` resolves a name to the id
// and calls it): in one transaction it refuses a name `_CharNameList` already
// holds (-3), sets `_Char.CharName16`, then "update and insert new name to
// char name lookup table (previous name will be frozen permanently)":
// `UPDATE _CharNameList SET CharID = 0 WHERE CharID = @charid` and an insert
// of the new name. `_IsExistingCharName`, creation's test (round 692), looks
// in `_CharNameList`, so no character can be made or renamed to a name that
// was given up -- the renamed character's own old name included.
//
// OpenSRO keeps those names in character_retired_names (OURS: the table; the
// character id is kept for the operator, where the original zeroes it). The
// characters table's unique index stays the test among the living names;
// NameTaken, CreateCharacter and Rename add the retired ones, under the
// name's advisory lock (nameLock), so a create cannot slip a retired name in
// beside the rename that retires it.

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// RetiredNameSchema is the retired names' table (round 950). A character
// deleted for good leaves its retired names retired (character_id NULL):
// `_DeleteCharPermanently` does not touch `_CharNameList` (READ).
const RetiredNameSchema = `
CREATE TABLE IF NOT EXISTS character_retired_names (
	name         TEXT NOT NULL,
	character_id BIGINT REFERENCES characters(id) ON DELETE SET NULL,
	retired_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS character_retired_names_lower ON character_retired_names (LOWER(name));
CREATE INDEX IF NOT EXISTS character_retired_names_character ON character_retired_names (character_id);
`

// nameLockClass is the high key of a name's advisory lock ("name"), so it
// cannot meet another package's two-key lock.
const nameLockClass = 0x6e616d65

// lockNames takes the transaction-scoped advisory lock of each name (case
// ignored), in one order so two renames cannot deadlock on them.
func lockNames(ctx context.Context, q txn.Querier, names ...string) error {
	keys := make([]string, 0, len(names))
	for _, n := range names {
		keys = append(keys, strings.ToLower(n))
	}
	sort.Strings(keys)
	for i, k := range keys {
		if i > 0 && keys[i-1] == k {
			continue
		}
		if _, err := q.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2))`, nameLockClass, k); err != nil {
			return fmt.Errorf("character: locking the name: %w", err)
		}
	}
	return nil
}

// nameRetired reports whether name (case ignored) was given up by a rename.
func nameRetired(ctx context.Context, q txn.Querier, name string) (bool, error) {
	var retired bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM character_retired_names WHERE LOWER(name) = LOWER($1))`,
		name).Scan(&retired); err != nil {
		return false, fmt.Errorf("character: checking the retired names: %w", err)
	}
	return retired, nil
}

// RetiredNames lists the names characterID gave up, oldest first.
func (s *SQLStore) RetiredNames(ctx context.Context, characterID int64) ([]string, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx,
		`SELECT name FROM character_retired_names WHERE character_id = $1 ORDER BY retired_at, name`, characterID)
	if err != nil {
		return nil, fmt.Errorf("character: listing retired names: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
