extends RefCounted
class_name StructureWorld

## The runtime structures in the world (round 869, lane C1): the Dimension
## hole's gate (CITeleportGate) and the trigger doors (CIEventRuntimeObj),
## built from NetClient's structure records (StructureSpawnNet) under their
## region's terrain group, as World3D builds its NPCs. READ addresses are
## sro_client.exe's.
##
## THE GATE (CITeleportGate::vslot_025, c:0x9e9eb0): its model is its
## teleportbuilding row's .bsr (column 52; MEASURED for 19556 INS_QUEST_TELEPORT
## in our archive: Bldg\North Africa\Alexandria\alex_raid_portal.bsr) -- from
## round 871 the original's crystal when the archive has it (CRYSTAL_MODELS) --
## with the model's ambient effects (as the town gates', AmbientParticles); its pick box
## is the row's bounding box, min (-r, -h, -r) max (r, h, r) with r = ref
## +0x118 and h = +0x114 (TB_BC_RADIUS / TB_BC_HEIGHT, as _gate_pick_node);
## and a gate this player may not use builds nothing (gate_visible). The
## talk lines it keeps for its window (+0x2e4 party master, +0x31c level,
## +0x338 grade; GameWorldNet.gate_lines) come from the hole (+0x25c).
##
## THE DOOR (CIEventRuntimeObj::FUN_00535750, c:0x535750): at state 0 the model
## is built from the event zone (+0x280) -> eventzonedata's object codename
## (RefData_eventzonedata::FUN_00750040, +0x50) -> that object's .bsr
## (characterdata, CCharacterData::FUN_00971210 +0x124), placed at the record's
## position and angle (FUN_009c4260(+0x10c)); at state 1 it is removed
## (FUN_009c4160(2)). 0x351E sets the state (c:0x89a7b0 -> FUN_005359c0).
## MEASURED: the 37 POS_STRUCTURE_GOD_* zones (ids 251..) name the
## STRUCTURE_GOD_* objects of characterdata_37000 (togui_door01/02.bsr,
## flame_lroom_door.bsr, flame_event_block/break.bsr, wreck_event_door/
## block.bsr).

const EVENTZONE_TABLE := "server_dep\\silkroad\\textdata\\eventzonedata.txt"
const GROUP_CONFIG_TABLE := "server_dep\\silkroad\\textdata\\groupworld_config_forclient.txt"
## A gate holder's meta: its uid (it is talked to like a server NPC).
const META_STRUCTURE := "structure_uid"
const META_GATE := "structure_gate"

## World3D (untyped: World3D's own class would make a cycle).
var w: Node
## uid -> StructureSpawnNet.Record, every structure in view.
var records: Dictionary = {}
## uid -> the holder built for it (a gate drawn, a door at state 0).
var holders: Dictionary = {}
## teleportbuilding rows by RefObjID: {"code", "name_strid", "model", "r",
## "h", "kind"}, read once.
var _buildings: Dictionary = {}
var _buildings_read := false
## eventzonedata: zone id -> object codename.
var _zones: Dictionary = {}
## eventzonedata: zone id -> its name in lower case, as the meshes have it.
var _zone_names: Dictionary = {}
var _zones_read := false
## characterdata codename -> RefObjID (from World3D's _npc_codes).
var _ids_by_code: Dictionary = {}
var _group_config: Dictionary = {}
var _group_config_read := false

func _init(world: Node) -> void:
	w = world

# --- Tables --------------------------------------------------------------------

func _read_media(path: String) -> PackedByteArray:
	var archive: Pk2Reader = w._open_media_pk2_if_set()
	if archive == null:
		return PackedByteArray()
	var e := ObjectLoader.find_file(archive, path)
	return archive.read_file(e) if e != null else PackedByteArray()

## RefObjID -> kind for every teleportbuilding row of TypeID 4/1 or 4/2 (the
## spawn reader's class test).
func structure_kinds() -> Dictionary:
	_read_buildings()
	var out := {}
	for id in _buildings:
		var k := int(_buildings[id]["kind"])
		if k != StructureSpawnNet.KIND_NONE:
			out[id] = k
	# Round 1058: the fortresses' structures.
	w._load_npc_tables()
	for id in w._npc_codes:
		var siege := SiegeStructNet.kind_of_code(String(w._npc_codes[id]))
		if siege != 0:
			out[int(id)] = StructureSpawnNet.KIND_SIEGE + siege
	return out

func _read_buildings() -> void:
	if _buildings_read:
		return
	_buildings_read = true
	var bytes := _read_media(TeleportReader.BUILDING_TABLE)
	for line in TextDecode.utf16(bytes).split("\n"):
		var cols := line.strip_edges(false, true).split("\t")
		if cols.size() <= 52 or not cols[1].strip_edges().is_valid_int():
			continue
		var t1 := int(cols[9].strip_edges()) if cols[9].strip_edges().is_valid_int() else 0
		var t2 := int(cols[10].strip_edges()) if cols[10].strip_edges().is_valid_int() else 0
		var model := cols[52].strip_edges()
		_buildings[int(cols[1].strip_edges())] = {"code": cols[2].strip_edges(), "name_strid": cols[5].strip_edges(),
			"model": "" if model == "xxx" else model, "kind": StructureSpawnNet.kind_of_type(t1, t2),
			"h": float(cols[TeleportReader.TB_BC_HEIGHT].strip_edges()), "r": float(cols[TeleportReader.TB_BC_RADIUS].strip_edges())}
	print("StructureWorld: %d teleportbuilding row(s), %d structure class(es)" % [_buildings.size(), structure_kinds_count()])

func structure_kinds_count() -> int:
	var n := 0
	for id in _buildings:
		if int(_buildings[id]["kind"]) != StructureSpawnNet.KIND_NONE:
			n += 1
	return n

func building(ref_id: int) -> Dictionary:
	_read_buildings()
	return _buildings.get(ref_id, {})

## eventzonedata.txt: column 1 the id, column 3 the kind (OBJECT), column 9
## the object's codename (MEASURED rows: "1 251 POS_STRUCTURE_GOD_BIG_GATE_
## FLAME_1 OBJECT 4 2 0 0 0 STRUCTURE_GOD_BIG_GATE_FLAME_1 ...").
func zone_object(zone_id: int) -> String:
	if not _zones_read:
		_zones_read = true
		for line in TextDecode.utf16(_read_media(EVENTZONE_TABLE)).split("\n"):
			var cols := line.strip_edges(false, true).split("\t")
			if cols.size() > 9 and cols[1].strip_edges().is_valid_int():
				_zone_names[int(cols[1].strip_edges())] = cols[2].strip_edges().to_lower()
			if cols.size() > 9 and cols[1].strip_edges().is_valid_int() and cols[3].strip_edges() == "OBJECT":
				_zones[int(cols[1].strip_edges())] = cols[9].strip_edges()
	return String(_zones.get(zone_id, ""))

