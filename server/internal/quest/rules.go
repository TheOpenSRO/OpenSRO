package quest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// The quests with a behaviour of their own (round 1035). Beside the kill,
// gather, deliver and talk missions, 22 compiled quests override the
// quest's event slots (an item's use, the second and the minute tick, a
// kill, a death), each in one of a few shapes. A Rule is one such shape and
// its numbers; the runtime is session/questrules.go.
//
// A rule's shape is READ from the class's handlers. Its places are read out
// of the operator's own SR_GameServer.exe when the catalogue is exported
// (ruleSpecs below names the instruction or constant that holds each), so
// none is in this repository.

// Rule kinds.
const (
	// RulePlace: Use is used within a Spot, a bar runs Seconds, then a roll
	// under the spot's chance gives Give.
	RulePlace = "place"
	// RuleRoll: Use is used anywhere; a roll gives Give, else Junk. With
	// From, the roll turns one From into Give.
	RuleRoll = "roll"
	// RuleConvert: a counted kill turns one From into Give.
	RuleConvert = "convert"
	// RuleTarget: Use on a selected monster of Targets gives Give.
	RuleTarget = "target"
	// RuleCatch: Use on a selected monster of Targets takes it: it leaves
	// the field and Pet follows the player for Minutes; NPC takes it.
	RuleCatch = "catch"
	// RuleTrap: as RuleCatch, but the captive is the item Give.
	RuleTrap = "trap"
	// RuleSummon: Use within a Spot spawns Targets[0] beside the player, no
	// nearer than Radius.
	RuleSummon = "summon"
	// RuleWait: the quest is also done after Minutes in the world, when
	// that way was picked at its start.
	RuleWait = "wait"
	// RuleUnique: when a monster of Targets dies, everyone in its zone who
	// holds a From has it turned into Give.
	RuleUnique = "unique"
	// RuleTalk: the quest is one conversation, Pages, paid at its end.
	RuleTalk = "talk"
	// RuleDrinks: the innkeeper's game of QNO_CH_BIGMAN_1.
	RuleDrinks = "drinks"
	// RuleKeep: no behaviour; its items are taken back with the quest.
	RuleKeep = "keep"
)

// Spot is a place a rule's item works at: a region-local point and a radius.
type Spot struct {
	Region  uint16
	X, Y, Z float64
	Radius  float64
	Seconds int
	Chance  int // of 101: the engine's rand() % 101 < Chance
}

// Rule is one quest's behaviour.
type Rule struct {
	Kind string
	// Use is the item the player uses; Give what it yields; From what it is
	// made out of; Junk what a failed roll of RuleRoll leaves.
	Use, Give, From, Junk string
	Need                  int
	Chance                int
	Minutes               int
	Radius                float64
	// InTurn: spot n serves the n-th Give only (s:0x8a0aa0).
	InTurn  bool
	Spots   []Spot
	Targets []string
	Pet     string
	// Supply is how many Use are handed over at the start (0: none), and
	// again by the NPC when all are used -- once a day when Daily.
	Supply int
	Daily  bool
	// SupplyNPC gives Use again in place of the quest's own NPC, once the
	// quest SupplyAfter is done; nothing is handed over at the start then.
	SupplyNPC, SupplyAfter string
	// Pages are a RuleTalk's pages, each "text|line": the line the player
	// answers with, "?" for accept or refuse.
	Pages []string
	// Texts are the notices, by the Text* keys.
	Texts map[string]string
	// World is a RuleWorld's.
	World *WorldRule
	// Cap and Hold are the most From and Give held, Tiers the prices, and
	// Grant asks for the premium's quest grant (RuleExchange).
	Cap, Hold int
	Tiers     []Tier
	Grant     bool
}

// Rule text keys.
const (
	TextFar     = "far"     // not at a spot, or not that monster
	TextFail    = "fail"    // the roll failed
	TextFull    = "full"    // no room in the bag
	TextEnough  = "enough"  // Need reached already
	TextOK      = "ok"      // the roll succeeded
	TextBusy    = "busy"    // a captive is held
	TextTen     = "ten"     // ten minutes left
	TextFive    = "five"    // five minutes left
	TextOver    = "over"    // the time ran out
	TextDead    = "dead"    // the player died
	TextPetDead = "petdead" // the captive died
	TextDeny    = "deny"    // a conversation refused
	TextHas     = "has"     // asked for more while some are left
	// The refill talk: the page when all are used, its line, the page after
	// it, the page when today's was had, and the page with no room.
	TextUsedUp  = "usedup"
	TextReceive = "receive"
	TextGiven   = "given"
	TextNoMore  = "nomore"
	TextNoRoom  = "noroom"
)

// Text returns the rule's notice for key.
func (r *Rule) Text(key string) string {
	if r == nil {
		return ""
	}
	return r.Texts[key]
}

// CatchChance is a catch's roll threshold, of 101 (READ s:0x89d0e0 and its
// fellows): the rule's chance, less 3 for each level the captive is above
// the player.
func (r *Rule) CatchChance(captiveLevel, playerLevel int) int {
	return r.Chance - 3*max(0, captiveLevel-playerLevel)
}

