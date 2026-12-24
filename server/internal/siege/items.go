package siege

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
)

// Round 1064: the items a guild uses in its war (docs/protocol/siege.md, "Using
// the made items"): their rules, and what a use of one carries.

// ItemKind is a fortress item's sort.
type ItemKind uint8

const (
	NotAnItem    ItemKind = iota
	ItemTablet            // 3/3/3/6 calls a guard for the war
	ItemFlag              // 3/3/3/9
	ItemManual            // 3/3/3/8 builds a barricade or a headquarters
	ItemRepair            // 3/3/1/10
	ItemBomb              // 3/3/6/2
	ItemSentinel          // 3/3/3/7 posts a guard in peace
	ItemScroll            // 3/3/3/11 calls a monster, a fight for the holder's own
)

// ItemKindOf tells a fortress item by its TypeIDs.
func ItemKindOf(t1, t2, t3, t4 int) ItemKind {
	if t1 != 3 || t2 != 3 {
		return NotAnItem
	}
	switch [2]int{t3, t4} {
	case [2]int{3, 6}:
		return ItemTablet
	case [2]int{3, 7}:
		return ItemSentinel
	case [2]int{3, 8}:
		return ItemManual
	case [2]int{3, 9}:
		return ItemFlag
	case [2]int{3, 11}:
		return ItemScroll
	case [2]int{1, 10}:
		return ItemRepair
	case [2]int{6, 2}:
		return ItemBomb
	}
	return NotAnItem
}

// Why an item cannot be used, the codes of the use answer.
const (
	ErrUseTarget     uint16 = 3
	ErrUseWrongFort  uint16 = 0x18d7
	ErrUseTooFar     uint16 = 0x18d8
	ErrUseBlocked    uint16 = 0x18d9
	ErrUseOutside    uint16 = 0x18e1
	ErrUseOnlyWar    uint16 = 0x18e2
	ErrUseOnlyAttack uint16 = 0x18e3
	ErrUseNotHolder  uint16 = 0x18e5
	ErrUsePosition   uint16 = 0x18e6
	ErrUseUnknown    uint16 = 0x18e7
	ErrUseHasCamp    uint16 = 0x18e8
	ErrUseKitTooFar  uint16 = 0x18ea
	ErrUseFriend     uint16 = 0x18ec
	ErrUseWrongThing uint16 = 0x18ed
	ErrUseOnlyPeace  uint16 = 0x18ee
	ErrUseTooMany    uint16 = 0x18ef
	ErrUseBuilt      uint16 = 0x18f1
	ErrUseOccupied   uint16 = 0x18f4
)

// TextNotAllowed answers a blow with a siege weapon by somebody without the
// position for it (0x3047, READ s:0x4f1130).
const TextNotAllowed = "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06"

// UseText is the client's text key for one of them.
func UseText(code uint16) string {
	switch code {
	case ErrUseOutside:
		return "UIIT_STT_FORT_ITEMUSE_ERROR_FORTIN"
	case ErrUseOnlyWar:
		return "UIIT_STT_FORT_ITEMUSE_ERROR_FORTPERIOD"
	case ErrUseOnlyAttack:
		return "UIIT_STT_FORT_ITEMUSE_ERROR_ONLY_ATTGUILD"
	case ErrUseNotHolder:
		return "UIIT_MSG_FORT_POSITION_GRANT_FAIL_05"
	case ErrUsePosition, ErrUseUnknown:
		return "UIIT_MSG_GUILDERR_PERMISSION_DENIED"
	case ErrUseHasCamp:
		return "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_NOTBUILD"
	case ErrUseTarget:
		return "UIIT_SKILL_USE_FAIL_NONESELECTETARGET"
	case ErrUseFriend, ErrUseWrongThing:
		return "UIIT_SKILL_USE_FAIL_WRONGTARGET"
	case ErrUseOnlyPeace:
		return "UIIT_MSG_FORT_SCROLL_FAIL"
	case ErrUseTooMany:
		return "UIIT_MSG_FORT_ITEMUSE_ERR_NUMLIMIT"
	case ErrUseBuilt:
		return "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_ALREADY_BUILD"
	}
	return "UIIT_MSG_FORT_NOT_USE_ITEM"
}

