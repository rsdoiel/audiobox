package audiobox

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type testFeedItem struct {
	guid string
	pub  time.Time
}

// newMutableFeedServer serves a feed built from *items on every request (no
// ETag, so each sync re-reads it in full). Each item's enclosure points at
// audioURL, so a test can count and shape the downloads.
func newMutableFeedServer(t *testing.T, label, audioURL string, items *[]testFeedItem) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>%s</title>`, label)
		for _, it := range *items {
			fmt.Fprintf(w, `<item><title>Title %s</title><guid>%s</guid><pubDate>%s</pubDate>`+
				`<enclosure url="%s/%s.mp3" length="10" type="audio/mpeg"/></item>`,
				it.guid, it.guid, it.pub.UTC().Format(http.TimeFormat), audioURL, it.guid)
		}
		fmt.Fprint(w, `</channel></rss>`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func subscribeTo(t *testing.T, col *Collection, label, feedURL string) {
	t.Helper()
	dir := filepath.Join(col.cfg.AudioDir, "Podcasts")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	line := fmt.Sprintf("- [%s](%s)\n", label, feedURL)
	if err := os.WriteFile(filepath.Join(dir, "subscriptions.md"), []byte(line), 0644); err != nil {
		t.Fatalf("write subscriptions.md: %v", err)
	}
}

// fiveItems returns ep-1 (oldest) .. ep-5 (newest), all published in the past.
func fiveItems() []testFeedItem {
	var items []testFeedItem
	for i := 1; i <= 5; i++ {
		items = append(items, testFeedItem{
			guid: fmt.Sprintf("ep-%d", i),
			pub:  time.Date(2026, 8, i, 12, 0, 0, 0, time.UTC),
		})
	}
	return items
}

func statusByGUID(t *testing.T, col *Collection, feedURL string) map[string]PodcastEpisode {
	t.Helper()
	eps, err := col.ListPodcastEpisodes(feedURL)
	if err != nil {
		t.Fatalf("ListPodcastEpisodes: %v", err)
	}
	m := map[string]PodcastEpisode{}
	for _, e := range eps {
		m[e.GUID] = e
	}
	return m
}

func TestPodcastAutoDownloadConfig(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()

	for _, tc := range []struct{ cfg, want int }{{0, 3}, {-1, 0}, {-9, 0}, {1, 1}, {7, 7}} {
		col.cfg.PodcastAutoDownload = tc.cfg
		if got := col.PodcastAutoDownload(); got != tc.want {
			t.Errorf("PodcastAutoDownload() with cfg %d = %d, want %d", tc.cfg, got, tc.want)
		}
	}
}

func TestSyncPodcastsAutoDownloadsNewestThree(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.PodcastAutoDownload = 0 // unset means the default of 3

	audioSrv, hits := newAudioTestServer(t, []byte("fake mp3"), "audio/mpeg")
	defer audioSrv.Close()
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)

	res, err := col.SyncPodcasts()
	if err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}
	if res.NewEpisodes != 5 {
		t.Errorf("NewEpisodes = %d, want 5", res.NewEpisodes)
	}
	if res.Downloaded != 3 {
		t.Errorf("Downloaded = %d, want 3", res.Downloaded)
	}
	if len(res.Errors) != 0 {
		t.Errorf("unexpected errors: %+v", res.Errors)
	}
	if *hits != 3 {
		t.Errorf("audio fetches = %d, want 3", *hits)
	}
	got := statusByGUID(t, col, feed.URL)
	for _, g := range []string{"ep-5", "ep-4", "ep-3"} {
		if got[g].Status != PodcastStatusDownloaded {
			t.Errorf("%s status = %q, want downloaded", g, got[g].Status)
		}
	}
	for _, g := range []string{"ep-2", "ep-1"} {
		if got[g].Status != PodcastStatusNew {
			t.Errorf("%s status = %q, want new", g, got[g].Status)
		}
	}
}

func TestSyncPodcastsAutoDownloadDisabled(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.PodcastAutoDownload = -1

	audioSrv, hits := newAudioTestServer(t, []byte("fake mp3"), "audio/mpeg")
	defer audioSrv.Close()
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)

	res, err := col.SyncPodcasts()
	if err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}
	if res.Downloaded != 0 || *hits != 0 {
		t.Errorf("Downloaded = %d, audio fetches = %d; want 0 and 0", res.Downloaded, *hits)
	}
}

func TestSyncPodcastsAutoDownloadHonoursConfiguredCap(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.PodcastAutoDownload = 1

	audioSrv, _ := newAudioTestServer(t, []byte("fake mp3"), "audio/mpeg")
	defer audioSrv.Close()
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)

	res, err := col.SyncPodcasts()
	if err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}
	if res.Downloaded != 1 {
		t.Errorf("Downloaded = %d, want 1", res.Downloaded)
	}
}

// A download that fails must not fail the sync: the episodes stay cataloged
// as new, and the failure is reported against the feed.
func TestSyncPodcastsAutoDownloadFailureIsReported(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.PodcastAutoDownload = 0

	audioSrv, _ := newAudioTestServer(t, []byte("<html>"), "text/html")
	defer audioSrv.Close()
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)

	res, err := col.SyncPodcasts()
	if err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}
	if res.NewEpisodes != 5 || res.Downloaded != 0 {
		t.Errorf("NewEpisodes = %d, Downloaded = %d; want 5 and 0", res.NewEpisodes, res.Downloaded)
	}
	if res.Errors[feed.URL] == "" {
		t.Errorf("expected an error recorded for %s, got %+v", feed.URL, res.Errors)
	}
	for g, e := range statusByGUID(t, col, feed.URL) {
		if e.Status != PodcastStatusNew {
			t.Errorf("%s status = %q, want new", g, e.Status)
		}
	}
}

// The sweep deletes a listened episode's row, so the next sync re-catalogs
// it as new. That resurrected episode is old news and must not be fetched
// again; an episode published since the last sync still is.
func TestSyncPodcastsAutoDownloadSkipsResurrectedEpisodes(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.PodcastAutoDownload = 0

	audioSrv, hits := newAudioTestServer(t, []byte("fake mp3"), "audio/mpeg")
	defer audioSrv.Close()
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)

	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatalf("SyncPodcasts (first): %v", err)
	}
	if *hits != 3 {
		t.Fatalf("audio fetches after first sync = %d, want 3", *hits)
	}

	// Simulate the sweep removing the newest episode, and a fresh release.
	if err := col.DeletePodcastEpisode(statusByGUID(t, col, feed.URL)["ep-5"].ID); err != nil {
		t.Fatalf("DeletePodcastEpisode: %v", err)
	}
	// SQLite's CURRENT_TIMESTAMP has one-second resolution; make sure the
	// first sync's last_synced_at is strictly before the new release.
	items = append(items, testFeedItem{guid: "ep-6", pub: time.Now().Add(time.Hour)})

	res, err := col.SyncPodcasts()
	if err != nil {
		t.Fatalf("SyncPodcasts (second): %v", err)
	}
	if res.NewEpisodes != 2 {
		t.Errorf("NewEpisodes = %d, want 2 (resurrected ep-5 and new ep-6)", res.NewEpisodes)
	}
	if res.Downloaded != 1 {
		t.Errorf("Downloaded = %d, want 1 (only ep-6)", res.Downloaded)
	}
	got := statusByGUID(t, col, feed.URL)
	if got["ep-5"].Status != PodcastStatusNew {
		t.Errorf("resurrected ep-5 status = %q, want new", got["ep-5"].Status)
	}
	if got["ep-6"].Status != PodcastStatusDownloaded {
		t.Errorf("ep-6 status = %q, want downloaded", got["ep-6"].Status)
	}
}

func TestDownloadNewestPodcastEpisodes(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.PodcastAutoDownload = -1

	audioSrv, hits := newAudioTestServer(t, []byte("fake mp3"), "audio/mpeg")
	defer audioSrv.Close()
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)
	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}

	res, err := col.DownloadNewestPodcastEpisodesWithClient(http.DefaultClient, "Test Show", 2, nil)
	if err != nil {
		t.Fatalf("DownloadNewestPodcastEpisodesWithClient: %v", err)
	}
	if res.Requested != 2 || res.Downloaded != 2 || res.Failed != 0 {
		t.Errorf("result = %+v, want Requested 2, Downloaded 2, Failed 0", res)
	}
	got := statusByGUID(t, col, feed.URL)
	if got["ep-5"].Status != PodcastStatusDownloaded || got["ep-4"].Status != PodcastStatusDownloaded {
		t.Errorf("newest two not downloaded: ep-5 %q, ep-4 %q", got["ep-5"].Status, got["ep-4"].Status)
	}
	if got["ep-3"].Status != PodcastStatusNew {
		t.Errorf("ep-3 status = %q, want new", got["ep-3"].Status)
	}

	// Asking for the newest 4 only fetches the two it does not already have.
	var calls [][2]int
	res, err = col.DownloadNewestPodcastEpisodesWithClient(http.DefaultClient, "Test Show", 4,
		func(done, total int) { calls = append(calls, [2]int{done, total}) })
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if res.Downloaded != 2 || *hits != 4 {
		t.Errorf("Downloaded = %d, audio fetches = %d; want 2 and 4", res.Downloaded, *hits)
	}
	if len(calls) != 2 || calls[1] != [2]int{2, 2} {
		t.Errorf("progress calls = %v, want two ending at (2,2)", calls)
	}

	// More than the show has is fine: everything left is fetched.
	res, err = col.DownloadNewestPodcastEpisodesWithClient(http.DefaultClient, "Test Show", 50, nil)
	if err != nil {
		t.Fatalf("third call: %v", err)
	}
	if res.Downloaded != 1 {
		t.Errorf("Downloaded = %d, want 1 (ep-1 was the last)", res.Downloaded)
	}
}

func TestDownloadNewestPodcastEpisodesReportsFailures(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	col.cfg.PodcastAutoDownload = -1

	audioSrv, _ := newAudioTestServer(t, []byte("<html>"), "text/html")
	defer audioSrv.Close()
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)
	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}

	res, err := col.DownloadNewestPodcastEpisodesWithClient(http.DefaultClient, "Test Show", 2, nil)
	if err != nil {
		t.Fatalf("a failed download must not be a call error: %v", err)
	}
	if res.Downloaded != 0 || res.Failed != 2 || len(res.Errors) != 2 {
		t.Errorf("result = %+v, want Downloaded 0, Failed 2, two errors", res)
	}
}

func TestDownloadNewestPodcastEpisodesBadArguments(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()

	var argErr *ArgError
	if _, err := col.DownloadNewestPodcastEpisodesWithClient(http.DefaultClient, "Test Show", 0, nil); !errors.As(err, &argErr) {
		t.Errorf("count 0: err = %v, want an ArgError", err)
	}
	if _, err := col.DownloadNewestPodcastEpisodesWithClient(http.DefaultClient, "No Such Show", 3, nil); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown show: err = %v, want one wrapping sql.ErrNoRows", err)
	}
}
