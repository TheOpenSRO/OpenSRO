package systems

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The in-client Help window renders copies of docs/*.md that
// client/tools/bundle_docs.sh writes under client/docs/. The release build
// regenerates them, but a local Godot run shows the committed copies -- so a
// doc edited in docs/ without re-running the bundler would read differently
// in the client than in the repo. Keep the two identical.
func TestBundledClientDocsMatchSource(t *testing.T) {
	repoRoot := filepath.Join("..", "..", "..")
	// The help pages with their translations (HELP_PLAYING.de.md, ...).
	names := []string{"DEBUG_TOOLS.md"}
	pages, err := filepath.Glob(filepath.Join(repoRoot, "docs", "HELP_*.md"))
	if err != nil || len(pages) < 8 {
		t.Fatalf("docs/HELP_*.md: %d pages, %v", len(pages), err)
	}
	for _, page := range pages {
		names = append(names, filepath.Base(page))
	}
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(repoRoot, "docs", name))
		if err != nil {
			t.Fatalf("reading docs/%s: %v", name, err)
		}
		bundled, err := os.ReadFile(filepath.Join(repoRoot, "client", "docs", name))
		if err != nil {
			t.Fatalf("reading client/docs/%s (run client/tools/bundle_docs.sh): %v", name, err)
		}
		if !bytes.Equal(src, bundled) {
			t.Errorf("client/docs/%s differs from docs/%s -- run client/tools/bundle_docs.sh and commit the result", name, name)
		}
	}
}
