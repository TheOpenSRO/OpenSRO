package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pk2"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

const textDir = "server_dep/silkroad/textdata/"

// OURS: deterministic even when the official catalog gains new codes. Refuse
// an input which enters this band. Never use these numbers as instance IDs.
const extensionBase = 1 << 20

// TeleportUse carries two uint16 point IDs. Buildings are objects and use
// the wider object range, even when used as an appointed return gate.
const pointBase = 1 << 15

type schema struct {
	name        string
	width, code int
	check       []int // zero-based identity-sensitive fields from export-refdata
}

var itemSchema = schema{"itemdata", 160, 2, []int{9, 10, 11, 12, 14, 32, 33, 34, 35, 36, 37, 38, 39, 57, 61}}

var schemas = []schema{
	{"characterdata", 104, 2, []int{9, 10, 11, 12, 14, species.ColLevel}},
	itemSchema,
	{"teleportbuilding", 58, 2, []int{9, 10, 11, 12, 41, 43, 44, 45}},
	{"teleportdata", 13, 2, []int{5, 6, 7, 8, 12}},
	{"skilldata", 118, 3, []int{7, 34, 35, 36, 37, 50, 51}},
}

type catalog struct {
	byID   map[int][]string
	byCode map[string]int
}

func decode(raw []byte) (string, error) {
	if bytes.HasPrefix(raw, []byte{0xff, 0xfe}) {
		if len(raw)%2 != 0 {
			return "", fmt.Errorf("truncated UTF-16")
		}
		u := make([]uint16, len(raw)/2-1)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(raw[2+2*i:])
		}
		text := string(utf16.Decode(u))
		if strings.ContainsRune(text, utf8.RuneError) {
			return "", fmt.Errorf("invalid UTF-16 table")
		}
		return text, nil
	}
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("invalid table encoding")
	}
	return strings.TrimPrefix(string(raw), "\ufeff"), nil
}

type source interface{ ReadPath(string) ([]byte, error) }

// A root can be a table itself or a list of parts. Preserve case and
// trailing empty columns. As in export-refdata, the last definition wins
// only for the same identity.
func read(src source, s schema) (catalog, error) {
	c := catalog{map[int][]string{}, map[string]int{}}
	names := []string{s.name + ".txt"}
	indexed := false
	inline := false
	for i := 0; i < len(names); i++ {
		name := names[i]
		raw, err := src.ReadPath(textDir + name)
		if err != nil {
			return c, err
		}
		text, err := decode(raw)
		if err != nil {
			return c, fmt.Errorf("%s: %w", name, err)
		}
		lines := 0
		for n, line := range strings.Split(text, "\n") {
			line = strings.TrimRight(line, "\r\t")
			trim := strings.TrimSpace(line)
			if trim == "" || strings.HasPrefix(trim, "//") {
				continue
			}
			lines++
			if i == 0 && !strings.Contains(line, "\t") && strings.HasSuffix(strings.ToLower(trim), ".txt") {
				if inline || strings.ContainsAny(trim, "/\\:") {
					return c, fmt.Errorf("%s:%d invalid part name", name, n+1)
				}
				indexed = true
				names = append(names, trim)
				continue
			}
			if i == 0 {
				inline = true
			}
			f := strings.Split(line, "\t")
			if (i == 0 && indexed) || len(f) != s.width {
				return c, fmt.Errorf("%s:%d expected %d columns, found %d", name, n+1, s.width, len(f))
			}
			if f[0] == "0" {
				continue
			}
			id, err := strconv.Atoi(f[1])
			if s.name == "teleportdata" {
				f[s.code] = strings.TrimSpace(f[s.code])
				if id >= pointBase {
					return c, fmt.Errorf("%s:%d point in reserved range", name, n+1)
				}
			}
			code := f[s.code]
			if err != nil || id <= 0 || id >= extensionBase || strings.TrimSpace(code) == "" || f[0] != "1" {
				return c, fmt.Errorf("%s:%d invalid active identity or reserved ID", name, n+1)
			}
			if prev := c.byID[id]; prev != nil && prev[s.code] != code {
				return c, fmt.Errorf("%s:%d ambiguous ID %d", name, n+1, id)
			}
			if prev := c.byCode[code]; prev != 0 && prev != id {
				return c, fmt.Errorf("%s:%d ambiguous code %q", name, n+1, code)
			}
			c.byID[id] = f
			c.byCode[code] = id
		}
		if lines == 0 && !bytes.Equal(raw, []byte{0xff, 0xfe}) {
			return c, fmt.Errorf("%s: empty table or part", name)
		}
	}
	if len(c.byID) == 0 {
		return c, fmt.Errorf("%s has no active rows", s.name)
	}
	return c, nil
}

type mapping map[int]int
type plan struct {
	ids                                 map[string]mapping
	report, issues, differences, stacks table
	extensions                          map[string]*table
}

var objectTables = []string{"characterdata", "itemdata", "teleportbuilding"}

