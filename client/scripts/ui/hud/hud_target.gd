class_name HudTarget
extends Control

## The target window -- the thing the player has clicked, at the top of the
## screen -- built from the client's own authored layouts instead of a
## hand-placed bar over a stretched frame.
##
## What the archive says (2026-09-19, dumped with tools/dump_layout.gd):
##
## - `resinfo\ginterface.txt` registers `GDR_TARGETWINDOW` (`CIFTargetWindow`)
##   at (442, 10) with a 10x10 rect. The window does not stay there: see
##   **Placement** below.
## - **Placement, read (round 590).** After choosing a piece, the select
##   function 0x699540 moves the window itself (slot 0x98 on esi, 0x69a180)
##   to x = (screen width - w) >> 1, y = 7 (0x69a161..0x69a17e). `w` is the
##   width of the piece it just showed: each branch reads that piece's own
##   rect into the same stack slot ([esp+0x1c] = x, y, w, h via 0xb8f420 --
##   the special mob at 0x6999b1, the common enemy at 0x699b51, the player
##   pieces at 0x699e3e/0x699e64), and the formula reads its third field
##   ([esp+0x24]); it is not the window's own 10x10. The screen width is the
##   display mode's +0x24 (0x4f9cd0), read as the width because a centring
##   routine halves it for x and +0x28 for y (inferred, round 587). When no
##   piece is shown (a rarity-2 monster) nothing writes that slot before the
##   formula reads it, so the client's x there is not defined by anything
##   read; this window then stays where it was.
## - `resinfo\iftargetwindow.txt` is the container, and it is the one the
##   client loads: `CIFTargetWindow::Create` (0x699080) pushes it (0xda5170,
##   at 0x69908b) and builds it into the window itself. The file this window
##   used to read, `iftargetwindowex.txt`, is not in the exe in ASCII or
##   UTF-16 (nor is the substring `targetwindowex`). It holds a 16x16
##   `CIFCloseButton` at (176, 9), a buff viewer, a fortress-structure piece
##   under `#ifdef APPLY_SIEGE_FORTRESS_SYSTEM`, and one sub-window per target
##   kind, each an atlas piece of `interface\ifcommon\window_all.ddj`, in two
##   `#ifdef UI_UPDATE_2009_FIRST` branches: `GDR_TW_COMMONENEMY` 236x51 /
##   196x51, `GDR_TW_SPECIALMOBWND` 236x78 / 196x78, `GDR_TW_JOB_PLAYERWND`
##   236x58 / 196x58, `GDR_TW_PLAYERWND` 236x35 / 196x36.
## - It is read with the defines this build takes (CONTAINER_DEFINES). The
##   define table (0xeed4e0) is one global map with one reader (0x5004a0,
##   called only from the parser's IFTVariable at 0xb37aeb), so every layout
##   parses under the same set. UI_UPDATE_2009_FIRST is in it -- inferred in
##   round 585 from CIFChatViewer, which dereferences a control only that
##   branch declares with no null check (ID 42, 0x7abc9c). So is
##   APPLY_SIEGE_FORTRESS_SYSTEM: CIFTargetWindow::Create fetches ID 8, which
##   only that branch declares, and calls through it with no null check
##   (0x699177). Both inferred from class code, as the define table itself
##   is never visibly filled.
## - Each kind's class loads its own inside into itself: the common enemy
##   `iftw_commonenemy.txt`, the special mob `iftw_specialmob.txt`, the player
##   `iftw_player.txt` (0x69b18b) and the job player
##   `iftw_jobplayer_trijob2.txt` (0x69ac4b, CIFTargetWindowJobPlayer::Create;
##   the plain `iftw_jobplayer.txt` is not in the exe). Create hides all
##   four kinds, the buff viewer and the fortress piece (0x699115..0x699180).
## - `resinfo\iftw_commonenemy.txt` is a normal monster's inside: the gem
##   `GDR_TWCE_GEM` at (8, 5) 20x20, the HP gauge `GDR_TWCE_GAUGE_HPGAUGE`
##   (`CIFGauge`, `interface\targetwindow\tw_hp.ddj`) at (14, 37) 168x4, and
##   the name `GDR_TWCE_TEXT_ID` at (34, 10), 170x12 under
##   UI_UPDATE_2009_FIRST (137x12 without), centred. No level text and no
##   rank icon: a common enemy shows its level only through the gem.
## - `resinfo\iftw_specialmob.txt` adds, on the 78-tall piece, `GDR_TWSM_LEVEL`
##   (10, 56) 30x16, the rank icon `GDR_TWSM_ICON` (65, 54) 16x16 and
##   `GDR_TWSM_TEXT_LEV` (85, 56) 168x12.
##
## What the client binary says (sro_client.exe, Ghidra dump on the RE box):
##
## - **Which window, read (round 589).** The select function 0x699540 hides
##   every kind, then tests the target's class with IsKindOf (0xb94b90)
##   against runtime-class descriptors whose names the binary carries (each
##   descriptor is built by a static initialiser that passes its name, e.g.
##   0xd764a6 -> "CICMonster"):
##   - **CICMonster** (0xef1a84, tested first at 0x6996a0): the rarity byte
##     +0x7ac (characterdata col 15) goes through the table 0x69a2d0. Rarity
##     0, 1, 3, 4, 5, 6, 7 and 8 all show the **special-mob** window (+0x380,
##     ID 2) and call the rank function 0x69b4c0 on it. Rarity 2, and any
##     value above 8 (`cmp eax,8 / ja`), jump past every piece to 0x6999c1:
##     the window is shown with **no piece** -- only its close button (moved
##     to 216,9 before the switch, see below) and the buff viewer. No monster in the
##     archive has rarity 2 (measured: 0 of 7,604 CICMonster rows).
##   - CICCos (0xeef6f0, pets, horses, transport): the **common-enemy** window,
##     tw_gem_animal (0x699a55..).
##   - CICNPC (0xef1ac4): guard types show the fortress piece; any other NPC
##     the **common-enemy** window with tw_gem_player (0x699c8e..).
##   - CICUser (0xef1bc0, players): the player window (ID 0) when its slot 43
##     returns 4, otherwise the job-player window (ID 1) (0x699e0b..). What
##     slot 43 returns was not read.
##   - CICATStruct (0xee774c): the fortress piece, or the **common-enemy**
##     window with tw_gem_normal (0x69a0df..).
##   show_target follows the CICMonster branch (World3D._show_target takes a
##   monster id; NPCs open the talk box), show_player the CICUser branch
##   (round 622: another player, or this player); pets are never targeted.
## - **The buff viewer, read (round 638).** The container's GDR_TW_BUFF
##   (CIFBuffViewer, ID 100, the window's +0x388) shows the target's buffs
##   under the piece for a monster, a pet or a player -- not for an NPC or a
##   structure. HudTargetBuffs has the rules; buff_viewer_offset where it
##   sits.
## - **The race emblem, read (round 638).** The player piece's
##   GDR_TW_KINDRED_MARK (ID 10, 3,0 24x24) is set by 0x69b0d0 to
##   FUN_0098caa0(the target's reference object +0x9c, 0) -- Country: 0 ->
##   interface\ifcommon\com_kindred_china.ddj, 1 -> com_kindred_europe.ddj,
##   anything else no file (kindred_mark_path). The monster pieces have no
##   such control: a monster shows its gem instead.
## - **The rank rows, read (0x69b4c0).** On the special-mob window it sets the
##   rank icon (ID 3) and the rank text (+0x378, ID 2, `GDR_TWSM_TEXT_LEV`,
##   colour 0xffffffff) per rarity through the table 0x69baac, and writes
##   `swprintf_s(.., L"Lv %d", level)` into ID 4 (`GDR_TWSM_LEVEL`), the level
##   from the object's reference data (GlobalDataManager 0x93f630).
##   RANK_TEXT_BY_RARITY has the texts. A party monster (+0x7ad == 1) also
##   gets UIIT_STT_PARTYMOB_TARGET's text appended with no separator (0x69b834:
##   Text() then wstring::append 0x4782a0; retail English "(Party)", so
##   "Champion(Party)") -- PARTY_TEXT_KEY, round 660, now that the server
##   sends the flag.
## - The gem and the name colour come together from one classifier,
##   `FUN_007780c0(targetLevel)`: `d = targetLevel - playerLevel`; d < -6 ->
##   `tw_gem_weak2` and 0x87d2ff, d < -3 -> `weak1` and 0xa5e0ce, d <= 0 ->
##   `normal` and white, d in 1..5 -> `strong1` and 0xffb387, d > 5 ->
##   `strong2` and 0xff8787.
## - A gauge (`CNIFGauge::vslot_013` -> `FUN_0046d6f0`) draws its texture
##   clipped from the left: both the drawn width and the texture's U extent
##   are scaled by the ratio, so the art is never squashed. Godot's
##   `TextureProgressBar` in its default left-to-right mode does the same,
##   which is what UiBuilder builds a `CIFGauge` as.
##
## Everything shown is the server's: the name, the level (for the gem), the
## rarity (for which window), HP and max HP. Nothing is computed here but
## the level difference.

