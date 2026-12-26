extends QuestInfoGuide
class_name TempleReputationIcon

## Round 1145: the reputation icon of the alarm column
## (CIFConfirmReputationGuide, id 0xa5, 40 x 40; READ c:0x5377b0): one picture,
## its tooltip, and a click that asks for the window. The server shows and hides
## it (0x34E1, c:0x89a540).

const PICTURE := "interface\\ifcommon\\com_grad_icon.ddj"
const TOOLTIP_KEY := "UIIT_STT_EGYPT_REPUTATION_ICON_TOOLTIP"

func _init(builder: UiBuilder = null) -> void:
	super(null)
	name = "TempleReputationIcon"
	if builder != null:
		texture = builder.load_texture(PICTURE)
