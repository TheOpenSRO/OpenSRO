extends RefCounted
class_name FreePvpNet

## Round 898: open-world PvP on the client -- the Free PvP cape, the murder
## states and the PK counters (docs/protocol/pvp.md, section 9). Labels:
## READ (sro_client.exe, c:), MEASURED, INFERRED, OURS, OPEN.
##
## The wire (READ; the spec's section 6):
##   C>S 0x7516 {u8 cape}                        0 off, 1..5 a team
##   S>C 0x3041 {u32 uid, u8 2, u8 1, u8 secs}  the change's bar (JobNet)
##   S>C 0x3042 {u32 uid, u8 2}                 the change cancelled
##   S>C 0xB516 {u8 1, u32 uid, u8 cape}        the cape worn (c:0x891250)
##        | {u8 2, u16 code}                    a refusal, to the asker alone
##   S>C 0x30BF {u32 uid, u8 7, u8 state}       the PvP state (0 / 1 / 2)
##        | {u32 uid, u8 8, u8 0/1}             the battle state
##   S>C 0x30CD {i32 penalty} 0x30CE {u8 daily} 0x30D3 {i16 total}
##                                              (c:0x881090 / 0x881100 / 0x881170)
## The uid is the character id's low 32 bits.

const OP_REQUEST := 0x7516
const OP_RESULT := 0xB516
const OP_PK_PENALTY := 0x30CD
const OP_PK_DAILY := 0x30CE
const OP_PK_TOTAL := 0x30D3

## 0x30BF's kinds (WorldNet.StateChange.kind).
const STATE_KIND_PVP := 7
const STATE_KIND_BATTLE := 8
## 0x3042's byte for the cape's change (a job suit's is 0).
const STRIP_KIND_CAPE := 2

const RESULT_SET := 1
const RESULT_REFUSED := 2

## The teams, the window's rows from the top (MEASURED: red 1, gray 2, blue
## 3; READ the server's "yellow" 5; white 4 by the row order).
const CAPE_NONE := 0
const CAPE_RED := 1
const CAPE_GRAY := 2
const CAPE_BLUE := 3
const CAPE_WHITE := 4
const CAPE_YELLOW := 5
## The spawn's "no team" byte (UserSpawnNet.TEAM_NONE); c:0x9de780 treats it
## as no cape.
const CAPE_UNSET := 0xff
const TEAMS := [CAPE_RED, CAPE_GRAY, CAPE_BLUE, CAPE_WHITE, CAPE_YELLOW]
const TEAM_NAMES := {CAPE_RED: "RED", CAPE_GRAY: "GRAY", CAPE_BLUE: "BLUE", CAPE_WHITE: "WHITE", CAPE_YELLOW: "YELLOW"}

## The PvP states (chardata+0xc).
const PVP_NEUTRAL := 0
const PVP_ASSAULTER := 1
const PVP_MURDERER := 2

## The name colours of c:0x9cfd50 (READ; the assaulter's pink MEASURED).
const ASSAULTER_NAME_COLOUR := Color8(0xff, 0x58, 0xfe, 0xff)
const MURDERER_NAME_COLOUR := Color8(0xff, 0x62, 0x62, 0xff)
const ENEMY_NAME_COLOUR := Color8(0xff, 0x62, 0x62, 0xff)

## 0xB516 {2, code}'s texts (READ c:0x891250's switch), printed on the
## system lines.
const REFUSAL_KEYS := {
	0x8006: "UIIT_MGS_ERR_FRPVP_ON",
	0x8007: "UIIT_MGS_ERR_FRPVP_JOB_STATE",
	0x8008: "UIIT_MGS_ERR_FRPVP_OFF",
	0x8009: "UIIT_MGS_ERR_FRPVP_OFF_CANCEL",
	0x800a: "UIIT_MGS_ERR_FRPVP_CHANGE_TEAM",
	0x800b: "UIIT_MGS_ERR_FRPVP_CANCEL_CHANGE_TEAM",
}
const KEY_DEAD := "UIIT_MGS_ERR_CHAR_DEATH_CANT_ANITHING"
const KEY_JOB := "UIIT_MGS_ERR_FRPVP_JOB_STATE"
const KEY_ON_CANCEL := "UIIT_MGS_ERR_FRPVP_ON_CANCEL"
const KEY_CANCEL_CHANGE_TEAM := "UIIT_MGS_ERR_FRPVP_CANCEL_CHANGE_TEAM"
const KEY_OFF_CANCEL := "UIIT_MGS_ERR_FRPVP_OFF_CANCEL"
const KEY_OFF := "UIIT_MGS_ERR_FRPVP_OFF"
## The window's tooltips (frpvp.2dt names none; READ the keys, MEASURED the
## red row's and Cancel's).
const ROW_TOOLTIP_KEYS := {CAPE_RED: "UIIT_STT_FRPVP_RED", CAPE_GRAY: "UIIT_STT_FRPVP_GRAY",
	CAPE_BLUE: "UIIT_STT_FRPVP_BLUE", CAPE_WHITE: "UIIT_STT_FRPVP_WHITE", CAPE_YELLOW: "UIIT_STT_FRPVP_YELLOW"}
