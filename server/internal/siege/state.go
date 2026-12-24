package siege

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Fortress is one fortress's lasting state, _SiegeFortress's row.
type Fortress struct {
	ID int64
	// GuildID owns it, 0 for none. TempGuildID holds it while a war runs.
	GuildID, TempGuildID int64
	// TaxRatio is in percent, TaxRatioMin..TaxRatioMax.
	TaxRatio int16
	// Tax is the gold waiting for the owner.
	Tax int64
	// Notice is the owner's text (_SiegeFortress.Introduction).
	Notice string
	// NPCHired has a bit for each hired NPC.
	NPCHired uint8
}

// Holder is the guild that runs the fortress now: the war's temporary owner
// before the lasting one (READ s:0x61d280).
func (f Fortress) Holder() int64 {
	if f.TempGuildID != 0 {
		return f.TempGuildID
	}
	return f.GuildID
}

// Def is one fortress the game has.
type Def struct {
	ID   int64
	Code string
}

// Defs are the fortresses in service.
var Defs = []Def{
	{1, "FORTRESS_JANGAN"},
	{3, "FORTRESS_HOTAN"},
	{6, "FORTRESS_BIJEOKDAN"},
}

// IDByCode is the id of the FORTRESS_* code an NPC's or a gate's row carries,
// 0 for none and for a fortress out of service.
func IDByCode(code string) int64 {
	for _, d := range Defs {
		if strings.EqualFold(d.Code, code) {
			return d.ID
		}
	}
	return 0
}

// IDOfStaff is the fortress a manager, battle aide, smith or trainer stands
// in, by its code name, 0 for another NPC. The original asks the world the NPC
// stands in; the fortresses' staff share no code (INFERRED).
func IDOfStaff(code string) int64 {
	code = strings.ToUpper(code)
	switch {
	case !strings.Contains(code, "_FORTRESS_"):
		return 0
	case strings.HasPrefix(code, "NPC_KT_"):
		return 3
	case strings.HasPrefix(code, "NPC_CH_") && strings.HasSuffix(code, "1"):
		return 1
	case strings.HasPrefix(code, "NPC_CH_") && strings.HasSuffix(code, "2"):
		return 6
	}
	return 0
}

// NoticeMax is the longest notice, in bytes (READ s:0x62fa80: 0x79 and more
// refused).
const NoticeMax = 0x78

var (
	// ErrNoFortress is an id that names no fortress in service.
	ErrNoFortress = errors.New("siege: no such fortress")
	// ErrTaxShort is a collect of more than is there.
	ErrTaxShort = errors.New("siege: not that much tax")
	// ErrHired is a hire of an NPC already there.
	ErrHired = errors.New("siege: the NPC is hired already")
)

// Store keeps the fortresses.
type Store interface {
	List(ctx context.Context) ([]Fortress, error)
	Get(ctx context.Context, id int64) (Fortress, error)
	SetTaxRatio(ctx context.Context, id int64, ratio int16) error
	SetNotice(ctx context.Context, id int64, notice string) error
	// AddTax adds delta, which may be negative; the total stops at 0 (READ
	// s:0x62a550).
	AddTax(ctx context.Context, id int64, delta int64) error
	// TakeTax takes amount out, or ErrTaxShort.
	TakeTax(ctx context.Context, id int64, amount int64) error
	// HireNPC sets npc's bits, or ErrHired when one of them is set.
	HireNPC(ctx context.Context, id int64, npc uint8) error
}

// MemStore is a Store in memory.
type MemStore struct {
	mu   sync.Mutex
	rows map[int64]Fortress
}

// NewMemStore has every fortress in service, unowned but for the rows given.
func NewMemStore(held ...Fortress) *MemStore {
	m := &MemStore{rows: map[int64]Fortress{}}
	for _, d := range Defs {
		m.rows[d.ID] = Fortress{ID: d.ID}
	}
	for _, f := range held {
		m.rows[f.ID] = f
	}
	return m
}

