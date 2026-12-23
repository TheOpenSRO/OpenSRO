extends Node
class_name FreePvpUi

## Round 898: the Free PvP cape in the world (docs/protocol/pvp.md 1.1 and
## 9). World3D makes one (_wire_free_pvp) and gives it itself. The state is
## FreePvpNet.Model's; this node applies it:
## - action 1017 opens or closes FreePvpWindow and swaps the action's icon
##   0x54 / 0x55 (and a quick slot holding it) -- c:0x9d7100;
## - a row or Cancel goes through Model.click; a refusal prints its line, an
##   answer sends 0x7516;
## - 0x3041 sub 1: the 10-s bar over anyone changing (MEASURED: the other
##   client sees it too); on the player himself the change effect
##   (SYSTEM_FREEPVP_CHANGE_<team>) in the one decoration slot, the mark set
##   aside meanwhile, and the rows locked (c:0x8822c0);
## - 0x3042 kind 2: the bar and the effect stop and the player's line prints
##   (c:0x8825d0);
## - 0xB516 {1}: the mark (SYSTEM_FREEPVP_<team>) over that player, the same
##   over every player (round 900); the rows, the names; {2}: the refusal
##   line;
## - a teleport: the window closes, the icon is the "on" one again;
## - the PK counters: the mini info's PK control.

## Round 900: one mark for everyone. READ c:0x891250: the player himself
## (ECX the player at 0xeef5ec: c:0x8914fa, 0x891698, 0x891836, 0x8919d4,
## 0x891b72) and another player (ECX the body found by its uid:
## c:0x891d5b..0x891d9f) both start the decoration through FUN_009cf960
## (FUN_00a54020(0, body, id, 1, 0, 0)) with the same ids and nothing
## else; round 898's 1.5 on the own mark (INFERRED from one frame, where
## the own mark only stood nearer the camera) is gone. The mark's
## size and height are its row's and its file's (AuraModel,
## EfpEffect.file_scale): `*` + (0, 10, 0), the plates 30 x 0.3 = 9 units,
## their centre (0, 50 - 30, 0) x 0.3 = 6 above that.

var world: Node
var model := FreePvpNet.Model.new()
var window: FreePvpWindow
## uid -> {"effect": name, "models": [AuraModel]}: the decoration drawn.
var _decos := {}

func setup(w: Node) -> void:
	world = w
	NetClient.cape_strip_started.connect(_on_strip_started)
	NetClient.strip_cancelled.connect(_on_strip_cancelled)
	NetClient.cape_changed.connect(_on_cape_changed)
	NetClient.cape_refused.connect(_on_refused)
	NetClient.pvp_state_changed.connect(_on_pvp_state_changed)
	NetClient.pk_counters_changed.connect(refresh_pk)
	NetClient.change_zone_result.connect(_on_change_zone)
	NetClient.enter_world_result.connect(_on_enter_world)
	refresh_pk()

## NetClient outlives the world (round 866's re-entry crash): every
## connection goes with this node.
func _exit_tree() -> void:
	for pair in [[NetClient.cape_strip_started, _on_strip_started], [NetClient.strip_cancelled, _on_strip_cancelled],
			[NetClient.cape_changed, _on_cape_changed], [NetClient.cape_refused, _on_refused],
			[NetClient.pvp_state_changed, _on_pvp_state_changed], [NetClient.pk_counters_changed, refresh_pk],
			[NetClient.change_zone_result, _on_change_zone], [NetClient.enter_world_result, _on_enter_world]]:
		var sig: Signal = pair[0]
		if sig.is_connected(pair[1]):
			sig.disconnect(pair[1])
	world = null

func _on_change_zone(r: WorldNet.ChangeZoneResult) -> void:
	if r != null and r.ok:
		teleported()

func _on_enter_world(r: WorldNet.EnterWorldResult) -> void:
	if r != null and r.ok:
		teleported()

func _own_uid() -> int:
	return NetClient.own_character_id & 0xffffffff if NetClient.own_character_id >= 0 else -1

func _dead() -> bool:
	return bool(world.get("_player_dead")) if world != null else false

## In a job state (FUN_009db000): a job suit worn.
func _in_job() -> bool:
	return world != null and int(world.call("_own_job_state")) != UserSpawnNet.JOB_STATE_NONE

func _text(key: String) -> String:
	var fallback := String(FreePvpNet.FALLBACK_TEXT.get(key, key))
	return String(world.call("_resolve_any_text", key, fallback)) if world != null else fallback

