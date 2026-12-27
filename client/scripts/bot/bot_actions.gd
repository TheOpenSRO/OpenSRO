extends RefCounted
class_name BotActions

## Round 910 (OURS): what the bot bridge does with each request it takes
## (BotRequests; docs/protocol/bot_bridge.md). Each function is handed the
## world (World3D, or a test's stand-in with the same members), NetClient and
## the decoded request, carries the request out through the function the
## client's own clicks and windows end in, and returns "" -- or the words of
## a REFUSED 3 when it is not possible now. Nothing is sent to the server
## from here except by those functions.

const NOT_OWN := "not this client's character"
const DEAD := "the character is dead"
## The resurrection offer's box in the HUD: HudPanels.RESURRECT_OFFER, spelled
## here because HudPanels needs the NetClient autoload and a headless test of
## the table has none.
const RESURRECT_OFFER := "ResurrectOffer"

static func _not_own(net, r: Dictionary) -> bool:
	return String(r.get("name", "")) != String(net.current_character_name)

# --- moving ---------------------------------------------------------------------

## The world point of a 0x7021 destination, as the client's own records are
## placed (NetClient.spawn_world): the region-local x and z in the frame of
## the last arrival; in a dungeon the dungeon's own coordinates. In the field
## the height is the client's own ground at that point (the terrain, then the
## walkable surface over it), as a click's point has it; the request's height
## is used only where the client has no ground there. Vector3.INF with the
## reason in `why[0]` when the request does not fit the place.
static func walk_point(w, net, r: Dictionary, why: Array) -> Vector3:
	var dungeon := int(net._spawn_dungeon)
	if bool(r["dungeon"]):
		if dungeon < 0 or (int(r["region"]) | DestMoveNet.REGION_DUNGEON_BIT) != (dungeon | DestMoveNet.REGION_DUNGEON_BIT):
			why.append("the character is not in that dungeon")
			return Vector3.INF
		return DungeonWorld.to_world(Vector3(float(r["x"]), float(r["y"]), float(r["z"])))
	if dungeon >= 0:
		why.append("the character is in a dungeon: the dungeon form is needed")
		return Vector3.INF
	var frame: Vector2i = net._spawn_frame
	if frame.x < 0:
		why.append("no frame region is known")
		return Vector3.INF
	var xz := DestMoveNet.world_of_local(int(r["region"]), float(r["x"]), float(r["z"]), frame)
	var at := Vector3(xz.x, float(net.scene_y(float(r["y"]))), xz.y)
	# Round 948: the surface nearest the height the request names. Before,
	# the highest one: a point under a gate's arch was on its roof.
	var near: Vector3 = w._walkable_point_near(at)
	if near != Vector3.INF:
		return near
	at.y = float(w._terrain_height_at(at))
	return w._walkable_point(at)

static func walk(w, net, r: Dictionary) -> String:
	if int(r["kind"]) != DestMoveNet.KIND_DESTINATION:
		return "only the destination form of 0x7021 is taken"
	if w._player_dead:
		return DEAD
	var why := []
	var at := walk_point(w, net, r, why)
	if at == Vector3.INF:
		return String(why[0])
	match String(w._issue_walk(at)):
		"walk":
			return ""
		"stand":
			return "seated: the character stands up instead"
		_:
			return "the client's walk filter took no walk (held, trading, or a point under 5 units from where it stands or goes)"

## The stop form of OpMove: the walk in effect ends where the character
## stands and the client reports it (World3D._send_stop), as a walk the
## server did not confirm ends. The request's coordinates are not used.
static func stop(w, _net, r: Dictionary) -> String:
	var flags := int(r["flags"])
	if flags != WorldNet.MOVE_FLAG_STOPPED:
		return "only the stop form of OpMove (flags 4) is taken"
	var walking := bool(w._has_move_target)
	w._drop_pending_attack()
	w._pending_pickup_id = -1
	if walking:
		w._has_move_target = false
		w._move_heading_run = false
		w.player.velocity.x = 0.0
		w.player.velocity.z = 0.0
		w._send_stop()
	return ""

# --- fighting -------------------------------------------------------------------

## The monster becomes the client's selection, as a click's does (the target
## window and the ring), and is attacked.
static func _select_monster(w, id: int) -> void:
	# The hunt can now take over on the way to a drop. Clear the arrival
	# retry before changing destination, even if the pickup reply is late.
	if w._pending_pickup_id != -1:
		w._pending_pickup_id = -1
		if w._has_move_target:
			w._stop_own_walk()
			w._send_stop()
	w._last_attack_target = id
	w._show_target(id)
	w._ring_on_monster(id)

