package audiobox

import (
	"bufio"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mmcdole/gofeed"
)

const (
	/** PodcastStatusNew marks an episode discovered by a sync but not yet downloaded. */
	PodcastStatusNew = "new"

	/** PodcastStatusDownloaded marks an episode whose audio file is present locally. */
	PodcastStatusDownloaded = "downloaded"

	/** PodcastStatusListened marks an episode the owner has finished listening to.
	 * Surviving the retention sweep regardless of age is the Keep flag's job
	 * (see PodcastEpisode.Keep), not a fifth status value — a listened episode
	 * that's also kept just carries both.
	 */
	PodcastStatusListened = "listened"
)

/** Subscription represents one entry parsed from Podcasts/subscriptions.md: a
 * display label and the feed URL it points at.
 *
 * Parameters:
 *   Label   (string) — display label shown in Audiobox
 *   FeedURL (string) — the RSS or Atom feed URL
 *
 * Example:
 *   sub := audiobox.Subscription{Label: "Radiolab", FeedURL: "https://feeds.wnyc.org/radiolab"}
 */
type Subscription struct {
	Label   string
	FeedURL string
}

// subscriptionLineRE matches a Markdown list item of the form "- [Label](URL)"
// or "* [Label](URL)", tolerating surrounding whitespace.
var subscriptionLineRE = regexp.MustCompile(`^\s*[-*]\s*\[([^\]]+)\]\(([^)]+)\)\s*$`)

/** ParseSubscriptions extracts podcast subscriptions from the contents of a
 * subscriptions.md file. Only Markdown list items shaped like
 * "- [Label](feed URL)" are recognised; headings, prose, and malformed
 * entries (empty label or empty URL) are silently skipped.
 *
 * Parameters:
 *   data ([]byte) — the file's contents
 *
 * Returns:
 *   []Subscription — subscriptions in file order; nil if none were found
 *
 * Example:
 *   subs := audiobox.ParseSubscriptions([]byte("- [Radiolab](https://feeds.wnyc.org/radiolab)\n"))
 */
func ParseSubscriptions(data []byte) []Subscription {
	var subs []Subscription
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		m := subscriptionLineRE.FindStringSubmatch(scanner.Text())
		if m == nil {
			continue
		}
		label := strings.TrimSpace(m[1])
		feedURL := strings.TrimSpace(m[2])
		if label == "" || feedURL == "" {
			continue
		}
		subs = append(subs, Subscription{Label: label, FeedURL: feedURL})
	}
	return subs
}

/** SubscriptionsPath returns the path to this collection's podcast subscription
 * file: Podcasts/subscriptions.md under AudioDir.
 *
 * Returns:
 *   string — absolute path to subscriptions.md
 *
 * Example:
 *   fmt.Println(col.SubscriptionsPath()) // "/home/alice/Audio/Podcasts/subscriptions.md"
 */
func (c *Collection) SubscriptionsPath() string {
	return filepath.Join(c.cfg.AudioDir, "Podcasts", "subscriptions.md")
}

// defaultPodcastSubscriptions seeds a freshly-initialised collection's
// Podcasts/subscriptions.md with one starter feed, so the file demonstrates
// its own format instead of being empty. Marketplace was the show requested
// for this seed.
const defaultPodcastSubscriptions = `# Podcast Subscriptions

- [Marketplace](https://feeds.publicradio.org/public_feeds/marketplace)
`

// seedPodcastSubscriptions writes defaultPodcastSubscriptions to
// audioDir/Podcasts/subscriptions.md if that file does not already exist.
// It never overwrites an existing file, hand-edited or otherwise — this is
// only ever a starting point for a brand-new collection.
func seedPodcastSubscriptions(audioDir string) error {
	path := filepath.Join(audioDir, "Podcasts", "subscriptions.md")
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("checking %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(defaultPodcastSubscriptions), 0644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

/** LoadSubscriptions reads and parses this collection's subscriptions.md.
 * A missing file is not an error: it returns a nil slice, since a fresh
 * collection has no subscriptions yet.
 *
 * Returns:
 *   []Subscription — subscriptions in file order; nil if the file is absent or empty
 *   error          — non-nil only on a read failure other than the file not existing
 *
 * Example:
 *   subs, err := col.LoadSubscriptions()
 */
func (c *Collection) LoadSubscriptions() ([]Subscription, error) {
	path := c.SubscriptionsPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading subscriptions %s: %w", path, err)
	}
	return ParseSubscriptions(data), nil
}

// errInvalidSubscription reports that AppendSubscription was called with an
// empty label or feed URL.
var errInvalidSubscription = errors.New("label and feed URL are both required")

/** AppendSubscription adds one subscription line to subscriptions.md,
 * creating the file (and its Podcasts directory) if neither exists yet.
 * Existing content is never rewritten — the new line is appended after
 * whatever is already there.
 *
 * Parameters:
 *   label   (string) — display label for the show
 *   feedURL (string) — the feed's URL
 *
 * Returns:
 *   error — non-nil if the collection is not open, either argument is
 *           empty, or the file can't be written
 *
 * Example:
 *   err := col.AppendSubscription("Radiolab", "https://feeds.wnyc.org/radiolab")
 */
func (c *Collection) AppendSubscription(label, feedURL string) error {
	if !c.isOpen {
		return fmt.Errorf("collection is not open")
	}
	if strings.TrimSpace(label) == "" || strings.TrimSpace(feedURL) == "" {
		return errInvalidSubscription
	}

	path := c.SubscriptionsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, "- [%s](%s)\n", label, feedURL); err != nil {
		return fmt.Errorf("appending to %s: %w", path, err)
	}
	return nil
}

// ErrNoSuchSubscription reports that no line of subscriptions.md carries the
// label RemoveSubscription was given.
var ErrNoSuchSubscription = errors.New("no such subscription")

/** RemoveSubscription takes a subscription out of subscriptions.md: every list
 * item whose label is label, and nothing else in the file (headings, prose
 * and the other subscriptions are left exactly as they were). Syncing stops
 * at once. The show's stored feed state goes too, unless the show still has
 * episodes: those, and their downloaded files, are kept, and the show stays
 * listed with them until its episodes are swept or deleted.
 *
 * Parameters:
 *   label (string) — the subscription's label, as listed
 *
 * Returns:
 *   error — errInvalidSubscription for a blank label; ErrNoSuchSubscription
 *           (wrapped) when no line has that label; otherwise a file or database failure
 *
 * Example:
 *   err := col.RemoveSubscription("Tiny Desk Concerts")
 */
func (c *Collection) RemoveSubscription(label string) error {
	if !c.isOpen {
		return fmt.Errorf("collection is not open")
	}
	label = strings.TrimSpace(label)
	if label == "" {
		return errInvalidSubscription
	}
	path := c.SubscriptionsPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no subscription named %q: %w", label, ErrNoSuchSubscription)
	}
	if err != nil {
		return fmt.Errorf("reading subscriptions %s: %w", path, err)
	}

	var kept []string
	var removedURLs []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if m := subscriptionLineRE.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil &&
			strings.TrimSpace(m[1]) == label {
			removedURLs = append(removedURLs, strings.TrimSpace(m[2]))
			continue
		}
		kept = append(kept, line)
	}
	if len(removedURLs) == 0 {
		return fmt.Errorf("no subscription named %q: %w", label, ErrNoSuchSubscription)
	}

	// Write beside the file and rename, so a failure never leaves it half written.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".subscriptions-*.md")
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck
	if _, err := tmp.WriteString(strings.Join(kept, "")); err != nil {
		tmp.Close() //nolint:errcheck
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := os.Chmod(tmp.Name(), 0644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("replacing %s: %w", path, err)
	}

	for _, u := range removedURLs {
		if _, err := c.db.Exec(`
			DELETE FROM podcast_feeds
			WHERE feed_url = ?
			  AND NOT EXISTS (SELECT 1 FROM podcast_episodes e
			                  WHERE e.feed_url = podcast_feeds.feed_url
			                     OR e.show_label = podcast_feeds.show_label)`, u); err != nil {
			return fmt.Errorf("forgetting feed %s: %w", u, err)
		}
	}
	return nil
}

