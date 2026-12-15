// Package rates holds the server's configurable gain multipliers, recovered
// from the game server's own config loader rather than invented.
//
// CMainProcess::FUN_00427050 reads a block of named knobs at startup and turns
// each into a float multiplier. Every one follows the same three-step shape:
//
//	value = atol(configString) / 100.0     // the setting is a PERCENTAGE
//	if (value < 1.0)  value = 1.0          // "system default" branch
//	if (value >= cap) value = cap          // clamped at a per-knob ceiling
//
// so a setting of 100 means 1x, 250 means 2.5x, and anything below 100 is
// ignored in favour of 1x. The four gain globals are also statically
// initialised to 0x3f800000 (1.0f) before the config is read, which is an
// independent confirmation of the default. (HwanGainFactor is the exception,
// below.)
//
// **Rates below 1x are impossible.** The floor is not a clamp on bad input, it
// is the engine's design: the `< 1.0` branch is the one that logs
// "<knob>: system default". A server cannot be configured slower than retail.
//
// The knob names below are the game's own strings, and the engine's caps are
// the constants each comparison loads (all `fld DWORD`, so float32):
//
//	ExpRatio            cap 2.5   (0xb45b90)   -> 0xc82518
//	ExpRatioParty       cap 2.5   (0xb45b90)   -> 0xc8251c
//	DropItemRatio       cap 3.0   (0xb45b84)   -> 0xc82520
//	DropGoldAmountCoef  cap 2.5   (0xb45b90)   -> 0xc82524
//	HwanGainFactor      cap 10.0  (0xb45b44)   -> 0xc82528
//
// Round 904 (OURS): OpenSRO raises the first four caps to MaxRatio, 100x
// then, 1000x since v0.1.676 (the user: "the experience/sp rate increase
// should probably go up to at least 1000x").
// The engine's caps are a choice of the original's operators, not a limit of
// the arithmetic: the factor is a float32 multiplier applied once to a kill's
// EXP, SP and gold (vslot_420, 0x4ea892..; DropGoldAmountCoef in the gold
// roll), and OpenSRO does that arithmetic in int64/float64 (leveldata.
// ApplyRateBonusSP, the gold in session/combat.go). MaxRatio keeps the
// product exact: the largest kill reward the reference tables can hold, an
// int32, times 1000 is about 2^41, far below float64's 2^53 of exact
// integers and int64's 2^63 (TestMaxRatioCannotOverflow). The engine's own
// caps stay below as the Engine* constants, for the record. The floor at 1x
// is unchanged.
//
// Round 904 (OURS) also adds a separate SP rate, OPENSRO_SP_RATIO and
// OPENSRO_SP_RATIO_PARTY. The engine has none: vslot_420 multiplies the SP by
// the same ExpRatio / ExpRatioParty as the EXP. Unset (0) keeps exactly that,
// so the default is the engine's coupling.
//
// The same loader reads three more (round 258): PCSpeedRatio (0xc8253c, cap
// 3.0, multiplies the player's speed params in GObjPC_InitStats when it is not
// 1), MONSTER_AGGRO_LINK_DECREASE_RATIO (0xc8252c, default 0.5 with no floor;
// ai.AggroLinkDecreaseRatio) and GiantMonster_SpawnRatio (0xc82538, u16, 0 ->
// 14), plus boolean switches.
//
// HwanGainFactor is a knob with no consumer. Its pre-config value is 100.0
// (0xb45e10), which the clamp turns into 10.0, and NO instruction outside the
// loader reads 0xc82528 -- the berserk earn (internal/berserk) never multiplies
// by it. It is kept here as the engine's own vocabulary; nothing applies it,
// and nothing should.
//
// OpenSRO reads them from the environment (or the matching flags), under the
// game's own names with an OPENSRO_ prefix. The live values are held by
// internal/settings, which a running server reads on every use.
package rates

import (
	"strconv"
)

// The engine's per-knob ceilings, each read out of the comparison in the
// config loader. OpenSRO does not clamp at these since round 904 (MaxRatio).
const (
	EngineMaxExpRatio       = 2.5
	EngineMaxPartyExpRatio  = 2.5
	EngineMaxDropItemRatio  = 3.0
	EngineMaxGoldRatio      = 2.5
	EngineMaxHwanGainFactor = 10.0
)

// The ceilings OpenSRO applies (round 904, OURS: see the package comment).
const (
	// MaxRatio is the ceiling of the EXP, party EXP, SP, drop and gold
	// knobs: 1000x, a setting of 100000.
	MaxRatio = 1000.0
	// MaxHwanGainFactor is the engine's own; nothing applies the knob.
	MaxHwanGainFactor = EngineMaxHwanGainFactor

	// MinRatio is the floor every knob shares. It is the "system default"
	// branch, not an input guard: a value below it is replaced by it.
	MinRatio = 1.0
)

