package audiobox

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// postJSON sends a JSON body the way the player does and returns the status
// and the body.
func postJSON(t *testing.T, s *crossSiteServer, path string, body any, hdr map[string]string) (int, string) {
	t.Helper()
	raw, ok := body.(string)
	if !ok {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		raw = string(b)
	}
	req, err := http.NewRequest("POST", s.srv.URL+path, strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, sb.String()
}

// treeOf lists every file under dir, relative, sorted.
func treeOf(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// rowsOf is the library's rows without their random ids.
func rowsOf(t *testing.T, col *Collection) []string {
	t.Helper()
	rows, err := col.db.Query("SELECT content_url, checksum FROM audio_files ORDER BY content_url")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var u, c string
		if err := rows.Scan(&u, &c); err != nil {
			t.Fatal(err)
		}
		out = append(out, u+"|"+c)
	}
	return out
}

func TestAPIMergePlanIsTheCLIPlanAndChangesNothing(t *testing.T) {
	s := duplicatesServer(t)
	before, tree := snapshot(t, s.col), treeOf(t, s.col.cfg.AudioDir)
	code, body := postJSON(t, s, "/api/merge/plan", map[string]string{"keep": "Albums/Fond", "drop": "Albums/Fondo"}, nil)
	if code != http.StatusOK {
		t.Fatalf("POST /api/merge/plan = %d\n%s", code, body)
	}
	want, err := s.col.PlanMerge("Albums/Fond", "Albums/Fondo")
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := json.Marshal(want)
	var a, b any
	json.Unmarshal([]byte(body), &a)
	json.Unmarshal(wantJSON, &b)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("the route's plan differs from PlanMerge's:\nroute %s\nwant  %s", body, wantJSON)
	}
	if snapshot(t, s.col) != before || !reflect.DeepEqual(treeOf(t, s.col.cfg.AudioDir), tree) {
		t.Error("planning changed a row or a file")
	}
	if _, err := os.Stat(s.col.MergeHoldingDir()); err == nil {
		t.Error("planning made the holding folder")
	}
}

// The route and the CLI's --yes are one code path: the same tree, the same
// rows and the same holding folder.
func TestAPIMergeDoesWhatMergeYesDoes(t *testing.T) {
	viaRoute := duplicatesServer(t)
	code, body := postJSON(t, viaRoute, "/api/merge", map[string]string{"keep": "Albums/Fondo", "drop": "Albums/Fond"}, nil)
	if code != http.StatusOK {
		t.Fatalf("POST /api/merge = %d\n%s", code, body)
	}
	var res MergeResult
	if err := json.Unmarshal([]byte(body), &res); err != nil || res.Held != 12 || len(res.Errors) != 0 {
		t.Fatalf("result %+v (%v), want 12 held and no errors\n%s", res, err, body)
	}

	direct := duplicatesServer(t)
	plan, err := direct.col.PlanMerge("Albums/Fondo", "Albums/Fond")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := direct.col.ExecuteMerge(plan); err != nil {
		t.Fatal(err)
	}
	if got, want := treeOf(t, viaRoute.col.cfg.AudioDir), treeOf(t, direct.col.cfg.AudioDir); !reflect.DeepEqual(got, want) {
		t.Errorf("trees differ:\nroute  %v\ndirect %v", got, want)
	}
	if got, want := treeOf(t, viaRoute.col.MergeHoldingDir()), treeOf(t, direct.col.MergeHoldingDir()); !reflect.DeepEqual(got, want) || len(got) != 12 {
		t.Errorf("holding folders differ or are not 12 files:\nroute  %v\ndirect %v", got, want)
	}
	if got, want := rowsOf(t, viaRoute.col), rowsOf(t, direct.col); !reflect.DeepEqual(got, want) {
		t.Errorf("rows differ:\nroute  %v\ndirect %v", got, want)
	}
}

func TestAPIMergeKeepsPlaylistsThatNameBothAlbums(t *testing.T) {
	s := duplicatesServer(t)
	var ids []string
	for _, dir := range []string{"Albums/Fond", "Albums/Fondo"} {
		tracks, err := s.col.GetTracksByAlbumDir(dir)
		if err != nil || len(tracks) < 3 {
			t.Fatalf("%s: %v %d", dir, err, len(tracks))
		}
		for _, tr := range tracks[:3] {
			ids = append(ids, tr.ID)
		}
	}
	pid, err := s.col.SavePlaylist("both", ids)
	if err != nil {
		t.Fatal(err)
	}
	if code, body := postJSON(t, s, "/api/merge", map[string]string{"keep": "Albums/Fondo", "drop": "Albums/Fond"}, nil); code != http.StatusOK {
		t.Fatalf("merge = %d\n%s", code, body)
	}
	if err := s.col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.col.Sweep(); err != nil {
		t.Fatal(err)
	}
	got, err := s.col.LoadPlaylist(pid)
	if err != nil || len(got) != len(ids) {
		t.Errorf("the playlist lists %d tracks after the merge, a scan and a sweep; want %d (%v)", len(got), len(ids), err)
	}
}

