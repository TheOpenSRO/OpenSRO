package friend

import (
	"context"
	"fmt"
)

// letterSchema adds the mailboxes and the whisper block lists (round 895):
// two new tables, nothing existing changed. `letters` is retail's `_Memo`
// (gs:DB_Bind__Memo 0x84fdb0: ID64, FromCharName, Message, Date, Status,
// RefObjID, and the owner); `blocked_whisperers` is `_BlockedWhisperers`
// (OwnerID, TargetName; gs:DB_Bind__BlockedWhisperers 0x85ccd0), with a
// sequence for the order the names were added.
const letterSchema = `
CREATE TABLE IF NOT EXISTS letters (
	id                BIGSERIAL PRIMARY KEY,
	owner_id          BIGINT NOT NULL,
	sender_name       TEXT NOT NULL,
	sender_ref_obj_id BIGINT NOT NULL DEFAULT 0,
	body              TEXT NOT NULL,
	sent_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
	status            SMALLINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS letters_owner_id ON letters(owner_id, id);

CREATE TABLE IF NOT EXISTS blocked_whisperers (
	seq         BIGSERIAL PRIMARY KEY,
	owner_id    BIGINT NOT NULL,
	target_name TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS blocked_whisperers_owner_name ON blocked_whisperers(owner_id, lower(target_name));
`

// AddLetter implements LetterStore: the count and the insert under the
// owner's lock, so two senders cannot both fill the twentieth place.
func (s *SQLStore) AddLetter(ctx context.Context, ownerID int64, l Letter) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("friend: beginning letter transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, letterLockKey(ownerID)); err != nil {
		return 0, fmt.Errorf("friend: locking the box: %w", err)
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM letters WHERE owner_id = $1`, ownerID).Scan(&n); err != nil {
		return 0, fmt.Errorf("friend: counting letters: %w", err)
	}
	if n >= MaxLetters {
		return 0, ErrBoxFull
	}
	status := 0
	if l.Read {
		status = 1
	}
	var id int64
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO letters (owner_id, sender_name, sender_ref_obj_id, body, sent_at, status)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		ownerID, l.Sender, int64(l.SenderRefObjID), l.Text, l.Sent, status).Scan(&id); err != nil {
		return 0, fmt.Errorf("friend: inserting letter: %w", err)
	}
	return id, tx.Commit()
}

// Letters implements LetterStore.
func (s *SQLStore) Letters(ctx context.Context, ownerID int64) ([]Letter, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, sender_name, sender_ref_obj_id, body, sent_at, status FROM letters
		 WHERE owner_id = $1 ORDER BY id LIMIT $2`, ownerID, MaxLetters)
	if err != nil {
		return nil, fmt.Errorf("friend: listing letters: %w", err)
	}
	defer rows.Close()
	var out []Letter
	for rows.Next() {
		var l Letter
		var ref int64
		var status int
		if err := rows.Scan(&l.ID, &l.Sender, &ref, &l.Text, &l.Sent, &status); err != nil {
			return nil, fmt.Errorf("friend: scanning letter: %w", err)
		}
		l.SenderRefObjID = uint32(ref)
		l.Read = status != 0
		out = append(out, l)
	}
	return out, rows.Err()
}

// MarkRead implements LetterStore.
func (s *SQLStore) MarkRead(ctx context.Context, ownerID, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE letters SET status = 1 WHERE owner_id = $1 AND id = $2`, ownerID, id)
	return affectedOne(res, err, ErrNoLetter, "marking letter read")
}

// DeleteLetter implements LetterStore.
func (s *SQLStore) DeleteLetter(ctx context.Context, ownerID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM letters WHERE owner_id = $1 AND id = $2`, ownerID, id)
	return affectedOne(res, err, ErrNoLetter, "deleting letter")
}

// Blocked implements BlockStore.
func (s *SQLStore) Blocked(ctx context.Context, ownerID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT target_name FROM blocked_whisperers WHERE owner_id = $1 ORDER BY seq`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("friend: listing blocked names: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("friend: scanning blocked name: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Block implements BlockStore.
func (s *SQLStore) Block(ctx context.Context, ownerID int64, name string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("friend: beginning block transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, blockLockKey(ownerID)); err != nil {
		return fmt.Errorf("friend: locking the block list: %w", err)
	}
	var already bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM blocked_whisperers WHERE owner_id = $1 AND lower(target_name) = lower($2))`,
		ownerID, name).Scan(&already); err != nil {
		return fmt.Errorf("friend: checking the block list: %w", err)
	}
	if already {
		return ErrAlreadyBlocked
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM blocked_whisperers WHERE owner_id = $1`, ownerID).Scan(&n); err != nil {
		return fmt.Errorf("friend: counting blocked names: %w", err)
	}
	if n >= MaxBlocked {
		return ErrBlockListFull
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO blocked_whisperers (owner_id, target_name) VALUES ($1, $2)`, ownerID, name); err != nil {
		return fmt.Errorf("friend: blocking: %w", err)
	}
	return tx.Commit()
}

// Unblock implements BlockStore.
func (s *SQLStore) Unblock(ctx context.Context, ownerID int64, name string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM blocked_whisperers WHERE owner_id = $1 AND lower(target_name) = lower($2)`, ownerID, name)
	return affectedOne(res, err, ErrNotBlocked, "unblocking")
}

type rowsAffected interface{ RowsAffected() (int64, error) }

func affectedOne(res rowsAffected, err error, none error, what string) error {
	if err != nil {
		return fmt.Errorf("friend: %s: %w", what, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("friend: %s: %w", what, err)
	}
	if n == 0 {
		return none
	}
	return nil
}

// letterLockKey and blockLockKey are a character's advisory locks for its box
// and its block list, in their own key spaces ("lttr", "blck").
func letterLockKey(ownerID int64) int64 { return 0x6c747472<<32 | (ownerID & 0xffffffff) }
func blockLockKey(ownerID int64) int64  { return 0x626c636b<<32 | (ownerID & 0xffffffff) }
