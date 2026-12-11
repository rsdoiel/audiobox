package audiobox

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Phase 7: .m3u playlists. A search, an album, an artist and a genre each have
// a playlist of all their tracks (not one page of them), with absolute URLs
// built from the Host the request was checked against, and every page has a
// Play all link to it.

type m3uEntry struct{ Info, URL string }

// parseM3U reads an extended playlist and fails on anything but a header,
// #EXTINF lines each followed by one URL line.
func parseM3U(t *testing.T, body string) []m3uEntry {
	t.Helper()
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if lines[0] != "#EXTM3U" {
		t.Fatalf("first line = %q, want #EXTM3U\n%s", lines[0], body)
	}
	var out []m3uEntry
	for i := 1; i < len(lines); i += 2 {
		if !strings.HasPrefix(lines[i], "#EXTINF:") || i+1 >= len(lines) || strings.HasPrefix(lines[i+1], "#") || lines[i+1] == "" {
			t.Fatalf("line %d is not an #EXTINF line followed by a URL:\n%s", i+1, body)
		}
		out = append(out, m3uEntry{Info: lines[i], URL: lines[i+1]})
	}
	return out
}

func m3uIDs(es []m3uEntry) []string {
	var ids []string
	for _, e := range es {
		ids = append(ids, e.URL[strings.LastIndex(e.URL, "/")+1:])
	}
	return ids
}

func TestPlaylistsEqualThePagesTracks(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	for _, tc := range []struct{ page, list string }{
		{"/search.md?q=Song", "/search.m3u?q=Song"},
		{"/album.md?dir=album-a", "/album.m3u?dir=album-a"},
		{"/genre.md?name=Rock", "/genre.m3u?name=Rock"},
	} {
		_, page := getBody(t, s, tc.page+"&count=100", nil)
		if !strings.Contains(tc.page, "?") {
			t.Fatal("bad case")
		}
		resp, body := getBody(t, s, tc.list, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d\n%s", tc.list, resp.StatusCode, body)
		}
		got, want := m3uIDs(parseM3U(t, body)), pageIDs(page)
		if len(want) == 0 || !sameStrings(got, want) {
			t.Errorf("%s: playlist %v, page %v", tc.list, got, want)
		}
	}
	// An artist's playlist is every track of the artist, album by album in track order.
	_, body := getBody(t, s, "/artist.m3u?name=Band%20A", nil)
	got := m3uIDs(parseM3U(t, body))
	ids := idsOfAPI(t, s, "/api/tracks?artist=Band%20A")
	if len(got) != 3 || len(ids) != 3 {
		t.Fatalf("Band A: playlist %v, player %v", got, ids)
	}
	var wantOrder []string
	for _, n := range []string{"Song A1", "Song A2", "Song B2"} {
		var all []AudioInfo
		apiJSON(t, s, "/api/search?q="+url.QueryEscape(`"`+n+`"`), &all)
		if len(all) != 1 {
			t.Fatalf("%s: %d hits", n, len(all))
		}
		wantOrder = append(wantOrder, all[0].ID)
	}
	if !sameStrings(got, wantOrder) {
		t.Errorf("Band A playlist order = %v, want album-a track order then album-b %v", got, wantOrder)
	}
}

func TestPlaylistIsNotLimitedToOnePage(t *testing.T) {
	s := newCrossSiteServer(t, "")
	for i := 0; i < 7; i++ {
		info := sampleInfo("pl" + strconv.Itoa(i))
		info.Name = "Listed song " + strconv.Itoa(i)
		info.ContentURL = testMusicDir + "/listed" + strconv.Itoa(i) + ".mp3"
		if _, err := s.col.Create(info); err != nil {
			t.Fatal(err)
		}
	}
	_, page := getBody(t, s, "/search.md?q=Listed&count=3", nil)
	_, body := getBody(t, s, "/search.m3u?q=Listed", nil)
	if len(pageIDs(page)) != 3 || len(parseM3U(t, body)) != 7 {
		t.Errorf("page has %d tracks, playlist has %d, want 3 and 7", len(pageIDs(page)), len(parseM3U(t, body)))
	}
}

