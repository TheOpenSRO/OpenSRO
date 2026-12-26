class_name FortItemUse
extends Node

## What a guild uses in its fortress's war (round 1064; docs/protocol/siege.md,
## "Using the made items"). READ c:0x674b90: a repair kit and the shock bomb work
## on the selected target; a flag and a guard's tablet are put down where the
## player clicks, a marker following the mouse until then; a manual shows the
## fortress's places for its structure, and a click on one starts a 5 s bar
## (c:0x629f00) whose end sends the use. Escape and a right press call it off,
## and a blow stops the bar.

enum Kind { NONE, TARGET, POINT, SITE, HERE }

## The server's options (session/fortressitems.go).
const OPTION_POINT := 0xC9
const OPTION_SITE := 0xCA
const OPTION_CHARACTER := 0xCB
const OPTION_THING := 0xCC

## How long building takes (READ c:0x7b1bf0, kind 3).
const BUILD_MS := 5000
const GHOST := Color(0.35, 0.85, 1.0, 0.4)
const CAMP := "STRUCTURE_HEADQUARTERS_01"

var world: Node
var _slot := -1
var _item := 0
var _kind := Kind.NONE
var _fortress := 0
## The building places shown: [{zone, node, box}].
var _sites: Array = []
var _built_at := {}
var _bar: DelayInfoBar
## The chosen item's TypeID4, and the point its question is about (round 1071).
var _type := 0
var _asked := {}
## The repair kit just used: {target, item, until}, then its bar and record
## (round 1171).
var _kit := {}
var _mend_bar: DelayInfoBar
var _mend_token := 0
const KIT_WAIT_MS := 3000

static func kind_of(types: PackedInt32Array) -> Kind:
	if types.size() < 4 or types[0] != 3 or types[1] != 3:
		return Kind.NONE
	match [types[2], types[3]]:
		[1, 10], [6, 2]:
			return Kind.TARGET
		[3, 6], [3, 9], [3, 7]:
			return Kind.POINT
		[3, 8]:
			return Kind.SITE
		[3, 11]:
			return Kind.HERE
	return Kind.NONE

## The bodies after the option byte.
static func point_body(fortress: int, region: int, at: Vector3) -> PackedByteArray:
	var out := PackedByteArray()
	out.resize(18)
	out.encode_u32(0, fortress)
	out.encode_u16(4, region)
	out.encode_float(6, at.x)
	out.encode_float(10, at.y)
	out.encode_float(14, at.z)
	return out

static func site_body(fortress: int, zone: int) -> PackedByteArray:
	var out := PackedByteArray()
	out.resize(8)
	out.encode_u32(0, fortress)
	out.encode_u32(4, zone)
	return out

func setup(w: Node) -> void:
	world = w
	NetClient.fort_item_use = use
	set_process(false)
	var names := Timer.new()
	names.wait_time = 0.5
	names.autostart = true
	names.timeout.connect(_name_guards)
	add_child(names)

## The guild whose a called guard is, over its name (READ c:0x9c70e0: the
## original's record of a guard carries it).
func _name_guards() -> void:
	for id in NetClient.fortress.guards:
		var body := world._monster_bodies.get(int(id)) as Node3D
		var guild := String(NetClient.fortress.guards[id][1])
		if body == null or not is_instance_valid(body) or body.get_meta("guard_guild", "") == guild:
			continue
		var plate := body.get_node_or_null("Label") as Label3D
		if plate == null:
			continue
		body.set_meta("guard_guild", guild)
		world._apply_guild_line(plate, body, {"guild_name": guild}, UserSpawnNet.JOB_STATE_NONE, false, true)

func active() -> bool:
	return _kind == Kind.POINT or _kind == Kind.SITE

## A use of bag slot `slot`; false when it holds no such item.
func use(slot: int) -> bool:
	var panels = world._hud_panels
	if panels == null:
		return false
	var types: PackedInt32Array = panels.bag_item_types(slot)
	if panels.bar_busy() and not used_during_a_bar(types):
		return true
	var kind := kind_of(types)
	if kind == Kind.NONE:
		return false
	if building():
		return true # one thing at a time
	cancel()
	if kind == Kind.HERE:
		return false # as any scroll
	var war := (NetClient.fortress.periods & FortressNet.PERIOD_WAR) != 0
	var guard: bool = panels.bag_item_types(slot)[3] == 7 and panels.bag_item_types(slot)[2] == 3
	if war == guard:
		_say("UIIT_MSG_FORT_SCROLL_FAIL" if guard else "UIIT_STT_FORT_ITEMUSE_ERROR_FORTPERIOD", "It can only be used in a fortress war.")
		return true
	if kind == Kind.TARGET:
		_use_on_target(slot)
		return true
	_fortress = int(NetClient.fortress.grounds.get(TextZoneNameReader.region_id(world._zone_region.x, world._zone_region.y), 0))
	if _fortress == 0:
		_say("UIIT_STT_FORT_ITEMUSE_ERROR_FORTIN", "It can only be used in a fortress.")
		return true
	_slot = slot
	_item = panels._bag_item_id_at_slot(slot)
	_kind = kind
	_type = panels.bag_item_types(slot)[3]
	if kind == Kind.SITE:
		_show_sites()
	print("FortItemUse: bag slot %d, item %d, choosing a %s" % [slot, _item, "place" if kind == Kind.SITE else "point"])
	set_process(true)
	return true

