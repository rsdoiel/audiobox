package audiobox

import (
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Phase 4 of the cross-origin plan: the /md/ foundation. Text from tags and
// from the collection's name is untrusted, and a Markdown client (cmarkbrowser
// in a terminal, BonBon) turns what it reads into links, images, page macros
// and, in a terminal, escape sequences. mdEscape makes such text inert.

// stripEscaped replaces each backslash and the character it escapes with a
// placeholder, which is what a Markdown reader does with it (a literal
// character that starts nothing), leaving only what it would still act on. The
// placeholder keeps the neighbours apart: "www\*." is not "www.".
func stripEscaped(s string) string {
	// The four numeric entities mdEscape writes stand for one literal character each.
	s = strings.NewReplacer("&#38;", "\u00a4", "&#58;", "\u00a4", "&#64;", "\u00a4", "&#61;", "\u00a4").Replace(s)
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			i++
			b.WriteRune('\u00a4')
			continue
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}

// assertInert fails when s, as a Markdown reader would take it, still holds
// anything that acts: link or image syntax, raw HTML, a page macro, emphasis,
// code, a table, an entity, an autolink, a control character, or a leading
// list, quote, heading or rule marker.
func assertInert(t *testing.T, in, out string) {
	t.Helper()
	st := stripEscaped(out)
	for _, bad := range []string{"[", "]", "<", ">", "{", "}", "*", "_", "`", "~", "|", "\n", "\r", "\t", "://", "@"} {
		if strings.Contains(st, bad) {
			t.Errorf("mdEscape(%q) = %q: still has %q after escapes are removed", in, out, bad)
		}
	}
	if low := strings.ToLower(st); strings.Contains(low, "www.") {
		t.Errorf("mdEscape(%q) = %q: still has an autolink start", in, out)
	}
	for i, r := range st {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == utf8.RuneError {
			t.Errorf("mdEscape(%q) = %q: control or bidi character %U at %d", in, out, r, i)
		}
	}
	if i := strings.Index(st, "&"); i >= 0 && i+1 < len(st) {
		if c := st[i+1]; c == '#' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			t.Errorf("mdEscape(%q) = %q: still has an entity start", in, out)
		}
	}
	if out != "" {
		first := out[0]
		if strings.ContainsRune("#-+=>", rune(first)) {
			t.Errorf("mdEscape(%q) = %q: starts with the block marker %q", in, out, first)
		}
		j := 0
		for j < len(out) && out[j] >= '0' && out[j] <= '9' {
			j++
		}
		if j > 0 && j < len(out) && (out[j] == '.' || out[j] == ')') {
			t.Errorf("mdEscape(%q) = %q: starts like a numbered list", in, out)
		}
	}
}

func TestMdEscapeIsInert(t *testing.T) {
	nasty := []string{
		"](http://x)", "{{page.title}}", "![x](y)", "line1\nline2", "<script>alert(1)</script>",
		"[a](javascript:alert(1))", "https://evil.example/x", "www.evil.example", "me@evil.example",
		"`code`", "*bold* _em_ ~~s~~", "# heading", "- item", "+ item", "1. item", "12) item", "> quote",
		"| a | b |", "&lt;b&gt; &amp; &#x41;", "\x1b[31mred\x1b[0m", "a\u202Eb", "a\u2066b", "\\", "\\[", "{{", "}}",
		"{", "  spaced   out  ", "", "bad\xffutf8", "---", "===", "***", "    indented", "a\x00b", "a\u0085b", "tab\there",
		"{{page.title}}{{page.description}}", "[x]: http://evil.example", "<http://evil.example>", "mailto:a@b.example",
	}
	for _, in := range nasty {
		out := mdEscape(in)
		assertInert(t, in, out)
		if !utf8.ValidString(out) {
			t.Errorf("mdEscape(%q) is not valid UTF-8", in)
		}
	}
}

