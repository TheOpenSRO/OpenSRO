package temple

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
)

// An opening gives the rooms to the side with more points and starts the
// count again; a tie opens Anubis' to all and Haroeris' to nobody.
func TestSettle(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		id     ID
		mh, th uint32
		want   uint8
	}{
		{Anubis, 300, 200, gameworld.TempleSideMerchantHunters},
		{Anubis, 200, 300, gameworld.TempleSideThieves},
		{Anubis, 0, 0, gameworld.TempleSideAll},
		{Haroeris, 300, 200, gameworld.TempleSideMerchantHunters},
		{Haroeris, 200, 300, gameworld.TempleSideThieves},
		{Haroeris, 200, 200, gameworld.TempleSideNone},
	} {
		st := NewMemStore()
		b, _ := NewBoard(ctx, st)
		b.Add(ctx, c.id, gameworld.JobHunter, c.mh/2)
		b.Add(ctx, c.id, gameworld.JobMerchant, c.mh-c.mh/2)
		b.Add(ctx, c.id, gameworld.JobThief, c.th)
		if ok, _ := b.Add(ctx, c.id, 0, 5000); ok {
			t.Error("a player without a job won points")
		}
		if got := b.All()[c.id]; got.MerchantHunters != c.mh || got.Thieves != c.th {
			t.Fatalf("%+v before the opening: %+v", c, got)
		}
		hour := time.Date(2026, 5, 4, 13, 0, 0, 0, time.UTC)
		if side, err := b.Settle(ctx, c.id, hour); err != nil || side != c.want {
			t.Errorf("%+v opened to %d (%v)", c, side, err)
		}
		again, _ := NewBoard(ctx, st) // a restart
		if got := again.All()[c.id]; got != (Standing{Side: c.want, Opened: hour.Unix()}) {
			t.Errorf("%+v after the opening: %+v", c, got)
		}
		// Started again inside the opening: the same side, the new points kept.
		again.Add(ctx, c.id, gameworld.JobThief, 7)
		if side, _ := again.Settle(ctx, c.id, hour); side != c.want || again.All()[c.id].Thieves != 7 {
			t.Errorf("%+v settled twice: %d %+v", c, side, again.All()[c.id])
		}
	}
}

func TestWire(t *testing.T) {
	all := [Count]Standing{{Side: 3, MerchantHunters: 0x0102, Thieves: 5}, {Side: 2, Thieves: 7}}
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 30, 0, 0, time.UTC) }
	got := EncodeBoard(all, [Count]Period{{at(26, 13), at(26, 19)}, {at(25, 20), at(26, 15)}})
	want := []byte{0,
		3, 12, 26, 13, 30, 12, 26, 19, 30, 2, 1, 0, 0, 5, 0, 0, 0,
		2, 12, 25, 20, 30, 12, 26, 15, 30, 0, 0, 0, 0, 7, 0, 0, 0}
	if !bytes.Equal(got, want) {
		t.Errorf("board\n got % x\nwant % x", got, want)
	}
	if got := EncodePoints(all); !bytes.Equal(got, []byte{2, 1, 0, 0, 5, 0, 0, 0, 0, 0, 0, 0, 7, 0, 0, 0}) {
		t.Errorf("points % x", got)
	}
	if npc, icon, ok := DecodeBoard([]byte{0, 1, 2, 0, 0}); !ok || icon || npc != 0x201 {
		t.Error("the associate's request")
	}
	if _, icon, ok := DecodeBoard([]byte{1}); !ok || !icon {
		t.Error("the icon's request")
	}
	for _, bad := range [][]byte{nil, {0}, {0, 1, 2, 3}, {2, 0, 0, 0, 0}} {
		if _, _, ok := DecodeBoard(bad); ok {
			t.Errorf("% x taken", bad)
		}
	}
}

func TestSQLStore(t *testing.T) {
	dsn := os.Getenv("OPENSRO_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("no OPENSRO_TEST_POSTGRES_DSN")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st, err := NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	want := [Count]Standing{{1, 4_000_000_000, 3, 8}, {2, 5, 6, 0}}
	for i, s := range want {
		if err := st.Save(ctx, ID(i), Standing{Side: 3}); err != nil {
			t.Fatal(err)
		}
		if err := st.Save(ctx, ID(i), s); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := st.Load(ctx); err != nil || got != want {
		t.Errorf("loaded %+v (%v)", got, err)
	}
}
