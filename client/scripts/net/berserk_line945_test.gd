extends SceneTree

## Round 945: the berserk reply's code in words (ErrorText.berserk_line).
## The arrival protection's refusal now carries the original's code 4 after
## the reply's six bytes; the original's category 0x1a shows no line for it
## (READ c:0x7baf51), so it no longer reads as "not full yet". A reply with
## no code keeps that line (OURS); a scoped rule's 0xF934 has the server's.

const ErrorText = preload("res://scripts/net/error_text.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _reply(code: int) -> PackedByteArray:
	var out := PackedByteArray()
	out.resize(8)
	out[0] = 0
	out.encode_u32(1, 100)
	out[5] = 0
	out.encode_u16(6, code)
	return out

func _init() -> void:
	var protected := CombatNet.decode_berserk_result(_reply(4))
	_check(not protected.activated and protected.gauge == 100 and protected.code == 4,
		"the protection's refusal decodes with its code 4 and the orbs kept")
	_check(ErrorText.berserk_line(protected.code, null) == "", "code 4 shows no line, as the original")
	for code in [1, 2, 3, ErrorText.RULE_REFUSED]:
		_check(ErrorText.berserk_line(code, null) == "", "code 0x%x shows no client line" % code)
	_check(ErrorText.berserk_line(0, null) == Locale.t(ErrorText.BERSERK_NOT_FULL), "no code is the empty gauge's line")
	_check(ErrorText.berserk_line(5, null) == "", "code 5 without the text table shows nothing")
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		quit(1)
