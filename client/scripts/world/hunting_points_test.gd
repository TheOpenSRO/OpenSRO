extends SceneTree
## Round 1153: the Hunting Point's packet and its sign's turn.
func _init() -> void:
	await process_frame
	var bad := 0
	var h := HuntingPoints.new()
	var p := PackedByteArray()
	p.resize(26)
	p[0] = 1
	p.encode_s64(1, 77)
	p.encode_u16(9, 25000)
	p.encode_float(11, 100.0)
	p.encode_float(15, 5.0)
	p.encode_float(19, 1900.0)
	p.encode_u16(23, 0)
	p[25] = 4
	p.append_array("Bram".to_utf8_buffer())
	h.on_packet(p)
	var m: HuntingPoints.Mark = h.marks.get(77)
	# A wire angle of 0 faces east (heading pi / 2), where the sign's art
	# points: transposed and mirrored it takes half a turn.
	var checks := [
		["name", m.name, "Bram"], ["region", m.region, 25000], ["place", m.pos, Vector3(100, 5, 1900)],
		["faces east", is_equal_approx(cos(m.turn), -1.0), true],
	]
	h.on_packet(PackedByteArray([1, 2]))
	checks.append(["a short one is dropped", h.marks.size(), 1])
	var off := PackedByteArray([0])
	off.resize(9)
	off.encode_s64(1, 77)
	h.on_packet(off)
	checks.append(["the end", h.marks.size(), 0])
	for c in checks:
		if c[1] != c[2]:
			bad += 1
			print("FAIL %s: %s, want %s" % [c[0], c[1], c[2]])
	print("ALL PASS" if bad == 0 else "%d FAILED" % bad)
	quit(1 if bad else 0)
