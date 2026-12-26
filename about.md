---
title: audiobox
abstract: |-
  audiobox is a Go + TypeScript application for managing an audio collection. It stores metadata in a SQLite3 database (using schema.org AudioObject / MusicRecording vocabulary), serves a web UI from an embedded file system, and streams audio over HTTP. It uses "https://github.com/dhowden/tag" to extract embedded metadata from audio files.

  This software is for Lourdes.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903



repository_code: https://github.com/rsdoiel/audiobox
version: 0.0.8
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go >= 1.27.5
  - TypeScript


date_released: 2026-12-26
---

About this software
===================

## audiobox 0.0.8

- Removing a podcast now deletes its episodes, their files and the empty folder, except episodes marked keep (issue #6). The player asks first and says how many; `audiobox podcast remove LABEL` only says what it would delete until you add `--yes`. For scripts: removing a show that has episodes now needs `--yes`, and it no longer keeps them
- A show left over from an earlier unsubscribe can be removed: open it and press Delete show, or use `podcast remove`
- Sweep Podcasts and `podcast sweep` also remove empty folders under `Podcasts/` (issue #7). Listened episodes are still removed only after the retention period (14 days by default)
- New routes: `GET /api/podcasts/shows/{label}/removal` and `DELETE /api/podcasts/shows/{label}`
- `audiobox server share` no longer needs an address (issue #11): it uses the saved one while this machine has it, else the address of the current network connection, and prints the NAME.local address too
- The Subscribe form is at the top of the Podcasts tab (issue #10)
- Every verb has a web page and man page linked from the user manual (issue #9). Help text is now Markdown in man page structure, so `audiobox help TOPIC` shows Markdown. The website also publishes the Markdown pages and a table of contents for Markdown browsers
- Go 1.27.5 or later is required to build

## Authors

- [R. S. Doiel](https://orcid.org/0000-0003-0900-6903)






audiobox is a Go + TypeScript application for managing an audio collection. It stores metadata in a SQLite3 database (using schema.org AudioObject / MusicRecording vocabulary), serves a web UI from an embedded file system, and streams audio over HTTP. It uses "https://github.com/dhowden/tag" to extract embedded metadata from audio files.

This software is for Lourdes.

- [License](https://www.gnu.org/licenses/agpl-3.0.txt)
- [Code Repository](https://github.com/rsdoiel/audiobox)
  - [Issue Tracker](https://github.com/rsdoiel/audiobox/issues)

## Programming languages

- Go >= 1.27.5
- TypeScript




## Software Requirements

- Go >= 1.27.5
- github.com/rsdoiel/opml >= 0.0.12


## Software Suggestions

- CMTools >= 0.0.45b
- Pandoc >= 3.1
- GNU Make >= 3
- Deno >= 2.4.0


