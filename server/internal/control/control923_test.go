package control

// Round 923: the read routes over httptest with the real memory stores (the
// SQL stores' reads are tested in their own packages; cmd/server's
// control923_test.go runs the real server): capabilities and a group turned
// off, the character search and its paging, a character online (the live
// position and MP, not the row) and offline, its items and pets, the
// account and guild storage, guilds and unions, the 400s and 404s, the
// metrics and the DEBUG audit, no secret in any answer, and reads that
// change nothing.

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guildstorage"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/magicopt"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
)

// The SQL stores have every read the routes need.
var (
	_ CharacterReader       = (*character.SQLStore)(nil)
	_ GuildReader           = (*guild.SQLStore)(nil)
	_ account.AccountLookup = (*account.SQLStore)(nil)
	_ account.SilkPeeker    = (*account.SQLStore)(nil)
	_ inventory.Peeker      = (*inventory.SQLStore)(nil)
)

// Synthetic item ids and codes.
const (
	item923Sword  = 9001
	item923Potion = 9002
	item923Wolf   = 9003
	item923Hat    = 9004
	item923Suit   = 9005
	opt923Str     = 11
)

type fixture923 struct {
	t      *testing.T
	srv    *httptest.Server
	log    *lockedBuf
	accs   *account.MemStore
	chars  *character.MemStore
	bag    *inventory.MemStore
	ids    map[string]int64 // character and guild names -> id
	union  int64
	live   map[int64]LiveCharacter
	online []Player
	guilds *guild.MemStore // round 924
}

