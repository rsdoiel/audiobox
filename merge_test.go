package audiobox

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func mergeLibrary(t *testing.T) *Collection {
	t.Helper()
	col, cleanup := setupTestCollection(t)
	t.Cleanup(cleanup)
	buildDuplicatesLibrary(t, col)
	if err := col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	return col
}

func TestPlanMergeFondIntoFondoSkipsEverythingAndMovesNothing(t *testing.T) {
	col := mergeLibrary(t)
	before := snapshot(t, col)
	plan, err := col.PlanMerge("Albums/Fondo", "Albums/Fond")
	if err != nil {
		t.Fatalf("PlanMerge: %v", err)
	}
	if plan.Class != ClassDuplicate || plan.Keep.Dir != "Albums/Fondo" || plan.Drop.Dir != "Albums/Fond" {
		t.Errorf("plan = %+v", plan)
	}
	// Fond's 12 files (11 recordings and the stray copy) are all in Fondo.
	if len(plan.Moves) != 0 || len(plan.Skips) != 12 || len(plan.Blocked) != 0 {
		t.Errorf("moves %d skips %d blocked %d; want 0, 12, 0", len(plan.Moves), len(plan.Skips), len(plan.Blocked))
	}
	for _, s := range plan.Skips {
		if s.KeepID == "" || s.DropID == "" || s.Why == "" {
			t.Errorf("skip %+v is missing an id or a reason", s)
		}
	}
	if after := snapshot(t, col); after != before {
		t.Error("planning changed a row or a file")
	}
}

func TestPlanMergeMovesWhatKeepLacks(t *testing.T) {
	col := mergeLibrary(t)
	// Mixtape holds one track of Sound-and-Color; merging the album into it
	// moves the other two and skips the byte-identical one.
	plan, err := col.PlanMerge("Mixtape", "Sound-and-Color")
	if err == nil {
		t.Fatalf("the albums are not under Albums/; want a no-such-album error, got %+v", plan)
	}
	if !errors.Is(err, ErrNoSuchAlbum) {
		t.Fatalf("err = %v, want ErrNoSuchAlbum", err)
	}
	plan, err = col.PlanMerge("Albums/Mixtape", "Albums/Sound-and-Color")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Moves) != 2 || len(plan.Skips) != 1 || len(plan.Blocked) != 0 {
		t.Fatalf("moves %d skips %d blocked %d; want 2, 1, 0", len(plan.Moves), len(plan.Skips), len(plan.Blocked))
	}
	for _, m := range plan.Moves {
		if filepath.Dir(m.To) != "Albums/Mixtape" || filepath.Base(m.To) != filepath.Base(m.From) {
			t.Errorf("move %s -> %s: want the same file name inside Albums/Mixtape", m.From, m.To)
		}
	}
}

func TestPlanMergeNeverOverwritesAFileInKeep(t *testing.T) {
	col := mergeLibrary(t)
	clash := filepath.Join(col.cfg.AudioDir, "Albums", "Mixtape", "03 Gimme All Your Love.wav")
	if err := os.WriteFile(clash, []byte("something else"), 0644); err != nil {
		t.Fatal(err)
	}
	plan, err := col.PlanMerge("Albums/Mixtape", "Albums/Sound-and-Color")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Moves) != 1 || len(plan.Blocked) != 1 {
		t.Fatalf("moves %d blocked %d; want 1 and 1", len(plan.Moves), len(plan.Blocked))
	}
	if filepath.Base(plan.Blocked[0].From) != "03 Gimme All Your Love.wav" || plan.Blocked[0].Why == "" {
		t.Errorf("blocked = %+v", plan.Blocked[0])
	}
}

func TestPlanMergeNamesThePlaylistsItWouldRepoint(t *testing.T) {
	col := mergeLibrary(t)
	idOf := func(dir, file string) string {
		var id string
		if err := col.db.QueryRow("SELECT id FROM audio_files WHERE content_url = ?", filepath.Join(dir, file)).Scan(&id); err != nil {
			t.Fatalf("no row for %s/%s: %v", dir, file, err)
		}
		return id
	}
	onFond := idOf("Albums/Fond", "01 Fafa.wav")
	onFondo := idOf("Albums/Fondo", "01-02- Aï Haïra.wav")
	onMixtape := idOf("Albums/Mixtape", "01 Dud.wav")
	if _, err := col.SavePlaylist("Morning", []string{onFond, onFondo}); err != nil {
		t.Fatal(err)
	}
	if _, err := col.SavePlaylist("Other", []string{onMixtape}); err != nil {
		t.Fatal(err)
	}
	plan, err := col.PlanMerge("Albums/Fondo", "Albums/Fond")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Playlists) != 1 || plan.Playlists[0].Name != "Morning" || plan.Playlists[0].Entries != 1 {
		t.Errorf("playlists = %+v; want only Morning with 1 entry", plan.Playlists)
	}
}

