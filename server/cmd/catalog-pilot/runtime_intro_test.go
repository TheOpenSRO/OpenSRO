package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pk2/pk2test"
)

func TestRuntimeIntroNamespace(t *testing.T) {
	open := func(volume string, files ...pk2test.Node) *assetfs.FS {
		dir := t.TempDir()
		if err := pk2test.Write(filepath.Join(dir, volume+".pk2"),
			pk2test.Folder("script", pk2test.Folder("intro", files...))); err != nil {
			t.Fatal(err)
		}
		fs, err := assetfs.Open(dir, assetfs.Options{NoCustom: true, Strict: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { fs.Close() })
		return fs
	}
	const payload = "\xff\xfeA\x00\r\x00\n\x00"
	old := open("Media", pk2test.File("Scene.TXT", payload), pk2test.File("Scene - copy.txt", payload),
		pk2test.File("other.scc", "ignore"), pk2test.Folder("nested", pk2test.File("hidden.txt", payload)))
	base := open("Media", pk2test.File("scene.txt", "original"))
	conflict := open("Data", pk2test.File("old_scene.txt", "other volume"))
	src, err := old.In("Media")
	if err != nil {
		t.Fatal(err)
	}
	build := func(target *assetfs.FS, prefix string) (string, error) {
		out := filepath.Join(t.TempDir(), "test.pk3")
		_, err := assetfs.WritePack(out, assetfs.DefaultPolicy(), 0, true, func(w *assetfs.PackWriter) error {
			return runtimeIntros(w, src, target.View, prefix)
		})
		return out, err
	}
	out, err := build(base, "old_")
	if err != nil {
		t.Fatal(err)
	}
	pack, err := assetfs.OpenArchive(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pack.Close()
	list, err := pack.ReadDir("script/intro")
	if err != nil || len(list) != 2 {
		t.Fatalf("intro files: %v, %v", list, err)
	}
	for _, name := range []string{"old_scene.txt", "old_scene - copy.txt"} {
		raw, err := pack.ReadFile(introDir + name)
		if err != nil || string(raw) != payload {
			t.Fatalf("%s: %q %v", name, raw, err)
		}
	}
	if _, err := build(conflict, "old_"); err == nil || !strings.Contains(err.Error(), "replace") {
		t.Fatalf("collision: %v", err)
	}
	for _, bad := range []string{"", "../", "a/b", strings.Repeat("x", 60)} {
		if _, err := build(base, bad); err == nil {
			t.Errorf("accepted prefix %q", bad)
		}
	}
}
