package session

// Round 1033: Legendary Roc on a live gateway -- the schedule, the mountain
// gate's rules and its key, the stones, the way out.

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
)

func TestRocTimes(t *testing.T) {
	at := func(day, h, m, s int) time.Time { return time.Date(2026, 12, day, h, m, s, 0, time.UTC) } // the 21st a Monday
	mon, err := ParseRocTimes("mon 15:30")
	if err != nil || len(mon) != 1 {
		t.Fatal(mon, err)
	}
	for _, c := range []struct {
		now  time.Time
		want bool
	}{{at(21, 15, 29, 59), false}, {at(21, 15, 30, 0), true}, {at(21, 15, 39, 59), true}, {at(21, 15, 40, 0), false}, {at(22, 15, 35, 0), false}, {at(28, 15, 35, 0), true}} {
		if _, in := rocOpening(mon, c.now); in != c.want {
			t.Errorf("%s: open %t, want %t", c.now, in, c.want)
		}
	}
	// A window over midnight belongs to the day it began.
	late, _ := ParseRocTimes("Monday 23:55:00, 20:30")
	if _, in := rocOpening(late, at(22, 0, 3, 0)); !in {
		t.Error("closed after midnight")
	}
	if _, in := rocOpening(late, at(23, 20, 31, 0)); !in {
		t.Error("closed at the daily hour")
	}
	for _, bad := range []string{"mon", "someday 10:00", "25:00", "mon 10:00 11:00"} {
		if _, err := ParseRocTimes(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if off, err := ParseRocTimes("off"); off != nil || err != nil {
		t.Error("off", off, err)
	}
}

const rocKeyID = 24164

// rocItems knows the key alone.
type rocItems struct{}

func (rocItems) GetItem(_ context.Context, id int64) (*refdata.Item, error) {
	return &refdata.Item{ID: id}, nil
}
func (rocItems) GetItemByCode(_ context.Context, code string) (*refdata.Item, error) {
	if code != gameworld.RocKeyItem {
		return nil, fmt.Errorf("no item %s", code)
	}
	return &refdata.Item{ID: rocKeyID, CodeName: code}, nil
}

func newRocRig(t *testing.T) (*gwRig, inventory.Store) {
	t.Helper()
	const points = "ID,Code,ObjectID,ZoneName,Region,X,Y,Z,Radius,Interaction7,Interaction9,WorldID\n" +
		"160,GATE_RC_MOUNTAIN_GATE,901,SN_M,23406,1382,4056,1558,300,0,0,1\n" +
		"162,GATE_RC_ROC_GATE,0,SN_R,26045,1027,-41,822,200,0,0,40\n"
	header := strings.SplitN(teleportLinksCSV, "\n", 2)[0]
	cols := strings.Split(header, ",")
	row := make([]string, len(cols))
	for i := range row {
		row[i] = "0"
	}
	row[0], row[1] = "160", "162"
	n := len(cols) - 15 // the five rule triples end the row
	copy(row[n:], []string{"4", fmt.Sprint(rocKeyID), "0", "5", "23973", "0", "1", "80", "102", "6", "0", "0"})
	tab, err := teleport.Read(strings.NewReader(points), strings.NewReader(header+"\n"+strings.Join(row, ",")+"\n"),
		strings.NewReader(teleportBuildingsCSV+"901,STORE_RC_TAHOMET_GATE,SN_G,23406,1382,4056,1558,xxx\n902,INS_QUEST_TELEPORT,SN_A,0,0,0,0,xxx\n"))
	if err != nil {
		t.Fatal(err)
	}
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		tabs[gameworld.TableWorld].Append("40", gameworld.RocTop, "1", "1", "150", "0", "0", "0", "17640000", "17640000", "xxx")
		for _, r := range []string{"26045", "26301"} {
			tabs[gameworld.TableRegion].Append("40", r)
		}
		tabs[gameworld.TableStartPos].Append("40", "26045", "1022", "-37", "796", "0")
	}
	gwRigExtra = func(rig *gwRig) []gateway.Handler {
		return []gateway.Handler{TeleportHandler(rig.chars, gameWorldDeps().Equipment, rig.hub, tab, nil, true, nil, nil)}
	}
	defer func() { gwRefExtra, gwRigExtra = nil, nil }()
	rig := newGWRig(t, nil, map[string]int{"Aria": 110, "Bela": 79})
	inv := inventory.NewMemStore(nil)
	items := rocItems{}
	InstallQuests(quest.NewCatalog(nil), QuestDeps{Store: quest.NewMemStore(), Chars: rig.chars, Inv: inv, Items: items, Hub: rig.hub, Parties: rig.parties})
	d := gameWorldDeps()
	d.SpawnActor = func(w *gameworld.World, code, zone string, x, y, z float64) (int64, bool) {
		rarity := 0
		if code == gameworld.RocCode {
			rarity = RarityUnique
		}
		return w.Monsters.SpawnSpecies(zone, combat.Species{Name: code, CodeName: code, RefObjID: 3000, Rarity: rarity}, x, y, z, 100, 1, 1, 0).ID, true
	}
	d.PillarSummon = func(w *gameworld.World, p combat.Monster) []int64 {
		return []int64{w.Monsters.SpawnSpecies(p.Zone, combat.Species{Name: "K", CodeName: "KNIGHT"}, p.X, p.Y, p.Z, 100, 1, 1, 0).ID}
	}
	SetGameWorldDeps(d)
	old := roc
	roc = &rocSummit{}
	t.Cleanup(func() {
		roc = old
		questRT.Store(nil)
		InstallDungeonEntries(nil)
		installStructureRefs(nil)
	})
	return rig, inv
}

func TestRocTrip(t *testing.T) {
	rig, inv := newRocRig(t)
	ctx := context.Background()
	roc.times, _ = ParseRocTimes("mon 15:30")
	_, bucket, pos, _, ok := teleportArrival(teleport.Point{Region: 23406, X: 1382, Y: 4056, Z: 1558, WorldID: 1})
	if !ok {
		t.Fatal("no mountain")
	}
	use := func(name string) *TeleportResult {
		t.Helper()
		if _, _, _, ok := rig.hub.ChangeZone(rig.players[name].sess, bucket, pos); !ok {
			t.Fatal("could not stand at the mountain gate")
		}
		rig.send(name, OpTeleportUse, clientTeleportUse(160, 162))
		res, err := DecodeTeleportResult(rig.until(name, OpTeleportResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	keys := func(name string) (n int) {
		slots, _ := inv.List(ctx, rig.players[name].charID)
		for _, s := range slots {
			n += s.Quantity
		}
		return n
	}
	monday := time.Date(2026, 12, 21, 15, 30, 0, 0, time.Local)
	aria := rig.players["Aria"]

	if r := use("Aria"); r.OK || r.Code != teleport.ErrRocItem {
		t.Fatalf("without the key: %+v", r)
	}
	for _, n := range []string{"Aria", "Bela"} {
		if err := inv.AddItem(ctx, rig.players[n].charID, rocKeyID, 1); err != nil {
			t.Fatal(err)
		}
	}
	if r := use("Bela"); r.OK || r.Code != teleport.ErrLevelRange {
		t.Fatalf("at level 79: %+v", r)
	}
	roc.tick(ctx, monday.Add(-time.Second))
	if r := use("Aria"); r.OK || !strings.Contains(r.Reason, "Mondays at 15:30") || keys("Aria") != 1 {
		t.Fatalf("before the hour: %+v, %d keys", r, keys("Aria"))
	}
	roc.tick(ctx, monday)
	w := roc.w
	if w == nil || w.Monsters.Count() != 8 {
		t.Fatal("the summit is not open with its eight stones")
	}
	if r := use("Aria"); !r.OK || keys("Aria") != 0 {
		t.Fatalf("with the key: %+v, %d keys left", r, keys("Aria"))
	}
	eventually(t, "Aria on the summit", func() bool { return len(w.Members()) == 1 })

	// Each stone brings its own monster; the fight waits for those too.
	for _, m := range w.Monsters.AppendAll(nil) {
		dead, _ := w.Monsters.Get(m.ID)
		w.Monsters.ApplyDamage(m.ID, 1<<30)
		noteMonsterKilled(w.Hub, rig.parties, nil, dead)
	}
	now := monday.Add(time.Minute)
	roc.tick(ctx, now)
	if roc.fight.Stage() != gameworld.RocStageStones || w.Monsters.Count() != 8 {
		t.Fatalf("stage %s with %d monsters", roc.fight.Stage(), w.Monsters.Count())
	}
	killAll(w, "KNIGHT")
	roc.tick(ctx, now)
	if roc.fight.Stage() != gameworld.RocStageWait {
		t.Fatalf("stage %s, want the wait", roc.fight.Stage())
	}
	roc.tick(ctx, now.Add(gameworld.RocWait))
	if got := rig.until("Aria", OpScriptScene).Data; !bytes.Equal(got, EncodeScene("roc_entrance", 42*time.Second)) {
		t.Fatalf("the scene's message % x", got)
	}
	arrivals.Lock()
	safe := arrivals.byChar[aria.charID]
	arrivals.Unlock()
	if safe == nil || time.Until(safe.until) < 40*time.Second {
		t.Fatal("she can be hurt during the scene")
	}
	if rocLayer() != nil {
		t.Fatal("the gate is still open")
	}
	now = now.Add(gameworld.RocWait + gameworld.RocScene)
	roc.tick(ctx, now)
	if killable := w.Monsters.Count(); killable != 1 {
		t.Fatalf("%d monsters, want Roc", killable)
	}
	// His frenzy after an hour.
	roc.tick(ctx, now.Add(gameworld.RocFrenzyAt+gameworld.RocFrenzyStep))
	id := roc.seen.ID
	if f := statusFX.monsterDealtFactor(id); f != 1.2 {
		t.Fatalf("he deals x%v after two growths, want 1.2", f)
	}
	if p := monsterBooks.ParamTotals(id)[buff.ParamPhysDefFlat]; p.Pct != 20 || p.Flat != 0 {
		t.Fatalf("defence %+v, want 20 %%", p)
	}
	killAll(w, gameworld.RocCode)
	roc.tick(ctx, now.Add(2*time.Hour))
	gs := gatesIn(w)
	if len(gs) != 1 {
		t.Fatalf("%d gates, want the way out", len(gs))
	}
	e, _ := w.Hub.EntityByCharacterID(aria.charID)
	if _, _, _, ok := w.Hub.ChangeZone(aria.sess, e.Zone, gs[0].pos); !ok {
		t.Fatal("could not stand at the way out")
	}
	if code := portalEntry(ctx, aria.sess, gs[0].UID, 0, nil); code != 0 {
		t.Fatalf("the way out refused %#x", code)
	}
	if back, ok := rig.hub.EntityByCharacterID(aria.charID); !ok || back.Zone != bucket {
		t.Fatalf("not back at the mountain: %+v %t", back, ok)
	}
	roc.tick(ctx, now.Add(3*time.Hour))
	eventually(t, "the summit closed", w.Closed)
}

// The key's quest counts a kill for everyone of the party near it.
func TestRocKeyQuestCountsForTheParty(t *testing.T) {
	q := &quest.Quest{ID: 96, Code: "QNO_RM_MEETROC_6", DivideType: 4, CompleteNPCs: []string{"NPC"},
		Missions: []quest.Mission{{Type: quest.MissionKillMonster, Targets: []string{"MOB_QT"}, Count: 1}}}
	rig := newGWRig(t, nil, map[string]int{"Aria": 90, "Bela": 90, "Cato": 90})
	InstallQuests(quest.NewCatalog([]*quest.Quest{q}), QuestDeps{Store: quest.NewMemStore(), Chars: rig.chars, Hub: rig.hub, Parties: rig.parties})
	t.Cleanup(func() { questRT.Store(nil) })
	rt, ctx := questRT.Load(), context.Background()
	a, b, c := rig.players["Aria"], rig.players["Bela"], rig.players["Cato"]
	if _, err := rig.parties.Form(party.Member{CharacterID: a.charID}, party.Member{CharacterID: b.charID}, 0); err != nil {
		t.Fatal(err)
	}
	done := func(p *gwPlayer) bool {
		ql, err := rt.logOf(ctx, p.charID)
		if err != nil {
			t.Fatal(err)
		}
		return ql.log[96] != nil && ql.log[96].Status == quest.StatusAchievedButNotPaid
	}
	for _, p := range []*gwPlayer{a, b, c} {
		ql, err := rt.logOf(ctx, p.charID)
		if err != nil {
			t.Fatal(err)
		}
		ql.log[96] = &quest.State{QuestID: 96, Status: quest.StatusAchieving, Counts: []int{0}}
	}
	e, _ := rig.hub.EntityByCharacterID(a.charID)
	mob := combat.Monster{ID: 5, CodeName: "MOB_QT", Zone: e.Zone, X: e.Pos.X, Z: e.Pos.Z}
	questOnKill(ctx, a.sess, a.charID, mob)
	if !done(a) || !done(b) || done(c) {
		t.Fatalf("killer %t, party %t, stranger %t; want true, true, false", done(a), done(b), done(c))
	}
}