func objectIDs(set map[string]catalog) (map[int]string, error) {
	// Characters, items and buildings share the same object ID namespace.
	used := map[int]string{}
	for _, name := range objectTables {
		for id := range set[name].byID {
			if prev := used[id]; prev != "" {
				return nil, fmt.Errorf("object ID %d belongs to %s and %s", id, prev, name)
			}
			used[id] = name
		}
	}
	return used, nil
}

func planFor(old, new map[string]catalog) (*plan, error) {
	if _, err := objectIDs(old); err != nil {
		return nil, err
	}
	objects, err := objectIDs(new)
	if err != nil {
		return nil, err
	}
	p := &plan{ids: map[string]mapping{}, extensions: map[string]*table{}}
	p.report.add("table", "legacy_id", "code", "target_id", "kind", "old_id_reused", "changed_columns")
	p.differences.add("table", "legacy_id", "target_id", "column", "legacy_value", "official_value")
	p.stacks.add("target_id", "code", "keep_max_stack", "official_max_stack")
	p.issues.add("table", "legacy_id", "column", "reason")
	for _, s := range schemas {
		a, b := old[s.name], new[s.name]
		m := mapping{}
		p.ids[s.name] = m
		p.extensions[s.name] = &table{}
		counts := map[string]int{}
		for _, id := range sortedKeys(a.byID) {
			row := a.byID[id]
			code := row[s.code]
			to := b.byCode[code]
			kind := "moved"
			var changed []string
			if to == 0 {
				kind = "extension"
				to = extensionBase + id
				if s.name == "teleportdata" {
					to = pointBase + id
				}
			} else {
				if to == id {
					kind = "same"
				}
				for _, j := range s.check {
					if row[j] != b.byID[to][j] {
						changed = append(changed, strconv.Itoa(j))
						p.differences.add(s.name, strconv.Itoa(id), strconv.Itoa(to), strconv.Itoa(j), row[j], b.byID[to][j])
					}
				}
			}
			// OURS: migrate asset identity independently of stack limits.
			if s.name == "itemdata" && kind != "extension" && row[57] != b.byID[to][57] {
				p.stacks.add(strconv.Itoa(to), code, row[57], b.byID[to][57])
			}
			if len(changed) > 0 {
				counts["review"]++
			}
			counts[kind]++
			m[id] = to
			reused := b.byID[id] != nil
			if slices.Contains(objectTables, s.name) {
				reused = objects[id] != ""
			}
			p.report.add(s.name, strconv.Itoa(id), code, strconv.Itoa(to), kind, strconv.FormatBool(to != id && reused), strings.Join(changed, " "))
		}
		fmt.Printf("%s: %d old -> %d official %v\n", s.name, len(m), len(b.byID), counts)
	}
	if err := p.remap(old, new); err != nil {
		return nil, err
	}
	return p, nil
}

type overlay struct{ *assetfs.View }

func (v overlay) ReadPath(path string) ([]byte, error) { return v.ReadFile(path) }

func writeCatalog(w *assetfs.PackWriter, a, b *pk2.Archive, packs *assetfs.View) error {
	var extras table
	extras.add("table", "legacy_id", "code", "change")
	old, new := map[string]catalog{}, map[string]catalog{}
	for _, s := range schemas {
		var err error
		old[s.name], err = read(a, s)
		if err != nil {
			return fmt.Errorf("legacy: %w", err)
		}
		if packs != nil {
			active, err := read(overlay{packs}, s)
			if err != nil {
				return fmt.Errorf("layered legacy: %w", err)
			}
			base := old[s.name]
			for id, f := range base.byID {
				if v := active.byID[id]; v == nil || v[s.code] != f[s.code] {
					return fmt.Errorf("pack hides or reuses %s ID %d", s.name, id)
				}
			}
			for _, id := range sortedKeys(active.byID) {
				row := active.byID[id]
				if !slices.Equal(row, base.byID[id]) {
					change := "added"
					if base.byID[id] != nil {
						change = "changed"
					}
					extras.add(s.name, strconv.Itoa(id), row[s.code], change)
				}
			}
			old[s.name] = active
		}
		new[s.name], err = read(b, s)
		if err != nil {
			return fmt.Errorf("official: %w", err)
		}
	}
	if err := extras.write(w, "overlays.csv"); err != nil {
		return err
	}
	p, err := planFor(old, new)
	if err != nil {
		return err
	}
	fmt.Printf("%d unresolved extension references\n", len(p.issues.rows)-1)
	if err := p.stacks.write(w, "stack_limits.csv"); err != nil {
		return err
	}
	if err := p.differences.write(w, "differences.csv"); err != nil {
		return err
	}
	if err := p.report.write(w, "ids.csv"); err != nil {
		return err
	}
	if err := p.issues.write(w, "unresolved.csv"); err != nil {
		return err
	}
	for _, s := range schemas {
		if err := p.extensions[s.name].write(w, "extensions/"+s.name+".csv"); err != nil {
			return err
		}
	}
	return nil
}
