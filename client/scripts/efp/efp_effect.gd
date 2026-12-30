extends Node3D
class_name EfpEffect

## Draws a decoded .efp (round 620): EfpSim runs the client's own particle
## rules and this node draws them, one MultiMeshInstance3D per drawn node.
##
## What is READ (sro_client.exe; docs/protocol/EFP_FORMAT.md "Playback"):
## - Which draw routine a node uses: EFEffect::FUN_00cabda0 switches on the
##   render command's value, which its factory makes space + 1..5 for
##   RenderPlate, RenderMesh, RenderLinkDPipe, RenderLinkPipe, RenderLinkObj
##   (0 RenderNone); every retail render command has space 0 (MEASURED). So
##   1 = FUN_00c8c210 (plate), 2 = FUN_00c8bf50 (mesh), 3 = FUN_00c8de80,
##   4 = FUN_00c8e020, 5 = FUN_00c8c3a0.
## - A plate is the unit quad (-0.5..0.5 in X and Y, Z 0, UV (0,0) at the
##   top left) at 0x00edb070, scaled per axis by the particle's scale; a mesh
##   is the .bms scaled the same way. Every vertex takes the particle's
##   colour (it replaces the vertex colour) and the UV rectangle maps the
##   texture coordinates: u' = u0 + u*du, v' = v0 + v*dv.
## - The world matrix is shape rotation, then the view matrix, then the
##   position (row vectors): ViewNone uses the particle's rotation;
##   ViewBillboard the matrix at 0x00edbde8 and ViewYBillboard the one at
##   0x00edbe28, both built by CEFSystem::FUN_00cb0ee0 as the inverse of the
##   view matrix with its translation zeroed -- YBillboard's row 1 then forced
##   to (0, 1, 0), its rows 0 and 2 left as they are (READ); ViewVBillboard a
##   basis whose Y axis is the particle's velocity and whose Z is velocity x
##   up (the case-3 branch).
##   The inverse view's rows are the camera's right, up and LOOK directions.
##   This client keeps the game's coordinates unconverted (a mirrored world,
##   BmsReader reverses winding for it), so the look direction is Godot's
##   -camera.z: the billboard basis is (right, up, -back), a reflection
##   (INFERRED from that convention). Billboarded nodes therefore draw both
##   faces (OURS), as the mirrored winding would cull the wrong one.
## - The blend: the node's 36-byte D3D state (src/dest blend, colour and alpha
##   texture ops), ZWRITE off, lighting and fog off. See blend_class and the
##   shader below for the mapping to Godot. OURS (round 807, the user's
##   report: effects and waterfalls showed through the fog): every effect
##   fades by the world's fog (WorldFog.SHADER_FN) as the surfaces around it
##   do, where the original leaves its particles unfogged.
##
## The Link modes (RenderLinkDPipe, RenderLinkPipe, RenderLinkObj; round 621)
## draw one strip per emitter through its chain of live particles, all of a
## node's chains stitched into one ArrayMesh triangle strip, rebuilt after a
## step (or a camera move, for a pipe) within a per-frame budget (OURS):
## EfpLinks has the geometry, READ from
## FUN_00c8de80, FUN_00c8e020, FUN_00c8c3a0 and FUN_00c8d0e0.
##
## Not drawn (OPEN; counted as `skipped` by the census): a node whose mesh or
## texture does not load. (BSAnimation needs
## no drawing: all 3,230 nodes carrying one are RenderNone, MEASURED; their
## motion reaches particles as the baked SetBANPos/SetBANRot keys.)
## Only the first mesh entry and its first texture are drawn: READ, round 621 --
## CEFCShape::FUN_00c883d0 gives a particle its node's first mesh entry and
## that entry's first texture.
##
## On a host (follow_host), the effect is simulated in a space that does not
## move with the host -- retail simulates in world space over the effect's
## scale (READ, round 621: CEFEffect::vslot_007/008, FUN_00cabda0) -- and the
## host's motion reaches the simulation as the effect's placement, which each
## node follows or not by its follow levels (EfpSim, "Motion per frame and
## the follow levels"). Without a host it is simulated in this node's space. It is authored in the game's native units. Attached to a body
## (follow_host), it places itself each frame in the frame of the body's
## current skeleton at a bone, so a skeleton rebuilt by an equipment change
## does not take the effect with it.
##
## Ending (READ, the IEasyFxEffect interface at 0x00e0f594): the owner ends
## a kept effect through slot 2 (CEFEffect::vslot_002: its particles are
## freed at once) or slot 4 with 0 (vslot_004: the keep/loop flag +0x49 is
## cleared and the effect released when its keep count reaches 0). Both drop
## every particle immediately, so stop() here frees the effect at once --
## loop and never-extinct particles included. While the flag is set the
## effect is kept by reviving its root particles (`loop`, round 623).

signal effect_finished

## AT_LOOP (round 785: not AT_STOP, READ): the effect is KEPT (retail's keep flag +0x49): its
## root particles are revived at age 0 instead of dying, so their child
## emitters cycle on while the older particles finish -- one continuous
## effect, never a restart (READ, round 623; EfpSim "Dying, and the kept
## effect"). It lasts until stop().
var loop := false:
	set(v):
		loop = v
		if sim != null:
			sim.keep = v
## Free the node when the effect ends (and loop is off).
var auto_free := true
var path := ""
var sim: EfpSim
var skipped: PackedStringArray = PackedStringArray()
## Seconds after which a looping effect stops by itself (0 = never; OURS guard).
var max_life := 0.0
## OURS (round 623's review): a one-shot (not kept) ends after this many
## seconds whatever its particles do. The longest retail one-shot that ends
## by itself lasts 238 frames (11.9 s, MEASURED over the 883 ACT_S and SHOT
## files); `mad_general_at03` never ends (its NormalTimeLoop node re-arms
## its children every wrap).
const ONESHOT_MAX_LIFE := 30.0
## Round 847: the ms this effect fades out over when its owner ends it (the
## skill effect row's Fade first value; SkillEffects._end_kept, READ
## IDecoSkill::FUN_00a4db00 -> FUN_00a48190). 0: no fade, it is let go.
var end_fade_ms := 0
## The local player's own effect: may use EfpSim's reserved particle share.
var reserved := false:
	set(v):
		reserved = v
		if sim != null:
			sim.reserved = v
## How many times the MultiMeshes were rewritten (tests: only after a step).
var draw_updates := 0
var _has_billboard := false
var _last_cam := Basis()
var _draws: Array = [] # of [tpl index, MultiMeshInstance3D, view mode]
## Round 786: each draw's node render state and whether it is billboarded
## (the display pass's blend factors, stage ops and culling).
var _draw_states: Array = []
var _draw_billboard: Array[bool] = []
## Round 786: the draws EfpDisplayPass draws (use_display_blend).
var _pass_draws := false
## Round 785: per draw node, how far its shape reaches from a particle's
## position at scale 1 (the plate's or mesh's farthest corner), and the box
## its instance culls by now (DRAW_AABB, grown to hold its particles).
var _draw_reach := PackedFloat32Array()
var _draw_boxes: Array[AABB] = []
## Round 786: each draw's particles' own bounds (no DRAW_AABB floor; empty --
## no volume, size zero -- while the draw holds no particle), as _fit_box_to
## last measured them: what a caller that pauses an effect nobody can see
## tests (WorldAmbientFx, particles_box).
var _tight_boxes: Array[AABB] = []
var _links: Array = [] # of [tpl index, MeshInstance3D (ArrayMesh), render mode, EfpLinks.Out, EfpLinks.Buf, EfpLinks.Buf, kind 0 DPipe / 1 Pipe / 2 Obj]
var _life := 0.0
var _follow_host: Node3D = null
var _follow_bone_name := ""
var _follow_offset := Vector3.ZERO
var _follow_skel: Skeleton3D = null
var _follow_bone := -1

## Round 796: host instance id -> the mount its character rides (World3D keeps
## it). READ, IDecoSkill::FUN_00a4a680 (the placement of a decoration's effect,
## each frame through FUN_00a4ddc0): with no StartBone and no StartOffset the
## effect takes the MOUNT's matrix, at the rider's own ground position --
## at the mount's feet, turned with it -- when the owner has a mount
## (FUN_009ce930, +0x2ac); a StartBone the rider's model does not have is
## looked up on the mount's (the loop's `param_1 = FUN_009ce930()`). A named
## bone the rider has, and an offset with no bone, stay on the rider.
static var mounts: Dictionary = {}
## The mount skeleton a missing bone was found on, and the bone (round 796).
var _mount_skel: Skeleton3D = null
var _mount_bone := -1
var _anchored := false
var _placed := Transform3D()
var _anchor := Transform3D()
## OURS: how far (native units) the host may move from the anchor before
## the simulation space re-centres on it.
const ANCHOR_RECENTRE := 60.0

# Shared caches: one decode and one compiled template per file, one texture
# and mesh per asset path, one material per (texture, state). Bounded by
# least-recent use (OURS: CACHE_* below). _images / _mesh_arrays hold what a
# preload task decoded off the main thread, turned into resources on first use.
static var _templates: Dictionary = {} # path -> EfpSim.Template, or null when it failed
static var _textures: Dictionary = {} # path -> Texture2D or null
static var _meshes: Dictionary = {} # path -> ArrayMesh or null
static var _materials: Dictionary = {} # key -> ShaderMaterial
static var _shaders: Dictionary = {} # key -> Shader
static var _images: Dictionary = {} # path -> Image or null (preloaded)
static var _mesh_arrays: Dictionary = {} # path -> Array or null (preloaded)
static var _used: Dictionary = {} # "kind|path" -> use stamp (LRU)
static var _stamp := 0
static var _mutex := Mutex.new()
static var _preloads: Array = [] # WorkerThreadPool task ids still running
## Round 748: the files a preload task has taken and not finished yet (lower
## case -> true, under _mutex), so a second preload_paths does not decode
## them again and a caller can tell "on its way" from "never asked".
static var _preloading: Dictionary = {}
static var last_error := ""

const CACHE_TEMPLATES := 256 ## OURS
const CACHE_TEXTURES := 384 ## OURS
const CACHE_MESHES := 256 ## OURS

const PLATE := "RenderPlate"
const MESH := "RenderMesh"
const LINK_MODES := ["RenderLinkDPipe", "RenderLinkPipe", "RenderLinkObj"]
## OURS: particles move; a fixed box keeps a MultiMesh from being culled.
## Round 785: the least box. A GDScript draw node whose particles reach past
## it is given a box that holds them (_update_draws), so a big effect -- a
## long beam, a trail left on the ground -- is not culled whole while part of
## it is on screen (MEASURED: 46 of the 1,359 skill-effect runs reach past
## it on a still host, efp_probe.gd --census). Retail culls no effect by a
## box of this kind (OURS throughout; its own limits: round 761).
const DRAW_AABB := AABB(Vector3(-200, -200, -200), Vector3(400, 400, 400))

## Round 843 (the user's report: the quest scroll over an NPC flickered
## bright / dim): the order one effect's nodes draw in.
## READ (sro_client.exe): the effect keeps every live particle in one list
## in spawn order (the particle init FUN_00c88490 appends it to the effect's
## list at +0x258, 0x00c8878d; FUN_00c87360 appends at the tail). The update
## (CEFEffect::vslot_000 -> FUN_00caeff0, with DAT_00edbd44 = 1 in .data and
## no write to it) walks that list from its tail (+0x284) through the
## previous links (+0x260), newest particle first, and files each particle
## under its texture (+0x1d8), then its 36-byte RenderState, a new group
## going last; the draw (CEFEffect::vslot_001) draws the groups in that
## order. The children's emitters run in the order of the node's child list
## (FUN_00c86cd0, CEFUpdater::vslot_002: head +0x24, next links) -- the
## file's order (INFERRED: the loader appends them as it reads them; the
## list class FUN_00c85ae0 appends at the tail). So nodes whose particles are
## born together draw last-born first: the file's later node under the
## earlier one. The quest mark (system_questmark_*.efp: the root, then
## quest_sign_shine (SRCALPHA/ONE), then quest_sign_a (SRCALPHA/INVSRCALPHA))
## draws the scroll, then the shine added over it.
## Here every node is its own MultiMesh with the same transform and box
## (DRAW_AABB), so Godot's transparent sort -- by depth, which ties, in an
## unstable sort (OURS reading: the engine's SortArray is an introsort) --
## gave no order at all: MEASURED, the same view drew the shine over the
## scroll in a movie run and under it in a real-time one, and the user's clip
## switches between the two from frame to frame. OURS: each node's draw is
## given a fixed order by its place in the file, the first node on top
## (sorting_offset, a thousandth of a unit a node: it decides only between
## draws that otherwise tie, and EfpDisplayPass breaks its ties the same
## way). The original's order follows the particles' births frame by frame;
## for nodes that keep emitting at different times this static order is an
## approximation (OPEN).
const DRAW_ORDER_STEP := 0.001
## OPENSRO_QA_FX_NODE_ORDER=off (QA A/B only): no fixed node order, as before
## round 843 (Godot's pass and EfpDisplayPass both).
static var qa_no_node_order := OS.get_environment("OPENSRO_QA_FX_NODE_ORDER") == "off"

## The sorting offset of the draw of template node `index` (DRAW_ORDER_STEP).
static func draw_order_offset(index: int) -> float:
	return 0.0 if qa_no_node_order else -DRAW_ORDER_STEP * float(index)

## The compiled template of a file in Particles.pk2, decoded once.
static func template_for(efp_path: String, particles: Pk2Reader) -> EfpSim.Template:
	var key := efp_path.to_lower()
	_mutex.lock()
	var have := _templates.has(key)
	var cached: EfpSim.Template = _templates.get(key)
	_mutex.unlock()
	if have:
		_touch("t", key)
		if cached == null:
			last_error = "did not decode"
		return cached
	var err := []
	var t := _decode_template(efp_path, particles, err)
	if t == null:
		last_error = String(err[0]) if not err.is_empty() else "did not decode"
	_mutex.lock()
	_templates[key] = t
	_mutex.unlock()
	_touch("t", key)
	_evict()
	return t

## Reads and compiles one file (plain data: safe on a worker thread).
static func _decode_template(efp_path: String, particles: Pk2Reader, err: Array) -> EfpSim.Template:
	var data := AssetSource.read_bytes(efp_path, particles)
	if data.is_empty():
		err.append("not found")
		return null
	var f := EfpReader.decode(data)
	if f == null:
		err.append(EfpReader.last_error)
		return null
	var t := EfpSim.compile(f.root)
	if t != null:
		t.file_scale = file_scale_of(f)
	return t

## Builds a playing effect for a file in the player's Particles.pk2, or null
## when it is missing or does not decode.
static func create(efp_path: String, particles: Pk2Reader) -> EfpEffect:
	if particles == null:
		last_error = "no Particles.pk2"
		return null
	var t := template_for(efp_path, particles)
	if t == null:
		return null
	var fx := from_template(t, func(p: String): return _texture(p, particles),
		func(p: String): return _mesh(p, particles))
	fx.path = efp_path
	return fx