## The .bsr of characterdata row `code` ("" when the table lacks it).
func model_of_code(code: String) -> String:
	if _ids_by_code.is_empty():
		var codes: Dictionary = w._npc_codes
		for id in codes:
			_ids_by_code[String(codes[id]).to_upper()] = id
	var id = _ids_by_code.get(code.to_upper())
	if id == null:
		return ""
	return String((w._npc_models as Dictionary).get(id, ""))

## groupworld_config_forclient.txt (GameWorldNet.parse_group_config).
func group_config(group: int) -> Dictionary:
	if not _group_config_read:
		_group_config_read = true
		_group_config = GameWorldNet.parse_group_config(_read_media(GROUP_CONFIG_TABLE))
	return _group_config.get(group, {})

## A record's class in the log's words.
static func _kind_word(kind: int) -> String:
	if kind >= StructureSpawnNet.KIND_SIEGE:
		return "fortress structure"
	return "gate" if kind == StructureSpawnNet.KIND_GATE else "door"

# --- Records -----------------------------------------------------------------

func on_spawned(rec: StructureSpawnNet.Record) -> void:
	if rec == null:
		return
	remove_holder(rec.uid)
	records[rec.uid] = rec
	print("StructureWorld: %s uid=%d ref=%d region %d/%d at %.1f,%.1f,%.1f angle %d state %d access %d owner '%s'/%d hole %d zone %d" % [
		_kind_word(rec.kind), rec.uid, rec.ref_id, rec.region_x, rec.region_y,
		rec.local_position.x, rec.local_position.y, rec.local_position.z, rec.angle, rec.state, rec.access, rec.owner_name,
		rec.owner_id, rec.hole_ref, rec.zone_id])
	place(rec)

func on_despawned(uid: int) -> void:
	remove_holder(uid)
	w.siege_target_gone(uid)
	if records.erase(uid):
		print("StructureWorld: uid=%d despawned" % uid)

## 0x351E (c:0x89a7b0 -> 0x5359c0): the state set and the model redrawn.
func on_event_state(uid: int, state: int) -> void:
	var rec: StructureSpawnNet.Record = records.get(uid)
	if rec == null:
		print("StructureWorld: 0x351E for uid=%d, not in view" % uid)
		return
	rec.state = state
	print("StructureWorld: 0x351E uid=%d state %d" % [uid, state])
	# READ CIEventRuntimeObj::FUN_00535750: 0 builds the model, 1 removes it
	# (FUN_009c4160(2)), any other value leaves the object as it is.
	if state == StructureSpawnNet.STATE_DRAWN:
		if not _standing(uid):
			place(rec)
	elif state == StructureSpawnNet.STATE_REMOVED:
		remove_holder(uid)

## 0x385F's news of a fortress structure (round 1058): its state, and the model
## of it.
func on_siege_state(uid: int, state: int) -> void:
	var rec: StructureSpawnNet.Record = records.get(uid)
	if rec == null or rec.siege == null or rec.siege.state == state:
		return
	var worked: bool = (rec.siege.state ^ state) == SiegeStructNet.STATE_OPEN
	rec.siege.state = state
	print("StructureWorld: fortress structure uid=%d state %d" % [uid, state])
	if rec.siege.broken():
		rec.siege.hp = 0
	if _standing(uid) and not (worked and _work_gate(uid, state & SiegeStructNet.STATE_OPEN != 0)):
		remove_holder(uid)
		place(rec)

## Every record of region (rx, ry), once its group stands (World3D calls it
## where it places the region's NPCs).
func place_region(rx: int, ry: int) -> void:
	for uid in records:
		var rec: StructureSpawnNet.Record = records[uid]
		if rec.region_x == rx and rec.region_y == ry and not _standing(uid):
			place(rec)

func clear() -> void:
	for uid in holders.keys():
		remove_holder(uid)
	records.clear()

func remove_holder(uid: int) -> void:
	var h = holders.get(uid)
	holders.erase(uid)
	if h != null and is_instance_valid(h):
		(h as Node).queue_free()

## Round 870: a holder under a node queued for deletion -- the old terrain
## group a zone change frees; queue_free marks only the node it is called on
## -- is gone too, as World3D.npc_holder_standing reads it for the NPCs. Before,
## a gate standing in town vanished at any zone change within the frame (a
## GM's /tp, a return to the same town): its record was kept but never placed
## again, so it was neither drawn nor clickable.
func _standing(uid: int) -> bool:
	return holders.has(uid) and w.npc_holder_standing(holders[uid])

## Whether this player may see gate `rec` (StructureSpawnNet.gate_visible).
func gate_visible(rec: StructureSpawnNet.Record) -> bool:
	var party: PartyState = NetClient.party
	return StructureSpawnNet.gate_visible(rec, NetClient.current_character_name, party.party_id if party.in_party else 0)

