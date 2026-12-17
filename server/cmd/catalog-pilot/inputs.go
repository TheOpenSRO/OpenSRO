package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
)

func volumes(assets bool) []string {
	if !assets {
		return []string{"Media"}
	}
	return assetfs.BaseNames
}

// Build the list from the two installations. Never use a path supplied by
// the rehearsal pack to open a file on the operator's machine.
func inputs(legacy, official string, assets, layers bool) (table, *assetfs.View, *assetfs.FS, error) {
	var pins table
	pins.add("volume", "legacy_sha256", "official_sha256")
	for _, vol := range volumes(assets) {
		old, err := digest(filepath.Join(legacy, vol+".pk2"))
		if err != nil {
			return pins, nil, nil, err
		}
		new, err := digest(filepath.Join(official, vol+".pk2"))
		if err != nil {
			return pins, nil, nil, err
		}
		if vol == "Media" && old == new {
			return pins, nil, nil, fmt.Errorf("identical Media inputs")
		}
		pins.add(vol, old, new)
	}
	if !layers {
		return pins, nil, nil, nil
	}
	fs, err := assetfs.Open(legacy, assetfs.Options{NoCustom: true, Strict: true})
	if err != nil {
		return pins, nil, nil, err
	}
	packs, err := fs.In("Media")
	if err != nil {
		fs.Close()
		return pins, nil, nil, err
	}
	for _, l := range packs.Layers() {
		if l.Kind == assetfs.KindPack {
			h, err := digest(l.Path)
			if err != nil {
				fs.Close()
				return pins, nil, nil, err
			}
			pins.add(l.Name, h, "")
		} else if l.Name != "Media.pk2" {
			fs.Close()
			return pins, nil, nil, fmt.Errorf("unexpected Media base %s", l.Name)
		}
	}
	return pins, packs, fs, nil
}

func checkInputs(legacy, official string, assets, layers bool, expected [][]string) error {
	actual, _, fs, err := inputs(legacy, official, assets, layers)
	if err != nil {
		return err
	}
	if fs != nil {
		defer fs.Close()
	}
	if len(actual.rows) != len(expected) {
		return fmt.Errorf("different volume or pack list")
	}
	for i, row := range actual.rows {
		if !slices.Equal(row, expected[i]) {
			return fmt.Errorf("%s input mismatch, rebuild the rehearsal", row[0])
		}
	}
	return nil
}

func verify(legacy, official, path string, assets, layers bool) error {
	pack, err := assetfs.OpenArchive(path, nil)
	if err != nil {
		return err
	}
	defer pack.Close()
	raw, err := pack.ReadFile(prefix + "inputs.csv")
	if err != nil {
		return err
	}
	expected, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		return err
	}
	if err := checkInputs(legacy, official, assets, layers, expected); err != nil {
		return err
	}
	fmt.Println("Input fingerprints match. This does not approve a conversion.")
	return nil
}
