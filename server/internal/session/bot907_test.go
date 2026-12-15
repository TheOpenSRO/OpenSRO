package session

// Round 907: bots declare themselves and the operator sets the policy --
// the hello and its answer through the real gateway, each policy against
// each kind, the per-address limit, a refusal before and after the login,
// unreadable hellos, the login line, the metrics, /bots and the control
// API's fields. NEGATIVE: before round 907 a 0x000C is dropped by the
// handler chain like any opcode nobody handles: no answer, no state, and
// the login line has no bot field.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/bot"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// sess907 is a test session with an address of its own (documentation
// range), so the per-address limit can tell sessions apart.
func sess907(id uint64, ip string) *gateway.Session {
	s := gateway.NewTestSession(id)
	if ip != "" {
		s.SetRemoteAddr(&net.TCPAddr{IP: net.ParseIP(ip), Port: 40000 + int(id)})
	}
	return s
}

func on907(k bot.Kind) bot.Hello { return bot.Hello{Kind: k, On: true} }

// Each policy against each kind, state 1 and state 0: the verdict, and the
// state the session is left with.
func TestBot907PolicyByKind(t *testing.T) {
	want := map[bot.Policy][3]bot.Verdict{
		bot.PolicyAllowed: {bot.VerdictAccepted, bot.VerdictAccepted, bot.VerdictAccepted},
		bot.PolicyBuiltin: {bot.VerdictBuiltinOnly, bot.VerdictBuiltinOnly, bot.VerdictAccepted},
		bot.PolicyRefused: {bot.VerdictRefused, bot.VerdictRefused, bot.VerdictRefused},
	}
	id := uint64(0)
	for p, verdicts := range want {
		for i, k := range bot.Kinds {
			bots := NewBotSessions()
			id++
			s := sess907(id, "192.0.2.5")
			if SessionBot(s) != bot.KindNone {
				t.Fatal("a new session is a bot")
			}
			got := bots.Declare(s, on907(k), BotRules{Policy: p})
			if got != verdicts[i] {
				t.Errorf("policy %s, kind %s: verdict %s, want %s", p, k, got.Label(), verdicts[i].Label())
			}
			wantKind, wantCount := bot.KindNone, 0
			if got.Accepted() {
				wantKind, wantCount = k, 1
			}
			if SessionBot(s) != wantKind || bots.Count() != wantCount {
				t.Errorf("policy %s, kind %s: session %s, %d on", p, k, SessionBot(s), bots.Count())
			}
			// State 0 is always accepted and clears the state.
			if v := bots.Declare(s, bot.Hello{Kind: k}, BotRules{Policy: p}); v != bot.VerdictAccepted {
				t.Errorf("policy %s, kind %s: state 0 answered %s", p, k, v.Label())
			}
			if SessionBot(s) != bot.KindNone || bots.Count() != 0 {
				t.Errorf("policy %s, kind %s: state 0 left %s, %d on", p, k, SessionBot(s), bots.Count())
			}
		}
	}
}

