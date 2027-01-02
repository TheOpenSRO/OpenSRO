//go:build standalone

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/TrueSRO/TrueSRO/server/internal/pk2/pk2test"
)

func TestDownloadCatalogue(t *testing.T) {
	dir := t.TempDir()
	if _, err := readLocalCatalogue(dir); err == nil {
		t.Fatal("empty pk2 folder accepted")
	}
	row := func(id, code, kind string) string {
		cols := strings.Split(strings.Repeat("0 ", 99)+"0", " ")
		cols[0], cols[1], cols[2] = "1", id, code
		cols[9], cols[10] = kind, "1"
		return strings.Join(cols, "\t") + "\r\n"
	}
	err := pk2test.Write(filepath.Join(dir, "Media.pk2"),
		pk2test.Folder("server_dep", pk2test.Folder("silkroad", pk2test.Folder("textdata",
			pk2test.File("characterdata.txt", "characterdata_1.txt\n"),
			pk2test.File("characterdata_1.txt", row("10", "CHAR_TEST", "1")),
			pk2test.File("itemdata.txt", "itemdata_2.txt\nitemdata_1.txt\n"),
			pk2test.File("itemdata_2.txt", row("20", "IGNORED", "3")),
			pk2test.File("itemdata_1.txt", row("20", "ITEM_TEST_A_DEF", "3")),
		))))
	if err != nil {
		t.Fatal(err)
	}
	catalogue, err := readLocalCatalogue(dir)
	if err != nil {
		t.Fatal(err)
	}
	if catalogue.Len() != 2 {
		t.Fatalf("got %d entries, want one body and one starter item", catalogue.Len())
	}
}
