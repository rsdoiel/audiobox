package audiobox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// The discovery files (audiobox/DR-0003 item 4): what a Markdown Web client
// reads to find the service without being told. Both are read-only and sit
// behind the same Host, cross-site and CORS rules as every other route.

/** renderTOC returns the OPML outline of the service's pages: "Pages", then one outline for each group (such as "Library").
 *
 * Parameters:
 *   name  (string)   — the collection's name, untrusted
 *   host  (string)   — the Host the request was checked against
 *   pages ([]mdLink) — the pages, home first; each Path is the address to list
 *
 * Returns:
 *   string — the OPML document, text from tags escaped for XML
 *
 * Example:
 *   renderTOC("Music", "harvey.local:8010", []mdLink{{"Home", "/"}})
 */
func renderTOC(name, host string, pages []mdLink) string {
	title := mdClean(name)
	if title == "" {
		title = "audiobox"
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<opml version=\"2.0\">\n\t<head>\n")
	fmt.Fprintf(&b, "\t\t<title>%s</title>\n\t</head>\n\t<body>\n", xmlText(truncRunes(title, 48)))
	// The pages with no group go under "Pages"; each group is an outline of
	// its own after it, in the order the groups first appear.
	var groups []string
	byGroup := map[string][]mdLink{"": nil}
	for _, p := range pages {
		if _, seen := byGroup[p.Group]; !seen {
			groups = append(groups, p.Group)
		}
		byGroup[p.Group] = append(byGroup[p.Group], p)
	}
	for _, g := range append([]string{""}, groups...) {
		name := g
		if g == "" {
			name = "Pages"
		}
		fmt.Fprintf(&b, "\t\t<outline text=\"%s\">\n", xmlText(name))
		for _, p := range byGroup[g] {
			fmt.Fprintf(&b, "\t\t\t<outline text=\"%s\" url=\"%s\"></outline>\n", xmlText(p.Title), xmlText("http://"+host+p.Path))
		}
		b.WriteString("\t\t</outline>\n")
	}
	b.WriteString("\t</body>\n</opml>\n")
	return b.String()
}

// handleTOC answers /.well-known/toc.opml: home and every page in
// mdBrowsePages. Home is the bare address, which answers Markdown to a client
// that asks for it (audiobox/DR-0003). The others are at their .md addresses,
// the form a client shows (Content-Location) and matches to step through the
// outline: a plain path left cmarkbrowser's ] stuck on the first page.
func (c *Collection) handleTOC() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pages := []mdLink{{Title: "Home", Path: "/"}}
		for _, l := range mdBrowsePages {
			pages = append(pages, mdLink{Title: l.Title, Path: l.Path + ".md", Group: l.Group})
		}
		w.Header().Set("Content-Type", "text/x-opml; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fmt.Fprint(w, renderTOC(c.cfg.Name, r.Host, pages))
	}
}

// handleBonbonJSON answers /.well-known/bonbon.json with the search address.
// BonBon loads urlSearch + "?q=" + the words as it stands, so the address is
// absolute (built from the Host the request was checked against) and has no
// query; cmarkbrowser's discovery adds q={searchTerms} to the same form.
func handleBonbonJSON() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := json.Marshal(map[string]string{"urlSearch": "http://" + r.Host + "/search"})
		if err != nil {
			http.Error(w, "error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fmt.Fprintf(w, "%s\n", b)
	}
}
