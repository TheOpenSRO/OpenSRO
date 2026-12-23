extends Control
class_name ArenaClock

## Round 1040: the match clock (CIFTimerWnd, GDR_TIMER_WND, READ c:0x5664c0,
## c:0x5665d0): minutes and seconds in timer_<n>.ddj digits (iftimerwnd.txt), each second; the
## last minute in red, with countdown.wav at every tenth second of it. Its
## place is ginterface.txt's.

const REGISTRY := "GDR_TIMER_WND"
const SOUND := "prim\\snd\\ui\\countdown.wav"
const RED_FROM_MS := 60000
## The digits' places in the layout: tens and units of the minutes, colon, tens
## and units of the seconds (Create's records 1..5).
static var DIGIT_X := [0.0, 25.0, 60.0, 85.0]
const COLON := Vector2(50.0, 6.0)

signal sounded

var end_ms := 0
var running := false
var _digits: Array[TextureRect] = []
var _colon: TextureRect
var _shown := -1
var _textures := {}

func build(b: UiBuilder) -> bool:
	if b == null:
		return false
	name = "ArenaClock"
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	for i in 10:
		_textures[i] = b.load_texture("interface\\timer\\timer_%d.ddj" % i)
	for x in DIGIT_X:
		_digits.append(_cell(x, null))
	_colon = _cell(COLON.x, b.load_texture("interface\\timer\\timer.ddj"))
	_colon.position.y = COLON.y
	visible = false
	return true

func _cell(x: float, tex: Texture2D) -> TextureRect:
	var t := TextureRect.new()
	t.position = Vector2(x, 0)
	t.texture = tex
	t.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(t)
	return t

## Starts at `left_ms` before the end, at `now_ms`.
func start(left_ms: int, now_ms: int) -> void:
	end_ms = now_ms + maxi(left_ms, 0)
	running = true
	visible = true
	_shown = -1
	tick(now_ms)

func stop() -> void:
	running = false
	visible = false

func _process(_delta: float) -> void:
	if running:
		tick(Time.get_ticks_msec())

func tick(now_ms: int) -> void:
	var left := maxi(end_ms - now_ms, 0)
	var s := left / 1000
	if s == _shown:
		return
	_shown = s
	var m := mini(s / 60, 99)
	var v := [m / 10, m % 10, (s % 60) / 10, s % 10]
	var tint := Color.RED if left < RED_FROM_MS else Color.WHITE
	for i in 4:
		_digits[i].texture = _textures[v[i]]
		_digits[i].modulate = tint
	_colon.modulate = tint
	if s > 0 and s < 60 and s % 10 == 0:
		sounded.emit()

## What it shows now ("04:05").
func shown() -> String:
	return "%02d:%02d" % [mini(_shown / 60, 99), _shown % 60] if _shown >= 0 else ""
