package quest

import (
	"bytes"
	"context"
	"testing"
)

func TestCollectionBook(t *testing.T) {
	list, err := ReadCollection([][]string{{"1", "4", "TH_A", "n", "a", "b", "2"}},
		[][]string{{"1", "IT_1", "n", "TH_A", "9", "1", "x", "p"}, {"1", "IT_2", "n", "TH_A", "9", "2", "x", "p"}, {"0", "IT_3", "n", "TH_B", "9", "1", "x", "p"}})
	if err != nil || len(list) != 2 || list[1] != (Talisman{Item: "IT_2", Theme: "TH_A", ThemeID: 4, Slot: 2, Slots: 2}) {
		t.Fatalf("%+v %v", list, err)
	}
	if _, err := ReadCollection(nil, [][]string{{"1", "IT_1", "n", "TH_A", "9", "1", "x", "p"}}); err == nil {
		t.Error("a talisman of no theme passed")
	}
	dir := t.TempDir()
	q := &Quest{ID: 1, Code: "Q", Source: SourceScript, StartNPCs: []string{"N"}, CompleteNPCs: []string{"N"},
		Missions: []Mission{{Type: MissionTalisman, Theme: "TH_A", NPC: "N"}}}
	if err := WriteDir(dir, []*Quest{q}); err != nil {
		t.Fatal(err)
	}
	cat, err := LoadDir(dir)
	if err != nil || cat.ByID[1].Playable() || len(cat.Talismans) != 0 {
		t.Fatalf("without the book: %v", err)
	}
	if err := WriteCollection(dir, list); err != nil {
		t.Fatal(err)
	}
	if cat, err = LoadDir(dir); err != nil || !cat.ByID[1].Playable() || cat.Talismans["IT_2"].Slot != 2 || len(cat.ByTheme["TH_A"]) != 1 {
		t.Fatalf("with it: %v %+v", err, cat)
	}
	ctx, st := context.Background(), NewMemStore()
	for i, want := range []bool{true, false} {
		if ok, _ := st.File(ctx, 7, list[1]); ok != want {
			t.Errorf("filing %d: %v", i, ok)
		}
	}
	b, _ := st.Book(ctx, 7)
	if !b.Has(list[1]) || b.Has(list[0]) || b.Full(list[0]) {
		t.Errorf("book %v", b)
	}
	if got := EncodeBook(b); !bytes.Equal(got, []byte{1, 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0}) {
		t.Errorf("% x", got)
	}
	_, _ = st.File(ctx, 7, list[0])
	if b, _ = st.Book(ctx, 7); !b.Full(list[0]) {
		t.Error("both filed and not full")
	}
}
