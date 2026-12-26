package siege

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1062: a fortress's structures between the wars (docs/protocol/siege.md,
// "Repair and upgrade").

// BattleAideInteraction is the battle aide's interaction id.
const BattleAideInteraction byte = 0x19

// The battle aide's commands.
const (
	CmdUpgrade  byte = 0x0b // {u32 fortress, u32 structure, u8 class}
	CmdRepair   byte = 0x0c // {u32 fortress, u32 structure, u32}
	CmdUpgrades byte = 0x18 // {u32 fortress}
)

// Their refusals (READ s:0x634350, s:0x634950, s:0x4cfd50).
const (
	ErrUpgradeUnknown = 0x2821
	ErrUpgradeCannot  = 0x2824
	ErrUpgradeClass   = 0x2823
	ErrRepairUnknown  = 0x2825
	ErrRepairGold     = 0x2830
	ErrRepairWhole    = 0x2831
	ErrUpgradeRank    = 0x2833
	ErrUpgradeLevel   = 0x2834
	ErrUpgradeGold    = 0x2835
	ErrUpgradeGP      = 0x2836
	ErrUpgradeEarly   = 0x2837
	ErrUpgradeDamaged = 0x2839
)

// The guild positions that may upgrade (READ s:0x5cffb0, s:0x5cffd0).
const (
	SiegeCommander     uint8 = 1
	SiegeDeputy        uint8 = 2
	SiegeBattleManager uint8 = 4
	SiegeEngineer      uint8 = 0x20
)

// The most gold a repair costs and the most health it gives (READ s:0x4cfd50).
const (
	repairMaxGold = 100_000_000
	repairMaxHP   = 4_000_000
)

// RepairPrice is what making a structure whole costs, full being the price of
// all of maxHP. ok is false for one that is whole, or too big to repair. A
// broken one's first point is free.
func RepairPrice(full int64, hp, maxHP int) (gold int64, ok bool) {
	missing := maxHP - max(hp, 1)
	if missing < 1 || missing > repairMaxHP {
		return 0, false
	}
	rate := max(float64(full)/float64(maxHP), 1)
	return min(int64(math.RoundToEven(rate*float64(missing))), repairMaxGold), true
}

// UpgradeWait is how long until a structure built at made may be upgraded.
func UpgradeWait(made time.Time, minutes int, now time.Time) time.Duration {
	if made.IsZero() {
		return 0
	}
	return max(made.Add(time.Duration(minutes)*time.Minute).Sub(now), 0)
}

// EncodeUpgraded answers CmdUpgrade.
func EncodeUpgraded(fortress int64, id int, class uint8) []byte {
	return append(appendID(appendID([]byte{CmdUpgrade, 1}, fortress), int64(id)), class)
}

// EncodeRepaired answers CmdRepair with the structure's health.
func EncodeRepaired(fortress int64, id, hp int) []byte {
	return appendID(appendID(appendID([]byte{CmdRepair, 1}, fortress), int64(id)), int64(hp))
}

// Wait is how long a structure's next upgrade has to wait.
type Wait struct {
	ID   int
	Left time.Duration
}

// EncodeUpgrades answers CmdUpgrades (READ s:0x634850, s:0x61e000): u32
// fortress, u8 count, then each structure's u32 id and u32 time left. OURS: the
// time is in seconds.
func EncodeUpgrades(fortress int64, waits []Wait) []byte {
	b := append(appendID([]byte{CmdUpgrades, 1}, fortress), byte(len(waits)))
	for _, w := range waits {
		b = appendID(b, int64(w.ID))
		b = binary.LittleEndian.AppendUint32(b, uint32(math.Ceil(w.Left.Seconds())))
	}
	return b
}

// Saved is a structure's lasting state, _SiegeFortressStruct's row.
type Saved struct {
	Fortress int64
	ID       int
	Code     string // its object at its upgrade level
	HP       int
	State    uint16
	Made     time.Time // of its last upgrade, zero for none
}

// SavedStructs implements Store.
func (m *MemStore) SavedStructs(context.Context) ([]Saved, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Saved, 0, len(m.structs))
	for _, s := range m.structs {
		out = append(out, s)
	}
	return out, nil
}

// SaveStruct implements Store.
func (m *MemStore) SaveStruct(_ context.Context, s Saved) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.structs == nil {
		m.structs = map[[2]int64]Saved{}
	}
	m.structs[[2]int64{s.Fortress, int64(s.ID)}] = s
	return nil
}

// SavedStructs implements Store.
func (s *SQLStore) SavedStructs(ctx context.Context) ([]Saved, error) {
	rows, err := txn.Conn(ctx, s.db).QueryContext(ctx, `SELECT fortress_id, structure_id, code, hp, state, made FROM siege_struct`)
	if err != nil {
		return nil, fmt.Errorf("siege: reading the structures: %w", err)
	}
	defer rows.Close()
	var out []Saved
	for rows.Next() {
		var v Saved
		var made int64
		if err := rows.Scan(&v.Fortress, &v.ID, &v.Code, &v.HP, &v.State, &made); err != nil {
			return nil, fmt.Errorf("siege: reading a structure: %w", err)
		}
		if made != 0 {
			v.Made = time.Unix(made, 0)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveStruct implements Store.
func (s *SQLStore) SaveStruct(ctx context.Context, v Saved) error {
	var made int64
	if !v.Made.IsZero() {
		made = v.Made.Unix()
	}
	return s.exec(ctx, ErrNoFortress, `INSERT INTO siege_struct (fortress_id, structure_id, code, hp, state, made) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (fortress_id, structure_id) DO UPDATE SET code = $3, hp = $4, state = $5, made = $6`, v.Fortress, v.ID, v.Code, v.HP, int(v.State), made)
}

// InfoStructs lists a fortress's structures, for the battle aide's map.
const InfoStructs byte = 0x0f

// StructRow is one structure of the list.
type StructRow struct {
	ID     int
	Object uint32 // its RefObjID
	HP     int
	State  uint16
	Guild  string // whose camp it is
}

// EncodeStructs is OpInfo's list of a fortress's structures (READ c:0x895bb0):
// {u32 fortress, u8 count, count x {u32 structure, u32 object, u32 health, u16
// state, u8 named}}. A named one, a guild's camp, has its name behind it.
func EncodeStructs(fortress int64, rows []StructRow) []byte {
	b := append(appendID([]byte{InfoStructs}, fortress), byte(len(rows)))
	for _, r := range rows {
		b = binary.LittleEndian.AppendUint32(b, uint32(r.ID))
		b = binary.LittleEndian.AppendUint32(b, r.Object)
		b = binary.LittleEndian.AppendUint32(b, uint32(r.HP))
		b = binary.LittleEndian.AppendUint16(b, r.State)
		if r.Guild == "" {
			b = append(b, 0)
		} else {
			b = appendString(append(b, 1), r.Guild)
		}
	}
	return b
}
