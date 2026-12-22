package session

// Passive skills (round 785): a learned row with Basic_Activity 0 (744
// player rows, all action kind 4 -- 662 Europe, 82 China, MEASURED) acts
// with no cast: its stat runs are the character's ParamKeeper entries for as
// long as it is known (ApplySkillParamsToChar, 0x594ac0, READ -- 'cr' only
// on such a row), and its 'setv' runs file (key, value) variables in the
// book's map at +0x244 (FUN_005a02e0, READ) that other rows' 'getv' read
// (FUN_005a0330): the weapon roll FUN_0040dce0 multiplies a blow whose row
// carries getv DGAT, CBAT, E1SA, E2SA or E2AA (the first present) by
// (1 + value/100) -- e.g. a Europe sword base attack's 'getv E1SA' and the
// shield passive's 'setv E1SA 4'.
//
// Only a group's highest learned level counts (a group holds one learned
// level; the store keeps every id ever learned).
//
// Round 882: a passive whose row carries a 'reqi' list counts only while
// the list holds over what the character wears -- its stat runs, its 'real'
// resists and its 'setv' variables alike (gearreqs.go: ApplySkillParamsToChar's
// own gate at the engage, GObjPC::FUN_0059f0e0 at each change of a worn
// item). MEASURED: a character with rank 18 of the Warrior's one-handed-sword
// defence passive ('defp' 224, list 6:7) and a rank of the Cleric's
// light-armour defence passive ('defp' 168, list 10:0 AND 6:15), in a robe
// set, reads phy def 2590 bare-handed, 2590 with a cleric rod, 2814 with a
// one-handed sword and 2602 with a two-handed sword whose own options add
// 12.

