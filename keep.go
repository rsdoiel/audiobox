package audiobox

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
)

// ErrNoSuchFile is returned when a keep or a file comparison names a file
// that has no record.
var ErrNoSuchFile = errors.New("no such file")

/** KeepRefusedError says why one file will not be kept over another: they
 * are the same file, an album folder was given, the files are in different
 * albums, or they are not one recording (audiobox/DS-0005).
 */
type KeepRefusedError struct {
	Reasons []string
}

func (e *KeepRefusedError) Error() string {
	return "will not keep: " + strings.Join(e.Reasons, "; ")
}

/** KeepFileRef names one file in a keep plan.
 *
 * Parameters:
 *   ID   (string) — the audio_files id
 *   File (string) — the path relative to the audio directory
 */
type KeepFileRef struct {
	ID   string `json:"id"`
	File string `json:"file"`
}

/** KeepPlan is what keeping one file of a repeat and dropping the other would
 * do. Making it changes nothing.
 *
 * Parameters:
 *   Keep, Drop (KeepFileRef)     — the two files
 *   Why        (string)          — "byte-identical" or "same recording"
 *   HeldAt     (string)          — where the DROP file would go
 *   Holding    (string)          — the holding folder
 *   Playlists  ([]MergePlaylist) — playlists with entries to point at the KEEP track
 */
type KeepPlan struct {
	Keep      KeepFileRef     `json:"keep"`
	Drop      KeepFileRef     `json:"drop"`
	Why       string          `json:"why"`
	HeldAt    string          `json:"heldAt"`
	Holding   string          `json:"holding"`
	Playlists []MergePlaylist `json:"playlists"`
}

// trackByPath finds the record of one file by its path relative to the audio
// directory (or absolute inside it).
func (c *Collection) trackByPath(path string) (AudioInfo, error) {
	rel := filepath.ToSlash(filepath.Clean(path))
	if filepath.IsAbs(path) {
		if r, err := filepath.Rel(c.cfg.AudioDir, path); err == nil && !strings.HasPrefix(r, "..") {
			rel = filepath.ToSlash(r)
		}
	}
	rows, err := c.db.Query(`
		SELECT id, schema_type, name, description, content_url, encoding_format,
		       duration, date_published, in_language, genre, identifiers, by_artist,
		       in_album, disc_number, track_number, isrc_code, recording_of, checksum, checksum_algorithm,
		       created, updated
		FROM audio_files WHERE content_url = ?`, rel)
	if err != nil {
		return AudioInfo{}, err
	}
	defer rows.Close()
	if rows.Next() {
		return scanAudioInfo(rows)
	}
	if err := rows.Err(); err != nil {
		return AudioInfo{}, err
	}
	// an album folder is not a file: say so, and point at merge
	if albums, err := c.GetAlbumEntries(); err == nil {
		for _, a := range albums {
			if a.Dir == rel {
				return AudioInfo{}, &KeepRefusedError{Reasons: []string{fmt.Sprintf("%q is an album folder, not a file; use merge for two albums", path)}}
			}
		}
	}
	return AudioInfo{}, fmt.Errorf("%w: %q", ErrNoSuchFile, path)
}

// sameRecording says whether two tracks are one recording and why: the same
// bytes, or the same artist, title, disc and track number (the finder's rule
// for a repeat inside an album).
func sameRecording(a, b AudioInfo) (string, bool) {
	if a.Checksum != "" && a.Checksum == b.Checksum {
		return "byte-identical", true
	}
	if recordingKey(a) == recordingKey(b) && a.DiscNumber == b.DiscNumber && a.TrackNumber == b.TrackNumber {
		return "same recording", true
	}
	return "", false
}

// pairOfFiles reads two files for a keep or a file comparison and checks
// they are two different files of one recording in one album folder.
func (c *Collection) pairOfFiles(aPath, bPath string) (a, b AudioInfo, why string, err error) {
	if a, err = c.trackByPath(aPath); err != nil {
		return
	}
	if b, err = c.trackByPath(bPath); err != nil {
		return
	}
	for _, f := range []AudioInfo{a, b} {
		var is bool
		if is, err = c.episodeFile(f.ContentURL); err != nil {
			return
		} else if is {
			err = &KeepRefusedError{Reasons: []string{f.ContentURL + " is a podcast episode; the podcast commands manage those files (podcast delete, podcast sweep)"}}
			return
		}
	}
	switch {
	case a.ID == b.ID:
		err = &KeepRefusedError{Reasons: []string{"these are the same file"}}
	case filepath.Dir(a.ContentURL) != filepath.Dir(b.ContentURL):
		err = &KeepRefusedError{Reasons: []string{"the files are not in the same album folder; keep is for a repeat inside one album"}}
	default:
		var ok bool
		if why, ok = sameRecording(a, b); !ok {
			err = &KeepRefusedError{Reasons: []string{"these files are not the same recording (different title, artist or track number, and different bytes)"}}
		}
	}
	return
}

