extends SceneTree

## Round 1046: the consignment market's packets (OpenMarketNet), against
## bytes laid out by hand as server/internal/session/openmarket.go writes them.
##   godot4 --headless --path client --script res://scripts/net/open_market_net1046_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _hex(s: String) -> PackedByteArray:
	return s.replace(" ", "").hex_decode()

func _initialize() -> void:
	var N := OpenMarketNet
	var w := N.Waiting.new()
	w.bag_slot = 2
	w.ref = 9
	w.count = 5
	w.group = 7
	w.price = 5000000000
	_check(N.encode_register([w]) == _hex("01 0f 05000000 09000000 07000000 00f2052a01000000"), "0x7508: slot 15, count, ref, group, price")
	_check(N.encode_take_back() == _hex("00") and N.encode_take_back(258) == _hex("01 02010000"), "0x7509: all expired, one")
	var e := N.Entry.new()
	e.seller = "Bram"
	e.pid = 3
	e.ref = 9
	_check(N.encode_buy(e) == _hex("0400 4272616d 03000000 09000000"), "0x750A: seller, entry, item")
	_check(N.encode_settle([3, 4]) == _hex("02 03000000 04000000"), "0x750B")
	_check(N.encode_search(1, 0, 7, 3, "") == _hex("01 00 07000000 03 0000"), "0x750C")
	_check(N.encode_detail(0, "Bram", 3, 9) == _hex("00 0400 4272616d 03000000 09000000"), "0x7506")

	var d := N.decode(N.OP_SEARCH_RESULT, _hex("01 01 03 03000000 0400 4272616d 00 09000000 05000000 00f2052a01000000 80510100"))
	var r: OpenMarketNet.Entry = d["entries"][0]
	_check(d["pages"] == 3 and r.pid == 3 and r.seller == "Bram" and r.ref == 9 and r.count == 5 and r.price == 5000000000 and r.ends == 86400,
		"0xB50C: an entry of three pages")
	_check(r.minutes_left(86400 - 3601) == 60 and r.minutes_left(90000) == 0, "the minutes left, never below 0")
	d = N.decode(N.OP_MINE_RESULT, _hex("01 01 03000000 01 09000000 01000000 40420f0000000000 1027000000000000 204e000000000000 80510100"))
	r = d["entries"][0]
	_check(r.status == N.SOLD and r.price == 1000000 and r.deposit == 10000 and r.fee == 20000, "0xB50E: a sold entry")
	d = N.decode(N.OP_REGISTER_RESULT, _hex("01 01 0f 00 03000000 09000000 1027000000000000 204e000000000000 80510100"))
	r = d["entries"][0]
	_check(r.bag_slot == 2 and r.pid == 3 and r.deposit == 10000 and r.fee == 20000, "0xB508: bag slot 2 back")
	_check(N.decode(N.OP_SETTLE_RESULT, _hex("01 02 03000000 04000000"))["pids"] == [3, 4], "0xB50B")
	_check(N.decode(N.OP_BUY_RESULT, _hex("02 1a70"))["code"] == 0x701a, "a refusal's code")
	_check(N.decode(N.OP_SEARCH_RESULT, _hex("01 01 01 03000000")).is_empty(), "a cut packet is {}")
	var n: Array = N.decode(N.OP_NOTICE, _hex("01 03000000 09000000 ff 00000000"))["entries"]
	_check(n.size() == 1 and n[0]["status"] == N.GONE, "0x350D: deleted")
	_check(N.decode(N.OP_TICKET_BEGIN, _hex("09000000 80510100")) == {"ref": 9, "seconds": 86400}, "0x3530")
	_check(N.decode(N.OP_TICKET_END, _hex("09000000"))["ref"] == 9, "0x3532")
	_check(N.fee_of(999999) == 0 and N.fee_of(1000000) == 10000, "the fee: 1 % from a million")
	_check(N.fill("[%I64d] of %s, 100% %d", [5, "x", 7]) == "[5] of x, 100% 7", "a text's holes")
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)