/** PodcastEpisode is one entry in the podcast_episodes table: an episode
 * discovered from a subscribed feed, or ingested from a file already on disk.
 *
 * Parameters:
 *   ID           (string)    — UUID v4
 *   FeedURL      (string)    — the subscribed feed this came from; empty for manually-ingested episodes
 *   ShowLabel    (string)    — denormalized show label, for display and matching
 *   GUID         (string)    — feed item GUID, or the enclosure URL when the feed has no GUID
 *   Title        (string)    — episode title
 *   Published    (string)    — RFC 3339 publish date/time from the feed
 *   EnclosureURL (string)    — remote audio URL; empty for manually-ingested episodes
 *   ContentURL   (string)    — local file path once downloaded or ingested
 *   Duration     (string)    — ISO 8601 duration (e.g. "PT1H2M3S"); empty if not known
 *   Status       (string)    — one of the PodcastStatus* constants
 *   ListenedAt   (string)    — RFC 3339 timestamp when marked listened; empty until then
 *   Keep         (bool)      — exempts this episode from the retention sweep
 *   Created      (time.Time) —
 *   Updated      (time.Time) —
 *
 * Example:
 *   ep := audiobox.PodcastEpisode{Title: "Episode One", Status: audiobox.PodcastStatusNew}
 */
type PodcastEpisode struct {
	ID           string
	FeedURL      string
	ShowLabel    string
	GUID         string
	Title        string
	Published    string
	EnclosureURL string
	Length       int64 // the feed's declared size of the audio in bytes; 0 if unknown
	ContentURL   string
	Duration     string
	Status       string
	ListenedAt   string
	Keep         bool
	Created      time.Time
	Updated      time.Time
}

/** SyncResult summarizes the outcome of a podcast feed sync.
 *
 * Parameters:
 *   FeedsChecked (int)               — number of subscriptions attempted
 *   NewEpisodes  (int)                — episodes newly discovered across all feeds
 *   Errors       (map[string]string) — feed URL to error message, for feeds that failed
 *
 * Example:
 *   result, err := col.SyncPodcasts()
 *   fmt.Printf("%d new across %d feeds\n", result.NewEpisodes, result.FeedsChecked)
 */
type SyncResult struct {
	FeedsChecked int
	NewEpisodes  int
	Downloaded   int // episodes auto-downloaded after cataloging
	Errors       map[string]string
}

/** SyncPodcasts checks every feed in subscriptions.md for new episodes, using
 * http.DefaultClient. See SyncPodcastsWithClient for details.
 *
 * Returns:
 *   SyncResult — per-run summary; a per-feed failure is recorded in Errors, not returned as error
 *   error      — non-nil only if the collection is not open or subscriptions.md cannot be read
 *
 * Example:
 *   result, err := col.SyncPodcasts()
 */
func (c *Collection) SyncPodcasts() (SyncResult, error) {
	return c.SyncPodcastsWithClient(http.DefaultClient)
}

/** SyncPodcastsWithClient checks every feed in subscriptions.md for new
 * episodes, using the given HTTP client. This variant exists so tests can
 * inject a client pointed at an httptest.Server.
 *
 * For each feed it sends a conditional GET (If-None-Match / If-Modified-Since
 * from the previous sync's stored ETag/Last-Modified) so an unchanged feed
 * costs one round trip and no re-parsing. New episodes are inserted with
 * status "new" — audio is not downloaded by this call. A feed item with
 * neither a GUID nor an enclosure is skipped, since there is nothing stable
 * to deduplicate it against on a later sync.
 *
 * A failure on one feed (network error, non-200/304 response, unparseable
 * feed) is recorded in SyncResult.Errors and does not stop the remaining
 * feeds from being checked.
 *
 * Parameters:
 *   client (*http.Client) — HTTP client used for every feed request
 *
 * Returns:
 *   SyncResult — per-run summary
 *   error      — non-nil only if the collection is not open or subscriptions.md cannot be read
 *
 * Example:
 *   result, err := col.SyncPodcastsWithClient(&http.Client{Timeout: 30 * time.Second})
 */
func (c *Collection) SyncPodcastsWithClient(client *http.Client) (SyncResult, error) {
	if !c.isOpen {
		return SyncResult{}, fmt.Errorf("collection is not open")
	}
	subs, err := c.LoadSubscriptions()
	if err != nil {
		return SyncResult{}, err
	}

	result := SyncResult{Errors: map[string]string{}}
	for _, sub := range subs {
		result.FeedsChecked++
		n, fresh, err := c.syncFeed(client, sub)
		if err != nil {
			result.Errors[sub.FeedURL] = err.Error()
			continue
		}
		result.NewEpisodes += n
		downloaded, derr := c.autoDownload(client, fresh)
		result.Downloaded += downloaded
		if derr != nil {
			result.Errors[sub.FeedURL] = derr.Error()
		}
	}
	return result, nil
}

/** PodcastAutoDownload returns how many of a subscription's newest episodes
 * a sync downloads automatically. The config field's zero value (unset)
 * means "use the default of 3"; a negative value means "auto-download is
 * disabled".
 *
 * Returns:
 *   int — the per-subscription cap, or 0 if auto-download is disabled
 *
 * Example:
 *   n := col.PodcastAutoDownload() // 3 unless configured otherwise
 */
func (c *Collection) PodcastAutoDownload() int {
	switch {
	case c.cfg.PodcastAutoDownload < 0:
		return 0
	case c.cfg.PodcastAutoDownload == 0:
		return 3
	default:
		return c.cfg.PodcastAutoDownload
	}
}

// autoDownload fetches the newest PodcastAutoDownload() of the episodes a
// sync just cataloged (already ordered newest first). A failed fetch leaves
// that episode "new" and is reported in the returned error, which joins every
// failure; it never stops the remaining episodes.
func (c *Collection) autoDownload(client *http.Client, fresh []PodcastEpisode) (int, error) {
	limit := c.PodcastAutoDownload()
	if limit == 0 || len(fresh) == 0 {
		return 0, nil
	}
	if len(fresh) > limit {
		fresh = fresh[:limit]
	}
	downloaded := 0
	var errs []error
	for _, ep := range fresh {
		if _, err := c.DownloadPodcastEpisodeWithClient(client, ep.ID); err != nil {
			errs = append(errs, err)
			continue
		}
		downloaded++
	}
	return downloaded, errors.Join(errs...)
}

