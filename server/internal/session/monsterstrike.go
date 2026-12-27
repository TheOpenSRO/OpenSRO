package session

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The monster's blow as a zone push (round 541): the server half of round
// 540's client (docs/protocol/monster_ai.md, "The strike and spawn pushes";
// client/scripts/net/combat.gd decode_monster_attacked). A counterattack is
// resolved in performAttack's counter branch (rounds 254 and 505), now
// monsterStrike below, and until this round its outcome reached only the
// attacker, inside that attack's OpAttackResult. OpMonsterAttacked repeats the
// same outcome to everyone in the zone, the attacker included, so the other
// players can draw the blow. It adds no number of its own.
//
// Behind cmd/server's -monster-strike-push (OPENSRO_MONSTER_STRIKE_PUSH),
// which is OFF by default: off, nothing is sent and the wire is what it was.
// It is flipped only once a client release that draws the push is out; an
// older client ignores 0x007D with an "unhandled opcode" warning.
//
// An additive placeholder like every opcode here
// (docs/protocol/PROTOCOL_DECISION.md). 0x007D was free: before round 540 no
// non-test file under server/ or client/scripts/net used it, and before this
// round none under server/ did (grep, 2026-09-24).
const OpMonsterAttacked uint16 = 0x007d // server -> every session in the zone, the attacker too: one monster's blow

// MonsterAttackedSize is an OpMonsterAttacked payload's length: s64 monster,
// s64 target character, s32 damage, u8 flags, s32 target HP, s64 death exp
// lost (docs/protocol/monster_ai.md's table row; the client's
// CombatNet.MONSTER_ATTACKED_SIZE).
const MonsterAttackedSize = 33

// OpMonsterAttacked's flag bits, the client's CombatNet.STRIKE_* (round 540).
const (
	StrikeCritical   uint8 = 0x01 // the monster's critical (AttackResult.MonsterCritical)
	StrikeBlocked    uint8 = 0x02 // the target's shield blocked it (AttackResult.PlayerBlocked)
	StrikeTargetDied uint8 = 0x04 // the blow killed the target (AttackResult.PlayerDied)
	// StrikeStatusTick (round 659's review, OURS): not a swing but a state's
	// damage tick (status.go) -- the client draws no monster attack for it.
	// Retail's message for a death by a tick is not read (OPEN).
	StrikeStatusTick uint8 = 0x08
	// An extra target of the same swing. Draw the hit without replaying
	// the caster's clip or turning the monster away from its target.
	StrikeSecondary uint8 = 0x10
)

// MonsterAttacked is the OpMonsterAttacked payload: monster MonsterID struck
// character TargetCharacterID. Every field is the attacker's OpAttackResult's
// own number for that counter: Damage is PlayerDamageTaken (0 when blocked),
// TargetHP is PlayerHP (after a death, the HP the target was put back on its
// feet with -- or 0 under -player-dead-state, round 549) and DeathExpLost is
// DeathExpLost.
type MonsterAttacked struct {
	MonsterID         int64
	TargetCharacterID int64
	Damage            int32
	Critical          bool
	Blocked           bool
	TargetDied        bool
	// StatusTick marks a state's damage tick rather than a blow
	// (StrikeStatusTick).
	StatusTick   bool
	Secondary    bool
	TargetHP     int32
	DeathExpLost int64
	// Wall is the blow's meeting with the target's protection wall (round
	// 640, walls.go): a strict suffix after the 33 bytes, present only when
	// the blow met a wall -- or when SkillID follows it.
	Wall WallInfo
	// SkillID is the attack skill the monster swung (round 785): retail's
	// 0xB070 names it (u32 skillId, the AI-picked row's CRefSkill+4 that
	// 0x5411a0 posts as a 0x7070 to the monster's own command source; READ),
	// and the client keys the swing's clip (skilleffect.txt skillaniset2),
	// its swing and shout sounds and the blow's hit sound by it. A u32 after
	// the wall block, which is then always written (13 zero bytes when the
	// blow met no wall); 0 writes neither, so a blow without one is byte for
	// byte what it was.
	SkillID int64
	// Hits lists the blows of a multi-hit swing (round 880): retail's 0xB070
	// carries one damage entry per blow of the skill's 'mc' count, each with
	// its own critical bit (MEASURED: `442 ; 463`, `critical 3888 ; 2144`).
	// A u8 count and then, per blow, an s32 damage and a u8 of the Strike*
	// flags, after the skill id -- written only for two blows or more, so a
	// one-blow swing is byte for byte what it was. Damage is their sum,
	// Critical set when any was, Blocked when all were. The layout is OURS.
	Hits StrikeHits
	// Knock is the blow's knockdown or knockback of its target (round 894,
	// monsterknock.go PlayerKnock): a strict suffix after the blow list, whose
	// count byte is then always written (0 for a one-blow swing).
	Knock PlayerKnock
}

// StrikeHits is a swing's blow list: the first N of Blows (a fixed array, so
// the message stays comparable).
type StrikeHits struct {
	N     uint8
	Blows [MaxStrikeHits]StrikeHit
}

// add appends one blow; past MaxStrikeHits it is dropped from the list (the
// swing's total still carries it).
func (h *StrikeHits) add(b StrikeHit) {
	if int(h.N) < MaxStrikeHits {
		h.Blows[h.N] = b
		h.N++
	}
}

// List is the blows as a slice.
func (h StrikeHits) List() []StrikeHit { return h.Blows[:h.N] }

// StrikeHit is one blow of a multi-hit swing (MonsterAttacked.Hits).
type StrikeHit struct {
	Damage   int32
	Critical bool
	Blocked  bool
}

