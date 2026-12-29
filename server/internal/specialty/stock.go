package specialty

import (
	"encoding/json"
	"os"
)

// FileStockStore keeps the quotation board's stock in a JSON file (OURS: the
// original writes the row back to _ItemQuotation; OpenSRO has no shard DB at
// run time, so an operator points -quotation-state at a file).
type FileStockStore struct{ Path string }

// Load reads the file; a missing file is an empty stock.
func (s FileStockStore) Load() ([]StockRecord, error) {
	b, err := os.ReadFile(s.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []StockRecord
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Save writes the stock to the file, atomically (temp file then rename).
func (s FileStockStore) Save(recs []StockRecord) error {
	b, err := json.MarshalIndent(recs, "", " ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}
