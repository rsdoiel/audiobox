package audiobox

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// compareJSON is the shape the comparison route answers with, written out
// here so the test does not depend on the server's Go types.
type compareJSON struct {
	A, B struct {
		Album   Album    `json:"album"`
		Tracks  int      `json:"tracks"`
		Markers []string `json:"markers"`
	}
	Class   string   `json:"class"`
	Reasons []string `json:"reasons"`
	Rows    []struct {
		Title  string `json:"title"`
		Artist string `json:"artist"`
		A      []struct {
			File     string `json:"file"`
			Size     int64  `json:"size"`
			Disc     int    `json:"disc"`
			Track    int    `json:"track"`
			Checksum string `json:"checksum"`
		} `json:"a"`
		B []struct {
			File string `json:"file"`
			Size int64  `json:"size"`
		} `json:"b"`
	} `json:"rows"`
}

func compareQuery(a, b string) string {
	return "?a=" + url.QueryEscape(a) + "&b=" + url.QueryEscape(b)
}

func TestAPICompareFondAndFondoMatchesByRecording(t *testing.T) {
	s := duplicatesServer(t)
	before := snapshot(t, s.col)
	var got compareJSON
	apiJSON(t, s, "/api/duplicates/compare"+compareQuery("Albums/Fond", "Albums/Fondo"), &got)
	if got.Class != ClassDuplicate || got.A.Album.Dir != "Albums/Fond" || got.B.Album.Dir != "Albums/Fondo" {
		t.Fatalf("class %q, a %q, b %q", got.Class, got.A.Album.Dir, got.B.Album.Dir)
	}
	if got.A.Tracks != 12 || got.B.Tracks != 11 {
		t.Errorf("tracks %d and %d; want 12 and 11", got.A.Tracks, got.B.Tracks)
	}
	// 11 recordings, each on both sides; Fafa has two files on Fond's side.
	if len(got.Rows) != 11 {
		t.Fatalf("%d rows; want 11", len(got.Rows))
	}
	for _, r := range got.Rows {
		if len(r.A) == 0 || len(r.B) == 0 {
			t.Errorf("recording %q is on one side only: %d and %d files", r.Title, len(r.A), len(r.B))
		}
		for _, f := range r.A {
			if f.Size <= 0 || f.Checksum == "" || f.File == "" {
				t.Errorf("%q: file %+v lacks a size, checksum or name", r.Title, f)
			}
		}
		if r.Title == "Fafa" && len(r.A) != 2 {
			t.Errorf("Fafa has %d files in Fond; want 2", len(r.A))
		}
	}
	if s.col != nil && snapshot(t, s.col) != before {
		t.Error("the comparison changed a row or a file")
	}
}

