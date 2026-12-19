package statuseffect

import (
	"math/rand/v2"
	"strconv"
	"strings"
)

// How a skill's status run lands on a target -- round 659, read in
// Combat_ApplyStatusEffects (0x590680) of SR_GameServer.exe. Labels: READ
// (the binary), MEASURED (the archives), INFERRED, OURS (a choice of this
// project), OPEN.
//
// # The elemental six (fz fb es bu ps zb): value[1] is the CHANCE
//
// The freeze block, 0x590756..0x590889, is the pattern all six follow:
//
//	mov eax,[p+4]            ; value[1]
//	add eax,edi              ; + the target's param 169 (the disease gate, 0 unless diseased)
//	mov ecx,0x1000000        ; kind << 24, the dice key
//	lea edx,[esi+0xa30]      ; the caster's accumulator map
//	call 0x5a1a20            ; GObjPC::RollChance -- the chance-memory dice
//	je  skip
//	GetParam(27) -> resist%  ; >= 100: skip
//	strength = ftol((100 - resist%) / 100.0 * value[0]) - ftol(GetParam(145))
//	jle skip
//	record+0x1a = strength, record+0x14 = value[1]
//	record+0xc  = CFormulae 0x410b40(slot, strength)   ; the duration
//
// So value[1] is the percent chance the state lands, rolled through the same
// chance-memory dice as a critical (FUN_00599cc0, combat.RollChanceTracked),
// keyed by the state's kind on the caster. It is not a level: round 249 read
// it as one, and round 276 then called record+0x1a "the chance" -- that field
// is value[0] after resistance, the STRENGTH, and it is what the duration
// multiplies. The real rows agree (MEASURED, 33,698 skilldata rows):
// MSKILL_CH_WATERGHOST_ATTACK02 carries ps:34,100,16 -- a poison that always
// lands (100), lasts 34 s and takes 16 a tick -- and SKILL_CH_COLD_GIGONGTA_A_01
// carries fz:30,5 and fb:30,25, a 5 % freeze and a 25 % frostbite.
//
// value[2], where the run has one, is the state's own number: burn's index
// into the 0xc63c94 damage table, electric shock's parry cut, poison's damage
// a tick.
//
// # The other seventeen: value[0] duration, value[1] chance, value[2] level
//
// The sleep block, 0x590f06..0x5910f9, is NonElementalDurationMs and
// NonElementalChance (round 277) and then, READ this round, the same dice:
// `mov ecx,0x7000000; lea edx,[esi+0xa30]; call 0x5a1a20` with the chance in
// EAX, after three terms -- a lookup in the target's
// effect map (0x59de50, what the target's own buffs take off the chance), its
// percent cut, and the disease bonus. record+0x18 = (byte)value[2], the
// state's level, which is the byte the client's 0x3057 carries for every
// non-elemental bit (LevelBits).
//
// Bleeding (0x591a11..0x591c52) also writes record+0x38 = value[3], the damage
// a tick, record+0x40 = value[4], the flat defence it takes off, and
// record+0x10 = the row's 'puls' value[0], else 2000 ms (0x591bd7).
//
// Round 881: the three terms are built -- resist.go (the target's resist
// record, the halving loop every one of the seventeen blocks carries out of
// line, e.g. s:0x59133f for sleep) and the disease bonus below.
//
// A fortress flag (vslot 0x3d0) has its own zero-rank slow/stun
// rule. See docs/protocol/status_resist.md for the separate caster path.
//
// ResolveAll checks a protection wall before rolling individual runs.

// Run is one status run off a skill's Param block: its code and the values
// after the code word.
type Run struct {
	Code   string
	Values []int
}

// Value returns value[i], or 0 when the run is shorter.
func (r Run) Value(i int) int {
	if i < 0 || i >= len(r.Values) {
		return 0
	}
	return r.Values[i]
}

// ParseRuns reads refdata.Skill.StatusParams, `code:v0,v1;code:...`. A run
// that does not parse is skipped.
func ParseRuns(s string) []Run {
	var out []Run
	for _, part := range strings.Split(s, ";") {
		code, vals, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok || code == "" {
			continue
		}
		r := Run{Code: code}
		good := true
		for _, v := range strings.Split(vals, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				good = false
				break
			}
			r.Values = append(r.Values, n)
		}
		if good {
			out = append(out, r)
		}
	}
	return out
}

// PulsMs is the row's 'puls' value[0], the bleeding tick interval, and whether
// the row has one.
func PulsMs(runs []Run) (int, bool) {
	for _, r := range runs {
		if r.Code == "puls" && r.Value(0) > 0 {
			return r.Value(0), true
		}
	}
	return 0, false
}

// IsElemental reports whether a state is one of the six whose duration is
// strength x unit (the resist-reading blocks).
func IsElemental(code string) bool {
	switch code {
	case "fz", "fb", "es", "bu", "ps", "zb":
		return true
	}
	return false
}

