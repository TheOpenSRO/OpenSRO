extends Node
class_name BlackViewCheck

## Round 933 (OURS): notices a black 3D view and tells the player how to get
## a picture.
##
## A player's AMD RX 5700 XT on a recent driver drew the whole 3D view black
## under Forward+ on Vulkan while the UI drew; under DirectX 12 the picture
## came and then the driver removed the device (DXGI_ERROR_DEVICE_REMOVED)
## mid-session; under Compatibility (OpenGL) it was fine. The client logged no
## error on Vulkan, and /groundprobe's box (GroundProbe.FRAME_BOX) read a median
## of 0. Upstream knows it (Godot issue #109378, Forward+ on RDNA1/2 after a
## driver update). The game cannot fix a driver; it can notice and say which
## renderer works.
##
## **What it does, once per process.** World3D arms it when the first world
## entry has loaded (its loading screen down, the grid in). FIRST_DELAY_S
## later it reads the frame back (the root viewport: the 3D view with the HUD
## over it) and measures two boxes clear of the HUD: GroundProbe.FRAME_BOX
## (the ground under the player at the default camera) and MIDDLE_BOX (the
## player and what is behind them). A sampled pixel is "dark" when its
## brightest channel is at most DARK_MAX (of 255). A frame is black when at
## least BLACK_SHARE of both boxes is dark; the view is black when SAMPLES
## frames, SAMPLE_GAP_S apart, all are. The first frame that is not black ends
## it: a normal start reads ONE frame back, a few seconds after entry, and
## never again in that process. A loading screen, a dead camera or a window
## that is not drawn postpones a sample (World3D's can_sample), never counts.
##
## The thresholds are this client's own, chosen to sit far below any real
## scene (round 933's MEASURED table in docs/WORLD_ISSUES.md: night, a cave and
## the towns all read well above them) and right at the black the player's
## card drew (median 0).
##
## **What it says.** A black verdict under Forward+ puts a system line up
## naming the fix (Option > Video > Renderer (on restart) > Compatibility)
## and a confirm box offering to record it for the next start. Nothing is
## switched without the player's Yes; Yes records it through RendererChoice
## (override.cfg, the same record the Option window writes), and the Option
## window's Renderer row puts Forward+ back. Under Compatibility nothing is
## offered: it is already the advice.
##
## **The DirectX 12 device removed** happens mid-session, after which the
## game draws nothing more, so it cannot be told then. Godot logs it as an
## error carrying the HRESULT (0x887a0005; the D3D12 driver formats every
## failed call's HRESULT into its message: drivers/d3d12/
## rendering_device_driver_d3d12.cpp, 4.8-stable, READ) and Vulkan as "Vulkan
## device was lost" (drivers/vulkan/rendering_device_driver_vulkan.cpp,
## READ). Godot keeps the previous session's log as
## `opensro<date>T<time>.log` beside the new one (core/io/logger.cpp,
## RotatedFileLogger::rotate_file, READ), so at the same moment this reads that
## file's tail once and, when it finds one of DEVICE_PATTERNS, gives the same
## advice. Lines of its own (PREFIX) are skipped.
##
## QA (the render box has no such driver): OPENSRO_QA_BLACKVIEW=force takes
## the black verdict whatever the frames say (they are still measured and
## logged); =measure:<seconds> measures a frame every <seconds>, logs it and
## acts on nothing (for the MEASURED table); OPENSRO_QA_PREV_LOG=<file> reads
## that file as the previous session's log.