func TestPlanMergeRefusesWhatIsNotADuplicatePair(t *testing.T) {
	col := mergeLibrary(t)
	for _, c := range []struct{ label, keep, drop string }{
		{"two releases", "Albums/801-Live", "Albums/801-Live-(American-Release)"},
		{"unrelated albums", "Albums/Fond", "Albums/Sound-and-Color"},
		{"an album with itself", "Albums/Fond", "Albums/Fond"},
	} {
		_, err := col.PlanMerge(c.keep, c.drop)
		var refused *MergeRefusedError
		if !errors.As(err, &refused) || len(refused.Reasons) == 0 {
			t.Errorf("%s: err = %v, want a *MergeRefusedError with reasons", c.label, err)
		}
	}
	if _, err := col.PlanMerge("Albums/Fond", "Albums/Nothing"); !errors.Is(err, ErrNoSuchAlbum) {
		t.Errorf("unknown album: err = %v, want ErrNoSuchAlbum", err)
	}
}

func TestPlanMergeFindsAlbumsByDisplayName(t *testing.T) {
	col := mergeLibrary(t)
	plan, err := col.PlanMerge("Fondo", "Fond")
	if err != nil || plan.Keep.Dir != "Albums/Fondo" {
		t.Errorf("by name: %+v, %v", plan.Keep, err)
	}
}

// countFiles counts every regular file under the audio directory and its
// holding folder: a merge moves files and never removes one.
func countFiles(t *testing.T, col *Collection) int {
	t.Helper()
	n := 0
	for _, root := range []string{col.cfg.AudioDir, col.MergeHoldingDir()} {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				n++
			}
			return nil
		})
	}
	return n
}

func trackIDsOf(t *testing.T, col *Collection, playlistID string) []AudioInfo {
	t.Helper()
	tracks, err := col.LoadPlaylist(playlistID)
	if err != nil {
		t.Fatalf("LoadPlaylist: %v", err)
	}
	return tracks
}

func rowID(t *testing.T, col *Collection, rel string) string {
	t.Helper()
	var id string
	if err := col.db.QueryRow("SELECT id FROM audio_files WHERE content_url = ?", rel).Scan(&id); err != nil {
		t.Fatalf("no row for %s: %v", rel, err)
	}
	return id
}