func TestPlaylistFormat(t *testing.T) {
	s := newCrossSiteServer(t, "")
	ids := searchFixture(t, s.col)
	resp, body := getBody(t, s, "/search.m3u?q=Bach", nil)
	if ct := resp.Header.Get("Content-Type"); ct != "audio/x-mpegurl; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("no nosniff")
	}
	if h := corsHeaders(resp); len(h) > 0 {
		t.Errorf("CORS headers: %v", h)
	}
	es := parseM3U(t, body)
	host := s.srv.Listener.Addr().String()
	want := map[string]m3uEntry{
		ids["Goldberg Variations"]:   {Info: "#EXTINF:225,Glenn Gould - Goldberg Variations"},
		ids["Well-Tempered Clavier"]: {Info: "#EXTINF:3723,Glenn Gould - Well-Tempered Clavier"},
	}
	if len(es) != 2 {
		t.Fatalf("%d entries:\n%s", len(es), body)
	}
	for _, e := range es {
		id := e.URL[strings.LastIndex(e.URL, "/")+1:]
		w, ok := want[id]
		if !ok || e.Info != w.Info {
			t.Errorf("entry for %s: %q, want %q", id, e.Info, w.Info)
		}
		if e.URL != "http://"+host+"/api/audio/"+id {
			t.Errorf("URL = %q, want an absolute one built from the Host", e.URL)
		}
	}
	// no known length: -1; no artist: just the title
	info := AudioInfo{SchemaType: "MusicRecording", Name: "Bare", ContentURL: "bare.mp3", EncodingFormat: "audio/mpeg"}
	if _, err := s.col.Create(info); err != nil {
		t.Fatal(err)
	}
	_, bare := getBody(t, s, "/search.m3u?q=Bare", nil)
	if e := parseM3U(t, bare); len(e) != 1 || e[0].Info != "#EXTINF:-1,Bare" {
		t.Errorf("a track with no length or artist: %v", e)
	}
	// HEAD answers the headers
	if h := s.do(t, "HEAD", "/search.m3u?q=Bach", nil); h.StatusCode != http.StatusOK || h.Header.Get("Content-Type") != "audio/x-mpegurl; charset=utf-8" {
		t.Errorf("HEAD = %d %q", h.StatusCode, h.Header.Get("Content-Type"))
	}
	// no hits: an empty, valid playlist
	if r, b := getBody(t, s, "/search.m3u?q=zzzznothing", nil); r.StatusCode != http.StatusOK || strings.TrimSpace(b) != "#EXTM3U" {
		t.Errorf("no hits = %d %q, want 200 and a header only", r.StatusCode, b)
	}
}

func TestPlaylistURLsFollowTheHostTheRequestUsed(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	host := "localhost:" + strconv.Itoa(s.port)
	_, body := getBody(t, s, "/genre.m3u?name=Rock", map[string]string{"Host": host})
	for _, e := range parseM3U(t, body) {
		if !strings.HasPrefix(e.URL, "http://"+host+"/api/audio/") {
			t.Errorf("URL %q does not use the Host %q", e.URL, host)
		}
	}
	// a Host the server does not accept never gets as far as a playlist
	if r := s.do(t, "GET", "/genre.m3u?name=Rock", map[string]string{"Host": "evil.example:" + strconv.Itoa(s.port)}); r.StatusCode != http.StatusForbidden {
		t.Errorf("foreign Host = %d, want 403", r.StatusCode)
	}
}

