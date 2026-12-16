extends RefCounted
class_name MsgBoxOrder

## Round 939: a message box is drawn above the chat window and the system
## message list, and takes the clicks where it covers them. Round 942: every
## message box is above every window, and the keep-on-top pass runs as the
## original's does.
##
## READ (c: sro_client.exe):
## - Every window keeps its children in a list (CGWndBase +0x78 / +0x7c). A
##   message goes to them from the list's end back: CGWndBase::vslot_017
##   (c:0xb91440) walks the list from its last child to its first, and the
##   first child that takes the message ends the walk. So the last child is
##   the top one, and a window made later (gwnd Create c:0xba20b0 appends it to
##   its parent's list through the parent's slot 0x1c) starts above the ones
##   made before it.
## - BringToTop is CGWnd's slot 20 (+0x50, c:0xb90c00): it marks the window
##   (+0x28 = 1) with a number one above its siblings' highest pending one
##   (+0x29, c:0xb90b70); the update (CGWndBase::vslot_012, c:0xb92070) then
##   moves the marked children to the list's end in that order (+0x28 = 2
##   sends one to the front instead, c:0xb90c30).
## - CGInterface's keep-on-top pass (c:0x79a620) calls BringToTop (+0x50) on,
##   in this order: GDR_SYSTEM (0x62) always; GDR_GAMEGUIDE (0x20) only when
##   0x62 is shown and 0x20 exists and is shown (the two c:0xb8f530 tests);
##   GDR_HELPBUBBLEWND (0x61), GDR_NOTICE (0x14), GDR_WARNING_WND (0x23) and
##   GDR_UPDATE_QUEST_INFO (0x2a) always; then it copies the interface's child
##   list (c:0xb91e50) and raises each child that is a CIFMessageBox
##   (`push 0xee95a0; call 0xb94b90` at c:0x79a773, BringToTop at c:0x79a788),
##   in the list's order. So every message box ends above every window, and
##   those six above every other window.
##   It runs when a message box opens (CMessageBoxManager, c:0x6ec7be), when a
##   window opens (c:0x79a7e0: if the window is shown, BringToTop on it, then
##   the pass at c:0x79a807) and when a drag strip is pressed
##   (CIFDragableArea::vslot_030 c:0x6a1980: BringToTop on the strip's window
##   and on the strip, the capture, then the pass at c:0x6a19e7); 32 callers.
## - The chat (GDR_CHAT_BOARD, CIFChatViewer, ginterface ID 1) and the system
##   message list (GDR_SYSTEM_MESSAGE_VIEW, CIFSystemMessage, ID 0x44) are not
##   in that pass, and a press on them raises nothing: their slot 30 (+0x78,
##   the left press) is CGWnd's empty c:0x46fd60 (vtables c:0xdbba44 and
##   c:0xdbdacc), as every CIFWnd's is, and CIFChatViewer's own BringToTop
##   calls (Create, c:0x7abca0 and c:0x7abff7..0x7ac046) raise its tabs and
##   lamps inside it, not the window.
##
## Here (the boxes stay in the nodes that make them: callers find them there
## by name and by reference):
## - A box is lifted out of its host's drawing and picking order, not out of
##   its host: `raise` sets it `top_level` (its place on the screen kept).
##   Godot draws a top-level control after every non-top-level one of its
##   canvas layer and offers it the mouse first (the viewport's root controls,
##   which top-level ones join, go before the controls under them), and it
##   still hides with its host and with the UI (MEASURED, round 942's probe:
##   a top-level box under a hidden host is not visible in the tree and is not
##   picked). A box's own children are picked through it as before.
##   z_index would not do: it orders drawing only, never picking (MEASURED:
##   the same probe, a z_index 10 box under a later window, the window picked).
## - Then the pass (`run_pass`): the windows `keep_on_top` names (World3D's
##   notice, warning and quest-info banners and Help window, HudPanels' System
##   window) are moved to their parents' ends in the READ order, the System
##   window with HudPanels when it is shown; then the nodes `keep_over_boxes`
##   names (the loading screen, OURS: it covers the interface as before).
##   `watch` runs it (deferred, once a frame at most) whenever the children of
##   the UI root or of HudPanels change order: every opener here ends in a
##   move_to_front (the window, HudPanels or HudCos), so this is the opener's
##   pass; a box's opening and its strip press run it through `raise`.
## - The chat and the system list join UNDER_BOXES (World3D, as it adds
##   them); `raise` also moves each UNDER_BOXES node that sits above the box's
##   branch of their shared parent down to just below it (round 939; they only
##   ever move down).
## Among boxes, the later in the tree is on top: Godot sorts its root controls
## by tree order, so a box raised in one host is not put over a box of a host
## later in the tree (OPEN: the original raises the boxes in its own list's
## order).