func TestMergeFondIntoFondoHoldsTheRedundantFilesAndKeepsPlaylists(t *testing.T) {
	col := mergeLibrary(t)
	onFond := rowID(t, col, "Albums/Fond/01 Fafa.wav")
	onFondo := rowID(t, col, "Albums/Fondo/01-02- Aï Haïra.wav")
	pl, err := col.SavePlaylist("Morning", []string{onFond, onFondo})
	if err != nil {
		t.Fatal(err)
	}
	files := countFiles(t, col)

	plan, err := col.PlanMerge("Albums/Fondo", "Albums/Fond")
	if err != nil {
		t.Fatal(err)
	}
	res, err := col.ExecuteMerge(plan)
	if err != nil {
		t.Fatalf("ExecuteMerge: %v", err)
	}
	if res.Moved != 0 || res.Held != 12 || res.Repointed != 1 || len(res.Errors) != 0 {
		t.Errorf("result = %+v; want 0 moved, 12 held, 1 repointed, no errors", res)
	}

	// nothing was deleted: the 12 files are in the holding folder now
	if got := countFiles(t, col); got != files {
		t.Errorf("%d files before, %d after; a merge must not remove any", files, got)
	}
	if _, err := os.Stat(filepath.Join(col.MergeHoldingDir(), "Albums", "Fond", "01 Fafa(1).wav")); err != nil {
		t.Errorf("the stray copy is not in the holding folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(col.cfg.AudioDir, "Albums", "Fond", "01 Fafa.wav")); err == nil {
		t.Error("Fond's file is still in the library")
	}

	// the playlist still lists both entries, and both are Fondo tracks now
	tracks := trackIDsOf(t, col, pl)
	if len(tracks) != 2 {
		t.Fatalf("playlist has %d tracks, want 2", len(tracks))
	}
	for _, tr := range tracks {
		if filepath.Dir(tr.ContentURL) != "Albums/Fondo" {
			t.Errorf("playlist entry %q is at %s, want Albums/Fondo", tr.Name, tr.ContentURL)
		}
	}

	// and a scan and a sweep change nothing: Fond is gone, the playlist stays
	if err := col.ScanDirectories(); err != nil {
		t.Fatal(err)
	}
	if _, err := col.Sweep(); err != nil {
		t.Fatal(err)
	}
	if len(trackIDsOf(t, col, pl)) != 2 {
		t.Error("the playlist lost an entry after a scan and a sweep")
	}
	albums, _ := col.GetAlbumEntries()
	for _, a := range albums {
		if a.Dir == "Albums/Fond" {
			t.Error("Albums/Fond is still an album after the merge")
		}
	}
}

func TestMergeMovesRowsKeepingTheirIDsAndPlaylists(t *testing.T) {
	col := mergeLibrary(t)
	id := rowID(t, col, "Albums/Sound-and-Color/03 Gimme All Your Love.wav")
	pl, _ := col.SavePlaylist("Drive", []string{id})

	plan, err := col.PlanMerge("Albums/Mixtape", "Albums/Sound-and-Color")
	if err != nil {
		t.Fatal(err)
	}
	res, err := col.ExecuteMerge(plan)
	if err != nil || res.Moved != 2 || res.Held != 1 || len(res.Errors) != 0 {
		t.Fatalf("result %+v, err %v; want 2 moved, 1 held", res, err)
	}
	if got := rowID(t, col, "Albums/Mixtape/03 Gimme All Your Love.wav"); got != id {
		t.Errorf("the moved row has id %s, want the original %s", got, id)
	}
	tracks := trackIDsOf(t, col, pl)
	if len(tracks) != 1 || tracks[0].ContentURL != "Albums/Mixtape/03 Gimme All Your Love.wav" {
		t.Errorf("playlist after the move = %+v", tracks)
	}
	if _, err := os.Stat(filepath.Join(col.cfg.AudioDir, "Albums", "Mixtape", "03 Gimme All Your Love.wav")); err != nil {
		t.Errorf("the moved file is not in KEEP: %v", err)
	}
	// a scan and a sweep afterwards keep the row and the playlist
	col.ScanDirectories()
	col.Sweep()
	if len(trackIDsOf(t, col, pl)) != 1 {
		t.Error("the playlist lost its entry after a scan and a sweep")
	}
}

func TestMergeTwiceChangesNothingTheSecondTime(t *testing.T) {
	col := mergeLibrary(t)
	plan, _ := col.PlanMerge("Albums/Fondo", "Albums/Fond")
	if _, err := col.ExecuteMerge(plan); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, col)
	if _, err := col.PlanMerge("Albums/Fondo", "Albums/Fond"); !errors.Is(err, ErrNoSuchAlbum) {
		t.Errorf("planning the same merge again: %v, want ErrNoSuchAlbum", err)
	}
	if res, err := col.ExecuteMerge(plan); err != nil || res.Moved != 0 || res.Held != 0 || len(res.Errors) == 0 {
		t.Errorf("executing the old plan again: %+v, %v; want nothing done and the reason in Errors", res, err)
	}
	if after := snapshot(t, col); after != before {
		t.Error("the second run changed a row or a file")
	}
}

func TestMergeNeverOverwritesAndLeavesBlockedFilesInDrop(t *testing.T) {
	col := mergeLibrary(t)
	clash := filepath.Join(col.cfg.AudioDir, "Albums", "Mixtape", "03 Gimme All Your Love.wav")
	os.WriteFile(clash, []byte("something else"), 0644)
	plan, _ := col.PlanMerge("Albums/Mixtape", "Albums/Sound-and-Color")
	res, err := col.ExecuteMerge(plan)
	if err != nil || res.Moved != 1 || res.Blocked != 1 {
		t.Fatalf("result %+v, err %v; want 1 moved, 1 blocked", res, err)
	}
	if b, _ := os.ReadFile(clash); string(b) != "something else" {
		t.Error("a file in KEEP was overwritten")
	}
	if _, err := os.Stat(filepath.Join(col.cfg.AudioDir, "Albums", "Sound-and-Color", "03 Gimme All Your Love.wav")); err != nil {
		t.Errorf("the blocked file left DROP: %v", err)
	}
}