const CANCEL_TOOLTIP_KEY := "UIIT_STT_FRPVP_CANCEL"
const PK_DAY_KEY := "UIIT_TOOLTIP_PK_DAY"
const PK_PENALTY_KEY := "UIIT_TOOLTIP_PK_PENALTY_TIME"
## The daily limit UI_PK formats beside DailyPK (READ c:0x7b60a0 pushes 0xf).
const PK_DAILY_LIMIT := 15

## The archive's English for the keys above, used when a text table lacks
## one (the client's own words, textuisystem.txt).
const FALLBACK_TEXT := {
	"UIIT_MGS_ERR_FRPVP_ON": "Cannot enter Free PvP mode right now.",
	"UIIT_MGS_ERR_FRPVP_JOB_STATE": "Cannot enter Free PvP mode while in Job mode.",
	"UIIT_MGS_ERR_FRPVP_OFF": "Cannot exit Free PvP mode right now.",
	"UIIT_MGS_ERR_FRPVP_OFF_CANCEL": "You have exited the Free PvP mode.",
	"UIIT_MGS_ERR_FRPVP_CHANGE_TEAM": "Cannot change teams right now.",
	"UIIT_MGS_ERR_FRPVP_CANCEL_CHANGE_TEAM": "Team change cancelled.",
	"UIIT_MGS_ERR_FRPVP_ON_CANCEL": "Free PvP mode change aborted.",
	"UIIT_MGS_ERR_CHAR_DEATH_CANT_ANITHING": "Cannot take this action while character is dead.",
	"UIIT_STT_FRPVP_RED": "The character joins Team Red Hawk, hostile against all other teams.",
	"UIIT_STT_FRPVP_GRAY": "The character joins Team Black Turtle, hostile against all other teams.",
	"UIIT_STT_FRPVP_BLUE": "The character joins Team Blue Dragon, hostile against all other teams.",
	"UIIT_STT_FRPVP_WHITE": "The character joins Team White Tiger, hostile against all other teams.",
	"UIIT_STT_FRPVP_YELLOW": "The character becomes hostile against all teams including Team Giraffe.",
	"UIIT_STT_FRPVP_CANCEL": "Cancels the Free PvP mode.",
	"UIIT_STT_FRPVP_BUTTON_OFF": "Cancel",
	"UIIT_TOOLTIP_PK_DAY": "Daily PK %d / %d",
	"UIIT_TOOLTIP_PK_PENALTY_TIME": "Murderer level %d (%d level)",
}

## The overhead marks and the change's effect (READ: the decorations
## 0x8000002c..0x80000030 and 0x80000031..0x80000035, c:0x891250 /
## c:0x8822c0; their skilleffect.txt rows by name).
static func mark_effect(cape: int) -> String:
	return "SYSTEM_FREEPVP_" + String(TEAM_NAMES[cape]) if TEAM_NAMES.has(cape) else ""

static func change_effect(cape: int) -> String:
	return "SYSTEM_FREEPVP_CHANGE_" + String(TEAM_NAMES[cape]) if TEAM_NAMES.has(cape) else ""

## MEASURED: the rows as the game's skilleffect.txt has them (ACT_L,
## CHAR_BASE, AT_LOOP, bone `*`, offset 0,10,0); some archives carry only the
## two header lines and no rows, and then these stand in. The change plays
## the team's keep model and its burst together.
static func fallback_rows(effect: String) -> Array:
	var out: Array = []
	for cape in TEAM_NAMES:
		var c := String(TEAM_NAMES[cape]).to_lower()
		if effect == mark_effect(cape):
			out.append(_row("res\\etc\\freebattle_%s_keep.bsr" % c))
		elif effect == change_effect(cape):
			out.append(_row("res\\etc\\freebattle_%s_keep.bsr" % c))
			out.append(_row("res\\etc\\freebattle_%s.bsr" % c))
	return out

