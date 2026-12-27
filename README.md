

# audiobox

audiobox is a Go + TypeScript application for managing an audio collection. It stores metadata in a SQLite3 database (using schema.org AudioObject / MusicRecording vocabulary), serves a web UI from an embedded file system, and streams audio over HTTP. It uses "https://github.com/dhowden/tag" to extract embedded metadata from audio files.

This software is for Lourdes.

## Listening away from the server (experimental)

A shared audiobox also answers HTTPS, so a phone can save albums, playlists and podcast episodes
and play them with no connection to it. It is expected to work in Firefox; other browsers may not
work offline. See [Listening away from the server](user_manual.md#listening-away-from-the-server-experimental).

## Release Notes

- version: 0.0.8
- status: active
- released: 2026-12-26

- Removing a podcast now deletes its episodes, their files and the empty folder, except episodes marked keep (issue #6). The player asks first and says how many; `audiobox podcast remove LABEL` only says what it would delete until you add `--yes`. For scripts: removing a show that has episodes now needs `--yes`, and it no longer keeps them
- A show left over from an earlier unsubscribe can be removed: open it and press Delete show, or use `podcast remove`
- Sweep Podcasts and `podcast sweep` also remove empty folders under `Podcasts/` (issue #7). Listened episodes are still removed only after the retention period (14 days by default)
- New routes: `GET /api/podcasts/shows/{label}/removal` and `DELETE /api/podcasts/shows/{label}`
- `audiobox server share` no longer needs an address (issue #11): it uses the saved one while this machine has it, else the address of the current network connection, and prints the NAME.local address too
- The Subscribe form is at the top of the Podcasts tab (issue #10)
- Every verb has a web page and man page linked from the user manual (issue #9). Help text is now Markdown in man page structure, so `audiobox help TOPIC` shows Markdown. The website also publishes the Markdown pages and a table of contents for Markdown browsers
- Go 1.27.5 or later is required to build

## Software Requirements

- Go >= 1.27.5

### Software Suggestions

- CMTools >= 0.0.45b
- Pandoc >= 3.1
- GNU Make >= 3
- Deno >= 2.4.0



## Related resources



- [Getting Help, Reporting bugs](https://github.com/rsdoiel/audiobox/issues)
- [LICENSE](https://www.gnu.org/licenses/agpl-3.0.txt)
- [Installation](INSTALL.md)
- [About](about.md)