## Builds from a compiled template with the given asset loaders (each takes a
## path and returns a Texture2D / ArrayMesh or null). The tests pass loaders
## that return null or stand-ins, so no game data is needed.
static func from_template(t: EfpSim.Template, load_texture: Callable, load_mesh: Callable,
		seed_value: int = 0) -> EfpEffect:
	var fx := EfpEffect.new()
	fx.name = "EfpEffect"
	fx.sim = EfpSim.new(t, seed_value)
	fx.file_scale = t.file_scale
	fx.sim.keep = fx.loop
	for u in t.unsupported:
		fx.skipped.append("command " + u)
	for tp in t.tpls:
		var n: EfpReader.EfpNode = tp.node
		var mode := n.render_mode()
		if mode == "" or mode == "RenderNone":
			continue
		if LINK_MODES.has(mode):
			_add_link(fx, tp, mode, load_texture)
			continue
		if mode != PLATE and mode != MESH:
			fx.skipped.append("%s (%s)" % [mode, n.name])
			continue
		if n.meshes.is_empty():
			fx.skipped.append("%s without a mesh entry (%s)" % [mode, n.name])
			continue
		var ref: EfpReader.EfpMeshRef = n.meshes[0]
		var tex: Texture2D = null
		if not ref.textures.is_empty():
			tex = load_texture.call(ref.textures[0])
		if tex == null:
			fx.skipped.append("texture %s" % (ref.textures[0] if not ref.textures.is_empty() else "(none)"))
			continue
		var mesh: Mesh = null
		if mode == MESH:
			if ref.mesh == "":
				fx.skipped.append("RenderMesh with no mesh (%s)" % n.name)
				continue
			mesh = load_mesh.call(ref.mesh)
			if mesh == null:
				fx.skipped.append("mesh %s" % ref.mesh)
				continue
		else:
			var q := QuadMesh.new()
			q.size = Vector2(1, 1)
			mesh = q
		for v in n.vars:
			if v is Dictionary and String(v.get("type", "")) == "BSAnimation":
				fx.skipped.append("BSAnimation (%s, drawn unanimated)" % n.name)
				break
		var view := n.view_mode()
		var billboard := view == "ViewBillboard" or view == "ViewYBillboard"
		var mm := MultiMesh.new()
		mm.transform_format = MultiMesh.TRANSFORM_3D
		mm.use_colors = true
		mm.use_custom_data = true
		mm.mesh = mesh
		mm.instance_count = 0
		var mmi := MultiMeshInstance3D.new()
		mmi.multimesh = mm
		mmi.material_override = material_for(tex, n.state, billboard)
		mmi.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
		# Round 843: the nodes' fixed order (DRAW_ORDER_STEP).
		mmi.sorting_offset = draw_order_offset(tp.index)
		# Round 757: given to the RenderingServer, not stored on the node: a
		# Node.duplicate() of a body (the portrait, CrowdGpu's layout until this
		# round) copies a stored `custom_aabb` before the `multimesh`, and the
		# server refuses it with "!is_geometry_instance" (READ,
		# renderer_scene_cull.cpp l. 1019). The draw is the same.
		RenderingServer.instance_set_custom_aabb(mmi.get_instance(), DRAW_AABB)
		mmi.name = "node_%d" % tp.index
		fx.add_child(mmi)
		fx._draws.append([tp.index, mmi, view])
		fx._draw_states.append(n.state)
		fx._draw_billboard.append(billboard)
		var reach := 0.7072 # the unit plate's corner, sqrt(0.5) rounded up
		if mode == MESH:
			var mb := mesh.get_aabb()
			reach = maxf(mb.position.abs().max(mb.end.abs()).length(), 0.0) * 1.0001
		fx._draw_reach.append(reach)
		fx._draw_boxes.append(DRAW_AABB)
		fx._tight_boxes.append(AABB())
		if billboard:
			fx._has_billboard = true
	return fx

## The blend class a template shader was built for (_shader).
const BLEND_CLASS_META := "opensro_efp_blend_class"

## Draws this effect's nodes blended in display values (round 722): each node
## gets its own copy of its material on display_shader. Call before
## make_glow, so the glow copies are made from these. Used for the objects'
## ambient effects (AmbientParticles.attach).
func use_display_blend() -> void:
	# Compatibility blends in display values already, and a shader that names
	# the screen texture would make it copy the back buffer every frame
	# (round 722's review): no twin there.
	if not VideoOptions.forward_plus_running() and not display_twins_headless:
		return
	var nodes: Array = []
	# Round 786: the plates and meshes blend in display values exactly in
	# EfpDisplayPass, after Godot's transparent pass; Godot no longer draws
	# them (layers 0). Link nodes keep their twins below.
	var pass_on := EfpDisplayPass.on() or pass_headless
	if pass_on and not _draws.is_empty():
		for d in _draws:
			(d[1] as GeometryInstance3D).layers = 0
		_pass_draws = true
		if EfpDisplayPass.active != null:
			EfpDisplayPass.active.register(self)
	else:
		for d in _draws:
			nodes.append(d[1])
	for l in _links:
		nodes.append(l[1])
	var adds := 0
	for n in nodes:
		var m := (n as GeometryInstance3D).material_override as ShaderMaterial
		if m != null and m.shader != null and String(m.shader.get_meta(BLEND_CLASS_META, "")).begins_with("add"):
			adds += 1
	var stack := float(clampi(adds, 1, display_stack_max)) if display_stack_max > 0 else 1.0
	for n in nodes:
		var gi := n as GeometryInstance3D
		var m := gi.material_override as ShaderMaterial
		if m == null or m.shader == null or not m.shader.has_meta(BLEND_CLASS_META):
			continue
		var c := m.duplicate() as ShaderMaterial
		c.shader = display_shader(m.shader)
		c.set_shader_parameter("srr_stack", stack)
		gi.material_override = c
		_display_materials.append(c)

## Tests only (round 786): make the twins where no RenderingDevice runs.
static var display_twins_headless := false
## Tests only (round 786): hand the draws to the display pass with no
## RenderingDevice (pass_items).
static var pass_headless := false

## Round 786 (EfpDisplayPass.submit, the main thread, once a frame): this
## effect's draws for the display pass -- those with particles whose cull box
## (_draw_boxes, through the node's transform) is in the frustum `planes` --
## appended to `items`, each with what the render thread needs: the
## MultiMesh and texture (held, so neither is freed before the frame is
## drawn), the particle count, the mesh as a triangle list, the node's
## Direct3D blend factors, culling, the depth test (off for a glow draw:
## READ, FUN_00c43100) and the push constants. Returns the box they draw in,
## in the world, or an empty one when none is in view.
##
## Round 1301: an item is kept and handed over again until something in it
## changes -- a town's lamps stand still, and a hundred of them are in view
## at night. Items are never written to again: the render thread reads them.
func pass_items(items: Array, planes: Array, display_pass) -> AABB:
	if not _pass_draws:
		return AABB()
	var state := [draw_updates, _glow_alpha, _glow_on, glow_bias, global_transform, _draws.size()]
	if state != _pass_state:
		_pass_state = state
		_make_pass_items(display_pass)
	if _pass_whole.is_empty() or not WorldAmbientFx.box_in_view(_pass_box, planes):
		return AABB()
	if _pass_whole.size() <= 4:
		items.append_array(_pass_whole)
		return _pass_box
	for it in _pass_whole:
		if WorldAmbientFx.box_in_view(it[4], planes):
			items.append(it)
	return _pass_box

## The effect's items as they are now, whether in view or not, and the box
## round them.
func _make_pass_items(display_pass) -> void:
	_pass_whole = []
	_pass_box = AABB()
	var counts := PackedInt32Array()
	var native := sim is EfpSimNative and (sim as EfpSimNative).is_native()
	if native:
		counts = (sim as EfpSimNative).draw_counts()
	if _pass_static.size() != _draws.size():
		_pass_static.resize(_draws.size())
		_pass_kept.resize(_draws.size())
	for di in _draws.size():
		var mmi := _draws[di][1] as MultiMeshInstance3D
		var mm := mmi.multimesh
		var n := 0
		if native:
			n = counts[di] if di < counts.size() else 0
		else:
			n = mm.visible_instance_count if mm.visible_instance_count >= 0 else mm.instance_count
		if n <= 0 or mm.mesh == null:
			continue
		var xf := mmi.global_transform
		var local: AABB = _draw_boxes[di] if di < _draw_boxes.size() else DRAW_AABB
		var glow := _glow_on and _glow_materials.has(mmi.material_override)
		var alpha := clampi(_glow_alpha, 0, 255) if glow else 255
		var bias := glow_bias if glow else EfpDisplayPass.NO_BIAS
		n = mini(n, mm.instance_count)
		var kept = _pass_kept[di]
		if kept == null or kept[1] != n or kept[6] != xf or kept[7] != local or kept[8] != glow or kept[9] != alpha or kept[10] != bias:
			var stat = _pass_static[di]
			if stat == null:
				stat = _pass_static_of(di, display_pass, xf)
				if stat == null:
					continue
				_pass_static[di] = stat
			var pc := EfpDisplayPass.transform_bytes(xf)
			pc.append_array(EfpDisplayPass.tail_bytes((stat as Dictionary)["ops"], alpha,
				-5 if glow or EfpDisplayPass.qa_no_depth else 5, bias, (stat as Dictionary)["fade"]))
			var box: AABB = xf * local
			# Round 843: the node's template index, for the pass's ties
			# (DRAW_ORDER_STEP); then what the item was made from.
			kept = [stat, n, pc, box.get_center(), box, int(_draws[di][0]), xf, local, glow, alpha, bias]
			_pass_kept[di] = kept
		_pass_box = kept[4] if _pass_whole.is_empty() else _pass_box.merge(kept[4])
		_pass_whole.append(kept)

var _pass_kept: Array = []
var _pass_whole: Array = []
var _pass_box := AABB()
## What _pass_whole was made from.
var _pass_state: Array = []

## A draw's unchanging part for the display pass, built once: the MultiMesh
## and texture (held, so neither is freed before a frame drawing them is
## done), the mesh as a triangle list, the node's Direct3D blend pair,
## culling (none for a billboard) and the winding of its transform, and the
## stage ops.
var _pass_static: Array = []

func _pass_static_of(di: int, display_pass, xf: Transform3D):
	var mmi := _draws[di][1] as MultiMeshInstance3D
	var mm := mmi.multimesh
	var m := mmi.material_override as ShaderMaterial
	var tex: Texture2D = m.get_shader_parameter("tex") if m != null else null
	if tex == null or mm.mesh == null:
		return null
	var st: EfpReader.EfpRenderState = _draw_states[di] if di < _draw_states.size() else null
	var billboard: bool = _draw_billboard[di] if di < _draw_billboard.size() else false
	var mesh: Mesh = mm.mesh
	var src := st.src_blend if st else 5
	var dest := st.dest_blend if st else 2
	var cull := not (billboard or cull_disabled(st.cull if st else 1))
	var mirrored := xf.basis.determinant() < 0.0
	return {
		"mm": mm, "tex": tex, "mesh": display_pass.mesh_data(mesh), "mesh_key": mesh.get_rid(),
		"src": src, "dest": dest, "cull": cull, "mirrored": mirrored,
		"pipe": EfpDisplayPass.pipeline_key(src, dest, cull, mirrored),
		"fade": EfpDisplayPass.fog_fade_mode(src, dest),
		"ops": PackedInt32Array([st.color_op if st else 4, st.color_arg1 if st else 2, st.color_arg2 if st else 0,
			st.alpha_op if st else 4, st.alpha_arg1 if st else 2, st.alpha_arg2 if st else 0]),
	}

## Round 786: the display twins use_display_blend made (tests).
var _display_materials: Array[ShaderMaterial] = []

## Round 774 (OURS, calibrated): the most additive layers an effect's layer
## is taken to lie over (display_shader's srr_stack). Each layer of an
## additive class blends against the opaque scene alone, so where an effect's
## layers overlap their linear differences add up to less than Direct3D's
## display-value sum (the curve is convex): the tomb's portal ring
## (system_dungeonpotal, 19 additive layers) drew at about half the
## brightness of the same frame under Compatibility, which blends in display
## values exactly as Direct3D 9 does. So a layer adds its share of the sum it
## would make with min(layers, this) like it laid over each other:
## (lin(d + n s a) - lin(d)) / n. MEASURED, 50 frames each at the tomb's
## entry portal, the ring's median / 90th percentile: 1 (57,71,160) /
## (84,100,194); 8 (102,129,219) / (156,187,244); Compatibility
## (94,128,247) / (161,207,255); and the hall's lamps 516 -> 602 warm
## pixels a frame (Compatibility 856) at the same brightness. 0 or 1 turns
## it off. QA: OPENSRO_QA_FX_STACK=<n>.
const DISPLAY_STACK_DEFAULT := 8
static var display_stack_max := int(OS.get_environment("OPENSRO_QA_FX_STACK")) if OS.get_environment("OPENSRO_QA_FX_STACK").is_valid_int() else DISPLAY_STACK_DEFAULT

## A template shader that blends as Direct3D 9 does, in the framebuffer's
## display values (round 722). The original sets no D3DRS_SRGBWRITEENABLE
## (WORLD_ISSUES, round 705's fog), so its blend adds and mixes the values the
## screen shows; Forward+ blends in a linear buffer, where an additive glow
## over a bright background (Samarkand's arch against the sky) barely shows
## (MEASURED, round 722: Compatibility, which blends in display values, draws
## the arch's glow; Forward+ does not). Under Forward+ the shader reads the
## colour underneath (hint_screen_texture: the opaque scene, before the
## transparent pass), turns it into what the screen shows (Godot's tone map
## forward, ObjectLight's tonemap vector), makes the blend the class names on
## those values, and writes what turns into that once Godot's own blend and
## tone map are done: an additive class adds the difference (ALPHA 1), a
## mixing class the colour whose linear mix lands on it. Under Compatibility
## (OUTPUT_IS_SRGB) nothing changes: it already blends in display values.
## OURS: overlapping particles each blend against the opaque scene and their
## differences add, which is the display sum only while nothing saturates; a
## transparent surface underneath (water, another effect) is not in the
## screen texture.
static func display_shader(sh: Shader) -> Shader:
	var key := "display|%d" % sh.get_instance_id()
	if _shaders.has(key):
		return _shaders[key]
	var cls := String(sh.get_meta(BLEND_CLASS_META, "mix"))
	var code := sh.code
	code = code.replace("\nvoid fragment() {", DISPLAY_FN + "\nvoid fragment() {")
	var rule := "mix(srr_d, srr_s, srr_a)"
	var out := "ALBEDO = max((srr_t - (1.0 - srr_a) * srr_bg) / max(srr_a, 1.0 / 255.0), vec3(0.0));"
	if cls == "add" or cls == "add_one":
		rule = "srr_d + srr_s * srr_a * srr_stack"
		out = "ALBEDO = max(srr_t - srr_bg, vec3(0.0)) / srr_stack;\n\t\tALPHA = 1.0;"
	code = code.replace(DISPLAY_TAIL_FROM, DISPLAY_TAIL_TO.replace("{RULE}", rule).replace("{OUT}", out))
	var g := Shader.new()
	g.code = code
	g.set_meta(BLEND_CLASS_META, cls)
	_shaders[key] = g
	return g

const DISPLAY_TAIL_FROM := "\tALPHA = clamp(a, 0.0, 1.0);\n}"
const DISPLAY_TAIL_TO := """	ALPHA = clamp(a, 0.0, 1.0);
	if (!OUTPUT_IS_SRGB) {
		vec3 srr_bg = textureLod(srr_screen, SCREEN_UV, 0.0).rgb;
		vec3 srr_d = srr_shown(srr_bg);
		vec3 srr_s = clamp(c, 0.0, 1.0);
		float srr_a = ALPHA;
		vec3 srr_t = srr_unshown(clamp({RULE}, vec3(0.0), vec3(1.0)));
		{OUT}
	}
}"""

## The screen read and Godot's tone map both ways for display_shader (the
## filmic curve and its inverse are ObjectLight's, round 706).
const DISPLAY_FN := """
uniform sampler2D srr_screen : hint_screen_texture, filter_nearest;
global uniform vec4 srr_obj_tonemap;
// Round 774 (OURS): how many of the effect's additive layers this one is
// taken to lie over (use_display_blend), 1 for the plain per-layer blend.
uniform float srr_stack = 1.0;
float srr_fx_filmic_raw(float x) {
	return (x * (0.88 * x + 0.1 * 0.6) + 0.2 * 0.01) / (x * (0.88 * x + 0.6) + 0.2 * 0.3) - 0.01 / 0.3;
}
float srr_fx_filmic_inverse(float t, float white) {
	float u = clamp(t, 0.0, 0.999) * srr_fx_filmic_raw(white) + 0.01 / 0.3;
	float a = 0.88 * (u - 1.0);
	float b = 0.6 * (u - 0.1);
	float c = 0.2 * (0.3 * u - 0.01);
	float disc = max(b * b - 4.0 * a * c, 0.0);
	return max((-b - sqrt(disc)) / (2.0 * a), 0.0);
}
// A linear scene value -> the display value the screen shows for it.
vec3 srr_shown(vec3 srr_l) {
	vec3 srr_v = srr_l * srr_obj_tonemap.x;
	if (srr_obj_tonemap.z > 0.5) {
		float srr_w = srr_fx_filmic_raw(srr_obj_tonemap.y);
		srr_v = vec3(srr_fx_filmic_raw(srr_v.r), srr_fx_filmic_raw(srr_v.g), srr_fx_filmic_raw(srr_v.b)) / srr_w;
	}
	return srr_linear_to_srgb(clamp(srr_v, vec3(0.0), vec3(1.0)));
}
// A display value -> the linear scene value the screen shows it for.
vec3 srr_unshown(vec3 srr_v) {
	vec3 srr_l = srr_srgb_to_linear(clamp(srr_v, vec3(0.0), vec3(1.0)));
	if (srr_obj_tonemap.z > 0.5) {
		srr_l = vec3(srr_fx_filmic_inverse(srr_l.r, srr_obj_tonemap.y), srr_fx_filmic_inverse(srr_l.g, srr_obj_tonemap.y), srr_fx_filmic_inverse(srr_l.b, srr_obj_tonemap.y));
	}
	return srr_l / max(srr_obj_tonemap.x, 0.0001);
}
"""

