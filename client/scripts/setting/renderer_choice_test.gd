extends SceneTree

## RendererChoice (round 693): the renderer an install starts with, recorded
## in override.cfg beside the game; config.yaml's display.renderer and the
## Compatibility launcher write it at boot.
##
## `godot4 --headless --path client --script res://scripts/setting/renderer_choice_test.gd`

var _failures := 0
var _dir := ""

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_dir = OS.get_user_data_dir().path_join("renderer_choice_test_%d" % OS.get_process_id())
	DirAccess.make_dir_recursive_absolute(_dir)
	_words()
	_file()
	_decision()
	_config_yaml()
	_godot_reads_it()
	_drivers()
	for f in DirAccess.get_files_at(_dir):
		DirAccess.remove_absolute(_dir.path_join(f))
	DirAccess.remove_absolute(_dir)
	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILURES %d" % _failures)
	quit(1 if _failures > 0 else 0)

func _words() -> void:
	for w in ["forward_plus", "Forward+", " vulkan "]:
		_check(RendererChoice.normalise(w) == RendererChoice.FORWARD_PLUS, "'%s' is Forward+" % w)
	for w in ["compatibility", "GL_Compatibility", "opengl"]:
		_check(RendererChoice.normalise(w) == RendererChoice.COMPATIBILITY, "'%s' is Compatibility" % w)
	for w in ["", "mobile", "d3d12", "fast"]:
		_check(RendererChoice.normalise(w) == "", "'%s' is no renderer" % w)
	_check(RendererChoice.PROJECT_DEFAULT == ProjectSettings.get_setting("rendering/renderer/rendering_method"),
		"PROJECT_DEFAULT is project.godot's own rendering_method (%s)" % ProjectSettings.get_setting("rendering/renderer/rendering_method"))

func _file() -> void:
	var p := _dir.path_join("override.cfg")
	_check(RendererChoice.chosen(p) == "", "no file: nothing chosen")
	_check(RendererChoice.choose(RendererChoice.FORWARD_PLUS, p) == OK and not FileAccess.file_exists(p),
		"choosing the default with no file writes no file")
	_check(RendererChoice.choose(RendererChoice.COMPATIBILITY, p) == OK, "Compatibility is recorded")
	_check(RendererChoice.chosen(p) == RendererChoice.COMPATIBILITY, "and read back")
	var tc := ConfigFile.new()
	tc.load(p)
	_check(int(tc.get_value(RendererChoice.SECTION, RendererChoice.THREAD_KEY, 0)) == RendererChoice.THREAD_SAFE,
		"round 760: Compatibility is recorded with the default render thread (the separate one crashed it)")
	# Round 760's review, F1: the one restart onto the default thread.
	_check(RendererChoice.gl_restart_needed(RendererChoice.COMPATIBILITY, true, ""), "F1: Compatibility on the separate thread restarts")
	_check(not RendererChoice.gl_restart_needed(RendererChoice.COMPATIBILITY, true, "1"), "F1: ... once (the marker set: no loop)")
	_check(not RendererChoice.gl_restart_needed(RendererChoice.COMPATIBILITY, false, ""), "F1: ... not on the default thread")
	_check(not RendererChoice.gl_restart_needed(RendererChoice.FORWARD_PLUS, true, ""), "F1: ... and never Forward+")
	var ra := RendererChoice.gl_restart_args(PackedStringArray(["--rendering-driver", "opengl3", "--verbose", "--render-thread=separate"]), PackedStringArray(["--x=1"]))
	_check(ra == PackedStringArray(["--rendering-driver", "opengl3", "--render-thread", "safe", "--verbose", "--", "--x=1"]),
		"F1: the restart's arguments: GL and the default thread, the start's own less its renderer flags, its user arguments (%s)" % str(ra))
	var text := FileAccess.get_file_as_string(p)
	_check(text.begins_with("; Written by OpenSRO"), "the file says whose it is")
	_check(text.contains("[rendering]") and text.contains("renderer/rendering_method=\"gl_compatibility\""),
		"in the section and key Godot reads: %s" % text.c_escape())
	_check(RendererChoice.choose("mobile", p) == ERR_INVALID_PARAMETER, "only the two renderers are accepted")
	# A tester's own key is kept through both writes.
	var cfg := ConfigFile.new()
	cfg.load(p)
	cfg.set_value("rendering", "shader_compiler/shader_cache/enabled", false)
	cfg.save(p)
	_check(RendererChoice.choose(RendererChoice.FORWARD_PLUS, p) == OK and RendererChoice.chosen(p) == "",
		"choosing the default removes the key")
	cfg = ConfigFile.new()
	_check(cfg.load(p) == OK and cfg.get_value("rendering", "shader_compiler/shader_cache/enabled", true) == false,
		"and keeps the tester's own key")
	cfg.erase_section_key("rendering", "shader_compiler/shader_cache/enabled")
	cfg.save(p)
	RendererChoice.choose(RendererChoice.COMPATIBILITY, p)
	_check(RendererChoice.choose(RendererChoice.FORWARD_PLUS, p) == OK and not FileAccess.file_exists(p),
		"a file left empty is deleted")
	var junk := FileAccess.open(p, FileAccess.WRITE)
	junk.store_string("[rendering]\nrenderer/rendering_method=\"mobile\"\n")
	junk.close()
	_check(RendererChoice.chosen(p) == "", "a value other than the two reads as no choice")
	DirAccess.remove_absolute(p)

