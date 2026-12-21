extends Node

## A trackpad's two-finger scroll and pinch as mouse wheel steps (OURS). On
## macOS a trackpad's scroll reaches the game as InputEventPanGesture and a
## pinch as InputEventMagnifyGesture, never as a wheel button, so nothing that
## reads the wheel -- the camera's zoom, every scrolling list -- answered it.
## Each gesture is turned into wheel presses at the same place, through the
## same input path a mouse's wheel takes. A mouse's wheel is not touched.

## Scroll distance for one wheel step, in the gesture's own units.
const PAN_STEP := 1.0
## Pinch for one wheel step, as the natural logarithm of the magnification.
const MAGNIFY_STEP := 0.04
## The most wheel steps one gesture event may become.
const MAX_STEPS := 4

var _pan := 0.0
var _magnify := 0.0

## Adds `delta` to what is left over in `carried` and takes whole steps out of
## it: [steps (signed), what is left]. Pure.
static func take(carried: float, delta: float, step: float) -> Array:
	var total := carried + delta
	var steps := int(total / step)
	return [steps, total - float(steps) * step]

func _input(event: InputEvent) -> void:
	var steps := 0
	var at := Vector2.ZERO
	if event is InputEventPanGesture:
		var pan := event as InputEventPanGesture
		at = pan.position
		var r := take(_pan, pan.delta.y, PAN_STEP)
		steps = int(r[0])
		_pan = float(r[1])
	elif event is InputEventMagnifyGesture:
		var mag := event as InputEventMagnifyGesture
		at = mag.position
		# Fingers apart (a factor above 1) is the wheel turned up: closer.
		var r2 := take(_magnify, -log(maxf(mag.factor, 0.01)), MAGNIFY_STEP)
		steps = int(r2[0])
		_magnify = float(r2[1])
	else:
		return
	var viewport := get_viewport()
	var button := MOUSE_BUTTON_WHEEL_DOWN if steps > 0 else MOUSE_BUTTON_WHEEL_UP
	var mods := event as InputEventWithModifiers
	for i in mini(absi(steps), MAX_STEPS):
		for pressed in [true, false]:
			var wheel := InputEventMouseButton.new()
			wheel.button_index = button
			wheel.pressed = pressed
			wheel.factor = 1.0
			wheel.position = at
			wheel.global_position = at
			if mods != null:
				wheel.shift_pressed = mods.shift_pressed
				wheel.ctrl_pressed = mods.ctrl_pressed
				wheel.alt_pressed = mods.alt_pressed
				wheel.meta_pressed = mods.meta_pressed
			viewport.push_input(wheel, true)
	# Last: a nested push_input clears the viewport's handled mark.
	viewport.set_input_as_handled()