func _use_on_target(slot: int) -> void:
	var monster: int = world._last_attack_target
	if monster > 0 and world._target_window_shows(monster):
		if world._hud_panels.bag_item_types(slot)[2] == 1:
			_kit = {"target": monster, "item": world._hud_panels._bag_item_id_at_slot(slot), "until": Time.get_ticks_msec() + KIT_WAIT_MS}
		NetClient.send_fort_item(slot, OPTION_THING, _u32(monster))
	elif world._selected_character > 0:
		NetClient.send_fort_item(slot, OPTION_CHARACTER, _u32(world._selected_character))
	else:
		_say("UIIT_SKILL_USE_FAIL_NONESELECTETARGET", "Select a target first.")

## Potions and cures work while a bar holds the player (READ c:0x796735:
## TypeID3 1 and 2).
static func used_during_a_bar(types: PackedInt32Array) -> bool:
	return types.size() == 4 and types[0] == 3 and types[1] == 3 and (types[2] == 1 or types[2] == 2)

## The kit's work began: its bar, with the item's name and the record's time
## (READ c:0x87aa49, kind 4), and a cancel that ends it (c:0x81efea).
func buff_started(start: SkillNet.BuffStart) -> void:
	if _kit.is_empty() or start.owner_kind != SkillNet.OWNER_MONSTER or start.owner_id != int(_kit["target"]) or start.duration_ms <= 0:
		return
	var late := Time.get_ticks_msec() > int(_kit["until"])
	var item := int(_kit["item"])
	_kit = {}
	if late:
		return
	var bar: DelayInfoBar = world._hud_panels.open_cast_bar(item, start.duration_ms)
	bar.start(start.duration_ms)
	bar.busy = true
	_mend_bar = bar
	_mend_token = start.token
	HudPanels.on_cast_cancel(bar, func() -> void:
		NetClient.send_buff_cancel(start.skill_id, start.token)
		_mend_over("the bar's button"))
	print("FortItemUse: mending %d for %d ms" % [start.owner_id, start.duration_ms])

## Its record ended: the time is over, or the structure fell.
func buff_ended(ended: SkillNet.BuffEnd) -> void:
	if _mend_token != 0 and ended.tokens.has(_mend_token):
		_mend_over("its record ended")

func _mend_over(why: String) -> void:
	if is_instance_valid(_mend_bar) and world._hud_panels.cast_bar() == _mend_bar:
		world._hud_panels.close_cast_bar()
	_mend_bar = null
	_mend_token = 0
	print("FortItemUse: mending over (%s)" % why)

static func _u32(v: int) -> PackedByteArray:
	var out := PackedByteArray()
	out.resize(4)
	out.encode_u32(0, v)
	return out

## Escape or a right press over the world.
func handle(event: InputEvent, over_window: bool) -> bool:
	if not active() and not building():
		return false
	if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
		cancel("Escape")
		return true
	if active() and event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_RIGHT and not over_window:
		cancel("a right press")
	return false

func cancel(why := "") -> void:
	if why != "" and (active() or building()):
		print("FortItemUse: off (%s)" % why)
	if _kind == Kind.POINT and world._ground_markers != null:
		world._ground_markers.hide_marker("the item's place")
	if not _asked.is_empty():
		_asked = {}
		world._fortress_ui.drop_place_question()
	_drop_sites()
	if building() and world._hud_panels.cast_bar() == _bar:
		world._hud_panels.close_cast_bar()
	_bar = null
	_kind = Kind.NONE
	set_process(false)

func building() -> bool:
	return _bar != null and is_instance_valid(_bar)

## A blow landed on this player.
func hurt() -> void:
	if building():
		cancel("a blow")
		_say("UIIT_STT_FORT_ITEMUSE_INTERRUPT", "Interrupted.")

## The world's left click while the mode is on.
func click(screen: Vector2) -> String:
	if _kind == Kind.POINT:
		var at = world._ground_point_at(screen)
		if at == null:
			return "fortress item: no ground there"
		var spot := _region_point(at)
		if not _asked.is_empty():
			return "fortress item: its question is open"
		if spot.is_empty():
			cancel()
			return "fortress item: no ground there"
		# A flag goes down at once (READ c:0x674b90: only a guard and a tablet
		# have a question).
		if not asks(_type):
			_put_down(spot)
			return "fortress item put down"
		_asked = spot
		if world._ground_markers != null:
			world._ground_markers.place_at(at)
		world._fortress_ui.ask_place(_type == 7, func() -> void: _put_down(_asked), func() -> void: cancel("the question's No"))
		return "fortress item: asked"
	var site := _site_at(screen)
	if site.is_empty():
		return "fortress item: no place there"
	_start_building(int(site["zone"]))
	return "fortress item: building"

