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
version: 0.0.10
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go >= 1.27.5
  - TypeScript


date_released: 2026-12-27
---

About this software
===================

## audiobox 0.0.10

- Listening away from the server, experimental: a listener on another device can save albums and playlists, and with the server out of reach plays them and saved podcast episodes. Firefox is expected; other browsers may not work offline (issue #17)
- While shared, the server also answers HTTPS on port 8443 (new setting `httpsPort`) with a self-signed certificate that audiobox makes. The browser warns the first time
- A dark display, chosen with a header button and remembered in the browser. The header shows the version (issue #16)
- `podcast unsubscribe` is a second name for `podcast remove` (issue #15); `podcast list` quotes a show's name when a shell needs it, and its help says the name is the ID (issue #14)
- Changed: a shared server's addresses are listed with `https` first, and Copy gives the `https` address by name. `server status -fmt json` gains `httpsURL` and `httpsNameURL`; `shareURL` is still the plain `http` address
- Changed: `POST /api/share/on` refuses an address that is not IPv4
- Fixed: an empty library answers `[]` for its albums and titles, not `null`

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


