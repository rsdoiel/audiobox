package main

import (
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rsdoiel/audiobox"
)

// playlistSubcommands is the closed vocabulary of `audiobox playlist`.
const playlistSubcommands = "list, show, save, delete, export, import"

/** playlistSaved is what `playlist save` reports: the new playlist.
 *
 * Fields:
 *   ID         (string) — the new playlist's UUID.
 *   Name       (string) — the name it was saved under.
 *   TrackCount (int)    — how many tracks it holds.
 *
 * Example:
 *   printResult(FormatJSON, playlistSaved{ID: id, Name: "Mix", TrackCount: 2}, "")
 */
type playlistSaved struct {
	XMLName    xml.Name `json:"-" yaml:"-" xml:"playlist"`
	ID         string   `json:"id" yaml:"id" xml:"id"`
	Name       string   `json:"name" yaml:"name" xml:"name"`
	TrackCount int      `json:"trackCount" yaml:"trackCount" xml:"trackCount"`
}

/** playlistImported is what `playlist import` reports.
 *
 * Fields:
 *   ID       (string) — the new playlist's UUID.
 *   Name     (string) — its name.
 *   Imported (int)    — outlines matched back to tracks.
 *   Skipped  (int)    — outlines no track matched.
 *
 * Example:
 *   printResult(FormatJSON, playlistImported{ID: id, Name: "Mix", Imported: 2}, "")
 */
type playlistImported struct {
	XMLName  xml.Name `json:"-" yaml:"-" xml:"playlist"`
	ID       string   `json:"id" yaml:"id" xml:"id"`
	Name     string   `json:"name" yaml:"name" xml:"name"`
	Imported int      `json:"imported" yaml:"imported" xml:"imported"`
	Skipped  int      `json:"skipped" yaml:"skipped" xml:"skipped"`
}

/** printResult prints one result: the text line for -fmt text, and the value
 * marshalled for json, yaml or xml.
 *
 * Parameters:
 *   format (OutputFormat) — the chosen format.
 *   v      (any)          — a value with json, yaml and xml tags.
 *   text   (string)       — the line printed for FormatText.
 *
 * Example:
 *   printResult(format, playlistSaved{ID: id}, "Saved playlist "+id)
 */
func printResult(format OutputFormat, v any, text string) {
	switch format {
	case FormatText:
		fmt.Println(text)
	case FormatJSON:
		data, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(data))
	case FormatYAML:
		data, _ := yaml.Marshal(v)
		fmt.Print(string(data))
	case FormatXML:
		data, _ := xml.MarshalIndent(v, "", "  ")
		fmt.Println(xml.Header + string(data))
	}
}

// checkPlaylistArgs refuses a wrong playlist command line before the
// collection is opened (usage, exit 2).
func checkPlaylistArgs(args []string, format OutputFormat) error {
	if len(args) < 1 {
		return usagef("playlist requires a subcommand: %s", playlistSubcommands)
	}
	sub, rest := strings.ToLower(args[0]), args[1:]
	switch sub {
	case "list":
		return exactArgs("playlist list", rest, 0, 0, "no arguments")
	case "show", "delete", "export":
		if err := exactArgs("playlist "+sub, rest, 1, 1, "a playlist ID"); err != nil {
			return err
		}
		if sub == "export" && format != FormatText {
			return usagef("playlist export writes OPML; -fmt does not apply")
		}
	case "save":
		if len(rest) < 1 {
			return usagef("playlist save requires a NAME and one or more track IDs")
		}
		if len(rest) < 2 {
			return usagef("playlist save requires one or more track IDs after the name")
		}
	case "import":
		return exactArgs("playlist import", rest, 1, 2, "an OPML FILE and an optional NAME")
	default:
		return usagef("unknown playlist subcommand %q: use %s", args[0], playlistSubcommands)
	}
	return nil
}

