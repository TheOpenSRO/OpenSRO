package quest

// Round 1095: four quests written before the original's quest classes had a
// DeclareQuestContent. Each is one handler (vtable slot 2) that says
// everything itself, so their setup is stated here as it was READ:
// CQSP_ALL_POTION_1 (s:0x88b2a0, 0x88b760), CQSP_ALL_POTION_3 (s:0x88e7c0,
// 0x88ee70), CQNO_WC_SOLDIER_SO_1 (s:0x89a2a6, 0x89aa00) and
// CQNO_WC_PRIEST3_1 (s:0x8983f0, 0x898b80).

const (
	// RuleExchange: every kill may drop a From (Chance percent, by the EXP's
	// level window), Cap held at most. The quest's NPCs give one Give for
	// Need of them, Hold held at most; with Tiers they pay SP by the number.
	RuleExchange = "exchange"
	// RuleRelay: the deliveries are made in turn, each NPC handing over what
	// the next is brought, after a conversation of its own.
	RuleRelay = "relay"
	// RuleSpoil: what is gathered is worth nothing after Minutes: it turns
	// into Junk and the quest is over.
	RuleSpoil = "spoil"
)

// Tier is one of a RuleExchange's prices: Count From for SP skill points.
type Tier struct{ Count, SP int }

// Menu keys these quests have beside the original's.
const (
	MenuHoldFull   = "OWN_HOLD_FULL"   // no more Give may be held
	MenuChoose     = "OWN_CHOOSE"      // which tier
	MenuShort      = "OWN_SHORT"       // too few for the tier picked
	MenuPage       = "OWN_PAGE"        // a relay NPC's pages, in order
	MenuTake       = "OWN_TAKE"        // taken over
	MenuRefuse     = "OWN_REFUSE"      // not taken over
	MenuAgain      = "OWN_AGAIN"       // been here
	MenuNoRoom     = "OWN_NO_ROOM"     // no room for what is handed over
	MenuTakeNotice = "OWN_TAKE_NOTICE" // the notice after it
)

var potionNPCs = []string{"NPC_CH_POTION", "NPC_WC_POTION", "NPC_KT_POTION", "NPC_EU_POTION", "NPC_CA_POTION"}

// menus gives npc the texts prefix+n under the keys kv names in turn.
func menus(q *Quest, npc, prefix string, kv ...string) {
	for i := 0; i+1 < len(kv); i += 2 {
		key := kv[i]
		if len(key) < 4 || key[:4] != "OWN_" {
			key = "BASIC_MENUSTRING_" + key
		}
		q.Menus[npc] = append(q.Menus[npc], MenuText{Key: key, Text: prefix + kv[i+1]})
	}
}