func _line(key: String) -> void:
	if key == "" or world == null:
		return
	print("FREEPVP line %s" % key)
	world.call("_log_system", _text(key), HudSystemMessage.TYPE_ALWAYS)

## The window, built the first time it opens.
func ensure_window() -> FreePvpWindow:
	if window != null:
		return window
	var b: UiBuilder = world.get("_ui_builder") if world != null else null
	var w := FreePvpWindow.new()
	if not w.build(b):
		w.free()
		return null
	w.visible = false
	w.row_clicked.connect(func(team: int) -> void: click(team))
	w.cancel_clicked.connect(func() -> void: click(FreePvpNet.CAPE_NONE))
	(world.get("ui_control") as Control).add_child(w)
	window = w
	return w

## Action 1017.
func toggle() -> String:
	var open := model.toggle_window(_in_job())
	var w := ensure_window()
	if w == null:
		model.window_open = false
		return "no res_ui\\frpvp.2dt"
	if open:
		# Round 899 (READ c:0x799cc0(1) -> c:0x799a20): every opening puts
		# the window at its place; a drag lasts until it closes.
		w.place_home()
	w.visible = open
	_sync_window()
	_show_icon()
	print("FREEPVP window %s (cape %d, ticked %d)" % ["open" if open else "closed", model.cape, model.checked])
	return "Free PvP window " + ("opened" if open else "closed")

## Round 899: Escape. READ the window's vslot_043 (c:0x5a4dc0): it hides the
## window and runs c:0x799cc0(0), the same close as the action's toggle (the
## icon back to "on"). The window has no close button of its own: its
## records are the frames, the collapse bar (which folds, not closes), the
## rows and Cancel. True when it closed the window.
func escape_close() -> bool:
	if not model.window_open:
		return false
	model.window_open = false
	if window != null:
		window.visible = false
	_show_icon()
	print("FREEPVP window closed by Escape (cape %d, ticked %d)" % [model.cape, model.checked])
	return true

## The action's icon and a quick slot holding it (c:0x9d7100 -> 0x60c600).
func _show_icon() -> void:
	if world != null:
		world.call("_action_motion_shown", HudActionPane.FREE_PVP_OFF if model.window_open else HudActionPane.FREE_PVP_ON)

## The action icon's value for a pane built late.
func icon_value() -> int:
	return HudActionPane.FREE_PVP_OFF if model.window_open else -1

func _sync_window() -> void:
	if window == null:
		return
	window.set_checked(model.checked)
	window.set_rows_enabled(model.rows_enabled)

## A row (1..5) or Cancel (0).
func click(team: int) -> String:
	var r := model.click(team, _dead(), _in_job())
	_sync_window()
	var key := String(r["key"])
	if key != "":
		_line(key)
		return "refused: " + key
	var send := int(r["send"])
	if send < 0:
		return "ignored"
	NetClient.send_free_pvp(send)
	print("FREEPVP sent 0x7516 {%d} (cape %d, ticked %d, off pending %s)" % [send, model.cape, model.checked, model.off_pending])
	return "sent %d" % send

func _on_strip_started(uid: int, seconds: int) -> void:
	var bars = world.get("_strip_bars") if world != null else null
	if bars != null:
		bars.start(uid, seconds, Time.get_ticks_msec())
	if uid != _own_uid():
		return
	var team := model.strip_started()
	_sync_window()
	print("FREEPVP change started: %d s toward %d" % [seconds, team])
	if FreePvpNet.caped(team):
		_deco(uid, _own_body(), FreePvpNet.change_effect(team))

func _on_strip_cancelled(uid: int, kind: int) -> void:
	if kind != FreePvpNet.STRIP_KIND_CAPE or uid != _own_uid():
		return
	var key := model.strip_cancelled()
	_sync_window()
	_line(key)
	update_marks()

func _on_cape_changed(uid: int, cape: int) -> void:
	print("FREEPVP cape of %d: %d" % [uid, cape])
	if uid == _own_uid():
		model.cape_set(cape)
		_sync_window()
		if world != null:
			world.call("_recolour_enemy_plates")
	elif world != null:
		world.call("_repaint_name", uid)
	update_marks()

func _on_refused(code: int) -> void:
	var key := model.refused(code)
	_sync_window()
	update_marks()
	_line(key)

func _on_pvp_state_changed(uid: int, state: int) -> void:
	print("FREEPVP PvP state of %d: %d" % [uid, state])
	if world != null:
		world.call("_repaint_name", uid)

