package control

// Round 931: the character fields of GET /v1/characters/{name} and
// GET /v1/players, as JSON through HTTP: the title (hwan level and custom
// text), the berserk, the job suit, the PK record and state and the buffs of
// a character in the world; the stored title and PK record (no state) of one
// that is not; null where the server has no store; and no forbidden key.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// Synthetic skill ids.
const (
	skill931Guard   = 8101
	skill931Unknown = 8199
)

// The SQL character store has the round's reads.
var (
	_ TitleReader = (*character.SQLStore)(nil)
	_ PKReader    = (*character.SQLStore)(nil)
	_ SkillReader = (*refdata.SQLStore)(nil)
)

func newFixture931(t *testing.T) *fixture923 {
	t.Helper()
	ctx := context.Background()
	ref := refdata.NewMemStore()
	must(t, ref.ImportSkills(ctx, []refdata.Skill{{ID: skill931Guard, GroupID: skill931Guard, BasicCode: "SKILL_TEST_GUARD"}}))
	return newFixture923With(t, true, func(f *fixture923, d *Deps) {
		d.Reads.Titles, d.Reads.PK, d.Reads.Skills = f.chars, f.chars, ref
	})
}

func TestControl931CharacterFields(t *testing.T) {
	f := newFixture931(t)
	ctx := context.Background()
	aria, bram := f.ids["Aria"], f.ids["Bram"]
	must(t, f.chars.SetTitle(ctx, aria, character.CustomTitleLevel, "Wanderer"))
	must(t, f.chars.SetTitle(ctx, bram, 7, ""))
	// Aria's stored record is older than her book in the world.
	must(t, f.chars.SetPK(ctx, aria, character.PK{Daily: 9, Total: 9, Penalty: 9}))
	must(t, f.chars.SetPK(ctx, bram, character.PK{Daily: 2, Total: 3, Penalty: 2400, Keeper: 100}))

	lv := f.live[aria]
	lv.Berserk = &LiveBerserk{Orbs: 0, Active: true, Remaining: 41500 * time.Millisecond}
	lv.PK = &LivePK{State: pvp.StateMurderer, Daily: 1, Total: 1, Penalty: 1200, Keeper: pvp.KeeperSeconds}
	lv.JobSuit = 1
	lv.Buffs = []LiveBuff{{SkillID: skill931Guard, Level: 3, Timed: true, Remaining: 12345 * time.Millisecond},
		{SkillID: skill931Unknown, Level: 1}}
	f.live[aria] = lv

	code, m := f.get("/v1/characters/Aria")
	if code != 200 || m["source"] != "live" || m["hwan_level"] != 255.0 || m["custom_title"] != "Wanderer" || m["job_suit"] != "trader" {
		t.Fatalf("Aria: %d %v", code, m)
	}
	if b := m["berserk"].(map[string]any); b["orbs"] != 0.0 || b["active"] != true || b["remaining_ms"] != 41500.0 || m["berserk_orbs"] != 0.0 {
		t.Fatalf("Aria's berserk: %v (orbs %v)", b, m["berserk_orbs"])
	}
	if p := m["pk"].(map[string]any); p["state"] != "murderer" || p["daily"] != 1.0 || p["total"] != 1.0 || p["penalty"] != 1200.0 ||
		p["keeper_seconds"] != float64(pvp.KeeperSeconds) {
		t.Fatalf("Aria's PK is not the world's book: %v", p)
	}
	buffs := list(m, "buffs")
	if len(buffs) != 2 || buffs[0]["skill_id"] != float64(skill931Guard) || buffs[0]["code"] != "SKILL_TEST_GUARD" || buffs[0]["level"] != 3.0 ||
		buffs[0]["remaining_ms"] != 12345.0 {
		t.Fatalf("Aria's buffs: %v", buffs)
	}
	if _, has := buffs[1]["code"]; has || buffs[1]["remaining_ms"] != nil || buffs[1]["skill_id"] != float64(skill931Unknown) {
		t.Fatalf("a buff the table lacks, with no duration: %v", buffs[1])
	}

	// The world changes: the berserk over (2 orbs gathered since), the suit
	// off, no buff, a book not loaded yet (the stored record, no state).
	lv.Berserk = &LiveBerserk{Orbs: 2}
	lv.JobSuit, lv.Buffs, lv.PK = 4, []LiveBuff{}, nil
	f.live[aria] = lv
	_, m = f.get("/v1/characters/Aria")
	if b := m["berserk"].(map[string]any); b["active"] != false || b["remaining_ms"] != 0.0 || b["orbs"] != 2.0 || m["berserk_orbs"] != 2.0 {
		t.Fatalf("after the berserk: %v", m["berserk"])
	}
	if m["job_suit"] != "none" || len(m["buffs"].([]any)) != 0 {
		t.Fatalf("suit off, no buffs: %v %v", m["job_suit"], m["buffs"])
	}
	if p := m["pk"].(map[string]any); p["state"] != nil || p["daily"] != 9.0 {
		t.Fatalf("no book: %v", p)
	}
	// No tracker, no cached suit, no buff book read: null.
	lv.Berserk, lv.JobSuit, lv.Buffs = nil, 0, nil
	f.live[aria] = lv
	_, m = f.get("/v1/characters/Aria")
	if m["berserk"] != nil || m["job_suit"] != nil || m["buffs"] != nil {
		t.Fatalf("nothing the world gave: %v %v %v", m["berserk"], m["job_suit"], m["buffs"])
	}

	// Bram is offline: the stored title and record, nothing of the world.
	code, m = f.get("/v1/characters/Bram")
	if code != 200 || m["source"] != "stored" || m["hwan_level"] != 7.0 || m["custom_title"] != "" {
		t.Fatalf("Bram: %d %v", code, m)
	}
	for _, k := range []string{"berserk", "job_suit", "buffs"} {
		if v, has := m[k]; !has || v != nil {
			t.Fatalf("Bram's %s: %v (present %v)", k, v, has)
		}
	}
	if p := m["pk"].(map[string]any); p["state"] != nil || p["daily"] != 2.0 || p["total"] != 3.0 || p["penalty"] != 2400.0 || p["keeper_seconds"] != 100.0 {
		t.Fatalf("Bram's stored PK: %v", p)
	}
	// Cyra has neither: zeros, not null.
	_, m = f.get("/v1/characters/Cyra")
	if p := m["pk"].(map[string]any); m["hwan_level"] != 0.0 || p["total"] != 0.0 || p["state"] != nil {
		t.Fatalf("Cyra: %v %v", m["hwan_level"], p)
	}

	// No forbidden key in the new answers (GET /v1/players is round 906's
	// core route, whose "ip" is its point).
	for _, p := range []string{"/v1/characters/Aria", "/v1/characters/Bram"} {
		_, raw := f.getRaw(p)
		var v any
		must(t, json.Unmarshal(raw, &v))
		walk(v, p, func(path, key string, _ any) {
			if forbiddenKey.MatchString(key) {
				t.Errorf("%s: forbidden key %s.%s", p, path, key)
			}
		})
	}
}

