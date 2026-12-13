
./bin/audiobox(1) — audio collection metadata manager

SYNOPSIS

  ./bin/audiobox [OPTIONS] [ACTION [PARAMETERS]]

  Running ./bin/audiobox with no arguments starts the web service and opens the
  collection in the default browser.

OPTIONS

  -h, -help
    display this help message

  -l, -license
    display license information

  -v, -version
    display version information

  -fmt FORMAT
    output format for list/search/show: text, json, yaml, xml  (default: text)

ACTIONS

  (default)
    Start the web service and open the collection in the default browser.
    Equivalent to running "./bin/audiobox server".

  init
    Initialise (or upgrade) the standard ~/Audio audiobox installation.

  scan
    Walk ~/Audio and ingest every audio file found.

  list [albums|artists|titles|genres|folders]
    List distinct albums, artists, titles or genres, or the folders with their
    track counts (default: albums).

  search QUERY
    Search records by title, album, or artist.

  show ID
    Display full metadata for the record with the given UUID.

  delete ID
    Remove the record with the given UUID from the collection.

  playlist list|show|save|delete|export|import
    Work with saved playlists, including OPML export and import; see
    "./bin/audiobox help playlist".

  podcast list|add|sync|get|mark|delete|migrate|sweep
    Subscribe to podcasts, sync feeds and manage episodes; see
    "./bin/audiobox help podcast".

  server
    Start a localhost web server and open the default browser. The same server
    answers a Markdown browser (BonBon, cmarkbrowser) with Markdown pages and
    playlists; see "./bin/audiobox help server" and GET /api/help.

  sweep
    Remove database records whose audio files are no longer present on disk.

  help [ACTION]
    Display detailed help for an action.

EXAMPLES

  ./bin/audiobox
  ./bin/audiobox init
  ./bin/audiobox scan
  ./bin/audiobox sweep
  ./bin/audiobox list artists
  ./bin/audiobox search "Bach"
  ./bin/audiobox show 550e8400-e29b-41d4-a716-446655440000
  ./bin/audiobox delete 550e8400-e29b-41d4-a716-446655440000

EXIT STATUS

  ./bin/audiobox follows the workspace exit-code convention: 0 and 1 answer the
  question that was asked, 2 says the command line was wrong, and the numbers
  above that say what went wrong, so a script can tell them apart.

  0   ok             success; a listing that matches nothing is still success
  1   negative       the command ran and the answer is no: a search found
                     nothing, or no record, playlist, track, podcast show or
                     episode has the name or ID given; an episode that was
                     never downloaded cannot be migrated
  2   usage          the command line is wrong and nothing was attempted: an
                     unknown option, action, subcommand, help topic, list
                     category or -fmt value, a missing, surplus or blank
                     argument, a bad share address, a destination outside
                     ~/Audio
  65  data           the database is not a database, or is corrupt; a file
                     given to playlist import is not OPML
  66  no_input       the collection's audio.yaml, or a file named on the
                     command line, is missing; run "./bin/audiobox init"
  69  unavailable    the server could not listen for connections, or a
                     podcast feed or episode could not be fetched
  70  internal       a bug, or an error nothing classified
  74  io             a read or write failed part way
  75  temp_fail      the database is locked by another process; try again
  77  no_permission  the operating system refused access
  78  config         audio.yaml is present but cannot be parsed

  An error is written to standard error as one line starting with
  "audiobox:". With -fmt json, standard output is always valid JSON, and a
  failure is also written there as an object, for example
  {"error": "no record with id x", "class": "negative", "code": 1}. A warning is
  plain text on standard error only.

SEE ALSO

  ./bin/audiobox(1) man page, https://github.com/rsdoiel/audiobox

