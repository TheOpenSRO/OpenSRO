extends RefCounted
class_name RendererChoice

## Which renderer the game starts with, chosen per install (round 693).
##
## project.godot's default is Forward+ (Vulkan). The other choice is the
## Compatibility renderer (OpenGL 3.3). Godot reads the renderer before any
## script runs, so a choice can only take effect at the next start, through
## the one file Godot 4.2.2 reads for that: `override.cfg` beside the
## executable (READ, core/config/project_settings.cpp, ProjectSettings::_setup:
## an exported game loads `res://override.cfg`, then
## `<executable's folder>/override.cfg`, over project.godot). The key is
## `[rendering] renderer/rendering_method`.
##
## **override.cfg is where the choice lives** -- the Options window reads it
## with `chosen()` and writes it with `choose()`; nothing else stores it. Two
## things write it as well, at boot (`apply_at_boot`, exported builds only):
## - `setting/config.yaml`'s `display.renderer` (`forward_plus` or
##   `compatibility`), when the file sets it: a private server or a player
##   picks the renderer there, and the file wins at every start (OURS). It
##   cannot rescue a machine without Vulkan on its own: Boot never runs there
##   unless the start already fell back (below).
## - a start that is RUNNING Compatibility while nothing is recorded and the
##   project's default is Forward+ (OURS): it got there through the native
##   Vulkan fallback, the Compatibility launcher (`opensro-compatibility.bat`
##   / `.sh`, `--rendering-driver opengl3`) or a hand-typed flag, and the
##   choice is written so that plain starts, and the auto-updater's relaunch
##   (which passes no arguments), start on Compatibility directly. The
##   command line cannot tell: Godot 4.2.2's Main::setup consumes
##   `--rendering-driver` / `--rendering-method` (main/main.cpp 1020-1035),
##   so OS.get_cmdline_args() never holds them -- the round-693 review
##   MEASURED this, and the first cut, which looked there, never wrote the
##   file. The renderer RUNNING is what decides (running()).
##
## Why: Godot 4.2.2 has NO automatic fall back from Vulkan to OpenGL (READ,
## platform/windows/display_server_windows.cpp,
## DisplayServerWindows::create_func: a failed Vulkan start shows "Unable to
## initialize Vulkan video driver" -- naming `--rendering-driver opengl3` --
## and the engine exits; main/main.cpp has no `fallback_to_opengl3`, which
## arrived in Godot 4.3). The native library supplies one (native/src/
## vk_fallback.rs, round 693's review): at its Core initialisation, before
## Main reads the renderer, it asks the system's Vulkan loader for an
## instance and a physical device, and if there is none it starts the game
## again with `--rendering-driver opengl3` (OPENSRO_VK_PROBE carries what it
## found, and Boot logs it). Without the library (a player who deleted the
## DLL) there is no automatic fall back: the launcher is the way in.
##
## A source run (the editor binary, the render box) reads `override.cfg` from
## the project folder instead, so nothing here writes outside an exported
## build; OPENSRO_OVERRIDE_CFG names a file to use instead (tests, QA).
##
## **Round 889: the graphics API (the RenderingDevice driver), OURS.** Forward+
## draws through a RenderingDevice, and Godot 4.8 has one per graphics API:
## Vulkan, Direct3D 12 (Windows), Metal (macOS). project.godot starts Windows
## on Direct3D 12 (`rendering_device/driver.windows="d3d12"`; the user,
## 2026-12-13: "just default to D3D12"): dragging the window's edge on Vulkan
## crashed the game on an NVIDIA driver (MEASURED, round 889, a null read in
## the driver's Vulkan library from the post-process pass), and Direct3D 12
## took the same drags without one. A player can choose Vulkan instead
## (DRIVERS: the Option window's Graphics API row, or config.yaml's
## `display.graphics_api`), recorded here as Godot's own feature-tagged key
## `[rendering] rendering_device/driver.windows`, read in Main::setup, so it too
## takes effect at the next start. Linux offers only Vulkan (no row); macOS's
## Metal is one line in DRIVERS when it comes.
##
## **The fall back chain on Windows (READ, Godot 4.8,
## platform/windows/display_server_windows.cpp, DisplayServerWindows' create):**
## the driver chosen, then the other one when
## `rendering/rendering_device/fallback_to_vulkan` / `fallback_to_d3d12` is on,
## then OpenGL when `fallback_to_opengl3` is (all three on: main/main.cpp
## 2397-2399 and project.godot). So Direct3D 12 -> Vulkan -> OpenGL
## Compatibility, and from a Vulkan choice Vulkan -> Direct3D 12 -> OpenGL. A
## start that ends on OpenGL that way runs on the separate render thread, and
## apply_at_boot restarts it once on the default one (round 760, below); the
## native library's probe (vk_fallback.rs) no longer runs on Windows unless
## Vulkan is the driver chosen, and never forces OpenGL there.
##
## **Round 891: the graphics chip's default, OURS** (the user's approval of
## 2026-12-13: "Intel HD/UHD 500-600 graphics start on Vulkan instead of
## DirectX 12, picked at first start from the graphics chip's name"). With no
## driver recorded, an Intel Gen9 chip starts on Vulkan: Direct3D 12 hung the
## HD 630's GPU within a minute in 20 of 25 runs and Vulkan in none of 34
## (MEASURED, round 890). The native library decides it at its Core
## initialisation, from the adapter DXGI lists first as Godot would pick it,
## and puts the driver in the running ProjectSettings before Main reads it, so
## the first start already draws on Vulkan (native/src/gpu_choice.rs has the
## chip list and the source lines). It leaves what it found in the
## environment: OPENSRO_GPU_DRIVER (this machine's default driver, read by
## default_driver), OPENSRO_GPU_ADAPTER, OPENSRO_GPU_PROFILE and
## OPENSRO_GPU_DECISION (for Boot's line, the debug panel and the Option
## window). Linux sets none: nothing changes there.
##
## **The stored state (round 891).** The key in override.cfg is the player's
## choice; no key is "this machine's default". Until round 891 choosing the
## default removed the key, so "DirectX 12 chosen" and "nothing chosen" were
## the same file -- and an Intel Gen9 player who wanted DirectX 12 back would
## have been moved to Vulkan again. Now every choice made in the Option window
## (or config.yaml's display.graphics_api) writes the key, DirectX 12 included,
## and the native library leaves a recorded key alone. Deleting override.cfg
## (or the key) goes back to the machine's default. A v0.1.662 file has the key
## only if Vulkan was chosen; with none, an Intel Gen9 install moves to Vulkan.