signal closed
## The target is gone (round 638 review): CIFTargetWindow::vslot_012's
## per-frame check hid the window. World3D drops its selection.
signal target_lost(owner_key: String)

const CONTAINER_LAYOUT := "resinfo\\iftargetwindow.txt"
const COMMON_LAYOUT := "resinfo\\iftw_commonenemy.txt"
const SPECIAL_LAYOUT := "resinfo\\iftw_specialmob.txt"
const PLAYER_LAYOUT := "resinfo\\iftw_player.txt"
const JOB_PLAYER_LAYOUT := "resinfo\\iftw_jobplayer_trijob2.txt"
const OBJECT_LAYOUT := "resinfo\\iftw_fortressstructure.txt"
## The defines the container and the kinds' insides are read with (see the
## header). The kinds' layouts branch only on UI_UPDATE_2009_FIRST.
const CONTAINER_DEFINES := ["UI_UPDATE_2009_FIRST", "APPLY_SIEGE_FORTRESS_SYSTEM"]
const KIND_DEFINES := ["UI_UPDATE_2009_FIRST"]
const GEM_DIR := "interface\\targetwindow\\"

## The special-mob window's rank text per rarity (0x69b4c0, its table
## 0x69baac): 0 -> UIIT_CTL_WARENETWORK_DETAIL_NORMAL, 1 -> UIIT_STT_MOB_CHAMPION,
## 3 and 8 -> UIIT_STT_MOB_UNIQUE, 4 -> UIIT_STT_MOB_GIANT, 5 ->
## UIIT_STT_MOB_TITAN, 6 -> UIIT_STT_MOB_ELITE, 7 -> UIIT_STT_MOB_STRONG.
## 2 falls to the default and sets nothing.
const RANK_TEXT_BY_RARITY := {
	0: "UIIT_CTL_WARENETWORK_DETAIL_NORMAL", 1: "UIIT_STT_MOB_CHAMPION",
	3: "UIIT_STT_MOB_UNIQUE", 4: "UIIT_STT_MOB_GIANT", 5: "UIIT_STT_MOB_TITAN",
	6: "UIIT_STT_MOB_ELITE", 7: "UIIT_STT_MOB_STRONG", 8: "UIIT_STT_MOB_UNIQUE",
}
## The level row's format, `L"Lv %d"` at 0xda58bc.
const LEVEL_FORMAT := "Lv %d"

