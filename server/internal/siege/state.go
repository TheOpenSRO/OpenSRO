package siege

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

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
	// Caves is how many caves the holder opened on CaveMade's day (CavesToday).
	Caves    int
	CaveMade time.Time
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
	// RequestFee is the gold a guild pays to sign up on its own.
	RequestFee int64
	// World is the game world its structures' event zones name.
	World string
	// Town is the gate the war's start and end send people to (siegefortress.txt).
	Town string
}

// Defs are the fortresses in service.
var Defs = []Def{
	{1, "FORTRESS_JANGAN", 1_000_000, "INS_FORT_JA", "GATE_CH"},
	{3, "FORTRESS_HOTAN", 1_000_000, "INS_FORT_HT", "GATE_KT"},
	{6, "FORTRESS_BIJEOKDAN", 500_000, "INS_FORT_BJ", "GATE_CH"},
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

// DefOf is fortress id's Def.
func DefOf(id int64) (Def, bool) {
	for _, d := range Defs {
		if d.ID == id {
			return d, true
		}
	}
	return Def{}, false
}

// OfficialServes reports whether the official with this code takes the
// sign-ups for fortress id (READ, the fortresses' own rows).
func OfficialServes(code string, id int64) bool {
	switch strings.ToUpper(code) {
	case "NPC_CH_FORTRESS_OFFICIAL":
		return id == 1 || id == 6
	case "NPC_KT_FORTRESS_OFFICIAL":
		return id == 3
	}
	return false
}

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
	// Requests is every guild signed up for the next war.
	Requests(ctx context.Context) ([]Request, error)
	// AddRequest signs a guild up, or ErrRequested when it already is.
	AddRequest(ctx context.Context, r Request) error
	// RemoveRequest withdraws a guild; ErrNotRequested when it was not in.
	RemoveRequest(ctx context.Context, guildID int64) error
	// ClearRequests withdraws every guild and counts them.
	ClearRequests(ctx context.Context) (int, error)
	// SetHolder is a war's capture: guild holds the fortress until the end,
	// and the hired NPCs go with what they were making.
	SetHolder(ctx context.Context, id, guild int64) error
	// SetOwner is a war's end with guild as the owner.
	SetOwner(ctx context.Context, id, guild int64) error
	// SetCaves keeps how many caves a fortress had by made's day.
	SetCaves(ctx context.Context, id int64, used int, made time.Time) error
	// SavedStructs is every structure that was ever changed; SaveStruct keeps one.
	SavedStructs(ctx context.Context) ([]Saved, error)
	SaveStruct(ctx context.Context, s Saved) error
	// Order is what a fortress's blacksmith, or its trainer, has in hand;
	// SaveOrder keeps it, one of no pieces taking it away.
	Order(ctx context.Context, fortress int64, trainer bool) (Order, error)
	SaveOrder(ctx context.Context, o Order) error
	// Guards are the guards posted in peace.
	Guards(ctx context.Context) ([]Posted, error)
	AddGuard(ctx context.Context, g Posted) (id int64, err error)
	SetGuardHP(ctx context.Context, id int64, hp int) error
	RemoveGuard(ctx context.Context, id int64) error
	// SaveRecord and SaveHeart keep a running war's records and what each guild
	// did to a heart (none: it is whole again), Battles reads them all and
	// ClearBattles forgets them.
	SaveRecord(ctx context.Context, r Record) error
	SaveHeart(ctx context.Context, fortress int64, all []Damage) error
	Battles(ctx context.Context) ([]Record, []Damage, error)
	ClearBattles(ctx context.Context) error
	// SaveBuilt keeps what the guilds have on a fortress's ground in a war,
	// in the place of what was kept; ClearBattles forgets it too.
	SaveBuilt(ctx context.Context, fortress int64, all []Built) error
	Built(ctx context.Context, fortress int64) ([]Built, error)
}

// Request is one guild's place in the next war.
type Request struct {
	Fortress, GuildID int64
	// AsUnion defends beside the holder, whose union the guild is in.
	AsUnion bool
}

