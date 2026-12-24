package siege

import (
	"context"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1071: what a war remembers of its fighters and its guilds, kept so that
// a restart in the middle of one loses nothing (docs/protocol/siege.md, "The
// battle record").

// InfoRecord is a character's own record: {u32 fortress, u32 kills, u32
// deaths} (READ s:0x620110).
const InfoRecord byte = 0x11

// Record is what a character did in a fortress's war.
type Record struct {
	Fortress, Character int64
	Kills, Deaths       int
}

// Encode is the record as OpInfo kind InfoRecord.
func (r Record) Encode() []byte {
	return appendID(appendID(appendID([]byte{InfoRecord}, r.Fortress), int64(r.Kills)), int64(r.Deaths))
}

// Damage is what a guild did to a fortress's heart since it was last whole.
type Damage struct{ Fortress, Guild, Sum int64 }

// Record is a character's record, false for one without a kill or a death.
func (b *Battle) Record(character int64) (Record, bool) {
	r, ok := b.records[character]
	if !ok {
		return Record{}, false
	}
	return *r, true
}

func (b *Battle) record(character int64) *Record {
	r := b.records[character]
	if r == nil {
		r = &Record{Fortress: b.Fortress, Character: character}
		b.records[character] = r
	}
	return r
}

// Die counts a character's death by another's hand (READ s:0x61f2d0).
func (b *Battle) Die(character int64) { b.record(character).Deaths++ }

// Heart is every guild's damage to the heart.
func (b *Battle) Heart() []Damage {
	out := make([]Damage, 0, len(b.heart))
	for _, d := range b.heart {
		out = append(out, Damage{b.Fortress, d.guild, d.sum})
	}
	return out
}

// Resume takes up what was kept of this war before a restart.
func (b *Battle) Resume(records []Record, heart []Damage) {
	for _, r := range records {
		if r.Fortress == b.Fortress {
			b.records[r.Character] = &r
		}
	}
	for _, d := range heart {
		if d.Fortress == b.Fortress {
			b.heart = append(b.heart, guildDamage{d.Guild, d.Sum})
		}
	}
}

const recordSchema = `
CREATE TABLE IF NOT EXISTS siege_record (
	fortress_id  BIGINT NOT NULL,
	character_id BIGINT NOT NULL,
	kills        INTEGER NOT NULL,
	deaths       INTEGER NOT NULL,
	PRIMARY KEY (fortress_id, character_id)
);
CREATE TABLE IF NOT EXISTS siege_heart (
	fortress_id BIGINT NOT NULL,
	guild_id    BIGINT NOT NULL,
	damage      BIGINT NOT NULL,
	PRIMARY KEY (fortress_id, guild_id)
);
`

// SaveRecord implements Store.
func (m *MemStore) SaveRecord(_ context.Context, r Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.records == nil {
		m.records = map[[2]int64]Record{}
	}
	m.records[[2]int64{r.Fortress, r.Character}] = r
	return nil
}

// SaveHeart implements Store.
func (m *MemStore) SaveHeart(_ context.Context, fortress int64, all []Damage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.heart == nil {
		m.heart = map[int64][]Damage{}
	}
	m.heart[fortress] = append([]Damage(nil), all...)
	return nil
}

// Battles implements Store.
func (m *MemStore) Battles(context.Context) (records []Record, heart []Damage, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.records {
		records = append(records, r)
	}
	for _, d := range m.heart {
		heart = append(heart, d...)
	}
	return records, heart, nil
}

// ClearBattles implements Store.
func (m *MemStore) ClearBattles(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records, m.heart, m.built = nil, nil, nil
	return nil
}

// SaveRecord implements Store.
func (s *SQLStore) SaveRecord(ctx context.Context, r Record) error {
	return s.exec(ctx, ErrNoFortress, `INSERT INTO siege_record (fortress_id, character_id, kills, deaths) VALUES ($1, $2, $3, $4)
ON CONFLICT (fortress_id, character_id) DO UPDATE SET kills = $3, deaths = $4`, r.Fortress, r.Character, r.Kills, r.Deaths)
}

// SaveHeart implements Store.
func (s *SQLStore) SaveHeart(ctx context.Context, fortress int64, all []Damage) error {
	c := txn.Conn(ctx, s.db)
	if len(all) == 0 {
		if _, err := c.ExecContext(ctx, `DELETE FROM siege_heart WHERE fortress_id = $1`, fortress); err != nil {
			return fmt.Errorf("siege: forgetting the heart's damage: %w", err)
		}
	}
	for _, d := range all {
		if _, err := c.ExecContext(ctx, `INSERT INTO siege_heart (fortress_id, guild_id, damage) VALUES ($1, $2, $3)
ON CONFLICT (fortress_id, guild_id) DO UPDATE SET damage = $3`, fortress, d.Guild, d.Sum); err != nil {
			return fmt.Errorf("siege: keeping the heart's damage: %w", err)
		}
	}
	return nil
}

// Battles implements Store.
func (s *SQLStore) Battles(ctx context.Context) (records []Record, heart []Damage, err error) {
	c := txn.Conn(ctx, s.db)
	rows, err := c.QueryContext(ctx, `SELECT fortress_id, character_id, kills, deaths FROM siege_record`)
	if err != nil {
		return nil, nil, fmt.Errorf("siege: reading the records: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.Fortress, &r.Character, &r.Kills, &r.Deaths); err != nil {
			return nil, nil, fmt.Errorf("siege: reading a record: %w", err)
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("siege: reading the records: %w", err)
	}
	hurt, err := c.QueryContext(ctx, `SELECT fortress_id, guild_id, damage FROM siege_heart`)
	if err != nil {
		return nil, nil, fmt.Errorf("siege: reading the heart's damage: %w", err)
	}
	defer hurt.Close()
	for hurt.Next() {
		var d Damage
		if err := hurt.Scan(&d.Fortress, &d.Guild, &d.Sum); err != nil {
			return nil, nil, fmt.Errorf("siege: reading the heart's damage: %w", err)
		}
		heart = append(heart, d)
	}
	return records, heart, hurt.Err()
}

// ClearBattles implements Store.
func (s *SQLStore) ClearBattles(ctx context.Context) error {
	if _, err := txn.Conn(ctx, s.db).ExecContext(ctx, `DELETE FROM siege_record; DELETE FROM siege_heart; DELETE FROM siege_built`); err != nil {
		return fmt.Errorf("siege: forgetting a war: %w", err)
	}
	return nil
}
