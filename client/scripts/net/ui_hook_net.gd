extends RefCounted
class_name UiHookNet

## Round 949 (OURS): the UI hook's messages (server/internal/uihook,
## docs/protocol/ui_hook.md). A tool in front of or beside the server (a
## filter, through the control API) puts up a menu every client shows,
## windows and HUD lines for one player; the player's picks and presses go
## back to it through the server's feed. The original has nothing like it.
## The hook holds no feature of its own: with no tool, the server sends none
## of these and the client shows nothing (no button, no window, no line).
##
##   C->S 0x0140 {u8 version}                         the client can show them (after its login)
##   S->C 0x0141 {u8 n, n x (str id, str label)}      the menu, whole; 0 entries: no button
##   S->C 0x0142 {str id, str document}               a window, opened or replaced in place (JSON)
##   S->C 0x0143 {str id}                             the window closes
##   S->C 0x0144 {u8 set, str id, str text, u8 countdown, u32 ms}
##                                                    a HUD line set (1) or removed (0)
##   C->S 0x0145 {u8 kind, ...}                       what the player did:
##       1 {str entry}                                  a menu entry picked
##       2 {str window, str button, u8 n, n x (str id, str value), u8 m, m x (str id, u16 row)}
##                                                      a button pressed, with the window's inputs and picks
##       3 {str window}                                 the player closed the window
##
## Strings are u16 length + UTF-8 bytes, as everywhere on the wire.
##
## The state lives here, in NetClient, and not in the HUD: the HUD is built
## again on a zone load (World3D's scene reloads), and windows and lines are
## not lost on travel. What the player left in a window (where it stood, its
## tab, its typed text, its picked rows) is kept in `views` for the next HUD.
## Everything is dropped at the connection's end (reset).

const OP_HELLO := 0x0140
const OP_MENU := 0x0141
const OP_WINDOW := 0x0142
const OP_CLOSE := 0x0143
const OP_HUD := 0x0144
const OP_REPORT := 0x0145
const VERSION := 1
const REPORT_MENU := 1
const REPORT_ACTION := 2
const REPORT_CLOSED := 3
## The server's limits (uihook.go), kept here too: a client is never asked
## to hold more than these.
const MAX_MENU := 16
const MAX_WINDOWS := 8
const MAX_HUD := 4
const MAX_PAIRS := 32

## The menu changed (empty: the button goes).
signal menu_changed
## A window was opened or replaced (replaced: it was up).
signal window_put(id: String, replaced: bool)
## The server closed a window (the tool's DELETE).
signal window_closed(id: String)
## A HUD line was set or removed.
signal hud_changed

## [{"id", "label"}], in the tool's order.
var menu: Array = []
## Window id -> its document (the parsed JSON: title, blocks).
var windows: Dictionary = {}
## Window ids in the order they came.
var window_order: Array[String] = []
## HUD line id -> {"text", "end"}: end is Time.get_ticks_msec() at which the
## countdown reaches 0, -1 with none.
var hud: Dictionary = {}
var hud_order: Array[String] = []
## Window id -> what the player left in it (ServerWindow.view()).
var views: Dictionary = {}
var send: Callable
var hello_sent := false
## Every hook message received since the last reset (QA: a run with no tool
## counts 0).
var received := 0

func register_with(client: Node) -> void:
	client.register_handler(OP_MENU, func(data: PackedByteArray) -> void: handle_menu(data))
	client.register_handler(OP_WINDOW, func(data: PackedByteArray) -> void: handle_window(data))
	client.register_handler(OP_CLOSE, func(data: PackedByteArray) -> void: handle_close(data))
	client.register_handler(OP_HUD, func(data: PackedByteArray) -> void: handle_hud(data))

## 0x0140, after the login is accepted.
func hello() -> void:
	if send.is_valid():
		send.call(OP_HELLO, PackedByteArray([VERSION]))
		hello_sent = true

## The connection ended: everything goes.
func reset() -> void:
	var had_menu := not menu.is_empty()
	var ids := window_order.duplicate()
	var had_hud := not hud.is_empty()
	menu = []
	windows.clear()
	window_order.clear()
	hud.clear()
	hud_order.clear()
	views.clear()
	hello_sent = false
	received = 0
	if had_menu:
		menu_changed.emit()
	for id in ids:
		window_closed.emit(id)
	if had_hud:
		hud_changed.emit()

# --- what the server sends ------------------------------------------------------------

func handle_menu(data: PackedByteArray) -> void:
	received += 1
	var m = decode_menu(data)
	if m == null:
		return
	menu = m
	menu_changed.emit()

func handle_window(data: PackedByteArray) -> void:
	received += 1
	var w := decode_window(data)
	if w.is_empty():
		return
	var id := String(w["id"])
	var replaced := windows.has(id)
	if not replaced and windows.size() >= MAX_WINDOWS:
		return
	windows[id] = w["doc"]
	if not replaced:
		window_order.append(id)
	window_put.emit(id, replaced)

func handle_close(data: PackedByteArray) -> void:
	received += 1
	var s := _str(data, 0)
	if int(s[1]) < 0:
		return
	var id := String(s[0])
	if _forget(id):
		window_closed.emit(id)

func handle_hud(data: PackedByteArray) -> void:
	received += 1
	var h := decode_hud(data)
	if h.is_empty():
		return
	var id := String(h["id"])
	if not bool(h["set"]):
		if hud.erase(id):
			hud_order.erase(id)
			hud_changed.emit()
		return
	if not hud.has(id):
		if hud.size() >= MAX_HUD:
			return
		hud_order.append(id)
	var end := -1
	if bool(h["countdown"]):
		end = Time.get_ticks_msec() + int(h["ms"])
	hud[id] = {"text": String(h["text"]), "end": end}
	hud_changed.emit()