func TestPlaylistTextCannotBreakTheFormat(t *testing.T) {
	s := newCrossSiteServer(t, "")
	info := AudioInfo{SchemaType: "MusicRecording", Name: "x\n#EXTINF:1,evil\nhttp://evil.example/steal.mp3\r\n\x1b[31m", InAlbum: "A", Genre: "Hostile",
		ContentURL: "hostile/01.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: "Me\nhttp://evil.example/2"}}}
	id, err := s.col.Create(info)
	if err != nil {
		t.Fatal(err)
	}
	_, body := getBody(t, s, "/genre.m3u?name=Hostile", nil)
	es := parseM3U(t, body)
	if len(es) != 1 || strings.Count(body, "\n") != 3 || strings.Contains(body, "\x1b") || strings.Contains(body, "\r") {
		t.Fatalf("the format was broken:\n%q", body)
	}
	if !strings.HasSuffix(es[0].URL, "/api/audio/"+id) {
		t.Errorf("URL = %q", es[0].URL)
	}
}

func TestPlaylistAppliesExcludedFoldersAndRefusesWhatItShould(t *testing.T) {
	s := newCrossSiteServer(t, "")
	ids := browseFixture(t, s.col)
	s.col.cfg.ExcludedFolders = []string{"album-c"}
	_, body := getBody(t, s, "/genre.m3u?name=Rock", nil)
	for _, id := range m3uIDs(parseM3U(t, body)) {
		if id == ids["Song C1"] {
			t.Errorf("an excluded track is in the playlist")
		}
	}
	_, sbody := getBody(t, s, "/search.m3u?q=Song", nil)
	if sids := m3uIDs(parseM3U(t, sbody)); len(sids) != 4 {
		t.Errorf("search playlist has %d tracks, want the 4 outside album-c", len(sids))
	} else {
		for _, id := range sids {
			if id == ids["Song C1"] {
				t.Errorf("an excluded track is in the search playlist")
			}
		}
	}
	if r := s.do(t, "GET", "/album.m3u?dir=album-c", nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("an excluded album = %d, want 404", r.StatusCode)
	}
	for _, p := range []string{"/album.m3u?dir=nope-zzz", "/artist.m3u?name=Nobody-zzz", "/genre.m3u?name=Nothing-zzz"} {
		r, b := getBody(t, s, p, nil)
		if r.StatusCode != http.StatusNotFound || strings.Contains(b, "zzz") {
			t.Errorf("GET %s = %d %q, want 404 that does not repeat the name", p, r.StatusCode, b)
		}
	}
	for _, p := range []string{"/search.m3u", "/search.m3u?q=", "/search.m3u?q=a&q=b", "/search.m3u?q=a&count=1", "/search.m3u?q=a&startIndex=2",
		"/album.m3u", "/artist.m3u?name=", "/genre.m3u?name=Rock&foo=1", "/genre.m3u?name=Rock&count=5"} {
		if r := s.do(t, "GET", p, nil); r.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", p, r.StatusCode)
		}
	}
	for _, p := range []string{"/search.m3u?q=a", "/album.m3u?dir=album-a", "/artist.m3u?name=Band%20A", "/genre.m3u?name=Rock"} {
		for _, m := range []string{"POST", "PUT", "DELETE"} {
			if r := s.do(t, m, p, nil); r.StatusCode != http.StatusMethodNotAllowed || r.Header.Get("Allow") != "GET, HEAD" {
				t.Errorf("%s %s = %d Allow %q", m, p, r.StatusCode, r.Header.Get("Allow"))
			}
		}
		if s.do(t, "GET", p, nil).Header.Get("Link") == "" {
			t.Errorf("GET %s has no Link header", p)
		}
	}
}

var playAll = regexp.MustCompile(`\[Play all\]\(([^)]*)\)`)