// syncFeed fetches and processes a single subscription. It returns the number
// of newly-inserted episodes and those of them worth auto-downloading, newest
// first: on a feed's first sync that is every new episode; afterwards only
// those published since the previous sync. The sweep deletes listened
// episodes, so an old episode the sweep removed is re-cataloged as new by a
// later sync, and must not be fetched a second time.
func (c *Collection) syncFeed(client *http.Client, sub Subscription) (int, []PodcastEpisode, error) {
	etag, lastModified, err := c.feedState(sub.FeedURL)
	if err != nil {
		return 0, nil, err
	}
	prevSync, err := c.feedLastSynced(sub.FeedURL)
	if err != nil {
		return 0, nil, err
	}

	// An episode cataloged before the length column existed needs the feed read
	// in full, so a 304 would leave it sizeless until the feed next changed.
	missing, err := c.feedHasEpisodesWithoutLength(sub.FeedURL)
	if err != nil {
		return 0, nil, err
	}
	sendValidators := !missing

	req, err := http.NewRequest(http.MethodGet, sub.FeedURL, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("building request for %s: %w", sub.FeedURL, err)
	}
	if etag != "" && sendValidators {
		req.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" && sendValidators {
		req.Header.Set("If-Modified-Since", lastModified)
	}

	resp, err := client.Do(req)
	if err != nil {
		c.upsertFeed(sub.FeedURL, sub.Label, etag, lastModified, err.Error())
		return 0, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		if err := c.upsertFeed(sub.FeedURL, sub.Label, etag, lastModified, ""); err != nil {
			return 0, nil, err
		}
		return 0, nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		errMsg := fmt.Sprintf("unexpected status %s", resp.Status)
		c.upsertFeed(sub.FeedURL, sub.Label, etag, lastModified, errMsg)
		return 0, nil, fmt.Errorf("%s: %s", sub.FeedURL, errMsg)
	}

	parsed, err := gofeed.NewParser().Parse(resp.Body)
	if err != nil {
		c.upsertFeed(sub.FeedURL, sub.Label, etag, lastModified, err.Error())
		return 0, nil, fmt.Errorf("parsing feed %s: %w", sub.FeedURL, err)
	}

	newETag := resp.Header.Get("ETag")
	newLastModified := resp.Header.Get("Last-Modified")
	if err := c.upsertFeed(sub.FeedURL, sub.Label, newETag, newLastModified, ""); err != nil {
		return 0, nil, err
	}

	count := 0
	withAudio, withoutAudio := 0, 0
	var fresh []PodcastEpisode
	for _, item := range parsed.Items {
		if itemEnclosureURL(item) == "" {
			withoutAudio++
		} else {
			withAudio++
		}
		id, inserted, err := c.insertEpisode(sub.FeedURL, sub.Label, item)
		if err != nil {
			return count, nil, err
		}
		if !inserted {
			continue
		}
		count++
		ep, err := c.getPodcastEpisode(id)
		if err != nil {
			return count, nil, err
		}
		if prevSync == "" || (ep.Published != "" && ep.Published > prevSync) {
			fresh = append(fresh, ep)
		}
	}
	sort.SliceStable(fresh, func(i, j int) bool { return fresh[i].Published > fresh[j].Published })
	if withAudio == 0 && withoutAudio > 0 {
		// A feed of stories, not a podcast (NPR's topic feeds are one). Say so,
		// once, as the feed's own error rather than as failed downloads. The
		// validators are left out so the next sync reads the feed again and
		// says it again, instead of a 304 quietly clearing the report.
		msg := fmt.Sprintf("no audio in this feed: %d item(s), none with an enclosure", withoutAudio)
		if err := c.upsertFeed(sub.FeedURL, sub.Label, "", "", msg); err != nil {
			return count, nil, err
		}
		return count, nil, fmt.Errorf("%s: %s", sub.FeedURL, msg)
	}
	return count, fresh, nil
}

// itemEnclosureURL is the address of an item's audio: its first enclosure's
// URL, or "" for an item that has none (a story, not an episode).
func itemEnclosureURL(item *gofeed.Item) string {
	if len(item.Enclosures) == 0 {
		return ""
	}
	return strings.TrimSpace(item.Enclosures[0].URL)
}

// feedHasEpisodesWithoutLength reports whether any episode of the feed was
// cataloged before lengths were recorded (length NULL).
func (c *Collection) feedHasEpisodesWithoutLength(feedURL string) (bool, error) {
	var one int
	err := c.db.QueryRow(`SELECT 1 FROM podcast_episodes WHERE feed_url = ? AND length IS NULL LIMIT 1`, feedURL).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking episode lengths for %s: %w", feedURL, err)
	}
	return true, nil
}

// feedLastSynced returns when a feed was last synced as a UTC RFC 3339
// string (the same form episodes' Published uses, so the two compare
// directly), or "" if the feed has never been synced.
func (c *Collection) feedLastSynced(feedURL string) (string, error) {
	var ts sql.NullString
	err := c.db.QueryRow(`SELECT strftime('%Y-%m-%dT%H:%M:%SZ', last_synced_at) FROM podcast_feeds WHERE feed_url = ?`, feedURL).Scan(&ts)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading last sync time %s: %w", feedURL, err)
	}
	return ts.String, nil
}

// feedState returns the stored etag/last_modified for a feed, or two empty
// strings if the feed has never been synced before.
func (c *Collection) feedState(feedURL string) (etag, lastModified string, err error) {
	var e, l sql.NullString
	err = c.db.QueryRow(`SELECT etag, last_modified FROM podcast_feeds WHERE feed_url = ?`, feedURL).Scan(&e, &l)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("reading feed state %s: %w", feedURL, err)
	}
	return e.String, l.String, nil
}

// upsertFeed records the outcome of a sync attempt against one feed: its
// current label, the ETag/Last-Modified to send next time, and any error
// (empty on success). nullableString stores an empty value as SQL NULL
// rather than "", so feedState's sql.NullString round-trips cleanly.
func (c *Collection) upsertFeed(feedURL, label, etag, lastModified, lastErr string) error {
	_, err := c.db.Exec(`
		INSERT INTO podcast_feeds (feed_url, show_label, etag, last_modified, last_synced_at, last_error)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, ?)
		ON CONFLICT(feed_url) DO UPDATE SET
			show_label     = excluded.show_label,
			etag           = excluded.etag,
			last_modified  = excluded.last_modified,
			last_synced_at = excluded.last_synced_at,
			last_error     = excluded.last_error
	`, feedURL, label, nullableString(etag), nullableString(lastModified), nullableString(lastErr))
	if err != nil {
		return fmt.Errorf("upserting feed %s: %w", feedURL, err)
	}
	return nil
}

