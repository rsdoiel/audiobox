package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// podcastServer serves one feed with two episodes whose enclosures are real
// audio (the bytes of a WAV) on the same server. /gone answers 404 and /text
// answers text/plain, for the failing downloads.
func podcastServer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Test Show</title>
<item><title>Episode One</title><guid>ep-1</guid><pubDate>Mon, 01 Sep 2026 12:00:00 GMT</pubDate>
<enclosure url="%[1]s/ep1.mp3" length="10" type="audio/mpeg"/></item>
<item><title>Episode Two</title><guid>ep-2</guid><pubDate>Tue, 02 Sep 2026 12:00:00 GMT</pubDate>
<enclosure url="%[1]s/gone.mp3" length="10" type="audio/mpeg"/></item>
<item><title>Episode Three</title><guid>ep-3</guid><pubDate>Wed, 03 Sep 2026 12:00:00 GMT</pubDate>
<enclosure url="%[1]s/text.mp3" length="10" type="audio/mpeg"/></item>
</channel></rss>`, srv.URL)
		case "/stories.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			fmt.Fprint(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Stories</title>
<item><title>A story</title><guid>s1</guid></item><item><title>Another</title><guid>s2</guid></item></channel></rss>`)
		case "/ep1.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Write([]byte("not really mp3 but audio/ is what is checked"))
		case "/text.mp3":
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte("hello"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// episodeIDs returns title to ID for a show's episodes, read as a script would.
func episodeIDs(t *testing.T, home, show string) map[string]string {
	t.Helper()
	r := runAudiobox(t, home, "-fmt", "json", "podcast", "list", show)
	var l struct {
		Episodes []struct {
			ID, Title, Status string
			Keep              bool
		} `json:"episodes"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &l); err != nil {
		t.Fatalf("podcast list json: %v, %q (%s)", err, r.stdout, r.stderr)
	}
	out := map[string]string{}
	for _, e := range l.Episodes {
		out[e.Title] = e.ID
	}
	return out
}

// The podcast verbs, end to end against a local feed: add, sync, list, get,
// mark, migrate, delete and sweep.
func TestPodcastVerbs(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHome(t)

	if r := runAudiobox(t, home, "podcast", "list"); r.code != 0 {
		t.Fatalf("list on a fresh collection: exit %d: %s", r.code, r.stderr)
	}
	if r := runAudiobox(t, home, "podcast", "add", "Test Show", srv.URL+"/feed.xml"); r.code != 0 {
		t.Fatalf("add: exit %d: %s", r.code, r.stderr)
	}

	r := runAudiobox(t, home, "-fmt", "json", "podcast", "sync")
	var sync struct {
		FeedsChecked int `json:"feedsChecked"`
		NewEpisodes  int `json:"newEpisodes"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &sync); err != nil || r.code != 0 || sync.FeedsChecked != 1 || sync.NewEpisodes != 3 {
		t.Fatalf("sync: exit %d, %v, %q (%s)", r.code, err, r.stdout, r.stderr)
	}
	r = runAudiobox(t, home, "podcast", "list")
	if r.code != 0 || !strings.Contains(r.stdout, `"Test Show" (3 episodes)`) {
		t.Errorf("list shows: exit %d, %q", r.code, r.stdout)
	}
	if r := runAudiobox(t, home, "podcast", "sync"); r.code != 0 || !strings.Contains(r.stdout, "0 new") {
		t.Errorf("second sync: exit %d, %q", r.code, r.stdout)
	}

	ids := episodeIDs(t, home, "Test Show")
	if len(ids) != 3 {
		t.Fatalf("episodes: %v", ids)
	}
	one := ids["Episode One"]

	r = runAudiobox(t, home, "podcast", "get", one)
	if r.code != 0 || !strings.Contains(r.stdout, one) {
		t.Fatalf("get: exit %d, %q (%s)", r.code, r.stdout, r.stderr)
	}
	for _, mark := range []string{"listened", "unlistened", "keep", "unkeep"} {
		if r := runAudiobox(t, home, "podcast", "mark", one, mark); r.code != 0 {
			t.Errorf("mark %s: exit %d: %s", mark, r.code, r.stderr)
		}
	}
	r = runAudiobox(t, home, "-fmt", "json", "podcast", "mark", one, "keep")
	var ep struct {
		Keep bool `json:"keep"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &ep); err != nil || !ep.Keep {
		t.Errorf("mark keep json: %v, %q", err, r.stdout)
	}

	r = runAudiobox(t, home, "podcast", "migrate", one, "Music/Podcasts")
	if r.code != 0 {
		t.Fatalf("migrate: exit %d: %s", r.code, r.stderr)
	}
	if s := runAudiobox(t, home, "search", "Episode One"); s.code != 0 {
		t.Errorf("a migrated episode is not in the library: exit %d, %q", s.code, s.stdout)
	}

	two := ids["Episode Two"]
	if r := runAudiobox(t, home, "podcast", "delete", two); r.code != 0 {
		t.Errorf("delete: exit %d: %s", r.code, r.stderr)
	}
	if r := runAudiobox(t, home, "podcast", "delete", two); r.code != 1 {
		t.Errorf("delete again: exit %d, want 1", r.code)
	}
	if r := runAudiobox(t, home, "podcast", "sweep"); r.code != 0 {
		t.Errorf("sweep: exit %d: %s", r.code, r.stderr)
	}
}

// Podcast failures use the workspace classes.
func TestPodcastExitStatus(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHome(t)
	runAudiobox(t, home, "podcast", "add", "Test Show", srv.URL+"/feed.xml")
	runAudiobox(t, home, "podcast", "sync")
	ids := episodeIDs(t, home, "Test Show")
	if r := runAudiobox(t, home, "podcast", "get", ids["Episode One"]); r.code != 0 {
		t.Fatalf("get: exit %d: %s", r.code, r.stderr)
	}

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no subcommand", []string{"podcast"}, 2},
		{"unknown subcommand", []string{"podcast", "bogus"}, 2},
		{"add without a feed", []string{"podcast", "add", "Label"}, 2},
		{"add with a blank label", []string{"podcast", "add", "", "http://x/feed"}, 2},
		{"get without an id", []string{"podcast", "get"}, 2},
		{"delete without an id", []string{"podcast", "delete"}, 2},
		{"mark without a state", []string{"podcast", "mark", "any"}, 2},
		{"mark with an unknown state", []string{"podcast", "mark", "any", "sideways"}, 2},
		{"migrate without a destination", []string{"podcast", "migrate", "any"}, 2},
		{"list an unknown show", []string{"podcast", "list", "No Such Show"}, 1},
		{"get a missing episode", []string{"podcast", "get", "no-such"}, 1},
		{"mark a missing episode", []string{"podcast", "mark", "no-such", "listened"}, 1},
		{"delete a missing episode", []string{"podcast", "delete", "no-such"}, 1},
		{"migrate a missing episode", []string{"podcast", "migrate", "no-such", "Music/Podcasts"}, 1},
		{"migrate an episode never downloaded", []string{"podcast", "migrate", ids["Episode Two"], "Music/Podcasts"}, 1},
		{"migrate outside the audio directory", []string{"podcast", "migrate", ids["Episode One"], "../outside"}, 2},
		{"get an enclosure that is 404", []string{"podcast", "get", ids["Episode Two"]}, 69},
		{"get an enclosure that is not audio", []string{"podcast", "get", ids["Episode Three"]}, 69},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runAudiobox(t, home, c.args...)
			if r.code != c.want {
				t.Errorf("exit %d, want %d (stderr %q)", r.code, c.want, r.stderr)
			}
		})
	}

	// An unreachable feed: sync still finishes, prints its counts, then exits
	// 69 (a bulk command never exits 0 with failures, workspace DR-0003).
	dead := podcastServer(t)
	deadURL := dead.URL + "/feed.xml"
	dead.Close()
	home2 := podcastHome(t)
	runAudiobox(t, home2, "podcast", "add", "Dead Show", deadURL)
	r := runAudiobox(t, home2, "-fmt", "json", "podcast", "sync")
	if r.code != 69 {
		t.Errorf("sync with an unreachable feed: exit %d, want 69 (stderr %q)", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, `"feedsChecked": 1`) || !strings.Contains(r.stdout, `"class":"unavailable"`) {
		t.Errorf("sync printed no counts and error object: %q", r.stdout)
	}
}

func TestPodcastHelp(t *testing.T) {
	text, ok := helpTopics["podcast"]
	if !ok {
		t.Fatal("no help topic for podcast")
	}
	for _, w := range []string{"list", "add", "remove", "sync", "get", "mark", "delete", "migrate", "sweep"} {
		if !strings.Contains(text, w) {
			t.Errorf("help podcast does not mention %q", w)
		}
	}
	if !strings.Contains(helpGeneral, "podcast") {
		t.Error("general help does not list the podcast action")
	}
}

// podcastHome is freshHome with the seeded subscriptions removed: init seeds
// real feeds, and a test must never reach the network beyond its own server.
func podcastHome(t *testing.T) string {
	t.Helper()
	home := podcastHomeAutoDownload(t)
	// Most podcast tests are not about auto-download: keep sync to cataloging.
	yaml := filepath.Join(home, "Audio", "audio.yaml")
	f, err := os.OpenFile(yaml, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("podcastAutoDownload: -1\n"); err != nil {
		t.Fatal(err)
	}
	return home
}

// podcastHomeAutoDownload is podcastHome with audio.yaml left alone, so sync
// auto-downloads at the default cap.
func podcastHomeAutoDownload(t *testing.T) string {
	t.Helper()
	home := freshHome(t)
	subs := filepath.Join(home, "Audio", "Podcasts", "subscriptions.md")
	if err := os.WriteFile(subs, []byte("# Subscriptions\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return home
}

// With the default configuration, sync downloads what it finds and reports it.
// The fixture's newest two enclosures are bad, so the sync exits 69 while the
// good one still lands.
func TestPodcastSyncAutoDownloads(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHomeAutoDownload(t)
	runAudiobox(t, home, "podcast", "add", "Test Show", srv.URL+"/feed.xml")

	r := runAudiobox(t, home, "-fmt", "json", "podcast", "sync")
	var sync struct {
		NewEpisodes int `json:"newEpisodes"`
		Downloaded  int `json:"downloaded"`
	}
	if err := json.NewDecoder(strings.NewReader(r.stdout)).Decode(&sync); err != nil {
		t.Fatalf("sync json: %v, %q", err, r.stdout)
	}
	if sync.NewEpisodes != 3 || sync.Downloaded != 1 {
		t.Errorf("newEpisodes %d, downloaded %d; want 3 and 1 (%q)", sync.NewEpisodes, sync.Downloaded, r.stdout)
	}
	if r.code != 69 {
		t.Errorf("exit %d, want 69: two of the downloads failed", r.code)
	}
	ids := episodeIDs(t, home, "Test Show")
	if len(ids) != 3 {
		t.Fatalf("episodes: %v", ids)
	}
	if r := runAudiobox(t, home, "podcast", "migrate", ids["Episode One"], "Music/Podcasts"); r.code != 0 {
		t.Errorf("Episode One should have been auto-downloaded: migrate exit %d: %s", r.code, r.stderr)
	}
}

// list shows each episode's date, size and duration so a person can decide
// what to fetch.
func TestPodcastListEpisodeDetails(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHome(t)
	runAudiobox(t, home, "podcast", "add", "Test Show", srv.URL+"/feed.xml")
	runAudiobox(t, home, "podcast", "sync")

	r := runAudiobox(t, home, "podcast", "list", "Test Show")
	if r.code != 0 {
		t.Fatalf("list: exit %d: %s", r.code, r.stderr)
	}
	for _, want := range []string{"2026-09-01", "2026-09-03", "10 B", "Episode One"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("list output lacks %q:\n%s", want, r.stdout)
		}
	}
	// Newest first.
	if strings.Index(r.stdout, "Episode Three") > strings.Index(r.stdout, "Episode One") {
		t.Errorf("episodes are not newest first:\n%s", r.stdout)
	}

	r = runAudiobox(t, home, "-fmt", "json", "podcast", "list", "Test Show")
	var l struct {
		Episodes []struct{ Length int64 } `json:"episodes"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &l); err != nil || len(l.Episodes) != 3 || l.Episodes[0].Length != 10 {
		t.Errorf("json list: %v, %q", err, r.stdout)
	}
}

type fetched struct {
	Show       string `json:"show"`
	Requested  int    `json:"requested"`
	Downloaded int    `json:"downloaded"`
	Failed     int    `json:"failed"`
}

func runFetch(t *testing.T, home string, args ...string) (fetched, runResult) {
	t.Helper()
	r := runAudiobox(t, home, append([]string{"-fmt", "json", "podcast"}, args...)...)
	var f fetched
	json.NewDecoder(strings.NewReader(r.stdout)).Decode(&f) // the error object may follow; ignore it
	return f, r
}

func TestPodcastGetSinceAndRange(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHome(t)
	runAudiobox(t, home, "podcast", "add", "Test Show", srv.URL+"/feed.xml")
	runAudiobox(t, home, "podcast", "sync")

	// Sep 1 only: the good enclosure.
	f, r := runFetch(t, home, "get-range", "Test Show", "2026-09-01", "2026-09-01")
	if r.code != 0 || f.Requested != 1 || f.Downloaded != 1 || f.Failed != 0 {
		t.Fatalf("get-range one day: exit %d, %+v (%s)", r.code, f, r.stderr)
	}
	// Again: already on disk, nothing fetched, still a success.
	f, r = runFetch(t, home, "get-range", "Test Show", "2026-09-01", "2026-09-01")
	if r.code != 0 || f.Requested != 1 || f.Downloaded != 0 {
		t.Errorf("get-range again: exit %d, %+v", r.code, f)
	}
	// Everything since Sep 1: Sep 2 is a 404 and Sep 3 is not audio, so the
	// batch finishes, reports both, and exits 69.
	f, r = runFetch(t, home, "get-since", "Test Show", "2026-09-01")
	if r.code != 69 || f.Requested != 3 || f.Downloaded != 0 || f.Failed != 2 {
		t.Errorf("get-since with failures: exit %d, %+v (%s)", r.code, f, r.stderr)
	}
	if !strings.Contains(r.stderr, "404") {
		t.Errorf("stderr should name the failure: %q", r.stderr)
	}
	// A range with nothing in it succeeds quietly.
	f, r = runFetch(t, home, "get-since", "Test Show", "2030-01-01")
	if r.code != 0 || f.Requested != 0 {
		t.Errorf("empty range: exit %d, %+v", r.code, f)
	}
	r = runAudiobox(t, home, "podcast", "get-since", "Test Show", "2026-09-03")
	if !strings.Contains(r.stdout, "0 of 1") && r.code != 69 {
		t.Errorf("text output: exit %d, %q", r.code, r.stdout)
	}
}

func TestPodcastGetSinceAndRangeExitStatus(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHome(t)
	runAudiobox(t, home, "podcast", "add", "Test Show", srv.URL+"/feed.xml")
	runAudiobox(t, home, "podcast", "sync")

	for name, c := range map[string]struct {
		args []string
		want int
	}{
		"since without a date":      {[]string{"podcast", "get-since", "Test Show"}, 2},
		"since with a bad date":     {[]string{"podcast", "get-since", "Test Show", "yesterday"}, 2},
		"since with a surplus arg":  {[]string{"podcast", "get-since", "Test Show", "2026-09-01", "2026-09-02"}, 2},
		"range without an end":      {[]string{"podcast", "get-range", "Test Show", "2026-09-01"}, 2},
		"range with a bad date":     {[]string{"podcast", "get-range", "Test Show", "2026-09-01", "2026-13-01"}, 2},
		"range that ends first":     {[]string{"podcast", "get-range", "Test Show", "2026-09-05", "2026-09-01"}, 2},
		"since for an unknown show": {[]string{"podcast", "get-since", "No Such Show", "2026-09-01"}, 1},
		"range for an unknown show": {[]string{"podcast", "get-range", "No Such Show", "2026-09-01", "2026-09-02"}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			if r := runAudiobox(t, home, c.args...); r.code != c.want {
				t.Errorf("exit %d, want %d (stderr %q)", r.code, c.want, r.stderr)
			}
		})
	}
}

