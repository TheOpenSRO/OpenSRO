package guild

// Round 923: the control API's guild and union directory, on both stores.

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type directoryStore interface {
	Store
	UnionStore
	Directory
}

// exerciseDirectory: Lions (Aria master, Cyra), Tigers (Bram), Owls
// (Dara); Lions and Tigers allied, Lions leading.
func exerciseDirectory(t *testing.T, s directoryStore) {
	t.Helper()
	ctx := context.Background()
	lions, err := s.Create(ctx, "Lions", 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Join(ctx, lions.ID, 2, "Cyra"); err != nil {
		t.Fatal(err)
	}
	tigers, err := s.Create(ctx, "Tigers", 3, "Bram")
	if err != nil {
		t.Fatal(err)
	}
	owls, err := s.Create(ctx, "Owls", 5, "Dara")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.JoinUnion(ctx, tigers.ID, lions.ID)
	if err != nil {
		t.Fatal(err)
	}
	names := func(q string, limit, offset int) (string, int, []Summary) {
		rows, total, err := s.SearchGuilds(ctx, q, limit, offset)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.Name)
		}
		return strings.Join(out, ","), total, rows
	}
	got, total, rows := names("", 50, 0)
	if got != "Lions,Owls,Tigers" || total != 3 {
		t.Fatalf("every guild: %q %d", got, total)
	}
	l := rows[0]
	if l.ID != lions.ID || l.Members != 2 || l.LeaderID != 1 || l.LeaderName != "Aria" || l.UnionID != u.ID || l.Level != 1 {
		t.Fatalf("Lions: %+v", l)
	}
	if rows[1].UnionID != 0 || rows[1].Members != 1 {
		t.Fatalf("Owls: %+v", rows[1])
	}
	for q, want := range map[string]string{"O": "Owls,Lions", "TIG": "Tigers", "%": "", "zz": ""} {
		if got, _, _ := names(q, 50, 0); got != want {
			t.Errorf("q=%q: %q, want %q", q, got, want)
		}
	}
	if got, total, _ := names("", 1, 1); got != "Owls" || total != 3 {
		t.Fatalf("a page: %q %d", got, total)
	}
	refs, err := s.GuildsOf(ctx, []int64{1, 2, 3, 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 3 || refs[1].Name != "Lions" || refs[2].ID != lions.ID || refs[3].Name != "Tigers" {
		t.Fatalf("GuildsOf: %+v", refs)
	}
	if refs, err := s.GuildsOf(ctx, nil); err != nil || len(refs) != 0 {
		t.Fatalf("GuildsOf(nil): %v %v", refs, err)
	}
	us, err := s.Unions(ctx)
	if err != nil || len(us) != 1 || us[0].ID != u.ID || us[0].LeaderGuildID() != lions.ID || us[0].Slots[1] != tigers.ID {
		t.Fatalf("Unions: %+v %v", us, err)
	}
	if one, err := s.UnionByID(ctx, u.ID); err != nil || one.LeaderGuildID() != lions.ID {
		t.Fatalf("UnionByID: %+v %v", one, err)
	}
	if _, err := s.UnionByID(ctx, u.ID+1000); !errors.Is(err, ErrUnionNotFound) {
		t.Fatalf("an unknown union: %v", err)
	}
	_ = owls
}

func TestRound923DirectoryMem(t *testing.T) { exerciseDirectory(t, NewMemStore()) }

func TestRound923DirectorySQL(t *testing.T) { exerciseDirectory(t, openTestSQLStore(t)) }