// MaxStrikeHits bounds a swing's blow list on the wire (the largest 'mc'
// count in the skill table is 5, MEASURED).
const MaxStrikeHits = 8

func (m *MonsterAttacked) Encode() []byte {
	out := make([]byte, MonsterAttackedSize)
	binary.LittleEndian.PutUint64(out[0:8], uint64(m.MonsterID))
	binary.LittleEndian.PutUint64(out[8:16], uint64(m.TargetCharacterID))
	binary.LittleEndian.PutUint32(out[16:20], uint32(m.Damage))
	var flags uint8
	if m.Critical {
		flags |= StrikeCritical
	}
	if m.Blocked {
		flags |= StrikeBlocked
	}
	if m.TargetDied {
		flags |= StrikeTargetDied
	}
	if m.StatusTick {
		flags |= StrikeStatusTick
	}
	if m.Secondary {
		flags |= StrikeSecondary
	}
	out[20] = flags
	binary.LittleEndian.PutUint32(out[21:25], uint32(m.TargetHP))
	binary.LittleEndian.PutUint64(out[25:33], uint64(m.DeathExpLost))
	hits := m.Hits.List()
	if len(hits) < 2 {
		hits = nil
	}
	knock := m.Knock.Kind != 0
	if m.Wall == (WallInfo{}) && m.SkillID == 0 && hits == nil && !knock {
		// No wall: the 33 bytes as they were (round 640's suffix is only
		// there when the blow met one).
		return out
	}
	out = append(out, m.Wall.encode()...)
	if m.SkillID == 0 && hits == nil && !knock {
		return out
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(m.SkillID))
	if hits == nil && !knock {
		return out
	}
	// Round 880: the blow list, after the skill id (0 when none is named).
	out = append(out, uint8(len(hits)))
	for _, h := range hits {
		out = binary.LittleEndian.AppendUint32(out, uint32(h.Damage))
		var f uint8
		if h.Critical {
			f |= StrikeCritical
		}
		if h.Blocked {
			f |= StrikeBlocked
		}
		out = append(out, f)
	}
	// Round 894: the knock, after the list.
	return m.Knock.appendTo(out)
}

// MonsterAttackedSkillOffset is where OpMonsterAttacked's skill id sits:
// after the 33 bytes and the 13-byte wall block (round 785).
const MonsterAttackedSkillOffset = MonsterAttackedSize + wallInfoSize

// skillFrom decodes the round-785 skill id, 0 when a payload predates it.
func skillFrom(data []byte) int64 {
	if len(data) < MonsterAttackedSkillOffset+4 {
		return 0
	}
	return int64(binary.LittleEndian.Uint32(data[MonsterAttackedSkillOffset:]))
}

// strikeSkillID is the skill a monster's blow names (round 785): the swing's
// drawn skill, or -- for the counter and a swing with none drawn, which roll
// the primary range (monsterStrike) -- the species' primary attack skill,
// characterdata col 83, first in Monster.Skills. 0 when it has no list.
func strikeSkillID(m combat.Monster, skill combat.MonsterSkill) int64 {
	if skill.ID != 0 {
		return skill.ID
	}
	if len(m.Skills) > 0 {
		return m.Skills[0].ID
	}
	return 0
}

// DecodeMonsterAttacked refuses a payload shorter than 33 bytes and ignores
// bytes past the 33rd, as the client does (CombatNet.decode_monster_attacked).
// Only tests call it -- the message goes server to client.
func DecodeMonsterAttacked(data []byte) (*MonsterAttacked, error) {
	if len(data) < MonsterAttackedSize {
		return nil, fmt.Errorf("session: decoding MonsterAttacked: %d bytes, want %d", len(data), MonsterAttackedSize)
	}
	flags := data[20]
	return &MonsterAttacked{
		MonsterID:         int64(binary.LittleEndian.Uint64(data[0:8])),
		TargetCharacterID: int64(binary.LittleEndian.Uint64(data[8:16])),
		Damage:            int32(binary.LittleEndian.Uint32(data[16:20])),
		Critical:          flags&StrikeCritical != 0,
		Blocked:           flags&StrikeBlocked != 0,
		TargetDied:        flags&StrikeTargetDied != 0,
		StatusTick:        flags&StrikeStatusTick != 0,
		Secondary:         flags&StrikeSecondary != 0,
		TargetHP:          int32(binary.LittleEndian.Uint32(data[21:25])),
		DeathExpLost:      int64(binary.LittleEndian.Uint64(data[25:33])),
		Wall:              wallFrom(data[33:]),
		SkillID:           skillFrom(data),
		Hits:              hitsFrom(data),
		Knock:             knockFrom(data),
	}, nil
}

// hitsFrom decodes the round-880 blow list after the skill id, empty when a
// payload carries none.
func hitsFrom(data []byte) StrikeHits {
	var hits StrikeHits
	at := MonsterAttackedSkillOffset + 4
	if len(data) < at+1 {
		return hits
	}
	n := int(data[at])
	at++
	if n < 2 || n > MaxStrikeHits || len(data) < at+5*n {
		return hits
	}
	for i := 0; i < n; i++ {
		hits.add(StrikeHit{
			Damage:   int32(binary.LittleEndian.Uint32(data[at : at+4])),
			Critical: data[at+4]&StrikeCritical != 0,
			Blocked:  data[at+4]&StrikeBlocked != 0,
		})
		at += 5
	}
	return hits
}

// wallFrom decodes the wall suffix, zero when a payload predates it.
func wallFrom(b []byte) WallInfo {
	w, _ := decodeWallInfo(b)
	return w
}