func _forget(id: String) -> bool:
	views.erase(id)
	window_order.erase(id)
	return windows.erase(id)

# --- what the player does ---------------------------------------------------------------

func pick_menu(entry: String) -> void:
	_report(encode_menu_pick(entry))

## A button pressed in a window: the window's inputs (id -> text) and its
## picked rows (id -> row from 0).
func press(window: String, button: String, inputs: Dictionary, picks: Dictionary) -> void:
	_report(encode_action(window, button, inputs, picks))

## The player closed a window (its X): it is gone here, and the server is
## told.
func player_closed(window: String) -> void:
	if _forget(window):
		_report(encode_closed(window))

func _report(body: PackedByteArray) -> void:
	if send.is_valid():
		send.call(OP_REPORT, body)

# --- HUD lines' words -------------------------------------------------------------------

## The countdown's words: m:ss, or h:mm:ss from an hour.
static func countdown_words(ms: int) -> String:
	var s := int(ceilf(float(maxi(ms, 0)) / 1000.0))
	var h := s / 3600
	var m := (s % 3600) / 60
	if h > 0:
		return "%d:%02d:%02d" % [h, m, s % 60]
	return "%d:%02d" % [m, s % 60]

## A line's text at `now_msec`: its {time} becomes the countdown, or with no
## {time} the countdown follows the text.
func hud_text(id: String, now_msec: int) -> String:
	var l: Dictionary = hud.get(id, {})
	if l.is_empty():
		return ""
	var text := String(l["text"])
	if int(l["end"]) < 0:
		return text
	var words := countdown_words(int(l["end"]) - now_msec)
	if text.contains("{time}"):
		return text.replace("{time}", words)
	return "%s %s" % [text, words]

## Whether a line counts down (the HUD then redraws each second).
func hud_counting() -> bool:
	for id in hud:
		if int(hud[id]["end"]) >= 0:
			return true
	return false

# --- the bytes ----------------------------------------------------------------------------

## 0x0141 as [{"id", "label"}], null when it cannot be read.
static func decode_menu(d: PackedByteArray):
	if d.size() < 1:
		return null
	var n := int(d[0])
	if n > MAX_MENU:
		return null
	var out: Array = []
	var at := 1
	for i in n:
		var id := _str(d, at)
		if int(id[1]) < 0:
			return null
		var label := _str(d, int(id[1]))
		if int(label[1]) < 0:
			return null
		at = int(label[1])
		out.append({"id": String(id[0]), "label": String(label[0])})
	return out

## 0x0142 as {"id", "doc"}, empty when it cannot be read or the document is
## not a window (an object with a title and blocks).
static func decode_window(d: PackedByteArray) -> Dictionary:
	var id := _str(d, 0)
	if int(id[1]) < 0 or String(id[0]) == "":
		return {}
	var doc := _str(d, int(id[1]))
	if int(doc[1]) < 0:
		return {}
	var parsed := parse_doc(String(doc[0]))
	if parsed.is_empty():
		return {}
	return {"id": String(id[0]), "doc": parsed}

static func parse_doc(json: String) -> Dictionary:
	var v = JSON.parse_string(json)
	if not (v is Dictionary) or not (v.get("title") is String) or not (v.get("blocks") is Array):
		return {}
	return v

## 0x0144 as {"set", "id", "text", "countdown", "ms"}, empty when it cannot be
## read.
static func decode_hud(d: PackedByteArray) -> Dictionary:
	if d.size() < 1:
		return {}
	var id := _str(d, 1)
	if int(id[1]) < 0:
		return {}
	var text := _str(d, int(id[1]))
	var at := int(text[1])
	if at < 0 or at + 5 > d.size():
		return {}
	return {"set": d[0] == 1, "id": String(id[0]), "text": String(text[0]), "countdown": d[at] == 1, "ms": d.decode_u32(at + 1)}

static func encode_menu_pick(entry: String) -> PackedByteArray:
	var out := PackedByteArray([REPORT_MENU])
	_put_str(out, entry)
	return out

static func encode_closed(window: String) -> PackedByteArray:
	var out := PackedByteArray([REPORT_CLOSED])
	_put_str(out, window)
	return out

## 0x0145 kind 2; ids sorted, at most MAX_PAIRS of each.
static func encode_action(window: String, button: String, inputs: Dictionary, picks: Dictionary) -> PackedByteArray:
	var out := PackedByteArray([REPORT_ACTION])
	_put_str(out, window)
	_put_str(out, button)
	var ids := inputs.keys()
	ids.sort()
	ids = ids.slice(0, MAX_PAIRS)
	out.append(ids.size())
	for id in ids:
		_put_str(out, String(id))
		_put_str(out, String(inputs[id]))
	ids = picks.keys()
	ids.sort()
	ids = ids.slice(0, MAX_PAIRS)
	out.append(ids.size())
	for id in ids:
		_put_str(out, String(id))
		var n := out.size()
		out.resize(n + 2)
		out.encode_u16(n, clampi(int(picks[id]), 0, 0xffff))
	return out

static func _str(d: PackedByteArray, at: int) -> Array:
	if at < 0 or at + 2 > d.size():
		return ["", -1]
	var n := d.decode_u16(at)
	if at + 2 + n > d.size():
		return ["", -1]
	return [d.slice(at + 2, at + 2 + n).get_string_from_utf8(), at + 2 + n]

static func _put_str(out: PackedByteArray, s: String) -> void:
	var b := s.to_utf8_buffer()
	var n := out.size()
	out.resize(n + 2)
	out.encode_u16(n, b.size())
	out.append_array(b)
