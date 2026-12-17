package main

import "testing"

func TestBaseline(t *testing.T) {
	header := "target_id,code,keep_max_stack,official_max_stack\n"
	l, err := stackLimits([]byte(header + "8,TEST,5000,50\n"))
	if err != nil {
		t.Fatal(err)
	}
	r := make([]string, fMaxStack+1)
	r[0], r[1], r[2], r[fMaxStack] = "1", "8", "OTHER", "50"
	if applyStacks([][]string{r}, l, nil) == nil {
		t.Fatal("reused ID")
	}
	r[2] = "TEST"
	if err := applyStacks([][]string{r}, l, nil); err != nil || r[fMaxStack] != "5000" {
		t.Fatal("lost baseline")
	}
	if applyStacks([][]string{r}, l, nil) == nil {
		t.Fatal("stale limit")
	}
	if _, err := stackLimits([]byte(header + "8,TEST,5000,50\n8,TEST,5,50\n")); err == nil {
		t.Fatal("duplicate")
	}
}
