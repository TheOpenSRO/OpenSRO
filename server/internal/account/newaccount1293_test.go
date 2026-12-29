package account

import (
	"context"
	"testing"
)

// Round 1293: the silk of a new account, on both stores: the ones registered
// while it is set, once, and beside no other starting grant.
func TestNewAccountSilk(t *testing.T) {
	type store interface {
		silkTestStore
		SetNewAccountSilk(func() int64)
	}
	for name, open := range map[string]func(*testing.T) store{
		"mem": func(*testing.T) store { return NewMemStore() },
		"sql": func(t *testing.T) store { return openTestSQLStore(t) },
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s := open(t)
			reg := func(n string) int64 {
				a, err := s.Register(ctx, n, "pw")
				if err != nil {
					t.Fatal(err)
				}
				return a.ID
			}
			own := func(id int64) int64 {
				b, err := s.Silk(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				return b.Own
			}
			before := reg("before")
			s.SetNewAccountSilk(func() int64 { return 100000 })
			after := reg("after")
			if own(before) != 0 || own(after) != 100000 || own(after) != 100000 {
				t.Errorf("before %d, after %d", own(before), own(after))
			}
			s.SetStartingSilk(5)
			if own(before) != 5 || own(after) != 100000 {
				t.Errorf("with a starting grant: before %d, after %d", own(before), own(after))
			}
		})
	}
}