const FORWARD_PLUS := "forward_plus"
const COMPATIBILITY := "gl_compatibility"
const SECTION := "rendering"
const KEY := "renderer/rendering_method"
## Round 760: the render thread model a Compatibility install starts with --
## the default (1), not the project's separate thread (2). MEASURED on 4.7.2
## (GL Compatibility, the swarm lineup at 3,000): the separate thread crashed 3
## of 5 crowd boots (`FATAL: Index p_index = 0 is out of bounds` on a pool
## thread, then signal 4), the default 0 of 2; Forward+'s separate thread ran
## 15 x 300 s and 20+ crowd boots without one. The thread model is read in
## Main::setup, before the renderer, so it is chosen here with the renderer.
const THREAD_KEY := "driver/threads/thread_model"
const THREAD_SAFE := 1
## The project.godot default (client/project.godot, round 693).
const PROJECT_DEFAULT := FORWARD_PLUS

const HEADER := "; Written by OpenSRO (round 693): the renderer this install starts with.\n; Delete this file to start with the defaults (Forward+; on Windows, DirectX 12, or Vulkan on Intel HD/UHD Graphics 5xx-6xx).\n"

# --- Round 889: the graphics API (the RenderingDevice driver) ---------------------

## The drivers a player may choose between, per OS.get_name(), the project's
## default first (project_settings_test holds the first to project.godot's
## `rendering_device/driver.<tag>`). An OS with fewer than two shows no row.
## macOS, when it comes: `"macOS": ["metal", "vulkan"],`.
const DRIVERS := {
	"Windows": ["d3d12", "vulkan"],
}
## Godot's feature tag for an OS name: main/main.cpp 2390-2395 (READ, 4.8)
## registers rendering/rendering_device/driver.<tag> for windows, linuxbsd,
## android, ios, visionos and macos.
const DRIVER_TAGS := {"Windows": "windows", "Linux": "linuxbsd", "FreeBSD": "linuxbsd",
	"NetBSD": "linuxbsd", "OpenBSD": "linuxbsd", "BSD": "linuxbsd", "macOS": "macos",
	"Android": "android", "iOS": "ios", "visionOS": "visionos"}
