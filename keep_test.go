package audiobox

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	fafa     = "Albums/Fond/01 Fafa.wav"
	fafaCopy = "Albums/Fond/01 Fafa(1).wav"
)

// keepPlanJSON is the plan route's answer, written out so the test does not
// depend on the server's Go types.
type keepPlanJSON struct {
	Keep      struct{ ID, File string } `json:"keep"`
	Drop      struct{ ID, File string } `json:"drop"`
	Why       string                    `json:"why"`
	HeldAt    string                    `json:"heldAt"`
	Playlists []struct {
		Name    string `json:"name"`
		Entries int    `json:"entries"`
	} `json:"playlists"`
}

// keepServer is the scratch library plus a byte-identical copy of one Fond
// track, so both kinds of repeat are there.
func keepServer(t *testing.T) *crossSiteServer {
	t.Helper()
	s := newCrossSiteServer(t, "")
	buildDuplicatesLibrary(t, s.col)
	src := filepath.Join(s.col.cfg.AudioDir, "Albums", "Fond", "02 Aï Haïra.wav")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.col.cfg.AudioDir, "Albums", "Fond", "02 Aï Haïra(1).wav"), data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAPIKeepPlanSaysWhySameRecordingOrByteIdentical(t *testing.T) {
	s := keepServer(t)
	before, tree := snapshot(t, s.col), treeOf(t, s.col.cfg.AudioDir)
	for _, c := range []struct{ keep, drop, why string }{
		{fafa, fafaCopy, "same recording"},
		{"Albums/Fond/02 Aï Haïra.wav", "Albums/Fond/02 Aï Haïra(1).wav", "byte-identical"},
	} {
		code, body := postJSON(t, s, "/api/merge/track/plan", map[string]string{"keep": c.keep, "drop": c.drop}, nil)
		if code != http.StatusOK {
			t.Fatalf("plan %s = %d\n%s", c.drop, code, body)
		}
		var p keepPlanJSON
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		held := filepath.Join(s.col.MergeHoldingDir(), c.drop)
		if p.Keep.File != c.keep || p.Drop.File != c.drop || p.Why != c.why || p.HeldAt != held || p.Keep.ID == "" || p.Drop.ID == "" {
			t.Errorf("plan %+v; want keep %q drop %q why %q heldAt %q", p, c.keep, c.drop, c.why, held)
		}
	}
	if snapshot(t, s.col) != before || !reflect.DeepEqual(treeOf(t, s.col.cfg.AudioDir), tree) {
		t.Error("planning changed a row or a file")
	}
	if _, err := os.Stat(s.col.MergeHoldingDir()); err == nil {
		t.Error("planning made the holding folder")
	}
}

