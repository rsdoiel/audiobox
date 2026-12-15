package audiobox

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// The two overlap limits below are the finder's one fixed threshold
// (audiobox/DS-0004, decided 2026-12-14: no option). They are tuned against
// the author's real library in PL-0002 phase 8.
const (
	// strongOverlap is the share of the smaller album's recordings (or
	// files) found in the other that is enough evidence on its own.
	strongOverlap = 0.8
	// weakOverlap is the share that backs up a matching name.
	weakOverlap = 0.5
)

/** Classes of a candidate pair, as DuplicatePair.Class reports them.
 *
 * ClassDuplicate means every recording of one album is in the other and the
 * two carry the same release markers: consolidating them is reasonable.
 * ClassRelease means the albums look alike but differ in track list or in a
 * release marker (UK and American, Deluxe, Live): the author's call, and
 * merge refuses it unless both names are given.
 */
const (
	ClassDuplicate = "duplicate"
	ClassRelease   = "release"
)

/** DuplicatePair is one candidate pair of albums with the evidence for it.
 *
 * Parameters:
 *   A, B    (Album)    — the two albums (a directory each)
 *   Class   (string)   — ClassDuplicate or ClassRelease
 *   Score   (int)      — 0 to 100, used only to put the strongest pairs first
 *   Reasons ([]string) — why, one plain sentence each
 *
 * Example:
 *   DuplicatePair{A: fond, B: fondo, Class: ClassDuplicate, Score: 95,
 *     Reasons: []string{"11 of 11 recordings are in both"}}
 */