## How a window and a log name each driver. Players see "DirectX 12", the name they know (the user, 2026-12-13: "Let's call it DirectX 12 in any interfaces that are exposed to the enduser"); the API itself is Direct3D 12.
const DRIVER_NAMES := {"d3d12": "DirectX 12", "vulkan": "Vulkan", "metal": "Metal", "opengl3": "OpenGL", "opengl3_angle": "OpenGL (ANGLE)"}
const DRIVER_KEY_BASE := "rendering_device/driver"

## The override key for `os_name`: "rendering_device/driver.windows" on Windows.
static func driver_key(os_name: String = OS.get_name()) -> String:
	var tag := str(DRIVER_TAGS.get(os_name, ""))
	return DRIVER_KEY_BASE + ("." + tag if tag != "" else "")

## The drivers offered on `os_name`, the project's default first; [] where there is no choice.
static func offered_drivers(os_name: String = OS.get_name()) -> Array:
	return (DRIVERS.get(os_name, []) as Array).duplicate()

## Round 891: what the native library leaves in the environment (gpu_choice.rs).
const GPU_ENV_DRIVER := "OPENSRO_GPU_DRIVER"
const GPU_ENV_ADAPTER := "OPENSRO_GPU_ADAPTER"
const GPU_ENV_PROFILE := "OPENSRO_GPU_PROFILE"
const GPU_ENV_DECISION := "OPENSRO_GPU_DECISION"

## The driver project.godot starts `os_name` with; "" where nothing is offered.
static func project_default_driver(os_name: String = OS.get_name()) -> String:
	var o := offered_drivers(os_name)
	return str(o[0]) if not o.is_empty() else ""

## The driver `os_name` starts with when nothing is recorded -- this machine's
## default: the graphics chip's (`chip_driver`, the native library's
## OPENSRO_GPU_DRIVER) when it is one offered here (round 891), else the
## project's; "" where nothing is offered.
static func default_driver(os_name: String = OS.get_name(), chip_driver: String = OS.get_environment(GPU_ENV_DRIVER)) -> String:
	var o := offered_drivers(os_name)
	if o.is_empty():
		return ""
	return chip_driver if chip_driver in o else str(o[0])

## Why `driver` is this machine's default, for a window or a log: "" when it is
## simply the project's; else "this graphics chip's default: <adapter> starts
## on <driver>" (round 891). Pure with its arguments.
static func chip_default_reason(driver: String, os_name: String = OS.get_name(),
		chip_driver: String = OS.get_environment(GPU_ENV_DRIVER), adapter: String = OS.get_environment(GPU_ENV_ADAPTER)) -> String:
	if driver == "" or driver != default_driver(os_name, chip_driver) or driver == project_default_driver(os_name):
		return ""
	return "this graphics chip's default: %s starts on %s" % [adapter if adapter != "" else "this graphics chip", driver_name(driver)]

