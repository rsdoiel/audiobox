package audiobox

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// anyMDLink finds every [text](/path) link, with escaped brackets in the text.
var anyMDLink = regexp.MustCompile(`\[((?:\\.|[^\]\\])*)\]\((/[^)]*)\)`)

func duplicatesServer(t *testing.T) *crossSiteServer {
	t.Helper()
	s := newCrossSiteServer(t, "")
	buildDuplicatesLibrary(t, s.col)
	if err := s.col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMDDuplicatesListsThePairsAndTheRepeats(t *testing.T) {
	s := duplicatesServer(t)
	resp, page := getBody(t, s, "/duplicates.md", nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/markdown") {
		t.Fatalf("GET /duplicates.md = %d %q\n%s", resp.StatusCode, resp.Header.Get("Content-Type"), page)
	}
	for _, want := range []string{
		"Findings 1 to 5 of 5.", // four pairs and one repeat
		"(/album?dir=Albums%2FFond)", "(/album?dir=Albums%2FFondo)",
		"duplicate", "release", "01 Fafa",
		"audiobox merge", // how to act on it
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
	// a release pair is not offered for merging
	for _, line := range strings.Split(page, "\n") {
		if strings.Contains(line, "801") && strings.Contains(line, "audiobox merge") {
			t.Errorf("a release pair is offered for merging: %q", line)
		}
	}
	// every album link on the page opens
	for _, m := range anyMDLink.FindAllStringSubmatch(page, -1) {
		if strings.HasPrefix(m[2], "/album") {
			if r, b := getBody(t, s, m[2], nil); r.StatusCode != http.StatusOK {
				t.Errorf("GET %s = %d\n%s", m[2], r.StatusCode, b)
			}
		}
	}
}

func TestMDDuplicatesNegotiatesPagesAndRefusesWrites(t *testing.T) {
	s := duplicatesServer(t)
	resp, _ := getBody(t, s, "/duplicates", map[string]string{"Accept": "text/markdown"})
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/markdown") {
		t.Errorf("GET /duplicates with Accept markdown = %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if r := s.do(t, "POST", "/duplicates.md", nil); r.StatusCode == http.StatusOK {
		t.Error("POST /duplicates.md answered 200; the page only reads")
	}
	if r := s.do(t, "GET", "/duplicates.md", map[string]string{"Host": "evil.example:" + itoa(s.port)}); r.StatusCode != http.StatusForbidden {
		t.Errorf("a foreign Host = %d, want 403", r.StatusCode)
	}
	if r, _ := getBody(t, s, "/duplicates.md?count=0", nil); r.StatusCode != http.StatusBadRequest {
		t.Errorf("count=0 = %d, want 400 like the other pages", r.StatusCode)
	}
}

func TestMDDuplicatesPages(t *testing.T) {
	s := duplicatesServer(t)
	_, p1 := getBody(t, s, "/duplicates.md?count=2", nil)
	if !strings.Contains(p1, "Findings 1 to 2 of 5.") || !strings.Contains(p1, "Next") {
		t.Errorf("first page:\n%s", p1)
	}
	_, p3 := getBody(t, s, "/duplicates.md?count=2&startIndex=5", nil)
	if !strings.Contains(p3, "Findings 5 to 5 of 5.") || strings.Contains(p3, "Next") {
		t.Errorf("last page:\n%s", p3)
	}
}

func TestMDDuplicatesEmptyLibraryAndHome(t *testing.T) {
	s := newCrossSiteServer(t, "")
	_, page := getBody(t, s, "/duplicates.md", nil)
	if !strings.Contains(page, "No findings") {
		t.Errorf("an empty library:\n%s", page)
	}
	_, home := getBody(t, s, "/index.md", nil)
	if !strings.Contains(home, "[Duplicates](/duplicates)") {
		t.Errorf("the home page does not link to the duplicates page:\n%s", home)
	}
}

func TestMDDuplicatesTextFromTagsIsInert(t *testing.T) {
	s := newCrossSiteServer(t, "")
	bad := "](http://evil.example) {{page.title}} ![x](y) www.evil.example me@evil.example"
	for _, dir := range []string{"one", "two"} {
		for _, n := range []string{"a", "b"} {
			info := AudioInfo{SchemaType: "MusicRecording", Name: "Song " + n, InAlbum: bad, Genre: "x",
				ContentURL: bad + " " + dir + "/" + n + ".mp3", EncodingFormat: "audio/mpeg", Checksum: "sum" + n,
				ByArtist: []Agent{{Type: "Person", Name: bad}}}
			if _, err := s.col.Create(info); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, page := getBody(t, s, "/duplicates.md", nil)
	body := strings.SplitN(page, "\n---\n", 2)[1]
	for _, l := range strings.Split(body, "\n") {
		if strings.Contains(stripEscaped(l), "{{") || strings.Contains(l, "](http://evil") {
			t.Errorf("a macro or a live link from a tag survives: %q", l)
		}
	}
	for _, m := range anyMDLink.FindAllStringSubmatch(page, -1) {
		assertInert(t, "link text", m[1])
		if strings.ContainsAny(m[2], " ()<>\"") {
			t.Errorf("link target %q is not percent-encoded", m[2])
		}
	}
}

func TestFindersHonourExcludedFolders(t *testing.T) {
	s := duplicatesServer(t)
	s.col.cfg.ExcludedFolders = []string{"Albums/Fond"}
	rep, err := s.col.FindDuplicates()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rep.Pairs {
		if p.A.Dir == "Albums/Fond" || p.B.Dir == "Albums/Fond" {
			t.Errorf("an excluded album is in a pair: %+v", p)
		}
	}
	if len(rep.Repeats) != 0 {
		t.Errorf("a repeat inside an excluded album is reported: %+v", rep.Repeats)
	}
}
