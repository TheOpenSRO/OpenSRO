extends PartyMatchBox
class_name FortressBusinessWindow

## Round 1055: CIFFortressBusiness, the fortress manager's "Jobs for Fortress
## War" (ginterface id 302: 359 x 340 on mframe_wnd_;
## resinfo\iffortressbusiness.txt). READ (dates c:0x754d30, refresh c:0x7551f0):
## the last war and the next (520, 521), and whether a guild signed up to attack
## (510, with gil_application_on/off.ddj at 513).
## The layout also holds a taller window's frame and a second caption on the
## same places; they are left out.

const LAYOUT := "resinfo\\iffortressbusiness.txt"
const SIZE := Vector2(359, 340)
const P := "GDR_FORTRESS_BUSINESS_"
const LIGHT := "interface\\guild\\gil_application_%s.ddj"
static var DAYS := ["SUN", "MON", "TUS", "WED", "THU", "FRI", "SAT"]

func build_business(builder: UiBuilder, title: String) -> bool:
	name = "FortressBusiness"
	frame_ddj = "interface\\frame\\mframe_wnd_"
	if not build_shell(builder, SIZE, "", title, LAYOUT):
		return false
	# The dates are read, not typed: labels where the layout has its edits.
	for part_name in ["PREWAR_EDIT", "NEXTWAR_EDIT"]:
		var edit := root.get_node_or_null(P + part_name) as Control
		if edit == null:
			continue
		var l := Label.new()
		l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		l.mouse_filter = Control.MOUSE_FILTER_IGNORE
		l.add_theme_font_override("font", builder.font_at(0))
		l.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
		var r := Rect2(edit.position, edit.size)
		root.remove_child(edit)
		edit.free()
		l.name = P + part_name
		root.add_child(l)
		# The font's line is taller than the edit: centred on it, not hung from its top.
		l.size = Vector2(r.size.x, maxf(r.size.y, l.get_combined_minimum_size().y))
		l.position = Vector2(r.position.x, r.position.y + floorf((r.size.y - l.size.y) / 2.0))
	var caption_kept := false
	for c in root.get_children():
		var n := c as Control
		if n == null:
			continue
		var drop := n.position.y + n.size.y > SIZE.y
		if n.position.is_equal_approx(Vector2(31, 227)):
			drop = drop or caption_kept
			caption_kept = true
			_builder.set_static_text(n, text("UIIT_STT_FORT_MANAGER_WAR_APPLYGUILD", "Guild applied for Fortress War"))
		if drop:
			root.remove_child(n)
			n.free()
	return true

## Each war as [month, day, weekday from Sunday's 0, hour, minute].
func show_state(last: Array, next: Array, attacked: bool) -> void:
	_say("PREWAR_EDIT", war_text(last))
	_say("NEXTWAR_EDIT", war_text(next))
	_say("APPLY_GUILD_EXIST_OR_NOT", text("UIIT_STT_FORT_MANAGER_WAR_APPLYGUILD_NONEXIST", "There is a guild applied for Fortress War") if attacked
		else text("UIIT_STT_FORT_MANAGER_WAR_APPLYGUILD_EXIST", "None of guild applied for Fortress War"))
	var spot := root.get_node_or_null(P + "APPLY_ON_OFF") as Control
	if spot == null:
		return
	var light := spot.get_node_or_null("Light") as TextureRect
	if light == null:
		light = TextureRect.new()
		light.name = "Light"
		light.mouse_filter = Control.MOUSE_FILTER_IGNORE
		spot.add_child(light)
	light.texture = _builder.load_texture(LIGHT % ("on" if attacked else "off"))

func war_text(war: Array) -> String:
	var day: String = DAYS[clampi(int(war[2]), 0, 6)]
	return text("UIIT_STT_SCHEDULE_WEEKDAY", "%02d-%02d %s %02d:%02d") % [war[0], war[1],
		text("UIIT_STT_FORT_MANAGER_WAR_SCHEDULE_" + day, day), war[3], war[4]]

func shown(part_name: String) -> String:
	var n := root.get_node_or_null(P + part_name)
	var l := n.get_node_or_null("Text") as Label if n != null and not n is Label else n as Label
	return l.text if l != null else ""

func _say(part_name: String, value: String) -> void:
	var n := root.get_node_or_null(P + part_name) as Control
	if n != null:
		_builder.set_static_text(n, value)