## The glow pass's draw (round 720, AmbientParticles; READ there): every
## node of this effect is drawn with the depth test off, and its particle
## colours' alpha is scaled by the glow alpha. Each node gets its own copy of
## its material, so the alpha is this effect's alone.
func make_glow() -> void:
	var nodes: Array = []
	for d in _draws:
		nodes.append(d[1])
	for l in _links:
		nodes.append(l[1])
	for n in nodes:
		var gi := n as GeometryInstance3D
		var m := gi.material_override as ShaderMaterial
		if m == null:
			continue
		var g := m.duplicate() as ShaderMaterial
		g.shader = glow_shader(m.shader)
		g.set_shader_parameter("glow_alpha", 0)
		gi.material_override = g
		_glow_materials.append(g)
		_glow_swaps.append([gi, m, g])
	_glow_on = true
	set_glow_alpha(0)

var _glow_materials: Array[ShaderMaterial] = []
## How far before the glow something must stand to cover it, (byte - 1); below 0
## nothing does (EfpDisplayPass.GLOW_SEEN). AmbientParticles.attach sets it.
var glow_bias := -1.0
var _glow_swaps: Array = [] # of [GeometryInstance3D, its own material, its glow copy]
var _glow_on := false
var _glow_alpha := -1

## Light Effect off (round 720's review, READ: with the effect manager's
## +0x1a4 at 0, CRTModParticle::FUN_00c81450 draws the effect with the scene,
## depth-tested and at full alpha): the nodes take their own materials back
## and the effect shows. On: the glow copies, at the last glow alpha.
func use_glow(on: bool) -> void:
	if on == _glow_on or _glow_swaps.is_empty():
		return
	_glow_on = on
	for sw in _glow_swaps:
		(sw[0] as GeometryInstance3D).material_override = sw[2] if on else sw[1]
	set_shown((not on) or _glow_alpha > 0)

## The glow alpha, 0..255 (CEFEffect +0x4a): 0 draws nothing
## (CRTModParticle::FUN_00c81130), 255 leaves the colours as they are. Set
## only when it changes (round 720's review).
func set_glow_alpha(a: int) -> void:
	if a == _glow_alpha:
		return
	_glow_alpha = a
	if not _glow_on:
		return
	set_shown(a > 0)
	for m in _glow_materials:
		m.set_shader_parameter("glow_alpha", a)

func set_glow_bias(bias: float) -> void:
	glow_bias = bias
	for m in _glow_materials:
		m.set_shader_parameter("glow_bias", bias)

## Every plate, mesh and link shader with its glow twin (round 720's review:
## the glow shader's first compile cost 75 ms on the main thread as a gate's
## region bound). Returns the shaders, making those not made yet.
static func warm_glow_shaders() -> Array[Shader]:
	var out: Array[Shader] = []
	for i in range(WARM_SLOTS):
		var sh := _warm_slot(i)
		if sh != null:
			out.append(sh)
	return out

static var WARM_CLASSES: Array[String] = ["mix", "add", "add_one", "darken", "other"]
## class x cull x link x (plain, its glow twin, the display twin, its glow twin)
const WARM_SLOTS := 5 * 2 * 2 * 4
static var _warm_at := 0

## The shader of one slot of warm_glow_shaders; null where there is none.
static func _warm_slot(i: int) -> Shader:
	var kind := i % 4
	var link := (i >> 2) % 2 == 1
	var cls := WARM_CLASSES[i >> 4]
	# The display-blended twins the objects' ambient effects draw with (round
	# 722), for the classes plates and meshes use.
	if kind >= 2 and (link or not cls in ["mix", "add", "add_one"] or not VideoOptions.forward_plus_running()):
		return null
	var sh := _shader(cls, (i >> 3) % 2 == 1, link)
	if kind >= 2:
		sh = display_shader(sh)
	return glow_shader(sh) if kind % 2 == 1 else sh

## The next of warm_glow_shaders, its code set and the render server not asked
## yet; null when none is left. Round 1207 (OURS): character select has them
## made on a worker (ShaderWarm), so the world's start finds them made instead
## of making all of them in one frame behind the loading screen.
static func warm_take() -> Shader:
	while _warm_at < WARM_SLOTS:
		var sh := _warm_slot(_warm_at)
		_warm_at += 1
		if sh != null:
			return sh
	return null

## Draws every EFP shader and its glow twin once, as tiny instanced quads in
## front of `camera`, so their pipelines compile behind the loading screen
## (round 720's review; AppearFade.warm's way: they free themselves after a
## few frames). Returns how many it warms.
static func warm(camera: Camera3D) -> int:
	if camera == null:
		return 0
	var node := AppearFade.Warm.new()
	node.name = "EfpWarm"
	var white := Image.create(1, 1, false, Image.FORMAT_RGBA8)
	white.fill(Color.WHITE)
	var tex := ImageTexture.create_from_image(white)
	var quad := QuadMesh.new()
	quad.size = Vector2(0.01, 0.01)
	var shaders := warm_glow_shaders()
	for i in range(shaders.size()):
		var m := ShaderMaterial.new()
		m.shader = shaders[i]
		m.set_shader_parameter("tex", tex)
		var mm := MultiMesh.new()
		mm.transform_format = MultiMesh.TRANSFORM_3D
		mm.use_colors = true
		mm.use_custom_data = true
		mm.mesh = quad
		mm.instance_count = 1
		mm.set_instance_transform(0, Transform3D.IDENTITY)
		mm.set_instance_color(0, Color(1, 1, 1, 0.0))
		mm.set_instance_custom_data(0, Color(0, 0, 1, 1))
		var mmi := MultiMeshInstance3D.new()
		mmi.multimesh = mm
		mmi.material_override = m
		mmi.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
		mmi.position = Vector3(0.002 * i, 0.0, -1.0)
		node.add_child(mmi)
	camera.add_child(node)
	return shaders.size()

## `sh` with the depth test off and the glow alpha applied to the particle
## colour (EFEffect::FUN_00c893f0 at 0x00c8affd: when the effect's alpha is
## not 255, the colour's alpha byte becomes (a x alpha) >> 8). Cached per
## shader. OURS: and covered pixel by pixel by what stands before it
## (GLOW_TEST_FRAGMENT, round 1301).
static func glow_shader(sh: Shader) -> Shader:
	var key := "glow|%d" % sh.get_instance_id()
	if _shaders.has(key):
		return _shaders[key]
	var code := sh.code.replace("render_mode unshaded,", "render_mode unshaded, depth_test_disabled,")
	code = code.replace("uniform int c_op = 4;", GLOW_TEST_DECL + "uniform int glow_alpha = 255;\nuniform int c_op = 4;")
	code = code.replace("\tvec4 d = COLOR;",
		GLOW_TEST_FRAGMENT + "\tvec4 d = COLOR;\n\tif (glow_alpha < 255) d.a = floor(floor(d.a * 255.0 + 0.5) * float(glow_alpha) / 256.0) / 255.0;")
	code = code.replace("\ta *= 1.0 - srr_fog(", "\ta *= srr_seen;\n\ta *= 1.0 - srr_fog(")
	var g := Shader.new()
	g.code = code
	if sh.has_meta(BLEND_CLASS_META):
		g.set_meta(BLEND_CLASS_META, sh.get_meta(BLEND_CLASS_META))
	_shaders[key] = g
	return g

## How many nodes draw.
func draw_count() -> int:
	return _draws.size() + _links.size()

## A Link node's draw: a MeshInstance3D whose ArrayMesh _update_links
## rebuilds from EfpLinks' packed buffers (one Out and two Bufs per node,
## reused every frame). Its texture is the node's first mesh entry's first
## texture (READ, CEFCShape::FUN_00c883d0), bound for every render mode
## (FUN_00cabda0).
static func _add_link(fx: EfpEffect, tp: EfpSim.Tpl, mode: String, load_texture: Callable) -> void:
	var n: EfpReader.EfpNode = tp.node
	var tex: Texture2D = null
	var tname := "(none)"
	if not n.meshes.is_empty():
		var ref: EfpReader.EfpMeshRef = n.meshes[0]
		if not ref.textures.is_empty():
			tname = ref.textures[0]
			tex = load_texture.call(tname)
	if tex == null:
		fx.skipped.append("texture %s" % tname)
		return
	var mi := MeshInstance3D.new()
	mi.mesh = ArrayMesh.new()
	mi.material_override = link_material_for(tex, n.state)
	mi.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
	mi.sorting_offset = draw_order_offset(tp.index)
	# Round 757: not a stored property (the node above's note).
	RenderingServer.instance_set_custom_aabb(mi.get_instance(), DRAW_AABB)
	mi.name = "link_%d" % tp.index
	fx.add_child(mi)
	var kind := 2 if mode == "RenderLinkObj" else (1 if mode == "RenderLinkPipe" else 0)
	fx._link_tpls[tp.index] = fx._links.size()
	fx._links.append([tp.index, mi, mode, EfpLinks.Out.new(), EfpLinks.Buf.new(), EfpLinks.Buf.new(), kind])
	fx._link_boxes.append(DRAW_AABB)
	if mode != "RenderLinkObj":
		fx._has_pipe = true

## OURS: at most this many Link triangles are rebuilt per rendered frame
## across every effect; a node past the budget keeps last frame's strips.
const LINK_TRIS_PER_FRAME := 20000
static var _link_budget_frame := -1
static var _link_budget_left := 0
var _link_tpls: Dictionary = {} # tpl index -> index into _links
## Round 785: each Link node's cull box now (DRAW_AABB, grown to its strip).
var _link_boxes: Array[AABB] = []
var _has_pipe := false
var _link_cam := Transform3D()
var _link_self := Transform3D()
var _link_proj := Projection()
## How many times the Link strips were rebuilt (tests).
var link_updates := 0

## Refills the per-frame Link budget now (benches and tests that rebuild
## many times within one frame).
static func reset_link_budget() -> void:
	_link_budget_frame = -1

## True when a screen-space strip would change without a step: the camera
## or this effect moved, or the projection changed.
func _link_camera_moved() -> bool:
	var cam := get_viewport().get_camera_3d() if is_inside_tree() else null
	if cam == null:
		return false
	var ct := cam.global_transform
	var st := global_transform
	var pr := cam.get_camera_projection()
	if ct.is_equal_approx(_link_cam) and st.is_equal_approx(_link_self) and pr == _link_proj:
		return false
	return true

## The pipe view in this effect's space: [clip Projection, right, up].
## Without a camera (headless), an orthographic view down -Z of the effect's
## own axes (OURS).
func _link_view() -> Array:
	var cam := get_viewport().get_camera_3d() if is_inside_tree() else null
	if cam == null:
		return [Projection.IDENTITY, Vector3.RIGHT, Vector3.UP]
	var gt := global_transform
	_link_cam = cam.global_transform
	_link_self = gt
	_link_proj = cam.get_camera_projection()
	var vp := _link_proj * Projection(cam.get_camera_transform().affine_inverse() * gt)
	var inv := gt.basis.inverse()
	var cb := cam.global_transform.basis.orthonormalized()
	return [vp, inv * cb.x, inv * cb.y]

## Every Link node's strips for this frame (see EfpLinks): one pass over
## the particles finds each emitter's oldest live one (link == null) and
## walks its chain; each node's chains go into one stitched strip.
## Round 763: `native` (the effect's EfpSimNative) hands over its strips, built
## in Rust as the code below builds them (core/efp_links.rs: LinkObj, and the
## pipes of a shared-turn effect), and for any other node its chains, gathered
## as gather_from gathers them (core/efp_out.rs).
func _update_links(native: EfpSimNative = null) -> void:
	if _links.is_empty():
		return
	link_updates += 1
	var frame := Engine.get_process_frames()
	if frame != _link_budget_frame:
		_link_budget_frame = frame
		_link_budget_left = LINK_TRIS_PER_FRAME
	if _link_budget_left <= 0:
		return
	var view := _link_view() if _has_pipe else [Projection.IDENTITY, Vector3.RIGHT, Vector3.UP]
	var vp: Projection = view[0]
	var right: Vector3 = view[1]
	var up: Vector3 = view[2]
	for d in _links:
		(d[3] as EfpLinks.Out).clear()
	var strips: Array = []
	if native != null:
		strips = native.take_strips()
		var ch := native.take_chains()
		var meta: PackedInt32Array = ch.get("meta", PackedInt32Array())
		var pos: PackedVector3Array = ch.get("pos", PackedVector3Array())
		var col: PackedInt64Array = ch.get("col", PackedInt64Array())
		var w: PackedFloat32Array = ch.get("w", PackedFloat32Array())
		var yv: PackedVector3Array = ch.get("y", PackedVector3Array())
		var off := 0
		for k in range(0, meta.size(), 2):
			var cnt: int = meta[k + 1]
			if meta[k] < strips.size() and strips[meta[k]] != null:
				off += cnt
				continue # built natively
			var d: Array = _links[meta[k]]
			var a: EfpLinks.Buf = d[4]
			a.pos = pos.slice(off, off + cnt)
			a.col = col.slice(off, off + cnt)
			a.w = w.slice(off, off + cnt)
			a.y = yv.slice(off, off + cnt)
			a.n = cnt
			off += cnt
			_link_geometry(d, a, vp, right, up)
	else:
		for p in sim.particles:
			if p.link != null:
				continue
			var di: int = _link_tpls.get(p.tpl, -1)
			if di < 0:
				continue
			var d: Array = _links[di]
			var a: EfpLinks.Buf = d[4]
			EfpLinks.gather_from(p, int(d[6]) == 2, a)
			_link_geometry(d, a, vp, right, up)
	for i in _links.size():
		if _link_budget_left <= 0:
			return
		var d: Array = _links[i]
		var out: EfpLinks.Out = d[3]
		var am: ArrayMesh = (d[1] as MeshInstance3D).mesh
		am.clear_surfaces()
		if i < strips.size() and strips[i] != null:
			# The native strip: Out.arrays()' layout, already its drawn length.
			var st: Array = strips[i]
			var nv: int = st[0]
			if nv >= 3:
				var a := []
				a.resize(Mesh.ARRAY_MAX)
				a[Mesh.ARRAY_VERTEX] = st[1]
				a[Mesh.ARRAY_COLOR] = st[2]
				a[Mesh.ARRAY_TEX_UV] = st[3]
				if out.turn:
					a[Mesh.ARRAY_CUSTOM0] = st[4]
					a[Mesh.ARRAY_CUSTOM1] = st[5]
				am.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLE_STRIP, a, [], {}, out.format_flags())
			_link_budget_left -= maxi(nv - 2, 0)
			_fit_link_box(i, out.turn)
			continue
		if out.nv >= 3:
			am.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLE_STRIP, out.arrays(), [], {}, out.format_flags())
		_link_budget_left -= out.triangles()
		_fit_link_box(i, out.turn)

