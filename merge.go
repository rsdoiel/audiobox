package audiobox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	HeldAt   string `json:"heldAt"`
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
 *   Holding    (string)          — the folder the skipped files are moved to
 */
type MergePlan struct {
	Keep        Album           `json:"keep"`
	Drop        Album           `json:"drop"`
	Class       string          `json:"class"`
	Moves       []MergeMove     `json:"moves"`
	Skips       []MergeSkip     `json:"skips"`
	Blocked     []MergeBlocked  `json:"blocked"`
	Playlists   []MergePlaylist `json:"playlists"`
	Holding     string          `json:"holding"`
	NamesDiffer bool            `json:"namesDiffer"`
	OnlyInKeep  []string        `json:"onlyInKeep"`
	OnlyInDrop  []string        `json:"onlyInDrop"`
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
	for _, t := range append(append([]AudioInfo{}, keepTracks...), dropTracks...) {
		is, err := c.episodeFile(t.ContentURL)
		if err != nil {
			return MergePlan{}, err
		}
		if is {
			return MergePlan{}, refuse(t.ContentURL + " is a podcast episode; the podcast commands manage those files (podcast delete, podcast sweep)")
		}
	}
	pair, ok := scoreAlbums(newAlbumFacts(keep, keepTracks), newAlbumFacts(drop, dropTracks))
	if !ok {
		return MergePlan{}, refuse("these albums are not a likely duplicate pair (audiobox duplicates does not list them)")
	}
	if pair.Class != ClassDuplicate {
		return MergePlan{}, refuse(append([]string{"this is a release pair, probably two albums you want; merge only joins duplicates"}, pair.Reasons...)...)
	}

	plan := MergePlan{Keep: keep, Drop: drop, Class: pair.Class,
		Moves: []MergeMove{}, Skips: []MergeSkip{}, Blocked: []MergeBlocked{}, Playlists: []MergePlaylist{},
		Holding: c.MergeHoldingDir()}
	bySum := map[string]AudioInfo{}
	byKey := map[string]AudioInfo{}
	for _, t := range keepTracks {
		if old, seen := bySum[t.Checksum]; t.Checksum != "" && (!seen || isCopyName(old.ContentURL) && !isCopyName(t.ContentURL)) {
			bySum[t.Checksum] = t
		}
		if old, seen := byKey[recordingKey(t)]; !seen || isCopyName(old.ContentURL) && !isCopyName(t.ContentURL) {
			byKey[recordingKey(t)] = t
		}
	}
	plan.NamesDiffer = keep.DisplayName != drop.DisplayName
	plan.OnlyInKeep = []string{}
	plan.OnlyInDrop = []string{}
	dropKeys := map[string]bool{}
	for _, t := range dropTracks {
		dropKeys[recordingKey(t)] = true
	}
	for _, t := range keepTracks {
		if !dropKeys[recordingKey(t)] {
			plan.OnlyInKeep = appendOnce(plan.OnlyInKeep, t.Name)
		}
	}
	for _, t := range dropTracks {
		if k, ok := bySum[t.Checksum]; ok && t.Checksum != "" {
			plan.Skips = append(plan.Skips, MergeSkip{DropID: t.ID, DropFile: t.ContentURL, KeepID: k.ID, KeepFile: k.ContentURL, Why: "byte-identical", HeldAt: filepath.Join(c.MergeHoldingDir(), t.ContentURL)})
			continue
		}
		if k, ok := byKey[recordingKey(t)]; ok {
			plan.Skips = append(plan.Skips, MergeSkip{DropID: t.ID, DropFile: t.ContentURL, KeepID: k.ID, KeepFile: k.ContentURL, Why: "same recording", HeldAt: filepath.Join(c.MergeHoldingDir(), t.ContentURL)})
			continue
		}
		rel, err := filepath.Rel(drop.Dir, t.ContentURL)
		if err != nil {
			return MergePlan{}, err
		}
		to := filepath.Join(keep.Dir, rel)
		plan.OnlyInDrop = appendOnce(plan.OnlyInDrop, t.Name)
		if why := c.targetTaken(to); why != "" {
			plan.Blocked = append(plan.Blocked, MergeBlocked{ID: t.ID, From: t.ContentURL, To: to, Why: why})
			continue
		}
		plan.Moves = append(plan.Moves, MergeMove{ID: t.ID, From: t.ContentURL, To: to})
	}

	plan.Playlists, err = c.playlistsFor(plan.Skips)
	if err != nil {
		return MergePlan{}, err
	}
	return plan, nil
}

// isCopyName reports whether a file's name, without its extension, ends in a
// copy suffix such as "(1)", the mark of a stray duplicate.
func isCopyName(path string) bool {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return copySuffix.MatchString(base)
}

var copySuffix = regexp.MustCompile(`\s*\(\d+\)$`)

