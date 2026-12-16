extends SceneTree

## Round 947: the exchange request box (HUD request kind 7) -- its words and
## what closes it -- against the real Media.pk2.
##   godot4 --headless --path client --script res://scripts/ui/hud/exchange_box947_test.gd
##
## READ (sro_client.exe):
## - the words: c:0x64602e..0x646181 (kind 7 of c:0x644c90) push the caption
##   UIIT_STT_CONFIRM_BOX (0xd89140), MESSAGE1 UIIT_STT_PARTY_SOMEUSER
##   (0xd9cff8, "%s" = the asker), MESSAGE2 UIIT_MSG_DEAL_ASK (0xd9ce58), OK
##   UIIT_STT_ACCEPT (0xd9ce9c), CANCEL UIIT_STT_REFUSE (0xd9ce7c); no other key
##   is read for the box. The archive's English for PARTY_SOMEUSER is the party
##   wording ("[%s] sent you  party invite."): the original shows it, and so do
##   we.
## - no timer of its own (the tail 0x64871b arms none);
## - 0x3088 (c:0x880840) takes the HUD requests of kinds 8, 6 and 7 away on
##   every code; 0x3080 kind 1 (c:0x88aa60 -> 0x6ec8d0) takes 8, 6, 7, 0xf,
##   0x1d and 0xe away before the new box.
## The fix under test: a client that had never opened an exchange window had
## no ExchangeController, and 0x3088 skipped the request boxes then, so the
## box stayed up after the server's 30 s (0x1826).

const MEDIA := "/opt/sro-files/client/Media.pk2"
const PANELS_PATH := "res://scripts/ui/hud/hud_panels.gd"

var _failures := 0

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

func _label(n: Node) -> String:
	if n == null:
		return "<none>"
	if n is Label:
		return (n as Label).text
	for c in n.find_children("*", "Label", true, false):
		return (c as Label).text
	return "<none>"

## Untyped: a closed box may already be freed.
func _gone(box) -> bool:
	if box == null or not is_instance_valid(box):
		return true
	return (box as Node).is_queued_for_deletion() or not (box as CanvasItem).visible

