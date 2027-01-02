extends RefCounted
class_name CharTables

## Round 746: the characterdata tables the world reads, from EVERY part the
## archive's own index names, parsed on worker threads.
##
## **Which parts.** The client loads the parts `textdata\characterdata.txt`
## names, in its order (MEASURED on the retail Media.pk2: CharacterData_1000
## .. CharacterData_63000, 63 names). The world read a hand-kept list of
## seven (the index file itself and _5000 .. _30000; now
## NpcTableReader.LEGACY_MODEL_TABLE_PATHS, the fallback for an archive with
## no index). That left 4,576 codes with a model unread, 670 of them `MOB_`
## (MEASURED, round 741's probe_table_parts): those monsters and NPCs drew as
## placeholders. The same bug round 741 fixed for itemdata.
##
## **Off the main thread.** The index's parts are 2.6 times the bytes (25.3 MB
## against 9.6 MB), and the world runs some eleven readers over them; the four
## boot readers alone went from 484 to 1,193 ms in GDScript (MEASURED). So two
## worker tasks, started at the top of World3D._ready (preload_async), each
## reading the parts itself:
## - the BOOT task: walk and run speeds and Country (the CHAR_ rows) and the
##   bodies' catalogue (CharCatalog.from_tables), what _load_character_assets
##   needs at once and waits for (boot);
## - the ENTRY task: BCRadius and DecayTime (every row; read at boot before,
##   used only once characters and monsters spawn), the NPC tables (models,
##   codes, names) and the monster tables (models by code, Org codes, models
##   by name) with the object-name table they join through, which the world
##   takes when the NPC or monster loaders first ask or the entry's grid is
##   in (entry) -- by then it has usually finished.
## Every reader is the one the world called before, on the same bytes; only
## the part list and the thread changed. Results are shared per archive path
## (Pk2Reader.source_path) and read-only to their callers.

## Round 1039: the parts beside the index that hold the Jupiter Temple's
## monsters, NPCs and doors. The archive carries them, with every model they
## name, but its index does not list them (MEASURED: 179 of the temple's 192
## codes are in these five parts and in no listed one), so the temple's
## monsters drew as placeholders and its doors not at all.
static var TEMPLE_PARTS: Array[String] = ["characterdata_36200.txt", "characterdata_36300.txt",
	"characterdata_38600.txt", "characterdata_38700.txt", "characterdata_38800.txt"]
## What a row's codename holds to be taken from them: their other rows are
## other content's, some of them older copies of listed rows.
const TEMPLE_CODE := "_JUPITER_"

class Boot:
	var parts := 0
	var bytes := 0
	var usec := 0
	var speeds := {}
	var country := {}
	var bodies: CharCatalog = null
	## Round 795: the COS rows (the spawn reader needs their TypeID4 before
	## the first spawn is read).
	var cos := CosTable.new()

class Entry:
	var usec := 0
	var names: UiTextTable = null
	var bc_radius := {}
	var decay := {}
	var npc_models := {}
	var npc_codes := {}
	var npc_names := {}
	var mob_models_by_code := {}
	var mob_org := {}
	var mob_models_by_name := {}
	## Round 809: monster code -> its non-zero TextureType (characterdata
	## col 93; NpcTableReader.parse_texture_types).
	var mob_texture := {}
	## Monster, NPC or player code -> characterdata column 48 (Scale, percent) when it is not
	## the default 100 (NpcTableReader.parse_monster_scale).
	var mob_scale := {}
	var mob_skill := {}
	## Round 813: code -> its non-zero characterdata column 80, the slope
	## tilt's factors, for the monster and COS rows (NpcTableReader.
	## parse_slope_tilt, SlopeTilt).
	var slope_tilt := {}
	## Round 1031: code -> the model of each shape, for the rows with several
	## (NpcTableReader.parse_shape_models).
	var shape_models := {}

