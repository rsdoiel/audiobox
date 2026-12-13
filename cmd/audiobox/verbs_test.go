package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wavTrack describes one scratch track: where it lives under ~/Audio/Music and
// the tags a WAV can carry in its RIFF LIST/INFO chunk.
type wavTrack struct {
	dir, file                   string
	artist, title, album, genre string
}

// writeWAV writes a short silent PCM WAV with INFO tags, so scan reads real
// metadata from a real file (no ffmpeg needed).
func writeWAV(t *testing.T, path string, tr wavTrack) {
	t.Helper()
	var info bytes.Buffer
	info.WriteString("INFO")
	for _, f := range []struct{ id, val string }{
		{"IART", tr.artist}, {"INAM", tr.title}, {"IPRD", tr.album}, {"IGNR", tr.genre},
	} {
		if f.val == "" {
			continue
		}
		v := append([]byte(f.val), 0)
		info.WriteString(f.id)
		binary.Write(&info, binary.LittleEndian, uint32(len(v)))
		info.Write(v)
		if len(v)%2 == 1 {
			info.WriteByte(0)
		}
	}
	var body bytes.Buffer
	body.WriteString("WAVE")
	body.WriteString("fmt ")
	binary.Write(&body, binary.LittleEndian, uint32(16))
	binary.Write(&body, binary.LittleEndian, []uint16{1, 1}) // PCM, mono
	binary.Write(&body, binary.LittleEndian, uint32(8000))
	binary.Write(&body, binary.LittleEndian, uint32(16000))
	binary.Write(&body, binary.LittleEndian, []uint16{2, 16})
	body.WriteString("LIST")
	binary.Write(&body, binary.LittleEndian, uint32(info.Len()))
	body.Write(info.Bytes())
	body.WriteString("data")
	binary.Write(&body, binary.LittleEndian, uint32(1600))
	body.Write(make([]byte, 1600))
	var out bytes.Buffer
	out.WriteString("RIFF")
	binary.Write(&out, binary.LittleEndian, uint32(body.Len()))
	out.Write(body.Bytes())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// libraryHome returns a HOME holding an initialised collection that has
// scanned the given tracks.
func libraryHome(t *testing.T, tracks ...wavTrack) string {
	t.Helper()
	home := freshHome(t)
	for _, tr := range tracks {
		writeWAV(t, filepath.Join(home, "Audio", "Music", tr.dir, tr.file), tr)
	}
	if r := runAudiobox(t, home, "scan"); r.code != 0 {
		t.Fatalf("scan: exit %d: %s", r.code, r.stderr)
	}
	return home
}

var (
	trackJazz = wavTrack{"Quartet/Blue", "01.wav", "Quartet", "Blue Tune", "Blue", "Jazz"}
	trackRock = wavTrack{"Band/Loud", "01.wav", "Band", "Loud Tune", "Loud", "Rock"}
)

// list genres and list folders answer like the other list categories: text by
// default, a keyed object under -fmt json, and an empty listing is exit 0.
func TestListGenresAndFolders(t *testing.T) {
	home := libraryHome(t, trackJazz, trackRock)

	r := runAudiobox(t, home, "list", "genres")
	if r.code != 0 || !strings.Contains(r.stdout, "Jazz") || !strings.Contains(r.stdout, "Rock") {
		t.Errorf("list genres: exit %d, stdout %q", r.code, r.stdout)
	}
	r = runAudiobox(t, home, "-fmt", "json", "list", "genres")
	var g struct {
		Genres []string `json:"genres"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &g); err != nil || len(g.Genres) != 2 {
		t.Errorf("list genres json: %v, %q", err, r.stdout)
	}

	r = runAudiobox(t, home, "list", "folders")
	if r.code != 0 || !strings.Contains(r.stdout, "Quartet") || !strings.Contains(r.stdout, "Band") {
		t.Errorf("list folders: exit %d, stdout %q", r.code, r.stdout)
	}
	r = runAudiobox(t, home, "-fmt", "json", "list", "folders")
	var f struct {
		Folders []struct {
			Path       string `json:"path"`
			Name       string `json:"name"`
			TrackCount int    `json:"trackCount"`
		} `json:"folders"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &f); err != nil || len(f.Folders) == 0 {
		t.Fatalf("list folders json: %v, %q", err, r.stdout)
	}
	total := 0
	for _, e := range f.Folders {
		total += e.TrackCount
	}
	if total == 0 {
		t.Errorf("no folder reports a track: %+v", f.Folders)
	}

	empty := freshHome(t)
	for _, c := range []string{"genres", "folders"} {
		if r := runAudiobox(t, empty, "list", c); r.code != 0 {
			t.Errorf("list %s on an empty collection: exit %d, want 0", c, r.code)
		}
	}
}

// The list help names the new categories.
func TestListHelpNamesGenresAndFolders(t *testing.T) {
	for _, w := range []string{"genres", "folders"} {
		if !strings.Contains(helpList, w) {
			t.Errorf("help list does not mention %q", w)
		}
	}
}