// row is a character's stored row.
func (f *fixture923) row(name string) *character.Character {
	f.t.Helper()
	c, err := f.chars.GetByID(context.Background(), f.ids[name])
	must(f.t, err)
	return c
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// newFixture923: Aria (alice, online, the guild Lions' master, a trader,
// a sword +7 worn, a pet with a bag), Bram (bob, offline, master of
// Tigers), Cyra (carol, offline, in Lions), seven Pager characters
// (pager); Lions and Tigers are one union, Lions leading.
func newFixture923(t *testing.T, reads bool) *fixture923 {
	t.Helper()
	return newFixture923With(t, reads, nil)
}

// newFixture923With is newFixture923 with tweak's changes to the Deps
// (round 924: the write hooks, an event log).
func newFixture923With(t *testing.T, reads bool, tweak func(*fixture923, *Deps)) *fixture923 {
	t.Helper()
	settings.Reset()
	t.Cleanup(settings.Reset)
	ctx := context.Background()
	f := &fixture923{t: t, log: &lockedBuf{}, ids: map[string]int64{}, live: map[int64]LiveCharacter{}}
	f.accs = account.NewMemStore()
	f.chars = character.NewMemStore()
	ref := refdata.NewMemStore()
	must(t, ref.ImportItems(ctx, []refdata.Item{
		{ID: item923Sword, CodeName: "ITEM_TEST_SWORD", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2},
		{ID: item923Potion, CodeName: "ITEM_TEST_POTION", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1},
		{ID: item923Wolf, CodeName: "ITEM_TEST_PET", MaxStack: 1, TypeID1: 3, TypeID2: 2, TypeID3: 1, TypeID4: 2},
		{ID: item923Hat, CodeName: "ITEM_TEST_HAT", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 13, TypeID4: 1},
		{ID: item923Suit, CodeName: "ITEM_TEST_SUIT", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 7, TypeID4: 1},
	}))
	f.bag = inventory.NewMemStore(ref)
	avatars, warehouse, cosBags, chest := inventory.NewMemStore(ref), inventory.NewMemStore(ref), inventory.NewMemStore(ref), inventory.NewMemStore(ref)
	eq := equipment.NewMemStore(f.bag)
	coss := cos.NewMemStore()
	skills := skill.NewMemStore()
	jobStore := jobs.NewMemStore()
	guilds := guild.NewMemStore()
	gold := guildstorage.NewMemGold()

	accID := map[string]int64{}
	for _, p := range [][2]string{{"alice", "Aria"}, {"bob", "Bram"}, {"carol", "Cyra"}} {
		acc, err := f.accs.Add(p[0], "pw-"+p[0])
		must(t, err)
		accID[p[0]] = acc.ID
		c, err := f.chars.Create(ctx, acc.ID, p[1])
		must(t, err)
		f.ids[p[1]] = c.ID
	}
	// Seven Pager characters on two accounts (an account holds four).
	pager, err := f.accs.Add("pager", "pw-pager")
	must(t, err)
	pagers, err := f.accs.Add("pagers", "pw-pagers")
	must(t, err)
	for i := 1; i <= 7; i++ {
		owner := pager.ID
		if i > 4 {
			owner = pagers.ID
		}
		c, err := f.chars.Create(ctx, owner, "Pager"+string(rune('0'+i)))
		must(t, err)
		f.ids[c.Name] = c.ID
	}
	f.chars.SetAccountNames(func(id int64) string {
		if a, err := f.accs.AccountByID(ctx, id); err == nil {
			return a.Username
		}
		return ""
	})
	aria, bram := f.ids["Aria"], f.ids["Bram"]
	must(t, f.chars.SetLeveling(ctx, aria, 12, 345, 3, 30, 25))
	must(t, f.chars.AddGold(ctx, aria, 1234))
	must(t, f.chars.SavePosition(ctx, aria, "jangan", "97/168", 10, 0, 20))
	must(t, f.chars.SetLeveling(ctx, bram, 9, 5, 0, 28, 22))
	must(t, f.chars.SavePosition(ctx, bram, "jangan", "97/168", 30, 1, 40))
	_, err = skills.AddSkillPoints(ctx, aria, 77)
	must(t, err)
	must(t, jobStore.Save(ctx, jobs.Record{CharID: aria, Kind: jobs.KindTrader, Level: 3, Exp: 10}))
	must(t, jobStore.SetAlias(ctx, aria, "Seller"))
	_, err = f.accs.AddSilk(ctx, accID["alice"], account.SilkOwn, 100)
	must(t, err)
	_, err = f.accs.AddSilk(ctx, accID["alice"], account.SilkGift, 5)
	must(t, err)
	must(t, f.accs.AddStorageGold(ctx, accID["alice"], 500))

	// Aria's bag: a sword +7 with a blue option (then worn), potions, a job
	// suit (then worn), a pet's summon item.
	must(t, f.bag.AddItemInstance(ctx, aria, item923Sword, 1, inventory.Instance{Durability: 40, OptLevel: 7, Model: 12347, Variance: 123,
		Sockets:   inventory.Sockets{1: {Made: true}, 2: {Made: true, Level: 3, Option: 456, Stone: 789}},
		MagParams: []uint64{inventory.MagParam(opt923Str, 3)}, AdvElixir: 2}))
	must(t, f.bag.AddItemInstance(ctx, aria, item923Potion, 20, inventory.Instance{Durability: -1}))
	must(t, f.bag.AddItemInstance(ctx, aria, item923Suit, 1, inventory.Instance{Durability: 10}))
	petID, err := coss.Create(ctx, cos.Record{RefCharID: 2000, Name: "Wolfie", State: cos.StateAlive, Level: 4, InvSize: 4})
	must(t, err)
	must(t, f.bag.AddItemInstance(ctx, aria, item923Wolf, 1, inventory.Instance{Durability: int(petID)}))
	must(t, cosBags.AddItemInstance(ctx, petID, item923Potion, 5, inventory.Instance{Durability: -1}))
	slots, err := f.bag.List(ctx, aria)
	must(t, err)
	for _, sl := range slots {
		switch sl.ItemID {
		case item923Sword:
			must(t, eq.Equip(ctx, aria, equipment.SlotWeapon, sl.Index))
		case item923Suit:
			must(t, eq.Equip(ctx, aria, equipment.SlotJobSuit, sl.Index))
		}
	}
	must(t, avatars.AddItemInstance(ctx, aria, item923Hat, 1, inventory.Instance{Durability: -1}))
	must(t, warehouse.AddItemInstance(ctx, accID["alice"], item923Potion, 3, inventory.Instance{Durability: -1}))

	lions, err := guilds.Create(ctx, "Lions", aria, "Aria")
	must(t, err)
	_, err = guilds.Join(ctx, lions.ID, f.ids["Cyra"], "Cyra")
	must(t, err)
	tigers, err := guilds.Create(ctx, "Tigers", bram, "Bram")
	must(t, err)
	u, err := guilds.JoinUnion(ctx, tigers.ID, lions.ID)
	must(t, err)
	f.union = u.ID
	_, err = guilds.SetNotice(ctx, lions.ID, "Hunt", "Tonight at nine")
	must(t, err)
	must(t, gold.AddGold(ctx, lions.ID, 9999))
	must(t, chest.AddItemInstance(ctx, lions.ID, item923Potion, 7, inventory.Instance{Durability: -1}))
	f.ids["Lions"], f.ids["Tigers"] = lions.ID, tigers.ID
	f.guilds = guilds

	// Aria is online, somewhere else than her row says, her MP spent.
	f.live[aria] = LiveCharacter{Zone: "jangan", Region: 25000, X: 111.5, Y: 2, Z: 222.25, Level: 12, MP: 50, HasMP: true}
	f.online = []Player{{Name: "Aria", Account: "alice", AccountID: accID["alice"], CharacterID: aria, Level: 12}}

	tokens, err := ParseTokens([]byte("panel:" + secret906 + "\n"))
	must(t, err)
	logger := slog.New(slog.NewTextHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	deps := Deps{Version: "v0.0.0-test", Started: time.Now(), Players: func() []Player { return f.online }}
	if reads {
		deps.Reads = &Reads{Characters: f.chars, Accounts: f.accs, Silk: f.accs, StorageGold: f.accs, ChestSizes: f.accs,
			Bag: f.bag, Avatars: avatars, Warehouse: warehouse, COSBags: cosBags, GuildChest: chest, Equipment: eq, COS: coss,
			SkillPoints: skills, Jobs: jobStore, Guilds: guilds, GuildGold: gold, Items: ref,
			MagicOptions: magicopt.New([]*magicopt.Row{{ID: opt923Str, Code: "MATTR_STR", Level: 1}}),
			Live:         func(id int64) (LiveCharacter, bool) { lv, ok := f.live[id]; return lv, ok }}
		// Round 921's routes with their hooks, as cmd/server wires them, so
		// the capabilities list all eight groups on.
		game := &fakeGame921{online: map[string]string{"Aria": "alice"}, bags: map[string]int{}, claims: map[string]bool{},
			accounts: accID}
		deps.GM = &gm.Deps{Chars: f.chars, AccountLookup: f.accs, Punishments: f.accs, Silk: f.accs}
		deps.Message, deps.ServerName, deps.SilkChanged, deps.GiveItem = game.message, func() string { return "TestShard" }, game.silkChanged, game.give
	}
	if tweak != nil {
		tweak(f, &deps)
	}
	srv, err := New(Config{Tokens: tokens, Logger: logger}, deps, nil)
	must(t, err)
	f.srv = httptest.NewServer(srv.Handler())
	t.Cleanup(f.srv.Close)
	return f
}

// get sends a GET with the token and decodes the answer (an object).
func (f *fixture923) get(path string) (int, map[string]any) {
	f.t.Helper()
	code, raw := f.getRaw(path)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		f.t.Fatalf("GET %s: not a JSON object: %q", path, raw)
	}
	return code, m
}

func (f *fixture923) getRaw(path string) (int, []byte) {
	f.t.Helper()
	req, err := http.NewRequest(http.MethodGet, f.srv.URL+path, nil)
	must(f.t, err)
	req.Header.Set("Authorization", "Bearer "+secret906)
	resp, err := http.DefaultClient.Do(req)
	must(f.t, err)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func list(m map[string]any, key string) []map[string]any {
	var out []map[string]any
	for _, v := range m[key].([]any) {
		out = append(out, v.(map[string]any))
	}
	return out
}

// Capabilities: every group listed; this build's reads on; a group turned
// off by the setting answers 403 on each of its routes and reads false,
// the others still answer; an unknown group name is refused; and without
// the stores the reads are off (false, 503).
func TestControl923Capabilities(t *testing.T) {
	f := newFixture923(t, true)
	code, m := f.get("/v1/capabilities")
	routes, _ := m["routes"].(map[string]any)
	if code != 200 || len(routes) != len(routeGroups) {
		t.Fatalf("capabilities %d %v", code, m)
	}
	for _, g := range []string{"characters.read", "items.read", "storage.read", "guilds.read", "unions.read"} {
		if routes[g] != true {
			t.Errorf("%s: %v", g, routes[g])
		}
	}
	// Round 921's groups: on, their routes and hooks being there.
	for _, g := range []string{"message", "silk", "items"} {
		if routes[g] != true {
			t.Errorf("round 921's %s: %v", g, routes[g])
		}
	}
	// Round 924's six write groups are listed too (false here: no hooks),
	// round 936's regions.read, round 949's ui.read and ui.write and round
	// 1181's characters.dress.
	if len(routes) != 18 {
		t.Errorf("%d groups, want 18: %v", len(routes), routes)
	}
	if _, err := settings.Update(func(s *settings.Settings) {
		s.ControlDisabledRoutes = settings.RouteList("characters.read", "STORAGE.read")
	}); err != nil {
		t.Fatal(err)
	}
	_, m = f.get("/v1/capabilities")
	routes = m["routes"].(map[string]any)
	if routes["characters.read"] != false || routes["storage.read"] != false || routes["items.read"] != true ||
		routes["guilds.read"] != true {
		t.Fatalf("after turning two off: %v", m)
	}
	if d := m["disabled"].([]any); len(d) != 2 || d[0] != "characters.read" || d[1] != "storage.read" {
		t.Fatalf("disabled %v", m["disabled"])
	}
	for _, p := range []string{"/v1/characters", "/v1/characters/Aria", "/v1/accounts/alice/storage", "/v1/guilds/Lions/storage"} {
		if code, m := f.get(p); code != 403 || errCode(m) != "disabled" || !strings.Contains(errMessage(m), "control_disabled_routes") {
			t.Errorf("%s: %d %v", p, code, m)
		}
	}
	if n := countMetric(t, "characters.read", "disabled"); n < 2 {
		t.Errorf("opensro_control_requests_total{characters.read,disabled} %v", n)
	}
	for _, p := range []string{"/v1/characters/Aria/items", "/v1/guilds/Lions", "/v1/unions"} {
		if code, _ := f.get(p); code != 200 {
			t.Errorf("%s (its group is on): %d", p, code)
		}
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList("characters.reed") }); err == nil ||
		!strings.Contains(err.Error(), "no such route group") {
		t.Fatalf("an unknown group: %v", err)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList() }); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.get("/v1/characters"); code != 200 {
		t.Fatalf("turned back on: %d", code)
	}
	// A round-921 group turned off: its POST answers 403 before anything
	// is read or granted, and the others stay on.
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList("silk") }); err != nil {
		t.Fatal(err)
	}
	_, m = f.get("/v1/capabilities")
	routes = m["routes"].(map[string]any)
	if routes["silk"] != false || routes["message"] != true || routes["items"] != true || routes["characters.read"] != true {
		t.Fatalf("silk off: %v", m)
	}
	req, err := http.NewRequest(http.MethodPost, f.srv.URL+"/v1/silk", strings.NewReader(`{"account":"alice","amount":5}`))
	must(t, err)
	req.Header.Set("Authorization", "Bearer "+secret906)
	resp, err := http.DefaultClient.Do(req)
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("POST /v1/silk with silk off: %d", resp.StatusCode)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.ControlDisabledRoutes = settings.RouteList() }); err != nil {
		t.Fatal(err)
	}

	bare := newFixture923(t, false)
	_, m = bare.get("/v1/capabilities")
	for _, g := range []string{"characters.read", "items.read", "storage.read", "guilds.read", "unions.read", "message", "silk", "items"} {
		if on := m["routes"].(map[string]any)[g]; on != false {
			t.Errorf("no stores or hooks: %s is %v", g, on)
		}
	}
	if code, m := bare.get("/v1/characters/Aria"); code != 503 || errCode(m) != "unavailable" {
		t.Fatalf("no stores: %d %v", code, m)
	}
}

