extends RefCounted
class_name LogoutNet

## Round 904: the logout countdown -- the System menu's Exit and Restart on
## the retail wire (server/internal/session/logout.go).
##
##   C->S 0x7005 {u8 mode}                  1 Exit, 2 Restart (c:0x81f030)
##   S->C 0xB005 {1, u8 seconds, u8 mode}   the countdown started (c:0x86db40)
##   S->C 0xB005 {2, u16 code}              refused: 0x0801 in battle, 0x0802 teleporting
##   C->S 0x7006 {}                         cancel (c:0x81f100)
##   S->C 0xB006 {1} | {2, u16 code}        cancelled / nothing to cancel (c:0x86dbd0)
##   S->C 0x300A {}                         the countdown ran out (c:0x86d550)
##
## The client (c:0x780fe0) keeps the mode and the seconds, prints
## UIIT_MSG_LOGOUT_REMAIN_TIME at once and again each second while more than
## 0 remain (a 1000 ms timer, c:0x78a0ce), and sends 0x7006 itself when the
## player clicks the ground to walk while it runs (c:0x78f9be). On 0x300A Exit
## closes the game and Restart returns to the login screen (MEASURED).

const OP_REQUEST := 0x7005
const OP_RESPONSE := 0xB005
const OP_CANCEL := 0x7006
const OP_CANCEL_RESPONSE := 0xB006
const OP_DONE := 0x300A

const MODE_EXIT := 1
const MODE_RESTART := 2

const ERR_BATTLE := 0x0801
const ERR_TELEPORT := 0x0802

## How long a request waits for 0xB005 before the client acts by itself
## (OURS: a server without the countdown never answers).
const ANSWER_WAIT_MS := 3000

## The lines (textuisystem keys and their English text).
const REMAIN_KEY := "UIIT_MSG_LOGOUT_REMAIN_TIME"
const REMAIN_TEXT := "It will take %d seconds to close the game."
const CANCEL_KEY := "UIIT_MSG_LOGOUT_REMAIN_TIME_CANCLE"
const CANCEL_TEXT := "Logout countdown has been canceled."

signal started(seconds: int, mode: int)
signal refused(code: int)
signal cancelled()
signal done(mode: int)

var send: Callable

## The countdown's mode while it runs (0 none) and the seconds left.
var mode := 0
var left := 0
## The mode a request waits an answer for (0 none) and when it was sent.
var asked_mode := 0
var asked_at_ms := 0

func register_with(client: Node) -> void:
	client.register_handler(OP_RESPONSE, func(data: PackedByteArray) -> void: handle_response(data))
	client.register_handler(OP_CANCEL_RESPONSE, func(data: PackedByteArray) -> void: handle_cancel_response(data))
	client.register_handler(OP_DONE, func(_data: PackedByteArray) -> void: handle_done())

## Forgets a countdown (a new world instance starts with none).
func reset() -> void:
	mode = 0
	left = 0
	asked_mode = 0

## The remaining-time line: `format`'s %d is the seconds.
static func remain_line(format: String, seconds: int) -> String:
	return format.replace("%d", str(seconds))

## The line the countdown shows each second (OURS, the user's request of
## 2026-12-15). The archive's UIIT_MSG_LOGOUT_REMAIN_TIME reads "It will take
## %d seconds to exist Silkroad-Online." -- a typo, and the game's name, not
## the server's. This names the server the player picked, as the window title
## does (WindowTitle: the server list entry's name, else "OpenSRO").
const EXIT_TEXT := "It will take %d seconds to exit %s."
const EXIT_TEXT_ONE := "It will take 1 second to exit %s."

static func exit_line(seconds: int, server: String) -> String:
	var s := server.strip_edges()
	if s == "":
		s = WindowTitle.DEFAULT
	if seconds == 1:
		return EXIT_TEXT_ONE % s
	return EXIT_TEXT % [seconds, s]

## 0x7005: Exit (1) or Restart (2). A request while a countdown runs is sent
## as the original's client sends it; the server leaves it unanswered.
func request(m: int, now_ms: int = Time.get_ticks_msec()) -> void:
	if mode == 0 and asked_mode == 0:
		asked_mode = m
		asked_at_ms = now_ms
	if send.is_valid():
		send.call(OP_REQUEST, PackedByteArray([m & 0xff]))

## 0x7006, while a countdown runs.
func cancel() -> void:
	if mode == 0:
		return
	if send.is_valid():
		send.call(OP_CANCEL, PackedByteArray())

## Whether the countdown runs.
func counting() -> bool:
	return mode != 0

## The mode whose request went unanswered for ANSWER_WAIT_MS (0 none); the
## caller then acts on it itself.
func unanswered(now_ms: int = Time.get_ticks_msec()) -> int:
	if asked_mode == 0 or now_ms - asked_at_ms < ANSWER_WAIT_MS:
		return 0
	var m := asked_mode
	asked_mode = 0
	return m

## One second of the countdown (the client's timer): the seconds left, or
## -1 when none runs.
func tick() -> int:
	if mode == 0:
		return -1
	if left > 0:
		left -= 1
	return left

func handle_response(data: PackedByteArray) -> void:
	var r := decode_response(data)
	if r.is_empty():
		return
	asked_mode = 0
	if bool(r["ok"]):
		mode = int(r["mode"])
		left = int(r["seconds"])
		started.emit(left, mode)
	else:
		refused.emit(int(r["code"]))

func handle_cancel_response(data: PackedByteArray) -> void:
	if data.size() >= 1 and data[0] == 1:
		mode = 0
		left = 0
		cancelled.emit()

func handle_done() -> void:
	var m := mode
	mode = 0
	left = 0
	asked_mode = 0
	done.emit(m)

## 0xB005: {"ok", "seconds", "mode"} or {"ok": false, "code"}; empty when short.
static func decode_response(data: PackedByteArray) -> Dictionary:
	if data.size() < 1:
		return {}
	if data[0] == 1:
		if data.size() < 3:
			return {}
		return {"ok": true, "seconds": int(data[1]), "mode": int(data[2])}
	if data.size() < 3:
		return {}
	return {"ok": false, "code": data.decode_u16(1)}

## The line for a refusal code (category 0xf, c:0x7ba2e3): its UIIT key and
## the English text.
static func refusal_key(code: int) -> Array:
	match code:
		ERR_BATTLE:
			return ["UIIT_MSG_LOGOUT_ERR_CANT_LOGOUT_IN_BATTLE_STATE", "Cannot close the game during combat."]
		ERR_TELEPORT:
			return ["UIIT_MSG_LOGOUT_ERR_CANT_LOGOUT_WHILE_TELEPORT_WORKING", "Cannot exit the game while teleporting."]
	return []
