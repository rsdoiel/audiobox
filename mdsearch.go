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
	m := mdDurationRe.FindStringSubmatch(iso)
	if m == nil {
		return ""
	}
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	h, mi, s := n(m[1]), n(m[2]), n(m[3])
	switch {
	case h+mi+s == 0:
		return ""
	case h > 0:
		return fmt.Sprintf("%d:%02d:%02d", h, mi, s)
	}
	return fmt.Sprintf("%d:%02d", mi, s)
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
		params := r.URL.Query()
		for name := range params {
			if name != "q" && name != "count" && name != "startIndex" {
				mdBadRequest(w, "The parameter "+mdEscape(name)+" is not allowed. Use q, count and startIndex.")
				return
			}
		}
		if len(params["q"]) > 1 {
			mdBadRequest(w, "The parameter q was given more than once.")
			return
		}
		q := ""
		if len(params["q"]) == 1 {
			q = params["q"][0]
		}
		switch {
		case strings.TrimSpace(q) == "":
			mdBadRequest(w, "The parameter q is required: the words to search for.")
			return
		case len(q) > mdMaxQuery:
			mdBadRequest(w, fmt.Sprintf("The parameter q is too long: at most %d bytes.", mdMaxQuery))
			return
		}
		count, start := mdDefaultCount, 1
		for _, p := range []struct {
			name string
			dst  *int
			min  int
			max  int
			text string
		}{
			{"count", &count, 1, mdMaxCount, fmt.Sprintf("a whole number from 1 to %d", mdMaxCount)},
			{"startIndex", &start, 1, int(^uint(0) >> 1), "a whole number from 1"},
		} {
			vals := params[p.name]
			if len(vals) == 0 {
				continue
			}
			v, err := strconv.Atoi(vals[0])
			if len(vals) > 1 || err != nil || v < p.min || v > p.max {
				mdBadRequest(w, "The parameter "+p.name+" must be "+p.text+".")
				return
			}
			*p.dst = v
		}

		found, err := c.SearchAudioFiles(q)
		if err != nil {
			logger.Printf("md search %q: %v", cut80(q), err)
			mdBadRequest(w, "The search could not be read: "+mdEscape(err.Error()))
			return
		}
		var hits []AudioInfo
		for _, t := range found {
			if !pathExcluded(t.ContentURL, c.cfg.ExcludedFolders) {
				hits = append(hits, t)
			}
		}
		writeMarkdown(w, http.StatusOK, renderMDSearch(q, hits, start, count))
	}
}

func cut80(s string) string {
	if len(s) > 80 {
		return s[:80]
	}
	return s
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
	total := len(hits)
	title := "Search: " + q
	link := func(label string, from int) string {
		return fmt.Sprintf("[%s](?q=%s&count=%d&startIndex=%d)", label, url.QueryEscape(q), count, from)
	}
	var b strings.Builder
	switch {
	case total == 0:
		b.WriteString("No hits.\n")
		return mdPage(title, "No hits", b.String())
	case start > total:
		fmt.Fprintf(&b, "There are only %d hits.\n\n%s\n", total, link("Previous", 1))
		return mdPage(title, fmt.Sprintf("Only %d hits", total), b.String())
	}
	end := start + count - 1
	if end > total {
		end = total
	}
	summary := fmt.Sprintf("Hits %d to %d of %d", start, end, total)
	b.WriteString(summary + ".\n\n")
	for i := start; i <= end; i++ {
		b.WriteString(mdHitLine(i, hits[i-1]) + "\n")
	}
	var nav []string
	if start > 1 {
		prev := start - count
		if prev < 1 {
			prev = 1
		}
		nav = append(nav, link("Previous", prev))
	}
	if end < total {
		nav = append(nav, link("Next", end+1))
	}
	if len(nav) > 0 {
		b.WriteString("\n" + strings.Join(nav, " · ") + "\n")
	}
	return mdPage(title, summary, b.String())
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
