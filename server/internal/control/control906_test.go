package control

// Round 906: the control API over httptest with the GM console's real rules
// and memory stores (the session layer is a fake here; the real server is
// cmd/server's control906_test.go): the token, the address rule, the request
// limits, every endpoint's answers and refusals, the audit lines, the
// metrics and the state file.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/announce"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// Synthetic secrets and ids.
const (
	secret906  = "s3cret-for-tests-only-0123456789"
	secret906b = "another-secret-for-tests-9876543"
)

var dev906 = device.FromToken("cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc")

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// fakeSessions is the session layer: who is online, and the kicks.
type fakeSessions struct {
	mu     sync.Mutex
	chars  map[string]int64 // in-world character -> account
	devs   map[int64]device.ID
	kicked []int64
}

func (f *fakeSessions) KickCharacter(name string, _ events.Cause) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for n, acc := range f.chars {
		if strings.EqualFold(n, name) {
			delete(f.chars, n)
			f.kicked = append(f.kicked, acc)
			return n, true
		}
	}
	return "", false
}

func (f *fakeSessions) KickAccount(id int64, _ events.Cause) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for n, acc := range f.chars {
		if acc == id {
			delete(f.chars, n)
			f.kicked = append(f.kicked, acc)
			return true
		}
	}
	return false
}

func (f *fakeSessions) CharacterDevice(name string) (string, int64, device.ID, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for n, acc := range f.chars {
		if strings.EqualFold(n, name) {
			return n, acc, f.devs[acc], true
		}
	}
	return "", 0, device.ID{}, false
}

func (f *fakeSessions) DeviceAccounts(dev device.ID) []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []int64
	for _, acc := range f.chars {
		if f.devs[acc] == dev {
			out = append(out, acc)
		}
	}
	return out
}

type fixture struct {
	t        *testing.T
	srv      *httptest.Server
	log      *lockedBuf
	sessions *fakeSessions
	notices  []string
	sched    *announce.Schedule
	state    *State
	gm       *gm.Deps
}

// newFixture serves the API with alice (character Aria, device dev906),
// bob (Bram) and gm (Gale, a GM account); tokens "panel" and "default".
func newFixture(t *testing.T, statePath string) *fixture {
	t.Helper()
	settings.Reset()
	return newFixtureKeep(t, statePath)
}

// newFixtureKeep is newFixture over the registry as it stands (the flags'
// values).
func newFixtureKeep(t *testing.T, statePath string) *fixture {
	t.Helper()
	t.Cleanup(settings.Reset)
	ctx := context.Background()
	accounts := account.NewMemStore()
	chars := character.NewMemStore()
	for _, p := range [][2]string{{"alice", "Aria"}, {"bob", "Bram"}, {"gm", "Gale"}} {
		acc, err := accounts.Add(p[0], "pw")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := chars.Create(ctx, acc.ID, p[1]); err != nil {
			t.Fatal(err)
		}
	}
	f := &fixture{t: t, log: &lockedBuf{}, sessions: &fakeSessions{
		chars: map[string]int64{"Aria": 1, "Bram": 2, "Gale": 3},
		devs:  map[int64]device.ID{1: dev906},
	}}
	f.gm = &gm.Deps{Chars: chars, Punishments: accounts, AccountLookup: accounts, Sessions: f.sessions,
		Devices: f.sessions, DeviceBans: device.NewMemStore(), IsGMAccount: func(u string) bool { return u == "gm" }}
	st, err := OpenState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	f.state = st
	f.sched = announce.New(func(text string) int { return 2 }, nil)
	if err := st.AttachSchedule(f.sched); err != nil {
		t.Fatal(err)
	}
	tokens, err := ParseTokens([]byte("# the panel\npanel:" + secret906 + "\n" + secret906b + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(f.log, nil))
	srv, err := New(Config{Tokens: tokens, Logger: logger}, Deps{
		GM: f.gm, Version: "v0.0.0-test", Started: time.Now().Add(-90 * time.Second),
		Counts: func() (int, int) { return len(f.sessions.chars), len(f.sessions.chars) },
		Players: func() []Player {
			return []Player{{Name: "Aria", Account: "alice", AccountID: 1, Level: 7, Zone: "jangan", Device: dev906.Tag()}}
		},
		Broadcast:     func(text string) int { f.notices = append(f.notices, text); return 3 },
		OnlineDevices: func(prefix string) []device.ID { return []device.ID{dev906} },
		DeviceOwner:   func(device.ID) (string, int64, bool) { return "Aria", 1, true },
		Schedule:      f.sched,
		Events:        events.Default,
	}, st)
	if err != nil {
		t.Fatal(err)
	}
	f.srv = httptest.NewServer(srv.Handler())
	t.Cleanup(f.srv.Close)
	return f
}

// do sends one request with the panel's token ("" none) and decodes the
// answer.
func (f *fixture) doAs(token, method, path, body string) (int, map[string]any, http.Header) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.srv.URL+path, strings.NewReader(body))
	if err != nil {
		f.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		f.t.Fatalf("%s %s: not JSON: %q", method, path, b)
	}
	return resp.StatusCode, m, resp.Header
}