func TestMdEscapeIsInertForRandomText(t *testing.T) {
	alphabet := []rune("ab1. -+#=>*_`[](){}<>|~!&:/@\\\n\t\x1b\u202ewww")
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 5000; i++ {
		n := rng.Intn(24)
		rs := make([]rune, n)
		for j := range rs {
			rs[j] = alphabet[rng.Intn(len(alphabet))]
		}
		in := string(rs)
		assertInert(t, in, mdEscape(in))
	}
}

func TestMdEscapeKeepsOrdinaryTextReadable(t *testing.T) {
	for in, want := range map[string]string{
		"Goldberg Variations, BWV 988":   "Goldberg Variations, BWV 988",
		"Song (Live)":                    "Song (Live)",
		"Rock & Roll":                    "Rock & Roll",
		"Bach - Aria":                    "Bach - Aria",
		"Prélude à l'après-midi":         "Prélude à l'après-midi",
		"二十四の前奏曲":                        "二十四の前奏曲",
		"  two   spaces\nand a newline ": "two spaces and a newline",
		"AT&T":                           `AT&#38;T`,
		"me@example.org":                 `me&#64;example.org`,
		"http://x":                       `http&#58;//x`,
		"=== x":                          `&#61;== x`,
		"Song_Name":                      `Song\_Name`,
	} {
		if got := mdEscape(in); got != want {
			t.Errorf("mdEscape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMdQuoteIsOneSafeYAMLLine(t *testing.T) {
	for _, in := range []string{`say "hi"`, "back\\slash", "two\nlines", "---", "a: b", "{{page.title}}", "\x1b[31m", "end\\"} {
		q := mdQuote(in)
		if !strings.HasPrefix(q, `"`) || !strings.HasSuffix(q, `"`) || len(q) < 2 {
			t.Errorf("mdQuote(%q) = %q: not a double-quoted string", in, q)
		}
		if strings.ContainsAny(q, "\n\r") {
			t.Errorf("mdQuote(%q) = %q: spans lines", in, q)
		}
		// unescaped quotes inside would end the string early
		inner := q[1 : len(q)-1]
		var esc bool
		for _, r := range inner {
			switch {
			case esc:
				esc = false
			case r == '\\':
				esc = true
			case r == '"':
				t.Errorf("mdQuote(%q) = %q: an unescaped quote inside", in, q)
			}
		}
		if esc {
			t.Errorf("mdQuote(%q) = %q: ends in a lone backslash", in, q)
		}
	}
	if got := mdQuote("plain"); got != `"plain"` {
		t.Errorf(`mdQuote("plain") = %s`, got)
	}
}

func TestMdPageHead(t *testing.T) {
	got := mdPage(`My "music"`, "3 tracks", "Body text.\n")
	want := "---\ntitle: \"My \\\"music\\\"\"\ndescription: \"3 tracks\"\n---\n\n# My \"music\"\n\nBody text.\n"
	// the heading is escaped text, the quotes need no escape there
	if got != want {
		t.Errorf("mdPage = %q, want %q", got, want)
	}
	hostile := mdPage("](http://x) {{page.title}}\n---\n# injected", "d", "")
	head := hostile[:strings.Index(hostile, "\n---\n\n")+5]
	if strings.Count(head, "\n---") != 1 || strings.Count(hostile, "\n---\n") != 1 {
		t.Errorf("a title ended the front matter early or added a rule:\n%s", hostile)
	}
	assertInert(t, "title", strings.SplitN(strings.SplitN(hostile, "\n# ", 2)[1], "\n", 2)[0])
}

func TestMdHomeListsOnlyTheLinksItIsGiven(t *testing.T) {
	none := renderMDHome("Music", 3, nil)
	if strings.Contains(none, "](") {
		t.Errorf("a home page with no browse pages has links:\n%s", none)
	}
	some := renderMDHome("Music", 3, []mdLink{{Title: "Albums", Path: "/md/albums"}, {Title: "Rock [x]", Path: "/md/genre?name=Rock"}})
	for _, want := range []string{"- [Albums](/md/albums)", `- [Rock \[x\]](/md/genre?name=Rock)`, `description: "3 tracks"`, "# Music"} {
		if !strings.Contains(some, want) {
			t.Errorf("home page lacks %q:\n%s", want, some)
		}
	}
	if one := renderMDHome("Music", 1, nil); !strings.Contains(one, `description: "1 track"`) {
		t.Errorf("one track: want %q in\n%s", `description: "1 track"`, one)
	}
}

func TestMarkdownHomeRoute(t *testing.T) {
	s := newCrossSiteServer(t, "")
	for i, name := range []string{"a", "b", "c"} {
		info := sampleInfo(name)
		info.ContentURL = testMusicDir + "/md-home-" + strconv.Itoa(i) + ".mp3"
		if _, err := s.col.Create(info); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	s.col.cfg.Name = "](http://evil.example) {{page.title}}"

	resp := s.do(t, "GET", "/md/", nil)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /md/ = %d, want 200:\n%s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/markdown; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("no X-Content-Type-Options: nosniff")
	}
	if h := corsHeaders(resp); len(h) > 0 {
		t.Errorf("CORS headers on /md/: %v", h)
	}
	text := string(body)
	if !strings.HasPrefix(text, "---\ntitle: ") || !strings.Contains(text, `description: "3 tracks"`) {
		t.Errorf("front matter wrong:\n%s", text)
	}
	heading := strings.SplitN(strings.SplitN(text, "\n# ", 2)[1], "\n", 2)[0]
	assertInert(t, "collection name", heading)
	if strings.Contains(stripEscaped(text[strings.Index(text, "\n# "):]), "{{") {
		t.Errorf("a page macro survives in the body:\n%s", text)
	}

	// HEAD: same headers, no body.
	head := s.do(t, "HEAD", "/md/", nil)
	hb, _ := io.ReadAll(head.Body)
	if head.StatusCode != http.StatusOK || len(hb) != 0 || head.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
		t.Errorf("HEAD /md/ = %d, %d body bytes, %q", head.StatusCode, len(hb), head.Header.Get("Content-Type"))
	}

	// /md goes to /md/.
	noFollow := *http.DefaultClient
	noFollow.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, _ := http.NewRequest("GET", s.srv.URL+"/md", nil)
	rd, err := noFollow.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rd.Body.Close()
	if rd.StatusCode != http.StatusMovedPermanently || rd.Header.Get("Location") != "/md/" {
		t.Errorf("GET /md = %d Location %q, want 301 /md/", rd.StatusCode, rd.Header.Get("Location"))
	}
}

func TestMarkdownRoutesAreReadOnlyAndAnswerNotFoundAsMarkdown(t *testing.T) {
	s := newCrossSiteServer(t, "")
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		resp := s.do(t, method, "/md/", nil)
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s /md/ = %d, want 405", method, resp.StatusCode)
		}
		if a := resp.Header.Get("Allow"); a != "GET, HEAD" {
			t.Errorf("%s /md/ Allow = %q, want %q", method, a, "GET, HEAD")
		}
	}
	resp := s.do(t, "GET", "/md/no-such-page", nil)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
		t.Errorf("GET /md/no-such-page = %d %q, want 404 text/markdown", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if strings.Contains(string(body), "no-such-page") {
		t.Errorf("the 404 page repeats the requested path:\n%s", body)
	}
}

func TestMarkdownRoutesInheritTheServerChecks(t *testing.T) {
	s := newCrossSiteServer(t, "")
	foreign := map[string]string{"Host": "evil.example:" + strconv.Itoa(s.port)}
	for _, path := range []string{"/md/", "/md", "/md/anything"} {
		if resp := s.do(t, "GET", path, foreign); resp.StatusCode != http.StatusForbidden {
			t.Errorf("GET %s with a foreign Host = %d, want 403", path, resp.StatusCode)
		}
	}
	// a cross-site page cannot read it: no CORS header even with an Origin sent
	resp := s.do(t, "GET", "/md/", map[string]string{"Origin": "https://evil.example"})
	if h := corsHeaders(resp); len(h) > 0 {
		t.Errorf("CORS headers on /md/: %v", h)
	}
	// and cannot write to it
	if resp := s.do(t, "POST", "/md/", map[string]string{"Origin": "https://evil.example"}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site POST /md/ = %d, want 403", resp.StatusCode)
	}
}