// How long what an item leaves on the ground stays (READ s:0x4ccf20).
const (
	FlagTime  = 120 * time.Second
	GuardTime = 1200 * time.Second
)

// CalledCode is the object a call brings: the named line's one of the caller's
// level (READ s:0x4a2ce0; the names end in the level, "_001").
func CalledCode(code string, level int) string {
	line := LineOf(code)
	if line == code {
		return code
	}
	return fmt.Sprintf("%s_%03d", line, max(level, 1))
}

// LineOf is a guard's code without its level.
func LineOf(code string) string {
	if i := strings.LastIndexByte(code, '_'); i >= 0 {
		return code[:i]
	}
	return code
}

// Limits are the most posted guards and barricades a fortress takes (READ
// siegefortress, columns 8 and 9).
func Limits(fortress int64) (guards, barricades int) {
	if fortress == BanditFortress {
		return 15, 20
	}
	return 30, 25
}

// BanditFortress is the smallest one.
const BanditFortress int64 = 6

// MayUse reports a guild position an item allows. mask is the item's: 1 the
// commander, 2 the deputy, 4 the battle manager, 0 for anybody.
func MayUse(mask uint32, position uint8, leader bool) bool {
	if leader {
		position |= SiegeCommander
	}
	return mask == 0 || mask&uint32(position) != 0
}

// Place is where an item is put down: a point, or a structure's place.
type Place struct {
	Fortress int64
	Region   uint16
	X, Y, Z  float32
	Zone     int
}

var errShortPlace = errors.New("siege: a short place")

// DecodePoint reads {u32 fortress, u16 region, f32 x, y, z} (READ c:0x796660).
func DecodePoint(b []byte) (Place, error) {
	if len(b) < 18 {
		return Place{}, errShortPlace
	}
	f := func(i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[i:])) }
	p := Place{Fortress: int64(binary.LittleEndian.Uint32(b)), Region: binary.LittleEndian.Uint16(b[4:]), X: f(6), Y: f(10), Z: f(14)}
	for _, v := range []float32{p.X, p.Y, p.Z} {
		if v != v || v < -10000 || v > 10000 {
			return Place{}, errShortPlace
		}
	}
	return p, nil
}

// DecodeSite reads {u32 fortress, u32 structure}.
func DecodeSite(b []byte) (Place, error) {
	if len(b) < 8 {
		return Place{}, errShortPlace
	}
	return Place{Fortress: int64(binary.LittleEndian.Uint32(b)), Zone: int(binary.LittleEndian.Uint32(b[4:]))}, nil
}

// AppendObject appends a flag's spawn record (READ c:0x9c70e0, the client's
// CICGuard): an NPC's record, then u32 guild and the guild's name.
func AppendObject(out []byte, s *Struct, body npcspawn.Record, guildName string) []byte {
	out = npcspawn.AppendRecord(out, body)
	out = binary.LittleEndian.AppendUint32(out, uint32(s.Guild))
	out = binary.LittleEndian.AppendUint16(out, uint16(len(guildName)))
	out = append(out, guildName...)
	// OURS: the health, which the original's client asks for at the click.
	return binary.LittleEndian.AppendUint32(out, uint32(s.HP))
}

// InfoGuards is OURS: whose the called guards are.
const InfoGuards byte = 0x82

// GuardRow is one called guard.
type GuardRow struct {
	ID    int64
	Guild int64
	Name  string
}

// EncodeGuards is OpInfo kind InfoGuards: {u8 n, n x {u32 monster, u32 guild,
// guild's name}}.
func EncodeGuards(rows []GuardRow) []byte {
	b := []byte{InfoGuards, byte(len(rows))}
	for _, r := range rows {
		b = binary.LittleEndian.AppendUint32(b, uint32(r.ID))
		b = binary.LittleEndian.AppendUint32(b, uint32(r.Guild))
		b = binary.LittleEndian.AppendUint16(b, uint16(len(r.Name)))
		b = append(b, r.Name...)
	}
	return b
}