// The search: a part of the name or the account's, without case, the
// names starting with it first; online and guild per row; paging with the
// total; the 400s.
func TestControl923CharacterSearch(t *testing.T) {
	f := newFixture923(t, true)
	code, m := f.get("/v1/characters?q=AR")
	if code != 200 || m["total"] != 2.0 || m["limit"] != 50.0 {
		t.Fatalf("q=AR: %d %v", code, m)
	}
	rows := list(m, "characters")
	// Aria by her name (a prefix), Cyra by her account (carol).
	if rows[0]["name"] != "Aria" || rows[1]["name"] != "Cyra" {
		t.Fatalf("order: %v", rows)
	}
	a := rows[0]
	g, _ := a["guild"].(map[string]any)
	if a["online"] != true || a["account"] != "alice" || a["level"] != 12.0 || a["race"] != "china" || g["name"] != "Lions" ||
		a["deleting"] != false {
		t.Fatalf("Aria's row: %v", a)
	}
	if rows[1]["online"] != false || rows[1]["guild"].(map[string]any)["name"] != "Lions" {
		t.Fatalf("Cyra's row: %v", rows[1])
	}
	_, m = f.get("/v1/characters?q=bram")
	if r := list(m, "characters"); len(r) != 1 || r[0]["guild"].(map[string]any)["name"] != "Tigers" {
		t.Fatalf("q=bram: %v", m)
	}
	_, m = f.get("/v1/characters?q=zzz")
	if m["total"] != 0.0 || len(m["characters"].([]any)) != 0 {
		t.Fatalf("no match: %v", m)
	}
	var seen []string
	for off := 0; off < 9; off += 3 {
		_, m := f.get("/v1/characters?q=pager&limit=3&offset=" + string(rune('0'+off)))
		if m["total"] != 7.0 {
			t.Fatalf("total %v", m["total"])
		}
		for _, r := range list(m, "characters") {
			seen = append(seen, r["name"].(string))
		}
	}
	if strings.Join(seen, ",") != "Pager1,Pager2,Pager3,Pager4,Pager5,Pager6,Pager7" {
		t.Fatalf("pages: %v", seen)
	}
	if _, m := f.get("/v1/characters?limit=500"); m["total"] != 10.0 || m["count"] != 10.0 {
		t.Fatalf("everyone: %v", m)
	}
	for _, q := range []string{"limit=0", "limit=501", "limit=x", "offset=-1", "offset=1000001", "who=1", "q=a&q=b",
		"q=" + strings.Repeat("a", 65)} {
		if code, m := f.get("/v1/characters?" + q); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("%s: %d %v", q, code, m)
		}
	}
}

