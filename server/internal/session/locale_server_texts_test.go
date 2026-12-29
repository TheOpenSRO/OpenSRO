package session

import (
	"encoding/json"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The client translates the server's sentences by their English text
// (client/locale/*.json, server_texts; round 1276). A sentence changed here
// would lose its translation without a word: each one there must still be a
// text of the server.
func TestClientTranslatesSentencesTheServerWrites(t *testing.T) {
	blank := regexp.MustCompile(`%[-+0-9.]*[a-z]|\{\w+\}`)
	written := map[string]bool{}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files := token.NewFileSet()
		var s scanner.Scanner
		s.Init(files.AddFile(path, files.Base(), len(src)), src, nil, 0)
		for {
			_, tok, lit := s.Scan()
			if tok == token.EOF {
				return nil
			}
			if tok == token.STRING {
				if text, err := strconv.Unquote(lit); err == nil {
					written[blank.ReplaceAllString(text, "\x00")] = true
				}
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	languages, err := filepath.Glob("../../../client/locale/*.json")
	if err != nil || len(languages) == 0 {
		t.Skip("no client beside this server")
	}
	for _, path := range languages {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var language struct {
			ServerTexts map[string]string `json:"server_texts"`
		}
		if err := json.Unmarshal(raw, &language); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for english := range language.ServerTexts {
			if !written[blank.ReplaceAllString(english, "\x00")] {
				t.Errorf("%s: the server does not write %q", filepath.Base(path), english)
			}
		}
	}
}
