extends RefCounted

## Round 1165: the camera's turn to a target (READ CCameraSlid, c:0x4deac0 and
## c:0x4dedd0, asked for by c:0x77b7d0): the yaw to the line from the player to
## the target by the shorter way, the pitch to 0.2618, both at an even speed.
## Each step is 6 / (5 x n) of the way; INFERRED that n is the frames a second,
## which makes every turn 5/6 s long, whatever its angle.

const PITCH := 0.2617994
const SECONDS := 5.0 / 6.0

## Radians still to go: (yaw, pitch), and a second's part of them.
var left := Vector2.ZERO
var speed := Vector2.ZERO

func start(yaw_by: float, pitch_by: float) -> void:
	left = Vector2(wrapf(yaw_by, -PI, PI), pitch_by)
	speed = left / SECONDS

func stop() -> void:
	left = Vector2.ZERO

func active() -> bool:
	return left != Vector2.ZERO

## The turn of this frame.
func step(delta: float) -> Vector2:
	var by := speed * delta
	if absf(by.x) >= absf(left.x):
		by.x = left.x
	if absf(by.y) >= absf(left.y):
		by.y = left.y
	left -= by
	return by

## The yaw from looking along `forward` to looking along `to`.
static func yaw_between(forward: Vector3, to: Vector3) -> float:
	return wrapf(atan2(to.x, to.z) - atan2(forward.x, forward.z), -PI, PI)