func TestPodcastRemove(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHome(t)
	runAudiobox(t, home, "podcast", "add", "Test Show", srv.URL+"/feed.xml")
	runAudiobox(t, home, "podcast", "add", "Broken", srv.URL+"/not-a-feed")

	r := runAudiobox(t, home, "podcast", "remove", "Broken")
	if r.code != 0 || !strings.Contains(r.stdout, "Broken") {
		t.Fatalf("remove: exit %d, %q (%s)", r.code, r.stdout, r.stderr)
	}
	r = runAudiobox(t, home, "podcast", "list")
	if strings.Contains(r.stdout, "Broken") || !strings.Contains(r.stdout, "Test Show") {
		t.Errorf("list after remove: %q", r.stdout)
	}

	// A show with episodes: without --yes it only says what would be deleted.
	runAudiobox(t, home, "podcast", "sync")
	r = runAudiobox(t, home, "podcast", "remove", "Test Show")
	if r.code != 0 || !strings.Contains(r.stdout, "3 episodes") || !strings.Contains(r.stdout, "--yes") {
		t.Errorf("plan: exit %d, %q", r.code, r.stdout)
	}
	if r := runAudiobox(t, home, "podcast", "list", "Test Show"); r.code != 0 || !strings.Contains(r.stdout, "Episode One") {
		t.Errorf("a plan must change nothing: exit %d, %q", r.code, r.stdout)
	}
	r = runAudiobox(t, home, "podcast", "remove", "Test Show", "--yes")
	if r.code != 0 || !strings.Contains(r.stdout, "3 episodes") {
		t.Errorf("remove --yes: exit %d, %q (%s)", r.code, r.stdout, r.stderr)
	}
	if r := runAudiobox(t, home, "podcast", "list"); strings.Contains(r.stdout, "Test Show") {
		t.Errorf("still listed: %q", r.stdout)
	}

	for name, c := range map[string]struct {
		args []string
		want int
	}{
		"no label":       {[]string{"podcast", "remove"}, 2},
		"extra argument": {[]string{"podcast", "remove", "a", "b"}, 2},
		"unknown option": {[]string{"podcast", "remove", "a", "--force"}, 2},
		"unknown label":  {[]string{"podcast", "remove", "No Such Show"}, 1},
	} {
		if r := runAudiobox(t, home, c.args...); r.code != c.want {
			t.Errorf("%s: exit %d, want %d (%s)", name, r.code, c.want, r.stderr)
		}
	}
}

