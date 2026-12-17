package main

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

func addText(w *assetfs.PackWriter, name, text string) error {
	units := utf16.Encode([]rune(text))
	raw := make([]byte, 2+2*len(units))
	binary.LittleEndian.PutUint16(raw, 0xfeff)
	for i, u := range units {
		binary.LittleEndian.PutUint16(raw[2+i*2:], u)
	}
	return addBytes(w, textDir+name, raw)
}

func parts(src source, root string) ([]string, error) {
	raw, err := src.ReadPath(textDir + root)
	if err != nil {
		return nil, err
	}
	text, err := decode(raw)
	if err != nil {
		return nil, err
	}
	var list []string
	for _, line := range strings.Split(text, "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.HasPrefix(name, "//") {
			continue
		}
		if strings.ContainsAny(name, "/\\:\t") || !strings.HasSuffix(strings.ToLower(name), ".txt") {
			return nil, fmt.Errorf("%s: expected a list of table parts", root)
		}
		list = append(list, name)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("empty index %s", root)
	}
	return list, nil
}

// Indexed translations use CRLF between records and bare LF for line
// breaks inside a field. Both client readers expect one line per key.
// Fold embedded breaks to spaces, preserving columns and explicit markup.
// Legacy tables and LF-only exports already have one record per line.
func textRecords(text string, indexed bool) []string {
	if indexed && strings.Contains(text, "\r\n") {
		rows := strings.Split(text, "\r\n")
		for i, row := range rows {
			rows[i] = strings.ReplaceAll(row, "\n", " ")
		}
		return rows
	}
	return strings.Split(text, "\n")
}

// The newer parts put a numeric row ID before the key. Keep all language
// fields, including empty ones, in the order expected by UiTextTable.
func joinText(src source, list []string, shifted bool, seen map[string]bool) (string, error) {
	var out strings.Builder
	for _, name := range list {
		raw, err := src.ReadPath(textDir + name)
		if err != nil {
			return "", err
		}
		text, err := decode(raw)
		if err != nil {
			return "", err
		}
		for i, line := range textRecords(text, shifted) {
			f := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
			if f[0] != "1" {
				continue
			}
			if shifted {
				if len(f) < 3 {
					return "", fmt.Errorf("%s:%d short text row", name, i+1)
				}
				if _, err := strconv.ParseUint(f[1], 10, 32); err != nil {
					return "", fmt.Errorf("%s:%d expected numeric row ID", name, i+1)
				}
				f = f[1:]
				f[0] = "1"
			}
			if len(f) < 2 || f[1] == "" || seen[f[1]] {
				continue
			}
			// An untranslated field can contain a literal NULL. Both
			// language readers would select it as a Latin translation.
			for j := 3; j < len(f); j++ {
				if strings.EqualFold(strings.TrimSpace(f[j]), "NULL") {
					f[j] = ""
				}
			}
			seen[f[1]] = true
			out.WriteString(strings.Join(f, "\t") + "\r\n")
		}
	}
	return out.String(), nil
}

var textRoots = []string{
	"textdata_object", "textdata_equip&skill", "textuisystem", "textzonename", "texthelp", "textevent",
	"textquest_queststring", "textquest_speech&name", "textquest_otherstring",
}

func runtimeText(w *assetfs.PackWriter, src, media *assetfs.View, catalog *quest.Catalog) error {
	english, err := questEnglish(overlay{src}, catalog)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	raw, err := media.ReadFile(textDir + "textdataname.txt")
	if err != nil {
		return err
	}
	indexText, err := decode(raw)
	if err != nil {
		return err
	}
	if strings.TrimSpace(indexText) != "" {
		return fmt.Errorf("unsupported nonempty official name index")
	}
	for _, name := range []string{"textquest_speechname.txt", "textdata_opensro_extensions.txt"} {
		ok, err := absent(media, textDir+name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("existing %s", name)
		}
	}
	for _, root := range textRoots {
		list, err := parts(overlay{media}, root+".txt")
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		if strings.HasPrefix(root, "textdata_") {
			seen = names
		}
		text, err := joinText(overlay{media}, list, true, seen)
		if err != nil {
			return err
		}
		if text == "" {
			return fmt.Errorf("no rows for %s", root)
		}
		if root == "textuisystem" || strings.HasPrefix(root, "textquest_") {
			// Legacy menus and quests can reference labels absent
			// from every official part. Keep the official row on conflicts.
			fallbacks := []string{root + ".txt"}
			if root == "textquest_speech&name" {
				// Some older catalogs add local quests to the NPC greeting file.
				const alias = "textquest_speechname.txt"
				missing, err := absent(src, textDir+alias)
				if err != nil {
					return err
				}
				if !missing {
					fallbacks = append(fallbacks, alias)
				}
			}
			extra, err := joinText(overlay{src}, fallbacks, false, seen)
			if err != nil {
				return err
			}
			text += extra
			if strings.HasPrefix(root, "textquest_") && len(english) > 0 {
				text = applyQuestEnglish(text, english)
			}
			fmt.Printf("%s keys: %d including %d fallbacks\n", root, len(seen), strings.Count(extra, "\n"))
		}
		if root == "textquest_speech&name" {
			root = "textquest_speechname"
		}
		if err := addText(w, root+".txt", text); err != nil {
			return err
		}
	}
	// QuestTables follows this index, while NPC greetings read the
	// flattened speech file directly. Point both at the same rows.
	const quests = "textquest_otherstring.txt\r\ntextquest_queststring.txt\r\ntextquest_speechname.txt\r\n"
	if err := addText(w, "textquest.txt", quests); err != nil {
		return err
	}
	// Add only absent keys after both official tables, including custom names.
	list, err := parts(overlay{src}, "textdataname.txt")
	if err != nil {
		return err
	}
	extra, err := joinText(overlay{src}, list, false, names)
	if err != nil {
		return err
	}
	index := "textdata_object.txt\r\ntextdata_equip&skill.txt\r\n"
	if extra != "" {
		const name = "textdata_opensro_extensions.txt"
		if err := addText(w, name, extra); err != nil {
			return err
		}
		index += name + "\r\n"
	}
	fmt.Printf("Name keys: %d including %d fallbacks\n", len(names), strings.Count(extra, "\n"))
	return addText(w, "textdataname.txt", index)
}