## Builds rec's holder under its region's group; null when nothing is drawn.
func place(rec: StructureSpawnNet.Record) -> Node3D:
	var group := w.get_node_or_null("RealTerrain_%d_%d" % [rec.region_x, rec.region_y]) as Node3D
	if group == null:
		return null
	var model := ""
	var name_text := ""
	var b := building(rec.ref_id)
	if rec.kind == StructureSpawnNet.KIND_GATE:
		if not gate_visible(rec):
			print("StructureWorld: gate uid=%d not built: access %d is not this player's (READ c:0x9e9eb0)" % [rec.uid, rec.access])
			return null
		model = gate_model(String(b.get("code", "")), String(b.get("model", "")))
		var names: UiTextTable = w._object_names()
		var strid := String(b.get("name_strid", ""))
		name_text = names.get_text(strid).strip_edges() if names != null and strid != "" else ""
		if name_text == strid:
			name_text = ""
	elif rec.kind == StructureSpawnNet.KIND_EVENT:
		if rec.state != StructureSpawnNet.STATE_DRAWN:
			return null
		var code := zone_object(rec.zone_id)
		model = model_of_code(code) if code != "" else ""
		if model == "":
			print("StructureWorld: door uid=%d zone %d ('%s') has no model -- nothing drawn" % [rec.uid, rec.zone_id, code])
			return null
	elif rec.kind >= StructureSpawnNet.KIND_SIEGE:
		model = String((w._npc_models as Dictionary).get(rec.ref_id, ""))
		if rec.siege != null:
			model = _worn_model(rec, model)
	var holder := Node3D.new()
	holder.name = "Structure_%d_%d" % [rec.ref_id, rec.uid]
	var local := rec.local_position
	var height := local.y
	var pair: Array = w._grid.nav_graph_for_region(rec.region_x, rec.region_y)
	# A fortress's structure stands at the record's own height: the floor nearest
	# to a gate is its gatehouse's roof.
	if not pair.is_empty() and rec.kind < StructureSpawnNet.KIND_SIEGE:
		height = (pair[0] as NavGraph).landing_height_at(local.x, local.z, local.y)
	holder.position = Vector3(local.x, height, local.z)
	# The angle as every CIGIDObject's (FUN_009c3a70 -> FUN_009c40b0, the
	# holder set by FUN_009c4260), the NPCs' formula.
	holder.rotation.y = NpcSpawnNet.holder_yaw(NpcSpawnNet.heading_of(rec.angle))
	holder.set_meta(META_STRUCTURE, rec.uid)
	# A skinned model (MEASURED: our archive's alex_raid_portal.bsr has a .bsk
	# and a .ban) is assembled as the NPCs' bodies are (SkinnedBsrAssembler,
	# its idle playing); a static one -- the crystal, round 871 -- through the
	# scenery templates below, with its ambient effects.
	var model_path := model
	var skinned := _skinned_body(model) if model != "" else null
	if skinned != null:
		skinned.name = "Model"
		if rec.siege != null and rec.siege.state & SiegeStructNet.STATE_OPEN != 0:
			_stand_open(skinned)
		holder.add_child(skinned)
		model = ""
	if model != "":
		if w._object_templates == null:
			w._object_templates = ObjectTemplateCache.new(w._load_object_template)
		# The tables name models below res\ (as the ground items' and the
		# stall booths' .bsr: "res\\" + path).
		var full := model if model.to_lower().begins_with("res\\") else "res\\" + model
		var body: Node3D = (w._object_templates as ObjectTemplateCache).instance(full, "structure")
		if body != null:
			body.name = "Model"
			holder.add_child(body)
		else:
			print("StructureWorld: uid=%d model %s did not build" % [rec.uid, model])
	if rec.kind == StructureSpawnNet.KIND_GATE:
		holder.set_meta(META_GATE, true)
		holder.set_meta("npc_uid", rec.uid)
		holder.set_meta("npc_name", name_text)
		holder.set_meta("npc_code", String(b.get("code", "")))
		holder.set_meta("npc_id", rec.ref_id)
		var r := float(b.get("r", 0.0))
		var h := float(b.get("h", 0.0))
		if r > 0.0 and h > 0.0:
			var pick := StaticBody3D.new()
			pick.name = "PickBox"
			pick.collision_layer = w.GATE_PICK_COLLISION_LAYER
			pick.collision_mask = 0
			var shape := CollisionShape3D.new()
			var box := BoxShape3D.new()
			box.size = Vector3(r * 2.0, h * 2.0, r * 2.0)
			shape.shape = box
			pick.add_child(shape)
			holder.add_child(pick)
	group.add_child(holder)
	if skinned != null:
		w._light_character(holder)
		if skinned.has_meta(META_IDLE) and skinned.get_meta(META_IDLE) != null:
			w._animate_skeleton(skinned, skinned.get_meta(META_IDLE))
	holders[rec.uid] = holder
	if rec.kind == StructureSpawnNet.KIND_EVENT and model_path != "":
		_set_door_footprint(holder, model_path, rec.angle)
	if rec.siege != null:
		if rec.kind == StructureSpawnNet.KIND_SIEGE + KIND_FORT_GATE:
			holder.set_meta(META_GATE_LINE, gate_line(holder.position, rec.angle))
		elif rec.kind == StructureSpawnNet.KIND_SIEGE + SiegeStructNet.BARRICADE:
			holder.set_meta(META_GATE_LINE, barricade_line(holder.position, rec.angle, String((w._npc_codes as Dictionary).get(rec.ref_id, ""))))
		var ground := ground_at(holder.position, rec.angle, rec.kind - StructureSpawnNet.KIND_SIEGE, String((w._npc_codes as Dictionary).get(rec.ref_id, "")))
		if not ground.is_empty():
			holder.set_meta(META_GROUND, ground)
		_make_target(rec, holder)
		_name_guild(rec, holder)
	_attach_effects(holder)
	if rec.siege != null:
		_wear(rec, holder, true)
	print("StructureWorld: %s uid=%d built '%s' (%s, %s) in %d/%d at %.1f,%.1f,%.1f" % [
		_kind_word(rec.kind), rec.uid, name_text, model_path,
		"skinned" if skinned != null else "static", rec.region_x, rec.region_y,
		holder.position.x, holder.position.y, holder.position.z])
	return holder

# --- A fortress's structures (round 1058) ---------------------------------------

## atstructeffect.txt, codename -> StructureWear.Look, read once.
var _looks: Dictionary = {}
var _looks_read := false

func look_of(rec: StructureSpawnNet.Record) -> StructureWear.Look:
	if not _looks_read:
		_looks_read = true
		_looks = StructureWear.parse(TextDecode.utf16(_read_media(StructureWear.TABLE)))
	return _looks.get(String((w._npc_codes as Dictionary).get(rec.ref_id, "")))

func _stage(rec: StructureSpawnNet.Record) -> Vector2i:
	return StructureWear.stage(rec.siege.hp, int(siege_row(rec.ref_id)[1]), rec.siege.broken())

## The table's model of rec's state; `row_model`, its characterdata row's, when
## the table or the archive has none.
func _worn_model(rec: StructureSpawnNet.Record, row_model: String) -> String:
	var look := look_of(rec)
	var path := String(look.models.get(_stage(rec).x, "")) if look != null else ""
	var archive: Pk2Reader = w._open_pk2_if_set()
	if path == "" or archive == null or ObjectLoader.find_file(archive, "res\\" + path) == null:
		return row_model
	return path

## A structure's health as a blow leaves it (round 1075). The look follows at the
## frame's end: a new model is a new body, and the blow is still being told.
func on_hp(uid: int, hp: int) -> void:
	var rec: StructureSpawnNet.Record = records.get(uid)
	if rec == null or rec.siege == null or rec.siege.hp == hp:
		return
	rec.siege.hp = hp
	_wear_down.call_deferred(uid)

func _wear_down(uid: int) -> void:
	var rec: StructureSpawnNet.Record = records.get(uid)
	if rec == null or rec.siege == null or not _standing(uid):
		return
	if _stage(rec).x != rec.siege.worn.x and look_of(rec) != null:
		remove_holder(uid)
		place(rec)
	else:
		_wear(rec, holders[uid], false)

