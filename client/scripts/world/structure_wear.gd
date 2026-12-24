extends RefCounted
class_name StructureWear

## How worn a fortress's structure looks (round 1075; docs/protocol/siege.md,
## "The look of a worn structure"): its model, its fires, its sound and its
## shake by its health, from atstructeffect.txt. READ c:0x531ca0, 0x531a10,
## 0x531b10 and the table's reader 0x5339f0.

const TABLE := "server_dep\\silkroad\\textdata\\atstructeffect.txt"
const WHOLE := 0
const DAMAGED := 1
const BROKEN := 2
## The model is the damaged one from here down (0xd86fc0).
const DAMAGED_FROM := 0.6
## The fires' levels: none at full health, then one more each fifth lost.
const NO_FIRE := -1
const LEVEL_BROKEN := 5
## When an effect's row plays: always, or only as the structure gets worse, is
## mended, or comes into view.
const ALWAYS := 0
const WORSE := 1
const BETTER := 2
const FIRST := 3

class Fire:
	var efp := ""
	var offset := Vector3.ZERO
	var loop := false
	var when := ALWAYS

class Look:
	## State -> the .bsr below res\.
	var models := {}
	## State -> [sound handle, whether the camera shakes].
	var sounds := {}
	## Level -> [Fire].
	var fires := {}

## Codename -> Look. A row is a structure's name, then #BSR, #SOUND or #EFFECT
## and its columns; a row without the name belongs to the last #TARGET.
static func parse(text: String) -> Dictionary:
	var out := {}
	var target := ""
	for line in text.split("\n"):
		var c := line.strip_edges().split("\t")
		if c.size() >= 2 and c[0] == "#TARGET":
			target = c[1]
			continue
		var code := target
		if not c[0].begins_with("#"):
			code = c[0]
			c = c.slice(1)
		if code == "" or c.size() < 3 or not c[1].is_valid_int():
			continue
		var at := int(c[1])
		var look: Look = out.get(code)
		if look == null:
			look = Look.new()
			out[code] = look
		match c[0]:
			"#BSR":
				look.models[at] = c[2].substr(4) if c[2].to_lower().begins_with("res\\") else c[2]
			"#SOUND":
				look.sounds[at] = [c[2].to_lower(), c.size() > 3 and int(float(c[3])) > 0]
			"#EFFECT":
				if c.size() < 6:
					continue
				var f := Fire.new()
				f.efp = c[2]
				f.offset = Vector3(float(c[3]), float(c[4]), float(c[5]))
				f.loop = c.size() > 7 and int(c[7]) > 0
				f.when = int(c[8]) if c.size() > 8 and int(c[8]) in [WORSE, BETTER] else ALWAYS
				if not look.fires.has(at):
					look.fires[at] = []
				look.fires[at].append(f)
	return out

## [state, level] of a structure with `hp` of `max_hp` left.
static func stage(hp: int, max_hp: int, broken: bool) -> Vector2i:
	if broken or max_hp <= 0:
		return Vector2i(BROKEN, LEVEL_BROKEN)
	if hp >= max_hp:
		return Vector2i(WHOLE, NO_FIRE)
	# Single precision, as there.
	var f := PackedFloat32Array([float(maxi(hp, 0)) / float(max_hp), DAMAGED_FROM])
	return Vector2i(DAMAGED if f[0] <= f[1] else WHOLE, int(5.0 - f[0] * 5.0))

## The fires that start as look `was` becomes `now` (stage()'s). One without fires
## before, or built again as it was, counts as coming into view.
static func fires_at(look: Look, was: Vector2i, now: Vector2i) -> Array:
	if look == null:
		return []
	var level := now.y
	var how := FIRST if was.y < 0 or was == now else (BETTER if level < was.y else WORSE)
	return (look.fires.get(level, []) as Array).filter(func(f: Fire) -> bool: return f.when == ALWAYS or f.when == how)
