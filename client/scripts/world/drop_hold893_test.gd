extends SceneTree

## Round 893: a kill's drops wait for the killing blow (DropHold) -- the
## dropper on the wire (GroundItemsNet.decode_snapshot), the hold's rule and
## book, and World3D's wiring of it.
##   godot4 --headless --path client --script res://scripts/world/drop_hold893_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_wire()
	_rule()
	_book()
	_wiring()
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

## A spawned payload: the fixed snapshot, the creator string, then (when
## `dropper` is not null) the dropper's i64.
static func _payload(id: int, creator: String, dropper) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(41)
	b.encode_s64(0, id)
	b.encode_s64(8, 1)       # gold's item id
	b.encode_u32(16, 250)    # quantity
	b.encode_u8(20, 1)       # gold
	b.encode_float(21, 10.0)
	b.encode_float(25, 0.0)
	b.encode_float(29, -4.0)
	b.encode_s64(33, 77)     # owner
	var name := creator.to_utf8_buffer()
	var tail := PackedByteArray()
	tail.resize(2)
	tail.encode_u16(0, name.size())
	b.append_array(tail)
	b.append_array(name)
	if dropper != null:
		var d := PackedByteArray()
		d.resize(8)
		d.encode_s64(0, int(dropper))
		b.append_array(d)
	return b

func _wire() -> void:
	var s := GroundItemsNet.decode_snapshot(_payload(5, "", 31337))
	_check(s != null and s.id == 5 and s.gold and s.quantity == 250 and s.owner_id == 77, "a kill's drop decodes")
	_check(s != null and s.dropper_id == 31337, "a kill's drop names its monster")
	var named := GroundItemsNet.decode_snapshot(_payload(6, "Merchy", 12))
	_check(named != null and named.creator == "Merchy" and named.dropper_id == 12, "the dropper after a creator")
	var plain := GroundItemsNet.decode_snapshot(_payload(7, "", null))
	_check(plain != null and plain.dropper_id == 0, "a drop with no dropper (a player's, round 805's payload)")
	# Round 1008: an item that came into view where it lay -- the dropper's
	# id (0), then one byte, 1.
	var lay := _payload(9, "Merchy", 0)
	lay.append(1)
	var lying := GroundItemsNet.decode_snapshot(lay)
	_check(lying != null and lying.lying and lying.dropper_id == 0 and lying.creator == "Merchy", "an item lying there already")
	_check(s != null and not s.lying and plain != null and not plain.lying, "a drop is not lying there already")
	var cut := _payload(8, "", 99)
	cut.resize(cut.size() - 3)
	var short := GroundItemsNet.decode_snapshot(cut)
	_check(short != null and short.dropper_id == 0, "a truncated dropper is no dropper")

func _rule() -> void:
	_check(not DropHold.should_hold(0, true), "no dropper: shown at once")
	_check(not DropHold.should_hold(9, false), "a dropper already falling, or not here: shown at once")
	_check(DropHold.should_hold(9, true), "a dropper still standing: held")
	_check(is_equal_approx(DropHold.FALLBACK_SECONDS, 5.0), "the fallback is event 0xe's 5000 ms")

static func _snap(id: int, dropper: int) -> GroundItemsNet.Snapshot:
	var s := GroundItemsNet.Snapshot.new()
	s.id = id
	s.dropper_id = dropper
	return s

func _book() -> void:
	var h := DropHold.new()
	h.hold(_snap(1, 50))
	h.hold(_snap(2, 50))
	h.hold(_snap(3, 60))
	_check(h.count() == 3 and h.is_held(1) and h.is_held(3), "three held")
	var out := h.release(50)
	_check(out.size() == 2 and (out[0] as GroundItemsNet.Snapshot).id == 1 and (out[1] as GroundItemsNet.Snapshot).id == 2,
		"a death releases its own drops, in arrival order")
	_check(h.count() == 1 and not h.is_held(1) and h.is_held(3), "the other monster's drop still waits")
	_check(h.release(50).is_empty(), "a second release finds nothing")
	_check(h.release_item(3) != null and h.count() == 0, "the fallback releases one by its ground id")
	_check(h.release_item(3) == null, "a released drop's fallback finds nothing")
	h.hold(_snap(4, 70))
	_check(h.forget(4) and not h.is_held(4) and h.release(70).is_empty(), "picked before it was shown: forgotten")
	_check(not h.forget(4), "forgetting twice")
	h.hold(_snap(5, 80))
	h.clear()
	_check(h.count() == 0 and h.release(80).is_empty(), "a zone change clears the book")

## World3D's wiring, by its source: the spawn asks the rule, the death and the
## body's going release, the list and a removal respect the book.
func _wiring() -> void:
	var src := FileAccess.get_file_as_string("res://scripts/World3D.gd")
	_check(src.contains("DropHold.should_hold(snap.dropper_id, _monster_standing(snap.dropper_id))"), "the spawn asks the rule")
	var death := src.find("func _begin_monster_death(")
	var begun := src.find("(dbody as Node).set_meta(\"death_begun\", true)", death)
	var rel := src.find("_release_held_drops(monster_id)", death)
	var clip := src.find("_play_monster_action(monster_id, BsrReader.AnimationEntry.TYPE_DIE, true)", death)
	_check(death > 0 and begun > death and rel > begun and rel < clip, "the death releases its drops as it begins")
	var forget := src.find("func _forget_monster(")
	_check(forget > 0 and src.find("_release_held_drops(monster_id)", forget) < src.find("\nfunc ", forget + 10),
		"a body going releases its drops")
	_check(src.contains("_drop_hold.forget(removed.id)"), "a removal forgets a held drop")
	_check(src.contains("not _drop_hold.is_held((it as GroundItemsNet.Snapshot).id)"), "the list leaves held drops to their death")