const META_FIRES := "structure_fires"

## Brings a structure's fires, sound and shake to its health (READ c:0x531a10,
## 0x531b10); `fresh` for a new body, which has no fires yet.
func _wear(rec: StructureSpawnNet.Record, holder: Node3D, fresh: bool) -> void:
	var look := look_of(rec)
	if look == null:
		return
	var was := rec.siege.worn
	var now := _stage(rec)
	rec.siege.worn = now
	if was.x >= 0 and was.x < now.x and look.sounds.has(now.x):
		var sound: Array = look.sounds[now.x]
		var code := String((w._npc_codes as Dictionary).get(rec.ref_id, ""))
		SoundTable.play_key(SoundTable.make_key(SoundTable.sound_object(code), String(sound[0])), null, holder)
		if sound[1]:
			w.structure_shake()
	if now.y == was.y and not fresh:
		return
	for fx in holder.get_meta(META_FIRES, []):
		if is_instance_valid(fx):
			(fx as Node).queue_free()
	holder.remove_meta(META_FIRES)
	var particles: Pk2Reader = w._open_particles_pk2_if_set()
	if particles == null:
		return
	var made: Array = []
	for f: StructureWear.Fire in StructureWear.fires_at(look, was, now):
		var fx := EfpEffect.create(f.efp, particles)
		if fx == null:
			continue
		fx.loop = f.loop
		fx.auto_free = not f.loop
		fx.use_display_blend()
		SkillEffects.attach(fx, holder, "none", f.offset)
		made.append(fx)
	if not made.is_empty():
		holder.set_meta(META_FIRES, made)
	print("StructureWorld: uid=%d worn %s -> %s, %d effect(s)" % [rec.uid, was, now, made.size()])

## Round 1058: where a fortress's shut gate stops a walker, the server's line
## (OURS, session/fortressgates.go).
const KIND_FORT_GATE := 3
const GATE_HALF_WIDTH := 80.0
## A walker on the gatehouse's roof or the wall is not stopped.
const GATE_HEIGHT := 100.0
const META_GATE_LINE := "gate_line"
## The fortress a gate's codename belongs to.
const FORTRESS_OF_CODE := {"_JA_": 1, "_HT_": 3, "_BJ_": 6}

static func gate_line(at: Vector3, angle: int) -> PackedVector2Array:
	var yaw := DoorBlock.door_yaw(angle)
	var arm := Vector2(cos(yaw), sin(yaw)) * GATE_HALF_WIDTH
	return PackedVector2Array([Vector2(at.x, at.z) - arm, Vector2(at.x, at.z) + arm])

static func fortress_of_code(code: String) -> int:
	for part in FORTRESS_OF_CODE:
		if code.contains(part):
			return int(FORTRESS_OF_CODE[part])
	return 0

## Whether a structure is a ruin.
func is_broken(uid: int) -> bool:
	var rec: StructureSpawnNet.Record = records.get(uid)
	return rec != null and rec.siege != null and rec.siege.broken()

## Whether a gate stops a walker: a whole and shut one does everybody, in war and
## in peace (round 1070, session/fortressgates.go).
static func gate_shut(state: int) -> bool:
	return state == 0

## A gate model's clips (READ c:0x531d60): shut, standing open, opening, shutting.
const CLIP_SHUT := 0
const CLIP_OPEN := 0x3d
const CLIP_OPENING := 0x7a
const CLIP_SHUTTING := 0x51

func _structure_clip(model_body: Node, type: int) -> BanReader.ParsedAnimation:
	if not model_body.has_meta(META_MODEL):
		return null
	return SkinnedBsrAssembler.animation_for(w._open_pk2_if_set(), _skinned_templates.get(model_body.get_meta(META_MODEL)), type)

## A gate's model as it stands: its open clip in place of the first one.
func _stand_open(skinned: Skeleton3D) -> void:
	var clip := _structure_clip(skinned, CLIP_OPEN)
	if clip != null:
		Skeleton3DBuilder.apply_ban_pose(skinned, clip, 0)
		skinned.set_meta(META_IDLE, clip)

## Plays a gate's opening or shutting; false when its model has no such clip.
func _work_gate(uid: int, open: bool) -> bool:
	var holder = holders.get(uid)
	if holder == null or not is_instance_valid(holder):
		return false
	var body := (holder as Node).get_node_or_null("Model") as Skeleton3D
	var clip := _structure_clip(body, CLIP_OPENING if open else CLIP_SHUTTING) if body != null else null
	if clip == null or float(w._play_once(body, clip, true)) <= 0.0:
		return false
	var clicked := (holder as Node).get_node_or_null("ClickBody") as StaticBody3D
	if clicked != null:
		_fit_click(clicked, model_box(holder), open)
	return true

## Round 1064: half a barricade's width by its codename's number (MEASURED, the
## models); it stops everybody (session/fortressitems.go has the same).
const BARRICADE_HALF_WIDTHS := {1: 50.0, 2: 101.0, 3: 151.0, 4: 201.0, 5: 250.0, 6: 77.5, 7: 117.5, 8: 67.0, 9: 130.5}

static func barricade_line(at: Vector3, angle: int, code: String) -> PackedVector2Array:
	var yaw := DoorBlock.door_yaw(angle)
	var arm := Vector2(cos(yaw), sin(yaw)) * float(BARRICADE_HALF_WIDTHS.get(int(code.right(2)), 50.0))
	return PackedVector2Array([Vector2(at.x, at.z) - arm, Vector2(at.x, at.z) + arm])

## Round 1070: the ground a structure covers from its foot, x0, z0, x1, z1 along
## its own axes (MEASURED, the models; session/fortressgates.go has the same).
## Hearts, guard towers, defensive positions and headquarters stop who walks in,
## in war and in peace (READ c:0x9e01c0: type 1 of their event zones).
const META_GROUND := "structure_ground"
const GROUND := {1: Vector4(-71.5, -70.3, 62.7, 44.8), 2: Vector4(-66.6, -67.2, 66.9, 67.2), 3: Vector4(-46.5, -8.3, 46.5, 8.3),
	4: Vector4(-53.8, -53.6, 53.8, 53.4), 5: Vector4(-111.0, -102.3, 96.8, 97.4)}

