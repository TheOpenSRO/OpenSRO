package buff

// The stat writes of a buff, debuff or passive (round 785):
// ApplySkillParamsToChar (0x594ac0, READ) writes each stat code's values
// into the target's ParamKeeper keyed by the record, so the record's end
// removes them; FUN_004b2e60 / EvaluateParam (0x4b3740, READ) combine a
// param's entries as
//
//	value = S0 x (1 + S1/100) x M x S3/100
//
// S0 the flat (slot 0) sum, S1 the percent (slot 1) sum, M the product of
// (1 + e/100) over slot 2, S3 compounding from 100 -- then clamped to the
// registry's min/max. docs/protocol/skill_stats.md has the table and its
// addresses. These replace skillparam.Contributions for the stat codes,
// whose proximity join carried wrong rows (hr's p9, defr's p7/8, dcri's
// 136..139, a missing 'cr'; round 785's read).

import (
	"slices"

	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// Param ids the stat writes and their readers use (param_registry.md).
const (
	ParamStr          = 1
	ParamInt          = 2
	ParamMaxHP        = 3
	ParamMaxMP        = 4
	ParamPhysDefFlat  = 5
	ParamMagDefFlat   = 6
	ParamPhysDefPct   = 7
	ParamMagDefPct    = 8
	ParamParry        = 9
	ParamBlock        = 10
	ParamHitRate      = 11
	ParamCritical     = 12
	ParamPhysAtkMin   = 13
	ParamPhysAtkMax   = 14
	ParamMagAtkMin    = 15
	ParamMagAtkMax    = 16
	ParamHPRegen      = 25
	ParamMPRegen      = 26
	ParamRange        = 33
	ParamEvadeCrit    = 57
	ParamDamagePhysA  = 128 // attacker damage %, physical, axis 1
	ParamDamagePhysB  = 129
	ParamDamageMagA   = 130
	ParamDamageMagB   = 131
	ParamBlockByType  = 136 // 136..139, the block bonus by damage type
	ParamBerserkGain  = 184 // hwir, 0 means no modifier
	ParamSkillMP      = 141 // remaining cost, base 100
	ParamHealHP       = 170
	ParamHealMP       = 171
	ParamAttackerMult = 178 // 178 physical, 179 magical: x on the attacker's blow
	ParamDefenderMult = 174 // 174..177 by type: x on the blow taken
	ParamThreat       = 187
	// ParamUniqueDamage is 'umdu' (MATTR_NASRUN_UMDU, the devil's spirit
	// magic stone): a damage percent against a class-3 (unique) monster,
	// added to 128..131's in Formula_Mitigate* (0x40e5ba..0x40e5de, READ;
	// round 838).
	ParamUniqueDamage = 259
	// ParamIgnoreDefence is p188 ('msid', 'mdia'): the chance a player's
	// blow skips a monster's defence (round 838).
	ParamIgnoreDefence = 188
	// The socket stones' five (round 1036): each written by one run of
	// ApplySkillParamsToChar and read at one or two places (READ;
	// docs/protocol/skill_params.md).
	ParamGoldGain     = 182 // gdr: % more gold from a kill (0x4c40ea)
	ParamSkillExpGain = 194 // spi: % more skill experience, at most 100 (0x4ea756)
	ParamBerserkTime  = 195 // hwit: seconds more berserk (0x515c68)
	ParamManaSave     = 196 // msr value 0: % chance a cast saves mana
	ParamManaSavePct  = 197 // msr value 1: % of the cost saved then
)

// typeSelect is the 2x2 selector (0x410bb0 / 0x410c20, READ): a mask's
// damage-type bit (4 physical, 8 magical) and its axis bit (1, 2) pick one
// of four consecutive params from base. A mask may name several.
func typeSelect(base int, mask int32) []int {
	// The skill parser completes a single axis before the stat writes
	// (br 0x58774f, dru2 0x588151, odar 0x588c12). In particular,
	// odar 12 covers both classes of both damage types.
	switch mask {
	case 4, 8, 12:
		mask |= 3
	case 1, 2, 3:
		mask |= 12
	}
	var out []int
	for ti, t := range []int32{4, 8} {
		for ai, a := range []int32{1, 2} {
			if mask&t != 0 && mask&a != 0 {
				out = append(out, base+ti*2+ai)
			}
		}
	}
	return out
}

// BlockBonusParam is the one block-bonus param a blow's 'att' mask selects:
// Formulae::SelectParamByDamageType_136_139 (s:0x410c20, READ round 894) --
// the physical bit (4) is tested before the magical (8), and within each the
// axis bit 1 before 2: phys&1 -> 136, phys&2 -> 137, mag&1 -> 138, mag&2 ->
// 139. A mask naming neither damage bit, or a damage bit with neither axis
// bit, selects nothing (the function returns 0.0). Unlike typeSelect it
// picks ONE param: Combat_ResolveDamage adds round(that param) to the
// defender's round(p10) before the attacker's p56 divides it (s:0x58f0de).
func BlockBonusParam(mask int32) (int, bool) {
	switch {
	case mask&4 != 0:
		if mask&1 != 0 {
			return ParamBlockByType, true
		}
		if mask&2 != 0 {
			return ParamBlockByType + 1, true
		}
	case mask&8 != 0:
		if mask&1 != 0 {
			return ParamBlockByType + 2, true
		}
		if mask&2 != 0 {
			return ParamBlockByType + 3, true
		}
	}
	return 0, false
}

func val(v []int32, i int) float64 {
	if i < 0 || i >= len(v) {
		return 0
	}
	return float64(v[i])
}

// StatContributions returns the ParamKeeper writes of a row's stat codes, as
// ApplySkillParamsToChar makes them (READ round 785). actionKind is the
// row's Param1 and activity its Basic_Activity: 'cr' writes only on a passive
// row (Activity 0) and 'tant' only on an action-kind-3 row. The speed codes
// ('hste'/'hst2'/'hst3') are not here: Books.Start keeps its own holder for
// them.
func StatContributions(r skillparam.Runs, actionKind, activity int) []Contribution {
	var out []Contribution
	add := func(param int, slot skillparam.Slot, v float64) {
		if v != 0 {
			out = append(out, Contribution{Param: param, Slot: slot, Value: v})
		}
	}
	base, pct, mult := skillparam.SlotBase, skillparam.SlotPct, skillparam.SlotMult
	if v, ok := r.Values("defp"); ok {
		// p5/p6 slot 0 = v0/v1 (+ the context's +0x34/+0x38, 0 for a
		// skill's own cast). The recipient's cap is applied at engagement.
		add(ParamPhysDefFlat, base, val(v, 0))
		add(ParamMagDefFlat, base, val(v, 1))
	}
	if v, ok := r.Values("defr"); ok {
		add(ParamPhysDefFlat, pct, val(v, 0))
		add(ParamMagDefFlat, pct, val(v, 1))
	}
	if v, ok := r.Values("ar"); ok {
		add(ParamPhysDefPct, base, val(v, 0))
		add(ParamMagDefPct, base, val(v, 1))
	}
	if v, ok := r.Values("hr"); ok { // asm 0x595825..0x595875
		add(ParamHitRate, base, val(v, 0))
		add(ParamHitRate, pct, val(v, 1))
	}
	if v, ok := r.Values("er"); ok {
		add(ParamParry, base, val(v, 0))
		add(ParamParry, pct, val(v, 1))
	}
	if v, ok := r.Values("terd"); ok {
		add(ParamParry, base, -val(v, 0))
	}
	if v, ok := r.Values("thrd"); ok {
		add(ParamHitRate, base, -val(v, 0))
	}
	if v, ok := r.Values("cr"); ok && activity == 0 {
		add(ParamCritical, base, val(v, 0))
		add(ParamCritical, pct, val(v, 1))
	}
	if v, ok := r.Values("br"); ok {
		for _, p := range typeSelect(ParamBlockByType, int32(val(v, 0))) {
			add(p, base, val(v, 1))
		}
	}
	if v, ok := r.Values("hpi"); ok {
		add(ParamMaxHP, base, val(v, 0))
		add(ParamMaxHP, pct, val(v, 1))
	}
	if v, ok := r.Values("mpi"); ok {
		add(ParamMaxMP, base, val(v, 0))
		add(ParamMaxMP, pct, val(v, 1))
	}
	for _, code := range []skillparam.Code{"apau", "apru"} {
		if v, ok := r.Values(code); ok {
			slot := base
			if code == "apru" {
				slot = pct
			}
			add(ParamPhysAtkMin, slot, val(v, 0))
			add(ParamPhysAtkMax, slot, val(v, 0))
			add(ParamMagAtkMin, slot, val(v, 1))
			add(ParamMagAtkMax, slot, val(v, 1))
		}
	}
	if v, ok := r.Values("tpad"); ok {
		add(ParamPhysAtkMin, pct, -val(v, 0))
		add(ParamPhysAtkMax, pct, -val(v, 0))
	}
	if v, ok := r.Values("tpdd"); ok {
		add(ParamPhysDefFlat, pct, -val(v, 0))
	}
	if v, ok := r.Values("dru"); ok { // asm 0x595a97..
		add(ParamDamagePhysA, base, val(v, 0))
		add(ParamDamagePhysB, base, val(v, 0))
		add(ParamDamageMagA, base, val(v, 1))
		add(ParamDamageMagB, base, val(v, 1))
	}
	if v, ok := r.Values("dru2"); ok {
		for _, p := range typeSelect(ParamDamagePhysA, int32(val(v, 0))) {
			add(p, base, val(v, 1))
		}
	}
	if v, ok := r.Values("odar"); ok {
		for _, p := range typeSelect(ParamDefenderMult, int32(val(v, 0))) {
			add(p, mult, -val(v, 1))
		}
	}
	if v, ok := r.Values("irgc"); ok {
		add(ParamHPRegen, pct, val(v, 0))
		add(ParamMPRegen, pct, val(v, 1))
	}
	if v, ok := r.Values("ru"); ok {
		add(ParamRange, base, val(v, 0))
	}
	// Round 838: 'msid' (the devil's spirit's MOBDEFENCEIGNORE skills) puts
	// value[0] in p188 slot 0, the chance to skip a monster's defence
	// (ApplySkillParamsToChar 0x596747, READ; session's ignoreDefenceRoll).
	if v, ok := r.Values("msid"); ok {
		add(ParamIgnoreDefence, base, val(v, 0))
	}
	if v, ok := r.Values("gdr"); ok { // 0x596344
		add(ParamGoldGain, base, val(v, 0))
	}
	if v, ok := r.Values("spi"); ok { // 0x5967f9
		add(ParamSkillExpGain, base, val(v, 0))
	}
	if v, ok := r.Values("hwit"); ok { // 0x596826
		add(ParamBerserkTime, base, val(v, 0))
	}
	if v, ok := r.Values("msr"); ok { // 0x596859
		add(ParamManaSave, base, val(v, 0))
		add(ParamManaSavePct, base, val(v, 1))
	}
	if v, ok := r.Values("dcri"); ok {
		add(ParamEvadeCrit, base, val(v, 0))
	}
	if v, ok := r.Values("stri"); ok {
		add(ParamStr, base, val(v, 0))
	}
	if v, ok := r.Values("inti"); ok {
		add(ParamInt, base, val(v, 0))
	}
	if v, ok := r.Values("tant"); ok && actionKind == 3 {
		add(ParamThreat, base, val(v, 1))
	}
	// The penalty runs whose mode (value[3]) is 2 are written as plain
	// params for the record's life (aspc 890..975, READ); every player row is
	// mode 2 (MEASURED).
	if v, ok := r.Values("pmhp"); ok && val(v, 3) == 2 {
		if val(v, 1) != 0 {
			add(ParamMaxHP, base, -val(v, 1))
		} else {
			add(ParamMaxHP, pct, -val(v, 2))
		}
	}
	if v, ok := r.Values("pmmp"); ok && val(v, 3) == 2 {
		if val(v, 1) != 0 {
			add(ParamMaxMP, base, -val(v, 1))
		} else {
			add(ParamMaxMP, pct, -val(v, 2))
		}
	}
	if v, ok := r.Values("pmdg"); ok && val(v, 3) == 2 {
		add(ParamAttackerMult, mult, -val(v, 1))
		add(ParamAttackerMult+1, mult, -val(v, 2))
	}
	if v, ok := r.Values("pmdp"); ok && val(v, 3) == 2 {
		add(ParamPhysDefFlat, pct, -val(v, 1))
		add(ParamMagDefFlat, pct, -val(v, 2))
	}
	if v, ok := r.Values("hwir"); ok {
		add(ParamBerserkGain, base, val(v, 0))
	}
	if v, ok := r.Values("dcmp"); ok {
		add(ParamSkillMP, base, -val(v, 0))
	}
	if v, ok := r.Values("rhru"); ok {
		add(ParamHealHP, base, val(v, 0))
		add(ParamHealMP, base, val(v, 1))
	}
	// Round 881: the elemental resists. 'bgra' [mask, percent] writes params
	// 27..32 and 'reat' [mask, value] 145..150, slot 0, one param per mask
	// bit 0..5 -- the state's client bit: freezing, frostbite, electric
	// shock, burn, poison, zombie (ApplySkillParamsToChar s:0x595698..
	// 0x5957ea for +0x2f8, s:0x595542..0x595689 for +0x2fc; READ).
	for code, first := range map[skillparam.Code]int{"bgra": ParamResistPercent, "reat": ParamResistFlat} {
		if v, ok := r.Values(code); ok {
			mask := int32(val(v, 0))
			for bit := 0; bit < ElementalStates; bit++ {
				if mask&(1<<uint(bit)) != 0 {
					add(first+bit, base, val(v, 1))
				}
			}
		}
	}
	return out
}

// The elemental resist params (round 881): ParamResistPercent + bit is the
// percent a state's strength is cut by (27..32, capped at 100),
// ParamResistFlat + bit what comes off after (145..150), bit the state's
// client bit 0..5.
const (
	ParamResistPercent = 27
	ParamResistFlat    = 145
	ElementalStates    = 6
)

// StateResist is a row's 'real' [mask, probability, level] (CRefSkill
// +0x300; round 881): while the record runs, every non-elemental state the
// mask names is resisted with that probability at that level
// (statuseffect's resist.go has the rule).
type StateResist struct {
	Mask  uint32
	Prob  int
	Level int
}

// StateResists reads a row's 'real' runs.
func StateResists(r skillparam.Runs) []StateResist {
	var out []StateResist
	for _, v := range r.All("real") {
		if len(v) >= 3 && v[0] != 0 {
			out = append(out, StateResist{Mask: uint32(v[0]), Prob: int(v[1]), Level: int(v[2])})
		}
	}
	return out
}

// A recast or expiry must not split an incoming hit between the old
// 'real' entries and new elemental stats. Publish both in one snapshot.
type statSnapshot struct {
	totals   map[int]Totals
	resists  []StateResist
	wallMask uint32
}

// ResistSnapshot returns the owner's 'real' entries, stats and wall mask. As
// with ParamTotals, callers must treat both results as read-only.
func (b *Books) ResistSnapshot(ownerID int64) ([]StateResist, map[int]Totals, uint32) {
	v, ok := b.stats.Load(ownerID)
	if !ok {
		return nil, nil, 0
	}
	s := v.(*statSnapshot)
	return s.resists, s.totals, s.wallMask
}

// Totals is one param's sum over an owner's records.
type Totals struct {
	Flat    float64 // slot 0
	Pct     float64 // slot 1
	Mult    float64 // slot 2's product of (1 + e/100); 1 when none
	HasMult bool
}

// Apply is EvaluateParam's combination for a param whose other entries (the
// character's own, the gear's) sum to base: (base + Flat) x (1 + Pct/100)
// x Mult.
func (t Totals) Apply(base float64) float64 {
	v := (base + t.Flat) * (1 + t.Pct/100)
	if t.HasMult {
		v *= t.Mult
	}
	return v
}

// Factor is a multiplier param's value (174..181): with no other entry M
// stands alone (FUN_004b2e60: a zero S0 x S1 is replaced by M, READ), 1
// when the param has none.
func (t Totals) Factor() float64 {
	if !t.HasMult {
		return 1
	}
	return t.Mult
}

// ParamTotals is ownerID's stat sums over its active records. It takes no
// lock: the snapshot is refreshed whenever the records change
// (refreshStatsLocked), so a stat can be read from inside a book operation.
func (b *Books) ParamTotals(ownerID int64) map[int]Totals {
	_, totals, _ := b.ResistSnapshot(ownerID)
	return totals
}

// refreshStatsLocked recomputes ownerID's snapshot from bk. Called with mu.
func (b *Books) refreshStatsLocked(ownerID int64, bk *book) {
	b.refreshSightLocked(ownerID, bk)
	if bk == nil || len(bk.records) == 0 {
		b.stats.Delete(ownerID)
		return
	}
	out := sumRecords(bk.records, nil)
	var resists []StateResist
	var wallMask uint32
	for _, r := range bk.records {
		if r.Token == bk.wallHolder {
			wallMask = r.Wall.Mask
		}
		resists = append(resists, r.Resists...)
	}
	if len(out) == 0 {
		if len(resists) == 0 && wallMask == 0 {
			b.stats.Delete(ownerID)
			return
		}
		out = nil
	}
	b.stats.Store(ownerID, &statSnapshot{totals: out, resists: resists, wallMask: wallMask})
}

// StatsBeforeStart previews the recipient's active contributions after the
// recast rule ends displaced records and before Start adds the new one.
// The caller holds the recipient's buff lock. Do not let recasting a capped
// blessing count its own prior grant toward the next ceiling.
func (b *Books) StatsBeforeStart(ownerID int64, spec Spec) map[int]Totals {
	b.mu.RLock()
	defer b.mu.RUnlock()
	bk := b.books[ownerID]
	if gateApplies(spec) && bk != nil {
		if ends, _ := overlapLocked(bk, ownerID, spec); len(ends) != 0 {
			return sumRecords(bk.records, ends)
		}
	}
	return b.ParamTotals(ownerID)
}

func sumRecords(records []Record, skip []int) map[int]Totals {
	out := map[int]Totals{}
	for i, r := range records {
		if slices.Contains(skip, i) {
			continue
		}
		for _, c := range r.Stats {
			t, seen := out[c.Param]
			if !seen {
				t.Mult = 1
			}
			switch c.Slot {
			case skillparam.SlotBase:
				t.Flat += c.Value
			case skillparam.SlotPct:
				t.Pct += c.Value
			case skillparam.SlotMult:
				t.Mult *= 1 + c.Value/100
				t.HasMult = true
			}
			out[c.Param] = t
		}
	}
	return out
}
