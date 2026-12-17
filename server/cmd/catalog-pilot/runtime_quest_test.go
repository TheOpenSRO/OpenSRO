package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

func TestIndexedMultilineFields(t *testing.T) {
	src := memory{
		"talk.txt": "1\t101\tGREETING\tfirst\nsecond\t0\t0\t0\t0\t0\tHello\ntraveler.\t\nMore\r\n" +
			"0\t102\tOFF\tskipped\nline\r\n1\t103\tDETAIL\tTitle\t0\t0\t0\t0\t0\t<sml2>\n<strong>Goal</strong><br>Done\r\n",
		"lf.txt": "1\t1\tFIRST\tA\n1\t2\tSECOND\tB\n",
	}
	got, err := joinText(src, []string{"talk.txt", "lf.txt"}, true, map[string]bool{})
	want := "1\tGREETING\tfirst second\t0\t0\t0\t0\t0\tHello traveler.\t More\r\n" +
		"1\tDETAIL\tTitle\t0\t0\t0\t0\t0\t<sml2> <strong>Goal</strong><br>Done\r\n" +
		"1\tFIRST\tA\r\n1\tSECOND\tB\r\n"
	if err != nil || got != want {
		t.Fatalf("records %q: %v", got, err)
	}
}

func TestQuestLabels(t *testing.T) {
	dir := t.TempDir()
	m := quest.Mission{Type: quest.MissionGatherFromMonster, Count: 12, Text: "PROGRESS"}
	q := &quest.Quest{ID: 7, Code: "TEST", TextPayCon: "DESC", Missions: []quest.Mission{m}}
	if err := quest.WriteDir(dir, []*quest.Quest{q}); err != nil {
		t.Fatal(err)
	}
	src := memory{
		"textquest_otherstring.txt": "1\tDESC" + strings.Repeat("\t", 8) + "<sml2>Collect 20 stones<br>Reward 20 coins",
		"textquest_speech&name.txt": "1\tPROGRESS" + strings.Repeat("\t", 8) + "Collect 20 stones (%d)",
	}
	catalog, err := quest.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	labels, err := questEnglish(src, catalog)
	if err != nil {
		t.Fatal(err)
	}
	if labels["DESC"] != "<sml2>Collect 12 stones<br>Reward 20 coins" || labels["PROGRESS"] != "Collect 12 stones (%d)" {
		t.Fatal(labels)
	}
	in := "1\tDESC\tSource\t0\t0\t0\t0\t0\tEnglish\tOther\r\n"
	if got := applyQuestEnglish(in, labels); got != strings.Replace(in, "English", labels["DESC"], 1) {
		t.Fatal(got)
	}
	for _, desc := range []string{"<sml2>Collect 17 stones", "<sml2>Collect 20 stones and Collect 20 gems"} {
		got := questLabels(quest.NewCatalog([]*quest.Quest{q}), map[string]string{"DESC": desc, "PROGRESS": "Collect 20 stones (%d)"})
		if got["DESC"] != desc || got["PROGRESS"] != "" {
			t.Fatal(got)
		}
	}
}

func TestQuestLayout(t *testing.T) {
	const key = "resinfo/ifquestreward.txt"
	fixture := "GDR_QUESTREWARD_BG:CIFStatic\nGDR_QUESTREWARD_TITLE:CIFStatic\nGDR_QUESTREWARD_CLOSE:CIFCloseButton\nGDR_QUESTREWARD_DRAG:CIFDragableArea\nGDR_QUESTREWARD_CONTENTS:CIFPML\nGDR_QUESTREWARD_SCROLL:CIFVerticalScroll\nGDR_QUESTREWARD_GIVEUP:CIFButton\n"
	build := func(s string) error {
		_, err := assetfs.WritePack(filepath.Join(t.TempDir(), "test.pk3"), assetfs.DefaultPolicy(), 0, true, func(w *assetfs.PackWriter) error { return writeQuestLayout(w, memory{key: s}) })
		return err
	}
	if err := build(fixture); err != nil {
		t.Fatal(err)
	}
	if err := build(strings.Replace(fixture, "_BG:", "_SUBTITLE:", 1)); err == nil {
		t.Fatal("accepted a window without paper")
	}
}
