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
	var got := []
	f.answered.connect(func(cmd: int, code: int, v: Dictionary) -> void: got.append([cmd, code, v]))
	_check(f.handle_reply("05010301000d1e030201 0d1e01".replace(" ", "").hex_decode()) and got[-1][2] == {"last": [3, 1, 0, 13, 30], "next": [3, 2, 1, 13, 30], "attacked": true}, "the timetable")
	_check(f.handle_reply("060103020d1e03020f1e030300000303 0c00010300000001".replace(" ", "").hex_decode()) and got[-1][2]["war_end"] == [3, 2, 15, 30]
		and got[-1][2]["request_end"] == [3, 3, 12, 0] and f.request == {"fortress": 3, "union": true}, "the dates and the guild's sign-up")
	_check(f.handle_reply("08010300000001".hex_decode()) and f.request.is_empty(), "withdrawn")
	_check(f.handle_reply("07010600000000".hex_decode()) and f.request == {"fortress": 6, "union": false}, "signed up")
	_check(f.handle_reply("07021028".hex_decode()) and got[-1][1] == 0x2810 and not f.request.is_empty(), "a refusal keeps it")
	_check(f.handle_info("0d0600000000".hex_decode()) and f.request.is_empty(), "the guild's news: withdrawn")
	_check(f.handle_info("0c0100000000".hex_decode()) and f.request["fortress"] == 1, "the guild's news: signed up")
	var broke := []
	f.struct_state.connect(func(uid: int, state: int) -> void: broke.append([uid, state]))
	_check(f.handle_info("0b01000000 0200807d 05000000 0100".replace(" ", "").hex_decode()) and broke == [[0x7d800002, 1]], "a gate broke")
	_check(not f.handle_info("0b010000000200807d05000000".hex_decode()) and broke.size() == 1, "a short one changes nothing")
	var camps := []
	f.camp_fallen.connect(func(uid: int, guild: String) -> void: camps.append([uid, guild]))
	_check(f.handle_info("0b010000000200807d05000000000002004142".hex_decode()) and camps == [[0x7d800002, "AB"]], "a command post fell")
	_check(not f.handle_info("0b010000000200807d050000000000020041".hex_decode()) and camps.size() == 1, "its short name")
	var ranks := []
	f.ranked.connect(func(who: String, rank: int) -> void: ranks.append([who, rank]))
	_check(f.handle_info("8101010000000247450200".hex_decode()) and f.grounds == {0x4547: 1, 2: 1} and not f.handle_info("81010100000002".hex_decode()), "the grounds")
	_check(f.handle_info("0e0103".hex_decode()) and f.handle_info("0e000200416206".hex_decode()) and not f.handle_info("0e00020041".hex_decode())
		and ranks == [["", 3], ["Ab", 6]], "the ranks: %s" % [ranks])
	for c in [[false, "A", "B", false, 0], [true, "", "B", false, 0], [true, "A", "", false, 0], [true, "A", "A", false, 1], [true, "A", "B", true, 1], [true, "A", "B", false, 2]]:
		_check(Net.relation(c[0], c[1], c[2], c[3]) == c[4], "friend or foe: %s" % [c])
	var news := []
	f.notice.connect(func(start: bool, minutes: int) -> void: news.append([start, minutes]))
	f.taken.connect(func(id: int, guild: String) -> void: news.append([id, guild]))
	f.unsealed.connect(func(id: int) -> void: news.append(id))
	for m in ["01", "03", "04", "05", "09", "080300000002004162070000000100580000000000000000000000000000", "0a03000000"]:
		_check(f.handle_info((m as String).hex_decode()), "news %s" % m)
	_check(f.handle_info(PackedByteArray([0x10, 3, 0, 0, 0, 2, 7, 0, 0, 0, 9, 0, 0, 0])) and f.defenders == {7: true, 9: true}
		and not f.handle_info(PackedByteArray([0x10, 3, 0, 0, 0, 2, 7, 0, 0, 0])) and f.defenders.size() == 2, "who defends")
	var sides := []
	for q in [[7, 9, false], [7, 5, false], [5, 9, false], [5, 6, false], [5, 6, true], [5, 5, false], [0, 5, false], [5, 0, false]]:
		sides.append(FortressNet.mark_side(q[0], q[1], q[2], f.defenders))
	_check(sides == [0, 2, 2, 1, 0, 0, -1, -1], "the marks' sides: %s" % [sides])
	_check(news == [[true, 30], [false, 30], [false, 20], [false, 10], [false, 1], [3, "Ab"], 3] and f.rows[3]["guild_id"] == 7, "the news: %s" % [news])
	_check(not f.handle_info("0803000000020041".hex_decode()) and not f.handle_info("0a0300".hex_decode()), "short news")
	var kinds := []
	f.period_changed.connect(func(k: int) -> void: kinds.append(k))
	f.periods = 4
	for step in [["33", 6], ["34", 4], ["02", 5], ["06", 4]]:
		_check(f.handle_info((step[0] as String).hex_decode()) and f.periods == step[1], "period %s" % step[0])
	_check(kinds == [0x33, 0x34, 2, 6] and f.request.is_empty(), "the war's end clears the sign-up")
	print("fortress_net_test: %s" % ("PASS" if _bad == 0 else "%d BAD" % _bad))
	quit(1 if _bad > 0 else 0)