const PREFIX := "BLACKVIEW"
## The ground under the player: /groundprobe's box (GroundProbe.FRAME_BOX,
## rounds 579/598), clear of the underbar and the chat window at the default
## camera. Written out, not referenced: GroundProbe pulls in the debug panel
## and the network autoloads, which a headless suite does not have.
const GROUND_BOX := Rect2(0.35, 0.60, 0.45, 0.24)
## The player's body and what stands behind it: the same width, from 30% to
## 55% of the height (above the ground box, below the top bar's windows). Our
## choice.
const MIDDLE_BOX := Rect2(0.35, 0.30, 0.45, 0.25)
## Every SAMPLE_STRIDE-th pixel in x and y (1280x720: 1,560 + 1,620 samples).
const SAMPLE_STRIDE := 8
## A pixel is dark when max(r, g, b) <= DARK_MAX: black, with room for the
## debanding dither. Our cut. MEASURED (round 933, the render box, 1280x720):
## the darkest night a player can set (midnight, Night Darkness Dark,
## Brightness Very Dark, Jangan) has 3.2% of the ground box and 1.8% of the
## middle box at <= 2 (92% / 70% at <= 8, which is why the cut is not 8); a
## cave (the Donwhang cave's entry, the same settings) 24% / 3%.
const DARK_MAX := 2
## A box is black when at least this share of its samples is dark: the
## player's name plate or a stray HUD tooltip in the box stays under 2%. Our cut.
const BLACK_SHARE := 0.98
## Frames that must all be black, and the time between them (s).
const SAMPLES := 3
const SAMPLE_GAP_S := 1.0
## Time after the first world entry finished loading before the first sample (s).
const FIRST_DELAY_S := 3.0
## How long a postponed sample may wait for the view (s) before the check gives up.
const MAX_WAIT_S := 120.0
## Bytes of the previous session's log read (its tail).
const LOG_TAIL_BYTES := 512 * 1024
## [key, text searched for, case-insensitively] for the previous session's log.
const DEVICE_PATTERNS := [
	["d3d12_device_removed", "887a0005"],
	["d3d12_device_hung", "887a0006"],
	["d3d12_device_reset", "887a0007"],
	["d3d12_device_removed", "dxgi_error_device_removed"],
	["d3d12_device_hung", "dxgi_error_device_hung"],
	["vulkan_device_lost", "vulkan device was lost"],
	["vulkan_device_lost", "vk_error_device_lost"],
]
const LOG_DIR := "user://logs"
const LOG_BASE := "opensro"

## The advice kinds (finished's "advice").
const ADVICE_BLACK := "black_view"
const ADVICE_DEVICE := "device_lost"

## What the box and the system lines say (OURS). The box is MsgBoxInif's
## RENDERER_ADVICE: three lines, Yes / No.
const BOX_LINES := {
	ADVICE_BLACK: ["The 3D view is drawing black on this graphics card and driver.",
		"The Compatibility renderer (OpenGL) usually draws it correctly.",
		"Use it from the next start? (Option > Video switches it back.)"],
	ADVICE_DEVICE: ["Last time the graphics driver stopped the game (device removed).",
		"The Compatibility renderer (OpenGL) usually avoids that.",
		"Use it from the next start? (Option > Video switches it back.)"],
}
const ROUTE := "Option > Video > Renderer (on restart) > Compatibility, Apply, then restart the game"
const NOTICE_LINES := {
	ADVICE_BLACK: "The 3D view looks black: this graphics driver does not draw the Forward+ renderer here. Fix: " + ROUTE + ".",
	ADVICE_DEVICE: "The graphics driver stopped the game last time (device removed). Fix: " + ROUTE + ".",
}
const NO_LINE := "To switch later: " + ROUTE + "."
const YES_LINE := "Renderer: Compatibility from the next start -- restart the game to use it. To go back: Option > Video > Renderer (on restart) > Forward+."

## Emitted once with the result: verdict ("black", "not_black", "gave_up",
## "measure"), advice (ADVICE_* or ""), the samples, the log line.
signal finished(result: Dictionary)

## Set when this process has run the check (statics outlive a World3D).
static var ran_in_process := false

