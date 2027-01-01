package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"github.com/TrueSRO/TrueSRO/server/internal/assetfs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// OURS. The private pilot records the server baseline for changed stack
// sizes. Resolve and validate every affected row before opening the output.
// This opt-in export does not apply the live OpenFilter overrides.
type preservedStack struct{ code, keep, expected string }

var preservedStacks map[string]preservedStack

func stackLimits(raw []byte) (map[string]preservedStack, error) {
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || !slices.Equal(rows[0], []string{"target_id", "code", "keep_max_stack", "official_max_stack"}) {
		return nil, fmt.Errorf("invalid stack limit header")
	}
	limits := map[string]preservedStack{}
	for _, r := range rows[1:] {
		id, e1 := strconv.ParseUint(r[0], 10, 32)
		_, e2 := strconv.ParseUint(r[2], 10, 16)
		_, e3 := strconv.ParseUint(r[3], 10, 16)
		if e1 != nil || e2 != nil || e3 != nil || id == 0 || r[1] == "" || limits[r[0]].code != "" {
			return nil, fmt.Errorf("invalid or duplicate stack entry %q", r[0])
		}
		limits[r[0]] = preservedStack{r[1], r[2], r[3]}
	}
	return limits, nil
}

func itemPart(path string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(path)), "itemdata_")
}

func prepareStacks(pack string, paths []string) error {
	fs, err := assetfs.OpenArchive(pack, nil)
	if err != nil {
		return err
	}
	defer fs.Close()
	// catalog-pilot's folder; packs hold it under the project's old name.
	raw, err := fs.ReadFile("opensro/migration/v1/stack_limits.csv")
	if err != nil {
		return err
	}
	limits, err := stackLimits(raw)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	for _, path := range paths {
		if !itemPart(path) {
			continue
		}
		rows, err := readTable(path)
		if err != nil {
			return err
		}
		if err = applyStacks(rows, limits, found); err != nil {
			return err
		}
	}
	if len(limits) != len(found) {
		return fmt.Errorf("found %d of %d expected stack entries, check the item index", len(found), len(limits))
	}
	preservedStacks = limits
	return nil
}

func applyStacks(rows [][]string, limits map[string]preservedStack, found map[string]bool) error {
	for _, f := range rows {
		if len(f) <= fMaxStack || f[0] != "1" {
			continue
		}
		l, ok := limits[f[1]]
		if !ok {
			continue
		}
		if f[2] != l.code || f[fMaxStack] != l.expected {
			return fmt.Errorf("stale stack baseline for item %s", f[1])
		}
		if found != nil {
			found[f[1]] = true
		}
		f[fMaxStack] = l.keep
	}
	return nil
}
