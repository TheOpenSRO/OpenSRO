extends RefCounted
class_name GameOptions

## The Option window's Game tab (round 1094): what each row is, its default,
## and the values in force. READ, sro_client.exe: the rows and their sub-tabs
## 0x600140, the block (0x4f9d00) read into them 0x5fddd0 and stored from them
## 0x5f6a30, its defaults 0x7776c0. The keys are the block's offsets in words.
##
## Not here: "Activate action short cut" (+0x1a) -- the target menu is always
## on (the user's call, round 834).

const SECTION := "game"

## The sub-tabs' ids in pane 149, left to right.
const TAB_DISPLAY := 103
const TAB_COMMUNITY := 194
const TAB_NAMES := 195
const TAB_ETC := 196
const TABS: Array[int] = [TAB_DISPLAY, TAB_COMMUNITY, TAB_NAMES, TAB_ETC]

## Per sub-tab, in slot order: [key, text id, default]. A row in NOT_BUILT is
## drawn as the original has it but cannot be changed: TrueSRO has nothing yet
## that it would switch (OURS).
static var rows := {
	TAB_DISPLAY: [
		["beginner_mark", "UIIT_STT_FIRSTSTEP_MARK_SIGN", false],
		["bar_pets", "UIIT_STT_QUICKSTATE_COS", false],
		["bar_party", "UIIT_STT_QUICKSTATE_PARTY", false],
		["bar_monster", "UIIT_STT_QUICKSTATE_MONSTER", false],
		["system_autohide", "UIIT_MSG_SYSTEM_WND_HIDEMSG", true],
		["bar_own", "UIIT_STT_QUICKSTATE_OWNER", false],
		["hide_silk_pets", "UIIT_STT_BLIND_SILK_COS", false],
		["party_buffs", "UIIT_MSG_QUICK_PARTY_CHARACTER_BUFF", true],
		["fortress_mark", "UIIT_STT_FORT_USERMARK_NAME_SIGN", true],
		["quick_party_guide", "UIIT_STT_QUICKPARTY_OPEN_GUIDE", true],
	],
	TAB_COMMUNITY: [
		["guide_messages", "UIIT_STT_GUIDEVIEW_SIGN", true],
		["party_invitations", "UIIT_STT_INVITE_PARTY_SIGN", true],
		["exchange_requests", "UIIT_STT_REQUEST_EXCHANGE_SIGN", true],
		["whispers", "UIIT_STT_GET_WHISPER_SIGN", true],
	],
	TAB_NAMES: [
		["name_own", "UIIT_STT_ONESELF_SIGN", true],
		["name_others", "UIIT_STT_OTHER_CHAR_SIGN", true],
		["name_monsters", "UIIT_STT_MONSTER_SIGN", true],
		["name_npcs", "UIIT_STT_NPC_SIGN", true],
		["name_guild", "UIIT_STT_GUILDVIEW_SIGN", true],
	],
	TAB_ETC: [
		["camera_drag", "UIIT_CTL_CAMERA_ROTATE_METHOD1", true],
		["camera_hold", "UIIT_CTL_CAMERA_ROTATE_METHOD2", false],
		["skip_intro_hide", "UIIT_STT_INTRO_USER_MOSTER_BLIND", true],
		["caution_hp", "UIIT_STT_CAUTION_HP", false],
		["caution_mp", "UIIT_STT_CAUTION_MP", false],
		["caution_sound", "UIIT_STT_CAUTION_SOUND", false],
	],
}
## Rows shown grey because nothing here answers to them. None since round 1157:
## nothing reads "skip_intro_hide" in the original either.
static var not_built := {}

## The beginner's mark is the character's, kept by the server (READ s:0x518b80):
## the page puts what it shows here and World3D asks for it.
static var beginner_wanted := false
static var beginner_asked := false
## [whether it is on, whether it may be put on]: World3D's answer.
static var beginner_state := Callable()

static func beginner_now() -> Array:
	return beginner_state.call() if beginner_state.is_valid() else [false, false]

## The values in force, {key: bool}; empty until first asked.
static var _values := {}

static func defaults() -> Dictionary:
	var out := {}
	for tab in rows:
		for row in rows[tab]:
			out[row[0]] = row[2]
	return out

static func values() -> Dictionary:
	if _values.is_empty():
		var file := ConfigFile.new()
		var loaded := file.load(ClientSettings.PATH) == OK
		var all := defaults()
		for key in all:
			_values[key] = bool(file.get_value(SECTION, key, all[key])) if loaded else bool(all[key])
		settle(_values, "")
	return _values

static func on(key: String) -> bool:
	return bool(values().get(key, false))

## The rows that hold each other, after `changed` was clicked (READ 0x5fcf40):
## one way to turn the camera, never none; the warning's sound only with a
## warning.
static func settle(v: Dictionary, changed: String) -> void:
	if changed == "camera_hold":
		v["camera_hold"] = true
		v["camera_drag"] = false
	elif changed == "camera_drag" or bool(v.get("camera_drag")) == bool(v.get("camera_hold")):
		v["camera_drag"] = true
		v["camera_hold"] = false
	if not sound_allowed(v):
		v["caution_sound"] = false

static func sound_allowed(v: Dictionary) -> bool:
	return bool(v.get("caution_hp")) or bool(v.get("caution_mp"))

## 0x5f6a30: the edited rows in force and saved.
static func store(v: Dictionary) -> void:
	_values = v.duplicate()
	var file := ConfigFile.new()
	file.load(ClientSettings.PATH)
	for key in _values:
		file.set_value(SECTION, key, _values[key])
	file.save(ClientSettings.PATH)

## Whose name a plate is.
enum Plate { NONE, OWN, OTHER, MONSTER, NPC }
const PLATE_META := &"plate_kind"

## Whether some row hides a name at all: with none, no plate is asked.
static func hides_names() -> bool:
	return not (on("name_own") and on("name_others") and on("name_monsters") and on("name_npcs"))

## 0x9cef40: whether a name shows. The one under the mouse or selected always
## does; another player's also as the own guild's member.
static func name_shown(kind: int, picked: bool, same_guild: bool) -> bool:
	if picked:
		return true
	match kind:
		Plate.OWN:
			return on("name_own")
		Plate.OTHER:
			return on("name_others") or (same_guild and on("name_guild"))
		Plate.MONSTER:
			return on("name_monsters")
		Plate.NPC:
			return on("name_npcs")
	return true