static func ground_of(kind: int, code: String) -> Vector4:
	if kind == SiegeStructNet.BARRICADE:
		var half := float(BARRICADE_HALF_WIDTHS.get(int(code.right(2)), 50.0))
		return Vector4(-half, -9.4, half, 9.4)
	if kind == 1 and code.contains("_HT_"):
		return Vector4(-39.1, -34.3, 38.8, 34.0)
	if kind == 1 and code.contains("_BJ_"):
		return Vector4(-50.0, -49.0, 52.2, 52.0)
	if kind == 4 and code.contains("_SMALL_"):
		return Vector4(-32.0, -32.0, 32.0, 32.0)
	return GROUND.get(kind, Vector4.ZERO)

## Its four corners about a holder at `at`, empty for a structure without one.
static func ground_at(at: Vector3, angle: int, kind: int, code: String) -> PackedVector2Array:
	var g := ground_of(kind, code)
	if g == Vector4.ZERO:
		return PackedVector2Array()
	var x := Vector2.from_angle(DoorBlock.door_yaw(angle))
	var z := Vector2(-x.y, x.x)
	var foot := Vector2(at.x, at.z)
	return PackedVector2Array([foot + x * g.x + z * g.y, foot + x * g.z + z * g.y, foot + x * g.z + z * g.w, foot + x * g.x + z * g.w])

## The nearest point of a ground's outline, `from` itself inside it.
static func nearest_on(ground: PackedVector2Array, from: Vector2) -> Vector2:
	if Geometry2D.is_point_in_polygon(from, ground):
		return from
	var best := Vector2.INF
	for i in ground.size():
		var p := Geometry2D.get_closest_point_to_segment(from, ground[i], ground[(i + 1) % ground.size()])
		if best == Vector2.INF or from.distance_squared_to(p) < from.distance_squared_to(best):
			best = p
	return best

## Where structure uid is struck from `from` (world plan), INF for its middle.
func struck_at(uid: int, from: Vector2) -> Vector2:
	var h = holders.get(uid)
	if h == null or not is_instance_valid(h) or not (h as Node).has_meta(META_GROUND):
		return Vector2.INF
	var group := (h as Node3D).get_parent() as Node3D
	if group == null:
		return Vector2.INF
	var here := group.to_local(Vector3(from.x, 0.0, from.y))
	var p := nearest_on((h as Node).get_meta(META_GROUND), Vector2(here.x, here.z))
	var out := group.to_global(Vector3(p.x, 0.0, p.y))
	return Vector2(out.x, out.z)

## The places a manual builds at: [{fortress, camp, zone, code, region, at, yaw}].
const FORTRESS_OF_ZONE := {"JA": 1, "HT": 3, "CT": 4, "BJ": 6}
var _build_sites: Array = []

static func build_site_of(line: String) -> Dictionary:
	var c := line.strip_edges().split("\t")
	if c.size() < 10 or c[0] != "1" or not (c[3] in ["BARRICADE", "HEADQUARTERS"]) or not c[2].begins_with("STRUCTURE_POS_"):
		return {}
	return {"zone": int(c[1]), "name": c[2], "fortress": int(FORTRESS_OF_ZONE.get(c[2].substr(14, 2), 0)),
		"camp": c[3] == "HEADQUARTERS", "code": c[9]}

func build_sites() -> Array:
	if not _build_sites.is_empty():
		return _build_sites
	var by_name := {}
	for line in TextDecode.utf16(_read_media(EVENTZONE_TABLE)).split("\n"):
		var site := build_site_of(line)
		if not site.is_empty():
			by_name[site["name"]] = site
	var data: Pk2Reader = w._open_pk2_if_set()
	var e := ObjectLoader.find_file(data, "navmesh\\objectstring.ifo") if data != null else null
	if e == null:
		return []
	for entry: ObjectStringReader.Entry in ObjectStringReader.parse(data.read_file(e)):
		if by_name.has(entry.name) and not entry.is_dungeon():
			var site: Dictionary = by_name[entry.name]
			site["region"] = entry.region_xy()
			site["at"] = entry.position
			site["yaw"] = entry.yaw
			_build_sites.append(site)
	return _build_sites

## Whether something is built at a place.
func built_at(zone: int) -> bool:
	for uid in records:
		var rec: StructureSpawnNet.Record = records[uid]
		if rec.siege != null and rec.zone_id == zone and (rec.kind != StructureSpawnNet.KIND_SIEGE + SiegeStructNet.HEADQUARTERS or rec.siege.guild_id != 0):
			return true
	return false

## A still copy of a model below res\, null without one.
func model_instance(model: String) -> Node3D:
	if model == "":
		return null
	if w._object_templates == null:
		w._object_templates = ObjectTemplateCache.new(w._load_object_template)
	return (w._object_templates as ObjectTemplateCache).instance("res\\" + model, "structure")

## Sets what stops a walker at `from`: the line of a gate or a barricade, or a
## structure's outline for who is not on it already.
func _zone_name(rec: StructureSpawnNet.Record) -> String:
	var id := rec.siege.struct_id if rec.siege != null else rec.zone_id
	zone_object(id)
	return String(_zone_names.get(id, ""))

## Whether the event zone of that name lets nobody through (NavWalk.gates; READ
## c:0x9e01c0): a closed door either way; who comes in, a gate that is shut, a
## barricade, and in war and in peace a heart, a tower, a defensive position and
## a headquarters.
func shuts(event: String, inward := true) -> bool:
	for uid in records:
		var rec: StructureSpawnNet.Record = records[uid]
		if rec.siege == null and rec.kind != StructureSpawnNet.KIND_EVENT or _zone_name(rec) != event:
			continue
		if rec.siege == null:
			if rec.state == StructureSpawnNet.STATE_DRAWN:
				return true
			continue
		if not inward:
			continue
		var kind := rec.kind - StructureSpawnNet.KIND_SIEGE
		if gate_shut(rec.siege.state) if kind == KIND_FORT_GATE else kind == SiegeStructNet.BARRICADE or GROUND.has(kind):
			return true
	return false

## The lines a shut gate, a door and a structure stop the walk at where the
## meshes' own cells are not known (NavGraph.knows_zones).
func _shut_gates(from: Vector3) -> void:
	for uid in holders:
		var h = holders[uid]
		if h == null or not is_instance_valid(h) or not ((h as Node).has_meta(META_GATE_LINE) or (h as Node).has_meta(META_GROUND)):
			continue
		var rec: StructureSpawnNet.Record = records.get(uid)
		if rec == null or rec.siege == null:
			continue
		var node := h as Node3D
		var foot: float = node.global_position.y if node.is_inside_tree() else node.position.y
		var segments := PackedVector2Array()
		if absf(from.y - foot) > GATE_HEIGHT:
			pass
		elif node.has_meta(META_GATE_LINE):
			if rec.kind == StructureSpawnNet.KIND_SIEGE + SiegeStructNet.BARRICADE or gate_shut(rec.siege.state):
				segments = node.get_meta(META_GATE_LINE)
		else:
			segments = outline_against(node.get_meta(META_GROUND), node.get_parent() as Node3D, from)
		if not segments.is_empty():
			node.set_meta(DoorBlock.META_SEGMENTS, segments)
		elif node.has_meta(DoorBlock.META_SEGMENTS):
			node.remove_meta(DoorBlock.META_SEGMENTS)

