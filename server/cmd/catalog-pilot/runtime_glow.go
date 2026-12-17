package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
)

// The four effect tables are ASCII with some non-ASCII comments. Preserve
// the order of all particle layers and their optional level bounds.
func glowRows(src source, name string, width int) ([][]string, error) {
	raw, err := src.ReadPath("resinfo/" + name + ".txt")
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for i, line := range strings.Split(string(raw), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "//") {
			continue
		}
		cols := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(cols) < width || strings.TrimSpace(cols[0]) == "" || strings.ContainsRune(line, 0) {
			return nil, fmt.Errorf("%s:%d invalid effect row", name, i+1)
		}
		rows = append(rows, cols)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("empty %s", name)
	}
	return rows, nil
}

func glowNumber(s string) (int, error) {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 31)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("invalid glow type %q", s)
	}
	return int(n), nil
}

// Numeric glow profiles are local to each installation. Give the older
// thresholds distinct numbers so a shared type cannot change base gear.
func mergedGlow(src, media source) (map[string][]byte, error) {
	const types = "itemtypenumber"
	tables := map[string][]byte{}
	profiles := map[int]int{}
	next := 0
	for _, spec := range []struct {
		name  string
		width int
	}{{types, 10}, {"itemoption", 2}, {"itemrare", 4}, {"itemoptionefp", 4}} {
		name := spec.name
		base, err := glowRows(media, name, spec.width)
		if err != nil {
			return nil, err
		}
		old, err := glowRows(src, name, spec.width)
		if err != nil {
			return nil, err
		}
		var out strings.Builder
		occupied := map[string]bool{}
		for _, row := range base {
			if name == types {
				id, err := glowNumber(row[0])
				if err != nil {
					return nil, err
				}
				next = max(next, id)
			}
			occupied[strings.ToUpper(strings.TrimSpace(row[0]))] = true
			out.WriteString(strings.Join(row, "\t") + "\r\n")
		}
		for _, row := range old {
			if name == types {
				id, err := glowNumber(row[0])
				if err != nil {
					return nil, err
				}
				if profiles[id] == 0 {
					next++
					profiles[id] = next
				}
				row[0] = strconv.Itoa(profiles[id])
			} else if occupied[strings.ToUpper(strings.TrimSpace(row[0]))] {
				continue
			} else if name == "itemoption" {
				id, err := glowNumber(row[1])
				if err != nil {
					return nil, err
				}
				if profiles[id] == 0 {
					return nil, fmt.Errorf("%s has unknown glow type %d", row[0], id)
				}
				row[1] = strconv.Itoa(profiles[id])
			}
			out.WriteString(strings.Join(row, "\t") + "\r\n")
		}
		tables["resinfo/"+name+".txt"] = []byte(out.String())
	}
	return tables, nil
}

func writeGlow(w *assetfs.PackWriter, src, media source) error {
	tables, err := mergedGlow(src, media)
	if err != nil {
		return err
	}
	for _, key := range sortedKeys(tables) {
		if err := addBytes(w, key, tables[key]); err != nil {
			return err
		}
	}
	return nil
}