## A teleport or a new entry (MEASURED): no cape, the window closed, the icon
## "on".
func teleported() -> void:
	var was_open := model.window_open
	model.teleported()
	if window != null:
		window.visible = false
		_sync_window()
	if was_open:
		_show_icon()
	update_marks()

func _own_body() -> Node3D:
	var p = world.get("player") if world != null else null
	return p as Node3D if p != null and is_instance_valid(p) else null

## The decoration each body should wear: its cape's mark, the change effect
## on the player himself while it runs. Run on every change and every 15th
## frame with the war marks (a spawn or a body rebuilt).
func update_marks() -> void:
	if world == null:
		return
	var seen := {}
	var own := _own_uid()
	var body := _own_body()
	if own >= 0 and body != null:
		seen[own] = true
		if model.changing and FreePvpNet.caped(model.pending):
			_deco(own, body, FreePvpNet.change_effect(model.pending))
		else:
			_deco(own, body, mark_of(own))
	var bodies: Dictionary = world.get("_other_bodies")
	for id in bodies:
		var b: Node3D = bodies[id]
		if b == null or not is_instance_valid(b):
			continue
		var uid := int(id) & 0xffffffff
		seen[uid] = true
		_deco(uid, b, mark_of(uid))
	for uid in _decos.keys():
		if not seen.has(uid):
			_deco(int(uid), null, "")

## What a player wears: in an event's match (round 1041) its team's mark, else
## its cape's. The original shows the teams while the own team is set
## (c:0x9db840, c:0x9dae50: its marks 3 and 4); that they look like the red and
## the blue cape's is OURS.
static func mark_of(uid: int) -> String:
	if NetClient.own_team != FlagwarNet.TEAM_NONE:
		match NetClient.team_of(uid):
			0:
				return FreePvpNet.mark_effect(FreePvpNet.CAPE_RED)
			1:
				return FreePvpNet.mark_effect(FreePvpNet.CAPE_BLUE)
		return ""
	return FreePvpNet.mark_effect(NetClient.cape_of(uid))

## Puts `effect` (or nothing, "") on `body` for `uid`, replacing what it wore.
func _deco(uid: int, body: Node3D, effect: String) -> void:
	var had: Dictionary = _decos.get(uid, {})
	if not had.is_empty():
		var same: bool = String(had["effect"]) == effect and had.get("host") == body
		for m in had["models"]:
			if not is_instance_valid(m):
				same = false
		if same:
			return
		for m in had["models"]:
			if is_instance_valid(m):
				(m as AuraModel).release()
		_decos.erase(uid)
		print("FREEPVP decoration off %d (%s)" % [uid, had["effect"]])
	if effect == "" or body == null:
		return
	if BsrEffect.archive == null and world != null and world.has_method("_deco_archive"):
		world.call("_deco_archive")
	var models: Array = []
	for row in FreePvpNet.effect_rows(effect, SkillEffects.rows_named(effect, SkillAudio.ACT_L, true)):
		var m := AuraModel.spawn(String(row["path"]), body, String(row["bone"]), row["offset"])
		if m != null:
			m.name = "FreePvpMark"
			models.append(m)
	_decos[uid] = {"effect": effect, "models": models, "host": body}
	print("FREEPVP decoration on %d: %s (%d model(s))" % [uid, effect, models.size()])

## The AuraModels a uid wears now ([] none; tests and QA, round 900).
func models_of(uid: int) -> Array:
	var out: Array = []
	for m in (_decos.get(uid, {}) as Dictionary).get("models", []):
		if is_instance_valid(m):
			out.append(m)
	return out

## The effect a uid wears now ("" none; tests and QA).
func decoration_of(uid: int) -> String:
	return String((_decos.get(uid, {}) as Dictionary).get("effect", ""))

## The mini info's PK control (UI_PK c:0x7b60a0).
func refresh_pk() -> void:
	var info = world.get("_hud_player_info") if world != null else null
	if info == null:
		return
	var tip := FreePvpNet.pk_tooltip(_text(FreePvpNet.PK_DAY_KEY), _text(FreePvpNet.PK_PENALTY_KEY),
		NetClient.pk_daily, NetClient.pk_total, NetClient.pk_penalty)
	info.set_pk(FreePvpNet.pk_shown(NetClient.pk_daily, NetClient.pk_total, NetClient.pk_penalty), tip)
