package device

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Ban is one device ban: a login from the device is refused while it holds.
// Only what the ban needs is kept: the id, the reason the player is shown,
// who set it, the character it was taken from (so a GM can lift it by that
// name), and when.
type Ban struct {
	Serial    int64
	ID        ID
	Reason    string
	Executor  string
	Character string
	BeginAt   time.Time
	// EndAt is when it ends; zero is never.
	EndAt time.Time
}

// Infinite reports a ban with no end.
func (b Ban) Infinite() bool { return b.EndAt.IsZero() }

// ActiveAt reports whether the ban holds at t: begun, not ended.
func (b Ban) ActiveAt(t time.Time) bool {
	return !t.Before(b.BeginAt) && (b.Infinite() || t.Before(b.EndAt))
}

// Store keeps the device bans.
type Store interface {
	// AddBan stores b and returns it with its serial.
	AddBan(ctx context.Context, b Ban) (Ban, error)
	// ActiveBan is the newest ban on id that holds at now.
	ActiveBan(ctx context.Context, id ID, now time.Time) (Ban, bool, error)
	// ActiveBans are every ban that holds at now, newest first.
	ActiveBans(ctx context.Context, now time.Time) ([]Ban, error)
	// EndBans ends id's bans that hold at now (their end becomes now) and
	// says how many there were.
	EndBans(ctx context.Context, id ID, now time.Time) (int, error)
}

// MemStore is a Store in memory (a server without a database, tests).
type MemStore struct {
	mu     sync.Mutex
	bans   []Ban
	serial int64
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{} }

// AddBan implements Store.
func (m *MemStore) AddBan(_ context.Context, b Ban) (Ban, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.serial++
	b.Serial = m.serial
	m.bans = append(m.bans, b)
	return b, nil
}

// ActiveBan implements Store.
func (m *MemStore) ActiveBan(_ context.Context, id ID, now time.Time) (Ban, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.bans) - 1; i >= 0; i-- {
		if b := m.bans[i]; b.ID == id && b.ActiveAt(now) {
			return b, true, nil
		}
	}
	return Ban{}, false, nil
}

// ActiveBans implements Store.
func (m *MemStore) ActiveBans(_ context.Context, now time.Time) ([]Ban, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Ban
	for i := len(m.bans) - 1; i >= 0; i-- {
		if m.bans[i].ActiveAt(now) {
			out = append(out, m.bans[i])
		}
	}
	return out, nil
}

// EndBans implements Store.
func (m *MemStore) EndBans(_ context.Context, id ID, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for i := range m.bans {
		if m.bans[i].ID == id && m.bans[i].ActiveAt(now) {
			m.bans[i].EndAt = now
			n++
		}
	}
	return n, nil
}

// schema is the ban list's table (OURS). A lifted ban keeps its row with
// its end set to the moment it was lifted, as an account's punishments do.
const schema = `
CREATE TABLE IF NOT EXISTS device_bans (
	serial    BIGSERIAL PRIMARY KEY,
	device_id BYTEA NOT NULL,
	reason    TEXT NOT NULL,
	executor  TEXT NOT NULL,
	character TEXT NOT NULL DEFAULT '',
	begin_at  TIMESTAMPTZ NOT NULL,
	end_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS device_bans_device_id ON device_bans (device_id);
`

// SQLStore is a Store on PostgreSQL.
type SQLStore struct {
	db *sql.DB
}

// NewSQLStore opens the store on a pool the caller owns, creating its table
// when it is missing.
func NewSQLStore(db *sql.DB) (*SQLStore, error) {
	if err := txn.Migrate(db, schema); err != nil {
		return nil, fmt.Errorf("device: creating schema: %w", err)
	}
	return &SQLStore{db: db}, nil
}

const banColumns = `serial, device_id, reason, executor, character, begin_at, end_at`

// activeAt is the condition a ban holds at the time parameter $n under.
const activeAt = `begin_at <= $%d AND (end_at IS NULL OR end_at > $%d)`

func scanBan(row interface{ Scan(...any) error }) (Ban, error) {
	var b Ban
	var id []byte
	var end sql.NullTime
	if err := row.Scan(&b.Serial, &id, &b.Reason, &b.Executor, &b.Character, &b.BeginAt, &end); err != nil {
		return Ban{}, err
	}
	if len(id) != Size {
		return Ban{}, fmt.Errorf("device: ban #%d holds a %d-byte id", b.Serial, len(id))
	}
	b.ID = ID(id)
	if end.Valid {
		b.EndAt = end.Time
	}
	return b, nil
}

// AddBan implements Store.
func (s *SQLStore) AddBan(ctx context.Context, b Ban) (Ban, error) {
	var end any
	if !b.Infinite() {
		end = b.EndAt
	}
	err := txn.Conn(ctx, s.db).QueryRowContext(ctx,
		`INSERT INTO device_bans (device_id, reason, executor, character, begin_at, end_at)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING serial`,
		b.ID[:], b.Reason, b.Executor, b.Character, b.BeginAt, end).Scan(&b.Serial)
	if err != nil {
		return Ban{}, fmt.Errorf("device: storing the ban: %w", err)
	}
	return b, nil
}

// ActiveBan implements Store.
func (s *SQLStore) ActiveBan(ctx context.Context, id ID, now time.Time) (Ban, bool, error) {
	row := txn.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT `+banColumns+` FROM device_bans WHERE device_id = $1 AND `+fmt.Sprintf(activeAt, 2, 2)+
			` ORDER BY serial DESC LIMIT 1`, id[:], now)
	b, err := scanBan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Ban{}, false, nil
	}
	if err != nil {
		return Ban{}, false, fmt.Errorf("device: reading the ban list: %w", err)
	}
	return b, true, nil
}

// ActiveBans implements Store.
func (s *SQLStore) ActiveBans(ctx context.Context, now time.Time) ([]Ban, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx,
		`SELECT `+banColumns+` FROM device_bans WHERE `+fmt.Sprintf(activeAt, 1, 1)+` ORDER BY serial DESC`, now)
	if err != nil {
		return nil, fmt.Errorf("device: reading the ban list: %w", err)
	}
	defer rows.Close()
	var out []Ban
	for rows.Next() {
		b, err := scanBan(rows)
		if err != nil {
			return nil, fmt.Errorf("device: reading the ban list: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("device: reading the ban list: %w", err)
	}
	return out, nil
}

// EndBans implements Store.
func (s *SQLStore) EndBans(ctx context.Context, id ID, now time.Time) (int, error) {
	res, err := txn.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE device_bans SET end_at = $2 WHERE device_id = $1 AND `+fmt.Sprintf(activeAt, 2, 2), id[:], now)
	if err != nil {
		return 0, fmt.Errorf("device: lifting the ban: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("device: lifting the ban: %w", err)
	}
	return int(n), nil
}