func _decision() -> void:
	var F := RendererChoice.FORWARD_PLUS
	var C := RendererChoice.COMPATIBILITY
	var H := "none (headless)"
	# [config word, running, current, expected]
	var cases := [
		["", F, "", ""],                    # Forward+ running, nothing set: nothing written
		["", C, C, ""],                     # a recorded choice stands
		["compatibility", F, "", C],        # the file asks for Compatibility
		["compatibility", C, C, ""],        # already recorded
		["forward_plus", C, C, F],          # the file wins over the record
		["forward_plus", F, "", ""],        # the default needs no record
		["forward_plus", C, "", ""],        # the file wins over the running renderer
		["", C, "", C],                     # running Compatibility (fall back / launcher), first time: recorded
		["", C, F, ""],                     # an explicit Forward+ record is never overwritten by it
		["", H, "", ""],                    # headless runs nothing: nothing written
		["bogus", C, "", C],                # an unusable word is no word
	]
	for c in cases:
		var got := RendererChoice.boot_decision(c[0], c[1], c[2])
		_check(got == c[3], "config '%s', running '%s', current '%s' -> '%s' (got '%s')" % [c[0], c[1], c[2], c[3], got])
	_check(not FileAccess.get_file_as_string("res://scripts/setting/renderer_choice.gd").contains("OS.get_cmdline_args()\n") \
		and not FileAccess.get_file_as_string("res://scripts/setting/renderer_choice.gd").contains("boot_decision(config_word, OS.get_cmdline_args()"),
		"boot never decides from OS.get_cmdline_args() (Godot consumes the renderer flags, round 693's review)")

func _config_yaml() -> void:
	var w := PackedStringArray()
	var c := ClientConfig.from_text("display:\n  renderer: compatibility\n", "config.yaml", w)
	_check(w.is_empty() and c.renderer == RendererChoice.COMPATIBILITY, "display.renderer: compatibility (%s)" % [w])
	w = PackedStringArray()
	c = ClientConfig.from_text("display:\n  renderer: Forward+\n", "config.yaml", w)
	_check(w.is_empty() and c.renderer == RendererChoice.FORWARD_PLUS, "display.renderer: Forward+")
	w = PackedStringArray()
	c = ClientConfig.from_text("display:\n  renderer: d3d12\n  vsync: on\n", "config.yaml", w)
	_check(c.renderer == "" and w.size() == 2, "an unknown renderer and an unknown key warn and are ignored: %s" % [w])
	w = PackedStringArray()
	c = ClientConfig.from_text("global:\n  region: US\n", "config.yaml", w)
	_check(c.renderer == "" and w.is_empty(), "no display section: no renderer")

## The file RendererChoice writes is one Godot itself loads over the project:
## ProjectSettings::_load_settings_text is what reads override.cfg, and
## ConfigFile parses with the same VariantParser (round 581's test says why),
## so the section/key it reads back is the setting's own path.
func _godot_reads_it() -> void:
	var p := _dir.path_join("override.cfg")
	RendererChoice.choose(RendererChoice.COMPATIBILITY, p)
	var cfg := ConfigFile.new()
	_check(cfg.load(p) == OK, "Godot's parser reads the written file")
	var full := "%s/%s" % [RendererChoice.SECTION, RendererChoice.KEY]
	_check(full == "rendering/renderer/rendering_method" and ProjectSettings.has_setting(full),
		"its section/key is the engine's own setting (%s)" % full)
	DirAccess.remove_absolute(p)


