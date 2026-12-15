extends SceneTree

## Round 904: LogoutNet on the retail wire -- the bytes the server's
## logout904_test.go uses.
##   godot4 --headless --path client --script res://scripts/net/logout_net_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var sent: Array = []
	var l := LogoutNet.new()
	l.send = func(op: int, payload: PackedByteArray) -> void: sent.append([op, payload])
	var got: Dictionary = {}
	l.started.connect(func(s: int, m: int) -> void: got["started"] = [s, m])
	l.refused.connect(func(c: int) -> void: got["refused"] = c)
	l.cancelled.connect(func() -> void: got["cancelled"] = true)
	l.done.connect(func(m: int) -> void: got["done"] = m)

	_check(LogoutNet.decode_response(PackedByteArray([1, 5, 2])) == {"ok": true, "seconds": 5, "mode": 2},
		"0xB005 {1, 5, 2}: started, 5 s, Restart")
	_check(LogoutNet.decode_response(PackedByteArray([2, 2, 8])) == {"ok": false, "code": 0x0802},
		"0xB005 {2, 0x0802}: refused")
	_check(LogoutNet.decode_response(PackedByteArray([1, 5])).is_empty(), "a short 0xB005 is dropped")

	# Exit: 0x7005 {1}; the cancel is not sent with no countdown.
	l.cancel()
	_check(sent.is_empty(), "no 0x7006 without a countdown")
	l.request(LogoutNet.MODE_EXIT, 1000)
	_check(sent.size() == 1 and int(sent[0][0]) == 0x7005 and sent[0][1] == PackedByteArray([1]), "0x7005 {1}")
	_check(l.unanswered(2000) == 0, "still waiting at 1 s")
	l.handle_response(PackedByteArray([1, 5, 1]))
	_check(got.get("started", []) == [5, 1] and l.counting(), "started 5 s, Exit")
	_check(l.unanswered(10000) == 0, "an answered request is not left unanswered")
	_check(l.tick() == 4 and l.tick() == 3, "the timer counts down")
	# A second request while counting goes out (the server leaves it unanswered).
	l.request(LogoutNet.MODE_EXIT, 3000)
	_check(sent.size() == 2 and l.unanswered(99999) == 0, "a second request arms no fallback")
	# A walk's cancel.
	l.cancel()
	_check(int(sent[2][0]) == 0x7006 and sent[2][1].is_empty(), "0x7006 {}")
	l.handle_cancel_response(PackedByteArray([1]))
	_check(bool(got.get("cancelled", false)) and not l.counting(), "0xB006 {1}: cancelled")
	_check(l.tick() == -1, "no tick after the cancel")

	# Restart through to 0x300A.
	l.request(LogoutNet.MODE_RESTART, 5000)
	l.handle_response(PackedByteArray([1, 5, 2]))
	l.handle_done()
	_check(int(got.get("done", 0)) == LogoutNet.MODE_RESTART and not l.counting(), "0x300A: done, Restart")

	# Refused, and a server that never answers.
	l.request(LogoutNet.MODE_EXIT, 6000)
	l.handle_response(PackedByteArray([2, 1, 8]))
	_check(int(got.get("refused", 0)) == LogoutNet.ERR_BATTLE and not l.counting(), "0xB005 {2, 0x0801}")
	_check(LogoutNet.refusal_key(0x0801)[0] == "UIIT_MSG_LOGOUT_ERR_CANT_LOGOUT_IN_BATTLE_STATE"
		and LogoutNet.refusal_key(0x0802)[0] == "UIIT_MSG_LOGOUT_ERR_CANT_LOGOUT_WHILE_TELEPORT_WORKING"
		and LogoutNet.refusal_key(0x1234).is_empty(), "the refusal lines")
	l.request(LogoutNet.MODE_RESTART, 7000)
	_check(l.unanswered(7000 + LogoutNet.ANSWER_WAIT_MS - 1) == 0
		and l.unanswered(7000 + LogoutNet.ANSWER_WAIT_MS) == LogoutNet.MODE_RESTART
		and l.unanswered(99999) == 0, "no answer: the client leaves once, by itself")
	_check(LogoutNet.remain_line(LogoutNet.REMAIN_TEXT, 4) == "It will take 4 seconds to close the game.", "the remaining-time line")
	_check(LogoutNet.exit_line(5, "OldSRO") == "It will take 5 seconds to exit OldSRO.", "the exit line names the server")
	_check(LogoutNet.exit_line(1, "  ") == "It will take 1 second to exit OpenSRO.", "no server name: the project's name, as the window title")
	_check(not LogoutNet.exit_line(3, "X").contains("exist") and not LogoutNet.exit_line(3, "").contains("Silkroad"), "neither the archive's typo nor the game's name")
	l.reset()
	_check(not l.counting() and l.unanswered(99999) == 0, "reset")

	if _failures > 0:
		print("%d FAILED" % _failures)
		quit(1)
	else:
		print("all passed")
		quit(0)
