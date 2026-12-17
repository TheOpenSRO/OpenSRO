package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// A rehearsal is never itself mounted. Recheck both archive sets and
// materialize only the entries the existing mixed-mode readers can use.
func runtimePack(legacy, official, dest, trial string, layers, gameplay bool, introPrefix, questDir string) error {
	if err := verify(legacy, official, trial, true, layers); err != nil {
		return err
	}
	pilot, err := assetfs.OpenArchive(trial, nil)
	if err != nil {
		return err
	}
	defer pilot.Close()
	base, err := assetfs.Open(official, assetfs.Options{Mode: assetfs.ModePK2, NoCustom: true, Strict: true})
	if err != nil {
		return err
	}
	defer base.Close()
	for _, volume := range volumes(true) {
		if _, err := base.In(volume); err != nil {
			return err
		}
	}
	if len(base.Layers()) != len(volumes(true)) {
		return fmt.Errorf("expected only official base PK2 files")
	}
	media, err := base.In("Media")
	if err != nil {
		return err
	}
	old, err := assetfs.Open(legacy, assetfs.Options{NoCustom: true, Strict: true})
	if err != nil {
		return err
	}
	defer old.Close()
	src, err := old.In("Media")
	if err != nil {
		return err
	}
	if !layers && len(src.Layers()) != 1 {
		return fmt.Errorf("use a base-only legacy directory or rehearse with -legacy-packs")
	}
	var quests *quest.Catalog
	if questDir != "" {
		quests, err = quest.LoadDir(questDir)
		if err != nil {
			return err
		}
	}
	out := filepath.Join(dest, "private-runtime.pk3")
	res, err := assetfs.WritePack(out, assetfs.DefaultPolicy(), 0, true, func(w *assetfs.PackWriter) error {
		if err := runtimeItems(w, pilot, src, media); err != nil {
			return err
		}
		if err := runtimeText(w, src, media, quests); err != nil {
			return err
		}
		if introPrefix != "" {
			if err := runtimeIntros(w, src, base.View, introPrefix); err != nil {
				return err
			}
		}
		if gameplay {
			if err := writeMaps(w, overlay{src}, overlay{media}, quests); err != nil {
				return err
			}
			if err := writeQuestLayout(w, overlay{src}); err != nil {
				return err
			}
			if err := writeGlow(w, overlay{src}, overlay{media}); err != nil {
				return err
			}
			if err := gameplayTables(w, overlay{src}, overlay{media}, dest); err != nil {
				return err
			}
		}
		if err := runtimeArt(w, pilot, src, base); err != nil {
			return err
		}
		return verify(legacy, official, trial, true, layers)
	})
	if err != nil {
		return err
	}
	fmt.Printf("Verified private client test pack %s (%d files, %d bytes)\n", out, res.Stats.Files, res.PackBytes)
	return nil
}

func staged(pilot *assetfs.FS, name string, width int) ([][]string, error) {
	raw, err := pilot.ReadFile(prefix + name + ".csv")
	if err != nil {
		return nil, err
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = width
	return r.ReadAll()
}

func addBytes(w *assetfs.PackWriter, key string, data []byte) error {
	return w.AddFile(key, int64(len(data)), func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	})
}

func absent(v *assetfs.View, key string) (bool, error) {
	_, err := v.Stat(key)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	return false, err
}

// Recompute every extension from the pinned catalogs. Never let a staged
// row replace, omit or silently change an active item.
func itemPart(old, official catalog, rows [][]string) (string, error) {
	var part strings.Builder
	n := 0
	for _, id := range sortedKeys(old.byID) {
		row := old.byID[id]
		if official.byCode[row[2]] != 0 {
			continue
		}
		target := extensionBase + id
		if n >= len(rows) || official.byID[target] != nil {
			return "", fmt.Errorf("missing item or occupied target %d", target)
		}
		expected := slices.Clone(row)
		expected[1] = strconv.Itoa(target)
		if !slices.Equal(rows[n], expected) {
			return "", fmt.Errorf("staged item mismatch at %d", id)
		}
		part.WriteString(strings.Join(rows[n], "\t") + "\r\n")
		n++
	}
	if n != len(rows) {
		return "", fmt.Errorf("unexpected staged items")
	}
	return part.String(), nil
}

