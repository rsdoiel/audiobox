package main

import (
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rsdoiel/audiobox"
)

// podcastSubcommands is the closed vocabulary of `audiobox podcast`.
const podcastSubcommands = "list, add, remove, unsubscribe, sync, get, get-since, get-range, mark, delete, migrate, sweep"

// The command line states its own network limits, since the server's client
// (http.DefaultClient) has none. A feed is small; an episode can be large.
const (
	podcastFeedTimeout     = 60 * time.Second
	podcastDownloadTimeout = 30 * time.Minute
)

/** podcastSynced is what `podcast sync` reports.
 *
 * Fields:
 *   FeedsChecked (int)           — subscriptions attempted.
 *   NewEpisodes  (int)           — episodes newly found across all feeds.
 *   Downloaded   (int)           — episodes the sync then downloaded automatically.
 *   FeedErrors   ([]feedFailure) — feeds that failed, sorted by feed URL.
 *
 * Example:
 *   printResult(FormatJSON, podcastSynced{FeedsChecked: 1}, "")
 */
type podcastSynced struct {
	XMLName      xml.Name      `json:"-" yaml:"-" xml:"sync"`
	FeedsChecked int           `json:"feedsChecked" yaml:"feedsChecked" xml:"feedsChecked"`
	NewEpisodes  int           `json:"newEpisodes" yaml:"newEpisodes" xml:"newEpisodes"`
	Downloaded   int           `json:"downloaded" yaml:"downloaded" xml:"downloaded"`
	FeedErrors   []feedFailure `json:"feedErrors,omitempty" yaml:"feedErrors,omitempty" xml:"feedError"`
}

/** podcastFetched is what `podcast get-since` and `podcast get-range` report.
 *
 * Fields:
 *   Show       (string)   — the show label.
 *   Requested  (int)      — episodes in the date range.
 *   Downloaded (int)      — episodes fetched by this run (the rest were already on disk).
 *   Failed     (int)      — episodes whose fetch failed.
 *   Errors     ([]string) — one message per failure.
 *
 * Example:
 *   printResult(FormatJSON, podcastFetched{Show: "Radiolab", Requested: 4, Downloaded: 4}, "")
 */
type podcastFetched struct {
	XMLName    xml.Name `json:"-" yaml:"-" xml:"fetched"`
	Show       string   `json:"show" yaml:"show" xml:"show"`
	Requested  int      `json:"requested" yaml:"requested" xml:"requested"`
	Downloaded int      `json:"downloaded" yaml:"downloaded" xml:"downloaded"`
	Failed     int      `json:"failed" yaml:"failed" xml:"failed"`
	Errors     []string `json:"errors,omitempty" yaml:"errors,omitempty" xml:"error"`
}

/** feedFailure is one feed that could not be synced.
 *
 * Fields:
 *   Feed  (string) — the feed URL.
 *   Error (string) — what went wrong.
 *
 * Example:
 *   feedFailure{Feed: "https://example.com/feed", Error: "connection refused"}
 */
type feedFailure struct {
	Feed  string `json:"feed" yaml:"feed" xml:"feed"`
	Error string `json:"error" yaml:"error" xml:"error"`
}

/** podcastMigrated is what `podcast migrate` reports.
 *
 * Fields:
 *   AudioID (string) — the library track the episode became.
 *
 * Example:
 *   printResult(FormatJSON, podcastMigrated{AudioID: id}, "")
 */
type podcastMigrated struct {
	XMLName xml.Name `json:"-" yaml:"-" xml:"migrated"`
	AudioID string   `json:"audioId" yaml:"audioId" xml:"audioId"`
}

// exactArgs returns a usage error unless args has between min and max
// entries; usage says what the subcommand takes. A surplus argument is a
// usage error (workspace DR-0003).
func exactArgs(verb string, args []string, min, max int, usage string) error {
	if len(args) < min {
		return usagef("%s requires %s", verb, usage)
	}
	if len(args) > max {
		return usagef("%s takes %s; got %d arguments", verb, usage, len(args))
	}
	return nil
}

