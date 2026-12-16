package guild

// Round 924: the operator's guild changes on both stores: a rename (the
// name rule, another guild's name in any case), the level and GP, the
// union's leading guild moved, and each undone with its transaction.

import (
	"context"
	"errors"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

type adminTestStore interface {
	Store
	AdminStore
	UnionStore
	Directory
}

func TestAdmin924Mem(t *testing.T) {
	m := NewMemStore()
	checkAdmin924(t, m, txn.For(m))
}

func TestAdmin924SQL(t *testing.T) {
	s := openTestSQLStore(t)
	checkAdmin924(t, s, txn.Runner{DB: s.db})
}

func checkAdmin924(t *testing.T, s adminTestStore, run interface {
	Run(context.Context, func(context.Context) error) error
}) {
	t.Helper()
	ctx := context.Background()
	a, err := s.Create(ctx, "Alpha", 92401, "Ann")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, "Beta", 92402, "Ben")
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Create(ctx, "Gamma", 92403, "Gus")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameGuild(ctx, a.ID, "BETA"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("another's name: %v", err)
	}
	if _, err := s.RenameGuild(ctx, a.ID, "A"); !errors.Is(err, ErrInvalidNameLength) {
		t.Fatalf("too short: %v", err)
	}
	if _, err := s.RenameGuild(ctx, 999999, "Omega"); !errors.Is(err, ErrGuildNotFound) {
		t.Fatalf("no guild: %v", err)
	}
	g, err := s.RenameGuild(ctx, a.ID, "Delta")
	if err != nil || g.Name != "Delta" {
		t.Fatalf("rename: %+v %v", g, err)
	}
	if got, err := s.GuildByName(ctx, "delta"); err != nil || got.ID != a.ID {
		t.Fatalf("by the new name: %+v %v", got, err)
	}
	// Its own name in another case is no clash.
	if g, err = s.RenameGuild(ctx, a.ID, "DELTA"); err != nil || g.Name != "DELTA" {
		t.Fatalf("recase: %+v %v", g, err)
	}
	// Undone with its transaction.
	boom := errors.New("boom")
	if err := run.Run(ctx, func(ctx context.Context) error {
		if _, err := s.RenameGuild(ctx, a.ID, "Epsilon"); err != nil {
			return err
		}
		if _, err := s.SetLevelGP(ctx, a.ID, 4, 123); err != nil {
			return err
		}
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("run: %v", err)
	}
	if got, _ := s.Get(ctx, a.ID); got.Name != "DELTA" || got.Level != FoundingLevel || got.GatheredSP != 0 {
		t.Fatalf("not undone: %+v", got)
	}
	if g, err = s.SetLevelGP(ctx, a.ID, 3, 777); err != nil || g.Level != 3 || g.GatheredSP != 777 {
		t.Fatalf("level and GP: %+v %v", g, err)
	}
	if _, err := s.SetLevelGP(ctx, a.ID, MaxLevel+1, 0); !errors.Is(err, ErrBadLevel) {
		t.Fatalf("level 6: %v", err)
	}
	if g, err = s.SetGuildNotice(ctx, a.ID, "Hi", "There"); err != nil || g.NoticeTitle != "Hi" || g.NoticeBody != "There" {
		t.Fatalf("notice: %+v %v", g, err)
	}

	u, err := s.JoinUnion(ctx, b.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u, err = s.JoinUnion(ctx, c.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if u.LeaderGuildID() != a.ID {
		t.Fatalf("leader %d", u.LeaderGuildID())
	}
	after, err := s.SetUnionLeader(ctx, u.ID, c.ID)
	if err != nil || after.LeaderGuildID() != c.ID || !after.Has(a.ID) || !after.Has(b.ID) || len(after.GuildIDs()) != 3 {
		t.Fatalf("leader moved: %+v %v", after, err)
	}
	if stored, err := s.UnionByID(ctx, u.ID); err != nil || stored.LeaderGuildID() != c.ID || len(stored.GuildIDs()) != 3 {
		t.Fatalf("stored: %+v %v", stored, err)
	}
	if again, err := s.SetUnionLeader(ctx, u.ID, c.ID); err != nil || again.LeaderGuildID() != c.ID {
		t.Fatalf("already leading: %+v %v", again, err)
	}
	d, err := s.Create(ctx, "Kappa", 92404, "Kim")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetUnionLeader(ctx, u.ID, d.ID); !errors.Is(err, ErrNotInThatUnion) {
		t.Fatalf("not in it: %v", err)
	}
	if _, err := s.SetUnionLeader(ctx, 999999, a.ID); !errors.Is(err, ErrNoSuchUnion) {
		t.Fatalf("no union: %v", err)
	}
}