## Every characterdata part `media` holds, as archive paths, in its index's
## order; the legacy list when the archive has no index.
static func table_paths(media: Pk2Reader) -> PackedStringArray:
	var out := PackedStringArray()
	for name in CharCatalog.index_part_names(media, CharCatalog.CHAR_INDEX):
		out.append(CharCatalog.TEXTDATA_DIR + name)
	if out.is_empty():
		out = PackedStringArray(NpcTableReader.LEGACY_MODEL_TABLE_PATHS)
	return out

static var _key := ""
static var _boot: Boot = null
static var _entry: Entry = null
static var _boot_task := -1
static var _entry_task := -1
static var _boot_box: Array = [null]
static var _entry_box: Array = [null]
## How long the last boot()/entry() waited for its task, microseconds.
static var last_boot_wait_usec := 0
static var last_entry_wait_usec := 0

## Round 789: Pk2Reader.cache_key -- the file, plus the AssetArchives set's
## generation when packs overlay it, so a reload with new packs parses again.
static func _key_of(media: Pk2Reader) -> String:
	return media.cache_key() + "|" + GameLanguage.code()

## Starts both tasks for `media` unless its tables are shared or under way.
static func preload_async(media: Pk2Reader) -> void:
	if media == null:
		return
	var key := _key_of(media)
	if key == _key or _boot_task >= 0 or _entry_task >= 0:
		return
	wait_pending()
	_key = key
	_boot = null
	_entry = null
	var bb: Array = [null]
	var eb: Array = [null]
	_boot_box = bb
	_entry_box = eb
	# High priority (round 1192): of the others the pool runs 0.3 x its threads
	# at a time, one on a quad core, and the world scene's own load is one:
	# these waited 11 s behind it (MEASURED, Intel HD 630).
	_boot_task = WorkerThreadPool.add_task(func() -> void:
		bb[0] = CharTables.read_boot(media), true, "characterdata boot")
	_entry_task = WorkerThreadPool.add_task(func() -> void:
		eb[0] = CharTables.read_entry(media), true, "characterdata entry")

## The boot tables of `media`: the preload's (waited for) or read now.
static func boot(media: Pk2Reader) -> Boot:
	last_boot_wait_usec = 0
	if media == null:
		return Boot.new()
	var key := _key_of(media)
	if key != _key:
		wait_pending()
		_key = key
		_boot = null
		_entry = null
	if _boot == null and _boot_task >= 0:
		var t := Time.get_ticks_usec()
		PoolWait.task(_boot_task)
		_boot_task = -1
		last_boot_wait_usec = Time.get_ticks_usec() - t
		_boot = _boot_box[0]
	if _boot == null:
		_boot = read_boot(media)
	return _boot

## The entry tables of `media`: the preload's (waited for) or read now.
static func entry(media: Pk2Reader) -> Entry:
	last_entry_wait_usec = 0
	if media == null:
		return Entry.new()
	var key := _key_of(media)
	if key != _key:
		wait_pending()
		_key = key
		_boot = null
		_entry = null
	if _entry == null and _entry_task >= 0:
		var t := Time.get_ticks_usec()
		PoolWait.task(_entry_task)
		_entry_task = -1
		last_entry_wait_usec = Time.get_ticks_usec() - t
		_entry = _entry_box[0]
	if _entry == null:
		_entry = read_entry(media)
	return _entry

## Waits for any task under way and keeps what it read (a world leaving the
## tree before it asked, World3D._exit_tree).
static func wait_pending() -> void:
	if _boot_task >= 0:
		PoolWait.task(_boot_task)
		_boot_task = -1
		_boot = _boot_box[0]
	if _entry_task >= 0:
		PoolWait.task(_entry_task)
		_entry_task = -1
		_entry = _entry_box[0]

## Whether a preload is still at work, so that waiting would hold the frame.
static func loading() -> bool:
	for t in [_boot_task, _entry_task]:
		if t >= 0 and not WorkerThreadPool.is_task_completed(t):
			return true
	return false

