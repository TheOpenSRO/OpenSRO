//go:build standalone

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TrueSRO/TrueSRO/server/internal/assetfs"
	"github.com/TrueSRO/TrueSRO/server/internal/refdata"
)

// The download's no-argument shortcut is deliberately absent from operator builds.
func init() {
	localCatalogue = loadLocalCatalogue
}

func loadLocalCatalogue() (*refdata.CreatableSet, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return readLocalCatalogue(filepath.Join(filepath.Dir(exe), "pk2"))
}

// Follow the same part order and character creation rules as export-refdata.
// Read only archive entries, never disk paths supplied by a table index.
func readLocalCatalogue(dir string) (*refdata.CreatableSet, error) {
	archives, err := assetfs.Open(dir, assetfs.Options{Strict: true, NoCustom: true})
	if err != nil {
		return nil, err
	}
	defer archives.Close()
	media, err := archives.In("Media")
	if err != nil {
		return nil, err
	}
	ex := refdata.NewCreatableExtractor()
	for _, table := range []struct {
		index string
		add   func([]string) bool
	}{
		{"characterdata.txt", ex.AddCharacterRow},
		{"itemdata.txt", ex.AddItemRow},
	} {
		raw, err := media.ReadFile(assetfs.TextDataDir + "/" + table.index)
		if err != nil {
			return nil, err
		}
		for _, name := range assetfs.IndexNames(raw) {
			part, err := media.ReadFile(assetfs.TextDataDir + "/" + name)
			if errors.Is(err, os.ErrNotExist) {
				continue // Like Inputs.Expand, skip absent optional parts.
			}
			if err != nil {
				return nil, err
			}
			for line := range strings.Lines(assetfs.DecodeText(part)) {
				if !strings.HasPrefix(line, "//") {
					table.add(strings.Split(strings.TrimRight(line, "\r\n"), "\t"))
				}
			}
		}
	}
	set := ex.Set()
	var bodies, items bool
	for _, row := range set.Rows() {
		bodies = bodies || row.Kind == refdata.CreatableModel
		items = items || row.Kind == refdata.CreatableItem
	}
	if !bodies || !items {
		return nil, fmt.Errorf("missing player models or starter items in %s", dir)
	}
	return set, nil
}
