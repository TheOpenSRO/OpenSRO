extends QuestInfoGuide
class_name OpenMarketGuide

## Round 1046: the consignment market's icon in the alarm column (guide 198;
## docs/protocol/open_market.md §6), `icon\etc\sell_icon_1.ddj`. READ: it is
## there while a market ticket runs (0x3530 to 0x3532), a click opens the
## notice window, and it flips with `sell_icon_2.ddj` every 500 ms from a sale
## or an expiry until that window is closed.

const MARKET_FRAMES := ["icon\\etc\\sell_icon_1.ddj", "icon\\etc\\sell_icon_2.ddj"]

var blinking := false

func _init(builder: UiBuilder = null) -> void:
	super(null)
	name = "OpenMarketGuide"
	if builder != null:
		_frames.clear()
		for p in MARKET_FRAMES:
			_frames.append(builder.load_texture(p))
		texture = _frames[0]

func set_blinking(on: bool) -> void:
	blinking = on
	if not on:
		frame = 0
		if not _frames.is_empty():
			texture = _frames[0]

func advance_seconds(seconds: float) -> void:
	if blinking:
		super(seconds)
