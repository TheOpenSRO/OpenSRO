package main

import (
	"strings"
	"testing"
)

func TestMergedGlow(t *testing.T) {
	const (
		types   = "resinfo/itemtypenumber.txt"
		options = "resinfo/itemoption.txt"
		seals   = "resinfo/itemrare.txt"
		extra   = "resinfo/itemoptionefp.txt"
	)
	base := memory{
		types:   "4\t3\t0,0\tbase\t4\t7\t1\t1\t100\t0",
		options: "Shared\t4",
		seals:   "Shared\tbase\t100\tend",
		extra:   "Shared\tbase\t100\tstart\tnone\t8\t100",
	}
	old := memory{
		types:   "//\xff\r\n4 \t5\t0,0\tfirst\t4\t7\t1\t1\t100\t1\n4\t12\t0,0\tlast\t4\t7\t1\t1\t100\t1",
		options: "SHARED\t4\nTwin\t4",
		seals:   "shared\told\t100\tend\nTwin\tone\t120\tend\nTwin\ttwo\t130\tend",
		extra:   "Twin\tburst\t80\tstart\tnone\t7\t12",
	}
	got, err := mergedGlow(old, base)
	if err != nil {
		t.Fatal(err)
	}
	want := memory{
		types:   base[types] + "\r\n5\t5\t0,0\tfirst\t4\t7\t1\t1\t100\t1\r\n5\t12\t0,0\tlast\t4\t7\t1\t1\t100\t1",
		options: "Shared\t4\r\nTwin\t5",
		seals:   "Shared\tbase\t100\tend\r\nTwin\tone\t120\tend\r\nTwin\ttwo\t130\tend",
		extra:   base[extra] + "\r\n" + old[extra],
	}
	for k, s := range want {
		if string(got[k]) != s+"\r\n" {
			t.Errorf("%s = %q", k, got[k])
		}
	}
	for _, bad := range []string{"Twin\t9", "Twin\tbroken", "Twin", "Twin\t4\x00", " \t4", "// missing"} {
		old[options] = bad
		if _, err := mergedGlow(old, base); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	old[options] = "Twin\t4"
	old[types] = strings.Replace(old[types], "4 ", "0 ", 1)
	if _, err := mergedGlow(old, base); err == nil {
		t.Error("accepted reserved type zero")
	}
}