// A guild signs up once, for one fortress.
var (
	ErrRequested    = errors.New("siege: the guild has signed up already")
	ErrNotRequested = errors.New("siege: the guild has not signed up")
)

// MemStore is a Store in memory.
type MemStore struct {
	mu       sync.Mutex
	rows     map[int64]Fortress
	requests []Request
	structs  map[[2]int64]Saved
	orders   map[orderKey]Order

	guards    map[int64]Posted
	lastGuard int64
	records   map[[2]int64]Record
	heart     map[int64][]Damage
	built     map[int64][]Built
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

// SetHolder implements Store.
func (m *MemStore) SetHolder(_ context.Context, id, guild int64) error {
	return m.change(id, func(f *Fortress) error {
		f.TempGuildID, f.NPCHired = guild, 0
		maps.DeleteFunc(m.orders, func(k orderKey, _ Order) bool { return k.fortress == id })
		return nil
	})
}

// SetOwner implements Store.
func (m *MemStore) SetOwner(_ context.Context, id, guild int64) error {
	return m.change(id, func(f *Fortress) error {
		if f.GuildID != guild {
			f.NPCHired, f.Caves = 0, 0
		}
		f.GuildID, f.TempGuildID = guild, 0
		return nil
	})
}

// SetCaves implements Store.
func (m *MemStore) SetCaves(_ context.Context, id int64, used int, made time.Time) error {
	return m.change(id, func(f *Fortress) error { f.Caves, f.CaveMade = used, made; return nil })
}

// Requests implements Store.
func (m *MemStore) Requests(context.Context) ([]Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests), nil
}

// AddRequest implements Store.
func (m *MemStore) AddRequest(_ context.Context, r Request) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if slices.ContainsFunc(m.requests, func(o Request) bool { return o.GuildID == r.GuildID }) {
		return ErrRequested
	}
	m.requests = append(m.requests, r)
	return nil
}

// RemoveRequest implements Store.
func (m *MemStore) RemoveRequest(_ context.Context, guildID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.requests)
	m.requests = slices.DeleteFunc(m.requests, func(o Request) bool { return o.GuildID == guildID })
	if len(m.requests) == n {
		return ErrNotRequested
	}
	return nil
}

// ClearRequests implements Store.
func (m *MemStore) ClearRequests(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.requests)
	m.requests = nil
	return n, nil
}

const schema = `
CREATE TABLE IF NOT EXISTS siege_request (
	guild_id    BIGINT PRIMARY KEY,
	fortress_id BIGINT NOT NULL,
	as_union    BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE TABLE IF NOT EXISTS siege_struct (
	fortress_id  BIGINT NOT NULL,
	structure_id INTEGER NOT NULL,
	code         TEXT NOT NULL,
	hp           INTEGER NOT NULL,
	state        INTEGER NOT NULL DEFAULT 0,
	made         BIGINT NOT NULL DEFAULT 0,
	PRIMARY KEY (fortress_id, structure_id)
);
CREATE TABLE IF NOT EXISTS siege_guard (
	id          BIGSERIAL PRIMARY KEY,
	fortress_id BIGINT NOT NULL,
	guild_id    BIGINT NOT NULL,
	code        TEXT NOT NULL,
	zone        TEXT NOT NULL,
	x           DOUBLE PRECISION NOT NULL,
	y           DOUBLE PRECISION NOT NULL,
	z           DOUBLE PRECISION NOT NULL,
	hp          INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS siege_order (
	fortress_id BIGINT NOT NULL,
	trainer     BOOLEAN NOT NULL,
	item_id     BIGINT NOT NULL,
	count       INTEGER NOT NULL,
	ready       BIGINT NOT NULL,
	PRIMARY KEY (fortress_id, trainer)
);
CREATE TABLE IF NOT EXISTS siege_fortress (
	fortress_id   BIGINT PRIMARY KEY,
	guild_id      BIGINT NOT NULL DEFAULT 0,
	temp_guild_id BIGINT NOT NULL DEFAULT 0,
	tax_ratio     SMALLINT NOT NULL DEFAULT 0,
	tax           BIGINT NOT NULL DEFAULT 0 CHECK (tax >= 0),
	notice        TEXT NOT NULL DEFAULT '',
	npc_hired     SMALLINT NOT NULL DEFAULT 0
);
ALTER TABLE siege_fortress ADD COLUMN IF NOT EXISTS caves SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE siege_fortress ADD COLUMN IF NOT EXISTS cave_made BIGINT NOT NULL DEFAULT 0;
`

