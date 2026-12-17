package session

// Round 931: the session's hooks for the control API's new character
// fields (control931.go), through the real control server over HTTP: two
// characters in a world, the berserk tracker the server installs, the buff
// book with a timed and an untimed record, the murder book, the cached suit
// and title; then the world changes (the berserk ends, the buffs end) and
// the next read follows; GET /v1/players' four fields; a character not in
// the world reads its stored title and PK record, with no state.

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// Synthetic skill ids and the test token's secret.
const (
	skill931Timed   = 8201
	skill931Untimed = 8202
	secret931       = "s3cret-for-round-931-tests-0123456789"
)

func TestControl931LiveFields(t *testing.T) {
	w := startDeadWorldFixture(t)
	ctx := context.Background()

	zerk := berserk.NewTracker()
	prevZerk := playerBerserk.Load()
	SetBerserkTracker(zerk)
	t.Cleanup(func() { SetBerserkTracker(prevZerk) })
	zerk.SetCharges(w.aria, berserk.Orbs)
	if !zerk.Activate(w.aria) {
		t.Fatal("Aria could not go berserk")
	}
	zerk.SetCharges(w.bram, 3)

	now := time.Now()
	t.Cleanup(func() { buffBooks.EndAll(w.aria) })
	if _, _, refused, _ := buffBooks.Start(w.aria, buff.Spec{SkillID: skill931Timed, GroupID: skill931Timed, Level: 2, CasterID: w.aria,
		DuraMs: 30000}, now); refused != 0 {
		t.Fatalf("the timed buff refused %d", refused)
	}
	if _, _, refused, _ := buffBooks.Start(w.aria, buff.Spec{SkillID: skill931Untimed, GroupID: skill931Untimed, Level: 1, CasterID: w.aria},
		now); refused != 0 {
		t.Fatalf("the untimed buff refused %d", refused)
	}

	pks.mu.Lock()
	prevBook := pks.m[w.aria]
	pks.m[w.aria] = &pkRec{c: pvp.Counters{Daily: 1, Total: 1, Penalty: 1200}, keeper: 100, state: pvp.StateMurderer}
	pks.mu.Unlock()
	t.Cleanup(func() {
		pks.mu.Lock()
		defer pks.mu.Unlock()
		if prevBook != nil {
			pks.m[w.aria] = prevBook
		} else {
			delete(pks.m, w.aria)
		}
	})
	jobStates.Store(w.aria, byte(2))
	t.Cleanup(func() { jobStates.Delete(w.aria) })
	if err := w.chars.SetTitle(ctx, w.aria, 9, ""); err != nil {
		t.Fatal(err)
	}
	noteTitle(w.aria, 9, "")
	t.Cleanup(func() { noteTitle(w.aria, 0, "") })

	// Cyra is not in the world: her stored record.
	cyra, err := w.chars.Create(ctx, 3, "Cyra")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.chars.SetPK(ctx, cyra.ID, character.PK{Daily: 2, Total: 3, Penalty: 2400, Keeper: 50}); err != nil {
		t.Fatal(err)
	}
	if err := w.chars.SetTitle(ctx, cyra.ID, 4, ""); err != nil {
		t.Fatal(err)
	}

	ref := refdata.NewMemStore()
	if err := ref.ImportSkills(ctx, []refdata.Skill{{ID: skill931Timed, GroupID: skill931Timed, BasicCode: "SKILL_TEST_TIMED"}}); err != nil {
		t.Fatal(err)
	}
	tokens, err := control.ParseTokens([]byte("panel:" + secret931 + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	online := NewOnlineAccounts()
	srv, err := control.New(control.Config{Tokens: tokens, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
		control.Deps{Version: "v0.0.0-test", Started: time.Now(), Players: func() []control.Player { return ControlPlayers(w.hub, online) },
			Reads: &control.Reads{Characters: w.chars, Titles: w.chars, PK: w.chars, Skills: ref, Live: ControlLive(w.hub)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	get := func(path string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, hs.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+secret931)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil || resp.StatusCode != 200 {
			t.Fatalf("GET %s: %d %v", path, resp.StatusCode, err)
		}
		return m
	}

	m := get("/v1/characters/Aria")
	if m["source"] != "live" || m["hwan_level"] != 9.0 || m["job_suit"] != "thief" {
		t.Fatalf("Aria: %v", m)
	}
	b := m["berserk"].(map[string]any)
	if rem, _ := b["remaining_ms"].(float64); b["active"] != true || b["orbs"] != 0.0 || rem <= 0 || rem > float64(berserk.Duration.Milliseconds()) {
		t.Fatalf("Aria's berserk: %v", b)
	}
	if p := m["pk"].(map[string]any); p["state"] != "murderer" || p["penalty"] != 1200.0 || p["keeper_seconds"] != 100.0 {
		t.Fatalf("Aria's PK: %v", p)
	}
	buffs := m["buffs"].([]any)
	if len(buffs) != 2 {
		t.Fatalf("Aria's buffs: %v", buffs)
	}
	timed, untimed := buffs[0].(map[string]any), buffs[1].(map[string]any)
	if timed["skill_id"] == float64(skill931Untimed) {
		timed, untimed = untimed, timed
	}
	if rem, _ := timed["remaining_ms"].(float64); timed["code"] != "SKILL_TEST_TIMED" || timed["level"] != 2.0 || rem <= 0 || rem > 30000 {
		t.Fatalf("the timed buff: %v", timed)
	}
	if untimed["skill_id"] != float64(skill931Untimed) || untimed["remaining_ms"] != nil {
		t.Fatalf("the untimed buff: %v", untimed)
	}

	// Bram in the world: 3 orbs, no berserk, no buff, no suit.
	m = get("/v1/characters/Bram")
	if b := m["berserk"].(map[string]any); b["orbs"] != 3.0 || b["active"] != false || m["berserk_orbs"] != 3.0 {
		t.Fatalf("Bram's berserk: %v", m["berserk"])
	}
	if len(m["buffs"].([]any)) != 0 || (m["job_suit"] != nil && m["job_suit"] != "none") {
		t.Fatalf("Bram: buffs %v suit %v", m["buffs"], m["job_suit"])
	}

	players := map[string]map[string]any{}
	for _, p := range get("/v1/players")["players"].([]any) {
		players[p.(map[string]any)["name"].(string)] = p.(map[string]any)
	}
	if p := players["Aria"]; p == nil || p["hwan_level"] != 9.0 || p["job_suit"] != "thief" || p["pk_state"] != "murderer" || p["berserk"] != true {
		t.Fatalf("Aria in the players: %v", p)
	}
	if p := players["Bram"]; p == nil || p["hwan_level"] != 0.0 || p["job_suit"] != "none" || p["berserk"] != false {
		t.Fatalf("Bram in the players: %v", p)
	}

	// The world moves on: the berserk ends, the buffs end.
	zerk.End(w.aria)
	buffBooks.EndAll(w.aria)
	m = get("/v1/characters/Aria")
	if b := m["berserk"].(map[string]any); b["active"] != false || b["remaining_ms"] != 0.0 || len(m["buffs"].([]any)) != 0 {
		t.Fatalf("after: berserk %v buffs %v", m["berserk"], m["buffs"])
	}

	m = get("/v1/characters/Cyra")
	if m["source"] != "stored" || m["hwan_level"] != 4.0 || m["berserk"] != nil || m["buffs"] != nil || m["job_suit"] != nil {
		t.Fatalf("Cyra: %v", m)
	}
	if p := m["pk"].(map[string]any); p["state"] != nil || p["total"] != 3.0 || p["keeper_seconds"] != 50.0 {
		t.Fatalf("Cyra's PK: %v", p)
	}
}
