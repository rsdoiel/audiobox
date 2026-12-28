package audiobox

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"testing"
)

// Theater/ and Books/ have their own tabs in the player, so the music lists
// leave them out. A folder of the same name deeper in the tree is music.
func TestListShelves(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	add := func(path, name string) {
		t.Helper()
		_, err := col.Create(AudioInfo{
			SchemaType: "MusicRecording", Name: name, Genre: name,
			ContentURL: filepath.FromSlash(path),
			ByArtist:   []Agent{{Type: "Person", Name: name}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	add("Music/Album/a.mp3", "Song")
	add("Music/Books/b.mp3", "Deep")
	add("Theater/Play/c.mp3", "Act")
	add("Books/Novel/d.mp3", "Chapter")

	albums := func(t *testing.T, c handlerCase) []string {
		t.Helper()
		w := httptest.NewRecorder()
		col.handleListAlbums(log.New(io.Discard, "", 0))(w, httptest.NewRequest("GET", "/api/list/albums?"+c.query, nil))
		if w.Code != c.code {
			t.Fatalf("%q: status %d, want %d", c.query, w.Code, c.code)
		}
		var got []Album
		var dirs []string
		if c.code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			for _, a := range got {
				dirs = append(dirs, filepath.ToSlash(a.Dir))
			}
		}
		slices.Sort(dirs)
		return dirs
	}
	for _, c := range []handlerCase{
		{"", 200, []string{"Music/Album", "Music/Books"}},
		{"shelf=theater", 200, []string{"Theater/Play"}},
		{"shelf=books", 200, []string{"Books/Novel"}},
		{"shelf=theater&exclude=" + url.QueryEscape("Theater"), 200, nil},
		{"shelf=nope", 400, nil},
	} {
		if got := albums(t, c); !slices.Equal(got, c.want) {
			t.Errorf("%q: albums %q, want %q", c.query, got, c.want)
		}
	}

	for name, h := range map[string]func() ([]string, error){
		"artists": func() ([]string, error) { return listStrings(t, col.handleListArtists, "") },
		"genres":  func() ([]string, error) { return listStrings(t, col.handleListGenres, "") },
		"titles":  func() ([]string, error) { return listStrings(t, col.handleListTitles, "") },
	} {
		got, err := h()
		if want := []string{"Deep", "Song"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
}

type handlerCase struct {
	query string
	code  int
	want  []string
}

func listStrings(t *testing.T, mk func(*log.Logger) http.HandlerFunc, query string) ([]string, error) {
	t.Helper()
	w := httptest.NewRecorder()
	mk(log.New(io.Discard, "", 0))(w, httptest.NewRequest("GET", "/?"+query, nil))
	var got []string
	err := json.Unmarshal(w.Body.Bytes(), &got)
	return got, err
}
