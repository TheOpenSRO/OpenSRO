extends SceneTree

## Round 1085: the exchange's trust check reads the union too
## (UI_EXCHANGE::FUN_007b2270: friend, guild, union). A partner whose guild is
## one of the union's is trusted; another guild is not.
##
## Run headless: godot --headless --path client --script res://scripts/ui/hud/exchange_union_trust_test.gd

var _failures := 0

class FakeNet extends RefCounted:
	var last_friend_list: Array = []
	var guild_data = null

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var g := GuildData.new()
	g.in_guild = true
	var e := UnionData.Entry.new()
	e.guild_id = 11
	e.guild_name = "Allies"
	g.union.guilds[11] = e
	var net := FakeNet.new()
	net.guild_data = g

	var x := ExchangeController.new(null)
	x.net = net
	x.partner = {"id": 7, "name": "Pain", "guild": "Allies", "normal": true}
	_check(x.call("_trusted"), "a partner in an allied guild is trusted")
	x.partner = {"id": 7, "name": "Pain", "guild": "Strangers", "normal": true}
	_check(not x.call("_trusted"), "a partner in another guild is not trusted")
	x.partner = {"id": 7, "name": "Pain", "guild": "Allies", "normal": false}
	_check(not x.call("_trusted"), "a partner out of the normal state is not trusted")
	g.union.clear()
	x.partner = {"id": 7, "name": "Pain", "guild": "Allies", "normal": true}
	_check(not x.call("_trusted"), "with no union the guild name trusts no one")

	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILED %d" % _failures)
	quit(1 if _failures > 0 else 0)
