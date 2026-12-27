package audiobox

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A podcast episode's file is owned by the podcast code (its sweep, its
// listened and keep marks, its row's content_url). The duplicates finder does
// not list those files, and merge and keep refuse to move one.

func writePodcastRepeat(t *testing.T, col *Collection) {
	t.Helper()
	dir := filepath.Join(col.cfg.AudioDir, "Podcasts", "MarketPlace")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"July 3.wav", "July 3(1).wav"} {
		path := filepath.Join(dir, f)
		if err := os.WriteFile(path, tinyWAV("Marketplace", "MarketPlace", "July 3", "same"), 0644); err != nil {
			t.Fatal(err)
		}
		// Scan skips Podcasts/, but a library may hold records from before.
		if err := col.ProcessAudioFile(path, log.Default()); err != nil {
			t.Fatal(err)
		}
	}
}

func nameEpisode(t *testing.T, col *Collection, file string) {
	t.Helper()
	if _, err := col.db.Exec(`INSERT INTO podcast_episodes (id, show_label, title, content_url, status) VALUES (?, 'Show', 'ep', ?, 'downloaded')`, "ep-"+file, file); err != nil {
		t.Fatal(err)
	}
}

func TestFinderLeavesPodcastsOut(t *testing.T) {
	s := newCrossSiteServer(t, "")
	buildDuplicatesLibrary(t, s.col)
	if err := s.col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	before, err := s.col.FindDuplicates()
	if err != nil {
		t.Fatal(err)
	}
	writePodcastRepeat(t, s.col)
	after, err := s.col.FindDuplicates()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Repeats) != len(before.Repeats) || len(after.Pairs) != len(before.Pairs) {
		t.Errorf("podcast files changed the report: repeats %d -> %d, pairs %d -> %d", len(before.Repeats), len(after.Repeats), len(before.Pairs), len(after.Pairs))
	}
	for _, r := range after.Repeats {
		for _, f := range r.Files {
			if strings.HasPrefix(f, "Podcasts/") {
				t.Errorf("a podcast file is listed: %s", f)
			}
		}
	}
}

func TestKeepRefusesAnEpisodeFile(t *testing.T) {
	s := newCrossSiteServer(t, "")
	buildDuplicatesLibrary(t, s.col)
	if err := s.col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	for _, drop := range []bool{true, false} {
		keepF, dropF := fafa, fafaCopy
		named := keepF
		if drop {
			named = dropF
		}
		nameEpisode(t, s.col, named)
		_, err := s.col.PlanKeep(keepF, dropF)
		var refused *KeepRefusedError
		if !errors.As(err, &refused) || !strings.Contains(strings.Join(refused.Reasons, " "), "podcast episode") {
			t.Errorf("episode file as drop=%v: err = %v, want a refusal that says podcast episode", drop, err)
		}
		if _, err := s.col.db.Exec(`DELETE FROM podcast_episodes`); err != nil {
			t.Fatal(err)
		}
	}
	// and with no episode row it still plans
	if _, err := s.col.PlanKeep(fafa, fafaCopy); err != nil {
		t.Errorf("PlanKeep without an episode row: %v", err)
	}
}

func TestKeepRefusesAFileUnderPodcasts(t *testing.T) {
	s := newCrossSiteServer(t, "")
	writePodcastRepeat(t, s.col)
	_, err := s.col.PlanKeep("Podcasts/MarketPlace/July 3.wav", "Podcasts/MarketPlace/July 3(1).wav")
	var refused *KeepRefusedError
	if !errors.As(err, &refused) || !strings.Contains(strings.Join(refused.Reasons, " "), "podcast") {
		t.Errorf("err = %v, want a podcast refusal", err)
	}
}

func TestMergeRefusesAnAlbumWithAnEpisodeFile(t *testing.T) {
	s := newCrossSiteServer(t, "")
	buildDuplicatesLibrary(t, s.col)
	if err := s.col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.col.PlanMerge("Fondo", "Fond"); err != nil {
		t.Fatalf("plan before: %v", err)
	}
	nameEpisode(t, s.col, "Albums/Fond/01 Fafa.wav")
	_, err := s.col.PlanMerge("Fondo", "Fond")
	var refused *MergeRefusedError
	if !errors.As(err, &refused) || !strings.Contains(strings.Join(refused.Reasons, " "), "podcast episode") {
		t.Errorf("err = %v, want a refusal that says podcast episode", err)
	}
}
