package siege

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestForge1063(t *testing.T) {
	i := ForgeItem{Gold: 1_500_000, GP: 6819, Minutes: 450}
	if gold, gp, takes := i.Price(2, false); gold != 3_000_000 || gp != 13638 || takes != 15*time.Hour {
		t.Errorf("two: %d %d %v", gold, gp, takes)
	}
	if gold, gp, takes := i.Price(1, true); gold != 1_275_000 || gp != 5796 || takes != 22950*time.Second {
		t.Errorf("with a production administrator: %d %d %v", gold, gp, takes)
	}
	at := time.Unix(1000, 0)
	o := Order{Fortress: 3, Trainer: true, Item: 0x102, Count: 5, Ready: at.Add(time.Minute)}
	head := func(cmd byte) []byte { return []byte{cmd, 1, 3, 0, 0, 0} }
	for name, c := range map[string][2][]byte{
		"making":    {EncodeForgeInfo(o, at), append(head(0x11), 1, 2, 1, 0, 0, 5, 0, 0, 60, 0, 0, 0, 0, 0, 0, 0)},
		"ready":     {EncodeForgeInfo(o, at.Add(time.Hour)), append(head(0x11), 1, 2, 1, 0, 0, 5, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0)},
		"idle":      {EncodeForgeInfo(Order{Fortress: 3}, at), append(head(0x0d), 0)},
		"ordered":   {EncodeForgeOrdered(o, at), append(head(0x12), 2, 1, 0, 0, 5, 0, 60, 0, 0, 0, 0, 0, 0, 0)},
		"cancelled": {EncodeForgeCancelled(o), append(head(0x13), 2, 1, 0, 0)},
		"collected": {EncodeForgeCollected(o, 4), append(head(0x14), 2, 1, 0, 0, 4, 0)},
	} {
		if !bytes.Equal(c[0], c[1]) {
			t.Errorf("%s: % x, want % x", name, c[0], c[1])
		}
	}
}

// An order outlives a restart until it is empty or the fortress falls.
func testOrders(t *testing.T, s Store) {
	ctx := context.Background()
	want := func(what string, trainer bool, o Order) {
		t.Helper()
		if got, err := s.Order(ctx, 1, trainer); err != nil || got.Item != o.Item || got.Count != o.Count || !got.Ready.Equal(o.Ready) {
			t.Errorf("%s: %+v %v, want %+v", what, got, err, o)
		}
	}
	save := func(o Order) {
		t.Helper()
		if err := s.SaveOrder(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	want("none", false, Order{})
	a := Order{Fortress: 1, Item: 7, Count: 3, Ready: time.Unix(500, 0)}
	b := Order{Fortress: 1, Trainer: true, Item: 8, Count: 1, Ready: time.Unix(600, 0)}
	save(a)
	save(b)
	a.Count = 2
	save(a)
	want("the smith's", false, a)
	want("the trainer's", true, b)
	save(Order{Fortress: 1})
	want("emptied", false, Order{})
	save(a)
	if err := s.SetHolder(ctx, 3, 9); err != nil {
		t.Fatal(err)
	}
	want("another fortress fell", false, a)
	if err := s.SetHolder(ctx, 1, 9); err != nil {
		t.Fatal(err)
	}
	want("fallen", false, Order{})
	want("fallen, the trainer's", true, Order{})
}

func TestOrders1063(t *testing.T) { testOrders(t, NewMemStore()) }
