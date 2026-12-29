extends HudWindow
class_name GuildWindow

## The retail Guild / Community window, `CNIFGuildWnd`, built from the
## client's own `res_ui\*.2dt` files the way its classes assemble it. Every
## address is `sro_client.exe`'s; docs/protocol/2DT_FORMAT.md has the format
## and docs/RE_COMPLETION.md this window's round. Each fact below is read
## unless it says otherwise.
##
## **One window, two views.** `guild.2dt` is `CNIFGuildWnd`, a CNIFMainFrame
## (621x434). Its OnCreate (0x5b57c0) loads `guild_r.2dt` (the relations pane,
## 164) and `guild_w.2dt` (the war pane, 548) under itself and moves both onto
## its info pane 47 (11, 63), then loads `cumunity_friend.2dt`, the community
## window `CNIFCommunityWnd` (177), under itself too. The community's OnCreate
## (0x58ec70) loads `cumunity_cut.2dt` (blocking, 59) and `cumunity_note.2dt`
## (letters, 700) under itself, moves them onto its friend pane 646 (11, 63),
## and moves itself to the guild window's origin. So the community is a child
## of the guild window, laid exactly over it: its three tabs sit on the
## guild's three (23/100/176, 41, 72x24) and its panes on the guild's panes.
##
## **Switching** (0x5b48e0 / 0x5b4930): the guild view hides the community and
## captions the window UIIT_STT_GUILDVIEW; the community view shows it and
## captions UIIT_STT_COMMUNITY. The community's ShowWindow (0x58ec40) first
## tells the guild window (0x5b3ba0) to show its own panes when the community
## hides and to hide them when it shows; showing them re-checks the guild's
## first tab, which leaves only the info pane up. U (0x5b4980) and the menu's
## community item (0x5b49c0) set their view and then toggle the window
## (`IsVisible` 0xb8f530: hide if shown, show if hidden). The window's own
## left-menu buttons 220 and 221 switch views (message map 0xeb2690 /
## 0xeb26b8).

const TwoDtBuilder = preload("res://scripts/ui/twodt_builder.gd")

const GUILD_2DT := "res_ui\\guild.2dt"
const GUILD_R_2DT := "res_ui\\guild_r.2dt"
const GUILD_W_2DT := "res_ui\\guild_w.2dt"
const FRIEND_2DT := "res_ui\\cumunity_friend.2dt"
const CUT_2DT := "res_ui\\cumunity_cut.2dt"
const NOTE_2DT := "res_ui\\cumunity_note.2dt"

const ID_GUILD := 176
const ID_INFO := 47
const ID_RELATIONS := 164
const ID_WAR := 548
const ID_COMMUNITY := 177
const ID_FRIEND := 646
const ID_BLOCK := 59
const ID_LETTER := 700
## The three tabs, in each view (0x48, 0x49, 0x4a).
const TABS := [72, 73, 74]
const ID_MENU_GUILD := 220
const ID_MENU_COMMUNITY := 221

const CAPTION_GUILD := "UIIT_STT_GUILDVIEW"
const CAPTION_COMMUNITY := "UIIT_STT_COMMUNITY"

## Hover strings the OnCreates attach with style bit 0x80 (0x46d840 /
## 0x46d880, then 0x46d7d0), as [path from the guild window, text key]. The
## string is read, and so is the hover (round 848): CNIFWnd's message slot
## 0x46cee0 answers the hover-enter 0x4009 on a bit-0x80 control with vslot
## 0xb0 (0x46cdf0), which shows the string in the help bubble -- HelpTips
## draws the control's tooltip there.
const GUILD_TOOLTIPS := [
	[[164, 87], "UIIT_STT_GUILD_RESPECT_ALLY"],
	[[164, 88], "UIIT_STT_GUILD_RESPECT_WAR"],
	[[72], "UIIT_STT_GUILD_INFO"],
	[[73], "UIIT_CTL_GUILD_RESPECT"],
	[[74], "UIIT_CTL_WARSIT_WARSITUATION"],
	[[548, 87], "UIIT_CTL_WARSIT_GUILDWAR"],
	[[220], "UIIT_CTL_WK_GUILD"],
	[[221], "UIIT_STT_SILKMALL_COMMUNITY"],
	[[47, 250], "UIIT_MSG_GUILD_SP_GP_TOOLTIP"],
	[[47, 22], "UIIT_STT_GUILD_HELP"],
]
## The same, from the community window (0x58ed59..0x58ee2a) and the blocking
## pane's own OnCreate (0x587ab2), as paths from the community window.
const COMMUNITY_TOOLTIPS := [
	[[72], "UIIT_CTL_FRIEND"],
	[[73], "UIIT_STT_BLOCKMAN_BLOCK"],
	[[74], "UIIT_CTL_LETTER"],
	[[59, 395], "UIIT_STT_CHATING_SHUT_SAVE_SERVER"],
	[[59, 396], "UIIT_STT_CHATING_SHUT_SAVE_PC"],
	[[59, 337], "UIIT_STT_CHATING_SHUT_SAVE_SERVER_HELP"],
	[[646, 337], "UIIT_STT_FRIEND_HELP"],
]

## Children each slot class hides in its OnCreate, by class name. Every
## entry is a `ShowWindow(0)` on a child the handler fetches by id:
## CNIFGuildUserSlot 0x5b9870 (64, 68, 69, 70, 71 -- it keeps 231),
## CNIFAllianceSlot 0x57fdc0 and CNIFHostileSlot 0x5be5f0 (127, 128, 131),
## CNIFContributionSlot 0x5b2fe0 (503, 504, 505), CNIFGuildWarSlot 0x5b2fa0
## (518), CNIFMultiLetterSlot 0x5cc020 (75, 76, 341). The other named
## classes here fetch without hiding: CNIFGuildNotifySlot (0x5b3e40 returns),
## CNIFGuildGrantPowSlot 0x5ad290, CNIFFriendSlot 0x5a9400, CNIFBlockSlot
## 0x588320, CNIFLetterSlot 0x5c4110.
const SLOT_HIDDEN_AT_CREATE := {
	"CNIFGuildUserSlot": [64, 68, 69, 70, 71],
	"CNIFAllianceSlot": [127, 128, 131],
	"CNIFHostileSlot": [127, 128, 131],
	"CNIFContributionSlot": [503, 504, 505],
	"CNIFGuildWarSlot": [518],
	"CNIFMultiLetterSlot": [75, 76, 341],
}

## A friend row's parts, fetched by CNIFFriendSlot's OnCreate (0x5a9400):
## 52 the contact lamp (+0x4e4), 341 the name (+0x4e8), 51 the race icon
## (+0x4ec).
const FRIEND_LAMP := 52
const FRIEND_NAME := 341
const FRIEND_RACE := 51
## The lamp's two pieces, set by the row's fill (0x5a7990) from a state byte
## of the entry: 0 -> 0xd919d0, 1 -> 0xd8dae8. Which of our `online` values
## is which state is **inferred** from the names.
const FRIEND_LAMP_ON := "interface\\guild\\gil_contact_on.ddj"
const FRIEND_LAMP_OFF := "interface\\guild\\gil_contact_off.ddj"
## CNIFBlockSlot's OnCreate sets its row's lamp (46) to this (0x588364).
## 46 is the row's lamp (+0x4e4) and 400 its name (+0x4e8).
const BLOCK_LAMP := 46
const BLOCK_NAME := 400
## The friend count beside the pane's "Friend" label: 646 -> 18 (FriendWnd
## +0x78c), printed by the pane's refresh 0x5a97b0 with this format (UTF-16
## at 0xd8d998) and the literal 20 (`push 0x14` at 0x5a9982) as the second
## number.
const FRIEND_COUNT := 18
const FRIEND_COUNT_FORMAT := ": %d / %d"
const FRIEND_COUNT_MAX := 20

## The guild information fields CNIFGuildWnd binds in its OnCreate
## (0x5b5b5b..0x5b5c33, 47 -> id stored at the offset) and its refresh
## 0x5b5eb0 writes: 120 the GP gauge (+0x7b0), 66 the name line (+0x7b8),
## 115 (+0x7bc), 150 the race mark (+0x7c0), 124 (+0x7c4), 126 (+0x7c8),
## 121 (+0x7cc), 116 (+0x7d4).
const INFO_GAUGE := 120
const INFO_NAME := 66
const INFO_RACE := 150
const INFO_CLEARED := [115, 124, 126, 121, 116]
## The master's name line (the in-guild branch's +0x34 string, 0x5b6015).
const INFO_MASTER := 124
## With no guild, 0x5b5eb0 (0x5b6223..) puts this on 66 (UTF-16 at 0xd92b3c).
const NO_GUILD_TEXT := "UIIT_STT_NO_GUILD"
## The five command buttons (47 -> 37..41, +0x7e8..+0x7f8) and the notice
## slot's edit button (47 -> 222 -> 81, +0x7fc).
const COMMAND_BUTTONS := [37, 38, 39, 40, 41]
const NOTICE_EDIT := [ID_INFO, 222, 81]
## The notice line inside the notice slot, cleared by 0x5b54c0 (222 -> 117).
const NOTICE_TEXT := [ID_INFO, 222, 117]
## A member row's parts that its fill 0x5b6b40 hides for a row past the list
## (0x5b6b87..0x5b6bd9): 64, 68, 69, 70, 71 and 231.
const MEMBER_ROW_PARTS := [64, 68, 69, 70, 71, 231]
## The row's parts by what CNIFGuildUserSlot's OnCreate (0x5b9870, READ)
## stores them as: 64 the contact lamp (+0x4ec), 68 the name (+0x4f4), 69 the
## level (+0x4f8), 70 the rank (+0x4fc), 71 the GP donated (+0x500), 231 the
## race mark (+0x4f0).
const ROW_LAMP := 64
const ROW_NAME := 68
const ROW_LEVEL := 69
const ROW_RANK := 70
const ROW_GP := 71
const ROW_RACE := 231
## The row fill 0x5b6b40 (READ round 821): the four texts' colour, all
## states (0x475d10 state 5) and the disabled one (state 3, which an offline
## member's row is put in, 0x475dd0(3)): the master gold, the rest white.
const ROW_MASTER_COLOUR := 0xffffb541
const ROW_MASTER_OFF_COLOUR := 0xffa17233
const ROW_MEMBER_COLOUR := 0xffffffff
const ROW_MEMBER_OFF_COLOUR := 0xff808080
const ROW_RANK_KEYS := {0: "UIIT_STT_LEADER", 5: "UIIT_STT_GUILD_STAFF", 10: "UIIT_STT_GUILDSMAN"}
## The 16-px race marks, 0x98caa0(.., race, 1) (READ: both the rows and the
## master's mark 150 pass 1).
const RACE_ART := ["interface\\ifcommon\\com_kindred_china16.ddj", "interface\\ifcommon\\com_kindred_europe16.ddj"]
## The info texts' formats (READ, UTF-16 at 0xd92bb0, 0xd92ba0, 0xd8a948).
const LEVEL_FORMAT := "Level %d"
const RATIO_FORMAT := "%d / %d"
const PERCENT_FORMAT := "%d%%"
const NOTICE_NONE := "UIIT_MSG_GUILD_COMMON_NOTEXIST"

