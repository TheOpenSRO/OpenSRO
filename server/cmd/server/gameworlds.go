package main

// The game worlds (round 869, docs/protocol/game_worlds.md 14): the
// reference data (-gameworld-dir, cmd/export-refdata -mode gameworlds), the
// process's world manager with the open world attached as world 1 layer 1,
// and each instance's build -- its nests from the nest DB's hives of its
// world (dormant nests kept, no respawn where the row says so) and its NPCs
// (the NPC nests: the exit and recall NPCs).

import (
	"context"
	"log/slog"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/spawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trigger"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// gameWorldBuild is what an instance's build reads.
type gameWorldBuild struct {
	logger *slog.Logger
	db     *nest.DB
	table  *species.Table
	lookup species.SkillLookup
	npcs   npcspawn.Table
	// rows are the npcpos rows of NPCs (npcRows).
	rows []npcspawn.Row
}

// installGameWorlds loads the game-world data and installs the manager. nil
// when dir is empty: the open world alone, as before round 869.
func installGameWorlds(logger *slog.Logger, wc *worldCluster, dir, npcsCSV string, pillars bool, stores map[string]bool, hub *world.Hub, monsters *combat.Hub, ground *grounditem.Hub,
	db *nest.DB, table *species.Table, lookup species.SkillLookup, placements spawn.Table, deps session.GameWorldDeps) *gameworld.Manager {
	if dir == "" {
		logger.Info("no game-world data (-gameworld-dir / OPENSRO_GAMEWORLD_DIR): the open world only, no instances")
		return nil
	}
	ref, err := gameworld.LoadDir(dir)
	if err != nil {
		logger.Error("loading the game-world data", "dir", dir, "err", err)
		os.Exit(1)
	}
	if !pillars {
		logger.Info("dimension pillars are off", "triggers", ref.StopPillars())
	}
	b := &gameWorldBuild{logger: logger, db: db, table: table, lookup: lookup}
	if npcsCSV != "" {
		if t, err := npcspawn.LoadCSV(npcsCSV); err == nil {
			b.npcs = t
			markShops(b.npcs, stores)
			b.rows = npcRows(placements, table, t)
		}
	}
	hooks := session.SessionWorldHooks()
	open := hooks.Open
	hooks.Open = func(w *gameworld.World) {
		if open != nil {
			open(w)
		}
		b.build(w)
	}
	reg, host := wc.managerConfig()
	mgr := gameworld.NewManager(gameworld.ManagerConfig{Ref: ref, Hooks: hooks, Logger: logger, Registry: reg, Host: host})
	if wc != nil {
		// Round 869 lane W2: a new instance goes to the least-loaded host.
		mgr.SetPlacer(session.NewClusterPlacer(version))
	}
	mgr.AttachOpenWorld(hub, monsters, ground)
	deps.Spawn = b.spawn
	deps.SpawnActor = b.spawnActor
	deps.NameKey = func(code string) string {
		if b.table == nil {
			return ""
		}
		row, _ := b.table.ByCode(code)
		return row.NameKey
	}
	deps.NPCAt = b.npcAt
	deps.PillarSummon = b.pillarSummon
	deps.ArenaMonster = b.arenaMonster
	session.SetGameWorldDeps(deps)
	session.SetGameWorlds(mgr)
	instanced, triggers := 0, 0
	for _, w := range ref.Worlds {
		if w.Instanced() {
			instanced++
		}
	}
	if ref.Triggers != nil {
		triggers = len(ref.Triggers.Triggers)
	}
	logger.Info("game worlds loaded", "dir", dir, "worlds", len(ref.Worlds), "instanced", instanced, "groups", len(ref.Groups),
		"triggers", triggers, "world1_triggers", len(ref.Triggers.ForWorld(1)), "nest_db", db != nil, "species", table != nil)
	return mgr
}

// build files an instance's nests and NPCs: every nest of a hive whose
// GameWorldID is the instance's world (READ CreateHivesForWorld s:0x54b8d0;
// the layer's Init hatches its own copy, s:0x5f28f0).
func (b *gameWorldBuild) build(w *gameworld.World) {
	if b.db == nil {
		b.logger.Warn("instance opened without a nest DB (-nest-db-dir): no monsters", "world", w.ID.String())
		return
	}
	rs := &respawnScheduler{monsters: w.Monsters, logger: b.logger, quiet: true}
	hiveOf := map[*nest.Slot]int64{}
	rs.sched = nest.NewScheduler(rand.New(rand.NewSource(time.Now().UnixNano()^int64(w.Key))),
		func(sl *nest.Slot, roll nest.HatchRoll, dx, dz float64) (int64, bool, bool) {
			id, ok, failed := rs.hatch(sl, roll, dx, dz)
			if ok {
				if m, alive := w.Monsters.Get(id); alive {
					w.NoteHatched(id, trigger.Monster{Hive: hiveOf[sl], Code: m.CodeName, Rarity: m.Rarity, Level: m.Level})
					// Announced as the field's uniques are, unless the
					// world keeps them out (round 1174).
					session.AnnounceUniqueSpawn(w.Hub, m, true)
				}
			}
			return id, ok, failed
		})
	w.SetNests(rs.sched)
	hives := map[int64]*nest.Hive{}
	var npcs []npcspawn.NPC
	slots, dormant, missing := 0, 0, 0
	for _, n := range b.db.Nests {
		h := b.db.Hives[n.HiveID]
		if h == nil || h.WorldID != int(w.ID.World) {
			continue
		}
		tac := b.db.Tactics[n.TacticsID]
		if tac == nil {
			missing++
			continue
		}
		row, isMonster := species.Row{}, false
		if b.table != nil {
			row, isMonster = b.table.ByID(tac.ObjID)
		}
		if !isMonster {
			if npc, ok := b.npcOf(n, tac.ObjID); ok {
				npcs = append(npcs, npc)
			} else {
				missing++
			}
			continue
		}
		if w.Ref.Config.ServiceLevelCap && row.Level > gameworld.MaxServiceLevel {
			continue
		}
		spec, _ := specFromRow(monsterSpec{}, row, b.lookup)
		bucket, pos, ok := session.InstancePlace(w, uint16(n.Region), n.X, n.Y, n.Z)
		if !ok {
			missing++
			continue
		}
		spec.Zone, spec.X, spec.Z = bucket, pos.X, pos.Z
		data := hatchDataOf(spec)
		// The nest's own height: a dungeon's floors stack (round 773), and
		// its hatches walk from it over its rooms (round 1045); a
		// field nest of an instance stands its hatches on the surface its
		// walk from the nest ends on (round 879: the Wrecked Ship's decks
		// stand ~1,000 over the sea floor's terrain, and a height of 0 put
		// every standing body there in the client).
		data.homeY = pos.Y
		if data.footing = !worldmap.IsDungeonRegion(n.Region); !data.footing {
			if y, ok := session.FieldNestHeight(bucket, pos.X, pos.Y, pos.Z); ok {
				data.homeY, data.footing = y, true
			}
		}
		data.tactics = combatTactics(tac, float64(n.Radius))
		b.applyBossAI(data, row, tac)
		hasChampion := tac.ChampionTacticsID != 0
		if hasChampion {
			data.champion = combatTactics(b.db.Tactics[tac.ChampionTacticsID], float64(n.Radius))
		}
		sl := &nest.Slot{ID: n.ID, Cap: n.MaxCount, Respawn: n.Respawn != 0, Active: n.Type == 0, Budget: n.MaxCount,
			DelayMin: n.DelayMin, DelayMax: n.DelayMax, GenerateRadius: float64(n.GenerateRadius),
			Input: nest.HatchInput{Rarity: row.Rarity, TypeID4: row.TypeID4, HasChampionTactics: hasChampion, ChampionPct: n.ChampionPct},
			Level: row.Level, Data: data}
		if h.OverwriteMax > 0 {
			rt := hives[h.ID]
			if rt == nil {
				rt = &nest.Hive{ID: h.ID, TotalCap: h.OverwriteMax}
				hives[h.ID] = rt
			}
			sl.Hive = rt
		}
		if n.Type != 0 {
			dormant++
		}
		hiveOf[sl] = n.HiveID
		w.AddNest(sl, n.HiveID)
		slots++
	}
	npcs = append(npcs, b.unnested(w.Ref, npcs)...)
	placed := session.SetInstanceNPCs(w, npcs, b.logger)
	b.logger.Info("instance built", "world", w.ID.String(), "code", w.Ref.Code, "nests", slots, "dormant", dormant,
		"npcs", placed, "unplaced", missing, "triggers", len(w.Mgr().Ref().Triggers.ForWorld(int(w.ID.World))))
}

// applyBossAI gives a unique of an instance -- hatched from a nest, as Seth is,
// or loaded by a script, as Haroeris is -- the skills, triggers and shapes its
// tactics row files (round 1031, buildUniqueAI), as a field unique gets them
// from its rotation. Its lesser monsters keep their plain attack list.
func (b *gameWorldBuild) applyBossAI(d *hatchData, row species.Row, tac *nest.TacticsRow) {
	if tac == nil || row.Rarity != 3 || (nest.SummonKindFor(tac.ID) == nest.SummonNone && len(b.db.AISkills[tac.ID]) == 0) {
		return
	}
	minions := &minionCatalog{table: b.table, lookup: b.lookup, db: b.db, byID: map[int64]*combat.MinionSpec{}}
	applyUniqueAI(d, buildUniqueAI(row, tac, b.db, b.lookup, minions))
}

// npcOf is the NPC a nest places (the Forgotten World's NPCs are nests:
// forgotten_world.md 1), when the NPC table names its object.
func (b *gameWorldBuild) npcOf(n nest.NestRow, obj int64) (npcspawn.NPC, bool) {
	r, ok := b.npcs[obj]
	if !ok || r.Code == "" {
		return npcspawn.NPC{}, false
	}
	flags, ids := npcspawn.Interactions(r.Code, npcspawn.InteractionInputs{OwnsShop: r.Shop})
	return npcspawn.NPC{Record: npcspawn.Record{RefID: uint32(obj), UID: session.NextInstanceNPCUID(), Region: uint16(n.Region),
		X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z), Angle: n.Dir, Flags: flags, Interact: ids},
		Code: r.Code, Shop: r.Shop, Source: npcspawn.FromNest, NestID: n.ID}, true
}

