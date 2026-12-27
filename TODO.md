
# Action Items

## Bugs

- [x] Explore the Tiny Desk download errors (found 2026-12-14 on macmini-rd.local; explained and fixed the same day). The subscription `Tiny Desk Concerts` pointed at `https://feeds.npr.org/1039/rss.xml`, NPR's "NPR Topics: Music" feed: 10 stories with no `<enclosure>`, so each episode had an empty enclosure URL and a length of 0, and every sync logged `podcast download "Tiny Desk Concerts": 0 fetched, 3 failed`. The subscription now points at `https://feeds.npr.org/510306/podcast.xml` ("Tiny Desk Concerts - Audio", 300 episodes; its newest episode is dated 2022-04-14); sync and the 3 auto-downloads work. `510292` is the video feed and has no enclosures.

- [x] (v0.0.7; built 2026-12-14) A feed item with no enclosure was cataloged as a `new` episode that could never download, and each sync reported it as a failed download. Now an item with no enclosure is not cataloged; a feed whose items have none at all is reported once as `no audio in this feed: N item(s), none with an enclosure` (a feed error: it shows in the Podcasts tab and `podcast list`, and `podcast sync` exits 69), and is read again on the next sync rather than hidden by a 304.

- [x] (fixed; confirmed by the author 2026-12-14) In the list that displays Artists when I click on "T" I get list positioned at entries starting with "A". "U" shows listing starting with "V". The "S" and "R" jump points work fine.

- [x] Security (found 2026-12-11, fixed the same day, unreleased): every response carried `Access-Control-Allow-Origin: *`, a preflight for `DELETE` from any origin was approved, the `Host` header was not checked, and a cross-origin POST with a foreign `Origin` to `/api/shutdown` shut the server down. Fixed in three steps (kb plan audiobox/PL-0001, phases 1 to 3): cross-site writes refused by `Origin` and `Sec-Fetch-Site`; `Host` checked; no CORS header unless `corsOrigin` names one (a page on another site read the library on the old build and is blocked on the new, checked in Firefox). The default change belongs in the release notes: an application on another origin that uses the API must now set `corsOrigin`.

## Next

- [x] Drop terminal based player, only support playback from web browser
  - [x] cleanup any code, simplify code base if possible

- [x] Podcast support: listen to MP3s in the Audio/Podcasts directory
  - [x] flag a podcast episode as listened-to
  - [x] automatic sweep that deletes stale listened-to episodes
  - [x] flag an individual episode to be archived, exempting it from the sweep

## Ideas (2026-12-11)