// monsterStrikePush is cmd/server's -monster-strike-push, OFF by default. An
// atomic rather than a plain variable because cmd/server sets it on the boot
// goroutine and performAttack reads it on session readers and keep-up
// goroutines.
var monsterStrikePush atomic.Bool

// SetMonsterStrikePush turns the strike push on or off. cmd/server calls it
// once at boot, before the gateway serves, with -monster-strike-push.
func SetMonsterStrikePush(on bool) { monsterStrikePush.Store(on) }

// strikeDeps is what a monster's counterattack reads and writes: the
// defender's character row, the gear it wears and wears down, the item table
// that gear resolves against, the mana pool a death refills, and -- for the
// dead state (round 549) -- the world hub that keeps the life state and the
// potion queue a death empties. hub nil means no dead state can be kept, so a
// kill respawns as with the flag off; cmd/server passes both.
type strikeDeps struct {
	retaliation   *combatDeps
	counterReturn *int // synchronous counter only: publish reflection after the attack result
	chars         character.Store
	eq            equipment.Store
	items         combat.ItemLookup
	mp            *mana.Tracker
	hub           *world.Hub
	potions       *PotionQueue
}

// monsterStrikeOutcome is what one counterattack did to its target: the
// numbers performAttack copies into the attacker's OpAttackResult
// (PlayerDamageTaken, MonsterCritical, PlayerBlocked, PlayerDied, PlayerHP,
// DeathExpLost) and the push repeats.
type monsterStrikeOutcome struct {
	damage       int
	critical     bool
	blocked      bool
	died         bool
	hp           int
	deathExpLost int64
	// dropped is a blow whose damage left its target at 0 HP but which lost
	// the kill to another (round 550; the arbiter is killLock since round
	// 551): the target was already in the dead state, or already back on her
	// feet, when this blow read her back under the lock. The blow is
	// UNREPORTED -- its damage is in the pool the winner read (or under the
	// winner's RespawnHP), but performAttack's result carries no counter,
	// runStrike pushes nothing, and no penalty is charged for it -- the
	// engine's GObjPC::FUN_004a87d0 landing nothing on a character whose life
	// state is not 1 (`cmp al,0x1` at 0x4a87e8) being the nearest thing to it
	// (round 555 corrected "nothing landed"). The other fields are zero.
	dropped bool
	// wall is the blow's meeting with the target's protection wall (round
	// 640): when Absorbed, the wall took it and the target nothing.
	wall WallInfo
	// hits lists a multi-hit swing's blows (round 880, MonsterAttacked.Hits);
	// empty for a swing of one blow.
	hits StrikeHits
	// knock is the blow's knock of its target (round 894, knockPlayer).
	knock PlayerKnock
}

// A character's HP debits may run concurrently. Revives, regeneration
// and death settlement take the exclusive side of the same lock.
// The store orders simultaneous hits. Publish the transition to zero
// before releasing the read lock, so a hit which merely found zero
// cannot claim the death while the winning store call is returning.
type lifeGuard struct {
	sync.RWMutex
	lethal atomic.Bool
}

var killLocks sync.Map

func killLock(id int64) *lifeGuard {
	if l, ok := killLocks.Load(id); ok {
		return l.(*lifeGuard)
	}
	l, _ := killLocks.LoadOrStore(id, new(lifeGuard))
	return l.(*lifeGuard)
}

func (l *lifeGuard) debit(ctx context.Context, chars character.Store, hub *world.Hub, id int64, damage int) (hp int, emptied, dropped bool, err error) {
	// An in-progress instant respawn must not take a second hit from
	// a worker that arrived during death settlement.
	if l.lethal.Load() {
		return 0, false, true, nil
	}
	l.RLock()
	defer l.RUnlock()
	if l.lethal.Load() || deadCharacter(hub, id) {
		return 0, false, true, nil
	}
	hp, emptied, err = chars.ApplyDamage(ctx, id, damage)
	if err == nil && emptied && damage > 0 {
		l.lethal.Store(true)
	}
	return hp, emptied, false, err
}

// applyBlow owns the transition and its consequences. No session-global
// cause is left behind if the victim was healed or another hit won.
// A skill can spend the caster's last HP without killing them. When
// no debit owns zero, the first damaging hit still finishes that life.
func applyBlow(ctx context.Context, chars character.Store, hub *world.Hub, id int64, damage int, onKill func(*character.Character) error) (hp int, dropped bool, err error) {
	l := killLock(id)
	hp, emptied, dropped, err := l.debit(ctx, chars, hub, id, damage)
	if err != nil || dropped || hp > 0 || damage <= 0 {
		return hp, dropped, err
	}
	l.Lock()
	defer l.Unlock()
	if emptied {
		defer l.lethal.Store(false)
	} else if l.lethal.Load() {
		return 0, true, nil
	}
	c, err := fallen(ctx, chars, hub, id)
	if err != nil || c == nil {
		return 0, true, err
	}
	return 0, false, onKill(c)
}

// fallen decides, under characterID's kill lock (the caller holds it), whether
// a blow that left her pool at 0 is THE kill: her row when she is not in the
// dead state and her HP is still 0 -- the caller completes the death from that
// row; nil when another kill has already put her in life state 2 or back on
// her feet, or a heal landed between the blow's write and the lock. In the
// heal's case the damage DID land -- the pool went to 0 -- and the heal
// covered it: the blow is then unreported (no push, no counter, no penalty),
// and with -player-dead-state on a potion step in that microsecond window
// keeps her alive at the healed HP with no death. Not an exploit -- she stays
// killable by the next blow -- and disclosed (round 551; wording corrected in
// round 555 from "that blow landed nothing").
func fallen(ctx context.Context, chars character.Store, hub *world.Hub, characterID int64) (*character.Character, error) {
	if deadCharacter(hub, characterID) {
		return nil, nil
	}
	c, err := chars.GetByID(ctx, characterID)
	if err != nil {
		return nil, err
	}
	if c.HP > 0 {
		return nil, nil
	}
	return c, nil
}

