package audiobox

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

// The top-level folders that have their own tabs in the player. Everything
// else in the audio folder is music.
var shelfFolders = map[string]string{"theater": "Theater", "books": "Books"}

// onShelf reports whether an album's directory belongs to a shelf: "theater",
// "books", or "" for music.
func onShelf(dir, shelf string) bool {
	top, _, _ := strings.Cut(filepath.ToSlash(dir), "/")
	if shelf != "" {
		return top == shelfFolders[shelf]
	}
	return top != shelfFolders["theater"] && top != shelfFolders["books"]
}

// musicExcludes is the request's excluded folders plus the other shelves, for
// the artist, genre and title lists, which are of music only.
func musicExcludes(r *http.Request) []string {
	return append(slices.Clone(parseExcludeFolders(r)), shelfFolders["theater"], shelfFolders["books"])
}
