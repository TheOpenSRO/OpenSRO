package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pk2"
)

type file struct {
	entry pk2.Entry
	sum   string
}

// Use lookup-visible files only. Retain the volume even for equal paths:
// a normal pack would override the path across all five volumes.
func inventory(a *pk2.Archive) (map[string]file, error) {
	files := make(map[string]file)
	buf := make([]byte, 256<<10)
	err := a.Walk(func(path string, e pk2.Entry) error {
		if e.IsDir {
			return nil
		}
		r, err := a.OpenEntry(e)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.CopyBuffer(h, r, buf)
		if err != nil {
			return err
		}
		if n != int64(e.Size) {
			return io.ErrUnexpectedEOF
		}
		key := strings.ReplaceAll(assetfs.Latin1ToUTF8(pk2.Fold(path)), "\\", "/")
		if _, dup := files[key]; dup {
			return fmt.Errorf("duplicate archive path %q", key)
		}
		files[key] = file{e, hex.EncodeToString(h.Sum(nil))}
		return nil
	})
	return files, err
}

func digest(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type difference struct {
	volume, path, reason, old, new string
}

func compare(volume string, old, new map[string]file) []difference {
	var rows []difference
	for _, key := range sortedKeys(old) {
		if old[key].sum == new[key].sum {
			continue
		}
		reason := "changed"
		if new[key].sum == "" {
			reason = "legacy-only"
		}
		rows = append(rows, difference{volume, key, reason, old[key].sum, new[key].sum})
	}
	for _, key := range sortedKeys(new) {
		if _, found := old[key]; !found {
			rows = append(rows, difference{volume, key, "official-only", "", new[key].sum})
		}
	}
	return rows
}

// Content addressing keeps even changed tables inert. A hash may appear
// under multiple names or in several volumes. Do not auto-apply aliases.
func writeDiff(p *assetfs.PackWriter, volume string, a, b *pk2.Archive, seen map[string]bool, index *table) error {
	old, err := inventory(a)
	if err != nil {
		return err
	}
	new, err := inventory(b)
	if err != nil {
		return err
	}
	rows := compare(volume, old, new)
	counts := map[string]int{}
	for _, row := range rows {
		index.add(row.volume, row.path, row.reason, row.old, row.new)
		counts[row.reason]++
		if row.old == "" || seen[row.old] {
			continue
		}
		seen[row.old] = true
		e := old[row.path].entry
		err := p.AddFile(prefix+"blobs/"+row.old, int64(e.Size), func() (io.ReadCloser, error) {
			r, err := a.OpenEntry(e)
			if err != nil {
				return nil, err
			}
			return io.NopCloser(r), nil
		})
		if err != nil {
			return err
		}
	}
	fmt.Printf("%s: %v\n", volume, counts)
	return nil
}