## Round 889: the graphics API (RenderingDevice driver) choice.
func _drivers() -> void:
	_check(RendererChoice.offered_drivers("Windows") == ["d3d12", "vulkan"], "Windows offers DirectX 12 (the default, first) and Vulkan")
	_check(RendererChoice.offered_drivers("Linux").is_empty() and RendererChoice.default_driver("Linux") == "", "Linux offers no choice (Vulkan alone)")
	_check(RendererChoice.driver_key("Windows") == "rendering_device/driver.windows" and RendererChoice.driver_key("macOS") == "rendering_device/driver.macos"
		and RendererChoice.driver_key("Linux") == "rendering_device/driver.linuxbsd", "the key is Godot's own feature-tagged one")
	var full := "%s/%s" % [RendererChoice.SECTION, RendererChoice.driver_key("Windows")]
	_check(ProjectSettings.has_setting(full) and str(ProjectSettings.get_setting(full)) == RendererChoice.project_default_driver("Windows"),
		"project.godot's %s is the project's default (%s)" % [full, ProjectSettings.get_setting(full)])
	for w in ["d3d12", "Direct3D 12", "DirectX 12", "DX12", " directx12 "]:
		_check(RendererChoice.normalise_driver(w) == "d3d12", "'%s' is d3d12" % w)
	for w in ["vulkan", "Vulkan", "vk"]:
		_check(RendererChoice.normalise_driver(w) == "vulkan", "'%s' is vulkan" % w)
	for w in ["", "opengl", "forward_plus", "d3d11"]:
		_check(RendererChoice.normalise_driver(w) == "", "'%s' is no driver" % w)
	var p := _dir.path_join("override_driver.cfg")
	_check(RendererChoice.chosen_driver(p, "Windows") == "", "no file: no driver recorded")
	# Round 891: a choice of the default is a choice too -- the key is written, so
	# an Intel Gen9 player's DirectX 12 is never taken for "nothing chosen".
	_check(RendererChoice.choose_driver("d3d12", p, "Windows") == OK and RendererChoice.chosen_driver(p, "Windows") == "d3d12",
		"DirectX 12 chosen is recorded (round 891), not left as the default")
	_check(RendererChoice.forget_driver(p, "Windows") == OK and not FileAccess.file_exists(p), "forgotten: nothing left, the file is deleted")
	_check(RendererChoice.forget_driver(p, "Windows") == OK, "forgetting with no file is fine")
	_check(RendererChoice.choose_driver("metal", p, "Windows") == ERR_INVALID_PARAMETER, "a driver Windows does not offer is refused")
	_check(RendererChoice.choose_driver("vulkan", p, "Linux") == ERR_INVALID_PARAMETER, "Linux records no driver")
	_check(RendererChoice.choose_driver("vulkan", p, "Windows") == OK and RendererChoice.chosen_driver(p, "Windows") == "vulkan", "Vulkan is recorded and read back")
	var text := FileAccess.get_file_as_string(p)
	_check(text.contains("[rendering]") and text.contains("rendering_device/driver.windows=\"vulkan\"") and text.begins_with("; Written by OpenSRO"),
		"as Godot's own key under [rendering], with the header")
	# Alongside a Compatibility choice: both kept, each removed on its own.
	RendererChoice.choose(RendererChoice.COMPATIBILITY, p)
	_check(RendererChoice.chosen(p) == RendererChoice.COMPATIBILITY and RendererChoice.chosen_driver(p, "Windows") == "vulkan", "a renderer choice keeps the driver")
	RendererChoice.choose(RendererChoice.FORWARD_PLUS, p)
	_check(FileAccess.file_exists(p) and RendererChoice.chosen(p) == "" and RendererChoice.chosen_driver(p, "Windows") == "vulkan",
		"Forward+ again removes only the renderer key: the file stays for the driver")
	_check(RendererChoice.choose_driver("d3d12", p, "Windows") == OK and RendererChoice.chosen_driver(p, "Windows") == "d3d12",
		"DirectX 12 again: recorded over Vulkan")
	_check(RendererChoice.forget_driver(p, "Windows") == OK and not FileAccess.file_exists(p), "forgotten: nothing left, the file is deleted")
	# config.yaml's display.graphics_api at boot.
	_check(RendererChoice.driver_boot_decision("vulkan", "", "Windows") == "vulkan", "config asks Vulkan: recorded")
	_check(RendererChoice.driver_boot_decision("vulkan", "vulkan", "Windows") == "", "already recorded: nothing")
	_check(RendererChoice.driver_boot_decision("d3d12", "vulkan", "Windows") == "d3d12", "config asks DirectX 12 over a record: recorded")
	_check(RendererChoice.driver_boot_decision("d3d12", "", "Windows") == "", "the default needs no record")
	_check(RendererChoice.driver_boot_decision("vulkan", "", "Linux") == "", "Linux: the word is ignored")
	_check(RendererChoice.driver_boot_decision("", "vulkan", "Windows") == "", "unset: the record stands")
	var w := PackedStringArray()
	var c := ClientConfig.from_text("display:\n  graphics_api: Vulkan\n", "config.yaml", w)
	_check(w.is_empty() and c.graphics_api == "vulkan", "display.graphics_api: Vulkan (%s)" % [w])
	w = PackedStringArray()
	c = ClientConfig.from_text("display:\n  graphics_api: dx11\n", "config.yaml", w)
	_check(c.graphics_api == "" and w.size() == 1 and str(w[0]).contains("graphics_api"), "a word that is no driver is warned and ignored")
	# Why the driver running is the one running.
	_check(RendererChoice.driver_reason("d3d12", "d3d12", "", "", "") == "the project's default", "d3d12 by default")
	_check(RendererChoice.driver_reason("vulkan", "vulkan", "vulkan", "", "") == "chosen in override.cfg", "vulkan by choice")
	_check(RendererChoice.driver_reason("vulkan", "d3d12", "", "", "").contains("fall back"), "vulkan when d3d12 was asked: a fall back")
	_check(RendererChoice.driver_reason("opengl3", "d3d12", "", RendererChoice.COMPATIBILITY, "").contains("Compatibility renderer chosen"), "OpenGL by choice")
	_check(RendererChoice.driver_reason("opengl3", "", "", "", "fallback to OpenGL: x").contains("probe"), "OpenGL by the Linux probe")
	_check(RendererChoice.driver_reason("vulkan", "", "", "", "") == "the only driver on this platform", "Linux's Vulkan")
	_chip_default()