## Round 822: the command buttons the dispatcher 0x5b63e0 serves -- index 0
## (37) invites the selected player (0x81fb70(0)), index 2 (39) asks
## "Will you ban [%s]from the guild?" about the selected member row.
const INVITE_BUTTON := 37
const EXPEL_BUTTON := 39
## The row bars (0x5b7090: the slot's art is com_bar01select_ for the
## selected member's row, com_bar01_ for the rest).
const ROW_SELECT_BAR := "SelectBar"
## Round 844: the meta a row keeps its selected state in (_mark_row).
const ROW_SELECTED_META := "row_selected"
## Invite pressed (the owner sends 0x70F3 for the selected player).
signal invite_requested
## The ban question's Yes for a member (the owner sends 0x70F4); a refusal
## the client makes itself (0x4c1f) comes as expel_refused.
signal expel_requested(member_name: String)
signal expel_refused(code: int)
## +0x79c, the selected member's id (0 none): a left press on a filled row
## (CNIFGuildUserSlot 0x5b8790 -> 0x5b86c0).
var selected_member := 0
## +0x800, the open ban question (one at a time, 0x5b6550).
var _expel_box: Control

## Emitted when the window's own left-menu buttons (220 / 221) switch the
## view, so the owner can ask for that view's data.
signal view_changed(view: String)
## Round 814: OK on the grant-name box -- the player's own grant name (""
## clears it).
signal grant_name_submitted(nickname: String)

## Round 814: the grant-name button, CNIFGuildWnd's fourth command button (47
## -> 40; READ, the dispatcher 0x5b63e0's index 3 opens UI_SILKMALL
## 0x641f40's grant-name box for the member selected at +0x79c). OURS: a
## member names only themselves, so it opens for the player's own name with
## no row chosen (this client fills no member rows yet, OPEN), and it is the
## one command button enabled -- whenever the player is in a guild.
const GRANT_NAME_BUTTON := 40
var grant_box: HudCosBox
## The player's own name, for the box's title (the owner sets it).
var own_name := ""

var _twodt: TwoDtBuilder
## The guild window's own node (176). panel_root is the same node.
var guild_root: Control
## The community window (177), a child of guild_root.
var community_root: Control
var _community_view := false
## Whether the player is in a guild, as the last guild_info reply said.
## Until one arrives the window takes 0x5b5eb0's no-guild branch; that the
## client's own guild record starts without its flag is **inferred**.
var _has_guild := false
var _guild_name := ""
var _guild_master := ""
## The window's own visible flag as last seen, so a show is acted on only
## when the window itself goes from hidden to shown -- not when an ancestor
## (the HUD, hidden with F10) is hidden and shown again, which Godot also
## reports as a visibility change.
var _shown_flag := false
## The friend list the rows are drawn from (0x5a85c0 reads the pane's own
## list; this is the last friend list this client received).
var _friends: Array = []
## Round 821: the guild record the information and the member rows are drawn
## from (NetClient.guild_data; the owner sets it), and the model -> race
## lookup the race marks use.
var data: GuildData
var race_of_model: Callable
## Round 844: the relations pane's union pane, CNIFAllianceGuild (UnionPane).
var union_pane: UnionPane
## Round 895: the community view's letter pane and block pane.
var letters: CommunityLetters
var block: CommunityBlock

## Builds the window from the archive's `.2dt` files, in the order the
## client's classes do, and leaves it in the state their OnCreates leave it.
## False, with nothing built, if guild.2dt is missing or does not parse; a
## missing second file only leaves that pane out.
func build_guild(builder: UiBuilder) -> bool:
	_builder = builder
	if builder == null:
		return false
	var guild_file := builder.load_2dt(GUILD_2DT)
	if guild_file == null or guild_file.records.is_empty():
		return false
	_twodt = TwoDtBuilder.new(builder)
	guild_root = _twodt.build(guild_file, GUILD_2DT)
	panel_root = guild_root
	var window_size := Vector2(guild_file.root().rect.size)
	custom_minimum_size = window_size
	size = window_size
	mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(guild_root)

	# 0x5b57c0: guild_r and guild_w under the guild window, moved onto pane
	# 47 (0x5b5804..0x5b5843); then the community under it (0x5b5848).
	var info := TwoDtBuilder.child(guild_root, ID_INFO)
	for path in [GUILD_R_2DT, GUILD_W_2DT]:
		var pane := _load_under(builder, path, guild_root)
		if pane != null and info != null:
			_place(pane, info.position)
	community_root = _load_under(builder, FRIEND_2DT, guild_root)
	if community_root != null:
		# 0x58ec70: cut and note under the community, moved onto its friend
		# pane 646 (0x58eca0..0x58ece2); then the community moves itself to
		# the guild window's origin (0x58ee2f..0x58ee5b) and its children go
		# with it -- inferred (docs/protocol/2DT_FORMAT.md), and the authored
		# offsets agree: its tabs land on the guild's.
		var friend := TwoDtBuilder.child(community_root, ID_FRIEND)
		for path in [CUT_2DT, NOTE_2DT]:
			var pane := _load_under(builder, path, community_root)
			if pane != null and friend != null:
				_place(pane, friend.position)
		_place(community_root, Vector2.ZERO)

	_apply_create_state()
	_add_title_bar(builder.resolve_text(CAPTION_GUILD))
	var bar := get_node_or_null("TitleBar") as Label
	if bar != null:
		# The caption's text-object slot 6 is 0 (0x479c0b): top.
		bar.vertical_alignment = VERTICAL_ALIGNMENT_TOP
	_wire()
	_settle()
	union_pane = UnionPane.new(self)
	return true

func _load_under(builder: UiBuilder, path: String, parent: Control) -> Control:
	var file := builder.load_2dt(path)
	if file == null:
		push_warning("GuildWindow: %s not built" % path)
		return null
	var node := _twodt.build(file, path)
	parent.add_child(node, true)
	return node

## Moves a loaded file's root to `at` in its parent, keeping the settling
## pass on the same spot.
static func _place(node: Control, at: Vector2) -> void:
	node.position = at
	node.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(at, node.size))