// ruleSpec is a rule as this package knows it: the places by their address
// in the server's exe.
type ruleSpec struct {
	quest string
	rule  Rule
	spots []spotRef
	world *worldSpec
	// fix corrects what the decompilation does not show of the quest's own
	// declaration (loops over its missions, a conversation of its own).
	fix func(q *Quest)
}

// spotRef says where a spot's numbers are. A field position is either three
// float constants, x first and descending (floats), or operands of
// instructions (each an address of a push or mov with an immediate).
type spotRef struct {
	region uint32 // the instruction holding the region word
	floats uint32 // x's constant; y at -4, z at -8
	// x, y, z are the instructions holding whole-number coordinates.
	x, y, z uint32
	// fx, fy, fz are the float constants of a position that is neither.
	fx, fy, fz uint32
	radius     uint32
	seconds    uint32
	// secs is the wait when no instruction holds it by itself; chance the
	// roll's threshold.
	secs, chance int
}

func texts(prefix string, kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		if len(v) == 2 {
			v = prefix + v
		}
		m[kv[i]] = v
	}
	return m
}

const (
	noTarget  = "UIIT_SKILL_USE_FAIL_NONESELECTETARGET"
	tooFar    = "UIIT_MSG_QUEST_ERR_TOO_FAR_FROM_CATCH_MONSTER"
	cannotUse = "UIIT_MSG_QUEST_ERR_CANNOT_USE_ITEM"
)

// Notices every catch shares.
const (
	NoticeNoTarget  = noTarget
	NoticeTooFar    = tooFar
	NoticeCannotUse = cannotUse
)

