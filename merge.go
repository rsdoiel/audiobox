package audiobox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrNoSuchAlbum is returned when a merge names an album that is not in the
// collection.
var ErrNoSuchAlbum = errors.New("no such album")

// ErrAmbiguousAlbum is returned when a name matches more than one album; the
// album's folder path (as `duplicates` prints it) is always exact.
var ErrAmbiguousAlbum = errors.New("more than one album has that name")

/** MergeRefusedError says why two albums will not be merged: they are the
 * same album, they are not a likely duplicate pair, or they are two releases
 * of one album (audiobox/DS-0004). There is no option that overrides it.
 *
 * Parameters:
 *   Keep, Drop (string)   — the two names as given
 *   Reasons    ([]string) — why, one plain sentence each
 */
type MergeRefusedError struct {
	Keep, Drop string
	Reasons    []string
}

func (e *MergeRefusedError) Error() string {
	return fmt.Sprintf("will not merge %q into %q: %s", e.Drop, e.Keep, strings.Join(e.Reasons, "; "))
}

/** MergeMove is a file that moves from DROP into KEEP. The row keeps its id,
 * so a playlist that names it still does.
 *
 * Parameters:
 *   ID       (string) — the audio_files id
 *   From, To (string) — paths relative to the audio directory
 */
type MergeMove struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

/** MergeSkip is a DROP file that is already in KEEP: the same bytes, or the
 * same recording. Nothing moves; its playlist entries are pointed at the KEEP
 * track and its row is dropped.
 *
 * Parameters:
 *   DropID, DropFile (string) — the DROP track
 *   KeepID, KeepFile (string) — the KEEP track it matches
 *   Why              (string) — "byte-identical" or "same recording"
 */
type MergeSkip struct {
	DropID   string `json:"dropId"`
	DropFile string `json:"dropFile"`
	KeepID   string `json:"keepId"`
	KeepFile string `json:"keepFile"`
	Why      string `json:"why"`
}

/** MergeBlocked is a DROP file that cannot move because KEEP already has a
 * file by that name. Nothing is overwritten.
 */
type MergeBlocked struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	Why  string `json:"why"`
}

/** MergePlaylist is a playlist with entries that merging would point at the
 * KEEP track.
 */
type MergePlaylist struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Entries int    `json:"entries"`
}

/** MergePlan is what merging DROP into KEEP would do. Making it changes
 * nothing.
 *
 * Parameters:
 *   Keep, Drop (Album)           — the two albums
 *   Class      (string)          — always ClassDuplicate; a plan is not made for any other
 *   Moves      ([]MergeMove)     — files that move into KEEP
 *   Skips      ([]MergeSkip)     — files already in KEEP
 *   Blocked    ([]MergeBlocked)  — files that would overwrite one in KEEP and so stay put
 *   Playlists  ([]MergePlaylist) — playlists that have entries to repoint
 */
type MergePlan struct {
	Keep      Album           `json:"keep"`
	Drop      Album           `json:"drop"`
	Class     string          `json:"class"`
	Moves     []MergeMove     `json:"moves"`
	Skips     []MergeSkip     `json:"skips"`
	Blocked   []MergeBlocked  `json:"blocked"`
	Playlists []MergePlaylist `json:"playlists"`
}

// resolveAlbum finds one album by folder path (exact) or, failing that, by
// display name or name, ignoring case.
func resolveAlbum(albums []Album, name string) (Album, error) {
	for _, a := range albums {
		if a.Dir == name {
			return a, nil
		}
	}
	var hits []Album
	for _, a := range albums {
		if strings.EqualFold(a.DisplayName, name) || strings.EqualFold(a.Name, name) {
			hits = append(hits, a)
		}
	}
	switch len(hits) {
	case 0:
		return Album{}, fmt.Errorf("%w: %q", ErrNoSuchAlbum, name)
	case 1:
		return hits[0], nil
	}
	return Album{}, fmt.Errorf("%w: %q (use the folder path)", ErrAmbiguousAlbum, name)
}

/** PlanMerge works out what merging the album DROP into the album KEEP would
 * do and changes nothing. KEEP and DROP are folder paths as `duplicates`
 * prints them, or an album name when it is unambiguous. It refuses a pair
 * that is the same album, is not a likely duplicate, or is two releases.
 *
 * Returns:
 *   MergePlan — moves, skips, blocked files and the playlists affected
 *   error     — ErrNoSuchAlbum, ErrAmbiguousAlbum, *MergeRefusedError or a database error
 *
 * Example:
 *   plan, err := col.PlanMerge("Albums/Fondo", "Albums/Fond")
 */