const UNDER_BOXES := "msgbox_under"
## Every box `raise_on_open` wired (round 942).
const BOXES := "msgbox_box"
## The pass's named windows, with their ginterface id in KEEP_ID.
const KEEP_ON_TOP := "msgbox_keep_on_top"
const KEEP_ID := "msgbox_keep_id"
## The node whose child a keep-on-top window's branch is (KEEP_ON_TOP raises
## the branch too while the window is shown).
const KEEP_BRANCH_ROOT := "msgbox_keep_branch_root"
## Kept over every box (OURS: the loading screen).
const OVER_BOXES := "msgbox_over"

const GDR_SYSTEM := 0x62
const GDR_GAMEGUIDE := 0x20
const GDR_HELPBUBBLEWND := 0x61
const GDR_NOTICE := 0x14
const GDR_WARNING_WND := 0x23
const GDR_UPDATE_QUEST_INFO := 0x2a
## c:0x79a620's order.
const PASS_ORDER: Array[int] = [GDR_SYSTEM, GDR_GAMEGUIDE, GDR_HELPBUBBLEWND, GDR_NOTICE,
	GDR_WARNING_WND, GDR_UPDATE_QUEST_INFO]

static var _pass_pending := false
## Passes that moved something (tests, the QA log).
static var passes_moved := 0

## BringToTop for `box`, then the pass (see above). Returns the UNDER_BOXES
## nodes moved down (tests, the QA log).
static func raise(box: Control) -> Array:
	var moved: Array = []
	if box == null or not box.is_inside_tree():
		return moved
	lift(box)
	var parent := box.get_parent()
	if parent != null and box.get_index() != parent.get_child_count() - 1:
		parent.move_child(box, parent.get_child_count() - 1)
	for n in box.get_tree().get_nodes_in_group(UNDER_BOXES):
		var under := n as Control
		if under == null or under == box or under.is_ancestor_of(box):
			continue
		var shared := under.get_parent()
		var branch := _child_of(shared, box)
		if branch == null or branch == under:
			continue
		if under.get_index() > branch.get_index():
			shared.move_child(under, branch.get_index())
			moved.append(under)
	if not moved.is_empty():
		print("MsgBoxOrder: %s raised; %s moved below it" % [box.name, moved.map(func(c) -> String: return String((c as Node).name))])
	run_pass(box.get_tree())
	return moved

## Puts `box` over every window (top_level, its screen place kept; see
## above). The keyboard focus inside it is kept.
static func lift(box: Control) -> void:
	if box == null or box.top_level:
		return
	var vp := box.get_viewport() if box.is_inside_tree() else null
	var focus := vp.gui_get_focus_owner() if vp != null else null
	var at := box.global_position
	box.top_level = true
	box.global_position = at
	if focus != null and is_instance_valid(focus) and box.is_ancestor_of(focus) and focus.is_inside_tree() \
			and vp.gui_get_focus_owner() != focus:
		focus.grab_focus()

## The child of `parent` that holds `n` (or is it), or null.
static func _child_of(parent: Node, n: Node) -> Node:
	if parent == null:
		return null
	var at := n
	while at != null and at.get_parent() != parent:
		at = at.get_parent()
	return at

## Wires `box` to be raised when it opens: on entering the tree and each time
## it is shown again (deferred: the parent may still be adding it).
static func raise_on_open(box: Control) -> void:
	if box == null or box.has_meta("msgbox_order_wired"):
		return
	box.set_meta("msgbox_order_wired", true)
	box.add_to_group(BOXES)
	box.tree_entered.connect(func() -> void: MsgBoxOrder._raise_later(box))
	box.visibility_changed.connect(func() -> void:
		if box.visible:
			MsgBoxOrder._raise_later(box))
	if box.is_inside_tree():
		_raise_later(box)

static func _raise_later(box: Control) -> void:
	(func() -> void:
		if is_instance_valid(box) and box.is_inside_tree() and box.is_visible_in_tree() \
				and not box.is_queued_for_deletion():
			MsgBoxOrder.raise(box)).call_deferred()

