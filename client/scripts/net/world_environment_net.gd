extends RefCounted
class_name WorldEnvironmentNet

## Snapshots can arrive before World3D or its HUD exists. Keep the last
## complete messages for this connection, including an explicit empty mask.
const OP_WEATHER := 0x3809
const OP_PRESENTATION := 0x38f0
const SEASONS := ["christmas", "halloween", "summer", "obt"]

signal weather_changed(kind: int, amount: int)
signal presentation_changed(sets: Array, ids: PackedByteArray)

var weather := PackedByteArray()
var sets := []
var slots := PackedByteArray()

func reset() -> void:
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
