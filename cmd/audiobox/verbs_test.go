package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	audiobox "github.com/rsdoiel/audiobox"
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

// trackIDs returns the IDs of every track in the collection, in search order.
func trackIDs(t *testing.T, home string) []string {
	t.Helper()
	r := runAudiobox(t, home, "-fmt", "json", "search", "Tune")
	var items []struct{ ID string }
	if err := json.Unmarshal([]byte(r.stdout), &items); err != nil || len(items) == 0 {
		t.Fatalf("no tracks to use: %v, %q", err, r.stdout)
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	return ids
}

// playlistIDByName finds a saved playlist's ID through list, as a script would.
func playlistIDByName(t *testing.T, home, name string) string {
	t.Helper()
	r := runAudiobox(t, home, "-fmt", "json", "playlist", "list")
	var l struct {
		Playlists []struct {
			ID, Name   string
			TrackCount int `json:"trackCount"`
		} `json:"playlists"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &l); err != nil {
		t.Fatalf("playlist list json: %v, %q", err, r.stdout)
	}
	for _, p := range l.Playlists {
		if p.Name == name {
			return p.ID
		}
	}
	t.Fatalf("no playlist %q in %q", name, r.stdout)
	return ""
}

// playlist: save, list, show, export, import and delete, through the binary.
func TestPlaylistVerbs(t *testing.T) {
	home := libraryHome(t, trackJazz, trackRock)
	ids := trackIDs(t, home)

	if r := runAudiobox(t, home, "playlist", "list"); r.code != 0 {
		t.Errorf("list when empty: exit %d, want 0", r.code)
	}

	r := runAudiobox(t, home, "playlist", "save", "Mix", ids[0], ids[1])
	if r.code != 0 {
		t.Fatalf("save: exit %d: %s", r.code, r.stderr)
	}
	id := playlistIDByName(t, home, "Mix")
	if !strings.Contains(r.stdout, id) {
		t.Errorf("save did not print the new ID %s: %q", id, r.stdout)
	}

	r = runAudiobox(t, home, "playlist", "list")
	if r.code != 0 || !strings.Contains(r.stdout, "Mix") || !strings.Contains(r.stdout, id) {
		t.Errorf("list: exit %d, %q", r.code, r.stdout)
	}

	r = runAudiobox(t, home, "playlist", "show", id)
	if r.code != 0 || !strings.Contains(r.stdout, "Blue Tune") || !strings.Contains(r.stdout, "Loud Tune") {
		t.Errorf("show: exit %d, %q", r.code, r.stdout)
	}
	r = runAudiobox(t, home, "-fmt", "json", "playlist", "show", id)
	var shown []struct{ Name string }
	if err := json.Unmarshal([]byte(r.stdout), &shown); err != nil || len(shown) != 2 {
		t.Errorf("show json: %v, %q", err, r.stdout)
	}

	r = runAudiobox(t, home, "playlist", "export", id)
	if r.code != 0 || !strings.HasPrefix(r.stdout, "<?xml") || !strings.Contains(r.stdout, "Blue Tune") {
		t.Fatalf("export: exit %d, %q", r.code, r.stdout)
	}
	file := filepath.Join(t.TempDir(), "mix.opml")
	if err := os.WriteFile(file, []byte(r.stdout), 0o644); err != nil {
		t.Fatal(err)
	}

	if r := runAudiobox(t, home, "playlist", "delete", id); r.code != 0 {
		t.Fatalf("delete: exit %d: %s", r.code, r.stderr)
	}
	if r := runAudiobox(t, home, "playlist", "show", id); r.code != 1 {
		t.Errorf("show after delete: exit %d, want 1", r.code)
	}

	r = runAudiobox(t, home, "playlist", "import", file, "Again")
	if r.code != 0 || !strings.Contains(r.stdout, "Again") || !strings.Contains(r.stdout, "2") {
		t.Fatalf("import: exit %d, %q (%s)", r.code, r.stdout, r.stderr)
	}
	again := playlistIDByName(t, home, "Again")
	if r := runAudiobox(t, home, "playlist", "show", again); !strings.Contains(r.stdout, "Loud Tune") {
		t.Errorf("imported playlist lost its tracks: %q", r.stdout)
	}
	r = runAudiobox(t, home, "-fmt", "json", "playlist", "import", file, "Third")
	var res struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Imported int    `json:"imported"`
		Skipped  int    `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &res); err != nil || res.Imported != 2 || res.Name != "Third" {
		t.Errorf("import json: %v, %q", err, r.stdout)
	}
}

// Playlist failures use the workspace classes: no such item is 1, a wrong
// command line 2, a missing file 66, a file that is not OPML 65.
func TestPlaylistExitStatus(t *testing.T) {
	home := libraryHome(t, trackJazz)
	ids := trackIDs(t, home)
	notOPML := filepath.Join(t.TempDir(), "bad.opml")
	os.WriteFile(notOPML, []byte("this is not <xml"), 0o644)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no subcommand", []string{"playlist"}, 2},
		{"unknown subcommand", []string{"playlist", "bogus"}, 2},
		{"show without an id", []string{"playlist", "show"}, 2},
		{"delete without an id", []string{"playlist", "delete"}, 2},
		{"export without an id", []string{"playlist", "export"}, 2},
		{"save without a name", []string{"playlist", "save"}, 2},
		{"save without tracks", []string{"playlist", "save", "Empty"}, 2},
		{"import without a file", []string{"playlist", "import"}, 2},
		{"show a missing playlist", []string{"playlist", "show", "no-such"}, 1},
		{"delete a missing playlist", []string{"playlist", "delete", "no-such"}, 1},
		{"export a missing playlist", []string{"playlist", "export", "no-such"}, 1},
		{"save with an unknown track", []string{"playlist", "save", "Bad", ids[0], "no-such-track"}, 1},
		{"list with a surplus argument", []string{"playlist", "list", "extra"}, 2},
		{"show with a surplus argument", []string{"playlist", "show", "a", "b"}, 2},
		{"import with a surplus argument", []string{"playlist", "import", "f", "n", "x"}, 2},
		{"export under a non-text -fmt", []string{"-fmt", "json", "playlist", "export", "any"}, 2},
		{"import a missing file", []string{"playlist", "import", "/no/such/file.opml"}, 66},
		{"import a file that is not OPML", []string{"playlist", "import", notOPML}, 65},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runAudiobox(t, home, c.args...)
			if r.code != c.want {
				t.Errorf("exit %d, want %d (stderr %q)", r.code, c.want, r.stderr)
			}
		})
	}
	// A refused save leaves no half-made playlist behind.
	if r := runAudiobox(t, home, "-fmt", "json", "playlist", "list"); strings.Contains(r.stdout, `"Bad"`) {
		t.Errorf("a failed save left a playlist: %q", r.stdout)
	}
}