## World3D's: whether the view can be sampled now (in the tree, no loading
## screen, the entry loaded). Unset: always.
var can_sample: Callable
## Tests: returns the Image to measure instead of the root viewport's.
var image_source: Callable
## Tests: the previous session's log path ("" = previous_log_path()).
var prev_log := ""
## Tests: time between samples and before the first (s).
var first_delay := FIRST_DELAY_S
var sample_gap := SAMPLE_GAP_S
## OPENSRO_QA_BLACKVIEW.
var qa := OS.get_environment("OPENSRO_QA_BLACKVIEW")

## Whether World3D should arm one now: not yet run in this process, and
## something is drawn (a headless run draws nothing).
static func should_arm() -> bool:
	if OS.get_environment("OPENSRO_QA_BLACKVIEW").begins_with("measure"):
		return not ran_in_process
	return not ran_in_process and DisplayServer.get_name() != "headless"

# --- The frame -------------------------------------------------------------------

## The statistics of `rect` (fractions of the image) of an RGB8 or RGBA8
## image: samples, dark (the share with max channel <= DARK_MAX), mean, p50
## and p95 of the max channel (0-255).
static func box_stats(img: Image, rect: Rect2, stride: int = SAMPLE_STRIDE) -> Dictionary:
	var bpp := 4 if img.get_format() == Image.FORMAT_RGBA8 else 3
	var w := img.get_width()
	var h := img.get_height()
	var data := img.get_data()
	var hist := PackedInt32Array()
	hist.resize(256)
	var n := 0
	var dark := 0
	var sum := 0
	for y in range(int(h * rect.position.y), int(h * rect.end.y), stride):
		var row := y * w * bpp
		for x in range(int(w * rect.position.x), int(w * rect.end.x), stride):
			var o := row + x * bpp
			var hi: int = maxi(data[o], maxi(data[o + 1], data[o + 2]))
			hist[hi] += 1
			sum += hi
			n += 1
			if hi <= DARK_MAX:
				dark += 1
	var d := float(maxi(n, 1))
	return {"samples": n, "dark": dark / d, "mean": sum / d,
		"p50": _percentile(hist, n, 0.5), "p95": _percentile(hist, n, 0.95)}

static func _percentile(hist: PackedInt32Array, total: int, q: float) -> int:
	if total <= 0:
		return -1
	var want := maxi(int(ceil(q * total)), 1)
	var acc := 0
	for v in range(256):
		acc += hist[v]
		if acc >= want:
			return v
	return 255

## One frame measured: ok, size, ground and middle (box_stats), black.
static func measure(img: Image) -> Dictionary:
	if img == null or img.is_empty():
		return {"ok": false, "why": "no image", "black": false}
	var rgb := img
	if img.is_compressed() or not (img.get_format() in [Image.FORMAT_RGB8, Image.FORMAT_RGBA8]):
		rgb = img.duplicate() as Image
		if rgb.is_compressed():
			rgb.decompress()
		rgb.convert(Image.FORMAT_RGB8)
	var g := box_stats(rgb, GROUND_BOX)
	var m := box_stats(rgb, MIDDLE_BOX)
	if int(g["samples"]) == 0 or int(m["samples"]) == 0:
		return {"ok": false, "why": "empty box (%dx%d image)" % [rgb.get_width(), rgb.get_height()], "black": false}
	var out := {"ok": true, "size": "%dx%d" % [rgb.get_width(), rgb.get_height()], "ground": g, "middle": m}
	out["black"] = is_black(out)
	return out

## A measured frame is black: both boxes at least BLACK_SHARE dark.
static func is_black(m: Dictionary) -> bool:
	if not m.get("ok", false):
		return false
	return float(m["ground"]["dark"]) >= BLACK_SHARE and float(m["middle"]["dark"]) >= BLACK_SHARE

## The view is black: SAMPLES frames measured, every one black.
static func verdict(samples: Array) -> bool:
	if samples.size() < SAMPLES:
		return false
	for s in samples:
		if not is_black(s):
			return false
	return true

