package audiobox

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// audiobox/DR-0003: one address serves the player and the Markdown. The
// Accept header chooses at / and /search; /index.md and /search.md are always
// Markdown; the player's HTML points at its Markdown in its head.

func TestAcceptRanking(t *testing.T) {
	cases := []struct {
		accept       string
		prefersMD    bool
		markdownOkay bool
	}{
		{"", false, true},
		{"*/*", false, true},
		{"text/*", false, true},
		{"text/html", false, false},
		{"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", false, true},
		{"text/markdown", true, true},
		{"text/markdown, text/x-opml", true, true},
		{"TEXT/Markdown", true, true},
		{"text/markdown;q=0.5, text/html", false, true},
		{"text/markdown, text/html;q=0.5", true, true},
		{"text/markdown;q=0.5, text/html;q=0.5", false, true},
		{"*/*;q=0.1, text/markdown", true, true},
		{"text/markdown;q=0", false, false},
		{"text/markdown;q=0, */*", false, false},
		{"text/html;q=0, text/*", true, true},
		{"text/html;q=0, */*", true, true},
		{"image/png", false, false},
		{"text/markdown;q=abc, text/html", false, true},
		{",,;;,text/markdown", true, true},
		{"text/markdown; charset=utf-8", true, true},
	}
	for _, tc := range cases {
		if got := prefersMarkdown(tc.accept); got != tc.prefersMD {
			t.Errorf("prefersMarkdown(%q) = %v, want %v", tc.accept, got, tc.prefersMD)
		}
		if got := markdownAcceptable(tc.accept); got != tc.markdownOkay {
			t.Errorf("markdownAcceptable(%q) = %v, want %v", tc.accept, got, tc.markdownOkay)
		}
	}
}

