package audiobox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

/** PodcastRemoval says what removing a podcast does.
 *
 * Fields:
 *   Label      (string) — the show's label
 *   Subscribed (bool)   — subscriptions.md has a line for it
 *   Delete     (int)    — episodes (and their files) that are deleted
 *   Kept       (int)    — episodes marked keep, which stay
 *
 * Example:
 *   p := audiobox.PodcastRemoval{Label: "Radiolab", Subscribed: true, Delete: 12}
 */
type PodcastRemoval struct {
	Label      string `json:"label" yaml:"label" xml:"label"`
	Subscribed bool   `json:"subscribed" yaml:"subscribed" xml:"subscribed"`
	Delete     int    `json:"delete" yaml:"delete" xml:"delete"`
	Kept       int    `json:"kept" yaml:"kept" xml:"kept"`
}

/** PlanPodcastRemoval reports what RemovePodcast would do; it changes nothing.
 *
 * Parameters:
 *   label (string) — a subscription's label, or the label of a show that has
 *                    episodes but no subscription
 *
 * Returns:
 *   PodcastRemoval — the counts
 *   error          — ErrNoSuchSubscription (wrapped) when there is neither a
 *                    subscription nor an episode under label
 *
 * Example:
 *   p, err := col.PlanPodcastRemoval("Radiolab")
 */
func (c *Collection) PlanPodcastRemoval(label string) (PodcastRemoval, error) {
	p, _, err := c.podcastRemoval(label)
	return p, err
}

/** RemovePodcast unsubscribes from a show and deletes its episodes and their
 * files, except those marked keep, then removes the folders left empty. It
 * does not ask: the caller confirms first, with PlanPodcastRemoval.
 *
 * Parameters:
 *   label (string) — as for PlanPodcastRemoval
 *
 * Returns:
 *   PodcastRemoval — what was done
 *   error          — as PlanPodcastRemoval, or a file or database failure
 *
 * Example:
 *   p, err := col.RemovePodcast("Radiolab")
 */
func (c *Collection) RemovePodcast(label string) (PodcastRemoval, error) {
	p, doomed, err := c.podcastRemoval(label)
	if err != nil {
		return p, err
	}
	if p.Subscribed {
		if err := c.RemoveSubscription(p.Label); err != nil {
			return p, err
		}
	}
	for _, ep := range doomed {
		// Only a file under Podcasts/ is this command's to delete.
		rel := filepath.ToSlash(filepath.Clean(ep.contentURL))
		if ep.contentURL != "" && strings.HasPrefix(rel, "Podcasts/") {
			path := filepath.Join(c.cfg.AudioDir, ep.contentURL)
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return p, fmt.Errorf("deleting file %s: %w", path, err)
			}
		}
		if _, err := c.db.Exec(`DELETE FROM podcast_episodes WHERE id = ?`, ep.id); err != nil {
			return p, fmt.Errorf("deleting podcast episode %s: %w", ep.id, err)
		}
	}
	if _, err := c.db.Exec(`
		DELETE FROM podcast_feeds
		WHERE show_label = ?
		  AND NOT EXISTS (SELECT 1 FROM podcast_episodes e
		                  WHERE e.feed_url = podcast_feeds.feed_url
		                     OR e.show_label = podcast_feeds.show_label)`, p.Label); err != nil {
		return p, fmt.Errorf("forgetting feed of %q: %w", p.Label, err)
	}
	return p, c.removeEmptyPodcastDirs()
}

type doomedEpisode struct{ id, contentURL string }

// podcastRemoval finds the episodes that belong to label: those stored under
// it, and those of its subscription's feed (a subscription renamed by hand
// leaves them under the old label). A feed another line still subscribes to is
// that line's, and is left alone.
func (c *Collection) podcastRemoval(label string) (PodcastRemoval, []doomedEpisode, error) {
	label = strings.TrimSpace(label)
	p := PodcastRemoval{Label: label}
	if !c.isOpen {
		return p, nil, fmt.Errorf("collection is not open")
	}
	subs, err := c.LoadSubscriptions()
	if err != nil {
		return p, nil, err
	}
	mine, others := map[string]bool{}, map[string]bool{}
	for _, s := range subs {
		if strings.TrimSpace(s.Label) == label {
			p.Subscribed = true
			mine[s.FeedURL] = true
		} else {
			others[s.FeedURL] = true
		}
	}
	rows, err := c.db.Query(`SELECT id, feed_url, show_label, content_url, keep FROM podcast_episodes`)
	if err != nil {
		return p, nil, fmt.Errorf("listing podcast episodes: %w", err)
	}
	defer rows.Close()
	var doomed []doomedEpisode
	for rows.Next() {
		var id, show string
		var feed, content *string
		var keep bool
		if err := rows.Scan(&id, &feed, &show, &content, &keep); err != nil {
			return p, nil, fmt.Errorf("scanning podcast episode: %w", err)
		}
		f := ""
		if feed != nil {
			f = *feed
		}
		if others[f] || (show != label && !mine[f]) {
			continue
		}
		if keep {
			p.Kept++
			continue
		}
		p.Delete++
		d := doomedEpisode{id: id}
		if content != nil {
			d.contentURL = *content
		}
		doomed = append(doomed, d)
	}
	if err := rows.Err(); err != nil {
		return p, nil, fmt.Errorf("listing podcast episodes: %w", err)
	}
	if !p.Subscribed && p.Delete+p.Kept == 0 {
		return p, nil, fmt.Errorf("no podcast named %q: %w", label, ErrNoSuchSubscription)
	}
	return p, doomed, nil
}

// removeEmptyPodcastDirs removes every folder under Podcasts/ that holds
// nothing, or nothing but the .DS_Store macOS leaves behind. Podcasts/ stays,
// and a symbolic link is not followed.
func (c *Collection) removeEmptyPodcastDirs() error {
	var prune func(dir string) error
	prune = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", dir, err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			sub := filepath.Join(dir, e.Name())
			if err := prune(sub); err != nil {
				return err
			}
			left, err := os.ReadDir(sub)
			if err != nil {
				return fmt.Errorf("reading %s: %w", sub, err)
			}
			if len(left) == 1 && left[0].Name() == ".DS_Store" {
				if err := os.Remove(filepath.Join(sub, ".DS_Store")); err != nil {
					return fmt.Errorf("removing %s: %w", sub, err)
				}
				left = nil
			}
			if len(left) == 0 {
				if err := os.Remove(sub); err != nil {
					return fmt.Errorf("removing %s: %w", sub, err)
				}
			}
		}
		return nil
	}
	return prune(filepath.Join(c.cfg.AudioDir, "Podcasts"))
}