// List is every fortress by id.
func (m *MemStore) List(context.Context) ([]Fortress, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Fortress, 0, len(m.rows))
	for _, f := range m.rows {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Get is one fortress.
func (m *MemStore) Get(_ context.Context, id int64) (Fortress, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.rows[id]
	if !ok {
		return f, ErrNoFortress
	}
	return f, nil
}

func (m *MemStore) change(id int64, fn func(*Fortress) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.rows[id]
	if !ok {
		return ErrNoFortress
	}
	if err := fn(&f); err != nil {
		return err
	}
	m.rows[id] = f
	return nil
}

// SetTaxRatio sets the ratio.
func (m *MemStore) SetTaxRatio(_ context.Context, id int64, ratio int16) error {
	return m.change(id, func(f *Fortress) error { f.TaxRatio = ratio; return nil })
}

// SetNotice sets the notice.
func (m *MemStore) SetNotice(_ context.Context, id int64, notice string) error {
	return m.change(id, func(f *Fortress) error { f.Notice = notice; return nil })
}

// AddTax adds to the tax.
func (m *MemStore) AddTax(_ context.Context, id int64, delta int64) error {
	return m.change(id, func(f *Fortress) error { f.Tax = max(f.Tax+delta, 0); return nil })
}

// TakeTax takes from the tax.
func (m *MemStore) TakeTax(_ context.Context, id int64, amount int64) error {
	return m.change(id, func(f *Fortress) error {
		if amount < 0 || f.Tax < amount {
			return ErrTaxShort
		}
		f.Tax -= amount
		return nil
	})
}

// HireNPC hires.
func (m *MemStore) HireNPC(_ context.Context, id int64, npc uint8) error {
	return m.change(id, func(f *Fortress) error {
		if f.NPCHired&npc != 0 {
			return ErrHired
		}
		f.NPCHired |= npc
		return nil
	})
}

const schema = `
CREATE TABLE IF NOT EXISTS siege_fortress (
	fortress_id   BIGINT PRIMARY KEY,
	guild_id      BIGINT NOT NULL DEFAULT 0,
	temp_guild_id BIGINT NOT NULL DEFAULT 0,
	tax_ratio     SMALLINT NOT NULL DEFAULT 0,
	tax           BIGINT NOT NULL DEFAULT 0 CHECK (tax >= 0),
	notice        TEXT NOT NULL DEFAULT '',
	npc_hired     SMALLINT NOT NULL DEFAULT 0
);
`

const columns = `fortress_id, guild_id, temp_guild_id, tax_ratio, tax, notice, npc_hired`

// SQLStore keeps the fortresses in Postgres.
type SQLStore struct{ db *sql.DB }

// NewSQLStore creates the table and any missing fortress, unowned.
func NewSQLStore(db *sql.DB) (*SQLStore, error) {
	if err := txn.Migrate(db, schema); err != nil {
		return nil, fmt.Errorf("siege: creating schema: %w", err)
	}
	for _, d := range Defs {
		if _, err := db.Exec(`INSERT INTO siege_fortress (fortress_id) VALUES ($1) ON CONFLICT DO NOTHING`, d.ID); err != nil {
			return nil, fmt.Errorf("siege: adding fortress %d: %w", d.ID, err)
		}
	}
	return &SQLStore{db: db}, nil
}

// TxDB names the store's database (txn.For).
func (s *SQLStore) TxDB() *sql.DB { return s.db }

func scan(row interface{ Scan(...any) error }) (f Fortress, err error) {
	err = row.Scan(&f.ID, &f.GuildID, &f.TempGuildID, &f.TaxRatio, &f.Tax, &f.Notice, &f.NPCHired)
	return f, err
}

// List is every fortress by id.
func (s *SQLStore) List(ctx context.Context) ([]Fortress, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx, `SELECT `+columns+` FROM siege_fortress ORDER BY fortress_id`)
	if err != nil {
		return nil, fmt.Errorf("siege: reading the fortresses: %w", err)
	}
	defer rows.Close()
	var out []Fortress
	for rows.Next() {
		f, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("siege: reading a fortress: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Get is one fortress.
func (s *SQLStore) Get(ctx context.Context, id int64) (Fortress, error) {
	f, err := scan(txn.Conn(ctx, s.db).QueryRowContext(ctx, `SELECT `+columns+` FROM siege_fortress WHERE fortress_id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNoFortress
	}
	return f, err
}

func (s *SQLStore) exec(ctx context.Context, none error, q string, args ...any) error {
	res, err := txn.Conn(ctx, s.db).ExecContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("siege: changing a fortress: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(none, err)
	}
	return nil
}

// SetTaxRatio sets the ratio.
func (s *SQLStore) SetTaxRatio(ctx context.Context, id int64, ratio int16) error {
	return s.exec(ctx, ErrNoFortress, `UPDATE siege_fortress SET tax_ratio = $2 WHERE fortress_id = $1`, id, ratio)
}

// SetNotice sets the notice.
func (s *SQLStore) SetNotice(ctx context.Context, id int64, notice string) error {
	return s.exec(ctx, ErrNoFortress, `UPDATE siege_fortress SET notice = $2 WHERE fortress_id = $1`, id, notice)
}

// AddTax adds to the tax.
func (s *SQLStore) AddTax(ctx context.Context, id int64, delta int64) error {
	return s.exec(ctx, ErrNoFortress, `UPDATE siege_fortress SET tax = GREATEST(tax + $2, 0) WHERE fortress_id = $1`, id, delta)
}

// TakeTax takes from the tax.
func (s *SQLStore) TakeTax(ctx context.Context, id int64, amount int64) error {
	if amount < 0 {
		return ErrTaxShort
	}
	return s.exec(ctx, ErrTaxShort, `UPDATE siege_fortress SET tax = tax - $2 WHERE fortress_id = $1 AND tax >= $2`, id, amount)
}

// HireNPC hires.
func (s *SQLStore) HireNPC(ctx context.Context, id int64, npc uint8) error {
	return s.exec(ctx, ErrHired, `UPDATE siege_fortress SET npc_hired = npc_hired | $2::int WHERE fortress_id = $1 AND npc_hired & $2::int = 0`, id, int(npc))
}
