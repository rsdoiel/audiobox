
audiobox podcast — subscriptions, episodes and downloads

SYNOPSIS

  audiobox podcast list [SHOW]
  audiobox podcast add LABEL FEED_URL
  audiobox podcast sync
  audiobox podcast get ID
  audiobox podcast mark ID listened|unlistened|keep|unkeep
  audiobox podcast delete ID
  audiobox podcast migrate ID DESTINATION
  audiobox podcast sweep

DESCRIPTION

  The same podcast feature the web player has.

  list      prints the subscribed shows with their episode counts and the last
            sync error, or, given a SHOW label, that show's episodes: ID,
            status, listened and keep flags, title.
  add       subscribes to a feed under LABEL (it is added to Podcasts/
            subscriptions.md).
  sync      checks every feed for new episodes, downloads the newest 3 of each
            feed's fresh episodes (podcastAutoDownload in audio.yaml sets
            another number; a negative one turns it off), and prints the
            counts. A feed that cannot be fetched or read, or an episode that
            cannot be downloaded, is reported on standard error; sync still
            does the rest and then exits 69. To fetch more of a show's back
            catalog use "get" for one episode, or the Podcasts tab in the web
            player, which has a slider and a Download now button.
  get       downloads one episode's audio. Waits up to 30 minutes.
  mark      sets an episode listened or unlistened, or exempts it from the
            sweep (keep) or puts it back under it (unkeep).
  delete    removes an episode and its downloaded file.
  migrate   moves a downloaded episode into the music library, under
            DESTINATION (a folder inside ~/Audio, such as Music/Podcasts),
            and makes it a library track.
  sweep     removes listened episodes older than the retention period (14 days
            unless audio.yaml says otherwise), except
            those marked keep, and prints how many.

  A feed request waits up to 60 seconds.

OPTIONS

  -fmt text|json|yaml|xml   output format (default: text)

EXIT STATUS

  1  no show or episode has the name or ID given, or the episode was never
     downloaded (migrate)
  2  an unknown subcommand or mark, a missing or surplus argument, a blank
     LABEL or FEED_URL, or a DESTINATION outside ~/Audio
  69 a feed or an episode could not be fetched, or answered with an error
     status or something that is not audio

EXAMPLES

  audiobox podcast add "Radiolab" https://feeds.wnyc.org/radiolab
  audiobox podcast sync
  audiobox podcast list Radiolab
  audiobox podcast get 7c9e6679-7425-40de-944b-e07fc1f90ae7
  audiobox podcast mark 7c9e6679-7425-40de-944b-e07fc1f90ae7 keep