// Applied reports whether this is a status run.
func Applied(code string) bool { _, ok := StateByCode(code); return ok }

// Target is what the roll needs to know about whoever the run lands on.
type Target struct {
	// CasterLevel supplies an unranked slow or stun's level.
	CasterLevel int
	// WallMask is the active protection wall's pw[0] (zero without a wall).
	WallMask uint32
	// RPTU increases poison strength after percentage resistance.
	PoisonStrength int
	// Level is the target's level, which the non-elemental overshoot reads
	// (GetLevel, vslot 0x124).
	Level int
	// ResistPercent and ResistFlat are the target's params 27..32 and
	// 145..150 for an elemental state, indexed by the state's CLIENT BIT
	// (0 freezing, 1 frostbite, 2 electric shock, 3 burn, 4 poison, 5 zombie:
	// param 27 + bit, the bit a 'bgra' / 'reat' mask names). Monsters have
	// zero innate resistance but can receive contributions from buffs.
	ResistPercent [6]int
	ResistFlat    [6]int
	// Resist is the target's record for each non-elemental state
	// (ResistCategory; resist.go).
	Resist [ResistCategories]CatResist
	// Disease is the target's param 169 (a disease on it: its value[3]). It
	// is added to every state's chance, and while it is not 0 every
	// non-elemental state counts one level higher for the level overshoot
	// (s:0x5906e6..0x590717: `[esp+0x38]` the value, `[esp+0x44]` = it != 0).
	Disease int
}

// Roller is the chance-memory dice for one CASTER: roll `chance` percent
// under the state's kind, and say whether it came up. The engine keys the
// accumulator by `kind << 24` in the caster's map. chance may be 0 (never
// rolled, never lands) or negative (clamped to 0 and rolled against the
// accumulator; resist.go, "A chance of zero or less").
type Roller func(chance, kind int) bool

// Record is one state on an object: OpenSRO's version of the engine's
// 0x70-byte record (see the field table in docs/protocol/status_effects.md).
type Record struct {
	Code string
	Slot int // the applier slot, and the record's index
	Bit  int // the client's mask bit (MaskForSlot(Slot) == 1<<Bit)
	// Level is record+0x18, the byte 0x3057 carries for a non-elemental bit;
	// 0 for the elemental six, whose bits carry none.
	Level int
	// Strength is record+0x1a for the elemental six: value[0] after
	// resistance, the number the duration multiplies. 0 for the others.
	Strength   int
	StartMs    uint32 // record+0x64
	DurationMs uint32 // record+0xc
	// LastTickMs is record+0x68. The engine's first value is not read; OURS:
	// the start, so the first tick is one interval after the state lands.
	LastTickMs uint32
	// TickIntervalMs is record+0x10, which only bleeding reads.
	TickIntervalMs int
	// TickValue is the per-tick number: poison's value[2], bleeding's
	// value[3], burn's table entry (0 without a table: see SetBurnTable).
	TickValue int
	// ParryPercent is electric shock's contribution to param 9.
	ParryPercent int
	// DefenceCut is bleeding's value[4], taken off both flat defences.
	DefenceCut int
	// CurseCut is decay's ('cspd', slot 17) or weakness's ('csmd', slot 18)
	// value[3] (record+0x34): the flat physical / magical defence the state
	// asks for (round 875). What it takes is CurseCutOf's: never more than
	// 70 % of the defence there is (round 880; READ, the appliers s:0x4a5160
	// / Apply18 s:0x4a5240 write p5 / p6 slot 0 = -min(v3, ftol(current -
	// current x 0.3))). MEASURED: `cspd 30000,30,10,2000` on a defender of
	// phy def 3182 moved a 152 % 6969..8038 blow from 572..688 to 3021..3559.
	CurseCut int
	// Value3, Value4 and Value5 are value[3..5] of the states whose appliers
	// read them (round 881, effects.go): darkness's hit-rate cut (+0x48),
	// disease's chance bonus (+0x44), powerless's and dissociation's percent
	// (+0x38), panic's and combustion's three (+0x2c, +0x34, +0x38).
	Value3, Value4, Value5 int
	// DrainMP is panic's / combustion's amount a tick (+0x30), worked when
	// the state lands (Holder.PutDrain).
	DrainMP int
	// SourceID is who applied it (record+0x4c): a character id, or a monster
	// id when SourceIsMonster.
	SourceID        int64
	SourceIsMonster bool
	// latched is record+0x6c: set once the caster was found dead or gone
	// (Record.source).
	latched bool
}

