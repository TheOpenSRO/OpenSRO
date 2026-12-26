package session

// Round 944: PATCH /v1/characters/{name}'s new fields through the real
// control server over HTTP, its hook the session's (ControlWrites), on a
// world with two characters (Aria changed, Bram beside her) and one that is
// not in it (Cyra): the title as 0x30DF to the view (the custom text first),
// the murder record's counters with their messages and the state cleared to
// both clients, the orbs as 0x304E kind 4 and a berserk then available, a
// buff ended as the game ends one (the buff end to both), the refusals (400
// naming the field, 409 not_in_world, berserk_active, buff_not_active), the
// stored records for Cyra, `changes`, the event and the audit, a request_id
// applied once, and the read agreeing after.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skilljob"
)

// Synthetic skill ids and the test token's secret.
const (
	skill944Timed   = 8301
	skill944Untimed = 8302
	secret944       = "s3cret-for-round-944-tests-0123456789"
)

type api944 struct {
	t   *testing.T
	url string
	log *bytes.Buffer
	ev  *events.Log
}

func (a *api944) do(method, path, body string) (int, map[string]any, http.Header) {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+secret944)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp.StatusCode, m, resp.Header
}

// ok is a 200 answer of a PATCH; changes are its fields that moved.
func (a *api944) ok(name, body string) (map[string]any, map[string]any) {
	a.t.Helper()
	code, m, _ := a.do("PATCH", "/v1/characters/"+name, body)
	if code != 200 {
		a.t.Fatalf("PATCH %s %s: %d %v\n%s", name, body, code, m, a.log)
	}
	changes := map[string]any{}
	for _, c := range m["changes"].([]any) {
		cm := c.(map[string]any)
		changes[cm["field"].(string)] = []any{cm["from"], cm["to"]}
	}
	return m, changes
}

// refused is a PATCH answered status with code (or naming field for a 400).
func (a *api944) refused(name, body string, status int, codeOrField string) {
	a.t.Helper()
	code, m, _ := a.do("PATCH", "/v1/characters/"+name, body)
	e, _ := m["error"].(map[string]any)
	if code != status || e == nil || !(e["code"] == codeOrField || strings.Contains(e["message"].(string), codeOrField)) {
		a.t.Fatalf("PATCH %s %s: %d %v, want %d %s", name, body, code, m, status, codeOrField)
	}
}

