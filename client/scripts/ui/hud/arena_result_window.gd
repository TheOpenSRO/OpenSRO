extends ArenaWindow
class_name ArenaResultWindow

## Round 1040: the match's result (CNIFBattleArenaResultWnd, window 0xb5,
## `res_ui\arena_game_result.2dt`; READ c:0x5834c0, c:0x583770, c:0x583260,
## c:0x583390): in the middle of the screen: won, lost or drawn, both totals as
## the score window last had them, the coins and the skill experience. Its
## CIFMainFrame close button (HudWindow's place and art) or Escape closes it.

const FILE := "res_ui\\arena_game_result.2dt"
const DIGITS := "interface\\guild\\gil_count_"
const CELL := Vector2(21, 31)
const WIN := 1
const LOSE := 2
const DRAW := 3
static var OUTCOMES := {WIN: "interface\\guild\\gil_win.ddj", LOSE: "interface\\guild\\gil_lose.ddj",
	DRAW: "interface\\guild\\gil_draw.ddj"}

signal closed

func build(b: UiBuilder) -> bool:
	return build_file(b, FILE)

func _ready_window() -> void:
	name = "ArenaResultWindow"
	wire_drag()
	picture(at([10]), "interface\\guild\\gil_arena_dragon_team.ddj")
	picture(at([15]), "interface\\guild\\gil_arena_tiger_team.ddj")
	picture(at([60]), "interface\\guild\\gil_count.ddj")
	var close := TextureButton.new()
	close.name = "CloseButton"
	close.ignore_texture_size = true
	close.stretch_mode = TextureButton.STRETCH_SCALE
	close.focus_mode = Control.FOCUS_NONE
	close.position = Vector2(size.x - 26, 10)
	close.size = Vector2(16, 16)
	close.texture_normal = builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ)
	close.texture_hover = builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_focus.ddj"))
	close.texture_pressed = builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_press.ddj"))
	close.pressed.connect(func() -> void: closed.emit())
	root.add_child(close)

## `scores` as the score window holds them: the second by the dragon.
func set_result(outcome: int, scores: Array, coins: int, skill_exp: int) -> void:
	picture(at([20]), String(OUTCOMES.get(outcome, "")))
	number(at([40]), DIGITS, int(scores[1]), CELL, false)
	number(at([50]), DIGITS, int(scores[0]), CELL, true)
	put(at([21]), ArenaNet.fill(words("UIIT_MSG_ARENA_RESULT_WINDOW_HONORMEDAL"), [coins]))
	put(at([22]), ArenaNet.fill(words("UIIT_MSG_ARENA_RESULT_WINDOW_SKILLPOINT"), [skill_exp]))
