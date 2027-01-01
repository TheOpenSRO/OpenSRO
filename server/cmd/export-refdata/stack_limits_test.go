package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/TrueSRO/TrueSRO/server/internal/assetfs"
)

// Packs made before the project's rename hold the limits under its old name.
func TestPrepareStacksReadsAnExistingPack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pilot.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := assetfs.NewPackWriter(f, assetfs.DefaultPolicy(), 1, 1<<20)
	raw := []byte("target_id,code,keep_max_stack,official_max_stack\n8,TEST,5000,50\n")
	err = w.AddFile("opensro/migration/v1/stack_limits.csv", int64(len(raw)), func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(raw)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	// No item table is given, so the one limit the pack holds stays unused.
	err = prepareStacks(path, nil)
	if err == nil || err.Error() != "found 0 of 1 expected stack entries, check the item index" {
		t.Fatalf("the pack's limits were not read: %v", err)
	}
}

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
