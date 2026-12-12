package audiobox

import (
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Phase 5 of the plan: /search.md, the Link header that advertises it and
// /opensearch.xml, which describes it. The pages are Markdown; the hits are
// the same as /api/search's, in the same order.

var mdAudioLink = regexp.MustCompile(`\(/api/audio/([^)]+)\)`)

func pageIDs(page string) []string {
	var ids []string
	for _, m := range mdAudioLink.FindAllStringSubmatch(page, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

func getBody(t *testing.T, s *crossSiteServer, path string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	resp := s.do(t, "GET", path, hdr)
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

// searchFixture fills the collection with the tracks the existing search test
// uses and returns their IDs by name.
func searchFixture(t *testing.T, col *Collection) map[string]string {
	t.Helper()
	infos := []AudioInfo{
		{SchemaType: "MusicRecording", Name: "Goldberg Variations", InAlbum: "Bach: Keyboard Works", Genre: "Baroque", Duration: "PT3M45S",
			ContentURL: testMusicDir + "/goldberg.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: "Glenn Gould"}}},
		{SchemaType: "MusicRecording", Name: "Well-Tempered Clavier", InAlbum: "Bach: Keyboard Works", Genre: "Baroque", Duration: "PT1H2M3S",
			ContentURL: testMusicDir + "/wtc.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: "Glenn Gould"}}},
		{SchemaType: "MusicRecording", Name: "Moonlight Sonata", InAlbum: "Beethoven: Piano Sonatas", Genre: "Classical",
			ContentURL: testMusicDir + "/moonlight.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: "Daniel Barenboim"}}},
		{SchemaType: "MusicRecording", Name: "Infinity", InAlbum: "Infinity Recordings Vol. 1", Genre: "Folk",
			ContentURL: testMusicDir + "/infinity.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Organization", Name: "Folkways Ensemble"}}},
		{SchemaType: "MusicRecording", Name: "Ambassel", InAlbum: "On A Day Like This", Genre: "World",
			ContentURL: testMusicDir + "/ambassel.mp3", EncodingFormat: "audio/mpeg", ByArtist: []Agent{{Type: "Person", Name: "Meklit"}}},
	}
	ids := map[string]string{}
	for _, info := range infos {
		id, err := col.Create(info)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		ids[info.Name] = id
	}
	return ids
}

func TestMDSearchGivesTheSameHitsAsTheAPI(t *testing.T) {
	s := newCrossSiteServer(t, "")
	searchFixture(t, s.col)
	for _, q := range []string{"Bach", "Gould", "Goldberg", "artist:Gould", "genre:Baroque", "artist:Gould genre:Baroque", `album:"Bach: Keyboard Works"`, "/Goldberg/", "Infinity", "zzzznothing"} {
		want, err := s.col.SearchAudioFiles(q)
		if err != nil {
			t.Fatalf("SearchAudioFiles(%q): %v", q, err)
		}
		resp, page := getBody(t, s, "/search.md?q="+url.QueryEscape(q), nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /search.md?q=%s = %d\n%s", q, resp.StatusCode, page)
		}
		got := pageIDs(page)
		if len(got) != len(want) {
			t.Errorf("q=%q: page lists %d hits, /api/search finds %d\n%s", q, len(got), len(want), page)
			continue
		}
		for i := range want {
			if got[i] != want[i].ID {
				t.Errorf("q=%q: hit %d is %s, want %s (the API's order)", q, i+1, got[i], want[i].ID)
			}
		}
		if len(want) == 0 && !strings.Contains(page, "No hits") {
			t.Errorf("q=%q: no hits, but the page does not say so:\n%s", q, page)
		}
	}
}

func TestMDSearchPageShape(t *testing.T) {
	s := newCrossSiteServer(t, "")
	ids := searchFixture(t, s.col)
	resp, page := getBody(t, s, "/search.md?q=Gould", nil)
	if ct := resp.Header.Get("Content-Type"); ct != "text/markdown; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	for _, want := range []string{
		"---\ntitle: \"Search: Gould\"\n",
		`description: "Hits 1 to 2 of 2"`,
		"# Search: Gould",
		"Hits 1 to 2 of 2.",
		"[Goldberg Variations](/api/audio/" + ids["Goldberg Variations"] + ") — Glenn Gould · Bach: Keyboard Works · 3:45",
		"[Well-Tempered Clavier](/api/audio/" + ids["Well-Tempered Clavier"] + ") — Glenn Gould · Bach: Keyboard Works · 1:02:03",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "[Previous]") || strings.Contains(page, "[Next]") {
		t.Errorf("a one-page result has paging links:\n%s", page)
	}
}

func TestMDSearchPaging(t *testing.T) {
	s := newCrossSiteServer(t, "")
	for i := 0; i < 7; i++ {
		info := sampleInfo("pg" + strconv.Itoa(i))
		info.Name = "Paged song " + strconv.Itoa(i)
		info.ContentURL = testMusicDir + "/paged" + strconv.Itoa(i) + ".mp3"
		if _, err := s.col.Create(info); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	link := regexp.MustCompile(`\[(Previous|Next)\]\(([^)]*)\)`)
	linksOf := func(page string) map[string]string {
		m := map[string]string{}
		for _, x := range link.FindAllStringSubmatch(page, -1) {
			m[x[1]] = x[2]
		}
		return m
	}

	_, p1 := getBody(t, s, "/search.md?q=Paged&count=3", nil)
	if !strings.Contains(p1, "Hits 1 to 3 of 7.") || len(pageIDs(p1)) != 3 || !strings.Contains(p1, "\n1. [") {
		t.Errorf("page 1 wrong:\n%s", p1)
	}
	l1 := linksOf(p1)
	if l1["Previous"] != "" || l1["Next"] != "?q=Paged&count=3&startIndex=4" {
		t.Errorf("page 1 links = %v, want only Next ?q=Paged&count=3&startIndex=4", l1)
	}

	_, p2 := getBody(t, s, "/search.md"+l1["Next"], nil)
	if !strings.Contains(p2, "Hits 4 to 6 of 7.") || !strings.Contains(p2, "\n4. [") {
		t.Errorf("page 2 wrong (numbering continues from the start index):\n%s", p2)
	}
	l2 := linksOf(p2)
	if l2["Previous"] != "?q=Paged&count=3&startIndex=1" || l2["Next"] != "?q=Paged&count=3&startIndex=7" {
		t.Errorf("page 2 links = %v", l2)
	}

	_, p3 := getBody(t, s, "/search.md"+l2["Next"], nil)
	if !strings.Contains(p3, "Hits 7 to 7 of 7.") || len(pageIDs(p3)) != 1 {
		t.Errorf("page 3 wrong:\n%s", p3)
	}
	if l3 := linksOf(p3); l3["Next"] != "" || l3["Previous"] != "?q=Paged&count=3&startIndex=4" {
		t.Errorf("page 3 links = %v", l3)
	}

	resp, past := getBody(t, s, "/search.md?q=Paged&count=3&startIndex=50", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(past, "only 7") || len(pageIDs(past)) != 0 {
		t.Errorf("startIndex past the end: %d\n%s", resp.StatusCode, past)
	}
	if l := linksOf(past); l["Previous"] != "?q=Paged&count=3&startIndex=1" {
		t.Errorf("past the end should link back to the first page, got %v", l)
	}

	// the query is percent-encoded in links, so a client can follow them
	_, pe := getBody(t, s, "/search.md?q="+url.QueryEscape("Paged song")+"&count=1", nil)
	if len(linksOf(pe)) == 0 {
		t.Fatalf("no paging links to check:\n%s", pe)
	}
	for _, l := range linksOf(pe) {
		if !strings.Contains(l, "q=Paged%20song&") && !strings.Contains(l, "q=Paged+song&") {
			t.Errorf("link %q does not carry the encoded query", l)
		}
		if strings.ContainsAny(l, " ()") {
			t.Errorf("link %q is not percent-encoded", l)
		}
	}
}

func TestMDSearchRefusesBadParameters(t *testing.T) {
	s := newCrossSiteServer(t, "")
	searchFixture(t, s.col)
	long := strings.Repeat("a", 1025)
	cases := []struct{ path, names string }{
		{"/search.md", "q"},
		{"/search.md?q=", "q"},
		{"/search.md?q=a&q=b", "q"},
		{"/search.md?q=" + long, "q"},
		{"/search.md?q=a&count=0", "count"},
		{"/search.md?q=a&count=101", "count"},
		{"/search.md?q=a&count=abc", "count"},
		{"/search.md?q=a&count=1&count=2", "count"},
		{"/search.md?q=a&startIndex=0", "startIndex"},
		{"/search.md?q=a&startIndex=-3", "startIndex"},
		{"/search.md?q=a&startIndex=x", "startIndex"},
		{"/search.md?q=a&foo=1", "foo"},
		{"/search.md?q=a&%5Bevil%5D=1", "[evil]"},
	}
	for _, tc := range cases {
		resp, page := getBody(t, s, tc.path, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", cut(tc.path), resp.StatusCode)
			continue
		}
		if resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
			t.Errorf("GET %s: Content-Type %q", cut(tc.path), resp.Header.Get("Content-Type"))
		}
		if !strings.Contains(stripEscaped(page), strings.NewReplacer("[", "¤", "]", "¤").Replace(tc.names)) && !strings.Contains(page, tc.names) {
			t.Errorf("GET %s: the 400 page does not name %q:\n%s", cut(tc.path), tc.names, page)
		}
		if resp.Header.Get("Link") == "" {
			t.Errorf("GET %s: the 400 has no Link header", cut(tc.path))
		}
		if tc.path == "/search.md?q=a&q=b" && !strings.Contains(page, "more than once") {
			t.Errorf("a repeated q should be refused as repeated:\n%s", page)
		}
		if strings.Contains(page, long) {
			t.Errorf("GET %s: the 400 page repeats the long query", cut(tc.path))
		}
	}
	// a count at the limits is fine
	for _, p := range []string{"/search.md?q=Bach&count=1", "/search.md?q=Bach&count=100", "/search.md?q=Bach&startIndex=1"} {
		if resp, _ := getBody(t, s, p, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", p, resp.StatusCode)
		}
	}
	// a query the search cannot read is a 400 as it is for /api/search
	if resp, page := getBody(t, s, "/search.md?q="+url.QueryEscape("/(unclosed/"), nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a bad regular expression = %d, want 400\n%s", resp.StatusCode, page)
	}
}

func cut(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}

func TestMDSearchTextFromTagsIsInert(t *testing.T) {
	s := newCrossSiteServer(t, "")
	info := AudioInfo{SchemaType: "MusicRecording", Name: "](http://evil.example) {{page.title}}", InAlbum: "![x](y) www.evil.example",
		Genre: "Hostile", ContentURL: testMusicDir + "/hostile.mp3", EncodingFormat: "audio/mpeg",
		ByArtist: []Agent{{Type: "Person", Name: "me@evil.example <b>x</b>\x1b[31m"}}}
	if _, err := s.col.Create(info); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, page := getBody(t, s, "/search.md?q=genre:Hostile", nil)
	var line string
	for _, l := range strings.Split(page, "\n") {
		if strings.HasPrefix(l, "1. [") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("no hit line:\n%s", page)
	}
	m := regexp.MustCompile(`^1\. \[(.*)\]\(/api/audio/[^)]+\) — (.*)$`).FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("hit line has an unexpected shape: %q", line)
	}
	assertInert(t, "title", m[1])
	for _, part := range strings.Split(m[2], " · ") {
		assertInert(t, "artist/album", part)
	}
	// the heading carries the query: also inert
	_, hp := getBody(t, s, "/search.md?q="+url.QueryEscape("]( {{page.title}} <b>"), nil)
	heading := strings.SplitN(strings.SplitN(hp, "\n# ", 2)[1], "\n", 2)[0]
	assertInert(t, "query heading", heading)
	// the front matter holds the title as quoted data; the page below it is what a reader renders
	body := strings.SplitN(hp, "\n---\n", 2)[1]
	for _, l := range strings.Split(body, "\n") {
		if strings.Contains(stripEscaped(l), "{{") {
			t.Errorf("a page macro survives: %q", l)
		}
	}
}

func TestMDSearchAppliesExcludedFolders(t *testing.T) {
	s := newCrossSiteServer(t, "")
	in := sampleInfo("in")
	in.Name = "Kept song"
	in.ContentURL = "Music/Kept/in.mp3"
	out := sampleInfo("out")
	out.Name = "Seasonal song"
	out.ContentURL = "Music/Seasonal/out.mp3"
	for _, i := range []AudioInfo{in, out} {
		if _, err := s.col.Create(i); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	_, all := getBody(t, s, "/search.md?q=song", nil)
	if len(pageIDs(all)) != 2 {
		t.Fatalf("before excluding: %d hits, want 2\n%s", len(pageIDs(all)), all)
	}
	s.col.cfg.ExcludedFolders = []string{"Music/Seasonal"}
	_, some := getBody(t, s, "/search.md?q=song", nil)
	if ids := pageIDs(some); len(ids) != 1 || !strings.Contains(some, "Kept song") || strings.Contains(some, "Seasonal song") || !strings.Contains(some, "Hits 1 to 1 of 1.") {
		t.Errorf("after excluding Music/Seasonal:\n%s", some)
	}
}

func TestMDLinkHeaderOnEveryResponse(t *testing.T) {
	s := newCrossSiteServer(t, "")
	s.col.cfg.Name = `My "music" \ box` + "\r\nX-Injected: 1"
	want := `</opensearch.xml>; rel="search"; type="application/opensearchdescription+xml"; title="My 'music' / box X-Injected: 1"`
	for _, tc := range []struct{ method, path string }{
		{"GET", "/"}, {"HEAD", "/"}, {"GET", "/index.md"}, {"HEAD", "/index.md"}, {"GET", "/search.md?q=a"}, {"GET", "/search.md"}, {"GET", "/search?q=a"}, {"POST", "/index.md"}, {"GET", "/opensearch.xml"},
	} {
		resp := s.do(t, tc.method, tc.path, nil)
		if got := resp.Header.Get("Link"); got != want {
			t.Errorf("%s %s: Link = %q, want %q", tc.method, tc.path, got, want)
		}
		if resp.Header.Get("X-Injected") != "" {
			t.Errorf("%s %s: the collection name injected a header", tc.method, tc.path)
		}
	}
	s.col.cfg.Name = "日本語の音楽"
	resp := s.do(t, "GET", "/index.md", nil)
	for _, r := range resp.Header.Get("Link") {
		if r > 126 {
			t.Errorf("Link header has a non-ASCII character: %q", resp.Header.Get("Link"))
			break
		}
	}
}

type openSearchDescription struct {
	XMLName     xml.Name `xml:"OpenSearchDescription"`
	ShortName   string   `xml:"ShortName"`
	LongName    string   `xml:"LongName"`
	Description string   `xml:"Description"`
	URLs        []struct {
		Type     string `xml:"type,attr"`
		Template string `xml:"template,attr"`
	} `xml:"Url"`
}

func TestOpenSearchDescriptionAndAClientUsingIt(t *testing.T) {
	s := newCrossSiteServer(t, "")
	ids := searchFixture(t, s.col)
	s.col.cfg.Name = `Bach & "Sons" <b>a very long collection name</b>`

	// A client starts from any Markdown page's Link header ...
	home := s.do(t, "HEAD", "/index.md", nil)
	m := regexp.MustCompile(`^<([^>]+)>; rel="search"; type="application/opensearchdescription\+xml"`).FindStringSubmatch(home.Header.Get("Link"))
	if m == nil {
		t.Fatalf("no usable Link header: %q", home.Header.Get("Link"))
	}
	// ... fetches the description it names ...
	resp, body := getBody(t, s, m[1], nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/opensearchdescription+xml") {
		t.Fatalf("GET %s = %d %q", m[1], resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var d openSearchDescription
	if err := xml.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("the description is not XML: %v\n%s", err, body)
	}
	if d.XMLName.Space != "http://a9.com/-/spec/opensearch/1.1/" {
		t.Errorf("namespace = %q", d.XMLName.Space)
	}
	if n := len([]rune(d.ShortName)); n == 0 || n > 16 {
		t.Errorf("ShortName %q has %d characters, want 1 to 16", d.ShortName, n)
	}
	if d.Description == "" || d.LongName == "" {
		t.Errorf("description or long name empty: %+v", d)
	}
	var tmpl string
	for _, u := range d.URLs {
		if u.Type == "text/markdown" {
			tmpl = u.Template
		}
	}
	want := "http://" + s.srv.Listener.Addr().String() + "/search?q={searchTerms}&count={count?}&startIndex={startIndex?}"
	if tmpl != want {
		t.Fatalf("template = %q, want %q", tmpl, want)
	}
	// ... and builds a search from its text/markdown template.
	built := strings.NewReplacer("{searchTerms}", url.QueryEscape("artist:Gould genre:Baroque"), "&count={count?}", "", "&startIndex={startIndex?}", "").Replace(tmpl)
	resp, page := getBody(t, s, strings.TrimPrefix(built, "http://"+s.srv.Listener.Addr().String()), nil)
	got := pageIDs(page)
	if resp.StatusCode != http.StatusOK || len(got) != 2 || got[0] != ids["Goldberg Variations"] && got[0] != ids["Well-Tempered Clavier"] {
		t.Errorf("the built search gave %d %v\n%s", resp.StatusCode, got, page)
	}
	// optional parameters, filled in, work too
	filled := strings.NewReplacer("{searchTerms}", "Bach", "{count?}", "1", "{startIndex?}", "2").Replace(tmpl)
	if r, p := getBody(t, s, strings.TrimPrefix(filled, "http://"+s.srv.Listener.Addr().String()), nil); r.StatusCode != http.StatusOK || !strings.Contains(p, "Hits 2 to 2 of 2.") {
		t.Errorf("the filled template gave %d\n%s", r.StatusCode, p)
	}
}

func TestOpenSearchDescriptionRules(t *testing.T) {
	s := newCrossSiteServer(t, "")
	if resp := s.do(t, "GET", "/opensearch.xml", map[string]string{"Host": "evil.example:" + strconv.Itoa(s.port)}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("a foreign Host got %d, want 403", resp.StatusCode)
	}
	resp := s.do(t, "GET", "/opensearch.xml", map[string]string{"Origin": "https://evil.example"})
	if h := corsHeaders(resp); len(h) > 0 {
		t.Errorf("CORS headers on /opensearch.xml: %v", h)
	}
	// the template names the address the client used, here the machine's name while sharing
	s.ss.mu.Lock()
	s.ss.sharing = true
	s.ss.mu.Unlock()
	names := machineHostNames()
	if len(names) > 0 {
		host := names[len(names)-1] + ":" + strconv.Itoa(s.port)
		_, body := getBody(t, s, "/opensearch.xml", map[string]string{"Host": host})
		if !strings.Contains(body, "http://"+host+"/search?q={searchTerms}") {
			t.Errorf("the template does not name the client's own Host %q:\n%s", host, body)
		}
	}
	if resp := s.do(t, "POST", "/opensearch.xml", map[string]string{"Origin": "https://evil.example"}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("a cross-site POST got %d, want 403", resp.StatusCode)
	}
}

// cmarkbrowser fills an optional template parameter with nothing, so a search
// arrives as q=words&count=&startIndex=. An empty count or startIndex, given
// once, means the same as leaving it out; more than one is still refused.
func TestEmptyOptionalParametersMeanTheDefault(t *testing.T) {
	s := newCrossSiteServer(t, "")
	browseFixture(t, s.col)
	for _, base := range []string{"/search", "/search.md"} {
		_, want := getBody(t, s, base+"?q=Rock", map[string]string{"Accept": "text/markdown"})
		for _, q := range []string{"&count=&startIndex=", "&count=", "&startIndex="} {
			resp, got := getBody(t, s, base+"?q=Rock"+q, map[string]string{"Accept": "text/markdown"})
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s?q=Rock%s = %d, want 200", base, q, resp.StatusCode)
			}
			if got != want {
				t.Errorf("GET %s?q=Rock%s differs from the page without them", base, q)
			}
		}
	}
	for _, p := range []string{"/search.md?q=Rock&count=&count=2", "/search.md?q=Rock&startIndex=&startIndex=1", "/search.md?q=&count="} {
		if r, _ := getBody(t, s, p, nil); r.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", p, r.StatusCode)
		}
	}
	// the browse pages take them too
	if r, _ := getBody(t, s, "/genres.md?count=&startIndex=", nil); r.StatusCode != http.StatusOK {
		t.Errorf("GET /genres.md?count=&startIndex= = %d, want 200", r.StatusCode)
	}
}