## The state the OnCreates leave. **They run in reverse file order.** The
## loader queues each named record with a push_front (0x48fc09..0x48fc2b: a
## node whose next is the list's first, 0x46bf60 {next, prev, value}) --
## the root list beside it is a push_back (0x48fb1f) -- and the send loop
## walks from the front (0x48fc84..0x48fcbd). So in each file the last named
## record gets 0x8065 first and record 0, the window itself, last; the
## guild window's own handler runs after every other guild.2dt class's, and
## loads the other files from inside it, each of which runs its own queue
## the same way when its load ends.
func _apply_create_state() -> void:
	# guild.2dt's queue, last record first: CNIFGuildNotifyView (0x5a9d00,
	# an edit box's settings only), the grant-power rows (fetch only), then
	# CNIFGuildGrantPow (0x5a9ae0): moved onto 47 -> 85 (0x5a9b01..0x5a9b2c)
	# and hidden (0x5a9b37).
	var grant := _at([ID_INFO, 1000])
	var anchor := _at([ID_INFO, 85])
	if grant != null:
		if anchor != null:
			_place(grant, anchor.position)
		grant.visible = false
	# Then the member rows, the notice slot, and every slot class of the
	# files the guild window loads: each hides its own children
	# (SLOT_HIDDEN_AT_CREATE); a slot's children are its own, so where in
	# the queue it runs changes nothing.
	for node in _named(guild_root):
		var cls := str(node.get_meta(TwoDtBuilder.META_CLASS))
		for id in SLOT_HIDDEN_AT_CREATE.get(cls, []):
			var c := TwoDtBuilder.child(node, int(id))
			if c != null:
				c.visible = false
		if cls == "CNIFBlockSlot":
			_set_texture(TwoDtBuilder.child(node, BLOCK_LAMP), FRIEND_LAMP_OFF)

	# The guild window's OnCreate (0x5b57c0), last of its file. Inside it:
	# guild_r and guild_w (their slots above; CNIFAllianceGuild's refresh
	# 0x57c6f0 is not run -- see the record), then cumunity_friend, whose
	# queue runs the friend rows (registering with the pane), CNIFFriendWnd
	# and, last, CNIFCommunityWnd.
	if community_root != null:
		# CNIFFriendWnd 0x5a9a00: +0x78c = 18, +0x798 = the scroll, then
		# 0x5a97b0 -> 0x5a94f0 -> the rows' refresh 0x5a85c0 (0x5a9777):
		# with no list, every row cleared, and the count printed.
		_wire_friend_pane()
		refresh_friends()
		# Round 895: the letter pane (700) and the block pane (59).
		letters = CommunityLetters.new(self)
		block = CommunityBlock.new(self)
		# CNIFCommunityWnd 0x58ec70: cumunity_cut, whose queue ends with
		# CNIFBlockWnd 0x587a50 -- sub-tab 395 checked (0x587aad; no pane),
		# then 0x5877a0 -> 0x586aa0, which fills or clears each row with
		# 0x586130: a row with no name hides its lamp 46 and its name 400
		# (0x58614e..0x586172). This client has no block list, so every row
		# is cleared.
		var block := TwoDtBuilder.child(community_root, ID_BLOCK)
		if block != null:
			TwoDtBuilder.set_tab_checked(TwoDtBuilder.child(block, 395), true)
			for row in block.get_children():
				if row is Control and str(row.get_meta(TwoDtBuilder.META_CLASS, "")) == "CNIFBlockSlot":
					for id in [BLOCK_LAMP, BLOCK_NAME]:
						var part := TwoDtBuilder.child(row, id)
						if part != null:
							part.visible = false
		# cumunity_note, whose queue ends with CNIFLetter 0x5c4a70: 800
		# hidden (0x5c4abc), and 0x5bec70 hides 900, CNIFMultiLetter, which
		# its own OnCreate (0x5c9080) had hidden as well -- after moving
		# itself to its parent's position + (0x11, 0x20) (0x5c90a3..0x5c90d1,
		# vslot 0x9c -> 0x98, an absolute SetPos: 0x46cfa0 -> 0x46cfc0 ->
		# 0xb90d90 -> 0xb90cf0). Its parent is the letter pane, so it sits at
		# (17, 32) in it.
		var letter := TwoDtBuilder.child(community_root, ID_LETTER)
		var multi := TwoDtBuilder.child(letter, 900) if letter != null else null
		if multi != null:
			_place(multi, Vector2(0x11, 0x20))
		if letter != null:
			for id in [800, 900]:
				var c := TwoDtBuilder.child(letter, id)
				if c != null:
					c.visible = false
		# Back in 0x58ec70: friend tab on, the other two off. SetCheck(72)
		# shows the friend pane, whose ShowWindow (0x5a9a40) refreshes it
		# again (0x5a9a4c) -- the pane's visibility hook below.
		_check_tabs(community_root, 0)
		_tooltips(community_root, COMMUNITY_TOOLTIPS)

	# The rest of 0x5b57c0.
	_set_community_shown(false)                        # 0x5b5866
	_hide([ID_INFO, 1200])                             # 0x5b588c: CNIFGuildNotifyView
	TwoDtBuilder.set_tab_checked(_at([ID_RELATIONS, 87]), true)    # 0x5b58a7
	TwoDtBuilder.set_tab_checked(_at([ID_RELATIONS, 88]), false)   # 0x5b58c5
	_check_tabs(guild_root, 0)                         # 0x5b58d7..0x5b58fb
	_tooltips(guild_root, GUILD_TOOLTIPS)
	# 0x5b5c69: colour 0xffffd953 on 47 -> 115 (0x475ce0 writes the same
	# text-object colour words the record's colour goes to).
	var c115 := _at([ID_INFO, 115])
	if c115 != null:
		_twodt.set_text(c115, TwoDtBuilder.text_of(c115)).add_theme_color_override(
			"font_color", TwoDtBuilder.argb(0xffffd953))
	# 0x5b5460(1) sets +0x798 = 1 and calls 0x5b5150. The grant window is
	# already hidden (its OnCreate ran first), so 0x5b518e takes 0x5b51b4:
	# the command buttons are shown and disabled.
	_command_buttons()

## 0x5b5150 with +0x798 = 1 and the grant window hidden: each command
## button 47 -> 37..41 shown (vslot 0x5c, 1) and disabled (0x471dc0(0),
## 0x5b51c8..0x5b51e2), and the notice's edit button 47 -> 222 -> 81
## disabled (0x5b51f9). With no guild (0x9870e0 false, 0x5b521d) nothing is
## enabled again (0x5b536e -> 0x5b5433). A disabled button draws its
## `_disable` piece (0x471dee..0x471e06: +0x160 = +0x37c).
##
## **Open:** for a guild member the client enables some of them by the
## member's rights (0x5b531b..0x5b5433); this client does not carry the
## rights, so they stay disabled for everyone.
##
## Round 822, the in-guild part (0x5b5223..0x5b5442, READ): the player's own
## member record's permission (+0x2c) enables 37 for bit 0x01 (invite), 39
## for 0x02 (expel), 40 for 0x04 and 38 for 0x10000000, and the notice's edit
## button for 0x10. In a guild 38 is then enabled with UIIT_CTL_GUILD_UNION_
## CHAT_GRANT (the master) or _CONFIRM; for the master 40 follows the guild's
## level >= 4 and 41 is enabled; for anyone else 40 is disabled. 38's and
## 41's own requests (union chat, the dispatcher's index 1 and 4) have no
## server here, so they stay disabled (OURS), and 40 keeps round 814's rule
## (the grant name, any member). The notice edit has no server yet either.
func _command_buttons() -> void:
	for id in COMMAND_BUTTONS:
		var b := _at([ID_INFO, id])
		if b != null:
			b.visible = true
			if b is BaseButton:
				(b as BaseButton).disabled = true
	var edit := _at(NOTICE_EDIT) as BaseButton
	if edit != null:
		edit.disabled = true
	var perm := own_permission()
	var invite := _at([ID_INFO, INVITE_BUTTON]) as BaseButton
	if invite != null:
		invite.disabled = perm & GuildData.PERM_INVITE == 0
	var expel := _at([ID_INFO, EXPEL_BUTTON]) as BaseButton
	if expel != null:
		expel.disabled = perm & GuildData.PERM_EXPEL == 0
	var grant := _at([ID_INFO, GRANT_NAME_BUTTON]) as BaseButton
	if grant != null:
		grant.disabled = not _has_guild
	# Round 844 (0x5b5379..0x5b5442, READ): in a guild 38 is enabled and
	# captioned UIIT_CTL_GUILD_UNION_CHAT_GRANT for the master, _CONFIRM for
	# the rest (it opens the permission pane, 0x5b63e0 index 1); the notice's
	# edit button follows the player's 0x10 bit. 41 (the fortress positions)
	# is the master's.
	var perm_btn := _at([ID_INFO, PERMISSION_BUTTON]) as BaseButton
	if perm_btn != null and data != null and data.in_guild and _builder != null:
		perm_btn.disabled = false
		_twodt.set_text(perm_btn, _builder.resolve_text(
			"UIIT_CTL_GUILD_UNION_CHAT_GRANT" if is_master() else "UIIT_CTL_GUILD_UNION_CHAT_CONFIRM"))
	var position_btn := _at([ID_INFO, POSITION_BUTTON]) as BaseButton
	if position_btn != null:
		position_btn.disabled = not _has_guild or not is_master()
	if edit != null:
		edit.disabled = perm & GuildData.PERM_NOTICE == 0
	# 0x5b518e: while the permission pane is up the command buttons are
	# hidden (0x5b5480(0)).
	var pane := _at([ID_INFO, ID_GRANT_PANE])
	if pane != null and pane.visible:
		for id in COMMAND_BUTTONS:
			var b := _at([ID_INFO, id])
			if b != null:
				b.visible = false

## Whether the player is the guild's master (FUN_00989ce0 on the own name).
func is_master() -> bool:
	if data == null or not data.in_guild:
		return false
	var m := data.master()
	return m != null and m.member_name == _me()

## The player's own member record's permission bits (0 outside a guild).
func own_permission() -> int:
	if data == null or not data.in_guild:
		return 0
	for m in data.members:
		if m.member_name == _me():
			return m.permission
	return 0

## The player's name: the record's (NetClient sets it at world entry), else
## the one the owner set.
func _me() -> String:
	return data.own_name if data != null and data.own_name != "" else own_name

## The guild window's ShowWindow (CNIFGuildWnd::vslot_023, 0x5bb150), for
## a show: 0x5bb0a0 first -- the grant window hidden (0x5bb0bf), the command
## buttons shown through 0x5b5480(1) and 0x5b5150, the member list's
## refresh (0x5bab70 -> 0x5ba310 -> 0x5b8580: a row past the list gets
## 0x5b6b40(0), which hides MEMBER_ROW_PARTS), the guild information
## (0x5b5eb0) and the relations and war refreshes -- then the window is
## centred on the screen (0x798c50(0xb0) at 0x5bb16c).
func _on_shown() -> void:
	var grant := _at([ID_INFO, 1000])
	if grant != null:
		grant.visible = false
	_command_buttons()
	for node in _named(guild_root):
		if str(node.get_meta(TwoDtBuilder.META_CLASS)) != "CNIFGuildUserSlot":
			continue
		for id in MEMBER_ROW_PARTS:
			var part := TwoDtBuilder.child(node, id)
			if part != null:
				part.visible = false
	_guild_info()
	# Round 844: the relations refresh's union part (0x5bb0e1 -> 0x5804a0).
	if union_pane != null:
		union_pane.on_shown()
	place_centred()