// The per-address limit: the next state 1 from a full address is verdict 4;
// another address and an address-less session are not limited; state 0 and
// a closed session each free a place; a repeated state 1 is not counted
// twice; the policy is checked before the limit; 0 is off.
func TestBot907AddressLimit(t *testing.T) {
	bots := NewBotSessions()
	rules := BotRules{Policy: bot.PolicyAllowed, MaxPerIP: 2}
	a1, a2, a3 := sess907(1, "192.0.2.5"), sess907(2, "192.0.2.5"), sess907(3, "192.0.2.5")
	other := sess907(4, "192.0.2.6")
	for _, s := range []*gateway.Session{a1, a2} {
		if v := bots.Declare(s, on907(bot.KindExternal), rules); v != bot.VerdictAccepted {
			t.Fatalf("session %d: %s", s.ID(), v.Label())
		}
	}
	if v := bots.Declare(a3, on907(bot.KindBuiltin), rules); v != bot.VerdictAddressLimit || SessionBot(a3) != bot.KindNone {
		t.Fatalf("the third from the address: %s, session %s", v.Label(), SessionBot(a3))
	}
	if v := bots.Declare(other, on907(bot.KindExternal), rules); v != bot.VerdictAccepted {
		t.Fatalf("another address: %s", v.Label())
	}
	for i := 0; i < 3; i++ { // sessions with no address of their own are never limited
		if v := bots.Declare(gateway.NewTestSession(uint64(10+i)), on907(bot.KindExternal), rules); v != bot.VerdictAccepted {
			t.Fatalf("address-less session %d: %s", i, v.Label())
		}
	}
	// A repeated state 1 (here with another kind) is re-checked and not
	// counted twice: a1 keeps its place although the address is full.
	if v := bots.Declare(a1, on907(bot.KindBesideClient), rules); v != bot.VerdictAccepted || SessionBot(a1) != bot.KindBesideClient {
		t.Fatalf("a1 again: %s, session %s", v.Label(), SessionBot(a1))
	}
	if v := bots.Declare(a3, on907(bot.KindExternal), rules); v != bot.VerdictAddressLimit {
		t.Fatalf("a3 after a1's repeat: %s (a1 was counted twice, or not at all)", v.Label())
	}
	// State 0 frees a place.
	if v := bots.Declare(a2, bot.Hello{Kind: bot.KindExternal}, rules); v != bot.VerdictAccepted {
		t.Fatalf("a2 off: %s", v.Label())
	}
	if v := bots.Declare(a3, on907(bot.KindExternal), rules); v != bot.VerdictAccepted {
		t.Fatalf("a3 after a2 turned off: %s", v.Label())
	}
	if v := bots.Declare(a2, on907(bot.KindExternal), rules); v != bot.VerdictAddressLimit {
		t.Fatalf("a2 back on with the address full: %s", v.Label())
	}
	// A closed session frees a place.
	bots.Release(a1)
	if v := bots.Declare(a2, on907(bot.KindExternal), rules); v != bot.VerdictAccepted {
		t.Fatalf("a2 after a1 ended: %s", v.Label())
	}
	// The policy first: under "refused" a full address still answers 2, and
	// under "builtin" an external bot answers 3.
	if v := bots.Declare(sess907(6, "192.0.2.5"), on907(bot.KindExternal), BotRules{Policy: bot.PolicyRefused, MaxPerIP: 2}); v != bot.VerdictRefused {
		t.Fatalf("refused policy on a full address: %s", v.Label())
	}
	if v := bots.Declare(sess907(7, "192.0.2.5"), on907(bot.KindExternal), BotRules{Policy: bot.PolicyBuiltin, MaxPerIP: 2}); v != bot.VerdictBuiltinOnly {
		t.Fatalf("builtin policy on a full address: %s", v.Label())
	}
	if v := bots.Declare(sess907(8, "192.0.2.5"), on907(bot.KindBuiltin), BotRules{Policy: bot.PolicyBuiltin, MaxPerIP: 2}); v != bot.VerdictAddressLimit {
		t.Fatalf("builtin bot on a full address: %s", v.Label())
	}
	// 0 is off.
	if v := bots.Declare(sess907(9, "192.0.2.5"), on907(bot.KindExternal), BotRules{Policy: bot.PolicyAllowed}); v != bot.VerdictAccepted {
		t.Fatalf("no limit: %s", v.Label())
	}
	by := bots.ByKind()
	if by["external"]+by["beside-client"]+by["builtin"] != bots.Count() || len(by) != 3 {
		t.Fatalf("by kind %v, count %d", by, bots.Count())
	}
}

// A session whose state is on and is then refused (the policy changed, or
// it declares a kind the policy does not allow) is left not a bot.
func TestBot907RefusedClears(t *testing.T) {
	bots := NewBotSessions()
	s := sess907(1, "192.0.2.5")
	if v := bots.Declare(s, on907(bot.KindBuiltin), BotRules{Policy: bot.PolicyBuiltin}); !v.Accepted() {
		t.Fatal(v.Label())
	}
	if v := bots.Declare(s, on907(bot.KindExternal), BotRules{Policy: bot.PolicyBuiltin}); v != bot.VerdictBuiltinOnly {
		t.Fatal(v.Label())
	}
	if SessionBot(s) != bot.KindNone || bots.Count() != 0 {
		t.Fatalf("after the refusal: %s, %d on", SessionBot(s), bots.Count())
	}
}