func oldQuests() []ruleSpec {
	at := func(q *Quest, level, limit int, npcs ...string) {
		q.ConditionMask, q.Level, q.AchievementLimit = QSCLevel, level, limit
		q.StartNPCs, q.QuestNPCs, q.CompleteNPCs = npcs, npcs, npcs
		q.Menus = map[string][]MenuText{}
	}
	greet := func(q *Quest) {
		for _, npc := range q.QuestNPCs {
			q.Menus[npc] = append(q.Menus[npc], MenuText{Key: "BASIC_MENUSTRING_GREETING", Text: "SN_" + npc + "_QS"})
		}
	}
	return []ruleSpec{
		{quest: "QSP_ALL_POTION_1", rule: Rule{Kind: RuleExchange, From: "ITEM_QSP_ALL_POTION_1_02", Give: "ITEM_QSP_ALL_POTION_1_01",
			Need: 10, Chance: 5, Cap: 300, Hold: 30, Texts: map[string]string{}}, fix: func(q *Quest) {
			at(q, 20, 0, potionNPCs...)
			greet(q)
			const p = "SN_TALK_QSP_ALL_POTION_1_"
			// Per NPC: the offer, too few, no room, thanks, thirty held.
			for i, n := range [][5]string{{"01", "02", "03", "04", "23"}, {"01", "02", "03", "04", "23"}, {"13", "14", "15", "16", "24"},
				{"18", "19", "20", "21", "25"}, {"18", "19", "20", "21", "25"}} {
				menus(q, potionNPCs[i], p, "REQUEST_ACCEPT_QUEST", n[0], "NOT_ACHIEVED", n[1], "INVENTORY_FULL", n[2], "ACHIEVED", n[3], MenuHoldFull, n[4])
			}
			q.Missions = []Mission{{Type: MissionGatherFromMonster, Text: "SN_CON_QSP_ALL_POTION_1", Count: 300, MonsterClass: -1, Item: "ITEM_QSP_ALL_POTION_1_02"}}
		}},
		{quest: "QSP_ALL_POTION_3", rule: Rule{Kind: RuleExchange, From: "ITEM_QSP_ALL_POTION_3_01", Chance: 5, Cap: 500, Grant: true,
			Texts: map[string]string{TextEnough: "SN_TALK_QSP_ALL_POTION_3_13"}}, fix: func(q *Quest) {
			at(q, q.Level, 0, potionNPCs...)
			greet(q)
			const p = "SN_TALK_QSP_ALL_POTION_3_"
			// The offer, taken, refused, too few, too few for that, which, done.
			for i, n := range [][7]string{{"01", "02", "03", "04", "05", "06", "12"}, {"01", "02", "03", "04", "05", "06", "12"},
				{"14", "15", "16", "17", "18", "19", "20"}, {"21", "22", "23", "24", "25", "26", "27"}, {"21", "22", "23", "24", "25", "26", "27"}} {
				menus(q, potionNPCs[i], p, "REQUEST_ACCEPT_QUEST", n[0], "AT_ACCEPT", n[1], "AT_DENY", n[2], "NOT_ACHIEVED", n[3],
					MenuShort, n[4], MenuChoose, n[5], "ACHIEVED", n[6])
			}
			q.Rule.Pages = []string{p + "07", p + "08", p + "09", p + "10", p + "11"}
			// refquestrewarditems.txt: a number of seeds and the SP for it.
			for _, it := range q.Reward.Items {
				if it.Need > 0 {
					q.Rule.Tiers = append(q.Rule.Tiers, Tier{it.Need, it.Count})
				}
			}
			q.Reward.Items = nil
			q.Missions = []Mission{{Type: MissionGatherFromMonster, Text: "SN_CON_QSP_ALL_POTION_3_01", Count: 500, MonsterClass: -1, Item: "ITEM_QSP_ALL_POTION_3_01"}}
		}},
		{quest: "QNO_WC_SOLDIER_SO_1", rule: Rule{Kind: RuleRelay, Texts: map[string]string{}}, fix: func(q *Quest) {
			at(q, 54, 1, "NPC_WC_SOLDIER_SO")
			q.QuestNPCs = []string{"NPC_WC_SOLDIER_SO", "NPC_CH_ISLAM", "NPC_KT_HORSE"}
			greet(q)
			q.ConditionMask |= QSCQuest
			q.Requires = []string{"QNO_WC_GENARAL_SW_1"}
			const p = "SN_TALK_QNO_WC_SOLDIER_SO_1_"
			menus(q, "NPC_WC_SOLDIER_SO", p, "REQUEST_ACCEPT_QUEST", "01", "AT_ACCEPT", "02", "AT_DENY", "03", "NOT_ACHIEVED", "04",
				"INVENTORY_FULL", "05", "MIDDLE_ACHIEVED", "06", "ACHIEVED", "22")
			menus(q, "NPC_CH_ISLAM", p, MenuPage, "08", MenuPage, "09", MenuTake, "10", MenuRefuse, "11", MenuAgain, "12", MenuNoRoom, "13", MenuTakeNotice, "14")
			menus(q, "NPC_KT_HORSE", p, MenuPage, "16", MenuPage, "17", MenuPage, "18", MenuTake, "19", MenuRefuse, "20", MenuAgain, "21", MenuTakeNotice, "23")
			q.Missions = nil
			for i, npc := range []string{"NPC_CH_ISLAM", "NPC_KT_HORSE", "NPC_WC_SOLDIER_SO"} {
				n := string(rune('1' + i))
				q.Missions = append(q.Missions, Mission{Type: MissionDeliverItem, Text: "SN_CON_QNO_WC_SOLDIER_SO_1_0" + n, NPC: npc,
					Count: 1, MonsterClass: -1, Deliver: []ItemCount{{Code: "ITEM_QNO_WC_SOLDIER_SO_1_0" + n, Count: 1}}})
			}
		}},
		{quest: "QNO_WC_PRIEST3_1", rule: Rule{Kind: RuleSpoil, Minutes: 15, Junk: "ITEM_QNO_WC_PRIEST3_1_02",
			Texts: map[string]string{TextOK: "SN_TALK_QNO_WC_PRIEST3_1_07", TextOver: "SN_TALK_QNO_WC_PRIEST3_1_08"}}, fix: func(q *Quest) {
			at(q, 59, 1, "NPC_WC_PRIEST3")
			greet(q)
			menus(q, "NPC_WC_PRIEST3", "SN_TALK_QNO_WC_PRIEST3_1_", "REQUEST_ACCEPT_QUEST", "01", "AT_ACCEPT", "02", "AT_DENY", "03",
				"NOT_ACHIEVED", "04", "INVENTORY_FULL", "05", "ACHIEVED", "06")
			q.Missions = []Mission{{Type: MissionGatherFromMonster, Text: "SN_CON_QNO_WC_PRIEST3_1", Targets: []string{"MOB_DH_NACHAL_CLON", "MOB_DH_NACHAL"},
				Rates: []float64{20, 20}, Count: 1, MonsterClass: -1, Item: "ITEM_QNO_WC_PRIEST3_1_01", NPC: "NPC_WC_PRIEST3"}}
		}},
	}
}

// Relay is the delivery of a RuleRelay quest that is due, len(Missions) when
// all are made.
func Relay(q *Quest, s *State) int {
	for i, m := range q.Missions {
		if i >= len(s.Counts) || s.Counts[i] < Required(m) {
			return i
		}
	}
	return len(q.Missions)
}

// StepRelay makes delivery i of q and returns what is taken and handed over.
func StepRelay(l Log, q *Quest, i int) (take, give []ItemCount, ok bool) {
	s := l[q.ID]
	if s == nil || s.Status != StatusAchieving || i+1 >= len(q.Missions) || Relay(q, s) != i {
		return nil, nil, false
	}
	step(q, s, i, "")
	return q.Missions[i].Deliver, q.Missions[i+1].Deliver, true
}

// Exchange is how many Give the player gets for held From when he has give
// of them already.
func (r *Rule) Exchange(held, give int) int {
	if r.Need <= 0 {
		return 0
	}
	return max(0, min(held/r.Need, r.Hold-give))
}

// Finish ends an exchange quest: it can be taken again.
func Finish(l Log, q *Quest) bool {
	s := l[q.ID]
	if s == nil || !l.Active(q.ID) {
		return false
	}
	s.Status, s.Counts, s.Left, s.Held = StatusAchieved, nil, 0, 0
	s.Achieved++
	return true
}