// One character: online, the answer is the live one -- the position and
// MP the world holds, not the row's -- and says so; offline, the row, MP
// and the maxima null. The account's silk, the SP, the job, the guild and
// union. 404 and 400.
func TestControl923Character(t *testing.T) {
	f := newFixture923(t, true)
	code, m := f.get("/v1/characters/aria")
	if code != 200 || m["source"] != "live" || m["online"] != true || m["name"] != "Aria" || m["account"] != "alice" {
		t.Fatalf("Aria: %d %v", code, m)
	}
	if m["x"] != 111.5 || m["z"] != 222.25 || m["region"] != 25000.0 || m["mp"] != 50.0 {
		t.Fatalf("Aria is not shown where the world has her (the row says 10/20): %v", m)
	}
	if m["ref_obj_id"] != float64(f.row("Aria").RefObjID) || m["scale"] != float64(f.row("Aria").Scale) {
		t.Fatal("missing character appearance")
	}
	if m["level"] != 12.0 || m["exp"] != 345.0 || m["gold"] != float64(f.row("Aria").Gold) || m["stat_points"] != 3.0 || m["str"] != 30.0 ||
		m["int"] != 25.0 || m["sp"] != 77.0 || m["max_hp"] == nil || m["max_mp"] == nil {
		t.Fatalf("Aria's stats: %v", m)
	}
	if s := m["silk"].(map[string]any); s["silk"] != 100.0 || s["gift"] != 5.0 || s["point"] != 0.0 {
		t.Fatalf("silk %v", s)
	}
	if j := m["job"].(map[string]any); j["kind"] != "trader" || j["level"] != 3.0 || j["alias"] != "Seller" {
		t.Fatalf("job %v", j)
	}
	if g := m["guild"].(map[string]any); g["name"] != "Lions" || g["union_id"] != float64(f.union) {
		t.Fatalf("guild %v", g)
	}
	if nk := m["not_kept"].([]any); len(nk) != 2 {
		t.Fatalf("not_kept %v", nk)
	}
	// The world moves her; the next answer follows.
	f.live[f.ids["Aria"]] = LiveCharacter{Zone: "jangan", X: 300, Z: 400, Level: 13}
	if _, m := f.get("/v1/characters/Aria"); m["x"] != 300.0 || m["z"] != 400.0 || m["level"] != 13.0 || m["mp"] != m["max_mp"] {
		t.Fatalf("after a move: %v", m)
	}

	code, m = f.get("/v1/characters/Bram")
	if code != 200 || m["source"] != "stored" || m["online"] != false || m["x"] != 30.0 || m["z"] != 40.0 ||
		m["mp"] != nil || m["max_hp"] != nil || m["job"].(map[string]any)["kind"] != "none" {
		t.Fatalf("Bram: %d %v", code, m)
	}
	if m["guild"].(map[string]any)["name"] != "Tigers" {
		t.Fatalf("Bram's guild: %v", m["guild"])
	}
	if code, m := f.get("/v1/characters/Nobody"); code != 404 || errCode(m) != "not_found" {
		t.Fatalf("unknown: %d %v", code, m)
	}
	if code, _ := f.get("/v1/characters/Aria?full=1"); code != 400 {
		t.Fatalf("a parameter: %d", code)
	}
	if code, _ := f.get("/v1/characters/" + strings.Repeat("x", 65)); code != 400 {
		t.Fatalf("a long name: %d", code)
	}
}

