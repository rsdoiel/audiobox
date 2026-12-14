package audiobox

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestNormalizeNameFoldsTheDifferencesTheAuthorSees(t *testing.T) {
	same := [][2]string{
		{"Edgar Meyer & Chris Thile", "Edgar Meyer and Chris Thile"},
		{"Edgar-Meyer-&-Chris-Thile", "edgar meyer AND chris thile"},
		{"T.N.K. (Tomorrow Never Knows)", "T_N_K_ (Tomorrow Never Knows)"},
		{"Chérie Lé", "Cherie Le"},
		{"Fafa (1)", "Fafa"},
		{"  Sound   and  Color ", "Sound and Color"},
	}
	for _, p := range same {
		if a, b := normalizeName(p[0]), normalizeName(p[1]); a != b {
			t.Errorf("normalizeName(%q) = %q, normalizeName(%q) = %q; want equal", p[0], a, p[1], b)
		}
	}
	if normalizeName("Fond") == normalizeName("Fondo") {
		t.Error("Fond and Fondo normalise equal; they are only close")
	}
}

func TestReleaseMarkersAreSeparatedFromTheBaseName(t *testing.T) {
	base, marks := splitReleaseMarkers("801 Live (American Release)")
	if base != "801" {
		t.Errorf("base = %q, want %q", base, "801")
	}
	want := []string{"american", "live", "release"}
	if !reflect.DeepEqual(marks, want) {
		t.Errorf("markers = %v, want %v", marks, want)
	}
	base, marks = splitReleaseMarkers("Fond")
	if base != "fond" || len(marks) != 0 {
		t.Errorf("Fond: base %q markers %v", base, marks)
	}
}

func TestEditDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		n    int
	}{{"fond", "fondo", 1}, {"", "abc", 3}, {"same", "same", 0}, {"kitten", "sitting", 3}} {
		if got := editDistance(c.a, c.b); got != c.n {
			t.Errorf("editDistance(%q,%q) = %d, want %d", c.a, c.b, got, c.n)
		}
	}
}

// album builds an albumFacts without a database.
func album(dir, name string, tags []string, artist string, titles ...string) albumFacts {
	var tr []AudioInfo
	for i, ti := range titles {
		tr = append(tr, AudioInfo{Name: ti, InAlbum: tags[0], TrackNumber: i + 1,
			Checksum: dir + "/" + ti, ByArtist: []Agent{{Type: "Person", Name: artist}}})
	}
	return newAlbumFacts(Album{Name: name, DisplayName: name, Dir: dir}, tr)
}

func TestScoreAlbums(t *testing.T) {
	cases := []struct {
		label string
		a, b  albumFacts
		class string // "" means not a candidate
	}{
		{"one album, two folders, near names", album("A/Fond", "Fond", []string{"Fond"}, "VFT", "Fafa", "Mali", "Paradise"),
			album("A/Fondo", "Fondo", []string{"Fondo"}, "VFT", "Fafa", "Mali", "Paradise"), ClassDuplicate},
		{"and and ampersand", album("A/x", "Edgar Meyer & Chris Thile", []string{"E"}, "EM", "One", "Two"),
			album("A/y", "Edgar Meyer And Chris Thile", []string{"E"}, "EM", "One", "Two"), ClassDuplicate},
		{"release markers differ and titles differ", album("A/801-Live", "801 Live", []string{"801 Live"}, "801", "Lagrima", "Rongworng", "Reprise"),
			album("A/801-Live-US", "801 Live (American Release)", []string{"801 Live"}, "801", "Lagrima", "Rongwrong"), ClassRelease},
		{"same name and titles but a marker differs", album("A/x", "Foo", []string{"Foo"}, "B", "One", "Two"),
			album("A/y", "Foo (Deluxe Edition)", []string{"Foo"}, "B", "One", "Two"), ClassRelease},
		{"all of one is inside the other", album("A/big", "Sound and Color", []string{"S"}, "AS", "One", "Two", "Three"),
			album("A/small", "Mixtape", []string{"S"}, "AS", "Two"), ClassDuplicate},
		{"name alone is not evidence", album("A/x", "Greatest Hits", []string{"G"}, "Beatles", "Help", "Yesterday"),
			album("A/y", "Greatest Hits", []string{"G"}, "Stones", "Angie", "Satisfaction"), ""},
		{"close names, other artist and titles", album("A/x", "Live", []string{"Live"}, "A", "One", "Two"),
			album("A/y", "Love", []string{"Love"}, "A", "Three", "Four"), ""},
		{"unrelated", album("A/x", "Alpha", []string{"A"}, "X", "One"), album("A/y", "Omega", []string{"O"}, "Y", "Two"), ""},
	}
	for _, c := range cases {
		p, ok := scoreAlbums(c.a, c.b)
		got := ""
		if ok {
			got = p.Class
		}
		if got != c.class {
			t.Errorf("%s: class %q, want %q (reasons %v)", c.label, got, c.class, p.Reasons)
		}
		if ok && len(p.Reasons) == 0 {
			t.Errorf("%s: a candidate must say why", c.label)
		}
	}
}

// snapshot is the library's rows and files, to show a finder changes neither.
func snapshot(t *testing.T, col *Collection) string {
	t.Helper()
	var out string
	rows, err := col.db.Query("SELECT id, content_url, checksum, updated FROM audio_files ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var a, b, c, d string
		if err := rows.Scan(&a, &b, &c, &d); err != nil {
			t.Fatal(err)
		}
		out += a + b + c + d + "\n"
	}
	var files []string
	filepath.Walk(col.cfg.AudioDir, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			files = append(files, p+"|"+info.ModTime().String())
		}
		return nil
	})
	sort.Strings(files)
	for _, f := range files {
		out += f + "\n"
	}
	return out
}

func TestFindDuplicateAlbumsOnTheScratchLibrary(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	buildDuplicatesLibrary(t, col)
	if err := col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, col)

	pairs, err := col.FindDuplicateAlbums()
	if err != nil {
		t.Fatalf("FindDuplicateAlbums: %v", err)
	}
	got := map[string]string{}
	for _, p := range pairs {
		a, b := filepath.Base(p.A.Dir), filepath.Base(p.B.Dir)
		if a > b {
			a, b = b, a
		}
		got[a+" + "+b] = p.Class
	}
	want := map[string]string{
		"Fond + Fondo": ClassDuplicate,
		"Edgar-Meyer-&-Chris-Thile + Edgar-Meyer-and-Chris-Thile": ClassDuplicate,
		"801-Live + 801-Live-(American-Release)":                  ClassRelease,
		"Mixtape + Sound-and-Color":                               ClassDuplicate,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pairs = %v\nwant    %v", got, want)
	}
	for i := 1; i < len(pairs); i++ {
		if pairs[i-1].Score < pairs[i].Score {
			t.Errorf("pairs are not strongest first: %d then %d", pairs[i-1].Score, pairs[i].Score)
		}
	}
	if after := snapshot(t, col); after != before {
		t.Error("the finder changed a row or a file")
	}
}
