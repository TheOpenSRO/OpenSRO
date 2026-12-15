package character

// Round 923: the control API's character search, on both stores: a part of
// the name or of the account's name, without case, the names starting with
// it first, paged with the total; no LIKE wildcard in the text.

import (
	"context"
	"strings"
	"testing"
)

func searchNames(t *testing.T, s Searcher, q string, limit, offset int) (string, int) {
	t.Helper()
	rows, total, err := s.Search(context.Background(), q, limit, offset)
	if err != nil {
		t.Fatalf("Search(%q): %v", q, err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Name+"@"+r.Account)
	}
	return strings.Join(names, ","), total
}

// exerciseSearch: Aria and Arwen on alice, Cyra on carol, Bram on an
// account the store cannot name.
func exerciseSearch(t *testing.T, s Searcher) {
	t.Helper()
	for _, c := range []struct {
		q             string
		limit, offset int
		want          string
		total         int
	}{
		{"AR", 50, 0, "Aria@alice,Arwen@alice,Cyra@carol", 3},
		{"ar", 1, 1, "Arwen@alice", 3},
		{"ar", 5, 3, "", 3},
		{"", 50, 0, "Aria@alice,Arwen@alice,Bram@,Cyra@carol", 4},
		{"ram", 50, 0, "Bram@", 1},
		{"%", 50, 0, "", 0},
		{"_", 50, 0, "", 0},
		{"carol", 50, 0, "Cyra@carol", 1},
	} {
		got, total := searchNames(t, s, c.q, c.limit, c.offset)
		if got != c.want || total != c.total {
			t.Errorf("Search(%q, %d, %d) = %q (total %d), want %q (total %d)", c.q, c.limit, c.offset, got, total, c.want, c.total)
		}
	}
}

func TestRound923SearchMem(t *testing.T) {
	m := NewMemStore()
	ctx := context.Background()
	for _, c := range []struct {
		acc  int64
		name string
	}{{1, "Aria"}, {1, "Arwen"}, {2, "Cyra"}, {99, "Bram"}} {
		if _, err := m.Create(ctx, c.acc, c.name); err != nil {
			t.Fatal(err)
		}
	}
	m.SetAccountNames(func(id int64) string { return map[int64]string{1: "alice", 2: "carol"}[id] })
	exerciseSearch(t, m)
}

func TestRound923SearchSQL(t *testing.T) {
	s := openTestSQLStore(t)
	ctx := context.Background()
	// The account store's table (the columns the search reads; the rest
	// have defaults there).
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS accounts (id BIGSERIAL PRIMARY KEY, username TEXT NOT NULL UNIQUE,
		password_hash BYTEA NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`TRUNCATE TABLE accounts RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, u := range []string{"alice", "carol"} {
		var id int64
		if err := s.db.QueryRow(`INSERT INTO accounts (username, password_hash) VALUES ($1, '\x00') RETURNING id`, u).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[u] = id
	}
	for _, c := range []struct {
		acc  int64
		name string
	}{{ids["alice"], "Aria"}, {ids["alice"], "Arwen"}, {ids["carol"], "Cyra"}, {99999, "Bram"}} {
		if _, err := s.Create(ctx, c.acc, c.name); err != nil {
			t.Fatal(err)
		}
	}
	exerciseSearch(t, s)
}
