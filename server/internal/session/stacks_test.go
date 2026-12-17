package session

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"testing"
)

func TestStackSnapshot(t *testing.T) {
	var rows []*refdata.Item
	for i := 1; i <= 641; i++ {
		rows = append(rows, &refdata.Item{ID: int64(i), MaxStack: 5000})
	}
	p := stackPackets(rows)
	if len(p) != 2 || len(p[0].Data) != 3844 || len(p[1].Data) != 10 || binary.LittleEndian.Uint16(p[1].Data) != 1 || binary.LittleEndian.Uint16(p[1].Data[2:]) != 2 || binary.LittleEndian.Uint32(p[1].Data[4:]) != 641 || binary.LittleEndian.Uint16(p[1].Data[8:]) != 5000 {
		t.Fatal("bad snapshot")
	}
	e := environment{arrival: 1, stacks: &stackSnapshot{packets: p}}
	if len(e.changes(e)) != 0 || len(e.changes(environment{arrival: 1})) != 2 || len(e.changes(environment{})) != 4 {
		t.Fatal("delivery")
	}
}
func TestStackOverrideInventory(t *testing.T) {
	old := settings.Get()
	defer settings.Set(old)
	refs := refdata.NewMemStore()
	ctx := context.Background()
	if err := refs.ImportItems(ctx, []refdata.Item{{ID: 43, CodeName: "TEST", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1}}); err != nil {
		t.Fatal(err)
	}
	set := func(raw string) {
		cfg := settings.Get()
		if err := settings.Apply(&cfg, map[string]json.RawMessage{"stack_sizes": json.RawMessage(raw)}); err != nil {
			t.Fatal(err)
		}
		if err := settings.Set(cfg); err != nil {
			t.Fatal(err)
		}
	}
	bag := inventory.NewMemStore(refs)
	set(`{"hp_potions":5000}`)
	if err := bag.AddItem(ctx, 1, 43, 4000); err != nil {
		t.Fatal(err)
	}
	set(`{"hp_potions":10}`)
	if err := bag.AddItem(ctx, 1, 43, 12); err != nil {
		t.Fatal(err)
	}
	if err := bag.SplitItem(ctx, 1, 0, 3, 11); !errors.Is(err, inventory.ErrSplitCount) {
		t.Fatal(err)
	}
	slots, err := bag.List(ctx, 1)
	if err != nil || len(slots) != 3 || slots[0].Quantity != 4000 || slots[1].Quantity != 10 || slots[2].Quantity != 2 {
		t.Fatal("stack quantity lost", err)
	}
	item, _ := refs.GetItemByCode(ctx, "TEST")
	if item.MaxStack != 10 {
		t.Fatal(item)
	}
	set("{}")
	item, _ = refs.GetItem(ctx, 43)
	if item.MaxStack != 50 {
		t.Fatal("baseline overwritten")
	}
}
