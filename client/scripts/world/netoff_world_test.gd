extends SceneTree

## Round 1090: a server close in the world shows the NETOFF box and quits on
## Confirm (READ, CPSMission::vslot_040 0x84ae90); only a Restart under way
## (or the QA reconnect through the front-end) returns to the login screen.
## The box sits on its own CanvasLayer so hiding the HUD does not hide it
## (round 1090 review).
##
## Run headless: godot --headless --path client --script res://scripts/world/netoff_world_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var src := FileAccess.get_file_as_string("res://scripts/World3D.gd")
	_check(src.contains("_show_disconnect_box()"),
		"the world's disconnect shows the NETOFF box")
	_check(src.contains("if _return_to_login:"),
		"a close returns to the login screen only when a logout or restart is under way")
	_check(src.contains("\t\t_return_to_login = true\n\t\tNetClient.disconnect_from_server()"),
		"Restart marks the return to login before dropping the socket")

	# The box is built on its own layer, independent of the HUD's visibility.
	var world_script := load("res://scripts/World3D.gd") as GDScript
	_check(world_script != null and world_script.has_method("show_netoff_on_layer"),
		"World3D.show_netoff_on_layer exists")
	var host := Node.new()
	root.add_child(host)
	var hud := Control.new()
	hud.name = "Hud"
	hud.visible = false
	host.add_child(hud)
	await process_frame
	var box: NetOffBox = world_script.show_netoff_on_layer(host, null, null)
	_check(box != null and box.is_visible_in_tree(), "with the HUD hidden the box is still visible")
	_check(box.get_parent() is CanvasLayer and (box.get_parent() as CanvasLayer).name == "NetOffLayer",
		"the box sits on its own CanvasLayer, not under the HUD")
	_check(box.message_text() != "", "the box shows its message")
	var quit := [0]
	box.on_confirm = func() -> void: quit[0] += 1
	box.confirm_button.pressed.emit()
	_check(quit[0] == 1, "Confirm quits the client (0x641eb0 -> CPSQuit)")
	host.queue_free()

	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILED %d" % _failures)
	quit(1 if _failures > 0 else 0)