func TestAPICompareShowsARecordingOnlyOneSideHas(t *testing.T) {
	s := newCrossSiteServer(t, "")
	buildDuplicatesLibrary(t, s.col)
	data := tinyWAV("Vieux Farka Touré", "Fondo", "Bonus Track", "fondo")
	if err := os.WriteFile(filepath.Join(s.col.cfg.AudioDir, "Albums", "Fondo", "12 Bonus Track.wav"), data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	var got compareJSON
	apiJSON(t, s, "/api/duplicates/compare"+compareQuery("Albums/Fond", "Albums/Fondo"), &got)
	found := false
	for _, r := range got.Rows {
		if r.Title == "Bonus Track" {
			found = true
			if len(r.A) != 0 || len(r.B) != 1 {
				t.Errorf("Bonus Track: %d and %d files; want 0 and 1", len(r.A), len(r.B))
			}
		}
	}
	if !found {
		t.Errorf("no row for Bonus Track in %+v", got.Rows)
	}
}

func TestAPICompareOpensAReleasePairForInformation(t *testing.T) {
	s := duplicatesServer(t)
	var got compareJSON
	apiJSON(t, s, "/api/duplicates/compare"+compareQuery("Albums/801-Live", "Albums/801-Live-(American-Release)"), &got)
	if got.Class != ClassRelease || len(got.Rows) == 0 || len(got.A.Markers)+len(got.B.Markers) == 0 {
		t.Errorf("release pair: class %q, %d rows, markers %v %v", got.Class, len(got.Rows), got.A.Markers, got.B.Markers)
	}
}

func TestAPICompareRefusesWhatItCannotCompare(t *testing.T) {
	s := duplicatesServer(t)
	for _, c := range []struct {
		name, query string
		want        int
	}{
		{"unrelated albums", compareQuery("Albums/Fond", "Albums/Sound-and-Color"), http.StatusBadRequest},
		{"the same album", compareQuery("Albums/Fond", "Albums/Fond"), http.StatusBadRequest},
		{"an unknown album", compareQuery("Albums/Fond", "Albums/Nope"), http.StatusNotFound},
		{"no b", "?a=Albums%2FFond", http.StatusBadRequest},
		{"nothing", "", http.StatusBadRequest},
	} {
		resp, body := getBody(t, s, "/api/duplicates/compare"+c.query, nil)
		if resp.StatusCode != c.want {
			t.Errorf("%s: %d, want %d\n%s", c.name, resp.StatusCode, c.want, body)
		}
	}
}

func TestAPICompareIsReadOnlyAndBehindTheHostCheck(t *testing.T) {
	s := duplicatesServer(t)
	path := "/api/duplicates/compare" + compareQuery("Albums/Fond", "Albums/Fondo")
	if r := s.do(t, "GET", path, map[string]string{"Host": "evil.example:" + itoa(s.port)}); r.StatusCode != http.StatusForbidden {
		t.Errorf("a foreign Host = %d, want 403", r.StatusCode)
	}
	if r := s.do(t, "POST", path, nil); r.StatusCode == http.StatusOK {
		t.Error("POST answered 200; the route only reads")
	}
	if _, help := getBody(t, s, "/api/help", nil); !strings.Contains(help, "/api/duplicates/compare") {
		t.Error("/api/help does not list /api/duplicates/compare")
	}
}

func TestMDCompareIsATableWithAColumnPerAlbum(t *testing.T) {
	s := duplicatesServer(t)
	q := compareQuery("Albums/Fond", "Albums/Fondo")
	resp, page := getBody(t, s, "/duplicates/compare.md"+q, nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/markdown") {
		t.Fatalf("GET = %d %q\n%s", resp.StatusCode, resp.Header.Get("Content-Type"), page)
	}
	rows := 0
	for _, l := range strings.Split(page, "\n") {
		if strings.HasPrefix(l, "| ") && !strings.HasPrefix(l, "| ---") {
			rows++
		}
	}
	// a header and 11 recordings (the rule line starts with "|" and "-")
	if rows != 12 {
		t.Errorf("%d table rows; want 12\n%s", rows, page)
	}
	for _, want := range []string{"Fafa", "Fond", "Fondo", "duplicate"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
	// the plain address answers by Accept, and says where the Markdown is
	resp, _ = getBody(t, s, "/duplicates/compare"+q, map[string]string{"Accept": "text/markdown"})
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Location"), "/duplicates/compare.md?") {
		t.Errorf("negotiated: %d, Content-Location %q", resp.StatusCode, resp.Header.Get("Content-Location"))
	}
	for path, want := range map[string]int{
		"/duplicates/compare.md": http.StatusBadRequest,
		"/duplicates/compare.md" + compareQuery("Albums/Fond", "Albums/Nope"):            http.StatusNotFound,
		"/duplicates/compare.md" + compareQuery("Albums/Fond", "Albums/Sound-and-Color"): http.StatusBadRequest,
	} {
		if r, _ := getBody(t, s, path, nil); r.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, r.StatusCode, want)
		}
	}
	if r := s.do(t, "POST", "/duplicates/compare.md"+q, nil); r.StatusCode == http.StatusOK {
		t.Error("POST answered 200; the page only reads")
	}
	if r := s.do(t, "GET", "/duplicates/compare.md"+q, map[string]string{"Host": "evil.example:" + itoa(s.port)}); r.StatusCode != http.StatusForbidden {
		t.Errorf("a foreign Host = %d, want 403", r.StatusCode)
	}
}

// Every pair on /duplicates links to its comparison, and the link opens.
func TestMDDuplicatesLinksEachPairToItsComparison(t *testing.T) {
	s := duplicatesServer(t)
	_, page := getBody(t, s, "/duplicates.md", nil)
	n := 0
	for _, m := range anyMDLink.FindAllStringSubmatch(page, -1) {
		if !strings.HasPrefix(m[2], "/duplicates/compare") {
			continue
		}
		n++
		if r, b := getBody(t, s, m[2], nil); r.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d\n%s", m[2], r.StatusCode, b)
		}
	}
	if n != 4 {
		t.Errorf("%d comparison links; want one for each of the 4 pairs\n%s", n, page)
	}
}

func TestMDCompareTextFromTagsIsInert(t *testing.T) {
	s := newCrossSiteServer(t, "")
	bad := "](http://evil.example) {{page.title}} ![x](y) www.evil.example me@evil.example | x"
	for _, dir := range []string{"one", "two"} {
		for _, n := range []string{"a", "b"} {
			info := AudioInfo{SchemaType: "MusicRecording", Name: "Song " + n + bad, InAlbum: bad, Genre: "x",
				ContentURL: "Albums/" + dir + "/" + n + ".mp3", EncodingFormat: "audio/mpeg", Checksum: "sum" + n,
				ByArtist: []Agent{{Type: "Person", Name: bad}}}
			if _, err := s.col.Create(info); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, page := getBody(t, s, "/duplicates.md", nil)
	var link string
	for _, m := range anyMDLink.FindAllStringSubmatch(page, -1) {
		if strings.HasPrefix(m[2], "/duplicates/compare") {
			link = m[2]
		}
	}
	if link == "" {
		t.Fatalf("no comparison link on:\n%s", page)
	}
	resp, cmp := getBody(t, s, link, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d\n%s", link, resp.StatusCode, cmp)
	}
	body := strings.SplitN(cmp, "\n---\n", 2)[1]
	for _, l := range strings.Split(body, "\n") {
		if strings.Contains(stripEscaped(l), "{{") || strings.Contains(l, "](http://evil") {
			t.Errorf("a macro or a live link from a tag survives: %q", l)
		}
	}
}