/** PlanKeep works out what keeping the file KEEP and dropping the file DROP
 * would do and changes nothing. Both are paths as `duplicates` prints them.
 * It refuses an album folder, the same file twice, two albums, and two files
 * that are not one recording.
 *
 * Returns:
 *   KeepPlan — the files, why they are one recording, where DROP would go and the playlists affected
 *   error    — ErrNoSuchFile, *KeepRefusedError or a database error
 *
 * Example:
 *   plan, err := col.PlanKeep("Albums/Fond/01 Fafa.mp3", "Albums/Fond/01 Fafa(1).mp3")
 */
func (c *Collection) PlanKeep(keepFile, dropFile string) (KeepPlan, error) {
	keep, drop, why, err := c.pairOfFiles(keepFile, dropFile)
	if err != nil {
		return KeepPlan{}, err
	}
	plan := KeepPlan{
		Keep:    KeepFileRef{ID: keep.ID, File: keep.ContentURL},
		Drop:    KeepFileRef{ID: drop.ID, File: drop.ContentURL},
		Why:     why,
		HeldAt:  filepath.Join(c.MergeHoldingDir(), drop.ContentURL),
		Holding: c.MergeHoldingDir(),
	}
	plan.Playlists, err = c.playlistsFor([]MergeSkip{{DropID: drop.ID}})
	return plan, err
}

/** ExecuteKeep carries out a plan from PlanKeep through the same code a
 * merge uses for a file KEEP already has: the DROP file moves to the holding
 * folder at the same relative path, its playlist entries are pointed at the
 * KEEP track and its record is removed. Nothing is deleted or overwritten; a
 * file that cannot be moved is put back and reported in Errors.
 *
 * Returns:
 *   MergeResult — Held is 1 when it was done
 *   error       — non-nil only when the collection is not open
 */
func (c *Collection) ExecuteKeep(plan KeepPlan) (MergeResult, error) {
	skip := MergeSkip{DropID: plan.Drop.ID, DropFile: plan.Drop.File, KeepID: plan.Keep.ID, KeepFile: plan.Keep.File,
		Why: plan.Why, HeldAt: plan.HeldAt}
	return c.ExecuteMerge(MergePlan{Skips: []MergeSkip{skip}, Moves: []MergeMove{}, Blocked: []MergeBlocked{}, Holding: plan.Holding})
}

// keepStatus is the HTTP status for an error from PlanKeep.
func keepStatus(err error) int {
	var refused *KeepRefusedError
	switch {
	case errors.Is(err, ErrNoSuchFile):
		return http.StatusNotFound
	case errors.As(err, &refused):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (c *Collection) handleKeepPlan(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		keep, drop, ok := readMergeBody(w, r)
		if !ok {
			return
		}
		plan, err := c.PlanKeep(keep, drop)
		if err != nil {
			code := keepStatus(err)
			if code == http.StatusInternalServerError {
				logger.Printf("keep plan: %v", err)
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, plan)
	}
}

// handleKeep keeps one file and holds the other, as `audiobox keep --yes`
// does. It makes the plan itself, never taking one from the client.
func (c *Collection) handleKeep(logger *log.Logger) http.HandlerFunc {
	var mu sync.Mutex
	return func(w http.ResponseWriter, r *http.Request) {
		keep, drop, ok := readMergeBody(w, r)
		if !ok {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		plan, err := c.PlanKeep(keep, drop)
		if err != nil {
			code := keepStatus(err)
			if code == http.StatusInternalServerError {
				logger.Printf("keep: %v", err)
			}
			writeJSONError(w, code, err.Error())
			return
		}
		res, err := c.ExecuteKeep(plan)
		if err != nil {
			logger.Printf("keep: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		logger.Printf("keep %s over %s: held %d, repointed %d, errors %d", plan.Keep.File, plan.Drop.File, res.Held, res.Repointed, len(res.Errors))
		writeJSON(w, res)
	}
}
