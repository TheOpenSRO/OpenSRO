package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pk2/pk2test"
)

type memory map[string]string

func (m memory) ReadPath(path string) ([]byte, error) {
	s, ok := m[strings.TrimPrefix(path, textDir)]
	if !ok {
		return nil, os.ErrNotExist
	}
	return []byte(s), nil
}

func TestIndex(t *testing.T) {
	s := schema{"base", 4, 2, nil}
	m := memory{"base.txt": "// header\nempty.txt\na.txt\nb.txt", "empty.txt": "\xff\xfe", "a.txt": "1\t3\tA\t1", "b.txt": "1\t3\tA\t2\t\r\n0\t4\tB\t1"}
	c, err := read(m, s)
	if err != nil || len(c.byID) != 1 || c.byID[3][3] != "2" {
		t.Fatalf("index order %v %v", c, err)
	}
	for _, bad := range []string{"1\t4\tA\t0", "1\t3\tB\t0", "1\t0\tB\t0", "1\t1048576\tB\t0", "1\t3", "\xff\xfe\x00", "../part.txt", ""} {
		m["b.txt"] = bad
		if _, err := read(m, s); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	delete(m, "b.txt")
	if _, err := read(m, s); err == nil {
		t.Fatal("missing part")
	}
}

func fields(n int, id int, code string) []string {
	f := strings.Fields(strings.Repeat("0 ", n))
	f[0] = "1"
	f[1] = strconv.Itoa(id)
	f[2] = code
	return f
}

func synthetic(rows ...[]string) catalog {
	c := catalog{map[int][]string{}, map[string]int{}}
	for _, f := range rows {
		id, _ := strconv.Atoi(f[1])
		c.byID[id] = f
		code := f[2]
		if len(f) == 118 {
			code = f[3]
		}
		c.byCode[code] = id
	}
	return c
}
func skill(id, group int, code string) []string {
	f := fields(118, id, strconv.Itoa(group))
	f[3] = code
	return f
}

func TestPlan(t *testing.T) {
	mob := fields(104, 9, "CREATURE")
	mob[83], mob[84], mob[85] = "4", "5", "6"
	sk := skill(5, 12, "EXTRA")
	sk[9], sk[40] = "4", "11"
	gate := fields(13, 20, "GATE")
	gate[3] = "7"
	item := fields(160, 9, "SWORD")
	item[57] = "2"
	old := map[string]catalog{
		"characterdata":    synthetic(mob),
		"itemdata":         synthetic(fields(160, 8, "SWORD")),
		"teleportbuilding": synthetic(fields(58, 7, "TOWER")),
		"teleportdata":     synthetic(gate),
		"skilldata":        synthetic(skill(4, 11, "HIT"), sk),
	}
	next := map[string]catalog{
		"itemdata":         synthetic(item, fields(160, 8, "HAT")),
		"skilldata":        synthetic(skill(6, 31, "HIT")),
		"teleportbuilding": synthetic(fields(58, 91, "TOWER")),
	}
	plan, err := planFor(old, next)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.stacks.rows[1], []string{"9", "SWORD", "0", "2"}) {
		t.Fatal("old stack limit lost")
	}
	if plan.ids["itemdata"][8] != 9 || plan.ids["characterdata"][9] != extensionBase+9 {
		t.Fatal("recycled number used as identity")
	}
	if plan.report.rows[1][5] != "true" || plan.report.rows[2][6] != "57" {
		t.Fatal("lost reuse or stack change")
	}
	m := plan.extensions["characterdata"].rows[0]
	if m[83] != "6" || m[84] != strconv.Itoa(extensionBase+5) || m[85] != "" || len(plan.issues.rows) != 2 {
		t.Fatal("bad skill links")
	}
	s := plan.extensions["skilldata"].rows[0]
	if s[2] != strconv.Itoa(extensionBase+12) || s[9] != "6" || s[40] != "31" {
		t.Fatal("bad group or chain")
	}
	if plan.extensions["teleportdata"].rows[0][3] != "91" {
		t.Fatal("gate object")
	}
	if mob[1] != "9" || sk[9] != "4" {
		t.Fatal("mutated input")
	}
	next["characterdata"] = synthetic(fields(104, 9, "OTHER"))
	if _, err := planFor(old, next); err == nil {
		t.Fatal("cross-table collision")
	}
}