// wearerStats is a character's total Strength and Intellect (param 1 / 2, the
// worn items' options included) for its armour's reinforce (round 875): the
// base the character store last saw (character.BaseStats -- no read per
// swing) or, failing that, one read.
func wearerStats(ctx context.Context, chars character.Store, characterID int64) (str, intel int) {
	if s, i, ok := character.BaseStats(characterID); ok {
		b := character.BonusOf(characterID)
		return s + b.Str, i + b.Int
	}
	if chars == nil {
		return 0, 0
	}
	if c, err := chars.GetByID(ctx, characterID); err == nil && c != nil {
		return c.TotalStr(), c.TotalInt()
	}
	return 0, 0
}

// message is the outcome as the OpMonsterAttacked the zone is sent.
func (o monsterStrikeOutcome) message(monsterID, targetID int64) *MonsterAttacked {
	return &MonsterAttacked{
		MonsterID: monsterID, TargetCharacterID: targetID,
		Damage: int32(o.damage), Critical: o.critical, Blocked: o.blocked, TargetDied: o.died,
		TargetHP: int32(o.hp), DeathExpLost: o.deathExpLost, Wall: o.wall, Hits: o.hits, Knock: o.knock,
	}
}

// monsterStrike is a surviving monster's counterattack on characterID, whose
// level is playerLevel: the monster's blow through the same pipeline a
// player's takes, the gear it wears, the damage, and -- on a death -- the
// experience penalty, the end of the keep-up and then either the respawn and
// the mana refill (the default) or, under -player-dead-state, the dead state
// (markDead). performAttack calls it once CounterattackReady has said the
// monster may strike. It is performAttack's counter branch moved here
// unchanged in round 541 (rounds 254 and 505); only its result is returned
// instead of written into the AttackResult, so the push can repeat it.
//
// skill is the attack skill the swing fires (round 554): BATTLE's armed pick,
// whose 'att' block the blow rolls in place of the monster's primary range.
// The zero value -- performAttack's counter, and a monster with no skill list
// -- is the primary range, monster.AttackMin/AttackMax, as before.
func monsterStrike(ctx context.Context, deps strikeDeps, monster combat.Monster, skill combat.MonsterSkill, characterID int64, playerLevel int) (monsterStrikeOutcome, error) {
	return monsterStrikeWithShare(ctx, deps, monster, skill, characterID, playerLevel, 100)
}