// The rules are the registry's, read on every call: the control API's
// bot_policy and max_bots_per_ip change them live.
func TestBot907LiveRules(t *testing.T) {
	t.Cleanup(settings.Reset)
	if r := LiveBotRules(); r.Policy != bot.PolicyAllowed || r.MaxPerIP != 0 {
		t.Fatalf("defaults %+v", r)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.BotPolicy, s.MaxBotsPerIP = "builtin", 3 }); err != nil {
		t.Fatal(err)
	}
	if r := LiveBotRules(); r.Policy != bot.PolicyBuiltin || r.MaxPerIP != 3 {
		t.Fatalf("after the change %+v", r)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.BotPolicy = "sometimes" }); err == nil {
		t.Fatal("a bad policy was stored")
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.MaxBotsPerIP = -1 }); err == nil {
		t.Fatal("a negative limit was stored")
	}
}

// startBot907 serves the login and the bot hello on a real gateway, with
// the rules read from *rules on every hello.
func startBot907(t *testing.T, svc *LoginService, bots *BotSessions, rules *BotRules, logger *slog.Logger) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	srv := &gateway.Server{Addr: addr, Logger: logger,
		Handle: gateway.Chain(BotRefusedGuard(), DeviceHelloHandler(logger), BotHelloHandler(bots, func() BotRules { return *rules }, logger),
			LoginHandlerFor(svc), GatewayLoginHandler(svc)),
		OnDisconnect: func(sess *gateway.Session) {
			svc.SessionEnded(sess)
			bots.Release(sess)
		}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ListenAndServe(ctx)
	return addr
}

func (w *wire905) botHello(k bot.Kind, on bool) {
	w.write(OpBotHello, bot.EncodeHello(bot.Hello{Kind: k, On: on}))
}

