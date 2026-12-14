extends SceneTree

## Round 893: a player's drop -- the wire (ItemOpNet), the drop-gold box
## (StoreMessageBox.Kind.DROP_GOLD, purpose 9) and the gestures through
## HudPanels: the bag's gold button with no warehouse open, and a bag item
## put down on the world, which asks first.
##   godot4 --headless --path client --script res://scripts/ui/hud/drop893_test.gd

const MEDIA := "/opt/sro-files/client/Media.pk2"

var _failures := 0

## HudPanels with the sends recorded.
const RECORDER := """
extends "res://scripts/ui/hud/hud_panels.gd"
var dropped := []
var gold := []
func _do_drop_item(slot: int, item_id: int) -> void:
	dropped.append([slot, item_id])
func _do_drop_gold(amount: int) -> void:
	gold.append(amount)
"""

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	await _run()
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

func _visible(box: Node, node_name: String) -> bool:
	var n := box.find_child(node_name, true, false) as CanvasItem
	return n != null and n.visible

func _run() -> void:
	_wire()
	_box()
	await _gestures()

## MEASURED: 0x7034 `07 18` answered `01 07 18`; `0a` + u64 1 answered
## `01 0a` + the same eight bytes.
func _wire() -> void:
	_check(ItemOpNet.encode_drop_item(11).hex_encode() == "0718", "drop: 0x7034 {07, slot + 13}")
	_check(ItemOpNet.encode_drop_gold(1).hex_encode() == "0a0100000000000000", "drop gold: 0x7034 {0A, u64 amount}")
	_check(ItemOpNet.encode_drop_gold(100000000).hex_encode() == "0a00e1f50500000000", "drop gold: 100,000,000")
	var r := ItemOpNet.decode_result(PackedByteArray([1, 7, 0x18]))
	_check(r.get("ok") == true and r.get("type") == ItemOpNet.TYPE_DROP_ITEM and r.get("src") == 11, "0xB034 type 7: bag slot 11 dropped")
	var g := ItemOpNet.decode_result("010a0100000000000000".hex_decode())
	_check(g.get("type") == ItemOpNet.TYPE_DROP_GOLD and g.get("amount") == 1, "0xB034 type 0x0A: 1 gold dropped")
	_check(ItemOpNet.decode_result("010a01".hex_decode()).is_empty(), "a short gold answer decodes to nothing")
	var bad := ItemOpNet.decode_result(PackedByteArray([2, 0x38, 0x18]))
	_check(not bad.ok and bad.code == 0x1838 and ItemOpNet.ERROR_TEXT.get(0x1838) == "UIIT_MSG_STRGERR_CANNOT_BE_DROPPED",
		"0x1838 is the indisposable line (s:0x4b2ab0, MEASURED)")
	_check(ItemOpNet.ERROR_TEXT.get(0x186d) == "UIIT_MSG_STRGERR_CANT_DROP_EQUIPED_ITEM_DIRECTLY", "0x186d: a worn item")

## Purpose 9 (c:0x6b2620 / c:0x63f239): the exchange's box at "0", ID 2
## hidden with 8, 9 and 4; OK hands over a positive amount.
func _box() -> void:
	var box := StoreMessageBox.new()
	_check(box.build(StoreBoxFixture.builder(), StoreMessageBox.Kind.DROP_GOLD, {"count": 0, "min": 0, "max": 5000}), "the drop-gold box builds")
	root.add_child(box)
	var edit := box.find_child("GDR_MBS_EDIT_AMOUNT", true, false) as LineEdit
	_check(edit != null and edit.text == "0", "it opens at 0 (got '%s')" % (edit.text if edit != null else "none"))
	_check(not _visible(box, "GDR_MBS_STATIC_PRICET1") and not _visible(box, "GDR_MBS_STATIC_NAME2")
		and not _visible(box, "GDR_MBS_STATIC_PRICE") and not _visible(box, "GDR_MBS_STATIC_AMOUNT")
		and not _visible(box, "GDR_MBS_EDIT_PRICE"), "IDs 8, 9, 2, 4 and 11 hidden")
	_check(box.size == Vector2(308, 148), "308x148")
	box.set_count(9000)
	_check(box.count == 5000, "held to the gold carried")
	var got := [-1]
	box.confirmed.connect(func(n: int) -> void: got[0] = n)
	edit.text = "250"
	edit.text_changed.emit("250")
	(box.find_child("GDR_MBS_BTN_OK", true, false) as BaseButton).pressed.emit()
	_check(got[0] == 250, "OK hands over 250 (got %d)" % got[0])

