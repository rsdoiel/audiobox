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
version: 0.0.9
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go >= 1.27.5
  - TypeScript


date_released: 2026-12-26
---

About this software
===================

## audiobox 0.0.9

- Changed: `audiobox server` and plain `audiobox` are never shared, even with a `shareAddress` saved. Use `audiobox server share` or `server start share`; a systemd unit that should share must run `server start share` (issue #5)
- Changed: Sweep Podcasts and `podcast sweep` remove listened episodes at once. Set `podcastRetentionDays` to wait that many days; a negative value turns the sweep off (issue #7)
- Changed: an episode that is swept, deleted or moved to the library stays gone; a later sync no longer lists it as new (issue #7)
- Changed: Sweep refuses to run without `--yes` when none of the cataloged files are there, so an unplugged drive no longer empties the catalog. A missing audio folder stops every library command (issue #8)
- Changed: Scan skips the `Podcasts/` folder (issue #8)
- Changed: a port held by another program is an error (exit 69), not a server running with nothing listening
- Choose your audio folder with `audiobox init AUDIO_DIR`, show and change settings with `config` and `config set`, and run a second instance with `AUDIOBOX_HOME`. New settings `podcastFolder` and `openBrowser`, and a documented systemd user service (issue #8)
- New `server start`, `start share`, `share`, `unshare`, `status` and `stop`; `server share` switches sharing on in a running server. New `version` and `license` verbs (issue #5)
- On another device the player shows only the controls that work there, and playlists saved there are kept in that browser. Every control is still there at `localhost`; the share or `.local` address counts as another device, even on the server's own computer (issue #12)
- On another device the next track is downloaded while the current one plays, to limit buffering (issue #4)
- On another device a downloaded podcast episode can be saved in the browser, played from there and swept once listened to (issue #13)
- `GET /api/status` reports `writable`: whether the request may make changes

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