// READ 0x58f590: apply the collector's share to each resolved hit
// individually, before adding the damage of a multi-hit swing.
func monsterStrikeWithShare(ctx context.Context, deps strikeDeps, monster combat.Monster, skill combat.MonsterSkill, characterID int64, playerLevel, share int) (monsterStrikeOutcome, error) {
	chars, eq, items := deps.chars, deps.eq, deps.items
	// Round 800: a blow taken is the battle state (jobsuit.go).
	markBattle(deps.hub, characterID, time.Now())
	var out monsterStrikeOutcome
	// READ 0x59b480. Retarget before reading the victim's armor, walls
	// or status effects. A mounted character's equipment never protects the mount.
	if mount := riderMount(characterID); mount != nil {
		cosWorld.mu.Lock()
		row, uid, alive := mount.combatStatsLocked(), mount.uid, mount.liveLocked()
		cosWorld.mu.Unlock()
		// Never redirect a stale mount hit onto its rider during dismount.
		if !alive {
			return monsterStrikeOutcome{dropped: true}, nil
		}
		out = monsterBlowOnCOS(monster, skill, row, int64(uid), share)
		if _, _, _, ok := cosTakeDamageBy(mount, out.damage, 0); !ok {
			return monsterStrikeOutcome{dropped: true}, nil
		}
		hp, _, err := chars.ApplyDamage(ctx, characterID, 0)
		if err != nil {
			return monsterStrikeOutcome{}, fmt.Errorf("combat: reading the rider: %w", err)
		}
		out.hp = hp
		return out, nil
	}
	// Round 875: a skill whose 'att' mask is magical only (0x8 without 0x4)
	// takes the magical formula: magic defence (param 6, the armour's MDInt
	// x Int) and the accessories' magical absorption (param 8), and it cannot
	// be a critical (the roll at s:0x58e80b needs the 0x4 bit). READ
	// (Combat_ResolveDamage s:0x58f15d / s:0x58f186, each formula returns 0
	// unless its bit is set; a mask with both bits runs both and sums them --
	// no monster skill in the retail table carries both, MEASURED by the
	// census in round 875's entry, so that case is not built).
	at := combat.AttackType(skill.AttType)
	magical := skill.ID != 0 && at.IsMagical() && !at.IsPhysical()
	str, intel := wearerStats(ctx, chars, characterID)
	// Round 880: the defence comes off unrounded, as the engine's float
	// param 5 / 6 does (defenderDefenceExact).
	var armor float64
	var err error
	if magical {
		armor, err = defenderMagicArmorExact(ctx, characterID, intel, eq, items)
	} else {
		armor, err = defenderArmorExact(ctx, characterID, str, eq, items)
	}
	if err != nil {
		return monsterStrikeOutcome{}, fmt.Errorf("combat: reading armor: %w", err)
	}
	// A monster attacks with its SKILL's damage range (characterdata col 83
	// -> that skill's 'att' param), rolled the same way a weapon is. The
	// flat disclosed Attack remains only for a monster with no range.
	raw := monster.Attack
	rollAgain := func() int { return raw }
	// A swing of a drawn skill rolls THAT skill's 'att' block (round 554). A
	// block whose max is 0 -- MSKILL_CH_WATERGHOST_ATTACK02 169, att
	// 9,0,0,0,100 (its effect is a `ps` param OpenSRO has no status system
	// for) -- deals nothing, explicitly: monsterBlow's AttackMax <= 0 branch
	// is the flat disclosed Attack for a monster with no range at all, which
	// a zero-damage skill is not, and the pipeline below is skipped rather
	// than run on a 0 (its floor band and level term each raise a 0 to 1).
	// combat.Monster's own range stands in for the swing's when no skill is
	// named.
	swung := monster
	if skill.ID != 0 {
		swung.AttackMin, swung.AttackMax = skill.AttMin, skill.AttMax
		if skill.AttMax <= 0 {
			hp, _, err := chars.ApplyDamage(ctx, characterID, 0)
			if err != nil {
				return monsterStrikeOutcome{}, fmt.Errorf("combat: applying counterattack: %w", err)
			}
			out.hp = hp
			// A zero-damage skill's states still land (round 659): this is
			// MSKILL_CH_WATERGHOST_ATTACK02's poison.
			if hp > 0 {
				if skill.Status != "" {
					standOnHit(deps.hub, characterID, 0)
					statusFX.hitCharacter(deps.hub, characterID, false)
				}
				statusFX.applyToCharacter(ctx, deps, monster, skill, characterID)
			}
			return out, nil
		}
	}
	if swung.AttackMax > 0 {
		// WHERE in that range the blow lands is the same centre-biased
		// roll the player's attack takes, with the sides swapped: the
		// monster's attack rate (its col 77 through its debuffs,
		// monsterAttackRate) against the player's whole parry rate, 10 +
		// level + armour (playerEra). Round 894: the armour term alone
		// used to stand in for the rate, and a 0 there took the uniform
		// roll -- every naked character -- where the engine's p9 is 10 +
		// level (READ, Formula_DamageCentrePercent s:0x40fdd0).
		era := playerEra(ctx, characterID, playerLevel, eq, items)
		raw = monsterBlow(swung, playerLevel, era)
		// Round 880: each further blow of a multi-hit skill rolls its own
		// place in the range (rollAgain, below).
		rollAgain = func() int { return monsterBlow(swung, playerLevel, era) }
	}
	// A blocked blow deals NOTHING, and the whole damage pipeline is
	// skipped rather than reduced to zero -- which is exactly what the
	// real resolve function does: a successful block jumps past every
	// Formula_Mitigate* call and leaves the damage record at its
	// zero-initialised value. So the roll comes first, and mitigation,
	// the critical and the level term are the things it skips.
	// The counterattack is the same pipeline with the roles swapped: the
	// monster is the attacker, so its Critical applies and the player's
	// shield is what blocks. combat.ResolveBlow does not care which side
	// is a player, which is the point of it being one function.
	// THE PROTECTION WALL (round 640, walls.go). Combat_ResolveDamage
	// (0x58e5f0, READ) looks at the target's wall (pc+0xc0c) before anything
	// else touches the target's own entry. While the wall has HP it resolves
	// the blow against the wall -- FUN_0040ebe0 / FUN_0040eef0, the mitigation
	// formulas with the defender's params 5 and 7 replaced by 'pw' value[2]
	// (flat) and value[3] (percent), the critical flag shared with the
	// target's entry -- and accumulates that damage on the wall BEFORE the
	// absorb test (buff.Books.HitWall). When the blow's type is one the wall
	// covers (buff.WallAbsorbs) the target's entry is marked 8 and skips the
	// rest: no block roll, no mitigation, no armour or shield wear, no HP.
	// Otherwise the blow lands as below. The wall is looked for first
	// (round 640's review): monsterBlowType reads the skill table, which a
	// blow on an unwalled player never needs.
	// Round 894: the monster's critical with its skill's 'cr', physical
	// blows only (monsterCritChance) -- computed once a swing, as the engine
	// computes it once a cast before its target loop (READ s:0x58e5f0), and
	// shared by the wall and the target.
	critChance := monsterCritChance(monster, skill, playerEvadeCrit(ctx, characterID, eq))
	dealt := statusFX.monsterDealtFactor(monster.ID)
	var wallCrit bool
	if buffBooks.HoldsWall(characterID) {
		hit, ok := buffBooks.HitWall(characterID, monsterBlowType(ctx, monster, skill), func(w buff.Wall) int {
			b := resolveBlow(raw, float64(w.DefPct), w.Def,
				critChance, 0,
				monster.Level, playerLevel, monster.ID, characterID)
			wallCrit = b.Critical
			return areaShare(scaleMonsterHit(b.Damage, dealt), share)
		})
		if ok {
			out.wall = WallInfo{Absorbed: hit.Absorbed, Broke: hit.Broke, Critical: wallCrit,
				Damage: int32(hit.Damage), HP: int32(hit.HP), Max: int32(hit.Max)}
		}
		if ok && hit.Absorbed {
			hp, _, err := chars.ApplyDamage(ctx, characterID, 0)
			if err != nil {
				return monsterStrikeOutcome{}, fmt.Errorf("combat: reading the walled target: %w", err)
			}
			out.hp = hp
			if hp > 0 {
				standOnHit(deps.hub, characterID, 0)
				statusFX.hitCharacter(deps.hub, characterID, false)
			}
			out.critical = wallCrit
			slog.Info("wall: took a blow", "character_id", characterID, "monster", monster.ID, "damage", hit.Damage,
				"wall", hit.HP, "max", hit.Max, "critical", wallCrit, "caster hp", hp)
			// A broken wall is ended by the caller once this blow's
			// messages are out (endBrokenWall), as retail's book update
			// ends it after the action's packet.
			return out, nil
		}
	}
	// Round 875: the skill's 'att' percentage applies after the mitigation and
	// before the critical, the level term and the floor band
	// (combat.ResolveModifiedBlow).
	mitigation := playerMitigationPercent(ctx, characterID, eq, items, magical)
	// The player's block with the bonus the blow's type selects (p136..139,
	// round 894; the zero skill's mask is unknown and keeps p136).
	blockChance := combat.EvadedChance(defenderBlock(ctx, characterID, eq, items, at), monsterEvasion)
	mods := combat.NeutralModifiers()
	mods.Magical = magical
	mods.KeepBlocked = keepsBlocked(characterID)
	mods.Power = playerAbsorption(characterID, magical, at)
	mods.Final = dealt * statusFX.takenFactor(characterID)
	counter := out.monsterHits(monster, skill, characterID, playerLevel, raw, rollAgain, combat.Mitigation{Flat: armor, Percent: mitigation}, critChance, blockChance, mods, share)
	incoming := counter.Damage
	var drained bool
	if incoming > 0 || counter.Held > 0 {
		incoming, drained = defendMonster(ctx, deps, characterID, monster, magical, &out.hits, incoming, counter.Held)
	}
	// The counterattack wears the defender's gear: a blocked hit the
	// shield, any other hit one armour piece.
	broke := false
	if counter.Blocked {
		broke = wearShield(ctx, eq, characterID)
	} else if counter.Damage > 0 {
		broke = wearArmour(ctx, eq, characterID)
	}
	if broke {
		clampHP(ctx, deps.chars, characterID) // round 769's review F2
	}
	out.damage = incoming
	out, err = landMonsterBlow(ctx, deps, monster, characterID, out)
	if err != nil || out.dropped {
		return out, err
	}
	if incoming > 0 {
		metrics.Damage("player", "monster", incoming)
	}
	if out.died {
		return out, nil
	}
	hp := out.hp
	if drained && hp > 0 {
		var stats RegenDeps
		if d, ok := skillDeps(); ok && d.chars == deps.chars {
			stats.Skills = d.skills
		}
		pushStats(ctx, deps, stats, characterID)
	}
	// Round 894: the skill's knockdown or knockback (monsterknock.go), rolled
	// before the sitter stands -- a seated target is not knocked (READ).
	out.knock = knockPlayer(deps, monster, skill, characterID, playerLevel, hp, counter.Blocked)
	// A blow that lands stands a sitter up (Combat_ApplyActionEffects'
	// FUN_004b1480(0) at 0x593aec; round 607, motion.go).
	standOnHit(deps.hub, characterID, incoming)
	if hp > 0 {
		statusFX.hitCharacter(deps.hub, characterID, magical && counter.Damage > 0)
		if !counter.Blocked {
			statusFX.applyToCharacter(ctx, deps, monster, skill, characterID)
		}
	}
	return out, nil
}

