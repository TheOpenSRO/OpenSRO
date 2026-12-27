extends RefCounted
class_name BotRequests

## Round 910 (OURS): the requests the bot bridge takes, as data
## (docs/protocol/bot_bridge.md, "The requests"). One line an entry: the
## request's opcode as a client sends it to the server, the name the doc and
## the log use, the decoder that reads the client's own layout back (it
## lives beside its encoder in scripts/net) and the function that carries it
## out (BotActions). An opcode with no line here is refused and never
## reaches the server; nothing is forwarded as it came.
static func entries() -> Array:
	return [
		[DestMoveNet.OP_MOVEMENT_REQUEST, "walk", DestMoveNet.decode_request, BotActions.walk],
		[WorldNet.OP_MOVE, "stop", WorldNet.decode_move, BotActions.stop],
		[TeleportNet.OP_USE, "teleport", TeleportNet.decode_use, BotActions.teleport],
		[CombatNet.OP_ATTACK, "attack", CombatNet.decode_attack, BotActions.attack],
		[CombatNet.OP_BERSERK, "berserk", RequestReader.name_only, BotActions.berserk],
		[SkillNet.OP_USE, "skill", SkillNet.decode_use, BotActions.skill],
		[GroundItemsNet.OP_PICK_UP, "pick up", GroundItemsNet.decode_pick_up, BotActions.pick_up],
		[UseItemNet.OP_USE_ITEM, "use item", UseItemNet.decode_use, BotActions.use_item],
		[NpcTalkNet.OP_OPEN, "open an NPC's store", NpcTalkNet.decode_open_request, BotActions.npc_open],
		[NpcTalkNet.OP_END, "leave an NPC", NpcTalkNet.decode_end_request, BotActions.npc_end],
		[ShopNet.OP_BUY, "buy", ShopNet.decode_buy, BotActions.buy],
		[ItemOpNet.OP_MOVE, "sell / deposit", ItemOpNet.decode_move_request, BotActions.item_op],
		[EquipmentNet.OP_REPAIR, "repair all", EquipmentNet.decode_repair_request, BotActions.repair],
		[StorageNet.OP_WITHDRAW, "withdraw", StorageNet.decode_move, BotActions.withdraw],
		[WorldNet.OP_REVIVE, "revive", WorldNet.decode_revive, BotActions.revive],
		[PartyNet.OP_REQUEST, "answer", PartyNet.request_answer, BotActions.answer],
		[ChatNet.OP_SEND, "chat", ChatNet.decode_send, BotActions.chat],
		[PartyNet.OP_CREATE, "party create", PartyNet.request_create, BotActions.party_create],
		[PartyNet.OP_INVITE, "party invite", PartyNet.request_u32, BotActions.party_invite],
		[PartyNet.OP_LEAVE, "party leave", PartyNet.request_leave, BotActions.party_leave],
		[PartyNet.OP_KICK, "party kick", PartyNet.request_u32, BotActions.party_kick],
		[CosNet.OP_COMMAND, "pet command", CosNet.decode_command, BotActions.cos_command],
		[CosNet.OP_UNSUMMON, "pet recall", CosNet.decode_uid, BotActions.cos_recall],
		[SkillNet.OP_LEARN, "learn skill", SkillNet.decode_learn, BotActions.learn_skill],
		[CombatNet.OP_MONSTER_LIST, "monster list", CombatNet.decode_monster_list, BotActions.list_monsters],
		[GroundItemsNet.OP_LIST, "ground list", GroundItemsNet.decode_list, BotActions.list_ground],
		[StatsNet.OP_STATS, "own stats", StatsNet.decode_request, BotActions.list_stats],
		[InventoryNet.OP_LIST, "bag list", InventoryNet.decode_list_request, BotActions.list_bag],
		[EquipmentNet.OP_LIST, "worn list", EquipmentNet.decode_list_request, BotActions.list_worn],
		[SkillNet.OP_LIST, "skill list", SkillNet.decode_list, BotActions.list_skills],
		[SkillNet.OP_STATE, "skill state", SkillNet.decode_list, BotActions.skill_state],
	]

## entries() by opcode: {opcode: [name, decoder, action]}.
static func table() -> Dictionary:
	var out := {}
	for e in entries():
		assert(not out.has(int(e[0])), "BotRequests: two entries for one opcode")
		out[int(e[0])] = [String(e[1]), e[2], e[3]]
	return out