static func attack(w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	if int(r["kind"]) != -1:
		return "only a plain attack on a monster is taken"
	if w._player_dead:
		return DEAD
	var id := int(r["target"])
	if not w._monster_snapshots.has(id):
		return "no such monster in view"
	_select_monster(w, id)
	w._attack_monster(id)
	return ""

static func skill(w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	if w._player_dead:
		return DEAD
	if w._hud_panels == null:
		return "the skill window is not there"
	var sid := int(r["skill"])
	var target := int(r["target"])
	if not w._hud_panels.is_skill_known(sid):
		return "the skill is not learned"
	var left := int(w._skill_cooldown_left(sid))
	if left > 0:
		return "the skill is re-using for %d ms" % left
	if w._skill_casts_at_cursor(sid):
		return "a skill cast at a point on the ground is not taken"
	var reach: Dictionary = w._hud_panels.skill_reach(sid)
	var code := String(SkillAudio.context_for(sid).get("code", ""))
	# A row with Target_Required 0 is cast on the character whatever is
	# selected (World3D._cast_skill, PLAN_SELF): the selection is left alone.
	if SelfCast.plan(reach, false, false) == SelfCast.PLAN_SELF:
		w._cast_skill(sid, code)
		return ""
	match int(r["target_type"]):
		SkillNet.TARGET_NONE:
			return "this skill needs a target"
		SkillNet.TARGET_ENTITY:
			if not w._monster_snapshots.has(target):
				return "no such monster in view"
			if SelfCast.plan(reach, true, false) != SelfCast.PLAN_TARGET:
				return "this skill is not cast at a monster"
			_select_monster(w, target)
			w._cast_skill(sid, code)
			return ""
		SkillNet.TARGET_CHARACTER:
			var own := target == int(w._own_id()) and target >= 0
			if not own and not w._other_bodies.has(target):
				return "no such player in view"
			if SelfCast.plan(reach, false, true) != SelfCast.PLAN_FRIEND:
				return "only a friendly skill is cast at a player"
			if own:
				w._last_attack_target = -1
				w._selected_character = target
			else:
				var guild: Dictionary = net.user_guilds.get(target & 0xffffffff, {})
				w._select_character(target, String(guild.get("name", "")))
			w._cast_skill(sid, code)
			return ""
	return "a skill cast at a point on the ground is not taken"

static func pick_up(w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	if w._player_dead:
		return DEAD
	var id := int(r["ground_id"])
	if w._ground_items == null or w._ground_items.position_of(id) == Vector3.INF:
		return "no such item on the ground in view"
	w._pick_up_ground_item(id)
	return ""

# --- items ----------------------------------------------------------------------

## Round 922: besides the plain use, the use on a pet (OPTION_COS_TARGET and
## a u32 target): HudPanels.use_bag_slot_on_pet, with the pet window's and
## the use-on mode's own checks.
static func use_item(w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	var hud = w._hud_panels
	if hud == null:
		return "the bag window is not there"
	if bool(r["plain"]):
		return String(hud.use_bag_slot_plain(int(r["slot"])))
	if int(r.get("option", -1)) == UseItemNet.OPTION_COS_TARGET:
		return String(hud.use_bag_slot_on_pet(int(r["slot"]), int(r["target"])))
	return "only the plain use and the use on a pet (option 0xC5) are taken"

## Round 922: go berserk, as the player's key does (World3D's berserk
## command): with fewer than five orbs known to be held nothing is asked,
## as the client's own gate (0x778ac0) asks nothing then.
static func berserk(w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	var info = w._hud_player_info
	if info != null and info.hwan_known() and not info.hwan_ready():
		return "not asked: %d of 5 orbs held" % int(info.hwan_charges())
	net.berserk(net.current_character_name)
	return ""

## Round 1220: an NPC's store or storage, selected and opened as a click and
## its line do, with no window (BotNpcTalk). The server's replies reach the
## bot like every other frame.
static func npc_open(w, _net, r: Dictionary) -> String:
	if w._player_dead:
		return DEAD
	if int(r["id"]) != BotNpcTalk.STORE and int(r["id"]) != BotNpcTalk.STORAGE:
		return "only the store (1) and the storage (3) are opened"
	return String(w.bot_open_npc(int(r["entity"]), int(r["id"])))

static func npc_end(w, _net, r: Dictionary) -> String:
	return String(w.bot_leave_npc(int(r["entity"])))

static func buy(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.shop_buy(net.current_character_name, int(r["item_id"]), int(r["quantity"]))
	return ""

static func item_op(_w, net, r: Dictionary) -> String:
	match int(r["type"]):
		ItemOpNet.TYPE_SELL:
			net.sell_item_retail(int(r["src"]), int(r["count"]), int(r["npc"]))
			return ""
		ItemOpNet.TYPE_DEPOSIT:
			net.deposit_retail(int(r["src"]), int(r["dst"]), int(r["npc"]))
			return ""
	return "only the sell (type 9) and deposit (type 2) forms of 0x7034 are taken"

static func repair(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	if int(r["slot"]) != EquipmentNet.REPAIR_ALL:
		return "only repair all (slot -1) is taken"
	net.repair(net.current_character_name, EquipmentNet.REPAIR_ALL)
	return ""

static func withdraw(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.withdraw_from_storage(net.current_character_name, int(r["slot"]), int(r["quantity"]))
	return ""

# --- the dead window, the invitation, the offer -----------------------------------

## Round 935 (OURS): a teleport, sent as a destination line clicked in a
## gate's talk box sends it (World3D._on_teleport_requested), one at a time
## by the same flag, which the refusal or the zone change that follows
## clears. No talk box is opened: the server measures the range itself
## (teleport.Reach) and refuses from too far.
static func teleport(w, net, r: Dictionary) -> String:
	if w._player_dead:
		return DEAD
	if w._teleport_request_pending:
		return "a teleport is already asked and not answered"
	w._teleport_request_pending = true
	net.teleport_use(int(r["gate"]), int(r["dest"]))
	return ""

static func revive(w, _net, r: Dictionary) -> String:
	var option := int(r["option"])
	if option != 1 and option != 2:
		return "the option is 1 (the return point) or 2 (where the character lies)"
	if not w._player_dead:
		return "the character is not dead"
	w._on_revive_requested(option)
	return ""

## 0x3080 from the program answers what the client is being asked now: a
## party invitation first, else a resurrection offer.
static func answer(w, net, r: Dictionary) -> String:
	var hud = w._hud_panels
	var invited := int(net.party.pending_kind) != 0
	var offer = hud.get_node_or_null(RESURRECT_OFFER) if hud != null else null
	if bool(r["party_no"]):
		if not invited:
			return "no party invitation is waiting"
		w._on_party_answer_requested(false)
		if hud != null:
			hud.close_party_invitation()
		return ""
	if invited and bool(r["accept"]):
		w._on_party_answer_requested(true)
		if hud != null:
			hud.close_party_invitation()
		return ""
	if offer != null:
		hud.remove_child(offer)
		offer.queue_free()
		w._on_resurrect_answered(bool(r["accept"]))
		return ""
	return "nothing is waiting for an answer"

# --- chat -------------------------------------------------------------------------

## The line a player would type for the request, "" with the reason in
## `why[0]` when there is none: all chat is the text itself, a whisper
## "$<name> <text>", party chat "#<text>" (HudChat.parse_line).
static func chat_line(r: Dictionary, why: Array) -> String:
	var text := String(r["message"])
	var target := String(r["target"])
	if text == "":
		why.append("an empty line")
		return ""
	match int(r["type"]):
		HudChat.TYPE_ALL:
			if text[0] in ["/", "#", "@", "%", "&", "$"]:
				why.append("a line starting with %s is a command or another channel's" % text[0])
				return ""
			return text
		HudChat.TYPE_WHISPER:
			if target == "" or target.contains(" "):
				why.append("a whisper needs a name with no space")
				return ""
			return "$%s %s" % [target, text]
		HudChat.TYPE_PARTY:
			return "#" + text
	why.append("only all (1), whisper (2) and party (4) chat are taken")
	return ""

static func chat(w, _net, r: Dictionary) -> String:
	var why := []
	var line := chat_line(r, why)
	if line == "":
		return String(why[0])
	w._send_chat(line)
	return ""

# --- party ------------------------------------------------------------------------

static func party_create(w, _net, r: Dictionary) -> String:
	w._on_party_create_requested(int(r["target"]))
	return ""

static func party_invite(_w, net, r: Dictionary) -> String:
	net.party_invite(int(r["id"]))
	return ""

static func party_leave(_w, net, _r: Dictionary) -> String:
	net.party_leave()
	return ""

static func party_kick(_w, net, r: Dictionary) -> String:
	net.party_kick(int(r["id"]))
	return ""

# --- pets -------------------------------------------------------------------------

static func cos_command(_w, net, r: Dictionary) -> String:
	var uid := int(r["uid"])
	match int(r["command"]):
		CosNet.COMMAND_ATTACK:
			if int(r["kind"]) != -1:
				return "only a pet's attack on a monster is taken"
			net.send_cos_attack(uid, int(r["target"]))
			return ""
		CosNet.COMMAND_PICK:
			if int(r["kind"]) != -1:
				return "only the plain pick form is taken"
			net.send_cos_pick(uid, int(r["target"]))
			return ""
		CosNet.COMMAND_FOLLOW:
			net.send_cos_follow(uid)
			return ""
	return "only a pet's attack (2), pick (8) and follow (9) are taken"

static func cos_recall(_w, net, r: Dictionary) -> String:
	net.send_cos_unsummon(int(r["uid"]))
	return ""

# --- skills and the arrival's lists -------------------------------------------------

static func learn_skill(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.learn_skill(net.current_character_name, int(r["skill"]))
	return ""

static func list_monsters(_w, net, _r: Dictionary) -> String:
	net.list_monsters()
	return ""

static func list_ground(_w, net, _r: Dictionary) -> String:
	net.list_ground_items()
	return ""

static func list_stats(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.character_stats(net.current_character_name)
	return ""

static func list_bag(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.list_inventory(net.current_character_name)
	return ""

static func list_worn(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.list_equipment(net.current_character_name)
	return ""

static func list_skills(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.list_skills(net.current_character_name)
	return ""

static func skill_state(_w, net, r: Dictionary) -> String:
	if _not_own(net, r):
		return NOT_OWN
	net.skill_state(net.current_character_name)
	return ""
