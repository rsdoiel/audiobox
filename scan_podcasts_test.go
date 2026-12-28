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

// A library scanned before Podcasts/ was skipped still has rows for episodes.
// Sweep removes the rows and leaves the files, which the podcast actions own.
// A folder that only shares the name, or differs in case, is library.
func TestSweepRemovesPodcastRows(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.AudioDir = t.TempDir()

	add := func(rel string) {
		t.Helper()
		p := filepath.Join(col.cfg.AudioDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := col.Create(AudioInfo{SchemaType: "MusicRecording", Name: "Zebra", ContentURL: filepath.FromSlash(rel)}); err != nil {
			t.Fatal(err)
		}
	}
	episodes := []string{"Podcasts/Show/ep.mp3", "Podcasts/lan/Show/ep.mp3"}
	library := []string{"Music/one.mp3", "Books/Podcasts/chapter.mp3", "podcasts/two.mp3"}
	for _, rel := range append(slices.Clone(episodes), library...) {
		add(rel)
	}

	n, err := col.Sweep()
	if err != nil {
		t.Fatal(err)
	}
	if n != len(episodes) {
		t.Errorf("removed %d, want %d", n, len(episodes))
	}
	if count, err := col.Count(); err != nil || count != len(library) {
		t.Errorf("count = %d, %v; want %d", count, err, len(library))
	}
	found, err := col.SearchAudioFiles("zebra")
	if err != nil || len(found) != len(library) {
		t.Errorf("search found %d, %v; want %d", len(found), err, len(library))
	}
	for _, rel := range episodes {
		if _, err := os.Stat(filepath.Join(col.cfg.AudioDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("episode file: %v", err)
		}
	}

	// With every library file gone, as with an unmounted drive, the episode
	// rows do not make the rest look like a partly tidied library.
	add(episodes[0])
	for _, rel := range library {
		if err := os.Remove(filepath.Join(col.cfg.AudioDir, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := col.Sweep(); err == nil || n != 0 {
		t.Errorf("Sweep with library files gone = %d, %v; want a refusal", n, err)
	}
}