## A ground's four edges as pairs of points, none for who stands on it.
static func outline_against(ground: PackedVector2Array, group: Node3D, from: Vector3) -> PackedVector2Array:
	var out := PackedVector2Array()
	if group == null:
		return out
	var here: Vector3 = (group.global_transform if group.is_inside_tree() else group.transform).affine_inverse() * from
	if Geometry2D.is_point_in_polygon(Vector2(here.x, here.z), ground):
		return out
	for i in ground.size():
		out.append(ground[i])
		out.append(ground[(i + 1) % ground.size()])
	return out

const CHARACTERDATA := "server_dep\\silkroad\\textdata\\"
const COL_NAME := 5
const COL_LEVEL := 57
const COL_MAX_HP := 59
## The structures' rows of the characterdata parts read so far: RefObjID ->
## [level, max health, name]; and the parts' last ids, in order.
var _siege_rows: Dictionary = {}
var _siege_details: Dictionary = {}
var _siege_upgrades: Dictionary = {}
var _siege_places: Dictionary = {}
var _parts: Array = []
var _parts_read: Dictionary = {}

## [level, max health, name's text id] of a structure's row, [0, 0, ""] without one. READ
## c:0x534220: the client takes the most health from the row, not the message.
## A part's number is the highest id in it, so one small file is read.
func siege_row(ref_id: int) -> Array:
	if _parts.is_empty():
		for line in TextDecode.utf16(_read_media(CHARACTERDATA + "characterdata.txt")).split("\n"):
			var n := line.strip_edges().get_basename().get_slice("_", 1)
			if n.is_valid_int():
				_parts.append([int(n), line.strip_edges()])
		_parts.sort()
	for part in _parts:
		if part[0] < ref_id:
			continue
		if not _parts_read.has(part[1]):
			_parts_read[part[1]] = true
			var text := TextDecode.utf16(_read_media(CHARACTERDATA + part[1]))
			_siege_rows.merge(siege_rows_of(text))
			_siege_details.merge(siege_details_of(text))
		break
	return _siege_rows.get(ref_id, [0, 0, ""])

## What the battle aide's map shows of a structure's row, {} without one.
func siege_details(ref_id: int) -> Dictionary:
	siege_row(ref_id)
	return _siege_details.get(ref_id, {})

## READ c:0x895bb0 (kind 0x0f), c:0x75c530: its icon, defence, repair price for
## all its health, and the upgrade's price in gold and guild points.
static func siege_details_of(text: String) -> Dictionary:
	var out := {}
	for line in text.split("\n"):
		if not line.contains("\tSTRUCTURE_"):
			continue
		var cols := line.split("\t")
		if cols.size() > 95 and cols[1].is_valid_int() and SiegeStructNet.kind_of_code(cols[2]) != 0:
			out[int(cols[1])] = {"code": cols[2], "name": cols[COL_NAME], "level": int(cols[COL_LEVEL]), "max_hp": int(cols[COL_MAX_HP]),
				"repair": int(cols[27]), "icon": cols[54], "defence": int(cols[71]), "gold": int(cols[94]), "gp": int(cols[95]), "req": int(cols[33])}
	return out

## The guild master's level the named structure asks for (0 unknown); its row
## lies in the same part as the one it is made from.
func siege_level(code: String) -> int:
	for row: Dictionary in _siege_details.values():
		if row["code"] == code:
			return int(row["req"])
	return 0

## A structure's code -> what it can be upgraded to, siegestructupgradedata.txt:
## a guard tower's are its classes.
func siege_upgrades() -> Dictionary:
	if _siege_upgrades.is_empty():
		for line in TextDecode.utf16(_read_media(CHARACTERDATA + "siegestructupgradedata.txt")).split("\n"):
			var cols := line.strip_edges().split("\t")
			if cols.size() > 6 and cols[0] == "1":
				_siege_upgrades[cols[1]] = Array(cols.slice(3, 7)).filter(func(c: String) -> bool: return c != "xxx" and c != "")
	return _siege_upgrades

## What a fortress's blacksmith and trainer make, siegefortressitemforge.txt:
## [{id, gold, gp, minutes}], a piece's.
func forge_items(fortress: int) -> Array:
	var out := []
	for line in TextDecode.utf16(_read_media(CHARACTERDATA + "siegefortressitemforge.txt")).split("\n"):
		var c := line.strip_edges().split("\t")
		if c.size() > 5 and c[0] == "1" and int(c[1]) == fortress:
			out.append({"id": int(c[2]), "gold": int(c[3]), "gp": int(c[4]), "minutes": int(c[5])})
	return out

## The battle ranks, lowest first, siegefortressbattlerank.txt: [{kills, icon}].
var _battle_ranks: Array = []

func battle_ranks() -> Array:
	if _battle_ranks.is_empty():
		for line in TextDecode.utf16(_read_media(CHARACTERDATA + "siegefortressbattlerank.txt")).split("\n"):
			var c := line.strip_edges().split("\t")
			if c.size() > 5 and c[0] == "1":
				_battle_ranks.append({"kills": int(c[3]), "icon": "icon\\" + c[5]})
	return _battle_ranks

## A fortress's blessings, refsiegeblessbuff.txt: [{id, skill, gold, gp}].
func fortress_blessings(fortress: int) -> Array:
	return _fortress_rows("refsiegeblessbuff.txt", 2, fortress).map(func(c: PackedStringArray) -> Dictionary:
		return {"id": int(c[1]), "skill": int(c[3]), "gold": int(c[4]), "gp": int(c[5])})

## A fortress's cave, refsiegedungeon.txt with its world's most people: {per_day,
## most, gold, gp}, empty for none.
func fortress_cave(fortress: int) -> Dictionary:
	for c: PackedStringArray in _fortress_rows("refsiegedungeon.txt", 1, fortress):
		var worlds := _fortress_rows("gameworlddata.txt", 0, int(c[2]), "")
		return {"per_day": int(c[3]), "most": int(worlds[0][4]) if not worlds.is_empty() else 0, "gold": int(c[4]), "gp": int(c[5])}
	return {}

