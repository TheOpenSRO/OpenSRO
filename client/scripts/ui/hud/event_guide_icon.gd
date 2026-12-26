extends QuestInfoGuide
class_name EventGuideIcon

## Round 1157: the guide's alarm, CIFEventGuide (READ c:0x765200): two frames
## at 500 ms in the alarm column. It comes with snd_quest when it was not up
## (c:0x7650a0), stands for the last page due, and its click opens that page
## and takes it away (c:0x765050).

const GUIDE_FRAMES := ["icon\\etc\\eventguide_1.ddj", "icon\\etc\\eventguide_2.ddj"]

var page := 0

func _init(builder: UiBuilder = null) -> void:
	super(null)
	name = "EventGuideIcon"
	if builder != null:
		_frames.clear()
		for p in GUIDE_FRAMES:
			_frames.append(builder.load_texture(p))
		texture = _frames[0]

## The icon for `of`; whether it was not up before.
func show_page(of: int) -> bool:
	var new_up := not visible
	page = of
	visible = true
	return new_up
