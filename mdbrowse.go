package audiobox

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
)

// The browse pages (audiobox/DS-0001, DR-0003): what the player's Albums,
// Artists and Genres tabs show, as Markdown. Each page asks the same functions
// the player's API does, with the server's own list of excluded folders, so a
// page's tracks equal the player's for the same item.

func init() {
	mdBrowsePages = []mdLink{
		{Title: "Albums", Path: "/albums"},
		{Title: "Artists", Path: "/artists"},
		{Title: "Genres", Path: "/genres"},
		{Title: "Duplicates", Path: "/duplicates", Group: "Library"},
	}
}

// mdLabel returns text from a tag as a one-line link label; "(untitled)" when
// nothing printable is left.
func mdLabel(s string) string {
	if e := mdEscape(s); e != "" {
		return e
	}
	return "(untitled)"
}

func mdNotFound(w http.ResponseWriter, what string) {
	writeMarkdown(w, http.StatusNotFound, mdPage("Not found", "", "There is no such "+what+". [Home](/index.md)\n"))
}

func mdServerError(w http.ResponseWriter, logger *log.Logger, what string, err error) {
	logger.Printf("md %s: %v", what, err)
	writeMarkdown(w, http.StatusInternalServerError, mdPage("Error", "", "The collection could not be read.\n"))
}

