package audiobox

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDuplicatesLibraryScansToTheExpectedAlbums checks the scratch library
// the duplicate-album tests share (audiobox/PL-0002 phase 1). It must hold
// the real cases found in the author's library: one album twice under
// different folder names and file names (Fond, Fondo), the "and" and "&"
// folders, two releases that must stay apart (801 Live UK and American), an
// unrelated album, and one byte-identical copied file.
func TestDuplicatesLibraryScansToTheExpectedAlbums(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	lib := buildDuplicatesLibrary(t, col)

	if err := col.ScanDirectories(); err != nil {
		t.Fatalf("ScanDirectories: %v", err)
	}

	albums, err := col.GetAlbumEntries()
	if err != nil {
		t.Fatalf("GetAlbumEntries: %v", err)
	}
	dirs := map[string]bool{}
	for _, a := range albums {
		dirs[filepath.Base(a.Dir)] = true
	}
	for _, d := range lib.AlbumDirs {
		if !dirs[d] {
			t.Errorf("album directory %q is not an album after the scan; have %v", d, dirs)
		}
	}

	for dir, want := range lib.TrackCounts {
		tracks, err := col.GetTracksByAlbumDir(filepath.Join("Albums", dir))
		if err != nil {
			t.Fatalf("GetTracksByAlbumDir %s: %v", dir, err)
		}
		if len(tracks) != want {
			t.Errorf("%s has %d tracks, want %d", dir, len(tracks), want)
		}
	}

	// An album is a directory, named from its path. The two 801 Live folders
	// are two albums; their tracks carry one in_album tag.
	names := map[string]bool{}
	for _, a := range albums {
		names[a.Name] = true
	}
	for _, want := range []string{"801 Live", "801 Live (American Release)", "Fond", "Fondo"} {
		if !names[want] {
			t.Errorf("no album named %q; have %v", want, names)
		}
	}
	tags, err := col.GetTracksByAlbumDir(filepath.Join("Albums", "801-Live-(American-Release)"))
	if err != nil || len(tags) == 0 || tags[0].InAlbum != "801 Live" {
		t.Errorf("American release tracks should carry in_album %q: %v %v", "801 Live", tags, err)
	}

	// Fond and Fondo hold the same recordings under different bytes; the
	// copied file shares bytes with its original.
	sums := map[string]int{}
	rows, err := col.db.Query("SELECT checksum FROM audio_files")
	if err != nil {
		t.Fatalf("checksums: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		sums[s]++
	}
	same := 0
	for _, n := range sums {
		if n > 1 {
			same++
		}
	}
	if same != 1 {
		t.Errorf("%d checksums are shared, want exactly 1 (the copied file)", same)
	}
	if _, err := os.Stat(filepath.Join(col.cfg.AudioDir, "Albums", "Fond", "01 Fafa(1).wav")); err != nil {
		t.Errorf("the stray in-album repeat is missing: %v", err)
	}
}

// duplicatesLibrary names what buildDuplicatesLibrary wrote, so a test can
// check the scan and later tests can look pairs up by folder name.
type duplicatesLibrary struct {
	AlbumDirs   []string       // folder names under Albums/
	TrackCounts map[string]int // folder name to audio files in it
}

// tinyWAV returns a valid small RIFF/WAVE file whose INFO chunk carries the
// artist, album and title, so a scan reads tags the way it does for a real
// library. salt changes the audio bytes without changing the tags: two rips
// of one recording differ in bytes, a copied file does not.
func tinyWAV(artist, album, title, salt string) []byte {
	info := append([]byte("INFO"),
		append(makeChunk("IART", []byte(artist)),
			append(makeChunk("INAM", []byte(title)),
				makeChunk("IPRD", []byte(album))...)...)...)
	return buildWAV(
		makeChunk("fmt ", make([]byte, 16)),
		makeChunk("LIST", info),
		makeChunk("data", append([]byte(salt), 0, 0, 0, 0)),
	)
}

// buildDuplicatesLibrary writes the scratch library under the collection's
// audio directory (Albums/FOLDER/FILE.wav), the layout of the author's real
// library, and returns what it wrote. It does not scan.
func buildDuplicatesLibrary(t *testing.T, col *Collection) duplicatesLibrary {
	t.Helper()
	lib := duplicatesLibrary{TrackCounts: map[string]int{}}
	write := func(folder, file string, data []byte) {
		dir := filepath.Join(col.cfg.AudioDir, "Albums", folder)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), data, 0644); err != nil {
			t.Fatalf("write %s/%s: %v", folder, file, err)
		}
		if lib.TrackCounts[folder] == 0 {
			lib.AlbumDirs = append(lib.AlbumDirs, folder)
		}
		lib.TrackCounts[folder]++
	}

	// Fond and Fondo: one album, the same eleven titles in the same order,
	// different folder tag, file names and bytes. Fond also has a stray
	// "(1)" copy of its first track.
	const touré = "Vieux Farka Touré"
	fondo := []string{"Fafa", "Aï Haïra", "Souba Souba", "Sarama", "Walé", "Slow Jam",
		"Mali", "Diaraby Magni", "Chérie Lé", "Paradise", "Fafa (Reprise)"}
	for i, title := range fondo {
		n := i + 1
		write("Fond", pad2(n)+" "+title+".wav", tinyWAV(touré, "Fond", title, "fond"))
		write("Fondo", "01-"+pad2(n)+"- "+title+".wav", tinyWAV(touré, "Fondo", title, "fondo"))
	}
	write("Fond", "01 Fafa(1).wav", tinyWAV(touré, "Fond", "Fafa", "fond-again"))

	// "&" and "and" folders for one album.
	for _, f := range []struct{ folder, album string }{
		{"Edgar-Meyer-&-Chris-Thile", "Edgar Meyer & Chris Thile"},
		{"Edgar-Meyer-and-Chris-Thile", "Edgar Meyer and Chris Thile"},
	} {
		for i, title := range []string{"Little Spoon", "Dr. Dolly", "Nobody Knows"} {
			write(f.folder, pad2(i+1)+" "+title+".wav", tinyWAV("Edgar Meyer", f.album, title, f.folder))
		}
	}

	// 801 Live: two releases, one in_album, different track lists. They stay
	// apart.
	uk := []string{"Lagrima", "T.N.K. (Tomorrow Never Knows)", "East Of Asteroid", "Rongworng",
		"Sombre Reptiles", "Fat Lady Of Limbourg", "Lagrima - Reprise"}
	us := []string{"Lagrima", "T_N_K_ (Tomorrow Never Knows)", "East Of Asteroid", "Rongwrong", "Sombre Reptiles"}
	for i, title := range uk {
		write("801-Live", pad2(i+1)+" - "+title+".wav", tinyWAV("801", "801 Live", title, "uk"))
	}
	for i, title := range us {
		write("801-Live-(American-Release)", pad2(i+1)+" "+title+".wav", tinyWAV("801", "801 Live", title, "us"))
	}

	// An unrelated album, and a byte-identical copy of one of its tracks.
	for i, title := range []string{"Sound and Color", "Dud", "Gimme All Your Love"} {
		write("Sound-and-Color", pad2(i+1)+" "+title+".wav", tinyWAV("Alabama Shakes", "Sound & Color", title, "asc"))
	}
	write("Mixtape", "01 Dud.wav", tinyWAV("Alabama Shakes", "Sound & Color", "Dud", "asc"))
	return lib
}

func pad2(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
