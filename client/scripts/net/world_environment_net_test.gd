extends SceneTree

var failed := false

func check(value: bool, label: String) -> void:
	if not value:
		failed = true
		print("FAIL ", label)

func _initialize() -> void:
	call_deferred("run")

func run() -> void:
	var state := WorldEnvironmentNet.new()
	var item := ItemTableReader.Item.new()
	item.id = 7
	item.max_stack = 42
	state.receive_stacks(PackedByteArray([0, 0, 2, 0, 7, 0, 0, 0, 136, 19]))
	check(item.max_stack == 42, "incomplete snapshot stays private")
	state.receive_stacks(PackedByteArray([1, 0, 2, 0, 9, 0, 0, 0, 10, 0]))
	check(item.max_stack == 5000, "server limit replaces archive on cached item")
	state.receive_stacks(PackedByteArray([0, 0, 1, 0, 7, 0, 0, 0, 0, 0]))
	check(item.max_stack == 5000, "invalid replacement ignored")
	state.receive_stacks(PackedByteArray([0, 0, 1, 0]))
	check(item.max_stack == 1, "new snapshot clears old limits")
	state.reset()
	check(item.max_stack == 42, "disconnected player forgets server policy")
	state.receive_weather(PackedByteArray([2, 127]))
	state.receive_weather(PackedByteArray([4, 8]))
	state.receive_weather(PackedByteArray([3]))
	check(state.weather == PackedByteArray([2, 127]), "weather accepts only a known type and one amount")
	state.receive_presentation(PackedByteArray([13, 2, 1, 12, 4, 6]))
	check(state.sets == ["christmas", "summer", "obt"], "independent flags")
	for bad in [[0], [32, 1, 2, 3, 4, 5], [0, 2, 2, 3, 4, 5], [0, 0, 1, 2, 3, 4], [0, 1, 2, 3, 4, 13]]:
		state.receive_presentation(PackedByteArray(bad))
		check(state.slots == PackedByteArray([2, 1, 12, 4, 6]) and state.sets.size() == 3, "atomic invalid update")
	state.receive_presentation(PackedByteArray([16, 2, 1, 12, 4, 6]))
	check(state.sets == ["newyear"], "Lunar New Year is independent of summer")
	state.receive_presentation(PackedByteArray([31, 2, 1, 12, 4, 6]))
	check(state.sets == WorldEnvironmentNet.SEASONS, "all five event flags")
	var host := Control.new()
	root.add_child(host)
	host.position = Vector2(11, 26)
	var grid := MinimapButtons.for_host(host)
	grid.configure(state.slots)
	var icons := []
	for action in MinimapButtons.ACTIONS:
		var icon := Control.new()
		host.add_child(icon)
		grid.register(action, icon)
		icons.append(icon)
	check(icons[0].global_position.x > icons[1].global_position.x and icons[2].global_position.y == 268, "cached swap; the twelfth is the last of five, no empty row")
	state.presentation_changed.connect(func(_sets, ids): grid.configure(ids))
	state.receive_presentation(PackedByteArray([0, 1, 2, 3, 4, 5]))
	check(state.sets.is_empty() and state.slots.size() == 5, "explicit off")
	check(grid.shown().find(icons[4]) == 4, "five shown")
	icons[2].hide()
	check(grid.shown().size() == 4 and icons[3].global_position.x < icons[1].global_position.x and icons[3].global_position.y == 224, "one hides: the next closes up at once")
	var late := Control.new()
	grid.register_extra(late)
	host.add_child(late)
	check(grid.shown().back() == late and late.global_position.y == 268, "a late one goes after them")
	icons[2].show()
	check(icons[2].global_position == icons[1].global_position + Vector2(-43, 44) and late.global_position.y == 268 and late.global_position.x == icons[1].global_position.x, "shown again: the rest make room")
	icons[2].hide()
	host.remove_child(late)
	late.free()
	for scale in [1.0, 1.25, 1.5]:
		root.content_scale_factor = scale
		for screen in [Vector2i(1280, 720), Vector2i(1920, 1080)]:
			root.size = screen
			await process_frame
			await process_frame
			var south := host.get_viewport_rect().size.x - 129 + 64.5
			for i in 4:
				var box: Rect2 = icons[[0, 1, 3, 4][i]].get_global_rect()
				check(box.position.y == 180 + 44 * (i >> 1), "row %s" % i)
				check(box.position.x == south + (1.5 if i % 2 else -41.5), "south at %s x%s, action %s" % [screen, scale, i])
	state.reset()
	check(state.slots.is_empty() and state.weather.is_empty(), "no state across connections")
	host.free()
	print("Environment and minimap alignment ", "FAILED" if failed else "OK")
	quit(1 if failed else 0)