## Level-difference classes, from FUN_007780c0: gem art and name colour.
## Index = class 0..4 (weak2, weak1, normal, strong1, strong2).
const GEM_BY_CLASS := ["tw_gem_weak2.ddj", "tw_gem_weak1.ddj", "tw_gem_normal.ddj",
	"tw_gem_strong1.ddj", "tw_gem_strong2.ddj"]
const COLOUR_BY_CLASS := [Color8(0x87, 0xd2, 0xff), Color8(0xa5, 0xe0, 0xce), Color.WHITE,
	Color8(0xff, 0xb3, 0x87), Color8(0xff, 0x87, 0x87)]

var _builder: UiBuilder
## The player's own level, for the gem. 0 until the stats packet arrives; the
## gem and colour are then left at the neutral class rather than guessed.
var _player_level := 0

## One built window per kind, only one visible at a time.
var _common: Control = null
var _special: Control = null
## The two player kinds, built from their live layouts and hidden, as
## Create leaves them. This window shows only monsters today (World3D's
## attack target), so nothing selects them yet.
var _player: Control = null
var _job_player: Control = null
## A fortress's own (round 1068, READ c:0x699540): its gates, towers and heart
## show the common piece, without level and rank; its guards, barricades and
## called monsters the structure piece, with a button to take them away.
var _plain: Control = null
var _object: Control = null
var _remove: BaseButton = null
signal remove_asked(owner_key: String)
var _close: BaseButton = null

## The buff viewer (round 638), under the shown piece; null without an
## archive. `buff_catalog` is the buff bar's skill index (World3D passes it
## before setup, so the shards are not parsed twice); `buff_source` returns
## an owner's buffs in start order ([{token, skill_id}]); the owner shown is
## `_buff_owner`, "" for none.
var _buffs: HudTargetBuffs = null
var buff_catalog: SkillBuffCatalog = null
var buff_source: Callable = func(_owner_key: String) -> Array: return []
var _buff_owner := ""
## The owner key of what the window shows ("monster:<id>", "character:<id>"),
## "" when hidden or shown without one (round 701: a click on a monster asks
## whether the window shows THAT monster, READ FUN_00778120).
var shown_key := ""
## Whether the shown owner still exists (World3D: a monster's body, another
## player's body, or this player). Default: always.
var target_exists: Callable = func(_owner_key: String) -> bool: return true
## Timer 1 (0x69a215, 1000 ms): ms since the viewer last refreshed, and
## whether its first fill still waits for the skill index (OURS).
var _buff_timer_ms := 0.0
var _buff_fill_pending := false

## Handles into the visible window's controls, refreshed by _select().
var _gem: TextureRect = null
var _gauge: TextureProgressBar = null
var _name: Label = null
var _icon: TextureRect = null
var _level_row: Label = null
var _rank_row: Label = null

## Where the close button ends up (see setup): the authored (176, 9) moved by
## (+0x28, 0).
const CLOSE_BUTTON_AT := Vector2(176 + 0x28, 9)

## The special-mob window's rows as its class and 0x69b4c0 place them,
## relative to the piece (read, round 592):
## - CIFTargetWindowSpecialMob::Create (0x69b410) sizes its HP gauge (ID 1,
##   +0x374) with slot 21: `push 4; push 0xd0` (0x69b495..0x69b4a7) -- 208x4,
##   not the layout's 168x4.
## - 0x69b4c0 moves the rank icon (ID 3) to (x + 0x55, y + 0x36) and the rank
##   text (+0x378, ID 2) to (x + 0x69, y + 0x38) before its rarity switch
##   (0x69b52f..0x69b57a), x and y being the piece's own (0xb8f420 at
##   0x69b52a): (85, 54) and (105, 56), not the layout's (65, 54), (85, 56).
## For a party monster of a class other than 0 it then re-centres the rank row
## by the text's width (0x69b890..0x69b98d); that re-centring is not done here
## (round 660: the text is appended, the row stays where the switch put it).
const SPECIAL_GAUGE_SIZE := Vector2(0xd0, 4)
const SPECIAL_RANK_ICON_AT := Vector2(0x55, 0x36)
const SPECIAL_RANK_TEXT_AT := Vector2(0x69, 0x38)
## The party monster's rank-row suffix (0x69b834, the key at 0xda58c8).
const PARTY_TEXT_KEY := "UIIT_STT_PARTYMOB_TARGET"

## Rarity 7's name prefix (0x6997b9..0x699834): the target's name becomes
## UIIT_STT_MOB_STRONG + L" " (0xe19330) + name before 0x69b380 sets it.
const STRONG_NAME_KEY := "UIIT_STT_MOB_STRONG"

## The y the select function puts the window at (0x69a171, `push 7`).
const TOP_Y := 7.0

## Places the window as the select function does (see Placement): centred on
## the screen's width by the shown piece's width, 7 down. In this client the
## screen is the viewport, in the UI's own units -- which is what a UI scale
## changes -- and the placement is redone when the viewport resizes, since the
## client re-runs its formula on every selection and knows no resize of ours.
func place() -> void:
	if _shown == null or not is_inside_tree():
		return
	var view := get_viewport_rect().size
	var at := Vector2(floorf((view.x - size.x) / 2.0), TOP_Y)
	# Our deviation, as the main popup's (HudMainPopup.keep_on_screen): held
	# inside the viewport. It changes nothing unless the logical viewport is
	# narrower than the piece (236) or shorter than 7 + its height.
	at.x = clampf(at.x, 0.0, maxf(0.0, view.x - size.x))
	at.y = clampf(at.y, 0.0, maxf(0.0, view.y - size.y))
	global_position = at

## The piece _select showed, or null.
var _shown: Control = null

