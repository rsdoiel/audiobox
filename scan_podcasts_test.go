package audiobox

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Podcasts are managed by the podcast actions, so scan leaves Podcasts/ alone,
// another instance's Podcasts/lan with it. A folder that only shares the name
// deeper in the tree is scanned like any other.
func TestScanSkipsPodcasts(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.AudioDir = t.TempDir()
	for _, rel := range []string{"Music/one.mp3", "Podcasts/Show/ep.mp3", "Podcasts/lan/Show/ep.mp3", "Books/Podcasts/chapter.mp3"} {
		p := filepath.Join(col.cfg.AudioDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	err := col.ScanDirectoriesWithProcessor(func(path string, _ *log.Logger) error {
		rel, err := filepath.Rel(col.cfg.AudioDir, path)
		got = append(got, filepath.ToSlash(rel))
		return err
	}, log.Default())
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"Books/Podcasts/chapter.mp3", "Music/one.mp3"}; !slices.Equal(got, want) {
		t.Errorf("scanned %v, want %v", got, want)
	}
}