// unnested is the NPCs npcpos stands on w's dungeon floors that no nest of w
// hatches there (have is what the nests gave): the open world's rule for such
// rows (npcspawn.Place, OURS), for a world of its own ground. On the shard's
// tables these are the Job Temple's two guild agents, whose quests decide who
// Anubis' and Isis' rooms open to. A field region is not looked at: quest
// instances stand on copies of the open world's, whose NPCs are not theirs.
func (b *gameWorldBuild) unnested(w *gameworld.WorldRef, have []npcspawn.NPC) (out []npcspawn.NPC) {
	own := map[uint16]bool{}
	for _, r := range w.Regions {
		own[r] = worldmap.IsDungeonRegion(int(r))
	}
rows:
	for _, r := range b.rows {
		if !own[uint16(r.Region)] {
			continue
		}
		for _, n := range have {
			if int64(n.RefID) == r.RefID && n.Region == uint16(r.Region) && math.Hypot(float64(n.X)-r.X, float64(n.Z)-r.Z) < npcspawn.NearRadius {
				continue rows
			}
		}
		if n, ok := b.npcOf(nest.NestRow{Region: r.Region, X: r.X, Y: r.Y, Z: r.Z}, r.RefID); ok {
			n.Source, n.NestID = npcspawn.FromNpcpos, 0
			out = append(out, n)
		}
	}
	return out
}