func TestAmbiguousGroups(t *testing.T) {
	for _, tc := range [][4]int{{1, 1, 5, 6}, {1, 2, 5, 5}} {
		a := synthetic(skill(1, tc[0], "A"), skill(2, tc[1], "B"))
		b := synthetic(skill(3, tc[2], "A"), skill(4, tc[3], "B"))
		g, err := skillGroups(a, b)
		if err != nil || g[tc[0]] != 0 || g[tc[1]] != 0 {
			t.Fatalf("split or merged group %v: %v", tc, g)
		}
	}
}

func TestPack(t *testing.T) {
	root := t.TempDir()
	old, next := filepath.Join(root, "old"), filepath.Join(root, "next")
	for _, dir := range []string{old, next} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		var files []pk2test.Node
		for i, s := range schemas {
			f := fields(s.width, i+1, "CODE")
			if s.name == "skilldata" {
				f = skill(5, 6, "POWER")
			}
			if dir == next && s.name == "itemdata" {
				f[2] = "OTHER"
			}
			files = append(files, pk2test.File(s.name+".txt", strings.Join(f, "\t")))
		}
		media := pk2test.Folder("server_dep", pk2test.Folder("silkroad", pk2test.Folder("textdata", files...)))
		if err := pk2test.Write(filepath.Join(dir, "Media.pk2"), media); err != nil {
			t.Fatal(err)
		}
		for _, v := range []string{"Data", "Map", "Music", "Particles"} {
			payload := v
			if dir == next {
				payload = "different"
			}
			if err := pk2test.Write(filepath.Join(dir, v+".pk2"), pk2test.File("same.bin", payload)); err != nil {
				t.Fatal(err)
			}
		}
	}
	out := filepath.Join(root, "out")
	if err := run(old, next, filepath.Join(old, "out"), false, false); err == nil {
		t.Fatal("install output")
	}
	if err := run(old, next, out, true, true); err != nil {
		t.Fatal(err)
	}
	if err := run(old, next, out, true, false); err == nil {
		t.Fatal("overwrote existing folder")
	}
	pack, err := assetfs.OpenArchive(filepath.Join(out, "private-catalog.pk3"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pack.Close()
	packPath := filepath.Join(out, "private-catalog.pk3")
	if err := verify(old, next, packPath, true, true); err != nil {
		t.Fatal(err)
	}
	if err := verify(old, next, packPath, false, true); err == nil {
		t.Fatal("accepted incomplete list of volumes")
	}
	if err := os.WriteFile(filepath.Join(next, "Data.pk2"), []byte("patched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verify(old, next, packPath, true, true); err == nil {
		t.Fatal("accepted patched input")
	}
	if _, err := pack.Stat(textDir + "itemdata.txt"); err == nil {
		t.Fatal("live table override")
	}
	data, err := pack.ReadFile(prefix + "files.csv")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(rows) != 6 {
		t.Fatalf("inventory %v %v", rows, err)
	}
	for _, r := range rows[1:] {
		blob, err := pack.ReadFile(prefix + "blobs/" + r[3])
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(blob)) != r[3] {
			t.Fatalf("lost %v", r)
		}
	}
	ids, err := pack.ReadFile(prefix + "ids.csv")
	if err != nil || !slices.Contains(strings.Split(string(ids), "\n"), "itemdata,2,CODE,1048578,extension,true,") {
		t.Fatalf("IDs: %s %v", ids, err)
	}
}