func (c *Collection) PlanMerge(keepName, dropName string) (MergePlan, error) {
	albums, err := c.GetAlbumEntries()
	if err != nil {
		return MergePlan{}, err
	}
	keep, err := resolveAlbum(albums, keepName)
	if err != nil {
		return MergePlan{}, err
	}
	drop, err := resolveAlbum(albums, dropName)
	if err != nil {
		return MergePlan{}, err
	}
	refuse := func(why ...string) error {
		return &MergeRefusedError{Keep: keepName, Drop: dropName, Reasons: why}
	}
	if keep.Dir == drop.Dir {
		return MergePlan{}, refuse("KEEP and DROP are the same album")
	}
	keepTracks, err := c.GetTracksByAlbumDir(keep.Dir)
	if err != nil {
		return MergePlan{}, err
	}
	dropTracks, err := c.GetTracksByAlbumDir(drop.Dir)
	if err != nil {
		return MergePlan{}, err
	}
	pair, ok := scoreAlbums(newAlbumFacts(keep, keepTracks), newAlbumFacts(drop, dropTracks))
	if !ok {
		return MergePlan{}, refuse("these albums are not a likely duplicate pair (audiobox duplicates does not list them)")
	}
	if pair.Class != ClassDuplicate {
		return MergePlan{}, refuse(append([]string{"this is a release pair, probably two albums you want; merge only joins duplicates"}, pair.Reasons...)...)
	}

	plan := MergePlan{Keep: keep, Drop: drop, Class: pair.Class,
		Moves: []MergeMove{}, Skips: []MergeSkip{}, Blocked: []MergeBlocked{}, Playlists: []MergePlaylist{}}
	bySum := map[string]AudioInfo{}
	byKey := map[string]AudioInfo{}
	for _, t := range keepTracks {
		if _, seen := bySum[t.Checksum]; t.Checksum != "" && !seen {
			bySum[t.Checksum] = t
		}
		if _, seen := byKey[recordingKey(t)]; !seen {
			byKey[recordingKey(t)] = t
		}
	}
	for _, t := range dropTracks {
		if k, ok := bySum[t.Checksum]; ok && t.Checksum != "" {
			plan.Skips = append(plan.Skips, MergeSkip{DropID: t.ID, DropFile: t.ContentURL, KeepID: k.ID, KeepFile: k.ContentURL, Why: "byte-identical"})
			continue
		}
		if k, ok := byKey[recordingKey(t)]; ok {
			plan.Skips = append(plan.Skips, MergeSkip{DropID: t.ID, DropFile: t.ContentURL, KeepID: k.ID, KeepFile: k.ContentURL, Why: "same recording"})
			continue
		}
		rel, err := filepath.Rel(drop.Dir, t.ContentURL)
		if err != nil {
			return MergePlan{}, err
		}
		to := filepath.Join(keep.Dir, rel)
		if why := c.targetTaken(to); why != "" {
			plan.Blocked = append(plan.Blocked, MergeBlocked{ID: t.ID, From: t.ContentURL, To: to, Why: why})
			continue
		}
		plan.Moves = append(plan.Moves, MergeMove{ID: t.ID, From: t.ContentURL, To: to})
	}

	if len(plan.Skips) > 0 {
		counts := map[string]*MergePlaylist{}
		var order []string
		for _, s := range plan.Skips {
			rows, err := c.db.Query(`SELECT p.id, p.name FROM playlist_tracks pt JOIN playlists p ON p.id = pt.playlist_id WHERE pt.audio_id = ?`, s.DropID)
			if err != nil {
				return MergePlan{}, err
			}
			for rows.Next() {
				var id, name string
				if err := rows.Scan(&id, &name); err != nil {
					rows.Close()
					return MergePlan{}, err
				}
				if counts[id] == nil {
					counts[id] = &MergePlaylist{ID: id, Name: name}
					order = append(order, id)
				}
				counts[id].Entries++
			}
			rows.Close()
		}
		for _, id := range order {
			plan.Playlists = append(plan.Playlists, *counts[id])
		}
	}
	return plan, nil
}

// recordingKey is the normalised artist and title of a track.
func recordingKey(t AudioInfo) string {
	artist := ""
	if len(t.ByArtist) > 0 {
		artist = normalizeName(t.ByArtist[0].Name)
	}
	return artist + "|" + normalizeName(t.Name)
}

// targetTaken says why a file cannot be moved to the relative path to: a
// file is already there, or a database row has that path. Empty means free.
func (c *Collection) targetTaken(to string) string {
	if _, err := os.Lstat(filepath.Join(c.cfg.AudioDir, to)); err == nil {
		return "KEEP already has a file with this name"
	}
	var n int
	if err := c.db.QueryRow("SELECT COUNT(*) FROM audio_files WHERE content_url = ?", to).Scan(&n); err == nil && n > 0 {
		return "KEEP already has a record with this path"
	}
	return ""
}