func TestMergeUndoesTheMoveWhenTheDatabaseRefuses(t *testing.T) {
	col := mergeLibrary(t)
	plan, _ := col.PlanMerge("Albums/Mixtape", "Albums/Sound-and-Color")
	// a row already has the target path: the update cannot succeed
	col.db.Exec("UPDATE audio_files SET content_url = ? WHERE id = ?", plan.Moves[0].To, rowID(t, col, "Albums/Mixtape/01 Dud.wav"))
	files := countFiles(t, col)
	res, err := col.ExecuteMerge(plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) == 0 {
		t.Error("a refused row update must be reported")
	}
	if _, err := os.Stat(filepath.Join(col.cfg.AudioDir, plan.Moves[0].From)); err != nil {
		t.Errorf("the file was not put back: %v", err)
	}
	if got := countFiles(t, col); got != files {
		t.Errorf("%d files before, %d after", files, got)
	}
}

// A recording that is in KEEP twice (Fond holds "01 Fafa.wav" and a stray
// "01 Fafa(1).wav") matches to the file without the copy suffix
// (audiobox/PL-0003 phase 1).
func TestPlanMergePrefersTheFileWithoutACopySuffix(t *testing.T) {
	col := mergeLibrary(t)
	plan, err := col.PlanMerge("Albums/Fond", "Albums/Fondo")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range plan.Skips {
		if filepath.Base(s.DropFile) != "01-01- Fafa.wav" {
			continue
		}
		found = true
		if s.KeepFile != "Albums/Fond/01 Fafa.wav" {
			t.Errorf("Fondo's Fafa matched %q; want Albums/Fond/01 Fafa.wav, not the (1) copy", s.KeepFile)
		}
	}
	if !found {
		t.Fatalf("no skip for Fondo's Fafa in %+v", plan.Skips)
	}
}

// The plan says whether the two folder names differ, so the name that
// survives is on the screen before the confirm.
func TestPlanMergeSaysWhenTheNamesDiffer(t *testing.T) {
	col := mergeLibrary(t)
	plan, err := col.PlanMerge("Albums/Fondo", "Albums/Fond")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.NamesDiffer {
		t.Errorf("Fondo and Fond differ in name; NamesDiffer = false, keep %q drop %q", plan.Keep.DisplayName, plan.Drop.DisplayName)
	}
}

// The plan lists, for each side, the recordings the other side lacks. A
// recording on both sides at once would make the pair a release pair, so each
// side is tried alone.
func TestPlanMergeListsTheRecordingsEachSideLacks(t *testing.T) {
	for _, c := range []struct {
		extraIn          string
		onlyKeep, onlyDr []string
	}{
		{"Fondo", []string{"Bonus Track"}, []string{}},
		{"Fond", []string{}, []string{"Bonus Track"}},
	} {
		col, cleanup := setupTestCollection(t)
		buildDuplicatesLibrary(t, col)
		data := tinyWAV("Vieux Farka Touré", c.extraIn, "Bonus Track", c.extraIn)
		if err := os.WriteFile(filepath.Join(col.cfg.AudioDir, "Albums", c.extraIn, "12 Bonus Track.wav"), data, 0644); err != nil {
			t.Fatal(err)
		}
		if err := col.ScanDirectories(); err != nil {
			t.Fatal(err)
		}
		plan, err := col.PlanMerge("Albums/Fondo", "Albums/Fond")
		if err != nil {
			t.Fatalf("extra in %s: %v", c.extraIn, err)
		}
		if !reflect.DeepEqual(plan.OnlyInKeep, c.onlyKeep) || !reflect.DeepEqual(plan.OnlyInDrop, c.onlyDr) {
			t.Errorf("extra in %s: OnlyInKeep %v, OnlyInDrop %v; want %v, %v", c.extraIn, plan.OnlyInKeep, plan.OnlyInDrop, c.onlyKeep, c.onlyDr)
		}
		cleanup()
	}
}