## One sample as key=value text for the log.
static func sample_text(m: Dictionary) -> String:
	if not m.get("ok", false):
		return "unavailable (%s)" % m.get("why", "?")
	var g: Dictionary = m["ground"]
	var md: Dictionary = m["middle"]
	return "size=%s ground dark=%.3f mean=%.1f p50/p95=%d/%d middle dark=%.3f mean=%.1f p50/p95=%d/%d black=%s" % [
		m["size"], g["dark"], g["mean"], g["p50"], g["p95"], md["dark"], md["mean"], md["p50"], md["p95"], str(m["black"])]

# --- The previous session's log ---------------------------------------------------

## The newest `opensro<date>T<time>.log` in `dir` (Godot's rotated copy of
## the previous session's log), or "".
static func previous_log_path(dir: String = LOG_DIR, base: String = LOG_BASE) -> String:
	var da := DirAccess.open(dir)
	if da == null:
		return ""
	var best := ""
	for f in da.get_files():
		if f.begins_with(base) and f.get_extension() == "log" and f != base + ".log" and f > best:
			best = f
	return dir.path_join(best) if best != "" else ""

## The last `bytes` of the file at `path` ("" when it cannot be read).
static func read_tail(path: String, bytes: int = LOG_TAIL_BYTES) -> String:
	var f := FileAccess.open(path, FileAccess.READ)
	if f == null:
		return ""
	var size := f.get_length()
	if size > bytes:
		f.seek(size - bytes)
	var text := f.get_buffer(mini(size, bytes)).get_string_from_utf8()
	f.close()
	return text

## The first device loss in `text` (a log), as [key, line], or [] for none.
## Our own lines (PREFIX) never count.
static func find_device_loss(text: String) -> Array:
	for line in text.split("\n", false):
		if line.contains(PREFIX):
			continue
		var low := line.to_lower()
		for p in DEVICE_PATTERNS:
			if low.contains(String(p[1])):
				return [String(p[0]), line.strip_edges().left(200)]
	return []

# --- The advice ---------------------------------------------------------------------

## What to offer: ADVICE_BLACK for a black view, else ADVICE_DEVICE for a
## device loss in the previous session, else "" -- and "" whenever the
## renderer running is not Forward+ (Compatibility is the advice itself).
static func advice_for(black: bool, device_loss: String, running: String) -> String:
	if running != RendererChoice.FORWARD_PLUS:
		return ""
	if black:
		return ADVICE_BLACK
	if device_loss != "":
		return ADVICE_DEVICE
	return ""

## The player's Yes: Compatibility recorded for the next start (RendererChoice,
## the record the Option window keeps). Returns the system line.
static func record_compatibility(path: String = "") -> String:
	if path == "" and not RendererChoice.applies_here():
		return "Renderer: a game run from source does not read the renderer choice; start it with --rendering-driver opengl3."
	var p := path if path != "" else RendererChoice.override_path()
	var err := RendererChoice.choose(RendererChoice.COMPATIBILITY, p)
	if err != OK:
		return "Renderer: could not record Compatibility for the next start (%s, error %d) -- the game's folder may be read-only. Start the game with the Compatibility launcher (opensro-compatibility) instead." % [p, err]
	return YES_LINE

# --- The run ---------------------------------------------------------------------

func _grab() -> Image:
	if image_source.is_valid():
		return image_source.call()
	var vp := get_viewport()
	if vp == null or vp.get_texture() == null:
		return null
	return vp.get_texture().get_image()

func _sample() -> Dictionary:
	var t0 := Time.get_ticks_usec()
	var img := _grab()
	var t1 := Time.get_ticks_usec()
	var m := measure(img)
	m["readback_us"] = t1 - t0
	m["measure_us"] = Time.get_ticks_usec() - t1
	m["frame"] = Engine.get_frames_drawn()
	return m

func _ready_to_sample() -> bool:
	if DisplayServer.get_name() != "headless" and DisplayServer.window_get_mode() == DisplayServer.WINDOW_MODE_MINIMIZED:
		return false
	return not can_sample.is_valid() or bool(can_sample.call())

