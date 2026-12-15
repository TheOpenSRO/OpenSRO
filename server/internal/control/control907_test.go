package control

// Round 907: the declared bots in the control API -- a player's "bot", the
// status's bot_policy and bots_online, and the two settings changed live.
// NEGATIVE: before round 907 none of these names exist.

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

func newFixture907(t *testing.T) *fixture {
	t.Helper()
	settings.Reset()
	t.Cleanup(settings.Reset)
	st, err := OpenState("")
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := ParseTokens([]byte("panel:" + secret906 + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, log: &lockedBuf{}, state: st}
	srv, err := New(Config{Tokens: tokens, Logger: slog.New(slog.NewTextHandler(f.log, nil))}, Deps{
		GM: &gm.Deps{}, Version: "v0.0.0-test", Started: time.Now().Add(-time.Minute),
		Counts: func() (int, int) { return 3, 3 },
		Players: func() []Player {
			return []Player{
				{Name: "Aria", Account: "alice", AccountID: 1, Level: 7, Zone: "jangan", IP: "192.0.2.5", Device: "-", Bot: "external"},
				{Name: "Bram", Account: "bob", AccountID: 2, Level: 9, Zone: "jangan", IP: "192.0.2.5", Device: "-", Bot: "builtin"},
				{Name: "Cato", Account: "carol", AccountID: 3, Level: 3, Zone: "jangan", IP: "192.0.2.6", Device: "-"},
			}
		},
		BotsOnline: func() int { return 2 },
	}, st)
	if err != nil {
		t.Fatal(err)
	}
	f.srv = httptest.NewServer(srv.Handler())
	t.Cleanup(f.srv.Close)
	return f
}

// The status carries the policy and the number of bots online; a player's
// entry carries the kind its client declared, and no "bot" at all when its
// bot state is off.
func TestControl907StatusAndPlayers(t *testing.T) {
	f := newFixture907(t)
	code, m := f.do("GET", "/v1/status", "")
	if code != 200 || m["bot_policy"] != "allowed" || m["bots_online"] != 2.0 {
		t.Fatalf("status %d %v", code, m)
	}
	code, m = f.do("GET", "/v1/players", "")
	ps, _ := m["players"].([]any)
	if code != 200 || len(ps) != 3 {
		t.Fatalf("players %d %v", code, m)
	}
	aria, bram, cato := ps[0].(map[string]any), ps[1].(map[string]any), ps[2].(map[string]any)
	if aria["bot"] != "external" || bram["bot"] != "builtin" {
		t.Fatalf("bots %v %v", aria["bot"], bram["bot"])
	}
	if _, has := cato["bot"]; has {
		t.Fatalf("Cato, not a bot, has a bot field: %v", cato)
	}
	// A server that gives no count (the older fixture) leaves bots_online
	// out and still says its policy.
	old := newFixture(t, "")
	code, m = old.do("GET", "/v1/status", "")
	if _, has := m["bots_online"]; code != 200 || has || m["bot_policy"] != "allowed" {
		t.Fatalf("status without a bot count: %d %v", code, m)
	}
}

// bot_policy and max_bots_per_ip are settings like the others: listed,
// changed live, refused with the registry's reason, put back by null.
func TestControl907Settings(t *testing.T) {
	f := newFixture907(t)
	code, m := f.do("GET", "/v1/settings", "")
	all, _ := m["settings"].(map[string]any)
	if code != 200 || all["bot_policy"] != "allowed" || all["max_bots_per_ip"] != 0.0 {
		t.Fatalf("get %d %v", code, m)
	}
	code, m = f.do("PATCH", "/v1/settings", `{"bot_policy":"builtin","max_bots_per_ip":2}`)
	if code != 200 || settings.Get().BotPolicy != "builtin" || settings.Get().MaxBotsPerIP != 2 {
		t.Fatalf("patch %d %v %+v", code, m, settings.Get())
	}
	if code, m := f.do("GET", "/v1/status", ""); code != 200 || m["bot_policy"] != "builtin" {
		t.Fatalf("status after the change: %d %v", code, m)
	}
	before := settings.Get()
	for body, want := range map[string]string{
		`{"bot_policy":"sometimes"}`: `bot policy "sometimes": want allowed, builtin or refused`,
		`{"bot_policy":3}`:           "bot_policy",
		`{"max_bots_per_ip":-1}`:     "max bots per ip -1",
		`{"max_bots_per_ip":"two"}`:  "max_bots_per_ip",
	} {
		code, m := f.do("PATCH", "/v1/settings", body)
		if code != 400 || !strings.Contains(errMessage(m), want) {
			t.Errorf("%s: %d %v", body, code, m)
		}
		if settings.Get() != before {
			t.Fatalf("%s changed the registry", body)
		}
	}
	code, m = f.do("PATCH", "/v1/settings", `{"bot_policy":"refused"}`)
	if code != 200 || settings.Get().BotPolicy != "refused" {
		t.Fatalf("refused %d %v", code, m)
	}
	code, m = f.do("PATCH", "/v1/settings", `{"bot_policy":null,"max_bots_per_ip":null}`)
	if code != 200 || settings.Get().BotPolicy != "allowed" || settings.Get().MaxBotsPerIP != 0 {
		t.Fatalf("null %d %v %+v", code, m, settings.Get())
	}
	if log := f.log.String(); !strings.Contains(log, `what=settings before="{\"bot_policy\":\"allowed\",\"max_bots_per_ip\":0}" after="{\"bot_policy\":\"builtin\",\"max_bots_per_ip\":2}"`) {
		t.Fatalf("audit:\n%s", log)
	}
}
