// Command catalog-pilot stages a private, offline catalog migration rehearsal.
// No database connections or writes into either installation.
package main

import (
	"bytes"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/TrueSRO/TrueSRO/server/internal/assetfs"
	"github.com/TrueSRO/TrueSRO/server/internal/pk2"
)

// The folder inside the packs. It keeps the project's old name: packs made before the
// rename (round 1320) hold it. export-refdata reads the same folder.
const prefix = "opensro/migration/v1/"

func sortedKeys[K ~int | ~string, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) }

type table struct{ rows [][]string }

func (t *table) add(fields ...string) { t.rows = append(t.rows, fields) }

func (t *table) write(p *assetfs.PackWriter, name string) error {
	var data bytes.Buffer
	w := csv.NewWriter(&data)
	if err := w.WriteAll(t.rows); err != nil {
		return err
	}
	return p.AddFile(prefix+name, int64(data.Len()), func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data.Bytes())), nil
	})
}

func main() {
	legacy := flag.String("legacy", "", "old five-volume directory (read only)")
	official := flag.String("official", "", "new five-volume directory (read only)")
	questDir := flag.String("quest-dir", "", "match quest descriptions and map objectives to this gameplay rehearsal quest CSV directory")
	introPrefix := flag.String("intro-prefix", "", "copy legacy intro scripts under this prefix in a private runtime pack")
	gameplay := flag.Bool("gameplay", false, "also prepare remapped gameplay tables and a database rehearsal map for an isolated client")
	runtimeFrom := flag.String("runtime-from", "", "build a private mixed-mode test pack from a full rehearsal")
	check := flag.String("verify", "", "verify a staged pack against the current inputs, using the same flags")
	dest := flag.String("out", "", "a NEW private staging directory outside both installs")
	layers := flag.Bool("legacy-packs", false, "include the installed legacy pack indexes in the ID rehearsal")
	assets := flag.Bool("assets", false, "also inventory all volumes and store the old differences privately")
	flag.Parse()
	if (*questDir != "" && !*gameplay) || *legacy == "" || *official == "" || (*dest == "") == (*check == "") || (*runtimeFrom != "" && (*check != "" || !*assets)) || ((*gameplay || *introPrefix != "") && *runtimeFrom == "") || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if *check != "" {
		err = verify(*legacy, *official, *check, *assets, *layers)
	} else if *runtimeFrom != "" {
		if err = newStage(*legacy, *official, *dest); err == nil {
			err = runtimePack(*legacy, *official, *dest, *runtimeFrom, *layers, *gameplay, *introPrefix, *questDir)
		}
	} else {
		err = run(*legacy, *official, *dest, *assets, *layers)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "catalog-pilot:", err)
		os.Exit(1)
	}
}

func newStage(legacy, official, dest string) error {
	// Resolve even a symlinked parent before creating anything.
	parent, err := filepath.EvalSymlinks(filepath.Dir(filepath.Clean(dest)))
	if err != nil {
		return err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return err
	}
	for _, root := range []string{legacy, official} {
		base, err := os.Stat(root)
		if err != nil {
			return err
		}
		for dir := parent; ; dir = filepath.Dir(dir) {
			st, err := os.Stat(dir)
			if err != nil {
				return err
			}
			if os.SameFile(base, st) {
				return fmt.Errorf("output must be outside %s", root)
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return os.Mkdir(dest, 0700)
}

func run(legacy, official, dest string, assets, layers bool) error {
	if err := newStage(legacy, official, dest); err != nil {
		return err
	}
	pins, packs, fs, err := inputs(legacy, official, assets, layers)
	if err != nil {
		return err
	}
	if fs != nil {
		defer fs.Close()
	}
	var opened []*pk2.Archive
	// Compression workers can still be reading entries after fill returns.
	defer func() {
		for _, a := range opened {
			a.Close()
		}
	}()
	out := filepath.Join(dest, "private-catalog.pk3")
	res, err := assetfs.WritePack(out, assetfs.DefaultPolicy(), 0, true, func(p *assetfs.PackWriter) error {
		var index table
		index.add("volume", "path", "reason", "legacy_sha256", "official_sha256")
		seen := map[string]bool{}
		for _, vol := range volumes(assets) {
			a, err := pk2.Open(filepath.Join(legacy, vol+".pk2"))
			if err != nil {
				return err
			}
			opened = append(opened, a)
			b, err := pk2.Open(filepath.Join(official, vol+".pk2"))
			if err != nil {
				return err
			}
			opened = append(opened, b)
			if vol == "Media" {
				if err := writeCatalog(p, a, b, packs); err != nil {
					return err
				}
			}
			if assets {
				if err := writeDiff(p, vol, a, b, seen, &index); err != nil {
					return err
				}
			}
		}
		if assets {
			if err := index.write(p, "files.csv"); err != nil {
				return err
			}
		}
		// The launcher can patch an archive while the tool runs.
		if err := checkInputs(legacy, official, assets, layers, pins.rows); err != nil {
			return err
		}
		return pins.write(p, "inputs.csv")
	})
	if err != nil {
		return err
	}
	fmt.Printf("Private rehearsal only. Verified %s (%d bytes)\n", out, res.PackBytes)
	return nil
}