## Whether a point item asks before it goes down: a guard (7), a tablet (6).
static func asks(type_id4: int) -> bool:
	return type_id4 == 6 or type_id4 == 7

func _put_down(spot: Dictionary) -> void:
	var slot := _slot
	var fortress := _fortress
	var put := active() and not spot.is_empty()
	cancel()
	if put:
		NetClient.send_fort_item(slot, OPTION_POINT, point_body(fortress, spot["region"], spot["at"]))

func _region_point(at: Vector3) -> Dictionary:
	for x in range(world._zone_region.x - 1, world._zone_region.x + 2):
		for y in range(world._zone_region.y - 1, world._zone_region.y + 2):
			var group := world.get_node_or_null("RealTerrain_%d_%d" % [x, y]) as Node3D
			if group == null:
				continue
			var local := group.to_local(at)
			if local.x >= 0.0 and local.z >= 0.0 and local.x < world.REGION_SPAN and local.z < world.REGION_SPAN:
				return {"region": TextZoneNameReader.region_id(x, y), "at": local}
	return {}

func _process(_delta: float) -> void:
	if world._player_dead:
		cancel("death")
		return
	if _kind == Kind.POINT:
		if world._ground_markers != null and _asked.is_empty():
			var at = world._ground_point_at(world._hover_pos)
			if at != null:
				world._ground_markers.place_at(at)
	elif building():
		if world._hud_panels.cast_bar() != _bar:
			cancel("its bar closed")
		elif _bar.remaining_ms <= 0.0:
			var slot := _slot
			var body := site_body(_fortress, int(_built_at["zone"]))
			cancel()
			NetClient.send_fort_item(slot, OPTION_SITE, body)

func _start_building(zone: int) -> void:
	_drop_sites()
	_kind = Kind.NONE
	_built_at = {"zone": zone}
	_bar = world._hud_panels.open_cast_bar(_item, BUILD_MS)
	if _bar == null:
		return
	_bar.start(BUILD_MS)
	_bar.busy = true
	HudPanels.on_cast_cancel(_bar, func() -> void: cancel("the bar's button"))
	print("FortItemUse: building at %d" % zone)

# --- The building places ---------------------------------------------------------

func _show_sites() -> void:
	var sw: StructureWorld = world._structure_world()
	var camp: bool = String(world._hud_panels.item_code_for_id(_item)).contains("BATTLECAMP")
	for site: Dictionary in sw.build_sites():
		if site["fortress"] != _fortress or site["camp"] != camp or sw.built_at(int(site["zone"])):
			continue
		var group := world.get_node_or_null("RealTerrain_%d_%d" % [site["region"].x, site["region"].y]) as Node3D
		if group == null:
			continue
		var node := Node3D.new()
		node.position = site["at"]
		node.rotation.y = -float(site["yaw"])
		group.add_child(node)
		var body := sw.model_instance(sw.model_of_code(CAMP if camp else String(site["code"])))
		if body != null:
			node.add_child(body)
			var paint := StandardMaterial3D.new()
			paint.albedo_color = GHOST
			paint.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
			paint.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
			for mi in body.find_children("*", "MeshInstance3D", true, false):
				(mi as MeshInstance3D).material_override = paint
		_sites.append({"zone": site["zone"], "node": node, "box": StructureWorld.model_box(node).grow(10.0)})
	print("FortItemUse: %d building place(s) of fortress %d" % [_sites.size(), _fortress])

func _drop_sites() -> void:
	for s in _sites:
		if is_instance_valid(s["node"]):
			(s["node"] as Node).queue_free()
	_sites.clear()

func _site_at(screen: Vector2) -> Dictionary:
	var from: Vector3 = world.camera_3d.project_ray_origin(screen)
	var dir: Vector3 = world.camera_3d.project_ray_normal(screen)
	var best := {}
	var nearest := INF
	for s in _sites:
		if not is_instance_valid(s["node"]):
			continue
		var back: Transform3D = (s["node"] as Node3D).global_transform.affine_inverse()
		var hit = (s["box"] as AABB).intersects_ray(back * from, back.basis * dir)
		if hit != null and (hit as Vector3).distance_to(back * from) < nearest:
			nearest = (hit as Vector3).distance_to(back * from)
			best = s
	return best

func _say(key: String, fallback: String) -> void:
	world._log_system(world._resolve_any_text(key, fallback), HudSystemMessage.TYPE_GAME)
