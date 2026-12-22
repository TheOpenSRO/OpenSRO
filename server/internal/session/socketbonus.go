package session

// What the socket stones' passive skills do beyond the stats every buff has
// (round 1036). Each is a param one place in the engine reads; any skill that
// carries the run counts, not only a stone's. The block's damage return is in
// defense.go.

import "github.com/TheOpenSRO/OpenSRO/server/internal/buff"

// gainOf is a percent param's value, 0 when nothing gives it.
func gainOf(characterID int64, param int) float64 {
	t, ok := buffTotal(characterID, param)
	if !ok {
		return 0
	}
	return max(0, t.Apply(0))
}

// goldGain is a kill's gold with the killer's 'gdr' percent on it (READ,
// 0x4c40ea: the param over 100, added to the server's own gold rate's bonus).
func goldGain(characterID, gold int64) int64 {
	if gold <= 0 {
		return gold
	}
	return gold + int64(float64(gold)*gainOf(characterID, buff.ParamGoldGain)/100)
}

// skillExpGain is what 'spi' adds to an award of sp skill experience, at most
// as much again (READ, CGObjPC::vslot_420 0x4ea94c..0x4ea98f: whole percent,
// capped at 100, of the award before its rate bonus).
func skillExpGain(characterID, sp int64) int64 {
	if sp <= 0 {
		return 0
	}
	return sp * min(100, int64(gainOf(characterID, buff.ParamSkillExpGain))) / 100
}

// berserkExtra is 'hwit': seconds added to a berserk as it starts (READ,
// 0x515c68).
func berserkExtra(characterID int64) int {
	return int(gainOf(characterID, buff.ParamBerserkTime))
}

// manaSaved is a cast's cost after 'msr' {chance, percent}: rand() % 100
// under the chance takes the percent off (READ, 0x58347f, 0x585989,
// 0x586a63). The cast is refused on the whole cost, before this.
func manaSaved(characterID int64, cost int) int {
	if cost <= 0 {
		return cost
	}
	chance := gainOf(characterID, buff.ParamManaSave)
	if chance <= 0 {
		return cost
	}
	damageRollMu.Lock()
	roll := damageRollNG.Intn(100)
	damageRollMu.Unlock()
	if float64(roll) >= chance {
		return cost
	}
	return max(0, cost-int(float64(cost)*gainOf(characterID, buff.ParamManaSavePct)/100))
}
