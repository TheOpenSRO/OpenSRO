package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

func TestPointIdentityAndWidth(t *testing.T) {
	s := schema{"teleportdata", 13, 2, nil}
	input := memory{"teleportdata.txt": strings.Join(fields(13, 7, "GATE   "), "\t")}
	points, err := read(input, s)
	if err != nil || points.byCode["GATE"] != 7 {
		t.Fatalf("padding %v %v", points, err)
	}
	old := map[string]catalog{"teleportdata": points}
	other := map[string]catalog{"teleportdata": synthetic(fields(13, 1, "GATE"))}
	p, err := planFor(old, other)
	if err != nil || p.ids[s.name][7] != 1 || len(p.extensions[s.name].rows) != 0 {
		t.Fatal("shared point", err)
	}
	p, err = planFor(old, map[string]catalog{})
	if err != nil || p.ids[s.name][7] != pointBase+7 || len(p.extensions[s.name].rows) != 1 {
		t.Fatal("extension", err)
	}
	input["teleportdata.txt"] = strings.Join(fields(13, pointBase, "FUTURE"), "\t")
	if _, err := read(input, s); err == nil {
		t.Fatal("accepted reserved point")
	}
}

func TestReferenceColumns(t *testing.T) {
	col := referenceColumn{"sample", "itemdata", 1}
	got, err := mapColumn("1\t2\t2\n1\t3\t9", col, mapping{2: 3, 3: 2})
	if err != nil || got != "1\t3\t2\n1\t2\t9" {
		t.Fatal(got, err)
	}
	if _, err := mapColumn("1\t5", col, mapping{}); err == nil {
		t.Fatal("unknown item")
	}
	row := fields(23, 1, "2")
	row[3], row[7], row[8], row[9], row[10], row[11] = "2", "4", "2", "2", "1", "2"
	text := strings.Join(row, "\t")
	got, err = remapLinks(text, mapping{1: 2, 2: 1}, mapping{2: 70000})
	row[1], row[2], row[8] = "2", "1", "70000"
	if err != nil || got != strings.Join(row, "\t")+"\r\n" {
		t.Fatal(got, err)
	}
	if _, err := remapLinks(text, mapping{1: 2}, mapping{2: 70000}); err == nil {
		t.Fatal("missing destination")
	}
}

func TestSummonAndChain(t *testing.T) {
	p := plan{ids: map[string]mapping{"characterdata": {7: 37, 8: 38}, "skilldata": {7: 77}}}
	row := skill(9, 7, "CALL")
	row[9], row[40] = "7", "7"
	row[69] = strconv.Itoa(int(skillparam.WordOf("ssou")))
	copy(row[70:], []string{"7", "7", "7", "8", "8", "0", "0", "1", "42"})
	var gaps table
	got := p.rekey("skilldata", 9, 123, row, mapping{7: 55}, &gaps, "0")
	if got[1] != "123" || got[9] != "77" || got[2] != "55" || got[40] != "55" || len(gaps.rows) != 1 || row[70] != "7" ||
		!slices.Equal(got[70:79], []string{"37", "7", "7", "8", "38", "0", "0", "1", "0"}) {
		t.Fatal(got, gaps)
	}
}