## Round 785: Link node `i`'s cull box: DRAW_AABB, grown to its strip's own
## box (its vertices are where they are drawn, the width included), so a trail
## left far behind is not culled while it shows. A shared-turn pipe widens in
## its vertex shader: it keeps DRAW_AABB. Set only when it changes.
func _fit_link_box(i: int, turn: bool) -> void:
	if i >= _link_boxes.size():
		return
	var mi := _links[i][1] as MeshInstance3D
	var box := DRAW_AABB
	var am := mi.mesh as ArrayMesh
	if not turn and am != null and am.get_surface_count() > 0:
		var mb := am.get_aabb()
		if not DRAW_AABB.encloses(mb) and is_finite(mb.position.x + mb.position.y + mb.position.z + mb.size.x + mb.size.y + mb.size.z):
			box = DRAW_AABB.merge(mb)
	if box != _link_boxes[i]:
		_link_boxes[i] = box
		RenderingServer.instance_set_custom_aabb(mi.get_instance(), box)

## One chain's strip (its points gathered into `a`) into its node's Out, by the
## node's mode.
static func _link_geometry(d: Array, a: EfpLinks.Buf, vp: Projection, right: Vector3, up: Vector3) -> void:
	var out: EfpLinks.Out = d[3]
	match int(d[6]):
		2:
			EfpLinks.obj_ribbon(a, out)
		1:
			var b: EfpLinks.Buf = d[5]
			EfpLinks.spline(a, b)
			if out.turn:
				EfpLinks.pipe_turn(b, out)
			else:
				EfpLinks.pipe_ribbon(b, vp, right, up, out)
		_:
			if out.turn:
				EfpLinks.pipe_turn(a, out)
			else:
				EfpLinks.pipe_ribbon(a, vp, right, up, out)

## Each Link node's live particles, one list per emitter, oldest first:
## the chains _update_links draws (each emitter's list from its head,
## link == null, along next_link; READ, see EfpLinks). `only` limits it to
## those tpl indices. tpl index -> Array of Array[EfpSim.Particle].
static func link_chains(s: EfpSim, only: Dictionary = {}) -> Dictionary:
	var out := {}
	for p in s.particles:
		if p.link != null or (not only.is_empty() and not only.has(p.tpl)):
			continue
		var chain: Array = []
		var q: EfpSim.Particle = p
		while q != null:
			chain.append(q)
			q = q.next_link
		if not out.has(p.tpl):
			out[p.tpl] = []
		(out[p.tpl] as Array).append(chain)
	return out

## Ends the effect now: every particle goes, and the node frees itself
## (READ: the interface's release, see the header).
func stop() -> void:
	loop = false
	if sim != null:
		sim.clear()
	_end()

## Round 785 (READ): the owner lets the effect go the way a skill's
## decoration does -- IDecoSkill::FUN_00a4db00 calls slot 4 with 0
## (CEFEffect::vslot_004: the keep flag +0x49 cleared), and
## CIDecoSkill::vslot_014 goes on updating the effect until slot 0 returns 0,
## then frees it. So a kept effect stops reviving its root particles: they die
## at the end of their life, their children play out, and the effect ends when
## nothing is left -- the aura fades out over its last cycle instead of
## vanishing. FUN_00a4db00 runs for every effect of the decoration from
## FUN_00a4ffe0: a buff's end (FUN_00a53120), a cast cancelled
## (FUN_00a50a00), a cast whose phases are done (FUN_00a534d0). stop() is
## slot 2 (freed at once): the body going.
func release() -> void:
	if is_queued_for_deletion():
		return
	loop = false
	max_life = 0.0
	# The one-shot guard (ONESHOT_MAX_LIFE) counts from here.
	_life = 0.0
	if sim == null or sim.finished():
		_end()

func _end() -> void:
	if is_queued_for_deletion():
		return
	set_process(false)
	effect_finished.emit()
	if auto_free:
		queue_free()

## Keeps the effect on `host` (a body): each frame it takes the frame of the
## host's current skeleton, at `bone`'s position (none / unknown: the
## skeleton's origin) plus `offset`; without a skeleton, the host's origin
## plus `offset`. Its rotation is the skeleton's (OURS, see SkillEffects).
## The effect should be a child of `host`.
## Where the effect is placed in the world: its host's bone plus offset, as
## last placed (round 621: with a host the node itself stays at its anchor,
## so this, not global_position, is where the effect is).
func placed_at() -> Vector3:
	return _placed.origin if _anchored else global_position

## A turn applied at the attach point in the host's frame (round 720: an
## object's particle mod entry with a rotation, AmbientParticles), identity
## for every other effect.
var follow_basis := Basis.IDENTITY
## Placed at the bone's full transform rather than its origin (round 720's
## review: an object's mode-0 particle entry, CRTModParticle::FUN_00c81190
## 0xc811c5..0xc811e0 multiplies the bone's matrix by the world's).
var follow_bone_full := false
## Round 785: a skill row's effect at a named bone (READ: the row parser
## GlobalEffectManager::FUN_00a9d0f0 gives a plain StartBone the placement
## flags 2, '@' 0, '#' 6, '*' 3; IDecoSkill::FUN_00a4a680 keeps the bone's
## rotation -- its matrix times the body's, the model scale taken out -- only
## with flag 2, and resets it to identity without). So `follow_bone_turn`:
## the effect turns with the bone (its offset is still in the body's frame,
## READ: the offset is turned by the body's matrix before the bone's is
## applied, and added to the bone's position); `follow_world_turn` ('@'):
## at the bone, along the world's axes. Neither: the body's turn (no bone,
## 'none', READ: the body's matrix), as before. follow_basis is applied in
## the effect's frame after it (the row's Rotate, FUN_00a4ddc0).
var follow_bone_turn := false
var follow_world_turn := false
## Round 838: a '#' StartBone (placement flags 6). READ, IDecoSkill::
## FUN_00a4ddc0: with flag 4 set it skips FUN_00a4a680 and the Rotate; it
## finds the bone on the object (its renderer's +0x44 by the row's bone),
## turns the OFFSET by the bone's matrix (FUN_00410c30), that point by the
## object's world matrix (FUN_00854e30), and places the effect there with an
## identity turn. So the offset is in the bone's own frame and the effect is
## along the world's axes: the 26 rows that use it are a head attachment's
## two eyes or horn tips (MEASURED, skilleffect.txt).
var follow_bone_point := false
## The effect's own uniform scale on top of its host's (round 734): an
## equipment glow's particle row asks for col 3 / 100 (READ: CRTModParticle
## +0xc0, handed each placement to CEFEffect::vslot_010, which sets the
## effect's scale). 1 for every other effect.
var effect_scale := 1.0

## Round 900: the file's own scale, its header f32 (file_scale_of).
## READ (sro_client.exe):
## - the loader (FUN_00cb8d70, docs/protocol/EFP_FORMAT.md) keeps the f32
##   of a "0012" or later file at the stored effect's +0x264, which
##   CEFStoredEffect::vslot_002 (c:0xcb8890) starts at 1.0;
## - CEFEffect::vslot_005 (c:0xcab470), the effect's init, starts the
##   effect's scale (+0x1c8, +0x1cc, +0x1d0) at it, and vslot_010
##   (c:0xcaa0b0), a scale asked for, stores the asked value times it;
## - the draw (FUN_00cabda0) sets that scale as the world matrix, so every
##   particle's position and size is drawn times it.
## MEASURED (Particles.pk2, round 900's census of the f32):
## 2,011 files carry the f32; 571 of them hold 1, the rest 0.005 to 850,
## e.g. the Free PvP mark `system\freebattle_red_keep.efp` 0.3 (30-unit
## plates), `system\avatar_earthspirit_m_head.efp` 0.005 (199-unit
## plates), `system\item_ch_bow_12.efp` 31.25 (1-unit plates).
## Applied where the caller takes it (effect_scale = file_scale x its
## own): AuraModel's ambient effects (round 900). Every other path still
## draws a file at 1 (OPEN: the same rule holds for every effect).
var file_scale := 1.0

## A decoded file's own scale (file_scale): its header f32 from version
## "0012" on; 1 for an older file, and for a value that is not a positive
## finite number (none in retail, MEASURED).
static func file_scale_of(f: EfpReader.EfpFile) -> float:
	if f == null or f.version < "0012":
		return 1.0
	var s := f.header_0012
	if not (s > 0.0) or is_inf(s) or is_nan(s):
		return 1.0
	return s

func follow_host(host: Node3D, bone: String, offset: Vector3) -> void:
	_follow_host = host
	_follow_bone_name = bone.strip_edges()
	_follow_offset = offset
	_follow_skel = null
	_place()

## The skeleton now carrying the host, re-found when the old one goes.
func _skeleton() -> Skeleton3D:
	if _follow_skel != null and is_instance_valid(_follow_skel) and not _follow_skel.is_queued_for_deletion() \
			and _follow_skel.is_inside_tree():
		return _follow_skel
	_follow_skel = SkillEffects.skeleton_of(_follow_host)
	_follow_bone = -1
	var b := _bone_name()
	if _follow_skel != null and b != "" and b.to_lower() != "none" and b != "*":
		_follow_bone = _follow_skel.find_bone(b)
	return _follow_skel

## The row's bone name without its '@' (round 785: the bone at the world's
## axes, READ) or '#' (round 838: the offset in the bone's frame, READ)
## prefix.
func _bone_name() -> String:
	var b := _follow_bone_name.strip_edges()
	if b.begins_with("@") or b.begins_with("#"):
		b = b.substr(1)
	return b

## The mount the host rides, or null (round 796, `mounts`).
func _mount() -> Node3D:
	if mounts.is_empty() or _follow_host == null:
		return null
	var m = mounts.get(_follow_host.get_instance_id())
	if m == null or not is_instance_valid(m) or not (m as Node3D).is_inside_tree():
		return null
	return m

## Whether the row names no bone: "", "none" or "*" (the '#' form names
## another object's, '@' and a plain name one of the host's).
func _no_bone() -> bool:
	var b := _follow_bone_name.strip_edges()
	return b == "" or b.to_lower() == "none" or b == "*"

## The row's bone on a mount's skeleton, -1 when it has none.
func _mount_bone_of(mskel: Skeleton3D) -> int:
	if _mount_skel != mskel:
		_mount_skel = mskel
		_mount_bone = mskel.find_bone(_bone_name())
	return _mount_bone

## Places the effect on its host and hands the placement to the
## simulation (round 621, follow levels). Returns whether anything moved,
## so the caller redraws.
##
## The effect simulates in a space that does NOT move with its host -- as
## retail's does, in world units over the effect's scale (READ: the world
## matrix FUN_00cabda0 sets is scale only) -- and the host's motion reaches
## the simulation as the effect's placement (EfpSim.set_origin), which each
## node follows or not by its levels. This node is pinned (top_level) at an
## anchor whose basis is the host's SCALE only (its handedness kept, its
## facing not), so space-0 commands point along world axes and the facing
## arrives as the effect's rotation, as retail's SetMatrix hands it
## (CEFEffect::vslot_007). The anchor re-centres (EfpSim.shift) once the
## host is ANCHOR_RECENTRE away (OURS; invisible). A move of any size is
## motion (round 786, READ: see shift_effects); a zone change's frame is
## moved by shift_effects, not here.
##
## Round 785: `step_due` -- this frame's advance will step -- leaves the
## placement to that step (EfpSim.set_origin), one follow a frame as retail.
func _place(step_due: bool = false) -> bool:
	if _follow_host == null or not is_instance_valid(_follow_host):
		return false
	if not is_inside_tree():
		return false
	var skel := _skeleton()
	var placed: Transform3D
	var mount := _mount()
	var mskel: Skeleton3D = null
	if mount != null:
		mskel = SkillEffects.skeleton_of(mount)
		if mskel != null and not mskel.is_inside_tree():
			mskel = null
	if _follow_bone_name == "*":
		# The rider's overhead point, even if the row has zero offset.
		var frame := skel.global_transform if skel != null and skel.is_inside_tree() else _follow_host.global_transform
		placed = frame * Transform3D(follow_basis, AuraModel.star_offset(_follow_host, _follow_offset))
	elif mount != null and _no_bone() and _follow_offset == Vector3.ZERO:
		# Round 796 (READ, see `mounts`): the mount's frame, at its feet.
		placed = (mskel.global_transform if mskel != null else mount.global_transform) * Transform3D(follow_basis, Vector3.ZERO)
	elif mskel != null and _follow_bone < 0 and not _no_bone() and _mount_bone_of(mskel) >= 0:
		# A bone the rider lacks, on the mount (the same three cases below).
		var at := _follow_offset
		var pose := mskel.get_bone_global_pose(_mount_bone)
		if follow_bone_point:
			var gm := mskel.global_transform
			placed = Transform3D(scale_basis(gm.basis), gm * (pose * at))
		elif follow_bone_full:
			placed = mskel.global_transform * pose * Transform3D(follow_basis, at)
		elif follow_bone_turn or follow_world_turn:
			var g := mskel.global_transform
			var b := g.basis * pose.basis.orthonormalized() if follow_bone_turn else scale_basis(g.basis)
			placed = Transform3D(b * follow_basis, g * (pose.origin + at))
		else:
			placed = mskel.global_transform * Transform3D(follow_basis, at + pose.origin)
	elif skel != null and skel.is_inside_tree():
		var at := _follow_offset
		if follow_bone_point and _follow_bone >= 0:
			# Round 838 (READ, see follow_bone_point): the offset through the
			# bone's matrix, then the body's; the world's axes.
			var gp := skel.global_transform
			placed = Transform3D(scale_basis(gp.basis), gp * (skel.get_bone_global_pose(_follow_bone) * at))
		elif follow_bone_full and _follow_bone >= 0:
			placed = skel.global_transform * skel.get_bone_global_pose(_follow_bone) * Transform3D(follow_basis, at)
		elif (follow_bone_turn or follow_world_turn) and _follow_bone >= 0:
			# Round 785 (READ, see follow_bone_turn): the bone's position plus
			# the offset in the body's frame; the bone's turn (or the world's)
			# at the body's scale, then the row's own turn.
			var g := skel.global_transform
			var pose := skel.get_bone_global_pose(_follow_bone)
			var b := g.basis * pose.basis.orthonormalized() if follow_bone_turn else scale_basis(g.basis)
			placed = Transform3D(b * follow_basis, g * (pose.origin + at))
		else:
			if _follow_bone >= 0:
				at += skel.get_bone_global_pose(_follow_bone).origin
			placed = skel.global_transform * Transform3D(follow_basis, at)
	elif _follow_host.is_inside_tree():
		# No skeleton yet: the host's own frame, never a bare world position
		# (review: this node is top_level once anchored).
		placed = _follow_host.global_transform * Transform3D(follow_basis, _follow_offset)
	else:
		return false
	_placed = placed
	var redraw := false
	if not _anchored:
		_anchored = true
		_anchor = Transform3D(scale_basis(placed.basis) * effect_scale, placed.origin)
		top_level = true
	var e := _anchor.affine_inverse() * placed
	if before_786 and e.origin.length() > ANCHOR_JUMP and sim != null:
		# QA only (OPENSRO_QA_FX_BEFORE786): rounds 621-785's jump, a move of
		# more than ANCHOR_JUMP in one frame carried the whole effect along.
		sim.shift(sim.origin())
		_anchor.origin = placed.origin
		e = _anchor.affine_inverse() * placed
		redraw = true
	elif e.origin.length() > ANCHOR_RECENTRE and sim != null:
		sim.shift(e.origin)
		_anchor.origin = placed.origin
		e = _anchor.affine_inverse() * placed
		redraw = true
	global_transform = _anchor
	if sim == null:
		return redraw
	return sim.set_origin(e.origin, e.basis.orthonormalized(), step_due) or redraw