import (
	"context"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// passiveTTL bounds how long a computed passive set is trusted (OURS: a
// learn invalidates it at once; the bound covers any other path that
// changes the known skills).
const passiveTTL = 30 * time.Second

type passiveState struct {
	reflect *refdata.Skill
	// blockReturn is the row with a 'bldr' (round 1036, defense.go).
	blockReturn *refdata.Skill
	totals      map[int]buff.Totals
	// resists are the passives' state and elemental resists, each with the
	// 'reqi' list that gates it (round 881, resist.go).
	resists []passiveResist
	vars    map[skillparam.Code]int
	at      time.Time
}

var passives = struct {
	sync.Mutex
	m      map[int64]passiveState
	skills skill.Store
	ref    SkillRefStore
}{m: map[int64]passiveState{}}

// setPassiveSource gives the passive set its stores (the skill handlers'
// constructors call it).
func setPassiveSource(skills skill.Store, ref SkillRefStore) {
	if skills == nil || ref == nil {
		return
	}
	passives.Lock()
	passives.skills, passives.ref = skills, ref
	passives.Unlock()
}

// invalidatePassives forgets a character's passive set (a learn, a forget).
func invalidatePassives(characterID int64) {
	passives.Lock()
	delete(passives.m, characterID)
	passives.Unlock()
}

// passiveOf is characterID's passive set, computed when absent or stale.
func passiveOf(characterID int64) passiveState {
	passives.Lock()
	st, ok := passives.m[characterID]
	skills, ref := passives.skills, passives.ref
	passives.Unlock()
	if (ok && time.Since(st.at) < passiveTTL) || skills == nil || ref == nil || characterID == 0 {
		return st
	}
	// The set is counted over what is worn now; gearChanged forgets it at
	// each change of a worn item (round 882).
	ctx := context.Background()
	st = computePassives(ctx, skills, ref, characterID, wornGearOf(ctx, characterID))
	passives.Lock()
	passives.m[characterID] = st
	passives.Unlock()
	return st
}

func computePassives(ctx context.Context, skills skill.Store, ref SkillRefStore, characterID int64, g gearState) passiveState {
	st := passiveState{at: time.Now(), vars: map[skillparam.Code]int{}}
	known, err := skills.KnownSkills(ctx, characterID)
	if err != nil {
		return st
	}
	// Round 1036: a socket stone's passive counts like a learned one.
	known = append(append([]int64(nil), known...), socketSkills(ctx, characterID)...)
	best := map[int64]*refdata.Skill{}
	for _, id := range known {
		row, err := ref.GetSkill(ctx, id)
		if err != nil || row == nil || row.Activity != 0 || !row.HasParams() {
			continue
		}
		if cur, ok := best[row.GroupID]; !ok || row.BasicLevel > cur.BasicLevel {
			best[row.GroupID] = row
		}
	}
	var stats []buff.Contribution
	for _, row := range best {
		r := row.Runs()
		// The row's own list (round 882): while it fails nothing of the row
		// is applied. Its resists stay listed with their list: the state
		// roll walks it over the gear it reads itself (resist.go).
		counts := gearReqsHold(combat.ParseCastRequirements(row.ReqCastList), row.ReqCastAll, g)
		cs, pr := splitPassiveResists(row, buff.StatContributions(r, row.ActionKind, row.Activity), buff.StateResists(r))
		if pr != nil {
			st.resists = append(st.resists, *pr)
		}
		if !counts {
			continue
		}
		if r.Has("dmgr") {
			st.reflect = row
		}
		if r.Has("bldr") {
			st.blockReturn = row
		}
		stats = append(stats, cs...)
		for _, v := range r.All("setv") {
			if len(v) >= 2 {
				st.vars[skillparam.CodeOf(v[0])] += int(v[1])
			}
		}
	}
	if len(stats) > 0 {
		b := buff.NewBooks(0)
		b.Start(characterID, buff.Spec{SkillID: -1, CasterID: characterID, Stats: stats}, time.Now())
		st.totals = b.ParamTotals(characterID)
	}
	return st
}

// passiveVar is a 'getv' key's value for characterID (0 when no passive
// sets it).
func passiveVar(characterID int64, key skillparam.Code) int {
	return passiveOf(characterID).vars[key]
}

// READ 0x40dce0, 0x40dff0. A dagger or dual axe hit-rate bonus
// shifts the roll within its bounds. It cannot raise the maximum.
func getvAccuracy(id int64, row *refdata.Skill) float64 {
	if !row.HasParams() {
		return 0
	}
	r := row.Runs()
	for _, k := range []skillparam.Code{"DGHR", "E2AH"} {
		if _, ok := r.GetvValue(k); ok {
			return float64(passiveVar(id, k))
		}
	}
	return 0
}

// A physical skill takes its first matching weapon passive, while the
// magical path tests each school independently (READ 0x40dff0).
func applyGetvDamage(id int64, row *refdata.Skill, dmg float64) float64 {
	if !row.HasParams() || dmg <= 0 {
		return dmg
	}
	r := row.Runs()
	for _, k := range []skillparam.Code{"DGAT", "CBAT", "E1SA", "E2SA", "E2AA"} {
		if _, ok := r.GetvValue(k); ok {
			return dmg * float64(100+passiveVar(id, k)) / 100
		}
	}
	for _, k := range []skillparam.Code{"EAAT", "COAT", "FIAT", "LIAT", "DTAT", "BLAT", "MUAT", "HLAT"} {
		if _, ok := r.GetvValue(k); ok {
			dmg = dmg * float64(100+passiveVar(id, k)) / 100
		}
	}
	return dmg
}

// READ 0x586700 uses the remaining percentage of the current cost
// (truncated). The same amount is checked, spent and refunded.
func passiveSkillCost(id int64, row *refdata.Skill) int {
	cost := row.ConsumeMP
	if cost <= 0 {
		return cost
	}
	// READ 0x58d8f0, 0x5830b0 and 0x586700. The Bard's MP dance
	// changes p141 before the caster's own getv discount. Both truncate.
	if v, ok := buffTotal(id, buff.ParamSkillMP); ok {
		cost = int(float64(cost) * max(0, v.Apply(100)) / 100)
	}
	if !row.HasParams() {
		return cost
	}
	r := row.Runs()
	for _, k := range []skillparam.Code{"WIMD", "BDMD", "HLMD"} {
		if _, ok := r.GetvValue(k); ok {
			cost = cost * max(0, 100-passiveVar(id, k)) / 100
		}
	}
	return cost
}

// Only the skills that consume this particular variable get the bonus.
// This is also used for effects cast on somebody else: read the caster's
// book, never the recipient's.
func skillVar(id int64, runs skillparam.Runs, code skillparam.Code) int {
	if _, ok := runs.GetvValue(code); !ok {
		return 0
	}
	return passiveVar(id, code)
}

// READ: first choose the explicit skill range or the equipped weapon's
// range, then add CBRA and WIRU. The zero sentinel still means "weapon"
// on an unmodified cast.
func passiveRange(id int64, row *refdata.Skill, weapon func() int) int {
	if row == nil {
		return 0
	}
	if !row.HasParams() {
		return row.Range
	}
	r := row.Runs()
	bonus := skillVar(id, r, "CBRA") + skillVar(id, r, "WIRU")
	if bonus == 0 {
		return row.Range
	}
	if row.Range != 0 {
		return row.Range + bonus
	}
	return weapon() + bonus
}

// READ SkillAction_Buff 0x5830b0 and ApplySkillParamsToChar. Extend the
// instance, never the shared reference row. This keeps client timers,
// subsequent pulses and server expiry on the same duration.
func passiveBuff(s *buff.Spec, r skillparam.Runs) {
	id := s.CasterID
	if !r.Has("getv") {
		return
	}
	if s.DuraMs > 0 {
		extra := skillVar(id, r, "RPBU") + skillVar(id, r, "STDU")
		if extra == 0 {
			extra = (s.DuraMs*skillVar(id, r, "DTDR") + 50) / 100
		}
		s.DuraMs += extra
	}
	if s.Sight.Hide == 1 {
		s.HideSlow -= skillVar(id, r, "STSP")
	}
	for i := range s.Stats {
		c := &s.Stats[i]
		if c.Slot != skillparam.SlotBase {
			continue
		}
		switch c.Param {
		case buff.ParamPhysDefFlat:
			c.Value += float64(skillVar(id, r, "HLBP"))
		case buff.ParamMagDefFlat:
			c.Value += float64(skillVar(id, r, "HLSM"))
		case buff.ParamStr:
			c.Value += float64(skillVar(id, r, "HLFS"))
		case buff.ParamInt:
			c.Value += float64(skillVar(id, r, "HLMI"))
		}
	}
}

// The hidden attack bonus is a flat addition to the physical roll (flag
// 8). Snapshot the opener before the skill cancels stealth.
func stealthAttackBonus(id int64, row *refdata.Skill) int {
	if !row.HasParams() || buffBooks.Sight(id).Hide != 1 {
		return 0
	}
	return skillVar(id, row.Runs(), "DGAA")
}