// enclosureLength is the size in bytes the feed declares for an item's first
// enclosure, or 0 if it declares none or something unusable. Feeds sometimes
// lie (0, or a size for a different file), so it is a guide, not a fact.
func enclosureLength(item *gofeed.Item) int64 {
	if len(item.Enclosures) == 0 {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(item.Enclosures[0].Length), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

/** EstimatedPodcastDuration guesses how long an episode plays from its size,
 * for feeds that declare no duration. It assumes 64 kbit/s, which is typical
 * of spoken-word podcasts; a music-quality file will play for less.
 *
 * Parameters:
 *   length (int64) — the audio's size in bytes
 *
 * Returns:
 *   time.Duration — the estimate; 0 when the size is unknown
 *
 * Example:
 *   EstimatedPodcastDuration(12_000_000) // 25m0s
 */
func EstimatedPodcastDuration(length int64) time.Duration {
	if length <= 0 {
		return 0
	}
	return time.Duration(length/8000) * time.Second
}

/** FormatPodcastDate shows when an episode was published as its UTC date,
 * with the date in loc added in parentheses when that is a different day. A
 * feed's dates are UTC, but a show released in the evening in the western
 * Pacific is on another calendar day for a listener on the other side of the
 * date line.
 *
 * Parameters:
 *   published (string)         — an RFC 3339 timestamp, as PodcastEpisode.Published
 *   loc       (*time.Location) — the listener's zone, usually time.Local
 *
 * Returns:
 *   string — "2026-12-12" or "2026-12-12 (2026-12-11 local)"; "" if published is empty or unparseable
 *
 * Example:
 *   FormatPodcastDate(ep.Published, time.Local)
 */
func FormatPodcastDate(published string, loc *time.Location) string {
	t, err := time.Parse(time.RFC3339, published)
	if err != nil {
		return ""
	}
	utc := t.UTC().Format("2006-01-02")
	local := t.In(loc).Format("2006-01-02")
	if local == utc {
		return utc
	}
	return utc + " (" + local + " local)"
}

func nullableString(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// forgetEpisode deletes an episode's row. One that came from a feed is noted
// in podcast_gone, so the next sync does not list it again; one added by hand
// has no feed to bring it back.
func (c *Collection) forgetEpisode(id string) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO podcast_gone (feed_url, guid)
		SELECT feed_url, guid FROM podcast_episodes
		WHERE id = ? AND feed_url IS NOT NULL AND guid IS NOT NULL AND guid != ''`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM podcast_episodes WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// episodeExists reports whether an episode with this feed_url/guid pair is
// already stored or was removed, so a repeat sync does not insert it.
func (c *Collection) episodeExists(feedURL, guid string) (bool, error) {
	var one int
	err := c.db.QueryRow(`
		SELECT 1 FROM podcast_episodes WHERE feed_url = ? AND guid = ?
		UNION ALL
		SELECT 1 FROM podcast_gone WHERE feed_url = ? AND guid = ?`, feedURL, guid, feedURL, guid).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking episode existence: %w", err)
	}
	return true, nil
}

// episodeGUID derives a stable identifier for a feed item: its GUID, or
// failing that the URL of its first enclosure. Returns "" when neither is
// present, meaning the item cannot be safely deduplicated on a later sync.
func episodeGUID(item *gofeed.Item) string {
	if item.GUID != "" {
		return item.GUID
	}
	if len(item.Enclosures) > 0 {
		return item.Enclosures[0].URL
	}
	return ""
}

// insertEpisode inserts a new podcast_episodes row for item if it is not
// already known and has a usable guid. Returns whether a row was inserted.
func (c *Collection) insertEpisode(feedURL, showLabel string, item *gofeed.Item) (string, bool, error) {
	guid := episodeGUID(item)
	if guid == "" {
		return "", false, nil
	}
	exists, err := c.episodeExists(feedURL, guid)
	if err != nil {
		return "", false, err
	}
	if exists {
		// Episodes cataloged before the length column existed have NULL;
		// record what the feed says (0 if it says nothing) so we look once.
		if _, err := c.db.Exec(`UPDATE podcast_episodes SET length = ? WHERE feed_url = ? AND guid = ? AND length IS NULL`, enclosureLength(item), feedURL, guid); err != nil {
			return "", false, fmt.Errorf("recording length of %q: %w", guid, err)
		}
		return "", false, nil
	}

	// An item with no audio is not an episode: nothing to play, and it would
	// sit as "new" forever and fail every download. syncFeed reports a feed
	// made only of such items.
	enclosureURL := itemEnclosureURL(item)
	if enclosureURL == "" {
		return "", false, nil
	}
	length := enclosureLength(item)
	var published string
	if item.PublishedParsed != nil {
		published = item.PublishedParsed.UTC().Format(time.RFC3339)
	}
	var duration string
	if item.ITunesExt != nil {
		duration = itunesDurationToISO8601(item.ITunesExt.Duration)
	}

	id := uuid.NewString()
	_, err = c.db.Exec(`
		INSERT INTO podcast_episodes
			(id, feed_url, show_label, guid, title, published, enclosure_url, length, duration, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, feedURL, showLabel, guid, item.Title, published, enclosureURL, length, nullableString(duration), PodcastStatusNew)
	if err != nil {
		return "", false, fmt.Errorf("inserting episode %q: %w", guid, err)
	}
	return id, true, nil
}

// itunesDurationToISO8601 converts an iTunes-style duration ("125",
// "5:30", or "1:02:03") into an ISO 8601 duration ("PT2M5S", "PT5M30S",
// "PT1H2M3S"). Returns "" for empty, unparseable, or zero input.
func itunesDurationToISO8601(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, ":")
	var h, m, s int
	var err error
	switch len(parts) {
	case 1:
		s, err = strconv.Atoi(parts[0])
	case 2:
		if m, err = strconv.Atoi(parts[0]); err == nil {
			s, err = strconv.Atoi(parts[1])
		}
	case 3:
		if h, err = strconv.Atoi(parts[0]); err == nil {
			if m, err = strconv.Atoi(parts[1]); err == nil {
				s, err = strconv.Atoi(parts[2])
			}
		}
	default:
		return ""
	}
	if err != nil {
		return ""
	}

	total := h*3600 + m*60 + s
	if total <= 0 {
		return ""
	}
	h, m, s = total/3600, (total%3600)/60, total%60

	var b strings.Builder
	b.WriteString("PT")
	if h > 0 {
		fmt.Fprintf(&b, "%dH", h)
	}
	if m > 0 {
		fmt.Fprintf(&b, "%dM", m)
	}
	if s > 0 || (h == 0 && m == 0) {
		fmt.Fprintf(&b, "%dS", s)
	}
	return b.String()
}

// podcastEpisodeColumns is the column list shared by every query that scans
// into a PodcastEpisode, so the SELECT list and scanPodcastEpisode's Scan
// call can never drift apart.
const podcastEpisodeColumns = `id, feed_url, show_label, guid, title, published, enclosure_url,
	       length, content_url, duration, status, listened_at, keep, created, updated`

// rowScanner is satisfied by both *sql.Row and *sql.Rows, so
// scanPodcastEpisode works for a single-row lookup and a multi-row list.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanPodcastEpisode scans one row (selected with podcastEpisodeColumns) into
// a PodcastEpisode, resolving the nullable columns (feed_url, content_url,
// duration, listened_at) to "" and keep to a bool.
func scanPodcastEpisode(row rowScanner) (PodcastEpisode, error) {
	var e PodcastEpisode
	var feedURL, contentURL, duration, listenedAt sql.NullString
	var length sql.NullInt64
	var keep int
	if err := row.Scan(&e.ID, &feedURL, &e.ShowLabel, &e.GUID, &e.Title, &e.Published,
		&e.EnclosureURL, &length, &contentURL, &duration, &e.Status, &listenedAt, &keep, &e.Created, &e.Updated); err != nil {
		return PodcastEpisode{}, err
	}
	e.FeedURL = feedURL.String
	e.Length = length.Int64
	e.ContentURL = contentURL.String
	e.Duration = duration.String
	e.ListenedAt = listenedAt.String
	e.Keep = keep != 0
	return e, nil
}

/** ListPodcastEpisodes returns every episode stored for a given feed, newest
 * published first.
 *
 * Parameters:
 *   feedURL (string) — the subscribed feed to list episodes for
 *
 * Returns:
 *   []PodcastEpisode — episodes for that feed; nil if none
 *   error            — non-nil if the collection is not open or on a database failure
 *
 * Example:
 *   episodes, err := col.ListPodcastEpisodes("https://feeds.wnyc.org/radiolab")
 */
func (c *Collection) ListPodcastEpisodes(feedURL string) ([]PodcastEpisode, error) {
	if !c.isOpen {
		return nil, fmt.Errorf("collection is not open")
	}
	rows, err := c.db.Query(`SELECT `+podcastEpisodeColumns+`
		FROM podcast_episodes WHERE feed_url = ? ORDER BY published DESC`, feedURL)
	if err != nil {
		return nil, fmt.Errorf("listing episodes for %s: %w", feedURL, err)
	}
	defer rows.Close()

	var out []PodcastEpisode
	for rows.Next() {
		e, err := scanPodcastEpisode(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning episode: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing episodes for %s: %w", feedURL, err)
	}
	return out, nil
}

/** ListPodcastEpisodesByShow returns every episode stored under a given show
 * label (matching podcast_episodes.show_label, whether the episode came from
 * a feed sync or a manual ingest), newest published first.
 *
 * Parameters:
 *   label (string) — the show label to list episodes for
 *
 * Returns:
 *   []PodcastEpisode — episodes for that show; nil if none
 *   error            — non-nil if the collection is not open or on a database failure
 *
 * Example:
 *   episodes, err := col.ListPodcastEpisodesByShow("Radiolab")
 */
func (c *Collection) ListPodcastEpisodesByShow(label string) ([]PodcastEpisode, error) {
	if !c.isOpen {
		return nil, fmt.Errorf("collection is not open")
	}
	rows, err := c.db.Query(`SELECT `+podcastEpisodeColumns+`
		FROM podcast_episodes WHERE show_label = ? ORDER BY published DESC`, label)
	if err != nil {
		return nil, fmt.Errorf("listing episodes for show %q: %w", label, err)
	}
	defer rows.Close()

	out := []PodcastEpisode{}
	for rows.Next() {
		e, err := scanPodcastEpisode(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning episode: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing episodes for show %q: %w", label, err)
	}
	return out, nil
}

// getPodcastEpisode looks up a single episode by id, returning an error
// wrapping sql.ErrNoRows when it does not exist.
func (c *Collection) getPodcastEpisode(id string) (PodcastEpisode, error) {
	row := c.db.QueryRow(`SELECT `+podcastEpisodeColumns+`
		FROM podcast_episodes WHERE id = ?`, id)
	e, err := scanPodcastEpisode(row)
	if errors.Is(err, sql.ErrNoRows) {
		return PodcastEpisode{}, fmt.Errorf("podcast episode %s: %w", id, sql.ErrNoRows)
	}
	if err != nil {
		return PodcastEpisode{}, fmt.Errorf("loading podcast episode %s: %w", id, err)
	}
	return e, nil
}

/** PodcastShowSummary describes one subscribed show for the Podcasts browse tab.
 *
 * Parameters:
 *   Label        (string) — display label, from subscriptions.md
 *   FeedURL      (string) — the feed URL
 *   EpisodeCount (int)    — number of episodes stored under this show's label
 *   LastSyncedAt (string) — RFC 3339 timestamp of the last sync attempt; empty if never synced
 *   LastError    (string) — error from the last sync attempt; empty on success
 *
 * Example:
 *   show := audiobox.PodcastShowSummary{Label: "Radiolab", EpisodeCount: 12}
 */
type PodcastShowSummary struct {
	Label        string `json:"label"`
	FeedURL      string `json:"feedURL"`
	EpisodeCount int    `json:"episodeCount"`
	LastSyncedAt string `json:"lastSyncedAt,omitempty"`
	LastError    string `json:"lastError,omitempty"`
}

/** ListPodcastShows returns every subscribed show, alphabetical by label, with
 * its episode count and last sync outcome.
 *
 * A subscription in subscriptions.md that no sync has reached yet is listed
 * too, with no episodes and no sync time, so a new subscriber sees what they
 * subscribed to before pressing Sync Podcasts.
 *
 * Returns:
 *   []PodcastShowSummary — one entry per synced feed plus one per unsynced subscription; empty, never nil
 *   error                — non-nil if the collection is not open or on a database failure
 *
 * Example:
 *   shows, err := col.ListPodcastShows()
 */
func (c *Collection) ListPodcastShows() ([]PodcastShowSummary, error) {
	if !c.isOpen {
		return nil, fmt.Errorf("collection is not open")
	}
	rows, err := c.db.Query(`
		SELECT f.feed_url, f.show_label, f.last_synced_at, f.last_error,
		       (SELECT COUNT(*) FROM podcast_episodes e WHERE e.show_label = f.show_label) AS episode_count
		FROM podcast_feeds f
		ORDER BY f.show_label COLLATE NOCASE
	`)
	if err != nil {
		return nil, fmt.Errorf("listing podcast shows: %w", err)
	}
	defer rows.Close()

	out := []PodcastShowSummary{}
	synced := map[string]bool{}
	for rows.Next() {
		var s PodcastShowSummary
		var lastSyncedAt, lastError sql.NullString
		if err := rows.Scan(&s.FeedURL, &s.Label, &lastSyncedAt, &lastError, &s.EpisodeCount); err != nil {
			return nil, fmt.Errorf("scanning podcast show: %w", err)
		}
		s.LastSyncedAt = lastSyncedAt.String
		s.LastError = lastError.String
		out = append(out, s)
		synced[s.FeedURL] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing podcast shows: %w", err)
	}
	subs, err := c.LoadSubscriptions()
	if err != nil {
		return nil, err
	}
	added := false
	for _, sub := range subs {
		if synced[sub.FeedURL] {
			continue
		}
		synced[sub.FeedURL] = true
		out = append(out, PodcastShowSummary{Label: sub.Label, FeedURL: sub.FeedURL})
		added = true
	}
	if added {
		sort.SliceStable(out, func(i, j int) bool {
			return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
		})
	}
	return out, nil
}

// podcastContentTypeExt maps common podcast enclosure content types to a
// file extension, so a downloaded episode gets a sensible filename even when
// the enclosure URL itself carries no extension.
var podcastContentTypeExt = map[string]string{
	"audio/mpeg":   ".mp3",
	"audio/mp3":    ".mp3",
	"audio/mp4":    ".m4a",
	"audio/x-m4a":  ".m4a",
	"audio/aac":    ".aac",
	"audio/ogg":    ".ogg",
	"audio/wav":    ".wav",
	"audio/x-wav":  ".wav",
	"audio/flac":   ".flac",
	"audio/x-flac": ".flac",
}

// extensionForContentType picks a file extension for a downloaded episode:
// by content type first, falling back to the enclosure URL's own extension,
// and finally to ".mp3" (the overwhelmingly common podcast format) when
// neither gives an answer.
// podcastAudioExts are the file extensions that vouch for a download served
// under a generic binary content type.
var podcastAudioExts = map[string]bool{
	".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".oga": true,
	".opus": true, ".wav": true, ".flac": true, ".mp4": true,
}

// isPodcastAudio reports whether a download is audio: its content type says
// so (audio/*), or it is a generic binary type (some hosts, Substack among
// them, serve every file as binary/octet-stream) and the enclosure URL names
// an audio file. A page or any other type is never audio, whatever the URL
// says, which is what keeps an HTML error page from being saved as an episode.
func isPodcastAudio(contentType, enclosureURL string) bool {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if strings.HasPrefix(ct, "audio/") {
		return true
	}
	if ct != "binary/octet-stream" && ct != "application/octet-stream" {
		return false
	}
	path := strings.SplitN(strings.SplitN(enclosureURL, "?", 2)[0], "#", 2)[0]
	return podcastAudioExts[strings.ToLower(filepath.Ext(path))]
}

func extensionForContentType(contentType, enclosureURL string) string {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if ext, ok := podcastContentTypeExt[ct]; ok {
		return ext
	}
	if ext := filepath.Ext(strings.SplitN(enclosureURL, "?", 2)[0]); ext != "" {
		return ext
	}
	return ".mp3"
}

// slugifyFilename converts a title into a filesystem-safe basename: runs of
// characters other than ASCII letters/digits collapse to a single hyphen,
// and leading/trailing hyphens are trimmed. Returns "episode" for an input
// with no alphanumeric characters at all.
func slugifyFilename(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if out == "" {
		return "episode"
	}
	return out
}

// uniquePodcastFilePath returns dir/baseSlug+ext, or, if that path already
// exists (two episodes sharing a title), dir/baseSlug-<id prefix>+ext.
func uniquePodcastFilePath(dir, baseSlug, ext, episodeID string) string {
	candidate := filepath.Join(dir, baseSlug+ext)
	if _, err := os.Stat(candidate); errors.Is(err, fs.ErrNotExist) {
		return candidate
	}
	suffix := episodeID
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}
	return filepath.Join(dir, baseSlug+"-"+suffix+ext)
}

/** DownloadPodcastEpisode fetches an episode's audio using http.DefaultClient.
 * See DownloadPodcastEpisodeWithClient for details.
 *
 * Parameters:
 *   id (string) — the podcast_episodes id to download
 *
 * Returns:
 *   PodcastEpisode — the episode, updated with its new ContentURL and status
 *   error          — non-nil if the episode does not exist, has no enclosure, or the fetch/write fails
 *
 * Example:
 *   ep, err := col.DownloadPodcastEpisode(id)
 */
func (c *Collection) DownloadPodcastEpisode(id string) (PodcastEpisode, error) {
	return c.DownloadPodcastEpisodeWithClient(http.DefaultClient, id)
}

/** DownloadPodcastEpisodeWithClient fetches an episode's EnclosureURL and
 * saves it under AudioDir/Podcasts/<slugified show label>/, then marks the
 * episode downloaded. The response's Content-Type must start with "audio/";
 * anything else is rejected without writing a file, since sync only records
 * enclosure URLs and never inspects what they actually serve.
 *
 * Already-downloaded episodes (ContentURL already set) are returned as-is
 * without a network call — the operation is idempotent, so retrying a
 * "Download All New" batch after a partial failure is always safe.
 *
 * Parameters:
 *   client (*http.Client) — HTTP client used for the fetch
 *   id     (string)       — the podcast_episodes id to download
 *
 * Returns:
 *   PodcastEpisode — the episode, updated with its new ContentURL and status
 *   error          — non-nil if the episode does not exist, has no enclosure, or the fetch/write fails
 *
 * Example:
 *   ep, err := col.DownloadPodcastEpisodeWithClient(&http.Client{Timeout: 30 * time.Second}, id)
 */
func (c *Collection) DownloadPodcastEpisodeWithClient(client *http.Client, id string) (PodcastEpisode, error) {
	if !c.isOpen {
		return PodcastEpisode{}, fmt.Errorf("collection is not open")
	}
	ep, err := c.getPodcastEpisode(id)
	if err != nil {
		return PodcastEpisode{}, err
	}
	if ep.ContentURL != "" {
		return ep, nil
	}
	if ep.EnclosureURL == "" {
		return PodcastEpisode{}, &StateError{Err: fmt.Errorf("podcast episode %s has no enclosure to download", id)}
	}

	resp, err := client.Get(ep.EnclosureURL)
	if err != nil {
		return PodcastEpisode{}, fmt.Errorf("fetching %s: %w", ep.EnclosureURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return PodcastEpisode{}, &FetchError{Err: fmt.Errorf("fetching %s: unexpected status %s", ep.EnclosureURL, resp.Status)}
	}
	contentType := resp.Header.Get("Content-Type")
	if !isPodcastAudio(contentType, ep.EnclosureURL) {
		return PodcastEpisode{}, &FetchError{Err: fmt.Errorf("fetching %s: unexpected content type %q, expected audio/*", ep.EnclosureURL, contentType)}
	}

	destDir := filepath.Join(c.cfg.AudioDir, "Podcasts", slugifyFilename(ep.ShowLabel))
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return PodcastEpisode{}, fmt.Errorf("creating %s: %w", destDir, err)
	}
	destPath := uniquePodcastFilePath(destDir, slugifyFilename(ep.Title), extensionForContentType(contentType, ep.EnclosureURL), ep.ID)

	f, err := os.Create(destPath)
	if err != nil {
		return PodcastEpisode{}, fmt.Errorf("creating %s: %w", destPath, err)
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(destPath)
		return PodcastEpisode{}, fmt.Errorf("writing %s: %w", destPath, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(destPath)
		return PodcastEpisode{}, fmt.Errorf("closing %s: %w", destPath, err)
	}

	rel, err := filepath.Rel(c.cfg.AudioDir, destPath)
	if err != nil {
		os.Remove(destPath)
		return PodcastEpisode{}, fmt.Errorf("computing relative path for %s: %w", destPath, err)
	}

	if _, err := c.db.Exec(`
		UPDATE podcast_episodes SET content_url = ?, status = ?, updated = CURRENT_TIMESTAMP WHERE id = ?
	`, rel, PodcastStatusDownloaded, id); err != nil {
		return PodcastEpisode{}, fmt.Errorf("updating podcast episode %s: %w", id, err)
	}

	ep.ContentURL = rel
	ep.Status = PodcastStatusDownloaded
	return ep, nil
}

/** PodcastBatchResult is what DownloadNewestPodcastEpisodesWithClient reports.
 *
 * Example:
 *   res, _ := col.DownloadNewestPodcastEpisodesWithClient(client, "Radiolab", 10, nil)
 *   fmt.Printf("%d of %d fetched, %d failed\n", res.Downloaded, res.Requested, res.Failed)
 */
type PodcastBatchResult struct {
	Requested  int      // the count asked for
	Downloaded int      // episodes fetched by this call
	Failed     int      // episodes whose fetch failed
	Errors     []string // one message per failure
}

/** DownloadNewestPodcastEpisodesWithClient makes sure the newest count
 * episodes of a show are downloaded, fetching only those not already on disk.
 * It is how a subscriber catches up: count is the total number of newest
 * episodes wanted locally, not the number of additional ones. Episodes
 * already downloaded or listened inside that window are left alone.
 *
 * A failed fetch is recorded in the result and does not stop the rest.
 *
 * Parameters:
 *   client   (*http.Client)         — HTTP client used for every fetch
 *   label    (string)               — the show label
 *   count    (int)                  — how many of the newest episodes to have downloaded; must be positive
 *   progress (func(done, total int)) — optional; called after each attempted fetch, total being how many this call must fetch
 *
 * Returns:
 *   PodcastBatchResult — what was fetched and what failed
 *   error              — *ArgError for a non-positive count; sql.ErrNoRows if the show has no episodes; otherwise a database failure
 *
 * Example:
 *   res, err := col.DownloadNewestPodcastEpisodesWithClient(http.DefaultClient, "Radiolab", 10, nil)
 */
func (c *Collection) DownloadNewestPodcastEpisodesWithClient(client *http.Client, label string, count int, progress func(done, total int)) (PodcastBatchResult, error) {
	if count < 1 {
		return PodcastBatchResult{}, &ArgError{Err: fmt.Errorf("count must be at least 1, got %d", count)}
	}
	episodes, err := c.ListPodcastEpisodesByShow(label)
	if err != nil {
		return PodcastBatchResult{}, err
	}
	if len(episodes) == 0 {
		return PodcastBatchResult{}, fmt.Errorf("show %q: %w", label, sql.ErrNoRows)
	}
	if len(episodes) > count {
		episodes = episodes[:count]
	}
	res := c.downloadEpisodes(client, episodes, progress)
	res.Requested = count
	return res, nil
}

// downloadEpisodes fetches those of eps (already chosen by the caller) that
// are not on disk, one at a time. A failed fetch is recorded and does not stop
// the rest. Requested is left for the caller to set.
func (c *Collection) downloadEpisodes(client *http.Client, eps []PodcastEpisode, progress func(done, total int)) PodcastBatchResult {
	var todo []PodcastEpisode
	for _, ep := range eps {
		if ep.ContentURL == "" {
			todo = append(todo, ep)
		}
	}
	var res PodcastBatchResult
	for i, ep := range todo {
		if _, err := c.DownloadPodcastEpisodeWithClient(client, ep.ID); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", ep.Title, err))
		} else {
			res.Downloaded++
		}
		if progress != nil {
			progress(i+1, len(todo))
		}
	}
	return res
}

// maxPodcastBatch bounds one catch-up request so a typo cannot queue
// thousands of downloads.
const maxPodcastBatch = 500

/** ParsePodcastDate reads the date a person or a slider gives for a catch-up:
 * either YYYY-MM-DD, taken as a whole day in UTC, or a full RFC 3339
 * timestamp, which is exact.
 *
 * Parameters:
 *   s        (string) — the text to read
 *   endOfDay (bool)   — for a plain date, return its last second (23:59:59Z)
 *                       instead of its first; it makes an "until" include the whole day
 *
 * Returns:
 *   time.Time — the instant, in UTC
 *   error     — non-nil if s is neither form
 *
 * Example:
 *   from, _ := ParsePodcastDate("2026-11-01", false) // 2026-11-01T00:00:00Z
 *   to, _ := ParsePodcastDate("2026-11-30", true)    // 2026-11-30T23:59:59Z
 */
func ParsePodcastDate(s string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), nil
	}
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date: use YYYY-MM-DD or an RFC 3339 timestamp", s)
	}
	if endOfDay {
		d = d.Add(24*time.Hour - time.Second)
	}
	return d.UTC(), nil
}