// npcAt is a trigger's NPC_LOAD (round 1039): the NPC of a codename at a
// region-local point.
func (b *gameWorldBuild) npcAt(code string, region uint16, x, y, z float64) (npcspawn.NPC, bool) {
	for id, r := range b.npcs {
		if strings.EqualFold(r.Code, code) {
			return b.npcOf(nest.NestRow{Region: int(region), X: x, Y: y, Z: z}, id)
		}
	}
	return npcspawn.NPC{}, false
}

// spawn is a trigger's LOAD_MONSTER: one monster of code at a point of the
// world (the species table's row, the stand-in stats a GM /spawn uses).
func (b *gameWorldBuild) spawn(w *gameworld.World, code, zone string, x, y, z float64) (int64, bool) {
	return b.spawnWith(w, code, zone, x, y, z, false)
}

// actorRoam is the roam radius of a scripted monster (INFERRED: its floors'
// own nest rows', 150).
const actorRoam = 150.0

// spawnActor is spawn for a layer's script (round 1025): the monster runs its
// species' own tactics row, as a hatched one does.
func (b *gameWorldBuild) spawnActor(w *gameworld.World, code, zone string, x, y, z float64) (int64, bool) {
	return b.spawnWith(w, code, zone, x, y, z, true)
}

func (b *gameWorldBuild) spawnWith(w *gameworld.World, code, zone string, x, y, z float64, tactics bool) (int64, bool) {
	if b.table == nil {
		return 0, false
	}
	row, ok := b.table.ByCode(code)
	if !ok {
		return 0, false
	}
	spec, _ := specFromRow(monsterSpec{}, row, b.lookup)
	spec.Zone, spec.X, spec.Z = zone, x, z
	d := hatchDataOf(spec)
	h := combat.Hatch{HomeX: x, HomeZ: z}
	if tactics && b.db != nil {
		tac := b.db.OwnTactics(row.ID)
		h.Tactics = combatTactics(tac, actorRoam)
		b.applyBossAI(d, row, tac)
	}
	hy := d.homeY
	// Round 879: inside an instance's field a loaded monster stands on the
	// surface nearest the point it is loaded at (the target player's), as a
	// hatch does, and carries that height.
	if w.ID.World != gameworld.OpenWorldID {
		hy, h.HasHeight = session.SurfaceNear(zone, x, y, z), true
	}
	m := w.Monsters.SpawnHatched(zone, d.species, x, hy, z, d.maxHP, d.defense, d.attack, d.gold, h)
	return m.ID, true
}