func runtimeItems(w *assetfs.PackWriter, pilot *assetfs.FS, src, media *assetfs.View) error {
	s := itemSchema
	old, err := read(overlay{src}, s)
	if err != nil {
		return err
	}
	official, err := read(overlay{media}, s)
	if err != nil {
		return err
	}
	rows, err := staged(pilot, "extensions/itemdata", s.width)
	if err != nil {
		return err
	}
	part, err := itemPart(old, official, rows)
	if err != nil {
		return err
	}
	if part == "" {
		return nil
	}
	const name = "itemdata_opensro_extensions.txt"
	ok, err := absent(media, textDir+name)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("existing %s", name)
	}
	index, err := parts(overlay{media}, "itemdata.txt")
	if err != nil {
		return err
	}
	if err := addText(w, name, part); err != nil {
		return err
	}
	fmt.Printf("Items: %d official, %d extensions\n", len(official.byID), len(rows))
	return addText(w, "itemdata.txt", strings.Join(append(index, name), "\r\n")+"\r\n")
}

func art(key string) bool {
	if key == "vplus/vfont.ttf" {
		return true
	} // UiBuilder fallback when no system face is available.
	switch path.Ext(key) {
	case ".ddj", ".dds", ".bsr", ".bms", ".bmt", ".bsk", ".ban", ".efp", ".wav", ".ogg", ".png", ".bmp", ".tga":
		return true
	}
	return false
}

// PK3 names are shared across volumes. Admit only missing visual/audio
// paths. An existing path anywhere (even an identical file omitted from
// files.csv) belongs to the official base. Never pick a volume by order.
func runtimeArt(w *assetfs.PackWriter, pilot *assetfs.FS, src *assetfs.View, base *assetfs.FS) error {
	rows, err := staged(pilot, "files", 5)
	if err != nil {
		return err
	}
	if len(rows) == 0 || !slices.Equal(rows[0], []string{"volume", "path", "reason", "legacy_sha256", "official_sha256"}) {
		return fmt.Errorf("invalid file inventory")
	}
	blobs := map[string]string{}
	for _, r := range rows[1:] {
		if r[2] != "legacy-only" || !art(r[1]) {
			continue
		}
		k, err := assetfs.Key(r[1])
		if err != nil || k != r[1] || len(r[3]) != 64 {
			return fmt.Errorf("bad asset %q", r[1])
		}
		if h, found := blobs[k]; found && h != r[3] {
			return fmt.Errorf("ambiguous art %s", k)
		}
		blobs[k] = r[3]
	}
	// Visible custom art takes precedence over a legacy blob of the same name.
	err = src.Walk(func(i assetfs.Info) error {
		if i.IsDir || i.Layer.Kind != assetfs.KindPack {
			return nil
		}
		k, err := assetfs.Key(i.Path)
		if err != nil {
			return err
		}
		if art(k) {
			blobs[k] = ""
		}
		return nil
	})
	if err != nil {
		return err
	}
	added, custom := 0, 0
	for _, k := range sortedKeys(blobs) {
		ok, err := absent(base.View, k)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		h := blobs[k]
		var data []byte
		if h == "" {
			data, err = src.ReadFile(k)
			custom++
		} else {
			data, err = pilot.ReadFile(prefix + "blobs/" + h)
			if err == nil && fmt.Sprintf("%x", sha256.Sum256(data)) != h {
				return fmt.Errorf("digest mismatch for %s", k)
			}
		}
		if err != nil {
			return err
		}
		if err := addBytes(w, k, data); err != nil {
			return err
		}
		added++
	}
	fmt.Printf("Added %d missing resources (%d custom)\n", added, custom)
	return nil
}