// checkPodcastArgs refuses a wrong podcast command line before the
// collection is opened (usage, exit 2).
func checkPodcastArgs(args []string) error {
	if len(args) < 1 {
		return usagef("podcast requires a subcommand: %s", podcastSubcommands)
	}
	sub, rest := strings.ToLower(args[0]), args[1:]
	switch sub {
	case "list":
		return exactArgs("podcast list", rest, 0, 1, "an optional SHOW")
	case "add":
		if err := exactArgs("podcast add", rest, 2, 2, "a LABEL and a FEED_URL"); err != nil {
			return err
		}
		if strings.TrimSpace(rest[0]) == "" || strings.TrimSpace(rest[1]) == "" {
			return usagef("podcast add needs a LABEL and a FEED_URL that are not blank")
		}
	case "remove", "unsubscribe":
		_, _, err := parseRemoveArgs(sub, rest)
		return err
	case "sync", "sweep":
		return exactArgs("podcast "+sub, rest, 0, 0, "no arguments")
	case "get", "delete":
		return exactArgs("podcast "+sub, rest, 1, 1, "an episode ID")
	case "get-since":
		if err := exactArgs("podcast get-since", rest, 2, 2, "a SHOW and a DATE"); err != nil {
			return err
		}
		_, err := audiobox.ParsePodcastDate(rest[1], false)
		return dateUsage(err)
	case "get-range":
		if err := exactArgs("podcast get-range", rest, 3, 3, "a SHOW, a FROM date and a TO date"); err != nil {
			return err
		}
		from, err := audiobox.ParsePodcastDate(rest[1], false)
		if err != nil {
			return dateUsage(err)
		}
		to, err := audiobox.ParsePodcastDate(rest[2], true)
		if err != nil {
			return dateUsage(err)
		}
		if to.Before(from) {
			return usagef("podcast get-range: TO (%s) is before FROM (%s)", rest[2], rest[1])
		}
	case "mark":
		if err := exactArgs("podcast mark", rest, 2, 2, "an episode ID and listened, unlistened, keep or unkeep"); err != nil {
			return err
		}
		switch strings.ToLower(rest[1]) {
		case "listened", "unlistened", "keep", "unkeep":
		default:
			return usagef("unknown mark %q: use listened, unlistened, keep or unkeep", rest[1])
		}
	case "migrate":
		return exactArgs("podcast migrate", rest, 2, 2, "an episode ID and a DESTINATION folder")
	default:
		return usagef("unknown podcast subcommand %q: use %s", args[0], podcastSubcommands)
	}
	return nil
}

// dateUsage turns a date that did not parse into a usage error (exit 2).
func dateUsage(err error) error {
	if err == nil {
		return nil
	}
	return usagef("podcast: %v", err)
}

