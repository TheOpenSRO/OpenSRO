package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// The split indexes name the sections. Their files contain just rows.
// Both world map readers switch row formats on the section marker.
func mapSections(src source, index string, sections ...string) (string, error) {
	list, err := parts(src, index+".txt")
	if err != nil {
		return "", err
	}
	names := map[string]string{}
	for _, name := range sections {
		names[strings.ToLower(name+".txt")] = name
	}
	var out strings.Builder
	for _, file := range list {
		key := strings.ToLower(file)
		name := names[key]
		if name == "" {
			return "", fmt.Errorf("%s: unknown or duplicate section %s", index, file)
		}
		delete(names, key)
		raw, err := src.ReadPath(textDir + file)
		if err != nil {
			return "", err
		}
		text, err := decode(raw)
		if err != nil {
			return "", err
		}
		if name == "Dungeonmap" {
			text, err = dungeonScales(text)
			if err != nil {
				return "", err
			}
		}
		if strings.TrimSpace(text) == "" {
			return "", fmt.Errorf("%s: empty %s", index, file)
		}
		fmt.Fprintf(&out, "#section\t%s\r\n%s\r\n", name, strings.TrimRight(text, "\r\n"))
	}
	if len(names) != 0 {
		return "", fmt.Errorf("%s: missing sections %v", index, sortedKeys(names))
	}
	return out.String(), nil
}

func writeMaps(w *assetfs.PackWriter, legacy, official source, quests *quest.Catalog) error {
	info, err := mapSections(official, "worldmap_mapinfo", "WLocalmap", "Dungeonmap")
	if err != nil {
		return err
	}
	guide, err := mapSections(official, "worldmapguidedata", "MAP_MANAGER", "AREA", "MONSTER", "QUEST")
	if err != nil {
		return err
	}
	raw, err := legacy.ReadPath(textDir + "worldmapguidedata.txt")
	if err != nil {
		return err
	}
	old, err := decode(raw)
	if err != nil {
		return err
	}
	if err := addText(w, "worldmap_mapinfo.txt", info); err != nil {
		return err
	}
	return addText(w, "worldmapguidedata.txt", guide+missingQuestPlaces(guide, old, quests))
}

func activeMapRows(text, name string) [][]string {
	var rows [][]string
	active := false
	for _, line := range strings.Split(text, "\n") {
		cols := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(cols) < 2 {
			continue
		}
		if cols[0] == "#section" {
			active = strings.TrimSpace(cols[1]) == name
			continue
		}
		if active && cols[0] == "1" {
			rows = append(rows, cols)
		}
	}
	return rows
}

// Preserve enabled guide rows. Older objectives can still be active in
// gameplay even when the new QUEST table has retired their markers.
// Kind zero uses monster codes only. The map resolves their positions,
// floor and mask tiles from MONSTER, never from the quest's zero fields.
func missingQuestPlaces(guide, old string, quests *quest.Catalog) string {
	areas := map[string]string{}
	for _, r := range activeMapRows(guide, "MONSTER") {
		if len(r) >= 15 && areas[r[2]] == "" {
			areas[r[2]] = r[3]
		}
	}
	have := map[string]bool{}
	for _, r := range activeMapRows(guide, "QUEST") {
		if len(r) >= 12 {
			have[r[2]] = true
		}
	}
	var rows []string
	legacyCodes := map[string]bool{}
	for _, r := range activeMapRows(old, "QUEST") {
		if len(r) < 12 || have[r[2]] || (quests != nil && quests.ByCode[r[2]] == nil) {
			continue
		}
		legacyCodes[r[2]] = true
		rows = append(rows, strings.Join(r, "\t"))
	}
	if quests != nil {
		for _, code := range sortedKeys(quests.ByCode) {
			if have[code] || legacyCodes[code] {
				continue
			}
			var targets []string
			seen := map[string]bool{}
			for _, m := range quests.ByCode[code].Missions {
				if m.Type != quest.MissionKillMonster && m.Type != quest.MissionGatherFromMonster {
					continue
				}
				for _, target := range m.Targets {
					if areas[target] != "" && !seen[target] {
						targets = append(targets, target)
						seen[target] = true
					}
				}
			}
			if len(targets) > 0 {
				rows = append(rows, strings.Join([]string{"1", code, code, "0", areas[targets[0]], "0", "0", "0", "0", "0", "0", strings.Join(targets, ",")}, "\t"))
			}
		}
	}
	if len(rows) == 0 {
		return ""
	}
	return "#section\tQUEST\r\n" + strings.Join(rows, "\r\n") + "\r\n"
}

// The split floor table rounds fractional tile scales to 0 or 1.
// WorldmapInfoReader draws 256 * scale pixels per tile on both axes.
// Recover the exact scale only when both authored dimensions agree.
func dungeonScales(text string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		cols := strings.Split(line, "\t")
		if _, err := strconv.Atoi(cols[0]); err != nil {
			continue
		}
		if len(cols) < 17 {
			return "", fmt.Errorf("Dungeonmap row %d: missing geometry", i+1)
		}
		var geom [4]int
		for j := range geom {
			n, err := strconv.Atoi(strings.TrimSpace(cols[6+j]))
			if err != nil || n <= 0 {
				return "", fmt.Errorf("Dungeonmap %s: invalid tile grid", cols[0])
			}
			geom[j] = n
		}
		sx := float64(geom[2]) / float64(geom[0]) / 256
		sy := float64(geom[3]) / float64(geom[1]) / 256
		if sx != sy {
			return "", fmt.Errorf("Dungeonmap %s: inconsistent tile scales", cols[0])
		}
		if scale, err := strconv.ParseFloat(strings.TrimSpace(cols[14]), 64); err != nil || scale != sx {
			cols[14] = strconv.FormatFloat(sx, 'f', -1, 64)
			lines[i] = strings.Join(cols, "\t")
		}
	}
	return strings.Join(lines, "\r\n"), nil
}
