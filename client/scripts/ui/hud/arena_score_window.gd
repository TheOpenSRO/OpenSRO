extends ArenaWindow
class_name ArenaScoreWindow

## Round 1040: the match's score (CNIFBattleArenaScoreWnd, window 200,
## `res_ui\arena_game_score.2dt`; READ c:0x585040, c:0x584f30, c:0x584ef0): at
## (screen width - 262, 258): the second total and the blue team's dragon, the
## colon, the red team's tiger and the first total. The pictures' names have the
## colours the wrong way round: gil_red_dregon.ddj is a blue dragon and
## gil_blue_tiger.ddj a red tiger.

const FILE := "res_ui\\arena_game_score.2dt"
const PLACE := Vector2(262, 258)
const DIGITS := "interface\\guild\\gil_small_count_"
const CELL := Vector2(12, 24)

var scores := [0, 0]

func build(b: UiBuilder) -> bool:
	return build_file(b, FILE)

func _ready_window() -> void:
	name = "ArenaScoreWindow"
	picture(at([9, 11]), "interface\\guild\\gil_red_dregon.ddj")
	picture(at([9, 12]), "interface\\guild\\gil_small_count.ddj")
	picture(at([9, 13]), "interface\\guild\\gil_blue_tiger.ddj")
	set_scores(0, 0)

func place_on(view: Vector2) -> void:
	place(Vector2(view.x - PLACE.x, PLACE.y))

func set_scores(first: int, second: int) -> void:
	scores = [first, second]
	number(at([9, 14]), DIGITS, first, CELL, true)
	number(at([9, 10]), DIGITS, second, CELL, false)
