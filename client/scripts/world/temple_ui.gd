extends Node
class_name TempleUi

## Round 1145: the Job Temple's reputation in the client
## (docs/protocol/job_temple.md): the associates' line, the icon, the window.
## World3D makes one (_wire_temple).

const ErrorText = preload("res://scripts/net/error_text.gd")

const KEY := "temple_reputation"
const LINE_KEY := "UIIT_PAG_EGYPT_SHRINE_REPUTATION"
## The three associates with the line (READ c:0x6fdeb0).
const ASSOCIATES := ["NPC_SD_M_AREA_MERCHANT", "NPC_SD_M_AREA_HUNTER", "NPC_SD_T_AREA_THIEF"]

## The open window asks for the points this often (c:0x5905a0's timer,
## c:0x58f067).
const POINTS_EVERY_S := 10.0

## Round 1173: the gates whose talk names the two sides (READ c:0x700440), and
## the one that names its room's players (READ c:0x6fac20).
const SIDE_GATES := ["STORE_DESERT_MERCHANT_HUNTER_GATE", "STORE_DESERT_THIEF_GATE"]
const SETH_GATE := "INS_TEMPLE_SETH_TELEPORT"
const SETH_KEY := "UIIT_STT_EGYPT_SHRINE_SETH_ENTRANCE_NUMBER"

var world: Node
var window: TempleReputationWindow
var icon: TempleReputationIcon
## Callable(op, payload); unset, NetClient's.
var send: Callable

func setup(w: Node) -> void:
	world = w
	NetClient.register_handler(TempleNet.OP_BOARD_ACK, on_board)
	NetClient.register_handler(TempleNet.OP_POINTS_ACK, on_points)
	NetClient.register_handler(TempleNet.OP_ICON, on_icon)
	NetClient.register_handler(TempleNet.OP_SIDES_RESULT, on_sides)

func _exit_tree() -> void:
	# The table outlives this node: later news goes nowhere.
	for op in [TempleNet.OP_BOARD_ACK, TempleNet.OP_POINTS_ACK, TempleNet.OP_ICON, TempleNet.OP_SIDES_RESULT]:
		NetClient.register_handler(op, func(_d: PackedByteArray) -> void: pass)
	world = null

func _send(payload: PackedByteArray, op: int = TempleNet.OP_BOARD) -> void:
	if send.is_valid():
		send.call(op, payload)
	else:
		NetClient.call("_send", op, payload)

func _text(key: String) -> String:
	return String(world.call("_resolve_any_text", key, key))

## The associate's line, after his guild's.
static func services(code: String) -> Array:
	return [NpcServiceReader.Service.new(KEY, "Temple reputation", LINE_KEY)] if code in ASSOCIATES else []

func handle_service(key: String) -> bool:
	if key != KEY:
		return false
	_send(TempleNet.encode_npc(int(world.call("_talk_npc_uid"))))
	return true

## The talk with gate `code` opened: asks who is inside, for a desert gate.
func ask_sides(code: String) -> void:
	if code in SIDE_GATES:
		_send(PackedByteArray(), TempleNet.OP_SIDES)

func on_sides(data: PackedByteArray) -> void:
	var d := TempleNet.decode_sides(data)
	if d.is_empty():
		return
	var lines := TempleNet.side_lines(int(d[0]), int(d[1]), _text)
	print("TEMPLE sides %s -> %s" % [str(d), str(lines)])
	if not lines.is_empty():
		world.call("_note_open_gate", SIDE_GATES, lines)

## The lines of Seth's gate: a blank and "inside / most" ([] with no count).
static func seth_lines(reply: Dictionary, text: Callable) -> Array:
	if int(reply.get("inside", -1)) < 0:
		return []
	var fmt := String(text.call(SETH_KEY))
	if fmt.count("%d") != 2:
		return []
	return [{"text": "", "colour": Color.WHITE, "bold": false},
		{"text": fmt % [int(reply["inside"]), int(reply["most"])], "colour": GameWorldNet.GATE_NOTE_COLOUR, "bold": false}]

func on_board(data: PackedByteArray) -> void:
	var d := TempleNet.decode_board(data)
	if d.has("refused"):
		if int(d["refused"]) == TempleNet.REFUSE_SIDE:
			world.call("_log_system", _text(String(ErrorText.INTERACTION_UIIT_BY_CODE[TempleNet.REFUSE_SIDE_CODE])), HudSystemMessage.TYPE_ALWAYS)
		return
	if d.is_empty():
		return
	if window == null:
		window = TempleReputationWindow.new()
		window.resolve = _text
		if not window.build(world.get("_ui_builder") as UiBuilder):
			window.free()
			window = null
			return
		var ui := world.get("ui_control") as Control
		ui.add_child(window)
		window.centre_on(ui.size)
		window.closed.connect(escape_close)
		var again := Timer.new()
		again.name = "Again"
		again.wait_time = POINTS_EVERY_S
		again.autostart = true
		again.timeout.connect(func() -> void: _send(PackedByteArray(), TempleNet.OP_POINTS))
		window.add_child(again)
	window.set_board(d["temples"])

func on_points(data: PackedByteArray) -> void:
	if window != null:
		window.set_points(TempleNet.decode_points(data))

## 0x0C18 for a temple of the window's (c:0x8761d5): its side and times.
func on_opened(n: Dictionary) -> void:
	if window != null and n.has("times"):
		window.set_slot(int(n["rooms"]), int(n["side"]), n["times"][0], n["times"][1])

func on_icon(data: PackedByteArray) -> void:
	if data.size() != 1 or data[0] > 1:
		return
	if data[0] == 0:
		if icon != null:
			icon.visible = false
		return
	var panels: Control = world.get("_hud_panels")
	if panels == null:
		return
	if icon == null:
		icon = TempleReputationIcon.new(world.get("_ui_builder") as UiBuilder)
		icon.clicked.connect(func() -> void: _send(TempleNet.encode_icon()))
		panels.add_child(icon)
		HelpTips.set_tip(icon, _text(TempleReputationIcon.TOOLTIP_KEY))
	MinimapButtons.for_host(panels).register_extra(icon)
	icon.visible = true

func escape_close() -> bool:
	if window == null:
		return false
	window.queue_free()
	window = null
	return true
