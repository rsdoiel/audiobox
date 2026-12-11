package audiobox

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

// Playlists (audiobox/DR-0002 item 2): an extended M3U of all of a page's
// tracks, with absolute URLs, so a player such as mpv or VLC can play what a
// Markdown page lists.

const m3uContentType = "audio/x-mpegurl; charset=utf-8"

/** writeM3U answers with an extended M3U playlist of tracks. Each track is an
 * #EXTINF line (length in seconds, -1 when unknown, then "Artist - Title")
 * and the track's absolute URL, which uses the Host the request came in on:
 * hostMiddleware has already checked it. Text from tags is cleaned of line
 * breaks and control characters, so it cannot add a line to the playlist.
 *
 * Parameters:
 *   w      (http.ResponseWriter) — where the playlist is written
 *   r      (*http.Request)       — the request, for its Host
 *   tracks ([]AudioInfo)         — the tracks, in playing order
 *
 * Example:
 *   writeM3U(w, r, tracks)
 */
func writeM3U(w http.ResponseWriter, r *http.Request, tracks []AudioInfo) {
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	for _, t := range tracks {
		title := mdClean(t.Name)
		if title == "" {
			title = "untitled"
		}
		var artists []string
		for _, a := range t.ByArtist {
			if n := mdClean(a.Name); n != "" {
				artists = append(artists, n)
			}
		}
		label := title
		if len(artists) > 0 {
			label = strings.Join(artists, ", ") + " - " + title
		}
		secs := mdDurationSeconds(t.Duration)
		if secs <= 0 {
			secs = -1
		}
		fmt.Fprintf(&b, "#EXTINF:%d,%s\nhttp://%s/api/audio/%s\n", secs, label, r.Host, url.PathEscape(t.ID))
	}
	w.Header().Set("Content-Type", m3uContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fmt.Fprint(w, b.String())
}

// inAlbumOrder sorts tracks by the position of their album folder in albums,
// then disc and track number; tracks in no listed album keep their order, last.
func inAlbumOrder(tracks []AudioInfo, albums []Album) []AudioInfo {
	pos := map[string]int{}
	for i, a := range albums {
		pos[a.Dir] = i
	}
	rank := func(t AudioInfo) int {
		if i, ok := pos[filepath.Dir(t.ContentURL)]; ok {
			return i
		}
		return len(albums)
	}
	out := append([]AudioInfo(nil), tracks...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i]), rank(out[j])
		if ri != rj {
			return ri < rj
		}
		if ri == len(albums) {
			return false
		}
		if out[i].DiscNumber != out[j].DiscNumber {
			return out[i].DiscNumber < out[j].DiscNumber
		}
		return out[i].TrackNumber < out[j].TrackNumber
	})
	return out
}

func (c *Collection) handleM3USearch(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, ok := mdQueryItem(w, r, "q", false)
		if !ok {
			return
		}
		found, err := c.SearchAudioFiles(q)
		if err != nil {
			logger.Printf("m3u search %q: %v", cut80(q), err)
			mdBadRequest(w, "The search could not be read: "+mdEscape(err.Error()))
			return
		}
		writeM3U(w, r, c.visibleTracks(found))
	}
}

func (c *Collection) handleM3UAlbum(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dir, ok := mdQueryItem(w, r, "dir", false)
		if !ok {
			return
		}
		album, tracks, err := c.albumTracks(dir)
		if err != nil {
			mdServerError(w, logger, "album playlist", err)
			return
		}
		if album == nil {
			mdNotFound(w, "album")
			return
		}
		writeM3U(w, r, tracks)
	}
}

func (c *Collection) handleM3UArtist(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, ok := mdQueryItem(w, r, "name", false)
		if !ok {
			return
		}
		tracks, albums, err := c.artistTracks(name)
		if err != nil {
			mdServerError(w, logger, "artist playlist", err)
			return
		}
		if len(tracks) == 0 {
			mdNotFound(w, "artist")
			return
		}
		writeM3U(w, r, inAlbumOrder(tracks, albums))
	}
}

func (c *Collection) handleM3UGenre(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, ok := mdQueryItem(w, r, "name", false)
		if !ok {
			return
		}
		tracks, err := c.genreTracks(name)
		if err != nil {
			mdServerError(w, logger, "genre playlist", err)
			return
		}
		if len(tracks) == 0 {
			mdNotFound(w, "genre")
			return
		}
		writeM3U(w, r, tracks)
	}
}
