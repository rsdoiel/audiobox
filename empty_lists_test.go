package audiobox

import (
	"encoding/json"
	"testing"
)

// An empty library answers [] for its lists, never null: the web player
// reads their length.
func TestEmptyLibraryListsAreNotNull(t *testing.T) {
	col, done := setupTestCollection(t)
	defer done()
	albums, err := col.GetAlbumEntries()
	if err != nil {
		t.Fatal(err)
	}
	titles, err := col.GetTitles()
	if err != nil {
		t.Fatal(err)
	}
	for name, list := range map[string]any{"albums": albums, "titles": titles} {
		if data, _ := json.Marshal(list); string(data) != "[]" {
			t.Errorf("%s: %s, want []", name, data)
		}
	}
}
