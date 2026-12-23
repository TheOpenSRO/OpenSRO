extends ArenaWindow
class_name ArenaRankWindow

## Round 1040: the five best of the match (CNIFBattleArenaRankWnd, window 0xa3,
## `res_ui\arena_game_rank.2dt`; READ c:0x582fd0, c:0x583010, c:0x582d20): at
## (screen width - 262, 288): place, team mark (1 the blue dragon, else the red
## tiger), name, points. Rows stop at the first with no points.

const FILE := "res_ui\\arena_game_rank.2dt"
const PLACE := Vector2(262, 288)
const ROWS := 5
const ID_FIRST_ROW := 30

func build(b: UiBuilder) -> bool:
	return build_file(b, FILE)

func _ready_window() -> void:
	name = "ArenaRankWindow"
	var own := at([35])
	if own != null:
		own.visible = false
	set_rows([])

func place_on(view: Vector2) -> void:
	place(Vector2(view.x - PLACE.x, PLACE.y))

func set_rows(rows: Array) -> void:
	var on := true
	for i in ROWS:
		var row: Dictionary = rows[i] if i < rows.size() else {}
		on = on and int(row.get("points", 0)) != 0
		var id := ID_FIRST_ROW + i
		put(at([id, 100]), str(i + 1) if on else "")
		picture(at([id, 101]), "" if not on else "interface\\guild\\gil_red_dregon.ddj" if int(row["team"]) == 1
			else "interface\\guild\\gil_blue_tiger.ddj")
		put(at([id, 102]), str(row["name"]) if on else "")
		put(at([id, 103]), str(row["points"]) if on else "")