func _panels(builder: UiBuilder) -> Control:
	var script := GDScript.new()
	script.source_code = RECORDER
	_check(script.reload() == OK, "the recording HudPanels compiles")
	var panels = script.new()
	panels.set("_builder", builder)
	root.add_child(panels)
	var inv := HudWindow.new()
	inv.name = "inventory"
	inv.size = Vector2(300, 400)
	panels.add_child(inv)
	(panels.get("_windows") as Dictionary)["inventory"] = inv
	return panels

func _gestures() -> void:
	# The gold button with no warehouse open: the drop box; 0 sends nothing.
	var panels := _panels(StoreBoxFixture.builder())
	panels.set("_storage_carried", 1234)
	panels.call("_on_bag_money_button")
	var inv: HudWindow = (panels.get("_windows") as Dictionary)["inventory"]
	var box := inv.get_node_or_null("DropGold") as StoreMessageBox
	_check(box != null and box.kind == StoreMessageBox.Kind.DROP_GOLD and box.max_count == 1234,
		"the bag's gold button opens the drop box, at most the gold carried")
	if box != null:
		(box.find_child("GDR_MBS_BTN_OK", true, false) as BaseButton).pressed.emit()
		_check((panels.get("gold") as Array).is_empty(), "OK at 0 sends nothing (c:0x6b4a26)")
	panels.call("_on_bag_money_button")
	box = inv.get_node_or_null("DropGold") as StoreMessageBox
	if box != null:
		box.set_count(77)
		(box.find_child("GDR_MBS_BTN_OK", true, false) as BaseButton).pressed.emit()
		_check((panels.get("gold") as Array) == [77], "OK with 77 drops 77 (got %s)" % str(panels.get("gold")))
	panels.queue_free()
	await process_frame

	# The world's question needs the real MsgBoxSimple layout.
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the question (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	var entry := ObjectLoader.find_file(pk2, "server_dep\\silkroad\\textdata\\textuisystem.txt")
	var table := UiTextTable.parse(pk2.read_file(entry)) if entry != null else null
	var p2 := _panels(UiBuilder.new(pk2, table))
	var lines: Array = []
	p2.system_notice.connect(func(t: String) -> void: lines.append(t))
	var q: PartyMatchConfirm = p2.call("ask_drop_item", 4, 77)
	_check(q != null and p2.get_node_or_null("DropWarning") == q, "a bag item on the world asks first")
	if q == null:
		return
	var l1 := table.get_text("UIIT_MSG_DROP_WARNING_1").strip_edges() if table != null else ""
	var l2 := table.get_text("UIIT_MSG_DROP_WARNING_2").strip_edges() if table != null else ""
	var msg := q.get_node_or_null("Message") as Label
	_check(msg != null and msg.text == l1 + "\n" + l2, "the question: WARNING_1, then WARNING_2 on its own line")
	_check(lines == [l1, l2], "both lines go to the system list (0x7781b0 with 5)")
	_check((p2.get("dropped") as Array).is_empty(), "nothing is dropped before Yes")
	var yes := q.call("_find_button", true) as BaseButton
	if yes != null:
		yes.pressed.emit()
	_check((p2.get("dropped") as Array) == [[4, 77]], "Yes drops bag slot 4 (got %s)" % str(p2.get("dropped")))
	var q2: PartyMatchConfirm = p2.call("ask_drop_item", 5, 78)
	var no := q2.call("_find_button", false) as BaseButton if q2 != null else null
	if no != null:
		no.pressed.emit()
	_check((p2.get("dropped") as Array).size() == 1, "No drops nothing")
