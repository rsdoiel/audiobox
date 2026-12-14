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
version: 0.0.6
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go >= 1.27.4
  - TypeScript


date_released: 2026-12-14
---

About this software
===================

## audiobox 0.0.6

- Markdown Web service: the same server now answers Markdown clients (cmarkbrowser, BonBon, curl). `/` and `/search` return Markdown when the Accept header asks for it, and every page is always available at `/x.md`; browse pages for albums, artists and genres, `.m3u` playlists and Play all links, and OpenSearch discovery via the Link header
- Discovery files: `/.well-known/toc.opml` (table of contents) and `/.well-known/bonbon.json` (`urlSearch`, absolute, no query); empty `count` and `startIndex` mean the default
- Genres tab, `/api/list/genres` and a genre filter on `/api/tracks`
- Installable web app (PWA): manifest, icons and service worker
- Linux application-menu entry installed from the release zip; launching a second copy opens the running server instead of failing
- Search: tab-scoped Artists and Titles results and Add All (issue #2)
- Security: no CORS header unless `corsOrigin` names an origin (a changed default); requests whose Host does not name the server are refused; cross-site writes are refused by Origin and Sec-Fetch-Site
- Removed the terminal player and its beep/termlib dependencies; ffmpeg is no longer required
- A-Z jump bar fix: prefers the filed-under row and scrolls by panel rectangle
- The web player bundle is committed, so `go install` works
- Exit status follows the workspace convention: 0 success, 1 nothing found or no such record, 2 a wrong command line, then 65, 66, 69, 70, 74, 75, 77 and 78 for what went wrong (see EXIT STATUS in the man page). A search with no results and a delete of a missing ID now exit 1, an unknown -fmt value exits 2, and errors are one line starting "audiobox:". With -fmt json a failure is also written to standard output as {"error", "class", "code"}.
- New command-line verbs for what the web player does: `list genres` and `list folders`; `playlist list|show|save|delete|export|import` (OPML); `podcast list|add|remove|sync|get|get-since|get-range|mark|delete|migrate|sweep`. They return the same exit classes as the other verbs, and a feed or episode that cannot be fetched is exit 69.
- Help: `audiobox help index` lists the help topics, and each topic has its own man page (`audiobox-TOPIC.7`, built by `make man`). Help and the man pages now name the program `audiobox` rather than the path it was run by.
- Podcasts: a sync now downloads the newest 3 of each show's fresh episodes (`podcastAutoDownload` in `audio.yaml` sets another number; a negative one turns it off). To catch up on a back catalog use `podcast get-since SHOW DATE` or `podcast get-range SHOW FROM TO`, or the slider in a show's view in the Podcasts tab. Dates are UTC, with the local date in parentheses where it differs; episode lists show size and duration (a duration estimated from the size is marked `~`)
- Podcasts tab: one clickable row per subscription, listed before its first sync; a show's view groups Downloaded, New and Listened episodes with labeled Queue and Download buttons; Unsubscribe (`podcast remove LABEL`, `DELETE /api/podcasts/subscriptions/{label}`) takes the line out of `subscriptions.md` and keeps episodes already stored
- Fixed: downloads from feeds that serve audio as `binary/octet-stream` (Substack) no longer fail; pressing Sync Podcasts, Sweep Podcasts, Scan or Sweep a second time no longer leaves the button disabled; the podcast API answers `[]`, not `null`, for an empty list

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


