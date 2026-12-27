package audiobox

import (
	"net/http"
	"strings"
	"testing"
)

// The service worker carries the server's version, so a new release is a new
// worker to the browser and its copy of the player is replaced.
func TestServiceWorkerCarriesTheVersion(t *testing.T) {
	s := newCrossSiteServer(t, "")
	resp, body := getBody(t, s, "/sw.js", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /sw.js = %d", resp.StatusCode)
	}
	if strings.Contains(body, "__AUDIOBOX_VERSION__") || !strings.Contains(body, `"`+Version+`"`) {
		t.Errorf("no version %q in:\n%s", Version, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control %q", cc)
	}
}
