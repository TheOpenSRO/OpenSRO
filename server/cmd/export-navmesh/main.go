// Command export-navmesh copies the game's walkable surface out of a
// client's own archives into the directory the server's -navmesh-dir names
// (round 812): Data.pk2's navmesh\nv_*.nvm files as they are, and every
// object index entry's navigation mesh (internal/navmesh, the client's
// NavObjectSource rule) in objects.gob, and (round 879, with -media) every
// characterdata STRUCTURE_* row's model's navigation mesh by its codename in
// structures.gob -- the trigger doors, which no region lists. The archives are
// the user's; the output is never committed.
//
// Usage:
//
//	export-navmesh -archives DIR -out DIR
//	export-navmesh -data Data.pk2 [-map Map.pk2] [-media Media.pk2] -out DIR
package main

import (
	"encoding/gob"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/objidx"
)

func main() {
	archives := flag.String("archives", "", "client folder containing Data, Map and Media plus optional packs (mixed mode, no loose files)")
	dataPath := flag.String("data", "", "the client's Data.pk2")
	mapPath := flag.String("map", "", "the client's Map.pk2 (its object.ifo is the index the client resolves navmesh objects with; Data.pk2's navmesh\\object.ifo without it)")
	mediaPath := flag.String("media", "", "the client's Media.pk2 (its characterdata names the runtime structures' models: structures.gob)")
	out := flag.String("out", "", "the directory to write (created)")
	dungeonsOnly := flag.Bool("dungeons-only", false, "write only dungeons.gob (round 1042), leaving the rest of -out as it is")
	flag.Parse()
	if *out == "" || (*archives == "" && *dataPath == "") || (*archives != "" && (*dataPath != "" || *mediaPath != "" || *mapPath != "")) {
		flag.Usage()
		os.Exit(2)
	}
	var set *assetfs.FS
	var err error
	if *archives != "" {
		set, err = assetfs.Open(*archives, assetfs.Options{NoCustom: true, Strict: true})
		if err != nil {
			log.Fatal(err)
		}
		defer set.Close()
	}
	var singles []*assetfs.FS
	defer func() {
		for _, a := range singles {
			a.Close()
		}
	}()
	open := func(volume, path string) *assetfs.View {
		if set != nil {
			v, err := set.In(volume)
			if err != nil {
				log.Fatal(err)
			}
			return v
		}
		if path == "" {
			return nil
		}
		a, err := assetfs.OpenArchive(path, nil)
		if err != nil {
			log.Fatal(err)
		}
		singles = append(singles, a)
		return a.View
	}
	data, m, media := open("Data", *dataPath), open("Map", *mapPath), open("Media", *mediaPath)
	if err := os.MkdirAll(filepath.Join(*out, navmesh.NvmSubdir), 0o755); err != nil {
		log.Fatal(err)
	}

	if *dungeonsOnly {
		exportDungeons(data, *out)
		return
	}

	// The terrain navigation meshes, copied as they are.
	nvm, bytes := 0, int64(0)
	err = data.Walk(func(e assetfs.Info) error {
		path := e.Path
		if e.IsDir {
			return nil
		}
		low := strings.ToLower(path)
		if !strings.HasPrefix(low, `navmesh\nv_`) || !strings.HasSuffix(low, ".nvm") {
			return nil
		}
		b, err := data.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		name := strings.ToLower(path[strings.LastIndex(path, `\`)+1:])
		if err := os.WriteFile(filepath.Join(*out, navmesh.NvmSubdir, name), b, 0o644); err != nil {
			return err
		}
		nvm++
		bytes += int64(len(b))
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}

	// The object index: Map.pk2's own, as the client prefers it.
	var ifo []byte
	source := ""
	if m != nil {
		if ifo, err = m.ReadFile("object.ifo"); err == nil {
			source = "Map object.ifo"
		}
	}
	if ifo == nil {
		if ifo, err = data.ReadFile(`navmesh\object.ifo`); err != nil {
			log.Fatal("no object index: ", err)
		}
		source = `Data.pk2 navmesh\object.ifo`
	}
	table, err := objidx.Parse(ifo)
	if err != nil {
		log.Fatal(err)
	}
	read := func(p string) []byte {
		b, err := data.ReadFile(p)
		if err != nil {
			return nil
		}
		return b
	}
	objs := map[uint32]*navmesh.CollisionMesh{}
	none, bad := 0, 0
	for _, e := range table.Entries {
		mp := navmesh.CollisionPath(e.Path, read)
		if mp == "" {
			none++
			continue
		}
		b := read(mp)
		if b == nil {
			none++
			continue
		}
		c, err := navmesh.ParseCollision(b)
		if err != nil {
			bad++
			log.Printf("object %d %s (%s): %v", e.TypeID, e.Path, mp, err)
			continue
		}
		if c == nil || len(c.Cells) == 0 {
			none++
			continue
		}
		objs[e.TypeID] = c
	}
	f, err := os.Create(filepath.Join(*out, navmesh.ObjectsFile))
	if err != nil {
		log.Fatal(err)
	}
	if err := gob.NewEncoder(f).Encode(objs); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("export-navmesh: %d .nvm files (%d MB), %d of %d objects with a navigation mesh from %s (%d without, %d unreadable) -> %s\n",
		nvm, bytes>>20, len(objs), len(table.Entries), source, none, bad, *out)
	rooms := exportDungeons(data, *out)
	exportZones(data, objs, rooms, *out)
	if media != nil {
		exportStructures(media, read, *out)
	}
}

// exportDungeons writes dungeons.gob (round 1042): the rooms of every dungeon
// dungeoninfo.txt names and their models' navigation meshes.
func exportDungeons(data *assetfs.View, out string) map[string]*navmesh.CollisionMesh {
	info, err := data.ReadFile(`Dungeon\dungeoninfo.txt`)
	if err != nil {
		log.Fatal(err)
	}
	read := func(p string) []byte {
		b, err := data.ReadFile(p)
		if err != nil {
			return nil
		}
		return b
	}
	set := navmesh.DungeonSet{Rooms: map[int][]navmesh.DungeonRoom{}, Grids: map[int]navmesh.DungeonGrid{}, Meshes: map[string]*navmesh.CollisionMesh{}}
	rooms, bare := 0, 0
	for rid, path := range navmesh.ParseDungeonInfo(decodeText(info)) {
		b := read(path)
		if b == nil {
			log.Printf("dungeon %#x: no %s", rid, path)
			continue
		}
		list, err := navmesh.ParseDOF(b)
		if err != nil {
			log.Printf("dungeon %#x %s: %v", rid, path, err)
			continue
		}
		if set.Grids[rid], err = navmesh.ParseDOFGrid(b); err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		set.Rooms[rid] = list
		for _, r := range list {
			rooms++
			key := strings.ToLower(r.Path)
			if _, seen := set.Meshes[key]; seen {
				continue
			}
			mp := navmesh.CollisionPath(r.Path, read)
			c, err := navmesh.ParseCollision(read(mp))
			if mp == "" || err != nil || c == nil || len(c.Cells) == 0 {
				bare++
				continue
			}
			set.Meshes[key] = c
		}
	}
	f, err := os.Create(filepath.Join(out, navmesh.DungeonsFile))
	if err != nil {
		log.Fatal(err)
	}
	if err := gob.NewEncoder(f).Encode(set); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("export-navmesh: %d dungeons, %d rooms, %d room meshes (%d models without) -> %s\n", len(set.Rooms), rooms, len(set.Meshes), bare, navmesh.DungeonsFile)
	return set.Meshes
}

// exportZones writes zones.gob (round 1286): which placed objects are an event
// zone's, and every zone a placed mesh carries.
func exportZones(data *assetfs.View, objs map[uint32]*navmesh.CollisionMesh, rooms map[string]*navmesh.CollisionMesh, out string) {
	table, err := data.ReadFile(navmesh.ObjectStringPath)
	if err != nil {
		log.Fatal(err)
	}
	z := navmesh.Zones{Placed: map[string]bool{}}
	if z.ByObject, err = navmesh.ParseObjectString(table); err != nil {
		log.Fatalf("%s: %v", navmesh.ObjectStringPath, err)
	}
	files, err := filepath.Glob(filepath.Join(out, navmesh.NvmSubdir, "*.nvm"))
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			log.Fatal(err)
		}
		if r, err := navmesh.ParseNVM(b); err == nil {
			z.PlacedZones(r, objs)
		}
	}
	z.PlacedRooms(rooms)
	f, err := os.Create(filepath.Join(out, navmesh.ZonesFile))
	if err != nil {
		log.Fatal(err)
	}
	if err := errors.Join(gob.NewEncoder(f).Encode(z), f.Close()); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("export-navmesh: %d event zones on placed meshes, %d objects named -> %s\n", len(z.Placed), len(z.ByObject), navmesh.ZonesFile)
}

// characterDataIndex is the client's characterdata part list (Media.pk2).
const characterDataIndex = `server_dep\silkroad\textdata\characterdata.txt`

// characterdata's columns (0-based): the codename and the model's .bsr
// (MEASURED: column 52, "Dun\Property\wreck\event\wreck_event_door.bsr" for
// STRUCTURE_GOD_BIG_GATE_WRECK_B1_1; the client's StructureWorld reads it).
const (
	charColCode  = 2
	charColModel = 52
)

// templeParts are the characterdata parts with the Jupiter Temple's doors,
// which the archive's index does not list (round 1039; the client's
// CharTables.TEMPLE_PARTS).
var templeParts = []string{"characterdata_38600.txt", "characterdata_38700.txt", "characterdata_38800.txt"}

// exportStructures writes structures.gob: each STRUCTURE_* row's model's
// navigation mesh (navmesh.CollisionPath of "res\" + the model) by codename.
func exportStructures(media *assetfs.View, read func(string) []byte, out string) {
	idx, err := media.ReadFile(characterDataIndex)
	if err != nil {
		log.Fatal(err)
	}
	st := map[string]*navmesh.CollisionMesh{}
	rows := 0
	for _, part := range append(assetfs.IndexNames(idx), templeParts...) {
		raw, err := media.ReadFile(`server_dep\silkroad\textdata\` + part)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(decodeText(raw), "\n") {
			cols := strings.Split(strings.TrimRight(line, "\r"), "\t")
			if len(cols) <= charColModel || !strings.HasPrefix(strings.ToUpper(cols[charColCode]), "STRUCTURE_") {
				continue
			}
			rows++
			model := strings.TrimSpace(cols[charColModel])
			if model == "" {
				continue
			}
			mp := navmesh.CollisionPath(`res\`+model, read)
			if mp == "" {
				continue
			}
			b := read(mp)
			if b == nil {
				continue
			}
			if c, err := navmesh.ParseCollision(b); err == nil && c != nil && len(c.Cells) > 0 {
				st[strings.ToUpper(strings.TrimSpace(cols[charColCode]))] = c
			}
		}
	}
	f, err := os.Create(filepath.Join(out, navmesh.StructuresFile))
	if err != nil {
		log.Fatal(err)
	}
	if err := gob.NewEncoder(f).Encode(st); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("export-navmesh: %d of %d structure rows with a navigation mesh -> %s\n", len(st), rows, navmesh.StructuresFile)
}

// decodeText is a client text table: UTF-16LE behind a BOM, else as it is.
func decodeText(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		u := make([]uint16, 0, len(raw)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			u = append(u, uint16(raw[i])|uint16(raw[i+1])<<8)
		}
		return string(utf16.Decode(u))
	}
	return string(raw)
}