// appendOnce appends s to list unless it is already there.
func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// playlistsFor lists the playlists that have entries naming a track a plan
// would drop, with how many entries each has. Empty (not nil) when none.
func (c *Collection) playlistsFor(skips []MergeSkip) ([]MergePlaylist, error) {
	out := []MergePlaylist{}
	counts := map[string]*MergePlaylist{}
	var order []string
	for _, s := range skips {
		rows, err := c.db.Query(`SELECT p.id, p.name FROM playlist_tracks pt JOIN playlists p ON p.id = pt.playlist_id WHERE pt.audio_id = ?`, s.DropID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, err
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
		out = append(out, *counts[id])
	}
	return out, nil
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

/** MergeHoldingDir is where a merge puts the DROP files that KEEP already
 * has: a folder beside the audio directory with "-merged" added to its name,
 * outside the scan, so the files are neither lost nor listed again. The
 * author deletes it when satisfied.
 *
 * Example:
 *   col.MergeHoldingDir() // "/home/alice/Audio-merged"
 */
func (c *Collection) MergeHoldingDir() string {
	abs, err := filepath.Abs(c.cfg.AudioDir)
	if err != nil {
		abs = filepath.Clean(c.cfg.AudioDir)
	}
	return abs + "-merged"
}

/** MergeResult says what ExecuteMerge did.
 *
 * Parameters:
 *   Moved     (int)      — files moved into KEEP
 *   Held      (int)      — files moved to the holding folder
 *   Repointed (int)      — playlist entries pointed at the KEEP track
 *   Blocked   (int)      — files left in DROP because KEEP has one by that name
 *   Errors    ([]string) — what could not be done; each file's move was undone
 *   Holding   (string)   — the holding folder
 */
type MergeResult struct {
	Moved     int      `json:"moved"`
	Held      int      `json:"held"`
	Repointed int      `json:"repointed"`
	Blocked   int      `json:"blocked"`
	Errors    []string `json:"errors"`
	Holding   string   `json:"holding"`
}

/** ExecuteMerge carries out a plan from PlanMerge. A file that moves keeps its
 * record: the row's path is updated in place, so playlists keep working. A
 * file KEEP already has moves to the holding folder, its playlist entries are
 * pointed at the KEEP track and its record is removed. No file is deleted and
 * none is overwritten. A file that cannot be done is put back and reported in
 * Errors; the rest carry on.
 *
 * Returns:
 *   MergeResult — what was done and what was not
 *   error       — non-nil only when the collection is not open
 *
 * Example:
 *   plan, _ := col.PlanMerge("Albums/Fondo", "Albums/Fond")
 *   res, err := col.ExecuteMerge(plan)
 */
func (c *Collection) ExecuteMerge(plan MergePlan) (MergeResult, error) {
	res := MergeResult{Errors: []string{}, Blocked: len(plan.Blocked), Holding: c.MergeHoldingDir()}
	if !c.isOpen {
		return res, fmt.Errorf("collection is not open")
	}
	fail := func(format string, a ...any) { res.Errors = append(res.Errors, fmt.Sprintf(format, a...)) }

	for _, m := range plan.Moves {
		src, dst := filepath.Join(c.cfg.AudioDir, m.From), filepath.Join(c.cfg.AudioDir, m.To)
		if err := moveNoOverwrite(src, dst); err != nil {
			fail("%s: %v", m.From, err)
			continue
		}
		r, err := c.db.Exec("UPDATE audio_files SET content_url = ?, updated = CURRENT_TIMESTAMP WHERE id = ? AND content_url = ?", m.To, m.ID, m.From)
		if err == nil {
			if n, _ := r.RowsAffected(); n != 1 {
				err = fmt.Errorf("no record %s at that path", m.ID)
			}
		}
		if err != nil {
			os.Rename(dst, src)
			fail("%s: the record was not updated, the file was put back: %v", m.From, err)
			continue
		}
		res.Moved++
	}

	for _, s := range plan.Skips {
		src, dst := filepath.Join(c.cfg.AudioDir, s.DropFile), filepath.Join(c.MergeHoldingDir(), s.DropFile)
		var n int
		if err := c.db.QueryRow("SELECT COUNT(*) FROM audio_files WHERE id = ?", s.KeepID).Scan(&n); err != nil || n != 1 {
			fail("%s: the KEEP record %s is gone", s.DropFile, s.KeepID)
			continue
		}
		if err := moveNoOverwrite(src, dst); err != nil {
			fail("%s: %v", s.DropFile, err)
			continue
		}
		repointed, err := c.repointAndDrop(s)
		if err != nil {
			os.Rename(dst, src)
			fail("%s: the records were not changed, the file was put back: %v", s.DropFile, err)
			continue
		}
		res.Held++
		res.Repointed += repointed
	}
	return res, nil
}

// repointAndDrop points every playlist entry of the skipped DROP track at the
// KEEP track and removes the DROP record, in one transaction.
func (c *Collection) repointAndDrop(s MergeSkip) (int, error) {
	tx, err := c.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	r, err := tx.Exec("UPDATE playlist_tracks SET audio_id = ? WHERE audio_id = ?", s.KeepID, s.DropID)
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	r, err = tx.Exec("DELETE FROM audio_files WHERE id = ?", s.DropID)
	if err != nil {
		return 0, err
	}
	if gone, _ := r.RowsAffected(); gone != 1 {
		return 0, fmt.Errorf("no record %s", s.DropID)
	}
	if _, err := tx.Exec("DELETE FROM search_index WHERE audio_id = ?", s.DropID); err != nil {
		return 0, err
	}
	return int(n), tx.Commit()
}

// moveNoOverwrite renames src to dst, creating dst's folder. It refuses to replace a
// file: nothing is ever overwritten.
func moveNoOverwrite(src, dst string) error {
	if _, err := os.Lstat(src); err != nil {
		return fmt.Errorf("the file is not there: %w", err)
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%s already exists, not overwriting", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dst)
}