// ruleSpecs are the behaviours READ from the compiled classes' handlers (the
// item's use at slot 1, the second tick at slot 38, the minute tick at slot
// 32, the kill at 24, a death at 39, the entry at 42).
func ruleSpecs() []ruleSpec {
	ghostBell := func(race string, at uint32) ruleSpec {
		q := "QNO_" + race + "_HWAN_1_3_1"
		return ruleSpec{quest: q, rule: Rule{Kind: RuleSummon, Use: "ITEM_QNO_CH_HWAN_1_3_02", Targets: []string{"MOB_QT_CH_TOMBSTONE_01"},
			Need: 1, Radius: 90, Give: "ITEM_QNO_CH_HWAN_1_3_03", Supply: 1, Texts: texts("SN_TALK_"+q+"_", TextFar, "10")},
			spots: []spotRef{{region: at + 0x15, floats: 0xb45f48, radius: at}}}
	}
	place := func(q, use, give string, need int, t map[string]string, spots ...spotRef) ruleSpec {
		return ruleSpec{quest: q, rule: Rule{Kind: RulePlace, Use: use, Give: give, Need: need, Texts: t}, spots: spots}
	}
	catch := func(q, use, target, pet string, minutes int, daily bool, t map[string]string) ruleSpec {
		return ruleSpec{quest: q, rule: Rule{Kind: RuleCatch, Use: use, Targets: []string{target}, Pet: pet,
			Minutes: minutes, Chance: 50, Radius: 300, Supply: 5, Daily: daily, Texts: t}}
	}
	trap := func(q, use, give, target string, t map[string]string) ruleSpec {
		return ruleSpec{quest: q, rule: Rule{Kind: RuleTrap, Use: use, Give: give, Need: 1, Targets: []string{target},
			Minutes: 20, Chance: 50, Radius: 300, Supply: 5, Daily: true, Texts: t}}
	}
	var out []ruleSpec
	out = append(out,
		// s:0x8aa700, 0x8aa630.
		place("QNO_EU_EASTEU_1", "ITEM_QNO_EU_EASTEU_3_02", "ITEM_QNO_EU_EASTEU_1_02", 5,
			texts("SN_TALK_QNO_EU_EASTEU_1_", TextFar, "09", TextFull, "10", TextEnough, "11", TextFail, "12",
				TextBusy, "SN_TALK_QNO_EU_EASTEU_3_13"),
			spotRef{region: 0x8aa84e, floats: 0xb45d64, radius: 0x8aa836, secs: 10, chance: 51}).holyWater(),
		// s:0x8c87b0, 0x8c86a0.
		place("QNO_CA_WAREHOUSE_1", "ITEM_QNO_CA_WAREHOUSE_1_02", "ITEM_QNO_CA_WAREHOUSE_1_01", 10,
			texts("SN_TALK_QNO_CA_WAREHOUSE_1_", TextFar, "08", TextFail, "09", TextFull, "10", TextBusy, cannotUse),
			spotRef{region: 0x8c890a, floats: 0xb45d4c, radius: 0x8c88f2, secs: 10, chance: 68}),
		// s:0x8ca7b0, 0x8ca6e0.
		place("QNO_CA_WAREHOUSE_3", "ITEM_QNO_CA_WAREHOUSE_3_01", "ITEM_QNO_CA_WAREHOUSE_3_02", 20,
			texts("SN_TALK_QNO_CA_WAREHOUSE_3_", TextFail, "08", TextFar, "10", TextFull, "11"),
			spotRef{region: 0x8ca8c4, floats: 0xb45d40, radius: 0x8ca8ac, secs: 10, chance: 51}),
		// s:0x8bb6c0, 0x8bb5f0.
		place("QNO_EU_IVY_2", "ITEM_QNO_EU_IVY_2_03", "ITEM_QNO_EU_IVY_2_02", 14,
			texts("SN_TALK_QNO_EU_IVY_2_", TextFar, "09", TextFail, "10", TextFull, "15", TextBusy, cannotUse),
			spotRef{region: 0x8bb7df, floats: 0xb45d58, radius: 0x8bb7c7, secs: 10, chance: 51}),
	)
	orn := place("QNO_TQ_ORNAMENT_3", "ITEM_QNO_TQ_ORNAMENT_3_01", "ITEM_QNO_TQ_ORNAMENT_3_02", 10,
		texts("SN_TALK_QNO_TQ_ORNAMENT_3_", TextFar, "12", TextFail, "13", TextFull, "14", TextBusy, cannotUse,
			TextUsedUp, "05", TextReceive, "06", TextGiven, "07", TextNoRoom, "08", TextNoMore, "09"),
		// s:0x8d6be0: four points of the tomb, one after the other.
		spotRef{region: 0x8d6d88, floats: 0xb45d34, radius: 0x8d6d91, secs: 10, chance: 51},
		spotRef{region: 0x8d6d88, floats: 0xb45d28, radius: 0x8d6e34, secs: 10, chance: 51},
		spotRef{region: 0x8d6d88, floats: 0xb45d1c, radius: 0x8d6e57, secs: 10, chance: 51},
		spotRef{region: 0x8d6d88, floats: 0xb45d10, radius: 0x8d6e7a, secs: 10, chance: 51})
	orn.rule.Supply, orn.rule.Daily = 30, true
	out = append(out, orn)
	// s:0x8a0aa0: seven peaks, in turn; the table of its stack frame.
	old := place("QNO_RM_OLDWOMAN_5", "ITEM_QNO_RM_OLDWOMAN_5_08", "ITEM_QNO_RM_OLDWOMAN_7_03", 7,
		texts("SN_TALK_QNO_RM_OLDWOMAN_5_", TextFull, "16", TextFar, "17", TextFail, "18"),
		spotRef{region: 0x8a0ba3, x: 0x8a0bab, y: 0x8a0bb3, z: 0x8a0bbb, radius: 0x8a0b7b, seconds: 0x8a0bc3, chance: 26},
		spotRef{region: 0x8a0bcb, x: 0x8a0bd6, y: 0x8a0be1, z: 0x8a0bec, radius: 0x8a0b84, seconds: 0x8a0bfe, chance: 31},
		spotRef{region: 0x8a0c09, x: 0x8a0c14, y: 0x8a0c1f, z: 0x8a0c2a, radius: 0x8a0c35, seconds: 0x8a0c40, chance: 41},
		spotRef{region: 0x8a0c4b, x: 0x8a0c56, y: 0x8a0c61, z: 0x8a0c6c, radius: 0x8a0b7b, seconds: 0x8a0c77, chance: 51},
		spotRef{region: 0x8a0c82, x: 0x8a0c8d, y: 0x8a0c98, z: 0x8a0ca3, radius: 0x8a0b84, seconds: 0x8a0cae, chance: 61},
		spotRef{region: 0x8a0cb9, x: 0x8a0cc4, y: 0x8a0ccf, z: 0x8a0cda, radius: 0x8a0b84, seconds: 0x8a0ce5, chance: 76},
		spotRef{region: 0x8a0cf0, x: 0x8a0cfb, y: 0x8a0d06, z: 0x8a0d11, radius: 0x8a0b84, secs: 40, chance: 101})
	old.rule.InTurn = true
	out = append(out, old)
	for _, race := range []string{"CH", "EU"} {
		// Europe's twins use the same items.
		q, talk := "QNO_"+race+"_HWAN_", "SN_TALK_QNO_"+race+"_HWAN_"
		const item, spirit = "ITEM_QNO_CH_WHAN_", "ITEM_QNO_CH_HWAN_1_4_0"
		// s:0x903730, 0x9038d0 (and Europe's twin, the same numbers).
		out = append(out, place(q+"2_4", item+"2_4_01", item+"2_4_02", 1,
			texts(talk+"2_4_", TextOK, "08", TextFar, "09", TextFail, "10"),
			spotRef{region: 0x90382e, x: 0x903804, y: 0x903810, z: 0x903826, radius: 0x903818, secs: 10, chance: 11}))
		// s:0x902f80.
		out = append(out, ruleSpec{quest: q + "2_3", rule: Rule{Kind: RuleTarget, Use: item + "2_3_01", Give: item + "2_3_02", Need: 1,
			Radius: 300, Targets: []string{"MOB_CH_YEOHA_CLON", "MOB_CH_YEOHA"}, Texts: texts(talk+"2_3_", TextFar, "09")}})
		// s:0x8f5f80: under 2 the spirit wanted, under 30 a lesser one.
		out = append(out, ruleSpec{quest: q + "1_4_1", rule: Rule{Kind: RuleTrap, Use: spirit + "4", Give: spirit + "1",
			Junk: spirit + "2", Need: 1, Chance: 2, Radius: 300, Targets: []string{"MOB_TK_BONEGENERAL"}, Supply: 100,
			Texts: texts(talk+"1_4_1_", TextOK, "08", TextFail, "09", TextFull, "11", TextEnough, "14")}})
	}
	for _, w := range []struct {
		q    string
		need int
	}{{"QNO_WC_WAREHOUSE_W_2", 70}, {"QNO_WC_WAREHOUSE_W_3", 130}} {
		// s:0x895bc0, 0x8970f0.
		const it = "ITEM_QNO_WC_WAREHOUSE_W_2_0"
		out = append(out, ruleSpec{quest: w.q, rule: Rule{Kind: RuleRoll, Use: it + "1", Give: it + "2", Junk: it + "3", Need: w.need, Chance: 50, Texts: map[string]string{}}})
	}
	out = append(out,
		// s:0x8bff70, 0x8bfe40.
		ruleSpec{quest: "QNO_EU_WITCH_1", rule: Rule{Kind: RuleRoll, Use: "ITEM_QNO_EU_WITCH_1_02", From: "ITEM_QNO_EU_GENERAL_5_01",
			Give: "ITEM_QNO_EU_WITCH_1_01", Need: 60, Chance: 50, Texts: texts("SN_TALK_QNO_EU_WITCH_1_", TextFail, "09", TextFull, "10")}},
		// s:0x8c0860, 0x8e4e70.
		ruleSpec{quest: "QNO_CA_GORIA_2", rule: Rule{Kind: RuleConvert, From: "ITEM_QNO_CA_GORIA_2_01", Give: "ITEM_QNO_CA_GORIA_2_02",
			Need: 70, Texts: texts("SN_TALK_QNO_CA_GORIA_2_", TextFull, "08")}},
		ruleSpec{quest: "QNO_TQ_BAEKRYOUNG_12", rule: Rule{Kind: RuleConvert, From: "ITEM_QNO_TQ_BAEKRYEONG_11_03",
			Give: "ITEM_QNO_TQ_BAEKRYEONG_12_01", Need: 100, Texts: map[string]string{}}},
		// The catches: s:0x8acad0, 0x8ae6c0 and their fellows, 0x8d19a0,
		// 0x8e1030, 0x89d0e0.
		catch("QNO_EU_EASTEU_5", "ITEM_QNO_EU_EASTEU_5_01", "MOB_EU_DOWB", "MOB_QT_01_DOWB_COS", 15, true,
			texts("SN_TALK_QNO_EU_EASTEU_5_", TextUsedUp, "05", TextNoRoom, "06", TextOver, "12", TextDead, "13", TextPetDead, "14",
				TextNoMore, "15", TextReceive, "16", TextGiven, "17", TextTen, "19", TextFive, "20", TextBusy, "21", TextFail, "22", TextFar, "23")),
		catch("QNO_EU_EASTEU_11_1", "ITEM_QNO_EU_EASTEU_11_02", "MOB_EU_LADON", "MOB_QT_01_LADON_COS", 15, true,
			texts("SN_TALK_QNO_EU_EASTEU_11_1_", TextUsedUp, "05", TextNoRoom, "06", TextOver, "09", TextDead, "10", TextPetDead, "11",
				TextReceive, "12", TextGiven, "13", TextNoMore, "14", TextTen, "16", TextFive, "17", TextBusy, "18", TextFail, "19", TextFar, "20")),
		// The captive as an item: s:0x8c19e0, 0x8c1220, 0x8c1330 and
		// EASTEU_14_1's twins.
		trap("QNO_CA_GORIA_6", "ITEM_QNO_CA_GORIA_6_01", "ITEM_QNO_CA_GORIA_6_02", "MOB_QT_01_HUNARCHER_CLON",
			texts("SN_TALK_QNO_CA_GORIA_6_", TextUsedUp, "05", TextReceive, "06", TextGiven, "07", TextNoMore, "08", TextNoRoom, "09",
				TextFull, "13", TextDead, "14", TextOver, "15", TextTen, "16", TextFive, "17", TextBusy, "18", TextFail, "20")),
		trap("QNO_EU_EASTEU_14_1", "ITEM_QNO_EU_EASTEU_14_02", "ITEM_QNO_EU_EASTEU_14_1_02", "MOB_EU_LION_CLON",
			texts("SN_TALK_QNO_EU_EASTEU_14_1_", TextUsedUp, "05", TextNoRoom, "06", TextFull, "10", TextDead, "11", TextReceive, "12",
				TextGiven, "13", TextNoMore, "14", TextOver, "15", TextTen, "16", TextFive, "17", TextBusy, "18", TextFail, "20")),
		trap("QNO_EU_GENERAL_1", "ITEM_QNO_EU_GENERAL_1_01", "ITEM_QNO_EU_GENERAL_1_02", "MOB_AM_ROGUE",
			texts("SN_TALK_QNO_EU_GENERAL_1_", TextUsedUp, "05", TextReceive, "06", TextGiven, "07", TextNoMore, "08", TextNoRoom, "09",
				TextFull, "12", TextDead, "13", TextOver, "14", TextTen, "15", TextFive, "16", TextBusy, "17", TextFail, "19")),
		// s:0x8b8c40: the flag calls the commander and an assistant (their
		// number is INFERRED); only a sharing party may.
		ruleSpec{quest: "QNO_EU_GENERAL_2", rule: Rule{Kind: RuleSummon, Use: "ITEM_QNO_EU_GENERAL_2_01",
			Targets: []string{"MOB_QT_01_ROGUE", "MOB_QT_01_ROGUE_CLON"}, Need: 1, Give: "ITEM_QNO_EU_GENERAL_2_03",
			Texts: texts("SN_TALK_QNO_EU_GENERAL_2_", TextBusy, "08", TextFar, "09")},
			spots: []spotRef{{region: 0x8b8d90, floats: 0xb460cc, radius: 0x8b8d78}},
			fix: func(q *Quest) {
				q.Missions = append([]Mission{{Type: MissionGatherFromMonster, Text: "SN_CON_QNO_EU_GENERAL_2", Targets: []string{"MOB_QT_01_ROGUE"},
					Rates: []float64{100}, Count: 1, MonsterClass: -1, Item: "ITEM_QNO_EU_GENERAL_2_03", NPC: "NPC_EU_GENERAL"}}, auxOnly(q.Missions)...)
			}},
		// s:0x8a64c0: three gathers of one loop. The first is the quest's;
		// the other two, never reported, are what the other keepers take
		// (OPEN: their own conversation, s:0x8a7240).
		ruleSpec{quest: "QNO_KT_HORSE_1", rule: Rule{Kind: RuleKeep, Texts: map[string]string{}}, fix: func(q *Quest) {
			q.Missions = []Mission{{Type: MissionGatherFromMonster, Text: "SN_CON_QNO_KT_HORSE_1",
				Targets: []string{"MOB_TK_BONEGENERAL_CLON", "MOB_TK_BONEGENERAL"}, Rates: []float64{50, 50}, Count: 250, MonsterClass: -1,
				Item: "ITEM_QNO_KT_HORSE_1_01", NPC: "NPC_KT_HORSE"}}
		}},
		// The gambler's debt: s:0x8926e0, 0x892eb0, 0x893c20 and the ferry
		// keeper's script.
		ruleSpec{quest: "QNO_WC_FERRY4_1", rule: Rule{Kind: RuleTalk, Pages: pages("SN_TALK_QNO_WC_FERRY4_1_", "01?", "03", "04", "05", "06"),
			Texts: texts("SN_TALK_QNO_WC_FERRY4_1_", TextFull, "02", TextDeny, "07", TextOK, "08")}},
		ruleSpec{quest: "QNO_CH_LOTTERY_1", rule: Rule{Kind: RuleTalk, Pages: pages("SN_TALK_QNO_CH_LOTTERY_1_", "01:02", "03:04", "05?", "06"),
			Texts: texts("SN_TALK_QNO_CH_LOTTERY_1_", TextDeny, "07", TextOK, "08")}, fix: func(q *Quest) {
			q.ConditionMask, q.Level, q.LevelArg2, q.AchievementLimit = QSCLevel|QSCQuest, 35, 25, 1
			q.StartNPCs, q.QuestNPCs, q.CompleteNPCs = []string{"NPC_CH_LOTTERY"}, []string{"NPC_CH_LOTTERY"}, []string{"NPC_CH_LOTTERY"}
		}},
		ruleSpec{quest: "QNO_CH_LOTTERY_2", rule: Rule{Kind: RuleKeep, Give: "ITEM_QNO_CH_BIGMAN_1_01", Texts: map[string]string{}}, fix: func(q *Quest) {
			menu := func(key, n string) MenuText {
				return MenuText{Key: "BASIC_MENUSTRING_" + key, Text: "SN_TALK_QNO_CH_LOTTERY_2_" + n}
			}
			q.Menus["NPC_CH_LOTTERY"] = append(q.Menus["NPC_CH_LOTTERY"], menu("REQUEST_ACCEPT_QUEST", "01"), menu("AT_DENY", "03"),
				menu("NOT_ACHIEVED", "04"), menu("INVENTORY_FULL", "05"), menu("ACHIEVED", "06"))
		}},
		ruleSpec{quest: "QNO_CH_BIGMAN_1", rule: Rule{Kind: RuleDrinks, From: "ITEM_QNO_WC_FERRY4_1_01", Give: "ITEM_QNO_CH_BIGMAN_1_01",
			Need: 50000, Texts: map[string]string{}}},
		// s:0x8c7910: a key calls the guardian, which leaves after 300 s.
		ruleSpec{quest: "QNO_CA_TREASURE_5", rule: Rule{Kind: RuleSummon, Use: "ITEM_QNO_CA_TREASURE_5_01", Targets: []string{"MOB_QT_01_ONG"},
			Need: 1, Give: "ITEM_QNO_CA_TREASURE_5_02", Supply: 5, Texts: texts("SN_TALK_QNO_CA_TREASURE_5_", TextUsedUp, "05", TextReceive, "06",
				TextGiven, "07", TextNoRoom, "08", TextFar, "17")}, spots: []spotRef{{region: 0x8c7a5f, floats: 0xb45d40, radius: 0x8c7a47}}},
		// s:0x8f41d0, 0x8fbfa0: the bell calls the tombstone's ghost.
		ghostBell("CH", 0x8f4343), ghostBell("EU", 0x8fc113),
		// s:0x8b6840: the moss calls a crab.
		ruleSpec{quest: "QNO_EU_ADVENTURER_1", rule: Rule{Kind: RuleSummon, Use: "ITEM_QNO_EU_ADVENTURER_1_01", Targets: []string{"MOB_QT_01_CRAB"},
			Need: 1, Texts: texts("SN_TALK_QNO_EU_ADVENTURER_1_", TextFar, "08", TextEnough, "09")},
			spots: []spotRef{{region: 0x8b6989, fx: 0xb45f50, fy: 0xb45b20, fz: 0xb45f4c, radius: 0x8b6971}}},
		// s:0x89e050, 0x89e670: 1,800 minutes in the world, when picked.
		ruleSpec{quest: "QNO_RM_OLDWOMAN_2", rule: Rule{Kind: RuleWait, Minutes: 1800,
			Texts: texts("SN_TALK_QNO_RM_OLDWOMAN_2_", TextOver, "13", TextReceive, "06", TextGiven, "07", TextNoMore, "08")}},
		catch("QNO_EU_EASTEU_17_1", "ITEM_QNO_EU_EASTEU_17_1_01", "MOB_EU_SIREN_CLON", "MOB_QT_01_SIREN_CLON_COS", 15, true,
			texts("SN_TALK_QNO_EU_EASTEU_17_1_", TextUsedUp, "05", TextNoRoom, "06", TextOver, "09", TextDead, "10", TextPetDead, "11",
				TextReceive, "12", TextGiven, "13", TextNoMore, "14", TextTen, "16", TextFive, "17", TextBusy, "18", TextFail, "19", TextFar, "20")),
		catch("QNO_TQ_FINDTHIEF_2", "ITEM_QNO_TQ_FINDTHIEF_2_01", "MOB_QT_TQ_THIEF_01", "MOB_QT_TQ_THIEF_01_COS", 15, true,
			texts("SN_TALK_QNO_TQ_FINDTHIEF_2_", TextUsedUp, "05", TextReceive, "06", TextGiven, "07", TextNoMore, "08", TextNoRoom, "09",
				TextOver, "12", TextDead, "13", TextPetDead, "14", TextFail, "15", TextTen, "16", TextFive, "17", TextBusy, "18", TextFar, "20")),
		catch("QNO_TQ_BAEKRYOUNG_4", "ITEM_QNO_TQ_BAEKRYEONG_4_01", "MOB_TQ_SNAKEMAN_CLON", "MOB_QT_TQ_SNAKEMAN_CLON_COS", 15, true,
			texts("SN_TALK_QNO_TQ_BAEKRYEONG_4_", TextUsedUp, "05", TextReceive, "06", TextGiven, "07", TextNoMore, "08", TextNoRoom, "09",
				TextFail, "12", TextOver, "13", TextDead, "14", TextPetDead, "15", TextBusy, "17", TextFar, "18", TextTen, "19", TextFive, "20")),
		catch("QNO_RM_FLYSHIP1_3", "ITEM_QNO_RM_FLYSHIP1_3_01", "MOB_QT_01_ANTELOPE_CLON", "MOB_QT_01_ANTELOPE_CLON_COS", 30, false,
			texts("SN_TALK_QNO_RM_FLYSHIP1_3_", TextUsedUp, "05", TextNoRoom, "06", TextOver, "10", TextPetDead, "12", TextBusy, "13",
				TextTen, "14", TextFive, "15", TextFail, "16", TextDead, "17", TextFar, "18")),
	)
	// The Pharaoh's Tomb: each lord's death turns the seal its hunters carry
	// (the scripts' QNO_UNIQUE_DEAD_MA_*, READ).
	for i, lord := range []string{"SELKIS", "NEITH", "ANUBIS", "ISIS", "HAROERIS", "SETH"} {
		n := strconv.Itoa(29 + i)
		out = append(out, ruleSpec{quest: "QNO_SD_MA_0" + n, rule: Rule{Kind: RuleUnique, From: "ITEM_QNO_SD_MA_0" + n + "_1",
			Give: "ITEM_QNO_SD_MA_0" + n + "_2", Targets: []string{"MOB_SD_" + lord}, Need: 1, Texts: map[string]string{}}})
	}
	return append(append(out, worldRules()...), oldQuests()...)
}

