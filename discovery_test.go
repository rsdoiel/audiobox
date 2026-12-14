package audiobox

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// Phase 8: /.well-known/bonbon.json and /.well-known/toc.opml (audiobox/DR-0003
// item 4). The outline lists only pages that exist, with absolute addresses
// built from the Host the request was checked against.

type tocOutline struct {
	Text    string       `xml:"text,attr"`
	URL     string       `xml:"url,attr"`
	Outline []tocOutline `xml:"outline"`
}

type tocDoc struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr"`
	Title   string   `xml:"head>title"`
	Body    struct {
		Outline []tocOutline `xml:"outline"`
	} `xml:"body"`
}

func parseTOC(t *testing.T, body string) (tocDoc, []tocOutline) {
	t.Helper()
	var d tocDoc
	if err := xml.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("toc.opml does not parse: %v\n%s", err, body)
	}
	var flat []tocOutline
	var walk func(o []tocOutline)
	walk = func(o []tocOutline) {
		for _, x := range o {
			if x.URL != "" {
				flat = append(flat, x)
			}
			walk(x.Outline)
		}
	}
	walk(d.Body.Outline)
	return d, flat
}

// BonBon (0.6.59, index.js searchSite) loads urlSearch + "?q=" +
// encodeURIComponent(words) as it stands, with no resolving against the site:
// urlSearch must be an absolute address with no query. Checked by running
// BonBon against a real server (phase 9).
func TestBonbonJSONNamesTheSearchAsBonbonUsesIt(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	host := "localhost:" + strconv.Itoa(s.port)
	resp, body := getBody(t, s, "/.well-known/bonbon.json", map[string]string{"Host": host})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, body)
	}
	if len(got) != 1 || got["urlSearch"] != "http://"+host+"/search" {
		t.Fatalf("bonbon.json = %v, want only urlSearch http://%s/search", got, host)
	}
	// what BonBon does with it
	next := got["urlSearch"] + "?q=" + url.QueryEscape("Rock")
	resp, page := getBody(t, s, strings.TrimPrefix(next, "http://"+host), map[string]string{"Accept": "text/markdown, text/x-opml"})
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/markdown") {
		t.Errorf("BonBon's search request answers %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(page, "Hits 1 to") {
		t.Errorf("BonBon's search request found nothing:\n%s", page)
	}
}

func TestBonbonJSONFollowsTheHost(t *testing.T) {
	s := newCrossSiteServer(t, "")
	_, body := getBody(t, s, "/.well-known/bonbon.json", map[string]string{"Host": "127.0.0.1:" + strconv.Itoa(s.port)})
	if !strings.Contains(body, `"http://127.0.0.1:`+strconv.Itoa(s.port)+`/search"`) {
		t.Errorf("urlSearch does not use the request's Host:\n%s", body)
	}
}

func TestTOCListsOnlyPagesThatExist(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	host := "localhost:" + strconv.Itoa(s.port)
	resp, body := getBody(t, s, "/.well-known/toc.opml", map[string]string{"Host": host})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/x-opml") && !strings.HasPrefix(ct, "text/xml") && !strings.HasPrefix(ct, "application/xml") {
		t.Errorf("Content-Type = %q", ct)
	}
	d, flat := parseTOC(t, body)
	if d.Version != "2.0" {
		t.Errorf("opml version = %q", d.Version)
	}
	// Home is the bare address; the others are their .md addresses, which is
	// how the page is shown (Content-Location) and what a client matches to
	// step through the outline with ] and [.
	want := []string{"/"}
	for _, l := range mdBrowsePages {
		want = append(want, l.Path+".md")
	}
	if len(flat) != len(want) {
		t.Fatalf("outline has %d entries, want %d (%v):\n%s", len(flat), len(want), want, body)
	}
	for i, o := range flat {
		if o.URL != "http://"+host+want[i] {
			t.Errorf("entry %d url = %q, want http://%s%s", i, o.URL, host, want[i])
		}
		if o.Text == "" {
			t.Errorf("entry %d has no text", i)
		}
		path := strings.TrimPrefix(o.URL, "http://"+host)
		// a Markdown client sends this Accept, and the plain path must answer Markdown
		r, _ := getBody(t, s, path, map[string]string{"Accept": "text/markdown, text/x-opml"})
		if r.StatusCode != http.StatusOK || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/markdown") {
			t.Errorf("outline lists %s, which answers %d %q", path, r.StatusCode, r.Header.Get("Content-Type"))
		}
	}
}