// handlePodcast runs one podcast subcommand; checkPodcastArgs has already
// accepted the command line.
func handlePodcast(col *audiobox.Collection, args []string, format OutputFormat) error {
	sub, rest := strings.ToLower(args[0]), args[1:]
	switch sub {
	case "list":
		if len(rest) == 0 {
			return podcastListShows(col, format)
		}
		return podcastListEpisodes(col, rest[0], format)
	case "add":
		if err := col.AppendSubscription(rest[0], rest[1]); err != nil {
			return fmt.Errorf("adding subscription: %w", err)
		}
		fmt.Printf("Subscribed to %q; run \"podcast sync\" to fetch its episodes.\n", rest[0])
		return nil
	case "remove", "unsubscribe":
		label, yes, _ := parseRemoveArgs(sub, rest) // checkPodcastArgs has accepted it
		return podcastRemove(col, label, yes, format)
	case "sync":
		return podcastSync(col, format)
	case "get":
		client := &http.Client{Timeout: podcastDownloadTimeout}
		ep, err := col.DownloadPodcastEpisodeWithClient(client, rest[0])
		if err != nil {
			return episodeErr("downloading episode", rest[0], err)
		}
		printResult(format, ep, fmt.Sprintf("Downloaded %s  %s", ep.ID, ep.Title))
		return nil
	case "get-since":
		from, _ := audiobox.ParsePodcastDate(rest[1], false) // checkPodcastArgs has accepted it
		return podcastFetch(col, rest[0], from, time.Time{}, format)
	case "get-range":
		from, _ := audiobox.ParsePodcastDate(rest[1], false)
		to, _ := audiobox.ParsePodcastDate(rest[2], true)
		return podcastFetch(col, rest[0], from, to, format)
	case "mark":
		return podcastMark(col, rest[0], strings.ToLower(rest[1]), format)
	case "delete":
		if err := col.DeletePodcastEpisode(rest[0]); err != nil {
			return episodeErr("deleting episode", rest[0], err)
		}
		fmt.Printf("Deleted podcast episode %s\n", rest[0])
		return nil
	case "migrate":
		audioID, err := col.MigratePodcastEpisodeToLibrary(rest[0], rest[1])
		if err != nil {
			return episodeErr("migrating episode", rest[0], err)
		}
		printResult(format, podcastMigrated{AudioID: audioID},
			fmt.Sprintf("Migrated episode %s to library track %s", rest[0], audioID))
		return nil
	default: // sweep
		n, err := col.SweepPodcastEpisodes()
		if err != nil {
			return fmt.Errorf("podcast sweep: %w", err)
		}
		fmt.Printf("Podcast sweep complete: %d episode(s) removed.\n", n)
		return nil
	}
}

