class_name StartWindow
extends CanvasLayer

## The small window the client opens with, until the title's scene is loaded
## (round 1324). READ (sro_client.exe, FUN around 0x10119e1 and the frame
## function 0x1011c90):
## - the client's window is a WS_POPUP (0x82000000 at 0x72c027: no frame) and
##   is set to 0x190 x 0x94 (400 x 148), centred on the desktop;
## - it shows Media.pk2's interface\loading\start_loading_%02d.ddj: all ten are
##   loaded first, picture 1 is shown, and once more than 2000 ms (0x7d0)
##   have gone by the next one, 1 again after 10;
## - the client's tables and regions load on another thread meanwhile; when
##   that is done the window gets the game's size and the title begins.
##
## Here the title's whole scene is what it waits for (TitleIntro), which a 2D
## still covered before. The pictures are the player's own (Media.pk2);
## nothing of them ships. Those that are missing or damaged are left out, and
## without a single good one it is OWN_PICTURE, drawn for this project. A
## server's own come before them: every picture in setting/start_window, in the
## order of their names, and `startWindow:` in setting/config.yaml for the size
## and the seconds each is shown (ClientConfig). OURS: on a screen scaled by the system the window is
## that much larger; a click or a key does nothing while it is up.
##
## Only an exported game opens like this: project.godot gives those builds the
## small frameless window from the first moment ("template" settings), with
## Godot's own start picture off. A start with --resolution, a headless one and
## one from the editor's binary keep their window; TRUESRO_QA_START_WINDOW=1
## shows it there too.

signal finished

const SIZE := Vector2i(400, 148)
const PICTURES := 10
const PICTURE_PATH := "interface\\loading\\start_loading_%02d.ddj"
const NEXT_MS := 2000
const SERVER_DIR := "start_window"
const SERVER_TYPES := ["png", "jpg", "jpeg", "webp"]
const SERVER_MAX_PICTURES := 20
const SERVER_MAX_BYTES := 8 * 1024 * 1024
const OWN_PICTURE := "res://start_window.png"
## OURS: the game is never held back by this window for longer, whatever
## the loading does (TitleIntro gives up after 30 s and 60 s itself).
const LIMIT_MS := 100000

static var _current: StartWindow = null
static var _was_small := false

var _pictures: Array[Texture2D] = []
var _picture: TextureRect
var _next_ms := NEXT_MS
var _shown := 1
var _shown_ms := 0
var _started_ms := 0
var _apply := Callable()

## Whether the game's window follows a small one and needs a size of its own.
static func was_small() -> bool:
	return _was_small

static func active() -> bool:
	return _current != null

## Whether the process came up in the small window.
static func wanted(window_size: Vector2i, display: String, qa: String) -> bool:
	return display != "headless" and (window_size == SIZE or qa == "1")

## Opens it when this start has one. `apply` gives the window its real size
## and frame; without a small window it runs now.
static func open(root: Window, media: Pk2Reader, config: ClientConfig, apply: Callable) -> void:
	if not wanted(root.size, DisplayServer.get_name(), OS.get_environment("TRUESRO_QA_START_WINDOW")):
		root.borderless = false
		apply.call()
		return
	var w := StartWindow.new()
	w.name = "StartWindow"
	w.layer = 128
	w._apply = apply
	_current = w
	_was_small = true
	w._pictures = server_pictures(ClientConfig.setting_dir().path_join(SERVER_DIR))
	if config.start_window_seconds > 0.0:
		w._next_ms = roundi(config.start_window_seconds * 1000.0)
	if w._pictures.is_empty():
		w._pictures = pictures(func(path: String) -> PackedByteArray:
			var entry := ObjectLoader.find_file(media, path) if media != null else null
			return media.read_file(entry) if entry != null else PackedByteArray())
	w._place(root, config.start_window_size if config.start_window_size != Vector2i.ZERO else SIZE)
	w.add_child(FrontEndUi.ground(Color.BLACK))
	w._picture = TextureRect.new()
	w._picture.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	w._picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	w._picture.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_COVERED
	w._picture.texture = w._pictures[0]
	w.add_child(w._picture)
	w._started_ms = Time.get_ticks_msec()
	w._shown_ms = w._started_ms
	root.add_child.call_deferred(w)
	print("StartWindow: up at %d ms, %s, %d picture(s)" % [w._started_ms, str(root.size), w._pictures.size()])