func _notification(what: int) -> void:
	if what == NOTIFICATION_ENTER_TREE:
		var vp := get_viewport()
		if vp != null and not vp.size_changed.is_connected(place):
			vp.size_changed.connect(place)

func _init(builder: UiBuilder = null) -> void:
	_builder = builder

## Builds both windows from their layouts. Returns false when the archive has
## no target window (no Media.pk2), in which case the node is empty and stays
## hidden -- there is no stand-in.
func setup() -> bool:
	# The window consumes the clicks on it (round 529). Its rect is the
	# showing piece's (_select sizes it to that piece; each piece's Frame
	# fills its own rect). It was IGNORE, like every node under it, so a click
	# on it reached World3D._unhandled_input (measured by round 522's
	# re-review), which treats it as a click on the world: it walks the
	# character and takes the keyboard back from a focused text line. STOP, as
	# HudWindow uses (its comment has the reasoning): Godot 4.2 hit-tests the
	# deepest control first, so the close button still gets its click. Hidden,
	# the window catches nothing (Godot skips an invisible control). A middle
	# press on it fires the first quickslot through the hotbar's relay
	# (HudUnderbar.relay_middle_button, which World3D connects; round 531).
	mouse_filter = Control.MOUSE_FILTER_STOP
	visible = false
	if _builder == null:
		return false
	var container := _builder.load_layout(CONTAINER_LAYOUT,
		PackedStringArray(CONTAINER_DEFINES), true)
	if container == null:
		return false
	var sec := container.get_section("Create")
	if sec == null:
		return false

	_common = _build_kind(sec.control_by_name.get("GDR_TW_COMMONENEMY"), COMMON_LAYOUT, "GDR_TWCE_GEM")
	_special = _build_kind(sec.control_by_name.get("GDR_TW_SPECIALMOBWND"), SPECIAL_LAYOUT, "GDR_TWSM_GEM")
	if _common == null and _special == null:
		return false
	if _special != null:
		_move_authored(_special.find_child("GDR_TWSM_GAUGE_HPGAUGE", true, false), null, SPECIAL_GAUGE_SIZE)
		_move_authored(_special.find_child("GDR_TWSM_ICON", true, false), SPECIAL_RANK_ICON_AT, null)
		_move_authored(_special.find_child("GDR_TWSM_TEXT_LEV", true, false), SPECIAL_RANK_TEXT_AT, null)
	# The player kinds' kindred marks are art-less statics like the gems; each
	# gets a TextureRect at its authored rect (round 638).
	_player = _build_kind(sec.control_by_name.get("GDR_TW_PLAYERWND"), PLAYER_LAYOUT, KINDRED_MARK)
	_job_player = _build_kind(sec.control_by_name.get("GDR_TW_JOB_PLAYERWND"), JOB_PLAYER_LAYOUT, "GDR_TWJP_KINDRED_MARK")
	_build_fortress_kinds(sec)
	for w in [_common, _special, _player, _job_player, _plain, _object]:
		if w != null:
			w.visible = false
			add_child(w)
			UiBuilder.settle_authored_rects(w)

	# The container's own close button; it sits above whichever window is
	# showing. Read (round 592): each time the select function 0x699540
	# shows a target it moves the button to (window x + 0xb0, window y + 9)
	# (0x699658..0x699684) -- the authored (176, 9) -- and then, before any
	# class test, fetches it again (`push 0; push 0x28; push 1; push 0xb;
	# call 0x8b51f0`, which pops only its own two) and calls 0xb90db0 on it,
	# a thunk to 0xb90c60, MoveBy(dx, dy): `add [esi+0x40],dx; add
	# [esi+0x44],dy` and the same for its children (0x699686..0x69969b). So
	# it sits at (216, 9), which is also where the NPC and structure
	# branches put it outright (x + 0xd8). CLOSE_BUTTON_AT.
	var chrome := _builder.build_section(container, "Create")
	if chrome != null:
		var btn := chrome.find_child("GDR_TW_CLOSE", true, false) as BaseButton
		if btn != null:
			btn.get_parent().remove_child(btn)
			_close = btn
			_close.pressed.connect(func() -> void: clear(); closed.emit())
			add_child(_close)
			# Where the client puts it, held there by the settling pass as
			# every built control is (round 585).
			_close.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(CLOSE_BUTTON_AT, _close.size))
			_close.position = CLOSE_BUTTON_AT
			UiBuilder.settle_authored_rects(_close)
		chrome.queue_free()

	# The buff viewer (round 638): hidden, as Create leaves it (0x699157).
	if buff_catalog == null:
		buff_catalog = SkillBuffCatalog.new(_builder.media_archive())
	_buffs = HudTargetBuffs.new(_builder, buff_catalog)
	_buffs.visible = false
	add_child(_buffs)

	# The window is the size of the piece showing; start with the common one.
	var first: Control = _common if _common != null else _special
	custom_minimum_size = first.size
	size = first.size
	return true

## Moves and/or resizes a built control the way the class does in code,
## keeping the settling pass's rect in step so it holds the new one.
static func _move_authored(node: Node, at, to) -> void:
	var c := node as Control
	if c == null:
		return
	var rect: Rect2 = c.get_meta(UiBuilder.AUTHORED_RECT_META) if c.has_meta(UiBuilder.AUTHORED_RECT_META) \
		else Rect2(c.position, c.size)
	if at != null:
		rect.position = at
	if to != null:
		rect.size = to
	c.set_meta(UiBuilder.AUTHORED_RECT_META, rect)
	c.custom_minimum_size = Vector2.ZERO
	c.position = rect.position
	c.size = rect.size