// escapeQueryValue backslash-escapes the quote and backslash of a value that is
// put between double quotes in a search query, as the player does.
func escapeQueryValue(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`)
}

func (c *Collection) handleMDAlbums(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, count, start, ok := mdPageParams(w, r, "")
		if !ok {
			return
		}
		albums, err := c.GetAlbumEntries(c.cfg.ExcludedFolders...)
		if err != nil {
			mdServerError(w, logger, "albums", err)
			return
		}
		writeMarkdown(w, http.StatusOK, renderMDList(mdList{
			Title: "Albums", Noun: "albums", Total: len(albums),
			Line: func(i int) string {
				return fmt.Sprintf("%d. [%s](/album?dir=%s)", i, mdLabel(albums[i-1].DisplayName), url.QueryEscape(albums[i-1].Dir))
			},
			Link: mdPagerLink("", "", count),
		}, start, count))
	}
}

func (c *Collection) handleMDArtists(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, count, start, ok := mdPageParams(w, r, "")
		if !ok {
			return
		}
		artists, err := c.GetArtists(c.cfg.ExcludedFolders...)
		if err != nil {
			mdServerError(w, logger, "artists", err)
			return
		}
		writeMarkdown(w, http.StatusOK, renderMDList(mdList{
			Title: "Artists", Noun: "artists", Total: len(artists),
			Line: func(i int) string {
				return fmt.Sprintf("%d. [%s](/artist?name=%s)", i, mdLabel(artists[i-1]), url.QueryEscape(artists[i-1]))
			},
			Link: mdPagerLink("", "", count),
		}, start, count))
	}
}

func (c *Collection) handleMDGenres(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, count, start, ok := mdPageParams(w, r, "")
		if !ok {
			return
		}
		genres, err := c.GetGenres(c.cfg.ExcludedFolders...)
		if err != nil {
			mdServerError(w, logger, "genres", err)
			return
		}
		writeMarkdown(w, http.StatusOK, renderMDList(mdList{
			Title: "Genres", Noun: "genres", Total: len(genres),
			Line: func(i int) string {
				return fmt.Sprintf("%d. [%s](/genre?name=%s)", i, mdLabel(genres[i-1]), url.QueryEscape(genres[i-1]))
			},
			Link: mdPagerLink("", "", count),
		}, start, count))
	}
}

// mdTrackList renders a page of tracks; playAll is the path of their playlist.
func mdTrackList(title string, tracks []AudioInfo, item, val, playAll string, start, count int) string {
	return renderMDList(mdList{
		Title: title, Noun: "tracks", Total: len(tracks),
		Line:    func(i int) string { return mdHitLine(i, tracks[i-1]) },
		Link:    mdPagerLink(item, val, count),
		PlayAll: playAll,
	}, start, count)
}

// albumTracks returns the album in dir and its visible tracks, or a nil album
// when there is no such album, or nothing of it that is not excluded.
func (c *Collection) albumTracks(dir string) (*Album, []AudioInfo, error) {
	albums, err := c.GetAlbumEntries(c.cfg.ExcludedFolders...)
	if err != nil {
		return nil, nil, err
	}
	var album *Album
	for i := range albums {
		if albums[i].Dir == dir {
			album = &albums[i]
		}
	}
	if album == nil {
		return nil, nil, nil
	}
	all, err := c.GetTracksByAlbumDir(dir)
	if err != nil {
		return nil, nil, err
	}
	tracks := c.visibleTracks(all)
	if len(tracks) == 0 {
		return nil, nil, nil
	}
	return album, tracks, nil
}

// artistTracks returns an artist's visible tracks, as the player's Artists tab
// finds them, and the albums they are on, in the Albums tab's order.
func (c *Collection) artistTracks(name string) ([]AudioInfo, []Album, error) {
	found, err := c.SearchAudioFiles(`artist:"` + escapeQueryValue(name) + `"`)
	if err != nil {
		return nil, nil, err
	}
	tracks := c.visibleTracks(found)
	if len(tracks) == 0 {
		return nil, nil, nil
	}
	albums, err := c.GetAlbumEntries(c.cfg.ExcludedFolders...)
	if err != nil {
		return nil, nil, err
	}
	dirs := map[string]bool{}
	for _, t := range tracks {
		dirs[filepath.Dir(t.ContentURL)] = true
	}
	var mine []Album
	for _, a := range albums {
		if dirs[a.Dir] {
			mine = append(mine, a)
		}
	}
	return tracks, mine, nil
}

// genreTracks returns the visible tracks of a genre, by the whole-genre match.
func (c *Collection) genreTracks(name string) ([]AudioInfo, error) {
	return c.QueryTracks(TrackQueryOptions{Genre: name, ExcludeFolders: c.cfg.ExcludedFolders})
}

func (c *Collection) handleMDAlbum(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dir, count, start, ok := mdPageParams(w, r, "dir")
		if !ok {
			return
		}
		album, tracks, err := c.albumTracks(dir)
		if err != nil {
			mdServerError(w, logger, "album", err)
			return
		}
		if album == nil {
			mdNotFound(w, "album")
			return
		}
		writeMarkdown(w, http.StatusOK, mdTrackList("Album: "+album.DisplayName, tracks, "dir", dir, "/album.m3u?dir="+url.QueryEscape(dir), start, count))
	}
}

// handleMDArtist shows what the player's Artists tab shows for an artist: the
// albums the artist's tracks are in, and only when none of them is in an album
// folder, the tracks.
func (c *Collection) handleMDArtist(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, count, start, ok := mdPageParams(w, r, "name")
		if !ok {
			return
		}
		tracks, mine, err := c.artistTracks(name)
		if err != nil {
			mdServerError(w, logger, "artist", err)
			return
		}
		if len(tracks) == 0 {
			mdNotFound(w, "artist")
			return
		}
		title, playAll := "Artist: "+name, "/artist.m3u?name="+url.QueryEscape(name)
		if len(mine) == 0 {
			writeMarkdown(w, http.StatusOK, mdTrackList(title, tracks, "name", name, playAll, start, count))
			return
		}
		writeMarkdown(w, http.StatusOK, renderMDList(mdList{
			Title: title, Noun: "albums", Total: len(mine),
			Line: func(i int) string {
				return fmt.Sprintf("%d. [%s](/album?dir=%s)", i, mdLabel(mine[i-1].DisplayName), url.QueryEscape(mine[i-1].Dir))
			},
			Link:    mdPagerLink("name", name, count),
			PlayAll: playAll,
		}, start, count))
	}
}

func (c *Collection) handleMDGenre(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, count, start, ok := mdPageParams(w, r, "name")
		if !ok {
			return
		}
		tracks, err := c.genreTracks(name)
		if err != nil {
			mdServerError(w, logger, "genre", err)
			return
		}
		if len(tracks) == 0 {
			mdNotFound(w, "genre")
			return
		}
		writeMarkdown(w, http.StatusOK, mdTrackList("Genre: "+name, tracks, "name", name, "/genre.m3u?name="+url.QueryEscape(name), start, count))
	}
}