## Round 786 (READ): what the original does to its effects when the world's
## coordinate frame moves, and while a zone loads. The user's report: after a
## gate teleport from Donwhang to Jangan the auras' particles floated off the
## body and some flew away.
##
## - Retail's world is drawn in a frame centred on the player's region, as
##   this client's grid is built in its zone's frame (round 570). When the
##   player's position update puts it in another region (CICPlayer slot 37,
##   0x009d5900), the map works out the offset between the old region and
##   the new (its slot 7, +0x1c, into a vector), makes the new region the
##   centre (slot 1), and hands that vector to EVERY object in the object
##   list (DAT_00ec4b84) through the object's slot 14 (+0x38): CIObject's
##   (GlobalDataManager::FUN_009c4230) passes it to the object's renderer
##   (+0x9c -> +4, slot 11: CCompChar::FUN_00c2a980, which hands it to each
##   particle mod's effect, CRTModParticle::FUN_00c81150), and CICharactor's
##   (GlobalDataManager::FUN_009cd390) also to each skill decoration it holds
##   (+0x288; CIDecoSkill::vslot_016, 0x00a4fdb0, each effect of its list).
##   Each effect takes it through IEasyFxEffect slot 6 (CEFEffect::vslot_006,
##   0x00ca9f20): the vector is ADDED to the effect's placement (-0x90) and
##   its old placement (-0x19c), and CEFEffect::FUN_00c865a0 adds it to every
##   particle's position (+0x1b0) and old position (+0xa4), node by node. So
##   a change of frame moves every effect whole: no particle sees it as
##   motion. Into a dungeon (the new region's bit 0x8000) the offset stays
##   zero (READ, the same function); out of one, what slot 7 gives is OPEN.
##   shift_effects is that shift; World3D._on_change_zone_result hands it the
##   offset between the old zone's frame and the new one's.
## - While the loading screen is up the world is neither updated nor drawn
##   (READ, round 785: CPSMission::vslot_012, 0x0084c300, returns while
##   +0xe4 is set), so the arrival reaches an effect as ONE placement, the
##   first after the screen goes. `world_paused` holds the effects that place
##   themselves (their _process) for the zone change's whole arrival
##   (OURS in scope: EquipFx's masters and a dungeon's ambient effects,
##   stepped in batches and placed rigidly or not at all, keep stepping).
## - A placement is stored as given (CEFEffect::vslot_007, 0x00caa020, and
##   vslot_008, 0x00ca9460: no distance test), so a move of any size is
##   motion. Rounds 621-785 carried a move of more than ANCHOR_JUMP (400,
##   OURS) whole instead; this client's zone frames made a gate teleport a
##   move of 141 units (Donwhang's gate point to Jangan's, MEASURED), under
##   it, so every particle that does not follow (u6 = 0) was left where the
##   body had stood, and a follower of an ancestor that died on that frame
##   carried the whole move on (round 785's frozen move): the user's report.
##   With the frame's shift the arrival is the true move, about 30,000 units
##   from Donwhang's gate to Jangan's; what does not follow is left there,
##   as in retail.
##
## What differs (OURS): the shift moves the effect's node, so a dead
## ancestor a live particle still follows moves with it; retail's walk
## (FUN_00c865a0) reaches only the particles in the nodes' lists.

## Rounds 621-785's carry of a large one-frame move (QA before-renders only,
## OPENSRO_QA_FX_BEFORE786).
const ANCHOR_JUMP := 400.0
## QA (OPENSRO_QA_FX_BEFORE786=1): this client as rounds 621-785 left it --
## no frame shift, no pause while a zone loads, a jump past ANCHOR_JUMP
## carried -- for a before/after render from one build.
static var before_786 := OS.get_environment("OPENSRO_QA_FX_BEFORE786") != ""
## Held while a zone change's arrival is laid out (see above).
static var world_paused := false

## The effects under `root` placed in the world now (anchored): the ones a
## change of frame must move (shift_effects). Taken before the change, so
## effects made in the new frame are not moved.
static func placed_under(root: Node) -> Array:
	var out: Array = []
	if root == null or not is_instance_valid(root):
		return out
	for n in root.find_children("*", "EfpEffect", true, false):
		var fx := n as EfpEffect
		if fx != null and fx._anchored and not fx.is_queued_for_deletion():
			out.append(fx)
	return out

## Moves each effect of `effects` whole by `by` (world units): its anchor --
## and so every particle, which lives in the anchor's space -- and its last
## placement (READ: CEFEffect::vslot_006, see above). Returns how many moved.
static func shift_effects(effects: Array, by: Vector3) -> int:
	if before_786 or by == Vector3.ZERO:
		return 0
	var n := 0
	for v in effects:
		if not is_instance_valid(v):
			continue
		var fx := v as EfpEffect
		if fx == null or not fx._anchored or fx.is_queued_for_deletion():
			continue
		fx._anchor.origin += by
		fx._placed.origin += by
		fx.global_transform = fx._anchor
		n += 1
	return n

## Holds (true) or releases the effects that place themselves while a zone
## loads (see above).
static func pause_world(on: bool) -> void:
	world_paused = on and not before_786

## A basis's scale alone, its handedness kept (a mirrored basis keeps a
## negative Z), its rotation dropped.
static func scale_basis(b: Basis) -> Basis:
	var sc := Vector3(b.x.length(), b.y.length(), b.z.length())
	if b.determinant() < 0.0:
		sc.z = -sc.z
	return Basis.from_scale(sc)

## Round 786 (the second report): an effect on a host is placed -- and its
## follow pass run -- once per physics tick, the frame its body moves on.
##
## READ: the original places a following effect once a frame and runs one
## follow pass a frame (round 785: CIDecoSkill::vslot_014 0x00a503f0 ->
## IDecoSkill::FUN_00a4ddc0 -> CEFEffect::vslot_007 0x00caa020 each frame;
## the update's pass, CEFUpdater::vslot_002 0x00c85f20, or the draw's,
## EFEffect::FUN_00c863a0 from FUN_00cabda0, gated on the placement flag
## +0x28b), and its body moves every one of those frames. A particle that
## follows a dead ancestor adds that ancestor's last per-pass move on every
## later pass (0x00c85f20: `pos += A.pos - A.old`, no alive test; the dead
## particle is kept by the reference its child emitters hold: owner +1 at
## 0x00c86d54, emitter +1 per particle at 0x00c8875e, both released only by
## CEFGroup::vslot_002 0x00c879f0 / CEFElement::vslot_002 0x00c87aa0), so it
## goes on at the body's speed when its ancestor died.
## This client moves the player on its physics ticks (World3D._physics_process,
## 60 a second) and placed its effects every rendered frame: at 144 frames a
## second most frames saw no move, a few saw a whole tick's, so a dead
## ancestor's last move was 0 (its followers stopped: a trail) or a tick's
## move added every frame (2.4 times the body's speed: flying ahead).
## MEASURED (efp_probe.gd --drift, 144 fps, 50 a second straight on):
## fire_gigongta_keep_e +14.6 past its spread with a body moved every frame,
## +61.3 with one moved on 60 Hz ticks, +14.4 placed on those ticks.
## OURS: the tick is this client's stand-in for the original's frame; a
## frame with no tick only redraws for the camera (a billboard's turn).
## Round 786 (third report), corrected: the dead ancestor is NOT frozen. A
## death unlinks a particle from the draw, executor and emitter lists only;
## it stays in its node's motion list (updater +0xb0) until released, and
## the motion passes walk that list with no dead test, so a held dead
## particle keeps following its own ancestors (READ, EfpSim "Dead
## ancestors"). Its followers therefore carry the body's motion, not a
## frozen move, and a frame with no move carries them nothing: with the
## corrected rule the gate no longer changes where orphans are drawn (it
## stays, OURS: fewer placements).
var _tick_frame := -1
var _tick_delta := 0.0
## On while a world moves its bodies on physics ticks (World3D sets it; off
## for a tool or a test that drives _process by hand, which places on every
## call as before).
static var tick_gate := false
## The tick counter (Engine.get_physics_frames unless a tool sets its own).
static var tick_of: Callable = Callable()

## A world taking (true) or giving up (false) the tick gate; on while any
## world holds it (a reconnect's two worlds overlap).
static var _tick_gate_users := 0
## QA (OPENSRO_QA_FX_NOGATE=1): no tick gate in the world -- an effect placed
## every rendered frame, as before round 786 -- for a before measurement.
static var gate_off := OS.get_environment("OPENSRO_QA_FX_NOGATE") != ""
static func gate_ticks(on: bool) -> void:
	_tick_gate_users = maxi(_tick_gate_users + (1 if on else -1), 0)
	tick_gate = _tick_gate_users > 0 and not gate_off

static func _tick_now() -> int:
	return int(tick_of.call()) if tick_of.is_valid() else Engine.get_physics_frames()

func _process(delta: float) -> void:
	if sim == null or world_paused or night_held():
		# Round 786 (READ): nothing is updated while a zone loads (pause_world).
		return
	if tick_gate and _follow_host != null and not static_host:
		_tick_delta += delta
		var tick := _tick_now()
		if tick == _tick_frame and _anchored:
			# No body frame since the last placement: the camera's redraw only.
			_pending_moved = false
			_pending_steps = 0
			step_post()
			return
		_tick_frame = tick
		delta = _tick_delta
		_tick_delta = 0.0
	if profile and FrameSplit.on:
		var t := Time.get_ticks_usec()
		_process_effect(delta)
		FrameSplit.add("fx_effects", Time.get_ticks_usec() - t)
		FrameSplit.add("fx_effect_calls", 1)
		return
	_process_effect(delta)

func _process_effect(delta: float) -> void:
	if not step_pre(delta):
		return
	step_sim(delta)
	step_post()

## Round 759: _process_effect in three parts, so a driver (EquipFx) can step
## many effects' simulations at once on WorkerThreadPool (EfpSimBatch): the
## placement before and the draws after touch nodes and run on the main
## thread; step_sim touches only the EfpSim (pure data) and this effect's own
## fields. False when the effect stopped.
var _pending_moved := false
var _pending_steps := 0
var _pending_sim_usec := 0

## Round 774: a host that never moves (a dungeon's rooms and objects):
## once anchored the effect is not placed again each step -- the placement
## would find it where it was.
var static_host := false
## Round 774: taken out by its owner's culling (World3D._cull_dungeon_effects:
## a dungeon's far effects). Not `visible`: a glow effect hides itself while
## its glow alpha is 0 (set_glow_alpha) and fades in only when the glow pass
## sees it, so the pass must not take a hidden glow for a culled one.
var culled := false

## Round 806: a night-only effect (a `.bsr` particle entry whose byte +0x51
## has bit 0; AmbientParticles.attach marks it). READ (docs/protocol/
## night_lights.md): CRTModParticle::FUN_00c81450 tests the bit (0xc81493)
## and, while the effect manager's night flag (+0x1a8) is clear, returns
## before it places (0xc81190), steps (0xc80ff0) or draws the effect; the
## glow pass skips it too (FUN_00c43100, 0xc431f7 and 0xc43586). The step
## hands the effect the frame's own time (0xbc1100), so a held effect is
## frozen, not caught up: it goes on from where it stood the next night.
var night_only := false
## The night flag (World3D sets it from the clock, GameClock.is_night_phase).
static var night := false
## The group of every night-only effect, told when the flag changes.
const NIGHT_GROUP := &"opensro_night_fx"
## Whether its owner shows it (set_shown), before the night flag's say.
var _shown := true

## Marks this effect night-only (see night_only) and applies the flag now.
func mark_night_only() -> void:
	night_only = true
	add_to_group(NIGHT_GROUP)
	_apply_shown()

## Whether the night flag holds it: night-only, and not night.
func night_held() -> bool:
	return night_only and not night

## Its owner's show or hide (a culler's, the glow fade's), which a night-only
## effect obeys only at night.
func set_shown(on: bool) -> void:
	_shown = on
	_apply_shown()

## Round 810: the effect's alpha, 0..255, as its owner sets it (READ: a skill
## decoration's fading copies hand theirs to the effect each frame,
## FUN_00a48760 -> slot 0x24, and EFEffect::FUN_00c893f0 at 0x00c8affd scales
## each particle colour's alpha byte by it, (a x alpha) >> 8). OURS: drawn
## as every node's GeometryInstance3D.transparency (1 - alpha / 255), which
## Godot passes to the shader as ALPHA's starting value; SHADER_TEMPLATE
## multiplies its alpha by that (a node's transparency alone does nothing
## to a shader that sets ALPHA, MEASURED in round 810's first render). It
## scales the stage's alpha, not the particle colour's before the stage, and
## a ONE/ONE ("add_one") node, which retail's alpha leaves as it is, dims too.
var alpha := 255

func set_alpha(a: int) -> void:
	a = clampi(a, 0, 255)
	if a == alpha:
		return
	alpha = a
	var t := 1.0 - float(a) / 255.0
	for d in _draws:
		(d[1] as GeometryInstance3D).transparency = t
	for l in _links:
		(l[1] as GeometryInstance3D).transparency = t

func _apply_shown() -> void:
	var v := _shown and not night_held()
	if visible != v:
		visible = v

## The flag changed (set_night): every night-only effect shows or hides.
func _night_changed() -> void:
	_apply_shown()

## Sets the night flag and tells every night-only effect in `tree`.
static func set_night(on: bool, tree: SceneTree) -> void:
	if on == night:
		return
	night = on
	if tree != null:
		tree.call_group(NIGHT_GROUP, &"_night_changed")

func step_pre(delta: float) -> bool:
	if night_held():
		return false
	_life += delta
	if max_life > 0.0 and _life >= max_life and loop:
		# OURS guard (a loop nobody ended): let go as its owner would (round 785).
		release()
		if is_queued_for_deletion():
			return false
	if static_host and _anchored:
		_pending_moved = false
		return true
	var t0 := Time.get_ticks_usec() if profile else 0
	_pending_moved = _place(sim != null and sim.step_due(delta))
	if profile:
		prof["place"] += Time.get_ticks_usec() - t0
	return true

## Any thread: the simulation's frames for `delta` (its time kept here, not
## in the shared `prof`, which step_post adds it to).
func step_sim(delta: float) -> void:
	var t1 := Time.get_ticks_usec() if profile else 0
	_pending_steps = sim.advance(delta)
	_pending_sim_usec = Time.get_ticks_usec() - t1 if profile else 0

func step_post() -> void:
	var moved := _pending_moved
	var stepped := _pending_steps
	if profile:
		prof["sim"] += _pending_sim_usec
		prof["calls"] += 1
		prof["moved"] += 1 if moved else 0
		prof["steps"] += stepped
	# Finished -- nothing alive, no emitter spawning -- ends the effect, kept
	# or not (READ: CRTModParticle::FUN_00c80ff0 releases the effect when
	# CEFEffect::vslot_000 returns 0; round 620's restart of a finished kept
	# effect blinked every aura out once a cycle, round 623). A kept effect
	# does not finish: its root particles never die.
	if sim.finished():
		if loop and sim.dropped > 0:
			# OURS (round 623's review): the budget refused the kept effect's
			# root, so there is nothing to revive. Retail has no budget; a
			# kept aura retries its root each frame until the budget has room
			# rather than being lost for the rest of the buff.
			sim.restart()
		else:
			_end()
			return
	# OURS guard (round 623's review): a one-shot that never finishes by
	# itself. Retail hands a finished-with one-shot (keep 0) to its body's
	# list of leftover effects (CRTModParticle::FUN_00c80f60 ->
	# FUN_00c31f80), updates it there every frame and drops it only when it
	# finishes (CObjRendererVS::FUN_00c2a700) or the whole list is released
	# (FUN_00c2a670: the body's destructor FUN_00c323e0, and
	# CCompChar::FUN_00c33230 / FUN_00c33430 on an update whose third
	# argument is 0 -- what that argument means is OPEN). So retail plays
	# such an effect until its body goes; this client frees it with its
	# body too (the effect is the body's child) and ends it after
	# ONESHOT_MAX_LIFE besides, because a player's body lives all session.
	if not loop and _life >= ONESHOT_MAX_LIFE:
		stop()
		return
	# The MultiMeshes change only when the simulation stepped -- or, for a
	# billboarded node, when the camera turned (else it would lag the view).
	# (Round 621: also when the host moved the effect, whose followers the
	# placement pass moved this frame, or the space re-centred.)
	# (Round 785: also when a frame without a step ran the follow pass for a
	# particle following a dead ancestor, EfpSim.take_pass_moved; round 786:
	# never -- a still frame's pass moves nothing now.)
	if sim.take_pass_moved():
		moved = true
	var need_draws := stepped > 0 or moved or (_has_billboard and _camera_turned())
	# The Link strips likewise: after a step, or when the camera or the
	# effect moved for a screen-space pipe (round 621's review follow-up).
	var need_links := not _links.is_empty() and (stepped > 0 or moved or (_has_pipe and _link_camera_moved()))
	if (need_draws or need_links) and sim is EfpSimNative and (sim as EfpSimNative).is_native():
		# Round 763: the native simulation's buffers and chains -- built by the
		# batch on the thread that stepped it, or here when nothing stepped
		# (the camera turned) -- handed over in bulk.
		var ns := sim as EfpSimNative
		var t4 := Time.get_ticks_usec() if profile else 0
		if stepped <= 0 or not ns.fresh():
			ns.build_outputs(native_cam_rot(true))
		if need_draws:
			_apply_native_draws(ns)
		var t5 := Time.get_ticks_usec() if profile else 0
		if need_links:
			_update_links(ns)
		if profile:
			prof["draws"] += t5 - t4
			prof["draw_calls"] += 1
			prof["links"] += Time.get_ticks_usec() - t5
	else:
		if need_draws:
			var t3 := Time.get_ticks_usec() if profile else 0
			_update_draws()
			if profile:
				prof["draws"] += Time.get_ticks_usec() - t3
				prof["draw_calls"] += 1
		if need_links:
			var t6 := Time.get_ticks_usec() if profile else 0
			_update_links()
			if profile:
				prof["links"] += Time.get_ticks_usec() - t6
	if stepped > 0 and _qa_log():
		print("QA FXLOG %s frame %d particles %d drawn %d" % [path, sim.age, sim.count(), drawn_particles()])

