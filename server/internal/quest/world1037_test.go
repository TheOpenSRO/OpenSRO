package quest

import (
	"encoding/binary"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Round 1037: the quests' own worlds.

func TestWorldRuleRoundTrip(t *testing.T) {
	for _, w := range []*WorldRule{
		{World: "INS_T", Shape: "boss", Party: true, ByItem: true, Hand: true, Millis: 90000, Fight: 20, Near: 20, Far: 100,
			Stages: []WorldStage{{Monster: "M1", Says: []string{"A", "B"}, Dies: "C", Wins: "D"}, {Monster: "M2", Says: []string{"E"}, Dies: "F", Wins: "G"}}},
		{World: "INS_U", Shape: "test", Scene: "S", Boss: "B", Add: "A", AddEvery: 60, AddAfterDeath: true, Millis: 70000,
			BossAt: &Spot{Region: 9, X: 1.5, Y: -2, Z: 3}, AddAt: &Spot{Region: 0x8001, X: 4}},
		{World: "INS_V", Shape: "escort", Scene: "S", SceneSecs: 81, AfterSecs: 9, Escort: "E", Hello: "H", Lines: []WorldLine{{"L1", 5}, {"L2", 10}},
			Millis: 90000, Door: "D", Toll: "T", Auto: true, Next: "Q2", Back: "Q0", Out: &Spot{Region: 25001, X: 1, Z: 2}},
		{World: "INS_W", Shape: "boss", Millis: 90000, Stages: []WorldStage{{Monster: "M", Says: []string{"A"}, Dies: "C", Wins: "D", World: "W1", Millis: 80000, Fight: 20}}},
	} {
		r := &Rule{Kind: RuleWorld, Use: "U", Give: "G", Daily: true, Texts: map[string]string{TextPage: "P"}, World: w}
		got, err := decodeRule(RuleWorld, r.encode())
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("%+v, want %+v (%v)", got, r, err)
		}
	}
	for _, bad := range []string{"stage=A|B", "bossat=1:2", "addat=1:2:x:4", "line=A"} {
		if _, err := decodeRule(RuleWorld, bad); err == nil {
			t.Errorf("%q decoded", bad)
		}
	}
}

// Every world quest names what its shape needs.
func TestWorldRulesWhole(t *testing.T) {
	rules := worldRules()
	if len(rules) != 19 {
		t.Fatalf("%d world quests", len(rules))
	}
	rules = rules[:13] // the tomb's story has its own test
	for _, sp := range rules {
		w := sp.world.rule
		if w.ByItem != (len(sp.spots) > 0) || w.ByItem == (sp.rule.Text(TextPage) != "") || sp.world.millis == 0 {
			t.Errorf("%s: its way in", sp.quest)
		}
		if (w.Shape == "boss") != (len(w.Stages) > 0) || (w.Shape == "boss") == (w.Boss != "") || w.Party != (w.Shape == "boss") {
			t.Errorf("%s: its monsters", sp.quest)
		}
		need := []string{TextFive, TextTransport}
		if w.Party {
			need = append(need, TextNotParty, TextNotLeader, TextTen, TextBegin)
		} else {
			need = append(need, TextFail)
		}
		for _, k := range need {
			if sp.rule.Text(k) == "" {
				t.Errorf("%s has no text %q", sp.quest, k)
			}
		}
	}
}

func TestWin(t *testing.T) {
	q := &Quest{ID: 1, Rule: &Rule{Kind: RuleWorld, Use: "U", From: "F", World: &WorldRule{Hand: true}},
		Missions: []Mission{{Type: MissionKillMonster, Targets: []string{"M"}, Count: 1}, {Type: MissionGatherFromNPC, Item: "I", Count: 1, Aux: true}}}
	l := Log{}
	if Win(l, q) {
		t.Error("won before it began")
	}
	if _, give := Start(l, q); len(give) != 3 {
		t.Errorf("handed %v", give)
	}
	if k := NewCatalog([]*Quest{q}).KillCredits(l, "M", func(float64) bool { return true }); len(k) != 0 {
		t.Error("the kill counts by itself")
	}
	if !Win(l, q) || l[1].Status != StatusAchievedButNotPaid || Win(l, q) {
		t.Errorf("%+v", l[1])
	}
}

// The rank a class's own pay function gives is read behind its vtable.
func TestReadTitle(t *testing.T) {
	const base = 0x401000
	body := make([]byte, 0x400)
	binary.LittleEndian.PutUint32(body[0x40:], base+0x10)             // DeclareQuestContent
	binary.LittleEndian.PutUint32(body[0x40+4*paySlots:], base+0x200) // the pay function
	copy(body[0x230:], []byte{0x8b, 0x82, 0x14, 0x03, 0, 0, 0x6a, 2, 0x8b, 0xce, 0xff, 0xd0, 0xc3, 0xcc, 0xcc})
	cs := &CompiledSetup{Addr: base + 0x10}
	if cs.readTitle(newExe(testExe(body))); cs.Title != 2 {
		t.Fatalf("rank %d, want 2", cs.Title)
	}
	// One that only the next function gives is not this quest's.
	copy(body[0x220:], []byte{0xc3, 0xcc, 0xcc})
	cs = &CompiledSetup{Addr: base + 0x10}
	if cs.readTitle(newExe(testExe(body))); cs.Title != 0 {
		t.Fatalf("rank %d read past the function's end", cs.Title)
	}
}