// Resolve the penalty only for the successful killing blow (0x4e6590).
func landMonsterBlow(ctx context.Context, deps strikeDeps, monster combat.Monster, characterID int64, out monsterStrikeOutcome) (monsterStrikeOutcome, error) {
	match := eventMatchOf(characterID)
	hp, dropped, err := applyBlow(ctx, deps.chars, deps.hub, characterID, out.damage, func(c *character.Character) error {
		cause := deathCause{killerLevel: monster.Level}
		if kind := jobMobKind(monster.CodeName); kind != 0 {
			cause.job = jobs.JobDeathByMonster(jobStateNow(ctx, characterID), kind)
			cause.thief = !cause.job && kind == jobs.MobNPCThief
		}
		standOnHit(deps.hub, characterID, out.damage)
		var e error
		// Round 1040: a death in the arena costs nothing.
		if match != nil {
			cause = deathCause{killerLevel: monster.Level, cape: true}
		} else if fortressDeath(deps.hub, characterID) { // round 1058
			cause = deathCause{killerLevel: monster.Level, fortress: true}
		}
		out, e = finishKill(ctx, deps, c, cause, out)
		return e
	})
	if err != nil {
		return monsterStrikeOutcome{}, fmt.Errorf("combat: applying counterattack: %w", err)
	}
	if dropped {
		return monsterStrikeOutcome{dropped: true}, nil
	}
	// Round 1139: her fighter goes for it. The instant respawn is a revive,
	// which forgets it; a state's tick names no monster.
	if monster.ID != 0 && (!out.died || playerDeadState.Load()) {
		noteOwnerStruck(characterID, monster.ID)
	}
	if !out.died {
		out.hp = hp
	} else if match != nil {
		match.playerDied(characterID, 0)
	}
	return out, nil
}

