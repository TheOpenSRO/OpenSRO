package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// QuestHud builds the detail and reward windows from one complete layout.
// The split variant leaves the paper and title in a separate parent.
func writeQuestLayout(w *assetfs.PackWriter, src source) error {
	const key = "resinfo/ifquestreward.txt"
	raw, err := src.ReadPath(key)
	if err != nil {
		return err
	}
	for _, control := range []string{"BG", "TITLE", "CLOSE", "DRAG", "CONTENTS", "SCROLL", "GIVEUP"} {
		if !bytes.Contains(raw, []byte("GDR_QUESTREWARD_"+control+":")) {
			return fmt.Errorf("%s missing %s", key, control)
		}
	}
	return addBytes(w, key, raw)
}

// Use the English reward descriptions paired with the gameplay catalog.
// The older quest tables carry English at index 9, the joined rows at 8.
func questEnglish(src source, dir string) (map[string]string, error) {
	if dir == "" {
		return nil, nil
	}
	catalog, err := quest.LoadDir(dir)
	if err != nil {
		return nil, err
	}
	old := map[string]string{}
	for _, part := range []string{"textquest_otherstring.txt", "textquest_speech&name.txt"} {
		raw, err := src.ReadPath(textDir + part)
		if err != nil {
			return nil, err
		}
		text, err := decode(raw)
		if err != nil {
			return nil, err
		}
		for _, row := range textRecords(text, false) {
			f := strings.Split(strings.TrimSuffix(row, "\r"), "\t")
			if len(f) > 9 && f[0] == "1" && old[f[1]] == "" {
				old[f[1]] = strings.TrimSpace(f[9])
			}
		}
	}
	return questLabels(catalog, old), nil
}

var collectQuantity = regexp.MustCompile("Collect ([0-9]+) ")

// A single gather mission can have an outdated target in both the quest
// journal and its detail page. Require both texts to agree on the old
// quantity. Leave ambiguous objectives and unrelated numbers alone.
func questLabels(catalog *quest.Catalog, old map[string]string) map[string]string {
	out := map[string]string{}
	uses := map[string]int{}
	for _, q := range catalog.ByID {
		uses[q.TextPayCon]++
		for _, m := range q.Missions {
			uses[m.Text]++
		}
	}
	for _, q := range catalog.ByID {
		desc := old[q.TextPayCon]
		if !strings.HasPrefix(desc, "<sml2>") || uses[q.TextPayCon] != 1 {
			continue
		}
		out[q.TextPayCon] = desc
		if len(q.Missions) != 1 {
			continue
		}
		m := q.Missions[0]
		if m.Type != quest.MissionGatherFromMonster || m.Count <= 0 || uses[m.Text] != 1 {
			continue
		}
		line := old[m.Text]
		match := collectQuantity.FindAllString(desc, 2)
		if len(match) != 1 || !strings.HasPrefix(line, match[0]) || !strings.Contains(line, "%d") {
			continue
		}
		target := "Collect " + strconv.Itoa(quest.Required(m)) + " "
		if target != match[0] {
			out[m.Text] = strings.Replace(line, match[0], target, 1)
			out[q.TextPayCon] = strings.Replace(desc, match[0], target, 1)
		}
	}
	return out
}

func applyQuestEnglish(text string, labels map[string]string) string {
	rows := strings.Split(text, "\r\n")
	for i, row := range rows {
		f := strings.Split(row, "\t")
		if len(f) > 8 && labels[f[1]] != "" {
			f[8] = labels[f[1]]
			rows[i] = strings.Join(f, "\t")
		}
	}
	return strings.Join(rows, "\r\n")
}
