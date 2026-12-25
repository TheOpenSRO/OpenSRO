package quest

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The collection book (round 1095): talismans from the Forgotten World, eight
// to a theme. Using one files it (READ s:0x4a0780 -> 0x69e790) and spends it;
// one filed already is refused. A theme is accomplished once as many are filed
// as it has slots (READ s:0x69ec50), and that is all a talisman quest asks.

// FileCollection is the book's table in the quest directory, optional: without
// it the talisman quests are not offered and a talisman cannot be used.
const FileCollection = "collection_book.csv"

// CollectionColumns is its header.
var CollectionColumns = []string{"Item", "Theme", "ThemeID", "Slot", "Slots"}

// Talisman is one item's place in the book. Slot counts from 1.
type Talisman struct {
	Item, Theme          string
	ThemeID, Slot, Slots int
}

// Book is a character's filed slots: theme id -> a bit per slot, slot 1 lowest.
type Book map[int]uint32

// Has reports whether t is filed.
func (b Book) Has(t Talisman) bool { return b[t.ThemeID]&(1<<(t.Slot-1)) != 0 }

// Full reports whether t's theme is accomplished.
func (b Book) Full(t Talisman) bool {
	n := 0
	for v := b[t.ThemeID]; v != 0; v &= v - 1 {
		n++
	}
	return n == t.Slots
}

// OpBook is OURS: the book at world entry, as the character data's own section
// has it (READ s:0x69e530): {u32 count, count x {u32 theme id, u32 word, u32
// bits}}, a word holding 32 slots.
const OpBook uint16 = 0x00E1

// EncodeBook builds OpBook's body.
func EncodeBook(b Book) []byte {
	ids := make([]int, 0, len(b))
	for id := range b {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := binary.LittleEndian.AppendUint32(nil, uint32(len(ids)))
	for _, id := range ids {
		out = binary.LittleEndian.AppendUint32(out, uint32(id))
		out = binary.LittleEndian.AppendUint32(out, 0)
		out = binary.LittleEndian.AppendUint32(out, b[id])
	}
	return out
}

// ReadCollection joins the client's two tables, collectionbook_theme.txt
// {service, id, code, name, 2 text ids, slots} and collectionbook_item.txt
// {service, item, name, theme, a number, slot, text id, picture}.
func ReadCollection(themes, items [][]string) ([]Talisman, error) {
	type theme struct{ id, slots int }
	byCode := map[string]theme{}
	for _, r := range themes {
		if len(r) >= 7 && r[0] == "1" {
			byCode[r[2]] = theme{atoi(r[1]), atoi(strings.TrimSpace(r[6]))}
		}
	}
	var out []Talisman
	for _, r := range items {
		if len(r) < 6 || r[0] != "1" {
			continue
		}
		th, ok := byCode[r[3]]
		t := Talisman{Item: r[1], Theme: r[3], ThemeID: th.id, Slot: atoi(r[5]), Slots: th.slots}
		if !ok || t.Slot < 1 || t.Slot > t.Slots || t.Slots > 32 {
			return nil, fmt.Errorf("collection book: %s has no place in theme %q", r[1], r[3])
		}
		out = append(out, t)
	}
	return out, nil
}

// WriteCollection writes FileCollection into dir.
func WriteCollection(dir string, list []Talisman) error {
	rows := make([][]string, 0, len(list))
	for _, t := range list {
		rows = append(rows, []string{t.Item, t.Theme, itoa(t.ThemeID), itoa(t.Slot), itoa(t.Slots)})
	}
	return writeCSV(filepath.Join(dir, FileCollection), CollectionColumns, rows)
}

func loadCollection(dir string) ([]Talisman, error) {
	path := filepath.Join(dir, FileCollection)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	}
	rows, err := readCSVMin(path, CollectionColumns, len(CollectionColumns))
	if err != nil {
		return nil, err
	}
	var out []Talisman
	for _, r := range rows {
		t := Talisman{Item: r[0], Theme: r[1], ThemeID: atoi(r[2]), Slot: atoi(r[3]), Slots: atoi(r[4])}
		if t.Slot < 1 || t.Slot > 32 || t.Slots < t.Slot || t.Slots > 32 {
			return nil, fmt.Errorf("%s: %s: slot %d of %d", FileCollection, t.Item, t.Slot, t.Slots)
		}
		out = append(out, t)
	}
	return out, nil
}

// PlaceTalismans tells the talisman missions how many slots their theme has;
// one whose theme list lacks stays without, and its quest is not offered.
func PlaceTalismans(quests []*Quest, list []Talisman) {
	slots := map[string]int{}
	for _, t := range list {
		slots[t.Theme] = t.Slots
	}
	for _, q := range quests {
		for i := range q.Missions {
			if q.Missions[i].Type == MissionTalisman {
				q.Missions[i].Slots = slots[q.Missions[i].Theme]
			}
		}
	}
}

// collectionSchema is _CharCollectionBook: one row per filed talisman.
const collectionSchema = `
CREATE TABLE IF NOT EXISTS character_collection_book (
	character_id BIGINT NOT NULL,
	theme_id     INTEGER NOT NULL,
	slot         INTEGER NOT NULL,
	filed_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (character_id, theme_id, slot)
);
`

// Book implements Store.
func (s *SQLStore) Book(ctx context.Context, characterID int64) (Book, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT theme_id, slot FROM character_collection_book WHERE character_id = $1`, characterID)
	if err != nil {
		return nil, fmt.Errorf("quest: reading the collection book: %w", err)
	}
	defer rows.Close()
	b := Book{}
	for rows.Next() {
		var theme, slot int
		if err := rows.Scan(&theme, &slot); err != nil {
			return nil, fmt.Errorf("quest: reading the collection book: %w", err)
		}
		if slot >= 1 && slot <= 32 {
			b[theme] |= 1 << (slot - 1)
		}
	}
	return b, rows.Err()
}

// File implements Store.
func (s *SQLStore) File(ctx context.Context, characterID int64, t Talisman) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO character_collection_book (character_id, theme_id, slot) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		characterID, t.ThemeID, t.Slot)
	if err != nil {
		return false, fmt.Errorf("quest: filing a talisman: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Unfile implements Store.
func (s *SQLStore) Unfile(ctx context.Context, characterID int64, t Talisman) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM character_collection_book WHERE character_id = $1 AND theme_id = $2 AND slot = $3`,
		characterID, t.ThemeID, t.Slot)
	return err
}

// Book implements Store.
func (m *MemStore) Book(_ context.Context, characterID int64) (Book, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b := Book{}
	for k, v := range m.books[characterID] {
		b[k] = v
	}
	return b, nil
}

// File implements Store.
func (m *MemStore) File(_ context.Context, characterID int64, t Talisman) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.books == nil {
		m.books = map[int64]Book{}
	}
	if m.books[characterID] == nil {
		m.books[characterID] = Book{}
	}
	if m.books[characterID].Has(t) {
		return false, nil
	}
	m.books[characterID][t.ThemeID] |= 1 << (t.Slot - 1)
	return true, nil
}

// Unfile implements Store.
func (m *MemStore) Unfile(_ context.Context, characterID int64, t Talisman) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b := m.books[characterID]; b != nil {
		b[t.ThemeID] &^= 1 << (t.Slot - 1)
	}
	return nil
}
