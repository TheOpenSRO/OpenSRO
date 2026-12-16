package pvp

// The PvP states (chardata+0xc, set by s:0x4e2940).
const (
	StateNeutral   byte = 0
	StateAssaulter byte = 1
	StateMurderer  byte = 2
)

// The counters' limits (s:0x4eae70, s:0x4eb140, s:0x4eafd0).
const (
	MaxPenalty = 200000 // PKPenaltyPoint is clamped 0..200000
	MaxDaily   = 15     // DailyPK 0..15
	MaxTotal   = 15     // TotalPK 0..15
	// PenaltyUnit is the kill credit's step (0x4b0, s:0x4e202a).
	PenaltyUnit = 1200
	// RelationSeconds is a relation entry's life (pc+0x2030, 20).
	RelationSeconds = 20
	// KeeperSeconds is the PenaltyKeeper's countdown (s:0x4eae70 ->
	// s:0x655be0(2, 0, 0x2a300)): 172800 one-second ticks of the PC's
	// PeriodicUpdate, 48 h of time in the world. It starts when the penalty
	// ends (KeeperAfter).
	KeeperSeconds = 172800
)

// Counters are a character's three PK columns.
type Counters struct {
	Daily   int // DailyPK
	Total   int // TotalPK
	Penalty int // PKPenaltyPoint
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// AddPenalty is s:0x4eae70's arithmetic: the result clamped to
// 0..MaxPenalty. It reports a change (the setter returns early on none).
func (c *Counters) AddPenalty(delta int) bool {
	v := clamp(c.Penalty+delta, 0, MaxPenalty)
	if v == c.Penalty {
		return false
	}
	c.Penalty = v
	return true
}

// AddDaily is s:0x4eb140: a rise is capped at MaxDaily first, then the result
// is clamped to 0..MaxDaily.
func (c *Counters) AddDaily(delta int) bool {
	if delta > MaxDaily {
		delta = MaxDaily
	}
	v := clamp(c.Daily+delta, 0, MaxDaily)
	if v == c.Daily {
		return false
	}
	c.Daily = v
	return true
}

// AddTotal is s:0x4eafd0: clamped to 0..MaxTotal.
func (c *Counters) AddTotal(delta int) bool {
	v := clamp(c.Total+delta, 0, MaxTotal)
	if v == c.Total {
		return false
	}
	c.Total = v
	return true
}

// Changed names which counters a step moved, for the messages it owes
// (0x30CD penalty, 0x30CE daily, 0x30D3 total).
type Changed struct {
	Penalty, Daily, Total bool
}

// KeeperAfter is the PenaltyKeeper's seconds left after a step that moved ch
// and left the counters at c, keeper being what it had (0 none).
//
// READ s:0x4eae70: the penalty setter starts the keeper (s:0x655be0(2, 0,
// 0x2a300), s:0x4eaf42) only when its result is 0 and TotalPK is above 0
// (`cmp [chardata+0xb4],0; jne` at s:0x4eaed0 skips it for a positive
// penalty, which is the murderer state alone). TotalPK's own setter
// (s:0x4eafd0) clamps, stores and sends 0x30D3, and starts nothing. So a
// murder starts no keeper; the keeper starts when the penalty is worked
// off, and a keeper already running goes on (whether the original's second
// insert restarts it is OPEN). A step that moves TotalPK alone with no
// penalty and no keeper (only the control API's, OURS) gets one as well:
// the game never leaves a TotalPK without its keeper once the penalty is 0
// (s:0x4e1120 calls that "record empty"). No TotalPK, no keeper.
func KeeperAfter(c Counters, keeper int, ch Changed) int {
	if c.Total < 1 {
		return 0
	}
	if (ch.Penalty || ch.Total) && c.Penalty == 0 && keeper <= 0 {
		return KeeperSeconds
	}
	return keeper
}

// DailyCredit is the kill credit's DailyPK rise (s:0x4e2037..0x4e2081): 1,
// or 1 + 2 x floor(gap / 5) when the killer stands gap levels above the
// victim.
func DailyCredit(killerLevel, victimLevel int) int {
	gap := killerLevel - victimLevel
	if gap <= 0 {
		return 1
	}
	return 1 + 2*(gap/5)
}

// KillCredit is s:0x4e1f60's murder branch, run for a killer whose PvP state
// is above 0: TotalPK + 1, the penalty + ((TotalPK + 1) / 2) x 1200 with the
// new TotalPK, then DailyPK by DailyCredit.
func (c *Counters) KillCredit(killerLevel, victimLevel int) Changed {
	var ch Changed
	ch.Total = c.AddTotal(1)
	ch.Penalty = c.AddPenalty((c.Total + 1) / 2 * PenaltyUnit)
	ch.Daily = c.AddDaily(DailyCredit(killerLevel, victimLevel))
	return ch
}

// The death causes (ResolveDeathCause s:0x4e6590) this package's costs read.
const (
	CauseJob     = 1
	CauseCape    = 2
	CausePK      = 3
	CauseMonster = 4
	CauseWar     = 5
)

// DeathTail is GObjPC_OnDeath's tail (s:0x4e6cd7..0x4e6d30) on the victim: a
// monster death lowers a positive penalty by 600, a PK death by 200; either
// then lowers a positive DailyPK by 1. Other causes change nothing.
func (c *Counters) DeathTail(cause int) Changed {
	var ch Changed
	switch cause {
	case CauseMonster:
		if c.Penalty > 0 {
			ch.Penalty = c.AddPenalty(-600)
		}
	case CausePK:
		if c.Penalty > 0 {
			ch.Penalty = c.AddPenalty(-200)
		}
	default:
		return ch
	}
	if c.Daily > 0 {
		ch.Daily = c.AddDaily(-1)
	}
	return ch
}

// WorkOff is s:0x4eb6b0's step for a monster kill (s:0x40fe90), gap being
// the monster's level less the player's: 10 above 3, 7 for 1..3, 5 for
// -3..0, 3 for -6..-4, else 1.
func WorkOff(gap int) int {
	switch {
	case gap > 3:
		return 10
	case gap >= 1:
		return 7
	case gap >= -3:
		return 5
	case gap >= -6:
		return 3
	}
	return 1
}

// Flagged is OnDeath's "murderer victim" (s:0x4e6980): a positive penalty, in
// any death but a war's.
func Flagged(cause, penalty int) bool {
	return cause != CauseWar && penalty >= 1
}

// StateAfterPenalty is s:0x4eae70's state step after a change: a positive
// penalty is a murderer; none is an assaulter while the relation map holds
// anyone, else neutral -- unless the character is dead, when it keeps its
// state (ok false).
func StateAfterPenalty(penalty int, mapEmpty, dead bool) (state byte, ok bool) {
	if penalty != 0 {
		return StateMurderer, true
	}
	if !mapEmpty {
		return StateAssaulter, true
	}
	if dead {
		return 0, false
	}
	return StateNeutral, true
}

// LoginState is s:0x4e1120: no penalty, neutral (an assaulter while the map
// holds anyone); a penalty, a murderer.
func LoginState(penalty int, mapEmpty bool) byte {
	if penalty < 1 {
		if mapEmpty {
			return StateNeutral
		}
		return StateAssaulter
	}
	return StateMurderer
}

// restState is the state an ended fight leaves: a murderer while the penalty
// lasts, else neutral.
func restState(penalty int) byte {
	if penalty == 0 {
		return StateNeutral
	}
	return StateMurderer
}

// Relations is a player's relation map (pc+0x2030): the uids he may hit
// back without a new murder attack, each with the seconds it has left, and
// PeriodicUpdate's "ended" flag (pc+0x8a7).
type Relations struct {
	m     map[uint32]int
	ended bool
}

// Put inserts or refreshes uid with RelationSeconds.
func (r *Relations) Put(uid uint32) {
	if r.m == nil {
		r.m = map[uint32]int{}
	}
	r.m[uid] = RelationSeconds
}

// Refresh refreshes uid only if it is held (s:0x4e25c0's party branch).
func (r *Relations) Refresh(uid uint32) {
	if _, ok := r.m[uid]; ok {
		r.m[uid] = RelationSeconds
	}
}

// Has reports uid held (s:0x4b3d50 / s:0x4f4550).
func (r *Relations) Has(uid uint32) bool {
	_, ok := r.m[uid]
	return ok
}

// Len is the map's size.
func (r *Relations) Len() int { return len(r.m) }

// Clear empties the map (GObjPC::Revive s:0x4df290).
func (r *Relations) Clear() {
	r.m = nil
}

// Tick is CGObjPC::PeriodicUpdate's relation step (s:0x52aa90), once a
// second: every entry loses 1, an entry for a member of the player's party
// is zeroed (sameParty, nil for none), an entry below 1 is removed. Then the
// state: with one entry left at 1 the fight is over now (the rest state, and
// the ended flag set); with none left and the flag clear, an alive player is
// put in the rest state; with the flag set it is cleared instead (slot 0x5c8,
// OPEN). set reports whether the state setter runs.
func (r *Relations) Tick(sameParty func(uint32) bool, penalty int, dead bool) (state byte, set bool) {
	least := 1000000
	for uid, v := range r.m {
		v--
		if sameParty != nil && sameParty(uid) {
			v = 0
		}
		if v < 1 {
			delete(r.m, uid)
			continue
		}
		r.m[uid] = v
		if v < least {
			least = v
		}
	}
	size := len(r.m)
	switch {
	case size == 1:
		if least == 1 {
			r.ended = true
			return restState(penalty), true
		}
		return 0, false
	case !r.ended:
		if size == 0 && !dead {
			return restState(penalty), true
		}
		return 0, false
	}
	r.ended = false
	return 0, false
}

// The assault test's relation types (s:0x4e2260 masks, s:0x4e2730 priority).
const (
	RelFortress = 0x01
	RelCape     = 0x02
	RelJob      = 0x04
	RelGuild    = 0x08
	RelPlain    = 0x10
)

// Side is what s:0x4e2260 reads of one player for the assault test.
type Side struct {
	Cape    byte
	InJob   bool // job state != 4
	Guild   bool // in a guild
	Level   int
	State   byte
	PartyID int64
}

func (s Side) mask() int {
	m := RelPlain
	if s.Guild {
		m |= RelGuild
	}
	if s.InJob {
		m |= RelJob
	}
	if s.Cape != CapeNone {
		m |= RelCape
	}
	return m
}

// relType is s:0x4e2730: the first shared bit by priority 1, 0x20, 0x40, 2,
// 4, 8 (8 only between hostile guilds, else 0x10), else 0x10. The fortress
// and event-world bits are not modelled (OURS).
func relType(a, t Side, hostileGuilds bool) int {
	both := a.mask() & t.mask()
	switch {
	case both&RelCape != 0:
		return RelCape
	case both&RelJob != 0:
		return RelJob
	case both&RelGuild != 0 && hostileGuilds:
		return RelGuild
	}
	return RelPlain
}

// Lawful is s:0x4e23e0(type, target, attacker, 0) for the blow's pair: a
// fight that is no murder attack. Cape enemies, job enemies and guild-war
// enemies are lawful, and so is any hit on a murderer; under level 20 on
// either side nothing is.
func Lawful(a, t Side, jobOpposed, hostileGuilds bool) bool {
	switch relType(a, t, hostileGuilds) {
	case RelCape:
		return CapeEnemies(a.Cape, t.Cape) && !(a.PartyID != 0 && a.PartyID == t.PartyID)
	case RelJob:
		return jobOpposed
	case RelGuild:
		return hostileGuilds
	}
	if a.Level < 20 || t.Level < 20 {
		return false
	}
	return t.State == StateMurderer
}

// Assault is s:0x4e25c0 on a landed blow by a on t: in the same party only
// an existing entry is refreshed; otherwise, unless the fight is lawful, t
// goes into a's map with 20 and a neutral a becomes an assaulter (becomes
// true). blowCounts is the caller's "the blow counts" (param_2).
func Assault(rel *Relations, a, t Side, tUID uint32, jobOpposed, hostileGuilds, blowCounts bool) (becomes bool) {
	if a.PartyID != 0 && a.PartyID == t.PartyID {
		rel.Refresh(tUID)
		return false
	}
	if Lawful(a, t, jobOpposed, hostileGuilds) || !blowCounts {
		return false
	}
	rel.Put(tUID)
	return a.State == StateNeutral
}