/** DownloadPodcastEpisodesBetweenWithClient makes sure every episode of a show
 * published from `from` to `to` (both included) is downloaded, fetching only
 * those not already on disk. A zero `to` means "up to the newest". Episodes
 * with no publication date are never in a range.
 *
 * A range matching more than 500 episodes is refused, not truncated: narrow
 * it. A range matching none is not an error (Requested is 0).
 *
 * Parameters:
 *   client   (*http.Client)          — HTTP client used for every fetch
 *   label    (string)                — the show label
 *   from     (time.Time)             — earliest publication time wanted
 *   to       (time.Time)             — latest publication time wanted; zero for no limit
 *   progress (func(done, total int)) — optional; as for DownloadNewestPodcastEpisodesWithClient
 *
 * Returns:
 *   PodcastBatchResult — Requested is how many episodes fall in the range
 *   error              — *ArgError for a reversed or over-large range; sql.ErrNoRows if the show has no episodes
 *
 * Example:
 *   res, err := col.DownloadPodcastEpisodesBetweenWithClient(http.DefaultClient, "Radiolab", from, time.Time{}, nil)
 */
func (c *Collection) DownloadPodcastEpisodesBetweenWithClient(client *http.Client, label string, from, to time.Time, progress func(done, total int)) (PodcastBatchResult, error) {
	if !to.IsZero() && to.Before(from) {
		return PodcastBatchResult{}, &ArgError{Err: fmt.Errorf("the range ends (%s) before it starts (%s)", to.Format(time.RFC3339), from.Format(time.RFC3339))}
	}
	episodes, err := c.ListPodcastEpisodesByShow(label)
	if err != nil {
		return PodcastBatchResult{}, err
	}
	if len(episodes) == 0 {
		return PodcastBatchResult{}, fmt.Errorf("show %q: %w", label, sql.ErrNoRows)
	}
	var inRange []PodcastEpisode
	for _, ep := range episodes {
		pub, err := time.Parse(time.RFC3339, ep.Published)
		if err != nil || pub.Before(from) || (!to.IsZero() && pub.After(to)) {
			continue
		}
		inRange = append(inRange, ep)
	}
	if len(inRange) > maxPodcastBatch {
		return PodcastBatchResult{}, &ArgError{Err: fmt.Errorf("%d episodes fall in that range; the most one request takes is %d, so narrow it", len(inRange), maxPodcastBatch)}
	}
	res := c.downloadEpisodes(client, inRange, progress)
	res.Requested = len(inRange)
	return res, nil
}

