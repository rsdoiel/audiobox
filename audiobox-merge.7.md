
audiobox merge — show how one album would be merged into another

SYNOPSIS

  audiobox [-fmt FORMAT] merge KEEP DROP

DESCRIPTION

  KEEP and DROP name two albums, each by the folder path "audiobox duplicates"
  prints (or by album name when only one album has it). The plan says what
  merging DROP into KEEP would do:

    moves      files in DROP that KEEP does not have; each would move into KEEP
               and keep its record, so a playlist that names it still does.
    skips      files in DROP that KEEP already has (the same bytes, or the same
               recording); nothing moves, and playlist entries for them would
               point at the KEEP track.
    blocked    files that would overwrite a file of the same name in KEEP; they
               stay where they are.
    playlists  the playlists that have entries to point at the KEEP track.

  This command only prints the plan. Nothing is moved, changed or removed.

  A pair is refused (exit 1, with the reasons) when KEEP and DROP are the same
  album, are not a likely duplicate pair, or are two releases of one album (a UK
  and an American release, a Deluxe edition): "audiobox duplicates" shows each
  pair's class, and only a pair of class duplicate can be merged. An album that
  is not in the collection is exit 66; a wrong command line is exit 2.

EXAMPLES

  audiobox merge Music/Albums/Fondo Music/Albums/Fond
  audiobox -fmt json merge Fondo Fond

