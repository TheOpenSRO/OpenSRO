package main

// -mode gameworlds (round 869, docs/protocol/game_worlds.md 14 item 1): the
// game worlds' reference tables into one directory of CSVs, one per table,
// named after the database table (<table>.csv), which
// internal/gameworld.LoadDir reads.
//
// Two kinds of input, mixed freely:
//   - the operator's dumps of the shard database's tables (_RefGame_World,
//     _RefGame_World_Config, _RefGameWorldGroup, _RefGameWorldGroup_Config,
//     _RefGameWorldBindGameWorldGroup, _RefInstance_World_Region,
//     _RefInstance_World_Start_Pos, _RefEventZone and every _RefTrigger*
//     table), each file named after its table (any extension), in whatever
//     shape a SQL console or a CSV export writes (internal/reftable);
//   - the client's own copies (Media.pk2): gameworlddata.txt,
//     gameworldconfigdata.txt and eventzonedata.txt, used for their table
//     only when no dump of it is given. The client's world rows carry no
//     duration, empty-close time or entry/leave types (READ
//     RefParse_gameworlddata c:0x753400: u16, str, u8, u16, u16, str), so a
//     world table from the client alone has no lifecycle timers.
//
//   - (round 870) the client's navmesh\objectstring.ifo (Data.pk2): its named
//     positions, written as objectstring.csv -- where the trigger doors
//     (the OBJECT event zones) stand (internal/gameworld zoneplace.go).
//
//   - (round 1058) the client's characterdata parts: their rows of TypeID
//     1/2/5, the fortresses' structures, written as fortressstructures.csv; its
//     siegefortressbattlerank.txt, written as fortressranks.csv; (round 1063)
//     its siegefortressitemforge.txt, written as fortressforge.csv; (round
//     1064) the rows of TypeID 1/2/4, the guilds' flags, among the structures,
//     and their called guards, written as fortressguards.csv, their names from
//     textdata_object.txt; (round 1067) refsiegeblessbuff.txt and
//     refsiegedungeon.txt, written as fortressblessings.csv and
//     fortresscaves.csv.
//
// Nothing else is read; the region, start-position, group and trigger tables
// exist only in the server's database.

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

// clientGameWorldFiles maps a client file to the table it stands in for and
// the columns its fields are, in order.
var clientGameWorldFiles = map[string]struct {
	table   string
	columns []string
}{
	"gameworlddata.txt": {gameworld.TableWorld, []string{"ID", "WorldCodeName128", "Type", "WorldMaxCount",
		"WorldMaxUserCount", "ConfigGroupCodeName128"}},
	"gameworldconfigdata.txt": {gameworld.TableWorldConfig, []string{"GroupCodeName128", "ValueCodeName128", "Type", "Value"}},
	"eventzonedata.txt": {gameworld.TableEventZone, []string{"Service", "ID", "ZoneName", "EventName", "Param1", "Param2",
		"Param3", "Param4", "Param5", "strParam1", "strParam2", "strParam3", "strParam4", "strParam5"}},
}