func startAPI944(t *testing.T, w *deadWorldFixture, zerk *berserk.Tracker) *api944 {
	t.Helper()
	tokens, err := control.ParseTokens([]byte("panel:" + secret944 + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := &api944{t: t, log: &bytes.Buffer{}, ev: events.New(256)}
	srv, err := control.New(control.Config{Tokens: tokens, Logger: slog.New(slog.NewTextHandler(a.log, nil))},
		control.Deps{Version: "v0.0.0-test", Started: time.Now(), Events: a.ev,
			Reads:  &control.Reads{Characters: w.chars, Titles: w.chars, PK: w.chars, Live: ControlLive(w.hub)},
			Writes: ControlWrites(ControlWriteDeps{Hub: w.hub, GM: &gm.Deps{Chars: w.chars, Berserk: zerk}})}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	a.url = hs.URL
	return a
}

// book944 puts characterID's murder book at rec for the test.
func book944(t *testing.T, chars character.PKStore, characterID int64, rec *pkRec) {
	t.Helper()
	rec.store = chars
	pks.mu.Lock()
	prev := pks.m[characterID]
	pks.m[characterID] = rec
	pks.mu.Unlock()
	t.Cleanup(func() {
		pks.mu.Lock()
		defer pks.mu.Unlock()
		if prev != nil {
			pks.m[characterID] = prev
		} else {
			delete(pks.m, characterID)
		}
	})
}

func stateChange944(id int64, state byte) []byte {
	return (&StateChange{ObjectID: uint32(id), Kind: StateKindPvP, Value: state}).Encode()
}

func TestControl944Title(t *testing.T) {
	w := startDeadWorldFixture(t)
	ctx := context.Background()
	a := startAPI944(t, w, nil)
	t.Cleanup(func() { noteTitle(w.aria, 0, "") })
	cyra, err := w.chars.Create(ctx, 3, "Cyra")
	if err != nil {
		t.Fatal(err)
	}

	m, ch := a.ok("Aria", `{"hwan_level":{"set":150},"request_id":"t944-1"}`)
	if m["source"] != "live" || m["values"].(map[string]any)["hwan_level"] != 150.0 || len(ch) != 1 ||
		ch["hwan_level"].([]any)[0] != 0.0 || ch["hwan_level"].([]any)[1] != 150.0 {
		t.Fatalf("title: %v %v", m, ch)
	}
	// 0x30DF {uid, level} to Aria and to Bram, who sees her.
	want := encodeHwanLevel(w.aria, 150)
	if p := nextOp(t, w.connA, w.rA, OpHwanLevel); !bytes.Equal(p.Data, want) {
		t.Fatalf("Aria's 0x30DF % x", p.Data)
	}
	if p := nextOp(t, w.connB, w.rB, OpHwanLevel); !bytes.Equal(p.Data, want) {
		t.Fatalf("Bram's 0x30DF % x", p.Data)
	}
	if lv, _, _ := w.chars.Title(ctx, w.aria); lv != 150 || hwanLevelOf(w.aria) != 150 {
		t.Fatalf("stored %d, spawn cache %d", lv, hwanLevelOf(w.aria))
	}
	// The same request_id: the first answer, nothing sent.
	if code, _, h := a.do("PATCH", "/v1/characters/Aria", `{"hwan_level":{"set":150},"request_id":"t944-1"}`); code != 200 ||
		h.Get("Idempotent-Replay") != "true" {
		t.Fatalf("replay %d %v", code, h)
	}
	noOp(t, w.connB, w.rB, OpHwanLevel)

	// The custom title: its text first, then 255.
	_, ch = a.ok("Aria", `{"custom_title":"  Hero One "}`)
	if ch["custom_title"].([]any)[1] != "Hero One" || ch["hwan_level"].([]any)[1] != 255.0 {
		t.Fatalf("custom: %v", ch)
	}
	if p := nextOp(t, w.connB, w.rB, OpCustomTitle); !bytes.Equal(p.Data, encodeCustomTitle(w.aria, "Hero One")) {
		t.Fatalf("Bram's custom text % x", p.Data)
	}
	if p := nextOp(t, w.connB, w.rB, OpHwanLevel); !bytes.Equal(p.Data, encodeHwanLevel(w.aria, 255)) {
		t.Fatalf("Bram's 0x30DF % x", p.Data)
	}
	// 255 again keeps the text it has: nothing moves.
	if _, ch = a.ok("Aria", `{"hwan_level":{"set":255}}`); len(ch) != 0 {
		t.Fatalf("255 again: %v", ch)
	}
	a.refused("Aria", `{"hwan_level":{"set":256}}`, 400, "hwan_level")
	a.refused("Aria", `{"hwan_level":{"add":-300}}`, 400, "hwan_level")
	a.refused("Aria", `{"hwan_level":{"set":3},"custom_title":"Hero"}`, 400, "custom_title")
	a.refused("Aria", `{"custom_title":"a<b>"}`, 400, "custom_title")
	a.refused("Aria", `{"custom_title":"`+strings.Repeat("x", customTitleMax+1)+`"}`, 400, "custom_title")
	// A title of none: the text goes with it.
	if _, ch = a.ok("Aria", `{"hwan_level":{"set":0}}`); ch["custom_title"].([]any)[1] != "" {
		t.Fatalf("none: %v", ch)
	}
	nextOp(t, w.connB, w.rB, OpHwanLevel)

	// Cyra, not in the world: her stored title, no packet; 255 needs a text.
	m, ch = a.ok("Cyra", `{"hwan_level":{"set":12}}`)
	if m["source"] != "stored" || ch["hwan_level"].([]any)[1] != 12.0 {
		t.Fatalf("Cyra: %v %v", m, ch)
	}
	if lv, _, _ := w.chars.Title(ctx, cyra.ID); lv != 12 {
		t.Fatalf("Cyra's stored title %d", lv)
	}
	a.refused("Cyra", `{"hwan_level":{"set":255}}`, 400, "custom_title")
	noOp(t, w.connB, w.rB, OpHwanLevel)

	// The read agrees, the event and the audit.
	_, r, _ := a.do("GET", "/v1/characters/Cyra", "")
	if r["hwan_level"] != 12.0 {
		t.Fatalf("read %v", r)
	}
	page, _ := a.ev.Read(0, "", 100)
	n := 0
	for _, e := range page.Events {
		if e.Kind == events.KindCharacterChanged && e.By == "control:panel" {
			n++
		}
	}
	if n != 4 {
		t.Fatalf("%d character_changed events: %+v", n, page.Events)
	}
	if !strings.Contains(a.log.String(), `what=character target="character Aria"`) || !strings.Contains(a.log.String(), "result=refused") ||
		strings.Contains(a.log.String(), secret944) {
		t.Fatalf("audit %q", a.log.String())
	}
}

func TestControl944PK(t *testing.T) {
	w := startDeadWorldFixture(t)
	ctx := context.Background()
	a := startAPI944(t, w, nil)
	book944(t, w.chars, w.aria, &pkRec{c: pvp.Counters{Daily: 3, Total: 2, Penalty: 2400}, keeper: 1000, state: pvp.StateMurderer})
	book944(t, w.chars, w.bram, &pkRec{})
	cyra, err := w.chars.Create(ctx, 3, "Cyra")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.chars.SetPK(ctx, cyra.ID, character.PK{Daily: 1, Total: 1, Penalty: 1200, Keeper: 50}); err != nil {
		t.Fatal(err)
	}

	// The murderer cleared: the penalty to 0 and the daily count with it.
	m, ch := a.ok("Aria", `{"pk":{"state":"neutral","daily":{"set":0}}}`)
	if len(ch) != 3 || ch["pk.penalty"].([]any)[1] != 0.0 || ch["pk.daily"].([]any)[1] != 0.0 || ch["pk.state"].([]any)[0] != "murderer" ||
		ch["pk.state"].([]any)[1] != "neutral" {
		t.Fatalf("cleared: %v", ch)
	}
	if pk := m["values"].(map[string]any)["pk"].(map[string]any); pk["state"] != "neutral" || pk["total"] != 2.0 {
		t.Fatalf("values %v", pk)
	}
	if p := nextOp(t, w.connA, w.rA, OpPKPenalty); !bytes.Equal(p.Data, EncodePKPenalty(0)) {
		t.Fatalf("0x30CD % x", p.Data)
	}
	if p := nextOp(t, w.connA, w.rA, OpPKDaily); !bytes.Equal(p.Data, EncodePKDaily(0)) {
		t.Fatalf("0x30CE % x", p.Data)
	}
	if p := nextOp(t, w.connB, w.rB, OpStateChange); !bytes.Equal(p.Data, stateChange944(w.aria, pvp.StateNeutral)) {
		t.Fatalf("Bram's 0x30BF % x", p.Data)
	}
	if p := nextOp(t, w.connA, w.rA, OpStateChange); !bytes.Equal(p.Data, stateChange944(w.aria, pvp.StateNeutral)) {
		t.Fatalf("Aria's own 0x30BF % x", p.Data)
	}
	if rec, _ := w.chars.PK(ctx, w.aria); rec.Penalty != 0 || rec.Daily != 0 || rec.Total != 2 {
		t.Fatalf("stored %+v", rec)
	}
	// An assaulter (no penalty, someone in his map) cleared too.
	pks.mu.Lock()
	pks.m[w.bram].state = pvp.StateAssaulter
	pks.m[w.bram].rel.Put(uint32(w.aria))
	pks.mu.Unlock()
	if _, ch = a.ok("Bram", `{"pk":{"state":"neutral"}}`); ch["pk.state"].([]any)[1] != "neutral" || len(ch) != 1 {
		t.Fatalf("assaulter: %v", ch)
	}
	if p := nextOp(t, w.connA, w.rA, OpStateChange); !bytes.Equal(p.Data, stateChange944(w.bram, pvp.StateNeutral)) {
		t.Fatalf("Aria sees Bram's 0x30BF % x", p.Data)
	}
	// A penalty set makes a murderer, as the game's setter does; the keeper
	// waits for the penalty's end (round 945, pvp.KeeperAfter).
	if _, ch = a.ok("Bram", `{"pk":{"penalty":{"set":1200},"total":{"set":1}}}`); ch["pk.state"] == nil || ch["pk.state"].([]any)[1] != "murderer" {
		t.Fatalf("the state the penalty leaves: %v", ch)
	}
	if _, keeper, state, _ := pkBookOf(w.bram); state != pvp.StateMurderer || keeper != 0 {
		t.Fatalf("Bram's book: state %d keeper %d", state, keeper)
	}
	// TotalPK to 0: no keeper.
	a.ok("Aria", `{"pk":{"total":{"set":0}}}`)
	if rec, _ := w.chars.PK(ctx, w.aria); rec.Total != 0 || rec.Keeper != 0 {
		t.Fatalf("stored after total 0: %+v", rec)
	}
	a.refused("Aria", `{"pk":{"penalty":{"set":200001}}}`, 400, "pk.penalty")
	a.refused("Aria", `{"pk":{"daily":{"set":16}}}`, 400, "pk.daily")
	a.refused("Aria", `{"pk":{"total":{"add":-1}}}`, 400, "pk.total")
	a.refused("Aria", `{"pk":{"penalty":{"set":1200},"state":"neutral"}}`, 400, "pk.state")

	// Cyra, not in the world: the stored record; no state to clear.
	m, ch = a.ok("Cyra", `{"pk":{"penalty":{"set":0},"total":{"set":0}}}`)
	if m["source"] != "stored" || len(ch) != 2 {
		t.Fatalf("Cyra: %v %v", m, ch)
	}
	if rec, _ := w.chars.PK(ctx, cyra.ID); rec != (character.PK{Daily: 1}) {
		t.Fatalf("Cyra's stored record %+v", rec)
	}
	a.refused("Cyra", `{"pk":{"state":"neutral"}}`, 409, "not_in_world")
}

func TestControl944Berserk(t *testing.T) {
	zerk := berserk.NewTracker()
	w := startDeadWorldFixtureZerk(t, zerk, nil)
	zerk.SetNotify(HwanCountNotifier(w.hub))
	ctx := context.Background()
	a := startAPI944(t, w, zerk)
	cyra, err := w.chars.Create(ctx, 3, "Cyra")
	if err != nil {
		t.Fatal(err)
	}

	m, ch := a.ok("Aria", `{"berserk":{"orbs":{"set":5}},"request_id":"b944-1"}`)
	if ch["berserk.orbs"].([]any)[1] != 5.0 || m["values"].(map[string]any)["berserk_orbs"] != 5.0 {
		t.Fatalf("orbs: %v", ch)
	}
	if p := nextOp(t, w.connA, w.rA, charmsg.OpCharInfo); !bytes.Equal(p.Data, charmsg.EncodeHwan(5, 0)) {
		t.Fatalf("0x304E % x", p.Data)
	}
	if c, _ := w.chars.GetByID(ctx, w.aria); c.HwanCount != 5 || zerk.Charges(w.aria) != 5 {
		t.Fatalf("stored %d, tracker %d", c.HwanCount, zerk.Charges(w.aria))
	}
	// A berserk is then available, as the game's activation takes it.
	if !zerk.Activate(w.aria) {
		t.Fatal("five orbs set, no berserk")
	}
	// No orbs while it runs; fewer may be set.
	a.refused("Aria", `{"berserk":{"orbs":{"add":1}}}`, 409, "berserk_active")
	if _, ch = a.ok("Aria", `{"berserk":{"orbs":{"set":0}}}`); len(ch) != 0 {
		t.Fatalf("0 while at 0: %v", ch)
	}
	a.refused("Aria", `{"berserk":{"orbs":{"set":6}}}`, 400, "berserk.orbs")
	// The same request_id: applied once (the activation spent them).
	if code, m, _ := a.do("PATCH", "/v1/characters/Aria", `{"berserk":{"orbs":{"set":5}},"request_id":"b944-1"}`); code != 200 || zerk.Charges(w.aria) != 0 {
		t.Fatalf("replay %d %v, tracker %d", code, m, zerk.Charges(w.aria))
	}

	// Cyra: her stored orbs.
	if m, _ = a.ok("Cyra", `{"berserk":{"orbs":{"add":3}}}`); m["source"] != "stored" {
		t.Fatalf("Cyra %v", m)
	}
	if c, _ := w.chars.GetByID(ctx, cyra.ID); c.HwanCount != 3 {
		t.Fatalf("Cyra's stored orbs %d", c.HwanCount)
	}
	_, r, _ := a.do("GET", "/v1/characters/Cyra", "")
	if r["berserk_orbs"] != 3.0 {
		t.Fatalf("read %v", r["berserk_orbs"])
	}
}

func TestControl944Buffs(t *testing.T) {
	w := startDeadWorldFixture(t)
	ctx := context.Background()
	a := startAPI944(t, w, nil)
	if _, err := w.chars.Create(ctx, 3, "Cyra"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	t.Cleanup(func() { buffBooks.EndAll(w.aria) })
	timed, _, refused, _ := buffBooks.Start(w.aria, buff.Spec{SkillID: skill944Timed, GroupID: skill944Timed, Level: 2, CasterID: w.aria,
		DuraMs: 60000}, now)
	if refused != 0 {
		t.Fatalf("the timed buff refused %d", refused)
	}
	if _, _, refused, _ := buffBooks.Start(w.aria, buff.Spec{SkillID: skill944Untimed, GroupID: skill944Untimed, Level: 1, CasterID: w.aria},
		now); refused != 0 {
		t.Fatalf("the untimed buff refused %d", refused)
	}

	a.refused("Aria", `{"buffs":{"remove":[9999]}}`, 409, "buff_not_active")
	m, ch := a.ok("Aria", `{"buffs":{"remove":[8301]}}`)
	if b := ch["buffs"].([]any); len(b[0].([]any)) != 2 || len(b[1].([]any)) != 1 || b[1].([]any)[0] != float64(skill944Untimed) {
		t.Fatalf("remove: %v", ch)
	}
	if v := m["values"].(map[string]any)["buffs"].([]any); len(v) != 1 {
		t.Fatalf("values %v", v)
	}
	// The buff end with its token, to Aria and to Bram.
	for i, p := range []*proto.Packet{nextOp(t, w.connA, w.rA, OpBuffEnd), nextOp(t, w.connB, w.rB, OpBuffEnd)} {
		end, err := DecodeBuffEnd(p.Data)
		if err != nil || end.OwnerID != w.aria || len(end.Tokens) != 1 || end.Tokens[0] != timed.Token {
			t.Fatalf("client %d's buff end %+v %v", i, end, err)
		}
	}
	if recs := buffBooks.Active(w.aria); len(recs) != 1 || recs[0].SkillID != skill944Untimed {
		t.Fatalf("the book %+v", recs)
	}
	// Clear: the rest, an item's running skill job too (a speed drug's), and
	// the job is forgotten so it does not come back at the next entry.
	if err := jobStore().Put(ctx, skilljob.Job{CharacterID: w.aria, SkillID: skill944Untimed, ItemID: 1,
		Until: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { forgetSkillJob(w.aria, skill944Untimed) })
	if !isSkillJobBuff(ctx, buffBooks.Active(w.aria)[0], now) {
		t.Fatal("the remaining buff is not a skill job's")
	}
	if _, ch = a.ok("Aria", `{"buffs":{"clear":true}}`); len(ch["buffs"].([]any)[1].([]any)) != 0 {
		t.Fatalf("clear: %v", ch)
	}
	p := nextOp(t, w.connB, w.rB, OpBuffEnd)
	if end, _ := DecodeBuffEnd(p.Data); end == nil || len(end.Tokens) != 1 {
		t.Fatalf("clear's buff end % x", p.Data)
	}
	if len(buffBooks.Active(w.aria)) != 0 {
		t.Fatal("the book is not empty")
	}
	if jobs, _ := jobStore().List(ctx, w.aria); len(jobs) != 0 {
		t.Fatalf("the skill job is kept: %+v", jobs)
	}
	// A clear of an empty book changes nothing and sends nothing.
	if _, ch = a.ok("Aria", `{"buffs":{"clear":true}}`); len(ch) != 0 {
		t.Fatalf("empty clear: %v", ch)
	}
	noOp(t, w.connB, w.rB, OpBuffEnd)
	a.refused("Cyra", `{"buffs":{"clear":true}}`, 409, "not_in_world")
	_, r, _ := a.do("GET", "/v1/characters/Aria", "")
	if b, ok := r["buffs"].([]any); !ok || len(b) != 0 {
		t.Fatalf("read %v", r["buffs"])
	}
}

// A refusal of one field changes none: the title and the orbs asked with a
// buff that is not there stay as they were (one transaction, checked first).
func TestControl944AllOrNothing(t *testing.T) {
	zerk := berserk.NewTracker()
	w := startDeadWorldFixtureZerk(t, zerk, nil)
	ctx := context.Background()
	a := startAPI944(t, w, zerk)
	a.refused("Aria", `{"hwan_level":{"set":7},"berserk":{"orbs":{"set":2}},"buffs":{"remove":[4242]}}`, 409, "buff_not_active")
	if lv, _, _ := w.chars.Title(ctx, w.aria); lv != 0 {
		t.Fatalf("title %d", lv)
	}
	if c, _ := w.chars.GetByID(ctx, w.aria); c.HwanCount != 0 || zerk.Charges(w.aria) != 0 {
		t.Fatalf("orbs %d %d", c.HwanCount, zerk.Charges(w.aria))
	}
}