static func driver_name(driver: String) -> String:
	return str(DRIVER_NAMES.get(driver, driver))

## A driver word from a file or a window: "d3d12" ("DirectX 12", "Direct3D 12", "dx12"),
## "vulkan", "metal"; "" otherwise.
static func normalise_driver(word: String) -> String:
	var w := word.strip_edges().to_lower().replace(" ", "").replace("_", "").replace("-", "")
	if w in ["d3d12", "direct3d12", "dx12", "directx12"]:
		return "d3d12"
	if w in ["vulkan", "vk"]:
		return "vulkan"
	if w == "metal":
		return "metal"
	return ""

## The driver recorded for `os_name`, or "" when the file records none (or one
## not offered there).
static func chosen_driver(path: String = "", os_name: String = OS.get_name()) -> String:
	var p := path if path != "" else override_path()
	var cfg := ConfigFile.new()
	if cfg.load(p) != OK:
		return ""
	var v := str(cfg.get_value(SECTION, driver_key(os_name), ""))
	return v if v in offered_drivers(os_name) else ""

## Records `driver` for the next start as the player's choice: the key is
## written whatever the driver, the machine's default included (round 891,
## see the header: a recorded key is a choice the graphics chip's default never
## overrides). Other keys in the file are kept.
static func choose_driver(driver: String, path: String = "", os_name: String = OS.get_name()) -> Error:
	if not (driver in offered_drivers(os_name)):
		return ERR_INVALID_PARAMETER
	var p := path if path != "" else override_path()
	var cfg := ConfigFile.new()
	cfg.load(p)
	cfg.set_value(SECTION, driver_key(os_name), driver)
	return _write(cfg, p)

## Forgets the recorded driver, so the next start takes this machine's default
## (the graphics chip's, else the project's); the file is deleted when nothing
## is left in it. Tests and tools; the Option window only ever records a choice.
static func forget_driver(path: String = "", os_name: String = OS.get_name()) -> Error:
	var p := path if path != "" else override_path()
	var cfg := ConfigFile.new()
	if cfg.load(p) != OK or not cfg.has_section_key(SECTION, driver_key(os_name)):
		return OK
	cfg.erase_section_key(SECTION, driver_key(os_name))
	if cfg.get_sections().is_empty():
		return DirAccess.remove_absolute(p)
	return _write(cfg, p)

## The driver drawing now: "d3d12", "vulkan", "metal", "opengl3", ...
## (Godot 4.4+'s RenderingServer.get_current_rendering_driver_name).
static func running_driver() -> String:
	if DisplayServer.get_name() == "headless":
		return "none (headless)"
	return RenderingServer.get_current_rendering_driver_name()

## Why `running_drv` is the one drawing, for Boot's line and the debug panel.
## `wanted` is the driver this start asked for ("" on an OS with no choice),
## `recorded_driver` / `recorded_method` what override.cfg holds, `probe` the
## native library's OPENSRO_VK_PROBE, `chip_reason` chip_default_reason(wanted)
## (round 891: "" unless the graphics chip made `wanted` the default). Pure.
static func driver_reason(running_drv: String, wanted: String, recorded_driver: String, recorded_method: String, probe: String, chip_reason: String = "") -> String:
	if running_drv.begins_with("opengl3"):
		if recorded_method == COMPATIBILITY:
			return "the Compatibility renderer chosen (override.cfg)"
		if probe.begins_with("fallback"):
			return "the native library's Vulkan probe found no Vulkan"
		return "Compatibility from the command line (the launcher), or Godot's fall back: %s and the other RenderingDevice drivers did not start" % driver_name(wanted if wanted != "" else "vulkan")
	if wanted == "":
		return "the only driver on this platform"
	if running_drv == wanted:
		if recorded_driver != "":
			return "chosen in override.cfg"
		return chip_reason if chip_reason != "" else "the project's default"
	return "Godot's fall back (%s did not start), or --rendering-driver on the command line" % driver_name(wanted)

