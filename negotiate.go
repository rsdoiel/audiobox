package audiobox

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Content negotiation for the Markdown Web (audiobox/DR-0003): at / and
// /search the Accept header chooses between the player (or a refusal) and the
// Markdown page; /index.md and /search.md are the same pages, always Markdown.

// acceptQuality returns the quality the Accept header gives mediaType: that of
// the most specific range that matches it (the type itself, then type/*, then
// */*), 0 when none does. An empty header gives 1, as if "*/*" were sent.
func acceptQuality(accept, mediaType string) float64 {
	if strings.TrimSpace(accept) == "" {
		return 1
	}
	major := mediaType[:strings.Index(mediaType, "/")]
	best, bestRank := 0.0, 0
	for _, part := range strings.Split(accept, ",") {
		fields := strings.Split(part, ";")
		rng := strings.ToLower(strings.TrimSpace(fields[0]))
		rank := 0
		switch rng {
		case mediaType:
			rank = 3
		case major + "/*":
			rank = 2
		case "*/*":
			rank = 1
		default:
			continue
		}
		// A q that does not parse counts as 1: the client plainly named the type.
		q := 1.0
		for _, f := range fields[1:] {
			k, v, ok := strings.Cut(strings.TrimSpace(f), "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "q") {
				if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && n >= 0 && n <= 1 {
					q = n
				}
			}
		}
		if rank > bestRank {
			best, bestRank = q, rank
		}
	}
	return best
}

/** prefersMarkdown reports whether an Accept header ranks text/markdown above
 * text/html, by quality and then by the most specific range. An empty header,
 * "*\/*" and "text/*" rank them equal, so they do not prefer it.
 *
 * Parameters:
 *   accept (string) — the Accept request header
 *
 * Returns:
 *   bool — true when the client asked for Markdown ahead of HTML
 *
 * Example:
 *   prefersMarkdown("text/markdown, text/x-opml") // true
 */
func prefersMarkdown(accept string) bool {
	if strings.TrimSpace(accept) == "" {
		return false
	}
	return acceptQuality(accept, "text/markdown") > acceptQuality(accept, "text/html")
}

/** markdownAcceptable reports whether the client accepts Markdown at all: no
 * Accept header, or one whose ranges give text/markdown a quality above 0.
 *
 * Parameters:
 *   accept (string) — the Accept request header
 *
 * Returns:
 *   bool — false when the answer would be refused with 406
 *
 * Example:
 *   markdownAcceptable("text/html") // false
 */
func markdownAcceptable(accept string) bool {
	return acceptQuality(accept, "text/markdown") > 0
}

// readOnly lets only GET and HEAD through to h; any other method is a 405.
func readOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeMarkdown(w, http.StatusMethodNotAllowed, mdPage("Method not allowed", "", "Use GET.\n"))
			return
		}
		h.ServeHTTP(w, r)
	})
}

// negotiateRoot serves md to a client that prefers Markdown and player to
// every other. Both answers vary on Accept.
func negotiateRoot(md, player http.Handler, location string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept")
		if prefersMarkdown(r.Header.Get("Accept")) {
			w.Header().Set("Content-Location", location)
			md.ServeHTTP(w, r)
			return
		}
		player.ServeHTTP(w, r)
	})
}

// negotiatePage serves md to a client that accepts Markdown and answers 406 to
// one that does not. Content-Location names the page's .md address, built from
// the parameters in keep rather than copied from the request line.
func negotiatePage(md http.Handler, name string, keep ...string) http.Handler {
	return readOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept")
		if !markdownAcceptable(r.Header.Get("Accept")) {
			http.Error(w, "This address answers with Markdown (text/markdown).", http.StatusNotAcceptable)
			return
		}
		vals := url.Values{}
		for _, k := range keep {
			if v := r.URL.Query()[k]; len(v) > 0 {
				vals[k] = v
			}
		}
		loc := "/" + name + ".md"
		if q := vals.Encode(); q != "" {
			loc += "?" + q
		}
		w.Header().Set("Content-Location", loc)
		md.ServeHTTP(w, r)
	}))
}
