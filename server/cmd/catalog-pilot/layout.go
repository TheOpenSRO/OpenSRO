package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
)

// The rehearsal keeps the enabled shops, package prices, progression,
// appearance rules and skill effects paired with the server data. These
// tables use codes or their own local keys. Only the columns identified
// below point directly at the object and skill catalogs.
var codeTables = []string{
	// Quest IDs stay paired with the server. Reward items use code names.
	"questdata", "questcontentsdata", "refqusetreward", "refquestrewarditems",
	"effectsound", "effectenvsnd",
	"skilleffect", "charactervisualchange", "skillgroup", "skillmasterydata",
	"hwanleveldata", "leveldata", "itemeffect", "refsetitemgroup",
	"magicoption", "magicoptionassign", "refmagicoptbyitemoptleveldata",
	"refoptionalteleport", "mallitemmenulistdata", "refshop", "refshopgroup",
	"refmappingshopgroup", "refmappingshopwithtab", "refshoptabgroup", "refshoptab",
	"refshopgoods", "refpackageitem", "refscrapofpackageitem", "refpricepolicyofitem",
}

type referenceColumn struct {
	name, namespace string
	index           int
}

var refTables = []referenceColumn{
	{"npcpos", "characterdata", 0},
	{"refabilitybyitemoptleveldata", "itemdata", 2},
	{"refskillbyitemoptleveldata", "skilldata", 1},
	{"gachaitemset", "itemdata", 2},
	{"gachanpcmap", "characterdata", 1},
}

func mapColumn(src string, spec referenceColumn, m mapping) (string, error) {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "//") {
			continue
		}
		cols := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(cols) <= spec.index {
			return "", fmt.Errorf("%s:%d short row", spec.name, i+1)
		}
		id, err := strconv.Atoi(strings.TrimSpace(cols[spec.index]))
		if err != nil || m[id] == 0 {
			return "", fmt.Errorf("%s:%d unknown %s id %q", spec.name, i+1, spec.namespace, cols[spec.index])
		}
		cols[spec.index] = strconv.Itoa(m[id])
		lines[i] = strings.Join(cols, "\t")
	}
	return strings.Join(lines, "\n"), nil
}

func writeLayout(w *assetfs.PackWriter, src, official source, p *plan) error {
	for _, name := range codeTables {
		path := textDir + name + ".txt"
		b, err := src.ReadPath(path)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return fmt.Errorf("empty %s", name)
		}
		if err := addBytes(w, path, b); err != nil {
			return err
		}
	}
	for _, spec := range refTables {
		b, err := src.ReadPath(textDir + spec.name + ".txt")
		if err != nil {
			return err
		}
		s, err := decode(b)
		if err != nil {
			return err
		}
		mapped, err := mapColumn(s, spec, p.ids[spec.namespace])
		if err != nil {
			return err
		}
		if err := addText(w, spec.name+".txt", mapped); err != nil {
			return err
		}
	}
	// The world map reader takes a single table with section markers.
	// Keep the official contents, concatenating the parts in index order.
	for _, name := range []string{"worldmap_mapinfo", "worldmapguidedata"} {
		list, err := parts(official, name+".txt")
		if err != nil {
			return err
		}
		var b strings.Builder
		for _, part := range list {
			raw, err := official.ReadPath(textDir + part)
			if err != nil {
				return err
			}
			text, err := decode(raw)
			if err != nil {
				return err
			}
			b.WriteString(strings.TrimRight(text, "\r\n") + "\r\n")
		}
		if err := addText(w, name+".txt", b.String()); err != nil {
			return err
		}
	}
	return nil
}