## What boot should record for config.yaml's `display.graphics_api` word, given
## the driver recorded now: the driver to write, or "" for nothing. A word
## this OS does not offer (vulkan on Linux, d3d12 on macOS) changes nothing. Pure.
static func driver_boot_decision(config_word: String, current: String, os_name: String = OS.get_name()) -> String:
	var want := normalise_driver(config_word)
	if want == "" or not (want in offered_drivers(os_name)):
		return ""
	var effective := current if current != "" else default_driver(os_name)
	return want if want != effective else ""

## One line naming the renderer and driver drawing and why (debug panel).
static func driver_summary() -> String:
	var here := applies_here()
	var path := override_path()
	var rec_driver := chosen_driver(path) if here else ""
	var rec_method := chosen(path) if here else ""
	var wanted := rec_driver if rec_driver != "" else default_driver()
	var drv := running_driver()
	var line := "renderer %s | driver %s (%s)" % [running(), drv,
		driver_reason(drv, wanted, rec_driver, rec_method, OS.get_environment("OPENSRO_VK_PROBE"), chip_default_reason(wanted))]
	# Round 891: the graphics chip the native library looked at, when it did.
	var adapter := OS.get_environment(GPU_ENV_ADAPTER)
	if adapter != "":
		var prof := OS.get_environment(GPU_ENV_PROFILE)
		line += " | chip %s%s, default %s" % [adapter, " (%s)" % prof if prof != "" else "", driver_name(default_driver())]
	return line

static func override_path() -> String:
	var env := OS.get_environment("OPENSRO_OVERRIDE_CFG")
	if env != "":
		return env
	return OS.get_executable_path().get_base_dir().path_join("override.cfg")

## Whether this build reads override_path() at all: an exported game does;
## a run from source does not (it reads the project folder's).
static func applies_here() -> bool:
	return OS.get_environment("OPENSRO_OVERRIDE_CFG") != "" or OS.has_feature("template")

## The renderer actually running. Godot 4.2.2 binds no call that names it;
## a RenderingDevice exists under Forward+ and Mobile, never under
## Compatibility (the same test as GroundProbe.renderer_fields).
## "none (headless)" under --headless.
static func running() -> String:
	# --headless draws nothing: the dummy rasterizer, under either setting.
	if DisplayServer.get_name() == "headless":
		return "none (headless)"
	return FORWARD_PLUS if RenderingServer.get_rendering_device() != null else COMPATIBILITY

## "forward_plus", "gl_compatibility", or "" when the file sets none.
static func chosen(path: String = "") -> String:
	var p := path if path != "" else override_path()
	var cfg := ConfigFile.new()
	if cfg.load(p) != OK:
		return ""
	var v := str(cfg.get_value(SECTION, KEY, ""))
	return v if v in [FORWARD_PLUS, COMPATIBILITY] else ""

## Normalises a word from a file or a window: "forward_plus"/"forward+"/
## "vulkan" and "compatibility"/"gl_compatibility"/"opengl"; "" otherwise.
static func normalise(word: String) -> String:
	var w := word.strip_edges().to_lower()
	if w in ["forward_plus", "forward+", "forwardplus", "vulkan"]:
		return FORWARD_PLUS
	if w in ["compatibility", "gl_compatibility", "opengl", "opengl3", "gl"]:
		return COMPATIBILITY
	return ""

