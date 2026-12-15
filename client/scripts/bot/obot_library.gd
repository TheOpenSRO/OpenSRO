extends RefCounted
class_name OBotLibrary

## Round 912 (OURS): oBot's library, the client's built-in bot
## (docs/protocol/bot_bridge.md, "The built-in bot"). The library is build
## output of another repository (TheOpenSRO/oBot, crate obot-godot, MIT), is
## never committed here, and is optional: most players do not have it.
##
## **With no library there is nothing**: no line in the log, no menu entry,
## no node, and the cost of one FileAccess.file_exists (two in an exported
## game), once.
##
## How it is loaded (MEASURED on Godot 4.8, headless, Linux x86_64):
## - A `*.gdextension` file in the project is listed in
##   .godot/extension_list.cfg and loaded at start; with its library missing
##   the engine prints three ERROR lines ("Can't open dynamic library",
##   "GDExtension dynamic library not found", "Error loading extension").
##   So the library's description is not named `*.gdextension`: it is
##   CONFIG below, which the engine's scan does not list (the list held
##   only opensro_native.gdextension with CONFIG in the project).
## - GDExtensionManager.load_extension(CONFIG) at run time takes that file
##   whatever its name: with the library there it answered LOAD_STATUS_OK
##   in 3.1 ms and the class existed at once; it is called only when the
##   library's file exists, since with the file missing the call itself
##   prints two ERROR lines and answers LOAD_STATUS_FAILED.
## - Two godot-rust libraries (the native readers' and this one, both
##   0.5.5 on api-4-7) load side by side.
## Not shown: an exported game (there CONFIG must be in the .pck, which the
## export presets do not put there yet, so an exported game has no built-in
## bot whatever lies beside it) and Windows / macOS.

## The library's description for the engine. Not `*.gdextension`: see above.
const CONFIG := "res://scripts/bot/obot_godot.gdextension.cfg"
const CLASS := "OBotEmbedded"
## The interface number this client was written for (OBotEmbedded.api()).
const API := 1
## The library's file name, by OS.get_name(). One name an operating system,
## whatever the processor (linux x86_64 / arm64, windows x86_64 / arm64,
## macos).
const FILES := {"Linux": "libobot_godot.so", "Windows": "obot_godot.dll", "macOS": "libobot_godot.dylib"}
## Where CONFIG says the library is.
const DIR := "res://native_bin"

static var _asked := false
static var _loaded := false
static var _version := ""
## Tests: a stand-in for "the library loaded" (true / false), null for the
## real answer.
static var override = null

## The library's file for this machine, "" when there is none: in the
## project's native_bin, or -- an exported game, where the engine itself
## looks there when the res:// path is no real file -- beside the executable.
static func file() -> String:
	var file_name := String(FILES.get(OS.get_name(), ""))
	if file_name == "":
		return ""
	var in_project := DIR.path_join(file_name)
	if FileAccess.file_exists(in_project):
		return in_project
	if OS.has_feature("template"):
		var beside := OS.get_executable_path().get_base_dir().path_join(file_name)
		if FileAccess.file_exists(beside):
			return beside
	return ""

## Whether the built-in bot's library is loaded, loading it at the first
## ask. False, having printed nothing, when there is no library.
static func available() -> bool:
	if override != null:
		return bool(override)
	if _asked:
		return _loaded
	_asked = true
	var found := file()
	if found == "" or not FileAccess.file_exists(CONFIG):
		return false
	# From here on there is a library, so what goes wrong is said.
	var status := GDExtensionManager.load_extension(CONFIG)
	if status != GDExtensionManager.LOAD_STATUS_OK and status != GDExtensionManager.LOAD_STATUS_ALREADY_LOADED:
		print("OBotLibrary: %s did not load (status %d) -- no built-in bot" % [found, status])
		return false
	if not ClassDB.class_exists(CLASS) or not ClassDB.can_instantiate(CLASS):
		print("OBotLibrary: %s has no class %s -- no built-in bot" % [found, CLASS])
		return false
	var probe = ClassDB.instantiate(CLASS)
	var api := int(probe.api()) if probe != null and probe.has_method("api") else -1
	if api != API:
		print("OBotLibrary: %s speaks interface %d, this client %d -- no built-in bot" % [found, api, API])
		return false
	_version = String(probe.version())
	_loaded = true
	print("OBotLibrary: the built-in bot is here (%s, interface %d, %s)" % [_version, api, found])
	return true

## "oBot x.y.z", "" when no library is loaded.
static func version() -> String:
	return _version

## A new bot object (OBotEmbedded), null when no library is loaded.
static func make() -> Object:
	if not _loaded:
		return null
	return ClassDB.instantiate(CLASS)
