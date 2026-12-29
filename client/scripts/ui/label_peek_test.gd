extends SceneTree

## Round 1273: a label's text too long for it is cut, and whole under the
## mouse -- in the languages other than English (LabelPeek).

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _static(text: String, halign: int = 0) -> Label:
	var def := UiLayoutParser.ControlDef.new()
	def.type = "CIFStatic"
	def.name = "T"
	def.halign = halign
	def.rect = Rect2i(10, 10, 60, 14)
	def.text = text
	var l := UiBuilder.new().build_control(def) as Label
	root.add_child(l)
	UiBuilder.apply_authored_rects(l) # what a window's settling pass does
	return l

func _panel(rect: Rect2) -> Control:
	var c := Control.new()
	c.mouse_filter = Control.MOUSE_FILTER_STOP
	root.add_child(c)
	c.position = rect.position
	c.size = rect.size
	return c

func _mouse(at: Vector2) -> void:
	var m := InputEventMouseMotion.new()
	m.position = at
	m.global_position = at
	root.push_input(m, true)
	for i in 3:
		await process_frame

func _initialize() -> void:
	await process_frame
	const LONG := "Meisterschaftslevel insgesamt"
	GameLanguage.set_for_test("en")
	var en := _static(LONG)
	_check(en != null and en.text_overrun_behavior == TextServer.OVERRUN_NO_TRIMMING and en.size.x > 60.0, "English runs over as before")
	GameLanguage.set_for_test("de")
	for halign in 3:
		var l := _static(LONG, halign)
		await process_frame
		UiBuilder.place_label(l, Rect2(10, 10, 60, 14))
		_check(l.text_overrun_behavior == TextServer.OVERRUN_TRIM_ELLIPSIS and l.size.x == 60.0 and l.position.x == 10.0,
			"a long text is cut to its box, align %d (x %s, %s wide)" % [halign, l.position.x, l.size.x])
		_check(l.text == LONG, "the label still holds the whole text")
	var short := _static("Kraft")
	_check(short.text_overrun_behavior == TextServer.OVERRUN_NO_TRIMMING, "a text that fits is left alone")
	short.text = LONG
	await process_frame
	await process_frame
	_check(short.text_overrun_behavior == TextServer.OVERRUN_TRIM_ELLIPSIS and short.size.x == 60.0, "one that grows later is cut")
	var near := _static("Kraftpunkt")
	_check(near.text_overrun_behavior == TextServer.OVERRUN_NO_TRIMMING and LabelPeek.text_width(near) > 60.0 and near.size.x > 60.0,
		"a small overrun is left alone (%s in 60)" % LabelPeek.text_width(near))
	near.queue_free()
	# A static drawn on a picture (the storage's "Total Gold") holds its text in
	# a child, and is cut the same.
	var def := UiLayoutParser.ControlDef.new()
	def.type = "CIFStatic"
	def.name = "Art"
	def.ddj = "interface\\none.ddj"
	def.rect = Rect2i(0, 0, 60, 14)
	def.text = LONG
	var art := UiBuilder.new().build_control(def)
	var art_text := art.get_node_or_null("Text") as Label if art != null else null
	_check(art_text != null and art_text.has_meta(UiBuilder.CUT_META), "a static with a picture is cut too")
	if art != null:
		art.free()
	var number := _static("1234567890 / 1234567890")
	_check(number.text_overrun_behavior == TextServer.OVERRUN_NO_TRIMMING, "a number is never cut")
	var full := LabelPeek.show_full(short)
	_check(full.size.x > LabelPeek.text_width(short) and (full.get_child(0) as Label).text == LONG and full.color == Color.BLACK,
		"the whole text on black (%s wide)" % full.size.x)
	await process_frame
	_check(root.get_node_or_null(LabelPeek.NODE_NAME) != null, "the mouse is watched once a label is cut")
	full.queue_free()
	# The mouse itself: over a cut label in a window, off it, and over a
	# window that covers it.
	for n in [en, short, number]:
		n.queue_free()
	root.size = Vector2i(800, 600)
	root.notification(Node.NOTIFICATION_VP_MOUSE_ENTER)
	var window := _panel(Rect2(200, 200, 200, 100))
	var cut := _static(LONG)
	cut.reparent(window, false)
	await _mouse(Vector2(220, 216))
	_check(cut.get_node_or_null(LabelPeek.PEEK_NAME) != null, "the mouse over it shows the whole text")
	await _mouse(Vector2(350, 280))
	_check(cut.get_node_or_null(LabelPeek.PEEK_NAME) == null, "off it, the cut text is back")
	_panel(Rect2(150, 150, 200, 200))
	await _mouse(Vector2(220, 216))
	_check(cut.get_node_or_null(LabelPeek.PEEK_NAME) == null, "a window above it keeps it covered")
	# The client's cut, with every letter 1 wide.
	var ones := func(s: String) -> float: return float(s.length())
	_check(LabelPeek.shortened("Faehigkeit", 10.0, ones) == "Faehigkeit" and LabelPeek.shortened("Faehigkeitspunkt", 10.0, ones) == "Faehigk..."
		and LabelPeek.shortened("Erholung", 7.0, ones) == "Erho..." and LabelPeek.shortened("Erholung", 4.0, ones) == "Er..",
		"the letters that fit, less three, and three dots; four or fewer, less two, and two")
	_check((cut.get_node(LabelPeek.CUT_NAME) as Label).text.ends_with("...") and cut.visible_characters == 0 and cut.text == LONG,
		"the cut text shows, the label keeps the whole one")
	cut.text = "Kraft"
	await process_frame
	await process_frame
	_check((cut.get_node(LabelPeek.CUT_NAME) as Label).text == "Kraft", "a shorter text later shows whole")
	cut.text = LONG
	var right := LabelPeek.show_full(cut)
	_check(right.position.x == -LabelPeek.BOX_SIDE, "the whole text opens from the label's left")
	cut.set_meta(LabelPeek.LEFT_META, true)
	var left := LabelPeek.show_full(cut)
	_check(is_equal_approx(left.position.x + left.size.x, cut.size.x + LabelPeek.BOX_SIDE), "with Style 0x80, to the label's right edge")
	cut.remove_meta(LabelPeek.LEFT_META)
	window.position.x = 700
	var edge := LabelPeek.show_full(cut)
	_check(edge.position.x < -LabelPeek.BOX_SIDE, "and so where it would leave the screen")
	cut.autowrap_mode = TextServer.AUTOWRAP_WORD
	await process_frame
	await process_frame
	_check(cut.visible_characters == -1 and not (cut.get_node(LabelPeek.CUT_NAME) as Label).visible, "a label given several lines shows itself again")
	GameLanguage.set_for_test("en")
	print("label_peek_test: %d failures" % _failures if _failures > 0 else "label_peek_test: PASS")
	quit(1 if _failures > 0 else 0)
