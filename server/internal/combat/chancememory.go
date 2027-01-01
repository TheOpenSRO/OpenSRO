package combat

import (
	"math/rand"
	"sync"
)

// The engine's chance rolls are NOT memoryless. FUN_00599cc0 -- reached from
// Combat_ResolveDamage through GObjPC::FUN_005a1a20 -- keeps a per-actor
// accumulator and rolls against THAT rather than against the raw chance:
//
//	if (chance == 0)   return false;      // no roll taken, no accumulator touched
//	if (chance >= 100) return true;       // likewise
//	roll = rand() % 101;
//	entry = find(container, key);
//	if (entry) {
//	    if (entry.acc < roll) { entry.acc += chance;        return false; }
//	                            entry.acc += chance - 100;  return true;
//	}
//	// first roll for this key
//	if (chance < roll) { insert(key, chance*2);       return false; }
//	                     insert(key, chance*2 - 100); return true;
//
// The two seeds look like special cases and are not: `chance*2` and
// `chance*2 - 100` are exactly what the update rule produces from a starting
// value of `chance`. So the whole function is one rule --
//
//	succeed when acc >= rand()%101, where acc starts at chance
//	then acc += chance        on failure
//	     acc += chance - 100  on success
//
// -- which is bad-luck protection: every failure raises the effective chance by
// the base chance, and every success spends 100 of it. A long dry streak becomes
// progressively more likely to break, and the long-run rate is unchanged.
//
// In Combat_ResolveDamage both player weapon rolls use the caster's
// +0xa30 map. The low 24 bits come from the skill row, with a separate
// high byte for critical ('C', 0x58ed76) and block ('B', 0x58f0c1).

// ChanceKind identifies which accumulator a roll uses. Rolls of different kinds
// never share a streak.
type ChanceKind uint8

const (
	// ChanceCritical is the critical-hit accumulator. The engine's tag for it
	// is 0x43 ('C'), read off the call site inside Combat_ResolveDamage.
	ChanceCritical ChanceKind = iota + 1

	// ChanceBlock is the independent blocking accumulator (tag 0x42).
	ChanceBlock

	// ChanceIgnoreDefence is the roll of a player's p188 (a devil's spirit
	// skill's 'msid', an avatar's 'mdia') to skip a monster's defence (round
	// 838). The engine keys it 0x4D000000 | (skill id & 0xFFFFFF) ('M', READ
	// Combat_ResolveDamage 0x58eddb..0x58ee35); TrueSRO keeps one streak per
	// attacker for it (OURS: not per skill).
	ChanceIgnoreDefence ChanceKind = 0xC0
)

// ChanceStatus is the accumulator of one abnormal state, by its kind (1..25,
// statuseffect.State.Kind). Combat_ApplyStatusEffects (0x590680) rolls every
// state through the same dice as a critical -- GObjPC::RollChance 0x5a1a20 ->
// FUN_00599cc0 -- keyed `kind << 24` in the TARGET's map (`mov ecx,
// 0xN000000; lea edx,[esi+0xa30]` before each call), so each state keeps its
// own streak on each target. READ (round 659).
func ChanceStatus(kind int) ChanceKind { return ChanceKind(0x40 + kind&0x3f) }

// chanceShards spreads the actors over locks of their own (round 1262): one
// lock and one map for the world made every roll wait for every other, and for
// Forget, which walked every actor's streaks at each monster's death.
const chanceShards = 64

type chanceShard struct {
	mu  sync.Mutex
	acc map[int64]map[ChanceKind]int
}

// ChanceTracker holds the engine's per-actor, per-kind chance accumulators.
// The zero value is not usable; call NewChanceTracker. Safe for concurrent use.
type ChanceTracker struct {
	shards [chanceShards]chanceShard
}

// NewChanceTracker returns an empty tracker.
func NewChanceTracker() *ChanceTracker {
	t := &ChanceTracker{}
	for i := range t.shards {
		t.shards[i].acc = map[int64]map[ChanceKind]int{}
	}
	return t
}

func (t *ChanceTracker) shard(actorID int64) *chanceShard {
	return &t.shards[uint64(actorID)%chanceShards]
}

// putLocked files an actor's accumulator for a kind.
func (s *chanceShard) putLocked(actorID int64, kind ChanceKind, v int) {
	kinds := s.acc[actorID]
	if kinds == nil {
		kinds = map[ChanceKind]int{}
		s.acc[actorID] = kinds
	}
	kinds[kind] = v
}

