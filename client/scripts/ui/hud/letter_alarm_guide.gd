extends QuestInfoGuide
class_name LetterAlarmGuide

## Round 895: the letter alarm, CIFLetterAlarmGuide (ginterface
## `LetterAlarmGuide`, id 55: 40 x 40, `icon\etc\letteralarm_1.ddj`, no text).
## READ from sro_client.exe:
##
## - **Look:** `letteralarm_1.ddj` / `letteralarm_2.ddj`, two frames at
##   500 ms (vslot_010 c:0x711a40); no tooltip is set.
## - **Place:** the alarm column of CAlramGuideMgrWnd, as QuestInfoGuide
##   (anchor (screen width - 6, 180), 42 px a slot, c:0x65c430), in the order
##   the icons were added.
## - **When:** a letter arriving (0x3B07 kind 8, c:0x886697) while the
##   community view's letter pane is not both up; never for the unread notice
##   at world entry (kind 9 is a banner only, c:0x886702).
## - **Gone:** a click (vslot_029 c:0x711930: the community view opened on
##   its Letter tab, the icon removed) or the letter pane shown (c:0x5bf6d0).

const LETTER_FRAMES := ["icon\\etc\\letteralarm_1.ddj", "icon\\etc\\letteralarm_2.ddj"]

func _init(builder: UiBuilder = null) -> void:
	super(null)
	name = "LetterAlarmGuide"
	if builder != null:
		_frames.clear()
		for p in LETTER_FRAMES:
			_frames.append(builder.load_texture(p))
		if not _frames.is_empty():
			texture = _frames[0]
