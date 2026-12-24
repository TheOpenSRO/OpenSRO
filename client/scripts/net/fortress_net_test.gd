extends SceneTree

## Round 1055: FortressNet against bytes server/internal/siege/state_test.go
## holds too.

var _bad := 0

func _check(ok: bool, what: String) -> void:
	if ok:
		print("ok: " + what)
	else:
		_bad += 1
		printerr("FAIL: " + what)

func _initialize() -> void:
	var Net = load("res://scripts/net/fortress_net.gd")
	var f = Net.new()
	var list := "0002" + "01000000" + "0000" + "00000000" + "0000" + "0000" + "00000000" + "00000000" + "00000000" + "0000" \
		+ "03000000" + "02004162" + "05000000" + "010043" + "02006869" + "06000000" + "07000000" + "08000000" + "0000" + "04" + "03000000"
	_check(f.handle_info(list.hex_decode()) and f.rows.size() == 2 and f.own == 3 and f.periods == 4, "the list")
	_check(f.rows[3] == {"guild": "Ab", "guild_id": 5, "master": "C", "notice": "hi", "union_id": 7}, "a held fortress's row")
	_check(not f.handle_info(list.substr(0, list.length() - 4).hex_decode()) and f.rows.size() == 2, "a short list changes nothing")
	_check(f.handle_info("80020100000005000300000000ff".hex_decode()) and f.rates == {1: 5, 3: -256}, "the rates, signed")
	_check(f.handle_info("0703000000ecff".hex_decode()) and f.rates[3] == -20, "a changed ratio")
	_check(f.handle_info("120300000005".hex_decode()) and f.hired == 5, "the hired NPCs")
	_check(f.handle_info("1a0300000005000000020079 6f".replace(" ", "").hex_decode()) and f.rows[3]["notice"] == "yo", "a new notice")
	_check(not f.handle_info(PackedByteArray([0x55])), "an unknown kind")
	_check(Net.levy(300, 7) == 21 and Net.levy(199, 10) == 19 and Net.levy(1000, -20) == -200, "the levy, in whole gold")
	_check(f.rate_at("npc_kt_smith") == -20 and f.rate_at("NPC_CH_HORSE") == 0 and Net.fortress_of("NPC_CH_FERRY") == 6, "who pays")
	# Every city showed Jangan's tax at the NPCs whose code says _CH_.
	for code in ["NPC_CH_EVENT_KISAENG1", "NPC_CH_GACHA_OPERATOR", "NPC_KT_HORSE", "NPC_WC_SMITH", "NPC_EU_POTION", "NPC_CA_ARMOR", "STORE_WC_GATE"]:
		_check(Net.fortress_of(code) == 0, "%s pays no fortress" % code)
	_check(Net.fortress_of("STORE_KT_GATE") == 3 and Net.fortress_of("NPC_CH_SPECIAL2") == 6, "each its own fortress")
	print("fortress_net_test: %s" % ("PASS" if _bad == 0 else "%d BAD" % _bad))
	quit(1 if _bad > 0 else 0)