## One kind: its atlas-piece frame at the authored size, with that kind's own
## inner layout on top, read with KIND_DEFINES. `gem_name` names the kind's
## art-less gem slot, if it has one. Returns null if the piece or the layout
## is missing.
func _build_kind(piece: UiLayoutParser.ControlDef, layout_path: String,
		gem_name: String = "") -> Control:
	if piece == null or piece.ddj == "":
		return null
	var layout := _builder.load_layout(layout_path, PackedStringArray(KIND_DEFINES), true)
	if layout == null:
		return null
	var win := Control.new()
	win.name = piece.name
	win.mouse_filter = Control.MOUSE_FILTER_IGNORE
	win.size = Vector2(piece.rect.size)

	var frame := TextureRect.new()
	frame.name = "Frame"
	frame.texture = _builder.load_texture_region(piece.ddj, piece.uv_lt, piece.uv_rb)
	frame.position = Vector2.ZERO
	frame.size = Vector2(piece.rect.size)
	frame.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	frame.stretch_mode = TextureRect.STRETCH_SCALE
	frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
	win.add_child(frame)
	if frame.texture != null:
		# Say when the atlas region and the authored rect disagree, so a
		# stretched frame is a logged fact rather than a look.
		var region := frame.texture.get_size()
		if region != Vector2(piece.rect.size):
			print("HudTarget: %s piece is %s but authored %s" % [piece.name, region, piece.rect.size])

	var inner := _builder.build_section(layout, "Create")
	if inner == null:
		return null
	inner.mouse_filter = Control.MOUSE_FILTER_IGNORE
	win.add_child(inner)

	# The gem slot is an art-less static, which the builder makes a Label;
	# put a TextureRect at exactly its authored rect instead.
	if gem_name == "":
		return win
	var gem_slot := inner.find_child(gem_name, true, false) as Control
	if gem_slot != null:
		var gem := TextureRect.new()
		gem.name = gem_name + "_art"
		# The slot's authored rect, not its size: the slot is a Label, whose
		# size is clamped up to the default font's height until the tree
		# settles (UiBuilder.settle_authored_rects), so copying its size drew
		# the gem 20x23 over an authored 20x20. The meta keeps the settling
		# pass holding it there too.
		var rect := Rect2(gem_slot.position, gem_slot.size)
		if gem_slot.has_meta(UiBuilder.AUTHORED_RECT_META):
			rect = gem_slot.get_meta(UiBuilder.AUTHORED_RECT_META)
			gem.set_meta(UiBuilder.AUTHORED_RECT_META, rect)
		gem.position = rect.position
		gem.size = rect.size
		gem.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		gem.stretch_mode = TextureRect.STRETCH_SCALE
		gem.mouse_filter = Control.MOUSE_FILTER_IGNORE
		inner.add_child(gem)
	return win

## Both are 236 wide; the common piece's art for them is the narrow one's (READ
## c:0x69a6c0), the gauges are 208 and 195 (c:0x564df0).
const FORTRESS_SIZE := Vector2i(236, 51)
const PLAIN_ART := [Vector2(0.530273, 0.0), Vector2(0.72168, 0.099609)]

func _build_fortress_kinds(sec: UiLayoutParser.SectionDef) -> void:
	var common: UiLayoutParser.ControlDef = sec.control_by_name.get("GDR_TW_COMMONENEMY")
	if common != null:
		_plain = _build_kind(_sized(common, PLAIN_ART[0], PLAIN_ART[1]), COMMON_LAYOUT, "GDR_TWCE_GEM")
	if _plain != null:
		_plain.name = "GDR_TW_FORTRESS_PLAIN"
		_move_authored(_plain.find_child("GDR_TWCE_GAUGE_HPGAUGE", true, false), null, Vector2(208, 4))
		_move_authored(_plain.find_child("GDR_TWCE_TEXT_ID", true, false), null, Vector2(177, 12))
	var piece: UiLayoutParser.ControlDef = sec.control_by_name.get("GDR_TW_FORTRESSSTRUCTER")
	if piece != null:
		_object = _build_kind(_sized(piece, piece.uv_lt, piece.uv_rb), OBJECT_LAYOUT, "GDR_TWFS_GEM")
	if _object != null:
		_move_authored(_object.find_child("GDR_TWFS_GAUGE_HPGAUGE", true, false), null, Vector2(195, 4))
		_move_authored(_object.find_child("GDR_TWFS_TEXT_ID", true, false), null, Vector2(177, 12))
		_remove = _object.find_child("GDR_TWFS_D_BUTTON", true, false) as BaseButton
		if _remove != null:
			_remove.pressed.connect(func() -> void: remove_asked.emit(shown_key))

static func _sized(piece: UiLayoutParser.ControlDef, uv_lt: Vector2, uv_rb: Vector2) -> UiLayoutParser.ControlDef:
	var out := UiLayoutParser.ControlDef.new()
	out.name = piece.name
	out.ddj = piece.ddj
	out.rect = piece.rect
	out.rect.size = FORTRESS_SIZE
	out.uv_lt = uv_lt
	out.uv_rb = uv_rb
	return out

## Shows something of a fortress's: `object` in the structure piece, with its
## button when `removable`.
func show_fortress(target_name: String, hp: int, max_hp: int, owner_key: String, object: bool, removable: bool) -> void:
	var want := _object if object else _plain
	if want == null:
		return
	_shown = want
	for w in [_common, _special, _player, _job_player, _plain, _object]:
		if w != null:
			w.visible = (w == want)
	custom_minimum_size = want.size
	size = want.size
	if _close != null:
		_close.move_to_front()
	_icon = null
	_level_row = null
	_rank_row = null
	var tag := "GDR_TWFS_" if object else "GDR_TWCE_"
	_gem = want.find_child(tag + "GEM_art", true, false) as TextureRect
	_gauge = want.find_child(tag + "GAUGE_HPGAUGE", true, false) as TextureProgressBar
	_name = want.find_child(tag + "TEXT_ID", true, false) as Label
	if _name != null:
		_name.text = target_name
		_name.add_theme_color_override("font_color", Color.WHITE)
	if _gem != null:
		_gem.texture = _builder.load_texture(GEM_DIR + "tw_gem_normal.ddj") if _builder != null else null
	if _remove != null:
		_remove.visible = removable
	set_hp(hp, max_hp)
	visible = true
	shown_key = owner_key
	place()
	_show_buffs(want, owner_key)

