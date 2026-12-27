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

// An old episode that turns up in a feed late (a back catalog) is cataloged
// but is old news, so it is not fetched; one published since the last sync
// is. A deleted episode stays deleted.
func TestSyncPodcastsAutoDownloadSkipsOldAndDeletedEpisodes(t *testing.T) {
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

	// Delete the newest episode; then an old one appears and a new one is released.
	if err := col.DeletePodcastEpisode(statusByGUID(t, col, feed.URL)["ep-5"].ID); err != nil {
		t.Fatalf("DeletePodcastEpisode: %v", err)
	}
	// SQLite's CURRENT_TIMESTAMP has one-second resolution; make sure the
	// first sync's last_synced_at is strictly before the new release.
	items = append(items,
		testFeedItem{guid: "ep-0", pub: time.Now().AddDate(-1, 0, 0)},
		testFeedItem{guid: "ep-6", pub: time.Now().Add(time.Hour)})

	res, err := col.SyncPodcasts()
	if err != nil {
		t.Fatalf("SyncPodcasts (second): %v", err)
	}
	if res.NewEpisodes != 2 {
		t.Errorf("NewEpisodes = %d, want 2 (old ep-0 and new ep-6)", res.NewEpisodes)
	}
	if res.Downloaded != 1 {
		t.Errorf("Downloaded = %d, want 1 (only ep-6)", res.Downloaded)
	}
	got := statusByGUID(t, col, feed.URL)
	if _, ok := got["ep-5"]; ok {
		t.Error("deleted ep-5 was listed again")
	}
	if got["ep-0"].Status != PodcastStatusNew {
		t.Errorf("old ep-0 status = %q, want new", got["ep-0"].Status)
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

func TestParsePodcastDate(t *testing.T) {
	cases := []struct {
		in       string
		endOfDay bool
		want     string // RFC 3339 UTC; "" means an error
	}{
		{"2026-08-04", false, "2026-08-04T00:00:00Z"},
		{"2026-08-04", true, "2026-08-04T23:59:59Z"},
		{"2026-08-04T09:30:00Z", false, "2026-08-04T09:30:00Z"},
		{"2026-08-04T09:30:00Z", true, "2026-08-04T09:30:00Z"}, // a full timestamp is exact
		{"2026-08-04T09:30:00-07:00", false, "2026-08-04T16:30:00Z"},
		{"", false, ""},
		{"Aug 4", false, ""},
		{"2026-13-40", false, ""},
	}
	for _, c := range cases {
		got, err := ParsePodcastDate(c.in, c.endOfDay)
		if c.want == "" {
			if err == nil {
				t.Errorf("ParsePodcastDate(%q): want an error, got %v", c.in, got)
			}
			continue
		}
		if err != nil || got.UTC().Format(time.RFC3339) != c.want {
			t.Errorf("ParsePodcastDate(%q, %v) = %v, %v; want %s", c.in, c.endOfDay, got, err, c.want)
		}
	}
}

func syncedFiveEpisodeShow(t *testing.T, col *Collection) (feedURL string, hits *int) {
	t.Helper()
	col.cfg.PodcastAutoDownload = -1
	audioSrv, h := newAudioTestServer(t, []byte("fake mp3"), "audio/mpeg")
	t.Cleanup(audioSrv.Close)
	items := fiveItems()
	feed := newMutableFeedServer(t, "Test Show", audioSrv.URL, &items)
	subscribeTo(t, col, "Test Show", feed.URL)
	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}
	return feed.URL, h
}

func mustDate(t *testing.T, s string, endOfDay bool) time.Time {
	t.Helper()
	d, err := ParsePodcastDate(s, endOfDay)
	if err != nil {
		t.Fatalf("ParsePodcastDate(%q): %v", s, err)
	}
	return d
}

func TestDownloadPodcastEpisodesBetween(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	feedURL, hits := syncedFiveEpisodeShow(t, col)

	// Both ends are whole days: ep-2 (Aug 2 12:00) through ep-4 (Aug 4 12:00).
	res, err := col.DownloadPodcastEpisodesBetweenWithClient(http.DefaultClient, "Test Show",
		mustDate(t, "2026-08-02", false), mustDate(t, "2026-08-04", true), nil)
	if err != nil {
		t.Fatalf("Between: %v", err)
	}
	if res.Requested != 3 || res.Downloaded != 3 || *hits != 3 {
		t.Errorf("result %+v, audio fetches %d; want Requested 3, Downloaded 3, 3 fetches", res, *hits)
	}
	got := statusByGUID(t, col, feedURL)
	for g, want := range map[string]string{"ep-1": "new", "ep-2": "downloaded", "ep-3": "downloaded", "ep-4": "downloaded", "ep-5": "new"} {
		if got[g].Status != want {
			t.Errorf("%s status = %q, want %q", g, got[g].Status, want)
		}
	}

	// An open end (zero time) runs to the newest; ep-2..4 are not fetched again.
	res, err = col.DownloadPodcastEpisodesBetweenWithClient(http.DefaultClient, "Test Show",
		mustDate(t, "2026-08-04", false), time.Time{}, nil)
	if err != nil {
		t.Fatalf("open-ended: %v", err)
	}
	if res.Requested != 2 || res.Downloaded != 1 || *hits != 4 {
		t.Errorf("result %+v, audio fetches %d; want Requested 2, Downloaded 1, 4 fetches", res, *hits)
	}

	// A range with nothing in it is not an error.
	res, err = col.DownloadPodcastEpisodesBetweenWithClient(http.DefaultClient, "Test Show",
		mustDate(t, "2025-01-01", false), mustDate(t, "2025-01-31", true), nil)
	if err != nil || res.Requested != 0 || res.Downloaded != 0 {
		t.Errorf("empty range: %+v, %v", res, err)
	}
}

func TestDownloadPodcastEpisodesBetweenBadArguments(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	syncedFiveEpisodeShow(t, col)

	var argErr *ArgError
	_, err := col.DownloadPodcastEpisodesBetweenWithClient(http.DefaultClient, "Test Show",
		mustDate(t, "2026-08-04", false), mustDate(t, "2026-08-02", true), nil)
	if !errors.As(err, &argErr) {
		t.Errorf("from after to: err = %v, want an ArgError", err)
	}
	_, err = col.DownloadPodcastEpisodesBetweenWithClient(http.DefaultClient, "No Such Show",
		mustDate(t, "2026-08-02", false), time.Time{}, nil)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown show: err = %v, want one wrapping sql.ErrNoRows", err)
	}
}

