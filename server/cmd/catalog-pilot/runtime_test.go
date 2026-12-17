package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pk2/pk2test"
)

func TestItemPart(t *testing.T) {
	old := synthetic(fields(4, 3, "FIRST"), fields(4, 4, "SECOND"))
	next := synthetic(fields(4, 4, "FIRST"))
	extra := fields(4, extensionBase+4, "SECOND")
	if got, err := itemPart(old, next, [][]string{extra}); err != nil || got != strings.Join(extra, "\t")+"\r\n" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range [][][]string{nil, {extra, extra}, {fields(4, 4, "SECOND")}, {fields(4, extensionBase+4, "FIRST")}, {{"1"}}} {
		if _, err := itemPart(old, next, bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestRuntimeText(t *testing.T) {
	src := memory{"idx.txt": "// header\r\npart.txt", "part.txt": "1\t8\t22\tZone\t\t\r\n0\t9\tOff\tX\n1\t10\t22\tLater", "old.txt": "1\t22\tOld\n1\tExtra\tY"}
	list, err := parts(src, "idx.txt")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	got, err := joinText(src, list, true, seen)
	if err != nil || got != "1\t22\tZone\t\t\r\n" {
		t.Fatalf("%q %v", got, err)
	}
	got, err = joinText(src, []string{"old.txt"}, false, seen)
	if err != nil || got != "1\tExtra\tY\r\n" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := joinText(src, []string{"old.txt"}, true, seen); err == nil {
		t.Fatal("accepted unshifted key")
	}
	src["idx.txt"] = "../part.txt"
	if _, err := parts(src, "idx.txt"); err == nil {
		t.Fatal("accepted unsafe part")
	}
}

func TestRuntimePack(t *testing.T) {
	old, next, stage, dest := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "stage"), t.TempDir()
	for _, dir := range []string{old, next} {
		var files []pk2test.Node
		for i, s := range schemas {
			f := fields(s.width, i+1, "CODE")
			if s.name == "skilldata" {
				f = skill(5, 6, "POWER")
			}
			if s.name == "itemdata" {
				if dir == next {
					f[2] = "NEW"
				}
				files = append(files, pk2test.File("itemdata.txt", "itemdata_1.txt"), pk2test.File("itemdata_1.txt", strings.Join(f, "\t")))
			} else {
				files = append(files, pk2test.File(s.name+".txt", strings.Join(f, "\t")))
			}
		}
		if dir == old {
			files = append(files, pk2test.File("textuisystem.txt",
				"1\ttextuisystem\tOld\n0\tDisabled\tSkip\n1\tCustomTab\t\tAccessories\t\n1\tCustomTab\tDuplicate"))
			for _, root := range textRoots {
				if strings.HasPrefix(root, "textquest_") {
					files = append(files, pk2test.File(root+".txt", "1\tLocalQuest\t\tTitle"))
				}
			}
			files = append(files, pk2test.File("textquest_speechname.txt", "1\tLocalQuest\t\tDuplicate\n1\tAliasOnly\t\tExtra"))
			files = append(files, pk2test.File("textdataname.txt", "legacy.txt"), pk2test.File("legacy.txt", "1\tExtra\tLegacy"))
		} else {
			files = append(files, pk2test.File("textdataname.txt", "\xff\xfe"))
			for i, root := range textRoots {
				name := fmt.Sprintf("part%d.txt", i)
				files = append(files, pk2test.File(root+".txt", name), pk2test.File(name, "1\t2\t"+root+"\tHello"))
			}
		}
		for _, vol := range volumes(true) {
			nodes := []pk2test.Node{pk2test.File("common.ddj", "same")}
			if vol == "Media" {
				nodes = append(nodes, pk2test.Folder("server_dep", pk2test.Folder("silkroad", pk2test.Folder("textdata", files...))))
			}
			if vol == "Data" && dir == old {
				nodes = append(nodes, pk2test.File("extra.ddj", "art"), pk2test.File("shared.ddj", "legacy"), pk2test.File("extra.exe", "no"), pk2test.File("area.nvm", "no"))
			}
			if vol == "Map" {
				nodes = append(nodes, pk2test.File("Shared.DDJ", "map"))
			}
			if err := pk2test.Write(filepath.Join(dir, vol+".pk2"), nodes...); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := run(old, next, stage, true, false); err != nil {
		t.Fatal(err)
	}
	if err := runtimePack(old, next, dest, filepath.Join(stage, "private-catalog.pk3"), false, false, "", ""); err != nil {
		t.Fatal(err)
	}
	pack, err := assetfs.OpenArchive(filepath.Join(dest, "private-runtime.pk3"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pack.Close()
	// Keep the official label and append the first active legacy row
	// for each absent UI key, preserving blank language columns.
	ui, err := pack.ReadFile(textDir + "textuisystem.txt")
	if err != nil {
		t.Fatal(err)
	}
	wantUI := "1\ttextuisystem\tHello\r\n1\tCustomTab\t\tAccessories\t\r\n"
	if got, err := decode(ui); err != nil || got != wantUI {
		t.Fatalf("merged UI rows = %q, want %q, error %v", got, wantUI, err)
	}
	idx, err := parts(overlay{pack.View}, "textquest.txt")
	if err != nil || len(idx) != 3 || idx[2] != "textquest_speechname.txt" {
		t.Fatalf("quest index %v: %v", idx, err)
	}
	for _, part := range idx {
		b, err := pack.ReadFile(textDir + part)
		if err != nil {
			t.Fatal(err)
		}
		want := "\tHello\r\n1\tLocalQuest\t\tTitle\r\n"
		if part == idx[2] {
			want += "1\tAliasOnly\t\tExtra\r\n"
		}
		if text, err := decode(b); err != nil || !strings.HasSuffix(text, want) {
			t.Fatalf("quest part %s = %q: %v", part, text, err)
		}
	}
	for _, name := range []string{"shared.ddj", "common.ddj", "extra.exe", "area.nvm", textDir + "characterdata.txt", prefix + "ids.csv"} {
		if _, err := pack.Stat(name); err == nil {
			t.Errorf("unexpected %s", name)
		}
	}
	for name, want := range map[string]string{"extra.ddj": "art", textDir + "itemdata.txt": "itemdata_1.txt\r\nitemdata_opensro_extensions.txt", textDir + "itemdata_opensro_extensions.txt": "1\t1048578\tCODE\t", textDir + "textdata_opensro_extensions.txt": "1\tExtra\tLegacy"} {
		b, err := pack.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decode(b)
		if err != nil || !strings.HasPrefix(got, want) {
			t.Errorf("%s = %q %v", name, got, err)
		}
	}
}

func TestTranslationPlaceholders(t *testing.T) {
	src := memory{"ui.txt": "1\t99\tNULL\tOriginal\tNULL\t0\t null \tNull Island\t\n1\t100\tPause\tOriginal\t0\tNULL"}
	got, err := joinText(src, []string{"ui.txt"}, true, map[string]bool{})
	if err != nil || got != "1\tNULL\tOriginal\t\t0\t\tNull Island\t\r\n1\tPause\tOriginal\t0\t\r\n" {
		t.Fatalf("%q: %v", got, err)
	}
}

func TestPetSetup(t *testing.T) {
	const key = "resinfo/ifcossetup.txt"
	const layout = "GDR_COS_SETUP_ONOFF_RADIOBTN:CIFRadioButton\n" +
		"GDR_COS_SETUP_SCOPE_RADIOBTN:CIFRadioButton\n" +
		"GDR_COS_SETUP_TARGET_CHECKBOX_1:CIFCheckBox\nGDR_COS_SETUP_TARGET_STA_1:CIFStatic\n" +
		"GDR_COS_SETUP_TARGET_CHECKBOX_2:CIFCheckBox\nGDR_COS_SETUP_TARGET_STA_2:CIFStatic\n" +
		"GDR_COS_SETUP_TARGET_CHECKBOX_3:CIFCheckBox\nGDR_COS_SETUP_TARGET_STA_3:CIFStatic\n" +
		"GDR_COS_SETUP_OK_BTN:CIFButton\nGDR_COS_SETUP_CANCEL_BTN:CIFButton\n"
	build := func(s string) error {
		_, err := assetfs.WritePack(filepath.Join(t.TempDir(), "test.pk3"), assetfs.DefaultPolicy(), 0, true, func(w *assetfs.PackWriter) error {
			return writePetSetup(w, memory{key: s})
		})
		return err
	}
	if err := build(layout); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"missing category":       strings.Replace(layout, "TARGET_CHECKBOX_1", "TARGET_CHECKBOX_4", 1),
		"duplicate label":        layout + "GDR_COS_SETUP_TARGET_STA_3:CIFStatic\n",
		"overlapping exclusions": layout + "GDR_COS_SETUP_EXCEPT_TARGET_STA_1:CIFStatic\n",
		"auto move":              layout + "GDR_COS_SETUP_AUTO_MOVE_RADIOBTN:CIFRadioButton\n",
	} {
		if err := build(bad); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