## The guild information, 0x5b5eb0. Its two branches write the same fields,
## so each undoes the other. `0x9870d0`'s record, flag +4, picks the branch.
##
## **No guild** (flag clear, 0x5b5ef2 -> 0x5b6223): 66 reads
## UIIT_STT_NO_GUILD, 115, 124, 126, 121 and 116 are set to "" (0xe17460),
## the race mark 150 is hidden (0x5b6266..0x5b6272), the GP gauge 120 set to
## 0 (+0x368 / +0x36c), and the notice line 222 -> 117 set to "" (0x5b54c0).
##
## **In a guild** (0x5b5eff..0x5b61d6), with what a guild_info reply carries:
## - 66: the record's std::wstring at +0x18 (buffer at +0x1c; 0x5b5f0d).
##   That it is the guild's name is read: 0x5b6390 assigns record+0x18 from
##   the packet's guild name (via 0x88a420 / 0x5b7b80) and puts it on 66.
##   Ours is the reply's guild name.
## - 124: the record's string at +0x34 (0x5b6015), the name the race lookup
##   looks a member up by (0x5b5f6a..0x5b5f77), beside the "Guild master"
##   label 122: the master's name (**inferred**); ours is the reply's leader.
## - 150: shown (0x5b5f47), its art set from that member's character record
##   (0x9960a0 -> 0x93f370 -> 0x98caa0); when the lookup fails the art is set
##   to "" (0x5b5fcf..0x5b6005). Our reply carries no character record, so
##   it is shown with no art, as the client does on a failed lookup.
## - 115 "Level %d" (0xd92bb0, byte +5), 126 "%d / %d" (0xd92ba0: members,
##   0x988a40, over the level's cap, [level*4 + 0xd92384]: 15, 20, 25, 35,
##   50 for levels 1..5), 116 "%d / %d" (GP +0xc over [level*4 + 0xd92398]:
##   5400, 50400, 135000, 378000, 0 for levels 1..5), 121 "%d%%" (0xd8a948) and the gauge
##   120 (their ratio), and the notice 222 -> 117 (the record's +0x50, or
##   UIIT_MSG_GUILD_COMMON_NOTEXIST when it is empty): the guild_info reply
##   carries no level, points or notice, so these are left blank ("" and 0)
##   rather than filled with a guess. **Open.**
func _guild_info() -> void:
	if data != null and data.in_guild:
		_guild_info_from(data)
		fill_members()
		return
	var name_node := _at([ID_INFO, INFO_NAME])
	if name_node != null:
		_twodt.set_text(name_node, _guild_name if _has_guild else _builder.resolve_text(NO_GUILD_TEXT))
	for id in INFO_CLEARED:
		var c := _at([ID_INFO, id])
		if c == null:
			continue
		var text := _guild_master if (_has_guild and id == INFO_MASTER) else ""
		if text != "" or TwoDtBuilder.text_of(c) != "" or c.get_node_or_null(TwoDtBuilder.TEXT_NODE) != null:
			_twodt.set_text(c, text)
	var race := _at([ID_INFO, INFO_RACE])
	if race != null:
		race.visible = _has_guild
		if _has_guild:
			_set_texture(race, "")
	var gauge := _at([ID_INFO, INFO_GAUGE]) as Range
	if gauge != null:
		gauge.value = 0
	var notice := _at(NOTICE_TEXT)
	if notice != null and notice.get_node_or_null(TwoDtBuilder.TEXT_NODE) != null:
		_twodt.set_text(notice, "")
	_set_notice_body("")
	fill_members()

## Round 821: 0x5b5eb0's in-guild branch, READ, from the guild record: 66
## the name, 115 "Level %d", 150 the master's race mark, 124 the master's
## name, 126 members "%d / %d" over the level's cap, 116 GP "%d / %d" over
## the next level's, 121 "%d%%" (GP / next x 100.0, truncated) and the gauge
## 120 the same ratio -- both 0 at level 5 (0x5b617a) -- and the notice line
## 117: the notice's title, or UIIT_MSG_GUILD_COMMON_NOTEXIST.
func _guild_info_from(d: GuildData) -> void:
	_set_info(INFO_NAME, d.guild_name)
	_set_info(115, LEVEL_FORMAT % d.level)
	var master := d.master()
	_set_info(INFO_MASTER, master.member_name if master != null else "")
	var race := _at([ID_INFO, INFO_RACE])
	if race != null:
		race.visible = true
		var art := _race_art(master.ref_obj_id if master != null else 0)
		_set_texture(race, art)
	_set_info(126, RATIO_FORMAT % [d.members.size(), d.max_members()])
	var next := d.level_up_gp()
	_set_info(116, RATIO_FORMAT % [d.gp, next])
	var ratio := 0.0
	if next > 0 and d.level < GuildData.MAX_MEMBERS.size():
		ratio = float(d.gp) / float(next)
	_set_info(121, PERCENT_FORMAT % int(ratio * 100.0))
	var gauge := _at([ID_INFO, INFO_GAUGE]) as Range
	if gauge != null:
		gauge.value = clampf(ratio, 0.0, 1.0) * (gauge.max_value - gauge.min_value) + gauge.min_value
	var notice := _at(NOTICE_TEXT)
	if notice != null:
		_twodt.set_text(notice, d.notice_title if d.notice_title != "" else _builder.resolve_text(NOTICE_NONE))
	# Round 844: the body goes on the notice view's text (0x5b61ff -> 0x5aad40).
	_set_notice_body(d.notice_body)

func _set_info(id: int, text: String) -> void:
	var c := _at([ID_INFO, id])
	if c != null:
		_twodt.set_text(c, text)

## The race mark for a model (16 px), or "" when the model has no race row.
func _race_art(ref_obj_id: int) -> String:
	var race: int = int(race_of_model.call(ref_obj_id)) if race_of_model.is_valid() and ref_obj_id != 0 else -1
	return RACE_ART[race] if race >= 0 and race < RACE_ART.size() else ""

## The member rows (0x5ba310 -> 0x5b8580 -> 0x5b6b40, READ round 821): the
## members sorted by the list's mode +0x7a0 -- 0, the default, orders them by
## name (the multimap 0x57f260 keyed by the shown name); modes 1-3, the column
## headers', are not built -- each row filled in the rows' order, a row past
## the list cleared (MEMBER_ROW_PARTS hidden). The scroll (+0x380) is not
## built: the first rows show.
func fill_members() -> void:
	var rows := member_rows()
	var list := sorted_members()
	if _member_scroll != null:
		_member_scroll.set_max_line(list.size() - rows.size())
	var first := _member_scroll.line if _member_scroll != null else 0
	for i in rows.size():
		var k := first + i
		_fill_row(rows[i], list[k] if k < list.size() else null)
	# A member who left takes the selection with them (OURS); the rest keep
	# their marks.
	if selected_member != 0 and (data == null or data.member(selected_member) == null):
		selected_member = 0
	for row in rows:
		_mark_row(row, selected_member != 0 and int(row.get_meta("guild_member", 0)) == selected_member)

## Round 844, the list's order (0x5ba310, READ): +0x7a0 picks the key, set
## by the headers 400..403 (0x5baae0) -- 0 the shown name (by the display
## mode below: name, grant name or fortress position), ascending (a
## std::multimap walked from its start); 1 the level, highest first (walked
## from its end); 2 the class (0 master, 5 staff, 10 member), master first;
## 3 the GP donated, most first. That the multimaps use std::less is
## INFERRED (their comparators were not read); the walk directions are READ.
## Equal keys keep the record's order (a multimap keeps insertion order).
const SORT_NAME := 0
const SORT_LEVEL := 1
const SORT_CLASS := 2
const SORT_GP := 3
## The headers (message map 0xeb27b8..: 0x190..0x193 -> 0x5baae0).
const SORT_HEADERS := [400, 401, 402, 403]
## The name-mode button (47 -> 23, stl_condition.ddj; message map -> 0x5ba970):
## each press cycles +0x7a3 (0, 1, 2) and retitles header 400.
const NAME_MODE_BUTTON := 23
const NAME_MODE_TITLES := ["UIIT_STT_GUILDSMAN", "UIIT_STT_TITLE", "UIIT_STT_GUILD_POSITION"]
## The member list's scroll bar (47 -> 21; the refill 0x5b8580 starts at its
## line, +0x7d0 -> +0x380).
const MEMBER_SCROLL := 21
## The fortress position texts by siege role (UI_FORT::FUN_009961a0's
## switch at 0x996299, READ: 0 "", 1, 2, 4, 8, 0x10, 0x20).
const SIEGE_ROLE_KEYS := {1: "UIIT_STT_FORT_GUILD_COMMANDER", 2: "UIIT_STT_FORT_GUILD_SUBCOMMANDER",
	4: "UIIT_STT_FORT_GUILD_BATTLEMANAGER", 8: "UIIT_STT_FORT_GUILD_PRODUCTMANAGER",
	0x10: "UIIT_STT_FORT_GUILD_TRAINERMANAGER", 0x20: "UIIT_STT_FORT_GUILD_ENGINEER"}

## +0x7a0 and +0x7a3 (both 0 at create).
var sort_mode := SORT_NAME
var name_mode := 0
var _member_scroll: VScroll2dt

## The members in the list's order (sort_mode; the name key by name_mode).
func sorted_members() -> Array:
	var list: Array = []
	if data == null or not data.in_guild:
		return list
	var keyed: Array = []
	for i in data.members.size():
		keyed.append([data.members[i], i])
	var mode := sort_mode
	keyed.sort_custom(func(a: Array, b: Array) -> bool:
		var ma: GuildData.Member = a[0]
		var mb: GuildData.Member = b[0]
		match mode:
			SORT_LEVEL:
				if ma.level != mb.level:
					return ma.level > mb.level
			SORT_CLASS:
				if ma.member_class != mb.member_class:
					return ma.member_class < mb.member_class
			SORT_GP:
				if ma.gp_donation != mb.gp_donation:
					return ma.gp_donation > mb.gp_donation
			_:
				var ka := shown_name(ma)
				var kb := shown_name(mb)
				if ka != kb:
					return ka < kb
		return int(a[1]) < int(b[1]))
	for e in keyed:
		list.append(e[0])
	return list

## The row's name by the display mode (0x5b4a00): the name (+4), the grant
## name (+0x40) or the fortress position text (+0x60).
func shown_name(m: GuildData.Member) -> String:
	match name_mode:
		1:
			return m.nickname
		2:
			var key: String = SIEGE_ROLE_KEYS.get(m.siege_authority, "")
			return _builder.resolve_text(key) if key != "" and _builder != null else ""
	return m.member_name

