extends SceneTree

## Round 1047: the heartbeat's times.
##   godot4 --headless --path client --script res://scripts/net/heartbeat1047_test.gd

var _failures := 0

func _check(ok: bool, what: String) -> void:
	print(("ok  " if ok else "FAIL ") + what)
	if not ok:
		_failures += 1

## A server's packets, handed out as the reader does.
class Reader extends PacketReader:
	var queue: Array = []
	func poll(_p: StreamPeer) -> Packet:
		return queue.pop_front() if not queue.is_empty() else null

func _client() -> void:
	var nc = load("res://scripts/net/net_client.gd").new()
	var r := Reader.new()
	nc._reader = r
	var now := Time.get_ticks_msec()
	nc._heartbeat.start(now - 100000)
	r.queue.append(Packet.new(ActionNet.OP_PING_ECHO, ActionNet.encode_ping(Heartbeat.TOKEN)))
	nc._net_frame(nc._poll_peer)
	_check(nc._heartbeat._echoed, "the client takes the server's echo")
	_check(not nc._heartbeat.dead(Time.get_ticks_msec()), "and it was heard")
	nc._heartbeat.heard(now - 100000)
	_check(nc._heartbeat.dead(Time.get_ticks_msec()), "long unheard: gone")
	r.queue.append(Packet.new(ActionNet.OP_PING_ECHO, ActionNet.encode_ping(5)))
	nc._net_frame(nc._poll_peer)
	_check(not nc._heartbeat.dead(Time.get_ticks_msec()), "any packet counts as heard")
	nc.free()

func _init() -> void:
	_client()
	var h := Heartbeat.new()
	_check(not h.due(1000000) and not h.dead(1000000), "nothing before the login")
	h.start(1000)
	_check(h.due(1000) and not h.due(1001) and not h.due(10999) and h.due(11000), "at the login, then every ten seconds")
	_check(not h.dead(500000), "a server that never echoed is not judged")
	h.start(0)
	h.echoed()
	h.heard(5000)
	_check(not h.dead(64999) and h.dead(65000), "a minute of silence")
	h.heard(65000)
	_check(not h.dead(65000), "heard again")
	h.stop()
	_check(not h.dead(9000000) and not h.due(9000000), "nothing after the end")
	h.start(100)
	_check(not h.dead(9000000), "a new login starts unjudged")
	_check(ActionNet.decode_ping_echo(ActionNet.encode_ping(Heartbeat.TOKEN)) == Heartbeat.TOKEN, "its token over the wire")
	print("ALL PASS" if _failures == 0 else "FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)
