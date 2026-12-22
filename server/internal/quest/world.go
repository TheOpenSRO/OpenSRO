package quest

import (
	"fmt"
	"strconv"
	"strings"
)

// The quests that run in a world of their own (round 1037, quests.md 7b): the
// class's OnUpdate / OnDead handlers spawn its monsters and time it, and are
// one of the three shapes of gameworld.QuestScript.

// RuleWorld is a quest whose missions are done in its own world.
const RuleWorld = "world"

// Rule text keys of a RuleWorld.
const (
	TextPage      = "page"      // what the NPC says while the quest is under way
	TextEnter     = "enter"     // the line that enters
	TextTransport = "transport" // a trade transport is out, or a job suit on
	TextNotParty  = "notparty"
	TextNotLeader = "notleader"
	TextLost      = "lost" // what the entry needs is gone
	TextBegin     = "begin"
	TextPass      = "pass"
	TextPaid      = "paid"     // the reward's page after a conversation
	TextStranded  = "stranded" // under way, but its world is gone: start again
)

// WorldStage is one boss: its words before the fight, its last ones, and what
// it says when it has won.
type WorldStage struct {
	Monster string
	Says    []string
	Dies    string
	Wins    string
	// World, Millis and Fight are the stage's own when each stage has a world
	// of its own; the party goes on from one to the next.
	World  string
	Millis int
	Fight  int
}

// WorldLine is an escort's words and the seconds they stand.
type WorldLine struct {
	Key  string
	Secs int
}

// WorldRule is a RuleWorld's world and script.
type WorldRule struct {
	World string // the world's code name
	Shape string // gameworld.QuestWorld*
	Scene string // the client's scene at the arrival
	Party bool   // a sharing party's, entered by its leader; else one player's
	// ByItem: entered by using the rule's Use at one of its Spots; else by
	// the NPC's page.
	ByItem bool
	// Hand: the start hands out Use and From (no mission does).
	Hand bool
	// Millis is how long the world may stay open.
	Millis int
	// Fight is a boss world's time in minutes.
	Fight int
	// Boss and Add are the other shapes' monsters, AddEvery the seconds
	// between two Adds, counted from a death with AddAfterDeath.
	Boss, Add     string
	AddEvery      int
	AddAfterDeath bool
	Stages        []WorldStage
	// BossAt and AddAt are where they stand: a point, the
	// monster Near to Far from it. With no BossAt a boss comes that far
	// from a player.
	BossAt, AddAt *Spot
	Near, Far     float64
	// First is how much farther than that the first boss comes.
	First float64
	// SceneSecs is the scene's length: before the escort, or all there is;
	// AfterSecs the one's played where the escort ends.
	SceneSecs, AfterSecs int
	// Escort is who comes along to one of the rule's Spots; Hello what it
	// says at first, Lines at the end.
	Escort, Hello string
	Lines         []WorldLine
	// Door is the NPC who lets in, when it is not the one who pays; Toll the
	// item the entry takes.
	Door, Toll string
	// Auto: paid in the world itself. Next: the quest that then starts by
	// itself, in its own world. Back: the quest to do again when this one is
	// given up or lost.
	Auto       bool
	Next, Back string
	// Out is where the way out leads, nil for where the player came from.
	Out *Spot
}

// worldSpec is a WorldRule and where its numbers are in the server's exe.
type worldSpec struct {
	rule          WorldRule
	millis        uint32 // the world's life, an instruction's operand
	bossAt, addAt pointRef
	out           pointRef
	stages        []uint32 // the stages' own worlds' lives
}

// pointRef is a point of floats: the instruction with the region, then the
// constants (y 0: none, the ground's).
type pointRef struct{ region, x, y, z uint32 }