- [x] Genres tab: `GET /api/list/genres`, `genre=` on `/api/tracks`, tab-scoped search, drill-down and add by whole-genre match (unreleased; codemeta releaseNotes still to add)
- [x] PWA: web app manifest, icons and a service worker so the player installs as a native-feeling window on macOS, Windows, Linux and Raspberry Pi OS (unreleased; install prompt not yet checked in Chrome/Edge/Safari; share mode over plain LAN http is not installable)
- [x] Launcher for Linux and Raspberry Pi OS, in place of a tray icon (built 2026-12-11, unreleased; Windows skipped; icon from the release zip, hand-added block in installer.sh guarded by launcher_test.go; macOS Dock bounce untouched): a menu entry (`.desktop` file and icon) that starts `audiobox server`, the way the macOS bundle does, with no new C or Rust. Today `~/.local/share/applications/Audiobox.desktop` on the dev Pi is hand-written and points at the repo's `audiobox.jpg`; the installer does not provide one.
- [x] Launching while audiobox is already running does nothing visible (fixed, unreleased; `ServerRunning`, checked with a real second launch): the second `server` fails to bind and exits before opening a browser. It should open the browser at the running server and exit (helps the macOS Dock bounce and the menu entry).
- [x] Markdown Web service (built 2026-12-11, unreleased; release notes still to add in codemeta.json): Markdown at `/` and `/search` by `Accept: text/markdown`, always at `/index.md` and `/search.md`, with the player's head linking to `/index.md`; advertised by `Link: rel=search`, `/opensearch.xml`, `/.well-known/toc.opml` and `/.well-known/bonbon.json`, with `.m3u` playlists and Play all. Design audiobox/DS-0001, audiobox/DR-0002 and audiobox/DR-0003 (accepted), plan audiobox/PL-0001, all ten phases built and the clients checked (cmarkbrowser and BonBon show audio links as files and do not play them). Still to amend: DR-0002 item 3 and DR-0003 item 4 give an old `bonbon.json` value.
- [ ] (Author's idea, 2026-12-11; later, maybe its own session; needs a design record first) `audiobox init AUDIOBOX_DIR`: host a collection on another drive or mount (for example the big USB drive on harvey). Starting audiobox from a folder that holds its Audiobox directory runs from that configuration instead of the one under `$HOME`. Meant for running server mode for the local network. Related to the open item about collections on mounted drives outside the home directory.
- [ ] (Author's idea, 2026-12-11; later, maybe its own session; needs a design record first) Find other audiobox services on the local network, so a listener can pick their own audiobox or one running on a remote server. Open: how (mDNS/DNS-SD such as `_audiobox._tcp`, or a probe of known addresses with `ServerRunningAt`), what each service says about itself (name, version, track count, from `/api/status`), and how the player switches between them without the cross-origin and `Host` rules of the cross-origin plan getting in the way.
- [ ] (Author's idea, 2026-12-14; needs a design record first) Rename an album, and edit album metadata generally (name, artist, genre, year, and the like). Found on the real library: `Fond` and `Fondo` were one album added twice, `Fondo` being the right name; `merge` kept the misspelled `Fond` and could not be reversed because `merge` cannot keep an album that has no rows. The fix was a hand rename of the folder and a SQL update of `content_url` (12 rows, same ids, so playlists were safe). An album's name comes from its folder, so a rename has to move the folder and update every row's `content_url` in one step, keep ids, and update `in_album` and the search index; a metadata edit has to survive a rescan. Related: `merge` could name which side's name wins, or warn when the two names differ and the finder cannot say which is right.
- [x] (v0.0.7; built 2026-12-14, used by the author on the real library the same day; design audiobox/DS-0005) Choose what to keep when consolidating duplicates. A Duplicates button in the Library panel opens a whole-page view: a pair opens side by side (one row per recording, size and checksum per file, a play button on every file, a seek slider and the measured length in the bottom bar), radio buttons start unselected, choosing shows the plan, one plain click does it, and the list refreshes in place. `audiobox keep KEEP_FILE DROP_FILE` and `POST /api/merge/track/plan` and `/api/merge/track` do the same for a repeated track; `POST /api/merge/plan` and `/api/merge` for an album. `merge`'s plan says when the folder names differ and which recordings each side lacks. The Markdown pages stay read only (`/duplicates/compare.md`). Prompted by Fond/Fondo, where `merge` kept the wrong name.
- [x] (v0.0.7; built 2026-12-14) The duplicates finder listed files under `Podcasts/` as repeats, and `keep` and `merge` did not look at `podcast_episodes` rows, so setting aside a file an episode row names would have left that episode pointing at a missing file (nothing was affected on the real library). The finder now skips `Podcasts/`, and `keep` and `merge` refuse a file under `Podcasts/` or one an episode row names.
- [ ] (Author's question, 2026-12-14; explore first, needs a design record before any verb) Find a podcast's real RSS feed. A show's website often says "podcast" but links only to Apple, Spotify or YouTube, not the feed, and `podcast add LABEL FEED_URL` needs the feed address. Ways to look: read the page's `<link rel="alternate" type="application/rss+xml">` tags; for an Apple Podcasts link, take the numeric id and ask Apple's public lookup (`itunes.apple.com/lookup?id=`), which returns `feedUrl` with no key, and the same service searches by name; Podcast Index (free directory, needs an API key); a YouTube channel feed lists videos, not audio, so it does not count; a Spotify-only show has no feed. Idea: a `podcast find URL_OR_NAME` verb that prints the feeds it found and subscribes to nothing (verbs take no options; ask before adding it). Not in v0.0.7.
- [ ] (Later release, not the next one; author, 2026-12-26) Consider `audiobox service install`: write and enable the systemd user unit, in place of copying the documented one (audiobox/DS-0006).
- [ ] Genre tags: ID3v1 numeric forms such as `(17)` are shown raw; map them if they turn up in a real library

## Questions

- [x] Do we still need ffmpeg for if we don't need it for playback in the terminal? No; removed from codemeta.json and README.md.


## Modernization (2026-11-16)

- [ ] I need to support putting audiobox collections on mounted drives that are not in the home directory. As the collections grow they may migrate to external drives.

To match the workspace standard (knowledge and opml are the models; Go 1.27.3 across repositories). Do one repository at a time; run the tests and `make -n release` after each step.

- [x] Go 1.27.3: change `go 1.26.2` in go.mod, the `Go >=` lines in codemeta.json, README.md and INSTALL.md; run `go mod tidy`, `go vet ./...` and the tests.
- [x] Makefile: add `generate` (cmt for version.go, CITATION.cff, about.md, installers); make `build` stop running cmt. Model: opml/Makefile.
- [x] Makefile: add `check-release` and make `release` run `generate` then `check-release`.
- [x] Makefile: add `check-go-version` (go.mod, codemeta.json and the Go in use agree); `check-release` calls it.
- [x] Drop the armv7l target and 32-bit Pi wording (dropped 2026-10-27).
- [x] publish.bash/publish.ps1: take knowledge's checked versions (a failed pull no longer publishes nothing silently).
- [x] release.bash: matches fountain's except the macOS .dmg upload, which stays.
- [x] release.ps1: knowledge's, with the macOS .dmg upload kept.
- [x] website.mak, page.tmpl, add-col-scope.lua, website.ps1: take knowledge's (check `NO_PUBLISH` and nav links).

## GitHub

- [ ] issue #16 Dark mode
      The current CSS implements a nice back on white display.
      I would would like to also be able to switch to a dark mode
      display and have the switch remembered between session. This
      should work for both localhost audiobox as well as indepenently
      for a remote listener
- [ ] issue #17 Remote listeners as PWA
      I would like to implement off-line ability for remote listeners.
      While connected I would like to be able to download to browser
      storage playlists, albums and podcasts for listening. That way
      I could run a remote listener on my phone and listen to the music
      or podcast even if I am not logged into my local network.

      Documentation must say that offline listening is experimental, that we
      expect Firefox, and that Chrome or other browsers may work.
- [ ] issue #14 podcast list should include the id
      Right now podcast list shows name, episode count and URL.
      Is the URL the id or is there something shorter? Does
      the ID need to be quoted if it is the name?
- [ ] issue #15 podcast unsubscribe PODCAST_ID
      It should be possible to unsubscribe from a podcast
      via the cli, not just WEB UI
- [x] issue #6 Bug, onsubscribing not working as expected
      After unsubscribing from a Podcast the Podcast remains listsed. I think this is because
      the directory still exists. There needs to be a means of cleanup those stale directories without
      having to use a file manager or terminal session to remove the directory
- [x] issue #7 Bug, Sweep Podcast not working as expected
      I would expect sweep podcast to remove the files I've listened too aready. This doesn't seem
      to happen. I would also expect sweep to remove the stale Podcast directories for Podcasts I am
      no longer subscribed to.

      Still to fix after v0.0.8 (which removes empty podcast folders and, when a show is removed, its episodes):

          1. A swept episode comes back. Sweep deletes the episode's record, so a later sync that reads the feed lists it again as new (it is not downloaded again automatically). Sweeping should remove the file and remember that the episode was listened to. `podcast delete` removes the record the same way.
          2. Listened episodes are only swept after podcastRetentionDays (14 by default). Decide whether that is what is wanted.
- [x] issue #4 Improved streaming support
      When I use audiobox in sharing mode the web server needs to help with the streaming while the client
      pre-fetches songs to limit buffering issues on the remote client.
- [x] issue #5 modernize cli DSL
      audiobox needs to be modernize to reflect my current practices around verb/sub-verb phrases.
      This would include configuration, setup and running audiobox in server mode so that audio can be enjoyed
      across my local network.
- [x] issue #3 De-duplicating our collecions — done in v0.0.7: `duplicates`, `merge`, `keep` and the Duplicates view
      I have some folders that duplicate albums, example a folder named with "and" in the title versus "&" in the title.
      Some are just off, I have an audiobox collection showing up with "Fond" and Fondo, two names for one single ablum.
      I do have versions some albums that have U.S. and European releases (801 Live us a U.K and U.S. release versions).
      I need a means of safely organizing my collections and identifying the likely duplicates so I can consolidate them
      where appropriate.
- [x] issue #1 TUI player needs scrolling listing and queues — closed, the terminal player was removed
- [x] issue #2 Search improvements (web player: Albums/Artists/Titles search is tab-scoped, each result list has Add All; needs a browser check) Search improvements
      When you use search you should be able to switch between albums, artist and titles.  Right now the list returned is just titles.

      We can re-use the elements visible, so if I search and "ablum" is active then the album is the search listing target, if "artists" then I am asking to return a list of artists, otherwise if title is active then titles are returned.

      I should be able to add a whole search list result set to the queue.
- [x] issue #8 using a different audio directory
      I need to be able to designate where to find the audio directory used by audio box. It is not clear from the documentation how to do this.
- [x] issue #9 documentation missing
      There should be documentation for each verb with corresponding man and web pages linked in on the website.
- [x] issue #10 podcast add podcasts location
      Adding a podcast element should be at the top of the list.
- [x] issue #11 default share address
      If the IP_ADDRESS is not provided when share is expressed on the command line then it should default to the IP address associated with the network connection and hostname 
- [x] issue #12 Player for a remote listener: show only the actions that work
      A listener on another device can browse and play, but the server refuses every change (403 "read-only in share mode"). The player still shows the buttons for those changes.

      Show a control only when this listener can use it, and omit it otherwise. This covers Scan, Sweep, Sync Podcasts, Sweep Podcasts, Share, Power Off, importing, saving and deleting playlists, subscribing and unsubscribing, the podcast episode actions, and merge or keep under Duplicates. The test is where the request comes from, not whether sharing is on: the owner on the server's own machine keeps every control while sharing.
- [x] issue #13 Explore keeping podcasts in the browser for a remote listener
      A remote listener could download and queue an episode into the browser's own storage, play it from there, and free the space with a sweep once it has been listened to.

      First decide whether this belongs in the next release (the author is inclined to support it). It needs a design record before any code. Open questions: which storage to use (audio is too big for localStorage, and service worker caching needs https or localhost, so IndexedDB is the likely choice over plain http); where "listened" is kept, since a remote listener cannot record it on the server; and whether a remote listener can get an episode the server has not downloaded.
