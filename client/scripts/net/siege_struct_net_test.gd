extends SceneTree

## Round 1058: a fortress structure's record, the bytes of
## server/internal/siege/structwire_test.go.

const BODY := "0700000001020000803f0000004000004040" + "0040" + "0001000040" + "01000000" + "0000000000000000" + "0000c842" + "00" + "00"

var _fails := 0
var _done := false

func _check(ok: bool, what: String) -> void:
	if not ok:
		_fails += 1
		print("FAIL ", what)

func _read(hex: String, kind: int) -> Array:
	var net: GDScript = load("res://scripts/net/siege_struct_net.gd")
	var r := NpcSpawnNet.Reader.new(hex.hex_decode())
	return [net.read_record(r, kind), r]

func _run() -> void:
	# A second record behind it is left alone.
	var got := _read("05000000e8030000540000000000" + BODY + "ffff", 3)
	var rec = got[0]
	_check(rec != null, "the gate is read: " + got[1].error)
	_check(rec.hp == 1000 and rec.struct_id == 84 and not rec.broken(), "its health, id and state")
	_check(rec.npc.ref_id == 5 and rec.npc.uid == 7 and rec.npc.region == 0x0201 and rec.npc.angle == 0x4000, "its body")
	_check(rec.npc.local_position == Vector3(1, 2, 3), "its place")
	_check(got[1].data.size() - got[1].pos == 2, "it ends where the next begins")
	got = _read("0500000000000000550000000100" + BODY + "00000000", 5)
	_check(got[0] != null and got[0].broken() and got[0].guild_id == 0 and got[1].pos == got[1].data.size(), "a headquarters nobody has")
	got = _read("0500000002000000550000000000" + BODY + "0900000007004b656570657273", 5)
	_check(got[0] != null and got[0].guild_id == 9 and got[0].guild_name == "Keepers" and got[1].pos == got[1].data.size(), "a guild's headquarters")
	got = _read("0500000002000000550000000000" + BODY.left(40), 3)
	_check(got[0] == null and got[1].error != "", "a record cut short is refused")
	_done = true

func _init() -> void:
	_run()
	_check(_done, "the test ran to its end")
	print("ALL PASS" if _fails == 0 else "%d FAILURES" % _fails)
	quit(1 if _fails else 0)
