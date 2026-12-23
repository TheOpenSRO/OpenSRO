package session

// Monsters knock players down and back (round 894): a monster's swing whose
// skill row carries 'ko' or 'kb' rolls them on the player it lands on, as a
// player's skill does on a monster (skillknock.go, round 785). Labels READ /
// MEASURED / INFERRED / OURS / OPEN as everywhere.
//
// READ (SR_GameServer.exe): Combat_ResolveDamage s:0x58e5f0 resolves any
// attacker on any target the same way; the rolls (s:0x58fef0..0x590350) run
// only when no protection wall took the blow, and only past the gate
// FUN_0058e540 -- the target's Knockdown bit 0 (all 52 CHAR_* rows carry 3,
// MEASURED), motion state != 8 (no knock on one already down), and for a PC
// not SIT (4), not CHANGEMOTION (0x12) and not walled (obj+0x303). OPEN: the
// gate's chardata+0xe == 1 refusal (what that byte is was not read).
//
//   - knockdown: min(75, round(ko[1] x 2 ko[0] / (targetLevel + ko[0]))) %
//     (FUN_0040fcb0); the target is put 20 units along the line from the
//     attacker through it (y zeroed before the normalisation) and held in
//     motion state 8 for (its KO_RecoverTime + the skill's ActionDuration)
//     / 1000 + 0.5 s -- 3000 for every player (MEASURED, all CHAR_* rows).
//   - knockback, only when no knockdown landed and Knockdown bit 1 is set:
//     kb[0] % flat, kb[1] units, motion state 16 for 2.0 s (0xb46010).
//   - both call vslot 0x570 (GObjPC::FUN_004aa340(0)): the walk stops and the
//     running action ends (FUN_0059ff80) -- here the hub's leg (Relocate ends
//     it) and the action queue (cancelActions).
//   - the only wire is the blow's hit entry: kind 4 / 5 and the point
//     (u16 region, 3 x i32); the motion state itself is not broadcast and the
//     stand-up is silent (the client times it, KO_RecoverTime + 500 ms).
//
// OpenSRO's monster blow is OpMonsterAttacked, not retail's hit block, so the
// kind and point ride it as a strict suffix (PlayerKnock, OURS layout).

