package audiobox

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Phase 6: the browse pages. Each lists, or opens, what the player's tab does,
// through the same functions, so what a Markdown client sees equals what the
// player shows for the same item.

// browseFixture makes three album folders, one loose track and the tags the
// tests need: Band A is on two albums, "Alternative Rock" must not answer
// for "Rock", and album-c can be excluded.
func browseFixture(t *testing.T, col *Collection) map[string]string {
	t.Helper()
	mk := func(name, dir, file, album, genre, artist string, n int) (string, AudioInfo) {
		info := AudioInfo{SchemaType: "MusicRecording", Name: name, InAlbum: album, Genre: genre,
			ContentURL: dir + file, EncodingFormat: "audio/mpeg", TrackNumber: n,
			ByArtist: []Agent{{Type: "Person", Name: artist}}}
		id, err := col.Create(info)
		if err != nil {
			t.Fatalf("Create %s: %v", name, err)
		}
		return id, info
	}
	ids := map[string]string{}
	for _, x := range []struct {
		name, dir, file, album, genre, artist string
		n                                     int
	}{
		{"Song A1", "album-a/", "01.mp3", "Album A", "Rock", "Band A", 1},
		{"Song A2", "album-a/", "02.mp3", "Album A", "Rock;Pop", "Band A", 2},
		{"Song B1", "album-b/", "01.mp3", "Album B", "Alternative Rock", "Band B", 1},
		{"Song B2", "album-b/", "02.mp3", "Album B", "Jazz", "Band A", 2},
		{"Song C1", "album-c/", "01.mp3", "Album C", "Rock;Folk", "Band C", 1},
		{"Loose", "", "loose.mp3", "", "Jazz", "Band L", 0},
	} {
		ids[x.name], _ = mk(x.name, x.dir, x.file, x.album, x.genre, x.artist, x.n)
	}
	return ids
}

func apiJSON(t *testing.T, s *crossSiteServer, path string, into any) {
	t.Helper()
	_, body := getBody(t, s, path, nil)
	if err := json.Unmarshal([]byte(body), into); err != nil {
		t.Fatalf("GET %s: not JSON: %v\n%s", path, err, body)
	}
}

func idsOfAPI(t *testing.T, s *crossSiteServer, path string) []string {
	t.Helper()
	var tracks []AudioInfo
	apiJSON(t, s, path, &tracks)
	var ids []string
	for _, tr := range tracks {
		ids = append(ids, tr.ID)
	}
	return ids
}

var mdItemLink = regexp.MustCompile(`(?m)^\d+\. \[(.*)\]\((/[a-z]+\?[^)]*)\)`)

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMDBrowseListsMatchThePlayerLists(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)

	var albums []Album
	apiJSON(t, s, "/api/list/albums", &albums)
	var artists, genres []string
	apiJSON(t, s, "/api/list/artists", &artists)
	apiJSON(t, s, "/api/list/genres", &genres)
	if len(albums) != 3 || len(artists) != 4 || len(genres) != 5 {
		t.Fatalf("fixture: %d albums, %d artists, %d genres", len(albums), len(artists), len(genres))
	}

	check := func(page, noun, linkPath, param string, names, values []string) {
		t.Helper()
		resp, body := getBody(t, s, page, nil)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
			t.Fatalf("GET %s = %d %q\n%s", page, resp.StatusCode, resp.Header.Get("Content-Type"), body)
		}
		got := mdItemLink.FindAllStringSubmatch(body, -1)
		if len(got) != len(names) {
			t.Fatalf("GET %s lists %d items, the player lists %d\n%s", page, len(got), len(names), body)
		}
		for i, m := range got {
			if m[1] != mdEscape(names[i]) {
				t.Errorf("%s item %d = %q, want %q", page, i+1, m[1], mdEscape(names[i]))
			}
			want := linkPath + "?" + param + "=" + url.QueryEscape(values[i])
			if m[2] != want {
				t.Errorf("%s item %d links to %q, want %q", page, i+1, m[2], want)
			}
		}
		total := strconv.Itoa(len(names))
		if !strings.Contains(body, noun+" 1 to "+total+" of "+total+".") {
			t.Errorf("%s lacks the count line %q:\n%s", page, noun+" 1 to "+total+" of "+total, body)
		}
	}
	var albumNames, albumDirs []string
	for _, a := range albums {
		albumNames = append(albumNames, a.DisplayName)
		albumDirs = append(albumDirs, a.Dir)
	}
	check("/albums.md", "Albums", "/album", "dir", albumNames, albumDirs)
	check("/artists.md", "Artists", "/artist", "name", artists, artists)
	check("/genres.md", "Genres", "/genre", "name", genres, genres)

	_, body := getBody(t, s, "/genres.md", nil)
	if !strings.Contains(body, "title: \"Genres\"") || !strings.Contains(body, `description: "Genres 1 to 5 of 5"`) || !strings.Contains(body, "\n# Genres\n") {
		t.Errorf("genres page head wrong:\n%s", body)
	}
}

