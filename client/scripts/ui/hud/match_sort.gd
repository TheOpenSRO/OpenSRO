extends RefCounted

## The column headers of the two matching windows (round 1166; READ:
## CIFPartyMatch c:0x73e050, the academy's c:0x7727c0). A header's first click
## sorts the held rows from the highest down, the next from the lowest up, and
## so on; another header starts from the highest again. The columns written as
## two numbers are ordered as text: "9~20" is above "10~30". A new page or search comes unsorted.
## OURS: equal rows keep their order (the original's sort promises none).

var column := ""
var _ascending := false

## Sorts `rows` in place by `key` (a row -> a number or a text) for a click on
## header `name`. Names are compared without case (c:0x8c1fb0): the key does it.
func press(name: String, rows: Array, key: Callable) -> void:
	if rows.is_empty():
		return
	if name != column:
		column = name
		_ascending = false
	var up := _ascending
	_ascending = not _ascending
	var keyed := []
	for i in rows.size():
		keyed.append([key.call(rows[i]), i, rows[i]])
	keyed.sort_custom(func(a: Array, b: Array) -> bool:
		if a[0] == b[0]:
			return a[1] < b[1]
		return a[0] < b[0] if up else b[0] < a[0])
	for i in keyed.size():
		rows[i] = keyed[i][2]