// The general help line for podcast must name every subcommand the verb takes,
// so a new verb cannot be added without the man page saying so.
func TestGeneralHelpListsEveryPodcastSubcommand(t *testing.T) {
	var line string
	for _, l := range strings.Split(helpGeneral, "\n") {
		if strings.Contains(l, "podcast list") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("general help has no podcast line")
	}
	for _, sub := range strings.Split(podcastSubcommands, ", ") {
		if !strings.Contains(line, sub) {
			t.Errorf("general help line %q does not name %q", strings.TrimSpace(line), sub)
		}
	}
}

func TestPodcastSyncSaysWhenAFeedHasNoAudio(t *testing.T) {
	srv := podcastServer(t)
	home := podcastHomeAutoDownload(t)
	runAudiobox(t, home, "podcast", "add", "Topics", srv.URL+"/stories.xml")

	r := runAudiobox(t, home, "podcast", "sync")
	if r.code != 69 || !strings.Contains(r.stderr, "no audio in this feed") || strings.Contains(r.stderr, "download") {
		t.Errorf("sync: exit %d, want 69 with a no-audio report and no download failure: %q", r.code, r.stderr)
	}
	r = runAudiobox(t, home, "podcast", "list")
	if !strings.Contains(r.stdout, "Topics (0 episodes)") || !strings.Contains(r.stdout, "no audio in this feed") {
		t.Errorf("list: %q", r.stdout)
	}
}