func TestMDBrowseDetailPagesMatchThePlayer(t *testing.T) {
	s := newCrossSiteServer(t, "")
	ids := browseFixture(t, s.col)

	// A genre: the whole-genre match, so Rock is not Alternative Rock.
	want := idsOfAPI(t, s, "/api/tracks?genre=Rock")
	_, page := getBody(t, s, "/genre.md?name=Rock", nil)
	got := pageIDs(page)
	if len(want) != 3 || !sameStrings(got, want) {
		t.Errorf("genre Rock: page %v, player %v", got, want)
	}
	for _, id := range got {
		if id == ids["Song B1"] {
			t.Errorf("Rock lists Alternative Rock's track")
		}
	}
	if !strings.Contains(page, `title: "Genre: Rock"`) || !strings.Contains(page, "\n# Genre: Rock\n") {
		t.Errorf("genre page head wrong:\n%s", page)
	}
	if _, p := getBody(t, s, "/genre.md?name=rock", nil); !sameStrings(pageIDs(p), want) {
		t.Errorf("genre name is not matched case-insensitively as the player does")
	}

	// An album: exactly the folder's tracks, in disc and track order.
	wantA := idsOfAPI(t, s, "/api/list/album-tracks?dir=album-a")
	_, pageA := getBody(t, s, "/album.md?dir=album-a", nil)
	if gotA := pageIDs(pageA); len(wantA) != 2 || !sameStrings(gotA, wantA) {
		t.Errorf("album-a: page %v, player %v", gotA, wantA)
	}
	var listed []Album
	apiJSON(t, s, "/api/list/albums", &listed)
	display := ""
	for _, al := range listed {
		if al.Dir == "album-a" {
			display = al.DisplayName
		}
	}
	if display == "" || !strings.Contains(pageA, "\n# Album: "+mdEscape(display)+"\n") {
		t.Errorf("album page heading is not the player's name %q:\n%s", display, pageA)
	}

	// An artist on two albums: the albums, as the player's Artists tab shows.
	var albums []Album
	apiJSON(t, s, "/api/list/albums", &albums)
	_, pageB := getBody(t, s, "/artist.md?name=Band%20A", nil)
	links := mdItemLink.FindAllStringSubmatch(pageB, -1)
	var gotDirs []string
	for _, m := range links {
		u, _ := url.Parse(m[2])
		if u.Path != "/album" {
			t.Errorf("artist page links to %q, want only album pages", m[2])
		}
		gotDirs = append(gotDirs, u.Query().Get("dir"))
	}
	if !sameStrings(gotDirs, []string{"album-a", "album-b"}) || len(pageIDs(pageB)) != 0 {
		t.Errorf("Band A: albums %v, tracks %v\n%s", gotDirs, pageIDs(pageB), pageB)
	}
	// An artist with no album folder: the tracks, as the player falls back to.
	_, pageL := getBody(t, s, "/artist.md?name=Band%20L", nil)
	if got := pageIDs(pageL); len(got) != 1 || got[0] != ids["Loose"] {
		t.Errorf("Band L: %v, want the loose track\n%s", got, pageL)
	}
}

