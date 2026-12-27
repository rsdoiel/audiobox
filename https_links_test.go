package audiobox

import (
	"io"
	"log"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
)

// A page fetched over HTTPS links to HTTPS: the plain port does not answer on
// an https address, so an http link built from the Host would be broken.
func TestLinksOverHTTPSKeepToHTTPS(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	t.Cleanup(cleanup)
	browseFixture(t, col)

	srv := httptest.NewUnstartedServer(nil)
	col.cfg.HTTPSPort = srv.Listener.Addr().(*net.TCPAddr).Port
	logger := log.New(io.Discard, "", 0)
	h, err := col.newHandler(logger, &listenerManager{}, &shareState{}, make(chan struct{}), 1)
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	srv.StartTLS()
	t.Cleanup(srv.Close)

	for _, path := range []string{
		"/search.m3u?q=Song", "/album.m3u?dir=album-a",
		"/.well-known/toc.opml", "/.well-known/bonbon.json", "/opensearch.xml",
	} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		// The XML namespaces are http addresses, and are not links to here.
		host := strings.TrimPrefix(srv.URL, "https://")
		if resp.StatusCode != 200 || !strings.Contains(string(b), srv.URL) || strings.Contains(string(b), "http://"+host) {
			t.Errorf("%s: %d %s", path, resp.StatusCode, b)
		}
	}
}
