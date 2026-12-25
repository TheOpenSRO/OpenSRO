package siege

import (
	"encoding/binary"
	"time"
)

// OpCommand is the fortress NPCs' request {u32 npc, u8 command, ...}; its
// answer is ResponseOpcode {u8 command, u8 1, ...} or {u8 command, u8 2,
// u16 code} (READ s:0x519e60, c:0x878b40).
const OpCommand uint16 = 0x705e

// OpInfo carries the fortresses' news, its first byte the kind (READ
// c:0x895bb0).
const OpInfo uint16 = 0x385f

// OpInfo's kinds this server sends.
const (
	InfoList     byte = 0
	InfoWarStart byte = 2
	InfoWarEnd   byte = 6
	InfoTaxRatio byte = 7
	// The minutes before the war's start and before its end (READ c:0x895bb0).
	InfoStartIn30 byte = 1
	InfoEndIn30   byte = 3
	InfoEndIn20   byte = 4
	InfoEndIn10   byte = 5
	InfoEndIn1    byte = 9
	// InfoTaken is a capture during the war, with the list's row of the holder.
	InfoTaken byte = 8
	// InfoDefenders is {u32 fortress, u8 n, n x u32 guild}: the guilds that
	// defend from a capture on (READ s:0x61ecf8).
	InfoDefenders byte = 0x10
	// InfoUnsealed is {u32 fortress}: every guard tower is down.
	InfoUnsealed byte = 0x0a
	// InfoRewarded tells the holder's people on the ground that the war paid.
	InfoRewarded byte = 0x13
	// InfoRewardLost is {u8 0}: the master's bag had no room for the item.
	InfoRewardLost byte = 0x14
	// InfoQuestLost, alone: a kill's item found no room. The client says nothing.
	InfoQuestLost byte = 0x18
	// InfoRequestAdded and InfoRequestRemoved are {u32 fortress, u8 as union}.
	InfoRequestAdded   byte = 0x0c
	InfoRequestRemoved byte = 0x0d
	// InfoNPCHired is {u32 fortress, u8 hired}, for the holder's guild.
	InfoNPCHired byte = 0x12
	InfoNotice   byte = 0x1a
	// The sign-up opens and closes.
	InfoRequestStart byte = 0x33
	InfoRequestEnd   byte = 0x34
	// InfoRates is OURS: the rates the reader pays, for the gates the client
	// places itself.
	InfoRates byte = 0x80
	// InfoGrounds is OURS: the regions of each fortress's ground.
	InfoGrounds byte = 0x81
)

// The commands of the fortress manager, interaction 0x17.
const (
	CmdTaxInfo     byte = 0
	CmdSetTaxRatio byte = 1
	CmdTaxCollect  byte = 2
	CmdNPCInfo     byte = 3
	CmdHireNPC     byte = 4
	CmdTimetable   byte = 5
	CmdRequestInfo byte = 6
	CmdRequest     byte = 7
	CmdUnrequest   byte = 8
	CmdNoticeRead  byte = 0x19
	CmdNoticeWrite byte = 0x1a
)

// The hired NPCs' bits (READ s:0x4c93d0).
const (
	HireBattleAide uint8 = 1
	HireSmith      uint8 = 2
	HireTrainer    uint8 = 4
	hireAll              = HireBattleAide | HireSmith | HireTrainer
)

// CanHire reports whether npc names NPCs there are. OURS: the original takes
// the gold for any bit.
func CanHire(npc uint8) bool { return npc != 0 && npc&^hireAll == 0 }

// MenuRole is what a fortress NPC's interactions ids need: the manager's want
// the fortress's holder, the others' the holder that hired them (hired, 0 for
// the manager's). ok is false for any other NPC (READ s:0x4c93d0).
func MenuRole(ids []byte) (hired uint8, ok bool) {
	for _, r := range []struct{ id, hired byte }{{ManagerInteraction, 0}, {0x19, HireBattleAide}, {0x1a, HireSmith}, {0x1b, HireTrainer}} {
		for _, id := range ids {
			if id == r.id {
				return r.hired, true
			}
		}
	}
	return 0, false
}

