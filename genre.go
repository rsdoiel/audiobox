package audiobox

import (
	"sort"
	"strings"
)

/** SplitGenres splits a genre tag into its individual genres. Tag writers
 * join several genres with ";" or a NUL byte (ID3v2.4), so those separate
 * values. "/" does not: "R&B/Soul" is one genre.
 *
 * Parameters:
 *   s (string) — the raw genre tag
 *
 * Returns:
 *   []string — trimmed, non-empty genres in tag order; nil when there are none
 *
 * Example:
 *   SplitGenres("Rock; Pop") // ["Rock", "Pop"]
 */
func SplitGenres(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == 0 }) {
		if g := strings.TrimSpace(part); g != "" {
			out = append(out, g)
		}
	}
	return out
}

/** GetGenres returns the distinct genres in the collection, split on ";",
 * with spellings that differ only in case merged (the first in byte order
 * is kept, so "Rock" wins over "rock").
 *
 * Parameters:
 *   excludeFolders (...string) — directories to leave out, as for GetArtists
 *
 * Returns:
 *   []string — genres in librarian order
 *   error    — non-nil on database failure
 *
 * Example:
 *   genres, err := col.GetGenres()
 */
func (c *Collection) GetGenres(excludeFolders ...string) ([]string, error) {
	raw, err := c.queryDistinctColumn("genre", excludeFolders...)
	if err != nil {
		return nil, err
	}
	sort.Strings(raw)
	seen := map[string]struct{}{}
	result := []string{}
	for _, r := range raw {
		for _, g := range SplitGenres(r) {
			key := strings.ToLower(g)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			result = append(result, g)
		}
	}
	sortStringsLibrarian(result)
	return result, nil
}

// genreMatches reports whether any genre in the raw tag equals want,
// ignoring case. want is the whole genre, not a word of it.
func genreMatches(raw, want string) bool {
	for _, g := range SplitGenres(raw) {
		if strings.EqualFold(g, want) {
			return true
		}
	}
	return false
}