// The items: the worn sword with its plus and blue option (raw and named),
// the job suit apart, the bag, the avatar, the pet and its bag.
func TestControl923Items(t *testing.T) {
	f := newFixture923(t, true)
	code, m := f.get("/v1/characters/Aria/items")
	if code != 200 || m["source"] != "live" {
		t.Fatalf("%d %v", code, m)
	}
	eq := list(m, "equipment")
	if len(eq) != 1 || eq[0]["slot_name"] != "weapon" || eq[0]["code"] != "ITEM_TEST_SWORD" || eq[0]["plus"] != 7.0 ||
		eq[0]["adv_plus"] != 2.0 || eq[0]["durability"] != 40.0 || eq[0]["count"] != 1.0 {
		t.Fatalf("equipment %v", eq)
	}
	if m["bag_size"] != float64(f.bag.Capacity()) || eq[0]["model_item_id"] != 12347.0 || eq[0]["variance"] != "123" {
		t.Fatalf("item appearance or capacity %v", m)
	}
	if sockets := list(eq[0], "sockets"); len(sockets) != 2 || sockets[0]["slot"] != 1.0 || sockets[0]["option"] != 0.0 || sockets[1]["stone"] != 789.0 || sockets[1]["level"] != 3.0 || sockets[1]["option"] != 456.0 {
		t.Fatalf("sockets %v", sockets)
	}
	mo := eq[0]["magic_options"].([]any)[0].(map[string]any)
	if mo["id"] != float64(opt923Str) || mo["value"] != 3.0 || mo["code"] != "MATTR_STR" {
		t.Fatalf("blue option %v", mo)
	}
	if js := list(m, "job_slot"); len(js) != 1 || js[0]["slot"] != 8.0 || js[0]["code"] != "ITEM_TEST_SUIT" {
		t.Fatalf("job slot %v", js)
	}
	inv := list(m, "inventory")
	if len(inv) != 2 || inv[0]["code"] != "ITEM_TEST_POTION" || inv[0]["count"] != 20.0 || inv[0]["durability"] != nil {
		t.Fatalf("bag %v", inv)
	}
	if av := list(m, "avatar"); len(av) != 1 || av[0]["code"] != "ITEM_TEST_HAT" {
		t.Fatalf("avatar %v", av)
	}
	pets := list(m, "pets")
	if len(pets) != 1 || pets[0]["name"] != "Wolfie" || pets[0]["bag_size"] != 4.0 || pets[0]["alive"] != true ||
		pets[0]["summon_slot"] != inv[1]["slot"] {
		t.Fatalf("pets %v", pets)
	}
	if pi := pets[0]["items"].([]any); len(pi) != 1 || pi[0].(map[string]any)["count"] != 5.0 {
		t.Fatalf("pet bag %v", pi)
	}
	if code, m := f.get("/v1/characters/Bram/items"); code != 200 || m["source"] != "stored" || len(m["inventory"].([]any)) != 0 {
		t.Fatalf("Bram: %d %v", code, m)
	}
	if code, _ := f.get("/v1/characters/Nobody/items"); code != 404 {
		t.Fatalf("unknown: %d", code)
	}
}