func TestMDBrowseAppliesExcludedFolders(t *testing.T) {
	s := newCrossSiteServer(t, "")
	ids := browseFixture(t, s.col)
	s.col.cfg.ExcludedFolders = []string{"album-c"}

	_, albums := getBody(t, s, "/albums.md", nil)
	if strings.Contains(albums, "Album C") || !strings.Contains(albums, "Albums 1 to 2 of 2.") {
		t.Errorf("excluded album listed:\n%s", albums)
	}
	_, genres := getBody(t, s, "/genres.md", nil)
	if strings.Contains(genres, "Folk") || !strings.Contains(genres, "Genres 1 to 4 of 4.") {
		t.Errorf("a genre that is only in an excluded folder is listed:\n%s", genres)
	}
	_, artists := getBody(t, s, "/artists.md", nil)
	if strings.Contains(artists, "Band C") {
		t.Errorf("an artist who is only in an excluded folder is listed:\n%s", artists)
	}
	_, rock := getBody(t, s, "/genre.md?name=Rock", nil)
	for _, id := range pageIDs(rock) {
		if id == ids["Song C1"] {
			t.Errorf("an excluded track is in the Rock page")
		}
	}
	// An album folder holding an excluded subfolder: its tracks are hidden too.
	bonus := AudioInfo{SchemaType: "MusicRecording", Name: "Bonus track", InAlbum: "Album A", ContentURL: "album-a/bonus/03.mp3",
		EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: "Band A"}}}
	bonusID, err := s.col.Create(bonus)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, before := getBody(t, s, "/album.md?dir=album-a", nil)
	if !strings.Contains(before, bonusID) {
		t.Fatalf("the subfolder's track is not in its parent album before excluding:\n%s", before)
	}
	s.col.cfg.ExcludedFolders = []string{"album-c", "album-a/bonus"}
	if _, after := getBody(t, s, "/album.md?dir=album-a", nil); strings.Contains(after, bonusID) {
		t.Errorf("an excluded subfolder's track is on the album page:\n%s", after)
	}
	for _, p := range []string{"/album.md?dir=album-c", "/artist.md?name=Band%20C"} {
		if r, body := getBody(t, s, p, nil); r.StatusCode != http.StatusNotFound || strings.Contains(body, "Song C1") {
			t.Errorf("GET %s = %d, want 404\n%s", p, r.StatusCode, body)
		}
	}
}

func TestMDBrowsePaging(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	_, p1 := getBody(t, s, "/artists.md?count=2", nil)
	if !strings.Contains(p1, "Artists 1 to 2 of 4.") || !strings.Contains(p1, "[Next](?count=2&startIndex=3)") || strings.Contains(p1, "[Previous]") {
		t.Errorf("page 1:\n%s", p1)
	}
	_, p2 := getBody(t, s, "/artists.md?count=2&startIndex=3", nil)
	if !strings.Contains(p2, "Artists 3 to 4 of 4.") || !strings.Contains(p2, "\n3. [") || !strings.Contains(p2, "[Previous](?count=2&startIndex=1)") || strings.Contains(p2, "[Next]") {
		t.Errorf("page 2:\n%s", p2)
	}
	// A detail page keeps its item in the links.
	_, g := getBody(t, s, "/genre.md?name=Rock&count=1", nil)
	if !strings.Contains(g, "[Next](?name=Rock&count=1&startIndex=2)") {
		t.Errorf("detail page paging link wrong:\n%s", g)
	}
	_, a := getBody(t, s, "/album.md?dir=album-a&count=1&startIndex=2", nil)
	if !strings.Contains(a, "[Previous](?dir=album-a&count=1&startIndex=1)") || !strings.Contains(a, "\n2. [Song A2]") {
		t.Errorf("album page 2:\n%s", a)
	}
	_, past := getBody(t, s, "/artists.md?startIndex=99", nil)
	if !strings.Contains(past, "only 4 artists") {
		t.Errorf("past the end:\n%s", past)
	}
}

