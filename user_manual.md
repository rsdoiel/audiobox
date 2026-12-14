
# User Manual

- [README](./)
- [Man page](audiobox.1.md)
- [Installation](INSTALL.md)
- [To do list](TODO.md)


## Using audiobox from a Markdown browser

The server that opens the player also answers Markdown browsers such as BonBon and cmarkbrowser.
Start `audiobox` (or `audiobox server share IP_ADDRESS` to reach it from another machine) and point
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

- **Subscribe.** Add a show with the form at the bottom of the Podcasts tab, or `audiobox podcast add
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
- **Tidy up.** Sweep Podcasts (or `podcast sweep`) deletes listened episodes older than the retention
  period, except those marked keep. Unsubscribe (inside an open show, or `audiobox podcast remove
  LABEL`) stops syncing a show and removes its line from `subscriptions.md`; episodes already
  stored are kept until swept or deleted.