## The monster rarities the table 0x69a2d0 maps to the special-mob window;
## any other value shows no piece (see the header).
const MONSTER_RARITIES_WITH_WINDOW := [0, 1, 3, 4, 5, 6, 7, 8]

## The kind a monster of this rarity shows: "special", or "" for none.
static func monster_window(rarity: int) -> String:
	return "special" if rarity in MONSTER_RARITIES_WITH_WINDOW else ""

## Picks the piece for a monster's rarity, as CIFTargetWindow's CICMonster
## branch does, and refreshes the control handles. With no piece the window
## keeps only its close button, and takes no space of its own.
func _select(rarity: int) -> void:
	var want: Control = _special if monster_window(rarity) == "special" else null
	_shown = want
	for w in [_common, _special, _player, _job_player, _plain, _object]:
		if w != null:
			w.visible = (w == want)
	var at := want.size if want != null else Vector2.ZERO
	custom_minimum_size = at
	size = at
	if _close != null:
		_close.move_to_front()
	_gem = null
	_gauge = null
	_name = null
	_icon = null
	_level_row = null
	_rank_row = null
	if want == null:
		return
	_gem = want.find_child("GDR_TWSM_GEM_art", true, false) as TextureRect
	_gauge = want.find_child("GDR_TWSM_GAUGE_HPGAUGE", true, false) as TextureProgressBar
	_name = want.find_child("GDR_TWSM_TEXT_ID", true, false) as Label
	_icon = want.find_child("GDR_TWSM_ICON", true, false) as TextureRect
	_level_row = want.find_child("GDR_TWSM_LEVEL", true, false) as Label
	_rank_row = want.find_child("GDR_TWSM_TEXT_LEV", true, false) as Label

## The level-difference class (0..4) FUN_007780c0 computes, or 2 (normal)
## when the player's own level is not known yet.
func difficulty_class(target_level: int) -> int:
	if _player_level <= 0 or target_level <= 0:
		return 2
	var d := target_level - _player_level
	if d < -6:
		return 0
	if d < -3:
		return 1
	if d < 1:
		return 2
	return 4 if d > 5 else 3

func set_player_level(level: int) -> void:
	_player_level = level

## Shows the window for a target: its name, level (through the gem and the
## name colour), rarity (which window, and the rank icon on the special one),
## and HP. All server values.
func show_target(target_name: String, level: int, rarity: int, hp: int, max_hp: int,
		owner_key: String = "", party := false) -> void:
	if _common == null and _special == null:
		return
	# Only CIFTargetWindow's CICMonster branch is followed: this window shows
	# monsters and nothing else (see the header).
	_select(rarity)
	var cls := difficulty_class(level)
	if _name != null:
		_name.text = monster_name(target_name, rarity)
		_name.add_theme_color_override("font_color", COLOUR_BY_CLASS[cls])
	if _gem != null:
		_gem.texture = _builder.load_texture(GEM_DIR + GEM_BY_CLASS[cls]) if _builder != null else null
	if _icon != null:
		var icon_path := rank_icon_path(rarity)
		_icon.texture = _builder.load_texture(icon_path) if (icon_path != "" and _builder != null) else null
		_icon.visible = _icon.texture != null
	if _level_row != null:
		_level_row.text = LEVEL_FORMAT % level
	if _rank_row != null:
		_rank_row.text = rank_text(rarity, party)
		_rank_row.add_theme_color_override("font_color", Color.WHITE)
	set_hp(hp, max_hp)
	visible = true
	shown_key = owner_key
	place()
	_show_buffs(_shown, owner_key)

## Shows the window for a selected PLAYER (round 622): the player piece
## (iftw_player.txt, CIFTargetWindow's CICUser branch -- its "player window"
## kind, ID 0; the job-player kind needs a job state OpenSRO does not send)
## with the name in GDR_TWP_TEXT_NAME and, since round 638, the race emblem
## in GDR_TW_KINDRED_MARK (0x69b0d0, see set_kindred; `race` is the target's
## Country, -1 for unknown) and the buff viewer under the piece for
## `owner_key` (_show_buffs). The piece has those two
## controls and nothing else (MEASURED, iftw_player.txt): no HP gauge, for
## another player or for oneself (round 622's review asked for HP; the
## layout has no place for it, so none is drawn).
func show_player(target_name: String, owner_key: String = "", race: int = -1) -> void:
	if _player == null:
		return
	_shown = _player
	for w in [_common, _special, _player, _job_player, _plain, _object]:
		if w != null:
			w.visible = (w == _player)
	custom_minimum_size = _player.size
	size = _player.size
	if _close != null:
		_close.move_to_front()
	_gem = null
	_gauge = null
	_icon = null
	_level_row = null
	_rank_row = null
	_name = _player.find_child("GDR_TWP_TEXT_NAME", true, false) as Label
	if _name != null:
		_name.text = target_name
		_name.remove_theme_color_override("font_color")
	set_kindred(race)
	visible = true
	shown_key = owner_key
	place()
	_show_buffs(_player, owner_key)