func TestEveryTrackPageHasPlayAllAndTheLinkWorks(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	for _, tc := range []struct{ page, link string }{
		{"/search.md?q=Song", "/search.m3u?q=Song"},
		{"/album.md?dir=album-a", "/album.m3u?dir=album-a"},
		{"/artist.md?name=Band%20A", "/artist.m3u?name=Band+A"},
		{"/artist.md?name=Band%20L", "/artist.m3u?name=Band+L"},
		{"/genre.md?name=Rock", "/genre.m3u?name=Rock"},
		{"/genre.md?name=Alternative%20Rock", "/genre.m3u?name=Alternative+Rock"},
	} {
		_, page := getBody(t, s, tc.page, nil)
		m := playAll.FindAllStringSubmatch(page, -1)
		if len(m) != 1 || m[0][1] != tc.link {
			t.Errorf("%s: Play all links %v, want exactly %q\n%s", tc.page, m, tc.link, page)
			continue
		}
		if r, b := getBody(t, s, m[0][1], nil); r.StatusCode != http.StatusOK || len(parseM3U(t, b)) == 0 {
			t.Errorf("following %s = %d", m[0][1], r.StatusCode)
		}
	}
	// the link is on every page of a paged result, and never carries the page's position
	_, p2 := getBody(t, s, "/genre.md?name=Rock&count=1&startIndex=2", nil)
	if m := playAll.FindStringSubmatch(p2); m == nil || m[1] != "/genre.m3u?name=Rock" {
		t.Errorf("page 2 Play all = %v", m)
	}
	// and nowhere there is nothing to play
	for _, p := range []string{"/albums.md", "/artists.md", "/genres.md", "/index.md", "/search.md?q=zzzznothing", "/search.md?q=Song&startIndex=99", "/genre.md?name=Rock&startIndex=99"} {
		if _, page := getBody(t, s, p, nil); playAll.MatchString(page) {
			t.Errorf("%s has a Play all link:\n%s", p, page)
		}
	}
}

func TestPlayAllLinkIsInertForHostileNames(t *testing.T) {
	s := newCrossSiteServer(t, "")
	bad := ") ![x](http://evil.example) {{page.title}} \"<b>"
	info := AudioInfo{SchemaType: "MusicRecording", Name: "t", InAlbum: bad, Genre: bad, ContentURL: "d (1) & x/01.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: bad}}}
	if _, err := s.col.Create(info); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/genre.md?name=" + url.QueryEscape(bad), "/artist.md?name=" + url.QueryEscape(bad), "/search.md?q=" + url.QueryEscape("t"), "/album.md?dir=" + url.QueryEscape("d (1) & x")} {
		_, page := getBody(t, s, p, nil)
		m := playAll.FindStringSubmatch(page)
		if m == nil || strings.ContainsAny(m[1], " <>\"{}") || strings.Contains(m[1], "evil") && !strings.Contains(m[1], "%") {
			t.Errorf("%s: Play all link %v is not safe", p, m)
			continue
		}
		if r, _ := getBody(t, s, m[1], nil); r.StatusCode != http.StatusOK {
			t.Errorf("following %s = %d", m[1], r.StatusCode)
		}
	}
}

func TestArtistPlaylistPlaysAnAlbumInDiscAndTrackOrder(t *testing.T) {
	s := newCrossSiteServer(t, "")
	ids := map[string]string{}
	// created out of order, so the order of the playlist is the sort's, not the database's
	for _, x := range []struct {
		name        string
		disc, track int
	}{{"D second disc", 2, 1}, {"D track 3", 1, 3}, {"D track 1", 1, 1}, {"D track 2", 1, 2}} {
		info := AudioInfo{SchemaType: "MusicRecording", Name: x.name, InAlbum: "Album D", ContentURL: "album-d/" + strings.ReplaceAll(x.name, " ", "-") + ".mp3",
			EncodingFormat: "audio/mpeg", DiscNumber: x.disc, TrackNumber: x.track, ByArtist: []Agent{{Type: "Person", Name: "Band D"}}}
		id, err := s.col.Create(info)
		if err != nil {
			t.Fatal(err)
		}
		ids[x.name] = id
	}
	_, body := getBody(t, s, "/artist.m3u?name=Band%20D", nil)
	want := []string{ids["D track 1"], ids["D track 2"], ids["D track 3"], ids["D second disc"]}
	if got := m3uIDs(parseM3U(t, body)); !sameStrings(got, want) {
		t.Errorf("playlist order = %v, want disc 1 tracks 1 to 3, then disc 2 %v", got, want)
	}
}