func exportGameWorlds(out string, paths []string) error {
	if out == "" || out == "-" {
		return fmt.Errorf("-mode gameworlds writes a directory: -out must name it")
	}
	if len(paths) == 0 {
		return fmt.Errorf("-mode gameworlds needs the table dumps and/or the client's gameworlddata.txt")
	}
	known := map[string]string{}
	for _, n := range gameworld.TableNames() {
		known[strings.ToLower(n)] = n
	}
	dumps := map[string]*reftable.Table{}
	guards := species.NewExporter()
	guards.Keep = isFortressGuard
	var names species.ObjectNames
	client := map[string]*reftable.Table{}
	for _, p := range paths {
		base := filepath.Base(p)
		if strings.EqualFold(base, "objectstring.ifo") {
			pts, err := readObjectStrings(p)
			if err != nil {
				return err
			}
			t := reftable.New(gameworld.ObjectStringColumns...)
			for _, o := range pts {
				t.Append(strconv.Itoa(o.region), fmtFloat(o.x), fmtFloat(o.y), fmtFloat(o.z), fmtFloat(o.yaw), o.name)
			}
			dumps[gameworld.TableObjectString] = t
			continue
		}
		if strings.HasPrefix(strings.ToLower(base), "characterdata") {
			rows, err := readTable(p)
			if err != nil {
				return fmt.Errorf("reading %s: %w", p, err)
			}
			appendFortressStructures(dumps, rows)
			for _, r := range rows {
				guards.Add(r)
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(base), "textdata_object") {
			rows, err := readTable(p)
			if err != nil {
				return fmt.Errorf("reading %s: %w", p, err)
			}
			names = species.ParseObjectNames(rows)
			continue
		}
		if strings.EqualFold(base, "siegestructupgradedata.txt") {
			rows, err := readTable(p)
			if err != nil {
				return fmt.Errorf("reading %s: %w", p, err)
			}
			appendFortressUpgrades(dumps, rows)
			continue
		}
		if strings.EqualFold(base, "siegefortressitemforge.txt") {
			rows, err := readTable(p)
			if err != nil {
				return fmt.Errorf("reading %s: %w", p, err)
			}
			appendFortressForge(dumps, rows)
			continue
		}
		if t, ok := fortressServiceFiles[strings.ToLower(base)]; ok {
			rows, err := readTable(p)
			if err != nil {
				return fmt.Errorf("reading %s: %w", p, err)
			}
			dumps[t.table] = inService(rows, t.columns)
			continue
		}
		if strings.EqualFold(base, "siegefortressbattlerank.txt") {
			rows, err := readTable(p)
			if err != nil {
				return fmt.Errorf("reading %s: %w", p, err)
			}
			appendFortressRanks(dumps, rows)
			continue
		}
		if spec, ok := clientGameWorldFiles[strings.ToLower(base)]; ok {
			rows, err := readTable(p)
			if err != nil {
				return fmt.Errorf("reading %s: %w", p, err)
			}
			t := reftable.New(spec.columns...)
			for _, r := range rows {
				for j := range r {
					r[j] = strings.TrimSpace(r[j])
				}
				t.Append(r...)
			}
			client[spec.table] = t
			continue
		}
		name := strings.TrimSuffix(base, filepath.Ext(base))
		table, ok := known[strings.ToLower(name)]
		if !ok {
			return fmt.Errorf("%s: not a game-world table (want one of %s, or a client file %s)", p,
				strings.Join(gameworld.TableNames(), ", "), "gameworlddata.txt / gameworldconfigdata.txt / eventzonedata.txt")
		}
		t, err := reftable.ReadFile(p)
		if err != nil {
			return err
		}
		dumps[table] = t
	}
	for table, t := range client {
		if dumps[table] == nil {
			dumps[table] = t
		}
	}
	if dumps[gameworld.TableWorld] == nil {
		return fmt.Errorf("-mode gameworlds needs %s (a dump or the client's gameworlddata.txt)", gameworld.TableWorld)
	}
	// The set must load: a dump the loader cannot join is refused here, not
	// at the server's boot.
	ref, err := gameworld.Build(func(n string) *reftable.Table { return dumps[n] })
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for table, t := range dumps {
		f, err := os.Create(filepath.Join(out, table+".csv"))
		if err != nil {
			return err
		}
		if err := t.WriteCSV(f); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	if err := writeFortressGuards(filepath.Join(out, gameworld.FortressGuardsFile), guards, names); err != nil {
		return err
	}
	instanced, triggers := 0, 0
	for _, w := range ref.Worlds {
		if w.Instanced() {
			instanced++
		}
	}
	if ref.Triggers != nil {
		triggers = len(ref.Triggers.Triggers)
	}
	fmt.Fprintf(os.Stderr, "export-refdata: wrote %d tables to %s: %d worlds (%d instanced), %d groups, %d event zones (%d placed), %d triggers\n",
		len(dumps), out, len(ref.Worlds), instanced, len(ref.Groups), len(ref.EventZones), len(ref.ZonePlaces), triggers)
	return nil
}

// isFortressGuard keeps the guards of a fortress's guild: TypeID 1/2/4/3, which
// tablets call, and the COS_GUARD ones of 1/2/4/1 and 1/2/4/4, posted in peace.
func isFortressGuard(cols []string) bool {
	if len(cols) <= 12 || strings.TrimSpace(cols[9]) != "1" || strings.TrimSpace(cols[10]) != "2" || strings.TrimSpace(cols[11]) != "4" {
		return false
	}
	t4 := strings.TrimSpace(cols[12])
	return t4 == "3" || (t4 == "1" || t4 == "4") && strings.HasPrefix(strings.TrimSpace(cols[2]), "COS_GUARD_")
}

func writeFortressGuards(path string, ex *species.Exporter, names species.ObjectNames) error {
	recs, st := ex.Records(nil, names)
	if st.Monsters == 0 {
		return nil
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	err = errors.Join(w.Write(species.CSVColumns), w.WriteAll(recs))
	return errors.Join(err, f.Close())
}

// appendFortressStructures files the 1/2/5 rows of a characterdata part, and the
// guilds' flags, 1/2/4/2, as kind siege.Flag.
func appendFortressStructures(dumps map[string]*reftable.Table, rows [][]string) {
	col := func(r []string, i int) string {
		if i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i])
	}
	for _, r := range rows {
		if col(r, 9) != "1" || col(r, 10) != "2" {
			continue
		}
		kind := col(r, 12)
		if flag := col(r, 11) == "4" && kind == "2"; flag {
			kind = strconv.Itoa(int(siege.Flag))
		} else if col(r, 11) != "5" {
			continue
		}
		t := dumps[gameworld.TableFortressStructures]
		if t == nil {
			t = reftable.New(gameworld.FortressStructureColumns...)
			dumps[gameworld.TableFortressStructures] = t
		}
		t.Append(col(r, 1), col(r, 2), kind, col(r, 59), col(r, 27), col(r, 33), col(r, FortressGoldColumn), col(r, FortressGoldColumn+1), col(r, FortressGoldColumn+2), col(r, species.ColSkills))
	}
}

// FortressGoldColumn is characterdata's first of an upgrade's gold, guild
// points and minutes (Except_1 to 3).
const FortressGoldColumn = 94

// appendFortressUpgrades files which structure upgrades to which.
func appendFortressUpgrades(dumps map[string]*reftable.Table, rows [][]string) {
	t := reftable.New(gameworld.FortressUpgradeColumns...)
	for _, r := range rows {
		if len(r) < 7 || strings.TrimSpace(r[0]) != "1" {
			continue
		}
		out := []string{strings.TrimSpace(r[1])}
		for _, up := range r[3:7] {
			if up = strings.TrimSpace(up); up == "xxx" {
				up = ""
			}
			out = append(out, up)
		}
		t.Append(out...)
	}
	dumps[gameworld.TableFortressUpgrades] = t
}

// appendFortressRanks files the battle ranks in service.
func appendFortressRanks(dumps map[string]*reftable.Table, rows [][]string) {
	t := reftable.New(gameworld.FortressRankColumns...)
	for _, r := range rows {
		if len(r) >= 5 && strings.TrimSpace(r[0]) == "1" {
			t.Append(strings.TrimSpace(r[1]), strings.TrimSpace(r[3]), strings.TrimSpace(r[4]))
		}
	}
	dumps[gameworld.TableFortressRanks] = t
}

// appendFortressForge takes siegefortressitemforge's rows in service: service,
// fortress, item, gold, guild points, minutes.
func appendFortressForge(dumps map[string]*reftable.Table, rows [][]string) {
	dumps[gameworld.TableFortressForge] = inService(rows, gameworld.FortressForgeColumns)
}

// fortressServiceFiles are the client's tables of the blessings (service, id,
// fortress, skill, gold, guild points) and of the caves (service, fortress,
// world, most in a day, gold, guild points).
var fortressServiceFiles = map[string]struct {
	table   string
	columns []string
}{
	"refsiegeblessbuff.txt": {gameworld.TableFortressBlessings, gameworld.FortressBlessingColumns},
	"refsiegedungeon.txt":   {gameworld.TableFortressCaves, gameworld.FortressCaveColumns},
}

// inService is the rows whose first column is 1, without it.
func inService(rows [][]string, columns []string) *reftable.Table {
	t := reftable.New(columns...)
	for _, r := range rows {
		if len(r) > len(columns) && strings.TrimSpace(r[0]) == "1" {
			out := make([]string, len(columns))
			for i := range out {
				out[i] = strings.TrimSpace(r[i+1])
			}
			t.Append(out...)
		}
	}
	return t
}

// fmtFloat writes a float32's value exactly enough to read it back.
func fmtFloat(f float64) string { return strconv.FormatFloat(f, 'g', -1, 32) }
