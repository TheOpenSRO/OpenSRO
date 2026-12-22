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
)

// WorldStage is one boss: its words before the fight, its last ones, and what
// it says when it has won.
type WorldStage struct {
	Monster string
	Says    []string
	Dies    string
	Wins    string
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
}

// worldSpec is a WorldRule and where its numbers are in the server's exe.
type worldSpec struct {
	rule          WorldRule
	millis        uint32 // the world's life, an instruction's operand
	bossAt, addAt pointRef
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
	if n < 60000 || n > 7200000 {
		return nil, fmt.Errorf("a world's life of %d ms", n)
	}
	r.Millis = n
	if r.BossAt, err = w.bossAt.read(x); err != nil {
		return nil, err
	}
	r.AddAt, err = w.addAt.read(x)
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
	return out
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
	for _, s := range w.Stages {
		add("stage", strings.Join([]string{s.Monster, strings.Join(s.Says, ","), s.Dies, s.Wins}, "|"))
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
	case "stage":
		p := strings.Split(v, "|")
		if len(p) != 4 {
			return true, fmt.Errorf("a stage of %d fields, want 4", len(p))
		}
		w.Stages = append(w.Stages, WorldStage{Monster: p[0], Says: strings.Split(p[1], ","), Dies: p[2], Wins: p[3]})
	default:
		return false, nil
	}
	return true, nil
}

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
