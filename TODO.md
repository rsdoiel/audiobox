# Action Items

## Next

- [ ] (Author's idea, 2026-12-11; later, maybe its own session; needs a design record first) Find other audiobox services on the local network, so a listener can pick their own audiobox or one running on a remote server. Open: how (mDNS/DNS-SD such as `_audiobox._tcp`, or a probe of known addresses with `ServerRunningAt`), what each service says about itself (name, version, track count, from `/api/status`), and how the player switches between them without the cross-origin and `Host` rules of the cross-origin plan getting in the way.
- [ ] (Author's idea, 2026-12-14; needs a design record first) Rename an album, and edit album metadata generally (name, artist, genre, year, and the like). Found on the real library: `Fond` and `Fondo` were one album added twice, `Fondo` being the right name; `merge` kept the misspelled `Fond` and could not be reversed because `merge` cannot keep an album that has no rows. The fix was a hand rename of the folder and a SQL update of `content_url` (12 rows, same ids, so playlists were safe). An album's name comes from its folder, so a rename has to move the folder and update every row's `content_url` in one step, keep ids, and update `in_album` and the search index; a metadata edit has to survive a rescan. Related: `merge` could name which side's name wins, or warn when the two names differ and the finder cannot say which is right.
- [ ] (Author's question, 2026-12-14; explore first, needs a design record before any verb) Find a podcast's real RSS feed. A show's website often says "podcast" but links only to Apple, Spotify or YouTube, not the feed, and `podcast add LABEL FEED_URL` needs the feed address. Ways to look: read the page's `<link rel="alternate" type="application/rss+xml">` tags; for an Apple Podcasts link, take the numeric id and ask Apple's public lookup (`itunes.apple.com/lookup?id=`), which returns `feedUrl` with no key, and the same service searches by name; Podcast Index (free directory, needs an API key); a YouTube channel feed lists videos, not audio, so it does not count; a Spotify-only show has no feed. Idea: a `podcast find URL_OR_NAME` verb that prints the feeds it found and subscribes to nothing (verbs take no options; ask before adding it). Not in v0.0.7.
- [ ] (Later release, not the next one; author, 2026-12-26) Consider `audiobox service install`: write and enable the systemd user unit, in place of copying the documented one (audiobox/DS-0006).
- [ ] Genre tags: ID3v1 numeric forms such as `(17)` are shown raw; map them if they turn up in a real library
- [ ] Check the PWA install prompt in Chrome, Edge and Safari (left unchecked when the PWA was built).
- [ ] macOS: the Dock icon bounce at launch was left untouched when the Linux launcher was built; check whether it still happens.

## GitHub

- [x] issue #16 Dark mode
      The current CSS implements a nice back on white display.
      I would would like to also be able to switch to a dark mode
      display and have the switch remembered between session. This
      should work for both localhost audiobox as well as indepenently
      for a remote listener
- [x] issue #17 Remote listeners as PWA
      I would like to implement off-line ability for remote listeners.
      While connected I would like to be able to download to browser
      storage playlists, albums and podcasts for listening. That way
      I could run a remote listener on my phone and listen to the music
      or podcast even if I am not logged into my local network.

      Documentation must say that offline listening is experimental, that we
      expect Firefox, and that Chrome or other browsers may work.
- [x] issue #14 podcast list should include the id
      Right now podcast list shows name, episode count and URL.
      Is the URL the id or is there something shorter? Does
      the ID need to be quoted if it is the name?
- [x] issue #15 podcast unsubscribe PODCAST_ID
      It should be possible to unsubscribe from a podcast
      via the cli, not just WEB UI