// The storage: the account's warehouse and gold (by the account's name);
// the guild's (by id or name), its gold and size.
func TestControl923Storage(t *testing.T) {
	f := newFixture923(t, true)
	code, m := f.get("/v1/accounts/alice/storage")
	if code != 200 || m["gold"] != 500.0 || m["size"] != 150.0 || m["account"] != "alice" {
		t.Fatalf("alice: %d %v", code, m)
	}
	if it := list(m, "items"); len(it) != 1 || it[0]["count"] != 3.0 || it[0]["code"] != "ITEM_TEST_POTION" {
		t.Fatalf("alice's items %v", it)
	}
	if code, m := f.get("/v1/accounts/bob/storage"); code != 200 || m["gold"] != 0.0 || len(m["items"].([]any)) != 0 {
		t.Fatalf("bob: %d %v", code, m)
	}
	if code, m := f.get("/v1/accounts/nobody/storage"); code != 404 || errCode(m) != "not_found" {
		t.Fatalf("unknown account: %d %v", code, m)
	}
	for _, key := range []string{"Lions", "lions", jsonInt(f.ids["Lions"])} {
		code, m := f.get("/v1/guilds/" + key + "/storage")
		if code != 200 || m["gold"] != 9999.0 || m["guild"] != "Lions" || len(m["items"].([]any)) != 1 {
			t.Fatalf("guild storage by %s: %d %v", key, code, m)
		}
	}
	if code, _ := f.get("/v1/guilds/Nobody/storage"); code != 404 {
		t.Fatalf("unknown guild: %d", code)
	}
}

