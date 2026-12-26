class_name EventGuideWatch
extends Node

## Every look, before it asks for a page (the guardian icon's rule, round 1164).
signal looked

## Round 1157: what brings the guide's pages (EventGuide), for the things that
## have no message of their own here. OURS: looked at four times a second where
## the original asks at each of its messages; the pages and their order are the
## same.

const EVERY := 0.25

var guide: EventGuide
## {dead, pos: Vector3, region: Vector2i, orbs, skill_points, hp, max_hp, abnormal,
## items: [[ref id, type ids, code]]}, or empty while there is no body.
var state := Callable()

## The town was chosen in the death box: the next look alive is the return's
## (READ: the flag set at c:0x797e11, asked for at the entry).
var returned := false

var _s := 0.0
var _greeted := false
var _from := Vector3.INF
var _had := {}
var _had_known := false

func _process(delta: float) -> void:
	_s += delta
	if _s >= EVERY:
		_s = 0.0
		looked.emit()
		look()

## A new entry: the first look is the login's.
func restart() -> void:
	_greeted = false
	_from = Vector3.INF
	_had.clear()
	_had_known = false

func look() -> void:
	if guide == null or guide.busy() or not state.is_valid():
		return
	var s: Dictionary = state.call()
	if s.is_empty():
		return
	if not guide.known:
		guide.ask_state()
		return
	if not _greeted:
		_greeted = true
		_from = s["pos"]
		guide.fire(EventGuide.FIRST, [EventGuide.FIRST_LOGIN])
		return
	if returned and not s["dead"]:
		returned = false
		if guide.fire(EventGuide.FIRST, [EventGuide.FIRST_RETURN]) != 0:
			return
	if _from != Vector3.INF and Vector2(s["pos"].x - _from.x, s["pos"].z - _from.z).length() > 1.0:
		_from = Vector3.INF
	if _from == Vector3.INF:
		if guide.fire(EventGuide.FIRST, [EventGuide.FIRST_MOVE]) != 0:
			return
		if EventGuide.is_field(s["region"]) and guide.fire(EventGuide.FIRST, [EventGuide.FIRST_FIELD]) != 0:
			return
	if guide.fire(EventGuide.STATE, EventGuide.state_keys(s["orbs"], s["skill_points"], s["hp"], s["max_hp"], s["abnormal"])) != 0:
		return
	_look_at_items(s["items"])

func _look_at_items(items: Array) -> void:
	var now := {}
	var fresh := []
	for it in items:
		now[it[0]] = true
		if _had_known and not _had.has(it[0]):
			fresh.append(it)
	# An empty bag may only not be told yet.
	if not items.is_empty():
		_had = now
		_had_known = true
	for it in fresh:
		var key := EventGuide.item_key(it[1], it[2])
		if key != 0 and guide.fire(EventGuide.ITEM, [key]) != 0:
			return
