# Changes

Reconstructed for v0.0.1 to v0.0.5 from each tag's `codemeta.json` release notes; maintained going forward.

## v0.0.10 — 2026-12-27

### Added

- **Listening away from the server, experimental** (issue #17): a listener on another device can save albums and playlists,
  and with the server out of reach plays them and saved podcast episodes. Firefox is expected; other browsers may not work
  offline. See the user manual.
- **HTTPS while shared:** on the share address, port 8443 (new setting `httpsPort`), with a self-signed certificate that
  audiobox makes and keeps in its home folder. The browser warns the first time.
- **A dark display** (issue #16), chosen with a header button and remembered in the browser. The header shows the version.
- `podcast unsubscribe` is a second name for `podcast remove` (issue #15).

### Changed

- A shared server's addresses are listed with `https` first, and **Copy** gives the `https` address by name. For scripts:
  `server status -fmt json` gains `httpsURL` and `httpsNameURL`; `shareURL` is still the plain `http` address.
- `POST /api/share/on` refuses an address that is not IPv4.
- `podcast list` quotes a show's name when a shell needs it, and its help says the name is the ID (issue #14).

### Fixed

- An empty library answers `[]` for its albums and titles, not `null`.

## v0.0.9 — 2026-12-26

### Added

- **Choosing the audio folder** (issue #8): `audiobox init AUDIO_DIR` sets it, `audiobox config` and `config set` show and
  change settings, and `AUDIOBOX_HOME` runs a second instance. New settings `podcastFolder` and `openBrowser`, and a
  documented systemd user service.
- **Server sub-verbs** (issue #5): `server start`, `start share`, `share`, `unshare`, `status` and `stop`. `server share`
  switches sharing on in a running server. New `version` and `license` verbs.
- **Pre-fetching for a listener on another device** (issue #4): the next track is downloaded while the current one plays,
  to limit buffering.
- **Keeping podcast episodes on another device** (issue #13): a downloaded episode can be saved in the browser, played from
  there, and swept once listened to.
- **`GET /api/status` reports `writable`:** whether the request may make changes.

### Changed

- **`audiobox server` and plain `audiobox` are never shared** (issue #5), even with a `shareAddress` saved. Use
  `audiobox server share` or `server start share`. **A systemd unit that should share must run `server start share`.**
- **Sweep Podcasts and `podcast sweep` remove listened episodes at once** (issue #7). Set `podcastRetentionDays` to wait
  that many days; a negative value turns the sweep off.
- **Scan skips the `Podcasts/` folder** (issue #8).
- **A listener on another device sees only the controls that work there** (issue #12), and playlists saved there are kept in
  that browser. Every control is still there at `localhost`; the share or `.local` address counts as another device, even
  on the server's own computer.

### Fixed

- A swept, deleted or migrated episode stays gone; a later sync no longer lists it as new (issue #7).
- Sweep refuses to run without `--yes` when none of the cataloged files are there, so an unplugged drive no longer empties
  the catalog. A missing audio folder stops every library command (issue #8).
- A port held by another program is an error (exit 69), not a server running with nothing listening.

## v0.0.8 — 2026-12-26

### Added

- **A show left over from an earlier unsubscribe can be removed** (issue #6): open it and press Delete show, or use
  `audiobox podcast remove LABEL`.
- **Routes:** `GET /api/podcasts/shows/{label}/removal` says what removing a show would delete;
  `DELETE /api/podcasts/shows/{label}` does it.
- **A web page and man page for every verb**, linked from the user manual (issue #9). The website also publishes the
  Markdown pages and a table of contents for Markdown browsers.

### Changed

- **Removing a podcast deletes its episodes** (issue #6), with their files and the empty folder, except those marked keep.
  The player asks first and says how many; `audiobox podcast remove LABEL` only says what it would delete until you add
  `--yes`. **For scripts:** removing a show that has episodes now needs `--yes`, and it no longer keeps them.
- **Sweep Podcasts also removes empty folders** under `Podcasts/` (issue #7). Listened episodes are still removed only after
  the retention period (14 days by default).
- **`audiobox server share` no longer needs an address** (issue #11): it uses the saved one while this machine has it, else
  the address of the current network connection, and prints the `NAME.local` address too.
- **The Subscribe form is at the top** of the Podcasts tab (issue #10).
- **Help text is Markdown** in man page structure, so `audiobox help TOPIC` shows Markdown.
- Go 1.27.5 or later is required to build.

## v0.0.7 — 2026-12-14

### Added

- **Finding duplicate albums** (issue #3). `audiobox duplicates` and `GET /api/duplicates` list pairs of albums that may be
  one album twice, strongest first, with the reasons, and the tracks an album holds more than once. A pair is `duplicate`
  (every recording of one is in the other) or `release` (a UK and an American release, a Deluxe or Live edition: never
  joined). Names are compared without case, punctuation, diacritics or release words, "&" and "and" alike, and a `(1)` copy
  suffix is ignored. It only reads.
- **Consolidating them, safely.** `audiobox merge KEEP DROP` prints a plan and changes nothing; `--yes` does it. Files in DROP
  that KEEP lacks move into KEEP and keep their records, so playlists still work. Files KEEP already has go to a holding
  folder beside the library (`~/Audio-merged`) and their playlist entries are pointed at the KEEP track. Nothing is deleted
  or overwritten. The plan says when the two folder names differ ("the album will be called Fondo") and which recordings each
  side lacks, because only you know which name is right.
- **`audiobox keep KEEP_FILE DROP_FILE`** does the same for a track held twice inside one album (`01 Fafa.mp3` and
  `01 Fafa(1).mp3`): the other file goes to the holding folder and its playlist entries follow.
- **The Duplicates view.** A Duplicates button in the Library panel opens a page of its own. A pair opens side by side, one
  row per recording with each file's size and checksum, a play button on every file, and a bottom bar with the title, play,
  next, a seek slider and the length each file measures when played (a cut-off file stands out). The radio buttons start
  unselected; choosing one shows the plan; one plain click does it, and the list refreshes without a reload. Music keeps
  playing throughout. `release` pairs open for information only.
- **Routes:** `GET /api/duplicates/compare` (two albums, or two files of one repeat), `POST /api/merge/plan`,
  `POST /api/merge`, `POST /api/merge/track/plan`, `POST /api/merge/track`. A write must come from this server's own page
  (`Origin`, `Sec-Fetch-Site`, `Host`), as for every other write.
- **Markdown pages:** `/duplicates` lists the findings and links each pair to `/duplicates/compare` (also `.md`), a table of
  the two albums. They only read. The home page and `toc.opml` list Duplicates last, under a Library heading.
- **Help and man pages** `audiobox-duplicates.7`, `audiobox-merge.7` and `audiobox-keep.7`.

### Changed

- **Podcast files are left alone by the duplicates tools.** The finder does not list anything under `Podcasts/`, and `merge` and
  `keep` refuse an album or file that is under `Podcasts/` or that a podcast episode names, because the episode would keep
  pointing at the old path. The podcast commands (`podcast delete`, `podcast sweep`) manage those files.
- **The Library panel's buttons are grouped as columns** (Collection, Podcasts, Playlists, Sharing, Curate), each status
  below its own button.
- **There is no Duplicates tab.** It was read only; the Library panel's Duplicates button replaces it.

### Fixed

- **A feed item with no enclosure** is no longer cataloged as an episode that can never download. A feed whose items have none
  is reported once ("no audio in this feed", exit 69) and read again on the next sync.
- A repeated pair of files found two ways (same position and same bytes) is listed once, with both reasons.

## v0.0.6 — 2026-12-14

### Changed

- **Cross-origin defaults are closed.** No `Access-Control-Allow-Origin` header is sent unless `corsOrigin` in `audio.yaml`
  names an origin (or `*`). **An application on another origin that uses the API must now set `corsOrigin`.** A request whose
  `Host` does not name the server is refused, and a POST, PUT, PATCH or DELETE sent by a page on another site is refused by its
  `Origin` and `Sec-Fetch-Site`. Before, every response allowed any origin and a foreign page could shut the server down.
- **Exit status follows the workspace convention.** 0 success; 1 nothing found or no such record, playlist, track, show or
  episode; 2 a wrong command line; then 65, 66, 69, 70, 74, 75, 77 and 78 for what went wrong (see EXIT STATUS in the man
  page). **For scripts:** a search with no results now exits 1 (it exited 0 and printed text), `delete` of a missing ID exits 1
  (it printed "Deleted" and exited 0), and `-fmt csv` exits 2 (it fell back to text). With `-fmt json` an error is also written
  to standard output as `{"error","class","code"}`.
- **The terminal player is gone**, with its beep and termlib dependencies. Playback is from a web browser. ffmpeg is no longer
  required.
- **Help and the man pages name the program `audiobox`**, not the path it was run by.
- **The web player bundle is committed**, so `go install` works.
- **`podcast list` and `/api/podcasts/shows` list a subscription before its first sync**, with no episodes and "not synced yet";
  both used to list only what a sync had stored.
- **The installer's Linux menu step survives `make generate`**: `add_launcher_block.bash` puts `installer_launcher.block` back
  after `cmt` rewrites `installer.sh`, and tests guard it.

### Added

- **Podcasts.** Subscriptions are the list items in `~/Audio/Podcasts/subscriptions.md`.
  - *Sync* reads every feed, catalogs new episodes and downloads the newest 3 of each show's fresh episodes
    (`podcastAutoDownload` in `audio.yaml` sets another number; a negative one turns it off). A feed that cannot be read is
    reported and the rest go on.
  - *Catch up* on a back catalog with `podcast get-since SHOW DATE` and `podcast get-range SHOW FROM TO`, or the slider and
    Download now in a show's view. Dates are UTC with the local date in parentheses where it differs. A range of more than 500
    episodes is refused.
  - *Listen* from the queue next to music; an episode's end moves on to the next queued track. Mark an episode listened or keep
    it; the sweep deletes listened episodes older than the retention period, except those kept; `podcast migrate` moves an
    episode into the music library.
  - *Unsubscribe* with `podcast remove LABEL`, `DELETE /api/podcasts/subscriptions/{label}`, or the Unsubscribe button inside an
    open show. It removes only that line from `subscriptions.md` and keeps episodes already stored.
  - *The Podcasts tab* has one clickable row per subscription; a show's view groups Downloaded, New and Listened episodes with
    labeled Queue and Download buttons, and shows size and duration (a duration estimated from the size is marked `~`).
- **Command-line verbs for what the web player does:** `list genres` and `list folders`;
  `playlist list|show|save|delete|export|import` (OPML);
  `podcast list|add|remove|sync|get|get-since|get-range|mark|delete|migrate|sweep`. Verbs take no options.
- **`audiobox help index`** lists the help topics; each has its own man page, `audiobox-TOPIC.7`, built by `make build`.
- **Markdown Web service.** The same server answers Markdown clients (cmarkbrowser, BonBon, curl): `/` and `/search` return
  Markdown when `Accept` asks for it, and every page is always at `/x.md`. Browse pages for albums, artists and genres, `.m3u`
  playlists and Play all links, and OpenSearch discovery by the `Link` header.
- **Discovery files:** `/.well-known/toc.opml` and `/.well-known/bonbon.json` (`urlSearch`, absolute, no query).
- **A Genres tab**, `/api/list/genres`, and a genre filter on `/api/tracks`.
- **Installable web app (PWA):** manifest, icons and service worker.
- **A Linux application-menu entry**, installed from the release zip; starting a second copy opens the running server instead of
  failing.
- **Search:** tab-scoped Artists and Titles results and Add All.

### Fixed

- **Downloads from feeds that serve audio as `binary/octet-stream`** (Substack) no longer fail; a page or any other non-audio
  type is still refused.
- **Pressing Sync Podcasts, Sweep Podcasts, Scan or Sweep a second time** no longer leaves the button disabled.
- **The podcast API answers `[]`, not `null`,** for an empty list of shows, subscriptions or episodes, so a show with no episodes
  opens.
- **The A-Z jump bar** lands on the right row (it prefers the filed-under row and scrolls by panel rectangle).
- **Episode sizes** are filled in for episodes cataloged before sizes were kept.

## v0.0.5 — 2026-07-17

### Changed

- **Albums and Folders tabs resolve tracks by exact directory** rather than a tag search, which fixes albums that appeared empty
  or pulled in tracks from a similarly named sibling ("Travel" and "Travels with Jack").
- **Exact field-scoped queries** (`album:`, `artist:`, `title:`) no longer fall back to fuzzy matching on zero results; only
  free-text queries get typo tolerance.
- **Artists tab:** clicking an artist shows their albums first, each with its own add-to-queue button.
- **Albums tab:** plain text filters by album or artist name; the `album:`, `artist:`, `title:` and `genre:` prefixes are
  documented in the search box.
- **Folders tab:** the browse tree expands every directory at every depth (it stopped at two), each selectable, toggleable and
  queueable.
- **Librarian-style sort** for Albums, Artists and Titles: a leading "The", "A" or "An" is ignored for filing; the displayed
  text is unchanged.
- **Queue shuffle** protects a track only once playback has started, so a newly built, unplayed queue reshuffles fully.

### Added

- **An A-Z jump bar** on Albums, Artists and Titles that stays visible while scrolling; an entry is reachable from its filed-under
  letter and from its literal first-word letter.
- **Playlists import and export as OPML 2.0.** Tracks are matched by file path, not database ID, so playlists survive a rescan.
  "Build Playlist…" makes a playlist from an artist name substring, a release year range and one-off folder exclusions.
- **WAV metadata:** a RIFF `LIST`/`INFO` parser is the fallback tag source for `.wav` files, recovering artist, title, album and
  genre when they are embedded.

### Fixed

- A library laid out as `Music/Albums/<Album>/track.wav` no longer takes the container folder name ("Music") as the artist.

## v0.0.4 — 2026-05-29

### Added

- **A Folders tab:** a two-level browse tree with per-folder ON/OFF toggles. The exclusions are saved in `audio.yaml` and applied
  to the Albums, Artists and Titles views.
- **Playlists:** save the queue as a named playlist; load or delete saved playlists from a Playlists tab (the schema gains the
  `playlists` and `playlist_tracks` tables).
- **Network sharing:** the Share button enables LAN access on a chosen IPv4 address; write operations are limited to loopback
  clients; the address is kept in the configuration.
- **Grouped search results** (Albums, Artists, Titles, Tracks) with per-group Add All and per-item add and remove buttons.
- **Player:** an always-visible now-playing panel, a folder context line, a queue runtime estimate, per-item remove,
  auto-advance at the end of a track, and no autoplay when adding to the queue.
- **An elapsed-time indicator** during scan and sweep.

### Changed

- **`content_url` values are stored relative to `AudioDir`;** a migration converts absolute paths when the database is opened.

### Fixed

- The scan, sweep and share status buttons read their DOM elements at click time, which removes null-reference errors in the
  polling callbacks.
- The share listener restarts 300 ms later, so the HTTP response is delivered before the connection closes.

## v0.0.3 — 2026-05-05

### Added

- **A shuffle feature** and other web UI improvements.
- **Better deployment on macOS.**

### Fixed

- Bugs with missing audio file metadata.

## v0.0.2 — 2026-05-02

### Changed

- **The web UI initializes the collection on first run.**

### Fixed

- Display bugs in the terminal player.

## v0.0.1 — 2026-05-02

### Added

- **Listening with `audiobox`** through a terminal player, and a web UI from the server action.