func (f *fixture) do(method, path, body string) (int, map[string]any) {
	f.t.Helper()
	code, m, _ := f.doAs(secret906, method, path, body)
	return code, m
}

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func errMessage(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	c, _ := e["message"].(string)
	return c
}

// No token, a wrong one, another scheme: 401 with the challenge, and the
// path is not even routed (an unknown path is 401 too, not 404). The right
// token: 200. Neither secret ever reaches the log.
func TestControl906Auth(t *testing.T) {
	f := newFixture(t, "")
	for _, c := range []struct{ name, header string }{
		{"none", ""}, {"wrong", "Bearer nope-nope-nope-nope-nope"}, {"basic", "Basic " + secret906},
		{"prefix", "Bearer " + secret906[:20]},
	} {
		req, _ := http.NewRequest("GET", f.srv.URL+"/v1/status", nil)
		if c.header != "" {
			req.Header.Set("Authorization", c.header)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 || !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%s: %d %q", c.name, resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
		}
	}
	if code, m, _ := f.doAs("", "GET", "/v1/no-such", ""); code != 401 || errCode(m) != "unauthorized" {
		t.Fatalf("unknown path without a token: %d %v", code, m)
	}
	code, m := f.do("GET", "/v1/status", "")
	if code != 200 || m["version"] != "v0.0.0-test" || m["players_online"] != 3.0 || m["capacity"] != 10000.0 ||
		m["inspection"] != false || m["uptime_seconds"].(float64) < 89 {
		t.Fatalf("status %d %v", code, m)
	}
	if code, _, _ := f.doAs(secret906b, "GET", "/v1/status", ""); code != 200 {
		t.Fatalf("the default token: %d", code)
	}
	if code, m := f.do("GET", "/v1/no-such", ""); code != 404 || errCode(m) != "not_found" {
		t.Fatalf("unknown path: %d %v", code, m)
	}
	f.do("POST", "/v1/notice", `{"text":"hi"}`)
	log := f.log.String()
	if strings.Contains(log, secret906) || strings.Contains(log, secret906b) || strings.Contains(log, secret906[:20]) {
		t.Fatal("a secret reached the log")
	}
	if !strings.Contains(log, "control API: refused, no valid token") {
		t.Fatalf("no refusal line:\n%s", log)
	}
}