## Round 800: a selected player in a job suit -- the job-player piece,
## CIFTargetWindowJobPlayer (READ 0x699e15..0x699e5f picks it when the target's
## job state is not 4; its fill 0x69ac90): GDR_TWJP_JOB_ALIAS `*%s` of the name
## (the spawn's, the alias), GDR_TWJP_JOB_ICON targetwindow\tw_job_{merchant,
## thief,hunter}.ddj by the job state, GDR_TWJP_JOB_GRADENAME the class title
## UIIT_STT_CLASS_[EU_]X_%d by the job level and the target's race,
## GDR_TWJP_JOB_GRADE `%d%s` (level, UIIT_STT_GRADE), the race emblem.
const JOB_TARGET_ICONS := {1: "interface\\targetwindow\\tw_job_merchant.ddj",
	2: "interface\\targetwindow\\tw_job_thief.ddj", 3: "interface\\targetwindow\\tw_job_hunter.ddj"}

func show_job_player(target_name: String, owner_key: String, race: int, job_state: int, job_level: int) -> void:
	if _job_player == null:
		show_player(target_name, owner_key, race)
		return
	_shown = _job_player
	for w in [_common, _special, _player, _job_player, _plain, _object]:
		if w != null:
			w.visible = (w == _job_player)
	custom_minimum_size = _job_player.size
	size = _job_player.size
	if _close != null:
		_close.move_to_front()
	_gem = null
	_gauge = null
	_icon = null
	_level_row = null
	_rank_row = null
	_name = _job_player.find_child("GDR_TWJP_JOB_ALIAS", true, false) as Label
	if _name != null:
		_name.text = "*%s" % target_name
	var key := JobText.class_key(job_state, job_level, race == 1)
	var grade_name := _job_player.find_child("GDR_TWJP_JOB_GRADENAME", true, false) as Label
	if grade_name != null:
		grade_name.text = _resolve(key) if key != "" else ""
	var grade := _job_player.find_child("GDR_TWJP_JOB_GRADE", true, false) as Label
	if grade != null:
		grade.text = "%d%s" % [job_level, _resolve("UIIT_STT_GRADE")]
	var icon := _job_player.find_child("GDR_TWJP_JOB_ICON", true, false) as Control
	if icon != null and _builder != null:
		var tr := icon.get_node_or_null("JobIcon") as TextureRect
		if tr == null:
			tr = TextureRect.new()
			tr.name = "JobIcon"
			tr.mouse_filter = Control.MOUSE_FILTER_IGNORE
			tr.stretch_mode = TextureRect.STRETCH_KEEP
			icon.add_child(tr)
		tr.texture = _builder.load_texture(String(JOB_TARGET_ICONS[job_state])) if JOB_TARGET_ICONS.has(job_state) else null
	var mark := _job_player.find_child("GDR_TWJP_KINDRED_MARK_art", true, false) as TextureRect
	if mark != null:
		var path := kindred_mark_path(race)
		mark.texture = _builder.load_texture(path) if (path != "" and _builder != null) else null
		mark.visible = mark.texture != null
	visible = true
	shown_key = owner_key
	place()
	_show_buffs(_job_player, owner_key)

## The name the window shows: rarity 7 prefixes it with UIIT_STT_MOB_STRONG's
## text and a space (read, STRONG_NAME_KEY). If the text table cannot resolve
## the key, the plain name is shown (our fallback).
func monster_name(target_name: String, rarity: int) -> String:
	if rarity != 7 or _builder == null:
		return target_name
	var prefix := _builder.resolve_text(STRONG_NAME_KEY)
	if prefix == "" or prefix == STRONG_NAME_KEY:
		return target_name
	return prefix + " " + target_name

## The rank row's text for a rarity, through the client's text table, or ""
## where 0x69b4c0 sets none; a party monster's has PARTY_TEXT_KEY's text
## appended with no separator (round 660).
func rank_text(rarity: int, party := false) -> String:
	var key: String = RANK_TEXT_BY_RARITY.get(rarity, "")
	if key == "":
		return ""
	var text := _resolve(key)
	if party:
		text += _resolve(PARTY_TEXT_KEY)
	return text

## A text key through the client's text table, the key itself when it does
## not resolve (our fallback).
func _resolve(key: String) -> String:
	if _builder != null:
		var resolved := _builder.resolve_text(key)
		if resolved != "":
			return resolved
	return key

## The gauge is the server's hp/max, nothing else. Logged during QA runs so
## a frame can be checked against the number it should show.
func set_hp(hp: int, max_hp: int) -> void:
	if _gauge == null or max_hp <= 0:
		return
	var fraction := clampf(float(hp) / float(max_hp), 0.0, 1.0)
	_gauge.value = fraction * 100.0
	if OS.get_environment("OPENSRO_QA_ATTACK") != "":
		print("HudTarget: gauge %s size %s fill %.1f%% (%d/%d) window at %s" % [
			str(_gauge.position), str(_gauge.size), fraction * 100.0, hp, max_hp, str(global_position)])

func clear() -> void:
	visible = false
	shown_key = ""
	# The close path (vslot_043 -> the select with id 0) hides every piece and
	# the viewer and kills timer 1 (0x69a300).
	_buff_owner = ""
	_buff_fill_pending = false
	if _buffs != null:
		_buffs.visible = false
		_buffs.clear_all()

# ---------------------------------------------------------------------------
# The race emblem and the buff viewer (round 638).
# ---------------------------------------------------------------------------

const KINDRED_MARK := "GDR_TW_KINDRED_MARK"
## FUN_0098caa0's files for its second argument 0 (0x69b150 passes 0): the
## 24x24 ones; the "16" twins are for a non-zero argument (the party list).
const KINDRED_MARK_DDJ := ["interface\\ifcommon\\com_kindred_china.ddj",
	"interface\\ifcommon\\com_kindred_europe.ddj"]

## The emblem file for a Country value, or "" (FUN_0098caa0: 0 China,
## 1 Europe, anything else builds an empty path and nothing is drawn).
static func kindred_mark_path(race: int) -> String:
	return KINDRED_MARK_DDJ[race] if race >= 0 and race < KINDRED_MARK_DDJ.size() else ""