// A range that matches more than maxPodcastBatch episodes is refused, not
// silently truncated: the caller should narrow it.
func TestDownloadPodcastEpisodesBetweenRefusesHugeRange(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	syncedFiveEpisodeShow(t, col)
	for i := 0; i < maxPodcastBatch; i++ {
		_, err := col.db.Exec(`INSERT INTO podcast_episodes (id, feed_url, show_label, guid, title, published, enclosure_url, status)
			VALUES (?, NULL, 'Test Show', ?, 'bulk', ?, 'http://127.0.0.1:1/x.mp3', 'new')`,
			fmt.Sprintf("bulk-%d", i), fmt.Sprintf("bulk-%d", i), "2026-07-01T00:00:00Z")
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	var argErr *ArgError
	_, err := col.DownloadPodcastEpisodesBetweenWithClient(http.DefaultClient, "Test Show",
		mustDate(t, "2026-01-01", false), time.Time{}, nil)
	if !errors.As(err, &argErr) {
		t.Errorf("err = %v, want an ArgError for a range over %d episodes", err, maxPodcastBatch)
	}
}

func TestSyncStoresEnclosureLengthAndBackfillsExistingRows(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	feedURL, _ := syncedFiveEpisodeShow(t, col)

	for g, e := range statusByGUID(t, col, feedURL) {
		if e.Length != 10 { // the test feed declares length="10"
			t.Errorf("%s Length = %d, want 10", g, e.Length)
		}
	}

	// Rows cataloged before the column existed have no length; the next sync
	// that reads the feed in full fills it in without touching anything else.
	if _, err := col.db.Exec(`UPDATE podcast_episodes SET length = NULL`); err != nil {
		t.Fatalf("clearing lengths: %v", err)
	}
	res, err := col.SyncPodcasts()
	if err != nil {
		t.Fatalf("SyncPodcasts: %v", err)
	}
	if res.NewEpisodes != 0 {
		t.Errorf("NewEpisodes = %d, want 0", res.NewEpisodes)
	}
	for g, e := range statusByGUID(t, col, feedURL) {
		if e.Length != 10 {
			t.Errorf("after back-fill, %s Length = %d, want 10", g, e.Length)
		}
	}
}

func TestEstimatedPodcastDuration(t *testing.T) {
	// 64 kbit/s is 8000 bytes a second.
	for _, c := range []struct {
		length int64
		want   time.Duration
	}{
		{0, 0}, {-5, 0}, {8000 * 60, time.Minute}, {12_000_000, 25 * time.Minute},
	} {
		if got := EstimatedPodcastDuration(c.length); got != c.want {
			t.Errorf("EstimatedPodcastDuration(%d) = %v, want %v", c.length, got, c.want)
		}
	}
}

func TestFormatPodcastDate(t *testing.T) {
	la, _ := time.LoadLocation("America/Los_Angeles")
	akl, _ := time.LoadLocation("Pacific/Auckland")
	for _, c := range []struct {
		iso  string
		loc  *time.Location
		want string
	}{
		{"2026-12-12T11:00:00Z", time.UTC, "2026-12-12"},
		{"2026-12-12T20:00:00Z", la, "2026-12-12"},
		{"2026-12-12T03:00:00Z", la, "2026-12-12 (2026-12-11 local)"},
		{"2026-12-12T20:00:00Z", akl, "2026-12-12 (2026-12-13 local)"},
		{"", la, ""},
		{"garbage", la, ""},
	} {
		if got := FormatPodcastDate(c.iso, c.loc); got != c.want {
			t.Errorf("FormatPodcastDate(%q, %v) = %q, want %q", c.iso, c.loc, got, c.want)
		}
	}
}

// A feed that answers 304 Not Modified is never re-read, so episodes
// cataloged before the length column existed would stay sizeless until the
// feed next changed. A missing length makes sync read the feed in full.
func TestSyncBackfillsLengthsEvenWhenFeedIsNotModified(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()

	srv, fullFetches := newTestFeedServer(t) // honours If-None-Match with 304
	defer srv.Close()
	subscribeTo(t, col, "Test Show", srv.URL)

	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatalf("SyncPodcasts (first): %v", err)
	}
	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatalf("SyncPodcasts (second): %v", err)
	}
	if *fullFetches != 1 {
		t.Fatalf("with every length known, the second sync should be a 304; full fetches = %d", *fullFetches)
	}

	if _, err := col.db.Exec(`UPDATE podcast_episodes SET length = NULL`); err != nil {
		t.Fatalf("clearing lengths: %v", err)
	}
	if _, err := col.SyncPodcasts(); err != nil {
		t.Fatalf("SyncPodcasts (third): %v", err)
	}
	if *fullFetches != 2 {
		t.Errorf("a missing length should force a full read; full fetches = %d, want 2", *fullFetches)
	}
	eps, _ := col.ListPodcastEpisodes(srv.URL)
	for _, e := range eps {
		if e.Length == 0 {
			t.Errorf("%s still has no length", e.GUID)
		}
	}
}