## Round 734: per-part timings of every effect's _process, microseconds,
## while `profile` is set (QA and tools only; off by default).
static var profile := false
static var prof := {"place": 0, "sim": 0, "draws": 0, "calls": 0, "moved": 0, "steps": 0, "draw_calls": 0, "links": 0}

## OPENSRO_QA_FXLOG=1 (round 623): every effect prints its particle and
## drawn counts after each simulation frame, so a render's frames can be
## matched to what was drawn.
static var _qa_log_state := -1
static func _qa_log() -> bool:
	if _qa_log_state < 0:
		_qa_log_state = 1 if OS.get_environment("OPENSRO_QA_FXLOG") != "" else 0
	return _qa_log_state == 1

## The particles this effect draws now: its drawn nodes' MultiMesh instances
## plus the live particles of its Link nodes.
func drawn_particles() -> int:
	var n := 0
	if sim is EfpSimNative and (sim as EfpSimNative).is_native():
		# Round 763: the native draws set the RenderingServer's visible counts
		# directly; the counts are the native side's.
		for c in (sim as EfpSimNative).draw_counts():
			n += c
	else:
		for d in _draws:
			n += (d[1] as MultiMeshInstance3D).multimesh.visible_instance_count
	if not _links.is_empty():
		if sim is EfpSimNative and (sim as EfpSimNative).is_native():
			n += (sim as EfpSimNative).count_tpls(PackedInt32Array(_link_tpls.keys()))
		else:
			for p in sim.particles:
				if _link_tpls.has(p.tpl):
					n += 1
	return n

## The world-space box of the drawn particles' centres (the QA log, round
## 722), or an empty AABB at the effect when none is drawn.
func particle_extent() -> AABB:
	var out := AABB(global_position, Vector3.ZERO)
	var first := true
	for d in _draws:
		var mmi := d[1] as MultiMeshInstance3D
		var mm := mmi.multimesh
		for i in range(mm.visible_instance_count if mm.visible_instance_count >= 0 else mm.instance_count):
			var at := mmi.global_transform * mm.get_instance_transform(i).origin
			if first:
				out = AABB(at, Vector3.ZERO)
				first = false
			else:
				out = out.expand(at)
	return out

## The largest drawn particle's size in the world (round 900, QA): the
## longest axis of its instance's basis in the world, 0 when none is drawn.
func particle_size_max() -> float:
	var out := 0.0
	for d in _draws:
		var mmi := d[1] as MultiMeshInstance3D
		var mm := mmi.multimesh
		for i in range(mm.visible_instance_count if mm.visible_instance_count >= 0 else mm.instance_count):
			var bs := mmi.global_transform.basis * mm.get_instance_transform(i).basis
			out = maxf(out, maxf(bs.x.length(), maxf(bs.y.length(), bs.z.length())))
	return out

func _exit_tree() -> void:
	if sim != null:
		sim.clear()

func _camera_turned() -> bool:
	var cam := get_viewport().get_camera_3d() if is_inside_tree() else null
	if cam == null:
		return false
	var b := cam.global_transform.basis
	if b.is_equal_approx(_last_cam):
		return false
	_last_cam = b
	return true

## Round 741: an effect simulated once and drawn at many hosts, each turned
## by its own bone (EquipFx). The effect's frame turns with the host --
## CRTModParticle::FUN_00c81190 (READ) hands the effect the bone's whole
## matrix times the world's (`0xc811c5`: the bone object's +0x80 -> +0x40
## matrix, multiplied by the owner's world matrix through `0x55ebd0`), then
## CEFEffect::vslot_007 makes that the effect's placement -- so a holder's
## transform carries the bone's rotation. A billboard, though, must face the
## camera whatever the holder's turn, and the instances are shared: so for
## every ViewBillboard / ViewYBillboard plate or mesh node this switches the
## node to a shader that builds the billboard itself (OURS, the same READ
## basis: the camera's right, up -- or world up for YBillboard -- and look,
## EFP_FORMAT.md "Drawing"). The instance then carries only the particle's
## scale (its basis) and position, and its custom data the shape's rotation
## as a quaternion; the shader takes the scale from the instance matrix's
## column lengths (times the holder's uniform scale, which is in them too),
## turns the plate by the shape, lays it on the camera's axes and puts it at
## the instance's turned position. A negative particle scale would lose its
## sign there (none in the 16 enchant files: MEASURED, round 741).
##
## A node with a TextureSlide keeps the old path (its custom data is the UV
## rectangle), and with it the old fault: its billboards turn with the
## holder. No node of the 16 enchant files has one (MEASURED, round 741).
## Call once, after the effect is built.
func use_shared_turn() -> void:
	_has_billboard = false
	for d in _draws:
		var view := String(d[2])
		if view != "ViewBillboard" and view != "ViewYBillboard":
			continue
		if _slides(int(d[0])):
			_has_billboard = true
			continue
		var mmi := d[1] as MultiMeshInstance3D
		var m := mmi.material_override as ShaderMaterial
		if m == null or m.shader == null:
			_has_billboard = true
			continue
		var key := "%d|%s" % [m.get_instance_id(), view]
		if not _turn_materials.has(key):
			var c := m.duplicate() as ShaderMaterial
			c.shader = turn_shader(m.shader, view == "ViewYBillboard")
			_turn_materials[key] = c
		mmi.material_override = _turn_materials[key]
		while d.size() < 4:
			d.append(false)
		d[3] = true
	# The pipes (LinkPipe, LinkDPipe): their side is the camera's, so the
	# shader builds it per holder (EfpLinks.pipe_turn). LinkObj's side is the
	# particle's own Y axis (READ), which turns with the holder as it should.
	_has_pipe = false
	for l in _links:
		if int(l[6]) == 2:
			continue
		var mi := l[1] as MeshInstance3D
		var m := mi.material_override as ShaderMaterial
		if m == null or m.shader == null:
			_has_pipe = true
			continue
		var key := "%d|pipe" % m.get_instance_id()
		if not _turn_materials.has(key):
			var c := m.duplicate() as ShaderMaterial
			c.shader = pipe_turn_shader(m.shader)
			_turn_materials[key] = c
		mi.material_override = _turn_materials[key]
		(l[3] as EfpLinks.Out).turn = true
	shared_turn = true

## A shared-turn instance's custom data: the shape's rotation as a
## quaternion (x, y, z, w); its transform is the particle's scale and position.
static func turn_custom(p: EfpSim.Particle) -> Color:
	var q := p.shape.orthonormalized().get_rotation_quaternion()
	return Color(q.x, q.y, q.z, q.w)

## Whether use_shared_turn ran.
var shared_turn := false
static var _turn_materials: Dictionary = {} # "material id|view" -> ShaderMaterial

## Whether template node `tpl_index` runs a TextureSlide (its instances then
## carry their UV rectangle).
func _slides(tpl_index: int) -> bool:
	if sim == null or sim.template == null or tpl_index < 0 or tpl_index >= sim.template.tpls.size():
		return true
	for frame in sim.template.tpls[tpl_index].schedule:
		if frame is Array:
			for c in frame:
				if c is Array and not (c as Array).is_empty() and int(c[0]) == EfpSim.K_SLIDE:
					return true
	return false

## The billboard as the vertex shader builds it for a shared-turn node (see
## use_shared_turn): scale, then shape, then the view basis -- the camera's
## right, up (world up for YBillboard, READ) and look (-back, EfpEffect's
## view_basis) -- then the instance's position in the world.
const TURN_VERTEX := """void vertex() {
	vec3 srr_sc = vec3(length(MODEL_MATRIX[0].xyz), length(MODEL_MATRIX[1].xyz), length(MODEL_MATRIX[2].xyz));
	vec4 srr_q = INSTANCE_CUSTOM;
	vec3 srr_v = VERTEX * srr_sc;
	srr_v = srr_v + 2.0 * cross(srr_q.xyz, cross(srr_q.xyz, srr_v) + srr_q.w * srr_v);
	vec3 srr_up = {UP};
	vec3 srr_w = MODEL_MATRIX[3].xyz + INV_VIEW_MATRIX[0].xyz * srr_v.x + srr_up * srr_v.y - INV_VIEW_MATRIX[2].xyz * srr_v.z;
	VERTEX = (VIEW_MATRIX * vec4(srr_w, 1.0)).xyz;
	NORMAL = vec3(0.0, 0.0, 1.0);
}
"""

## A shared-turn pipe's vertex stage (EfpLinks.pipe_turn): the point's two
## neighbours (CUSTOM0.xyz, CUSTOM1.xyz) projected to normalised device
## coordinates by the camera drawing this holder, d = previous - next, and the
## side right * d.y - up * d.x (READ, EFEffect::FUN_00c8d0e0 through the
## billboard matrix's rows), normalised and scaled to the signed width
## (CUSTOM0.w) times the holder's own scale -- what pipe_ribbon computes in
## the effect's space, for one camera. The projection's off-centre terms
## cancel in the difference; its signs are dropped (abs) so a renderer whose
## projection flips Y draws the same side (OURS).
const PIPE_TURN_VERTEX := """void vertex() {
	mat4 srr_mv = VIEW_MATRIX * MODEL_MATRIX;
	vec3 srr_a = (srr_mv * vec4(CUSTOM0.xyz, 1.0)).xyz;
	vec3 srr_b = (srr_mv * vec4(CUSTOM1.xyz, 1.0)).xyz;
	bool srr_ortho = PROJECTION_MATRIX[3][3] > 0.5;
	float srr_wa = srr_ortho ? 1.0 : max(-srr_a.z, 1e-4);
	float srr_wb = srr_ortho ? 1.0 : max(-srr_b.z, 1e-4);
	vec2 srr_k = vec2(abs(PROJECTION_MATRIX[0][0]), abs(PROJECTION_MATRIX[1][1]));
	vec2 srr_d = srr_k * srr_a.xy / srr_wa - srr_k * srr_b.xy / srr_wb;
	vec3 srr_side = INV_VIEW_MATRIX[0].xyz * srr_d.y - INV_VIEW_MATRIX[1].xyz * srr_d.x;
	float srr_l = length(srr_side);
	float srr_s = length(MODEL_MATRIX[0].xyz);
	vec3 srr_w = (MODEL_MATRIX * vec4(VERTEX, 1.0)).xyz;
	if (srr_l > 0.0) {
		srr_w += srr_side * (CUSTOM0.w * srr_s / srr_l);
	}
	VERTEX = (VIEW_MATRIX * vec4(srr_w, 1.0)).xyz;
	NORMAL = vec3(0.0, 0.0, 1.0);
}
"""

## A link shader with its vertex stage replaced by PIPE_TURN_VERTEX.
static func pipe_turn_shader(sh: Shader) -> Shader:
	var key := "pipeturn|%d" % sh.get_instance_id()
	if _shaders.has(key):
		return _shaders[key]
	var out := _with_vertex(sh, PIPE_TURN_VERTEX)
	_shaders[key] = out
	return out

## `sh`'s code with its `void vertex() { ... }` replaced by `vertex_code` and
## `skip_vertex_transform` added (the stage writes view-space VERTEX).
static func _with_vertex(sh: Shader, vertex_code: String) -> Shader:
	var code := sh.code
	var at := code.find("void vertex() {")
	var end := code.find("}", at)
	if at < 0 or end < 0:
		return sh
	code = code.substr(0, at) + vertex_code + code.substr(end + 1)
	code = code.replace("render_mode unshaded,", "render_mode unshaded, skip_vertex_transform,")
	var out := Shader.new()
	out.code = code
	for m in sh.get_meta_list():
		out.set_meta(m, sh.get_meta(m))
	return out

## `sh` (a template shader) with its vertex stage replaced by TURN_VERTEX.
static func turn_shader(sh: Shader, y_billboard: bool) -> Shader:
	var key := "turn|%d|%s" % [sh.get_instance_id(), str(y_billboard)]
	if _shaders.has(key):
		return _shaders[key]
	var out := _with_vertex(sh, TURN_VERTEX.replace("{UP}", "vec3(0.0, 1.0, 0.0)" if y_billboard else "INV_VIEW_MATRIX[1].xyz"))
	_shaders[key] = out
	return out

## Round 764 (EquipFxBatch): the draws a batch can share -- [0, the plate
## node's MultiMeshInstance3D, its draw index] and [1, a Link's
## MeshInstance3D, its link index].
func batch_nodes() -> Array:
	var out: Array = []
	for i in _draws.size():
		out.append([0, _draws[i][1], i])
	for i in _links.size():
		out.append([1, _links[i][1], i])
	return out

## Round 764 (EquipFxBatch): draw node `i`'s particles after the last update,
## 20 floats an instance in Godot's MultiMesh layout (the transform's three
## rows, the colour, the custom data) -- what its MultiMesh holds.
func draw_buffer(i: int) -> PackedFloat32Array:
	if sim is EfpSimNative and (sim as EfpSimNative).is_native():
		return (sim as EfpSimNative).draw_buffer(i)
	if i < 0 or i >= _draw_bufs.size():
		return PackedFloat32Array()
	return _draw_bufs[i]

## Round 764 (EquipFxBatch): each draw node's particle count after the last
## update.
func draw_count_list() -> PackedInt32Array:
	if sim is EfpSimNative and (sim as EfpSimNative).is_native():
		return (sim as EfpSimNative).draw_counts()
	var out := PackedInt32Array()
	for i in _draws.size():
		out.append((_draw_bufs[i] as PackedFloat32Array).size() / 20 if i < _draw_bufs.size() and _draw_bufs[i] != null else 0)
	return out

## Round 764 (EquipFxBatch): the draws as one texture's floats, natively
## (EfpSimNative.draw_rows); empty on the GDScript path or an older library.
func draw_rows(width: int, rows: int) -> PackedFloat32Array:
	if sim is EfpSimNative and (sim as EfpSimNative).is_native():
		return (sim as EfpSimNative).draw_rows(width, rows)
	return PackedFloat32Array()

## Round 764's review, F9: draw_rows as an RGBAF Image's bytes, natively;
## empty otherwise.
func draw_rows_bytes(width: int, rows: int) -> PackedByteArray:
	if sim is EfpSimNative and (sim as EfpSimNative).is_native():
		return (sim as EfpSimNative).draw_rows_bytes(width, rows)
	return PackedByteArray()

## Round 764: the GDScript path's draw buffers (_update_draws), kept when
## keep_draw_buffers is set (a master a batch draws).
var keep_draw_buffers := false
## Round 764's review, F9: false when nothing draws this effect's own
## MultiMeshes (an EquipFx master no holder shares: its batches read its
## buffers), so they are not sent to the RenderingServer.
var holders_use := true
var _draw_bufs: Array = []