func TestAPIKeepMovesTheDropFileToTheHoldingFolderAndRepointsPlaylists(t *testing.T) {
	s := keepServer(t)
	tracks, _ := s.col.GetTracksByAlbumDir("Albums/Fond")
	var keepID, dropID string
	for _, tr := range tracks {
		switch tr.ContentURL {
		case fafa:
			keepID = tr.ID
		case fafaCopy:
			dropID = tr.ID
		}
	}
	pid, err := s.col.SavePlaylist("fafa", []string{dropID})
	if err != nil || keepID == "" || dropID == "" {
		t.Fatalf("setup: %v %q %q", err, keepID, dropID)
	}
	rowsBefore := len(rowsOf(t, s.col))
	code, body := postJSON(t, s, "/api/merge/track", map[string]string{"keep": fafa, "drop": fafaCopy}, nil)
	if code != http.StatusOK {
		t.Fatalf("keep = %d\n%s", code, body)
	}
	var res MergeResult
	if err := json.Unmarshal([]byte(body), &res); err != nil || res.Held != 1 || res.Repointed != 1 || len(res.Errors) != 0 {
		t.Fatalf("result %+v (%v)\n%s", res, err, body)
	}
	if _, err := os.Stat(filepath.Join(s.col.cfg.AudioDir, fafaCopy)); err == nil {
		t.Error("the DROP file is still in the library")
	}
	if _, err := os.Stat(filepath.Join(s.col.MergeHoldingDir(), fafaCopy)); err != nil {
		t.Errorf("the DROP file is not in the holding folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.col.cfg.AudioDir, fafa)); err != nil {
		t.Errorf("the KEEP file is gone: %v", err)
	}
	if n := len(rowsOf(t, s.col)); n != rowsBefore-1 {
		t.Errorf("%d rows, want %d", n, rowsBefore-1)
	}
	got, err := s.col.LoadPlaylist(pid)
	if err != nil || len(got) != 1 || got[0].ID != keepID {
		t.Errorf("the playlist now holds %v (%v); want the KEEP track %s", got, err, keepID)
	}
	// still right after a scan and a sweep
	s.col.ScanDirectories()
	s.col.Sweep()
	if got, err := s.col.LoadPlaylist(pid); err != nil || len(got) != 1 || got[0].ID != keepID {
		t.Errorf("after a scan and sweep the playlist holds %v (%v)", got, err)
	}
	// run again: DROP is not a record any more
	if code, _ := postJSON(t, s, "/api/merge/track", map[string]string{"keep": fafa, "drop": fafaCopy}, nil); code != http.StatusNotFound {
		t.Errorf("second run = %d, want 404", code)
	}
}

func TestAPIKeepRefusesWhatIsNotARepeat(t *testing.T) {
	s := keepServer(t)
	before, tree := snapshot(t, s.col), treeOf(t, s.col.cfg.AudioDir)
	for _, c := range []struct {
		name, keep, drop string
		want             int
	}{
		{"an album folder", "Albums/Fond", "Albums/Fondo", http.StatusBadRequest},
		{"a folder as DROP", fafa, "Albums/Fond", http.StatusBadRequest},
		{"the same file", fafa, fafa, http.StatusBadRequest},
		{"two recordings", fafa, "Albums/Fond/03 Souba Souba.wav", http.StatusBadRequest},
		{"two albums", fafa, "Albums/Fondo/01-01- Fafa.wav", http.StatusBadRequest},
		{"an unknown file", fafa, "Albums/Fond/99 Nope.wav", http.StatusNotFound},
		{"no drop", fafa, "", http.StatusBadRequest},
	} {
		for _, route := range []string{"/api/merge/track/plan", "/api/merge/track"} {
			code, body := postJSON(t, s, route, map[string]string{"keep": c.keep, "drop": c.drop}, nil)
			if code != c.want || !strings.Contains(body, "error") {
				t.Errorf("%s %s = %d, want %d\n%s", route, c.name, code, c.want, body)
			}
		}
	}
	// and merge refuses a file
	if code, _ := postJSON(t, s, "/api/merge/plan", map[string]string{"keep": fafa, "drop": fafaCopy}, nil); code == http.StatusOK {
		t.Error("merge accepted two files")
	}
	if snapshot(t, s.col) != before || !reflect.DeepEqual(treeOf(t, s.col.cfg.AudioDir), tree) {
		t.Error("a refused keep changed a row or a file")
	}
	for _, route := range []string{"/api/merge/track/plan", "/api/merge/track"} {
		if r := s.do(t, "GET", route, nil); r.StatusCode == http.StatusOK {
			t.Errorf("GET %s answered 200", route)
		}
	}
}

func TestAPIKeepRefusesCrossSiteWrites(t *testing.T) {
	for name, hdr := range map[string]func(*crossSiteServer) map[string]string{
		"foreign Origin":            func(*crossSiteServer) map[string]string { return map[string]string{"Origin": "https://evil.example"} },
		"Sec-Fetch-Site cross-site": func(*crossSiteServer) map[string]string { return map[string]string{"Sec-Fetch-Site": "cross-site"} },
		"foreign Host": func(s *crossSiteServer) map[string]string {
			return map[string]string{"Host": "evil.example:" + itoa(s.port)}
		},
	} {
		for _, route := range []string{"/api/merge/track/plan", "/api/merge/track"} {
			s := keepServer(t)
			before, tree := snapshot(t, s.col), treeOf(t, s.col.cfg.AudioDir)
			code, _ := postJSON(t, s, route, map[string]string{"keep": fafa, "drop": fafaCopy}, hdr(s))
			if code != http.StatusForbidden {
				t.Errorf("%s with %s = %d, want 403", route, name, code)
			}
			if snapshot(t, s.col) != before || !reflect.DeepEqual(treeOf(t, s.col.cfg.AudioDir), tree) {
				t.Errorf("%s with %s changed a row or a file", route, name)
			}
		}
	}
}

func TestAPICompareTakesTwoFilesOfOneRepeat(t *testing.T) {
	s := keepServer(t)
	var got compareJSON
	apiJSON(t, s, "/api/duplicates/compare"+compareQuery(fafa, fafaCopy), &got)
	if len(got.Rows) != 1 || len(got.Rows[0].A) != 1 || len(got.Rows[0].B) != 1 {
		t.Fatalf("rows %+v; want one row with a file on each side", got.Rows)
	}
	a, b := got.Rows[0].A[0], got.Rows[0].B[0]
	if a.File != fafa || b.File != fafaCopy || a.Size <= 0 || a.Checksum == "" || len(got.Reasons) == 0 {
		t.Errorf("a %+v, b %+v, reasons %v", a, b, got.Reasons)
	}
	for _, c := range []struct{ a, b string }{
		{fafa, "Albums/Fond"},                  // a file and an album
		{fafa, "Albums/Fondo/01-01- Fafa.wav"}, // two albums
		{fafa, "Albums/Fond/03 Souba Souba.wav"},
	} {
		if r, _ := getBody(t, s, "/api/duplicates/compare"+compareQuery(c.a, c.b), nil); r.StatusCode != http.StatusBadRequest {
			t.Errorf("compare %q and %q = %d, want 400", c.a, c.b, r.StatusCode)
		}
	}
	if r, _ := getBody(t, s, "/api/duplicates/compare"+compareQuery(fafa, "Albums/Fond/99 Nope.wav"), nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("an unknown file = %d, want 404", r.StatusCode)
	}
	if r, page := getBody(t, s, "/duplicates/compare.md"+compareQuery(fafa, fafaCopy), nil); r.StatusCode != http.StatusOK || !strings.Contains(page, "Fafa") {
		t.Errorf("the Markdown page = %d\n%s", r.StatusCode, page)
	}
}

func TestAPIKeepRoutesAreInTheHelp(t *testing.T) {
	s := keepServer(t)
	_, help := getBody(t, s, "/api/help", nil)
	for _, want := range []string{"/api/merge/track/plan", "POST /api/merge/track "} {
		if !strings.Contains(help, want) {
			t.Errorf("/api/help does not list %q", want)
		}
	}
}