func TestAPIMergeRefusesWhatMergeRefuses(t *testing.T) {
	s := duplicatesServer(t)
	before, tree := snapshot(t, s.col), treeOf(t, s.col.cfg.AudioDir)
	for _, c := range []struct {
		name string
		body any
		want int
	}{
		{"a release pair", map[string]string{"keep": "Albums/801-Live", "drop": "Albums/801-Live-(American-Release)"}, http.StatusBadRequest},
		{"unrelated albums", map[string]string{"keep": "Albums/Fond", "drop": "Albums/Sound-and-Color"}, http.StatusBadRequest},
		{"the same album", map[string]string{"keep": "Albums/Fond", "drop": "Albums/Fond"}, http.StatusBadRequest},
		{"an unknown album", map[string]string{"keep": "Albums/Fond", "drop": "Albums/Nope"}, http.StatusNotFound},
		{"no drop", map[string]string{"keep": "Albums/Fond"}, http.StatusBadRequest},
		{"not JSON", "keep=Albums/Fond", http.StatusBadRequest},
	} {
		for _, route := range []string{"/api/merge/plan", "/api/merge"} {
			code, body := postJSON(t, s, route, c.body, nil)
			if code != c.want {
				t.Errorf("%s %s = %d, want %d\n%s", route, c.name, code, c.want, body)
			}
			if !strings.Contains(body, "error") {
				t.Errorf("%s %s: no reason in %s", route, c.name, body)
			}
		}
	}
	if snapshot(t, s.col) != before || !reflect.DeepEqual(treeOf(t, s.col.cfg.AudioDir), tree) {
		t.Error("a refused merge changed a row or a file")
	}
	for _, route := range []string{"/api/merge/plan", "/api/merge"} {
		if r := s.do(t, "GET", route, nil); r.StatusCode == http.StatusOK {
			t.Errorf("GET %s answered 200; it only takes POST", route)
		}
	}
}

// A page on another site, or a request for another Host, cannot make the
// server move files.
func TestAPIMergeRefusesCrossSiteWrites(t *testing.T) {
	for name, hdr := range map[string]func(*crossSiteServer) map[string]string{
		"foreign Origin":            func(*crossSiteServer) map[string]string { return map[string]string{"Origin": "https://evil.example"} },
		"Origin null":               func(*crossSiteServer) map[string]string { return map[string]string{"Origin": "null"} },
		"Sec-Fetch-Site cross-site": func(*crossSiteServer) map[string]string { return map[string]string{"Sec-Fetch-Site": "cross-site"} },
		"Sec-Fetch-Site same-site":  func(*crossSiteServer) map[string]string { return map[string]string{"Sec-Fetch-Site": "same-site"} },
		"foreign Host": func(s *crossSiteServer) map[string]string {
			return map[string]string{"Host": "evil.example:" + itoa(s.port)}
		},
	} {
		for _, route := range []string{"/api/merge/plan", "/api/merge"} {
			s := duplicatesServer(t)
			before, tree := snapshot(t, s.col), treeOf(t, s.col.cfg.AudioDir)
			code, body := postJSON(t, s, route, map[string]string{"keep": "Albums/Fondo", "drop": "Albums/Fond"}, hdr(s))
			if code != http.StatusForbidden {
				t.Errorf("%s with %s = %d, want 403\n%s", route, name, code, body)
			}
			if snapshot(t, s.col) != before || !reflect.DeepEqual(treeOf(t, s.col.cfg.AudioDir), tree) {
				t.Errorf("%s with %s changed a row or a file", route, name)
			}
		}
	}
}

func TestAPIMergeRoutesAreInTheHelp(t *testing.T) {
	s := duplicatesServer(t)
	_, help := getBody(t, s, "/api/help", nil)
	for _, want := range []string{"/api/merge/plan", "POST /api/merge "} {
		if !strings.Contains(help, want) {
			t.Errorf("/api/help does not list %q", want)
		}
	}
}