## 0x5baae0: a header sets the order and refills the list.
func press_sort(mode: int) -> void:
	sort_mode = clampi(mode, SORT_NAME, SORT_GP)
	fill_members()

## 0x5ba970: the next name mode, header 400's caption, and a refill.
func press_name_mode() -> void:
	name_mode = (name_mode + 1) % 3
	var header := _at([ID_INFO, SORT_HEADERS[0]])
	if header != null and _builder != null:
		_twodt.set_text(header, _builder.resolve_text(NAME_MODE_TITLES[name_mode]))
	fill_members()

func member_scroll_line() -> int:
	return _member_scroll.line if _member_scroll != null else 0

func member_scroll_to(to: int) -> void:
	if _member_scroll != null:
		_member_scroll.scroll_to(to)

func _wire_member_list() -> void:
	for i in SORT_HEADERS.size():
		var h := _at([ID_INFO, SORT_HEADERS[i]]) as BaseButton
		if h != null:
			h.pressed.connect(press_sort.bind(i))
	var mode_btn := _at([ID_INFO, NAME_MODE_BUTTON]) as BaseButton
	if mode_btn != null:
		mode_btn.pressed.connect(press_name_mode)
	var info := _at([ID_INFO])
	_member_scroll = VScroll2dt.build_on(_at([ID_INFO, MEMBER_SCROLL]), _builder, info)
	if _member_scroll != null:
		_member_scroll.changed.connect(func(_l: int) -> void: fill_members())

## 0x5b86c0: the selection moves to `id`, every row's bar following it.
func select_member(id: int) -> void:
	if id == selected_member:
		return
	for row in member_rows():
		_mark_row(row, id != 0 and int(row.get_meta("guild_member", 0)) == id)
	selected_member = id

## 0x5b7090 on one row (the friend rows' 0x5a8700 is the same): the row is a
## CNIFBarWnd, and selecting it SETS ITS OWN ART -- com_bar01select_Left.ddj
## (+0x4e8 = 1) for the selected member, com_bar01_Left.ddj (+0x4e8 = 0) for
## every other row -- which the bar cuts at its last '_' (0x4733a0) and draws
## as left / mid / right (READ). com_bar01select_ is com_bar01_ with a 1-px
## (255, 178, 82) frame inset 2 px all round (MEASURED in Media.pk2): the
## "yellow highlight around the name". It is a frame, not a fill; nothing
## differs on hover (CNIFGuildUserSlot handles 0x201 only, 0x5b8790), and it
## moves only when another row is pressed (0x5b86c0) -- a refill re-marks the
## rows from the kept id (0x5b8580).
##
## Round 844: the art is swapped in place, as the original does. Before, a
## second bar went in UNDER the row's own opaque com_bar01_ (move_child 0),
## so the selection never showed (the user's report).
func _mark_row(row: Control, on: bool) -> void:
	if row == null or _builder == null:
		return
	if bool(row.get_meta(ROW_SELECTED_META, false)) == on and row.get_node_or_null("RowBar") != null:
		return
	row.set_meta(ROW_SELECTED_META, on)
	var old := row.get_node_or_null("RowBar")
	var at := old.get_index() if old != null else 0
	if old != null:
		row.remove_child(old)
		old.queue_free()
	_builder._add_row_bar_from(row, UiBuilder.ROW_BAR_SELECTED_DDJ if on else UiBuilder.ROW_BAR_DDJ, row.size)
	var fresh := row.get_node_or_null("RowBar") as Control
	if fresh != null:
		fresh.mouse_filter = Control.MOUSE_FILTER_IGNORE
		row.move_child(fresh, at)

## Whether a row draws the selected art (round 844; the row's +0x4e8).
static func row_selected(row: Control) -> bool:
	return row != null and bool(row.get_meta(ROW_SELECTED_META, false))

## CNIFGuildUserSlot 0x5b8790: a left press on a row with a member selects it.
func _on_row_input(event: InputEvent, row: Control) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	if mb.button_index != MOUSE_BUTTON_LEFT:
		if _member_scroll != null:
			_member_scroll._wheel(event)
		return
	var id := int(row.get_meta("guild_member", 0))
	if id != 0:
		select_member(id)

## Index 2 (39): needs a selected member and no question open (0x5b6544,
## 0x5b6550). Yes runs 0x824190, which refuses the master and the player
## with 0x4c1f (0x8241e7..0x824276) and otherwise sends the name.
func open_expel_question() -> void:
	if selected_member == 0 or is_instance_valid(_expel_box) or data == null:
		return
	var m := data.member(selected_member)
	if m == null:
		return
	var box := GuildMsgBox.expel_question(_builder, m.member_name)
	if box == null:
		return
	var id := m.character_id
	box.confirmed.connect(func() -> void:
		var target := data.member(id) if data != null else null
		if target == null:
			return
		if target.member_class == GuildData.CLASS_MASTER or target.member_name == _me():
			expel_refused.emit(GuildOpsNet.CODE_EXPEL_NOT_ALLOWED)
			return
		expel_requested.emit(target.member_name))
	var host: Node = get_parent() if get_parent() != null else self
	host.add_child(box)
	box.centre_on(get_viewport_rect().size)
	_expel_box = box

## The CNIFGuildUserSlot rows, top to bottom.
func member_rows() -> Array[Control]:
	var out: Array[Control] = []
	if guild_root == null:
		return out
	for node in _named(guild_root):
		if str(node.get_meta(TwoDtBuilder.META_CLASS)) == "CNIFGuildUserSlot":
			out.append(node)
	out.sort_custom(func(a: Control, b: Control) -> bool: return a.position.y < b.position.y)
	return out

## One row (0x5b6b40): null clears it; a member shows its lamp (gil_contact_
## on / off by the record's +0x26), its race mark, name, level, rank and GP
## donated, in the master's gold or white, the disabled colour when offline.
func _fill_row(row: Control, m: GuildData.Member) -> void:
	row.set_meta("guild_member", m.character_id if m != null else 0)
	if m == null:
		for id in MEMBER_ROW_PARTS:
			var part := TwoDtBuilder.child(row, id)
			if part != null:
				part.visible = false
		return
	var master := m.member_class == GuildData.CLASS_MASTER
	var colour: int
	if m.online:
		colour = ROW_MASTER_COLOUR if master else ROW_MEMBER_COLOUR
	else:
		colour = ROW_MASTER_OFF_COLOUR if master else ROW_MEMBER_OFF_COLOUR
	_set_texture(TwoDtBuilder.child(row, ROW_LAMP), FRIEND_LAMP_ON if m.online else FRIEND_LAMP_OFF)
	_set_art(TwoDtBuilder.child(row, ROW_RACE), _race_art(m.ref_obj_id))
	var rank_key: String = ROW_RANK_KEYS.get(m.member_class, "")
	var texts := [[ROW_NAME, shown_name(m)], [ROW_LEVEL, "%d" % m.level],
		[ROW_RANK, _builder.resolve_text(rank_key) if rank_key != "" else ""], [ROW_GP, "%d" % m.gp_donation]]
	for pair in texts:
		var c := TwoDtBuilder.child(row, int(pair[0]))
		if c == null:
			continue
		var label := _twodt.set_text(c, str(pair[1]))
		if label != null:
			label.add_theme_color_override("font_color", TwoDtBuilder.argb(colour))
	for id in MEMBER_ROW_PARTS:
		var part := TwoDtBuilder.child(row, id)
		if part != null:
			part.visible = true

## Redraws the information and the rows from the record (GuildData.changed).
func refresh_guild() -> void:
	if data != null:
		_has_guild = data.in_guild
	if visible:
		_guild_info()
		_command_buttons()

## The player's guild as the last guild reply said (guild_info, create or
## join; a leave sets it to none): whether they are in one, its name and its
## master's name. Redraws the information at once if the window is up.
func set_guild(in_guild: bool, guild_name: String = "", master_name: String = "") -> void:
	_has_guild = in_guild
	_guild_name = guild_name if in_guild else ""
	_guild_master = master_name if in_guild else ""
	if visible:
		_guild_info()
		_command_buttons()

## Round 814: the grant-name box for the player's own name (any open one is
## closed first). Does nothing outside a guild or without the layout.
func open_grant_name_box() -> void:
	if not _has_guild or _builder == null:
		return
	if grant_box != null and is_instance_valid(grant_box):
		grant_box.queue_free()
	grant_box = HudCosBox.new()
	if not grant_box.build_grant_name_input(_builder, own_name):
		grant_box.free()
		grant_box = null
		return
	grant_box.accepted.connect(func(nick: String) -> void: grant_name_submitted.emit(nick))
	var host: Node = get_parent() if get_parent() != null else self
	host.add_child(grant_box)
	grant_box.centre_on(get_viewport_rect().size)

## 0x798c50: the window moved so that x = (screen width >> 1) - (width >> 1)
## and y = (screen height >> 1) - (height >> 1) -- integer halves, read from
## the `cdq / sub / sar 1` pairs -- through vslot 0x9c, on every show. The
## screen here is the viewport in the UI's own units (what the UI scale
## changes). **Ours:** the result is kept inside the viewport's top-left
## corner, so the caption and close button stay reachable when the window is
## larger than the view (621x434 in a 1152x648 view at UI scale 1.5, 768x432,
## would start at y = -1).
func place_centred() -> void:
	var view := get_viewport_rect().size
	var x := int(view.x) / 2 - int(size.x) / 2
	var y := int(view.y) / 2 - int(size.y) / 2
	position = Vector2(clampi(x, 0, maxi(0, int(view.x) - int(size.x))),
		clampi(y, 0, maxi(0, int(view.y) - int(size.y))))

