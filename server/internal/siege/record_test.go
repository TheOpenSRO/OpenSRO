package siege

import (
	"bytes"
	"context"
	"slices"
	"testing"
)

// A war's records and its heart's damage are kept, taken up again and
// forgotten.
func checkBattles(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	for _, r := range []Record{{1, 5, 1, 0}, {1, 5, 2, 3}, {2, 6, 0, 1}} {
		if err := s.SaveRecord(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveHeart(ctx, 1, []Damage{{1, 7, 100}, {1, 8, 250}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHeart(ctx, 2, []Damage{{2, 7, 100}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHeart(ctx, 2, nil); err != nil {
		t.Fatal(err)
	}
	records, heart, err := s.Battles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBattle(Fortress{ID: 1, GuildID: 9}, nil, nil, nil, nil)
	b.Resume(records, heart)
	if r, ok := b.Record(5); !ok || r != (Record{1, 5, 2, 3}) {
		t.Errorf("record %+v %v", r, ok)
	}
	if _, ok := b.Record(6); ok {
		t.Error("a record of another fortress")
	}
	if got := b.taker(); len(b.Heart()) != 2 || got != 8 {
		t.Errorf("heart %v, taker %d", b.Heart(), got)
	}
	built := []Built{{Kind: Barricade, ID: 3, Guild: 7, HP: 5}, {Kind: Flag, Code: "FLAG", Guild: 8, HP: 2, Zone: "z", X: 1.25, Y: 2, Z: -3, Until: 99}}
	for _, all := range [][]Built{nil, built[:1], built} {
		if err := s.SaveBuilt(ctx, 1, all); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.Built(ctx, 1); err != nil || !slices.Equal(got, built) {
		t.Errorf("built %v %v", got, err)
	}
	if got, err := s.Built(ctx, 2); err != nil || len(got) != 0 {
		t.Errorf("another fortress's %v %v", got, err)
	}
	if err := s.ClearBattles(ctx); err != nil {
		t.Fatal(err)
	}
	if records, heart, err := s.Battles(ctx); len(records)+len(heart) != 0 || err != nil {
		t.Errorf("after clearing: %v %v %v", records, heart, err)
	}
	if got, err := s.Built(ctx, 1); err != nil || len(got) != 0 {
		t.Errorf("built, after clearing: %v %v", got, err)
	}
}

func TestRecordWire1071(t *testing.T) {
	if got, want := (Record{1, 5, 2, 3}).Encode(), []byte{0x11, 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0}; !bytes.Equal(got, want) {
		t.Errorf("% x, want % x", got, want)
	}
}
