extends SceneTree
## Round 1096: code several threads enter at the same moment must hold no
## operator the engine looks up on its first run.
##
## The engine (gdscript_vm.cpp, OPCODE_OPERATOR) resolves an operator whose
## operands are not both of a builtin type -- an object or a Variant beside
## null, `%` and `/` on ints, a `match` pattern that is a named constant -- the first time the line
## runs: it stores the operand types first and the function to call after.
## A second thread in between finds the types and calls nothing: a crash on
## a null address, once in some hundred starts. The group tasks (EfpSimBatch,
## HeightBatch) put every thread on the same lines at once.
##
## Instead: `if x`, is_same(x, null), posmod, int(a / 3.0), if / elif on ints.

const WHOLE := ["res://scripts/efp/efp_sim.gd"]
const FUNCS := {"res://scripts/nav/nav_graph.gd": ["body_height_at", "_field_height_at", "_surface_near", "objects_at",
	"cell_index_at", "surface_at", "_passage_at", "landing_height_at", "_dungeon_height_at", "_triangle_height"],
	# Round 1192: the login window starts the character and item tables on three threads at once.
	"res://scripts/npc/char_tables.gd": ["_parts", "table_paths"],
	"res://scripts/frontend/char_catalog.gd": ["index_part_names", "parse_index"],
	"res://scripts/pk2/native_assets.gd": ["new_tables", "table_rows"]}

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

## Line numbers of `text` that look an operator up, in `funcs` (all if empty).
static func late(text: String, funcs: Array = []) -> Array:
	var bad := RegEx.create_from_string("[=!]= (null|_root)\\b|^\\t+[A-Z][A-Z_]+(, [A-Z_]+)*:$|[\\w)\\]] %=? [\\w(]|[\\w)\\]] /=? \\d+(?![\\d.])")
	var strings := RegEx.create_from_string("\"[^\"]*\"")
	var out := []
	var name := ""
	var n := 0
	for line in text.split("\n"):
		n += 1
		if line.begins_with("func ") or line.begins_with("static func "):
			name = line.get_slice("func ", 1).get_slice("(", 0)
		if not funcs.is_empty() and not funcs.has(name):
			continue
		var code := strings.sub(line, "S", true).get_slice("#", 0)
		if bad.search(code.strip_edges(false)) != null:
			out.append(n)
	return out

func _initialize() -> void:
	for snippet in ["\tif a == null:", "\tif a.b != null and c:", "\tif o == _root:", "\t\tK_POS, K_ROT:", "\tvar m := t % n", "\tp.age %= f", "\tvar r := s / 3"]:
		_check(late(snippet).size() == 1, "caught: " + snippet.strip_edges())
	for snippet in ["\tif a:", "\tif is_same(a, null):", "\tvar r := int(s / 3.0)", "\tvar h := x / 2.5", "\t# a == null", "\tprint(\"%d\" + \" == null\")"]:
		_check(late(snippet).is_empty(), "allowed: " + snippet.strip_edges())
	for path in WHOLE:
		_check(late(FileAccess.get_file_as_string(path)).is_empty(), "%s: %s" % [path, late(FileAccess.get_file_as_string(path))])
	for path in FUNCS:
		var text := FileAccess.get_file_as_string(path)
		for f in FUNCS[path]:
			_check(text.contains("func %s(" % f), "%s has %s" % [path, f])
		_check(late(text, FUNCS[path]).is_empty(), "%s: %s" % [path, late(text, FUNCS[path])])
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)
