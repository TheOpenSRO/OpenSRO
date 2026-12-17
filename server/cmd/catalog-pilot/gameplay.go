package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
)

// The rehearsal keeps the old set of enabled abilities, models and routes.
// Renumber those rows by code, without granting new skills or changing the
// requirements on existing ones. Item extensions use runtimeItems as usual.
func gameplayTables(w *assetfs.PackWriter, src, media source, dest string) error {
	old, official := map[string]catalog{}, map[string]catalog{}
	for _, s := range schemas {
		a, err := read(src, s)
		if err != nil {
			return err
		}
		b, err := read(media, s)
		if err != nil {
			return err
		}
		old[s.name], official[s.name] = a, b
	}
	p, err := planFor(old, official)
	if err != nil {
		return err
	}
	groups, err := skillGroups(old["skilldata"], official["skilldata"])
	if err != nil {
		return err
	}
	// Preserve separate progression when a family has been merged or split.
	// Never choose one member of a many-to-one relation as its owner.
	for _, id := range sortedKeys(groups) {
		if groups[id] == 0 {
			groups[id] = extensionBase + id
			p.report.add("skillgroup", strconv.Itoa(id), "", strconv.Itoa(groups[id]), "isolated", "", "")
		}
	}
	if err := writeLayout(w, src, media, p); err != nil {
		return err
	}
	var summons table
	summons.add("source_id", "before_words", "after_words")
	var gaps table
	gaps.add("table", "legacy_id", "column", "reason")
	for _, name := range []string{"skilldata", "characterdata", "teleportbuilding", "teleportdata"} {
		a := old[name]
		rows := map[int][]string{}
		for _, id := range sortedKeys(a.byID) {
			rows[id] = p.rekey(name, id, p.ids[name][id], a.byID[id], groups, &gaps, "0")
			if name == "skilldata" {
				before, after := paramWords(a.byID[id]), paramWords(rows[id])
				if before != after {
					summons.add(strconv.Itoa(id), before, after)
				}
			}
		}
		if name == "skilldata" || name == "characterdata" {
			if err := writeParts(w, src, name, rows); err != nil {
				return err
			}
		} else {
			var out strings.Builder
			for _, id := range sortedKeys(rows) {
				out.WriteString(strings.Join(rows[id], "\t") + "\r\n")
			}
			if err := addText(w, name+".txt", out.String()); err != nil {
				return err
			}
		}
	}
	raw, err := src.ReadPath(textDir + "teleportlink.txt")
	if err != nil {
		return err
	}
	links, err := decode(raw)
	if err != nil {
		return err
	}
	linked, err := remapLinks(links, p.ids["teleportdata"], p.ids["itemdata"])
	if err != nil {
		return err
	}
	if err := addText(w, "teleportlink.txt", linked); err != nil {
		return err
	}
	fmt.Printf("Gameplay: %d unresolved fields exported as zero, see missing-links.csv\n", len(gaps.rows)-1)
	if err := writeReport(dest, "missing-links.csv", gaps); err != nil {
		return err
	}
	if err := writeReport(dest, "summons.csv", summons); err != nil {
		return err
	}
	return writeReport(dest, "catalog-ids.csv", p.report)
}

func writeReport(dest, name string, rows table) error {
	f, err := os.OpenFile(filepath.Join(dest, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := csv.NewWriter(f).WriteAll(rows.rows); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// The board opens specific numbered parts. Keep each membership and order
// but give duplicate IDs the same final definition as the server export.
func writeParts(w *assetfs.PackWriter, src source, name string, rows map[int][]string) error {
	list, err := parts(src, name+".txt")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var index strings.Builder
	for _, file := range list {
		key := strings.ToLower(file)
		if !strings.HasPrefix(key, name+"_") {
			return fmt.Errorf("unexpected %s part %q", name, file)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		raw, err := src.ReadPath(textDir + file)
		if err != nil {
			return err
		}
		text, err := decode(raw)
		if err != nil {
			return err
		}
		var out strings.Builder
		for _, line := range strings.Split(text, "\n") {
			cols := strings.SplitN(line, "\t", 3)
			if cols[0] != "1" {
				continue
			}
			if len(cols) != 3 {
				return fmt.Errorf("%s: invalid row", file)
			}
			id, err := strconv.Atoi(cols[1])
			if err != nil || rows[id] == nil {
				return fmt.Errorf("%s: unknown ID %q", file, cols[1])
			}
			out.WriteString(strings.Join(rows[id], "\t") + "\r\n")
		}
		if err := addText(w, key, out.String()); err != nil {
			return err
		}
		index.WriteString(file + "\r\n")
	}
	return addText(w, name+".txt", index.String())
}

// Only the first data word of a type-4 rule is an item reference. The fee,
// level gates, quantities and other conditions must retain their values.
func remapLinks(text string, points, items mapping) (string, error) {
	var out strings.Builder
	for n, line := range strings.Split(text, "\n") {
		cols := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if cols[0] != "1" {
			continue
		}
		if len(cols) < 22 {
			return "", fmt.Errorf("teleportlink:%d short row", n+1)
		}
		apply := func(col int, m mapping) error {
			id, err := strconv.Atoi(strings.TrimSpace(cols[col]))
			if err != nil || m[id] == 0 {
				return fmt.Errorf("teleportlink:%d unresolved field %d (%q)", n+1, col, cols[col])
			}
			cols[col] = strconv.Itoa(m[id])
			return nil
		}
		for _, j := range []int{1, 2} {
			if err := apply(j, points); err != nil {
				return "", err
			}
		}
		for j := 7; j < 22; j += 3 {
			if strings.TrimSpace(cols[j]) == "4" {
				if err := apply(j+1, items); err != nil {
					return "", err
				}
			}
		}
		out.WriteString(strings.Join(cols, "\t") + "\r\n")
	}
	if out.Len() == 0 {
		return "", fmt.Errorf("no active teleport links")
	}
	return out.String(), nil
}

// Same representation as skills.param_words, including the action word.
func paramWords(row []string) string {
	var fields []string
	for _, s := range row[68:] {
		n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		fields = append(fields, strconv.FormatInt(int64(int32(n)), 10))
	}
	for len(fields) > 0 && fields[len(fields)-1] == "0" {
		fields = fields[:len(fields)-1]
	}
	return strings.Join(fields, " ")
}