func jsonInt(n int64) string { b, _ := json.Marshal(n); return string(b) }

// Guilds and unions: the list, one guild's members (role, level, online),
// notice, union and storage gold; the unions and the leading guild.
func TestControl923GuildsAndUnions(t *testing.T) {
	f := newFixture923(t, true)
	code, m := f.get("/v1/guilds")
	if code != 200 || m["total"] != 2.0 {
		t.Fatalf("guilds %d %v", code, m)
	}
	gs := list(m, "guilds")
	if gs[0]["name"] != "Lions" || gs[0]["members"] != 2.0 || gs[0]["master"].(map[string]any)["name"] != "Aria" ||
		gs[0]["union_id"] != float64(f.union) || gs[0]["level"] != 1.0 {
		t.Fatalf("Lions' row %v", gs[0])
	}
	if _, m := f.get("/v1/guilds?q=TIG"); m["total"] != 1.0 {
		t.Fatalf("q=TIG %v", m)
	}
	code, m = f.get("/v1/guilds/Lions")
	if code != 200 || m["storage_gold"] != 9999.0 || m["notice"].(map[string]any)["body"] != "Tonight at nine" {
		t.Fatalf("Lions %d %v", code, m)
	}
	mem := list(m, "members")
	if len(mem) != 2 || mem[0]["name"] != "Aria" || mem[0]["role"] != "master" || mem[0]["online"] != true ||
		mem[0]["level"] != 12.0 || mem[1]["name"] != "Cyra" || mem[1]["role"] != "member" || mem[1]["online"] != false {
		t.Fatalf("members %v", mem)
	}
	un := m["union"].(map[string]any)
	if un["leader"].(map[string]any)["name"] != "Lions" || len(un["guilds"].([]any)) != 2 {
		t.Fatalf("union %v", un)
	}
	if code, m := f.get("/v1/guilds/" + jsonInt(f.ids["Tigers"])); code != 200 || m["name"] != "Tigers" {
		t.Fatalf("by id: %d %v", code, m)
	}
	for p, want := range map[string]int{"/v1/guilds/Nobody": 404, "/v1/guilds/999999": 404, "/v1/guilds/0": 400,
		"/v1/guilds?limit=0": 400, "/v1/unions/999": 404, "/v1/unions/abc": 400, "/v1/unions?x=1": 400} {
		if code, _ := f.get(p); code != want {
			t.Errorf("%s: %d, want %d", p, code, want)
		}
	}
	code, m = f.get("/v1/unions")
	if code != 200 || m["count"] != 1.0 {
		t.Fatalf("unions %d %v", code, m)
	}
	code, m = f.get("/v1/unions/" + jsonInt(f.union))
	if code != 200 || m["leader"].(map[string]any)["name"] != "Lions" {
		t.Fatalf("union %d %v", code, m)
	}
	ug := list(m, "guilds")
	if ug[0]["slot"] != 0.0 || ug[0]["name"] != "Lions" || ug[1]["name"] != "Tigers" {
		t.Fatalf("union guilds %v", ug)
	}
}

// forbiddenKey is a key no answer may carry: a secret, a hash, a PIN, a
// lock token.
var forbiddenKey = regexp.MustCompile(`(?i)pass|hash|secret|token|pin\b|^pin|lock|bearer|salt|ip$|^ip`)

// walk calls fn on every key of v, depth first.
func walk(v any, path string, fn func(path, key string, val any)) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			fn(path, k, val)
			walk(val, path+"."+k, fn)
		}
	case []any:
		for _, val := range x {
			walk(val, path+"[]", fn)
		}
	}
}

