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
version: 0.0.7
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go >= 1.27.4
  - TypeScript


date_released: 2026-12-14
---

About this software
===================

## audiobox 0.0.7

- Finding duplicate albums (issue #3): `audiobox duplicates` and `GET /api/duplicates` list pairs of albums that may be one album twice, strongest first, with the reasons, and the tracks an album holds more than once. A pair is `duplicate` or `release` (a UK and an American release, a Deluxe or Live edition: never joined). Names are compared without case, punctuation, diacritics or release words, and a `(1)` copy suffix is ignored. It only reads
- Consolidating them, safely: `audiobox merge KEEP DROP` prints a plan and changes nothing; `--yes` does it. Files KEEP lacks move into KEEP and keep their records (playlists still work); files KEEP already has go to a holding folder beside the library (`~/Audio-merged`) and their playlist entries follow. Nothing is deleted or overwritten. The plan says when the two folder names differ and which recordings each side lacks
- `audiobox keep KEEP_FILE DROP_FILE` does the same for a track held twice inside one album
- The Duplicates view: a Duplicates button in the Library panel opens a page of its own. A pair opens side by side with each file's size and checksum, a play button on every file, and a bottom bar with the title, play, next, a seek slider and the length each file measures when played. Radio buttons start unselected, choosing shows the plan, one click does it, and the list refreshes without a reload; music keeps playing. The Duplicates tab is gone
- New routes: `GET /api/duplicates/compare`, `POST /api/merge/plan`, `POST /api/merge`, `POST /api/merge/track/plan`, `POST /api/merge/track`; a write must come from the server's own page. Markdown pages `/duplicates` and `/duplicates/compare` only read; the home page and toc.opml list Duplicates under a Library heading
- The duplicates tools leave podcast files alone: the finder skips `Podcasts/`, and `merge` and `keep` refuse a file under `Podcasts/` or one a podcast episode names
- The Library panel's buttons are grouped as columns (Collection, Podcasts, Playlists, Sharing, Curate)
- Help and man pages `audiobox-duplicates.7`, `audiobox-merge.7` and `audiobox-keep.7`
- Fixed: a feed item with no enclosure is no longer cataloged as an episode that can never download; a feed with no audio at all is reported once (exit 69)

## Authors

- [R. S. Doiel](https://orcid.org/0000-0003-0900-6903)






audiobox is a Go + TypeScript application for managing an audio collection. It stores metadata in a SQLite3 database (using schema.org AudioObject / MusicRecording vocabulary), serves a web UI from an embedded file system, and streams audio over HTTP. It uses "https://github.com/dhowden/tag" to extract embedded metadata from audio files.

This software is for Lourdes.

- [License](https://www.gnu.org/licenses/agpl-3.0.txt)
- [Code Repository](https://github.com/rsdoiel/audiobox)
  - [Issue Tracker](https://github.com/rsdoiel/audiobox/issues)

## Programming languages

- Go >= 1.27.4
- TypeScript




## Software Requirements

- Go >= 1.27.4
- github.com/rsdoiel/opml >= 0.0.12


## Software Suggestions

- CMTools >= 0.0.45b
- Pandoc >= 3.1
- GNU Make >= 3
- Deno >= 2.4.0


