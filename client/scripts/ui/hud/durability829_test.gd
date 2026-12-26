extends SceneTree

## Round 829: the worn-out marks (DurabilityMark, READ 0x67dfb8..0x67e2c7),
## the HUD figure (EquipStateImg, CEquipStateImg 0x65cc50 / 0x65cb40) and the
## wear sounds (UiSounds.durability_key, 0x8adf50).
##   godot4 --headless --path client --script res://scripts/ui/hud/durability829_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

const UseCheck = preload("res://scripts/ui/hud/use_check.gd")

## Round 1167: who can use an item (0x8bb570).
func _use_checks() -> void:
	var make := func(kind3: int, pairs: Array, sex := 2, country := 3) -> ItemTableReader.Item:
		var it := ItemTableReader.Item.new()
		it.type_ids = PackedInt32Array([3, 1, kind3, 1])
		it.req_gender = sex
		it.country = country
		for pair in pairs:
			it.req_level_types.append(pair[0])
			it.req_levels.append(pair[1])
		return it
	var p := {"level": 50, "str": 100, "int": 100, "gender": 1, "country": 0, "masteries": {0x101: 40, 0x102: 0}}
	var ok := func(it: ItemTableReader.Item, worn := []) -> bool: return UseCheck.can_use(it, p, worn)
	_check(ok.call(make.call(6, [[1, 50]])) and not ok.call(make.call(6, [[1, 51]])), "the level")
	_check(ok.call(make.call(6, [[1, 60], [1, 40]])), "one level pair met is enough")
	_check(ok.call(make.call(6, [[1, 40], [0x101, 40]])) and not ok.call(make.call(6, [[1, 40], [0x101, 41]])), "the mastery too")
	_check(ok.call(make.call(6, [[0x102, 30], [0x101, 30]])), "one mastery met is enough")
	_check(ok.call(make.call(6, [[0x201, 99]])), "a mastery the player does not have is passed over")
	_check(ok.call(make.call(6, [], 1)) and not ok.call(make.call(6, [], 0)), "the sex")
	_check(ok.call(make.call(6, [], 2, 0)) and not ok.call(make.call(6, [], 2, 1)), "the race")
	var strong: ItemTableReader.Item = make.call(6, [])
	strong.req_str = 101
	_check(not ok.call(strong), "the strength")
	var robe := PackedInt32Array([3, 1, 9, 1])
	var heavy := PackedInt32Array([3, 1, 3, 1])
	var sword := PackedInt32Array([3, 1, 6, 1])
	_check(not ok.call(make.call(1, []), [heavy]) and not ok.call(make.call(3, []), [sword, robe]), "cloth and other armour do not mix")
	_check(ok.call(make.call(1, []), [robe, sword]) and ok.call(make.call(2, []), [heavy]) and ok.call(make.call(6, []), [robe]), "their own kind does")
	# Round 1179: a fortress weapon asks for a guild position (commander 1, deputy 2, engineer 32).
	var axe: ItemTableReader.Item = make.call(6, [])
	axe.type_ids = PackedInt32Array([3, 1, 6, 16])
	axe.param5 = 35
	_check(ok.call(axe), "no guild: no mark, as in the original")
	for pair in [[0, false], [4, false], [1, true], [32, true]]:
		p["position"] = pair[0]
		_check(ok.call(axe) == pair[1], "a fortress weapon for position %d" % pair[0])
	_check(ok.call(make.call(6, [])), "another weapon asks for none")
	p.erase("position")
	_check(UseCheck.can_use(make.call(6, [[1, 99], [0x101, 99]], 0, 1), {}, []), "nothing is known of the player: no mark")

func _initialize() -> void:
	_use_checks()
	var sword := PackedInt32Array([3, 1, 6, 2])
	var ring := PackedInt32Array([3, 1, 12, 3])
	var S := DurabilityMark.State
	_check(DurabilityMark.state_for(sword, 0, 76) == S.BROKEN and DurabilityMark.state_for(ring, 0, 40) == S.BROKEN,
		"durability 0 with a maximum: broken (an accessory too)")
	_check(DurabilityMark.state_for(sword, 6, 76) == S.LOW and DurabilityMark.state_for(sword, 1, 76) == S.LOW
		and DurabilityMark.state_for(sword, 7, 76) == S.NONE, "1..6: the warning, 7 none")
	_check(DurabilityMark.state_for(ring, 3, 40) == S.NONE and DurabilityMark.state_for(sword, 0, 0) == S.NONE,
		"no warning on an accessory; nothing without a maximum")
	var frames: Array = []
	for c in 17:
		frames.append(DurabilityMark.frame_for(c))
	_check(frames == [0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15],
		"the counter's 17 steps give frames 0 twice then 1..15 (ftol(c / 17 x 16)): %s" % str(frames))
	var icon := Control.new()
	icon.size = Vector2(32, 32)
	root.add_child(icon)
	DurabilityMark.apply(icon, S.BROKEN, null, null)
	_check(DurabilityMark.state_on(icon) == S.BROKEN and icon.modulate == Color.WHITE, "a broken mark goes over the icon, which stays lit")
	DurabilityMark.apply(icon, S.NONE, null, null)
	_check(DurabilityMark.state_on(icon) == S.NONE, "and comes off")
	icon.free()
	# The figure: worn slots 0..7, equipment that is no accessory, below 7.
	var E := EquipStateImg.State
	_check(EquipStateImg.state_for(sword, 0) == E.BROKEN and EquipStateImg.state_for(sword, 6) == E.LOW
		and EquipStateImg.state_for(sword, 7) == E.NONE and EquipStateImg.state_for(ring, 0) == E.NONE
		and EquipStateImg.state_for(PackedInt32Array(), 0) == E.NONE, "the figure: red at 0, yellow at 1..6, nothing else")
	var fig := EquipStateImg.new()
	var tex := ImageTexture.create_from_image(Image.create(68, 96, false, Image.FORMAT_RGBA8))
	fig.build(func(_p: String) -> Texture2D: return tex)
	root.add_child(fig)
	_check(not fig.visible, "with nothing worn out the figure is not shown")
	fig.show_states([E.NONE, E.BROKEN, E.NONE, E.NONE, E.NONE, E.NONE, E.LOW])
	_check(fig.visible and (fig.get_node("Part1") as Control).visible and (fig.get_node("Part6") as Control).visible
		and not (fig.get_node("Part0") as Control).visible and (fig.get_node("Base") as Control).visible,
		"the mail red and the weapon yellow on the knight")
	_check(fig.offset_left == -200.0 and fig.offset_top == 74.0 and fig.anchor_left == 1.0, "at (width - 200, 74)")
	fig.free()
	# The wear sounds.
	_check(UiSounds.durability_key(1, 0, true) == UiSounds.KEY_EQBREAK and UiSounds.durability_key(7, 6, true) == UiSounds.KEY_EQDANGER
		and UiSounds.durability_key(8, 7, true) == "" and UiSounds.durability_key(1, 0, false) == "",
		"a worn item breaking: snd_eqbreak; at exactly 6: snd_eqdanger; a bag item's fall: nothing")
	_check(UiSounds.durability_key(0, 50, false) == UiSounds.KEY_REVIVE and UiSounds.durability_key(10, 50, true) == UiSounds.KEY_REPAIR
		and UiSounds.durability_key(-1, 50, true) == "", "a rise: revive from 0, else repair; an unknown before: nothing")
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)