func TestRootNegotiatesThePlayerAndTheMarkdownHome(t *testing.T) {
	s := newCrossSiteServer(t, "")
	searchFixture(t, s.col)
	md := s.do(t, "GET", "/index.md", nil)
	want, _ := io.ReadAll(md.Body)

	for _, accept := range []string{"text/markdown", "text/markdown, text/x-opml", "text/markdown, text/html;q=0.5", "*/*;q=0.1, text/markdown"} {
		resp := s.do(t, "GET", "/", map[string]string{"Accept": accept})
		got, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" || string(got) != string(want) {
			t.Errorf("GET / with Accept %q = %d %q, want the Markdown home", accept, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Content-Location") != "/index.md" {
			t.Errorf("Accept %q: Content-Location = %q, want /index.md", accept, resp.Header.Get("Content-Location"))
		}
		if resp.Header.Get("Vary") != "Accept" {
			t.Errorf("Accept %q: Vary = %q, want Accept", accept, resp.Header.Get("Vary"))
		}
	}

	// A browser, curl and a client with no Accept get the player.
	for _, accept := range []string{"", "*/*", "text/html", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", "text/*", "text/markdown;q=0.5, text/html"} {
		hdr := map[string]string{}
		if accept != "" {
			hdr["Accept"] = accept
		}
		resp := s.do(t, "GET", "/", hdr)
		got, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") || !strings.Contains(string(got), "<head>") {
			t.Errorf("GET / with Accept %q = %d %q, want the player", accept, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Vary") != "Accept" {
			t.Errorf("Accept %q: Vary = %q, want Accept on the player too", accept, resp.Header.Get("Vary"))
		}
		if resp.Header.Get("Content-Location") != "" {
			t.Errorf("Accept %q: the player has Content-Location %q", accept, resp.Header.Get("Content-Location"))
		}
	}

	// HEAD negotiates the same way.
	if r := s.do(t, "HEAD", "/", map[string]string{"Accept": "text/markdown"}); r.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
		t.Errorf("HEAD / with Accept text/markdown = %q", r.Header.Get("Content-Type"))
	}
}

func TestSearchNegotiates(t *testing.T) {
	s := newCrossSiteServer(t, "")
	searchFixture(t, s.col)
	_, want := getBody(t, s, "/search.md?q=Bach", nil)
	if len(pageIDs(want)) != 2 {
		t.Fatalf("/search.md found %d hits:\n%s", len(pageIDs(want)), want)
	}
	for _, accept := range []string{"", "*/*", "text/markdown", "text/markdown, text/x-opml", "text/*"} {
		hdr := map[string]string{}
		if accept != "" {
			hdr["Accept"] = accept
		}
		resp, got := getBody(t, s, "/search?q=Bach", hdr)
		if resp.StatusCode != http.StatusOK || got != want || resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
			t.Errorf("GET /search with Accept %q = %d %q, want the page /search.md gives", accept, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Vary") != "Accept" {
			t.Errorf("Accept %q: Vary = %q", accept, resp.Header.Get("Vary"))
		}
		if cl := resp.Header.Get("Content-Location"); cl != "/search.md?q=Bach" {
			t.Errorf("Accept %q: Content-Location = %q, want /search.md?q=Bach", accept, cl)
		}
	}
	// A client that accepts nothing it can be given is refused, in plain text.
	for _, accept := range []string{"text/html", "image/png", "text/markdown;q=0"} {
		resp, body := getBody(t, s, "/search?q=Bach", map[string]string{"Accept": accept})
		if resp.StatusCode != http.StatusNotAcceptable || strings.HasPrefix(resp.Header.Get("Content-Type"), "text/markdown") || strings.Contains(body, "Hits") {
			t.Errorf("GET /search with Accept %q = %d %q, want 406", accept, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Vary") != "Accept" {
			t.Errorf("Accept %q: the 406 has Vary %q", accept, resp.Header.Get("Vary"))
		}
	}
	// /search.md ignores Accept, bad parameters still 400 either way.
	for _, accept := range []string{"text/html", "image/png"} {
		if r, got := getBody(t, s, "/search.md?q=Bach", map[string]string{"Accept": accept}); r.StatusCode != http.StatusOK || got != want {
			t.Errorf("GET /search.md with Accept %q = %d, want the same page", accept, r.StatusCode)
		}
	}
	for _, p := range []string{"/search", "/search.md", "/search?q=a&count=0", "/search.md?q=a&count=0"} {
		if r := s.do(t, "GET", p, map[string]string{"Accept": "text/markdown"}); r.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", p, r.StatusCode)
		}
	}
	// The Content-Location is rebuilt from the parameters, never copied from the request line.
	r := s.do(t, "GET", "/search?q=a%0d%0aX-Injected:%201", map[string]string{"Accept": "text/markdown"})
	if r.Header.Get("X-Injected") != "" || strings.ContainsAny(r.Header.Get("Content-Location"), "\r\n") {
		t.Errorf("a query injected into a header: %v", r.Header)
	}
}

// The player's page names its Markdown, for clients that read the head instead
// of sending Accept (antennaApp does the same in every page it writes).
func TestPlayerHeadPointsAtTheMarkdown(t *testing.T) {
	const link = `<link rel="alternate" type="text/markdown" href="/index.md"`
	embedded, err := embeddedHtdocs.ReadFile("htdocs/index.html")
	if err != nil {
		t.Fatal(err)
	}
	head := strings.SplitN(string(embedded), "</head>", 2)[0]
	if !strings.Contains(head, link) {
		t.Errorf("the embedded index.html has no %s in its head", link)
	}
	s := newCrossSiteServer(t, "")
	s.col.cfg.Name = `"><script>alert(1)</script>`
	_, served := getBody(t, s, "/", map[string]string{"Accept": "text/html"})
	if h := strings.SplitN(served, "</head>", 2)[0]; !strings.Contains(h, link) {
		t.Errorf("the page served at / has no alternate link in its head")
	}
	if strings.Contains(served, "<script>alert(1)</script>") {
		t.Error("the collection's name reached the page")
	}
}