## Sets the player piece's kindred mark for a Country value (-1: unknown,
## no emblem -- never a guessed race).
func set_kindred(race: int) -> void:
	if _player == null:
		return
	var mark := _player.find_child(KINDRED_MARK + "_art", true, false) as TextureRect
	if mark == null:
		return
	var path := kindred_mark_path(race)
	mark.texture = _builder.load_texture(path) if (path != "" and _builder != null) else null
	mark.visible = mark.texture != null

## The emblem file the player piece shows now, "" for none (QA and tests).
func kindred_shown() -> String:
	if _player == null:
		return ""
	var mark := _player.find_child(KINDRED_MARK + "_art", true, false) as TextureRect
	if mark == null or not mark.visible or mark.texture == null:
		return ""
	return mark.texture.resource_path if mark.texture.resource_path != "" else "(texture)"

## Where the viewer sits relative to the window for a shown piece of this
## size (0x69a1ab..0x69a1cb: MoveTo(window x, piece y + piece h + 1)).
static func buff_viewer_offset(piece_size: Vector2) -> Vector2:
	return Vector2(0, piece_size.y + 1)

## Shows the viewer under `piece` for an owner, filled from buff_source
## (0x699480), and starts the 1000 ms refresh. No piece (a rarity-2
## monster, whose rect the client leaves unwritten): hidden (OURS; no
## monster in the archive has rarity 2).
func _show_buffs(piece: Control, owner_key: String) -> void:
	if _buffs == null:
		return
	# The same target shown again (World3D re-calls show_target for every HP
	# update): keep the icons and the timer, as retail's select runs only on
	# a selection change (OURS: the diff instead of 0x699480's rebuild).
	if piece != null and owner_key == _buff_owner and _buffs.visible and not _buff_fill_pending \
			and _buffs.position == buff_viewer_offset(piece.size):
		_buffs.sync(_owner_buffs())
		return
	_buff_owner = owner_key
	_buff_timer_ms = 0.0
	if piece == null:
		_buffs.visible = false
		_buffs.clear_all()
		_buff_fill_pending = false
		return
	_buffs.position = buff_viewer_offset(piece.size)
	_buffs.visible = true
	_buffs.clear_all()
	_buff_fill_pending = true
	_fill_buffs()

func _fill_buffs() -> void:
	if not _buffs.ready_to_fill():
		return
	_buff_fill_pending = false
	_buffs.rebuild(_owner_buffs())
	print("HudTarget: buffs of %s -- %s" % [_buff_owner, _buffs.describe()])

func _owner_buffs() -> Array:
	if _buff_owner == "" or not buff_source.is_valid():
		return []
	return buff_source.call(_buff_owner)

func _process(delta: float) -> void:
	if not visible:
		return
	if check_target():
		return
	if _buffs == null or not _buffs.visible:
		return
	advance_buffs(delta * 1000.0)

## CIFTargetWindow::vslot_012 (0x698ae0), each frame: the target is looked up
## by id (0x9c3220); gone, the window's +0x36c is cleared and it hides; a
## CICharactor whose vslot 0x54 answers 0 also hides and deselects
## (0x778650(0)). Here "gone" is target_exists false; the second case (vslot
## 0x54, INFERRED "alive") is the death path World3D already closes the
## window on. Returns true when it hid the window.
func check_target() -> bool:
	if _buff_owner == "" or not target_exists.is_valid():
		return false
	if bool(target_exists.call(_buff_owner)):
		return false
	var gone := _buff_owner
	print("HudTarget: target %s is gone -- window hidden (vslot_012)" % gone)
	clear()
	target_lost.emit(gone)
	return true

## The owner the window shows, "" for none.
func buff_owner() -> String:
	return _buff_owner

## Re-keys the shown owner (this player selected before OpSelfId gave its
## id: "character:-1" becomes the real id's key).
func set_buff_owner(owner_key: String) -> void:
	if _buff_owner == owner_key:
		return
	_buff_owner = owner_key
	if _buffs != null and _buffs.visible and _buffs.ready_to_fill():
		_buffs.sync(_owner_buffs())

## Timer 1's ticks, `ms` of time (public so a test steps it exactly):
## every 1000 ms the viewer is diffed against the owner's list (vslot_005).
func advance_buffs(ms: float) -> void:
	if _buff_fill_pending:
		_fill_buffs()
		return
	_buff_timer_ms += ms
	while _buff_timer_ms >= HudTargetBuffs.REFRESH_MS:
		_buff_timer_ms -= HudTargetBuffs.REFRESH_MS
		var before := _buffs.describe()
		_buffs.sync(_owner_buffs())
		var after := _buffs.describe()
		if after != before:
			print("HudTarget: buffs of %s -- %s" % [_buff_owner, after])

## The viewer (tests and QA).
func buff_viewer() -> HudTargetBuffs:
	return _buffs

## The rank icon for a rarity (characterdata _RefObjChar col 15), recovered
## from the retail client's switch (FUN_0069b4c0): 0/7 normal, 1 champion,
## 3/8 unique, 4 giant, 5 titan, 6 elite; anything else shows no icon.
static func rank_icon_path(rarity: int) -> String:
	match rarity:
		0, 7:
			return "interface\\targetwindow\\tw_icon_normal.ddj"
		1:
			return "interface\\targetwindow\\tw_icon_champion.ddj"
		3, 8:
			return "interface\\targetwindow\\tw_icon_unique.ddj"
		4:
			return "interface\\targetwindow\\tw_icon_giant.ddj"
		5:
			return "interface\\targetwindow\\tw_icon_titan.ddj"
		6:
			return "interface\\targetwindow\\tw_icon_elite.ddj"
	return ""
