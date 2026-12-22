package alchemy

// The three socket operations (round 1036, docs/protocol/alchemy.md
// "Sockets"): CEnchant_SocketMaker, _SocketStoneInserter and
// _SocketStoneEraser. All READ. None of them can fail once its checks pass:
// the rate is the constant 100 (0x504d00).

import "github.com/TheOpenSRO/OpenSRO/server/internal/inventory"

// The 0x6cxx refusals (docs/protocol/error_codes.md names each).
const (
	ErrSocketInvalidSlot = 0x6c06 // a slot outside the bag
	ErrSocketNoItem      = 0x6c07 // nothing to work on
	ErrSocketNoMaterial  = 0x6c08 // no punching or removing tool in the bag
	ErrSocketAllMade     = 0x6c09 // every hole the item can have is made
	ErrSocketNotThisItem = 0x6c0a // the item takes no holes
	ErrSocketHoleMade    = 0x6c0b // this hole is made already
	ErrSocketSameStone   = 0x6c0c // the same stone sits in another hole
	ErrSocketNoHole      = 0x6c0d // this hole is not made
	ErrSocketWrongKind   = 0x6c0e // the stone does not suit the item
	ErrSocketHoleUsed    = 0x6c0f // a stone is in the hole
	ErrSocketItemLevel   = 0x6c10 // the item is below the stone
	ErrSocketHoleEmpty   = 0x6c11 // nothing to remove
	ErrSocketLoadedTwice = 0x6c12
	ErrSocketNotStuff    = 0x6c13 // not a socket stone
)

// What a stone's Param2 says it goes into (0x505150).
const (
	SocketForWeapon = 1
	SocketForArmor  = 2
)

// CanMakeHole is SocketMaker's checks (0x5045c0): maxHoles is the item's own
// count, itemdata column 156.
func CanMakeHole(s inventory.Sockets, maxHoles, hole int) int {
	maxHoles = min(maxHoles, inventory.MaxSockets)
	switch {
	case maxHoles <= 0:
		return ErrSocketNotThisItem
	case s.Count() >= maxHoles, hole < 0, hole >= maxHoles:
		return ErrSocketAllMade
	case s[hole].Made:
		return ErrSocketHoleMade
	}
	return Success
}

// CanInsertStone is SocketStoneInserter's checks in its order (0x504e00).
// itemLevel and stoneLevel are FUN_004775a0's values, SocketItemLevel.
func CanInsertStone(s inventory.Sockets, hole int, stone uint32, itemLevel, stoneLevel int, suits bool) int {
	if hole < 0 || hole >= inventory.MaxSockets || !s[hole].Made {
		return ErrSocketNoHole
	}
	if s[hole].Filled() {
		return ErrSocketHoleUsed
	}
	for _, h := range s {
		if h.Filled() && h.Stone == stone {
			return ErrSocketSameStone
		}
	}
	if itemLevel < stoneLevel {
		return ErrSocketItemLevel
	}
	if !suits {
		return ErrSocketWrongKind
	}
	return Success
}

// CanRemoveStone is SocketStoneEraser's check.
func CanRemoveStone(s inventory.Sockets, hole int) int {
	if hole < 0 || hole >= inventory.MaxSockets || !s[hole].Filled() {
		return ErrSocketHoleEmpty
	}
	return Success
}

// SocketStoneSuits is 0x505150: a weapon stone goes into a weapon (TypeID3 6,
// TypeID4 2..15), an armor stone into a chest piece (TypeID4 3 of the six
// armor kinds).
func SocketStoneSuits(stoneFor, typeID3, typeID4 int) bool {
	switch stoneFor {
	case SocketForWeapon:
		return typeID3 == 6 && typeID4 >= 2 && typeID4 <= 15
	case SocketForArmor:
		switch typeID3 {
		case 1, 2, 3, 9, 10, 11:
			return typeID4 == 3
		}
	}
	return false
}

// RollSocketLevel picks which of a stone's n levels it gives, 0-based
// (0x504fd9): it starts at the last and three rolls each lower it, so the
// highest level comes up once in n cubed.
func RollSocketLevel(n int, r Rand) int {
	at := n - 1
	for range 3 {
		at = min(at, r.Intn(n))
	}
	return at
}