## Records `method` for the next start. The default (Forward+) is recorded by
## removing the key; other keys a tester put in the file are kept, and a file
## left with nothing in it is deleted. Returns OK, or why it could not.
static func choose(method: String, path: String = "") -> Error:
	if not (method in [FORWARD_PLUS, COMPATIBILITY]):
		return ERR_INVALID_PARAMETER
	var p := path if path != "" else override_path()
	var cfg := ConfigFile.new()
	var had := cfg.load(p) == OK
	if method == PROJECT_DEFAULT:
		if not had or not cfg.has_section_key(SECTION, KEY):
			return OK
		cfg.erase_section_key(SECTION, KEY)
		if cfg.has_section_key(SECTION, THREAD_KEY) and int(cfg.get_value(SECTION, THREAD_KEY)) == THREAD_SAFE:
			cfg.erase_section_key(SECTION, THREAD_KEY)
		if cfg.get_sections().is_empty():
			return DirAccess.remove_absolute(p)
	else:
		cfg.set_value(SECTION, KEY, method)
		cfg.set_value(SECTION, THREAD_KEY, THREAD_SAFE)
	return _write(cfg, p)

## Saves `cfg` to `p` with HEADER above it.
static func _write(cfg: ConfigFile, p: String) -> Error:
	var err := cfg.save(p)
	if err != OK:
		return err
	# ConfigFile writes no comments; the header says whose file it is.
	var text := FileAccess.get_file_as_string(p)
	var f := FileAccess.open(p, FileAccess.WRITE)
	if f == null:
		return FileAccess.get_open_error()
	f.store_string(HEADER + text)
	f.close()
	return OK

static func _has_thread_key(path: String) -> bool:
	var cfg := ConfigFile.new()
	return cfg.load(path) == OK and cfg.has_section_key(SECTION, THREAD_KEY)

## What boot should record, given config.yaml's word ("" when unset), the
## renderer running (running()) and the current choice: the method to write,
## or "" for nothing. Pure, so the tests can walk every case.
static func boot_decision(config_word: String, running_now: String, current: String) -> String:
	var want := normalise(config_word)
	if want != "":
		var effective := current if current != "" else PROJECT_DEFAULT
		return want if want != effective else ""
	if current == "" and running_now == COMPATIBILITY and PROJECT_DEFAULT == FORWARD_PLUS:
		return COMPATIBILITY
	return ""

