// Package openmarket keeps the consignment market's entries (round 1046,
// docs/protocol/open_market.md): an item left with the market keeper, sold
// while its owner is away and paid out later. The rules are session/
// openmarket.go's; this package holds the rows, the fees and the times.
package openmarket

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// An entry's states, the record's byte +0x34 (READ).
const (
	OnSale  byte = 0
	Sold    byte = 1
	Expired byte = 2
	Gone    byte = 0xFF
)

const (
	// SaleTime is how long an entry is offered (READ s:0x478050: 0x3f480 s,
	// a ticket's own seconds added).
	SaleTime = 259200 * time.Second
	// KeepTime is how long a sold or expired entry waits for its owner
	// before it is deleted (READ s:0x4789d0: 0x24ea00 s).
	KeepTime = 0x24ea00 * time.Second
	// FreePlaces is the entries an account holds without a ticket (READ
	// s:0x478c00).
	FreePlaces = 10
	// MaxPrice is the highest price (READ s:0x47aa80: 9,999,999,999).
	MaxPrice int64 = 9_999_999_999
	// MaxResults is a search's rows (READ: SELECT TOP 500).
	MaxResults = 500
	// PageSize is the search window's rows.
	PageSize = 10
)

// The fees in percent by price: below 1,000,000, below 10,000,000, below
// 100,000,000, and from there (READ s:0x47a410 and the manager's defaults
// s:0x478e30).
var (
	setFeePct  = [4]int64{0, 1, 1, 1}
	sellFeePct = [4]int64{0, 3, 3, 3}
)

func tier(price int64) int {
	switch {
	case price < 1_000_000:
		return 0
	case price < 10_000_000:
		return 1
	case price < 100_000_000:
		return 2
	}
	return 3
}

// Deposit is what the owner pays to put an entry up; it comes back only with
// a sale's settlement.
func Deposit(price int64) int64 { return price / 100 * setFeePct[tier(price)] }

// SellFee is the market's share of a sale. ticketPct is a running ticket's own
// percentage, negative without one; the lowest tier stays free.
func SellFee(price, ticketPct int64) int64 {
	t := tier(price)
	pct := sellFeePct[t]
	if t > 0 && ticketPct >= 0 {
		pct = ticketPct
	}
	return price / 100 * pct
}

// Entry is one item on the market.
type Entry struct {
	ID int64
	// AccountID owns the entry; PersonalID numbers it among the account's.
	AccountID  int64
	PersonalID uint32
	// CharacterID put it up; Seller is that character's name.
	CharacterID int64
	Seller      string
	Status      byte
	ItemID      int64
	Group       uint32
	Class       byte
	Quantity    int
	Registered  time.Time
	Ends        time.Time
	Price       int64
	Deposit     int64
	SellFee     int64
	// Ticket is the ticket running when it was put up (0: none), Extra the
	// seconds that ticket added to Ends.
	Ticket int64
	Extra  int64
}

// Proceeds is what a sold entry pays its owner.
func (e Entry) Proceeds() int64 { return e.Price + e.Deposit - e.SellFee }

// ErrGone is an entry that is no longer there or no longer in the state asked.
var ErrGone = errors.New("openmarket: the entry changed")

// Store keeps the entries. Every method joins the context's transaction.
type Store interface {
	// Entries lists an account's entries by PersonalID.
	Entries(ctx context.Context, accountID int64) ([]Entry, error)
	// Add writes e under the account's next PersonalID and answers it with
	// both numbers set.
	Add(ctx context.Context, e Entry) (Entry, error)
	// Lock reads one entry and holds it until the transaction ends; ErrGone
	// when it is not there.
	Lock(ctx context.Context, id int64) (Entry, error)
	// SetStatus moves an entry from one state to another with a new end;
	// ErrGone when it was not in from.
	SetStatus(ctx context.Context, id int64, from, to byte, ends time.Time) error
	// Delete removes an entry.
	Delete(ctx context.Context, id int64) error
	// Search lists what is on sale of a group (and class, unless 0), newest
	// first, at most MaxResults.
	Search(ctx context.Context, group uint32, class byte, now time.Time) ([]Entry, error)
	// Get lists the entries with these ids, in no order.
	Get(ctx context.Context, ids []int64) ([]Entry, error)
	// Due lists the entries whose end has passed.
	Due(ctx context.Context, now time.Time, limit int) ([]Entry, error)
}

// --- in memory ---------------------------------------------------------------

// MemStore is a Store in memory (the -in-memory server).
type MemStore struct {
	mu   sync.Mutex
	rows map[int64]Entry
	next int64
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{rows: map[int64]Entry{}} }

