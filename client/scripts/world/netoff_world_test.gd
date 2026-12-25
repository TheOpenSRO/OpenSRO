extends SceneTree

## Round 1085: a server close in the world shows the NETOFF box and quits on
## Confirm (READ, CPSMission::vslot_040 0x84ae90); only a Restart under way
## (or the QA reconnect through the front-end) returns to the login screen.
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
	_check(src.contains("_netoff_box = NetOffBox.show_on(ui_control, _media_pk2, _ui_text_table)"),
		"the world's disconnect shows the NETOFF box")
	_check(src.contains("if _return_to_login:"),
		"a close returns to the login screen only when a logout or restart is under way")
	_check(src.contains("\t\t_return_to_login = true\n\t\tNetClient.disconnect_from_server()"),
		"Restart marks the return to login before dropping the socket")

	var host := Control.new()
	host.size = Vector2(1024, 768)
	root.add_child(host)
	var box := NetOffBox.show_on(host, null, null)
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