/** PodcastRetentionDays returns how many days a listened episode is kept
 * before a sweep may delete it: the config's podcastRetentionDays. Unset (0)
 * means no wait; a negative value means sweeping is turned off.
 *
 * Returns:
 *   int — days to wait; 0 for none; negative when the sweep is off
 *
 * Example:
 *   days := col.PodcastRetentionDays() // 0 unless configured otherwise
 */
func (c *Collection) PodcastRetentionDays() int {
	return c.cfg.PodcastRetentionDays
}

/** MarkPodcastEpisodeListened sets an episode's status to "listened" and
 * records the current time as ListenedAt.
 *
 * Parameters:
 *   id (string) — the podcast_episodes id to mark
 *
 * Returns:
 *   PodcastEpisode — the episode after the update
 *   error          — non-nil if the episode does not exist or on a database failure
 *
 * Example:
 *   ep, err := col.MarkPodcastEpisodeListened(id)
 */
func (c *Collection) MarkPodcastEpisodeListened(id string) (PodcastEpisode, error) {
	if !c.isOpen {
		return PodcastEpisode{}, fmt.Errorf("collection is not open")
	}
	if _, err := c.getPodcastEpisode(id); err != nil {
		return PodcastEpisode{}, err
	}
	if _, err := c.db.Exec(`
		UPDATE podcast_episodes SET status = ?, listened_at = CURRENT_TIMESTAMP, updated = CURRENT_TIMESTAMP WHERE id = ?
	`, PodcastStatusListened, id); err != nil {
		return PodcastEpisode{}, fmt.Errorf("marking podcast episode %s listened: %w", id, err)
	}
	return c.getPodcastEpisode(id)
}