func _wait(seconds: float) -> void:
	await get_tree().create_timer(seconds, false).timeout

## The check (a coroutine; World3D does not await it). Emits finished once.
func run() -> void:
	ran_in_process = true
	if not is_inside_tree():
		await tree_entered
	if qa.begins_with("measure"):
		_measure_forever(maxf(float(qa.get_slice(":", 1)) if qa.contains(":") else 2.0, 0.25))
		return
	await _wait(first_delay)
	var samples: Array = []
	var waited := 0.0
	var forced := qa == "force"
	var gave_up := false
	while samples.size() < SAMPLES:
		if not is_inside_tree():
			return
		if not _ready_to_sample():
			if waited >= MAX_WAIT_S:
				gave_up = true
				break
			waited += 0.5
			await _wait(0.5)
			continue
		var m := _sample()
		samples.append(m)
		print("%s sample %d: frame=%d %s readback_us=%d measure_us=%d" % [PREFIX, samples.size(), m["frame"],
			sample_text(m), m["readback_us"], m["measure_us"]])
		# A frame that is not black ends it (one read-back on a normal start).
		if not m.get("black", false) and not forced:
			break
		if samples.size() < SAMPLES:
			await _wait(sample_gap)
	if not is_inside_tree():
		return
	var black := forced or verdict(samples)
	var verdict_word := "black" if black else ("gave_up" if gave_up else "not_black")
	var prev := prev_log if prev_log != "" else OS.get_environment("OPENSRO_QA_PREV_LOG")
	if prev == "":
		prev = previous_log_path()
	var loss := find_device_loss(read_tail(prev)) if prev != "" else []
	var running := RendererChoice.running()
	var advice := advice_for(black, str(loss[0]) if not loss.is_empty() else "", running)
	# Round 579's note (GroundProbe.renderer_fields): the driver version is a
	# WMI query of up to 5 s on Windows' main thread, so it is asked only
	# when there is something to report.
	var driver_info := "(not queried: nothing to report)"
	if advice != "" or black:
		driver_info = " / ".join(PackedStringArray(OS.get_video_adapter_driver_info()))
	var readbacks: Array = []
	for s in samples:
		readbacks.append(int(s.get("readback_us", -1)))
	var line := "%s: verdict=%s%s samples=%d renderer=%s driver=%s adapter=\"%s\" vendor=\"%s\" api=\"%s\" driver_info=\"%s\" thresholds=dark<=%d share>=%.2f x%d readback_us=%s waited_s=%.1f prev_log=\"%s\" device_loss=%s advice=%s" % [
		PREFIX, verdict_word, " (forced by OPENSRO_QA_BLACKVIEW)" if forced else "", samples.size(), running,
		RendererChoice.running_driver(), RenderingServer.get_video_adapter_name(), RenderingServer.get_video_adapter_vendor(),
		RenderingServer.get_video_adapter_api_version(), driver_info, DARK_MAX, BLACK_SHARE, SAMPLES, str(readbacks), waited,
		prev.get_file() if prev != "" else "(none)", "%s (%s)" % [loss[0], loss[1]] if not loss.is_empty() else "none",
		advice if advice != "" else "none"]
	print(line)
	finished.emit({"verdict": verdict_word, "advice": advice, "samples": samples, "line": line})

## OPENSRO_QA_BLACKVIEW=measure:<s>: a sample every <s> seconds, logged, never acted on.
func _measure_forever(every: float) -> void:
	var n := 0
	while is_inside_tree():
		await _wait(every)
		if not is_inside_tree():
			return
		if not _ready_to_sample():
			continue
		n += 1
		var m := _sample()
		print("%s measure %d: frame=%d %s readback_us=%d measure_us=%d" % [PREFIX, n, m["frame"], sample_text(m),
			m["readback_us"], m["measure_us"]])
