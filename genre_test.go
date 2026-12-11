package audiobox

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitGenres(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"Rock", []string{"Rock"}},
		{"  Rock  ", []string{"Rock"}},
		{"Rock;Pop", []string{"Rock", "Pop"}},
		{"Rock; Pop ;", []string{"Rock", "Pop"}},
		{"Rock\x00Pop", []string{"Rock", "Pop"}},
		{"R&B/Soul", []string{"R&B/Soul"}},
	}
	for _, tc := range cases {
		got := SplitGenres(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("SplitGenres(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func addGenreTrack(t *testing.T, col *Collection, suffix, genre string) AudioInfo {
	t.Helper()
	info := sampleInfo(suffix)
	info.Genre = genre
	info.ContentURL = filepath.Join(testMusicDir, "genre", suffix+".mp3")
	if _, err := col.Create(info); err != nil {
		t.Fatalf("Create: %v", err)
	}
	return info
}

func TestGetGenres(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()

	addGenreTrack(t, col, "a", "Rock")
	addGenreTrack(t, col, "b", "rock")
	addGenreTrack(t, col, "c", "Rock;Pop")
	addGenreTrack(t, col, "d", "Alternative Rock")
	addGenreTrack(t, col, "e", "")

	got, err := col.GetGenres()
	if err != nil {
		t.Fatalf("GetGenres: %v", err)
	}
	want := []string{"Alternative Rock", "Pop", "Rock"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetGenres = %q, want %q", got, want)
	}
}

func TestQueryTracks_GenreExact(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()

	addGenreTrack(t, col, "a", "Rock")
	addGenreTrack(t, col, "b", "rock")
	addGenreTrack(t, col, "c", "Rock;Pop")
	addGenreTrack(t, col, "d", "Alternative Rock")
	addGenreTrack(t, col, "e", "Jazz")

	got, err := col.QueryTracks(TrackQueryOptions{Genre: "Rock"})
	if err != nil {
		t.Fatalf("QueryTracks: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("genre Rock: got %d tracks, want 3 (Rock, rock, Rock;Pop; not Alternative Rock)", len(got))
	}
	got, _ = col.QueryTracks(TrackQueryOptions{Genre: "pop"})
	if len(got) != 1 {
		t.Errorf("genre pop: got %d tracks, want 1", len(got))
	}
}

func TestHandleListGenresAndTracksByGenre(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	addGenreTrack(t, col, "a", "Rock")
	addGenreTrack(t, col, "b", "Jazz")

	logger := log.New(io.Discard, "", 0)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/list/genres", col.handleListGenres(logger))
	mux.HandleFunc("GET /api/tracks", col.handleQueryTracks(logger))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/list/genres")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var genres []string
	if err := json.NewDecoder(resp.Body).Decode(&genres); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(genres, []string{"Jazz", "Rock"}) {
		t.Errorf("genres = %q", genres)
	}

	resp2, err := http.Get(srv.URL + "/api/tracks?genre=Jazz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	var tracks []AudioInfo
	if err := json.NewDecoder(resp2.Body).Decode(&tracks); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(tracks) != 1 || tracks[0].Genre != "Jazz" {
		t.Errorf("tracks by genre = %+v", tracks)
	}
}