func TestMDBrowseRefusesBadParameters(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	long := strings.Repeat("a", 1025)
	for _, p := range []string{
		"/albums.md?count=0", "/albums.md?count=101", "/albums.md?startIndex=0", "/albums.md?foo=1", "/albums.md?q=x", "/albums.md?name=x",
		"/album.md", "/album.md?dir=", "/album.md?dir=a&dir=b", "/album.md?dir=" + long, "/album.md?dir=album-a&name=x",
		"/artist.md", "/artist.md?name=", "/artist.md?name=a&name=b", "/artist.md?dir=x",
		"/genre.md", "/genre.md?name=", "/genre.md?name=Rock&count=abc", "/genre.md?name=Rock&%5Bevil%5D=1",
		"/genres?count=0",
	} {
		resp, body := getBody(t, s, p, map[string]string{"Accept": "text/markdown"})
		if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
			t.Errorf("GET %s = %d %q, want 400 Markdown", cut(p), resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if strings.Contains(body, long) {
			t.Errorf("GET %s: the 400 repeats the long value", cut(p))
		}
	}
	// An item that does not exist is a 404 that does not repeat what was asked for.
	for _, p := range []string{"/album.md?dir=nope-zzz", "/artist.md?name=Nobody-zzz", "/genre.md?name=Nothing-zzz"} {
		resp, body := getBody(t, s, p, nil)
		if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" || strings.Contains(body, "zzz") {
			t.Errorf("GET %s = %d %q, want a 404 page that does not repeat the name\n%s", p, resp.StatusCode, resp.Header.Get("Content-Type"), body)
		}
	}
}

func TestMDBrowseTextFromTagsIsInert(t *testing.T) {
	s := newCrossSiteServer(t, "")
	bad := "](http://evil.example) {{page.title}} ![x](y) www.evil.example me@evil.example"
	info := AudioInfo{SchemaType: "MusicRecording", Name: "Hostile song", InAlbum: bad, Genre: bad,
		ContentURL: "hostile dir (1) & more/01.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: bad}}}
	if _, err := s.col.Create(info); err != nil {
		t.Fatalf("Create: %v", err)
	}
	for _, p := range []string{"/albums.md", "/artists.md", "/genres.md"} {
		_, page := getBody(t, s, p, nil)
		m := mdItemLink.FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("GET %s: no item\n%s", p, page)
		}
		assertInert(t, p+" text", m[1])
		if strings.ContainsAny(m[2], " ()<>\"") || strings.Count(m[2], "(") != 0 {
			t.Errorf("GET %s: link target %q is not percent-encoded", p, m[2])
		}
		// the link, followed, opens the item
		resp, detail := getBody(t, s, m[2], nil)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d\n%s", m[2], resp.StatusCode, detail)
			continue
		}
		heading := strings.SplitN(strings.SplitN(detail, "\n# ", 2)[1], "\n", 2)[0]
		assertInert(t, m[2]+" heading", heading)
		// a detail page that links on (an artist's albums) links just as safely
		for _, inner := range mdItemLink.FindAllStringSubmatch(detail, -1) {
			assertInert(t, m[2]+" item text", inner[1])
			if strings.ContainsAny(inner[2], " ()<>\"") && !strings.HasPrefix(inner[2], "/api/") {
				t.Errorf("GET %s: link target %q is not percent-encoded", m[2], inner[2])
			}
			if r, b := getBody(t, s, inner[2], nil); r.StatusCode != http.StatusOK {
				t.Errorf("GET %s (linked from %s) = %d\n%s", inner[2], m[2], r.StatusCode, b)
			}
		}
		body := strings.SplitN(detail, "\n---\n", 2)[1]
		for _, l := range strings.Split(body, "\n") {
			if strings.Contains(stripEscaped(l), "{{") {
				t.Errorf("GET %s: a page macro survives: %q", m[2], l)
			}
		}
	}
}