## Checks the tab at `index` of TABS under `root` and unchecks the others,
## each SetCheck showing or hiding its pane.
static func _check_tabs(root: Control, index: int) -> void:
	for i in TABS.size():
		TwoDtBuilder.set_tab_checked(TwoDtBuilder.child(root, TABS[i]), i == index)

func _named(root: Node) -> Array[Control]:
	var out: Array[Control] = []
	for n in root.find_children("*", "Control", true, false):
		if n.has_meta(TwoDtBuilder.META_CLASS) and str(n.get_meta(TwoDtBuilder.META_CLASS)) != "":
			out.append(n)
	return out

func _at(path: Array) -> Control:
	return TwoDtBuilder.find_path(guild_root, path)

func _hide(path: Array) -> void:
	var c := _at(path)
	if c != null:
		c.visible = false

func _tooltips(root: Control, table: Array) -> void:
	for entry in table:
		var node := TwoDtBuilder.find_path(root, entry[0])
		if node == null:
			continue
		node.tooltip_text = _builder.resolve_text(entry[1])
		if node.mouse_filter == Control.MOUSE_FILTER_IGNORE:
			node.mouse_filter = Control.MOUSE_FILTER_PASS

## _set_texture for a control the layout gives no art (a row's race mark
## 231 is authored bare): a picture child of its size carries it, as the
## party pane's race mark does.
func _set_art(node: Control, path: String) -> void:
	if node == null:
		return
	if node is TextureRect:
		_set_texture(node, path)
		return
	var pic := node.get_node_or_null("Art") as TextureRect
	if pic == null:
		pic = TextureRect.new()
		pic.name = "Art"
		pic.mouse_filter = Control.MOUSE_FILTER_IGNORE
		pic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		pic.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		node.add_child(pic)
	pic.size = node.size
	pic.texture = _builder.load_texture(path) if path != "" else null

func _set_texture(node: Control, path: String) -> void:
	if node is TextureRect:
		(node as TextureRect).texture = _builder.load_texture(path) if path != "" else null

func _wire() -> void:
	var to_guild := _at([ID_MENU_GUILD]) as BaseButton
	if to_guild != null:
		to_guild.pressed.connect(func() -> void:
			show_guild_view()
			view_changed.emit("guild"))
	var to_community := _at([ID_MENU_COMMUNITY]) as BaseButton
	if to_community != null:
		to_community.pressed.connect(func() -> void:
			show_community_view()
			view_changed.emit("community"))
	var grant := _at([ID_INFO, GRANT_NAME_BUTTON]) as BaseButton
	if grant != null:
		grant.pressed.connect(open_grant_name_box)
	var invite := _at([ID_INFO, INVITE_BUTTON]) as BaseButton
	if invite != null:
		invite.pressed.connect(func() -> void: invite_requested.emit())
	var expel := _at([ID_INFO, EXPEL_BUTTON]) as BaseButton
	if expel != null:
		expel.pressed.connect(open_expel_question)
	for row in member_rows():
		row.mouse_filter = Control.MOUSE_FILTER_STOP
		row.gui_input.connect(_on_row_input.bind(row))
	_wire_member_list()
	_wire_844()
	# The window's ShowWindow(1) (0x5bb150).
	visibility_changed.connect(func() -> void:
		if visible and not _shown_flag:
			_on_shown()
		_shown_flag = visible)
	if community_root != null:
		# The friend pane's ShowWindow(1) refreshes its rows (0x5a9a40 ->
		# 0x5a97b0, at 0x5a9a4c).
		var friend := TwoDtBuilder.child(community_root, ID_FRIEND)
		if friend != null:
			friend.visibility_changed.connect(func() -> void:
				if friend.visible:
					refresh_friends())
	if community_root != null:
		# The community's message map sends the letter tab's click (id 74) to
		# 0x58ef20, which clears the letter pane's +0x790 and hides 900 again
		# (0x5bed20(0)). The tab's own click has run first.
		var letter_tab := TwoDtBuilder.child(community_root, 74) as BaseButton
		if letter_tab != null:
			letter_tab.pressed.connect(func() -> void:
				var multi := TwoDtBuilder.find_path(community_root, [ID_LETTER, 900])
				if multi != null:
					multi.visible = false)

## The community's ShowWindow (0x58ec40): the guild window's panes first
## (0x5b3ba0 with the opposite flag), then the community itself.
func _set_community_shown(shown: bool) -> void:
	_show_guild_panes(not shown)
	if community_root != null:
		community_root.visible = shown
	_community_view = shown

## 0x5b3ba0: 164, 548 and 47 shown or hidden; when shown, the guild's first
## tab checked and the other two not, which leaves only 47 up.
func _show_guild_panes(shown: bool) -> void:
	for id in [ID_RELATIONS, ID_WAR, ID_INFO]:
		var pane := TwoDtBuilder.child(guild_root, id)
		if pane != null:
			pane.visible = shown
	if shown:
		_check_tabs(guild_root, 0)

## 0x5b48e0: the community hidden, the guild caption.
func show_guild_view() -> void:
	_set_community_shown(false)
	set_title(_builder.resolve_text(CAPTION_GUILD))

## 0x5b4930: the community shown, the community caption. The community's
## own tabs are not reset (0x58ec40 does not touch them).
func show_community_view() -> void:
	_set_community_shown(true)
	set_title(_builder.resolve_text(CAPTION_COMMUNITY))

func is_community_view() -> bool:
	return _community_view

## U (0x5b4980): the guild view, then the window toggled.
func toggle_guild_view() -> void:
	var was_visible := visible
	show_guild_view()
	visible = not was_visible

## The menu's community item (0x5b49c0): the community view, then toggled.
func toggle_community_view() -> void:
	var was_visible := visible
	show_community_view()
	visible = not was_visible

## A control of the guild window by its GetChild path, for a caller filling
## it (`[646, 339, 341]` is the first friend row's name).
func control(path: Array) -> Control:
	return _at(path)

## The friend rows (CNIFFriendSlot, in file order: the order they register
## with the friend pane, 0x5a92b0).
func friend_rows() -> Array[Control]:
	var out: Array[Control] = []
	if community_root == null:
		return out
	var pane := TwoDtBuilder.child(community_root, ID_FRIEND)
	if pane == null:
		return out
	for c in pane.get_children():
		if c is Control and str(c.get_meta(TwoDtBuilder.META_CLASS, "")) == "CNIFFriendSlot":
			out.append(c)
	return out

## Keeps the friend list and redraws the rows from it (refresh_friends).
## Each entry is a FriendNet.FriendEntry (character_id, friend_name,
## ref_obj_id, state; `online` is state 0).
func fill_friends(friends: Array) -> void:
	_friends = friends.duplicate()
	if _friend_sorted:
		_sort_friends()
	if selected_friend != 0 and FriendNet.name_of(_friends, selected_friend) == "":
		selected_friend = 0
	refresh_friends()

## The friend pane's refresh (0x5a85c0, reached from 0x5a97b0 -> 0x5a94f0):
## row i shows entry (scroll line + i), and a row past the list is cleared.
## The rows are in file order: each row's OnCreate pushes it to the front of
## the pane's list (0x5a92b0), and the OnCreates run last row first, so the
## list ends in file order.
##
## A filled row (0x5a7990): the lamp on (state 0) or off (state 1), the race
## icon from the friend's character record (the RefObjID's +0x9c: 0 china,
## 1 europe; nothing when the lookup fails, 0x5a7abe), the name, and all
## three shown. A cleared row hides all three (0x5a79d3..0x5a79fb).
##
## 0x5a97b0 then prints the count on 646 -> 18: FRIEND_COUNT_FORMAT with the
## list's size and 20 (0x5a997a..0x5a9991).
func refresh_friends() -> void:
	var rows := friend_rows()
	if _friend_scroll != null:
		_friend_scroll.set_max_line(_friends.size() - rows.size())
	var first := _friend_scroll.line if _friend_scroll != null else 0
	for i in rows.size():
		var row := rows[i]
		var lamp := TwoDtBuilder.child(row, FRIEND_LAMP)
		var name_node := TwoDtBuilder.child(row, FRIEND_NAME)
		var race := TwoDtBuilder.child(row, FRIEND_RACE)
		var k := first + i
		if k >= _friends.size():
			for part in [lamp, name_node, race]:
				if part != null:
					part.visible = false
			row.set_meta("friend_id", 0)
			_mark_row(row, false)
			continue
		var entry: Variant = _friends[k]
		var online := bool(entry.get("online")) if entry is Object and "online" in entry else false
		var who := str(entry.get("friend_name")) if entry is Object and "friend_name" in entry else str(entry)
		var ref := int(entry.get("ref_obj_id")) if entry is Object and "ref_obj_id" in entry else 0
		var id := int(entry.get("character_id")) if entry is Object and "character_id" in entry else 0
		_set_texture(lamp, FRIEND_LAMP_ON if online else FRIEND_LAMP_OFF)
		_set_texture(race, _race_art(ref))
		if name_node != null:
			_twodt.set_text(name_node, who)
		for part in [lamp, name_node, race]:
			if part != null:
				part.visible = true
		row.set_meta("friend_id", id)
		_mark_row(row, id != 0 and id == selected_friend)
	var count := TwoDtBuilder.find_path(community_root, [ID_FRIEND, FRIEND_COUNT]) if community_root != null else null
	if count != null:
		_twodt.set_text(count, FRIEND_COUNT_FORMAT % [_friends.size(), FRIEND_COUNT_MAX])

# --- the friend pane's controls (round 834) ----------------------------------------
#
# READ (docs/protocol/friends.md 7.3): a left press on a filled row selects
# it (CNIFFriendSlot vslot_017, 0x5a8880); there is no double-click and no
# right-click menu. 39 Whisper puts "$name " on the chat line (0x5a6350, the
# friend need not be in the game); 40 Add friend opens the input box
# (0x5a7160); 41 Delete friend asks UIIT_MSG_FRIEND_IDDELET about the
# selected row, whose Yes sends 0x7304 (0x5a87c0). The header 62 sorts the
# list by name (0x5a99f0; ascending is INFERRED).