## The pictures to show, never none. `read` gives a file's bytes by its path in
## the archive, empty when it is not there.
static func pictures(read: Callable) -> Array[Texture2D]:
	var out: Array[Texture2D] = []
	for i in range(1, PICTURES + 1):
		var texture := picture_of(read.call(PICTURE_PATH % i))
		if texture != null:
			out.append(texture)
	if out.is_empty():
		print("StartWindow: no loading picture in the archive that can be read -- our own instead")
		out.append(load(OWN_PICTURE) as Texture2D)
	return out

## The server's own pictures in `dir`, in the order of their names.
static func server_pictures(dir: String) -> Array[Texture2D]:
	var out: Array[Texture2D] = []
	if not DirAccess.dir_exists_absolute(dir):
		return out
	var files := Array(DirAccess.get_files_at(dir)).filter(func(f: String) -> bool: return f.get_extension().to_lower() in SERVER_TYPES)
	files.sort_custom(func(a: String, b: String) -> bool: return a.naturalnocasecmp_to(b) < 0)
	for file in files.slice(0, SERVER_MAX_PICTURES):
		var path := dir.path_join(file)
		var f := FileAccess.open(path, FileAccess.READ)
		var image: Image = Image.load_from_file(path) if f != null and f.get_length() <= SERVER_MAX_BYTES else null
		if image == null or image.is_empty():
			print("StartWindow: %s cannot be read as a picture, or is over %d MB -- left out" % [path, SERVER_MAX_BYTES / 1048576])
			continue
		out.append(ImageTexture.create_from_image(image))
	return out

## A picture file's texture, or null: absent, damaged, or cut short.
static func picture_of(bytes: PackedByteArray) -> Texture2D:
	if bytes.is_empty():
		return null
	var parsed := DdjReader.parse(bytes)
	if parsed == null:
		return null
	var texture := DdjReader.to_texture(parsed)
	return texture if texture != null and texture.get_width() > 1 and texture.get_height() > 1 else null

## The game can be shown: the window gets its real size. A no-op without one.
static func finish(why: String) -> void:
	var w := _current
	if w == null:
		return
	_current = null
	print("StartWindow: closed after %d ms (%s)" % [Time.get_ticks_msec() - w._started_ms, why])
	w._apply.call()
	w.finished.emit()
	w.queue_free()

## Runs `what` once the game is shown: now, when there is no small window.
static func after(what: Callable) -> void:
	if _current == null:
		what.call()
	else:
		_current.finished.connect(what, CONNECT_ONE_SHOT)

func _place(root: Window, wanted_size: Vector2i) -> void:
	root.borderless = true
	root.content_scale_factor = 1.0
	var screen := DisplayServer.window_get_current_screen(root.get_window_id())
	var size := Vector2i((Vector2(wanted_size) * system_scale(DisplayServer.screen_get_scale(screen), DisplayServer.screen_get_dpi(screen))).round())
	var area := Rect2i(DisplayServer.screen_get_position(screen), DisplayServer.screen_get_size(screen))
	root.size = size
	root.position = area.position + (area.size - size) / 2

## The system's scaling of a screen: what it says, else its dots per inch over
## 96 (Windows), in quarter steps, never under 1.
static func system_scale(said: float, dpi: int) -> float:
	var s := said if said > 1.0 else dpi / 96.0
	return clampf(snappedf(s, 0.25), 1.0, 4.0)

func _process(_delta: float) -> void:
	var now := Time.get_ticks_msec()
	if now > _shown_ms + _next_ms and _pictures.size() > 1:
		_shown_ms = now
		_shown = next_picture(_shown, _pictures.size())
		_picture.texture = _pictures[_shown - 1]
	if now > _started_ms + LIMIT_MS:
		finish("the loading took too long")

static func next_picture(shown: int, count: int) -> int:
	return shown + 1 if shown < count else 1

func _input(event: InputEvent) -> void:
	if event is InputEventKey or event is InputEventMouseButton:
		get_viewport().set_input_as_handled()