/** MarkPodcastEpisodeUnlistened reverts an episode's status to "downloaded"
 * (or "new" if it was never downloaded) and clears ListenedAt.
 *
 * Parameters:
 *   id (string) — the podcast_episodes id to revert
 *
 * Returns:
 *   PodcastEpisode — the episode after the update
 *   error          — non-nil if the episode does not exist or on a database failure
 *
 * Example:
 *   ep, err := col.MarkPodcastEpisodeUnlistened(id)
 */
func (c *Collection) MarkPodcastEpisodeUnlistened(id string) (PodcastEpisode, error) {
	if !c.isOpen {
		return PodcastEpisode{}, fmt.Errorf("collection is not open")
	}
	ep, err := c.getPodcastEpisode(id)
	if err != nil {
		return PodcastEpisode{}, err
	}
	newStatus := PodcastStatusNew
	if ep.ContentURL != "" {
		newStatus = PodcastStatusDownloaded
	}
	if _, err := c.db.Exec(`
		UPDATE podcast_episodes SET status = ?, listened_at = NULL, updated = CURRENT_TIMESTAMP WHERE id = ?
	`, newStatus, id); err != nil {
		return PodcastEpisode{}, fmt.Errorf("marking podcast episode %s unlistened: %w", id, err)
	}
	return c.getPodcastEpisode(id)
}

/** SetPodcastEpisodeKeep sets or clears an episode's Keep flag, which exempts
 * it from the retention sweep regardless of age.
 *
 * Parameters:
 *   id   (string) — the podcast_episodes id to update
 *   keep (bool)   — true to exempt from the sweep, false to make it sweepable again
 *
 * Returns:
 *   PodcastEpisode — the episode after the update
 *   error          — non-nil if the episode does not exist or on a database failure
 *
 * Example:
 *   ep, err := col.SetPodcastEpisodeKeep(id, true)
 */
func (c *Collection) SetPodcastEpisodeKeep(id string, keep bool) (PodcastEpisode, error) {
	if !c.isOpen {
		return PodcastEpisode{}, fmt.Errorf("collection is not open")
	}
	if _, err := c.getPodcastEpisode(id); err != nil {
		return PodcastEpisode{}, err
	}
	keepInt := 0
	if keep {
		keepInt = 1
	}
	if _, err := c.db.Exec(`
		UPDATE podcast_episodes SET keep = ?, updated = CURRENT_TIMESTAMP WHERE id = ?
	`, keepInt, id); err != nil {
		return PodcastEpisode{}, fmt.Errorf("setting keep on podcast episode %s: %w", id, err)
	}
	return c.getPodcastEpisode(id)
}

