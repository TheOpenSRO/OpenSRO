extends RefCounted
class_name WorldEnvironmentNet

## Snapshots can arrive before World3D or its HUD exists. Keep the last
## complete messages for this connection, including an explicit empty mask.
const OP_STACKS := 0x38f1
const OP_WEATHER := 0x3809
const OP_PRESENTATION := 0x38f0
const SEASONS := ["christmas", "halloween", "summer", "obt", "newyear"]

signal weather_changed(kind: int, amount: int)
signal presentation_changed(sets: Array, ids: PackedByteArray)

var weather := PackedByteArray()
var sets := []
var slots := PackedByteArray()

var _pending: Dictionary = {}
var _next_part := 0
var _parts := 0

func reset() -> void:
	_pending = {}
	_next_part = 0
	_parts = 0
	ItemTableReader.Item.server_limits = {}
	ItemTableReader.Item.limits_ready = false
	weather.clear()
	sets.clear()
	slots.clear()

func receive_weather(data: PackedByteArray) -> void:
	if data.size() != 2 or data[0] < 1 or data[0] > 3:
		return
	weather = data.duplicate()
	weather_changed.emit(weather[0], weather[1])

func receive_presentation(data: PackedByteArray) -> void:
	if data.is_empty() or data[0] >= (1 << SEASONS.size()):
		return
	var ids := data.slice(1)
	if not MinimapButtons.valid(ids):
		return
	sets = []
	for i in SEASONS.size():
		if data[0] & (1 << i):
			sets.append(SEASONS[i])
	slots = ids
	presentation_changed.emit(sets, slots)

## OURS. Ordered snapshot from the server, with part and total followed
## by pairs of item ID and limit. Never expose a partial update.
func receive_stacks(data: PackedByteArray) -> void:
	if data.size() < 4 or data.size() > 3844 or (data.size() - 4) % 6 != 0:
		_parts = 0
		_pending = {}
		return
	var part := data.decode_u16(0)
	var total := data.decode_u16(2)
	if part == 0:
		_pending = {}
		_next_part = 0
		_parts = total
	if part != _next_part or total != _parts or part >= total:
		_parts = 0
		_pending = {}
		return
	for off in range(4, data.size(), 6):
		var id := data.decode_u32(off)
		var count := data.decode_u16(off + 4)
		if id == 0 or count < 2 or _pending.has(id):
			_parts = 0
			_pending = {}
			return
		_pending[id] = count
	_next_part += 1
	if _next_part == total:
		ItemTableReader.Item.server_limits = _pending
		ItemTableReader.Item.limits_ready = true
		_pending = {}
		_parts = 0