func TestMDBrowseNegotiatesLikeSearch(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	for _, tc := range []struct{ plain, md, loc string }{
		{"/albums", "/albums.md", "/albums.md"},
		{"/artists", "/artists.md", "/artists.md"},
		{"/genres?count=2", "/genres.md?count=2", "/genres.md?count=2"},
		{"/album?dir=album-a", "/album.md?dir=album-a", "/album.md?dir=album-a"},
		{"/artist?name=Band%20A", "/artist.md?name=Band%20A", "/artist.md?name=Band+A"},
		{"/genre?name=Rock&startIndex=2", "/genre.md?name=Rock&startIndex=2", "/genre.md?name=Rock&startIndex=2"},
	} {
		_, want := getBody(t, s, tc.md, map[string]string{"Accept": "text/html"})
		for _, accept := range []string{"text/markdown", "*/*", ""} {
			hdr := map[string]string{}
			if accept != "" {
				hdr["Accept"] = accept
			}
			resp, got := getBody(t, s, tc.plain, hdr)
			if resp.StatusCode != http.StatusOK || got != want || resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
				t.Errorf("GET %s with Accept %q = %d, want the page %s gives", tc.plain, accept, resp.StatusCode, tc.md)
			}
			if resp.Header.Get("Vary") != "Accept" || resp.Header.Get("Content-Location") != tc.loc {
				t.Errorf("GET %s: Vary %q, Content-Location %q (want %q)", tc.plain, resp.Header.Get("Vary"), resp.Header.Get("Content-Location"), tc.loc)
			}
		}
		if r := s.do(t, "GET", tc.plain, map[string]string{"Accept": "text/html"}); r.StatusCode != http.StatusNotAcceptable {
			t.Errorf("GET %s with Accept text/html = %d, want 406", tc.plain, r.StatusCode)
		}
		for _, p := range []string{tc.plain, tc.md} {
			if s.do(t, "GET", p, nil).Header.Get("Link") == "" {
				t.Errorf("GET %s has no Link header", p)
			}
			for _, method := range []string{"POST", "DELETE"} {
				if r := s.do(t, method, p, nil); r.StatusCode != http.StatusMethodNotAllowed || r.Header.Get("Allow") != "GET, HEAD" {
					t.Errorf("%s %s = %d Allow %q, want 405 GET, HEAD", method, p, r.StatusCode, r.Header.Get("Allow"))
				}
			}
			if r := s.do(t, "GET", p, map[string]string{"Host": "evil.example:" + strconv.Itoa(s.port)}); r.StatusCode != http.StatusForbidden {
				t.Errorf("GET %s with a foreign Host = %d, want 403", p, r.StatusCode)
			}
			if h := corsHeaders(s.do(t, "GET", p, map[string]string{"Origin": "https://evil.example"})); len(h) > 0 {
				t.Errorf("GET %s: CORS headers %v", p, h)
			}
		}
	}
}

func TestMDHomeLinksToEveryBrowsePageAndTheyAllWork(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	_, home := getBody(t, s, "/index.md", nil)
	for _, want := range []string{"[Albums](/albums)", "[Artists](/artists)", "[Genres](/genres)"} {
		if !strings.Contains(home, want) {
			t.Errorf("the home page lacks %s:\n%s", want, home)
		}
	}
	for _, l := range mdBrowsePages {
		resp, _ := getBody(t, s, l.Path, map[string]string{"Accept": "text/markdown"})
		if resp.StatusCode != http.StatusOK {
			t.Errorf("home links to %s, which answers %d", l.Path, resp.StatusCode)
		}
	}
	if len(mdBrowsePages) != 3 {
		t.Errorf("mdBrowsePages has %d entries, want 3", len(mdBrowsePages))
	}
}