const columns = `fortress_id, guild_id, temp_guild_id, tax_ratio, tax, notice, npc_hired, caves, cave_made`

// SQLStore keeps the fortresses in Postgres.
type SQLStore struct{ db *sql.DB }

// NewSQLStore creates the table and any missing fortress, unowned.
func NewSQLStore(db *sql.DB) (*SQLStore, error) {
	if err := txn.Migrate(db, schema+recordSchema+builtSchema); err != nil {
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
	var made int64
	err = row.Scan(&f.ID, &f.GuildID, &f.TempGuildID, &f.TaxRatio, &f.Tax, &f.Notice, &f.NPCHired, &f.Caves, &made)
	f.CaveMade = time.Unix(made, 0)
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

// SetHolder implements Store.
func (s *SQLStore) SetHolder(ctx context.Context, id, guild int64) error {
	return s.exec(ctx, ErrNoFortress, `WITH dropped AS (DELETE FROM siege_order WHERE fortress_id = $1)
UPDATE siege_fortress SET temp_guild_id = $2, npc_hired = 0 WHERE fortress_id = $1`, id, guild)
}

// SetOwner implements Store.
func (s *SQLStore) SetOwner(ctx context.Context, id, guild int64) error {
	return s.exec(ctx, ErrNoFortress, `UPDATE siege_fortress SET npc_hired = CASE WHEN guild_id = $2 THEN npc_hired ELSE 0 END,
	caves = CASE WHEN guild_id = $2 THEN caves ELSE 0 END, guild_id = $2, temp_guild_id = 0 WHERE fortress_id = $1`, id, guild)
}

// SetCaves implements Store.
func (s *SQLStore) SetCaves(ctx context.Context, id int64, used int, made time.Time) error {
	return s.exec(ctx, ErrNoFortress, `UPDATE siege_fortress SET caves = $2, cave_made = $3 WHERE fortress_id = $1`, id, used, made.Unix())
}

// Requests implements Store, in the order of the guilds' ids.
func (s *SQLStore) Requests(ctx context.Context) ([]Request, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx, `SELECT fortress_id, guild_id, as_union FROM siege_request ORDER BY guild_id`)
	if err != nil {
		return nil, fmt.Errorf("siege: reading the sign-ups: %w", err)
	}
	defer rows.Close()
	var out []Request
	for rows.Next() {
		var r Request
		if err := rows.Scan(&r.Fortress, &r.GuildID, &r.AsUnion); err != nil {
			return nil, fmt.Errorf("siege: reading a sign-up: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AddRequest implements Store.
func (s *SQLStore) AddRequest(ctx context.Context, r Request) error {
	return s.exec(ctx, ErrRequested, `INSERT INTO siege_request (guild_id, fortress_id, as_union) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		r.GuildID, r.Fortress, r.AsUnion)
}

// RemoveRequest implements Store.
func (s *SQLStore) RemoveRequest(ctx context.Context, guildID int64) error {
	return s.exec(ctx, ErrNotRequested, `DELETE FROM siege_request WHERE guild_id = $1`, guildID)
}

// ClearRequests implements Store.
func (s *SQLStore) ClearRequests(ctx context.Context) (int, error) {
	res, err := txn.Conn(ctx, s.db).ExecContext(ctx, `DELETE FROM siege_request`)
	if err != nil {
		return 0, fmt.Errorf("siege: clearing the sign-ups: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
