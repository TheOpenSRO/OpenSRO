package control

// Round 921: the grants over httptest -- POST /v1/message, /v1/silk and
// /v1/items -- with the console's real silk grant over memory stores and a
// fake session layer (the real one is internal/session's control921_test.go
// and cmd/server's control921_test.go): each answer, the audit line, the
// event with its by and request_id, request_id's replay and refusal, a
// retry after a lost answer granting once, and the secret nowhere.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// fakeGame921 is the session layer's half: who is in the world, the lines
// they got, the silk they were told, and a two-slot bag each.
type fakeGame921 struct {
	mu       sync.Mutex
	online   map[string]string // character -> account
	lines    []MessageRequest
	told     []int64 // account ids told their silk
	bags     map[string]int
	claims   map[string]bool
	accounts map[string]int64
}

func (g *fakeGame921) message(_ context.Context, m MessageRequest) (MessageResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for c, a := range g.online {
		if c == m.Character || (m.Character == "" && a == m.Account) {
			if m.As == AsWhisper && m.From == "Blocked" {
				return MessageResult{}, Refused(c + " blocks whispers from " + m.From)
			}
			g.lines = append(g.lines, m)
			return MessageResult{Character: c, Account: a}, nil
		}
	}
	return MessageResult{}, NotFound("no character named " + m.Character + " is in the world")
}

func (g *fakeGame921) silkChanged(id int64, ch gm.SilkChange) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, a := range g.online {
		if g.accounts[a] == id {
			g.told = append(g.told, id)
			return true
		}
	}
	return false
}

func (g *fakeGame921) give(_ context.Context, r ItemRequest) (ItemResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	acc, in := g.online[r.Character]
	if !in {
		return ItemResult{}, NotFound("no character named " + r.Character + " is in the world")
	}
	var id int64
	switch strings.ToUpper(r.Item) {
	case "ITEM_TEST_BLADE", "9001":
		id = 9001
	default:
		return ItemResult{}, BadRequest("item: no item " + r.Item + " in the item table")
	}
	out := ItemResult{Character: r.Character, Account: acc, ItemID: id, Code: "ITEM_TEST_BLADE", Count: r.Count, Plus: r.Plus}
	if r.Claim != "" && g.claims[r.Claim] {
		out.Duplicate = true
		return out, nil
	}
	if g.bags[r.Character]+r.Count > 2 {
		return ItemResult{}, Refused("no room in " + r.Character + "'s bag: nothing was given")
	}
	for i := 0; i < r.Count; i++ {
		out.Slots = append(out.Slots, g.bags[r.Character]+i)
	}
	g.bags[r.Character] += r.Count
	if r.Claim != "" {
		g.claims[r.Claim] = true
	}
	return out, nil
}

type fixture921 struct {
	*fixture
	game  *fakeGame921
	silk  *account.MemStore
	alice int64
}

// newFixture921 serves the API with alice (Aria, in the world), bob (Bram,
// offline) and the grants wired; tokens "panel" and "default".
func newFixture921(t *testing.T) *fixture921 {
	t.Helper()
	settings.Reset()
	t.Cleanup(settings.Reset)
	ctx := context.Background()
	accounts := account.NewMemStore()
	chars := character.NewMemStore()
	game := &fakeGame921{online: map[string]string{"Aria": "alice"}, bags: map[string]int{}, claims: map[string]bool{},
		accounts: map[string]int64{}}
	for _, p := range [][2]string{{"alice", "Aria"}, {"bob", "Bram"}} {
		acc, err := accounts.Add(p[0], "pw")
		if err != nil {
			t.Fatal(err)
		}
		game.accounts[p[0]] = acc.ID
		if _, err := chars.Create(ctx, acc.ID, p[1]); err != nil {
			t.Fatal(err)
		}
	}
	f := &fixture921{fixture: &fixture{t: t, log: &lockedBuf{}, sessions: &fakeSessions{chars: map[string]int64{}}},
		game: game, silk: accounts, alice: game.accounts["alice"]}
	f.gm = &gm.Deps{Chars: chars, AccountLookup: accounts, Punishments: accounts, Silk: accounts}
	f.restart()
	return f
}