// holyWater is QNO_EU_EASTEU_1's: the priestess of QNO_EU_EASTEU_3 gives ten
// more a day once her own quest is done (that quest's conversation).
func (r ruleSpec) holyWater() ruleSpec {
	r.rule.Supply, r.rule.Daily = 10, true
	r.rule.SupplyNPC, r.rule.SupplyAfter = "NPC_EU_UNION2", "QNO_EU_EASTEU_3"
	for k, v := range texts("SN_TALK_QNO_EU_EASTEU_3_", TextUsedUp, "05", TextReceive, "09", TextGiven, "10", TextHas, "11",
		TextNoMore, "12", TextNoRoom, "06") {
		r.rule.Texts[k] = v
	}
	return r
}

func auxOnly(ms []Mission) []Mission {
	var out []Mission
	for _, m := range ms {
		if m.Aux {
			out = append(out, m)
		}
	}
	return out
}

// pages are a conversation's: "03" is a page with OK, "03:04" one answered
// with line 04, "03?" one to accept or refuse.
func pages(prefix string, list ...string) []string {
	var out []string
	for _, p := range list {
		text, line, own := strings.Cut(p, ":")
		if t, ask := strings.CutSuffix(p, "?"); ask {
			text, line = t, "?"
		} else if own {
			line = prefix + line
		} else {
			line = LineOK
		}
		out = append(out, prefix+text+"|"+line)
	}
	return out
}

