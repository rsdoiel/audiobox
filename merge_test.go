package audiobox

import (
	"errors"
	"os"
	"path/filepath"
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