// botAnswer reads one 0x000D.
func (w *wire905) botAnswer() bot.Answer {
	w.t.Helper()
	a, err := bot.DecodeAnswer(w.read(OpBotAnswer))
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

// cleanEnd reports the connection closed by the server in order: the next
// thing read is the end of the stream (io.EOF), not a reset and not another
// frame, within wait.
func (w *wire905) cleanEnd(wait time.Duration) bool {
	w.t.Helper()
	w.c.SetReadDeadline(time.Now().Add(wait))
	_, err := w.r.ReadByte()
	if !errors.Is(err, io.EOF) {
		w.t.Logf("the connection's end: %v", err)
	}
	return errors.Is(err, io.EOF)
}

// pipelined writes a hello and the frames behind it in one write, as a bot
// with no client does.
func (w *wire905) pipelined(ps ...*proto.Packet) {
	w.t.Helper()
	var buf bytes.Buffer
	for _, p := range ps {
		if err := proto.Write(&buf, p, nil, nil); err != nil {
			w.t.Fatal(err)
		}
	}
	if _, err := w.c.Write(buf.Bytes()); err != nil {
		w.t.Fatal(err)
	}
}

func hello907(k bot.Kind, on bool) *proto.Packet {
	return &proto.Packet{Opcode: OpBotHello, Data: bot.EncodeHello(bot.Hello{Kind: k, On: on})}
}

func wait907(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// hellos907 is opensro_bot_hellos_total{verdict} as the scrape reads it.
func hellos907(verdict string) float64 {
	mfs, _ := metrics.Registry.Gather()
	for _, mf := range mfs {
		if mf.GetName() != "opensro_bot_hellos_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			if m.GetLabel()[0].GetValue() == verdict {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

// Through the real gateway: a hello before the login answered and carried
// on the login line; refused before the login, the answer and then the
// connection's end; after the login, on and off and a refusal that keeps
// the session; every hello answered in order; unreadable hellos unanswered
// and changing nothing; an older client's login line; the counters.
func TestBot907GatewayWire(t *testing.T) {
	f := newLogin788(t, LoginRules{})
	for _, n := range []string{"carol", "dave"} {
		if _, err := f.store.Add(n, "pw"); err != nil {
			t.Fatal(err)
		}
	}
	var logs lockedBuffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.svc.Logger = logger
	bots := NewBotSessions()
	rules := &BotRules{Policy: bot.PolicyAllowed}
	addr := startBot907(t, f.svc, bots, rules, logger)
	before := map[string]float64{}
	for _, v := range []string{"accepted", "refused", "builtin_only", "address_limit", "unreadable"} {
		before[v] = hellos907(v)
	}

	// Allowed: an external bot's hello before its login, as a bot with no
	// client sends it (after the device hello, before the login).
	c1 := dial905(t, addr)
	c1.hello(dev905A)
	c1.botHello(bot.KindExternal, true)
	if a := c1.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictAccepted, Policy: bot.PolicyAllowed}) {
		t.Fatalf("alice's hello: %+v", a)
	}
	if got := c1.login("alice", "pw"); got != ok905 {
		t.Fatalf("alice: %s", got)
	}
	if bots.Count() != 1 || bots.ByKind()["external"] != 1 {
		t.Fatalf("after alice: %v", bots.ByKind())
	}

	// An older client: no hello, not a bot.
	c2 := dial905(t, addr)
	if got := c2.login("bob", "pw"); got != ok905 {
		t.Fatalf("bob: %s", got)
	}

	// After the login: the client turns its built-in bot on, then off, then
	// on again; three answers, in order.
	c2.botHello(bot.KindBuiltin, true)
	c2.botHello(bot.KindBuiltin, false)
	c2.botHello(bot.KindBuiltin, true)
	for i := 0; i < 3; i++ {
		if a := c2.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictAccepted, Policy: bot.PolicyAllowed}) {
			t.Fatalf("bob's hello %d: %+v", i, a)
		}
	}
	bobSess, _ := f.svc.Online.Session(2)
	if SessionBot(bobSess) != bot.KindBuiltin || bots.Count() != 2 {
		t.Fatalf("bob %s, %d on", SessionBot(bobSess), bots.Count())
	}

	// The policy becomes "builtin" while the server runs: bob's built-in bot
	// stays (sessions already accepted stay); an external bot is refused
	// before its login -- the answer, then the connection's end, and no
	// login on it (the login it sent behind the hello is never answered).
	rules.Policy = bot.PolicyBuiltin
	c3 := dial905(t, addr)
	c3.pipelined(hello907(bot.KindExternal, true),
		&proto.Packet{Opcode: OpGatewayLogin, Data: (&GatewayLoginRequest{ContentID: 22, Username: "carol", Password: "pw"}).Encode()})
	if a := c3.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictBuiltinOnly, Policy: bot.PolicyBuiltin}) {
		t.Fatalf("carol's hello under builtin: %+v", a)
	}
	if !c3.cleanEnd(time.Second) {
		t.Fatal("refused before the login with the login behind it: not a clean end of stream")
	}
	if strings.Contains(logs.String(), "account=carol") {
		t.Fatalf("the login behind a refused hello was processed:\n%s", logs.String())
	}
	if _, in := f.svc.Online.Session(4); in {
		t.Fatal("carol logged in behind a refused hello")
	}
	// The built-in bot before the login is accepted under "builtin".
	c4 := dial905(t, addr)
	c4.botHello(bot.KindBuiltin, true)
	if a := c4.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictAccepted, Policy: bot.PolicyBuiltin}) {
		t.Fatalf("carol's built-in bot: %+v", a)
	}
	if res := c4.legacyLogin("carol", "pw"); !res.OK {
		t.Fatalf("carol: %q", res.Reason)
	}

	// Refused after the login: the session stays logged in and is not a
	// bot. alice (external, accepted under "allowed") declares again under
	// "refused".
	rules.Policy = bot.PolicyRefused
	c1.botHello(bot.KindExternal, true)
	if a := c1.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictRefused, Policy: bot.PolicyRefused}) {
		t.Fatalf("alice under refused: %+v", a)
	}
	aliceSess, _ := f.svc.Online.Session(1)
	if SessionBot(aliceSess) != bot.KindNone {
		t.Fatalf("alice is still a bot: %s", SessionBot(aliceSess))
	}
	if got := c1.login("alice", "pw"); got != "0203" { // still logged in: [2,3], and the connection answers
		t.Fatalf("alice after the refusal: %s (want 0203: logged in as before)", got)
	}
	// State 0 is accepted under any policy.
	c2.botHello(bot.KindBuiltin, false)
	if a := c2.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictAccepted, Policy: bot.PolicyRefused}) {
		t.Fatalf("bob off under refused: %+v", a)
	}
	// Under "refused" before the login: verdict 2 and closed.
	// Under "refused" before the login: verdict 2; a silent connection is
	// closed after the grace, not before.
	c5 := dial905(t, addr)
	c5.botHello(bot.KindBuiltin, true)
	if a := c5.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictRefused, Policy: bot.PolicyRefused}) {
		t.Fatalf("dave under refused: %+v", a)
	}
	refusedAt := time.Now()
	if !c5.cleanEnd(BotRefusedGrace + 2*time.Second) {
		t.Fatal("refused before the login and silent: not closed after the grace")
	}
	if waited := time.Since(refusedAt); waited < BotRefusedGrace-200*time.Millisecond {
		t.Fatalf("a silent refused connection was closed after %v, before the grace of %v", waited, BotRefusedGrace)
	}

	// Unreadable hellos get no answer and change nothing: another version,
	// a wrong length, a kind and a state outside the lists. The login
	// behind them is the next thing answered, as an older client's.
	rules.Policy = bot.PolicyAllowed
	c6 := dial905(t, addr)
	for _, raw := range [][]byte{{2, 1, 1}, {1, 1}, {1, 1, 1, 0}, {1, 0, 1}, {1, 4, 1}, {1, 1, 2}, {}} {
		c6.write(OpBotHello, raw)
	}
	if got := c6.login("dave", "pw"); got != ok905 { // read() fails the test if a 0x000D came first
		t.Fatalf("dave behind unreadable hellos: %s", got)
	}
	daveSess, _ := f.svc.Online.Session(5)
	if SessionBot(daveSess) != bot.KindNone {
		t.Fatalf("an unreadable hello made dave a bot: %s", SessionBot(daveSess))
	}

	// The per-address limit through the wire: carol's bot is the only one
	// on now (alice was refused, bob turned his off); with a limit of 1
	// dave's hello from the same address is verdict 4 and he stays logged
	// in; carol's end frees the place.
	if bots.Count() != 1 {
		t.Fatalf("%d on, want carol alone: %v", bots.Count(), bots.ByKind())
	}
	rules.MaxPerIP = 1
	c6.botHello(bot.KindExternal, true)
	if a := c6.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictAddressLimit, Policy: bot.PolicyAllowed}) {
		t.Fatalf("dave over the address limit: %+v", a)
	}
	c4.c.Close()
	wait907(t, "carol's session to end", func() bool { return bots.Count() == 0 })
	c6.botHello(bot.KindExternal, true)
	if a := c6.botAnswer(); a != (bot.Answer{Verdict: bot.VerdictAccepted, Policy: bot.PolicyAllowed}) {
		t.Fatalf("dave after carol left: %+v", a)
	}

	// The log: every login line carries the bot after the device; a hello
	// after the login and a refusal before it have their own INFO lines; an
	// unknown version is at DEBUG and the other unreadable ones at WARN.
	out := logs.String()
	for _, want := range []string{
		"msg=login account=alice ip=127.0.0.1 result=ok device=" + dev905A.Tag() + " bot=external",
		"msg=login account=bob ip=127.0.0.1 result=ok device=- bot=-",
		"msg=login account=carol ip=127.0.0.1 result=ok device=- bot=builtin",
		"msg=login account=dave ip=127.0.0.1 result=ok device=- bot=-",
		`level=INFO msg="bot hello" account=bob ip=127.0.0.1 kind=builtin state=1 verdict=accepted`,
		`level=INFO msg="bot hello" account=bob ip=127.0.0.1 kind=builtin state=0 verdict=accepted`,
		`level=INFO msg="bot hello" account=alice ip=127.0.0.1 kind=external state=1 verdict=refused`,
		`level=INFO msg="bot hello" account=dave ip=127.0.0.1 kind=external state=1 verdict=address_limit`,
		`level=INFO msg="bot hello refused before login" ip=127.0.0.1 kind=external state=1 verdict=builtin_only`,
		`level=INFO msg="bot hello refused before login" ip=127.0.0.1 kind=builtin state=1 verdict=refused`,
		`level=DEBUG msg="bot hello ignored"`,
		`level=WARN msg="bot hello ignored"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the log:\n%s", want, out)
		}
	}
	if n := strings.Count(out, `level=WARN msg="bot hello ignored"`); n != 6 {
		t.Errorf("%d WARN lines for the unreadable hellos, want 6", n)
	}
	if n := strings.Count(out, `level=DEBUG msg="bot hello ignored"`); n != 1 {
		t.Errorf("%d DEBUG lines for the unknown version, want 1", n)
	}

	// The counter, by verdict.
	for v, want := range map[string]float64{"accepted": 7, "refused": 2, "builtin_only": 1, "address_limit": 1, "unreadable": 7} {
		if got := hellos907(v) - before[v]; got != want {
			t.Errorf("opensro_bot_hellos_total{verdict=%q} moved by %v, want %v", v, got, want)
		}
	}
}

// A connection refused before its login: whatever it sends next is read and
// dropped and the connection closed in order -- a state-0 hello or another
// hello gets no second answer, a registration and a login behind the hello
// are not acted on -- and the session's end stops its grace timer. One
// frame behind the hello is what the server reads before it closes.
func TestBot907RefusedBeforeLoginCloses(t *testing.T) {
	f := newLogin788(t, LoginRules{})
	var logs lockedBuffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.svc.Logger = logger
	bots := NewBotSessions()
	rules := &BotRules{Policy: bot.PolicyRefused}
	addr := startBot907(t, f.svc, bots, rules, logger)
	refused := bot.Answer{Verdict: bot.VerdictRefused, Policy: bot.PolicyRefused}
	login := func(user string) *proto.Packet {
		return &proto.Packet{Opcode: OpLogin, Data: (&LoginRequest{Username: user, Password: "pw"}).Encode()}
	}
	for name, behind := range map[string][]*proto.Packet{
		"the login in the same write": {login("alice")},
		"a registration":              {{Opcode: OpRegister, Data: (&RegisterRequest{Username: "zed", Password: "pw"}).Encode()}},
		"the gateway login":           {{Opcode: OpGatewayLogin, Data: (&GatewayLoginRequest{ContentID: 22, Username: "alice", Password: "pw"}).Encode()}},
		"state 0":                     {hello907(bot.KindExternal, false)},
		"another hello":               {hello907(bot.KindBuiltin, true)},
		"an unreadable hello":         {{Opcode: OpBotHello, Data: []byte{9}}},
	} {
		c := dial905(t, addr)
		c.pipelined(append([]*proto.Packet{hello907(bot.KindExternal, true)}, behind...)...)
		if a := c.botAnswer(); a != refused {
			t.Fatalf("%s: answer %+v", name, a)
		}
		// The next thing is the end of the stream: no second answer, no
		// login result, no reset.
		if !c.cleanEnd(time.Second) {
			t.Fatalf("%s: not a clean end of stream right after the one answer", name)
		}
	}
	// Sent apart, as a client that waits for the answer would: the same.
	c := dial905(t, addr)
	c.botHello(bot.KindExternal, true)
	if a := c.botAnswer(); a != refused {
		t.Fatalf("answer %+v", a)
	}
	c.botHello(bot.KindExternal, false)
	if !c.cleanEnd(time.Second) {
		t.Fatal("state 0 after a refusal before the login: not closed, or answered")
	}
	wait907(t, "the refused sessions to end", func() bool {
		bots.mu.Lock()
		defer bots.mu.Unlock()
		return len(bots.closing) == 0
	})
	if f.svc.Online.Count() != 0 || bots.Count() != 0 {
		t.Fatalf("%d account(s) online, %d bot(s) on behind refused hellos", f.svc.Online.Count(), bots.Count())
	}
	if out := logs.String(); strings.Contains(out, "msg=login") || strings.Contains(out, "device hello") {
		t.Fatalf("a frame behind a refused hello was acted on:\n%s", out)
	}
	if n := strings.Count(logs.String(), `msg="bot hello refused before login"`); n != 7 {
		t.Fatalf("%d refusal lines, want 7 (one a connection: no second answer)", n)
	}
}

// Before round 907 (a chain without the handler) a hello is dropped like
// any opcode nobody handles: no answer, and the login behind it is answered
// as before. A current bot reads that as "no answer by the login's answer".
func TestBot907OlderServer(t *testing.T) {
	f := newLogin788(t, LoginRules{})
	addr := startDevice905(t, f.svc, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c := dial905(t, addr)
	c.botHello(bot.KindExternal, true)
	if got := c.login("alice", "pw"); got != ok905 {
		t.Fatalf("the login behind a hello nobody handles: %s", got)
	}
}

// opensro_bots_online: the scrape's gauge of sessions with the state on, by
// kind, every kind present.
func TestBot907Gauge(t *testing.T) {
	bots := NewBotSessions()
	rules := BotRules{Policy: bot.PolicyAllowed}
	bots.Declare(sess907(1, "192.0.2.5"), on907(bot.KindExternal), rules)
	bots.Declare(sess907(2, "192.0.2.5"), on907(bot.KindExternal), rules)
	bots.Declare(sess907(3, "192.0.2.6"), on907(bot.KindBuiltin), rules)
	snap := MetricsSource(nil, nil, nil, nil, nil, bots)()
	if snap.Bots["external"] != 2 || snap.Bots["builtin"] != 1 || snap.Bots["beside-client"] != 0 || len(snap.Bots) != 3 {
		t.Fatalf("snapshot %v", snap.Bots)
	}
	metrics.SetWorldSource(MetricsSource(nil, nil, nil, nil, nil, bots))
	t.Cleanup(func() { metrics.SetWorldSource(nil) })
	mfs, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, mf := range mfs {
		if mf.GetName() != "opensro_bots_online" {
			continue
		}
		for _, m := range mf.GetMetric() {
			got[m.GetLabel()[0].GetValue()] = m.GetGauge().GetValue()
		}
	}
	if len(got) != 3 || got["external"] != 2 || got["builtin"] != 1 || got["beside-client"] != 0 {
		t.Fatalf("opensro_bots_online %v", got)
	}
	if without := MetricsSource(nil, nil, nil, nil, nil, nil)(); without.Bots != nil {
		t.Fatalf("no table: %v", without.Bots)
	}
}

// /bots and the control API's player list: the characters in the world
// whose bot state is on, with the kind; a character whose client declared
// none, or turned it off, is not a bot.
func TestBot907ConsoleAndControl(t *testing.T) {
	hub := world.NewHub()
	bots := NewBotSessions()
	rules := BotRules{Policy: bot.PolicyAllowed}
	sa, sb, sc := sess907(1, "192.0.2.5"), sess907(2, "192.0.2.5"), sess907(3, "192.0.2.6")
	hub.Enter(sa, 71, "Aria", 1, "jangan", world.Position{})
	hub.Enter(sb, 72, "bram", 1, "jangan", world.Position{})
	hub.Enter(sc, 73, "Cato", 1, "jangan", world.Position{})
	g := GMSessions{Hub: hub}
	d := &gm.Deps{Bots: g}
	run := func(line string) gm.Result {
		t.Helper()
		return d.Run(context.Background(), gm.Actor{Account: "gm", Name: "GM"}, line)
	}
	if res := run("/bots"); res.Refused || res.Text != "no declared bot is in the world" {
		t.Fatalf("/bots with none: %+v", res)
	}
	bots.Declare(sc, on907(bot.KindBuiltin), rules)
	bots.Declare(sb, on907(bot.KindExternal), rules)
	bots.Declare(sa, on907(bot.KindBesideClient), rules)
	bots.Declare(sa, bot.Hello{Kind: bot.KindBesideClient}, rules) // Aria turned hers off
	if res := run("/bots"); res.Refused || res.Text != "2 declared bot(s) in the world: bram (external), Cato (builtin)" {
		t.Fatalf("/bots: %+v", res)
	}
	if res := run("/bots now"); !res.Refused || !strings.Contains(res.Text, "usage: /bots") {
		t.Fatalf("/bots with an argument: %+v", res)
	}
	if res := (&gm.Deps{}).Run(context.Background(), gm.Actor{Account: "gm", Name: "GM"}, "/bots"); !res.Refused {
		t.Fatalf("/bots without the control: %+v", res)
	}
	if !strings.Contains(gm.Help, "/bots") {
		t.Fatal("/bots is not in the GM help")
	}

	ps := ControlPlayers(hub, nil)
	if len(ps) != 3 || ps[0].Name != "Aria" || ps[0].Bot != "" || ps[1].Bot != "external" || ps[2].Bot != "builtin" {
		t.Fatalf("players %+v", ps)
	}
	if ps[1].IP != "192.0.2.5" || ps[2].IP != "192.0.2.6" {
		t.Fatalf("addresses %q %q", ps[1].IP, ps[2].IP)
	}
}