## Writes every drawn node's particles into its MultiMesh.
func _update_draws() -> void:
	draw_updates += 1
	if keep_draw_buffers and _draw_bufs.size() != _draws.size():
		_draw_bufs.resize(_draws.size())
		for k in _draws.size():
			if _draw_bufs[k] == null:
				_draw_bufs[k] = PackedFloat32Array()
	if _draws.is_empty():
		return
	var cam_rot := Basis.IDENTITY
	var cam := get_viewport().get_camera_3d() if is_inside_tree() else null
	if cam != null:
		cam_rot = global_transform.basis.orthonormalized().inverse() * cam.global_transform.basis.orthonormalized()
	var by_tpl: Dictionary = {}
	for p in sim.particles:
		if not by_tpl.has(p.tpl):
			by_tpl[p.tpl] = []
		(by_tpl[p.tpl] as Array).append(p)
	for di in _draws.size():
		var d: Array = _draws[di]
		var mmi: MultiMeshInstance3D = d[1]
		var mm := mmi.multimesh
		var ps: Array = by_tpl.get(int(d[0]), [])
		var send := holders_use or not keep_draw_buffers
		if send:
			if ps.size() > mm.instance_count:
				mm.instance_count = maxi(ps.size(), mm.instance_count * 2)
			mm.visible_instance_count = ps.size()
		var kb := PackedFloat32Array()
		if keep_draw_buffers:
			kb.resize(ps.size() * 20)
		if send and di < _draw_boxes.size():
			_fit_box(di, mmi, ps)
		if d.size() > 3 and bool(d[3]):
			# A shared-turn node (use_shared_turn): the shader billboards, so
			# the instance carries only the particle's scale and position
			# and, in its custom data, the shape's rotation.
			for i in range(ps.size()):
				var p: EfpSim.Particle = ps[i]
				var t := Transform3D(Basis.from_scale(p.scale), p.pos)
				var c := EfpSim.color_of(p.color)
				var q := turn_custom(p)
				if send:
					mm.set_instance_transform(i, t)
					mm.set_instance_color(i, c)
					mm.set_instance_custom_data(i, q)
				if keep_draw_buffers:
					_put_instance(kb, i * 20, t, c, q)
			if keep_draw_buffers:
				_draw_bufs[di] = kb
			continue
		for i in range(ps.size()):
			var p: EfpSim.Particle = ps[i]
			var t := particle_transform(p, String(d[2]), cam_rot)
			var c := EfpSim.color_of(p.color)
			var u := Color(p.uv.x, p.uv.y, p.uv.z, p.uv.w)
			if send:
				mm.set_instance_transform(i, t)
				mm.set_instance_color(i, c)
				mm.set_instance_custom_data(i, u)
			if keep_draw_buffers:
				_put_instance(kb, i * 20, t, c, u)
		if keep_draw_buffers:
			_draw_bufs[di] = kb

## Round 785: draw node `di`'s cull box: DRAW_AABB, grown to hold every
## particle's position plus its shape's reach at its largest scale (the
## shape turned any way). Set on the RenderingServer only when it changes.
func _fit_box(di: int, mmi: MultiMeshInstance3D, ps: Array) -> void:
	var lo := Vector3(INF, INF, INF)
	var hi := -lo
	var s := 0.0
	for p in ps:
		var q: EfpSim.Particle = p
		lo = lo.min(q.pos)
		hi = hi.max(q.pos)
		s = maxf(s, maxf(absf(q.scale.x), maxf(absf(q.scale.y), absf(q.scale.z))))
	_fit_box_to(di, mmi, not ps.is_empty(), lo, hi, s)

## _fit_box's box from the particles' bounds (`any`: the node has particles;
## `lo` / `hi` their least and greatest position, `s` the largest |scale|
## component) -- measured in GDScript by _fit_box, or natively
## (SrEfpSim.draw_bounds, _apply_native_draws; round 785's client review,
## finding 9: until then the native draw kept DRAW_AABB).
func _fit_box_to(di: int, mmi: MultiMeshInstance3D, any: bool, lo: Vector3, hi: Vector3, s: float) -> void:
	var box := DRAW_AABB
	if di < _tight_boxes.size():
		_tight_boxes[di] = AABB()
	if any:
		var r := s * _draw_reach[di] # the shape's bounding sphere, turned any way
		if di < _tight_boxes.size():
			var tight := AABB(lo - Vector3.ONE * r, hi - lo + Vector3.ONE * (2.0 * r))
			if is_finite(tight.position.x + tight.position.y + tight.position.z + tight.size.x + tight.size.y + tight.size.z):
				_tight_boxes[di] = tight
		if not (lo.x >= -200.0 + r and lo.y >= -200.0 + r and lo.z >= -200.0 + r
				and hi.x <= 200.0 - r and hi.y <= 200.0 - r and hi.z <= 200.0 - r):
			var ext := AABB(lo - Vector3.ONE * r, hi - lo + Vector3.ONE * (2.0 * r))
			if is_finite(ext.position.x + ext.position.y + ext.position.z + ext.size.x + ext.size.y + ext.size.z):
				box = DRAW_AABB.merge(ext)
	if box != _draw_boxes[di]:
		_draw_boxes[di] = box
		RenderingServer.instance_set_custom_aabb(mmi.get_instance(), box)

## Round 764: one instance in Godot's MultiMesh layout at `o` (the transform's
## three rows, basis row then origin, the colour, the custom data).
static func _put_instance(out: PackedFloat32Array, o: int, t: Transform3D, c: Color, u: Color) -> void:
	for r in 3:
		out[o + r * 4] = t.basis.x[r]
		out[o + r * 4 + 1] = t.basis.y[r]
		out[o + r * 4 + 2] = t.basis.z[r]
		out[o + r * 4 + 3] = t.origin[r]
	out[o + 12] = c.r
	out[o + 13] = c.g
	out[o + 14] = c.b
	out[o + 15] = c.a
	out[o + 16] = u.r
	out[o + 17] = u.g
	out[o + 18] = u.b
	out[o + 19] = u.a

## Round 763: the camera's rotation in this effect's space, as _update_draws
## computes it -- what a billboard node that is not shared-turn draws with.
## IDENTITY when no node needs it (`always` false) or there is no camera.
func native_cam_rot(always: bool = false) -> Basis:
	if not always and not _native_needs_cam:
		return Basis.IDENTITY
	var cam := get_viewport().get_camera_3d() if is_inside_tree() else null
	if cam == null:
		return Basis.IDENTITY
	return global_transform.basis.orthonormalized().inverse() * cam.global_transform.basis.orthonormalized()

var _native_needs_cam := false

## Round 763: simulates this effect in Rust (EfpSimNative) when the library
## has it: the same template and keep / reserved flags, a new random stream,
## its draw and Link nodes registered so the native side builds their buffers
## and chains. Call after use_shared_turn (the turn flags), before the first
## step. `seed_value` seeds its stream (0: a random one). False, and the
## GDScript simulation kept, when it cannot.
func use_native_sim(seed_value: int = 0) -> bool:
	if sim == null or sim is EfpSimNative:
		return false
	var ns := EfpSimNative.from_sim(sim, seed_value)
	if ns == null:
		return false
	var dt := PackedInt32Array()
	var views := PackedInt32Array()
	var turns := PackedByteArray()
	_native_needs_cam = false
	for d in _draws:
		dt.append(int(d[0]))
		var v := String(d[2])
		var code := 1 if v == "ViewBillboard" else (2 if v == "ViewYBillboard" else (3 if v == "ViewVBillboard" else 0))
		views.append(code)
		var turn: bool = d.size() > 3 and bool(d[3])
		turns.append(1 if turn else 0)
		if not turn and (code == 1 or code == 2):
			_native_needs_cam = true
	var lt := PackedInt32Array()
	var lk := PackedByteArray()
	var lturn := PackedByteArray()
	for l in _links:
		lt.append(int(l[0]))
		lk.append(int(l[6]))
		lturn.append(1 if (l[3] as EfpLinks.Out).turn else 0)
	ns.set_outputs(dt, views, turns, lt, lk, lturn)
	var rids: Array = []
	for d in _draws:
		var mm := (d[1] as MultiMeshInstance3D).multimesh
		# A whole buffer makes the RenderingServer re-make the MultiMesh's box
		# over every allocated instance and tell every instance drawing it --
		# the master and each of its holders (READ, Godot 4.7.2
		# renderer_rd/storage_rd/mesh_storage.cpp _multimesh_set_buffer) --
		# unless the MultiMesh has a box of its own. The instances cull by
		# their own DRAW_AABB already (from_template, _holder_for), so it gets
		# the same box: nothing drawn changes.
		mm.custom_aabb = DRAW_AABB
		rids.append(mm.get_rid())
	ns.set_draw_rids(rids)
	ns.set_phase(sim._acc)
	sim = ns
	return true

## Round 786: where this effect's particles are, in the world: its draws'
## tight boxes (_tight_boxes) through its transform, merged with the point it
## is placed at (where an emitter with no particle yet spawns). A Link node's
## strips are not in them: an effect with links gives its cull boxes instead.
func particles_box() -> AABB:
	var xf := global_transform if is_inside_tree() else Transform3D.IDENTITY
	var out := AABB(placed_at(), Vector3.ZERO)
	if not _links.is_empty():
		for b in _draw_boxes + _link_boxes:
			out = out.merge(xf * b)
		return out
	for b in _tight_boxes:
		if b.size != Vector3.ZERO:
			out = out.merge(xf * b)
	return out

## Round 763: the native buffers into the MultiMeshes (_update_draws'
## result): a MultiMesh that must hold more instances grows here, as
## _update_draws grows it (to max(n, 2 x the old count)); the buffers and the
## visible counts go to the RenderingServer from Rust, one call a node with
## particles (SrEfpSim.apply_draws).
func _apply_native_draws(ns: EfpSimNative) -> void:
	draw_updates += 1
	if _draws.is_empty() or not holders_use:
		return
	var grow := ns.draw_growth()
	for k in range(0, grow.size(), 2):
		(_draws[grow[k]][1] as MultiMeshInstance3D).multimesh.instance_count = grow[k + 1]
	ns.apply_draws()
	# Round 785's client review, finding 9: each node's cull box grown to its
	# particles, as the GDScript draw grows it (_fit_box) -- from the bounds
	# the library kept while it built the buffers (a library without
	# draw_bounds keeps DRAW_AABB, as before).
	var nb := ns.draw_bounds()
	if nb.size() >= _draws.size() * 7:
		for di in mini(_draws.size(), _draw_boxes.size()):
			var o := di * 7
			# s is -1 for a node with no particle (gd_efp.rs EMPTY_BOUNDS).
			_fit_box_to(di, _draws[di][1], nb[o + 6] >= 0.0,
				Vector3(nb[o], nb[o + 1], nb[o + 2]), Vector3(nb[o + 3], nb[o + 4], nb[o + 5]), nb[o + 6])

## A particle's transform in the effect's space (READ order: scale, shape,
## view, then position; see the header).
static func particle_transform(p: EfpSim.Particle, view: String, cam_rot: Basis) -> Transform3D:
	var v := view_basis(p, view, cam_rot)
	return Transform3D(v * p.shape * Basis.from_scale(p.scale), p.pos)

## `cam_rot` is the camera's rotation in the effect's space. The billboard
## bases are the inverse view's rows as columns: right, up, look (= -back);
## YBillboard with its up forced to (0, 1, 0) (READ, CEFSystem::FUN_00cb0ee0).
static func view_basis(p: EfpSim.Particle, view: String, cam_rot: Basis) -> Basis:
	match view:
		"ViewBillboard":
			return Basis(cam_rot.x, cam_rot.y, -cam_rot.z)
		"ViewYBillboard":
			return Basis(cam_rot.x, Vector3.UP, -cam_rot.z)
		"ViewVBillboard":
			if p.vel.length_squared() < 1e-12:
				return Basis.IDENTITY
			var y := p.vel.normalized()
			var zc := y.cross(Vector3.UP)
			if zc.length_squared() < 1e-12:
				return Basis.IDENTITY
			var zn := zc.normalized()
			return Basis(y.cross(zn), y, zn)
	return p.rot

# ---------------------------------------------------------------- blending

## The Godot blend for a node's D3D src/dest pair (D3DBLEND: 1 ZERO, 2 ONE,
## 5 SRCALPHA, 6 INVSRCALPHA, 12 BOTHSRCALPHA):
##   "add"      SRCALPHA/ONE -> BLEND_MODE_ADD (exact: Godot adds src*alpha)
##   "add_one"  ONE/ONE -> BLEND_MODE_ADD with alpha forced to 1 (exact)
##   "mix"      SRCALPHA/INVSRCALPHA, and BOTHSRCALPHA (which means that pair)
##              -> BLEND_MODE_MIX (exact)
##   "darken"   ZERO/INVSRCALPHA -> MIX with a black colour (exact:
##              dst*(1-a))
##   "other"    anything else -> MIX (OURS, approximate; 30 retail files use
##              other pairs, MEASURED round 619). Godot 4.2's spatial shaders
##              have no premultiplied blend, so ONE/INVSRCALPHA is here too.
static func blend_class(src: int, dest: int) -> String:
	if src == 12:
		return "mix"
	if src == 5 and dest == 2:
		return "add"
	if src == 2 and dest == 2:
		return "add_one"
	if src == 5 and dest == 6:
		return "mix"
	if src == 1 and dest == 6:
		return "darken"
	return "other"

## The Godot blend mode a class draws with.
static func godot_blend(cls: String) -> int:
	match cls:
		"add", "add_one":
			return BaseMaterial3D.BLEND_MODE_ADD
	return BaseMaterial3D.BLEND_MODE_MIX

## D3DCULL 1 NONE draws both faces; 3 CCW (the loader turns 2 into 3) culls
## back faces -- BmsReader reverses the .bms winding so Godot's front faces
## are D3D's (INFERRED from that fix).
static func cull_disabled(cull: int) -> bool:
	return cull <= 1

## Round 786: where an effect draws in the frame (READ, sro_client.exe). Every
## effect is drawn right after the meshes of the body that owns it -- a placed
## object's `ambient` effects inside its own batch (CObjRendererVS::vslot_038
## 0xbf5830: every mesh piece, blended ones in place with no sort, then the
## mod manager's effects at 0xbf5d5c..0xbf5d66 -> CRTModParticle::vslot_003
## 0xc76be0 -> FUN_00c81450 -> the effect's draw; then the leftover one-shots
## FUN_00c2a700 at 0xbf5d71 and the equipment effects FUN_00c2bc80 at
## 0xbf5d7c); a character's skill and buff decorations right after its body
## (GlobalDataManager::FUN_009d20d0: FUN_009c4aa0 draws and flushes the body,
## then each decoration's slot 15, CIDecoSkill::vslot_015 0xa4fd30) -- and
## the frame (Map::FUN_00a24e30) draws the map water (FUN_00a220b0) before
## every above-water placed object (Map::FUN_00a185f0) and the above-water
## characters after those. The draw (EFEffect::FUN_00cabda0) writes no depth
## (ZWRITEENABLE 0) and leaves the depth test on (ZFUNC LESSEQUAL, set in
## SWorld::vslot_023 0x9f4bb0); an MTRL-blended mesh writes none either. So a
## particle behind or inside a waterfall sheet, a fountain's stream or the
## water draws after it, added on top of it -- where Godot's transparent sort
## by distance could put a sheet or a pool whose centre is nearer the camera
## after the particles, over them. Every effect material draws at this
## priority: after every object surface (priority 0), the water (WorldFog.
## UNDER_PASS_PRIORITY) and the fog pass (WorldFog.PASS_PRIORITY), and in
## depth order among the effects. OURS (INFERRED approximation): the original
## orders one placed object's effects before a later object's blended meshes
## (the sector queue's order), here after all of them; and its plain water
## writes depth (FUN_00a220b0's only ZWRITE write, 0xa22c39, comes after its
## draws), so a particle under the water plane is hidden there -- not here,
## as before (OPEN).
const RENDER_PRIORITY := 1
## OPENSRO_QA_FX_PRIORITY=<n> (QA A/B only): draw every effect at n instead
## (0 is the priority before the waterfall-sparkle fix of round 786).
static var render_priority := int(OS.get_environment("OPENSRO_QA_FX_PRIORITY")) if OS.get_environment("OPENSRO_QA_FX_PRIORITY").is_valid_int() else RENDER_PRIORITY