import (
	"encoding/binary"
	"log/slog"
	"math"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// PlayerKnock is OpMonsterAttacked's knock suffix (round 894): the blow
// knocked its target down (Kind HitKindKnockdown, 4) or back
// (HitKindKnockback, 5) to the region-local point Region / X, Y, Z -- retail's
// hit entry kind and point (READ, the 0xB070 entry's +0x1c / +0x20). The
// layout is OURS: u8 kind, u16 region, three s32, after the round-880 blow
// list (whose count byte is then always written, 0 for a one-blow swing). A
// decoder from before this round stops before it (a count below 2 is no
// list), so an older client reads the blow as it was.
type PlayerKnock struct {
	Kind    uint8
	Region  uint16
	X, Y, Z int32
}

// PlayerKnockSize is the suffix's length.
const PlayerKnockSize = 15

// knockedDownRefusal is the AttackResult error for an 'ao' / 'pw' cast by a
// knocked-down caster (seatedCastRefused). The engine answers 0x3009; the
// wording is ours.
const knockedDownRefusal = "cannot use that skill while knocked down"

// appendTo appends the suffix, nothing when no knock landed.
func (k PlayerKnock) appendTo(out []byte) []byte {
	if k.Kind == 0 {
		return out
	}
	out = append(out, k.Kind)
	out = binary.LittleEndian.AppendUint16(out, k.Region)
	out = binary.LittleEndian.AppendUint32(out, uint32(k.X))
	out = binary.LittleEndian.AppendUint32(out, uint32(k.Y))
	return binary.LittleEndian.AppendUint32(out, uint32(k.Z))
}

// knockFrom decodes the suffix after the blow list, zero when a payload has
// none or names a kind that is not a knock.
func knockFrom(data []byte) PlayerKnock {
	at := MonsterAttackedSkillOffset + 4
	if len(data) < at+1 {
		return PlayerKnock{}
	}
	n := int(data[at])
	at++
	if n >= 2 {
		if n > MaxStrikeHits {
			return PlayerKnock{}
		}
		at += 5 * n
	}
	if len(data) < at+PlayerKnockSize {
		return PlayerKnock{}
	}
	b := data[at:]
	if b[0] != HitKindKnockdown && b[0] != HitKindKnockback {
		return PlayerKnock{}
	}
	return PlayerKnock{Kind: b[0], Region: binary.LittleEndian.Uint16(b[1:3]),
		X: int32(binary.LittleEndian.Uint32(b[3:7])), Y: int32(binary.LittleEndian.Uint32(b[7:11])),
		Z: int32(binary.LittleEndian.Uint32(b[11:15]))}
}

const (
	// playerKORecoverMs is a player's KO_RecoverTime: 3000 on all 52 CHAR_*
	// rows (MEASURED, round 894's census).
	playerKORecoverMs = 3000
	// playerKnockdownFlags is a player's Knockdown byte: 3 (both allowed) on
	// all 52 CHAR_* rows (MEASURED).
	playerKnockdownFlags = 3
	// The chance-memory kinds of a monster's two rolls: skillknock.go's 0xC4 /
	// 0xC5 moved again, so a monster's accumulator never shares a key with a
	// character whose id is the same number (OURS).
	chanceMobKnockdown = combat.ChanceKind(0xD4)
	chanceMobKnockback = combat.ChanceKind(0xD5)
)

// playerDown is one player's knock: until when, and whether it is the
// knockdown (motion state 8) or the knockback (16).
type playerDown struct {
	until time.Time
	down  bool
}

// playerDowns is the per-character knock record (OURS: the engine keeps it
// as the PC's motion state; OpenSRO's motion tracker, motion.go, has the
// sit states only, and a knock is kept beside it rather than in it).
var playerDowns = struct {
	sync.Mutex
	m map[int64]playerDown
}{m: map[int64]playerDown{}}

// playerKnockOf is characterID's knock, if one runs at now.
func playerKnockOf(characterID int64, now time.Time) (playerDown, bool) {
	playerDowns.Lock()
	defer playerDowns.Unlock()
	k, ok := playerDowns.m[characterID]
	if !ok {
		return playerDown{}, false
	}
	if !now.Before(k.until) {
		delete(playerDowns.m, characterID)
		return playerDown{}, false
	}
	return k, true
}

// playerKnockedDown reports a player in motion state 8 at now.
func playerKnockedDown(characterID int64, now time.Time) bool {
	k, ok := playerKnockOf(characterID, now)
	return ok && k.down
}

// setPlayerKnock records characterID's knock, dropping every record already
// over at now (so the map holds the knocks running, not every one ever).
func setPlayerKnock(characterID int64, k playerDown, now time.Time) {
	playerDowns.Lock()
	defer playerDowns.Unlock()
	for id, o := range playerDowns.m {
		if !now.Before(o.until) {
			delete(playerDowns.m, id)
		}
	}
	playerDowns.m[characterID] = k
}

// forgetPlayerKnock drops characterID's knock: she left the world.
func forgetPlayerKnock(characterID int64) {
	playerDowns.Lock()
	delete(playerDowns.m, characterID)
	playerDowns.Unlock()
}

// downedTargetWaits reports whether a monster's swing of skill at
// characterID waits: she is knocked down and the skill has no 'da'. READ for
// a skill's use (FUN_0058d7a0 from FUN_0058cc70: 0x3006 when the target's
// motion is 8 and skill+0x240 is 0); INFERRED that a monster's swing passes
// the same test -- its swing is a 0x7070 skill command (monster_ai.md) -- so
// the monster stands and waits until she is up.
func downedTargetWaits(characterID int64, skill combat.MonsterSkill, now time.Time) bool {
	return skill.Knock.Da == 0 && playerKnockedDown(characterID, now)
}

// qaKnockPercent, when 0..100, replaces both rolls' chance: the env
// OPENSRO_QA_KNOCK_PERCENT, QA ONLY (OURS) -- a real-client run that must see
// a knock in a few swings. -1 (unset) is the real chance.
var qaKnockPercent = func() int {
	v, err := strconv.Atoi(os.Getenv("OPENSRO_QA_KNOCK_PERCENT"))
	if err != nil || v < 0 || v > 100 {
		return -1
	}
	return v
}()

// playerKnockable is FUN_0058e540's gate for a PC (READ, the file's header):
// not already down, not seated or in the sit/stand change, not walled.
func playerKnockable(characterID int64, now time.Time) bool {
	if playerKnockedDown(characterID, now) {
		return false
	}
	if s := motions.state(characterID, now); s == MotionSit || s == MotionChangeMotion {
		return false
	}
	return !buffBooks.HoldsWall(characterID)
}

// rollPlayerKnock rolls skill's knockdown and then its knockback on a target
// of playerLevel (READ order: the knockback only when no knockdown landed):
// the kind landed (0 for none), how far it pushes and how long it holds.
func rollPlayerKnock(skill combat.MonsterSkill, playerLevel int, roll func(chance int, kind combat.ChanceKind) bool) (kind uint8, dist float64, hold time.Duration) {
	return rollKnockOnPlayer(skill.Knock, playerLevel, chanceMobKnockdown, chanceMobKnockback, roll)
}

// The rule is shared by both kinds of attacker, with separate roll history.
func rollKnockOnPlayer(k combat.SkillKnock, playerLevel int, down, back combat.ChanceKind, roll func(int, combat.ChanceKind) bool) (kind uint8, dist float64, hold time.Duration) {
	if k.HasKO && playerKnockdownFlags&1 != 0 {
		if roll(knockdownChance(k.KO[0], k.KO[1], playerLevel), down) {
			ms := playerKORecoverMs + k.ActionDurationMs
			return HitKindKnockdown, knockdownPush, time.Duration(ms)*time.Millisecond + knockdownSlack
		}
	}
	if k.HasKB && playerKnockdownFlags&2 != 0 {
		if roll(k.KB[0], back) {
			return HitKindKnockback, float64(k.KB[1]), knockbackHold
		}
	}
	return 0, 0, 0
}

// pushAlong is dist units along the horizontal line from `from` through
// `to`, at to's height (READ: y zeroed before the normalisation; the target
// keeps its own). A target standing on its attacker is not moved.
func pushAlong(from, to world.Position, dist float64) world.Position {
	dx, dz := to.X-from.X, to.Z-from.Z
	l := math.Hypot(dx, dz)
	if l == 0 {
		return to
	}
	return world.Position{X: to.X + dx/l*dist, Y: to.Y, Z: to.Z + dz/l*dist}
}

// knockPlayer is the knock of monster's blow of skill on characterID (level
// playerLevel), which left her at hp and was blocked or not: the rolls, and
// on a knock her move to its point -- the hub's leg ended (Relocate), the
// crossing delivered, her action queue cancelled -- and the knock recorded.
// It returns the suffix the zone's OpMonsterAttacked carries; zero when the
// skill cannot knock, the blow was blocked or killed her, the gate refuses or
// the rolls miss. monsterStrike calls it after the damage lands and before
// the sitter's stand-up (a seated target is not knocked, READ).
func knockPlayer(deps strikeDeps, monster combat.Monster, skill combat.MonsterSkill, characterID int64, playerLevel, hp int, blocked bool) PlayerKnock {
	if !skill.Knock.Knocks() || blocked || hp <= 0 || deps.hub == nil {
		return PlayerKnock{}
	}
	now := time.Now()
	if !playerKnockable(characterID, now) {
		return PlayerKnock{}
	}
	e, ok := deps.hub.EntityByCharacterID(characterID)
	if !ok || e.Session == nil || e.Zone != monster.Zone {
		return PlayerKnock{}
	}
	kind, dist, hold := rollPlayerKnock(skill, playerLevel, func(chance int, k combat.ChanceKind) bool {
		if qaKnockPercent >= 0 {
			chance = qaKnockPercent
		}
		return rollKnock(chance, monster.ID, k)
	})
	if kind == 0 {
		return PlayerKnock{}
	}
	k, landing := landPlayerKnock(deps.hub, e, world.Position{X: monster.X, Y: monster.Y, Z: monster.Z}, kind, dist, hold, now)
	if k.Kind == 0 {
		return k
	}
	slog.Info("monster knock", "monster", monster.ID, "skill", skill.ID, "character_id", characterID,
		"kind", map[uint8]string{HitKindKnockdown: "knockdown", HitKindKnockback: "knockback"}[kind],
		"from_x", e.Pos.X, "from_z", e.Pos.Z, "to_x", landing.X, "to_z", landing.Z,
		"hold_ms", hold.Milliseconds(), "qa_percent", qaKnockPercent)
	return k
}

// landPlayerKnock ends the walk and action and returns the exact point the
// server took. Both monster and PvP blows use the same region-local wire.
func landPlayerKnock(hub *world.Hub, e world.Entity, from world.Position, kind uint8, dist float64, hold time.Duration, now time.Time) (PlayerKnock, world.Position) {
	dest := pushAlong(from, e.Pos, dist)
	// OURS: a push cannot cross a wall or closed instance door. OPEN whether
	// the engine clips the same way. Use the walk's actual ground on slopes.
	if y, ok := world.LegGround(e); ok {
		dest.Y = y
	}
	if w, ok := navWalk(e.Zone, e.Pos.X, dest.Y, e.Pos.Z, dest.X, dest.Z); ok && w.Blocked {
		dest = world.Position{X: w.X, Y: w.Y, Z: w.Z}
	}
	if gw := instanceOf(hub); gw != nil {
		if x, z, blocked := gw.DoorStop(e.Zone, e.Pos.X, e.Pos.Z, dest.X, dest.Z); blocked {
			dest.X, dest.Z = x, z
		}
	}
	if y, ok := navGround(e.Zone, e.Pos, dest.X, dest.Z); ok {
		dest.Y = y
	}
	landing, region, ix, iy, iz := truncatedLanding(e.Zone, dest)
	r, ok := hub.Relocate(e.Session, landing, world.MoveRelocate, 0)
	if !ok {
		return PlayerKnock{}, world.Position{}
	}
	setPlayerKnock(e.CharacterID, playerDown{until: now.Add(hold), down: kind == HitKindKnockdown}, now)
	cancelActions(e.CharacterID)
	afterRelocate(e.Session, r, false, nil)
	return PlayerKnock{Kind: kind, Region: region, X: ix, Y: iy, Z: iz}, landing
}