func TestTOCFollowsTheHostAndRefusesAForeignOne(t *testing.T) {
	s := newCrossSiteServer(t, "")
	_, body := getBody(t, s, "/.well-known/toc.opml", map[string]string{"Host": "127.0.0.1:" + strconv.Itoa(s.port)})
	if !strings.Contains(body, `url="http://127.0.0.1:`+strconv.Itoa(s.port)+`/"`) {
		t.Errorf("outline does not use the request's Host:\n%s", body)
	}
	for _, p := range []string{"/.well-known/toc.opml", "/.well-known/bonbon.json"} {
		if r := s.do(t, "GET", p, map[string]string{"Host": "evil.example:" + strconv.Itoa(s.port)}); r.StatusCode != http.StatusForbidden {
			t.Errorf("GET %s with a foreign Host = %d, want 403", p, r.StatusCode)
		}
		if h := corsHeaders(s.do(t, "GET", p, map[string]string{"Origin": "https://evil.example"})); len(h) > 0 {
			t.Errorf("GET %s: CORS headers %v", p, h)
		}
		if r := s.do(t, "POST", p, nil); r.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, want 405", p, r.StatusCode)
		}
	}
}

func TestTOCTitleIsInertForAHostileName(t *testing.T) {
	s := newCrossSiteServer(t, "")
	s.col.cfg.Name = `x"><evil/> & </title>`
	_, body := getBody(t, s, "/.well-known/toc.opml", nil)
	if _, _ = parseTOC(t, body); strings.Contains(body, "<evil/>") {
		t.Errorf("name was not escaped:\n%s", body)
	}
}

// Phase 10: /api/help describes the Markdown service.
func TestAPIHelpDescribesTheMarkdownService(t *testing.T) {
	s := newCrossSiteServer(t, "")
	_, body := getBody(t, s, "/api/help", nil)
	want := []string{
		"## Markdown Web service",
		"Accept: text/markdown", "/index.md", "/search.md", "/opensearch.xml",
		"count", "startIndex", "Play all", ".m3u", "/.well-known/toc.opml", "/.well-known/bonbon.json",
		"rel=\"search\"",
	}
	for _, l := range mdBrowsePages {
		want = append(want, l.Path, l.Path+".md")
	}
	for _, p := range []string{"/album", "/artist", "/genre"} {
		want = append(want, p+".m3u")
	}
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("/api/help does not mention %q", w)
		}
	}
}

// The outline lists the curation pages under their own "Library" outline,
// after the pages, as the home page does (audiobox/PL-0003 phase 6).
func TestTOCListsDuplicatesUnderLibrary(t *testing.T) {
	s := newCrossSiteServer(t, "")
	host := "localhost:" + strconv.Itoa(s.port)
	_, body := getBody(t, s, "/.well-known/toc.opml", map[string]string{"Host": host})
	d, flat := parseTOC(t, body)
	if len(d.Body.Outline) != 2 || d.Body.Outline[0].Text != "Pages" || d.Body.Outline[1].Text != "Library" {
		t.Fatalf("top-level outlines = %+v; want Pages then Library\n%s", d.Body.Outline, body)
	}
	lib := d.Body.Outline[1].Outline
	if len(lib) != 1 || lib[0].URL != "http://"+host+"/duplicates.md" {
		t.Errorf("Library holds %+v; want only /duplicates.md", lib)
	}
	for _, o := range d.Body.Outline[0].Outline {
		if strings.Contains(o.URL, "duplicates") {
			t.Errorf("Pages still lists %s", o.URL)
		}
	}
	if last := flat[len(flat)-1]; last.URL != "http://"+host+"/duplicates.md" {
		t.Errorf("the last entry is %s, want duplicates", last.URL)
	}
}
