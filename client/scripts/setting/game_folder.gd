class_name GameFolder
extends RefCounted

## The folder a player's own files sit in: `pk2`, `setting`, `custom`, the
## crest bitmaps, sro_client.exe. On Windows and Linux that is the folder the
## executable is in. On macOS the executable is inside the application bundle
## (`OpenSRO.app/Contents/MacOS/OpenSRO`), which a player does not open and
## whose signature covers its contents, so there it is the folder that holds
## `OpenSRO.app` (OURS: the same "next to the game" a player sees in Finder).
##
## Not for what the ENGINE reads beside the executable itself: override.cfg
## (RendererChoice.override_path) and the native libraries
## (NativeAssets.library_path) stay where Godot looks for them.

static func dir() -> String:
	return for_executable(OS.get_executable_path(), OS.get_name())

## Pure, so a test can hold every form. `exe` is the executable's full path,
## `os_name` what OS.get_name() answers.
static func for_executable(exe: String, os_name: String) -> String:
	var exe_dir := exe.get_base_dir()
	if os_name != "macOS":
		return exe_dir
	# <folder>/<Name>.app/Contents/MacOS/<exe>; anything else (a bare binary run
	# from a terminal) is taken as on the other systems.
	var contents := exe_dir.get_base_dir()
	var app := contents.get_base_dir()
	if exe_dir.get_file() == "MacOS" and contents.get_file() == "Contents" and app.get_extension() == "app":
		return app.get_base_dir()
	return exe_dir