// exeImage reads a PE image by virtual address.
type exeImage struct {
	b    []byte
	base uint32
	secs []exeSection
}

type exeSection struct{ va, raw, size uint32 }

func newExe(b []byte) *exeImage {
	if len(b) < 0x40 {
		return nil
	}
	pe := int(binary.LittleEndian.Uint32(b[0x3c:]))
	if pe < 0 || pe+24+32 > len(b) {
		return nil
	}
	x := &exeImage{b: b, base: binary.LittleEndian.Uint32(b[pe+24+28:])}
	n := int(binary.LittleEndian.Uint16(b[pe+6:]))
	o := pe + 24 + int(binary.LittleEndian.Uint16(b[pe+20:]))
	for i := 0; i < n && o+40 <= len(b); i, o = i+1, o+40 {
		x.secs = append(x.secs, exeSection{va: binary.LittleEndian.Uint32(b[o+12:]),
			size: binary.LittleEndian.Uint32(b[o+16:]), raw: binary.LittleEndian.Uint32(b[o+20:])})
	}
	return x
}

// at is n bytes at va, nil outside the image.
func (x *exeImage) at(va uint32, n int) []byte {
	for _, s := range x.secs {
		if va >= x.base+s.va && va-x.base-s.va+uint32(n) <= s.size {
			if o := int(s.raw + va - x.base - s.va); o+n <= len(x.b) {
				return x.b[o : o+n]
			}
		}
	}
	return nil
}