type DuplicatePair struct {
	A       Album    `json:"a"`
	B       Album    `json:"b"`
	Class   string   `json:"class"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

// releaseWords are the words that mark one release of an album: a pair that
// differs in them is a release pair, not a duplicate. Start with what the
// library shows and extend by evidence.
var releaseWords = map[string]bool{
	"uk": true, "us": true, "usa": true, "american": true, "european": true, "europe": true,
	"japan": true, "japanese": true, "deluxe": true, "expanded": true, "remaster": true,
	"remastered": true, "anniversary": true, "edition": true, "version": true, "release": true,
	"live": true, "bonus": true, "mono": true, "stereo": true,
}

// foldRunes maps accented letters to their plain forms; the library's names
// need no more than this and it keeps the module's dependencies as they are.
var foldRunes = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a', 'ç': 'c', 'è': 'e', 'é': 'e',
	'ê': 'e', 'ë': 'e', 'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i', 'ñ': 'n', 'ò': 'o', 'ó': 'o',
	'ô': 'o', 'õ': 'o', 'ö': 'o', 'ø': 'o', 'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ý': 'y',
	'ÿ': 'y',
}

/** normalizeName reduces an album name, a title or an artist to the form two
 * spellings of one thing share: lower case, accents dropped, "&" read as
 * "and", every other mark (including "_" and "." ) read as a space, a
 * trailing "(1)" copy suffix dropped, spaces collapsed.
 *
 * Parameters:
 *   s (string) — a name as it is in a folder, a file or a tag
 *
 * Returns:
 *   string — the normalised form
 *
 * Example:
 *   normalizeName("Edgar-Meyer-&-Chris-Thile") // "edgar meyer and chris thile"
 */
func normalizeName(s string) string {
	s = strings.TrimSpace(s)
	for _, suf := range []string{"(1)", "(2)", "(3)"} {
		s = strings.TrimSpace(strings.TrimSuffix(s, suf))
	}
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if f, ok := foldRunes[r]; ok {
			r = f
		}
		switch {
		case r == '&':
			b.WriteString(" and ")
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

/** splitReleaseMarkers takes the release words out of a name.
 *
 * Parameters:
 *   s (string) — an album name
 *
 * Returns:
 *   base    (string)   — the normalised name without release words
 *   markers ([]string) — the release words found, sorted
 *
 * Example:
 *   splitReleaseMarkers("801 Live (American Release)") // "801", [american live release]
 */
func splitReleaseMarkers(s string) (string, []string) {
	var keep, marks []string
	for _, w := range strings.Fields(normalizeName(s)) {
		if releaseWords[w] {
			marks = append(marks, w)
		} else {
			keep = append(keep, w)
		}
	}
	sort.Strings(marks)
	return strings.Join(keep, " "), marks
}

/** editDistance is the Levenshtein distance between two strings, in runes.
 *
 * Example:
 *   editDistance("fond", "fondo") // 1
 */
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// albumFacts is what the scorer knows of one album: every name it goes by
// (the path-derived name and each in_album tag), its release markers, the
// recordings it holds and the checksums of its files.
type albumFacts struct {
	album   Album
	names   []string // normalised, release words removed, no duplicates
	markers []string
	keys    map[string]bool // normalised "artist|title"
	sums    map[string]bool
	artists map[string]bool
	nTracks int
}

func newAlbumFacts(a Album, tracks []AudioInfo) albumFacts {
	f := albumFacts{album: a, keys: map[string]bool{}, sums: map[string]bool{}, artists: map[string]bool{}, nTracks: len(tracks)}
	seenName := map[string]bool{}
	markSet := map[string]bool{}
	addName := func(s string) {
		base, marks := splitReleaseMarkers(s)
		for _, m := range marks {
			markSet[m] = true
		}
		if base == "" {
			base = normalizeName(s) // a name made only of release words, such as "Live"
		}
		if base != "" && !seenName[base] {
			seenName[base] = true
			f.names = append(f.names, base)
		}
	}
	addName(a.Name)
	for _, t := range tracks {
		artist := ""
		if len(t.ByArtist) > 0 {
			artist = normalizeName(t.ByArtist[0].Name)
		}
		if artist != "" {
			f.artists[artist] = true
		}
		f.keys[artist+"|"+normalizeName(t.Name)] = true
		if t.Checksum != "" {
			f.sums[t.Checksum] = true
		}
		if t.InAlbum != "" {
			addName(t.InAlbum)
		}
	}
	for m := range markSet {
		f.markers = append(f.markers, m)
	}
	sort.Strings(f.markers)
	return f
}

func overlap(a, b map[string]bool) (shared int, ofSmaller float64) {
	for k := range a {
		if b[k] {
			shared++
		}
	}
	n := min(len(a), len(b))
	if n == 0 {
		return shared, 0
	}
	return shared, float64(shared) / float64(n)
}

/** scoreAlbums decides whether two albums are a candidate pair and, if so,
 * which class it is and why. Evidence, strongest first: byte-identical files,
 * the same recordings (artist and title), the same name once spelling and
 * release words are set aside, a name within two edits. A name alone is never
 * enough: it needs the same artist or half the recordings behind it, and a
 * near-miss name needs half the recordings.
 *
 * Returns:
 *   DuplicatePair — Class, Score and Reasons filled in; A and B are the albums
 *   bool          — false when the pair is not a candidate
 *
 * Example:
 *   p, ok := scoreAlbums(newAlbumFacts(fond, fondTracks), newAlbumFacts(fondo, fondoTracks))
 */
func scoreAlbums(a, b albumFacts) (DuplicatePair, bool) {
	p := DuplicatePair{A: a.album, B: b.album}
	sharedSums, sumFrac := overlap(a.sums, b.sums)
	sharedKeys, keyFrac := overlap(a.keys, b.keys)

	nameEqual, nameClose := false, false
	for _, x := range a.names {
		for _, y := range b.names {
			switch {
			case x == y:
				nameEqual = true
			case min(len(x), len(y)) >= 4 && editDistance(x, y) <= 2:
				nameClose = true
			}
		}
	}
	sharedArtist := false
	for k := range a.artists {
		if b.artists[k] {
			sharedArtist = true
		}
	}

	var reasons []string
	candidate := false
	if sumFrac >= strongOverlap {
		candidate = true
		reasons = append(reasons, fmt.Sprintf("%d of %d files are byte-identical", sharedSums, min(len(a.sums), len(b.sums))))
	}
	if keyFrac >= strongOverlap {
		candidate = true
	}
	if nameEqual && (sharedArtist || keyFrac >= weakOverlap) {
		candidate = true
		reasons = append(reasons, "the names match once spelling and release words are set aside")
	} else if nameClose && !nameEqual && keyFrac >= weakOverlap {
		candidate = true
		reasons = append(reasons, "the names are one or two letters apart")
	}
	if !candidate {
		return p, false
	}
	if sharedKeys > 0 {
		reasons = append(reasons, fmt.Sprintf("%d of %d recordings are in both", sharedKeys, min(len(a.keys), len(b.keys))))
	}

	// Duplicate: same release markers and one album's recordings all in the other.
	contained := sharedKeys == min(len(a.keys), len(b.keys)) && sharedKeys > 0
	sameMarkers := strings.Join(a.markers, " ") == strings.Join(b.markers, " ")
	p.Class = ClassDuplicate
	if !contained || !sameMarkers {
		p.Class = ClassRelease
		if !sameMarkers {
			reasons = append(reasons, fmt.Sprintf("release markers differ: [%s] and [%s]", strings.Join(a.markers, " "), strings.Join(b.markers, " ")))
		}
		if !contained {
			reasons = append(reasons, "the track lists differ")
		}
	}

	score := 40*sumFrac + 40*keyFrac
	if nameEqual {
		score += 15
	} else if nameClose {
		score += 7
	}
	if sharedArtist {
		score += 5
	}
	p.Score = int(score + 0.5)
	p.Reasons = reasons
	return p, true
}

/** FindDuplicateAlbums compares every pair of albums in the collection and
 * returns the candidates, strongest first. It leaves out the folders the
 * collection excludes, and reads the database and changes nothing.
 *
 * Returns:
 *   []DuplicatePair — candidate pairs; empty (not nil) when there are none
 *   error           — non-nil on database failure
 *
 * Example:
 *   pairs, err := col.FindDuplicateAlbums()
 */
func (c *Collection) FindDuplicateAlbums() ([]DuplicatePair, error) {
	albums, err := c.GetAlbumEntries(c.cfg.ExcludedFolders...)
	if err != nil {
		return nil, err
	}
	albums = withoutPodcasts(albums)
	facts := make([]albumFacts, 0, len(albums))
	for _, a := range albums {
		tracks, err := c.GetTracksByAlbumDir(a.Dir)
		if err != nil {
			return nil, err
		}
		facts = append(facts, newAlbumFacts(a, tracks))
	}
	pairs := []DuplicatePair{}
	for i := range facts {
		for j := i + 1; j < len(facts); j++ {
			if p, ok := scoreAlbums(facts[i], facts[j]); ok {
				pairs = append(pairs, p)
			}
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].Score != pairs[j].Score {
			return pairs[i].Score > pairs[j].Score
		}
		return pairs[i].A.Dir+pairs[i].B.Dir < pairs[j].A.Dir+pairs[j].B.Dir
	})
	return pairs, nil
}

/** AlbumRepeat is a recording that one album holds more than once, such as a
 * stray "01 Fafa(1).mp3" beside "01 Fafa.mp3". It is a finding to read; merge
 * does not touch it and nothing deletes the extra file.
 *
 * Parameters:
 *   Album   (Album)    — the album that holds the repeat
 *   Title   (string)   — the track's title as the first file tags it
 *   Files   ([]string) — the files, paths relative to the audio directory
 *   Reasons ([]string) — why they are one recording
 */
type AlbumRepeat struct {
	Album   Album    `json:"album"`
	Title   string   `json:"title"`
	Files   []string `json:"files"`
	Reasons []string `json:"reasons"`
}

func sharesFile(a, b []string) bool {
	for _, x := range a {
		if containsString(b, x) {
			return true
		}
	}
	return false
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// albumRepeats finds the repeats inside one album: files with one checksum,
// or the same artist, title, disc and track number. The same title at
// another disc or position is a different track.
func albumRepeats(a Album, tracks []AudioInfo) []AlbumRepeat {
	type group struct {
		title   string
		files   []string
		reasons []string
	}
	var order []string
	groups := map[string]*group{}
	add := func(key, title, file, reason string) {
		g, ok := groups[key]
		if !ok {
			g = &group{title: title}
			groups[key] = g
			order = append(order, key)
		}
		for _, f := range g.files {
			if f == file {
				return
			}
		}
		g.files = append(g.files, file)
		for _, r := range g.reasons {
			if r == reason {
				return
			}
		}
		g.reasons = append(g.reasons, reason)
	}
	bySum := map[string][]AudioInfo{}
	byPos := map[string][]AudioInfo{}
	for _, t := range tracks {
		if t.Checksum != "" {
			bySum["s|"+t.Checksum] = append(bySum["s|"+t.Checksum], t)
		}
		artist := ""
		if len(t.ByArtist) > 0 {
			artist = normalizeName(t.ByArtist[0].Name)
		}
		k := fmt.Sprintf("p|%s|%s|%d|%d", artist, normalizeName(t.Name), t.DiscNumber, t.TrackNumber)
		byPos[k] = append(byPos[k], t)
	}
	for k, ts := range bySum {
		if len(ts) > 1 {
			for _, t := range ts {
				add(k, t.Name, t.ContentURL, "the files are byte-identical")
			}
		}
	}
	for k, ts := range byPos {
		if len(ts) > 1 {
			for _, t := range ts {
				add(k, t.Name, t.ContentURL, "same title at the same disc and track number")
			}
		}
	}
	sort.Strings(order)
	// Groups that share a file are one repeat: the same pair found by position
	// and by checksum is listed once, with both reasons.
	var merged []*group
	for _, k := range order {
		g := groups[k]
		var into *group
		var rest []*group
		for _, m := range merged {
			if into == nil && sharesFile(m.files, g.files) {
				into = m
				continue
			}
			rest = append(rest, m)
		}
		if into == nil {
			rest = append(rest, g)
			merged = rest
			continue
		}
		for _, f := range g.files {
			if !containsString(into.files, f) {
				into.files = append(into.files, f)
			}
		}
		for _, r := range g.reasons {
			if !containsString(into.reasons, r) {
				into.reasons = append(into.reasons, r)
			}
		}
		merged = append(rest, into)
	}
	var out []AlbumRepeat
	for _, g := range merged {
		sort.Strings(g.files)
		out = append(out, AlbumRepeat{Album: a, Title: g.title, Files: g.files, Reasons: g.reasons})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Files[0] < out[j].Files[0] })
	return out
}

/** FindAlbumRepeats lists the recordings an album holds more than once. It
 * reads the database and changes nothing.
 *
 * Returns:
 *   []AlbumRepeat — empty (not nil) when there are none
 *   error         — non-nil on database failure
 *
 * Example:
 *   reps, err := col.FindAlbumRepeats()
 */
func (c *Collection) FindAlbumRepeats() ([]AlbumRepeat, error) {
	albums, err := c.GetAlbumEntries(c.cfg.ExcludedFolders...)
	if err != nil {
		return nil, err
	}
	albums = withoutPodcasts(albums)
	out := []AlbumRepeat{}
	for _, a := range albums {
		tracks, err := c.GetTracksByAlbumDir(a.Dir)
		if err != nil {
			return nil, err
		}
		out = append(out, albumRepeats(a, tracks)...)
	}
	return out, nil
}

/** DuplicatesReport is everything the duplicates verb and /api/duplicates
 * answer: candidate album pairs, strongest first, and the repeats inside
 * single albums. Both lists are empty, never nil.
 */
type DuplicatesReport struct {
	Pairs   []DuplicatePair `json:"pairs" yaml:"pairs" xml:"pair"`
	Repeats []AlbumRepeat   `json:"repeats" yaml:"repeats" xml:"repeat"`
}

/** FindDuplicates runs both finders. It reads the database and changes
 * nothing.
 *
 * Returns:
 *   DuplicatesReport — the pairs and the repeats
 *   error            — non-nil on database failure
 *
 * Example:
 *   rep, err := col.FindDuplicates()
 */
func (c *Collection) FindDuplicates() (DuplicatesReport, error) {
	pairs, err := c.FindDuplicateAlbums()
	if err != nil {
		return DuplicatesReport{}, err
	}
	reps, err := c.FindAlbumRepeats()
	if err != nil {
		return DuplicatesReport{}, err
	}
	return DuplicatesReport{Pairs: pairs, Repeats: reps}, nil
}

// inPodcasts reports whether a path relative to the audio folder is under
// Podcasts/, where the podcast code owns the files.
func inPodcasts(rel string) bool {
	return rel == "Podcasts" || strings.HasPrefix(filepath.ToSlash(rel), "Podcasts/")
}

// withoutPodcasts drops the albums that are podcast shows. A repeated episode
// is a feed or sync matter, and the podcast sweep and marks work from the
// episode rows, so the duplicates finder does not offer those files.
func withoutPodcasts(albums []Album) []Album {
	out := albums[:0:0]
	for _, a := range albums {
		if !inPodcasts(a.Dir) {
			out = append(out, a)
		}
	}
	return out
}

// episodeFile reports whether rel is a file a podcast episode row names or a
// file under Podcasts/. merge and keep must not move such a file: the
// episode row would keep pointing at the old path.
func (c *Collection) episodeFile(rel string) (bool, error) {
	if inPodcasts(rel) {
		return true, nil
	}
	var one int
	err := c.db.QueryRow(`SELECT 1 FROM podcast_episodes WHERE content_url = ? LIMIT 1`, rel).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