func (p pointRef) read(x *exeImage) (*Spot, error) {
	if p.region == 0 {
		return nil, nil
	}
	region, err := x.imm(p.region)
	if err != nil {
		return nil, err
	}
	s := &Spot{Region: uint16(region)}
	for _, c := range []struct {
		at uint32
		to *float64
	}{{p.x, &s.X}, {p.y, &s.Y}, {p.z, &s.Z}} {
		if c.at == 0 {
			continue
		}
		if *c.to, err = x.float(c.at); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (w worldSpec) read(x *exeImage) (*WorldRule, error) {
	r := w.rule
	n, err := x.imm(w.millis)
	if err != nil {
		return nil, err
	}
	if n < 30000 || n > 7200000 {
		return nil, fmt.Errorf("a world's life of %d ms", n)
	}
	r.Millis = n
	if r.BossAt, err = w.bossAt.read(x); err != nil {
		return nil, err
	}
	if r.AddAt, err = w.addAt.read(x); err != nil {
		return nil, err
	}
	r.Stages = append([]WorldStage(nil), r.Stages...)
	for i, at := range w.stages {
		if r.Stages[i].Millis, err = x.imm(at); err != nil {
			return nil, err
		}
	}
	r.Out, err = w.out.read(x)
	return &r, err
}

// killOnly leaves a world quest its kill: the other missions of the class are
// what its script gives and takes.
func killOnly(q *Quest) {
	var out []Mission
	for _, m := range q.Missions {
		if m.Type == MissionKillMonster || m.Aux && m.Type == MissionGatherFromNPC {
			out = append(out, m)
		}
	}
	q.Missions = out
}

func worldRules() []ruleSpec {
	var out []ruleSpec
	talk := func(q, n string) string { return "SN_TALK_" + q + "_" + n }
	stage := func(q, mob, says, dies, wins string) WorldStage {
		st := WorldStage{Monster: mob, Dies: talk(q, dies), Wins: talk(q, wins)}
		for _, n := range strings.Split(says, " ") {
			st.Says = append(st.Says, talk(q, n))
		}
		return st
	}
	add := func(q string, r Rule, w worldSpec, spots ...spotRef) {
		r.Kind = RuleWorld
		w.rule.World = "INS_" + q
		out = append(out, ruleSpec{quest: q, rule: r, spots: spots, world: &w, fix: killOnly})
	}
	for _, c := range []struct {
		race           string
		life11, life21 uint32
		life15, life25 uint32
		boss, add      pointRef // the arena's, for the first test
		boss2, add2    pointRef
		ghost, ghost2  pointRef
	}{
		{race: "CH", life11: 0x8f2c2b, life21: 0x9022bb, life15: 0x8f809b, life25: 0x90549b,
			boss: pointRef{0x8f12dc, 0xb460a0, 0xb4609c, 0xb46098}, add: pointRef{0x8f1576, 0xb460a0, 0xb4609c, 0xb46098},
			boss2: pointRef{0x9006bc, 0xb460a0, 0xb4609c, 0xb46098}, add2: pointRef{0x900956, 0xb460a0, 0xb4609c, 0xb46098},
			ghost: pointRef{0x8f690f, 0xb46094, 0xb46090, 0xb4608c}, ghost2: pointRef{0x903ebf, 0xb46094, 0xb46090, 0xb4608c}},
		{race: "EU", life11: 0x8fa8db, life21: 0x90805b, life15: 0x8ff77b, life25: 0x90b1cb,
			boss: pointRef{0x8f8f8c, 0xb46088, 0xb46064, 0xb46084}, add: pointRef{0x8f9226, 0xb46080, 0xb46064, 0xb4607c},
			boss2: pointRef{0x90647c, 0xb46088, 0xb46064, 0xb46084}, add2: pointRef{0x906716, 0xb46080, 0xb46064, 0xb4607c},
			ghost: pointRef{0x8fe18f, 0xb46078, 0xb46074, 0xb46070}, ghost2: pointRef{0x909bef, 0xb46078, 0xb46074, 0xb46070}},
	} {
		// s:0x8f1130, 0x8f8de0: the captain's test.
		q := "QNO_" + c.race + "_HWAN_1_1"
		mob := "MOB_QT_" + c.race + "_SOLDIER_0"
		add(q, Rule{Texts: texts("SN_TALK_"+q+"_", TextPage, "04", TextEnter, "05", TextFail, "08", TextPass, "09", TextTransport, "10", TextFive, "11")},
			worldSpec{millis: c.life11, bossAt: c.boss, addAt: c.add,
				rule: WorldRule{Shape: "test", Boss: mob + "1_1", Add: mob + "1_2", AddEvery: 30, Near: 90, Far: 100}})
		// s:0x900510, 0x9062d0: the general's, with traps that hold a
		// soldier for ten seconds (s:0x9024d0).
		q = "QNO_" + c.race + "_HWAN_2_1"
		add(q, Rule{Use: "ITEM_QNO_" + c.race + "_WHAN_2_1_01", Supply: 50, Radius: 300, Targets: []string{mob + "2_1", mob + "2_2"},
			Texts: texts("SN_TALK_"+q+"_", TextPage, "04", TextEnter, "05", TextNoRoom, "06", TextUsedUp, "07", TextReceive, "08", TextGiven, "09",
				TextFail, "11", TextPass, "12", TextTransport, "13", TextFive, "14")},
			worldSpec{millis: c.life21, bossAt: c.boss2, addAt: c.add2,
				rule: WorldRule{Shape: "test", Boss: mob + "2_1", Add: mob + "2_2", AddEvery: 600, AddAfterDeath: true, Near: 90, Far: 100}})
		// s:0x8f6720, 0x903cd0 and Europe's: the ghosts.
		q = "QNO_" + c.race + "_HWAN_1_5"
		add(q, Rule{From: "ITEM_" + q + "_01", Give: "ITEM_QNO_CH_HWAN_1_5_02",
			Texts: texts("SN_TALK_"+q+"_", TextPage, "03", TextEnter, "04", TextOK, "07", TextFail, "09", TextFive, "10", TextTransport, "11")},
			worldSpec{millis: c.life15, bossAt: c.ghost, rule: WorldRule{Shape: "ghost", Scene: q, Boss: "MOB_QT_CH_CHARGHOST_01"}})
		q = "QNO_" + c.race + "_HWAN_2_5"
		add(q, Rule{From: "ITEM_" + q + "_01", Give: "ITEM_QNO_CH_HWAN_2_5_02",
			Texts: texts("SN_TALK_"+q+"_", TextPage, "03", TextEnter, "04", TextOK, "08", TextFail, "09", TextFive, "10", TextTransport, "11")},
			worldSpec{millis: c.life25, bossAt: c.ghost2, rule: WorldRule{Shape: "ghost", Scene: q, Boss: "MOB_QT_CH_CHARGHOST_02"}})
	}
	// s:0x8a1940, 0x8a3690: Demon Shaitan and his mother's message.
	q := "QNO_RM_OLDWOMAN_6"
	add(q, Rule{From: "ITEM_QNO_RM_OLDWOMAN_7_03", Give: "ITEM_QNO_RM_OLDWOMAN_7_01", Daily: true,
		Texts: texts("SN_TALK_"+q+"_", TextPage, "07", TextEnter, "28", TextOK, "21", TextNotParty, "06", TextNotLeader, "26", TextLost, "29", TextNoMore, "18",
			TextTen, "30", TextFive, "31", TextBegin, "34", TextTransport, "35")},
		worldSpec{millis: 0x8a3ecc, rule: WorldRule{Shape: "boss", Party: true, Fight: 20, Near: 20, Far: 100,
			Stages: []WorldStage{stage(q, "MOB_QT_01_TAHOMET", "25 08 09 10 11", "12", "17")}}})
	// s:0x8c25b0, 0x8c47e0: the big drum calls Goria.
	q = "QNO_CA_GORIA_7"
	add(q, Rule{Use: "ITEM_QNO_CA_GORIA_7_03", Supply: 1,
		Texts: texts("SN_TALK_"+q+"_", TextUsedUp, "05", TextReceive, "06", TextGiven, "07", TextNoRoom, "08", TextOK, "10", TextNotParty, "11",
			TextNotLeader, "12", TextFar, "13", TextTen, "16", TextFive, "17", TextBegin, "25", TextTransport, "26")},
		worldSpec{millis: 0x8c459c, rule: WorldRule{Shape: "boss", Party: true, ByItem: true, Fight: 20, Near: 20, Far: 100,
			Stages: []WorldStage{stage(q, "MOB_QT_01_HUNLANCER", "14", "15", "23")}}},
		spotRef{region: 0x8c4962, fx: 0xb46030, fy: 0xb4602c, fz: 0xb46028, radius: 0x8c494a})
	// The tomb's four generals, one after the other: s:0x8dc800, 0x8df690;
	// s:0x8d7e10, 0x8dad20; s:0x8d2ef0, 0x8d5920.
	q = "QNO_TQ_STONEBOARD_4"
	add(q, Rule{Use: "ITEM_" + q + "_03", From: "ITEM_" + q + "_01", Give: "ITEM_" + q + "_02",
		Texts: texts("SN_TALK_"+q+"_", TextOK, "22", TextNotParty, "23", TextNotLeader, "24", TextFar, "25", TextTen, "26", TextFive, "27",
			TextBegin, "28", TextTransport, "29")},
		worldSpec{millis: 0x8df42c, rule: WorldRule{Shape: "boss", Party: true, ByItem: true, Hand: true, Fight: 30, Near: 20, Far: 100,
			Stages: []WorldStage{stage(q, "MOB_QT_TQ_TOMBGENERAL1", "08", "09", "10"), stage(q, "MOB_QT_TQ_TOMBGENERAL2", "11", "12", "13"),
				stage(q, "MOB_QT_TQ_TOMBGENERAL3", "14", "15", "16"), stage(q, "MOB_QT_TQ_TOMBGENERAL4", "17", "18", "19")}}},
		spotRef{region: 0x8df82c, fx: 0xb46018, fy: 0xb45bb8, fz: 0xb46014, radius: 0x8df835},
		spotRef{region: 0x8df82c, fx: 0xb46010, fy: 0xb45bb8, fz: 0xb4600c, radius: 0x8df886})
	q = "QNO_TQ_ORNAMENT_4"
	add(q, Rule{Use: "ITEM_" + q + "_04", From: "ITEM_" + q + "_01", Give: "ITEM_" + q + "_02",
		Texts: texts("SN_TALK_"+q+"_", TextOK, "20", TextNotParty, "21", TextNotLeader, "22", TextFar, "23", TextTen, "24", TextFive, "25",
			TextBegin, "26", TextTransport, "27")},
		worldSpec{millis: 0x8daa0f, rule: WorldRule{Shape: "boss", Party: true, ByItem: true, Hand: true, Fight: 30, Near: 20, Far: 100,
			Stages: []WorldStage{stage(q, "MOB_QT_TQ_SNAKEGENERAL1", "06", "07", "08"), stage(q, "MOB_QT_TQ_SNAKEGENERAL2", "09", "10", "11"),
				stage(q, "MOB_QT_TQ_SNAKEGENERAL3", "12", "13", "14"), stage(q, "MOB_QT_TQ_SNAKEGENERAL4", "15", "16", "17")}}},
		spotRef{region: 0x8daeb8, fx: 0xb46024, fy: 0xb46020, fz: 0xb4601c, radius: 0x8daea0})
	q = "QNO_TQ_GENERALORDER_4"
	add(q, Rule{Texts: texts("SN_TALK_"+q+"_", TextPage, "27", TextEnter, "28", TextOK, "19", TextNotParty, "26", TextNotLeader, "30",
		TextTransport, "31", TextTen, "22", TextFive, "23", TextBegin, "24")},
		worldSpec{millis: 0x8d59ac, rule: WorldRule{Shape: "boss", Party: true, Fight: 30, Near: 90, Far: 100, First: 100, // s:0x8d3127
			Stages: []WorldStage{stage(q, "MOB_QT_TQ_NORTHGUARDIAN", "06", "07", "08"), stage(q, "MOB_QT_TQ_SOUTHGUARDIAN", "09", "10", "11"),
				stage(q, "MOB_QT_TQ_WESTGUARDIAN", "12", "13", "14"), stage(q, "MOB_QT_TQ_EASTGUARDIAN", "15", "16", "17")}}})
	return append(out, tombStory()...)
}

// tombStory is the white viper's story (round 1038): six quests of
// QNO_TQ_BAEKRYOUNG in worlds of their own, some of which lead straight into
// the next.
func tombStory() []ruleSpec {
	const from, world = "SN_TALK_QNO_TQ_BAEKRYEONG_", "INS_QNO_TQ_BAEKRYEONG_"
	says := func(kv ...string) map[string]string {
		m := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = from + kv[i+1]
		}
		return m
	}
	quest := func(n string) string { return "QNO_TQ_BAEKRYOUNG_" + n }
	leebaek, walyoung := "NPC_CH_GENARAL_SP", "NPC_CH_MOONSHADOW"
	square := pointRef{region: 0x8eaf98, x: 0xb45fcc, z: 0xb45fc8}
	return []ruleSpec{
		// s:0x8e30d0, its talk 0x8e4000: the meeting with ShinMoo.
		{quest: quest("10"), rule: Rule{Kind: RuleWorld,
			Pages: []string{from + "10_09|" + from + "10_10", from + "10_11|" + from + "10_12"},
			Texts: says(TextPage, "10_15", TextEnter, "10_03", TextPaid, "10_13")},
			world: &worldSpec{millis: 0x8e450b, rule: WorldRule{World: world + "10", Shape: "scene", Scene: quest("10"), SceneSecs: 39}}},
		// s:0x8e51a0, 0x8e64c0: the letter; then at once the way out.
		{quest: quest("13"), rule: Rule{Kind: RuleWorld, Texts: says(TextPage, "10_15", TextEnter, "13_03")},
			world: &worldSpec{millis: 0x8e6b39, rule: WorldRule{World: world + "13", Shape: "scene", Scene: quest("13"), SceneSecs: 30,
				Door: leebaek, Toll: "ITEM_QNO_TQ_BAEKRYEONG_13_01", Auto: true, Next: quest("14")}}},
		// s:0x8e6e00: out of the tomb's third level with ShinMoo.
		{quest: quest("14"), rule: Rule{Kind: RuleWorld,
			Texts: says(TextStranded, "14_20", TextTen, "14_16", TextFive, "14_17", TextBegin, "14_18", TextFail, "14_19")},
			spots: []spotRef{{region: 0x8e726c, fx: 0xb45ffc, fy: 0xb46000, fz: 0xb45ff8, radius: 0x8e7304},
				{region: 0x8e728d, fx: 0xb45ff4, fy: 0xb46000, fz: 0xb45ff0, radius: 0x8e7304},
				{region: 0x8e72aa, fx: 0xb45fec, fy: 0xb45fe8, fz: 0xb45fe4, radius: 0x8e7304},
				{region: 0x8e72d7, fx: 0xb45fe0, fy: 0xb46000, fz: 0xb45fdc, radius: 0x8e7304}},
			world: &worldSpec{millis: 0x8e883b, rule: WorldRule{World: world + "14", Shape: "escort", Scene: quest("14"), SceneSecs: 81,
				Escort: "NPC_CH_QT_FLAMEMASTER_COS", Add: "MOB_QT_TQ_THIEF_02", AddEvery: 60, Near: 90, Far: 100, Auto: true, Back: quest("13"),
				Lines: []WorldLine{{from + "14_09", 5}, {from + "14_14", 5}, {from + "14_15", 5}, {from + "14_10", 10}}}}},
		// s:0x8e8ea0: the truth.
		{quest: quest("15"), rule: Rule{Kind: RuleWorld, Texts: says(TextPage, "15_36", TextEnter, "15_03")},
			world: &worldSpec{millis: 0x8ea41b, rule: WorldRule{World: world + "15", Shape: "scene", Scene: quest("15"), SceneSecs: 202,
				Auto: true, Next: quest("16")}}},
		// s:0x8ea610: WalYoung to ShinMoo, and what they say to each other.
		{quest: quest("16"), rule: Rule{Kind: RuleWorld,
			Texts: says(TextStranded, "16_41", TextTen, "16_38", TextFive, "16_39", TextBegin, "16_40", TextFail, "16_42")},
			spots: []spotRef{{region: 0x8eaa03, fx: 0xb45fd8, fy: 0xb45fd4, fz: 0xb45fd0, radius: 0x8ea9e8}},
			world: &worldSpec{millis: 0x8ebd5b, out: square, rule: WorldRule{World: world + "16_1", Shape: "escort", Scene: quest("16"), AfterSecs: 200,
				Escort: "NPC_CH_QT_MOONSHADOW_COS", Hello: from + "16_09", Add: "MOB_QT_TQ_SNAKEMAN", AddEvery: 60, Near: 90, Far: 100,
				Back: quest("15")}}},
		// s:0x8ed660, 0x8efe00: ShinMoo and the two vipers, a world each.
		{quest: quest("17"), rule: Rule{Kind: RuleWorld, From: "ITEM_QNO_TQ_BAEKRYEONG_17_01", Give: "ITEM_QNO_TQ_BAEKRYEONG_17_02",
			Texts: says(TextPage, "17_24", TextEnter, "17_23", TextOK, "17_16", TextNotParty, "17_25", TextNotLeader, "17_26",
				TextTransport, "17_28", TextTen, "17_19", TextFive, "17_20", TextBegin, "17_21")}, fix: killOnly,
			world: &worldSpec{millis: 0x8f070c, out: square, stages: []uint32{0x8f070c, 0x8edcf0, 0x8edcfc},
				rule: WorldRule{World: world + "17_1", Shape: "boss", Party: true, Hand: true, Near: 20, Far: 100, Door: walyoung, Stages: []WorldStage{
					{Monster: "MOB_QT_TQ_FLAMEMASTER", Says: []string{from + "17_07"}, Dies: from + "17_08", Wins: from + "17_09", World: world + "17_1", Fight: 20},
					{Monster: "MOB_QT_TQ_BLACKSNAKE", Says: []string{from + "17_10"}, Dies: from + "17_11", Wins: from + "17_12", World: world + "17_2", Fight: 20},
					{Monster: "MOB_QT_TQ_WHITESNAKE", Says: []string{from + "17_13"}, Dies: from + "17_14", Wins: from + "17_15", World: world + "17_3", Fight: 30},
				}}}},
	}
}

func (w *WorldRule) encode(add func(k, v string)) {
	if w == nil {
		return
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	at := func(k string, s *Spot) {
		if s != nil {
			add(k, strings.Join([]string{itoa(int(s.Region)), f(s.X), f(s.Y), f(s.Z)}, ":"))
		}
	}
	add("world", w.World)
	add("shape", w.Shape)
	add("scene", w.Scene)
	add("party", btoa(w.Party))
	add("byitem", btoa(w.ByItem))
	add("hand", btoa(w.Hand))
	add("millis", itoa(w.Millis))
	add("fight", itoa(w.Fight))
	add("boss", w.Boss)
	add("add", w.Add)
	add("addevery", itoa(w.AddEvery))
	add("addafterdeath", btoa(w.AddAfterDeath))
	add("near", f(w.Near))
	add("far", f(w.Far))
	if w.First != 0 {
		add("first", f(w.First))
	}
	at("bossat", w.BossAt)
	at("addat", w.AddAt)
	at("out", w.Out)
	for _, p := range []struct {
		k string
		n int
	}{{"scenesecs", w.SceneSecs}, {"aftersecs", w.AfterSecs}} {
		if p.n != 0 {
			add(p.k, itoa(p.n))
		}
	}
	add("escort", w.Escort)
	add("hello", w.Hello)
	for _, l := range w.Lines {
		add("line", l.Key+":"+itoa(l.Secs))
	}
	add("door", w.Door)
	add("toll", w.Toll)
	add("auto", btoa(w.Auto))
	add("next", w.Next)
	add("back", w.Back)
	for _, s := range w.Stages {
		p := []string{s.Monster, strings.Join(s.Says, ","), s.Dies, s.Wins}
		if s.World != "" {
			p = append(p, s.World, itoa(s.Millis), itoa(s.Fight))
		}
		add("stage", strings.Join(p, "|"))
	}
}

// decode takes one pair of the rule's text; false when it is none of the
// world's.
func (w *WorldRule) decode(k, v string) (bool, error) {
	point := func(to **Spot) error {
		p := strings.Split(v, ":")
		if len(p) != 4 {
			return fmt.Errorf("a point of %d fields, want 4", len(p))
		}
		var n [4]float64
		for i := range p {
			var err error
			if n[i], err = strconv.ParseFloat(p[i], 64); err != nil {
				return err
			}
		}
		*to = &Spot{Region: uint16(n[0]), X: n[1], Y: n[2], Z: n[3]}
		return nil
	}
	switch k {
	case "world":
		w.World = v
	case "shape":
		w.Shape = v
	case "scene":
		w.Scene = v
	case "party":
		w.Party = v == "1"
	case "byitem":
		w.ByItem = v == "1"
	case "hand":
		w.Hand = v == "1"
	case "millis":
		w.Millis = atoi(v)
	case "fight":
		w.Fight = atoi(v)
	case "boss":
		w.Boss = v
	case "add":
		w.Add = v
	case "addevery":
		w.AddEvery = atoi(v)
	case "addafterdeath":
		w.AddAfterDeath = v == "1"
	case "near":
		w.Near, _ = strconv.ParseFloat(v, 64)
	case "far":
		w.Far, _ = strconv.ParseFloat(v, 64)
	case "first":
		w.First, _ = strconv.ParseFloat(v, 64)
	case "bossat":
		return true, point(&w.BossAt)
	case "addat":
		return true, point(&w.AddAt)
	case "out":
		return true, point(&w.Out)
	case "scenesecs":
		w.SceneSecs = atoi(v)
	case "aftersecs":
		w.AfterSecs = atoi(v)
	case "escort":
		w.Escort = v
	case "hello":
		w.Hello = v
	case "line":
		key, secs, ok := strings.Cut(v, ":")
		if !ok {
			return true, fmt.Errorf("a line with no time")
		}
		w.Lines = append(w.Lines, WorldLine{Key: key, Secs: atoi(secs)})
	case "door":
		w.Door = v
	case "toll":
		w.Toll = v
	case "auto":
		w.Auto = v == "1"
	case "next":
		w.Next = v
	case "back":
		w.Back = v
	case "stage":
		p := strings.Split(v, "|")
		if len(p) != 4 && len(p) != 7 {
			return true, fmt.Errorf("a stage of %d fields, want 4 or 7", len(p))
		}
		st := WorldStage{Monster: p[0], Says: strings.Split(p[1], ","), Dies: p[2], Wins: p[3]}
		if len(p) == 7 {
			st.World, st.Millis, st.Fight = p[4], atoi(p[5]), atoi(p[6])
		}
		w.Stages = append(w.Stages, st)
	default:
		return false, nil
	}
	return true, nil
}

// Undo puts q back to never taken: a story whose later part was lost is
// played again from there (READ s:0x8e8b80).
func Undo(l Log, q *Quest) { delete(l, q.ID) }

// Win finishes every mission q still has open: its world's script says when.
func Win(l Log, q *Quest) bool {
	s := l[q.ID]
	if s == nil || s.Status != StatusAchieving {
		return false
	}
	for i, m := range q.Missions {
		for !m.Aux && s.Status == StatusAchieving && (i >= len(s.Counts) || s.Counts[i] < Required(m)) {
			step(q, s, i, "")
		}
	}
	return s.Status == StatusAchievedButNotPaid
}
