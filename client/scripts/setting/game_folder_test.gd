extends SceneTree

## GameFolder's one rule, run headless:
## `godot4 --headless --path client --script res://scripts/setting/game_folder_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _init() -> void:
	_check(GameFolder.for_executable("/home/p/opensro-linux/OpenSRO.x86_64", "Linux") == "/home/p/opensro-linux", "Linux: the executable's folder")
	_check(GameFolder.for_executable("C:/Games/OpenSRO/OpenSRO.exe", "Windows") == "C:/Games/OpenSRO", "Windows: the executable's folder")
	_check(GameFolder.for_executable("/Users/p/Games/opensro-macos/OpenSRO.app/Contents/MacOS/OpenSRO", "macOS") == "/Users/p/Games/opensro-macos", "macOS: the folder that holds the .app")
	_check(GameFolder.for_executable("/Applications/OpenSRO.app/Contents/MacOS/OpenSRO", "macOS") == "/Applications", "macOS: an app in /Applications")
	_check(GameFolder.for_executable("/Users/p/bin/OpenSRO", "macOS") == "/Users/p/bin", "macOS: a bare binary is taken as on the other systems")
	_check(GameFolder.for_executable("/Users/p/x/Contents/MacOS/OpenSRO", "macOS") == "/Users/p/x/Contents/MacOS", "macOS: Contents/MacOS outside a .app is not a bundle")
	_check(GameFolder.for_executable("/home/p/OpenSRO.app/Contents/MacOS/OpenSRO", "Linux") == "/home/p/OpenSRO.app/Contents/MacOS", "the bundle rule is macOS's alone")
	_check(GameFolder.dir() == GameFolder.for_executable(OS.get_executable_path(), OS.get_name()), "dir() is the rule applied to this run")
	if _failures == 0:
		print("ALL PASS")
	else:
		print("%d FAILURES" % _failures)
	quit(1 if _failures > 0 else 0)
