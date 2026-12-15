package device

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Round 905: the device id's derivation, its hello and the ban list's two
// stores. NEGATIVE: before round 905 the package does not exist.

// vectorToken / vectorID are the derivation's test vector, the same pair the
// client's device_id_test.gd checks and docs/protocol/device_id.md quotes.
const (
	vectorToken = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	vectorID    = "eb6bc53e8e9ec862a14c68718459b1d102989196a30ebfbb70d55ce92c0ea482"
)

func TestFromTokenVector(t *testing.T) {
	id := FromToken(vectorToken)
	if id.Hex() != vectorID {
		t.Fatalf("FromToken = %s, want %s", id.Hex(), vectorID)
	}
	if id.Tag() != vectorID[:TagLen] || (ID{}).Tag() != "-" {
		t.Fatalf("tags %q %q", id.Tag(), (ID{}).Tag())
	}
	if FromToken(vectorToken[:63]+"0") == id {
		t.Fatal("another token gave the same id")
	}
	p, err := ParseHex(vectorID)
	if err != nil || p != id {
		t.Fatalf("ParseHex: %v %v", p, err)
	}
	for _, bad := range []string{"", "zz", vectorID[:62], vectorID + "00", "0000000000000000000000000000000000000000000000000000000000000000"} {
		if _, err := ParseHex(bad); err == nil {
			t.Errorf("ParseHex(%q) accepted", bad)
		}
	}
}

func TestHello(t *testing.T) {
	id := FromToken(vectorToken)
	h := EncodeHello(id)
	if len(h) != 33 || h[0] != 1 || !bytes.Equal(h[1:], id[:]) {
		t.Fatalf("hello % x", h)
	}
	got, err := DecodeHello(h)
	if err != nil || got != id {
		t.Fatalf("DecodeHello: %v %v", got, err)
	}
	if _, err := DecodeHello(append([]byte{2}, id[:]...)); !errors.Is(err, ErrVersion) {
		t.Fatalf("version 2: %v", err)
	}
	for _, bad := range [][]byte{nil, {1}, h[:32], append(append([]byte{}, h...), 0), make([]byte, 33)} {
		if len(bad) == 33 {
			bad[0] = 1 // the zero id
		}
		if _, err := DecodeHello(bad); err == nil {
			t.Errorf("DecodeHello(% x) accepted", bad)
		}
	}
}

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

func openTestSQLStore(t *testing.T) *SQLStore {
	t.Helper()
	db, err := sql.Open("pgx", testDSN())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("postgres: %v (see testDSN)", err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`TRUNCATE TABLE device_bans`); err != nil {
		t.Fatal(err)
	}
	return s
}

// The two stores hold to one contract: a timed ban holds until its end, a
// forever one until lifted, the newest first, lifting ends only the device's.
func TestBanStores(t *testing.T) {
	for _, c := range []struct {
		name string
		open func(*testing.T) Store
	}{
		{"mem", func(*testing.T) Store { return NewMemStore() }},
		{"sql", func(t *testing.T) Store { return openTestSQLStore(t) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := c.open(t)
			ctx := context.Background()
			t0 := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
			a, b := FromToken("a"), FromToken("b")
			if _, ok, err := s.ActiveBan(ctx, a, t0); ok || err != nil {
				t.Fatalf("empty: %v %v", ok, err)
			}
			timed, err := s.AddBan(ctx, Ban{ID: a, Reason: "r1", Executor: "gm", Character: "Alpha", BeginAt: t0, EndAt: t0.Add(time.Hour)})
			if err != nil || timed.Serial == 0 {
				t.Fatalf("AddBan: %+v %v", timed, err)
			}
			forever, err := s.AddBan(ctx, Ban{ID: b, Reason: "r2", Executor: "gm", BeginAt: t0})
			if err != nil {
				t.Fatal(err)
			}
			got, ok, err := s.ActiveBan(ctx, a, t0.Add(time.Minute))
			if err != nil || !ok || got.Serial != timed.Serial || got.Reason != "r1" || got.Character != "Alpha" ||
				got.Infinite() || !got.EndAt.Equal(t0.Add(time.Hour)) {
				t.Fatalf("ActiveBan(a): %+v %v %v", got, ok, err)
			}
			if _, ok, _ := s.ActiveBan(ctx, a, t0.Add(time.Hour)); ok {
				t.Fatal("a timed ban held past its end")
			}
			if _, ok, _ := s.ActiveBan(ctx, a, t0.Add(-time.Second)); ok {
				t.Fatal("a ban held before its begin")
			}
			all, err := s.ActiveBans(ctx, t0.Add(time.Minute))
			if err != nil || len(all) != 2 || all[0].Serial != forever.Serial || !all[0].Infinite() {
				t.Fatalf("ActiveBans: %+v %v", all, err)
			}
			if n, err := s.EndBans(ctx, b, t0.Add(2*time.Minute)); n != 1 || err != nil {
				t.Fatalf("EndBans(b): %d %v", n, err)
			}
			if _, ok, _ := s.ActiveBan(ctx, b, t0.Add(3*time.Minute)); ok {
				t.Fatal("a lifted ban still holds")
			}
			if _, ok, _ := s.ActiveBan(ctx, a, t0.Add(3*time.Minute)); !ok {
				t.Fatal("lifting b lifted a")
			}
			if n, _ := s.EndBans(ctx, b, t0.Add(4*time.Minute)); n != 0 {
				t.Fatalf("lifting again ended %d", n)
			}
		})
	}
}
