package audiobox

import (
	"encoding/xml"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// /search, /search.md and the OpenSearch description that advertises it (audiobox/DS-0001).
// The parameters are cmarkfind's service's: q, count and startIndex (counted
// from 1). Anything else is a 400 that names it.

const (
	mdMaxQuery     = 1024
	mdDefaultCount = 50
	mdMaxCount     = 100
)

/** mdLinkTitle returns the collection's name as a title fit for the quoted
 * string of a Link header: printable ASCII only, quotes and backslashes
 * replaced, at most 64 characters; "audiobox" when nothing is left.
 *
 * Parameters:
 *   name (string) — the collection's name, untrusted
 *
 * Returns:
 *   string — the title
 *
 * Example:
 *   mdLinkTitle(`My "music"`) // "My 'music'"
 */
func mdLinkTitle(name string) string {
	var b strings.Builder
	for _, r := range mdClean(name) {
		switch {
		case r == '"':
			b.WriteByte('\'')
		case r == '\\':
			b.WriteByte('/')
		case r >= 0x20 && r < 0x7f:
			b.WriteRune(r)
		}
	}
	t := strings.TrimSpace(b.String())
	if len(t) > 64 {
		t = strings.TrimSpace(t[:64])
	}
	if t == "" {
		return "audiobox"
	}
	return t
}

// mdWrap adds the Link header that names the search description to every
// answer of h, errors included, so a client that asks only for Markdown, and
// so has no page head to look in, can find the search from any response.
func (c *Collection) mdWrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", fmt.Sprintf(`</opensearch.xml>; rel="search"; type="application/opensearchdescription+xml"; title="%s"`, mdLinkTitle(c.cfg.Name)))
		h.ServeHTTP(w, r)
	})
}

var mdDurationRe = regexp.MustCompile(`^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)(?:\.\d+)?S)?$`)

/** mdDuration turns an ISO 8601 duration such as "PT3M45S" into "3:45" (or
 * "1:02:03" with hours). It returns "" for an empty, zero or unreadable one.
 *
 * Parameters:
 *   iso (string) — AudioInfo.Duration
 *
 * Returns:
 *   string — the length as minutes and seconds
 *
 * Example:
 *   mdDuration("PT1H2M3S") // "1:02:03"
 */
