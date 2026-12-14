package audiobox

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The Markdown Web service (audiobox/DS-0001, DR-0003): pages that
// a Markdown client reads, at / and /search by Accept and at /index.md and /search.md. Text from tags and from the collection's name is
// untrusted: a client turns what it reads into links, images, page macros
// ({{page.title}}) and, in a terminal, escape sequences, so everything written
// into a page passes through mdEscape or mdQuote.

const mdContentType = "text/markdown; charset=utf-8"

/** mdClean makes text safe to put on one line: invalid UTF-8, control
 * characters (escape sequences included), the Unicode direction overrides and
 * the replacement character are dropped, and every run of white space becomes
 * one space.
 *
 * Parameters:
 *   s (string) — untrusted text
 *
 * Returns:
 *   string — one trimmed line of printable text
 *
 * Example:
 *   mdClean("a\x1b[31m  b\n") // "a[31m b"
 */
func mdClean(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToValidUTF8(s, "") {
		switch {
		case r == utf8.RuneError:
			continue
		case unicode.IsSpace(r) || r == 0x2028 || r == 0x2029:
			space = true
			continue
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			continue
		case (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x200e || r == 0x200f || r == 0x061c:
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

/** mdEscape makes untrusted text inert in Markdown: after mdClean, every
 * character a reader could act on is backslash-escaped (links, images, raw
 * HTML, emphasis, code, tables, page macros), as are the start of an autolink
 * ("://", "www.", "@") and of an entity ("&" before a letter or "#"), and a
 * leading list, quote, heading or rule marker. A backslash does that for most;
 * ":", "@", "&" and a leading "=" are written as numeric entities (&#58;,
 * &#64;, &#38;, &#61;) because a backslash before them shows in some clients.
 * Ordinary text, parentheses and a lone "&" are left as they are.
 *
 * Parameters:
 *   s (string) — untrusted text, a tag or the collection's name
 *
 * Returns:
 *   string — one line that a Markdown reader shows as the text it was given
 *
 * Example:
 *   mdEscape("](http://x) {{page.title}}") // `\](http&#58;//x) \{\{page.title\}\}`
 */
func mdEscape(s string) string {
	rs := []rune(mdClean(s))
	var b strings.Builder
	for i, r := range rs {
		// A numeric entity, not a backslash, for ":", "@", "&" and "=": cmarkbrowser's
		// renderer shows the backslash of "\:" and "\@" as text, and it reads the
		// entity as the plain character, so the text is as it was written.
		switch {
		case r == '&' && i+1 < len(rs) && (rs[i+1] == '#' || unicode.IsLetter(rs[i+1])):
			b.WriteString("&#38;")
			continue
		case r == ':' && i+2 < len(rs) && rs[i+1] == '/' && rs[i+2] == '/':
			b.WriteString("&#58;")
			continue
		case r == '@':
			b.WriteString("&#64;")
			continue
		case r == '=' && i == 0:
			b.WriteString("&#61;")
			continue
		}
		esc := false
		switch r {
		case '\\', '`', '*', '_', '[', ']', '<', '>', '{', '}', '~', '|':
			esc = true
		case '.':
			esc = strings.HasSuffix(strings.ToLower(b.String()), "www")
		}
		if i == 0 && (r == '#' || r == '-' || r == '+') {
			esc = true
		}
		if (r == '.' || r == ')') && i > 0 && allDigits(rs[:i]) {
			esc = true
		}
		if esc {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func allDigits(rs []rune) bool {
	for _, r := range rs {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(rs) > 0
}

/** mdQuote returns s as a double-quoted YAML string on one line, for a front
 * matter value: after mdClean, backslash and the quote are escaped.
 *
 * Parameters:
 *   s (string) — untrusted text
 *
 * Returns:
 *   string — the quoted value, e.g. `"My \"music\""`
 *
 * Example:
 *   mdQuote(`say "hi"`) // `"say \"hi\""`
 */
func mdQuote(s string) string {
	s = strings.ReplaceAll(mdClean(s), `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

/** mdPage returns a Markdown page: front matter with the title and
 * description (which a client such as BonBon draws), the title as the first
 * heading, then body.
 *
 * Parameters:
 *   title       (string) — untrusted; escaped
 *   description (string) — untrusted; quoted
 *   body        (string) — Markdown the caller has already made safe
 *
 * Returns:
 *   string — the whole page
 *
 * Example:
 *   mdPage("Music", "3 tracks", "Hello.\n")
 */
func mdPage(title, description, body string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\ntitle: %s\ndescription: %s\n---\n\n# %s\n", mdQuote(title), mdQuote(description), mdEscape(title))
	if body != "" {
		b.WriteString("\n" + body)
	}
	return b.String()
}

// mdLink is a link to a page of the service: a fixed title and a path built by
// the server (its query values percent-encoded), not text from a tag.
type mdLink struct {
	Title string
	Path  string
	Group string // a heading the page is listed under; "" for the plain list
}

// mdBrowsePages are the pages the home page links to. Each phase that adds a
// browse page adds it here, so the home page and the outline served at
// /.well-known/toc.opml list only pages that exist.
var mdBrowsePages []mdLink

func mdTracks(n int) string {
	if n == 1 {
		return "1 track"
	}
	return fmt.Sprintf("%d tracks", n)
}

/** renderMDHome returns the home page: the collection's name, how many
 * tracks it holds, and a list of the browse pages.
 *
 * Parameters:
 *   name   (string)   — the collection's name, untrusted
 *   tracks (int)      — the number of tracks
 *   links  ([]mdLink) — the browse pages; none means no list
 *
 * Returns:
 *   string — the page
 *
 * Example:
 *   renderMDHome("Music", 3, mdBrowsePages)
 */
func renderMDHome(name string, tracks int, links []mdLink) string {
	var b strings.Builder
	b.WriteString(mdTracks(tracks) + " in this collection.\n")
	var groups []string
	byGroup := map[string][]mdLink{}
	for _, l := range links {
		if _, seen := byGroup[l.Group]; !seen && l.Group != "" {
			groups = append(groups, l.Group)
		}
		byGroup[l.Group] = append(byGroup[l.Group], l)
	}
	list := func(ls []mdLink) {
		for _, l := range ls {
			fmt.Fprintf(&b, "- [%s](%s)\n", mdEscape(l.Title), l.Path)
		}
	}
	if len(byGroup[""]) > 0 {
		b.WriteString("\n")
		list(byGroup[""])
	}
	for _, g := range groups {
		fmt.Fprintf(&b, "\n## %s\n\n", mdEscape(g))
		list(byGroup[g])
	}
	return mdPage(name, mdTracks(tracks), b.String())
}

// writeMarkdown answers with a Markdown page.
func writeMarkdown(w http.ResponseWriter, status int, page string) {
	w.Header().Set("Content-Type", mdContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	fmt.Fprint(w, page)
}

func (c *Collection) handleMDHome(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n, err := c.Count()
		if err != nil {
			logger.Printf("md home count: %v", err)
			writeMarkdown(w, http.StatusInternalServerError, mdPage("Error", "", "The collection could not be read.\n"))
			return
		}
		writeMarkdown(w, http.StatusOK, renderMDHome(c.cfg.Name, n, mdBrowsePages))
	}
}

// registerMarkdownRoutes adds the Markdown pages to mux (audiobox/DR-0003).
// player answers / to a client that does not ask for Markdown. The pages are
// read-only, and they sit behind the same Host, cross-site and CORS rules as
// every other route.
func (c *Collection) registerMarkdownRoutes(mux *http.ServeMux, logger *log.Logger, player http.Handler) {
	home := c.handleMDHome(logger)
	mux.Handle("GET /{$}", c.mdWrap(negotiateRoot(home, player, "/index.md")))
	mux.Handle("/index.md", c.mdWrap(readOnly(home)))
	mux.Handle("/.well-known/toc.opml", c.mdWrap(readOnly(c.handleTOC())))
	mux.Handle("/.well-known/bonbon.json", c.mdWrap(readOnly(handleBonbonJSON())))
	for _, pg := range []struct {
		name string
		h    http.Handler
		keep []string
	}{
		{"search", c.handleMDSearch(logger), []string{"q", "count", "startIndex"}},
		{"albums", c.handleMDAlbums(logger), []string{"count", "startIndex"}},
		{"artists", c.handleMDArtists(logger), []string{"count", "startIndex"}},
		{"genres", c.handleMDGenres(logger), []string{"count", "startIndex"}},
		{"duplicates", c.handleMDDuplicates(logger), []string{"count", "startIndex"}},
		{"duplicates/compare", c.handleMDCompare(logger), []string{"a", "b"}},
		{"album", c.handleMDAlbum(logger), []string{"dir", "count", "startIndex"}},
		{"artist", c.handleMDArtist(logger), []string{"name", "count", "startIndex"}},
		{"genre", c.handleMDGenre(logger), []string{"name", "count", "startIndex"}},
	} {
		mux.Handle("/"+pg.name, c.mdWrap(negotiatePage(pg.h, pg.name, pg.keep...)))
		mux.Handle("/"+pg.name+".md", c.mdWrap(readOnly(pg.h)))
	}
	for name, h := range map[string]http.Handler{
		"search": c.handleM3USearch(logger), "album": c.handleM3UAlbum(logger),
		"artist": c.handleM3UArtist(logger), "genre": c.handleM3UGenre(logger),
	} {
		mux.Handle("/"+name+".m3u", c.mdWrap(readOnly(h)))
	}
	mux.Handle("GET /opensearch.xml", c.mdWrap(c.handleOpenSearch()))
}