// handlePlaylist runs one playlist subcommand; checkPlaylistArgs has already
// accepted the command line.
func handlePlaylist(col *audiobox.Collection, args []string, format OutputFormat) error {
	sub, rest := strings.ToLower(args[0]), args[1:]
	switch sub {
	case "list":
		return playlistList(col, format)
	case "show":
		tracks, err := col.LoadPlaylist(rest[0])
		if err != nil {
			return playlistErr("showing playlist", rest[0], err)
		}
		printAudioInfoList(tracks, format)
		return nil
	case "save":
		return playlistSave(col, rest[0], rest[1:], format)
	case "delete":
		if err := col.DeletePlaylist(rest[0]); err != nil {
			return playlistErr("deleting playlist", rest[0], err)
		}
		fmt.Printf("Deleted playlist %s\n", rest[0])
		return nil
	case "export":
		data, err := col.ExportPlaylistOPML(rest[0])
		if err != nil {
			return playlistErr("exporting playlist", rest[0], err)
		}
		_, err = os.Stdout.Write(data)
		return err
	default: // import
		return playlistImport(col, rest, format)
	}
}

// playlistErr turns the library's missing-playlist error into a negative
// answer (exit 1) and leaves every other error to be classified as it is.
func playlistErr(what, id string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return negativef("no playlist with id %s", id)
	}
	return fmt.Errorf("%s: %w", what, err)
}

func playlistList(col *audiobox.Collection, format OutputFormat) error {
	lists, err := col.GetPlaylists()
	if err != nil {
		return fmt.Errorf("listing playlists: %w", err)
	}
	switch format {
	case FormatText:
		for _, p := range lists {
			fmt.Printf("%s  %s (%d tracks)\n", p.ID, p.Name, p.TrackCount)
		}
	case FormatJSON:
		data, _ := json.MarshalIndent(map[string]interface{}{"playlists": lists}, "", "  ")
		fmt.Println(string(data))
	case FormatYAML:
		data, _ := yaml.Marshal(map[string]interface{}{"playlists": lists})
		fmt.Print(string(data))
	case FormatXML:
		type List struct {
			XMLName xml.Name                `xml:"list"`
			Items   []audiobox.PlaylistInfo `xml:"playlist"`
		}
		data, _ := xml.MarshalIndent(List{Items: lists}, "", "  ")
		fmt.Println(xml.Header + string(data))
	}
	return nil
}

// playlistSave saves the named tracks as a playlist. Every ID is checked
// first, so an unknown track is a negative answer (exit 1) and nothing is
// saved.
func playlistSave(col *audiobox.Collection, name string, ids []string, format OutputFormat) error {
	for _, id := range ids {
		if _, err := col.Read(id); errors.Is(err, sql.ErrNoRows) {
			return negativef("no track with id %s", id)
		} else if err != nil {
			return fmt.Errorf("saving playlist: %w", err)
		}
	}
	id, err := col.SavePlaylist(name, ids)
	if err != nil {
		return fmt.Errorf("saving playlist: %w", err)
	}
	printResult(format, playlistSaved{ID: id, Name: name, TrackCount: len(ids)},
		fmt.Sprintf("Saved playlist %q (%d tracks): %s", name, len(ids), id))
	return nil
}

// playlistImport reads an OPML file and creates a playlist from it.
func playlistImport(col *audiobox.Collection, args []string, format OutputFormat) error {
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	name := ""
	if len(args) > 1 {
		name = args[1]
	}
	res, err := col.ImportPlaylistOPML(data, name)
	if err != nil {
		return fmt.Errorf("importing %s: %w", args[0], err)
	}
	printResult(format, playlistImported{ID: res.ID, Name: res.Name, Imported: res.Imported, Skipped: res.Skipped},
		fmt.Sprintf("Imported %d tracks as playlist %q (%d skipped): %s", res.Imported, res.Name, res.Skipped, res.ID))
	return nil
}
