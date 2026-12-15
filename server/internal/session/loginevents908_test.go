package session

// Round 908: the login service's events. The refusals that are the server's
// own reasons -- a block, the full server, inspection, the per-IP limit,
// already connected -- each make one login_refused event with the account
// as typed, the address and the words OpenSRO's login reply shows; a wrong
// password does not, except the one that reaches the tolerance, which
// closes the connection (wrong_password_limit) and whose automatic block is
// a banned event by "server". A client retrying in a loop makes one event a
// minute. No event carries the password.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// loginEvents908 are the feed's events after place for the account names
// given (other tests share the feed).
func loginEvents908(place uint64, names ...string) []events.Event {
	p, _ := events.Default.Read(place, "", 10000)
	var out []events.Event
	for _, e := range p.Events {
		for _, n := range names {
			if e.Account == n {
				out = append(out, e)
			}
		}
	}
	return out
}

func feedPlace908() uint64 {
	p, _ := events.Default.Read(events.Latest, "", 1)
	return p.Next
}

func TestLoginEvents908(t *testing.T) {
	f := newLogin788(t, LoginRules{BlockMinutes: 10, MaxPerIP: 1})
	place := feedPlace908()

	// Two wrong passwords: nothing. The third: the limit and the block.
	f.login("alice", "secret-guess-1", nil, "198.51.100.10")
	f.login("alice", "secret-guess-2", nil, "198.51.100.10")
	if evs := loginEvents908(place, "alice"); len(evs) != 0 {
		t.Fatalf("wrong passwords under the tolerance made %+v", evs)
	}
	f.login("alice", "secret-guess-3", nil, "198.51.100.10")
	evs := loginEvents908(place, "alice")
	if len(evs) != 2 {
		t.Fatalf("the third wrong password: %+v", evs)
	}
	ban, lim := evs[0], evs[1]
	if ban.Kind != events.KindBanned || ban.By != events.ByServer || ban.Code != "account" || ban.AccountID != 1 ||
		ban.Reason != DefaultLoginPunishmentGuide || ban.Until == nil || !ban.Until.Equal(login788T0.Add(10*time.Minute)) ||
		ban.IP != "198.51.100.10" {
		t.Fatalf("the automatic block's event %+v", ban)
	}
	if lim.Kind != events.KindLoginRefused || lim.Code != "wrong_password_limit" || lim.IP != "198.51.100.10" ||
		!strings.Contains(lim.Message, "3 of 3 attempts") {
		t.Fatalf("the limit's event %+v", lim)
	}

	// Blocked: the reason and the end; again at once: held back.
	place = feedPlace908()
	f.now = login788T0.Add(time.Minute)
	f.login("alice", "pw", nil, "198.51.100.10")
	f.login("alice", "pw", nil, "198.51.100.10")
	evs = loginEvents908(place, "alice")
	if len(evs) != 1 || evs[0].Code != "blocked" || evs[0].Reason != DefaultLoginPunishmentGuide || evs[0].AccountID != 1 ||
		evs[0].Until == nil || !strings.Contains(evs[0].Message, "account blocked") {
		t.Fatalf("blocked logins %+v", evs)
	}

	// Full, inspection, the per-IP limit, already connected.
	place = feedPlace908()
	f.status = ServerStatus{Current: 5, Max: 5}
	f.login("bob", "pw", nil, "198.51.100.11")
	f.status = ServerStatus{Inspection: true}
	f.login("bob", "pw", nil, "198.51.100.11")
	f.status = ServerStatus{}
	if out := f.login("bob", "pw", gateway.NewTestSession(9081), "198.51.100.11"); !out.Ack.OK {
		t.Fatalf("bob's login %+v", out.Ack)
	}
	f.login("bob", "pw", gateway.NewTestSession(9082), "198.51.100.12")
	f.login("gm", "pw", gateway.NewTestSession(9083), "198.51.100.11")
	evs = loginEvents908(place, "bob", "gm")
	var codes []string
	for _, e := range evs {
		codes = append(codes, e.Account+":"+e.Code)
	}
	if got := strings.Join(codes, " "); got != "bob:full bob:inspection bob:already_connected gm:ip_limit" {
		t.Fatalf("codes %q", got)
	}

	// Never a password, whatever was typed.
	p, _ := events.Default.Read(0, "", 100000)
	b, _ := json.Marshal(p.Events)
	if strings.Contains(string(b), "secret-guess") || strings.Contains(string(b), `"pw"`) {
		t.Fatal("a password reached the feed")
	}
}