// pillarSummon is a dead dimension pillar's summon (round 869 lane W3,
// session/fgw_pillar.go): its species' summon skill ('ssou', the nest DB's
// _RefSkill rows) through the minion executor (nest.ExecuteSummon, READ
// s:0x596e50), each minion spawned around the pillar with its tuple's class
// clamped by level (READ, round 661's spawnMinions).
func (b *gameWorldBuild) pillarSummon(w *gameworld.World, pillar combat.Monster) []int64 {
	if b.table == nil || b.db == nil || b.db.Skills == nil {
		return nil
	}
	row, ok := b.table.ByID(pillar.RefObjID)
	if !ok {
		return nil
	}
	var tuples []nest.SummonTuple
	for _, sid := range row.Skills {
		if sk := b.db.Skills[sid]; sid != 0 && sk != nil && sk.Summon {
			tuples = sk.Tuples
			break
		}
	}
	if len(tuples) == 0 {
		return nil
	}
	minion := make([]species.Row, len(tuples))
	have := make([]bool, len(tuples))
	for i, t := range tuples {
		if t.RefObjID != 0 {
			minion[i], have[i] = b.table.ByID(t.RefObjID)
		}
	}
	bc := func(i int) int {
		if have[i] {
			return minion[i].BCRadius
		}
		return 0
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano() ^ pillar.ID))
	var ids []int64
	for _, p := range nest.ExecuteSummon(nest.RandDice(rng), tuples, pillar.BCRadius, bc) {
		if !have[p.Tuple] {
			continue
		}
		spec, _ := specFromRow(monsterSpec{}, minion[p.Tuple], b.lookup)
		spec.Rarity = nest.ClampClassByLevel(nest.Class(tuples[p.Tuple].Class), spec.Level).Rank()
		x, z := pillar.X+p.DX, pillar.Z+p.DZ
		spec.Zone, spec.X, spec.Z = pillar.Zone, x, z
		d := hatchDataOf(spec)
		h := combat.Hatch{HomeX: x, HomeZ: z}
		if gameworld.IsSealStone(pillar.CodeName) {
			// Round 1033: what Roc's stones bring hunts by its own tactics.
			h.Tactics, h.HasHeight = combatTactics(b.db.OwnTactics(minion[p.Tuple].ID), actorRoam), true
		}
		m := w.Monsters.SpawnHatched(pillar.Zone, d.species, x, pillar.Y, z, d.maxHP, d.defense, d.attack, d.gold, h)
		ids = append(ids, m.ID)
	}
	return ids
}

// fgwHoleRefs maps each world codename to the first (lowest id) hole item
// naming it in its Desc2 (round 869 lane W3).
func fgwHoleRefs(list func(context.Context) ([]*refdata.Item, error)) map[string]uint32 {
	out := map[string]uint32{}
	items, err := list(context.Background())
	if err != nil {
		return out
	}
	for _, it := range items {
		if !gameworld.IsHoleType(it.TypeID1, it.TypeID2, it.TypeID3, it.TypeID4) || it.Desc2 == "" {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(it.Desc2))
		if cur, ok := out[k]; !ok || uint32(it.ID) < cur {
			out[k] = uint32(it.ID)
		}
	}
	return out
}