const FRIEND_WHISPER := 39
const FRIEND_ADD := 40
const FRIEND_DELETE := 41
const FRIEND_SORT := 62
const FRIEND_SCROLL := 338

## Whisper pressed with a friend selected: their name.
signal friend_whisper_requested(friend_name: String)
## Add friend pressed.
signal friend_add_requested
## Delete friend pressed with a friend selected.
signal friend_delete_requested(character_id: int, friend_name: String)

## The selected friend's character id, 0 for none.
var selected_friend := 0
var _friend_scroll: VScroll2dt
var _friend_sorted := false

func _wire_friend_pane() -> void:
	var pane := TwoDtBuilder.child(community_root, ID_FRIEND) if community_root != null else null
	if pane == null:
		return
	for row in friend_rows():
		var r := row
		r.mouse_filter = Control.MOUSE_FILTER_STOP
		r.gui_input.connect(func(e: InputEvent) -> void: _on_friend_row_input(e, r))
	var wiring := {FRIEND_WHISPER: press_friend_whisper, FRIEND_ADD: press_friend_add,
		FRIEND_DELETE: press_friend_delete, FRIEND_SORT: press_friend_sort}
	for id in wiring:
		var b := TwoDtBuilder.child(pane, id) as BaseButton
		if b != null:
			b.pressed.connect(wiring[id])
	_friend_scroll = VScroll2dt.build_on(TwoDtBuilder.child(pane, FRIEND_SCROLL), _builder, pane)
	if _friend_scroll != null:
		_friend_scroll.changed.connect(func(_l: int) -> void: refresh_friends())

func _on_friend_row_input(event: InputEvent, row: Control) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	if mb.button_index == MOUSE_BUTTON_LEFT:
		var id := int(row.get_meta("friend_id", 0))
		if id != 0:
			select_friend(id)
	elif _friend_scroll != null:
		_friend_scroll._wheel(event)

func select_friend(id: int) -> void:
	selected_friend = id
	for row in friend_rows():
		_mark_row(row, id != 0 and int(row.get_meta("friend_id", 0)) == id)

func _selected_friend_name() -> String:
	return FriendNet.name_of(_friends, selected_friend) if selected_friend != 0 else ""

func press_friend_whisper() -> void:
	var who := _selected_friend_name()
	if who != "":
		friend_whisper_requested.emit(who)

func press_friend_add() -> void:
	friend_add_requested.emit()

func press_friend_delete() -> void:
	var who := _selected_friend_name()
	if who != "":
		friend_delete_requested.emit(selected_friend, who)

func press_friend_sort() -> void:
	_friend_sorted = true
	_sort_friends()
	refresh_friends()

func _sort_friends() -> void:
	_friends.sort_custom(func(a, b) -> bool: return str(a.friend_name) < str(b.friend_name))

## The friend rows' scroll line (0 without the bar).
func friend_scroll_line() -> int:
	return _friend_scroll.line if _friend_scroll != null else 0

func friend_scroll_to(to: int) -> void:
	if _friend_scroll != null:
		_friend_scroll.scroll_to(to)

# --- round 844: the notice, the permission pane, the GP donation ----------------
#
# READ (sro_client.exe):
# - The notice bar 47 -> 222 (CNIFGuildNotifySlot) shows the title (0x5b54c0
#   on 117). A left press on it (vslot_017 0x5b7110) flips its flag +0x348,
#   sets its art to gil_windo02_on / _off and shows / hides the notice view
#   47 -> 1200 (CNIFGuildNotifyView, the guild window's +0x7a8, 0x5b3c80),
#   whose text 155 holds the body (0x5b5eb0 -> 0x5aad40; the control is built
#   with 0x400 characters, 0x5a9d00). The view's Confirm 153 (0x5a9d90) puts
#   the bar back (0x5b80a0(0)) and hides the view.
# - The bar's pencil 222 -> 81 (message map 0x51 -> 0x5b3cb0) opens
#   GDR_GUILD_NOTIFY_WRITE through 0x79b380(1, 1) (GuildNotifyWrite).
# - Button 38 (index 1 of 0x5b63e0, in a guild): the permission pane 47 ->
#   1000 (CNIFGuildGrantPow) shown and filled from the members (0x5ad320:
#   every member but the master, by name), the command buttons hidden
#   (0x5b5480(0)), and the rows' +0x4e4 set to whether the player is the
#   master (0x5ac000): the master edits, everyone else only looks. A row
#   (CNIFGuildGrantPowSlot, 0x5ac150): the race mark, the name, and five
#   checks, 105..109 = bits 0x01 join (invite), 0x02 withdraw (expel), 0x04
#   union (union chat), 0x08 storage, 0x10 notice. The union header 93's
#   tooltip is UIIT_MSG_GUILD_UNION_CHAT_TOOLTIP with the members holding 0x04
#   + 1 and 12 (0x5ab0f0). Confirm 151 (0x5ad250 -> SendGuildMsg_104,
#   0x5ace60) sends 0x7104 {u8 n, n x {u32 member id, u32 permission}} for the
#   rows whose bits changed, then hides the pane and shows the command
#   buttons; Cancel 152 only hides it. The scroll 97 moves the rows
#   (vslot_036 0x5ac9d0 -> 0x5ac8d0).
# - The donation button 250 (message map 0xfa -> 0x5b68a0), in a guild: the
#   GP donation window (child 1500 of 47, 360 x 240, msgbox2_window_, centred;
#   resinfo\ifguildpointup.txt).

const PERMISSION_BUTTON := 38
const POSITION_BUTTON := 41
const ID_GRANT_PANE := 1000
const ID_NOTICE_SLOT := 222
const ID_NOTICE_VIEW := 1200
const NOTICE_VIEW_TEXT := 155
const NOTICE_VIEW_OK := 153
const NOTICE_ON_ART := "interface\\guild\\gil_windo02_on.ddj"
const NOTICE_OFF_ART := "interface\\guild\\gil_windo02_off.ddj"
const NOTICE_BODY_MAX := 0x400
const DONATE_BUTTON := 250
const GRANT_OK := 151
const GRANT_CANCEL := 152
const GRANT_SCROLL := 97
const GRANT_UNION_HEADER := 93
const GRANT_ROW_NAME := 68
const GRANT_ROW_RACE := 231
## The row's checks and the bit each shows (0x5ac150, READ).
const GRANT_CHECKS := [105, 106, 107, 108, 109]
const GRANT_BITS := [0x01, 0x02, 0x04, 0x08, 0x10]
## The union chat members' cap in the tooltip (0x5ab0f0 `push 0xc`).
const UNION_CHAT_MAX := 12

## The pencil pressed (the owner opens the notice write window).
signal notice_write_requested
## Confirm on the permission pane: [[member id, permission], ...] for the
## rows whose bits changed (the owner sends 0x7104).
signal permissions_submitted(changes: Array)
## "Position allocating" pressed with a member chosen (c:0x5b63e0 index 4).
signal position_wanted(member_id: int)
## The donation button pressed (the owner opens the GP donation window).
signal donate_requested

## The notice bar's flag (+0x348): the body view is open.
var notice_open := false
## The pane's members (ids, in its order) and their edited bits.
var _grant_ids: Array = []
var _grant_perm := {}
var _grant_editable := false
var _grant_scroll: VScroll2dt

func _wire_844() -> void:
	var slot := _at([ID_INFO, ID_NOTICE_SLOT])
	if slot != null:
		slot.mouse_filter = Control.MOUSE_FILTER_STOP
		slot.gui_input.connect(func(e: InputEvent) -> void:
			var mb := e as InputEventMouseButton
			if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
				toggle_notice_view())
	var view_ok := _at([ID_INFO, ID_NOTICE_VIEW, NOTICE_VIEW_OK]) as BaseButton
	if view_ok != null:
		view_ok.pressed.connect(close_notice_view)
	var view_text := _at([ID_INFO, ID_NOTICE_VIEW, NOTICE_VIEW_TEXT]) as LineEdit
	if view_text != null:
		view_text.editable = false
		view_text.max_length = NOTICE_BODY_MAX
	var pencil := _at(NOTICE_EDIT) as BaseButton
	if pencil != null:
		pencil.pressed.connect(func() -> void: notice_write_requested.emit())
	var perm_btn := _at([ID_INFO, PERMISSION_BUTTON]) as BaseButton
	if perm_btn != null:
		perm_btn.pressed.connect(open_permission_pane)
	var position_btn := _at([ID_INFO, POSITION_BUTTON]) as BaseButton
	if position_btn != null:
		position_btn.pressed.connect(func() -> void:
			if selected_member != 0:
				position_wanted.emit(selected_member))
	var ok := _at([ID_INFO, ID_GRANT_PANE, GRANT_OK]) as BaseButton
	if ok != null:
		ok.pressed.connect(press_permission_confirm)
	var cancel := _at([ID_INFO, ID_GRANT_PANE, GRANT_CANCEL]) as BaseButton
	if cancel != null:
		cancel.pressed.connect(close_permission_pane)
	for row in grant_rows():
		for i in GRANT_CHECKS.size():
			var box := TwoDtBuilder.child(row, int(GRANT_CHECKS[i])) as BaseButton
			if box != null:
				box.toggled.connect(_on_grant_check.bind(row, i))
		row.mouse_filter = Control.MOUSE_FILTER_PASS
		row.gui_input.connect(func(e: InputEvent) -> void:
			if _grant_scroll != null:
				_grant_scroll._wheel(e))
	var pane := _at([ID_INFO, ID_GRANT_PANE])
	_grant_scroll = VScroll2dt.build_on(_at([ID_INFO, ID_GRANT_PANE, GRANT_SCROLL]), _builder, pane)
	if _grant_scroll != null:
		_grant_scroll.changed.connect(func(_l: int) -> void: fill_grant())
	var donate := _at([ID_INFO, DONATE_BUTTON]) as BaseButton
	if donate != null:
		donate.pressed.connect(func() -> void:
			if data != null and data.in_guild:
				donate_requested.emit())

