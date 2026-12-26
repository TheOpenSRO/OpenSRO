extends RefCounted
class_name PickRays

## Round 1147: the mouse pick's nine rays (READ c:0x78ee20). They stand 1.6 %
## of the screen's width and height apart around the pointer, in whole pixels.
## Each asks for the nearest object along it. A hit of the middle ray beats the
## outer ones', whatever its distance; among those the nearest wins.
##
## OURS: the outer rays are not cast when the middle one meets something. The
## original lets a nearer outer hit replace a middle one when its object comes
## later in the list, so the result there depends on the order of the list.

const STEP := 0.016

## The outer rays' points, row by row.
static func outer(at: Vector2, view: Vector2) -> PackedVector2Array:
	var out := PackedVector2Array()
	for j in range(-1, 2):
		for i in range(-1, 2):
			if i != 0 or j != 0:
				out.append(Vector2(int(at.x + i * view.x * STEP), int(at.y + j * view.y * STEP)))
	return out

## The point whose ray meets the object picked, `at` itself when none does.
## `distance_at` is Callable(point) -> float: how far along the ray the nearest
## object is, INF for none.
static func point(at: Vector2, view: Vector2, distance_at: Callable) -> Vector2:
	if float(distance_at.call(at)) < INF:
		return at
	var best := at
	var least := INF
	for p in outer(at, view):
		var d := float(distance_at.call(p))
		if d < least:
			least = d
			best = p
	return best
