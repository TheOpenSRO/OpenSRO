extends SceneTree

## Round 913: what the client shows for the operator's rules
## (server/internal/session/operatorrules.go). READ: a use-item refusal
## 0x183e (an item the operator blocked) raises the warning banner and the
## system line (category 1, 0x7b8ef6 -> 0x7b8ccc); the job join's 0x4817 (a
## blocked job kind) the banner and the line (category 0x18, 0x7bae79 ->
## 0x7b9ddd), as 0x4810 and 0x4818 do; the job's other codes the line only.
## The results go through World3D's own handler on a bare subclass (never
## game data). Run headless on the render box: `client/tools/remote_godot.sh tests`.

const ErrorText = preload("res://scripts/net/error_text.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	_test_rule()
	var world := _make_world()
	if world != null:
		await process_frame
		_test_world(world)
		world.queue_free()
		await process_frame
	print("operator_rules913_test: %s (%d failure(s))" % ["PASS" if _failures == 0 else "FAIL", _failures])
	quit(0 if _failures == 0 else 1)

func _test_rule() -> void:
	_check(ErrorText.SCROLL_UIIT_BY_CODE.get(0x183e, "") == "UIIT_MSG_STRGERR_CANNOT_BE_USED", "0x183e has its category-1 key")
	_check(ErrorText.scroll_banner(0x183e), "0x183e raises the banner (0x7b8ccc)")
	_check(ErrorText.scroll_banner(0x186c) and ErrorText.SCROLL_UIIT_BY_CODE.get(0x186c, "") == "UIIT_MSG_STRGERR_HIGHER_LEVEL_REQUIRED_TO_USE_THISITEM", "0x186c shows the game's line and the banner")
	_check(not ErrorText.scroll_banner(0x18f7) and ErrorText.SCROLL_UIIT_BY_CODE.get(0x18f7, "") == "UIIT_MSG_HWANITEM_CANNOT_USE", "0x18f7 shows the game's line, no banner")
	for code in [0x4810, 0x4817, 0x4818]:
		_check(ErrorText.job_banner(code), "job 0x%x raises the banner (0x7b9ddd)" % code)
	for code in [0x4819, 0x4820, 0x4824, 0x4807, 3, 0]:
		_check(not ErrorText.job_banner(code), "job 0x%x is the system line only" % code)
	_check(ErrorText.JOB_UIIT_BY_CODE.get(0x4817, "") == "UIIT_MSG_INTERACTION_FAIL__REQUESTED_JOB_BLOCKED_BY_QUEST",
		"0x4817 has its key")

func _make_world() -> Node:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"var banners: Array = []",
		"func _ready() -> void:",
		"\tpass",
		"func _physics_process(_delta: float) -> void:",
		"\tpass",
		"func _process(_delta: float) -> void:",
		"\tpass",
		"func _exit_tree() -> void:",
		"\tpass",
		"func _show_banner(kind: String, text: String) -> void:",
		"\tbanners.append([kind, text])",
		""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a subclass of World3D.gd compiles")
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	if not sub.can_instantiate() or scene == null:
		return null
	var world: Node = scene.instantiate()
	world.set_script(sub)
	root.add_child(world)
	return world

func _test_world(world: Node) -> void:
	# A blocked item: the server's 0x183e with the key; the banner and the
	# line, the same text.
	var r := UseItemNet.Result.new()
	r.error = "UIIT_MSG_STRGERR_CANNOT_BE_USED"
	r.code = 0x183e
	world._on_use_item_result(r)
	var banners: Array = world.banners
	_check(banners.size() == 1 and String(banners[0][0]) == "warning",
		"0x183e raises the warning banner (got %s)" % str(banners))
	var line := String(banners[0][1]) if banners.size() == 1 else ""
	_check(line != "" and world.log_text().contains(line), "and the same text is in the system log")
