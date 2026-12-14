package audiobox

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
)

// handleMDDuplicates is the Markdown page of the duplicates finder
// (audiobox/DS-0004): candidate pairs of albums and the repeats inside one
// album, as one paged list. It only reads; it tells the reader which command
// merges a pair and never merges anything itself. Names come from tags and
// folders, so each goes through mdLabel or mdEscape.
func (c *Collection) handleMDDuplicates(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, count, start, ok := mdPageParams(w, r, "")
		if !ok {
			return
		}
		rep, err := c.FindDuplicates()
		if err != nil {
			mdServerError(w, logger, "duplicates", err)
			return
		}
		albumLink := func(a Album) string {
			return fmt.Sprintf("[%s](/album?dir=%s)", mdLabel(a.DisplayName), url.QueryEscape(a.Dir))
		}
		writeMarkdown(w, http.StatusOK, renderMDList(mdList{
			Title: "Duplicates", Noun: "findings", Total: len(rep.Pairs) + len(rep.Repeats),
			Line: func(i int) string {
				if i <= len(rep.Pairs) {
					p := rep.Pairs[i-1]
					line := fmt.Sprintf("%d. %s, score %d: %s and %s", i, p.Class, p.Score, albumLink(p.A), albumLink(p.B))
					for _, why := range p.Reasons {
						line += "\n   - " + mdEscape(why)
					}
					line += fmt.Sprintf("\n   - [Compare these two side by side](/duplicates/compare?a=%s&b=%s)",
						url.QueryEscape(p.A.Dir), url.QueryEscape(p.B.Dir))
					if p.Class == ClassDuplicate {
						line += fmt.Sprintf("\n   - To merge, run audiobox merge with these two folders, the one to keep first: %s %s",
							mdLabel(p.A.Dir), mdLabel(p.B.Dir))
					}
					return line
				}
				rp := rep.Repeats[i-len(rep.Pairs)-1]
				line := fmt.Sprintf("%d. repeated inside %s: %s", i, albumLink(rp.Album), mdLabel(rp.Title))
				for _, f := range rp.Files {
					line += "\n   - " + mdLabel(f)
				}
				return line
			},
			Link: mdPagerLink("", "", count),
		}, start, count))
	}
}