## 0x5b7110: the bar's flag flips, its art follows, the view shows or hides.
func toggle_notice_view() -> void:
	_set_notice_open(not notice_open)

## 0x5a9d90: the view's Confirm.
func close_notice_view() -> void:
	_set_notice_open(false)

func _set_notice_open(on: bool) -> void:
	notice_open = on
	var slot := _at([ID_INFO, ID_NOTICE_SLOT])
	if slot is TextureRect and _builder != null:
		(slot as TextureRect).texture = _builder.load_texture(NOTICE_ON_ART if on else NOTICE_OFF_ART)
	var view := _at([ID_INFO, ID_NOTICE_VIEW])
	if view != null:
		view.visible = on
		if on:
			view.move_to_front()

## The body on the view's text (0x5aad40). The control is a CNIFEdit drawn
## read-only (0x5a9d00: style 0xc2); the body can span lines, so the text
## sits in a wrapping label over it (OURS: Godot's LineEdit is one line).
func _set_notice_body(body: String) -> void:
	var host := _at([ID_INFO, ID_NOTICE_VIEW, NOTICE_VIEW_TEXT])
	if host == null:
		return
	if host is LineEdit:
		(host as LineEdit).text = ""
	var label := host.get_node_or_null("NoticeBody") as Label
	if label == null:
		label = Label.new()
		label.name = "NoticeBody"
		label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		label.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		label.vertical_alignment = VERTICAL_ALIGNMENT_TOP
		label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		label.clip_text = true
		if _builder != null and _builder.font_at(0) != null:
			label.add_theme_font_override("font", _builder.font_at(0))
		label.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
		host.add_child(label)
	label.text = body.left(NOTICE_BODY_MAX)

func notice_body_shown() -> String:
	var label := _at([ID_INFO, ID_NOTICE_VIEW, NOTICE_VIEW_TEXT]).get_node_or_null("NoticeBody") as Label \
		if _at([ID_INFO, ID_NOTICE_VIEW, NOTICE_VIEW_TEXT]) != null else null
	return label.text if label != null else ""

## The pane's rows (CNIFGuildGrantPowSlot), top to bottom.
func grant_rows() -> Array[Control]:
	var out: Array[Control] = []
	var pane := _at([ID_INFO, ID_GRANT_PANE])
	if pane == null:
		return out
	for c in pane.get_children():
		if c is Control and str(c.get_meta(TwoDtBuilder.META_CLASS, "")) == "CNIFGuildGrantPowSlot":
			out.append(c)
	out.sort_custom(func(a: Control, b: Control) -> bool: return a.position.y < b.position.y)
	return out

func permission_pane_open() -> bool:
	var pane := _at([ID_INFO, ID_GRANT_PANE])
	return pane != null and pane.visible

## Index 1 of 0x5b63e0 (button 38), in a guild only.
func open_permission_pane() -> void:
	if data == null or not data.in_guild:
		return
	var pane := _at([ID_INFO, ID_GRANT_PANE])
	if pane == null:
		return
	pane.visible = true
	_grant_ids.clear()
	_grant_perm.clear()
	var list: Array = []
	for m in data.members:
		if m.member_class != GuildData.CLASS_MASTER:
			list.append(m)
	list.sort_custom(func(a: GuildData.Member, b: GuildData.Member) -> bool: return a.member_name < b.member_name)
	for m in list:
		_grant_ids.append(m.character_id)
		_grant_perm[m.character_id] = m.permission
	_grant_editable = is_master()
	if _grant_scroll != null:
		_grant_scroll.set_max_line(_grant_ids.size() - grant_rows().size())
		_grant_scroll.scroll_to(0)
	fill_grant()
	_union_chat_tooltip()
	for id in COMMAND_BUTTONS:
		var b := _at([ID_INFO, id])
		if b != null:
			b.visible = false

## 0x5ad250: the pane hidden, the command buttons back (0x5b5480(1)).
func close_permission_pane() -> void:
	var pane := _at([ID_INFO, ID_GRANT_PANE])
	if pane != null:
		pane.visible = false
	_command_buttons()

## Confirm: the changed rows, then closed.
func press_permission_confirm() -> void:
	var changes := permission_changes()
	if _grant_editable and not changes.is_empty():
		permissions_submitted.emit(changes)
	close_permission_pane()

## The rows whose bits differ from the record's (SendGuildMsg_104's test
## against the member's +0x2c), in the pane's order.
func permission_changes() -> Array:
	var out: Array = []
	if data == null:
		return out
	for id in _grant_ids:
		var m := data.member(int(id))
		if m != null and int(_grant_perm.get(id, m.permission)) != m.permission:
			out.append([int(id), int(_grant_perm[id])])
	return out

## The pane's rows from its scroll line (0x5ac8d0 -> 0x5ac150).
func fill_grant() -> void:
	var rows := grant_rows()
	var first := _grant_scroll.line if _grant_scroll != null else 0
	for i in rows.size():
		var row := rows[i]
		var k := first + i
		var m: GuildData.Member = data.member(int(_grant_ids[k])) if data != null and k < _grant_ids.size() else null
		row.set_meta("grant_member", m.character_id if m != null else 0)
		var name_node := TwoDtBuilder.child(row, GRANT_ROW_NAME)
		var race := TwoDtBuilder.child(row, GRANT_ROW_RACE)
		if m == null:
			if race != null:
				race.visible = false
			if name_node != null:
				_twodt.set_text(name_node, "")
			for id in GRANT_CHECKS:
				var c := TwoDtBuilder.child(row, int(id))
				if c != null:
					c.visible = false
			continue
		if race != null:
			race.visible = true
			_set_art(race, _race_art(m.ref_obj_id))
		if name_node != null:
			_twodt.set_text(name_node, m.member_name)
		var bits := int(_grant_perm.get(m.character_id, m.permission))
		for j in GRANT_CHECKS.size():
			var box := TwoDtBuilder.child(row, int(GRANT_CHECKS[j])) as BaseButton
			if box == null:
				continue
			box.visible = true
			box.disabled = not _grant_editable
			box.set_pressed_no_signal(bits & int(GRANT_BITS[j]) != 0)
			var mark := box.get_node_or_null(TwoDtBuilder.MARK_NODE) as Control
			if mark != null:
				mark.visible = box.button_pressed

func _on_grant_check(on: bool, row: Control, index: int) -> void:
	var id := int(row.get_meta("grant_member", 0))
	if id == 0 or not _grant_editable:
		return
	var bits := int(_grant_perm.get(id, 0))
	var bit := int(GRANT_BITS[index])
	_grant_perm[id] = (bits | bit) if on else (bits & ~bit)

## The pane's bit for a member as edited (tests and QA).
func granted(id: int) -> int:
	return int(_grant_perm.get(id, 0))

## Ticks one check as a press would (QA and tests).
func set_grant(id: int, index: int, on: bool) -> void:
	for row in grant_rows():
		if int(row.get_meta("grant_member", 0)) == id:
			var box := TwoDtBuilder.child(row, int(GRANT_CHECKS[index])) as BaseButton
			if box != null and not box.disabled:
				box.button_pressed = on
			return

## Each %d of `fmt` in turn from `values` (the client's _swprintf_s).
static func format_d(fmt: String, values: Array) -> String:
	var out := fmt
	for v in values:
		var i := out.find("%d")
		if i < 0:
			break
		out = out.substr(0, i) + str(v) + out.substr(i + 2)
	return out

## 0x5ab0f0: the union header's tooltip (the members holding 0x04, + 1).
func _union_chat_tooltip() -> void:
	var header := _at([ID_INFO, ID_GRANT_PANE, GRANT_UNION_HEADER])
	if header == null or data == null or _builder == null:
		return
	var n := 0
	for m in data.members:
		if m.permission & GuildData.PERM_UNION_CHAT != 0:
			n += 1
	# _swprintf_s(fmt, n + 1, 12): each %d in turn, extra values unused (the
	# archive's text may carry one, "%d / 7", MEASURED in the box's Media.pk2).
	header.tooltip_text = format_d(_builder.resolve_text("UIIT_MSG_GUILD_UNION_CHAT_TOOLTIP"), [n + 1, UNION_CHAT_MAX])
	if header.mouse_filter == Control.MOUSE_FILTER_IGNORE:
		header.mouse_filter = Control.MOUSE_FILTER_PASS

## CNIFMainFrame's chrome (0x479a50): caption (10, 12, W-21, 12), drag area
## (10, 0, W-21, 34), close button (W-26, 10, 16, 16) on com_windowclose.ddj.
## The same numbers as CIFMainFrame's (HudWindow.MAINFRAME_*).
func _place_title_bar(bar: Control) -> void:
	var rect := Rect2(Vector2(MAINFRAME_CAPTION_X, MAINFRAME_CAPTION_Y),
		Vector2(size.x - MAINFRAME_STRIP_WIDTH_LESS, MAINFRAME_CAPTION_HEIGHT))
	bar.set_meta(UiBuilder.AUTHORED_RECT_META, rect)
	bar.position = rect.position
	bar.size = rect.size

func _close_position() -> Vector2:
	return Vector2(size.x - MAINFRAME_CLOSE_INSET, MAINFRAME_CLOSE_Y)

func in_drag_strip(local: Vector2) -> bool:
	return Rect2(MAINFRAME_CAPTION_X, 0.0, size.x - MAINFRAME_STRIP_WIDTH_LESS,
		MAINFRAME_DRAG_HEIGHT).has_point(local)