## The rows of a table in service whose column `col` is `id`; `service` "" for a
## table without that column.
func _fortress_rows(file: String, col: int, id: int, service: String = "1") -> Array:
	var out := []
	for line in TextDecode.utf16(_read_media(CHARACTERDATA + file)).split("\n"):
		var c := line.strip_edges().split("\t")
		if c.size() > 5 - int(service == "") and (service == "" or c[0] == service) and int(c[col]) == id:
			out.append(c)
	return out

## A structure's id (its event zone's) -> where it stands, in the world map's
## units.
## Event zone id -> [its kind, its world's code] of the same places.
var _siege_zones := {}

func siege_zones() -> Dictionary:
	siege_places()
	return _siege_zones

func siege_places() -> Dictionary:
	if not _siege_places.is_empty():
		return _siege_places
	var ids := {}
	for line in TextDecode.utf16(_read_media(EVENTZONE_TABLE)).split("\n"):
		var cols := line.split("\t")
		if cols.size() > 2 and cols[0].strip_edges() == "1" and cols[2].begins_with("STRUCTURE_POS_"):
			ids[cols[2]] = int(cols[1])
			if cols.size() > 10:
				_siege_zones[int(cols[1])] = [cols[3], cols[10]]
	var data: Pk2Reader = w._open_pk2_if_set()
	var e := ObjectLoader.find_file(data, "navmesh\\objectstring.ifo") if data != null else null
	if e == null:
		return {}
	for entry: ObjectStringReader.Entry in ObjectStringReader.parse(data.read_file(e)):
		if ids.has(entry.name) and not entry.is_dungeon():
			var r := entry.region_xy()
			_siege_places[ids[entry.name]] = Vector2(
				(r.y - WorldmapInfoReader.REGION_Y_ORIGIN) * WorldmapInfoReader.REGION_SPAN + entry.position.x / 10.0,
				(r.x - WorldmapInfoReader.REGION_X_ORIGIN) * WorldmapInfoReader.REGION_SPAN + entry.position.z / 10.0)
	return _siege_places

## The structures' rows in one characterdata part.
static func siege_rows_of(text: String) -> Dictionary:
	var out := {}
	for line in text.split("\n"):
		if not line.contains("\tSTRUCTURE_"):
			continue
		var cols := line.split("\t")
		if cols.size() > COL_MAX_HP and cols[1].is_valid_int() and SiegeStructNet.kind_of_code(cols[2]) != 0:
			out[int(cols[1])] = [int(cols[COL_LEVEL]), int(cols[COL_MAX_HP]), cols[COL_NAME]]
	return out

## A fortress structure's name, "" for an unknown one.
func title(uid: int) -> String:
	var rec: StructureSpawnNet.Record = records.get(uid)
	if rec == null or rec.siege == null:
		return ""
	return w._resolve_any_text(String(siege_row(rec.ref_id)[2]), String((w._npc_codes as Dictionary).get(rec.ref_id, "")))

## Lets the player aim at `holder` as at a monster: the click body is the
## model's box. A position nobody has built has no health and is no target.
func _make_target(rec: StructureSpawnNet.Record, holder: Node3D) -> void:
	var row := siege_row(rec.ref_id)
	if int(row[1]) <= 0:
		return
	var code := String((w._npc_codes as Dictionary).get(rec.ref_id, ""))
	var snap := CombatNet.MonsterSnapshot.new()
	snap.monster_id = rec.uid
	snap.code_name = code
	snap.level = int(row[0])
	snap.max_hp = int(row[1])
	snap.hp = rec.siege.hp
	snap.monster_name = title(rec.uid)
	var at: Vector3 = holder.global_position if holder.is_inside_tree() else holder.position
	snap.x = at.x
	snap.y = at.y
	snap.z = at.z
	holder.set_meta("monster_id", rec.uid)
	var box := model_box(holder)
	if box.has_volume():
		var body := StaticBody3D.new()
		body.name = "ClickBody"
		body.collision_layer = w.MONSTER_COLLISION_LAYER
		body.collision_mask = 0
		_fit_click(body, box, rec.siege.state & SiegeStructNet.STATE_OPEN != 0)
		holder.add_child(body)
	w.siege_target_stands(snap, holder)

## How much of a gate's width each leaf of an open one is clicked by (OURS): the
## way between them is clicked to walk through.
const LEAF_SHARE := 0.2

## The boxes a structure is clicked by: all of it, or an open gate's leaves.
static func click_boxes(box: AABB, open: bool) -> Array[AABB]:
	if not open:
		return [box]
	var leaf := Vector3(box.size.x * LEAF_SHARE, box.size.y, box.size.z)
	return [AABB(box.position, leaf), AABB(Vector3(box.end.x - leaf.x, box.position.y, box.position.z), leaf)]

func _fit_click(body: StaticBody3D, box: AABB, open: bool) -> void:
	for c in body.get_children():
		body.remove_child(c)
		c.queue_free()
	for b in click_boxes(box, open):
		var shape := BoxShape3D.new()
		shape.size = b.size
		var cs := CollisionShape3D.new()
		cs.shape = shape
		cs.position = b.get_center()
		body.add_child(cs)

## The guild whose a flag or a headquarters is, over it (INFERRED from the record,
## which names it; the look is a player's guild line).
func _name_guild(rec: StructureSpawnNet.Record, holder: Node3D) -> void:
	if rec.siege.guild_name == "":
		return
	var plate: Label3D = w._name_plate("[%s]" % rec.siege.guild_name, model_box(holder).end.y)
	plate.name = "GuildName"
	w._retail_plate_look(plate, w._guild_line_colour(rec.siege.guild_name, false), w.GUILD_LINE_BOX)
	holder.add_child(plate)

## The box round every mesh under `root`, in its own frame.
static func model_box(root: Node3D) -> AABB:
	var out := AABB()
	var todo: Array = [[root, Transform3D.IDENTITY]]
	while not todo.is_empty():
		var item: Array = todo.pop_back()
		var node: Node = item[0]
		var frame: Transform3D = item[1]
		if node is MeshInstance3D and (node as MeshInstance3D).mesh != null:
			var b := frame * (node as MeshInstance3D).mesh.get_aabb()
			out = b if not out.has_volume() else out.merge(b)
		for c in node.get_children():
			if c is Node3D:
				todo.append([c, frame * (c as Node3D).transform])
	return out

# --- A closed door's footprint (round 879, DoorBlock) --------------------------

