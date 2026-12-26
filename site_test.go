package audiobox

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func readSiteFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

/** TestSitePublishesAndLinksEveryPage checks the website: every Markdown page
 * is in website.mak's PAGE_ORDER, has its HTML page and is in the table of
 * contents, and every manual page is linked from the user manual (issue #9).
 * Run `make -f website.mak` when it fails.
 */
func TestSitePublishesAndLinksEveryPage(t *testing.T) {
	m := regexp.MustCompile(`(?m)^PAGE_ORDER *= *(.*)$`).FindStringSubmatch(readSiteFile(t, "website.mak"))
	if m == nil {
		t.Fatal("website.mak has no PAGE_ORDER line")
	}
	order := strings.Fields(m[1])
	pages, _ := filepath.Glob("*.md")
	manual := readSiteFile(t, "user_manual.md")
	toc := readSiteFile(t, ".well-known/toc.opml")
	for _, p := range pages {
		if p == "TODO.md" || p == "index.md" {
			continue
		}
		if !slices.Contains(order, p) {
			t.Errorf("%s is not in PAGE_ORDER", p)
		}
		html, published := strings.TrimSuffix(p, ".md")+".html", p
		if p == "README.md" {
			html, published = "index.html", "index.md"
		}
		if !strings.Contains(readSiteFile(t, html), `href="`+published+`"`) {
			t.Errorf("%s does not name its Markdown page %s", html, published)
		}
		if !strings.Contains(toc, "/audiobox/"+published+`"`) {
			t.Errorf("toc.opml does not list %s", published)
		}
		if strings.HasPrefix(p, "audiobox") && !strings.Contains(manual, "]("+p+")") {
			t.Errorf("user_manual.md does not link to %s", p)
		}
	}
	// A link to a page of this site must name a page that is published.
	link := regexp.MustCompile(`\]\(([A-Za-z0-9_.-]+\.md)(#[^)]*)?\)`)
	for _, p := range order {
		for _, l := range link.FindAllStringSubmatch(readSiteFile(t, p), -1) {
			if !slices.Contains(order, l[1]) {
				t.Errorf("%s links to %s, which is not published", p, l[1])
			}
		}
	}
	if readSiteFile(t, "index.md") != readSiteFile(t, "README.md") {
		t.Error("index.md is not a copy of README.md")
	}
	if _, err := os.Stat(".nojekyll"); err != nil {
		t.Error("no .nojekyll, so GitHub Pages would hide /.well-known/")
	}
}