// Resolve decides one run against a target at nowMs: whether it lands, and
// the record it lands as. roll is asked exactly once for a run that reaches
// its roll, in the engine's order (the elemental roll comes BEFORE the resist
// test; the non-elemental one after the duration and chance are computed).
func Resolve(run Run, t Target, nowMs uint32, roll Roller) (Record, bool) {
	st, ok := StateByCode(run.Code)
	if !ok {
		return Record{}, false
	}
	slot := SlotForBit(st.Bit)
	rec := Record{Code: st.Code, Slot: slot, Bit: st.Bit, StartMs: nowMs, LastTickMs: nowMs}
	if IsElemental(run.Code) {
		// value[1] + the disease bonus (`add eax,edi`), rolled BEFORE the
		// resist test.
		if roll == nil || !roll(run.Value(1)+t.Disease, st.Kind) {
			return Record{}, false
		}
		flat := t.ResistFlat[st.Bit]
		if slot == SlotPoison {
			flat -= t.PoisonStrength
		}
		strength, lands := ElementalStrength(run.Value(0), t.ResistPercent[st.Bit], flat)
		if !lands {
			return Record{}, false
		}
		dur, _ := DurationMs(slot, strength)
		rec.Strength = strength
		rec.DurationMs = uint32(dur)
		switch slot {
		case SlotPoison:
			rec.TickValue = run.Value(2)
		case SlotBurn:
			rec.TickValue = BurnTableValue(run.Value(2))
		case SlotElectricShock:
			rec.ParryPercent = ElectricShockParryPercent(run.Value(2))
		}
		return rec, true
	}
	// READ 0x59130b..0x59153b and 0x591e87..0x59208b. Unranked slow
	// and stun use the caster's level for reach and the stored rank. The
	// resist halving loop still compares the row's original value[2].
	rank := run.Value(2)
	if rank == 0 && (slot == SlotSlow || slot == SlotStun) {
		rank = t.CasterLevel / LevelReachPerStatusLevel
	}
	reach := rank
	if t.Disease != 0 {
		reach++
	}
	d := LevelOvershoot(t.Level, reach)
	var dur int
	if slot == SlotTimeBomb {
		// READ 0x5931d2..0x59351f. Non-zero bytes are choices in seconds,
		// including duplicates. Level resistance changes chance, not the fuse.
		var choices [4]int
		n := 0
		for packed := uint32(run.Value(0)); packed != 0; packed >>= 8 {
			if sec := int(packed & 255); sec > 0 {
				choices[n] = sec
				n++
			}
		}
		if n == 0 || run.Value(3) <= 0 {
			return Record{}, false
		}
		dur = 1000 * choices[rand.IntN(n)]
		rec.TickValue = run.Value(3)
	} else {
		dur = NonElementalDurationMs(run.Value(0), d)
	}
	chance := NonElementalChance(run.Value(1), d)
	if cat, ok := ResistCategory(st.Bit); ok {
		chance = ResistedChance(chance, run.Value(2), t.Resist[cat], t.Disease)
	}
	if roll == nil || !roll(chance, st.Kind) {
		return Record{}, false
	}
	if dur <= 0 {
		return Record{}, false
	}
	rec.DurationMs = uint32(dur)
	rec.Level = rank & 0xff
	if slot == SlotDecay || slot == SlotWeakness {
		rec.CurseCut = run.Value(3)
	}
	switch slot {
	case SlotMyopia, SlotDark, SlotDisease, SlotPowerless, SlotDissociation:
		rec.Value3 = run.Value(3)
	case SlotPanic, SlotCombustion:
		rec.Value3, rec.Value4, rec.Value5 = run.Value(3), run.Value(4), run.Value(5)
	}
	if slot == SlotBleeding {
		rec.TickValue = run.Value(3)
		rec.DefenceCut = run.Value(4)
		rec.TickIntervalMs = DefaultTickIntervalMs
	}
	return rec, true
}

// burnTable is the 0xc63c94 word table burn's tick divides (BurnTickDamage).
// It is the operator's to supply (SetBurnTable): the table is read out of
// the server binary and is not copied into this repository (docs/LEGAL.md).
// Without it a burn lands, shows and expires but deals 0 a tick (OPEN).
var burnTable []int

// SetBurnTable installs the 0xc63c94 table (the low word of each of its
// 4-byte entries, index 0 first).
func SetBurnTable(t []int) { burnTable = append([]int(nil), t...) }

// BurnTableValue is table[i], or 0 outside it or without a table.
func BurnTableValue(i int) int {
	if i < 0 || i >= len(burnTable) {
		return 0
	}
	return burnTable[i]
}

// LevelBits is the mask of client bits whose state carries a level byte in
// 0x3057's abnormal block: MsgStreamBuffer::FUN_009d2220 (sro_client.exe)
// reads one byte for each set bit b, low to high, with (1 << b) & 0x17fefc0
// -- every non-elemental state that has an applier, not the elemental six,
// not 12 and not 23. READ.
const LevelBits uint32 = 0x17fefc0