// No answer of any read carries a secret: no forbidden key anywhere in the
// JSON, no password text, no device id longer than a 12-hex tag; the token
// never reaches the log. And every read is counted and audited at DEBUG,
// never INFO.
func TestControl923NoSecretsAuditMetrics(t *testing.T) {
	f := newFixture923(t, true)
	paths := []string{"/v1/capabilities", "/v1/characters?q=a", "/v1/characters/Aria", "/v1/characters/Bram",
		"/v1/characters/Aria/items", "/v1/accounts/alice/storage", "/v1/guilds", "/v1/guilds/Lions", "/v1/guilds/Lions/storage",
		"/v1/unions", "/v1/unions/" + jsonInt(f.union)}
	longHex := regexp.MustCompile(`^[0-9a-f]{13,}$`)
	for _, p := range paths {
		code, raw := f.getRaw(p)
		if code != 200 {
			t.Fatalf("%s: %d %s", p, code, raw)
		}
		if strings.Contains(string(raw), "pw-alice") || strings.Contains(string(raw), "$2a$") {
			t.Errorf("%s: a password or a hash in the answer", p)
		}
		var v any
		must(t, json.Unmarshal(raw, &v))
		walk(v, p, func(path, key string, val any) {
			if forbiddenKey.MatchString(key) {
				t.Errorf("%s: forbidden key %s.%s", p, path, key)
			}
			if s, ok := val.(string); ok && longHex.MatchString(s) {
				t.Errorf("%s: %s.%s looks like a whole device id", p, path, key)
			}
		})
	}
	log := f.log.String()
	if strings.Contains(log, secret906) {
		t.Fatal("the token reached the log")
	}
	reads := 0
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "control API read") {
			reads++
			if !strings.Contains(line, "level=DEBUG") || !strings.Contains(line, "who=panel") {
				t.Errorf("a read's audit line: %s", line)
			}
		}
		if strings.Contains(line, "level=INFO") && strings.Contains(line, "control API") && !strings.Contains(line, "listening") {
			t.Errorf("a read logged at INFO: %s", line)
		}
	}
	if reads < len(paths)-1 {
		t.Errorf("%d read audit lines for %d reads:\n%s", reads, len(paths)-1, log)
	}
	for _, ep := range []string{"capabilities", "characters", "character", "character_items", "account_storage", "guilds", "guild",
		"guild_storage", "unions", "union"} {
		if n := countMetric(t, ep, "ok"); n < 1 {
			t.Errorf("opensro_control_requests_total{%s,ok} %v", ep, n)
		}
	}
	// A 404 counts as not_found, a 400 as bad_request.
	nf, br := countMetric(t, "character", "not_found"), countMetric(t, "character", "bad_request")
	if code, _ := f.get("/v1/characters/Nobody923"); code != 404 {
		t.Fatalf("unknown character: %d", code)
	}
	if code, _ := f.get("/v1/characters/Aria?x=1"); code != 400 {
		t.Fatalf("a parameter on a character: %d", code)
	}
	if n := countMetric(t, "character", "not_found"); n != nf+1 {
		t.Errorf("not_found %v, want %v", n, nf+1)
	}
	if n := countMetric(t, "character", "bad_request"); n != br+1 {
		t.Errorf("bad_request %v, want %v", n, br+1)
	}
}

// Reads change nothing: an account with a starting silk grant waiting is
// not given it by a read (Silk would give it), and a bag row as stored
// (no durability yet) is shown as it is and left so.
func TestControl923ReadsChangeNothing(t *testing.T) {
	f := newFixture923(t, true)
	f.accs.SetStartingSilk(1000)
	bob, err := f.accs.AccountByName(context.Background(), "bob")
	must(t, err)
	if _, m := f.get("/v1/characters/Bram"); m["silk"].(map[string]any)["silk"] != 0.0 {
		t.Fatalf("Bram's silk: %v", m["silk"])
	}
	if b, _ := f.accs.PeekSilk(context.Background(), bob.ID); b.Own != 0 {
		t.Fatalf("a read gave the starting silk: %+v", b)
	}
	before, err := f.bag.Peek(context.Background(), f.ids["Aria"])
	must(t, err)
	for i := 0; i < 2; i++ {
		f.get("/v1/characters/Aria/items")
	}
	after, err := f.bag.Peek(context.Background(), f.ids["Aria"])
	must(t, err)
	if len(before) != len(after) || before[0].Durability != after[0].Durability || after[0].Durability != -1 {
		t.Fatalf("the bag changed: %+v -> %+v", before, after)
	}
}

// Packed variance can exceed the exact integer range of browser numbers.
func TestItemVariancePrecision(t *testing.T) {
	v := &itemView{}
	slots := v.slots([]inventory.Slot{{Variance: 1<<57 + 3}})
	raw, err := json.Marshal(slots[0])
	must(t, err)
	var fields map[string]any
	must(t, json.Unmarshal(raw, &fields))
	if fields["variance"] != "144115188075855875" {
		t.Fatalf("variance %v", fields["variance"])
	}
}
