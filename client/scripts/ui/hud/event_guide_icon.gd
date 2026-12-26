extends QuestInfoGuide
class_name EventGuideIcon

## Round 1157: the guide's alarm, CIFEventGuide (READ c:0x765200): two frames
## at 500 ms in the alarm column. It comes with snd_quest when it was not up
## (c:0x7650a0), stands for the last page due, and its click opens that page
## and takes it away (c:0x765050).

const GUIDE_FRAMES := ["icon\\etc\\eventguide_1.ddj", "icon\\etc\\eventguide_2.ddj"]

## Round 1164: the guardian's icon, CIFEventGuideSecond (READ c:0x765450), the
## same two frames at 500 ms with its own pictures.
const GUARDIAN_FRAMES := ["icon\\etc\\wintereventguide_1.ddj", "icon\\etc\\wintereventguide_2.ddj"]
const GUARDIAN_BELOW := 40

var page := 0

## Whether the guardian's icon is up: below level 40 and in no academy
## (READ c:0x765330).
static func guardian_due(level: int, in_academy: bool) -> bool:
	return level > 0 and level < GUARDIAN_BELOW and not in_academy

func _init(builder: UiBuilder = null, pictures: Array = GUIDE_FRAMES) -> void:
	super(null)
	name = "EventGuideIcon"
	if builder != null:
		_frames.clear()
		for p in pictures:
			_frames.append(builder.load_texture(p))
		texture = _frames[0]

## The icon for `of`; whether it was not up before.
func show_page(of: int) -> bool:
	var new_up := not visible
	page = of
	visible = true
	return new_up