// Forget drops every accumulator belonging to an actor. Call it when the actor
// stops existing -- a monster despawning, a character disconnecting -- so a
// recycled id cannot inherit a stranger's streak.
func (t *ChanceTracker) Forget(actorID int64) {
	if t == nil {
		return
	}
	s := t.shard(actorID)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.acc, actorID)
}

// Accumulated reports an actor's current accumulator for a kind, and whether it
// has rolled at all. Exposed for tests and diagnostics, not for gameplay.
func (t *ChanceTracker) Accumulated(actorID int64, kind ChanceKind) (int, bool) {
	if t == nil {
		return 0, false
	}
	s := t.shard(actorID)
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.acc[actorID][kind]
	return v, ok
}

// RollChanceTracked is RollChance with the engine's bad-luck protection.
//
// A nil tracker falls back to RollChance exactly, so every existing caller and
// test keeps its memoryless behaviour. The trivial outcomes -- a chance of zero
// or of 100 and above -- take no roll and touch no accumulator, matching the
// engine, which returns before it ever looks the actor up.
//
// A nil r takes the maximum outcome, the same convention RollChance, RollDamage
// and RollGold already use in this package.
func RollChanceTracked(chance int, r *rand.Rand, t *ChanceTracker, actorID int64, kind ChanceKind) bool {
	if t == nil {
		return RollChance(chance, r)
	}
	if chance <= 0 {
		return false
	}
	if chance >= 100 || r == nil {
		return true
	}

	s := t.shard(actorID)
	s.mu.Lock()
	defer s.mu.Unlock()

	acc, seen := s.acc[actorID][kind]
	if !seen {
		// The engine's first roll compares the raw chance; the seeds it
		// then stores are this same rule applied once.
		acc = chance
	}

	success := acc >= r.Intn(ChanceRollSides)
	acc += chance
	if success {
		acc -= 100
	}
	s.putLocked(actorID, kind, acc)
	return success
}

// ChanceMemory binds the two roll keys of one blow. A nil pointer or nil
// Tracker means memoryless rolls. Creature attacks use actor IDs in the
// shared tracker. Player weapons use the skill ID for both keys within
// the caster's own tracker, separated by ChanceKind.
type ChanceMemory struct {
	Tracker    *ChanceTracker
	AttackerID int64
	DefenderID int64
}

func (m *ChanceMemory) attacker() int64 {
	if m == nil {
		return 0
	}
	return m.AttackerID
}

func (m *ChanceMemory) defender() int64 {
	if m == nil {
		return 0
	}
	return m.DefenderID
}

// roll takes one chance roll, through the accumulator when there is one.
func (m *ChanceMemory) roll(chance int, r *rand.Rand, actorID int64, kind ChanceKind) bool {
	if m == nil || m.Tracker == nil {
		return RollChance(chance, r)
	}
	return RollChanceTracked(chance, r, m.Tracker, actorID, kind)
}

// RollChanceClamped is RollChanceTracked for a chance that may be NEGATIVE
// (round 881: a state's chance after the target's resist,
// statuseffect.ResistedChance). READ, the dice FUN_00599cc0 (s:0x599cc0):
//
//	if chance == 0: return 0              ; no roll, the accumulator untouched
//	if chance < 100 {
//	    if chance < 0: chance = 0         ; clamped -- and STILL rolled
//	    ... success = accumulator >= rand() % 101 ; accumulator += chance (- 100)
//	}
//
// So a negative chance comes up whenever the actor's accumulator for the kind
// is at or above the roll: about once in 101 a roll for an actor whose
// accumulator is 0 (it starts at the chance, 0, and a failed roll adds 0),
// and never again once it has come up (the accumulator then stands at -100
// and nothing is added).
// A nil tracker or a nil r never lands a negative chance.
func RollChanceClamped(chance int, r *rand.Rand, t *ChanceTracker, actorID int64, kind ChanceKind) bool {
	if chance >= 0 {
		return RollChanceTracked(chance, r, t, actorID, kind)
	}
	if t == nil || r == nil {
		return false
	}
	s := t.shard(actorID)
	s.mu.Lock()
	defer s.mu.Unlock()
	acc := s.acc[actorID][kind] // unseen: the clamped chance, 0
	success := acc >= r.Intn(ChanceRollSides)
	if success {
		acc -= 100
	}
	s.putLocked(actorID, kind, acc)
	return success
}
