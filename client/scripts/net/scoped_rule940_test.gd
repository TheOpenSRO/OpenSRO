extends SceneTree

## Round 940: an operator's scoped rule refusing berserk or alchemy. The
## berserk reply's code after its six bytes, and the alchemy refusal the
## window shows no line of its own for (the server's line says why).

const ErrorText = preload("res://scripts/net/error_text.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _berserk(activated: bool, gauge: int, active: bool, code: int, with_code: bool) -> PackedByteArray:
	var out := PackedByteArray()
	out.resize(6)
	out[0] = 1 if activated else 0
	out.encode_u32(1, gauge)
	out[5] = 1 if active else 0
	if with_code:
		out.resize(8)
		out.encode_u16(6, code)
	return out

func _init() -> void:
	var plain := CombatNet.decode_berserk_result(_berserk(true, 0, true, 0, false))
	_check(plain.activated and plain.active and plain.code == 0, "a six-byte reply decodes with no code")
	var refused := CombatNet.decode_berserk_result(_berserk(false, 100, false, 0xF934, true))
	_check(not refused.activated and not refused.active, "a refusal is not a berserk")
	_check(refused.gauge == 100, "the orbs are kept (gauge %d)" % refused.gauge)
	_check(refused.code == 0xF934, "the rule's code is read (0x%x)" % refused.code)
	_check(ErrorText.alchemy_line(ErrorText.RULE_REFUSED, null) == "", "a rule's alchemy refusal has no client line")
	_check(ErrorText.alchemy_line(3, null) == "That slot is empty.", "other alchemy refusals keep their lines")
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		quit(1)