func (x *exeImage) float(va uint32) (float64, error) {
	b := x.at(va, 4)
	if b == nil {
		return 0, fmt.Errorf("no constant at %#x", va)
	}
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))), nil
}

// imm is the immediate of the push or mov at va.
func (x *exeImage) imm(va uint32) (int, error) {
	b := x.at(va, 12)
	if b == nil {
		return 0, fmt.Errorf("no instruction at %#x", va)
	}
	size := 4
	i := 0
	if b[0] == 0x66 {
		size, i = 2, 1
	}
	switch {
	case b[i] == 0x6a: // push imm8
		return int(int8(b[i+1])), nil
	case b[i] == 0x68 || b[i]&0xf8 == 0xb8: // push imm; mov r, imm
		i++
	case b[i] == 0xc7 && b[i+1] == 0x44 && b[i+2] == 0x24: // mov [esp+d8], imm
		i += 4
	case b[i] == 0xc7 && b[i+1] == 0x84 && b[i+2] == 0x24: // mov [esp+d32], imm
		i += 7
	default:
		return 0, fmt.Errorf("no push or mov at %#x", va)
	}
	if size == 2 {
		return int(binary.LittleEndian.Uint16(b[i:])), nil
	}
	return int(int32(binary.LittleEndian.Uint32(b[i:]))), nil
}

