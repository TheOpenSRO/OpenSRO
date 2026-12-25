class_name CollectionUi
extends Node

## Round 1095: the collection book in the game. The menu's item 104 opens it
## (READ c:0x60cd10, window 0xd2); a right click on a talisman in the bag asks
## first; the server's yes files it here too, opens the book on it and sounds
## eventcomplete1 (READ c:0x87b4da..0x87b5a0).

const SOUND := "prim\\snd\\ui\\eventcomplete1.wav"

var world: Node
var tables: CollectionBook
var window: CollectionWindow
var _question: CollectionWindow
var _story: CollectionWindow

func setup(w: Node) -> void:
	world = w
	NetClient.collection_changed.connect(_refresh)

func _exit_tree() -> void:
	if NetClient.collection_changed.is_connected(_refresh):
		NetClient.collection_changed.disconnect(_refresh)

func _tables() -> CollectionBook:
	if tables == null:
		tables = CollectionBook.new()
		tables.load_tables(world.get("_media_pk2"))
	return tables

func _hud() -> Control:
	return world.get("_hud_panels") as Control

func _new_window() -> CollectionWindow:
	var w := CollectionWindow.new()
	w.texts = func(key: String, fallback: String) -> String: return String(world.call("_resolve_any_text", key, fallback))
	return w

## Escape closes the topmost of the three (READ: each is a CNIFMainFrame).
func escape_close() -> bool:
	for w in [_question, _story, window]:
		if w != null and is_instance_valid(w) and w.visible:
			w.hide()
			return true
	return false

func _place(w: CollectionWindow) -> void:
	_hud().add_child(w)
	w.position = ((_hud().get_viewport_rect().size - w.size) / 2.0).round()
	w.move_to_front()

func _refresh() -> void:
	if window != null:
		window.show_book(NetClient.collection)

func toggle() -> void:
	if window != null and window.visible:
		window.hide()
	else:
		open()

func open() -> bool:
	if _hud() == null:
		return false
	if window == null:
		var w := _new_window()
		if not w.build_book(_hud().get("_builder"), _tables()):
			w.free()
			return false
		w.story_wanted.connect(_show_story)
		window = w
		_place(w)
	window.show_book(NetClient.collection)
	window.show()
	window.move_to_front()
	return true

func _show_story(talisman: Dictionary) -> void:
	if _story != null:
		_story.queue_free()
	_story = _new_window()
	if not _story.build_story(_hud().get("_builder"), talisman):
		_story.free()
		_story = null
		return
	_place(_story)

## A talisman clicked in the bag. False when the tables do not know it.
func ask(code: String, use: Callable) -> bool:
	var talisman: Dictionary = _tables().items.get(code, {})
	if talisman.is_empty() or _hud() == null:
		return false
	if _question != null:
		_question.queue_free()
	_question = _new_window()
	if not _question.build_question(_hud().get("_builder"), talisman):
		_question.free()
		_question = null
		return false
	_question.agreed.connect(use)
	_place(_question)
	return true

## The server took it.
func filed(code: String) -> void:
	var talisman: Dictionary = _tables().items.get(code, {})
	if talisman.is_empty():
		return
	CollectionBook.file(NetClient.collection, talisman["theme"], talisman["slot"])
	print("COLLECTION filed %s: theme %d slot %d" % [code, talisman["theme"], talisman["slot"]])
	world.call("_log_system", world.call("_resolve_any_text", "UIIT_MSG_COLLECTION_WINDOW_RECORD_FINISH", ""), HudSystemMessage.TYPE_GAME)
	if open():
		window.reveal(talisman["theme"], talisman["slot"])
	UiSounds.play_path(SOUND, "collection", "a talisman filed (0x87b567)")
