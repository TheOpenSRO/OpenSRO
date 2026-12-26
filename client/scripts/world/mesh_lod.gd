extends RefCounted

## Round 1172: the original's level of detail for a character's meshes.
##
## **The rule (READ, the object draw GlobalDataManager::FUN_009c4aa0 and
## CCompChar::FUN_00c25620).** While graphics option 0x17 is on -- the title
## screen turns it off and leaving it turns it on (CPSTitle 0x86b274,
## 0x864821), so always in the world -- a character (CICharactor) is drawn at
## level trunc(4 f), f = its distance from the camera / 800 x its gain,
## clamped to 0..1. The gain is 1.3 - 0.09 x r (0x503495, 0x5034a9), r the
## body's radius: its characterInfo Size x 0.5 x its scale (FUN_009c7740). A
## person's (Size 2) is 1.21, so its levels start at 165, 331, 496 and 661
## units; a big body keeps its detail longer. The own player and a unique
## (a CICMonster of rarity 3 or 8) are always at level 0.
##
## A level's triangles are the mesh's own (BmsReader.lod_sets).
##
## **How it is drawn (OURS).** Each level is a level of the ArrayMesh's surface,
## its key the distance it starts at for a gain of 1; the renderer draws the
## last one with key x model scale x lod_bias <= depth, once the viewport's
## threshold is `threshold`. Its distance is the depth of the body's box, not
## the way to its middle, so a body at the edge of the view keeps a level a
## little longer than the original's.

const STEP := 200.0          # 800 / 4
const GAIN_BASE := 1.3
const GAIN_RADIUS := 0.09
## characterInfo's Size of a person, for a body with no row.
const PERSON_SIZE := 2.0
## The bias of a body that never leaves level 0.
const ALWAYS_FULL := 1.0e6
## On a character's skeleton: its gain (ClothDriver asks the same level).
const GAIN_META := &"opensro_lod_gain"

## QA: OPENSRO_QA_MESH_LOD=0 draws every body in full, for an A/B.
static var enabled := OS.get_environment("OPENSRO_QA_MESH_LOD") != "0"

static func gain(size: float, scale: float) -> float:
	return GAIN_BASE - GAIN_RADIUS * size * 0.5 * scale

## The level drawn at `distance` (0 full .. 4).
static func level(distance: float, of_gain: float) -> int:
	return int(clampf(distance / (STEP * 4.0) * of_gain, 0.0, 1.0) * 4.0)

## The lod_bias that starts level k at k x STEP / gain for a body whose
## instances are drawn at `model_scale`.
static func bias(of_gain: float, model_scale: float) -> float:
	if of_gain <= 0.0 or model_scale <= 0.0:
		return ALWAYS_FULL
	return 1.0 / (of_gain * model_scale)

## Sets a character's meshes to its own levels: `size` its characterInfo
## Size (0: a person's), `scale` its scale; `full` keeps level 0.
static func apply(body: Node, size: float, scale: float, full: bool = false) -> void:
	if body == null:
		return
	var g := gain(size if size > 0.0 else PERSON_SIZE, scale)
	body.set_meta(GAIN_META, g)
	_set_bias(body, ALWAYS_FULL if full else bias(g, scale))

static func _set_bias(node: Node, value: float) -> void:
	if node is GeometryInstance3D:
		(node as GeometryInstance3D).lod_bias = value
	for c in node.get_children():
		_set_bias(c, value)

## The viewport threshold (pixels) under which a level's key is the depth it
## starts at: the renderer compares key / (depth x the view's width at depth 1)
## with threshold / the viewport's width.
static func threshold(viewport_size: Vector2, fov_y_degrees: float) -> float:
	return viewport_size.y / (2.0 * tan(deg_to_rad(fov_y_degrees) * 0.5))

## Keeps `vp`'s threshold in step with its size and `cam`'s angle.
static func follow(vp: Viewport, cam: Camera3D) -> void:
	if vp == null or cam == null:
		return
	var want := threshold(vp.get_visible_rect().size if not vp is Window else Vector2((vp as Window).size), cam.fov) if enabled else 0.0
	if absf(vp.mesh_lod_threshold - want) > 0.01:
		vp.mesh_lod_threshold = want
