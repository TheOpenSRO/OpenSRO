extends SceneTree

## DeviceId (round 905): the hello's layout, the derivation (the server's
## test vector, server/internal/device TestFromTokenVector), and stability --
## the same id each time a profile asks, a new one for a fresh profile or
## another server, and the character lock's remembered-PC token untouched.
##
## `godot4 --headless --path client --script res://scripts/net/device_id_test.gd`

var _failures := 0

const VECTOR_TOKEN := "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
const VECTOR_ID := "eb6bc53e8e9ec862a14c68718459b1d102989196a30ebfbb70d55ce92c0ea482"

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_check(DeviceId.OP_HELLO == 0x000B and DeviceId.VERSION == 1 and DeviceId.SIZE == 32,
		"the opcode, version and size are the server's (0x000B, 1, 32)")

	# The derivation: the server's vector.
	var v := DeviceId.from_token(VECTOR_TOKEN)
	_check(v.hex_encode() == VECTOR_ID, "the vector's id %s" % v.hex_encode())
	_check(DeviceId.tag(v) == VECTOR_ID.substr(0, 12), "the tag is the first 12 hex characters")

	# The hello: u8 1, then the 32 bytes.
	var h := DeviceId.encode_hello(v)
	_check(h.size() == 33 and h[0] == 1 and h.slice(1) == v, "the hello is 33 bytes, 01 then the id")

	# Stability, through the character lock's file (a seam path per profile).
	var stamp := str(Time.get_ticks_usec())
	var p1 := "user://device_id_test_%s_a.cfg" % stamp
	var p2 := "user://device_id_test_%s_b.cfg" % stamp
	var p3 := "user://device_id_test_%s_c.cfg" % stamp
	var first := DeviceId.for_server("Example.Test", 15779, p1)
	_check(first.size() == 32, "an id is 32 bytes")
	var token := CharacterLockDevice.existing_token("example.test", 15779, p1)
	_check(token != "" and DeviceId.from_token(token) == first,
		"the id is the derivation of the profile's saved token")
	_check(first.hex_encode() != token, "the id is not the token")
	# The next launch reads the same file: the same id, the token unchanged.
	var again := DeviceId.for_server("example.test", 15779, p1)
	_check(again == first, "the same profile gives the same id again")
	_check(CharacterLockDevice.existing_token("example.test", 15779, p1) == token, "asking again keeps the token")
	# A fresh profile and another server each get their own.
	_check(DeviceId.for_server("example.test", 15779, p2) != first, "a fresh profile gets a new id")
	_check(DeviceId.for_server("example.test", 15780, p1) != first, "another server gets another id")

	# A PC remembered before round 905 keeps its token: the id comes from it.
	var cfg := ConfigFile.new()
	cfg.set_value(CharacterLockDevice.SECTION, CharacterLockDevice.server_key("example.test", 15779), VECTOR_TOKEN)
	cfg.save(p3)
	_check(DeviceId.for_server("example.test", 15779, p3).hex_encode() == VECTOR_ID,
		"a remembered PC's token gives its id")
	_check(CharacterLockDevice.existing_token("example.test", 15779, p3) == VECTOR_TOKEN,
		"and stays the token the server remembers")

	for p in [p1, p2, p3]:
		DirAccess.remove_absolute(ProjectSettings.globalize_path(p))

	if _failures == 0:
		print("ALL PASS")
	else:
		print("%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)
