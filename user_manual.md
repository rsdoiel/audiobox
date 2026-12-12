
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
