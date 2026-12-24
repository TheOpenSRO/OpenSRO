package siege

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1063: what a fortress's blacksmith and trainer make for the guild that
// holds it (docs/protocol/siege.md, "The blacksmith").

// The two makers' interaction ids.
const (
	SmithInteraction   byte = 0x1a
	TrainerInteraction byte = 0x1b
)

// The blacksmith's commands. The trainer's are the same, CmdTrainer further.
const (
	CmdForgeInfo    byte = 0x0d // {u32 fortress}
	CmdForgeOrder   byte = 0x0e // {u32 fortress, u32 item, u16 count}
	CmdForgeCancel  byte = 0x0f // {u32 fortress, u32 item}
	CmdForgeCollect byte = 0x10 // {u32 fortress, u32 item, u16 count}
	CmdTrainer      byte = 4
)

// Their refusals (READ s:0x632660, s:0x632e50, s:0x633170).
const (
	ErrForgeBusy     = 0x280a
	ErrForgeCount    = 0x2816
	ErrForgeRank     = 0x2817
	ErrForgeEmpty    = 0x2819
	ErrForgeNotReady = 0x281a
	ErrForgeTooMany  = 0x281b
	ErrForgeNoRoom   = 0x281c
)

// The guild positions that order from the blacksmith and from the trainer: the
// production and the training administrator (READ s:0x63276c, s:0x632b5c).
const (
	SiegeProducer     uint8 = 8
	SiegeTrainerAdmin uint8 = 0x10
)

// MaxForgeCount is the most pieces one order makes.
const MaxForgeCount = 20

// producerRate is what a guild with the maker's administrator pays and waits
// (READ s:0xb45b60).
const producerRate = float64(float32(0.85))

// ForgeItem is one thing a fortress makes, and what a piece takes.
type ForgeItem struct {
	Fortress, Item int64
	Gold, GP       int64
	Minutes        int
}

// Price is what count pieces take. admin: the guild has the maker's
// administrator.
func (i ForgeItem) Price(count int, admin bool) (gold, gp int64, takes time.Duration) {
	rate := 1.0
	if admin {
		rate = producerRate
	}
	of := func(n int64) int64 { return int64(rate * float64(n*int64(count))) }
	return of(i.Gold), of(i.GP), time.Duration(of(int64(i.Minutes)*60)) * time.Second
}

// Order is what one of a fortress's makers has in hand; Count is 0 for nothing.
type Order struct {
	Fortress int64
	Trainer  bool
	Item     int64
	Count    int
	Ready    time.Time
}

// Left is the time until o is ready.
func (o Order) Left(now time.Time) time.Duration { return max(o.Ready.Sub(now), 0) }

func (o Order) cmd(cmd byte) byte {
	if o.Trainer {
		return cmd + CmdTrainer
	}
	return cmd
}

func (o Order) head(cmd byte) []byte { return appendID([]byte{o.cmd(cmd), 1}, o.Fortress) }

func (o Order) seconds(now time.Time) uint64 { return uint64(math.Ceil(o.Left(now).Seconds())) }

// EncodeForgeInfo answers CmdForgeInfo (READ s:0x6324a0, s:0x61dc20): u32
// fortress, u8 1, u32 item, u16 count, u8 ready, u64 seconds left; or u8 0.
func EncodeForgeInfo(o Order, now time.Time) []byte {
	b := o.head(CmdForgeInfo)
	if o.Count == 0 {
		return append(b, 0)
	}
	b = binary.LittleEndian.AppendUint16(appendID(append(b, 1), o.Item), uint16(o.Count))
	ready := byte(0)
	if o.Left(now) == 0 {
		ready = 1
	}
	return binary.LittleEndian.AppendUint64(append(b, ready), o.seconds(now))
}

// EncodeForgeOrdered answers CmdForgeOrder (READ s:0x6245de).
func EncodeForgeOrdered(o Order, now time.Time) []byte {
	b := binary.LittleEndian.AppendUint16(appendID(o.head(CmdForgeOrder), o.Item), uint16(o.Count))
	return binary.LittleEndian.AppendUint64(b, o.seconds(now))
}

// EncodeForgeCancelled answers CmdForgeCancel (READ s:0x624741).
func EncodeForgeCancelled(o Order) []byte { return appendID(o.head(CmdForgeCancel), o.Item) }

// EncodeForgeCollected answers CmdForgeCollect with the pieces handed over
// (READ s:0x62489d).
func EncodeForgeCollected(o Order, count int) []byte {
	return binary.LittleEndian.AppendUint16(appendID(o.head(CmdForgeCollect), o.Item), uint16(count))
}

type orderKey struct {
	fortress int64
	trainer  bool
}

// Order implements Store.
func (m *MemStore) Order(_ context.Context, fortress int64, trainer bool) (Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o, ok := m.orders[orderKey{fortress, trainer}]; ok {
		return o, nil
	}
	return Order{Fortress: fortress, Trainer: trainer}, nil
}

// SaveOrder implements Store.
func (m *MemStore) SaveOrder(_ context.Context, o Order) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.orders == nil {
		m.orders = map[orderKey]Order{}
	}
	if k := (orderKey{o.Fortress, o.Trainer}); o.Count > 0 {
		m.orders[k] = o
	} else {
		delete(m.orders, k)
	}
	return nil
}

// Order implements Store.
func (s *SQLStore) Order(ctx context.Context, fortress int64, trainer bool) (Order, error) {
	o := Order{Fortress: fortress, Trainer: trainer}
	var ready int64
	err := txn.Conn(ctx, s.db).QueryRowContext(ctx, `SELECT item_id, count, ready FROM siege_order WHERE fortress_id = $1 AND trainer = $2`, fortress, trainer).
		Scan(&o.Item, &o.Count, &ready)
	if errors.Is(err, sql.ErrNoRows) {
		return o, nil
	} else if err != nil {
		return o, fmt.Errorf("siege: reading an order: %w", err)
	}
	o.Ready = time.Unix(ready, 0)
	return o, nil
}

// SaveOrder implements Store.
func (s *SQLStore) SaveOrder(ctx context.Context, o Order) error {
	if o.Count <= 0 {
		return s.exec(ctx, nil, `DELETE FROM siege_order WHERE fortress_id = $1 AND trainer = $2`, o.Fortress, o.Trainer)
	}
	return s.exec(ctx, ErrNoFortress, `INSERT INTO siege_order (fortress_id, trainer, item_id, count, ready) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (fortress_id, trainer) DO UPDATE SET item_id = $3, count = $4, ready = $5`, o.Fortress, o.Trainer, o.Item, o.Count, o.Ready.Unix())
}