static func material_for(tex: Texture2D, st: EfpReader.EfpRenderState, billboard: bool = false) -> ShaderMaterial:
	var src := st.src_blend if st != null else 5
	var dest := st.dest_blend if st != null else 2
	var cls := blend_class(src, dest)
	var no_cull := billboard or cull_disabled(st.cull if st != null else 1)
	var skey := "%s|%s" % [cls, str(no_cull)]
	var key := "%d|%s|%d,%d,%d,%d,%d,%d" % [tex.get_instance_id() if tex != null else 0, skey,
		st.color_op if st else 4, st.color_arg1 if st else 2, st.color_arg2 if st else 0,
		st.alpha_op if st else 4, st.alpha_arg1 if st else 2, st.alpha_arg2 if st else 0]
	if _materials.has(key):
		return _materials[key]
	var m := ShaderMaterial.new()
	m.shader = _shader(cls, no_cull)
	m.render_priority = render_priority
	m.set_shader_parameter("tex", tex)
	m.set_shader_parameter("c_op", st.color_op if st else 4)
	m.set_shader_parameter("c_a1", st.color_arg1 if st else 2)
	m.set_shader_parameter("c_a2", st.color_arg2 if st else 0)
	m.set_shader_parameter("a_op", st.alpha_op if st else 4)
	m.set_shader_parameter("a_a1", st.alpha_arg1 if st else 2)
	m.set_shader_parameter("a_a2", st.alpha_arg2 if st else 0)
	_materials[key] = m
	return m

## A Link strip's material: the node's blend, texture ops and cull as for a
## plate (the node's cull, render block +0x1a4, applies to its strips; see
## EfpLinks for the winding), with the strip's own UVs.
static func link_material_for(tex: Texture2D, st: EfpReader.EfpRenderState) -> ShaderMaterial:
	var src := st.src_blend if st != null else 5
	var dest := st.dest_blend if st != null else 2
	var cls := blend_class(src, dest)
	var no_cull := cull_disabled(st.cull if st != null else 1)
	var key := "link|%d|%s|%s|%d,%d,%d,%d,%d,%d" % [tex.get_instance_id() if tex != null else 0, cls, str(no_cull),
		st.color_op if st else 4, st.color_arg1 if st else 2, st.color_arg2 if st else 0,
		st.alpha_op if st else 4, st.alpha_arg1 if st else 2, st.alpha_arg2 if st else 0]
	if _materials.has(key):
		return _materials[key]
	var m := ShaderMaterial.new()
	m.shader = _shader(cls, no_cull, true)
	m.render_priority = render_priority
	m.set_shader_parameter("tex", tex)
	m.set_shader_parameter("c_op", st.color_op if st else 4)
	m.set_shader_parameter("c_a1", st.color_arg1 if st else 2)
	m.set_shader_parameter("c_a2", st.color_arg2 if st else 0)
	m.set_shader_parameter("a_op", st.alpha_op if st else 4)
	m.set_shader_parameter("a_a1", st.alpha_arg1 if st else 2)
	m.set_shader_parameter("a_a2", st.alpha_arg2 if st else 0)
	_materials[key] = m
	return m

## The instance UV rectangle a plate or mesh applies (the draw routines' u0 +
## u*du, READ); a Link strip writes its own u, v and applies none (READ).
const UVMAP_INSTANCE := "UV = INSTANCE_CUSTOM.xy + UV * INSTANCE_CUSTOM.zw;"

static func _shader(cls: String, no_cull: bool, link: bool = false) -> Shader:
	var key := "%s|%s|%s" % [cls, str(no_cull), "link" if link else "inst"]
	if _shaders.has(key):
		return _shaders[key]
	var blend := "blend_mix"
	match godot_blend(cls):
		BaseMaterial3D.BLEND_MODE_ADD:
			blend = "blend_add"
	var sh := Shader.new()
	sh.code = SHADER_TEMPLATE.replace("{BLEND}", blend) \
		.replace("{CULL}", "cull_disabled" if no_cull else "cull_back") \
		.replace("{FORCE_ALPHA_ONE}", "true" if cls == "add_one" else "false") \
		.replace("{DARKEN}", "true" if cls == "darken" else "false") \
		.replace("{UVMAP}", "" if link else UVMAP_INSTANCE) \
		.replace("{FOG_FN}", WorldFog.SHADER_FN) \
		.replace("{DECODE}", ShaderColour.DECODE_ALBEDO) \
		.replace("\nvoid fragment() {", ShaderColour.DECODE_FN + "\nvoid fragment() {")
	sh.set_meta(BLEND_CLASS_META, cls)
	_shaders[key] = sh
	return sh

## Stage 0 of the fixed-function pipeline the client sets up: each op takes
## its two arguments (D3DTA 0 DIFFUSE = the particle colour, 2 TEXTURE); ops
## 2 SELECTARG1, 3 SELECTARG2, 4 MODULATE, 5 MODULATE2X, 6 MODULATE4X, 7 ADD
## (D3DTOP). Anything else is taken as MODULATE (OURS).
const SHADER_TEMPLATE := """shader_type spatial;
render_mode unshaded, {BLEND}, {CULL}, depth_draw_never, fog_disabled, shadows_disabled;
// Raw, and the result decoded where the output is linear: the stage
// arithmetic is D3D's, in display values, under both renderers (ShaderColour,
// round 693).
uniform sampler2D tex : filter_linear_mipmap, repeat_enable;
uniform int c_op = 4;
uniform int c_a1 = 2;
uniform int c_a2 = 0;
uniform int a_op = 4;
uniform int a_a1 = 2;
uniform int a_a2 = 0;

vec4 arg(int which, vec4 t, vec4 d) {
	return which == 2 ? t : d;
}

vec4 op(int o, vec4 a, vec4 b) {
	if (o == 2) return a;
	if (o == 3) return b;
	if (o == 5) return a * b * 2.0;
	if (o == 6) return a * b * 4.0;
	if (o == 7) return a + b;
	return a * b;
}

{FOG_FN}
void vertex() {
	{UVMAP}
}

void fragment() {
	vec4 t = texture(tex, UV);
	vec4 d = COLOR;
	vec3 c = op(c_op, arg(c_a1, t, d), arg(c_a2, t, d)).rgb;
	float a = op(a_op, arg(a_a1, t, d), arg(a_a2, t, d)).a;
	if ({FORCE_ALPHA_ONE}) a = 1.0;
	if ({DARKEN}) c = vec3(0.0);
	// Round 807 (OURS): faded by the world's fog, as the surfaces around it
	// (blend_mix and blend_add both scale the source by its alpha).
	a *= 1.0 - srr_fog(VERTEX, (INV_VIEW_MATRIX * vec4(VERTEX, 1.0)).y).a;
	// Round 810: the effect's alpha (set_alpha), which Godot hands in as
	// ALPHA's starting value (1 - the node's transparency; 1 for every
	// effect not fading).
	a *= ALPHA;
	ALBEDO = clamp(c, 0.0, 1.0);
	{DECODE}
	ALPHA = clamp(a, 0.0, 1.0);
}
"""

## EfpDisplayPass's test of what covers a glow (GLOW_SEEN), for the shaders
## Godot draws: the scene's depth under the pixel turned back into view space
## (as WorldFog.PASS_SHADER does).
const GLOW_TEST_DECL := """uniform float glow_bias = -1.0;
uniform sampler2D srr_glow_depth : hint_depth_texture, filter_nearest, repeat_disable;
""" + EfpDisplayPass.GLOW_SEEN
const GLOW_TEST_FRAGMENT := """	float srr_seen = 1.0;
	if (glow_bias >= 0.0) {
		float srr_sd = textureLod(srr_glow_depth, SCREEN_UV, 0.0).r;
#if CURRENT_RENDERER == RENDERER_COMPATIBILITY
		srr_sd = srr_sd * 2.0 - 1.0;
#endif
		vec4 srr_sv = INV_PROJECTION_MATRIX * vec4(SCREEN_UV * 2.0 - 1.0, srr_sd, 1.0);
		float srr_len = length(VERTEX);
		srr_seen = glow_seen(srr_len, srr_len * (srr_sv.z / srr_sv.w) / VERTEX.z, glow_bias);
		if (srr_seen <= 0.0) {
			discard;
		}
	}
"""

# ---------------------------------------------------------------- assets

static func _texture(p: String, particles: Pk2Reader) -> Texture2D:
	var key := p.to_lower()
	if _textures.has(key):
		_touch("x", key)
		return _textures[key]
	var img: Image = null
	_mutex.lock()
	var pre := _images.has(key)
	if pre:
		img = _images[key]
		_images.erase(key)
	_mutex.unlock()
	if not pre:
		img = _decode_image(p, particles)
	var tex: Texture2D = ImageTexture.create_from_image(img) if img != null else null
	# Under the lock (round 748): a preload task reads `_textures`.
	_mutex.lock()
	_textures[key] = tex
	_mutex.unlock()
	_touch("x", key)
	_evict()
	return tex

static func _decode_image(p: String, particles: Pk2Reader) -> Image:
	var bytes := AssetSource.read_bytes(p, particles)
	if bytes.is_empty():
		return null
	var parsed := DdjReader.parse(bytes)
	return DdjReader.to_image(parsed) if parsed != null else null

static func _mesh(p: String, particles: Pk2Reader) -> ArrayMesh:
	var key := p.to_lower()
	if _meshes.has(key):
		_touch("m", key)
		return _meshes[key]
	var arrays = null
	_mutex.lock()
	var pre := _mesh_arrays.has(key)
	if pre:
		arrays = _mesh_arrays[key]
		_mesh_arrays.erase(key)
	_mutex.unlock()
	if not pre:
		arrays = _decode_mesh(p, particles)
	var mesh: ArrayMesh = BmsReader.mesh_from_arrays(arrays) if arrays is Array else null
	_mutex.lock()
	_meshes[key] = mesh
	_mutex.unlock()
	_touch("m", key)
	_evict()
	return mesh

static func _decode_mesh(p: String, particles: Pk2Reader):
	var bytes := AssetSource.read_bytes(p, particles)
	if bytes.is_empty():
		return null
	var parsed := BmsReader.parse(bytes)
	if parsed == null or parsed.vertex_count() == 0:
		return null
	return BmsReader.to_arrays(parsed)

## Decodes these .efp files and their meshes and textures on a
## WorkerThreadPool task, so their first create() on a cast does not decode
## on the main thread (the review measured 661 ms for the worst cold file).
## The task only produces plain data (templates, Images, mesh arrays); the
## resources are made on first use. Returns the task id, or -1 with nothing
## to do.
static func preload_paths(paths: PackedStringArray, particles: Pk2Reader) -> int:
	if particles == null:
		return -1
	var todo := PackedStringArray()
	_mutex.lock()
	for p in paths:
		if not _templates.has(p.to_lower()) and not _preloading.has(p.to_lower()) and not todo.has(p):
			todo.append(p)
			_preloading[p.to_lower()] = true
	_mutex.unlock()
	if todo.is_empty():
		return -1
	var id := WorkerThreadPool.add_task(_preload_task.bind(todo, particles), false, "efp preload")
	_preloads.append(id)
	return id

static func _preload_task(paths: PackedStringArray, particles: Pk2Reader) -> void:
	for p in paths:
		var err := []
		var t := _decode_template(p, particles, err)
		_mutex.lock()
		if not _templates.has(p.to_lower()):
			_templates[p.to_lower()] = t
		if t == null:
			_preloading.erase(p.to_lower())
		_mutex.unlock()
		if t == null:
			continue
		for tp in t.tpls:
			var n: EfpReader.EfpNode = tp.node
			var mode := n.render_mode()
			if (mode != PLATE and mode != MESH) or n.meshes.is_empty():
				continue
			var ref: EfpReader.EfpMeshRef = n.meshes[0]
			if not ref.textures.is_empty():
				var tk := ref.textures[0].to_lower()
				_mutex.lock()
				var need := not _textures.has(tk) and not _images.has(tk)
				_mutex.unlock()
				if need:
					var img := _decode_image(ref.textures[0], particles)
					_mutex.lock()
					_images[tk] = img
					_mutex.unlock()
			if mode == MESH and ref.mesh != "":
				var mk := ref.mesh.to_lower()
				_mutex.lock()
				var needm := not _meshes.has(mk) and not _mesh_arrays.has(mk)
				_mutex.unlock()
				if needm:
					var arr = _decode_mesh(ref.mesh, particles)
					_mutex.lock()
					_mesh_arrays[mk] = arr
					_mutex.unlock()
		# Round 748: on its way until its textures and meshes are decoded
		# too (is_preloading), not only its template: a caller that waited
		# for the template alone made the effect while the task was still
		# decoding its first texture, and decoded it again on the main thread
		# (MEASURED: the 1000-body arrival's first weapon effect, 140 ms).
		_mutex.lock()
		_preloading.erase(p.to_lower())
		_mutex.unlock()

## Whether a preload task has `efp_path` and has not finished it -- its
## template, first textures and meshes (round 748).
static func is_preloading(efp_path: String) -> bool:
	_mutex.lock()
	var on := _preloading.has(efp_path.to_lower())
	_mutex.unlock()
	return on

## Whether `efp_path`'s template is decoded (or known not to decode).
static func has_template(efp_path: String) -> bool:
	_mutex.lock()
	var have := _templates.has(efp_path.to_lower())
	_mutex.unlock()
	return have

## Waits for every preload task (tests; a world teardown).
static func wait_preloads() -> void:
	for id in _preloads:
		PoolWait.task(id)
	_preloads.clear()

static func _touch(kind: String, key: String) -> void:
	_stamp += 1
	_used[kind + "|" + key] = _stamp

## Drops the least recently used entries past each bound (OURS). A texture
## that goes takes the materials made with it.
static func _evict() -> void:
	_evict_kind("t", _templates, CACHE_TEMPLATES)
	_evict_kind("x", _textures, CACHE_TEXTURES)
	_evict_kind("m", _meshes, CACHE_MESHES)

## Round 748: the whole of it under `_mutex`. It read the cache's size and
## keys unlocked while a preload task inserted into `_templates` under the
## lock (and read `_textures` / `_meshes`): the main thread could copy keys
## from a map being rehashed. A 200-body arrival crashed the client with a
## corrupted String (`Index p_index = 0 is out of bounds (size() =
## -995350686)`, MEASURED once, in the main thread's GDScript) while
## character templates and particle preloads ran on workers; this race is
## the one found that fits (INFERRED: the crash was not reproduced under a
## debugger).
static func _evict_kind(kind: String, cache: Dictionary, bound: int) -> void:
	_mutex.lock()
	if cache.size() <= bound:
		_mutex.unlock()
		return
	var keys := cache.keys()
	keys.sort_custom(func(a, b): return int(_used.get(kind + "|" + String(a), 0)) < int(_used.get(kind + "|" + String(b), 0)))
	var n := cache.size() - bound
	for i in range(n):
		var k = keys[i]
		if kind == "x" and cache[k] != null:
			var prefix := "%d|" % (cache[k] as Texture2D).get_instance_id()
			for mk in _materials.keys():
				if String(mk).begins_with(prefix):
					_materials.erase(mk)
		cache.erase(k)
		_used.erase(kind + "|" + String(k))
	_mutex.unlock()

## How many entries each cache holds (tests, logs).
static func cache_sizes() -> Dictionary:
	return {"templates": _templates.size(), "textures": _textures.size(), "meshes": _meshes.size(),
		"materials": _materials.size()}

## Empties the shared caches (tests, and a world reload).
static func clear_caches() -> void:
	wait_preloads()
	_mutex.lock()
	_templates.clear()
	_textures.clear()
	_meshes.clear()
	_materials.clear()
	_shaders.clear()
	_turn_materials.clear()
	_images.clear()
	_mesh_arrays.clear()
	_used.clear()
	_mutex.unlock()
