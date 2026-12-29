package specialty

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// StockStore keeps the quotation board's stock (the original writes it to
// _ItemQuotation at the ten-minute tick, s:0x4c8f90 through s:0x4c8b90).
type StockStore interface {
	Load(ctx context.Context) ([]StockRecord, error)
	Save(ctx context.Context, recs []StockRecord) error
}

// MemStockStore is the in-memory store (-in-memory).
type MemStockStore struct{ rows []StockRecord }

func NewMemStockStore() *MemStockStore { return &MemStockStore{} }

func (m *MemStockStore) Load(context.Context) ([]StockRecord, error) {
	out := make([]StockRecord, len(m.rows))
	copy(out, m.rows)
	return out, nil
}

func (m *MemStockStore) Save(_ context.Context, recs []StockRecord) error {
	idx := map[[2]int64]int{}
	for i, r := range m.rows {
		idx[[2]int64{r.NPC, r.Item}] = i
	}
	for _, r := range recs {
		if i, ok := idx[[2]int64{r.NPC, r.Item}]; ok {
			m.rows[i] = r
		} else {
			m.rows = append(m.rows, r)
		}
	}
	return nil
}

// SQLStockStore is the board's stock on PostgreSQL (quotation_stock).
type SQLStockStore struct{ db *sql.DB }

const stockSchema = `
CREATE TABLE IF NOT EXISTS quotation_stock (
	row_id BIGINT NOT NULL,
	npc    BIGINT NOT NULL,
	item   BIGINT NOT NULL,
	stock  INTEGER NOT NULL,
	PRIMARY KEY (row_id)
);
`

func NewSQLStockStore(db *sql.DB) (*SQLStockStore, error) {
	if err := txn.Migrate(db, stockSchema); err != nil {
		return nil, fmt.Errorf("specialty: creating the stock schema: %w", err)
	}
	return &SQLStockStore{db: db}, nil
}

func (s *SQLStockStore) Load(ctx context.Context) ([]StockRecord, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx,
		`SELECT row_id, npc, item, stock FROM quotation_stock`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StockRecord
	for rows.Next() {
		var r StockRecord
		if err := rows.Scan(&r.ID, &r.NPC, &r.Item, &r.CurStock); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLStockStore) Save(ctx context.Context, recs []StockRecord) error {
	if len(recs) == 0 {
		return nil
	}
	conn := txn.Conn(ctx, s.db)
	for _, r := range recs {
		if _, err := conn.ExecContext(ctx, `INSERT INTO quotation_stock (row_id, npc, item, stock)
			VALUES ($1,$2,$3,$4)
			ON CONFLICT (row_id) DO UPDATE SET npc=$2, item=$3, stock=$4`,
			r.ID, r.NPC, r.Item, r.CurStock); err != nil {
			return err
		}
	}
	return nil
}
