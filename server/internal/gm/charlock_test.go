package gm

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charlock"
)

const pinTestDevice = "0123456789abcdef0123456789abcdef"

type pinTest struct {
	ctx    context.Context
	now    time.Time
	accts  *account.MemStore
	chars  *character.MemStore
	locks  *charlock.Service
	deps   *Deps
	actor  Actor
	ids    map[string]int64
	tokens map[string]string
}

func newPinTest(t *testing.T) *pinTest {
	t.Helper()
	ctx := context.Background()
	accts := account.NewMemStore()
	ids := map[string]int64{}
	chars := character.NewMemStore()
	for _, row := range []struct{ user, char string }{{"alice", "Aria"}, {"bob", "Bora"}, {"carol", "Cara"}} {
		acc, err := accts.Register(ctx, row.user, "pw")
		if err != nil {
			t.Fatal(err)
		}
		ids[row.user] = acc.ID
		if _, err := chars.Create(ctx, acc.ID, row.char); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	locks := &charlock.Service{Store: charlock.NewMemStore(), Now: func() time.Time { return now }}
	pt := &pinTest{
		ctx: ctx, now: now, accts: accts, chars: chars, locks: locks, ids: ids,
		deps:  &Deps{Chars: chars, AccountLookup: accts, Locks: locks},
		actor: Actor{Account: "alice", Name: "Aria"},
	}
	pt.deps.IsGMAccount = func(u string) bool { return u == "alice" || u == "bob" }
	return pt
}

func (p *pinTest) run(line string) Result { return p.deps.Run(p.ctx, p.actor, line) }

// setPin gives user a PIN, and optionally remembers the device and locks it.
func (p *pinTest) setPin(t *testing.T, user string, lock bool, remember bool) {
	t.Helper()
	id := p.ids[user]
	if c, err := p.locks.Create(p.ctx, id, "1234"); err != nil || c != charlock.OK {
		t.Fatalf("%s: create PIN %v %v", user, c, err)
	}
	if remember {
		if c, _ := p.locks.Verify(p.ctx, id, "1234", true, pinTestDevice); c != charlock.OK {
			t.Fatalf("%s: remember device %v", user, c)
		}
	}
	if lock {
		for i := 0; i < charlock.MaxFailures; i++ {
			p.locks.Verify(p.ctx, id, "9999", false, "")
		}
		if st, _, _ := p.locks.Query(p.ctx, id, "", false); st.LockedFor == 0 {
			t.Fatalf("%s: PIN not locked after %d wrong entries", user, charlock.MaxFailures)
		}
	}
}

// The PIN's operator commands: /unlock lifts a lock keeping the PIN, /unpin
// removes the PIN and every remembered PC, both name the account by a
// character or as @account.
func TestUnpinAndUnlock(t *testing.T) {
	p := newPinTest(t)
	p.setPin(t, "alice", true, true)

	if res := p.run("/unlock Aria"); res.Refused {
		t.Fatalf("/unlock: %+v", res)
	}
	st, _, _ := p.locks.Query(p.ctx, p.ids["alice"], "", false)
	if !st.HasPin || st.LockedFor != 0 || st.AttemptsLeft != charlock.MaxFailures {
		t.Fatalf("after /unlock: %+v", st)
	}
	if c, _ := p.locks.Verify(p.ctx, p.ids["alice"], "1234", false, ""); c != charlock.OK {
		t.Fatalf("verify after /unlock: %d", c)
	}

	// @account names the account itself, with no character lookup.
	if res := p.run("/unlock @alice"); res.Refused {
		t.Fatalf("/unlock @account: %+v", res)
	}
	if res := p.run("/unpin @alice"); res.Refused || !strings.Contains(res.Text, "alice") {
		t.Fatalf("/unpin @account: %+v", res)
	}
	st, _, _ = p.locks.Query(p.ctx, p.ids["alice"], "", false)
	if st.HasPin || !st.Unlocked {
		t.Fatalf("after /unpin: %+v", st)
	}
	if res := p.run("/unpin Aria"); !res.Refused || !strings.Contains(res.Text, "has no PIN") {
		t.Fatalf("/unpin with no PIN should be refused as such: %+v", res)
	}
	// /unlock must also refuse an account with no PIN.
	if res := p.run("/unlock Aria"); !res.Refused || !strings.Contains(res.Text, "has no PIN") {
		t.Fatalf("/unlock with no PIN should be refused as such: %+v", res)
	}
	for _, bad := range []string{"/unpin", "/unlock", "/unpin A B", "/unpin Nobody"} {
		if res := p.run(bad); !res.Refused {
			t.Errorf("%q should be refused: %+v", bad, res)
		}
	}
	p.deps.Locks = nil
	if res := p.run("/unpin Aria"); !res.Refused {
		t.Fatalf("/unpin without a lock store should be refused: %+v", res)
	}
}

// A GM cannot change another GM's PIN or lock, by character name or as
// @account; their own account and a player's account are allowed, and with
// no GM hook set only the caller's own account is.
func TestPINCommandsRefuseAnotherGM(t *testing.T) {
	p := newPinTest(t)

	p.setPin(t, "bob", true, true)
	bobUnchanged := func(t *testing.T, why string) {
		t.Helper()
		st, remembered, _ := p.locks.Query(p.ctx, p.ids["bob"], pinTestDevice, false)
		if !st.HasPin || st.LockedFor == 0 || !remembered {
			t.Fatalf("%s changed bob's PIN state: %+v remembered=%v", why, st, remembered)
		}
	}
	for _, line := range []string{"/unpin Bora", "/unpin @bob", "/unlock Bora", "/unlock @bob"} {
		if res := p.run(line); !res.Refused || !strings.Contains(res.Text, "another game master") {
			t.Fatalf("%q should refuse another GM: %+v", line, res)
		}
		bobUnchanged(t, line)
	}

	p.setPin(t, "carol", false, false)
	if res := p.run("/unpin Cara"); res.Refused {
		t.Fatalf("/unpin a player's account: %+v", res)
	}
	if st, _, _ := p.locks.Query(p.ctx, p.ids["carol"], "", false); st.HasPin {
		t.Fatalf("carol still has a PIN after /unpin")
	}
	// The GM's own account is allowed.
	p.setPin(t, "alice", false, false)
	if res := p.run("/unpin @alice"); res.Refused {
		t.Fatalf("/unpin own account: %+v", res)
	}

	// Without the GM hook, only the caller's own account is allowed.
	p.setPin(t, "carol", false, false)
	p.setPin(t, "alice", false, false)
	p.deps.IsGMAccount = nil
	if res := p.run("/unpin Cara"); !res.Refused {
		t.Fatalf("with no GM hook /unpin Cara should be refused: %+v", res)
	}
	if st, _, _ := p.locks.Query(p.ctx, p.ids["carol"], "", false); !st.HasPin {
		t.Fatal("carol lost the PIN with no GM hook")
	}
	if res := p.run("/unpin @alice"); res.Refused {
		t.Fatalf("with no GM hook the caller's own account should be allowed: %+v", res)
	}
}