// The name list prints is the show's ID: it is quoted when a shell would
// split or change it, so it can be pasted into another podcast verb.
func TestPodcastShowID(t *testing.T) {
	for name, want := range map[string]string{
		"Radiolab":           "Radiolab",
		"99-Invisible_v2.0":  "99-Invisible_v2.0",
		"Tiny Desk Concerts": `"Tiny Desk Concerts"`,
		"Kids' Hour":         `"Kids' Hour"`,
		`The "Daily"`:        `'The "Daily"'`,
		"$ense & Money":      "'$ense & Money'",
		`Bob's "$5"`:         `'Bob'\''s "$5"'`,
		"Café":               "Café",
	} {
		if got := showID(name); got != want {
			t.Errorf("showID(%q) = %s, want %s", name, got, want)
		}
	}
}

// unsubscribe is a second name for remove, with the same --yes rule.
func TestPodcastUnsubscribe(t *testing.T) {
	home := podcastHome(t)
	if r := runAudiobox(t, home, "podcast", "add", "Test Show", "http://127.0.0.1:9/feed.xml"); r.code != 0 {
		t.Fatalf("add: exit %d: %s", r.code, r.stderr)
	}
	r := runAudiobox(t, home, "podcast", "unsubscribe", "Test Show")
	if r.code != 0 || !strings.Contains(r.stdout, `Removed "Test Show"`) {
		t.Fatalf("unsubscribe: exit %d, %q (%s)", r.code, r.stdout, r.stderr)
	}
	if r := runAudiobox(t, home, "podcast", "list"); strings.Contains(r.stdout, "Test Show") {
		t.Errorf("still listed: %q", r.stdout)
	}
	if r := runAudiobox(t, home, "podcast", "unsubscribe", "Test Show"); r.code != 1 {
		t.Errorf("unknown show: exit %d, want 1", r.code)
	}
	r = runAudiobox(t, home, "podcast", "unsubscribe")
	if r.code != 2 || !strings.Contains(r.stderr, "podcast unsubscribe needs") {
		t.Errorf("no label: exit %d, %q", r.code, r.stderr)
	}
}
