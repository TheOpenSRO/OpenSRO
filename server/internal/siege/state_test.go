package siege

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/TheOpenSRO/OpenSRO/server/internal/testdb"
)

func testDSN() string {
	if v := os.Getenv("OPENSRO_TEST_POSTGRES_DSN"); v != "" {
		return v
	}
	return "postgres://postgres:postgres@localhost:5432/opensro_test?sslmode=disable"
}

func TestMain(m *testing.M) {
	release := testdb.Lock(testDSN())
	code := m.Run()
	release()
	os.Exit(code)
}

func checkStore(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	fs, err := s.List(ctx)
	if err != nil || len(fs) != len(Defs) {
		t.Fatalf("List = %v, %v; want %d fortresses", fs, err, len(Defs))
	}
	for i, d := range Defs {
		if fs[i].ID != d.ID || fs[i].Holder() != 0 {
			t.Errorf("fortress %d = %+v, want %d unowned", i, fs[i], d.ID)
		}
	}
	for _, err := range []error{s.SetTaxRatio(ctx, 1, -7), s.SetNotice(ctx, 1, "hello"), s.AddTax(ctx, 1, 500), s.TakeTax(ctx, 1, 200)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.TakeTax(ctx, 1, 301); !errors.Is(err, ErrTaxShort) {
		t.Errorf("taking 301 of 300: %v", err)
	}
	if err := s.TakeTax(ctx, 1, -1); !errors.Is(err, ErrTaxShort) {
		t.Errorf("taking -1: %v", err)
	}
	if f, err := s.Get(ctx, 1); err != nil || f.TaxRatio != -7 || f.Notice != "hello" || f.Tax != 300 {
		t.Errorf("Get = %+v, %v", f, err)
	}
	if err := s.AddTax(ctx, 1, -1000); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.Get(ctx, 1); f.Tax != 0 {
		t.Errorf("tax under 0: %d", f.Tax)
	}
	for _, c := range []struct {
		npc  uint8
		err  error
		left uint8
	}{{1, nil, 1}, {1, ErrHired, 1}, {4, nil, 5}} {
		err := s.HireNPC(ctx, 3, c.npc)
		if f, _ := s.Get(ctx, 3); !errors.Is(err, c.err) || f.NPCHired != c.left {
			t.Errorf("hiring %d: %v, hired %d; want %v, %d", c.npc, err, f.NPCHired, c.err, c.left)
		}
	}
	if _, err := s.Get(ctx, 2); !errors.Is(err, ErrNoFortress) {
		t.Errorf("fortress 2, out of service: %v", err)
	}
	if err := s.SetTaxRatio(ctx, 2, 1); !errors.Is(err, ErrNoFortress) {
		t.Errorf("setting fortress 2: %v", err)
	}
}

func checkRequests(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	want := []Request{{Fortress: 1, GuildID: 10}, {Fortress: 3, GuildID: 11, AsUnion: true}}
	for _, r := range want {
		if err := s.AddRequest(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddRequest(ctx, Request{Fortress: 6, GuildID: 10}); !errors.Is(err, ErrRequested) {
		t.Errorf("a second sign-up: %v", err)
	}
	if got, err := s.Requests(ctx); err != nil || !slices.Equal(got, want) {
		t.Errorf("sign-ups %v, %v", got, err)
	}
	if err := s.RemoveRequest(ctx, 10); err != nil {
		t.Error(err)
	}
	if err := s.RemoveRequest(ctx, 10); !errors.Is(err, ErrNotRequested) {
		t.Errorf("withdrawing twice: %v", err)
	}
	if got, _ := s.Requests(ctx); !slices.Equal(got, want[1:]) {
		t.Errorf("left %v", got)
	}
	if n, err := s.ClearRequests(ctx); n != 1 || err != nil {
		t.Errorf("cleared %d, %v", n, err)
	}
	if got, _ := s.Requests(ctx); len(got) != 0 {
		t.Errorf("after clearing: %v", got)
	}
}

func TestMemStore1055(t *testing.T) {
	checkStore(t, NewMemStore())
	checkBattles(t, NewMemStore())
	checkRequests(t, NewMemStore())
}

func TestSQLStore1055(t *testing.T) {
	db, err := sql.Open("pgx", testDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Skipf("no test database: %v", err)
	}
	if _, err := NewSQLStore(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`TRUNCATE siege_fortress, siege_request, siege_record, siege_heart`); err != nil {
		t.Fatal(err)
	}
	s, err := NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	checkStore(t, s)
	checkRequests(t, s)
	checkBattles(t, s)
	if _, err := db.Exec(`UPDATE siege_fortress SET guild_id = 5, temp_guild_id = 0, npc_hired = 3 WHERE fortress_id = 1`); err != nil {
		t.Fatal(err)
	}
	holderOf(t, context.Background(), s)
	if _, err := db.Exec(`TRUNCATE siege_order, siege_guard`); err != nil {
		t.Fatal(err)
	}
	testOrders(t, s)
	testGuards(t, s)
	if _, err := db.Exec(`UPDATE siege_fortress SET guild_id = 5 WHERE fortress_id = 1`); err != nil {
		t.Fatal(err)
	}
	testCaves(t, s)
}

func TestWire1055(t *testing.T) {
	want := func(name string, got []byte, h string) {
		t.Helper()
		if w, _ := hex.DecodeString(h); !bytes.Equal(got, w) {
			t.Errorf("%s = %x, want %s", name, got, h)
		}
	}
	want("list", EncodeList([]Row{{Fortress: 1}, {Fortress: 3, Guild: "Ab", GuildID: 5, Master: "C", Notice: "hi",
		CrestRev: 6, UnionID: 7, UnionCrst: 8, EntryWait: 5 * time.Minute, SealWait: 1500 * time.Millisecond}}, PeriodTax, 3, 1),
		"0002"+"01000000"+"0000"+"00000000"+"0000"+"0000"+"00000000"+"00000000"+"00000000"+"0000"+
			"03000000"+"02004162"+"05000000"+"010043"+"02006869"+"06000000"+"07000000"+"08000000"+"012c010000"+"0102000000"+
			"04"+"03000000"+"01000000")
	want("ratio", EncodeTaxRatio(3, -20), "0703000000ecff")
	want("info", EncodeTaxInfo(Fortress{ID: 1, TaxRatio: 5, Tax: 256}), "00010100000005000001000000000000")
	want("notice", EncodeNotice(Fortress{ID: 1, Notice: "x"}), "190101000000010078")
	want("hired", EncodeNPCHired(Fortress{ID: 3, NPCHired: 5}), "120300000005")
	want("grounds", EncodeGrounds([]Ground{{1, []uint16{0x4547, 2}}}), "8101010000000247450200")
	want("rates", EncodeRates([]Rate{{1, 5}, {3, -256}}), "80020100000005000300000000ff")
	want("refusal", EncodeRefusal(CmdSetTaxRatio, ErrNotOwner), "01020628")
}

func TestRatioFor1055(t *testing.T) {
	for _, c := range []struct {
		ratio int16
		own   bool
		want  int16
	}{{10, false, 10}, {10, true, 0}, {-10, true, -10}, {-10, false, -10}} {
		if got := RatioFor(Fortress{TaxRatio: c.ratio}, c.own); got != c.want {
			t.Errorf("RatioFor(%d, own %v) = %d, want %d", c.ratio, c.own, got, c.want)
		}
	}
	if Levy(1000, 15) != 150 || Levy(1000, -20) != -200 {
		t.Error("Levy")
	}
	if IDByCode("fortress_hotan") != 3 || IDByCode("FORTRESS_DONWHANG") != 0 || IDByCode("xxx") != 0 {
		t.Error("IDByCode")
	}
}

func TestHolder1058(t *testing.T) {
	ctx := context.Background()
	s := NewMemStore(Fortress{ID: 1, GuildID: 5, NPCHired: 3})
	holderOf(t, ctx, s)
}

// holderOf runs a capture and two wars' ends over fortress 1, guild 5's with
// NPCs hired.
func holderOf(t *testing.T, ctx context.Context, s Store) {
	t.Helper()
	check := func(what string, owner, temp int64, npc uint8) {
		t.Helper()
		if f, err := s.Get(ctx, 1); err != nil || f.GuildID != owner || f.TempGuildID != temp || f.NPCHired != npc {
			t.Errorf("%s: %+v %v", what, f, err)
		}
	}
	if err := s.SetOwner(ctx, 1, 5); err != nil {
		t.Fatal(err)
	}
	check("the owner kept it", 5, 0, 3)
	if err := s.SetHolder(ctx, 1, 9); err != nil {
		t.Fatal(err)
	}
	check("taken", 5, 9, 0)
	if err := s.SetOwner(ctx, 1, 9); err != nil {
		t.Fatal(err)
	}
	check("the war over", 9, 0, 0)
}