// restart serves a new API over the same stores: the first answers kept in
// memory are gone, the ledger is not.
func (f *fixture921) restart() {
	t := f.t
	t.Helper()
	if f.srv != nil {
		f.srv.Close()
	}
	tokens, err := ParseTokens([]byte("panel:" + secret906 + "\n" + secret906b + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := OpenState("")
	if err != nil {
		t.Fatal(err)
	}
	g := f.game
	srv, err := New(Config{Tokens: tokens, Logger: slog.New(slog.NewTextHandler(f.log, nil))}, Deps{
		GM: f.gm, Version: "v0.0.0-test", Started: time.Now(), Events: events.Default,
		Message: g.message, ServerName: func() string { return "TestShard" }, SilkChanged: g.silkChanged, GiveItem: g.give,
	}, st)
	if err != nil {
		t.Fatal(err)
	}
	f.srv = httptest.NewServer(srv.Handler())
	t.Cleanup(f.srv.Close)
}

func feedPlace921() uint64 {
	p, _ := events.Default.Read(events.Latest, "", 1)
	return p.Next
}

// events921 are the feed's events of kind after place.
func events921(place uint64, kind string) []events.Event {
	p, _ := events.Default.Read(place, "", 100000)
	var out []events.Event
	for _, e := range p.Events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestControl921Message(t *testing.T) {
	f := newFixture921(t)
	place := feedPlace921()
	code, m := f.do("POST", "/v1/message", `{"character":"Aria","text":"  Your reward is in the mail.  "}`)
	if code != 200 || m["as"] != "system" || m["character"] != "Aria" || m["account"] != "alice" {
		t.Fatalf("system: %d %v", code, m)
	}
	code, m = f.do("POST", "/v1/message", `{"account":"alice","text":"psst","as":"whisper","request_id":"w-1"}`)
	if code != 200 || m["from"] != "TestShard" || m["request_id"] != "w-1" {
		t.Fatalf("whisper: %d %v", code, m)
	}
	code, m = f.do("POST", "/v1/message", `{"character":"Aria","text":"Event starts now","as":"banner"}`)
	if code != 200 || m["as"] != "banner" {
		t.Fatalf("banner: %d %v", code, m)
	}
	code, m = f.do("POST", "/v1/message", `{"character":"Aria","text":"hi","as":"whisper","from":"Quartermaster"}`)
	if code != 200 || m["from"] != "Quartermaster" {
		t.Fatalf("whisper from: %d %v", code, m)
	}
	f.game.mu.Lock()
	lines := append([]MessageRequest(nil), f.game.lines...)
	f.game.mu.Unlock()
	if len(lines) != 4 || lines[0] != (MessageRequest{Character: "Aria", Text: "Your reward is in the mail.", As: "system"}) ||
		lines[1] != (MessageRequest{Account: "alice", Text: "psst", As: "whisper", From: "TestShard"}) || lines[2].As != "banner" ||
		lines[3].From != "Quartermaster" {
		t.Fatalf("lines %+v", lines)
	}
	evs := events921(place, events.KindMessageSent)
	if len(evs) != 4 || evs[0].Code != "system" || evs[0].As != "system" || evs[0].Character != "Aria" || evs[0].Account != "alice" ||
		evs[0].By != "control:panel" || evs[0].RequestID != "" || evs[1].RequestID != "w-1" || evs[1].As != "whisper" {
		t.Fatalf("events %+v", evs)
	}
	// The event and the audit line never carry the text.
	b, _ := json.Marshal(evs)
	if strings.Contains(string(b), "reward") || strings.Contains(f.log.String(), "reward") {
		t.Fatalf("the text leaked: %s / %s", b, f.log.String())
	}
	if !strings.Contains(f.log.String(), `what=message target="character Aria"`) ||
		!strings.Contains(f.log.String(), `bytes\":27`) {
		t.Fatalf("audit %q", f.log.String())
	}

	// 404, 409, 400.
	if code, m := f.do("POST", "/v1/message", `{"character":"Bram","text":"hi"}`); code != 404 || errCode(m) != "not_found" {
		t.Fatalf("offline: %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/message", `{"character":"Aria","text":"hi","as":"whisper","from":"Blocked"}`); code != 409 {
		t.Fatalf("blocked: %d %v", code, m)
	}
	for _, body := range []string{
		`{"character":"Aria","text":"   "}`,
		`{"character":"Aria","text":"` + strings.Repeat("y", settings.MaxNoticeBytes+1) + `"}`,
		`{"character":"Aria","text":"hi","as":"shout"}`,
		`{"character":"Aria","text":"hi","from":"X"}`,
		`{"character":"Aria","text":"hi","as":"whisper","from":"two words"}`,
		`{"character":"Aria","account":"alice","text":"hi"}`,
		`{"text":"hi"}`,
		`{"character":"Aria","text":"hi","request_id":"no spaces allowed"}`,
	} {
		if code, m := f.do("POST", "/v1/message", body); code != 400 {
			t.Errorf("%.60s: %d %v", body, code, m)
		}
	}
	if n := len(events921(place, events.KindMessageSent)); n != 4 {
		t.Fatalf("%d events after the refusals", n)
	}
}

func TestControl921Silk(t *testing.T) {
	f := newFixture921(t)
	place := feedPlace921()
	// Offline bob, by account: changed, nobody told.
	code, m := f.do("POST", "/v1/silk", `{"account":"bob","amount":250,"reason":"weekly vote"}`)
	if code != 200 || m["kind"] != "silk" || m["changed"] != 250.0 || m["balance"] != 250.0 || m["online"] != false ||
		m["account"] != "bob" {
		t.Fatalf("bob: %d %v", code, m)
	}
	// Online alice, by character, gift: told at once.
	code, m = f.do("POST", "/v1/silk", `{"character":"Aria","amount":40,"kind":"gift"}`)
	if code != 200 || m["online"] != true || m["character"] != "Aria" || m["balance"] != 40.0 {
		t.Fatalf("Aria gift: %d %v", code, m)
	}
	bal := m["balances"].(map[string]any)
	if bal["silk"] != 0.0 || bal["gift"] != 40.0 || bal["point"] != 0.0 {
		t.Fatalf("balances %v", bal)
	}
	// Points, then more taken than there is: floored at 0.
	if code, m := f.do("POST", "/v1/silk", `{"account":"alice","amount":15,"kind":"point"}`); code != 200 || m["balance"] != 15.0 {
		t.Fatalf("points: %d %v", code, m)
	}
	code, m = f.do("POST", "/v1/silk", `{"account":"bob","amount":-1000}`)
	if code != 200 || m["changed"] != -250.0 || m["balance"] != 0.0 {
		t.Fatalf("taken: %d %v", code, m)
	}
	f.game.mu.Lock()
	told := append([]int64(nil), f.game.told...)
	f.game.mu.Unlock()
	if len(told) != 2 || told[0] != f.alice {
		t.Fatalf("told %v", told)
	}
	evs := events921(place, events.KindSilkGranted)
	if len(evs) != 4 || evs[0].Account != "bob" || evs[0].Amount != 250 || evs[0].Balance == nil || *evs[0].Balance != 250 ||
		evs[0].Reason != "weekly vote" || evs[0].By != "control:panel" || evs[0].Code != "silk" ||
		evs[0].Changed == nil || *evs[0].Changed != 250 ||
		evs[1].Character != "Aria" || evs[1].Code != "gift" || evs[3].Amount != -1000 || *evs[3].Balance != 0 ||
		evs[3].Changed == nil || *evs[3].Changed != -250 {
		t.Fatalf("events %+v", evs)
	}
	if !strings.Contains(f.log.String(), `what=silk target="account bob"`) {
		t.Fatalf("audit %q", f.log.String())
	}

	// 400 and 404.
	for _, body := range []string{`{"account":"bob"}`, `{"account":"bob","amount":0}`, `{"account":"bob","amount":1000001}`,
		`{"account":"bob","amount":-1000001}`, `{"account":"bob","amount":1,"kind":"mileage"}`, `{"account":"bob","amount":1.5}`,
		`{"account":"bob","amount":1,"reason":"` + strings.Repeat("r", MaxReasonBytes+1) + `"}`, `{"amount":5}`} {
		if code, m := f.do("POST", "/v1/silk", body); code != 400 {
			t.Errorf("%.60s: %d %v", body, code, m)
		}
	}
	for _, body := range []string{`{"account":"nobody","amount":5}`, `{"character":"Nobody","amount":5}`} {
		if code, m := f.do("POST", "/v1/silk", body); code != 404 || !strings.HasPrefix(errMessage(m), "no ") {
			t.Errorf("%s: %d %v", body, code, m)
		}
	}

	// request_id: the retry is the first answer again, granted once; the
	// same id with another request is refused; another token's same id is
	// its own.
	place = feedPlace921()
	body := `{"account":"bob","amount":100,"request_id":"vote-2026-12-15-bob"}`
	code, first, _ := f.doAs(secret906, "POST", "/v1/silk", body)
	code2, again, h := f.doAs(secret906, "POST", "/v1/silk", body)
	if code != 200 || code2 != 200 || h.Get("Idempotent-Replay") != "true" || again["balance"] != 100.0 ||
		again["request_id"] != "vote-2026-12-15-bob" || first["balance"] != 100.0 {
		t.Fatalf("retry: %d %v / %d %v %v", code, first, code2, again, h)
	}
	if code, m := f.do("POST", "/v1/silk", `{"account":"bob","amount":999,"request_id":"vote-2026-12-15-bob"}`); code != 409 {
		t.Fatalf("same id, other request: %d %v", code, m)
	}
	if code, m, _ := f.doAs(secret906b, "POST", "/v1/silk", body); code != 200 || m["balance"] != 200.0 {
		t.Fatalf("the other token's id: %d %v", code, m)
	}
	if evs := events921(place, events.KindSilkGranted); len(evs) != 2 || evs[0].RequestID != "vote-2026-12-15-bob" ||
		evs[1].By != "control:default" {
		t.Fatalf("events %+v", evs)
	}

	// The commit's acknowledgement lost (a timeout after the commit): the
	// ledger shows the grant stands, so it is answered and published once;
	// after a restart (the first answers gone) the retry is a duplicate
	// that changes nothing.
	place = feedPlace921()
	restore := txn.SetAfterCommitHookForTest(func(context.Context) error { return errors.New("timeout after the commit") })
	code, m = f.do("POST", "/v1/silk", `{"account":"bob","amount":5,"request_id":"lost-1"}`)
	restore()
	if code != 200 || m["changed"] != 5.0 || m["balance"] != 205.0 {
		t.Fatalf("the lost acknowledgement: %d %v", code, m)
	}
	f.restart()
	code, m = f.do("POST", "/v1/silk", `{"account":"bob","amount":5,"request_id":"lost-1"}`)
	if code != 200 || m["duplicate"] != true || m["changed"] != 0.0 || m["balance"] != 205.0 || m["online"] != false ||
		!strings.Contains(m["message"].(string), "nothing was changed") {
		t.Fatalf("its retry after a restart: %d %v (want 205: granted once)", code, m)
	}
	if s, _ := f.silk.Silk(context.Background(), f.game.accounts["bob"]); s.Own != 205 {
		t.Fatalf("bob's silk %+v", s)
	}
	if evs := events921(place, events.KindSilkGranted); len(evs) != 1 || evs[0].RequestID != "lost-1" || evs[0].Amount != 5 {
		t.Fatalf("events after the lost acknowledgement: %+v", evs)
	}

	// Never a secret in the log or the feed.
	p, _ := events.Default.Read(0, "", 100000)
	b, _ := json.Marshal(p.Events)
	for _, s := range []string{secret906, secret906b} {
		if strings.Contains(f.log.String(), s) || strings.Contains(string(b), s) {
			t.Fatal("a token's secret leaked")
		}
	}
}

func TestControl921Items(t *testing.T) {
	f := newFixture921(t)
	place := feedPlace921()
	code, m := f.do("POST", "/v1/items", `{"character":"Aria","item":"item_test_blade","plus":3,"request_id":"drop-1"}`)
	if code != 200 || m["character"] != "Aria" || m["account"] != "alice" || m["request_id"] != "drop-1" {
		t.Fatalf("give: %d %v", code, m)
	}
	it := m["item"].(map[string]any)
	if it["id"] != 9001.0 || it["code"] != "ITEM_TEST_BLADE" || it["plus"] != 3.0 || it["count"] != 1.0 {
		t.Fatalf("item %v", it)
	}
	code, again, h := f.doAs(secret906, "POST", "/v1/items", `{"character":"Aria","item":"item_test_blade","plus":3,"request_id":"drop-1"}`)
	if code != 200 || h.Get("Idempotent-Replay") != "true" || again["request_id"] != "drop-1" {
		t.Fatalf("retry: %d %v", code, again)
	}
	if code, m := f.do("POST", "/v1/items", `{"character":"Aria","item":9001}`); code != 200 {
		t.Fatalf("by id: %d %v", code, m)
	}
	// The bag holds two: a third is refused whole.
	if code, m := f.do("POST", "/v1/items", `{"character":"Aria","item":9001}`); code != 409 || !strings.Contains(errMessage(m), "nothing was given") {
		t.Fatalf("full bag: %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/items", `{"character":"Bram","item":9001}`); code != 404 {
		t.Fatalf("offline: %d %v", code, m)
	}
	for _, body := range []string{`{"item":9001}`, `{"character":"@alice","item":9001}`, `{"character":"Aria"}`,
		`{"character":"Aria","item":0}`, `{"character":"Aria","item":-4}`, `{"character":"Aria","item":"NOPE"}`,
		`{"character":"Aria","item":9001,"count":0}`, `{"character":"Aria","item":9001,"plus":-1}`} {
		if code, m := f.do("POST", "/v1/items", body); code != 400 {
			t.Errorf("%s: %d %v", body, code, m)
		}
	}
	evs := events921(place, events.KindItemGranted)
	if len(evs) != 2 || evs[0].Character != "Aria" || evs[0].Account != "alice" || evs[0].Item == nil ||
		*evs[0].Item != (events.Item{ID: 9001, Code: "ITEM_TEST_BLADE", Plus: 3, Count: 1}) || evs[0].By != "control:panel" ||
		evs[0].RequestID != "drop-1" || evs[1].RequestID != "" {
		t.Fatalf("events %+v", evs)
	}
	if !strings.Contains(f.log.String(), `what=items target="character Aria"`) ||
		!strings.Contains(f.log.String(), "result=refused") {
		t.Fatalf("audit %q", f.log.String())
	}
}

// A server without the session layer's half answers 503, as round 906's
// endpoints do.
func TestControl921Unavailable(t *testing.T) {
	f := newFixture(t, "")
	for _, c := range []struct{ path, body string }{
		{"/v1/message", `{"character":"Aria","text":"hi"}`},
		{"/v1/items", `{"character":"Aria","item":1}`},
		{"/v1/silk", `{"account":"alice","amount":1}`},
	} {
		if code, m := f.do("POST", c.path, c.body); code != 503 || errCode(m) != "unavailable" {
			t.Errorf("%s: %d %v", c.path, code, m)
		}
	}
}
