extends RefCounted
class_name MsgBoxOrder

## Round 939: a message box is drawn above the chat window and the system
## message list, and takes the clicks where it covers them.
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
## - CGInterface's keep-on-top pass (c:0x79a620) raises GDR_SYSTEM (0x62),
##   GDR_GAMEGUIDE (0x20, when both are shown), GDR_HELPBUBBLEWND (0x61),
##   GDR_NOTICE (0x14), GDR_WARNING_WND (0x23) and GDR_UPDATE_QUEST_INFO
##   (0x2a), then every child of the interface that is a CIFMessageBox
##   (`push 0xee95a0; call 0xb94b90` at c:0x79a773, BringToTop at c:0x79a788).
##   It runs when a message box opens (CMessageBoxManager, c:0x6ec7be), when a
##   window opens (c:0x79a7e0: BringToTop on the window, then the pass at
##   c:0x79a807) and when a drag strip is pressed (CIFDragableArea::vslot_030
##   c:0x6a1980: BringToTop on the strip's window and on the strip, the
##   capture, then the pass at c:0x6a19e7).
## - The chat (GDR_CHAT_BOARD, CIFChatViewer, ginterface ID 1) and the system
##   message list (GDR_SYSTEM_MESSAGE_VIEW, CIFSystemMessage, ID 0x44) are not
##   in that pass, and a press on them raises nothing: their slot 30 (+0x78,
##   the left press) is CGWnd's empty c:0x46fd60 (vtables c:0xdbba44 and
##   c:0xdbdacc), as every CIFWnd's is, and CIFChatViewer's own BringToTop
##   calls (Create, c:0x7abca0 and c:0x7abff7..0x7ac046) raise its tabs and
##   lamps inside it, not the window.
## So a message box ends above the chat and the system list from the moment it
## opens, stays there when it is dragged over them (each press on its strip
## runs the pass again), and the chat and the list keep their clicks wherever
## no box or window covers them.
##
## Here: the chat and the system list join UNDER_BOXES (World3D, as it adds
## them). When a box opens and when its strip is pressed, `raise` moves the
## box to its parent's end (BringToTop) and moves each UNDER_BOXES node that
## sits above the box's branch of their shared parent down to just below it.
## Godot hit-tests and draws a parent's children in tree order (the last on
## top), so the box then draws over them and is picked first. They only ever
## move down, under the node that holds the box: they are drawn above nothing
## they were not above before. The boxes HudPanels holds were already above
## them (HudPanels.stack_over); the ones other nodes hold (HudCos's naming and
## terminate boxes, round 937's OPEN) were not.

const UNDER_BOXES := "msgbox_under"

## BringToTop for `box`, and UNDER_BOXES moved below it (see above). Returns
## the nodes moved down (tests, the QA log).
static func raise(box: Control) -> Array:
	var moved: Array = []
	if box == null or not box.is_inside_tree():
		return moved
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
	return moved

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