// finishKill runs under the victim's exclusive life lock.
func finishKill(ctx context.Context, deps strikeDeps, c *character.Character, cause deathCause, out monsterStrikeOutcome) (monsterStrikeOutcome, error) {
	chars, mp, characterID := deps.chars, deps.mp, c.ID
	out.died = true
	forgetPlayerKnock(characterID)
	// Where she fell is her death point (round 778, scroll.go): the death
	// path's GObjPC::FUN_004e0330 (from CGObjPC vslot_306, 0x529b10), which
	// the reverse return scroll's option 3 sends her back to. Before the
	// flag-off respawn moves her.
	recordDeathPoint(ctx, chars, deps.hub, characterID)
	// A death ends a scroll's cast (round 779, scroll.go): CGObjPC
	// vslot_306 / vslot_307 run the 0x705B handler when the state is set.
	cancelScrollForDeath(deps.hub, characterID)
	// Round 897 (freepvp.go, INFERRED): a death ends a pending cape change;
	// the cape itself stays.
	cancelCapeChange(deps.hub, characterID)
	// The COS she rides is done with (round 795: CGObjPC vslot_306/307 ->
	// PC_ReleaseCOS(ridden, 1), READ): dismounted and deleted.
	cosOwnerDied(characterID)
	// Her states end with her (round 659, status.go).
	statusFX.endCharacter(deps.hub, characterID)
	// Dying costs experience, above level 10. Real: GObjPC_OnDeath
	// multiplies the level's EXP unit -- the same field a kill is
	// paid from -- by 100 when a monster did the killing and the
	// victim carries no PK penalty points; round 897 reaches the other
	// three (pk.go). See leveldata.DeathPenaltyExp for them and for why
	// the reduction stat is left out.
	// Round 864: this death's loss replaces the last one's (0 until the
	// penalty below says otherwise; resurrectfill.go). Round 874: the
	// original clears its record (pc+0x1ce0) at every revive
	// (GObjPC::Revive s:0x4df2e8) and sets it at a negative
	// GainExpAndLevel (s:0x4e5710, loseExp), so a death that costs nothing
	// finds it 0 here as there.
	noteDeathLoss(characterID, 0)
	// Round 897 (pk.go): OnDeath's cause and flag. A victim with PK penalty
	// points is flagged in any death but a war's -- x100 by a player, x300 by
	// a monster, and SP besides; the tail then lowers his counters.
	pkCause := pvp.CauseMonster
	if cause.byPlayer {
		pkCause = pvp.CausePK
		if cause.war {
			pkCause = pvp.CauseWar
		}
	}
	flagged := !cause.fortress && pvp.Flagged(pkCause, pkCountersOf(characterID).Penalty)
	noteCapeDeath(characterID, cause.cape)
	if levelTable != nil && cause.job {
		// A job death (round 802, jobpvp.go): the cause-1 handler's penalty
		// instead of GObjPC_OnDeath's.
		unlock := character.LockLeveling(characterID)
		if fresh, err := chars.GetByID(ctx, characterID); err == nil {
			c = fresh
		}
		out.deathExpLost = jobDeathPenalty(ctx, chars, deps.hub, mp, c, cause.killerLevel)
		unlock()
	} else if cause.cape {
		// Round 897: a cape enemy's kill (cause 2) costs nothing -- no exp,
		// no SP, no counters (s:0x4e6ec0 dispatches it to no penalty).
	} else if levelTable != nil && cause.fortress {
		unlock := character.LockLeveling(characterID)
		if fresh, err := chars.GetByID(ctx, characterID); err == nil {
			c = fresh
		}
		if loss, ok := levelTable.FortressDeathPenaltyExp(c.Level, cause.byPlayer); ok && loss > 0 {
			if _, err := loseExp(ctx, chars, deps.hub, mp, c, loss); err != nil {
				unlock()
				return monsterStrikeOutcome{}, fmt.Errorf("combat: applying a fortress death's penalty: %w", err)
			}
			out.deathExpLost = loss
		}
		unlock()
	} else if levelTable != nil {
		// The EXP is re-read under the leveling lock (round 712: a party
		// member's kill can pay this character from another goroutine
		// between fallen's read and this write).
		unlock := character.LockLeveling(characterID)
		if fresh, err := chars.GetByID(ctx, characterID); err == nil {
			c = fresh
		}
		// Round 844 (lane V): a player's kill of an unflagged victim (a war
		// death, cause 5, s:0x4e6980) takes the KilledByPlayer multiplier.
		mult := leveldata.DeathPenaltyKilledByMonster
		if flagged {
			mult = leveldata.DeathPenaltyKilledByMonsterFlagged
		}
		if cause.byPlayer {
			mult = leveldata.DeathPenaltyKilledByPlayer
			if flagged {
				mult = leveldata.DeathPenaltyKilledByPlayerFlagged
			}
		}
		// Round 874: capped at the level's share (leveldata.DeathPenaltyExpBy)
		// and halved for a thief NPC's kill.
		loss, ok := levelTable.DeathPenaltyExp(c.Level, mult, cause.thief && !cause.byPlayer)
		if ok && loss > 0 {
			// GObjPC_GainExpAndLevel(-loss) (slot 0x170): the loss can take
			// a level away (round 874, loseExp).
			if _, err := loseExp(ctx, chars, deps.hub, mp, c, loss); err != nil {
				unlock()
				return monsterStrikeOutcome{}, fmt.Errorf("combat: applying death penalty: %w", err)
			}
			out.deathExpLost = loss
		}
		unlock()
		// The SP and the tail (pk.go).
		pkDeathCost(ctx, deps.hub, c, pkCause, flagged)
	}
	if playerDeadState.Load() && deps.hub != nil {
		// -player-dead-state (round 549, deadstate.go): the character
		// STAYS dead -- life state 2, HP where ApplyDamage left it (0),
		// the potion lists emptied and the keep-up ended, as
		// GObjPC::FUN_004e67b0 and the engine's death path do -- until
		// it asks for one of the resurrect choices (OpRevive; round 665 removed
		// the auto-revive fallback). The result and the push
		// therefore carry HP 0, which is how round 548's client knows
		// (MonsterStrikes.leaves_dead). The compare-and-swap inside
		// cannot lose to another kill or a revive: both take the kill
		// lock this blow holds (round 551); its result is therefore not
		// read here.
		markDead(deps, characterID, time.Now())
		out.hp = 0
		return out, nil
	}
	if err := chars.RespawnHP(ctx, characterID); err != nil {
		return monsterStrikeOutcome{}, fmt.Errorf("combat: respawning player: %w", err)
	}
	noteOwnerStruck(characterID, 0)
	// The death cleanup retail's GObjPC slots 306 / 307 and FUN_004e67b0 do
	// (markDead's own calls): both potion lists emptied, the exchange closed
	// 0x182b and the stall closed 0x3c0e. Flag off this path respawns at
	// once, but the character still died.
	if deps.potions != nil {
		deps.potions.drop(characterID)
	}
	// Death ends the action queue with everything else: no repeat
	// fires for a character who has just been put back on their feet.
	cancelActions(characterID)
	exchangeEnd(characterID, ExchangeErrCancel)
	stallEnd(characterID, StallErrClosedDeath)
	endOpenMarketSearchForCharacter(characterID)
	endNPCTalkOnDeath(deps.hub, characterID)
	// A death ends every buff on this path too (the rounds 636-640
	// integration review), as markDead's does on the dead-state path (round
	// 616's rule, OURS) -- the protection wall and its root with it: before,
	// a player killed through Crystal Wall by magical blows respawned still
	// walled, rooted, in state 0x11 and drained. Under the kill lock, the
	// same order markDead takes (kill lock, then buff lock).
	endBuffsOf(deps.hub, characterID)
	// Back at character.RespawnFraction of the maximum, not all of
	// it: the game restores a character whose stored pool is zero --
	// which is what death leaves -- to 40%, for HP and MP alike. See
	// character.RespawnFraction for the recovery. A level-up still
	// heals to full, which is why that path calls ResetHP instead.
	//
	// Falls back to the starting maximum only if the re-read fails,
	// which would mean the character vanished mid-respawn.
	out.hp = character.StartingMaxHP
	if reborn, e := chars.GetByID(ctx, characterID); e == nil {
		out.hp = reborn.HP
		if mp != nil {
			mp.Refill(characterID, character.RespawnMP(reborn.MaxMP()))
		}
	}
	return out, nil
}