// OfficialInteraction is the fortress official's interaction id, who takes
// the sign-ups.
const OfficialInteraction byte = 0x18

// ManagerInteraction is the fortress manager's interaction id.
const ManagerInteraction byte = 0x17

// Hiring an NPC costs its guild's master gold and the guild GP (READ
// s:0x632100, s:0x61e330).
const (
	HireGold int64 = 30000
	HireGP   int64 = 3000
)

// Refusals the manager's commands answer beside fortress.go's.
const (
	ErrFailed         = 0x0002
	ErrNotFound       = 0x0003
	ErrUnknownCommand = 0x0005
	ErrNotOwner       = 0x2806
	ErrAlreadyHired   = 0x2809
	ErrNotEnoughGP    = 0x280e
	ErrWarRunning     = 0x2818
	ErrNoRequest      = 0x2813
	ErrRequestClosed  = 0x2814
	// ErrRequestElsewhere and ErrWithdrawElsewhere are another fortress's
	// official.
	ErrRequestElsewhere  = 0x283a
	ErrWithdrawElsewhere = 0x283b
	ErrNoticeTooLong     = 0x283f
)

// The period byte's bits (READ s:0x62ebe0).
const (
	PeriodWar     byte = 1
	PeriodRequest byte = 2
	PeriodTax     byte = 4
)

// Row is a fortress as the client shows it, with its holder's guild.
type Row struct {
	Fortress  int64
	Guild     string
	GuildID   int64
	Master    string
	Notice    string
	CrestRev  uint32
	UnionID   int64
	UnionCrst uint32
	// EntryWait and SealWait are the war's two waits, for the list.
	EntryWait, SealWait time.Duration
}

func appendID(b []byte, id int64) []byte { return binary.LittleEndian.AppendUint32(b, uint32(id)) }

func appendString(b []byte, s string) []byte {
	b = binary.LittleEndian.AppendUint16(b, uint16(len(s)))
	return append(b, s...)
}

func appendRow(b []byte, r Row) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(r.Fortress))
	b = appendString(b, r.Guild)
	b = binary.LittleEndian.AppendUint32(b, uint32(r.GuildID))
	b = appendString(b, r.Master)
	b = appendString(b, r.Notice)
	b = binary.LittleEndian.AppendUint32(b, r.CrestRev)
	b = binary.LittleEndian.AppendUint32(b, uint32(r.UnionID))
	b = binary.LittleEndian.AppendUint32(b, r.UnionCrst)
	return appendWait(appendWait(b, r.EntryWait), r.SealWait)
}

// EncodeTaken is OpInfo kind InfoTaken (READ s:0x61ea30; OURS: its fields in
// the list's order).
func EncodeTaken(r Row) []byte { return appendRow([]byte{InfoTaken}, r) }

// EncodeDefenders is OpInfo kind InfoDefenders.
func EncodeDefenders(fortress int64, guilds []int64) []byte {
	b := append(appendID([]byte{InfoDefenders}, fortress), byte(len(guilds)))
	for _, g := range guilds {
		b = appendID(b, g)
	}
	return b
}

// EncodeUnsealed is OpInfo kind InfoUnsealed.
func EncodeUnsealed(fortress int64) []byte { return appendID([]byte{InfoUnsealed}, fortress) }

// appendWait is a wait of the list: {u8 1, u32 seconds}, or {u8 0} without one
// (READ s:0x61d83a, s:0x61d892).
func appendWait(b []byte, wait time.Duration) []byte {
	if wait <= 0 {
		return append(b, 0)
	}
	return binary.LittleEndian.AppendUint32(append(b, 1), uint32((wait+time.Second-1)/time.Second))
}

// EncodeList is OpInfo kind 0, sent on entering the world: the fortresses with
// the attackers' wait outside and the heart's, the running periods and the
// reader's own fortress, 0 for none (READ s:0x62ebe0, s:0x61d540). OURS: part,
// the fortress whose war the reader's guild has a part in.
func EncodeList(rows []Row, periods byte, own, part int64) []byte {
	b := []byte{InfoList, byte(len(rows))}
	for _, r := range rows {
		b = appendRow(b, r)
	}
	b = append(b, periods)
	return appendID(appendID(b, own), part)
}