## Names `node` one of the pass's windows (`id`, a GDR_* above). With
## `branch_root`, the window's branch under that node is raised with it while
## the window is shown (HudPanels' System window over the COS windows).
static func keep_on_top(node: Control, id: int, branch_root: Node = null) -> void:
	if node == null:
		return
	node.set_meta(KEEP_ID, id)
	if branch_root != null:
		node.set_meta(KEEP_BRANCH_ROOT, branch_root)
	node.add_to_group(KEEP_ON_TOP)
	# Shown (a banner's line, the System window by Escape): the pass again.
	node.visibility_changed.connect(func() -> void:
		if node.visible:
			MsgBoxOrder.request_pass(node))
	request_pass(node)

## Keeps `node` over every box (OURS): top_level, moved to its parent's end
## by each pass.
static func keep_over_boxes(node: Control) -> void:
	if node == null:
		return
	if not node.top_level:
		var at := node.global_position if node.is_inside_tree() else node.position
		node.top_level = true
		if node.is_inside_tree():
			node.global_position = at
	node.add_to_group(OVER_BOXES)
	request_pass(node)

## Runs the pass whenever `node`'s children change order (an opener's
## move_to_front, a window or box added or freed).
static func watch(node: Node) -> void:
	if node == null or node.has_meta("msgbox_order_watched"):
		return
	node.set_meta("msgbox_order_watched", true)
	node.child_order_changed.connect(func() -> void: MsgBoxOrder.request_pass(node))

## The pass at the end of this frame, once however often it is asked.
static func request_pass(node: Node) -> void:
	if _pass_pending or node == null or not node.is_inside_tree():
		return
	_pass_pending = true
	var tree := node.get_tree()
	(func() -> void:
		MsgBoxOrder._pass_pending = false
		if is_instance_valid(tree):
			MsgBoxOrder.run_pass(tree)).call_deferred()

## Shown, for the pass's two tests (a window with is_open, e.g. HelpWindow,
## answers that).
static func _shown(n: Node) -> bool:
	if n == null or not is_instance_valid(n) or not n.is_inside_tree():
		return false
	if n.has_method("is_open"):
		return bool(n.call("is_open"))
	return (n as CanvasItem).is_visible_in_tree() if n is CanvasItem else false

## c:0x79a620 here (see above). Moves only what is out of place, so a second
## pass right after moves nothing. Returns the nodes moved.
static func run_pass(tree: SceneTree) -> Array:
	if tree == null:
		return []
	var steps: Array = []
	var keep := tree.get_nodes_in_group(KEEP_ON_TOP)
	var system_shown := false
	for id in PASS_ORDER:
		for n in keep:
			if not is_instance_valid(n) or int(n.get_meta(KEEP_ID, -1)) != id:
				continue
			var shown := _shown(n)
			if id == GDR_SYSTEM:
				system_shown = system_shown or shown
				# Hidden, it is not moved: its opener raises it as it shows it
				# (HudPanels.open's move_to_front, c:0x79a7e0's BringToTop),
				# and keep_on_top runs the pass when it is shown.
				if not shown:
					continue
			if id == GDR_GAMEGUIDE and not (system_shown and shown):
				continue
			steps.append(n)
			var root: Node = n.get_meta(KEEP_BRANCH_ROOT) if n.has_meta(KEEP_BRANCH_ROOT) else null
			if shown and root != null and is_instance_valid(root):
				var branch := _child_of(root, n)
				if branch != null and branch != n:
					steps.append(branch)
	for n in tree.get_nodes_in_group(OVER_BOXES):
		steps.append(n)
	# The last occurrence of each node decides its place: per parent, the
	# nodes in the order they end up at its end.
	var tails := {}
	var parents: Array = []
	for n in steps:
		var p: Node = (n as Node).get_parent()
		if p == null:
			continue
		if not tails.has(p):
			tails[p] = []
			parents.append(p)
		(tails[p] as Array).erase(n)
		(tails[p] as Array).append(n)
	var moved: Array = []
	for p in parents:
		var want: Array = tails[p]
		var count: int = (p as Node).get_child_count()
		var in_place := count >= want.size()
		for i in want.size():
			if not in_place:
				break
			in_place = (p as Node).get_child(count - want.size() + i) == want[i]
		if in_place:
			continue
		for n in want:
			(p as Node).move_child(n, count - 1)
			moved.append(n)
	if not moved.is_empty():
		passes_moved += 1
		print("MsgBoxOrder: pass raised %s" % [moved.map(func(c) -> String: return String((c as Node).name))])
	return moved
