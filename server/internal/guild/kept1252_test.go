package guild

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Round 1252: a store that keeps memberships and unions answers what the
// tables say after every write there is.
func TestKeptGuildsFollowTheStoresWrites(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	plain := &SQLStore{db: s.db}
	ctx := context.Background()
	var guilds []int64
	same := func(after string) {
		t.Helper()
		for range 2 { // a read that misses, one that does not
			for c := int64(1); c <= 9; c++ {
				a, errA := s.GuildIDOf(ctx, c)
				b, errB := plain.GuildIDOf(ctx, c)
				if a != b || !errors.Is(errA, errB) {
					t.Fatalf("after %s: character %d in %d (%v), the table says %d (%v)", after, c, a, errA, b, errB)
				}
			}
			for _, g := range guilds {
				a, errA := s.UnionOf(ctx, g)
				b, errB := plain.UnionOf(ctx, g)
				if errA != nil || errB != nil || !reflect.DeepEqual(a, b) {
					t.Fatalf("after %s: guild %d in %+v (%v), the tables say %+v (%v)", after, g, a, errA, b, errB)
				}
				if a != nil {
					a.Slots[0] = -1 // a caller's own copy
				}
			}
		}
	}
	step := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		same(name)
	}
	for i, name := range []string{"KeptA", "KeptB", "KeptC"} {
		g, err := s.Create(ctx, name, int64(i+1), name+"m")
		if err != nil {
			t.Fatal(err)
		}
		guilds = append(guilds, g.ID)
		same("Create")
	}
	_, err := s.Join(ctx, guilds[0], 4, "four")
	step("Join", err)
	_, err = s.Join(ctx, guilds[0], 5, "five")
	step("Join", err)
	_, _, err = s.Leave(ctx, 4)
	step("Leave", err)
	_, err = s.Remove(ctx, 5)
	step("Remove", err)
	_, err = s.JoinUnion(ctx, guilds[1], guilds[0])
	step("JoinUnion", err)
	u, err := s.JoinUnion(ctx, guilds[2], guilds[0])
	step("JoinUnion", err)
	_, err = s.SetUnionLeader(ctx, u.ID, guilds[1])
	step("SetUnionLeader", err)
	_, err = s.SetUnionCrest(ctx, u.ID, make([]byte, 256))
	step("SetUnionCrest", err)
	step("ClearUnionCrest", s.ClearUnionCrest(ctx, u.ID))
	_, _, err = s.LeaveUnion(ctx, guilds[2])
	step("LeaveUnion", err)
	_, err = s.Disband(ctx, guilds[1])
	step("Disband", err)
	u, err = s.JoinUnion(ctx, guilds[2], guilds[0])
	step("JoinUnion", err)
	step("BreakUnion", s.BreakUnion(ctx, u.ID))
}

// Every store method that changes who is in which guild or union says so.
func TestEveryMembershipWriteAnnouncesItself(t *testing.T) {
	write := regexp.MustCompile(`(INSERT INTO|DELETE FROM) (guild_members|guilds|guild_unions|guild_union_members)\b|UPDATE (guild_unions|guild_union_members)\b|UPDATE guild_members SET guild_id`)
	fn := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?(\w+)`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		heads := fn.FindAllStringSubmatchIndex(src, -1)
		for i, h := range heads {
			end := len(src)
			if i+1 < len(heads) {
				end = heads[i+1][0]
			}
			name, body := src[h[2]:h[3]], src[h[0]:end]
			if !write.MatchString(body) || name == "leaveUnionTx" { // its callers do
				continue
			}
			found++
			if !strings.Contains(body, "defer s.changing(ctx)()") {
				t.Errorf("%s: %s changes a membership without s.changing", path, name)
			}
		}
	}
	if found < 9 {
		t.Errorf("only %d writers found, the test looks in the wrong place", found)
	}
}