func mdDuration(iso string) string {
	secs := mdDurationSeconds(iso)
	switch {
	case secs <= 0:
		return ""
	case secs >= 3600:
		return fmt.Sprintf("%d:%02d:%02d", secs/3600, secs/60%60, secs%60)
	}
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

/** mdDurationSeconds returns the length of an ISO 8601 duration such as
 * "PT3M45S" in whole seconds, or 0 for an empty, zero or unreadable one.
 *
 * Parameters:
 *   iso (string) — AudioInfo.Duration
 *
 * Returns:
 *   int — seconds; 0 when unknown
 *
 * Example:
 *   mdDurationSeconds("PT1H2M3S") // 3723
 */
func mdDurationSeconds(iso string) int {
	m := mdDurationRe.FindStringSubmatch(iso)
	if m == nil {
		return 0
	}
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	return n(m[1])*3600 + n(m[2])*60 + n(m[3])
}

// pathExcluded reports whether a track's path is inside one of the excluded
// folders, as folderExclusionSQL decides it for the lists.
func pathExcluded(contentURL string, folders []string) bool {
	p := strings.ToLower(strings.ReplaceAll(contentURL, `\`, "/"))
	for _, f := range folders {
		f = strings.ToLower(strings.TrimRight(strings.ReplaceAll(f, `\`, "/"), "/"))
		if f != "" && strings.HasPrefix(p, f+"/") {
			return true
		}
	}
	return false
}

// mdHitLine returns the line for one track: a numbered link to the audio,
// then artist, album and length. Every piece of text from a tag is escaped.
func mdHitLine(n int, t AudioInfo) string {
	title := mdEscape(t.Name)
	if title == "" {
		title = "(untitled)"
	}
	var parts []string
	var artists []string
	for _, a := range t.ByArtist {
		if e := mdEscape(a.Name); e != "" {
			artists = append(artists, e)
		}
	}
	if len(artists) > 0 {
		parts = append(parts, strings.Join(artists, ", "))
	}
	if e := mdEscape(t.InAlbum); e != "" {
		parts = append(parts, e)
	}
	if d := mdDuration(t.Duration); d != "" {
		parts = append(parts, d)
	}
	line := fmt.Sprintf("%d. [%s](/api/audio/%s)", n, title, url.PathEscape(t.ID))
	if len(parts) > 0 {
		line += " — " + strings.Join(parts, " · ")
	}
	return line
}

func mdBadRequest(w http.ResponseWriter, problem string) {
	writeMarkdown(w, http.StatusBadRequest, mdPage("Bad request", "", problem+"\n"))
}

func (c *Collection) handleMDSearch(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, count, start, ok := mdPageParams(w, r, "q")
		if !ok {
			return
		}
		found, err := c.SearchAudioFiles(q)
		if err != nil {
			logger.Printf("md search %q: %v", cut80(q), err)
			mdBadRequest(w, "The search could not be read: "+mdEscape(err.Error()))
			return
		}
		hits := c.visibleTracks(found)
		writeMarkdown(w, http.StatusOK, renderMDSearch(q, hits, start, count))
	}
}

// visibleTracks drops the tracks that are inside an excluded folder.
func (c *Collection) visibleTracks(in []AudioInfo) []AudioInfo {
	var out []AudioInfo
	for _, t := range in {
		if !pathExcluded(t.ContentURL, c.cfg.ExcludedFolders) {
			out = append(out, t)
		}
	}
	return out
}

/** mdPageParams reads and checks the query parameters of a paged Markdown page:
 * the item parameter named by item ("q", "dir" or "name"; "" for a list page,
 * which has none), count (1 to 100, default 50) and startIndex (from 1). On
 * any problem it writes a 400 Markdown page that names the parameter, never
 * repeats a value, and returns ok false.
 *
 * Parameters:
 *   w    (http.ResponseWriter) — where a 400 is written
 *   r    (*http.Request)       — the request
 *   item (string)              — the one item parameter the page takes, or ""
 *
 * Returns:
 *   val   (string) — the item parameter's value; "" when item is ""
 *   count (int)    — the page size
 *   start (int)    — the first entry, from 1
 *   ok    (bool)   — false when a 400 was written
 *
 * Example:
 *   name, count, start, ok := mdPageParams(w, r, "name")
 */
func mdPageParams(w http.ResponseWriter, r *http.Request, item string) (val string, count, start int, ok bool) {
	val, ok = mdQueryItem(w, r, item, true)
	if !ok {
		return "", 0, 0, false
	}
	params := r.URL.Query()
	count, start = mdDefaultCount, 1
	for _, p := range []struct {
		name string
		dst  *int
		max  int
		text string
	}{
		{"count", &count, mdMaxCount, fmt.Sprintf("a whole number from 1 to %d", mdMaxCount)},
		{"startIndex", &start, int(^uint(0) >> 1), "a whole number from 1"},
	} {
		vals := params[p.name]
		if len(vals) == 0 || (len(vals) == 1 && vals[0] == "") {
			// absent, or an optional template parameter a client filled with nothing
			continue
		}
		v, err := strconv.Atoi(vals[0])
		if len(vals) > 1 || err != nil || v < 1 || v > p.max {
			mdBadRequest(w, "The parameter "+p.name+" must be "+p.text+".")
			return "", 0, 0, false
		}
		*p.dst = v
	}
	return val, count, start, true
}

/** mdQueryItem checks a Markdown page's query string and returns its item
 * parameter: only item, and when paged is true count and startIndex, are
 * allowed; item must be given once, not blank and at most 1024 bytes long.
 * On a problem it writes a 400 Markdown page that names the parameter and does
 * not repeat a value, and returns ok false.
 *
 * Parameters:
 *   w     (http.ResponseWriter) — where a 400 is written
 *   r     (*http.Request)       — the request
 *   item  (string)              — "q", "dir" or "name"; "" for a page with none
 *   paged (bool)                — whether count and startIndex are allowed
 *
 * Returns:
 *   val (string) — the item parameter's value
 *   ok  (bool)   — false when a 400 was written
 *
 * Example:
 *   dir, ok := mdQueryItem(w, r, "dir", false)
 */
func mdQueryItem(w http.ResponseWriter, r *http.Request, item string, paged bool) (val string, ok bool) {
	params := r.URL.Query()
	var names []string
	if item != "" {
		names = append(names, item)
	}
	if paged {
		names = append(names, "count", "startIndex")
	}
	allowedSet := map[string]bool{}
	for _, n := range names {
		allowedSet[n] = true
	}
	for name := range params {
		if !allowedSet[name] {
			list := strings.Join(names, ", ")
			if len(names) > 1 {
				list = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
			}
			mdBadRequest(w, "The parameter "+mdEscape(name)+" is not allowed. Use "+list+".")
			return "", false
		}
	}
	if item == "" {
		return "", true
	}
	if len(params[item]) > 1 {
		mdBadRequest(w, "The parameter "+item+" was given more than once.")
		return "", false
	}
	if len(params[item]) == 1 {
		val = params[item][0]
	}
	switch {
	case strings.TrimSpace(val) == "" && item == "q":
		mdBadRequest(w, "The parameter q is required: the words to search for.")
		return "", false
	case strings.TrimSpace(val) == "":
		mdBadRequest(w, "The parameter "+item+" is required.")
		return "", false
	case len(val) > mdMaxQuery:
		mdBadRequest(w, fmt.Sprintf("The parameter %s is too long: at most %d bytes.", item, mdMaxQuery))
		return "", false
	}
	return val, true
}

func cut80(s string) string {
	if len(s) > 80 {
		return s[:80]
	}
	return s
}

// mdList is one paged list: how many entries there are, how to write entry i
// (counted from 1) and how to link to the page that starts at entry from.
type mdList struct {
	Title string
	Noun  string // "hits", "albums": plural, lower case
	Total int
	Line  func(i int) string
	Link  func(label string, from int) string
	// PlayAll is the path of the list's playlist; "" for a list with none.
	PlayAll string
}

/** renderMDList returns one page of l: the count line, the numbered entries
 * from start (counted from 1) for count of them, and the Previous and Next
 * links. An empty list says so; a start past the end says how many there are
 * and links back to the first page.
 *
 * Parameters:
 *   l     (mdList) — the list and how to write and link its entries
 *   start (int)    — the first entry to show, from 1
 *   count (int)    — how many to show
 *
 * Returns:
 *   string — the page
 *
 * Example:
 *   renderMDList(mdList{Title: "Genres", Noun: "genres", Total: 4, Line: line, Link: link}, 1, 50)
 */
func renderMDList(l mdList, start, count int) string {
	var b strings.Builder
	switch {
	case l.Total == 0:
		fmt.Fprintf(&b, "No %s.\n", l.Noun)
		return mdPage(l.Title, "No "+l.Noun, b.String())
	case start > l.Total:
		fmt.Fprintf(&b, "There are only %d %s.\n\n%s\n", l.Total, l.Noun, l.Link("Previous", 1))
		return mdPage(l.Title, fmt.Sprintf("Only %d %s", l.Total, l.Noun), b.String())
	}
	end := start + count - 1
	if end > l.Total {
		end = l.Total
	}
	noun := strings.ToUpper(l.Noun[:1]) + l.Noun[1:]
	summary := fmt.Sprintf("%s %d to %d of %d", noun, start, end, l.Total)
	b.WriteString(summary + ".\n\n")
	if l.PlayAll != "" {
		b.WriteString("[Play all](" + l.PlayAll + ")\n\n")
	}
	for i := start; i <= end; i++ {
		b.WriteString(l.Line(i) + "\n")
	}
	var nav []string
	if start > 1 {
		prev := start - count
		if prev < 1 {
			prev = 1
		}
		nav = append(nav, l.Link("Previous", prev))
	}
	if end < l.Total {
		nav = append(nav, l.Link("Next", end+1))
	}
	if len(nav) > 0 {
		b.WriteString("\n" + strings.Join(nav, " · ") + "\n")
	}
	return mdPage(l.Title, summary, b.String())
}

// mdPagerLink returns the function that writes a Previous or Next link: relative,
// so it works at /x and at /x.md, with the item parameter (if any) first and
// every value percent-encoded.
func mdPagerLink(item, val string, count int) func(label string, from int) string {
	return func(label string, from int) string {
		q := ""
		if item != "" {
			q = item + "=" + url.QueryEscape(val) + "&"
		}
		return fmt.Sprintf("[%s](?%scount=%d&startIndex=%d)", label, q, count, from)
	}
}

/** renderMDSearch returns one page of search results: the count line, the
 * numbered hits from start (counted from 1) for count of them, and links to the
 * page before and after, relative to the search page and with the query
 * percent-encoded.
 *
 * Parameters:
 *   q     (string)      — the query, untrusted
 *   hits  ([]AudioInfo) — every hit, in order
 *   start (int)         — the first hit to show, from 1
 *   count (int)         — how many to show
 *
 * Returns:
 *   string — the page
 *
 * Example:
 *   renderMDSearch("Bach", hits, 1, 50)
 */
func renderMDSearch(q string, hits []AudioInfo, start, count int) string {
	return renderMDList(mdList{
		Title:   "Search: " + q,
		Noun:    "hits",
		Total:   len(hits),
		Line:    func(i int) string { return mdHitLine(i, hits[i-1]) },
		Link:    mdPagerLink("q", q, count),
		PlayAll: "/search.m3u?q=" + url.QueryEscape(q),
	}, start, count)
}

// xmlText escapes s for XML attribute or element text.
func xmlText(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func truncRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}

// handleOpenSearch answers /opensearch.xml: an OpenSearch 1.1 description with
// one Url, of type text/markdown, whose template names the address the client
// used (its Host header, which hostMiddleware has already checked).
func (c *Collection) handleOpenSearch() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := mdClean(c.cfg.Name)
		if name == "" {
			name = "audiobox"
		}
		template := "http://" + r.Host + "/search?q={searchTerms}&count={count?}&startIndex={startIndex?}"
		w.Header().Set("Content-Type", "application/opensearchdescription+xml; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/">
  <ShortName>%s</ShortName>
  <LongName>%s</LongName>
  <Description>Search tracks by title, artist, album or genre.</Description>
  <InputEncoding>UTF-8</InputEncoding>
  <Url type="text/markdown" template="%s"/>
</OpenSearchDescription>
`, xmlText(truncRunes(name, 16)), xmlText(truncRunes(name, 48)), xmlText(template))
	}
}
