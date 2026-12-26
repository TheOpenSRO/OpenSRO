package npcshop

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func rows(lines ...string) [][]string {
	var out [][]string
	for _, l := range lines {
		out = append(out, strings.Split(l, " "))
	}
	return out
}

func chain() map[string][][]string {
	return map[string][][]string{
		"refshopgroup.txt":          rows("1 1 7 GROUP_A NPC_A", "1 1 8 GROUP_B NPC_B"),
		"refmappingshopgroup.txt":   rows("1 1 GROUP_A STORE_A", "1 1 GROUP_B STORE_B"),
		"refmappingshopwithtab.txt": rows("1 1 STORE_A LINE_A", "0 1 STORE_A LINE_OFF"),
		"refshoptabgroup.txt":       rows("1 1 9 LINE_A SN_LINE_A"),
		"refshoptab.txt":            rows("1 1 1 TAB_1 LINE_A SN_1", "1 1 2 TAB_2 LINE_A SN_2", "1 1 3 TAB_3 LINE_OFF SN_3"),
		"refshopgoods.txt":          rows("1 1 TAB_1 PACK_Y 1", "1 1 TAB_1 PACK_X 0", "0 1 TAB_1 PACK_X 2", "1 1 TAB_2 PACK_Z 0", "1 1 TAB_2 PACK_NONE 1"),
		"refscrapofpackageitem.txt": rows("1 1 PACK_X ITEM_X", "1 1 PACK_Y ITEM_Y", "1 1 PACK_Z ITEM_Z"),
	}
}

func TestBuildReadsTheChainAndTheFileLoadsBack(t *testing.T) {
	s := Build(chain(), []string{"npc_a", "NPC_NONE"})
	want := []Good{{0, "SN_LINE_A", 0, "SN_1", 0, "ITEM_X"}, {0, "SN_LINE_A", 0, "SN_1", 1, "ITEM_Y"}, {0, "SN_LINE_A", 1, "SN_2", 0, "ITEM_Z"}}
	if !reflect.DeepEqual(s["NPC_A"], want) {
		t.Fatalf("goods %+v", s["NPC_A"])
	}
	if s.Has("NPC_B") || s.Has("NPC_NONE") || !s.Has("npc_a") {
		t.Fatal("only the NPC asked for with goods has a store")
	}
	var b bytes.Buffer
	if err := Write(&b, s); err != nil {
		t.Fatal(err)
	}
	back, err := Read(&b)
	if err != nil || !reflect.DeepEqual(back["NPC_A"], want) {
		t.Fatalf("read back %+v, %v", back, err)
	}
}

func TestReadRefusesABrokenFile(t *testing.T) {
	head := strings.Join(Columns, ",") + "\n"
	for _, f := range []string{"", "A,B\n", head + "NPC_A,x,L,0,T,0,ITEM\n", head + "NPC_A,0,L,0,T,-1,ITEM\n", head + "NPC_A,0,L,0,T,0,\n"} {
		if _, err := Read(strings.NewReader(f)); err == nil {
			t.Errorf("%q loads", f)
		}
	}
}

func TestResolveLeavesOutUnknownItems(t *testing.T) {
	s := Build(chain(), []string{"NPC_A"})
	ids := map[string]int64{"ITEM_Y": 5, "ITEM_Z": 6}
	shop, missing := s.Resolve("NPC_A", func(c string) (int64, bool) { id, ok := ids[c]; return id, ok })
	if !reflect.DeepEqual(missing, []string{"ITEM_X"}) || len(shop.Lines) != 1 || len(shop.Lines[0].Tabs) != 2 {
		t.Fatalf("missing %v, shop %+v", missing, shop)
	}
	if g := shop.Goods(); !g[5] || !g[6] || len(g) != 2 || shop.Greeting != "" || shop.Free {
		t.Fatalf("goods %v, shop %+v", g, shop)
	}
}

func TestTableName(t *testing.T) {
	for in, want := range map[string]string{"RefShopGoods_50.txt": "refshopgoods.txt", "refshoptab.txt": "refshoptab.txt"} {
		if got := TableName(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
