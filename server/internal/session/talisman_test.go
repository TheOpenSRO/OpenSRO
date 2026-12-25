package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// Round 1095: a talisman files itself in the book once, and the last of a theme
// finishes the quest that asks for it; so does accepting it with a full theme.
func TestTalismanBook(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.Missions = []quest.Mission{{Type: quest.MissionTalisman, Text: "SN_CON", Theme: "TH_T", NPC: "NPC_T_GIVER"}}
	})
	a := quest.Talisman{Item: "ITEM_T_USE", Theme: "TH_T", ThemeID: 3, Slot: 1, Slots: 2}
	b := quest.Talisman{Item: "ITEM_T_GIVE", Theme: "TH_T", ThemeID: 3, Slot: 2, Slots: 2}
	cat := w.rt.cat
	cat.Talismans[a.Item], cat.Talismans[b.Item], cat.Themes["TH_T"], cat.ByTheme["TH_T"] = a, b, b, []*quest.Quest{w.q}
	w.start()
	use := func(code string) *UseItemResult {
		t.Helper()
		slots, _ := w.rt.deps.Inv.List(w.ctx, w.id)
		it, _ := w.rt.deps.Items.GetItemByCode(w.ctx, code)
		for _, sl := range slots {
			if sl.ItemID == it.ID {
				done, err := useTalisman(w.ctx, w.me().Session, w.rt.deps.Inv, w.id, &refdata.Item{ID: it.ID, CodeName: code}, sl, sl.Quantity,
					func(string) error { return nil })
				if !done || err != nil {
					t.Fatalf("%s: %v %v", code, done, err)
				}
				r, err := DecodeUseItemResult(w.cl.next(OpUseItemResult).Data)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
		}
		t.Fatalf("no %s in the bag", code)
		return nil
	}
	w.rt.addItem(w.ctx, w.id, a.Item, 2)
	if r := use(a.Item); r.Error != "" || r.Remaining != 1 || w.has(a.Item) != 1 {
		t.Fatalf("the first: %+v", r)
	}
	if r := use(a.Item); r.Code != talismanFiled || w.has(a.Item) != 1 {
		t.Fatalf("a second of it: %+v, %d left", r, w.has(a.Item))
	}
	if st := w.ql.snapshot(w.q.ID); st.Status != quest.StatusAchieving {
		t.Fatalf("done with one of two: %+v", st)
	}
	w.rt.addItem(w.ctx, w.id, b.Item, 1)
	if r := use(b.Item); r.Error != "" || w.has(b.Item) != 0 {
		t.Fatalf("the last: %+v", r)
	}
	if st := w.ql.snapshot(w.q.ID); st.Status != quest.StatusAchievedButNotPaid {
		t.Fatalf("a full theme: %+v", st)
	}
	w.ql.mu.Lock()
	delete(w.ql.log, w.q.ID)
	w.ql.mu.Unlock()
	w.start()
	w.rt.stepTalisman(w.ctx, w.me().Session, w.id, w.ql, w.q)
	if st := w.ql.snapshot(w.q.ID); st.Status != quest.StatusAchievedButNotPaid {
		t.Errorf("accepted with a full theme: %+v", st)
	}
	bookAfterEnter(w.ctx, w.me().Session, w.id)
	if got := w.cl.next(quest.OpBook).Data; len(got) != 16 || got[4] != 3 || got[12] != 3 {
		t.Errorf("book % x", got)
	}
}
