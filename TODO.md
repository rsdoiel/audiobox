
# Action Items

## Bugs

- [ ] In the list that displays Artists when I click on "T" I get list positioned at entries starting with "A". "U" shows listing starting with "V". The "S" and "R" jump points work fine.

## Next

- [ ] Drop terminal based player, only support playback from web browser
  - [ ] cleanup any code, simplify code base if possible

- [x] Podcast support: listen to MP3s in the Audio/Podcasts directory
  - [x] flag a podcast episode as listened-to
  - [x] automatic sweep that deletes stale listened-to episodes
  - [x] flag an individual episode to be archived, exempting it from the sweep

## Questions

- [ ] Do we still need ffmpeg for if we don't need it for playback in the terminal?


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

- [ ] issue #3 De-duplicating our collecions
      I have some folders that duplicate albums, example a folder named with "and" in the title versus "&" in the title.
      Some are just off, I have an audiobox collection showing up with "Fond" and Fondo, two names for one single ablum.
      I do have versions some albums that have U.S. and European releases (801 Live us a U.K and U.S. release versions).
      I need a means of safely organizing my collections and identifying the likely duplicates so I can consolidate them
      where appropriate.
- [ ] issue #1 TUI player needs scrolling listing and queues
      The screen is split into three parts, the top part is the active listing (Album, Artists, Title). This needs to scroll otherwise most of the albums are unreachable. The queue also should scroll when there are more than visible items.

      The scrolling should support the page down, page up as well as arrow keys. Home should take you to the top of the list, end should take you to the end of the list.
- [ ] issue #2 Search improvements
      When you use search you should be able to switch between albums, artist and titles.  Right now the list returned is just titles.

      We can re-use the elements visible, so if I search and "ablum" is active then the album is the search listing target, if "artists" then I am asking to return a list of artists, otherwise if title is active then titles are returned.

      I should be able to add a whole search list result set to the queue.