## Boot's part: one log line with the renderer and driver running, why, and
## the choice recorded, and the record brought in line with config.yaml / the
## launcher (see the header). `driver_word` is config.yaml's
## display.graphics_api (round 889). Returns the line printed.
static func apply_at_boot(config_word: String, driver_word: String = "") -> String:
	var here := applies_here()
	var path := override_path()
	var current := chosen(path) if here else ""
	var current_driver := chosen_driver(path) if here else ""
	var wanted_driver := current_driver if current_driver != "" else default_driver()
	# What the native library's Vulkan probe found (vk_fallback.rs): "ok ...",
	# "fallback to OpenGL: <why>" (Linux) or "no Vulkan: <why>" (Windows,
	# Vulkan chosen); unset when it did not run.
	var probe := OS.get_environment("OPENSRO_VK_PROBE")
	var drv := running_driver()
	var line := "RENDERER: running=%s driver=%s (%s) wanted_driver=%s adapter=\"%s\" api=\"%s\" project_default=%s" % [
		running(), drv, driver_reason(drv, wanted_driver, current_driver, current, probe, chip_default_reason(wanted_driver)),
		wanted_driver if wanted_driver != "" else "vulkan (no choice here)",
		RenderingServer.get_video_adapter_name(), RenderingServer.get_video_adapter_api_version(), PROJECT_DEFAULT]
	line += " vulkan_probe=\"%s\"" % (probe if probe != "" else "(not run: the driver chosen is not Vulkan, a renderer named on the command line, or no native library)")
	# Round 891: the graphics chip's default (native/src/gpu_choice.rs), Windows only.
	if OS.get_environment(GPU_ENV_DECISION) != "":
		line += " machine_default_driver=%s gpu_profile=%s gpu_decision=\"%s\"" % [default_driver(),
			OS.get_environment(GPU_ENV_PROFILE) if OS.get_environment(GPU_ENV_PROFILE) != "" else "(none)", OS.get_environment(GPU_ENV_DECISION)]
	if not here:
		line += " override=(not read by a source run)"
		print(line)
		return line
	line += " override=%s chosen=%s chosen_driver=%s" % [path, current if current != "" else "(none)", current_driver if current_driver != "" else "(none)"]
	# Round 889: config.yaml's display.graphics_api, as display.renderer below.
	var write_driver := driver_boot_decision(driver_word, current_driver)
	if write_driver != "":
		var derr := choose_driver(write_driver, path)
		if derr == OK:
			line += " -> recorded driver %s for the next start" % write_driver
		else:
			line += " -> could NOT record driver %s in %s (error %d)" % [write_driver, path, derr]
	line += " render_thread=%s" % ("separate" if FrameSplit.render_threaded() else "main")
	var write := boot_decision(config_word, running(), current)
	# Round 760: a Compatibility choice recorded before the thread key existed
	# gets it now (the next start runs the default thread).
	if write == "" and current == COMPATIBILITY and not _has_thread_key(path):
		write = COMPATIBILITY
	if write != "":
		var err := choose(write, path)
		if err == OK:
			line += " -> recorded %s for the next start" % write
		else:
			# A folder the game cannot write (Program Files): the choice is not
			# kept, and the next plain start asks the native fall back again.
			line += " -> could NOT record %s in %s (error %d: is the game's folder writable?); the next start decides again" % [write, path, err]
	# Round 760's review, F1: Compatibility running on the separate render
	# thread -- the first start after the update from 4.2.2 (override.cfg had
	# no thread key yet, and the project's setting is read in Main::setup,
	# before any script), Godot's own GL fall-back, or a GL start without the
	# native library's probe. That combination crashed 3 of 5 crowd boots
	# (round 760). Restart once, now, before any world loads, on the default
	# thread; the marker in the environment stops a second restart.
	if gl_restart_needed(running(), FrameSplit.render_threaded(), OS.get_environment(GL_RESTART_ENV)):
		var args := gl_restart_args(OS.get_cmdline_args(), OS.get_cmdline_user_args())
		OS.set_environment(GL_RESTART_ENV, "1")
		OS.set_restart_on_exit(true, args)
		restarting = true
		line += " -> Compatibility on the separate render thread: restarting once with %s" % " ".join(args)
		var loop := Engine.get_main_loop() as SceneTree
		if loop != null:
			loop.quit()
	elif running() == COMPATIBILITY and FrameSplit.render_threaded():
		line += " -> still on the separate render thread after the restart (%s set): going on" % GL_RESTART_ENV
	print(line)
	return line

## Round 760's review, F1: the marker a restart onto the default render thread
## leaves in the environment (the restarted process inherits it).
const GL_RESTART_ENV := "OPENSRO_GL_SAFE_RESTART"
## Set when apply_at_boot has asked for that restart: Boot goes no further.
static var restarting := false

## Whether this start must restart onto the default render thread: GL
## Compatibility on the separate one, and not already restarted. Pure.
static func gl_restart_needed(running_now: String, threaded: bool, marker: String) -> bool:
	return running_now == COMPATIBILITY and threaded and marker == ""

## The restart's arguments: the GL driver and the default thread, then this
## start's own, less any renderer or thread flag of its own, and its user
## arguments after `--`. Pure.
static func gl_restart_args(args: PackedStringArray, user_args: PackedStringArray) -> PackedStringArray:
	var out := PackedStringArray(["--rendering-driver", "opengl3", "--render-thread", "safe"])
	var i := 0
	while i < args.size():
		var a := args[i]
		if a in ["--rendering-driver", "--rendering-method", "--render-thread"]:
			i += 2
			continue
		if a.begins_with("--rendering-driver=") or a.begins_with("--rendering-method=") or a.begins_with("--render-thread="):
			i += 1
			continue
		if a == "--" or a == "++":
			break
		out.append(a)
		i += 1
	if not user_args.is_empty():
		out.append("--")
		out.append_array(user_args)
	return out