// Who offers, who is visited and who pays, by the setup's own list and the
// missions' paying word; a loop's branches are missions of their own.
func TestCompiledNPCs(t *testing.T) {
	head := func(code string, pushed ...string) string {
		s := "===FUNC=== 00900000 C" + code + "::DeclareQuestContent size=600\n" +
			"  *(char **)(param_1[0xc4] + 8) = \"NPC_T_GIVER\";\n"
		for _, p := range pushed {
			s += "  FUN_00401fc0(\"" + p + "\",0x9);\n"
		}
		return s
	}
	deliver := "  iVar2 = FUN_009dd2bc(0x121);\n  *(undefined4 *)((int)puVar3 + 9) = 3;\n  *(char **)((int)puVar3 + 0x15) = \"%NPC\";\n"
	loop := "    iVar2 = FUN_009dd2bc(0xa7);\n    if (iVar2 == 0) {\n    }\n    *(char *)(puVar3 + 2) = (char)local_58;\n    *(undefined4 *)((int)puVar3 + 9) = 6;\n" +
		"    if (local_58 == 0) {\n      *(char **)((int)puVar3 + 0x15) = \"NPC_T_A\";\n%FLAG      *(char **)((int)puVar3 + 0xd) = \"SN_CON_A\";\n    }\n    else {\n" +
		"      if (local_58 == 1) {\n        *(char **)((int)puVar3 + 0x15) = \"NPC_T_B\";\n        *(char **)((int)puVar3 + 0x1e) = \"SN_TALK_B\";\n      }\n    }\n  FUN_009173b0();\n"
	for _, c := range []struct {
		name, body, payer string
		visits            []string
	}{
		{"report back", head("QNO_T", "NPC_T_A", "NPC_T_GIVER") + strings.ReplaceAll(deliver, "%NPC", "NPC_T_A") + "  FUN_009173b0();\n", "NPC_T_GIVER", []string{"NPC_T_A"}},
		{"paid there", head("QNO_T", "NPC_T_A", "NPC_T_GIVER") + strings.ReplaceAll(deliver, "%NPC", "NPC_T_A") +
			"  *(undefined1 *)(puVar3 + 0x44) = 1;\n  FUN_009173b0();\n", "NPC_T_A", []string{"NPC_T_A"}},
		{"the list knows better", head("QNO_T", "NPC_T_A") + strings.ReplaceAll(deliver, "%NPC", "NPC_T_GIVER") +
			"  *(undefined1 *)(puVar3 + 0x44) = 1;\n  FUN_009173b0();\n", "NPC_T_A", []string{"NPC_T_A"}},
		{"a round of visits", head("QNO_T", "NPC_T_A", "NPC_T_B", "NPC_T_GIVER") + strings.ReplaceAll(loop, "%FLAG", ""), "NPC_T_GIVER", []string{"NPC_T_A", "NPC_T_B"}},
		{"one of them ends it", head("QNO_T", "NPC_T_A", "NPC_T_B") +
			strings.ReplaceAll(loop, "%FLAG", "      *(undefined1 *)((int)puVar3 + 0x6a) = 1;\n"), "NPC_T_A", []string{"NPC_T_A"}},
		{"a list behind a helper", head("QNO_T") + "  iVar3 = FUN_009dd2bc(0x24);\n  FUN_00401fc0(\"NPC_T_A\",0xd);\n" +
			strings.ReplaceAll(deliver, "%NPC", "NPC_T_A") + "  FUN_009173b0();\n", "NPC_T_A", []string{"NPC_T_A"}},
	} {
		cs := ParseDecomp(strings.NewReader(c.body), nil)["QNO_T"]
		if cs == nil {
			t.Fatalf("%s: not read", c.name)
		}
		q := &Quest{Code: "QNO_T"}
		ApplyCompiled(q, cs)
		var visits []string
		for i, m := range q.Missions {
			visits = append(visits, m.NPC)
			if m.Index != i || m.Text == "" && m.Type == MissionDialog {
				t.Errorf("%s: mission %d %+v", c.name, i, m)
			}
		}
		if q.StartNPCs[0] != "NPC_T_GIVER" || q.CompleteNPC() != c.payer || !slices.Equal(visits, c.visits) {
			t.Errorf("%s: %v -> %v, pays %s", c.name, q.StartNPCs, visits, q.CompleteNPC())
		}
	}
}
