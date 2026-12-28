
# User Manual

- [README](./)
- [Man page](audiobox.1.md)
- [Installation](INSTALL.md)
- [Reference pages](#reference-pages), one for each verb


## Where things are kept

audiobox keeps its settings and database in its home folder, `~/Audio`, or the folder the
`AUDIOBOX_HOME` environment variable names. To keep the audio files somewhere else, such as a
USB drive:

    audiobox init /media/alice/drive/Audio
    audiobox scan

`audiobox config` shows the settings and `audiobox config set KEY VALUE` changes one. When the audio
folder is missing (the drive is not mounted), commands that use the library stop and say so.

`audiobox server share` shares the running server on your network and `audiobox server unshare`
stops sharing; `server status` and `server stop` report on it and shut it down. Sharing lasts for
one run: a plain `audiobox` is never shared. To serve your home network from a second audiobox
running as a service, see [audiobox server](audiobox-server.7.md).

## Theater and Books

What is under `Theater/` or `Books/` in the audio folder has its own tab in the player, Theater
or Books, where you open an album or add it to the queue. A tab shows only when its folder has
something to list. The Albums, Artists, Genres and Titles tabs list music only, which is
everything else. Switching a folder off in the Folders tab leaves it out of these tabs too.

## Folders

In the Folders tab, ▸ shows a folder's sub-folders and ▾ hides them. The top folders start open
and the rest closed, and each browser remembers what you opened.

## Dark display

The button in the player's header switches between the light and dark display. Each browser
remembers its own choice. The header also shows the version of audiobox you are using.

## Lock screen controls

While a track is selected, a phone that supports it shows the title, artist and album on its lock
screen and in its notifications, with play, pause, previous, next and seek controls. Which
controls appear depends on the phone and the browser. A browser may still stop the music when the
screen locks. If yours does, open an album's or a search's "Play all" playlist in a player such as
VLC, from the server's Markdown pages (see "Using audiobox from a Markdown browser").

## Listening away from the server (experimental)

A phone or another computer can save albums, playlists and podcast episodes from your shared
audiobox and play them with no connection to it. This is experimental. It is expected to work in
Firefox; Chrome and other browsers may not work offline.

### Set up the phone

1. On the computer with the music, run `audiobox server share` (or press **Share** in the player).
2. On the phone, on the same network, open the `https` address it shows, such as
   `https://harvey.local:8443`. If the phone cannot find the name, use the `https` IP address.
3. Firefox warns of a security risk, because audiobox made the certificate itself and no
   certificate authority has signed it. Choose **Advanced**, then **Accept the Risk and Continue**.
4. If you like, add the page to the home screen from Firefox's menu, so it opens like an app.

### Save while you are home

- **Albums and playlists:** press **⬇ Save** beside one. The button counts the tracks as they are
  stored and then reads **✓ Saved**. Press it again to take up changes to a playlist.
- **Podcast episodes:** press **⬇ Save** beside a downloaded episode.

**Saved in this browser**, at the top of each of those tabs, shows what you have saved and the
space it uses, and removes it. A track in two saved lists is stored once.

### Away from home

Open the player. It says it is offline and shows the **Albums**, **Playlists** and **Podcasts**
tabs, listing what is saved. A playlist you made on the phone is listed too when all of its tracks
are saved. When the server can be reached again the whole library returns; **Retry** asks at once.

### Things to know

- **The warning comes back** when the certificate is replaced: after a year, or after the
  computer's name or IP address changes, the next time sharing starts. Accept it again.
- **Saved music belongs to the address** you saved it from. Music saved at the name is not there at
  the IP address. Use the name where you can, since it stays the same when the router gives the
  computer a new IP address.
- **The browser may delete saved music** when the phone runs low on space.
- A plain `http` address still plays music, but cannot be used offline.
- To move the HTTPS port: `audiobox config set httpsPort 9443`, then start the server again.

## Using audiobox from a Markdown browser

The server that opens the player also answers Markdown browsers such as BonBon and cmarkbrowser.
Start `audiobox` (or `audiobox server share` to reach it from another machine) and point
the browser at its address, for example `http://localhost:8010/`. A Markdown browser is sent
Markdown pages; a web browser is sent the player. You do not need a special address.

- **Pages.** The home page links to Albums, Artists and Genres; each album, artist and genre has
  its own page listing its tracks. Long lists are paged with "Previous" and "Next" links.
- **Search.** In cmarkbrowser press `S` and type words (the same queries as the player's search box:
  `artist:Gould`, `genre:Baroque`, `/regex/`). In BonBon use the search box in the address bar.
- **Moving around.** `/.well-known/toc.opml` lists the pages, so cmarkbrowser's `]` and `[` keys and
  BonBon's arrows step through Home, Albums, Artists and Genres.
- **Playing.** A track and a "Play all" link are links to audio. The Markdown browsers show the
  address and offer a download, but do not play it. Give the address to a player instead, for
  example `vlc http://localhost:8010/genre.m3u?name=Rock` or `mpv --no-video` with the same address.
- **Same address, different file.** Every page also has an address that always answers Markdown,
  such as `/index.md` and `/albums.md`. The player's page links to `/index.md` for a client that
  reads HTML first.

The pages are read-only and show only what the player shows (the excluded folders stay hidden).
A page answers only a request whose `Host` names the server: an IP address, `localhost`, or, while
sharing, the machine's name. The list of every route and its parameters is at `/api/help`.


## Podcasts

Podcasts are listened to in the web player, next to the music, and managed from the Podcasts tab
or from the command line. Both do the same things; `audiobox help podcast` is the reference.

- **Subscribe.** Add a show with the form at the top of the Podcasts tab, or `audiobox podcast add
  LABEL FEED_URL`. Subscriptions are the list items in `~/Audio/Podcasts/subscriptions.md`, so you can
  also edit that file. A new subscription is listed at once and shows "not synced yet".
- **Sync.** Sync Podcasts (or `audiobox podcast sync`) reads every feed, catalogs new episodes and
  downloads the newest 3 of each show's fresh episodes. `podcastAutoDownload` in `audio.yaml` sets
  another number; a negative one turns downloading off. A feed that cannot be read is reported and
  the others carry on.
- **Catch up.** Open a show and use the slider and Download now, or `audiobox podcast get-since SHOW
  DATE` and `get-range SHOW FROM TO`, to download older episodes. Dates are `YYYY-MM-DD` and read as
  UTC; lists show the local date in parentheses where it differs.
- **Listen.** Downloaded episodes have a Queue button and play in the same queue as music, so an
  episode's end moves on to the next queued track. Mark an episode listened, or keep it to exempt it
  from the sweep.
- **Tidy up.** Sweep Podcasts (or `podcast sweep`) deletes listened episodes, except those marked keep, and removes empty podcast folders. An episode that is swept, deleted
  or moved into the library is not listed again by a later sync.
- **Remove a show.** Open it and press Unsubscribe (Delete show, for one with no subscription), or run
  `audiobox podcast remove LABEL`. Its episodes and their files are deleted, except those marked keep,
  along with the folder left empty. The player asks first, saying how many; the command only says what
  it would delete until you add `--yes`.


## Finding and consolidating duplicate albums

A collection grows duplicates: a folder named with "and" beside one with "&", an album added twice
under two spellings, a track copied as `01 Song(1).mp3`. audiobox finds the likely ones and helps you
consolidate them without losing anything. Nothing is ever deleted: what is set aside goes to a holding
folder beside the library, the audio folder's name with `-merged` added (`~/Audio-merged`), where a scan
does not look. You delete that folder when you are satisfied.

- **Find.** `audiobox duplicates` lists pairs of albums, strongest first, and the tracks an album holds
  twice. A pair is `duplicate` (every recording of one is in the other) or `release` (they look alike
  but differ in track list or in a word such as Live, Deluxe or American: probably two albums you want
  both of, and never joined). In the player, the **Duplicates** button in the Library panel opens the
  same list as a page of its own; **Back to browsing** returns to what you were doing, and music keeps
  playing.
- **Compare.** Open a pair to see the two albums side by side, one row per recording, with each file's
  size and checksum. A **▶** on every file plays it; the bar at the foot has a seek slider and shows
  how long each file turned out to be, so a file that is cut short or encoded differently stands out.
  `/duplicates/compare.md?a=FOLDER&b=FOLDER` shows the same table in a Markdown browser.
- **Choose which to keep.** Only you know which name is right (`Fondo`, not `Fond`), so no choice is
  made for you: the radio buttons start unselected. Choosing one shows the plan, including a line when
  the two folder names differ ("the album will be called Fondo"), the recordings only one side has, and
  the playlists affected. One click on **Merge** does it. At a terminal: `audiobox merge KEEP DROP`
  prints the plan and changes nothing; add `--yes` to do it. **Name the album you want to keep first.**
- **What a merge does.** Files in DROP that KEEP lacks move into KEEP and keep their records, so playlists
  still work. Files KEEP already has go to the holding folder, and playlist entries for them are pointed
  at the KEEP track. A file that would overwrite one in KEEP stays where it is. A `release` pair is
  refused.
- **A track held twice.** A repeated track (`01 Fafa.mp3` and `01 Fafa(1).mp3`) opens the same way, or is
  a quick row if the two files are byte-identical. `audiobox keep KEEP_FILE DROP_FILE` (with `--yes`)
  sets the other file aside the same way; the two files must be in one album folder.

The Markdown pages only read; merging and keeping are done in the player or at a terminal. The routes
are `POST /api/merge/plan`, `/api/merge`, `/api/merge/track/plan` and `/api/merge/track`, which refuse a
request from another site like every other write. `audiobox help duplicates`, `help merge` and
`help keep` are the references.

## Reference pages

[audiobox(1)](audiobox.1.md) covers the program as a whole. Each verb has its own page, the same text
`audiobox help VERB` prints and `man audiobox-VERB` shows once installed.

- [audiobox init](audiobox-init.7.md): set up an audiobox and choose its audio folder
- [audiobox config](audiobox-config.7.md): show or change the settings
- [audiobox scan](audiobox-scan.7.md): ingest the audio files found under ~/Audio
- [audiobox sweep](audiobox-sweep.7.md): remove records whose files are gone
- [audiobox duplicates](audiobox-duplicates.7.md): find albums that may be one album twice
- [audiobox merge](audiobox-merge.7.md): merge one duplicate album into another
- [audiobox keep](audiobox-keep.7.md): keep one file of a repeated track
- [audiobox list](audiobox-list.7.md): list albums, artists, titles, genres or folders
- [audiobox search](audiobox-search.7.md): search the collection
- [audiobox show](audiobox-show.7.md): show one record
- [audiobox delete](audiobox-delete.7.md): remove one record
- [audiobox playlist](audiobox-playlist.7.md): saved playlists, OPML export and import
- [audiobox podcast](audiobox-podcast.7.md): subscriptions, episodes and downloads
- [audiobox server](audiobox-server.7.md): start the web server, share it and control it
- [audiobox version](audiobox-version.7.md): print the version
- [audiobox license](audiobox-license.7.md): print the license