// pushMonsterStrike sends a monster's blow to the attacker's session sess and
// to others -- the entities performAttack has just sent the swing's
// OpMonsterDamaged, everyone else in the monster's zone at that moment -- when
// -monster-strike-push is on, and does nothing when it is off. So the push's
// recipients are exactly the OpMonsterDamaged recipients plus the attacker,
// off the one zone snapshot performAttack took for the swing (round 544;
// round 541 took a second snapshot here, so a session entering or leaving
// the zone between the two could get one of the two messages without the
// other). performAttack calls it after the attacker's OpAttackResult and
// after the zone's OpMonsterDamaged for the same swing, from the goroutine
// that ran the swing, so the attacker's client always has the result before
// the push (round 540's MonsterStrikes pairs the two in that order); the
// attacker is sent first. The sending pattern is the ground-item pushes'
// (dropKillLoot): one packet, a failed write left to that session's own
// reader. The `e.Session == sess` test below is a guard for a caller other
// than performAttack, whose others already excludes the attacker's session by
// id; only the direct-call test reaches it (round 547's review note).
func pushMonsterStrike(sess *gateway.Session, others []world.Entity, msg *MonsterAttacked) {
	if !monsterStrikePush.Load() {
		return
	}
	p := &proto.Packet{Opcode: OpMonsterAttacked, Data: msg.Encode()}
	if sess != nil {
		_ = sess.Send(p)
	}
	for _, e := range others {
		if e.Session == nil || e.Session == sess || !buffBooks.CanSee(e.CharacterID, msg.TargetCharacterID) {
			continue
		}
		_ = e.Session.Send(p)
	}
}

// Each mc hit has its own roll, block, critical and area share (0x58e5f0).
// Sum every hit even if only the first ones fit in the wire block. Keep
// the same order for characters, mounts, transports and combat pets.
func (out *monsterStrikeOutcome) monsterHits(m combat.Monster, sk combat.MonsterSkill, target int64, level, raw int, rollAgain func() int, armor combat.Mitigation, crit, block int, mods combat.HitModifiers, share int) combat.Blow {
	n := 1
	if sk.ID != 0 && sk.Hits > 1 {
		n = sk.Hits
	}
	sum := combat.Blow{Blocked: true}
	for i := 0; i < n; i++ {
		if i > 0 {
			raw = rollAgain()
		}
		hit := resolveModifiedBlow(float64(raw), sk.AttPercent, armor.Percent, armor.Flat, crit, block, m.Level, level, m.ID, target, mods)
		if !hit.Blocked {
			hit.Damage = combat.MonsterFinalDamage(areaShare(hit.Damage, share), m.Party, m.Rarity)
			sum.Blocked = false
			sum.Damage += hit.Damage
		} else if hit.Held > 0 {
			sum.Held += combat.MonsterFinalDamage(areaShare(hit.Held, share), m.Party, m.Rarity)
		}
		sum.Critical = sum.Critical || hit.Critical
		if n > 1 {
			out.hits.add(StrikeHit{Damage: int32(hit.Damage), Critical: hit.Critical, Blocked: hit.Blocked})
		}
	}
	out.critical, out.blocked = sum.Critical, sum.Blocked
	return sum
}