func (x *exeImage) str(va uint32) string {
	b := x.at(va, 1)
	if b == nil {
		return ""
	}
	o := cap(x.b) - cap(b)
	end := bytes.IndexByte(x.b[o:min(o+80, len(x.b))], 0)
	if end < 0 {
		return ""
	}
	return string(x.b[o : o+end])
}

func (r spotRef) read(x *exeImage) (Spot, error) {
	s := Spot{Seconds: r.secs, Chance: r.chance}
	var err error
	num := func(va uint32) float64 {
		v, e := x.imm(va)
		if e != nil && err == nil {
			err = e
		}
		return float64(v)
	}
	s.Region, s.Radius = uint16(num(r.region)), num(r.radius)
	if r.seconds != 0 {
		s.Seconds = int(num(r.seconds))
	}
	if r.fx != 0 {
		for _, c := range []struct {
			at uint32
			to *float64
		}{{r.fx, &s.X}, {r.fy, &s.Y}, {r.fz, &s.Z}} {
			v, e := x.float(c.at)
			if e != nil {
				return s, e
			}
			*c.to = v
		}
		return s, err
	}
	if r.floats == 0 {
		s.X, s.Y, s.Z = num(r.x), num(r.y), num(r.z)
		return s, err
	}
	for i, p := range []*float64{&s.X, &s.Y, &s.Z} {
		v, e := x.float(r.floats - uint32(4*i))
		if e != nil {
			return s, e
		}
		*p = v
	}
	return s, err
}