func TestPlaylistHelp(t *testing.T) {
	text, ok := helpTopics["playlist"]
	if !ok {
		t.Fatal("no help topic for playlist")
	}
	for _, w := range []string{"save", "export", "import", "delete", "show", "list"} {
		if !strings.Contains(text, w) {
			t.Errorf("help playlist does not mention %q", w)
		}
	}
	if !strings.Contains(helpGeneral, "playlist") {
		t.Error("general help does not list the playlist action")
	}
}

// duplicates finds candidate album pairs and reads only: text by default, a
// keyed object under -fmt json, exit 0 whether or not it finds any, and a
// wrong command line is refused before the collection is opened.
func TestDuplicatesVerb(t *testing.T) {
	copyOfBlue := wavTrack{"Quartet/Blue-Copy", "01.wav", "Quartet", "Blue Tune", "Blue", "Jazz"}
	home := libraryHome(t, trackJazz, copyOfBlue, trackRock)

	r := runAudiobox(t, home, "duplicates")
	if r.code != 0 || !strings.Contains(r.stdout, "Blue") || !strings.Contains(r.stdout, "Blue Copy") || !strings.Contains(r.stdout, "duplicate") {
		t.Errorf("duplicates: exit %d, stdout %q", r.code, r.stdout)
	}
	if strings.Contains(r.stdout, "Loud") {
		t.Errorf("an unrelated album is listed: %q", r.stdout)
	}

	r = runAudiobox(t, home, "-fmt", "json", "duplicates")
	var rep struct {
		Pairs []struct {
			Class   string   `json:"class"`
			Score   int      `json:"score"`
			Reasons []string `json:"reasons"`
		} `json:"pairs"`
		Repeats []any `json:"repeats"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &rep); err != nil || len(rep.Pairs) != 1 || rep.Pairs[0].Class != "duplicate" || len(rep.Pairs[0].Reasons) == 0 || rep.Repeats == nil {
		t.Errorf("duplicates json: %v, %q", err, r.stdout)
	}

	// nothing found is exit 0 with empty lists
	none := libraryHome(t, trackJazz, trackRock)
	if r := runAudiobox(t, none, "duplicates"); r.code != 0 {
		t.Errorf("none found: exit %d, want 0", r.code)
	}
	r = runAudiobox(t, none, "-fmt", "json", "duplicates")
	if strings.Contains(r.stdout, "null") {
		t.Errorf("none found answered null: %q", r.stdout)
	}
	if r := runAudiobox(t, freshHome(t), "duplicates"); r.code != 0 {
		t.Errorf("empty collection: exit %d, want 0", r.code)
	}

	// a stray argument is a usage error (exit 2) and nothing is opened
	if r := runAudiobox(t, t.TempDir(), "duplicates", "Fond"); r.code != 2 {
		t.Errorf("duplicates with an argument: exit %d, want 2", r.code)
	}

	// the verb changes nothing: the same scan answers the same
	if r := runAudiobox(t, home, "-fmt", "json", "list", "albums"); r.code != 0 {
		t.Errorf("list after duplicates: exit %d", r.code)
	}
}

func TestDuplicatesIsInTheHelpIndexAndGeneralHelp(t *testing.T) {
	if _, ok := helpTopics["duplicates"]; !ok {
		t.Error("help topics has no duplicates")
	}
	if !strings.Contains(helpGeneral, "duplicates") {
		t.Error("general help does not list duplicates")
	}
}

// merge KEEP DROP prints what it would do and changes nothing.
func TestMergeVerbPrintsAPlanAndChangesNothing(t *testing.T) {
	copyOfBlue := wavTrack{"Quartet/Blue-Copy", "01.wav", "Quartet", "Blue Tune", "Blue", "Jazz"}
	deluxe := wavTrack{"Quartet/Blue-Deluxe-Edition", "01.wav", "Quartet", "Blue Tune", "Blue", "Jazz"}
	home := libraryHome(t, trackJazz, copyOfBlue, deluxe, trackRock)
	file := filepath.Join(home, "Audio", "Music", "Quartet", "Blue-Copy", "01.wav")

	r := runAudiobox(t, home, "merge", "Music/Quartet/Blue", "Music/Quartet/Blue-Copy")
	if r.code != 0 || !strings.Contains(r.stdout, "Music/Quartet/Blue-Copy/01.wav") || !strings.Contains(r.stdout, "already in") || !strings.Contains(r.stdout, "Nothing was changed") {
		t.Errorf("merge plan: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the plan moved or removed %s: %v", file, err)
	}

	r = runAudiobox(t, home, "-fmt", "json", "merge", "Music/Quartet/Blue", "Music/Quartet/Blue-Copy")
	var plan struct {
		Class string `json:"class"`
		Moves []any  `json:"moves"`
		Skips []any  `json:"skips"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &plan); err != nil || plan.Class != "duplicate" || len(plan.Skips) != 1 || plan.Moves == nil {
		t.Errorf("merge json: %v, %q", err, r.stdout)
	}

	// a release pair and an unrelated pair are the tool's "no": exit 1
	for _, drop := range []string{"Music/Quartet/Blue-Deluxe-Edition", "Music/Band/Loud"} {
		r = runAudiobox(t, home, "merge", "Music/Quartet/Blue", drop)
		if r.code != 1 || r.stdout != "" || r.stderr == "" {
			t.Errorf("merge into %s: exit %d, stdout %q, stderr %q; want 1, nothing on stdout, a reason on stderr", drop, r.code, r.stdout, r.stderr)
		}
	}
	// an album that is not there is no input (66)
	if r := runAudiobox(t, home, "merge", "Music/Quartet/Blue", "Music/Nope"); r.code != 66 {
		t.Errorf("unknown album: exit %d, want 66", r.code)
	}
	// the wrong number of arguments is usage (2), and nothing is opened
	for _, args := range [][]string{{"merge"}, {"merge", "A"}, {"merge", "A", "B", "C"}} {
		if r := runAudiobox(t, t.TempDir(), args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
}

func TestMergeIsInTheHelpIndexAndGeneralHelp(t *testing.T) {
	if _, ok := helpTopics["merge"]; !ok {
		t.Error("help topics has no merge")
	}
	if !strings.Contains(helpGeneral, "merge KEEP DROP") {
		t.Error("general help does not list merge")
	}
}

// merge KEEP DROP --yes does it: nothing is deleted, the redundant file is
// held beside the library, and a second run changes nothing.
func TestMergeVerbWithYesMovesFilesAndDeletesNone(t *testing.T) {
	copyOfBlue := wavTrack{"Quartet/Blue-Copy", "01.wav", "Quartet", "Blue Tune", "Blue", "Jazz"}
	home := libraryHome(t, trackJazz, copyOfBlue, trackRock)
	src := filepath.Join(home, "Audio", "Music", "Quartet", "Blue-Copy", "01.wav")
	held := filepath.Join(home, "Audio-merged", "Music", "Quartet", "Blue-Copy", "01.wav")

	// the plan says how to do it
	r := runAudiobox(t, home, "merge", "Music/Quartet/Blue", "Music/Quartet/Blue-Copy")
	if !strings.Contains(r.stdout, "--yes") || !strings.Contains(r.stdout, held) {
		t.Errorf("the plan should name --yes and the holding folder %s: %q", held, r.stdout)
	}

	r = runAudiobox(t, home, "-fmt", "json", "merge", "Music/Quartet/Blue", "Music/Quartet/Blue-Copy", "--yes")
	var res struct {
		Held, Moved int
		Errors      []string
	}
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &res) != nil || res.Held != 1 || res.Moved != 0 || len(res.Errors) != 0 {
		t.Fatalf("merge --yes: exit %d, %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(held); err != nil {
		t.Errorf("the redundant file is not in the holding folder: %v", err)
	}
	if _, err := os.Stat(src); err == nil {
		t.Error("the file is still in DROP")
	}
	if r := runAudiobox(t, home, "list", "albums"); strings.Contains(r.stdout, "Blue Copy") {
		t.Errorf("the dropped album is still listed: %q", r.stdout)
	}
	// a scan finds nothing new in the library
	runAudiobox(t, home, "scan")
	if r := runAudiobox(t, home, "list", "albums"); strings.Contains(r.stdout, "Blue Copy") {
		t.Errorf("a scan brought the dropped album back: %q", r.stdout)
	}
	// the same command again: the album is gone, exit 66, nothing changes
	if r := runAudiobox(t, home, "merge", "Music/Quartet/Blue", "Music/Quartet/Blue-Copy", "--yes"); r.code != 66 {
		t.Errorf("second run: exit %d, want 66", r.code)
	}
	if _, err := os.Stat(held); err != nil {
		t.Errorf("the second run disturbed the holding folder: %v", err)
	}
}

func TestMergeVerbYesIsTheOnlyOption(t *testing.T) {
	for _, args := range [][]string{
		{"merge", "A", "B", "--force"},
		{"merge", "A", "B", "-yes", "x"},
		{"merge", "--yes"},
		{"merge", "--yes", "--yes", "A"},
	} {
		if r := runAudiobox(t, t.TempDir(), args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
	// --yes may come first or last
	home := libraryHome(t, trackJazz, trackRock)
	for _, args := range [][]string{{"merge", "--yes", "Music/Quartet/Blue", "Music/Band/Loud"}, {"merge", "Music/Quartet/Blue", "Music/Band/Loud", "--yes"}} {
		if r := runAudiobox(t, home, args...); r.code != 1 {
			t.Errorf("%v: exit %d, want 1 (refused, not a usage error)", args, r.code)
		}
	}
}

// merge's plan says when the folder names differ and which recordings each
// side lacks (audiobox/PL-0003 phase 1).
func TestMergePlanTextNamesTheSurvivingNameAndWhatEachSideLacks(t *testing.T) {
	p := audiobox.MergePlan{
		Keep:        audiobox.Album{Name: "Fondo", DisplayName: "Fondo", Dir: "Albums/Fondo"},
		Drop:        audiobox.Album{Name: "Fond", DisplayName: "Fond", Dir: "Albums/Fond"},
		NamesDiffer: true,
		OnlyInKeep:  []string{"Bonus Track"},
		OnlyInDrop:  []string{"Hidden Track"},
	}
	out := mergePlanText(p)
	for _, want := range []string{"folder names differ", "will be called Fondo", "Bonus Track", "Hidden Track"} {
		if !strings.Contains(out, want) {
			t.Errorf("plan text lacks %q:\n%s", want, out)
		}
	}
	same := p
	same.NamesDiffer = false
	if strings.Contains(mergePlanText(same), "folder names differ") {
		t.Error("the names-differ line appears when they do not differ")
	}
}

// keep KEEP_FILE DROP_FILE: a plan without --yes, the move with it, and the
// refusals (audiobox/PL-0003 phase 4).
func TestKeepVerbPlansThenMovesTheDropFileToTheHoldingFolder(t *testing.T) {
	copyOfBlue := wavTrack{"Quartet/Blue", "01(1).wav", "Quartet", "Blue Tune", "Blue", "Jazz"}
	other := wavTrack{"Quartet/Blue", "02.wav", "Quartet", "Other Tune", "Blue", "Jazz"}
	home := libraryHome(t, trackJazz, copyOfBlue, other)
	keep, drop := "Music/Quartet/Blue/01.wav", "Music/Quartet/Blue/01(1).wav"
	dropPath := filepath.Join(home, "Audio", drop)
	held := filepath.Join(home, "Audio-merged", drop)

	r := runAudiobox(t, home, "keep", keep, drop)
	if r.code != 0 || !strings.Contains(r.stdout, drop) || !strings.Contains(r.stdout, "byte-identical") || !strings.Contains(r.stdout, "Nothing was changed") {
		t.Errorf("keep plan: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(dropPath); err != nil {
		t.Errorf("the plan moved %s: %v", dropPath, err)
	}
	r = runAudiobox(t, home, "-fmt", "json", "keep", keep, drop)
	var plan struct {
		Why  string `json:"why"`
		Drop struct {
			File string `json:"file"`
		} `json:"drop"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &plan); err != nil || plan.Why != "byte-identical" || plan.Drop.File != drop {
		t.Errorf("keep json: %v, %q", err, r.stdout)
	}

	// --yes may come first or last
	r = runAudiobox(t, home, "keep", "--yes", keep, drop)
	if r.code != 0 || !strings.Contains(r.stdout, "No file was deleted") {
		t.Errorf("keep --yes: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(dropPath); err == nil {
		t.Error("the DROP file is still in the library")
	}
	if _, err := os.Stat(held); err != nil {
		t.Errorf("the DROP file is not in the holding folder: %v", err)
	}
	// a second run: DROP is not there, which is no input (66)
	if r := runAudiobox(t, home, "keep", keep, drop, "--yes"); r.code != 66 {
		t.Errorf("second run: exit %d, want 66", r.code)
	}

	// refused: the tool's "no" (1), with a reason on stderr and nothing on stdout
	for _, args := range [][]string{
		{"keep", keep, "Music/Quartet/Blue/02.wav"}, // two recordings
		{"keep", keep, keep},                        // the same file
		{"keep", "Music/Quartet/Blue", keep},        // an album folder
	} {
		r := runAudiobox(t, home, args...)
		if r.code != 1 || r.stdout != "" || r.stderr == "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q; want 1, nothing on stdout, a reason on stderr", args, r.code, r.stdout, r.stderr)
		}
	}
	// merge refuses a file
	if r := runAudiobox(t, home, "merge", keep, "Music/Quartet/Blue/02.wav"); r.code == 0 {
		t.Error("merge accepted two files")
	}
	// the wrong command line is usage (2), and nothing is opened
	for _, args := range [][]string{{"keep"}, {"keep", "A"}, {"keep", "A", "B", "C"}, {"keep", "A", "B", "--no"}, {"keep", "A", "B", "--yes", "--yes"}} {
		if r := runAudiobox(t, t.TempDir(), args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
}

func TestKeepIsInTheHelpIndexAndGeneralHelp(t *testing.T) {
	if _, ok := helpTopics["keep"]; !ok {
		t.Error("help topics has no keep")
	}
	if !strings.Contains(helpGeneral, "keep KEEP_FILE DROP_FILE") {
		t.Error("general help does not list keep")
	}
}

// Podcast files belong to the podcast commands; the three help guides for the
// duplicates tools say so, so a refusal is not a surprise.
func TestHelpGuidesSayPodcastFilesAreLeftAlone(t *testing.T) {
	for _, topic := range []string{"duplicates", "merge", "keep"} {
		if !strings.Contains(helpTopics[topic], "Podcasts/") {
			t.Errorf("help %s does not mention Podcasts/", topic)
		}
	}
}