func _run() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	var entry := ObjectLoader.find_file(pk2, "server_dep\\silkroad\\textdata\\textuisystem.txt")
	var table := UiTextTable.parse(pk2.read_file(entry)) if entry != null else null
	root.size = Vector2i(1280, 720)
	await process_frame
	var builder := UiBuilder.new(pk2, table)
	var panels: Control = (load(PANELS_PATH) as GDScript).new(builder)
	root.add_child(panels)
	await process_frame
	var lines: Array = []
	panels.exchange_system_line.connect(func(t: String, _ty: int) -> void: lines.append(t))
	_check(panels.get("exchange") == null, "a fresh HUD: no exchange window opened yet (no controller)")

	# --- the words ---
	var box: FriendMsgBox = panels.call("show_exchange_request", 5, "Qatester01")
	_check(box != null, "0x3080 kind 1: the box")
	if box == null:
		return
	var who: String = String(panels.call("_resolve_ui", "UIIT_STT_PARTY_SOMEUSER", "")).replace("%s", "Qatester01")
	var ask: String = String(panels.call("_resolve_ui", "UIIT_MSG_DEAL_ASK", ""))
	_check(who != "" and _label(box.node("GDR_MBIN_STATIC_MESSAGE1")) == who,
		"line 1 is UIIT_STT_PARTY_SOMEUSER with the asker's name (got '%s')" % _label(box.node("GDR_MBIN_STATIC_MESSAGE1")))
	_check(_label(box.node("GDR_MBIN_STATIC_MESSAGE1")) == "[Qatester01] sent you  party invite.",
		"the archive's first-row English, as the original shows it (got '%s')" % _label(box.node("GDR_MBIN_STATIC_MESSAGE1")))
	_check(ask != "" and _label(box.node("GDR_MBIN_STATIC_MESSAGE2")) == ask
		and ask == "Applied for the exchange. Will you accept it?",
		"line 2 is UIIT_MSG_DEAL_ASK (got '%s')" % _label(box.node("GDR_MBIN_STATIC_MESSAGE2")))
	var title := String(panels.call("_resolve_ui", "UIIT_STT_CONFIRM_BOX", ""))
	var caption_texts: Array = []
	for l in box.find_children("*", "Label", true, false):
		caption_texts.append((l as Label).text)
	_check(title != "" and caption_texts.has(title), "titled UIIT_STT_CONFIRM_BOX ('%s')" % title)
	_check(_label(box.node("GDR_MBIN_BTN_OK")) == String(panels.call("_resolve_ui", "UIIT_STT_ACCEPT", ""))
		and _label(box.node("GDR_MBIN_BTN_CANCEL")) == String(panels.call("_resolve_ui", "UIIT_STT_REFUSE", ""))
		and not box.node("GDR_MBIN_BTN_CERTIFY").visible, "UIIT_STT_ACCEPT / UIIT_STT_REFUSE, CERTIFY hidden")
	box.arm_request_timer()
	await create_timer(0.3).timeout
	_check(not _gone(box) and box.kind == 7, "kind 7 arms no timer of its own (arm_request_timer is box 0x23's)")

	# --- what closes it: every 0x3088, with no exchange window ever opened ---
	var codes := {0x1826: "Trade request is automatically canceled due to no response from the other player.",
		0x182c: "The trade has been cancelled.", 0x182b: "The exchange has been canceled.", 4: ""}
	var first := true
	for code in codes:
		if not first:
			box = panels.call("show_exchange_request", 5, "Qatester01")
		first = false
		lines.clear()
		panels.call("exchange_closed", code)
		await process_frame
		_check(_gone(box) and panels.call("exchange_request_box") == null,
			"0x3088 {0x%x} closes the request box" % code)
		if String(codes[code]) != "":
			_check(lines.has(String(codes[code])), "0x3088 {0x%x}: its line (got %s)" % [code, str(lines)])
	_check(panels.get("exchange") == null or not bool(panels.call("exchange_mode")), "no exchange mode left behind")

	# --- 0x3087 (done) is not a request's end: a box up stays ---
	box = panels.call("show_exchange_request", 5, "Qatester01")
	panels.call("exchange_closed", 1)
	await process_frame
	_check(not _gone(box), "0x3087 does not take the request boxes (c:0x88bb50 has no 0x6ec7f0)")

	# --- once a window was opened too (the controller exists) ---
	panels.call("open_exchange", {"id": 5, "name": "Qatester01", "guild": "", "normal": true},
		{"id": 1, "name": "Qatester02", "guild": "", "normal": true})
	panels.call("exchange_closed", 0x182c)
	box = panels.call("show_exchange_request", 6, "Qatester03")
	panels.call("exchange_closed", 0x1826)
	await process_frame
	_check(_gone(box), "after an exchange: 0x3088 {0x1826} closes the next request's box too")

	# --- a new request takes the party invitation and guild invitation away ---
	var party = panels.call("show_party_invitation", "Qatester04", 0)
	var guild = panels.call("show_guild_invitation", "Qatester05", "Qaguild")
	_check(party != null and guild != null, "a party and a guild invitation up")
	box = panels.call("show_exchange_request", 5, "Qatester01")
	await process_frame
	_check(_gone(party) and _gone(guild) and not _gone(box),
		"0x3080 kind 1 closes kinds 6/8 and 0xf first (c:0x6ec8d0), then shows the box")
	var old := box
	box = panels.call("show_exchange_request", 7, "Qatester06")
	await process_frame
	_check(_gone(old) and not _gone(box), "a second request replaces the first box")

	# --- the answers still work ---
	var answers: Array = []
	box.accepted.connect(func(_t: String) -> void: answers.append(true))
	box.cancelled.connect(func() -> void: answers.append(false))
	(box.node("GDR_MBIN_BTN_OK") as BaseButton).pressed.emit()
	await process_frame
	_check(answers == [true] and _gone(box), "Accept answers 1 and closes the box")
	box = panels.call("show_exchange_request", 5, "Qatester01")
	answers.clear()
	box.cancelled.connect(func() -> void: answers.append(false))
	(box.node("GDR_MBIN_BTN_CANCEL") as BaseButton).pressed.emit()
	await process_frame
	_check(answers == [false] and _gone(box), "Refuse answers 0 and closes the box")
	panels.queue_free()
	await process_frame
