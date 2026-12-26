package audiobox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// removalFixture subscribes to the test feed (two episodes), and gives each
// episode a downloaded file under Podcasts/test-show/; the second is kept.
func removalFixture(t *testing.T) (*Collection, []PodcastEpisode, []string) {
	t.Helper()
	col, cleanup := setupTestCollection(t)
	t.Cleanup(cleanup)
	srv, _ := newTestFeedServer(t)
	t.Cleanup(srv.Close)
	subscribeFeedAs(t, col, "Test Show", srv.URL)
	col.cfg.PodcastAutoDownload = -1
	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatal(err)
	}
	eps, err := col.ListPodcastEpisodesByShow("Test Show")
	if err != nil || len(eps) != 2 {
		t.Fatalf("want 2 episodes, got %d, %v", len(eps), err)
	}
	dir := filepath.Join(col.cfg.AudioDir, "Podcasts", "test-show")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	var files []string
	for i, ep := range eps {
		rel := filepath.Join("Podcasts", "test-show", []string{"one.mp3", "two.mp3"}[i])
		if err := os.WriteFile(filepath.Join(col.cfg.AudioDir, rel), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := col.db.Exec(`UPDATE podcast_episodes SET content_url = ?, status = ? WHERE id = ?`,
			rel, PodcastStatusDownloaded, ep.ID); err != nil {
			t.Fatal(err)
		}
		files = append(files, filepath.Join(col.cfg.AudioDir, rel))
	}
	return col, eps, files
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestPlanPodcastRemovalChangesNothing(t *testing.T) {
	col, _, files := removalFixture(t)
	p, err := col.PlanPodcastRemoval("Test Show")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Subscribed || p.Delete != 2 || p.Kept != 0 {
		t.Errorf("plan = %+v, want subscribed, 2 to delete, 0 kept", p)
	}
	subs, _ := col.LoadSubscriptions()
	if len(subs) != 1 || !exists(files[0]) || !exists(files[1]) {
		t.Error("a plan must not change anything")
	}
}

func TestRemovePodcastDeletesEpisodesFilesAndFolder(t *testing.T) {
	col, _, files := removalFixture(t)
	if _, err := col.RemovePodcast("Test Show"); err != nil {
		t.Fatal(err)
	}
	if exists(files[0]) || exists(files[1]) || exists(filepath.Dir(files[0])) {
		t.Error("files and their folder should be gone")
	}
	if shows, _ := col.ListPodcastShows(); len(shows) != 0 {
		t.Errorf("show still listed: %+v", shows)
	}
	if subs, _ := col.LoadSubscriptions(); len(subs) != 0 {
		t.Errorf("still subscribed: %+v", subs)
	}
}

func TestRemovePodcastLeavesKeptEpisodes(t *testing.T) {
	col, eps, files := removalFixture(t)
	if _, err := col.SetPodcastEpisodeKeep(eps[1].ID, true); err != nil {
		t.Fatal(err)
	}
	p, err := col.RemovePodcast("Test Show")
	if err != nil {
		t.Fatal(err)
	}
	if p.Delete != 1 || p.Kept != 1 || exists(files[0]) || !exists(files[1]) {
		t.Errorf("want one deleted and the kept one left, got %+v", p)
	}
}

// A show left over from an earlier unsubscribe has no subscription line, and
// must still be removable (issue #6).
func TestRemovePodcastWithoutASubscription(t *testing.T) {
	col, _, files := removalFixture(t)
	if err := col.RemoveSubscription("Test Show"); err != nil {
		t.Fatal(err)
	}
	p, err := col.RemovePodcast("Test Show")
	if err != nil {
		t.Fatal(err)
	}
	if p.Subscribed || p.Delete != 2 || exists(files[0]) {
		t.Errorf("leftover show not removed: %+v", p)
	}
}

func TestRemovePodcastUnknownLabel(t *testing.T) {
	col, _, files := removalFixture(t)
	if _, err := col.RemovePodcast("Nobody"); !errors.Is(err, ErrNoSuchSubscription) {
		t.Errorf("err = %v, want ErrNoSuchSubscription", err)
	}
	if !exists(files[0]) {
		t.Error("another show's file was touched")
	}
}

// Sweep removes empty podcast folders (issue #7) and nothing that holds a file.
func TestSweepRemovesEmptyPodcastFolders(t *testing.T) {
	col, _, files := removalFixture(t)
	empty := filepath.Join(col.cfg.AudioDir, "Podcasts", "gone-show")
	macOnly := filepath.Join(col.cfg.AudioDir, "Podcasts", "mac-show")
	for _, d := range []string{empty, macOnly} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(macOnly, ".DS_Store"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	col.cfg.PodcastRetentionDays = -1 // folders go even with episode sweep off
	if _, err := col.SweepPodcastEpisodes(); err != nil {
		t.Fatal(err)
	}
	if exists(empty) || exists(macOnly) {
		t.Error("empty folders should be gone")
	}
	if !exists(files[0]) || !exists(col.SubscriptionsPath()) {
		t.Error("files must be left alone")
	}
}
