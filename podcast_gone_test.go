package audiobox

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// An episode that was swept, deleted or moved into the library stays gone
// when its feed is read again (issue 7).
func TestRemovedEpisodeDoesNotComeBack(t *testing.T) {
	remove := map[string]func(t *testing.T, col *Collection, id string){
		"sweep": func(t *testing.T, col *Collection, id string) {
			setListenedAt(t, col, id, 20)
			if n, err := col.SweepPodcastEpisodes(); err != nil || n != 1 {
				t.Fatalf("SweepPodcastEpisodes: n=%d err=%v", n, err)
			}
		},
		"delete": func(t *testing.T, col *Collection, id string) {
			if err := col.DeletePodcastEpisode(id); err != nil {
				t.Fatalf("DeletePodcastEpisode: %v", err)
			}
		},
		"migrate": func(t *testing.T, col *Collection, id string) {
			if _, err := col.MigratePodcastEpisodeToLibrary(id, "Lectures"); err != nil {
				t.Fatalf("MigratePodcastEpisodeToLibrary: %v", err)
			}
		},
	}
	for name, fn := range remove {
		t.Run(name, func(t *testing.T) {
			col, cleanup := setupTestCollection(t)
			defer cleanup()
			audioSrv, _ := newAudioTestServer(t, []byte("fake mp3 bytes"), "audio/mpeg")
			defer audioSrv.Close()
			// No ETag, so every sync reads the whole feed, as when a real
			// feed has published something since the last one.
			feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Show</title>
<item><title>One</title><guid>one</guid><enclosure url="%s/one.mp3" length="14" type="audio/mpeg"/></item>
</channel></rss>`, audioSrv.URL)
			}))
			defer feed.Close()
			dir := filepath.Join(col.cfg.AudioDir, "Podcasts")
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "subscriptions.md"), []byte(fmt.Sprintf("- [Show](%s)\n", feed.URL)), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := col.SyncPodcasts(); err != nil {
				t.Fatalf("SyncPodcasts: %v", err)
			}
			eps, err := col.ListPodcastEpisodes(feed.URL)
			if err != nil || len(eps) != 1 {
				t.Fatalf("expected 1 episode, got %d, %v", len(eps), err)
			}
			if eps[0].ContentURL == "" {
				if _, err := col.DownloadPodcastEpisodeWithClient(http.DefaultClient, eps[0].ID); err != nil {
					t.Fatalf("download: %v", err)
				}
			}
			fn(t, col, eps[0].ID)

			res, err := col.SyncPodcasts()
			if err != nil {
				t.Fatalf("SyncPodcasts again: %v", err)
			}
			eps, err = col.ListPodcastEpisodes(feed.URL)
			if err != nil {
				t.Fatal(err)
			}
			if res.NewEpisodes != 0 || len(eps) != 0 {
				t.Errorf("episode came back: %d new, listed %+v", res.NewEpisodes, eps)
			}
		})
	}
}
