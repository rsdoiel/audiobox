package audiobox

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io/fs"
	"mime"
	"strings"
	"testing"
)

type webManifest struct {
	Name            string `json:"name"`
	ShortName       string `json:"short_name"`
	StartURL        string `json:"start_url"`
	Scope           string `json:"scope"`
	Display         string `json:"display"`
	BackgroundColor string `json:"background_color"`
	ThemeColor      string `json:"theme_color"`
	Icons           []struct {
		Src     string `json:"src"`
		Sizes   string `json:"sizes"`
		Type    string `json:"type"`
		Purpose string `json:"purpose"`
	} `json:"icons"`
}

func readHtdocs(t *testing.T, name string) []byte {
	t.Helper()
	b, err := fs.ReadFile(embeddedHtdocs, "htdocs/"+name)
	if err != nil {
		t.Fatalf("embedded htdocs/%s: %v", name, err)
	}
	return b
}

func TestPWAManifest(t *testing.T) {
	var m webManifest
	if err := json.Unmarshal(readHtdocs(t, "manifest.webmanifest"), &m); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if m.Name != "audiobox" || m.ShortName == "" {
		t.Errorf("name/short_name = %q/%q", m.Name, m.ShortName)
	}
	if m.StartURL != "/" || m.Scope != "/" {
		t.Errorf("start_url/scope = %q/%q, want / and /", m.StartURL, m.Scope)
	}
	if m.Display != "standalone" {
		t.Errorf("display = %q, want standalone", m.Display)
	}
	if m.BackgroundColor == "" || m.ThemeColor == "" {
		t.Error("background_color and theme_color must be set")
	}
	var any192, any512, maskable bool
	for _, ic := range m.Icons {
		img, err := png.Decode(bytes.NewReader(readHtdocs(t, strings.TrimPrefix(ic.Src, "/"))))
		if err != nil {
			t.Errorf("icon %s: %v", ic.Src, err)
			continue
		}
		b := img.Bounds()
		if b.Dx() != b.Dy() {
			t.Errorf("icon %s is %dx%d, want square", ic.Src, b.Dx(), b.Dy())
		}
		if want := ic.Sizes; want != "" && want != strings.Join([]string{itoa(b.Dx()), itoa(b.Dy())}, "x") {
			t.Errorf("icon %s declares %s but is %dx%d", ic.Src, want, b.Dx(), b.Dy())
		}
		if ic.Type != "image/png" {
			t.Errorf("icon %s type = %q", ic.Src, ic.Type)
		}
		switch {
		case ic.Purpose == "maskable" && b.Dx() >= 512:
			maskable = true
		case (ic.Purpose == "" || ic.Purpose == "any") && b.Dx() == 192:
			any192 = true
		case (ic.Purpose == "" || ic.Purpose == "any") && b.Dx() == 512:
			any512 = true
		}
	}
	if !any192 || !any512 || !maskable {
		t.Errorf("need 192 any, 512 any and 512 maskable icons; got 192=%v 512=%v maskable=%v", any192, any512, maskable)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestPWAIndexLinksManifestAndRegistersWorker(t *testing.T) {
	html := string(readHtdocs(t, "index.html"))
	for _, want := range []string{
		`<link rel="manifest" href="/manifest.webmanifest">`,
		`<meta name="theme-color"`,
		`<link rel="icon"`,
		`<link rel="apple-touch-icon"`,
		`serviceWorker.register("/sw.js")`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html lacks %s", want)
		}
	}
}

func TestPWAServiceWorkerNeverTouchesAPIOrAudio(t *testing.T) {
	sw := string(readHtdocs(t, "sw.js"))
	if !strings.Contains(sw, `"/api/"`) {
		t.Error("sw.js must name /api/ as a path it leaves alone (audio uses Range requests)")
	}
	if strings.Contains(sw, "cache.put") && !strings.Contains(sw, `request.mode === "navigate"`) {
		t.Error("sw.js caches something other than the page shell")
	}
}

func TestWebManifestMIMEType(t *testing.T) {
	if got := mime.TypeByExtension(".webmanifest"); !strings.HasPrefix(got, "application/manifest+json") {
		t.Errorf(".webmanifest served as %q, want application/manifest+json", got)
	}
}
