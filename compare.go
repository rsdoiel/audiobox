package audiobox

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

/** CompareFile is one file of a recording, as audiobox holds it.
 *
 * Parameters:
 *   ID, File          (string) — the audio_files id and the path relative to the audio directory
 *   Size              (int64)  — bytes on disk; 0 when the file cannot be read
 *   Disc, Track       (int)    — position, 0 when the tags give none
 *   Title, Artist     (string) — from the tags
 *   Checksum, Duration (string) — checksum as stored; duration only once a play has set it
 */
type CompareFile struct {
	ID       string `json:"id"`
	File     string `json:"file"`
	Size     int64  `json:"size"`
	Disc     int    `json:"disc"`
	Track    int    `json:"track"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Checksum string `json:"checksum"`
	Duration string `json:"duration"`
}

/** CompareRow is one recording, matched by artist and title. A is empty when
 * only the second album has it, B when only the first.
 */
type CompareRow struct {
	Title  string        `json:"title"`
	Artist string        `json:"artist"`
	A      []CompareFile `json:"a"`
	B      []CompareFile `json:"b"`
}

/** CompareSide is what is said of one album in a comparison. */
type CompareSide struct {
	Album   Album    `json:"album"`
	Tracks  int      `json:"tracks"`
	Markers []string `json:"markers"`
}

/** Comparison is two albums side by side (audiobox/DS-0005). Making one
 * changes nothing; a release pair can be compared too.
 *
 * Parameters:
 *   Kind    (string)      — "albums", or "files" for two files of one repeat (one row)
 *   A, B    (CompareSide) — the two albums
 *   Class   (string)      — ClassDuplicate or ClassRelease, as the finder says
 *   Reasons ([]string)    — the finder's reasons
 *   Rows    ([]CompareRow) — one per recording, the first album's order, then what only the second has
 */
type Comparison struct {
	Kind    string       `json:"kind"`
	A       CompareSide  `json:"a"`
	B       CompareSide  `json:"b"`
	Class   string       `json:"class"`
	Reasons []string     `json:"reasons"`
	Rows    []CompareRow `json:"rows"`
}

/** CompareRefusedError says why two albums are not compared: the same album,
 * or not a likely pair.
 */
type CompareRefusedError struct {
	Reasons []string
}

func (e *CompareRefusedError) Error() string {
	return "will not compare: " + strings.Join(e.Reasons, "; ")
}

/** CompareAlbums puts two albums side by side. A and B are folder paths as
 * `duplicates` prints them, or an album name when it is unambiguous. It reads
 * the database and the file sizes and changes nothing.
 *
 * Returns:
 *   Comparison — the albums and one row per recording
 *   error      — ErrNoSuchAlbum, ErrAmbiguousAlbum, *CompareRefusedError or a database error
 *
 * Example:
 *   cmp, err := col.CompareAlbums("Albums/Fond", "Albums/Fondo")
 */
func (c *Collection) CompareAlbums(aName, bName string) (Comparison, error) {
	albums, err := c.GetAlbumEntries()
	if err != nil {
		return Comparison{}, err
	}
	a, err := resolveAlbum(albums, aName)
	if err != nil {
		return Comparison{}, err
	}
	b, err := resolveAlbum(albums, bName)
	if err != nil {
		return Comparison{}, err
	}
	if a.Dir == b.Dir {
		return Comparison{}, &CompareRefusedError{Reasons: []string{"these are the same album"}}
	}
	aTracks, err := c.GetTracksByAlbumDir(a.Dir)
	if err != nil {
		return Comparison{}, err
	}
	bTracks, err := c.GetTracksByAlbumDir(b.Dir)
	if err != nil {
		return Comparison{}, err
	}
	af, bf := newAlbumFacts(a, aTracks), newAlbumFacts(b, bTracks)
	pair, ok := scoreAlbums(af, bf)
	if !ok {
		return Comparison{}, &CompareRefusedError{Reasons: []string{"these albums are not a likely duplicate pair (audiobox duplicates does not list them)"}}
	}
	cmp := Comparison{
		Kind:    "albums",
		A:       CompareSide{Album: a, Tracks: len(aTracks), Markers: nonNil(af.markers)},
		B:       CompareSide{Album: b, Tracks: len(bTracks), Markers: nonNil(bf.markers)},
		Class:   pair.Class,
		Reasons: nonNil(pair.Reasons),
		Rows:    []CompareRow{},
	}
	index := map[string]int{}
	row := func(t AudioInfo) int {
		k := recordingKey(t)
		if i, ok := index[k]; ok {
			return i
		}
		artist := ""
		if len(t.ByArtist) > 0 {
			artist = t.ByArtist[0].Name
		}
		cmp.Rows = append(cmp.Rows, CompareRow{Title: t.Name, Artist: artist, A: []CompareFile{}, B: []CompareFile{}})
		index[k] = len(cmp.Rows) - 1
		return index[k]
	}
	for _, t := range aTracks {
		r := row(t)
		cmp.Rows[r].A = append(cmp.Rows[r].A, c.compareFile(t))
	}
	for _, t := range bTracks {
		r := row(t)
		cmp.Rows[r].B = append(cmp.Rows[r].B, c.compareFile(t))
	}
	for i := range cmp.Rows {
		sortCompareFiles(cmp.Rows[i].A)
		sortCompareFiles(cmp.Rows[i].B)
	}
	return cmp, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// sortCompareFiles puts a file without a copy suffix first, then by path.
func sortCompareFiles(fs []CompareFile) {
	sort.SliceStable(fs, func(i, j int) bool {
		ci, cj := isCopyName(fs[i].File), isCopyName(fs[j].File)
		if ci != cj {
			return !ci
		}
		return fs[i].File < fs[j].File
	})
}

func (c *Collection) compareFile(t AudioInfo) CompareFile {
	f := CompareFile{ID: t.ID, File: t.ContentURL, Disc: t.DiscNumber, Track: t.TrackNumber,
		Title: t.Name, Checksum: t.Checksum, Duration: t.Duration}
	if len(t.ByArtist) > 0 {
		f.Artist = t.ByArtist[0].Name
	}
	if st, err := os.Stat(filepath.Join(c.cfg.AudioDir, t.ContentURL)); err == nil {
		f.Size = st.Size()
	}
	return f
}

/** Compare puts two albums, or two files of one repeat, side by side. If a
 * or b is a file the pair is read as files (they must be two files of one
 * recording in one album folder, as keep requires); otherwise as albums.
 *
 * Returns:
 *   Comparison — Kind "albums" or "files"
 *   error      — ErrNoSuchAlbum, ErrNoSuchFile, ErrAmbiguousAlbum, a refusal or a database error
 */
func (c *Collection) Compare(a, b string) (Comparison, error) {
	_, errA := c.trackByPath(a)
	_, errB := c.trackByPath(b)
	if errA != nil && errB != nil {
		return c.CompareAlbums(a, b)
	}
	fa, fb, why, err := c.pairOfFiles(a, b)
	if err != nil {
		return Comparison{}, err
	}
	side := func(t AudioInfo) CompareSide {
		base := filepath.Base(t.ContentURL)
		return CompareSide{Album: Album{Name: base, DisplayName: base, Dir: t.ContentURL}, Tracks: 1, Markers: []string{}}
	}
	artist := ""
	if len(fa.ByArtist) > 0 {
		artist = fa.ByArtist[0].Name
	}
	return Comparison{
		Kind: "files", A: side(fa), B: side(fb), Class: ClassDuplicate, Reasons: []string{why},
		Rows: []CompareRow{{Title: fa.Name, Artist: artist, A: []CompareFile{c.compareFile(fa)}, B: []CompareFile{c.compareFile(fb)}}},
	}, nil
}

// compareStatus is the HTTP status for an error from CompareAlbums.
func compareStatus(err error) int {
	var refused *CompareRefusedError
	var keepRefused *KeepRefusedError
	switch {
	case errors.Is(err, ErrNoSuchAlbum), errors.Is(err, ErrNoSuchFile):
		return http.StatusNotFound
	case errors.Is(err, ErrAmbiguousAlbum), errors.As(err, &refused), errors.As(err, &keepRefused):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (c *Collection) handleCompare(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, b := r.URL.Query().Get("a"), r.URL.Query().Get("b")
		if a == "" || b == "" {
			writeJSONError(w, http.StatusBadRequest, "give both albums: a=FOLDER and b=FOLDER")
			return
		}
		cmp, err := c.Compare(a, b)
		if err != nil {
			code := compareStatus(err)
			if code == http.StatusInternalServerError {
				logger.Printf("compare: %v", err)
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, cmp)
	}
}

// handleMDCompare is the Markdown page of a comparison: one row per
// recording, one column per album. It only reads. Every name comes from a tag
// or a folder, so each goes through mdLabel or mdEscape.
func (c *Collection) handleMDCompare(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, b := r.URL.Query().Get("a"), r.URL.Query().Get("b")
		if a == "" || b == "" {
			mdBadRequest(w, "Give both albums: a=FOLDER and b=FOLDER.")
			return
		}
		cmp, err := c.Compare(a, b)
		if err != nil {
			switch compareStatus(err) {
			case http.StatusNotFound:
				mdNotFound(w, "album")
			case http.StatusBadRequest:
				mdBadRequest(w, mdEscape(err.Error()))
			default:
				mdServerError(w, logger, "compare", err)
			}
			return
		}
		writeMarkdown(w, http.StatusOK, renderMDCompare(cmp))
	}
}

func renderMDCompare(cmp Comparison) string {
	albumLink := func(a Album) string {
		return fmt.Sprintf("[%s](/album?dir=%s)", mdLabel(a.DisplayName), url.QueryEscape(a.Dir))
	}
	var b strings.Builder
	if cmp.Kind == "files" {
		albumLink = func(a Album) string { return mdLabel(a.DisplayName) }
		fmt.Fprintf(&b, "Two files of one recording: %s and %s.\n", albumLink(cmp.A.Album), albumLink(cmp.B.Album))
	} else {
		fmt.Fprintf(&b, "%s, %d tracks, against %s, %d tracks: %s.\n", albumLink(cmp.A.Album), cmp.A.Tracks,
			albumLink(cmp.B.Album), cmp.B.Tracks, mdEscape(cmp.Class))
	}
	for _, why := range cmp.Reasons {
		fmt.Fprintf(&b, "\n- %s", mdEscape(why))
	}
	cell := func(fs []CompareFile) string {
		if len(fs) == 0 {
			return "(not in this album)"
		}
		var parts []string
		for _, f := range fs {
			pos := ""
			if f.Track > 0 {
				pos = fmt.Sprintf("%d-%d ", max(f.Disc, 1), f.Track)
			}
			parts = append(parts, fmt.Sprintf("%s%s, %d bytes", pos, mdLabel(filepath.Base(f.File)), f.Size))
		}
		return strings.Join(parts, "; ")
	}
	fmt.Fprintf(&b, "\n\n| Recording | %s | %s |\n| --- | --- | --- |\n", mdLabel(cmp.A.Album.DisplayName), mdLabel(cmp.B.Album.DisplayName))
	for _, row := range cmp.Rows {
		name := mdLabel(row.Title)
		if row.Artist != "" {
			name += " (" + mdLabel(row.Artist) + ")"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", name, cell(row.A), cell(row.B))
	}
	b.WriteString("\nThis page only reads. To merge, run audiobox merge with the album to keep first.\n")
	return mdPage("Compare", "", b.String())
}