static func _row(path: String) -> Dictionary:
	return {"path": path, "bone": "*", "offset": Vector3(0, 10, 0)}

## The .bsr rows an effect draws: the archive's own (`rows`, as
## SkillEffects.rows_named gives them) when it has any, else the stand-ins.
static func effect_rows(effect: String, rows: Array) -> Array:
	var out: Array = []
	for r in rows:
		if int((r as Dictionary).get("kind", 0)) == SkillEffects.KIND_BSR:
			out.append({"path": String(r["path"]), "bone": String(r["bone"]), "offset": r["offset"]})
	return out if not out.is_empty() else fallback_rows(effect)

static func encode_request(cape: int) -> PackedByteArray:
	return PackedByteArray([clampi(cape, 0, 255)])

## 0xB516: {"kind": 1, "uid", "cape"} or {"kind": 2, "code"}; {} when short.
static func decode_result(data: PackedByteArray) -> Dictionary:
	if data.size() < 1:
		return {}
	match int(data[0]):
		RESULT_SET:
			if data.size() >= 6:
				return {"kind": RESULT_SET, "uid": data.decode_u32(1), "cape": int(data[5])}
		RESULT_REFUSED:
			if data.size() >= 3:
				return {"kind": RESULT_REFUSED, "code": data.decode_u16(1)}
	return {}

## The counters' bodies: 0x30CD i32, 0x30CE u8, 0x30D3 i16; null when short.
static func decode_counter(opcode: int, data: PackedByteArray) -> Variant:
	match opcode:
		OP_PK_PENALTY:
			return data.decode_s32(0) if data.size() >= 4 else null
		OP_PK_DAILY:
			return int(data[0]) if data.size() >= 1 else null
		OP_PK_TOTAL:
			return data.decode_s16(0) if data.size() >= 2 else null
	return null

## A cape counts when it is a team (c:0x9de780: neither 0 nor 0xff).
static func caped(cape: int) -> bool:
	return cape >= CAPE_RED and cape <= CAPE_YELLOW

## c:0x9de780's cape branch: both caped and different, or the other yellow.
static func cape_enemies(own_cape: int, their_cape: int) -> bool:
	return caped(own_cape) and caped(their_cape) and (own_cape != their_cape or their_cape == CAPE_YELLOW)

## Both caped in one team (c:0x9cfd50's local_3e): the PvP state's colour is
## not drawn between them.
static func same_team(own_cape: int, their_cape: int) -> bool:
	return caped(own_cape) and caped(their_cape) and own_cape == their_cape

## Another player's name colour by c:0x9cfd50, or null for the plate's own:
## a cape enemy outside the party, or any other hostile one (`enemy`: an
## opposed job, a hostile guild), 0xffff6262; else by the PvP state, unless
## the two share a team: 1 pink, 2 red.
static func other_name_colour(own_cape: int, their_cape: int, their_state: int, party_member: bool, enemy: bool) -> Variant:
	if enemy or (cape_enemies(own_cape, their_cape) and not party_member):
		return ENEMY_NAME_COLOUR
	return own_name_colour(their_state) if not same_team(own_cape, their_cape) else null

## The player's own name by its PvP state (c:0x9cfd50's CICPlayer path), or
## null for the plate's own.
static func own_name_colour(state: int) -> Variant:
	match state:
		PVP_ASSAULTER:
			return ASSAULTER_NAME_COLOUR
		PVP_MURDERER:
			return MURDERER_NAME_COLOUR
	return null

## UI_PK (c:0x7b60a0): the mini info's PK control is hidden while the three
## counters are all 0.
static func pk_shown(daily: int, total: int, penalty: int) -> bool:
	return daily != 0 or total != 0 or penalty != 0

## Its tooltip: UIIT_TOOLTIP_PK_DAY with (daily, 15), then a line of
## UIIT_TOOLTIP_PK_PENALTY_TIME with (penalty, total) -- READ the push order
## of the two swprintf_s calls; the total counter is the second number.
static func pk_tooltip(day_format: String, penalty_format: String, daily: int, total: int, penalty: int) -> String:
	return _fill(day_format, [daily, PK_DAILY_LIMIT]).strip_edges() + "\n" + _fill(penalty_format, [penalty, total]).strip_edges()

