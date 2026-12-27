package account

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
)

// testDSN points at a local PostgreSQL instance for tests. Override with
// OPENSRO_TEST_POSTGRES_DSN if your dev setup differs (e.g. CI).
func testDSN() string {
	if v := os.Getenv("OPENSRO_TEST_POSTGRES_DSN"); v != "" {
		return v
	}
	return "postgres://postgres:postgres@localhost:5432/opensro_test?sslmode=disable"
}

func openTestSQLStore(t *testing.T) *SQLStore {
	t.Helper()
	s, err := OpenSQLStore(testDSN())
	if err != nil {
		t.Fatalf("OpenSQLStore: %v (is postgres running? see testDSN)", err)
	}
	// Each test gets a clean table -- tests share one real Postgres
	// instance/database, unlike SQLite's ":memory:" trick.
	if _, err := s.db.Exec(`TRUNCATE TABLE accounts RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncating accounts table: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSQLStoreRegisterAndAuthenticate(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()

	acc, err := store.Register(ctx, "alice", "hunter2")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if acc.ID == 0 {
		t.Fatal("expected a nonzero assigned ID")
	}

	got, err := store.Authenticate(ctx, "alice", "hunter2")
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if got.Username != "alice" {
		t.Fatalf("got username %q, want alice", got.Username)
	}
}

func TestSQLStoreRegisterDuplicateUsername(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()

	if _, err := store.Register(ctx, "alice", "pw1"); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	_, err := store.Register(ctx, "alice", "pw2")
	if !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("got %v, want ErrUsernameTaken", err)
	}
}

func TestSQLStoreAuthenticateWrongPassword(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	store.Register(ctx, "alice", "hunter2")

	_, err := store.Authenticate(ctx, "alice", "wrong")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
}

func TestSQLStoreAuthenticateUnknownUser(t *testing.T) {
	store := openTestSQLStore(t)
	_, err := store.Authenticate(context.Background(), "nobody", "anything")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
}

func TestSQLStoreBlockedAccount(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	store.Register(ctx, "alice", "hunter2")

	if err := store.SetBlocked(ctx, "alice", true, "test"); err != nil {
		t.Fatalf("SetBlocked: %v", err)
	}

	_, err := store.Authenticate(ctx, "alice", "hunter2")
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("got %v, want ErrBlocked", err)
	}

	if err := store.SetBlocked(ctx, "alice", false, ""); err != nil {
		t.Fatalf("un-blocking: %v", err)
	}
	if _, err := store.Authenticate(ctx, "alice", "hunter2"); err != nil {
		t.Fatalf("expected auth to succeed after unblocking, got: %v", err)
	}
}

func TestSQLStoreSetBlockedUnknownAccount(t *testing.T) {
	store := openTestSQLStore(t)
	err := store.SetBlocked(context.Background(), "nobody", true, "test")
	if err == nil {
		t.Fatal("expected an error blocking a nonexistent account, got nil")
	}
}

// TestSQLStorePersistsAcrossReopen confirms data survives closing this
// store's connection and reopening a new one against the same database --
// the whole point of this being a persistent Store rather than MemStore.
func TestSQLStorePersistsAcrossReopen(t *testing.T) {
	store := openTestSQLStore(t) // truncates, but we close it ourselves below
	ctx := context.Background()

	if _, err := store.Register(ctx, "alice", "hunter2"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := OpenSQLStore(testDSN())
	if err != nil {
		t.Fatalf("OpenSQLStore (second open): %v", err)
	}
	defer s2.Close()

	if _, err := s2.Authenticate(ctx, "alice", "hunter2"); err != nil {
		t.Fatalf("expected account to persist across reopen, got: %v", err)
	}
}

// Both Store and Registerer should be satisfied at compile time.
var (
	_ Store      = (*SQLStore)(nil)
	_ Registerer = (*SQLStore)(nil)
)

// The warehouse size persists (round 498): 0 for a new account, 180 after one
// expansion from the default 150 -- still 180 through a reopen -- and
// ErrChestFull, unchanged, once 210 + 30 would pass the 210 ceiling.
func TestSQLStoreChestSizeRoundTrip(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	acc, err := store.Register(ctx, "alice", "hunter2")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if n, err := store.ChestSize(ctx, acc.ID); err != nil || n != 0 {
		t.Fatalf("ChestSize of a new account = %d, %v; want 0, nil", n, err)
	}
	if n, err := store.ExpandChest(ctx, acc.ID, 150, 30, 210); err != nil || n != 180 {
		t.Fatalf("ExpandChest = %d, %v; want 180", n, err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	s2, err := OpenSQLStore(testDSN())
	if err != nil {
		t.Fatalf("OpenSQLStore (second open): %v", err)
	}
	defer s2.Close()
	if n, err := s2.ChestSize(ctx, acc.ID); err != nil || n != 180 {
		t.Fatalf("ChestSize after reopen = %d, %v; want 180", n, err)
	}
	if n, err := s2.ExpandChest(ctx, acc.ID, 150, 30, 210); err != nil || n != 210 {
		t.Fatalf("ExpandChest = %d, %v; want 210", n, err)
	}
	if _, err := s2.ExpandChest(ctx, acc.ID, 150, 30, 210); !errors.Is(err, ErrChestFull) {
		t.Fatalf("ExpandChest from 210 = %v, want ErrChestFull", err)
	}
	if n, _ := s2.ChestSize(ctx, acc.ID); n != 210 {
		t.Fatalf("a refused expansion changed the size to %d, want 210", n)
	}
	if _, err := s2.ExpandChest(ctx, acc.ID+1000, 150, 30, 210); !errors.Is(err, ErrNoSuchAccount) {
		t.Fatalf("ExpandChest on a missing account = %v, want ErrNoSuchAccount", err)
	}
}

// Sizes stored while the default was 50 keep the slots bought when it became
// 150 (round 1238): opening the store adds 100, up to 210, and a second open
// changes nothing. 0 is the default and stays.
func TestSQLStoreChestSizesMoveToTheLargerDefault(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	want := map[int64]int{}
	for i, c := range []struct{ old, now int }{{0, 0}, {50, 150}, {80, 180}, {110, 210}, {140, 210}, {170, 210}, {200, 210}, {180, 180}, {210, 210}} {
		acc, err := store.Register(ctx, fmt.Sprintf("chest%d", i), "hunter2")
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		if _, err := store.db.Exec(`UPDATE accounts SET chest_size = $1 WHERE id = $2`, c.old, acc.ID); err != nil {
			t.Fatalf("seeding %d: %v", c.old, err)
		}
		want[acc.ID] = c.now
	}
	for open := 1; open <= 2; open++ {
		s, err := OpenSQLStore(testDSN())
		if err != nil {
			t.Fatalf("open %d: %v", open, err)
		}
		for id, n := range want {
			if got, err := s.ChestSize(ctx, id); err != nil || got != n {
				t.Errorf("open %d, account %d: size %d, %v; want %d", open, id, got, err, n)
			}
		}
		s.Close()
	}
}

// Authenticate's Account carries the stored warehouse size, as MemStore's
// does (round 501): 0 for a new account, 180 after one expansion. Before round
// 501 SQLStore never selected chest_size, so the field read 0 after the
// expansion, contradicting its comment.
func TestSQLStoreAuthenticateCarriesChestSize(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	acc, err := store.Register(ctx, "alice", "hunter2")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	got, err := store.Authenticate(ctx, "alice", "hunter2")
	if err != nil {
		t.Fatalf("Authenticate of a new account: %v", err)
	}
	if got.ChestSize != 0 {
		t.Fatalf("Authenticate of a new account: ChestSize %d, want 0", got.ChestSize)
	}
	if _, err := store.ExpandChest(ctx, acc.ID, 150, 30, 210); err != nil {
		t.Fatalf("ExpandChest: %v", err)
	}
	got, err = store.Authenticate(ctx, "alice", "hunter2")
	if err != nil {
		t.Fatalf("Authenticate after an expansion: %v", err)
	}
	if got.ChestSize != 180 {
		t.Fatalf("Authenticate after an expansion: ChestSize %d, want 180", got.ChestSize)
	}
}

// Both stores keep the warehouse size.
var (
	_ ChestSizeStore = (*SQLStore)(nil)
	_ ChestSizeStore = (*MemStore)(nil)
)