## Drops the shared tables (tests).
static func clear_shared() -> void:
	wait_pending()
	_key = ""
	_boot = null
	_entry = null

static func _parts(media: Pk2Reader) -> Array:
	var out: Array = []
	for path in table_paths(media):
		var e := ObjectLoader.find_file(media, path)
		if e:
			out.append(media.read_file(e))
	return out

## The temple's rows of TEMPLE_PARTS as one UTF-16 part; empty when `media`
## has none.
static func temple_part(media: Pk2Reader) -> PackedByteArray:
	return part_rows(media, TEMPLE_PARTS, NpcTableReader.COL_CODE_NAME, TEMPLE_CODE)

## The rows of the textdata files `names` whose column `col` holds `code`, as
## one UTF-16 part; empty for none.
static func part_rows(media: Pk2Reader, names: Array[String], col: int, code: String) -> PackedByteArray:
	var kept := PackedStringArray()
	for name in names:
		var e := ObjectLoader.find_file(media, CharCatalog.TEXTDATA_DIR + name) if media != null else null
		if e == null:
			continue
		for line in TextDecode.utf16(media.read_file(e)).split("\n"):
			if line.get_slice("\t", col).contains(code):
				kept.append(line)
	if kept.is_empty():
		return PackedByteArray()
	var out := PackedByteArray([0xFF, 0xFE])
	out.append_array("\n".join(kept).to_utf16_buffer())
	return out

## The boot readers over every part (thread-safe: plain data).
static func read_boot(media: Pk2Reader) -> Boot:
	var t0 := Time.get_ticks_usec()
	var b := Boot.new()
	var parts := _parts(media)
	for bytes in parts:
		b.parts += 1
		b.bytes += (bytes as PackedByteArray).size()
		b.speeds = NpcTableReader.parse_speeds_by_code(bytes, b.speeds)
		b.country = NpcTableReader.parse_country_by_code(bytes, b.country)
		b.cos.parse(bytes)
	b.bodies = CharCatalog.from_tables(parts, [])
	b.usec = Time.get_ticks_usec() - t0
	return b

## The NPC and monster readers over every part, with the object-name table
## they join through (thread-safe: plain data).
static func read_entry(media: Pk2Reader) -> Entry:
	var t0 := Time.get_ticks_usec()
	var e := Entry.new()
	e.names = ItemTableReader.load_object_names(media)
	var parts := _parts(media)
	# First, so that a row the index's parts hold too stays theirs.
	var temple := temple_part(media)
	if not temple.is_empty():
		parts.push_front(temple)
	for bytes in parts:
		e.bc_radius = NpcTableReader.parse_bc_radius_by_code(bytes, e.bc_radius)
		e.decay = NpcTableReader.parse_decay_by_code(bytes, e.decay)
		e.npc_models = NpcTableReader.parse_models(bytes, e.npc_models)
		e.npc_codes = NpcTableReader.parse_codes(bytes, e.npc_codes)
		e.mob_models_by_code = NpcTableReader.parse_models_by_code(bytes, e.mob_models_by_code, "")
		e.mob_org = NpcTableReader.parse_org_codes(bytes, e.mob_org)
		e.mob_texture = NpcTableReader.parse_texture_types(bytes, e.mob_texture)
		e.mob_scale = NpcTableReader.parse_monster_scale(bytes, e.mob_scale)
		e.mob_skill = NpcTableReader.parse_monster_skill(bytes, e.mob_skill)
		e.slope_tilt = NpcTableReader.parse_slope_tilt(bytes, e.slope_tilt)
		e.shape_models = NpcTableReader.parse_shape_models(bytes, e.shape_models)
		if e.names != null:
			e.npc_names = NpcTableReader.parse_names(bytes, e.names, e.npc_names)
			e.mob_models_by_name = NpcTableReader.parse_models_by_name(bytes, e.names, e.mob_models_by_name)
	e.usec = Time.get_ticks_usec() - t0
	return e