// The address rule and the token file's.
func TestControl906AddrAndTokens(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:9470": true, "127.0.0.2:1": true, "[::1]:9470": true, "localhost:9470": true,
		"0.0.0.0:9470": false, ":9470": false, "192.0.2.5:9470": false, "[::]:9470": false,
		"example.org:9470": false, "127.0.0.1": false, "127.0.0.1:": false,
	} {
		if err := CheckAddr(addr, false); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
	if err := CheckAddr("0.0.0.0:9470", true); err != nil {
		t.Errorf("allowed remote: %v", err)
	}
	if err := CheckAddr("0.0.0.0:9470", false); err == nil || !strings.Contains(err.Error(), "-control-allow-remote") {
		t.Errorf("the refusal does not say how: %v", err)
	}
	for text, ok := range map[string]bool{
		"panel:" + secret906: true,
		secret906:            true,
		"\n# c\n\n":          false,
		"panel:short":        false,
		"panel:" + secret906 + "\npanel:" + secret906b: false,
		"bad name:" + secret906:                        false,
		"panel:with space in the secret!!":             false,
	} {
		toks, err := ParseTokens([]byte(text))
		if (err == nil) != ok {
			t.Errorf("%q: %v", text, err)
		}
		if err != nil && (strings.Contains(err.Error(), secret906) || strings.Contains(err.Error(), "short")) {
			t.Errorf("an error shows a secret: %v", err)
		}
		if ok && toks[0].Name == "" {
			t.Errorf("%q: no name", text)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens")
	if err := os.WriteFile(path, []byte(secret906+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if toks, open, err := LoadTokens(path); err != nil || !open || toks[0].Name != DefaultTokenName {
		t.Fatalf("0644: %v %v %v", toks, open, err)
	}
	os.Chmod(path, 0o600)
	if _, open, err := LoadTokens(path); err != nil || open {
		t.Fatalf("0600: %v %v", open, err)
	}
	if _, _, err := LoadTokens(""); err == nil {
		t.Fatal("no file accepted")
	}
	if _, _, err := LoadTokens(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing file accepted")
	}
}

// JSON errors, the method list, the size limit, a strict body.
func TestControl906Requests(t *testing.T) {
	f := newFixture(t, "")
	code, m, h := f.doAs(secret906, "DELETE", "/v1/status", "")
	if code != 405 || errCode(m) != "method_not_allowed" || h.Get("Allow") != "GET" {
		t.Fatalf("405: %d %v %q", code, m, h.Get("Allow"))
	}
	big := `{"text":"` + strings.Repeat("x", MaxBody) + `"}`
	if code, m := f.do("POST", "/v1/notice", big); code != 413 || errCode(m) != "too_large" {
		t.Fatalf("413: %d %v", code, m)
	}
	for _, body := range []string{"", "[]", `{"text":"a","extra":1}`, `{"text":"a"} {"text":"b"}`, `{"text":`} {
		if code, m := f.do("POST", "/v1/notice", body); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("%q: %d %v", body, code, m)
		}
	}
	if len(f.notices) != 0 {
		t.Fatal("a bad request sent a notice")
	}
}

// Notices: the console's rule (trimmed, some text, at most 512 bytes) and
// the broadcast; kick through the console's.
func TestControl906NoticeAndKick(t *testing.T) {
	f := newFixture(t, "")
	code, m := f.do("POST", "/v1/notice", `{"text":"  Server restart in 5 minutes.  "}`)
	if code != 200 || m["reached"] != 3.0 || len(f.notices) != 1 || f.notices[0] != "Server restart in 5 minutes." {
		t.Fatalf("notice %d %v %q", code, m, f.notices)
	}
	for _, text := range []string{"   ", strings.Repeat("y", settings.MaxNoticeBytes+1)} {
		if code, m := f.do("POST", "/v1/notice", `{"text":"`+text+`"}`); code != 400 {
			t.Errorf("%d bytes: %d %v", len(text), code, m)
		}
	}
	if code, m := f.do("POST", "/v1/kick", `{"character":"bram"}`); code != 200 || m["message"] != "kicked Bram" {
		t.Fatalf("kick %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/kick", `{"character":"Bram"}`); code != 409 || errMessage(m) != "no character named Bram is in the world" {
		t.Fatalf("kick again %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/kick", `{"account":"alice"}`); code != 200 || !strings.Contains(m["message"].(string), "account alice") {
		t.Fatalf("kick account %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/kick", `{"account":"nobody"}`); code != 409 || errMessage(m) != "no account named nobody" {
		t.Fatalf("kick nobody %d %v", code, m)
	}
	for _, body := range []string{`{}`, `{"character":"Aria","account":"alice"}`, `{"device":"aaaaaaaaaaaa"}`, `{"character":"@alice"}`} {
		if code, _ := f.do("POST", "/v1/kick", body); code != 400 {
			t.Errorf("%s: %d", body, code)
		}
	}
	f.sessions.mu.Lock()
	kicked := len(f.sessions.kicked)
	f.sessions.mu.Unlock()
	if kicked != 2 {
		t.Fatalf("%d kicks", kicked)
	}
}

// Mute and ban go through the console's rules and stores, with its refusal
// words; the records name the token; GET /v1/bans lists them.
func TestControl906MuteAndBans(t *testing.T) {
	f := newFixture(t, "")
	code, m := f.do("POST", "/v1/mute", `{"character":"Aria","minutes":30,"reason":"spam"}`)
	p, _ := m["punishment"].(map[string]any)
	if code != 200 || p["type"] != "chat" || p["account"] != "alice" || p["executor"] != "control:panel" || p["reason"] != "spam" || p["end"] == nil {
		t.Fatalf("mute %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/mute", `{"account":"alice","forever":true}`); code != 409 ||
		!strings.Contains(errMessage(m), "is already chat-banned") {
		t.Fatalf("mute twice %d %v", code, m)
	}
	ps, _ := f.gm.Punishments.ActivePunishments(context.Background(), 1, time.Now())
	if len(ps) != 1 || ps[0].Description != "control API: mute by token panel" {
		t.Fatalf("the record %+v", ps)
	}
	if code, m := f.do("DELETE", "/v1/mute", `{"character":"Aria"}`); code != 200 || !strings.Contains(m["message"].(string), "no longer chat-banned") {
		t.Fatalf("unmute %d %v", code, m)
	}
	if code, _ := f.do("POST", "/v1/unmute", `{"character":"Aria"}`); code != 409 {
		t.Fatalf("unmute twice %d", code)
	}
	for _, body := range []string{`{"character":"Aria"}`, `{"character":"Aria","minutes":5,"forever":true}`,
		`{"character":"Aria","minutes":-1}`, `{"character":"Aria","minutes":99999999}`, `{"device":"` + dev906.Tag() + `","minutes":5}`} {
		if code, m := f.do("POST", "/v1/mute", body); code != 400 {
			t.Errorf("mute %s: %d %v", body, code, m)
		}
	}

	// An account ban: the login block, the connection ended.
	code, m = f.do("POST", "/v1/ban", `{"account":"bob","forever":true,"reason":"botting"}`)
	p, _ = m["punishment"].(map[string]any)
	if code != 200 || p["type"] != "login" || p["end"] != nil || !strings.Contains(m["message"].(string), "disconnected") {
		t.Fatalf("ban %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/ban", `{"character":"Bram","minutes":10}`); code != 409 || !strings.Contains(errMessage(m), "is already blocked") {
		t.Fatalf("ban twice %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/ban", `{"character":"Gale","minutes":10}`); code != 409 || !strings.Contains(errMessage(m), "is a GM account") {
		t.Fatalf("ban a GM %d %v", code, m)
	}
	// A device ban by its tag.
	code, m = f.do("POST", "/v1/ban", `{"device":"`+dev906.Tag()+`","minutes":60}`)
	db, _ := m["device_ban"].(map[string]any)
	if code != 200 || db["device"] != dev906.Tag() || db["character"] != "Aria" || db["executor"] != "control:panel" ||
		db["reason"] != "This PC is blocked by a game master." {
		t.Fatalf("device ban %d %v", code, m)
	}
	if code, m := f.do("POST", "/v1/ban", `{"device":"`+dev906.Hex()+`","minutes":60}`); code != 409 || !strings.Contains(errMessage(m), "already banned") {
		t.Fatalf("device ban twice %d %v", code, m)
	}
	if code, _ := f.do("POST", "/v1/ban", `{"device":"xyz","minutes":60}`); code != 400 {
		t.Fatalf("a bad tag %d", code)
	}
	code, m = f.do("GET", "/v1/bans", "")
	accs, _ := m["accounts"].([]any)
	devs, _ := m["devices"].([]any)
	if code != 200 || len(accs) != 1 || len(devs) != 1 || accs[0].(map[string]any)["account"] != "bob" {
		t.Fatalf("bans %d %v", code, m)
	}
	if code, _ := f.do("DELETE", "/v1/ban", `{"device":"`+dev906.Tag()[:8]+`"}`); code != 200 {
		t.Fatalf("device unban %d", code)
	}
	if code, m := f.do("POST", "/v1/unban", `{"account":"bob"}`); code != 200 || !strings.Contains(m["message"].(string), "unblocked") {
		t.Fatalf("unban %d %v", code, m)
	}
	if code, m := f.do("GET", "/v1/bans", ""); code != 200 || len(m["accounts"].([]any)) != 0 || len(m["devices"].([]any)) != 0 {
		t.Fatalf("bans after %d %v", code, m)
	}
	// One audit line per mutating call, named by the token; none for a read.
	log := f.log.String()
	for _, want := range []string{`who=panel what=mute target="character Aria"`, `what=unmute`, `what=ban target="account bob"`,
		`what=ban target="device ` + dev906.Tag() + `"`, `result=refused reason="account bob (character Bram) is already blocked`} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in\n%s", want, log)
		}
	}
	if strings.Contains(log, "what=bans") {
		t.Error("a read was audited")
	}
	if n := countMetric(t, "mute", "ok"); n < 1 {
		t.Errorf("opensro_control_requests_total{mute,ok} %v", n)
	}
	if n := countMetric(t, "mute", "refused"); n < 1 {
		t.Errorf("opensro_control_requests_total{mute,refused} %v", n)
	}
}

func countMetric(t *testing.T, endpoint, result string) float64 {
	t.Helper()
	mfs, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "opensro_control_requests_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["endpoint"] == endpoint && labels["result"] == result {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

// Settings: every field listed; a PATCH changes the registry live, a
// refused one changes nothing (400 with the registry's reason), null puts
// the boot value back.
func TestControl906Settings(t *testing.T) {
	settings.Reset()
	if _, err := settings.Update(func(s *settings.Settings) { s.ExchangeMinLevel = 3 }); err != nil {
		t.Fatal(err)
	}
	f := newFixtureKeep(t, "")
	code, m := f.do("GET", "/v1/settings", "")
	all, _ := m["settings"].(map[string]any)
	if code != 200 || len(all) != len(settings.FieldNames()) || all["exchange_min_level"] != 3.0 || m["persistent"] != false {
		t.Fatalf("get %d %v", code, m)
	}
	code, m = f.do("PATCH", "/v1/settings", `{"exp_rate":2,"exchange_min_level":20,"welcome_text":"Hi {name}"}`)
	if code != 200 || settings.Get().Rates.Exp != 2 || settings.Get().ExchangeMinLevel != 20 || settings.Get().WelcomeText != "Hi {name}" {
		t.Fatalf("patch %d %v %+v", code, m, settings.Get())
	}
	if ov := m["overrides"].([]any); len(ov) != 3 {
		t.Fatalf("overrides %v", ov)
	}
	before := settings.Get()
	for body, want := range map[string]string{
		`{"max_players":0}`:               "max players 0: want 1..65535",
		`{"exp_rate":2.5,"max_plus":300}`: "max plus 300",
		`{"no_such":1}`:                   "unknown setting",
		`{"inspection":"yes"}`:            "inspection",
		`{}`:                              "at least one",
	} {
		code, m := f.do("PATCH", "/v1/settings", body)
		if code != 400 || !strings.Contains(errMessage(m), want) {
			t.Errorf("%s: %d %v", body, code, m)
		}
		if settings.Get() != before {
			t.Fatalf("%s changed the registry", body)
		}
	}
	code, m = f.do("PATCH", "/v1/settings", `{"exchange_min_level":null}`)
	if code != 200 || settings.Get().ExchangeMinLevel != 3 || settings.Get().Rates.Exp != 2 {
		t.Fatalf("null %d %v %+v", code, m, settings.Get())
	}
	log := f.log.String()
	if !strings.Contains(log, `what=settings before="{\"exchange_min_level\":3,\"exp_rate\":1,\"welcome_text\":\"\"}"`) ||
		!strings.Contains(log, `after="{\"exchange_min_level\":20,\"exp_rate\":2,\"welcome_text\":\"Hi {name}\"}"`) {
		t.Fatalf("audit:\n%s", log)
	}
}

// The state file: written atomically at 0600 on every change, the overrides
// and the schedule; at boot its overrides go over the flags' values and its
// schedule comes back with its ids. A bad file stops the boot.
func TestControl906StateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control-state.json")
	f := newFixture(t, path)
	if code, m := f.do("PATCH", "/v1/settings", `{"global_chat_min_level":30,"max_users_per_ip":2}`); code != 200 || m["persistent"] != true {
		t.Fatalf("patch %d %v", code, m)
	}
	start := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	code, m := f.do("POST", "/v1/notices/schedule", `{"text":"Vote!","every_minutes":30,"start":"`+start.Format(time.RFC3339)+`"}`)
	if code != 201 || m["entry"].(map[string]any)["id"] != 1.0 {
		t.Fatalf("schedule add %d %v", code, m)
	}
	if code, _ := f.do("POST", "/v1/notices/schedule", `{"text":"Two","every_minutes":5}`); code != 201 {
		t.Fatal(code)
	}
	if code, m := f.do("DELETE", "/v1/notices/schedule/1", ""); code != 200 || m["removed"].(map[string]any)["text"] != "Vote!" {
		t.Fatalf("delete %d %v", code, m)
	}
	if code, _ := f.do("DELETE", "/v1/notices/schedule/1", ""); code != 404 {
		t.Fatal("deleted twice")
	}
	if code, _ := f.do("POST", "/v1/notices/schedule", `{"text":"","every_minutes":5}`); code != 400 {
		t.Fatal("an empty text was scheduled")
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("the file %v %v", st, err)
	}
	b, _ := os.ReadFile(path)
	var file stateFile
	if err := json.Unmarshal(b, &file); err != nil || file.Version != 1 || len(file.Settings) != 2 || len(file.Schedule) != 1 || file.Schedule[0].ID != 2 {
		t.Fatalf("the file: %v\n%s", err, b)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".control-state.json.*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}

	// A restart: the flags say level 10 and 5 per IP; the file wins.
	settings.Reset()
	if _, err := settings.Update(func(s *settings.Settings) { s.GlobalChatMinLevel = 10; s.MaxUsersPerIP = 5; s.StallMinLevel = 4 }); err != nil {
		t.Fatal(err)
	}
	st2, err := OpenState(path)
	if err != nil {
		t.Fatal(err)
	}
	if g := settings.Get(); g.GlobalChatMinLevel != 30 || g.MaxUsersPerIP != 2 || g.StallMinLevel != 4 {
		t.Fatalf("after the restart %+v", g)
	}
	sched := announce.New(nil, nil)
	if err := st2.AttachSchedule(sched); err != nil {
		t.Fatal(err)
	}
	if es := sched.Entries(); len(es) != 1 || es[0].ID != 2 || es[0].Text != "Two" {
		t.Fatalf("schedule back %+v", es)
	}
	if e, _ := sched.Add(announce.Entry{Text: "Three", EveryMinutes: 1}); e.ID != 3 {
		t.Fatalf("next id %d", e.ID)
	}
	// A bad override stops the boot.
	if err := os.WriteFile(path, []byte(`{"version":1,"settings":{"max_players":0}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenState(path); err == nil || !strings.Contains(err.Error(), "max players 0") {
		t.Fatalf("bad file: %v", err)
	}
	if err := os.WriteFile(path, []byte(`not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenState(path); err == nil {
		t.Fatal("unreadable file accepted")
	}
	if _, err := OpenState(filepath.Join(t.TempDir(), "none.json")); err != nil {
		t.Fatalf("a missing file is empty: %v", err)
	}
}

// PUT replaces the whole schedule; the answer lists each next time.
func TestControl906SchedulePut(t *testing.T) {
	f := newFixture(t, "")
	code, m := f.do("PUT", "/v1/notices/schedule", `{"schedule":[{"text":"a","every_minutes":1},{"text":"b","every_minutes":60}]}`)
	l, _ := m["schedule"].([]any)
	if code != 200 || len(l) != 2 || l[1].(map[string]any)["id"] != 2.0 || l[0].(map[string]any)["next"] == nil {
		t.Fatalf("put %d %v", code, m)
	}
	if code, _ := f.do("PUT", "/v1/notices/schedule", `{"schedule":[{"text":"a","every_minutes":0}]}`); code != 400 {
		t.Fatal("a bad schedule was put")
	}
	if code, m := f.do("GET", "/v1/notices/schedule", ""); code != 200 || len(m["schedule"].([]any)) != 2 {
		t.Fatalf("get %d %v", code, m)
	}
	if code, m := f.do("GET", "/v1/players", ""); code != 200 || m["count"] != 1.0 {
		t.Fatalf("players %d %v", code, m)
	}
}