## A closed door's model's navigation mesh placed as a map object at the
## holder (NavGraph.place, the yaw from the record's angle), its blocking
## edges kept on the holder (DoorBlock.META_SEGMENTS) for door_stop.
func _set_door_footprint(holder: Node3D, model_path: String, angle: int) -> void:
	var archive: Pk2Reader = w._open_pk2_if_set()
	var full := model_path if model_path.to_lower().begins_with("res\\") else "res\\" + model_path
	var collision := NavObjectSource.load_collision(archive, full)
	if collision == null:
		print("StructureWorld: %s has no navigation mesh -- the door blocks nothing" % holder.name)
		return
	var placed := NavGraph.place(collision, -1, holder.position, DoorBlock.door_yaw(angle))
	holder.set_meta(DoorBlock.META_SEGMENTS, placed.blocking)
	print("StructureWorld: %s blocks with %d edge(s) of %s" % [holder.name, placed.blocking.size() / 2, full])

## Where a step from `from` to `to` (world points) ends at a closed door in
## view (DoorBlock.stop); {} when it crosses none.
func door_stop(from: Vector3, to: Vector3) -> Dictionary:
	_shut_gates(from)
	return DoorBlock.stop(holders, from, to)

## Round 871: the Forgotten World gate's model. MEASURED: the original draws
## the gate as a big blue crystal with a glow and sparkles beside its maker,
## and the server's database row the spec quotes names
## `quest\ins_quest_teleport.bsr` (forgotten_world.md 4) -- in this archive a
## static crystal (`prim\mesh\quest\ins_quest_teleport.bms`) with the ambient
## effects `dun\bigsujung_light_blue.efp` and `dun\bigsujung_potal_glow.efp`
## (MEASURED). This archive's teleportbuilding row (and the `_RefObjCommon`
## row of the server data exported with it) names `Bldg\North Africa\Alexandria\alex_raid_portal.bsr`
## instead, the Egypt temple portal's model (rows 27759 / 27760). The same
## holds for the layer's exit NPC, NPC_INS_EXIT_TELEPORT (MEASURED: "a blue
## crystal with lightning" in the original; characterdata 36032 names
## alex_raid_portal.bsr here). So the crystal is drawn when the archive has
## it, the row's model otherwise. OURS: the original client draws its
## archive's row (teleportbuilding column 52, characterdata's resource); this
## follows the measured look over this archive's row.
const CRYSTAL_MODELS := {"INS_QUEST_TELEPORT": "quest\\ins_quest_teleport.bsr",
	"NPC_INS_EXIT_TELEPORT": "quest\\ins_quest_teleport.bsr"}

## The model the object of code `code` (a teleportbuilding or characterdata
## code name) is drawn with: CRYSTAL_MODELS' when `archive` has it, else the
## row's own (`row_model`).
static func crystal_model(code: String, row_model: String, archive: Pk2Reader) -> String:
	var want := String(CRYSTAL_MODELS.get(code.to_upper(), ""))
	if want == "" or archive == null or SkinnedBsrAssembler._read(archive, want).is_empty():
		return row_model
	return want

## The model a gate of teleportbuilding code `code` is drawn with
## (crystal_model over World3D's Data archive).
func gate_model(code: String, row_model: String) -> String:
	return crystal_model(code, row_model, w._open_pk2_if_set() if w != null else null)

const META_IDLE := "structure_idle"
const META_MODEL := "structure_model"
## Assembled skinned templates by model path (as World3D's NPC model cache).
var _skinned_templates: Dictionary = {}

## A skinned model's skeleton (its idle clip in META_IDLE), or null when the
## model has no skeleton to assemble (a static .bsr).
func _skinned_body(model: String) -> Skeleton3D:
	var archive: Pk2Reader = w._open_pk2_if_set()
	if archive == null:
		return null
	var template = _skinned_templates.get(model)
	if template == null and not _skinned_templates.has(model):
		_skinned_templates[model] = null
		var parsed := BsrReader.parse(SkinnedBsrAssembler._read(archive, model))
		if parsed != null and parsed.skeleton_path != "":
			template = SkinnedBsrAssembler.assemble_from_archive(archive, model, true, false, 0, true)
			_skinned_templates[model] = template
	if template == null:
		return null
	var skeleton := (template as SkinnedBsrAssembler.AssembledCharacter).skeleton.duplicate() as Skeleton3D
	if skeleton == null:
		return null
	BodyMirror.apply(skeleton)
	skeleton.set_meta(META_MODEL, model)
	skeleton.set_meta(META_IDLE, (template as SkinnedBsrAssembler.AssembledCharacter).idle_animation)
	return skeleton

## The model's ambient particle sets (AmbientParticles, as a town gate's).
func _attach_effects(holder: Node3D) -> void:
	if OS.get_environment("TRUESRO_QA_AMBIENT") == "off":
		return
	var body := holder.get_node_or_null("Model") as Node3D
	if body == null or not body.has_meta(AmbientParticles.META_ENTRIES):
		return
	var particles: Pk2Reader = w._open_particles_pk2_if_set()
	if particles == null:
		return
	var made: Array = (w._ambient as AmbientParticles).attach(body, body.get_meta(AmbientParticles.META_ENTRIES), particles)
	print("StructureWorld: %s plays %d ambient effect(s)" % [holder.name, made.size()])

## The holder of a gate uid, or null.
func gate_holder(uid: int) -> Node3D:
	var h = holders.get(uid)
	if h == null or not is_instance_valid(h):
		return null
	return h as Node3D

func is_gate(uid: int) -> bool:
	var rec: StructureSpawnNet.Record = records.get(uid)
	return rec != null and rec.kind == StructureSpawnNet.KIND_GATE

# --- The gate's talk window --------------------------------------------------

## The window's gate lines for gate `uid` (GameWorldNet.gate_lines): the
## party master's name (type 7: the party's leader), the hole's band and grade.
func gate_lines(uid: int, text: Callable) -> Array:
	var rec: StructureSpawnNet.Record = records.get(uid)
	if rec == null:
		return []
	var master := ""
	if rec.owned == 1 and rec.access == StructureSpawnNet.ACCESS_PARTY:
		master = _party_leader_name()
	var band := Vector2i.ZERO
	var grade := 0
	var rows: Dictionary = w._item_rows
	var it = rows.get(rec.hole_ref)
	if it != null:
		band = Vector2i(int(it.param3), int(it.param4))
		grade = int(it.param1)
	return GameWorldNet.gate_lines(text, master, band, grade)

## The party leader's name (CharacterDependentData::FUN_009921e0(party +0x14),
## c:0x9e9f3b).
func _party_leader_name() -> String:
	var party: PartyState = NetClient.party
	if party == null or not party.in_party:
		return ""
	var leader: PartyNet.Member = party.leader()
	return leader.member_name if leader != null else ""
