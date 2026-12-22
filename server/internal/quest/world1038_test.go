package quest

import (
	"strings"
	"testing"
)

// The story's quests lead into each other, and each names what it needs.
func TestTombStory(t *testing.T) {
	by := map[string]ruleSpec{}
	for _, sp := range tombStory() {
		by[sp.quest] = sp
	}
	for code, sp := range by {
		w := sp.world.rule
		for k, v := range sp.rule.Texts {
			if !strings.HasPrefix(v, "SN_TALK_QNO_TQ_BAEKRYEONG_1") {
				t.Errorf("%s: text %s is %q", code, k, v)
			}
		}
		if w.Next != "" {
			if n, ok := by[w.Next]; !ok || !w.Auto || n.world.rule.Back != code || n.rule.Text(TextStranded) == "" || n.rule.Text(TextPage) != "" {
				t.Errorf("%s leads into %q", code, w.Next)
			}
		} else if w.Back == "" && sp.rule.Text(TextPage) == "" {
			t.Errorf("%s has no way in", code)
		}
		if (w.Shape == "escort") != (w.Escort != "" && len(sp.spots) > 0 && w.Add != "") || w.Shape != "boss" && w.Scene == "" ||
			(w.Shape == "boss") != (len(w.Stages) == 3) || len(w.Stages) != len(sp.world.stages) {
			t.Errorf("%s: its script", code)
		}
	}
}

// A setup that keeps itself and its mission in locals (round 1038).
func TestCompiledLocals(t *testing.T) {
	cs := ParseDecomp(strings.NewReader(`===FUNC=== 00900000 CQNO_T::DeclareQuestContent size=600
  local_44 = param_1;
  local_64 = (undefined4 *)FUN_009dd2bc(0x24);
  FUN_00401fc0("NPC_T_A",0x11);
  local_64 = (undefined4 *)FUN_009dd2bc(0x152);
  if (local_64 == (undefined4 *)0x0) {
    local_64 = (undefined4 *)0x0;
  }
  else {
    *(undefined4 *)((int)local_64 + 9) = 2;
    *(char **)((int)local_64 + 0x19) = "MOB_T";
  }
  FUN_009173b0();
  local_44[0x130] = (int)"SN_ASK";
`), nil)["QNO_T"]
	if cs == nil || len(cs.Missions) != 1 || cs.Missions[0].fields[9] != "2" || cs.Missions[0].fields[0x19] != `"MOB_T"` ||
		cs.Menu[0] != "SN_ASK" || len(cs.Pushed) != 1 {
		t.Fatalf("%+v", cs)
	}
}

func TestUndo(t *testing.T) {
	q := &Quest{ID: 4}
	l := Log{4: {QuestID: 4, Status: StatusAchieved, Achieved: 1}}
	if Undo(l, q); l[4] != nil {
		t.Errorf("%+v", l[4])
	}
}
