package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
)

const introDir = "script/intro/"

var (
	introPrefixPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	introStemPattern   = regexp.MustCompile(`^[a-zA-Z0-9_ -]{1,64}$`)
)

// The title loader accepts spaces in a full archive path. Keep every
// selectable name, even when several files share the same camera path.
func runtimeIntros(w *assetfs.PackWriter, src, base *assetfs.View, prefix string) error {
	if !introPrefixPattern.MatchString(prefix) {
		return fmt.Errorf("invalid intro prefix %q", prefix)
	}
	entries, err := src.ReadDir("script/intro")
	if err != nil {
		return err
	}
	n := 0
	for _, entry := range entries {
		if entry.IsDir || !strings.HasSuffix(strings.ToLower(entry.Name), ".txt") {
			continue
		}
		stem := prefix + entry.Name[:len(entry.Name)-len(".txt")]
		if !introStemPattern.MatchString(stem) {
			return fmt.Errorf("intro name outside the title loader's format: %q", stem)
		}
		key := introDir + strings.ToLower(stem) + ".txt"
		ok, err := absent(base, key)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("intro would replace an existing resource: %s", key)
		}
		raw, err := src.ReadFile(entry.Path)
		if err != nil {
			return err
		}
		if len(raw) == 0 {
			return fmt.Errorf("empty intro %s", entry.Name)
		}
		if err := addBytes(w, key, raw); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return fmt.Errorf("no intro scripts in %s", introDir)
	}
	fmt.Printf("Added %d private intro scripts under %s%s\n", n, introDir, prefix)
	return nil
}