// Rates is one resolved set of multipliers.
type Rates struct {
	// Exp multiplies a kill's experience for a character NOT in a party.
	Exp float64
	// PartyExp multiplies it for a character who IS in a party. The engine
	// picks one or the other -- `fVar1 = ExpRatio; if (pc[0x72e] != 0) fVar1 =
	// ExpRatioParty;` in GObjPC_ReceiveKillReward -- so they are alternatives
	// and are never multiplied together.
	PartyExp float64
	// SP and PartySP multiply a kill's skill experience (OURS, round 904).
	// 0 is "follow the EXP knob", the engine's own coupling, and the default.
	SP      float64
	PartySP float64
	// DropItem multiplies drop chances. Carried for completeness; OpenSRO's
	// loot is still its own table, so nothing applies this yet.
	DropItem float64
	// Gold multiplies a kill's gold.
	Gold float64
	// HwanGain is the HwanGainFactor knob. The engine loads it and never
	// reads it (see the package comment), so nothing applies it here either.
	HwanGain float64
}

// Default is every knob at 1x -- what the engine uses before any config is
// read, and what it falls back to for an unset or too-small setting -- and
// the SP following the EXP.
func Default() Rates {
	return Rates{Exp: 1, PartyExp: 1, DropItem: 1, Gold: 1, HwanGain: 1}
}

// Resolve applies the engine's own three steps to one raw setting, a
// percentage: unset, malformed and below-100 values are 1x, values at or
// above the ceiling are the ceiling.
func Resolve(raw string, cap float64) float64 {
	if raw == "" {
		return MinRatio
	}
	// The engine uses atol, which stops at the first non-digit and yields 0
	// for nonsense -- and 0/100 is below the floor, so nonsense lands on the
	// default. ParseInt's error path reaches the same place.
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return MinRatio
	}
	v := float64(n) / 100
	if v < MinRatio {
		return MinRatio
	}
	if v >= cap {
		return cap
	}
	return v
}

// ResolveFollow is Resolve for a knob whose unset value means "follow
// another" (the SP knobs): "" is 0; anything else resolves as Resolve does.
func ResolveFollow(raw string, cap float64) float64 {
	if raw == "" {
		return 0
	}
	return Resolve(raw, cap)
}

// The variables cmd/server reads (serverrules.go: each knob's flag defaults
// to its variable), under the game's own knob names.
const (
	EnvExp      = "OPENSRO_EXP_RATIO"
	EnvPartyExp = "OPENSRO_EXP_RATIO_PARTY"
	EnvSP       = "OPENSRO_SP_RATIO"
	EnvPartySP  = "OPENSRO_SP_RATIO_PARTY"
	EnvDropItem = "OPENSRO_DROP_ITEM_RATIO"
	EnvGold     = "OPENSRO_DROP_GOLD_AMOUNT_COEF"
	EnvHwanGain = "OPENSRO_HWAN_GAIN_FACTOR"
)

// FromRaw resolves every knob from its raw percentage (the flag or the env
// value). Unset, malformed and too-small values all resolve to 1x, exactly as
// the engine's "system default" branch does; the SP knobs resolve to 0
// (follow the EXP) when unset.
func FromRaw(exp, partyExp, sp, partySP, dropItem, gold, hwan string) Rates {
	return Rates{
		Exp:      Resolve(exp, MaxRatio),
		PartyExp: Resolve(partyExp, MaxRatio),
		SP:       ResolveFollow(sp, MaxRatio),
		PartySP:  ResolveFollow(partySP, MaxRatio),
		DropItem: Resolve(dropItem, MaxRatio),
		Gold:     Resolve(gold, MaxRatio),
		HwanGain: Resolve(hwan, MaxHwanGainFactor),
	}
}

// ExpFor returns the multiplier a kill's experience takes, choosing between the
// solo and party knobs the way GObjPC_ReceiveKillReward does.
func (r Rates) ExpFor(inParty bool) float64 {
	if inParty {
		return r.PartyExp
	}
	return r.Exp
}

// SPFor returns the multiplier a kill's skill experience takes: the SP knob
// for the receiver's case when it is set, else the EXP knob ExpFor picks --
// the engine's coupling (vslot_420 applies one factor to both).
func (r Rates) SPFor(inParty bool) float64 {
	v := r.SP
	if inParty {
		v = r.PartySP
	}
	if v == 0 {
		return r.ExpFor(inParty)
	}
	return v
}
