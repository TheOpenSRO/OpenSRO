package refdata

import "math/rand"

// DropRollScale is the denominator the engine rolls against for every drop
// decision: 1,000,000.
//
// RECOVERED. `CRefDropData__AddAssignedItemDrop` builds its roll from two
// rand() calls because MSVC's rand() yields only 15 bits, then takes it modulo
// a literal 1,000,000 (`mov ecx,0xf4240`) and compares against the ratio scaled
// by the same figure (`fmul QWORD ds:0xb45bc0` = 1000000.0, a double):
//
//	roll = (rand()<<15 | rand()) % 1000000       // [0, 999999]
//	if (roll <= ratio * 1000000.0) { ... }
//
// The group roll in RefItemDrop::FUN_00724e30 uses the identical scale for
// SelectRatio, which is what establishes that both ratios are fractions on one
// common scale rather than two differently-encoded numbers.
const DropRollScale = 1000000

// rollBelow reports whether a fresh per-million roll lands at or below ratio.
// Split out so both drop paths share exactly one rounding rule.
//
// The comparison is `<=` against a roll in [0, 999999], which is the engine's
// own and is very slightly generous: a ratio of 0 still fires when the roll is
// 0, one chance in a million. That is reproduced rather than corrected, because
// the point of this file is to match the engine, and a caller that wants "never"
// should not have the row at all.
func rollBelow(rnd *rand.Rand, ratio float64) bool {
	if ratio >= 1 {
		return true
	}
	if ratio < 0 {
		return false
	}
	return int64(rnd.Intn(DropRollScale)) <= int64(ratio*DropRollScale)
}

// RollAssignedDrop returns how many item instances one assigned-drop row
// produces for a single kill.
//
// The engine's shape, not a simplification of it: pick an attempt count in
// [DropAmountMin, DropAmountMax], then roll DropRatio independently that many
// times and count the successes. A row with 1..3 attempts at a 10% ratio
// therefore yields nothing most kills and three items rarely -- which is not
// what "roll once, then pick a quantity in 1..3" produces.
//
// rnd may be nil, in which case the global source is used.
func (d MonsterDrop) RollAssignedDrop(rnd *rand.Rand) int {
	if rnd == nil {
		rnd = rand.New(rand.NewSource(rand.Int63()))
	}
	lo, hi := d.DropAmountMin, d.DropAmountMax
	if hi < lo {
		lo, hi = hi, lo
	}
	if hi <= 0 {
		return 0
	}
	if lo < 0 {
		lo = 0
	}
	attempts := lo
	if hi > lo {
		attempts += rnd.Intn(hi - lo + 1)
	}

	hits := 0
	for i := 0; i < attempts; i++ {
		if rollBelow(rnd, d.DropRatio) {
			hits++
		}
	}
	return hits
}

// RollGroupDrop is one group row's kill (RefItemDrop::FUN_00724e30, READ,
// round 1028): DropRatio is rolled once for the row, then a count in
// [DropAmountMin, DropAmountMax] is drawn in full. Each draw takes an entry
// evenly and keeps it with its SelectRatio; a miss draws again without using up
// the count. Overlap takes a drawn entry off the list, so it comes once.
//
// OURS: entries that can never be kept (nil, or a SelectRatio of 0) are left out,
// and a row stops when its list is empty, where the engine would divide by 0.
//
// rnd may be nil, in which case the global source is used.
func (d MonsterDrop) RollGroupDrop(entries []*DropGroupEntry, rnd *rand.Rand) []*DropGroupEntry {
	if rnd == nil {
		rnd = rand.New(rand.NewSource(rand.Int63()))
	}
	if !rollBelow(rnd, d.DropRatio) {
		return nil
	}
	lo, hi := max(0, min(d.DropAmountMin, d.DropAmountMax)), max(d.DropAmountMin, d.DropAmountMax)
	if hi <= 0 {
		return nil
	}
	left := make([]*DropGroupEntry, 0, len(entries))
	for _, e := range entries {
		if e != nil && e.SelectRatio > 0 {
			left = append(left, e)
		}
	}
	var out []*DropGroupEntry
	for n := lo + rnd.Intn(hi-lo+1); n > 0 && len(left) > 0; {
		i := rnd.Intn(len(left))
		if !rollBelow(rnd, left[i].SelectRatio) {
			continue
		}
		out = append(out, left[i])
		if d.Overlap {
			left = append(left[:i], left[i+1:]...)
		}
		n--
	}
	return out
}