func (m *MemStore) pick(keep func(Entry) bool) []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Entry
	for _, e := range m.rows {
		if keep(e) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// put writes or (del) removes a row and undoes it with the action.
func (m *MemStore) put(ctx context.Context, e Entry, del bool) {
	m.mu.Lock()
	old, had := m.rows[e.ID]
	if del {
		delete(m.rows, e.ID)
	} else {
		m.rows[e.ID] = e
	}
	m.mu.Unlock()
	txn.OnRollback(ctx, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if had {
			m.rows[e.ID] = old
		} else {
			delete(m.rows, e.ID)
		}
	})
}

// Entries implements Store.
func (m *MemStore) Entries(_ context.Context, accountID int64) ([]Entry, error) {
	out := m.pick(func(e Entry) bool { return e.AccountID == accountID })
	sort.Slice(out, func(a, b int) bool { return out[a].PersonalID < out[b].PersonalID })
	return out, nil
}

// Add implements Store.
func (m *MemStore) Add(ctx context.Context, e Entry) (Entry, error) {
	mine, _ := m.Entries(ctx, e.AccountID)
	e.PersonalID = 0
	if n := len(mine); n > 0 {
		e.PersonalID = mine[n-1].PersonalID + 1
	}
	m.mu.Lock()
	m.next++
	e.ID = m.next
	m.mu.Unlock()
	m.put(ctx, e, false)
	return e, nil
}

// Lock implements Store.
func (m *MemStore) Lock(_ context.Context, id int64) (Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.rows[id]; ok {
		return e, nil
	}
	return Entry{}, ErrGone
}

// SetStatus implements Store.
func (m *MemStore) SetStatus(ctx context.Context, id int64, from, to byte, ends time.Time) error {
	e, err := m.Lock(ctx, id)
	if err != nil || e.Status != from {
		return ErrGone
	}
	e.Status, e.Ends = to, ends
	m.put(ctx, e, false)
	return nil
}

// Delete implements Store.
func (m *MemStore) Delete(ctx context.Context, id int64) error {
	m.put(ctx, Entry{ID: id}, true)
	return nil
}

// Search implements Store.
func (m *MemStore) Search(_ context.Context, group uint32, class byte, now time.Time) ([]Entry, error) {
	out := m.pick(func(e Entry) bool {
		return e.Status == OnSale && e.Group == group && (class == 0 || e.Class == class) && e.Ends.After(now)
	})
	sort.SliceStable(out, func(a, b int) bool { return out[a].ID > out[b].ID })
	if len(out) > MaxResults {
		out = out[:MaxResults]
	}
	return out, nil
}

// Get implements Store.
func (m *MemStore) Get(_ context.Context, ids []int64) ([]Entry, error) {
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	return m.pick(func(e Entry) bool { return want[e.ID] }), nil
}