## Round 891: the graphics chip's default (the native library's OPENSRO_GPU_DRIVER).
func _chip_default() -> void:
	var hd630 := "Intel(R) HD Graphics 630 [8086:5912]"
	_check(RendererChoice.project_default_driver("Windows") == "d3d12" and RendererChoice.project_default_driver("Linux") == "",
		"the project's own defaults: DirectX 12 on Windows, no choice on Linux")
	_check(RendererChoice.default_driver("Windows", "vulkan") == "vulkan", "an Intel Gen9 chip's Vulkan is this machine's default")
	_check(RendererChoice.default_driver("Windows", "") == "d3d12", "no chip rule: the project's DirectX 12")
	_check(RendererChoice.default_driver("Windows", "metal") == "d3d12", "a driver Windows does not offer is ignored")
	_check(RendererChoice.default_driver("Linux", "vulkan") == "", "Linux: no choice whatever the chip")
	var why := RendererChoice.chip_default_reason("vulkan", "Windows", "vulkan", hd630)
	_check(why == "this graphics chip's default: %s starts on Vulkan" % hd630, "the reason names the chip and the driver (%s)" % why)
	_check(RendererChoice.chip_default_reason("d3d12", "Windows", "vulkan", hd630) == "", "DirectX 12 on that chip is no chip default")
	_check(RendererChoice.chip_default_reason("d3d12", "Windows", "", "AMD Radeon Graphics [1002:15bf]") == "", "the project's default needs no chip reason")
	_check(RendererChoice.driver_reason("vulkan", "vulkan", "", "", "ok 1 device(s)", why) == why, "Boot's reason: the chip's default")
	_check(RendererChoice.driver_reason("d3d12", "d3d12", "d3d12", "", "", "") == "chosen in override.cfg", "DirectX 12 recorded on that chip: the player's choice")
	# What the Option window and config.yaml compare against, with the chip rule in
	# force (as the native library leaves it in this process's environment).
	var before := OS.get_environment(RendererChoice.GPU_ENV_DRIVER)
	OS.set_environment(RendererChoice.GPU_ENV_DRIVER, "vulkan")
	_check(RendererChoice.default_driver("Windows") == "vulkan", "the environment's chip driver is read by default")
	_check(RendererChoice.driver_boot_decision("d3d12", "", "Windows") == "d3d12", "config.yaml's DirectX 12 on an Intel Gen9 chip is recorded")
	_check(RendererChoice.driver_boot_decision("vulkan", "", "Windows") == "", "config.yaml's Vulkan there is the machine's default: nothing")
	OS.set_environment(RendererChoice.GPU_ENV_DRIVER, before)
	if before == "":
		OS.unset_environment(RendererChoice.GPU_ENV_DRIVER)