// episodeErr turns the library's missing-episode error into a negative answer
// (exit 1) and leaves every other error to be classified as it is.
func episodeErr(what, id string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return negativef("no podcast episode with id %s", id)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// parseRemoveArgs splits the arguments of podcast remove (verb is that, or
// unsubscribe, for the messages) into the LABEL and
// the one option, --yes (or -yes), which may come first or last.
func parseRemoveArgs(verb string, args []string) (label string, yes bool, err error) {
	var names []string
	for _, a := range args {
		switch {
		case a == "--yes" || a == "-yes":
			if yes {
				return "", false, usagef("podcast %s: --yes given twice", verb)
			}
			yes = true
		case strings.HasPrefix(a, "-") && len(a) > 1:
			return "", false, usagef("podcast %s has one option, --yes (got %q)", verb, a)
		default:
			names = append(names, a)
		}
	}
	if len(names) != 1 || strings.TrimSpace(names[0]) == "" {
		return "", false, usagef("podcast %s needs one LABEL that is not blank", verb)
	}
	return names[0], yes, nil
}

// podcastRemove removes a show. When that would delete episodes and --yes was
// not given, it only says what would happen; an unknown label is a negative
// answer (exit 1).
func podcastRemove(col *audiobox.Collection, label string, yes bool, format OutputFormat) error {
	p, err := col.PlanPodcastRemoval(label)
	if err == nil && (yes || p.Delete == 0) {
		p, err = col.RemovePodcast(label)
		yes = true
	}
	if errors.Is(err, audiobox.ErrNoSuchSubscription) {
		return negativef("no podcast named %q", label)
	}
	if err != nil {
		return fmt.Errorf("removing podcast: %w", err)
	}
	var text string
	if yes {
		text = fmt.Sprintf("Removed %q: %d episodes deleted.", p.Label, p.Delete)
	} else {
		text = fmt.Sprintf("Removing %q would delete %d episodes and their files.", p.Label, p.Delete)
	}
	if p.Kept > 0 {
		text += fmt.Sprintf("\nEpisodes marked keep are left, and the show stays listed with them: %d.", p.Kept)
	}
	if !yes {
		text += "\nNothing changed. Run it again with --yes to do it."
	}
	printResult(format, p, text)
	return nil
}

// showID writes a show's name, which is its ID, so that it can be pasted
// into a command: bare when it is safe, else in double quotes (which cmd and
// PowerShell also take), else in single quotes for a POSIX shell.
func showID(label string) string {
	switch {
	case bareShowName.MatchString(label):
		return label
	case !strings.ContainsAny(label, "\"$`\\!"):
		return `"` + label + `"`
	default:
		return "'" + strings.ReplaceAll(label, "'", `'\''`) + "'"
	}
}

var bareShowName = regexp.MustCompile(`^[\p{L}\p{N}._][\p{L}\p{N}._-]*$`)

func podcastListShows(col *audiobox.Collection, format OutputFormat) error {
	shows, err := col.ListPodcastShows()
	if err != nil {
		return fmt.Errorf("listing podcast shows: %w", err)
	}
	printList(format, "shows", "show", shows, func() {
		for _, s := range shows {
			fmt.Printf("%s (%d episodes)  %s\n", showID(s.Label), s.EpisodeCount, s.FeedURL)
			if s.LastError != "" {
				fmt.Printf("  last sync failed: %s\n", s.LastError)
			}
		}
	})
	return nil
}

func podcastListEpisodes(col *audiobox.Collection, show string, format OutputFormat) error {
	shows, err := col.ListPodcastShows()
	if err != nil {
		return fmt.Errorf("listing podcast shows: %w", err)
	}
	known := false
	for _, s := range shows {
		if s.Label == show {
			known = true
		}
	}
	if !known {
		return negativef("no podcast show %q", show)
	}
	episodes, err := col.ListPodcastEpisodesByShow(show)
	if err != nil {
		return fmt.Errorf("listing episodes: %w", err)
	}
	printList(format, "episodes", "episode", episodes, func() {
		for _, e := range episodes {
			flags := ""
			if e.ListenedAt != "" {
				flags += " listened"
			}
			if e.Keep {
				flags += " keep"
			}
			fmt.Printf("%s  %s%s  %s  %s  %s  %s\n", e.ID, e.Status, flags,
				audiobox.FormatPodcastDate(e.Published, time.Local), formatSize(e.Length), episodeDuration(e), e.Title)
		}
	})
	return nil
}

// podcastFetch downloads a show's episodes published from from to to (zero to
// for no end) and reports the counts. Like sync it finishes the whole batch
// and then exits with the class of the failures.
func podcastFetch(col *audiobox.Collection, show string, from, to time.Time, format OutputFormat) error {
	client := &http.Client{Timeout: podcastDownloadTimeout}
	res, err := col.DownloadPodcastEpisodesBetweenWithClient(client, show, from, to, nil)
	if errors.Is(err, sql.ErrNoRows) {
		return negativef("no podcast show %q", show)
	}
	if err != nil {
		return fmt.Errorf("podcast download: %w", err)
	}
	printResult(format, podcastFetched{Show: show, Requested: res.Requested, Downloaded: res.Downloaded, Failed: res.Failed, Errors: res.Errors},
		fmt.Sprintf("Downloaded %d of %d episode(s) of %s; %d failed.", res.Downloaded, res.Requested, show, res.Failed))
	if res.Failed == 0 {
		return nil
	}
	for _, msg := range res.Errors {
		fmt.Fprintf(os.Stderr, "%s: %s\n", toolName, msg)
	}
	return classErrorf(classUnavailable, "%d of %d episode(s) failed", res.Failed, res.Requested)
}

// formatSize writes a byte count for a listing: "11.2 MB", "10 B", or "?"
// when the feed declared none.
func formatSize(n int64) string {
	switch {
	case n <= 0:
		return "?"
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.1f kB", float64(n)/1e3)
	case n < 1000*1000*1000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	default:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	}
}

var isoDuration = regexp.MustCompile(`^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?$`)

// episodeDuration writes an episode's length as H:MM:SS or M:SS, from the
// feed's duration when it has one; otherwise a guess from the size, marked
// with "~"; otherwise "?".
func episodeDuration(e audiobox.PodcastEpisode) string {
	var total time.Duration
	estimated := false
	if m := isoDuration.FindStringSubmatch(e.Duration); m != nil {
		part := func(s string) time.Duration {
			n, _ := strconv.Atoi(s)
			return time.Duration(n)
		}
		total = part(m[1])*time.Hour + part(m[2])*time.Minute + part(m[3])*time.Second
	}
	if total == 0 {
		total = audiobox.EstimatedPodcastDuration(e.Length)
		estimated = total > 0
	}
	if total == 0 {
		return "?"
	}
	secs := int(total / time.Second)
	h, m, sec := secs/3600, secs%3600/60, secs%60
	text := fmt.Sprintf("%d:%02d", m, sec)
	if h > 0 {
		text = fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	if estimated {
		return "~" + text
	}
	return text
}

// printList prints a keyed list: text through the callback, and the items
// under key (json, yaml) or as repeated item elements (xml).
func printList[T any](format OutputFormat, key, item string, items []T, text func()) {
	switch format {
	case FormatText:
		text()
	case FormatJSON:
		data, _ := json.MarshalIndent(map[string]interface{}{key: items}, "", "  ")
		fmt.Println(string(data))
	case FormatYAML:
		data, _ := yaml.Marshal(map[string]interface{}{key: items})
		fmt.Print(string(data))
	case FormatXML:
		type List struct {
			XMLName xml.Name `xml:"list"`
			Items   []T      `xml:"item"`
		}
		data, _ := xml.MarshalIndent(List{Items: items}, "", "  ")
		fmt.Println(xml.Header + string(data))
	}
}

// podcastSync checks every feed. It always finishes the whole list and prints
// the counts, then exits with the class of the failures: a bulk command never
// exits 0 with failures (workspace DR-0003 item 4).
func podcastSync(col *audiobox.Collection, format OutputFormat) error {
	client := &http.Client{Timeout: podcastFeedTimeout}
	res, err := col.SyncPodcastsWithClient(client)
	if err != nil {
		return fmt.Errorf("podcast sync: %w", err)
	}
	failed := make([]feedFailure, 0, len(res.Errors))
	for feed, msg := range res.Errors {
		failed = append(failed, feedFailure{Feed: feed, Error: msg})
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i].Feed < failed[j].Feed })
	printResult(format, podcastSynced{FeedsChecked: res.FeedsChecked, NewEpisodes: res.NewEpisodes, Downloaded: res.Downloaded, FeedErrors: failed},
		fmt.Sprintf("Checked %d feed(s): %d new episode(s), %d downloaded.", res.FeedsChecked, res.NewEpisodes, res.Downloaded))
	if len(failed) == 0 {
		return nil
	}
	for _, f := range failed {
		fmt.Fprintf(os.Stderr, "%s: feed %s: %s\n", toolName, f.Feed, f.Error)
	}
	return classErrorf(classUnavailable, "%d of %d feed(s) failed", len(failed), res.FeedsChecked)
}

func podcastMark(col *audiobox.Collection, id, mark string, format OutputFormat) error {
	var ep audiobox.PodcastEpisode
	var err error
	switch mark {
	case "listened":
		ep, err = col.MarkPodcastEpisodeListened(id)
	case "unlistened":
		ep, err = col.MarkPodcastEpisodeUnlistened(id)
	case "keep":
		ep, err = col.SetPodcastEpisodeKeep(id, true)
	default: // unkeep
		ep, err = col.SetPodcastEpisodeKeep(id, false)
	}
	if err != nil {
		return episodeErr("marking episode", id, err)
	}
	printResult(format, ep, fmt.Sprintf("Marked %s %s", id, mark))
	return nil
}
