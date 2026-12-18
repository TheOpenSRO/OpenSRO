extends RefCounted
class_name PlayerKnock

## Monsters knock players down and back (round 894): the client half. The
## server (session/monsterknock.go) rolls a monster skill's 'ko' / 'kb' on the
## player its blow lands on, moves her, and puts the kind and the point on the
## blow's OpMonsterAttacked (CombatNet.StrikeKnock, an OURS suffix standing in
## for retail's hit entry kind 4 / 5 and point). World3D._land_player_knock
## draws it on this player's body and on another player's alike.
##
## READ (sro_client.exe, FUN_00a49290 -- the hit entry landing):
##   - kind 4: the body is PUT at the point (FUN_009e0550) and enters state 4
##     KNOCKDOWN (FUN_009c9920(4, 0)). The state's enter (c:0xa59f00) plays
##     63 ANI_DOWN_RM as the loop and 62 ANI_DOWN over it, and schedules event
##     0xc at the body's [[obj+0x660]+0x20c] + 500 ms -- INFERRED to be
##     KO_RecoverTime, 3000 on every player row (MEASURED), so 3.5 s. Its
##     masks forbid entering KNOCKDOWN again (0x10) and clear states 2 (the
##     action), 3 (STAND) and 9 (MOVE): the downed player neither walks nor
##     acts until it is up. Event 0xc (FUN_009ca260) enters STAND, whose enter
##     (c:0xa5a160) after a knockdown (prior bit 0x10) plays 65 ANI_DOWN_UP,
##     fading in over 200 ms, then the idle. The stand-up is this timer: the
##     server sends nothing.
##   - kind 5: the SYSTEM_KNOCKBACK decoration (0x8000001d) slides the body to
##     the point at 250 u/s (IDecoSkill::FUN_00a51320); no state, no lock.
##   - a damaging entry then enters HIT (0xb); in KNOCKDOWN that plays 64
##     ANI_DOWN_DAMAGE. OPEN: whether the knocking entry's own HIT, entered
##     right after KNOCKDOWN, replaces the fall's 62 -- OURS: the knocking
##     blow shows the fall, a later blow while down plays 64.
##   - the camera shake in FUN_00a49290 is for entries whose attacker is this
##     player (0xa495b8): a monster's knock on this player shakes nothing.
##   - the clip numbers are skilleffect's ANI_ names (SkillEffectReader).
## OURS: potions stay usable while down (no state mask was found that
## refuses the item use); the walk, the attack and the casts are held here.

const KIND_KNOCKDOWN := 4
const KIND_KNOCKBACK := 5
const ANI_DOWN := 62
const ANI_DOWN_RM := 63
const ANI_DOWN_DAMAGE := 64
const ANI_DOWN_UP := 65
## A player's KO_RecoverTime (MEASURED: 3000 on all 52 CHAR_* rows) and the
## enter's + 500 ms (READ).
const KO_RECOVER_MS := 3000
const STAND_SLACK_MS := 500
## READ: ANI_DOWN_UP's fade in (the STAND enter after a knockdown).
const STAND_UP_FADE_MS := 200.0

## character id -> the msec its stand-up is due.
var _due := {}

## Starts id's knockdown at now_ms: down until KO_RECOVER_MS + STAND_SLACK_MS
## later. PvP sends the server hold as hits arrive before the action ends.
## A body already down is not knocked again (READ: the mask) -- false.
func knock_down(id: int, now_ms: int, hold_ms := KO_RECOVER_MS + STAND_SLACK_MS) -> bool:
	if _due.has(id):
		return false
	_due[id] = now_ms + hold_ms
	return true

## Whether id lies knocked down (until its stand-up runs, `stand_ups`).
func is_down(id: int) -> bool:
	return _due.has(id)

## The msec id's stand-up is due, -1 when it is not down.
func due_at(id: int) -> int:
	return int(_due.get(id, -1))

## Whether anybody is down (the frame's early out).
func any() -> bool:
	return not _due.is_empty()

## The ids whose stand-up is due at now_ms, taken off the book.
func stand_ups(now_ms: int) -> Array:
	var out: Array = []
	for id in _due.keys():
		if int(_due[id]) <= now_ms:
			out.append(int(id))
	for id in out:
		_due.erase(id)
	return out

## Drops id (its body went, it died).
func forget(id: int) -> void:
	_due.erase(id)

## The clip a damaging blow plays: 64 on a body that lies down, else `hit`.
static func hit_clip(down: bool, hit: int) -> int:
	return ANI_DOWN_DAMAGE if down else hit
