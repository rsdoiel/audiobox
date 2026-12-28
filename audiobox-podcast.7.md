---
title: "audiobox-podcast"
section: 7
header: user manual
footer: "version 0.0.10 d02d847"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-podcast — subscriptions, episodes and downloads

# SYNOPSIS

    audiobox podcast list [SHOW]
    audiobox podcast add LABEL FEED_URL
    audiobox podcast remove LABEL [--yes]
    audiobox podcast unsubscribe LABEL [--yes]
    audiobox podcast sync
    audiobox podcast get ID
    audiobox podcast get-since SHOW DATE
    audiobox podcast get-range SHOW FROM TO
    audiobox podcast mark ID listened|unlistened|keep|unkeep
    audiobox podcast delete ID
    audiobox podcast migrate ID DESTINATION
    audiobox podcast sweep

# DESCRIPTION

The same podcast feature the web player has.

list
: prints the subscribed shows with their episode counts and the last
  sync error. The name that starts each line is the show's ID, the SHOW
  or LABEL the other subcommands take; it is printed in quotes when a
  shell needs them, and must match exactly, capitals included. The URL
  is the feed, not an ID. Or, given a SHOW label, that show's episodes, newest
  first: ID, status, listened and keep flags, date published, size,
  duration, title. The date is UTC; when the date where you are
  differs, it follows in parentheses. The size is what the feed
  declares, and a duration marked ~ is a guess from the size.

add
: subscribes to a feed under LABEL (it is added to subscriptions.md in
  the podcast folder: Podcasts, or podcastFolder in audio.yaml).

remove, unsubscribe
: unsubscribes and deletes the show's episodes and files, except those
  marked keep, and the folder left empty. Without --yes it only says how
  many would be deleted and changes nothing; a show with no episodes is
  removed at once. It also removes a show that has episodes but no
  subscription. In subscriptions.md only the LABEL's line is taken out.

sync
: checks every feed for new episodes, downloads the newest 3 of each
  feed's fresh episodes (podcastAutoDownload in audio.yaml sets
  another number; a negative one turns it off), and prints the
  counts. A feed that cannot be fetched or read, or an episode that
  cannot be downloaded, is reported on standard error; sync still
  does the rest and then exits 69. A feed whose items have no audio
  at all (a news or topics feed, not a podcast) is reported once as
  "no audio in this feed" and also exits 69; an item with no audio
  in a feed that has some is skipped. To fetch more of a show's back
  catalog use get-since or get-range, or the Podcasts tab in the
  web player, which has a slider and a Download now button.

get
: downloads one episode's audio. Waits up to 30 minutes.

get-since
: downloads every episode of SHOW published on or after DATE.

get-range
: downloads every episode of SHOW published from FROM to TO, both
  days included. Dates are YYYY-MM-DD and read as UTC, the
  dates a feed uses; list shows the local date too where it
  differs. An episode already on disk is not fetched again; one that cannot be fetched
  is reported and the rest go on, then the exit status is 69. A
  range with more than 500 episodes is refused: narrow it.

mark
: sets an episode listened or unlistened, or exempts it from the
  sweep (keep) or puts it back under it (unkeep).

delete
: removes an episode and its downloaded file. A later sync does not
  list it again.

migrate
: moves a downloaded episode into the music library, under
  DESTINATION (a folder inside ~/Audio, such as Music/Podcasts),
  and makes it a library track.

sweep
: removes listened episodes, except those marked keep, and prints how
  many. With podcastRetentionDays in audio.yaml it waits that many days
  after an episode was listened to; a negative number turns sweep off. A later sync does not list
  them again. It also removes empty folders under Podcasts/.

A feed request waits up to 60 seconds.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXIT STATUS

    1  no show or episode has the name or ID given, or the episode was never
       downloaded (migrate)
    2  an unknown subcommand or mark, a missing or surplus argument, a blank
       LABEL or FEED_URL, a DESTINATION outside ~/Audio, or a date that is not
       YYYY-MM-DD or a range that ends before it starts
    69 a feed or an episode could not be fetched, or answered with an error
       status or something that is not audio

# EXAMPLES

    audiobox podcast add "Radiolab" https://feeds.wnyc.org/radiolab
    audiobox podcast sync
    audiobox podcast list Radiolab
    audiobox podcast get 7c9e6679-7425-40de-944b-e07fc1f90ae7
    audiobox podcast get-since Radiolab 2026-11-01
    audiobox podcast get-range Radiolab 2026-09-01 2026-09-30
    audiobox podcast mark 7c9e6679-7425-40de-944b-e07fc1f90ae7 keep