static func _fill(fmt: String, values: Array) -> String:
	var out := fmt
	for v in values:
		var at := out.find("%d")
		if at < 0:
			break
		out = out.substr(0, at) + str(v) + out.substr(at + 2)
	return out


## The player's own cape and its window (READ c:0x9d7100, CNIFFreeBattlePvp
## c:0x5a4d30.., the handlers c:0x8822c0 / 0x8825d0 / 0x891250; MEASURED
## where a line says so). Pure: World3D's FreePvpUi applies what it says.
class Model:
	extends RefCounted

	## The cape worn (+0x824).
	var cape := CAPE_NONE
	## The team asked for and not yet answered (+0x828; 0 none).
	var pending := CAPE_NONE
	## An off asked for (+0x70c, FUN_007796b0).
	var off_pending := false
	## The window's flag (player +0x2088): shown, and the action's icon the
	## "off" one.
	var window_open := false
	## The row ticked (0 none).
	var checked := CAPE_NONE
	## The five rows take clicks (FUN_005a54e0).
	var rows_enabled := true
	## A change's 10 s are running on this player.
	var changing := false

	## Action 1017 (c:0x9d7100): the window opens or closes. Opening ticks
	## the cape's row unless a job suit is worn (FUN_009db000). Returns
	## whether it is open now.
	func toggle_window(in_job: bool) -> bool:
		window_open = not window_open
		if window_open and not in_job and not changing:
			checked = cape
		return window_open

	## What a click on row `team` (or Cancel, `team` 0) does: {"send": the
	## byte or -1, "key": a refusal line or ""}. READ SendSiegeMsg_516's two
	## local refusals; MEASURED the rest: a click on the ticked row sends 0
	## and clears every tick; Cancel sends 0, but with no cape and nothing
	## asked it sends nothing and prints FRPVP_OFF (MEASURED both: the line on
	## screen, no request on the wire); a click on another row ticks it alone
	## and asks for it.
	func click(team: int, dead: bool, in_job: bool) -> Dictionary:
		var cancel := team == CAPE_NONE
		if not cancel and not rows_enabled:
			return {"send": -1, "key": ""}
		if dead:
			return {"send": -1, "key": KEY_DEAD}
		if in_job:
			return {"send": -1, "key": KEY_JOB}
		if cancel:
			# MEASURED: Cancel during a change cancels it; the rows stay
			# until the server's 0x3042 (then the cape's row again).
			if not (changing or pending != CAPE_NONE or off_pending):
				if cape == CAPE_NONE:
					checked = CAPE_NONE
					return {"send": -1, "key": KEY_OFF}
				off_pending = true
				pending = CAPE_NONE
				checked = CAPE_NONE
			return {"send": CAPE_NONE, "key": ""}
		if team == checked and team == cape:
			off_pending = true
			pending = CAPE_NONE
			checked = CAPE_NONE
			return {"send": CAPE_NONE, "key": ""}
		pending = team
		off_pending = false
		checked = team
		return {"send": team, "key": ""}

	## 0x3041 on this player (c:0x8822c0): the rows locked; the change's
	## effect is the pending team's (none for an off). Returns that team.
	func strip_started() -> int:
		changing = true
		rows_enabled = false
		return pending

	## 0x3042 kind 2 on this player (c:0x8825d0): the line to print, then
	## everything back to the cape worn.
	func strip_cancelled() -> String:
		var key := KEY_CANCEL_CHANGE_TEAM
		if off_pending:
			key = KEY_OFF_CANCEL
		elif not FreePvpNet.caped(cape):
			key = KEY_ON_CANCEL
		_settle()
		return key

	## 0xB516 {1} on this player (c:0x891250).
	func cape_set(new_cape: int) -> void:
		cape = new_cape if FreePvpNet.caped(new_cape) else CAPE_NONE
		_settle()

	## 0xB516 {2, code}: the line; the rows back to the cape worn.
	func refused(code: int) -> String:
		_settle()
		return String(REFUSAL_KEYS.get(code, ""))

	## A teleport (MEASURED: the window closed, the mark gone, the cape 0 and
	## the action's icon the "on" one again).
	func teleported() -> void:
		cape = CAPE_NONE
		window_open = false
		_settle()

	func _settle() -> void:
		pending = CAPE_NONE
		off_pending = false
		changing = false
		rows_enabled = true
		checked = cape