// Due implements Store.
func (m *MemStore) Due(_ context.Context, now time.Time, limit int) ([]Entry, error) {
	out := m.pick(func(e Entry) bool { return !e.Ends.After(now) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// --- Postgres ------------------------------------------------------------------

const schema = `
CREATE TABLE IF NOT EXISTS open_market (
	id            BIGSERIAL PRIMARY KEY,
	account_id    BIGINT NOT NULL,
	personal_id   BIGINT NOT NULL,
	character_id  BIGINT NOT NULL,
	seller        TEXT NOT NULL,
	status        SMALLINT NOT NULL DEFAULT 0,
	item_id       BIGINT NOT NULL,
	tid_group     BIGINT NOT NULL,
	item_class    SMALLINT NOT NULL DEFAULT 0,
	quantity      INT NOT NULL,
	registered_at TIMESTAMPTZ NOT NULL,
	ends_at       TIMESTAMPTZ NOT NULL,
	price         BIGINT NOT NULL,
	deposit       BIGINT NOT NULL DEFAULT 0,
	sell_fee      BIGINT NOT NULL DEFAULT 0,
	ticket        BIGINT NOT NULL DEFAULT 0,
	extra_seconds BIGINT NOT NULL DEFAULT 0,
	UNIQUE (account_id, personal_id)
);
CREATE INDEX IF NOT EXISTS open_market_search ON open_market (tid_group, id DESC) WHERE status = 0;
CREATE INDEX IF NOT EXISTS open_market_ends ON open_market (ends_at);
`

const columns = `id, account_id, personal_id, character_id, seller, status, item_id, tid_group, item_class,
	quantity, registered_at, ends_at, price, deposit, sell_fee, ticket, extra_seconds`

// ItemTable holds the items on the market, one container of one slot an entry
// (inventory.NewSQLStoreOwned), so an item keeps every field it has in a bag.
const (
	ItemTable       = "open_market_items"
	ItemOwnerColumn = "entry_id"
)

// SQLStore keeps the entries in Postgres.
type SQLStore struct{ db *sql.DB }

// NewSQLStore opens the store on db and creates its table (idempotent).
func NewSQLStore(db *sql.DB) (*SQLStore, error) {
	if err := txn.Migrate(db, schema); err != nil {
		return nil, fmt.Errorf("openmarket: creating schema: %w", err)
	}
	return &SQLStore{db: db}, nil
}

// TxDB names the store's database (txn.For).
func (s *SQLStore) TxDB() *sql.DB { return s.db }

// TruncateForTest clears the table. Not for production use.
func (s *SQLStore) TruncateForTest(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `TRUNCATE TABLE open_market RESTART IDENTITY`)
	return err
}

func (s *SQLStore) list(ctx context.Context, tail string, args ...any) ([]Entry, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx, `SELECT `+columns+` FROM open_market `+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("openmarket: reading entries: %w", err)
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.AccountID, &e.PersonalID, &e.CharacterID, &e.Seller, &e.Status, &e.ItemID,
			&e.Group, &e.Class, &e.Quantity, &e.Registered, &e.Ends, &e.Price, &e.Deposit, &e.SellFee,
			&e.Ticket, &e.Extra); err != nil {
			return nil, fmt.Errorf("openmarket: reading an entry: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Entries implements Store.
func (s *SQLStore) Entries(ctx context.Context, accountID int64) ([]Entry, error) {
	return s.list(ctx, `WHERE account_id = $1 ORDER BY personal_id`, accountID)
}

// Add implements Store.
func (s *SQLStore) Add(ctx context.Context, e Entry) (Entry, error) {
	tx, err := txn.Begin(ctx, s.db)
	if err != nil {
		return Entry{}, fmt.Errorf("openmarket: beginning: %w", err)
	}
	defer tx.Rollback()
	if err := txn.LockOwner(ctx, tx, "open_market", e.AccountID); err != nil {
		return Entry{}, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO open_market
		(account_id, personal_id, character_id, seller, status, item_id, tid_group, item_class, quantity,
		 registered_at, ends_at, price, deposit, sell_fee, ticket, extra_seconds)
		VALUES ($1, (SELECT COALESCE(MAX(personal_id) + 1, 0) FROM open_market WHERE account_id = $1),
		 $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15) RETURNING id, personal_id`,
		e.AccountID, e.CharacterID, e.Seller, int(e.Status), e.ItemID, int64(e.Group), int(e.Class), e.Quantity,
		e.Registered, e.Ends, e.Price, e.Deposit, e.SellFee, e.Ticket, e.Extra).Scan(&e.ID, &e.PersonalID)
	if err != nil {
		return Entry{}, fmt.Errorf("openmarket: adding an entry: %w", err)
	}
	return e, tx.Commit()
}

// Lock implements Store.
func (s *SQLStore) Lock(ctx context.Context, id int64) (Entry, error) {
	l, err := s.list(ctx, `WHERE id = $1 FOR UPDATE`, id)
	if err != nil {
		return Entry{}, err
	}
	if len(l) == 0 {
		return Entry{}, ErrGone
	}
	return l[0], nil
}

// SetStatus implements Store.
func (s *SQLStore) SetStatus(ctx context.Context, id int64, from, to byte, ends time.Time) error {
	res, err := txn.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE open_market SET status = $3, ends_at = $4 WHERE id = $1 AND status = $2`, id, int(from), int(to), ends)
	if err != nil {
		return fmt.Errorf("openmarket: updating an entry: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrGone
	}
	return nil
}

// Delete implements Store.
func (s *SQLStore) Delete(ctx context.Context, id int64) error {
	if _, err := txn.Conn(ctx, s.db).ExecContext(ctx, `DELETE FROM open_market WHERE id = $1`, id); err != nil {
		return fmt.Errorf("openmarket: deleting an entry: %w", err)
	}
	return nil
}

// Search implements Store.
func (s *SQLStore) Search(ctx context.Context, group uint32, class byte, now time.Time) ([]Entry, error) {
	return s.list(ctx, `WHERE status = 0 AND tid_group = $1 AND ($2 = 0 OR item_class = $2) AND ends_at > $3
		ORDER BY id DESC LIMIT $4`, int64(group), int(class), now, MaxResults)
}

// Get implements Store.
func (s *SQLStore) Get(ctx context.Context, ids []int64) ([]Entry, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return s.list(ctx, `WHERE id = ANY($1)`, ids)
}

// Due implements Store.
func (s *SQLStore) Due(ctx context.Context, now time.Time, limit int) ([]Entry, error) {
	return s.list(ctx, `WHERE ends_at <= $1 ORDER BY ends_at LIMIT $2`, now, limit)
}