// A server without the title and PK stores: both null, the keys present.
func TestControl931WithoutStores(t *testing.T) {
	f := newFixture923(t, true)
	_, m := f.get("/v1/characters/Bram")
	for _, k := range []string{"hwan_level", "pk", "berserk", "job_suit", "buffs"} {
		if v, has := m[k]; !has || v != nil {
			t.Fatalf("%s: %v (present %v)", k, v, has)
		}
	}
	// Aria is live with nothing of the round's world state: no PK store to
	// fall back on either.
	if _, m = f.get("/v1/characters/Aria"); m["pk"] != nil || m["hwan_level"] != nil {
		t.Fatalf("Aria: %v %v", m["pk"], m["hwan_level"])
	}
}

// GET /v1/players carries the hook's four fields under their names.
func TestControl931Players(t *testing.T) {
	f := newFixture931(t)
	f.online[0].HwanLevel, f.online[0].JobSuit, f.online[0].PKState, f.online[0].Berserk = 12, "hunter", "assaulter", true
	code, m := f.get("/v1/players")
	ps := list(m, "players")
	if code != 200 || len(ps) != 1 || ps[0]["hwan_level"] != 12.0 || ps[0]["job_suit"] != "hunter" || ps[0]["pk_state"] != "assaulter" ||
		ps[0]["berserk"] != true {
		t.Fatalf("players: %d %v", code, m)
	}
	if PKStateName(pvp.StateNeutral) != "neutral" || PKStateName(pvp.StateAssaulter) != "assaulter" || PKStateName(pvp.StateMurderer) != "murderer" {
		t.Fatal("PK state names")
	}
	for state, want := range map[byte]string{0: "none", 1: "trader", 2: "thief", 3: "hunter", 4: "none"} {
		if got := JobSuitName(state); got != want {
			t.Fatalf("job state %d: %q, want %q", state, got, want)
		}
	}
}