/** DeletePodcastEpisode removes an episode's row and, if present, its
 * downloaded audio file. A later sync does not list it again. A file that is already missing is not an error —
 * the row is removed either way.
 *
 * Parameters:
 *   id (string) — the podcast_episodes id to delete
 *
 * Returns:
 *   error — non-nil if the episode does not exist, the file can't be removed
 *           for a reason other than already being absent, or on a database failure
 *
 * Example:
 *   err := col.DeletePodcastEpisode(id)
 */
func (c *Collection) DeletePodcastEpisode(id string) error {
	if !c.isOpen {
		return fmt.Errorf("collection is not open")
	}
	ep, err := c.getPodcastEpisode(id)
	if err != nil {
		return err
	}
	if ep.ContentURL != "" {
		path := filepath.Join(c.cfg.AudioDir, ep.ContentURL)
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("deleting file %s: %w", path, err)
		}
	}
	if err := c.forgetEpisode(id); err != nil {
		return fmt.Errorf("deleting podcast episode %s: %w", id, err)
	}
	return nil
}

/** SweepPodcastEpisodes deletes every episode (row and downloaded file) whose
 * status is "listened" and whose Keep flag is false, once it has been
 * listened to for PodcastRetentionDays (by default, at once). A later sync
 * does not list them again. A negative PodcastRetentionDays turns the sweep
 * off and no episode is removed. Either way, empty folders under Podcasts/
 * are removed.
 *
 * Returns:
 *   int   — number of episodes removed
 *   error — non-nil on a database or filesystem failure; a file already
 *           missing on disk is not an error
 *
 * Example:
 *   n, err := col.SweepPodcastEpisodes()
 */
func (c *Collection) SweepPodcastEpisodes() (int, error) {
	if !c.isOpen {
		return 0, fmt.Errorf("collection is not open")
	}
	// Folders emptied by this or an earlier removal go whatever the retention.
	retentionDays := c.PodcastRetentionDays()
	if retentionDays < 0 {
		return 0, c.removeEmptyPodcastDirs()
	}

	rows, err := c.db.Query(`
		SELECT id, content_url FROM podcast_episodes
		WHERE status = ? AND keep = 0 AND listened_at IS NOT NULL
		  AND listened_at <= datetime('now', ?)
	`, PodcastStatusListened, fmt.Sprintf("-%d days", retentionDays))
	if err != nil {
		return 0, fmt.Errorf("sweep: querying stale episodes: %w", err)
	}
	type staleEpisode struct{ id, contentURL string }
	var stale []staleEpisode
	for rows.Next() {
		var s staleEpisode
		var contentURL sql.NullString
		if err := rows.Scan(&s.id, &contentURL); err != nil {
			rows.Close()
			return 0, fmt.Errorf("sweep: scanning row: %w", err)
		}
		s.contentURL = contentURL.String
		stale = append(stale, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("sweep: iterating rows: %w", err)
	}

	removed := 0
	for _, s := range stale {
		if s.contentURL != "" {
			path := filepath.Join(c.cfg.AudioDir, s.contentURL)
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return removed, fmt.Errorf("sweep: removing file %s: %w", path, err)
			}
		}
		if err := c.forgetEpisode(s.id); err != nil {
			return removed, fmt.Errorf("sweep: deleting episode %s: %w", s.id, err)
		}
		removed++
	}
	return removed, c.removeEmptyPodcastDirs()
}

// resolveUnderAudioDir resolves a caller-supplied path (relative to
// AudioDir) to an absolute directory path, rejecting anything that would
// resolve outside AudioDir (e.g. "../../etc").
func (c *Collection) resolveUnderAudioDir(rel string) (string, error) {
	audioDir := filepath.Clean(c.cfg.AudioDir)
	joined := filepath.Join(audioDir, rel)
	if joined != audioDir && !strings.HasPrefix(joined, audioDir+string(filepath.Separator)) {
		return "", &ArgError{Err: fmt.Errorf("destination %q escapes AudioDir", rel)}
	}
	return joined, nil
}

// moveFile relocates src to dst, using os.Rename when possible (the common
// case: source and destination both live under the same AudioDir) and
// falling back to copy-then-remove when Rename fails, so a migration still
// works if AudioDir happens to span more than one filesystem.
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening %s: %w", src, err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return fmt.Errorf("copying %s to %s: %w", src, dst, err)
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return fmt.Errorf("closing %s: %w", dst, err)
	}
	if err := os.Remove(src); err != nil {
		return fmt.Errorf("removing original %s after copy: %w", src, err)
	}
	return nil
}

/** MigratePodcastEpisodeToLibrary moves a downloaded (or ingested) episode's
 * audio file into destination (a path relative to AudioDir, created if it
 * doesn't exist) and records it as a normal audio_files entry:
 * SchemaType "AudioObject", Name from the episode title, InAlbum from the
 * show label, ByArtist the show label as an Organization, Duration and
 * DatePublished carried over, and a freshly computed checksum. The
 * podcast_episodes row is removed once the library record exists — the file
 * is now an ordinary library track and is no longer subject to the podcast
 * sweep.
 *
 * The library record is created before the file is moved; if the move then
 * fails, the just-created record is rolled back so the episode is left
 * exactly as it was (still a podcast episode, file untouched).
 *
 * Parameters:
 *   id          (string) — the podcast_episodes id to migrate
 *   destination (string) — destination folder, relative to AudioDir
 *
 * Returns:
 *   string — the new audio_files id
 *   error  — non-nil if the episode does not exist, has no downloaded file,
 *            destination escapes AudioDir, or the move/database step fails
 *
 * Example:
 *   audioID, err := col.MigratePodcastEpisodeToLibrary(id, "Classical/Lectures")
 */
func (c *Collection) MigratePodcastEpisodeToLibrary(id, destination string) (string, error) {
	if !c.isOpen {
		return "", fmt.Errorf("collection is not open")
	}
	ep, err := c.getPodcastEpisode(id)
	if err != nil {
		return "", err
	}
	if ep.ContentURL == "" {
		return "", &StateError{Err: fmt.Errorf("podcast episode %s has no downloaded file to migrate", id)}
	}

	oldPath := filepath.Join(c.cfg.AudioDir, ep.ContentURL)
	checksum, err := computeSHA256(oldPath)
	if err != nil {
		return "", err
	}

	destDir, err := c.resolveUnderAudioDir(destination)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return "", fmt.Errorf("creating %s: %w", destDir, err)
	}

	filename := filepath.Base(oldPath)
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	newPath := uniquePodcastFilePath(destDir, base, ext, ep.ID)

	relContentURL, err := filepath.Rel(c.cfg.AudioDir, newPath)
	if err != nil {
		return "", fmt.Errorf("computing relative path for %s: %w", newPath, err)
	}

	info := AudioInfo{
		SchemaType:        "AudioObject",
		Name:              ep.Title,
		ContentURL:        relContentURL,
		EncodingFormat:    getMIMEType(newPath),
		Duration:          ep.Duration,
		DatePublished:     ep.Published,
		InAlbum:           ep.ShowLabel,
		ByArtist:          []Agent{{Type: "Organization", Name: ep.ShowLabel}},
		Checksum:          checksum,
		ChecksumAlgorithm: "sha256",
	}

	newID, err := c.Create(info)
	if err != nil {
		return "", fmt.Errorf("creating library record for podcast episode %s: %w", id, err)
	}

	if err := moveFile(oldPath, newPath); err != nil {
		if delErr := c.Delete(newID); delErr != nil {
			return "", fmt.Errorf("moving %s to %s: %w (rollback also failed: %v)", oldPath, newPath, err, delErr)
		}
		return "", fmt.Errorf("moving %s to %s: %w", oldPath, newPath, err)
	}

	if err := c.forgetEpisode(id); err != nil {
		return "", fmt.Errorf("removing podcast episode %s after migration: %w", id, err)
	}
	return newID, nil
}