// applyRules gives the catalogue's quests their behaviours, the places read
// from the server's exe. It returns the quests whose places could not be
// read (another build of the exe): they stay without a rule, not playable.
func applyRules(byCode map[string]*Quest, exe *exeImage) (failed []string) {
	for _, sp := range ruleSpecs() {
		q := byCode[sp.quest]
		if q == nil || q.Source != SourceCompiled && q.Source != SourceScript {
			continue
		}
		r := sp.rule
		ok := len(sp.spots) == 0 && sp.world == nil || exe != nil
		if ok && sp.world != nil {
			w, err := sp.world.read(exe)
			r.World, ok = w, err == nil
		}
		for _, ref := range sp.spots {
			if !ok {
				break
			}
			s, err := ref.read(exe)
			if err != nil || s.Region == 0 || s.Radius <= 0 || s.Radius > 5000 {
				ok = false
				break
			}
			r.Spots = append(r.Spots, s)
		}
		if !ok {
			failed = append(failed, sp.quest)
			continue
		}
		q.Rule = &r
		if sp.fix != nil {
			sp.fix(q)
			for i := range q.Missions {
				q.Missions[i].Index = i
			}
		}
	}
	return failed
}

// The rule as text (quest_rules.csv): "k=v" pairs.

func (r *Rule) encode() string {
	var out []string
	add := func(k, v string) {
		if v != "" && v != "0" {
			out = append(out, k+"="+v)
		}
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	add("use", r.Use)
	add("give", r.Give)
	add("from", r.From)
	add("junk", r.Junk)
	add("need", itoa(r.Need))
	add("chance", itoa(r.Chance))
	add("minutes", itoa(r.Minutes))
	add("radius", f(r.Radius))
	add("pet", r.Pet)
	add("supply", itoa(r.Supply))
	add("daily", btoa(r.Daily))
	add("inturn", btoa(r.InTurn))
	add("supplynpc", r.SupplyNPC)
	add("cap", itoa(r.Cap))
	add("hold", itoa(r.Hold))
	add("grant", btoa(r.Grant))
	for _, t := range r.Tiers {
		add("tier", itoa(t.Count)+":"+itoa(t.SP))
	}
	add("supplyafter", r.SupplyAfter)
	for _, p := range r.Pages {
		add("page", p)
	}
	for _, t := range r.Targets {
		add("target", t)
	}
	for _, s := range r.Spots {
		add("spot", strings.Join([]string{itoa(int(s.Region)), f(s.X), f(s.Y), f(s.Z), f(s.Radius), itoa(s.Seconds), itoa(s.Chance)}, ":"))
	}
	r.World.encode(add)
	for _, k := range sortedKeys(r.Texts) {
		add("text."+k, r.Texts[k])
	}
	return strings.Join(out, ";")
}

func decodeRule(kind, s string) (*Rule, error) {
	r := &Rule{Kind: kind, Texts: map[string]string{}}
	if kind == RuleWorld {
		r.World = &WorldRule{}
	}
	for _, kv := range split(s) {
		k, v, _ := strings.Cut(kv, "=")
		if r.World != nil {
			if own, err := r.World.decode(k, v); err != nil {
				return nil, err
			} else if own {
				continue
			}
		}
		switch k {
		case "use":
			r.Use = v
		case "give":
			r.Give = v
		case "from":
			r.From = v
		case "junk":
			r.Junk = v
		case "need":
			r.Need = atoi(v)
		case "chance":
			r.Chance = atoi(v)
		case "minutes":
			r.Minutes = atoi(v)
		case "radius":
			r.Radius, _ = strconv.ParseFloat(v, 64)
		case "pet":
			r.Pet = v
		case "supply":
			r.Supply = atoi(v)
		case "daily":
			r.Daily = v == "1"
		case "inturn":
			r.InTurn = v == "1"
		case "cap":
			r.Cap = atoi(v)
		case "hold":
			r.Hold = atoi(v)
		case "grant":
			r.Grant = v == "1"
		case "tier":
			n, sp, _ := strings.Cut(v, ":")
			r.Tiers = append(r.Tiers, Tier{atoi(n), atoi(sp)})
		case "supplynpc":
			r.SupplyNPC = v
		case "supplyafter":
			r.SupplyAfter = v
		case "page":
			r.Pages = append(r.Pages, v)
		case "target":
			r.Targets = append(r.Targets, v)
		case "spot":
			p := strings.Split(v, ":")
			if len(p) != 7 {
				return nil, fmt.Errorf("a spot of %d fields, want 7", len(p))
			}
			var n [7]float64
			for i := range p {
				var err error
				if n[i], err = strconv.ParseFloat(p[i], 64); err != nil {
					return nil, err
				}
			}
			r.Spots = append(r.Spots, Spot{Region: uint16(n[0]), X: n[1], Y: n[2], Z: n[3], Radius: n[4], Seconds: int(n[5]), Chance: int(n[6])})
		default:
			if key, ok := strings.CutPrefix(k, "text."); ok {
				r.Texts[key] = v
			}
		}
	}
	return r, nil
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