// EncodeTaxRatio is OpInfo kind 7, to everybody (READ s:0x61e970).
func EncodeTaxRatio(id int64, ratio int16) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{InfoTaxRatio}, uint32(id))
	return binary.LittleEndian.AppendUint16(b, uint16(ratio))
}

// EncodeNoticeChange is OpInfo kind 0x1a, to everybody: {u32 fortress, u32
// guild, str} (READ s:0x6232c0 case 5; the second word INFERRED the guild).
func EncodeNoticeChange(id, guildID int64, notice string) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{InfoNotice}, uint32(id))
	b = binary.LittleEndian.AppendUint32(b, uint32(guildID))
	return appendString(b, notice)
}

// EncodeTaxInfo is the answer to CmdTaxInfo (READ s:0x61da40).
func EncodeTaxInfo(f Fortress) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{CmdTaxInfo, 1}, uint32(f.ID))
	b = binary.LittleEndian.AppendUint16(b, uint16(f.TaxRatio))
	return binary.LittleEndian.AppendUint64(b, uint64(f.Tax))
}

// EncodeNotice is the answer to CmdNoticeRead (READ s:0x62f940).
func EncodeNotice(f Fortress) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{CmdNoticeRead, 1}, uint32(f.ID))
	return appendString(b, f.Notice)
}

// EncodeRefusal is a command refused.
func EncodeRefusal(cmd byte, code uint16) []byte {
	return binary.LittleEndian.AppendUint16([]byte{cmd, 2}, code)
}

// Levy is the tax on price at ratio percent; a negative ratio is a discount.
func Levy(price int64, ratio int16) int64 { return price * int64(ratio) / 100 }

// RatioFor is the ratio a payer meets at f: the holder's guild and its union
// pay none, but keep a discount (READ s:0x4862a0).
func RatioFor(f Fortress, ownGuildOrUnion bool) int16 {
	if f.TaxRatio > 0 && ownGuildOrUnion {
		return 0
	}
	return f.TaxRatio
}

// EncodeNPCHired is OpInfo kind 0x12 (READ s:0x620090).
func EncodeNPCHired(f Fortress) []byte {
	return append(binary.LittleEndian.AppendUint32([]byte{InfoNPCHired}, uint32(f.ID)), f.NPCHired)
}

// Rate is one fortress's rate for a payer.
type Rate struct {
	Fortress int64
	Percent  int16
}

// EncodeRates is OpInfo kind InfoRates: {u8 n, n x {u32 fortress, s16}}.
func EncodeRates(rates []Rate) []byte {
	b := []byte{InfoRates, byte(len(rates))}
	for _, r := range rates {
		b = binary.LittleEndian.AppendUint32(b, uint32(r.Fortress))
		b = binary.LittleEndian.AppendUint16(b, uint16(r.Percent))
	}
	return b
}

// Ground is a fortress's regions.
type Ground struct {
	Fortress int64
	Regions  []uint16
}

// EncodeGrounds is OpInfo kind InfoGrounds: {u8 n, n x {u32 fortress, u8 m, m x
// u16 region}}.
func EncodeGrounds(grounds []Ground) []byte {
	b := []byte{InfoGrounds, byte(len(grounds))}
	for _, g := range grounds {
		b = binary.LittleEndian.AppendUint32(b, uint32(g.Fortress))
		b = append(b, byte(len(g.Regions)))
		for _, r := range g.Regions {
			b = binary.LittleEndian.AppendUint16(b, r)
		}
	}
	return b
}

// EncodeRequestAdded is OpInfo kind 0x0c, to the guild that signed up (READ
// s:0x61e620).
func EncodeRequestAdded(r Request) []byte {
	b := appendID([]byte{InfoRequestAdded}, r.Fortress)
	if r.AsUnion {
		return append(b, 1)
	}
	return append(b, 0)
}

// EncodeRequestRemoved is OpInfo kind 0x0d, to the guild that withdrew (READ
// s:0x61e7e0).
func EncodeRequestRemoved(r Request) []byte {
	b := EncodeRequestAdded(r)
	b[0] = InfoRequestRemoved
	return b
}
