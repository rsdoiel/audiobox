import { assert, assertEquals } from "@std/assert";
import { DOMParser } from "deno-dom";

// Pure utility functions — no DOM required
import type { AudioInfo, PodcastEpisode, PodcastShowSummary, Subscription } from "./audiobox_api.ts";
import {
  buildBrowseQuery,
  buildFolderTree,
  folderIsOpen,
  readOpenFolders,
  saveOpenFolders,
  shownFolders,
  dirOfContentURL,
  musicOnly,
  shelfOf,
  findJumpTarget,
  formatArtists,
  formatDuration,
  isFieldScopedQuery,
  jumpAttrs,
  jumpLetter,
  jumpLetters,
  librarianSortKey,
  literalJumpLetter,
  parseDurationSecs,
  PLAYER_TEMPLATE,
  catchUpLabel,
  formatPodcastDate,
  formatPodcastSize,
  groupPodcastEpisodes,
  podcastActionMessage,
  renderPodcastEpisodeRow,
  renderShareStatus,
  isOwnerHost,
  isUnreachable,
  renderOfflineNote,
  applyOfflineView,
  renderOfflineList,
  renderSaveButton,
  renderSavedLists,
  shareCopyAddress,
  mergePodcastShows,
  podcastDurationText,
  podcastCatchUpMax,
  podcastEpisodeToTrack,
  renderJumpBar,
  renderPodcastBackBar,
  renderPodcastCatchUp,
  scopedSearchQuery,
  searchResultNames,
  setStatusKind,
  shuffleQueue,
  splitGenres,
  renderPodcastsTab,
  podcastRemovalQuestion,
  removeOwnerControls,
  renderPlaylistList,
  renderSavedEpisodes,
} from "./audiobox_player.ts";

// ---------------------------------------------------------------------------
// parseDurationSecs
// ---------------------------------------------------------------------------

Deno.test("parseDurationSecs - empty string returns 0", () => {
  assertEquals(parseDurationSecs(""), 0);
});

Deno.test("parseDurationSecs - invalid string returns 0", () => {
  assertEquals(parseDurationSecs("abc"), 0);
});

Deno.test("parseDurationSecs - PT45S returns 45", () => {
  assertEquals(parseDurationSecs("PT45S"), 45);
});

Deno.test("parseDurationSecs - PT3M45S returns 225", () => {
  assertEquals(parseDurationSecs("PT3M45S"), 225);
});

Deno.test("parseDurationSecs - PT1H2M3S returns 3723", () => {
  assertEquals(parseDurationSecs("PT1H2M3S"), 3723);
});

// ---------------------------------------------------------------------------
// formatArtists
// ---------------------------------------------------------------------------

Deno.test("formatArtists - empty array returns empty string", () => {
  assertEquals(formatArtists([]), "");
});

Deno.test("formatArtists - undefined/null-like coerced to empty string", () => {
  // deno-lint-ignore no-explicit-any
  assertEquals(formatArtists(null as any), "");
});

Deno.test("formatArtists - single artist", () => {
  assertEquals(
    formatArtists([{ type: "Person", name: "Glenn Gould" }]),
    "Glenn Gould",
  );
});

Deno.test("formatArtists - multiple artists joined with comma", () => {
  assertEquals(
    formatArtists([
      { type: "Person", name: "Glenn Gould" },
      { type: "Organization", name: "Columbia Records" },
    ]),
    "Glenn Gould, Columbia Records",
  );
});

// ---------------------------------------------------------------------------
// formatDuration
// ---------------------------------------------------------------------------

Deno.test("formatDuration - empty string returns empty string", () => {
  assertEquals(formatDuration(""), "");
});

Deno.test("formatDuration - invalid string returns empty string", () => {
  assertEquals(formatDuration("not-a-duration"), "");
});

Deno.test("formatDuration - PT45S (seconds only)", () => {
  assertEquals(formatDuration("PT45S"), "0:45");
});

Deno.test("formatDuration - PT3M45S (minutes and seconds)", () => {
  assertEquals(formatDuration("PT3M45S"), "3:45");
});

Deno.test("formatDuration - PT10M00S (zero seconds)", () => {
  assertEquals(formatDuration("PT10M00S"), "10:00");
});

Deno.test("formatDuration - PT1H2M3S (hours minutes seconds)", () => {
  assertEquals(formatDuration("PT1H2M3S"), "1:02:03");
});

Deno.test("formatDuration - PT1H0M0S (only hours)", () => {
  assertEquals(formatDuration("PT1H0M0S"), "1:00:00");
});

// ---------------------------------------------------------------------------
// buildBrowseQuery
// ---------------------------------------------------------------------------

Deno.test("buildBrowseQuery - albums tab", () => {
  assertEquals(
    buildBrowseQuery("albums", "Goldberg Variations"),
    'album:"Goldberg Variations"',
  );
});

Deno.test("buildBrowseQuery - artists tab", () => {
  assertEquals(
    buildBrowseQuery("artists", "Glenn Gould"),
    'artist:"Glenn Gould"',
  );
});

Deno.test("buildBrowseQuery - titles tab", () => {
  assertEquals(
    buildBrowseQuery("titles", "Air on a G String"),
    'title:"Air on a G String"',
  );
});

Deno.test("buildBrowseQuery - unknown tab returns item as-is", () => {
  assertEquals(buildBrowseQuery("other", "something"), "something");
});

Deno.test("buildBrowseQuery - escapes double quotes in item", () => {
  assertEquals(
    buildBrowseQuery("albums", 'Say "Hello"'),
    'album:"Say \\"Hello\\""',
  );
});

// ---------------------------------------------------------------------------
// buildFolderTree
// ---------------------------------------------------------------------------

Deno.test("buildFolderTree - flat single-level folders", () => {
  const tree = buildFolderTree([
    { path: "Travels", name: "Travels", trackCount: 20 },
    { path: "Peace-Love-Ukulele", name: "Peace-Love-Ukulele", trackCount: 12 },
  ]);
  assertEquals(tree.map((n) => n.path).sort(), [
    "Peace-Love-Ukulele",
    "Travels",
  ]);
  const travels = tree.find((n) => n.path === "Travels")!;
  assertEquals(travels.depth, 0);
  assertEquals(travels.ownCount, 20);
  assertEquals(travels.totalCount, 20);
  assertEquals(travels.hasChildren, false);
});

Deno.test("buildFolderTree - reproduces a folder nested 3+ levels deep (bug: could not be drilled into)", () => {
  // Music/Albums/SomeArtist/SomeAlbum/SomeSubfolder holds tracks directly;
  // every ancestor must get its own navigable node, not just the first two levels.
  const tree = buildFolderTree([
    {
      path: "Music/Albums/SomeArtist/SomeAlbum/SomeSubfolder",
      name: "SomeSubfolder",
      trackCount: 5,
    },
  ]);
  const paths = tree.map((n) => n.path).sort();
  assertEquals(paths, [
    "Music",
    "Music/Albums",
    "Music/Albums/SomeArtist",
    "Music/Albums/SomeArtist/SomeAlbum",
    "Music/Albums/SomeArtist/SomeAlbum/SomeSubfolder",
  ]);

  const leaf = tree.find((n) =>
    n.path === "Music/Albums/SomeArtist/SomeAlbum/SomeSubfolder"
  )!;
  assertEquals(leaf.depth, 4);
  assertEquals(leaf.ownCount, 5);
  assertEquals(leaf.totalCount, 5);
  assertEquals(leaf.hasChildren, false);

  const midAncestor = tree.find((n) => n.path === "Music/Albums/SomeArtist")!;
  assertEquals(midAncestor.depth, 2);
  assertEquals(
    midAncestor.ownCount,
    0,
    "an ancestor with no tracks of its own has ownCount 0",
  );
  assertEquals(
    midAncestor.totalCount,
    5,
    "ancestors aggregate descendant track counts",
  );
  assertEquals(midAncestor.hasChildren, true);

  const root = tree.find((n) => n.path === "Music")!;
  assertEquals(root.depth, 0);
  assertEquals(root.name, "Music");
});

Deno.test("buildFolderTree - a directory with tracks of its own AND subfolders sums both into totalCount", () => {
  const tree = buildFolderTree([
    { path: "Jazz/MilesDavis", name: "MilesDavis", trackCount: 3 },
    { path: "Jazz/MilesDavis/Live", name: "Live", trackCount: 7 },
  ]);
  const milesDavis = tree.find((n) => n.path === "Jazz/MilesDavis")!;
  assertEquals(milesDavis.ownCount, 3);
  assertEquals(milesDavis.totalCount, 10);
  assertEquals(milesDavis.hasChildren, true);
});

Deno.test("buildFolderTree - sibling directories sharing a name prefix stay distinct", () => {
  const tree = buildFolderTree([
    { path: "Travels", name: "Travels", trackCount: 20 },
    { path: "Travels with Jack", name: "Travels with Jack", trackCount: 16 },
  ]);
  const travels = tree.find((n) => n.path === "Travels")!;
  const travelsWithJack = tree.find((n) => n.path === "Travels with Jack")!;
  assertEquals(travels.totalCount, 20);
  assertEquals(travelsWithJack.totalCount, 16);
});

// ---------------------------------------------------------------------------
// isFieldScopedQuery / dirOfContentURL — support artist-filtered Albums-tab
// search (typing "Shimabukuro" while browsing Albums should filter the
// album list to his albums, without needing an explicit artist: prefix).
// ---------------------------------------------------------------------------

Deno.test("isFieldScopedQuery - plain artist name is not field-scoped", () => {
  assertEquals(isFieldScopedQuery("Shimabukuro"), false);
});

Deno.test("isFieldScopedQuery - explicit artist: prefix is field-scoped", () => {
  assertEquals(isFieldScopedQuery("artist:Shimabukuro"), true);
});

Deno.test("isFieldScopedQuery - explicit album: prefix is field-scoped", () => {
  assertEquals(isFieldScopedQuery("album:Travel"), true);
});

Deno.test("isFieldScopedQuery - leading whitespace is tolerated", () => {
  assertEquals(isFieldScopedQuery("  title:Goldberg"), true);
});

Deno.test("isFieldScopedQuery - unknown alias is treated as plain text (matches server parseQuery)", () => {
  assertEquals(isFieldScopedQuery("unknownfield:foo"), false);
});

Deno.test("dirOfContentURL - single-level album path", () => {
  assertEquals(dirOfContentURL("Travels/01-departure.wav"), "Travels");
});

Deno.test("dirOfContentURL - nested album path", () => {
  assertEquals(
    dirOfContentURL("Jazz/MilesDavis/Live/track.mp3"),
    "Jazz/MilesDavis/Live",
  );
});

Deno.test("dirOfContentURL - root-level file has no directory", () => {
  assertEquals(dirOfContentURL("track.mp3"), "");
});

Deno.test("dirOfContentURL - normalizes Windows-style separators", () => {
  assertEquals(
    dirOfContentURL("Some\\Windows\\Path\\track.mp3"),
    "Some/Windows/Path",
  );
});

// ---------------------------------------------------------------------------
// librarianSortKey / jumpLetter / renderJumpBar — A-Z jump bar support.
// Must mirror audiobox.go's librarianSortKey exactly so client-side letter
// bucketing lines up with the server-sorted list order.
// ---------------------------------------------------------------------------

Deno.test("librarianSortKey - strips a leading standalone article", () => {
  assertEquals(
    librarianSortKey("The Dave Matthews Band"),
    "dave matthews band",
  );
  assertEquals(
    librarianSortKey("the dave matthews band"),
    "dave matthews band",
  );
  assertEquals(librarianSortKey("A Perfect Circle"), "perfect circle");
  assertEquals(librarianSortKey("An Cafe"), "cafe");
});

Deno.test("librarianSortKey - leaves non-article words starting with the same letters alone", () => {
  assertEquals(librarianSortKey("Theatre of Tragedy"), "theatre of tragedy");
  assertEquals(librarianSortKey("Anaconda"), "anaconda");
  assertEquals(librarianSortKey("A-ha"), "a-ha");
});

Deno.test("librarianSortKey - an article with nothing after it is left as-is", () => {
  assertEquals(librarianSortKey("The"), "the");
  assertEquals(librarianSortKey("A"), "a");
});

Deno.test("jumpLetter - buckets by the librarian sort key's first letter", () => {
  assertEquals(jumpLetter("The Dave Matthews Band"), "D");
  assertEquals(jumpLetter("Eagles"), "E");
  assertEquals(jumpLetter("eagles"), "E");
});

Deno.test("jumpLetter - non-alphabetic sort keys bucket under #", () => {
  assertEquals(jumpLetter("3 Doors Down"), "#");
  assertEquals(jumpLetter(""), "#");
});

Deno.test("literalJumpLetter - uses the name's first letter as-written, articles included", () => {
  assertEquals(literalJumpLetter("The Dave Matthews Band"), "T");
  assertEquals(literalJumpLetter("Eagles"), "E");
  assertEquals(literalJumpLetter("3 Doors Down"), "#");
});

Deno.test("jumpLetters - returns both the sorted and literal letters when they differ", () => {
  assertEquals(jumpLetters("The Dave Matthews Band"), ["D", "T"]);
});

Deno.test("jumpLetters - returns a single letter when sorted and literal agree", () => {
  assertEquals(jumpLetters("Eagles"), ["E"]);
  assertEquals(jumpLetters("3 Doors Down"), ["#"]);
});

Deno.test("renderJumpBar - enables only letters present in the given set", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${renderJumpBar(new Set(["D", "E"]))}</body></html>`,
    "text/html",
  )!;
  const d = doc.querySelector('[data-jump-to="D"]');
  const e = doc.querySelector('[data-jump-to="E"]');
  const a = doc.querySelector('[data-jump-to="A"]');
  const hash = doc.querySelector('[data-jump-to="#"]');
  assertEquals(d?.hasAttribute("disabled"), false);
  assertEquals(e?.hasAttribute("disabled"), false);
  assertEquals(a?.hasAttribute("disabled"), true);
  assertEquals(hash?.hasAttribute("disabled"), true);
});

// ---------------------------------------------------------------------------
// shuffleQueue — TODO.md: shuffle must never move the currently-playing
// track or anything already played. But "currently playing" means playback
// has actually started (preserveCurrent) — a queue that's freshly built and
// primed to index 0 but never actually played must be fully shuffleable
// (including whatever sits at index 0), so building a queue and shuffling
// it doesn't always leave the same track stuck at the front.
// ---------------------------------------------------------------------------

Deno.test("shuffleQueue - preserveCurrent=true preserves the current track and everything already played", () => {
  const queue = ["a", "b", "c", "d", "e"];
  // currentIndex 1 ("b") — "a" and "b" must never move.
  const result = shuffleQueue(queue, 1, true);
  assertEquals(result[0], "a");
  assertEquals(result[1], "b");
  // The remaining tail must be exactly the same set of tracks, just reordered.
  assertEquals([...result.slice(2)].sort(), ["c", "d", "e"]);
  assertEquals(result.length, 5);
});

Deno.test("shuffleQueue - deterministic permutation with an injected rng", () => {
  const queue = ["x0", "x1", "x2", "x3"];
  // preserveCurrent=false: whole queue is the shuffle pool. rng() => 0 makes
  // every Fisher-Yates swap target index 0, producing a fixed, checkable result.
  const result = shuffleQueue(queue, -1, false, () => 0);
  assertEquals(result, ["x1", "x2", "x3", "x0"]);
});

Deno.test("shuffleQueue - preserveCurrent=false shuffles everything, including whatever sits at currentIndex", () => {
  // This is the "queue was built and primed to index 0 but playback never
  // started" case: the track at index 0 must be just as shuffleable as the
  // rest, not pinned in place the way an actively-playing track would be.
  // Same queue, same currentIndex, same rng — only preserveCurrent differs.
  const queue = ["a", "b", "c"];
  const shuffled = shuffleQueue(queue, 0, false, () => 0);
  const pinned = shuffleQueue(queue, 0, true, () => 0);
  assertEquals(shuffled, ["b", "c", "a"]); // "a" moved away from index 0
  assertEquals(pinned, ["a", "c", "b"]); // "a" stayed pinned at index 0
});

Deno.test("shuffleQueue - empty queue does not crash", () => {
  assertEquals(shuffleQueue([], -1, false), []);
  assertEquals(shuffleQueue([], -1, true), []);
});

Deno.test("shuffleQueue - preserveCurrent=true with current track at the end of the queue is a no-op", () => {
  const queue = ["a", "b", "c"];
  const result = shuffleQueue(queue, 2, true);
  assertEquals(result, ["a", "b", "c"]);
});

// ---------------------------------------------------------------------------
// PLAYER_TEMPLATE structure (via deno-dom)
// ---------------------------------------------------------------------------

Deno.test("PLAYER_TEMPLATE - has nine tab buttons", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const tabs = doc.querySelectorAll(".tab");
  assertEquals(tabs.length, 9);
});

Deno.test("PLAYER_TEMPLATE - tab labels are Albums, Artists, Genres, Titles, Theater, Books, Folders, Playlists, Podcasts", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const labels = Array.from(doc.querySelectorAll(".tab")).map((el) =>
    el.textContent?.trim()
  );
  assertEquals(labels, [
    "Albums",
    "Artists",
    "Genres",
    "Titles",
    "Theater",
    "Books",
    "Folders",
    "Playlists",
    "Podcasts",
  ]);
});

Deno.test("PLAYER_TEMPLATE - has search input and button", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const input = doc.querySelector(".search-bar input");
  const btn = doc.querySelector(".search-btn");
  assertEquals(input !== null, true);
  assertEquals(btn !== null, true);
});

Deno.test("PLAYER_TEMPLATE - search input documents field-prefix syntax", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const input = doc.querySelector(".search-bar input")!;
  const hint = (input.getAttribute("title") ?? "") +
    (input.getAttribute("placeholder") ?? "");
  // The hint must mention at least the album:/artist:/title: prefixes so a
  // user isn't left guessing (TODO.md: "do I need a query prefix like
  // artist:Shimabukuro?").
  assertEquals(/album:/i.test(hint), true);
  assertEquals(/artist:/i.test(hint), true);
  assertEquals(/title:/i.test(hint), true);
});

Deno.test("PLAYER_TEMPLATE - now-playing panel is always visible", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const np = doc.querySelector(".now-playing");
  assertEquals(np !== null, true);
  assertEquals(np?.classList.contains("hidden"), false);
});

Deno.test("PLAYER_TEMPLATE - has prev, play, next control buttons", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  assertEquals(doc.querySelector(".prev-btn") !== null, true);
  assertEquals(doc.querySelector(".play-pause-btn") !== null, true);
  assertEquals(doc.querySelector(".next-btn") !== null, true);
});

Deno.test("PLAYER_TEMPLATE - has seek bar and volume bar", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  assertEquals(doc.querySelector(".seek-bar") !== null, true);
  assertEquals(doc.querySelector(".volume-bar") !== null, true);
});

Deno.test("PLAYER_TEMPLATE - has queue panel with hide/show toggle button", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const toggle = doc.querySelector(".toggle-queue-btn");
  assertEquals(toggle !== null, true);
  assertEquals(toggle?.textContent?.trim(), "Hide");
});

Deno.test("PLAYER_TEMPLATE - has audio element", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  assertEquals(doc.querySelector(".audio-el") !== null, true);
});

Deno.test("PLAYER_TEMPLATE - has shuffle button disabled by default", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const btn = doc.querySelector<HTMLButtonElement>(".shuffle-btn");
  assertEquals(btn !== null, true);
  assertEquals(btn?.hasAttribute("disabled"), true);
});

Deno.test("PLAYER_TEMPLATE - has an OPML playlist import control (hidden file input behind a button)", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const btn = doc.querySelector(".import-opml-btn");
  const input = doc.querySelector<HTMLInputElement>(".opml-file-input");
  assertEquals(btn !== null, true);
  assertEquals(input !== null, true);
  assertEquals(input?.getAttribute("type"), "file");
  assertEquals(input?.hasAttribute("hidden"), true);
});

Deno.test("PLAYER_TEMPLATE - has a Build Playlist control", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  const btn = doc.querySelector(".build-playlist-btn");
  const status = doc.querySelector(".build-playlist-status");
  assertEquals(btn !== null, true);
  assertEquals(status !== null, true);
});

Deno.test("PLAYER_TEMPLATE - has Sync Podcasts and Sweep Podcasts controls", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${PLAYER_TEMPLATE}</body></html>`,
    "text/html",
  )!;
  assertEquals(doc.querySelector(".podcast-sync-btn") !== null, true);
  assertEquals(doc.querySelector(".podcast-sync-status") !== null, true);
  assertEquals(doc.querySelector(".podcast-sweep-btn") !== null, true);
  assertEquals(doc.querySelector(".podcast-sweep-status") !== null, true);
});

// ---------------------------------------------------------------------------
// podcastEpisodeToTrack
// ---------------------------------------------------------------------------

function sampleEpisode(
  overrides: Partial<PodcastEpisode> = {},
): PodcastEpisode {
  return {
    ID: "ep-1",
    FeedURL: "https://feeds.example.com/show",
    ShowLabel: "Marketplace",
    GUID: "guid-1",
    Title: "Episode One",
    Published: "2026-09-01T12:00:00Z",
    EnclosureURL: "https://example.com/ep1.mp3",
    Length: 0,
    ContentURL: "Podcasts/Marketplace/episode-one.mp3",
    Duration: "PT30M",
    Status: "downloaded",
    ListenedAt: "",
    Keep: false,
    Created: "2026-09-01T12:00:00Z",
    Updated: "2026-09-01T12:00:00Z",
    ...overrides,
  };
}

Deno.test("podcastEpisodeToTrack - maps episode fields onto the AudioInfo shape", () => {
  const track = podcastEpisodeToTrack(sampleEpisode());
  assertEquals(track.ID, "ep-1");
  assertEquals(track.Name, "Episode One");
  assertEquals(track.InAlbum, "Marketplace");
  assertEquals(track.ContentURL, "Podcasts/Marketplace/episode-one.mp3");
  assertEquals(track.Duration, "PT30M");
  assertEquals(track.DatePublished, "2026-09-01T12:00:00Z");
  assertEquals(track.SourceType, "podcast");
});

Deno.test("podcastEpisodeToTrack - result plays through parseDurationSecs/formatDuration like a music track", () => {
  const track = podcastEpisodeToTrack(sampleEpisode({ Duration: "PT1H2M3S" }));
  assertEquals(parseDurationSecs(track.Duration), 3723);
  assertEquals(formatDuration(track.Duration), "1:02:03");
});

Deno.test("findJumpTarget - prefers a row filed under the letter over a literal-article match", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>
      <div id="a" ${jumpAttrs("The Alarm")}></div>
      <div id="t" ${jumpAttrs("Talking Heads")}></div>
    </body></html>`,
    "text/html",
  )!;
  const panel = doc.body as unknown as HTMLElement;
  assertEquals(findJumpTarget(panel, "T")?.id, "t");
});

Deno.test("findJumpTarget - falls back to a literal-letter row when nothing is filed under the letter", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body><div id="a" ${jumpAttrs("The Alarm")}></div></body></html>`,
    "text/html",
  )!;
  assertEquals(
    findJumpTarget(doc.body as unknown as HTMLElement, "T")?.id,
    "a",
  );
});

Deno.test("findJumpTarget - returns null when no row matches", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body><div id="a" ${jumpAttrs("Eagles")}></div></body></html>`,
    "text/html",
  )!;
  assertEquals(findJumpTarget(doc.body as unknown as HTMLElement, "Z"), null);
});

// ---------------------------------------------------------------------------
// scopedSearchQuery / searchResultNames — tab-scoped search
// ---------------------------------------------------------------------------

function searchTrack(name: string, artists: string[]): AudioInfo {
  return {
    ID: name + artists.join(),
    Name: name,
    ByArtist: artists.map((a) => ({ type: "Person", name: a })),
  } as unknown as AudioInfo;
}

Deno.test("scopedSearchQuery - wraps plain text in the tab's field", () => {
  assertEquals(scopedSearchQuery("artist", "Gould"), 'artist:"Gould"');
  assertEquals(scopedSearchQuery("title", "Aria"), 'title:"Aria"');
});

Deno.test("scopedSearchQuery - escapes quotes and backslashes", () => {
  assertEquals(scopedSearchQuery("title", 'say "hi"'), 'title:"say \\"hi\\""');
});

Deno.test("scopedSearchQuery - passes an explicit field query through", () => {
  assertEquals(scopedSearchQuery("artist", "title:Aria"), "title:Aria");
  assertEquals(scopedSearchQuery("artist", "/Gould/"), "/Gould/");
});

Deno.test("searchResultNames - artists: distinct matching names, librarian order", () => {
  const tracks = [
    searchTrack("Aria", ["Glenn Gould"]),
    searchTrack("Var 1", ["Glenn Gould", "Yo-Yo Ma"]),
    searchTrack("Prelude", ["The Gould Orchestra"]),
  ];
  assertEquals(searchResultNames("artists", tracks, "gould"), [
    "Glenn Gould",
    "The Gould Orchestra",
  ]);
});

Deno.test("searchResultNames - artists: field-scoped query keeps every artist on a hit", () => {
  const tracks = [searchTrack("Var 1", ["Glenn Gould", "Yo-Yo Ma"])];
  assertEquals(searchResultNames("artists", tracks, 'artist:"Gould"'), [
    "Glenn Gould",
    "Yo-Yo Ma",
  ]);
});

Deno.test("searchResultNames - titles: distinct names, librarian order", () => {
  const tracks = [
    searchTrack("The Zebra", ["x"]),
    searchTrack("Aria", ["x"]),
    searchTrack("Aria", ["y"]),
    searchTrack("A Moon", ["x"]),
  ];
  assertEquals(searchResultNames("titles", tracks, "a"), [
    "Aria",
    "A Moon",
    "The Zebra",
  ]);
});

// ---------------------------------------------------------------------------
// Genres tab
// ---------------------------------------------------------------------------

Deno.test("buildBrowseQuery - genres tab", () => {
  assertEquals(buildBrowseQuery("genres", "Baroque"), 'genre:"Baroque"');
});

Deno.test("splitGenres - splits on semicolon and NUL, not slash", () => {
  assertEquals(splitGenres("Rock; Pop;"), ["Rock", "Pop"]);
  assertEquals(splitGenres("Rock\x00Pop"), ["Rock", "Pop"]);
  assertEquals(splitGenres("R&B/Soul"), ["R&B/Soul"]);
  assertEquals(splitGenres(""), []);
});

Deno.test("searchResultNames - genres: distinct matching genres, case merged", () => {
  const mk = (g: string) =>
    ({ ID: g, Name: "t", Genre: g }) as unknown as AudioInfo;
  const tracks = [
    mk("Rock"),
    mk("rock"),
    mk("Rock;Pop"),
    mk("Alternative Rock"),
  ];
  assertEquals(searchResultNames("genres", tracks, "rock"), [
    "Alternative Rock",
    "Rock",
  ]);
});

Deno.test("searchResultNames - genres: field-scoped query keeps every genre on a hit", () => {
  const tracks = [{
    ID: "1",
    Name: "t",
    Genre: "Rock;Pop",
  }] as unknown as AudioInfo[];
  assertEquals(searchResultNames("genres", tracks, 'genre:"Rock"'), [
    "Pop",
    "Rock",
  ]);
});

// ---------------------------------------------------------------------------
// podcast catch-up panel
// ---------------------------------------------------------------------------

Deno.test("podcastCatchUpMax - is the episode count, capped at 100", () => {
  assertEquals(podcastCatchUpMax(0), 0);
  assertEquals(podcastCatchUpMax(2), 2);
  assertEquals(podcastCatchUpMax(100), 100);
  assertEquals(podcastCatchUpMax(966), 100);
});

// Five episodes, newest first: Aug 5 .. Aug 1, all at 12:00 UTC.
const FIVE_DATES = [5, 4, 3, 2, 1].map((d) => `2026-08-0${d}T12:00:00Z`);

Deno.test("renderPodcastCatchUp - slider runs 1..max, starts at 3, carries the dates", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${renderPodcastCatchUp(FIVE_DATES, "UTC")}</body></html>`,
    "text/html",
  )!;
  const slider = doc.querySelector("input.podcast-catchup-slider")!;
  assertEquals(slider.getAttribute("type"), "range");
  assertEquals(slider.getAttribute("min"), "1");
  assertEquals(slider.getAttribute("max"), "5");
  assertEquals(slider.getAttribute("value"), "3");
  assertEquals(slider.getAttribute("data-dates"), FIVE_DATES.join(","));
  assertEquals(
    doc.querySelector(".podcast-catchup-label")?.textContent,
    "Newest 3 · back to 2026-08-03",
  );
  assertEquals(doc.querySelector("button.podcast-catchup-btn") !== null, true);
  assertEquals(doc.querySelector(".podcast-catchup-status") !== null, true);
});

Deno.test("renderPodcastCatchUp - caps the slider at 100 and keeps only those dates", () => {
  const many = Array.from({ length: 300 }, (_, i) => `2026-01-01T00:00:${String(i % 60).padStart(2, "0")}Z`);
  const doc = new DOMParser().parseFromString(
    `<html><body>${renderPodcastCatchUp(many, "UTC")}</body></html>`,
    "text/html",
  )!;
  const slider = doc.querySelector("input.podcast-catchup-slider")!;
  assertEquals(slider.getAttribute("max"), "100");
  assertEquals(slider.getAttribute("data-dates")!.split(",").length, 100);
});

Deno.test("renderPodcastCatchUp - two episodes start at 2; none renders nothing", () => {
  const doc = new DOMParser().parseFromString(
    `<html><body>${renderPodcastCatchUp(FIVE_DATES.slice(0, 2), "UTC")}</body></html>`,
    "text/html",
  )!;
  assertEquals(doc.querySelector("input")!.getAttribute("value"), "2");
  assertEquals(renderPodcastCatchUp([], "UTC"), "");
});

Deno.test("catchUpLabel - names the count and the date of the oldest episode it reaches", () => {
  assertEquals(catchUpLabel(FIVE_DATES, 1, "UTC"), "Newest 1 · back to 2026-08-05");
  assertEquals(catchUpLabel(FIVE_DATES, 5, "UTC"), "Newest 5 · back to 2026-08-01");
});

Deno.test("formatPodcastDate - UTC date alone when the local date is the same", () => {
  assertEquals(formatPodcastDate("2026-12-12T11:00:00Z", "UTC"), "2026-12-12");
  assertEquals(formatPodcastDate("2026-12-12T20:00:00Z", "America/Los_Angeles"), "2026-12-12");
});

Deno.test("formatPodcastDate - adds the local date in parentheses when it differs", () => {
  // 03:00 UTC on the 12th is still the 11th on the US west coast ...
  assertEquals(
    formatPodcastDate("2026-12-12T03:00:00Z", "America/Los_Angeles"),
    "2026-12-12 (2026-12-11 local)",
  );
  // ... and already the 13th in the western Pacific.
  assertEquals(
    formatPodcastDate("2026-12-12T20:00:00Z", "Pacific/Auckland"),
    "2026-12-12 (2026-12-13 local)",
  );
});

Deno.test("formatPodcastDate - empty or unparseable gives an empty string", () => {
  assertEquals(formatPodcastDate("", "UTC"), "");
  assertEquals(formatPodcastDate("not a date", "UTC"), "");
});

Deno.test("formatPodcastSize - bytes, kB, MB, GB, and ? when the feed gave none", () => {
  assertEquals(formatPodcastSize(0), "?");
  assertEquals(formatPodcastSize(10), "10 B");
  assertEquals(formatPodcastSize(12_345), "12.3 kB");
  assertEquals(formatPodcastSize(12_277_418), "12.3 MB");
  assertEquals(formatPodcastSize(2_500_000_000), "2.5 GB");
});

Deno.test("podcastDurationText - the feed's duration, else a ~ guess from the size, else empty", () => {
  assertEquals(podcastDurationText(sampleEpisode({ Duration: "PT23M17S" })), "23:17");
  // 12,000,000 bytes at 64 kbit/s is 25 minutes.
  assertEquals(podcastDurationText(sampleEpisode({ Duration: "", Length: 12_000_000 })), "~25:00");
  assertEquals(podcastDurationText(sampleEpisode({ Duration: "", Length: 0 })), "");
});

Deno.test("mergePodcastShows - one row per subscription, in file order, joined to its sync summary by feed URL", () => {
  const rows = mergePodcastShows(
    [
      { Label: "Marketplace", FeedURL: "https://a/feed" },
      { Label: "Brand New", FeedURL: "https://b/feed" },
    ],
    [
      { label: "Marketplace", feedURL: "https://a/feed", episodeCount: 50, lastSyncedAt: "2026-12-14T14:29:07Z" },
    ],
  );
  assertEquals(rows.length, 2);
  assertEquals(rows[0].label, "Marketplace");
  assertEquals(rows[0].episodeCount, 50);
  assertEquals(rows[0].synced, true);
  assertEquals(rows[1].label, "Brand New");
  assertEquals(rows[1].episodeCount, 0);
  assertEquals(rows[1].synced, false);
});

Deno.test("mergePodcastShows - a show with no subscription (a manual ingest) is still listed", () => {
  const rows = mergePodcastShows(
    [{ Label: "A", FeedURL: "https://a/feed" }],
    [
      { label: "A", feedURL: "https://a/feed", episodeCount: 2 },
      { label: "Orphan", feedURL: "https://gone/feed", episodeCount: 7, lastError: "boom" },
    ],
  );
  assertEquals(rows.map((r) => r.label), ["A", "Orphan"]);
  assertEquals(rows[1].lastError, "boom");
});

Deno.test("mergePodcastShows - a renamed subscription keeps its episodes by feed URL", () => {
  const rows = mergePodcastShows(
    [{ Label: "New Name", FeedURL: "https://a/feed" }],
    [{ label: "Old Name", feedURL: "https://a/feed", episodeCount: 9 }],
  );
  assertEquals(rows.length, 1);
  assertEquals(rows[0].episodeCount, 9);
  // Episodes are stored under the label they were synced with, so that is the one to open.
  assertEquals(rows[0].label, "Old Name");
});

Deno.test("groupPodcastEpisodes - playable first: Downloaded, then New, then Listened; empty groups dropped", () => {
  const eps = [
    sampleEpisode({ ID: "a", Status: "new" }),
    sampleEpisode({ ID: "b", Status: "listened" }),
    sampleEpisode({ ID: "c", Status: "downloaded" }),
    sampleEpisode({ ID: "d", Status: "new" }),
  ];
  const groups = groupPodcastEpisodes(eps);
  assertEquals(groups.map((g) => g.title), ["Downloaded", "New", "Listened"]);
  assertEquals(groups[1].items.map((e) => e.ID), ["a", "d"]); // order within a group is kept
  assertEquals(groupPodcastEpisodes([sampleEpisode({ Status: "new" })]).map((g) => g.title), ["New"]);
  assertEquals(groupPodcastEpisodes([]), []);
});

Deno.test("podcastActionMessage - says what happened to which episode", () => {
  const ep = sampleEpisode({ Title: "Veto Corleone", Length: 7_940_582, Status: "downloaded" });
  assertEquals(
    podcastActionMessage("download", ep),
    "Downloaded “Veto Corleone” (7.9 MB) — it is now under Downloaded",
  );
  assertEquals(podcastActionMessage("listen", ep), "Marked “Veto Corleone” listened");
  assertEquals(podcastActionMessage("unlisten", ep), "Marked “Veto Corleone” unlistened");
  assertEquals(podcastActionMessage("keep", sampleEpisode({ Title: "T", Keep: true })), "Keeping “T”");
  assertEquals(podcastActionMessage("keep", sampleEpisode({ Title: "T", Keep: false })), "No longer keeping “T”");
  assertEquals(podcastActionMessage("delete", ep), "Deleted “Veto Corleone”");
  assertEquals(podcastActionMessage("queue", ep), "Added “Veto Corleone” to the queue");
  assertEquals(podcastActionMessage("migrate", ep), "Moved “Veto Corleone” into the library");
  assertEquals(podcastActionMessage("download", sampleEpisode({ Title: "T", Length: 0 })), "Downloaded “T” — it is now under Downloaded");
});

function rowDoc(ep: PodcastEpisode) {
  return new DOMParser().parseFromString(
    `<html><body>${renderPodcastEpisodeRow(ep)}</body></html>`,
    "text/html",
  )!;
}

Deno.test("renderPodcastEpisodeRow - a downloaded episode has a clearly labeled Queue button", () => {
  const doc = rowDoc(sampleEpisode({ ID: "ep-9", Status: "downloaded" }));
  const q = doc.querySelector("button.podcast-queue-btn")!;
  assertEquals(q !== null, true);
  assertEquals(q.textContent!.includes("Queue"), true);
  assertEquals(q.getAttribute("data-podcast-queue"), "ep-9");
  assertEquals(doc.querySelector("[data-podcast-download]"), null);
});

Deno.test("renderPodcastEpisodeRow - a listened episode can be queued again", () => {
  const doc = rowDoc(sampleEpisode({ Status: "listened" }));
  assertEquals(doc.querySelector("button.podcast-queue-btn") !== null, true);
  assertEquals(doc.querySelector("[data-podcast-unlisten]") !== null, true);
});

Deno.test("renderPodcastEpisodeRow - a new episode offers a labeled Download, and no Queue", () => {
  const doc = rowDoc(sampleEpisode({ ID: "ep-3", Status: "new" }));
  const d = doc.querySelector("button[data-podcast-download]")!;
  assertEquals(d.textContent!.includes("Download"), true);
  assertEquals(d.getAttribute("data-podcast-download"), "ep-3");
  assertEquals(doc.querySelector("button.podcast-queue-btn"), null);
});

Deno.test("renderPodcastEpisodeRow - shows the title, escaped, with date and size", () => {
  const doc = rowDoc(sampleEpisode({ Title: "A <b>bold</b> & \"quoted\" title", Length: 12_277_418 }));
  assertEquals(doc.querySelector(".list-item-title")!.textContent, 'A <b>bold</b> & "quoted" title');
  assertEquals(doc.querySelector("b"), null);
  const sub = doc.querySelector(".list-item-sub")!.textContent!;
  assertEquals(sub.includes("12.3 MB"), true);
  assertEquals(sub.includes("2026-09-01"), true);
});

Deno.test("mergePodcastShows - a null shows list (nothing synced) still lists every subscription", () => {
  const rows = mergePodcastShows(
    [{ Label: "Marketplace", FeedURL: "https://a/feed" }],
    null as unknown as PodcastShowSummary[],
  );
  assertEquals(rows.length, 1);
  assertEquals(rows[0].synced, false);
});

Deno.test("mergePodcastShows - null subscriptions and null shows give no rows", () => {
  assertEquals(
    mergePodcastShows(
      null as unknown as Subscription[],
      null as unknown as PodcastShowSummary[],
    ),
    [],
  );
});

Deno.test("mergePodcastShows - a row carries its subscription's label, so it can be removed, even after a rename; an orphan has none", () => {
  const rows = mergePodcastShows(
    [{ Label: "New Name", FeedURL: "https://a/feed" }],
    [
      { label: "Old Name", feedURL: "https://a/feed", episodeCount: 9 },
      { label: "Orphan", feedURL: "https://gone/feed", episodeCount: 1 },
    ],
  );
  assertEquals(rows[0].label, "Old Name");
  assertEquals(rows[0].subLabel, "New Name");
  assertEquals(rows[1].subLabel, "");
});

Deno.test("setStatusKind - changes ok/error and keeps the class the line is found by", () => {
  const doc = new DOMParser().parseFromString(
    '<span class="lib-status podcast-sync-status error"></span>',
    "text/html",
  )!;
  const el = doc.querySelector(".podcast-sync-status")!;
  setStatusKind(el, "ok");
  assertEquals(el.className, "lib-status podcast-sync-status ok");
  setStatusKind(el, "error");
  assertEquals(el.className, "lib-status podcast-sync-status error");
  setStatusKind(el, "");
  assertEquals(el.className, "lib-status podcast-sync-status");
});

Deno.test("player source never overwrites a status line's className (it drops the class the line is found by, which left Sync Podcasts greyed out)", async () => {
  const src = await Deno.readTextFile(
    new URL("./audiobox_player.ts", import.meta.url),
  );
  const offenders = src.split("\n").map((l, i) => [i + 1, l] as const)
    .filter(([, l]) => /\.className\s*=\s*"lib-status/.test(l))
    .map(([n, l]) => `${n}: ${l.trim()}`);
  assertEquals(offenders, []);
});

Deno.test("renderPodcastBackBar - a subscribed show gets an Unsubscribe button carrying its subscription label", () => {
  const html = renderPodcastBackBar("Old <Name>", 'New "Name"');
  assertEquals(html.includes("← Back"), true);
  assertEquals(html.includes("Old &lt;Name&gt;"), true);
  assertEquals(html.includes(">Unsubscribe</button>"), true);
  assertEquals(html.includes('data-podcast-drop="New &quot;Name&quot;"'), true);
});

Deno.test("renderPodcastBackBar - a show with no subscription gets a Delete show button", () => {
  const html = renderPodcastBackBar("Orphan", "");
  assertEquals(html.includes("Unsubscribe</button>"), false);
  assertEquals(html.includes(">Delete show</button>"), true);
  assertEquals(html.includes('data-podcast-drop="Orphan"'), true);
});

Deno.test("podcast rows no longer carry a Remove button (it lives inside the show)", async () => {
  const src = await Deno.readTextFile(new URL("./audiobox_player.ts", import.meta.url));
  assertEquals(src.includes("podcast-remove-btn"), false);
  assertEquals(src.includes("data-podcast-remove="), false);
});

// ---------------------------------------------------------------------------
// Curation view (audiobox/DS-0005): a Duplicates button in the Library panel
// opens a whole-page view; the tab strip is for listening only.
// ---------------------------------------------------------------------------

function templateDoc() {
  return new DOMParser().parseFromString(`<html><body>${PLAYER_TEMPLATE}</body></html>`, "text/html")!;
}

Deno.test("PLAYER_TEMPLATE - the Library panel has a Duplicates button and the tab strip has no Duplicates tab", () => {
  const doc = templateDoc();
  assertEquals(doc.querySelector(".library-panel .duplicates-btn")?.textContent?.trim(), "Duplicates");
  assertEquals(doc.querySelector('.tab[data-tab="duplicates"]'), null);
});

Deno.test("PLAYER_TEMPLATE - the curation view is hidden at first and has a fixed playback bar with title, play/pause, next, seek and time", () => {
  const doc = templateDoc();
  const view = doc.querySelector(".curation");
  assertEquals(view?.hasAttribute("hidden"), true);
  const bar = view!.querySelector(".curation-bar")!;
  assertEquals(bar.querySelector(".curation-title") !== null, true);
  assertEquals(bar.querySelector(".curation-play-btn") !== null, true);
  assertEquals(bar.querySelector(".curation-next-btn") !== null, true);
  // The author asked for a seek slider (a short or cut-off file is found by listening through it);
  // there is still no volume and no queue in the bar.
  assertEquals(bar.querySelectorAll('input[type="range"]').length, 1);
  assertEquals(bar.querySelector('input[type="range"].curation-seek') !== null, true);
  assertEquals(bar.querySelector(".curation-time") !== null, true);
  assertEquals(bar.querySelector(".volume-bar"), null);
  assertEquals(bar.querySelector("audio"), null); // one audio element, in the player
  assertEquals(doc.querySelectorAll("audio").length, 1);
  assertEquals(view!.querySelector(".curation-body") !== null, true);
  assertEquals(view!.querySelector(".curation-back-btn") !== null, true);
});

// ---------------------------------------------------------------------------
// Library panel groups (audiobox/PL-0003 phase 7): the buttons sit in columns
// under small headings, each status on the line below its own button.
// ---------------------------------------------------------------------------

Deno.test("PLAYER_TEMPLATE - the Library buttons are grouped Collection, Podcasts, Playlists, Sharing, Curate", () => {
  const doc = templateDoc();
  const groups = Array.from(doc.querySelectorAll(".library-body .library-group")).map((g) => ({
    title: g.querySelector(".library-group-title")?.textContent?.trim(),
    buttons: Array.from(g.querySelectorAll("button.lib-btn")).map((b) => b.textContent?.trim()),
  }));
  assertEquals(groups, [
    { title: "Collection", buttons: ["Scan", "Sweep"] },
    { title: "Podcasts", buttons: ["Sync Podcasts", "Sweep Podcasts"] },
    { title: "Playlists", buttons: ["Import Playlist (OPML)", "Build Playlist…"] },
    { title: "Sharing", buttons: ["Share"] },
    { title: "Curate", buttons: ["Duplicates"] },
  ]);
});

Deno.test("PLAYER_TEMPLATE - every Library button keeps its class and has its own status after it in the same row", () => {
  const doc = templateDoc();
  const pairs: [string, string][] = [
    ["scan-btn", "scan-status"],
    ["sweep-btn", "sweep-status"],
    ["podcast-sync-btn", "podcast-sync-status"],
    ["podcast-sweep-btn", "podcast-sweep-status"],
    ["import-opml-btn", "opml-import-status"],
    ["build-playlist-btn", "build-playlist-status"],
    ["share-btn", "share-status"],
    ["duplicates-btn", "duplicates-status"],
  ];
  for (const [btn, status] of pairs) {
    const b = doc.querySelector(`.library-body button.${btn}`);
    assertEquals(b !== null, true, `no ${btn}`);
    const row = b!.closest(".library-row")!;
    assertEquals(row.querySelectorAll("button").length, 1, `${btn}'s row holds more than one button`);
    assertEquals(row.querySelector(`.lib-status.${status}`) !== null, true, `${btn} has no ${status} in its row`);
    // the status comes after the button in document order
    const kids = Array.from(row.children).map((c) => c.className);
    assertEquals(kids.findIndex((c) => c.includes(btn)) < kids.findIndex((c) => c.includes(status)), true);
  }
  assertEquals(doc.querySelectorAll(".library-body .library-row").length, pairs.length);
  assertEquals(doc.querySelector(".library-body .opml-file-input") !== null, true);
});

Deno.test("STYLES - the Library groups sit side by side and wrap, and a status wraps inside its column", async () => {
  const src = await Deno.readTextFile(new URL("./audiobox_player.ts", import.meta.url));
  const css = src.slice(src.indexOf(".library-body {"), src.indexOf(".lib-btn {"));
  assertEquals(/\.library-body\s*{[^}]*flex-wrap:\s*wrap/.test(css), true, css);
  assertEquals(/\.library-row\s*{[^}]*flex-direction:\s*column/.test(css), true, css);
  assertEquals(/\.library-group\s*{/.test(css), true, css);
});

Deno.test("renderPodcastsTab - the Subscribe form is above the list of podcasts", () => {
  const html = renderPodcastsTab(1, "<i>rows</i>", "<i>form</i>");
  const form = html.indexOf("<i>form</i>");
  const rows = html.indexOf("<i>rows</i>");
  assertEquals(form >= 0 && rows >= 0 && form < rows, true);
  assertEquals(html.includes("Podcasts (1)"), true);
});

Deno.test("podcastRemovalQuestion - says what is deleted and what stays", () => {
  const q = podcastRemovalQuestion({ label: "A", subscribed: true, delete: 2, kept: 1 });
  assertEquals(q.includes('Unsubscribe from "A" and delete 2 episodes'), true);
  assertEquals(q.includes("marked keep are left: 1"), true);
  assertEquals(
    podcastRemovalQuestion({ label: "B", subscribed: false, delete: 0, kept: 0 }),
    'Delete "B"?',
  );
});

// ---------------------------------------------------------------------------
// A remote listener: only the controls that work (issue 12)
// ---------------------------------------------------------------------------

function parseHtml(html: string) {
  return new DOMParser().parseFromString(`<html><body>${html}</body></html>`, "text/html")!;
}

const OWNER_ONLY = [
  ".scan-btn",
  ".sweep-btn",
  ".podcast-sync-btn",
  ".podcast-sweep-btn",
  ".import-opml-btn",
  ".opml-file-input",
  ".share-btn",
  ".duplicates-btn",
  ".shutdown-btn",
];

Deno.test("removeOwnerControls - a remote listener's page has none of the owner's controls, and no empty group", () => {
  const doc = parseHtml(PLAYER_TEMPLATE);
  for (const sel of OWNER_ONLY) assert(doc.querySelector(sel), `${sel} is in the template`);
  removeOwnerControls(doc as unknown as ParentNode);
  for (const sel of OWNER_ONLY) assertEquals(doc.querySelector(sel), null, sel);
  const groups = Array.from(doc.querySelectorAll(".library-group-title")).map((e) =>
    e.textContent
  );
  assertEquals(groups, ["Playlists"]);
  for (const sel of [".build-playlist-btn", ".save-playlist-btn", ".play-pause-btn"]) {
    assert(doc.querySelector(sel), `${sel} stays`);
  }
  removeOwnerControls(doc as unknown as ParentNode); // a Retry runs it again
});

const downloaded = { ID: "e1", Title: "T", Status: "downloaded" } as PodcastEpisode;

Deno.test("renderPodcastEpisodeRow - a remote listener can queue or save a downloaded episode, nothing else", () => {
  for (const status of ["downloaded", "listened"]) {
    const doc = parseHtml(renderPodcastEpisodeRow({ ...downloaded, Status: status } as PodcastEpisode, false));
    const buttons = Array.from(doc.querySelectorAll("button"));
    assertEquals(buttons.length, 2, status);
    assert(doc.querySelector("[data-podcast-queue]"));
    assert(doc.querySelector("[data-podcast-save]"));
  }
  const fresh = parseHtml(renderPodcastEpisodeRow({ ...downloaded, Status: "new" } as PodcastEpisode, false));
  assertEquals(fresh.querySelectorAll("button").length, 0);
});

Deno.test("renderPodcastBackBar - a remote listener gets Back and no Unsubscribe", () => {
  const doc = parseHtml(renderPodcastBackBar("Show", "Show", false));
  assert(doc.querySelector("[data-podcast-back]"));
  assertEquals(doc.querySelector("[data-podcast-drop]"), null);
});

Deno.test("renderPodcastsTab - no form, no empty box for it", () => {
  const doc = parseHtml(renderPodcastsTab(1, "<div></div>", ""));
  assertEquals(doc.querySelectorAll(".search-group").length, 1);
});

const serverList = [{ id: "s1", name: "Server", trackCount: 2, created: "" }];
const browserList = [{ id: "b1", name: "Mine <1>", trackCount: 1, created: "" }];
const exportUrl = (id: string) => `/x/${id}`;

Deno.test("renderPlaylistList - the owner loads, exports and deletes the server's playlists", () => {
  const doc = parseHtml(renderPlaylistList(serverList, [], true, exportUrl));
  assert(doc.querySelector('[data-playlist-load="s1"]'));
  assert(doc.querySelector('[data-playlist-delete="s1"]'));
  assert(doc.querySelector('a[href="/x/s1"]'));
});

Deno.test("renderPlaylistList - a remote listener deletes only the browser's playlists", () => {
  const doc = parseHtml(renderPlaylistList(serverList, browserList, false, exportUrl));
  assert(doc.querySelector('[data-playlist-load="s1"]'));
  assert(doc.querySelector('a[href="/x/s1"]'));
  assertEquals(doc.querySelector('[data-playlist-delete="s1"]'), null);
  assert(doc.querySelector('[data-local-load="b1"]'));
  assert(doc.querySelector('[data-local-delete="b1"]'));
  assertEquals(doc.querySelector('a[href="/x/b1"]'), null);
  assert(doc.body.textContent.includes("Mine <1>"));
  assert(doc.body.textContent.includes("in this browser"));
});

Deno.test("renderPlaylistList - nothing saved anywhere says so", () => {
  const doc = parseHtml(renderPlaylistList([], [], false, exportUrl));
  assert(doc.querySelector(".list-empty"));
});

// ---------------------------------------------------------------------------
// Episodes kept in the browser (issue 13)
// ---------------------------------------------------------------------------

Deno.test("renderPodcastEpisodeRow - a remote listener can save a downloaded episode once", () => {
  const unsaved = parseHtml(renderPodcastEpisodeRow(downloaded, false, false));
  assert(unsaved.querySelector('[data-podcast-save="e1"]'));
  const saved = parseHtml(renderPodcastEpisodeRow(downloaded, false, true));
  assertEquals(saved.querySelector("[data-podcast-save]"), null);
  assert(saved.body.textContent.includes("saved"));
  const owner = parseHtml(renderPodcastEpisodeRow(downloaded, true, false));
  assertEquals(owner.querySelector("[data-podcast-save]"), null);
});

const savedRecord = (id: string, listened: boolean) => ({
  id,
  episode: { ID: id, Title: "T<" + id, ShowLabel: "Show" } as PodcastEpisode,
  audio: new Blob(["x".repeat(2000)]),
  listened,
  savedAt: "",
});

Deno.test("renderSavedEpisodes - each copy can be queued, marked and removed", () => {
  const doc = parseHtml(renderSavedEpisodes([savedRecord("a", false), savedRecord("b", true)]));
  assert(doc.querySelector('[data-saved-queue="a"]'));
  assert(doc.querySelector('[data-saved-listen="a"]'));
  assert(doc.querySelector('[data-saved-unlisten="b"]'));
  assert(doc.querySelector('[data-saved-remove="a"]'));
  assertEquals(doc.querySelector("[data-saved-sweep]")!.getAttribute("disabled"), null);
  const text = doc.body.textContent;
  assert(text.includes("Saved in this browser (2 · 4.0 kB)"), text);
  assert(text.includes("T<a") && text.includes("Show"));
});

Deno.test("renderSavedEpisodes - nothing listened, nothing to sweep; nothing saved, no section", () => {
  const doc = parseHtml(renderSavedEpisodes([savedRecord("a", false)]));
  assert(doc.querySelector("[data-saved-sweep]")!.getAttribute("disabled") !== null);
  assertEquals(renderSavedEpisodes([]), "");
});

// ---------------------------------------------------------------------------
// The addresses of a shared server (issue 17)
// ---------------------------------------------------------------------------

const shared = {
  sharing: true,
  share_address: "192.168.1.5",
  share_url: "http://192.168.1.5:8010",
  https_url: "https://192.168.1.5:8443",
  https_name_url: "https://harvey.local:8443",
};

Deno.test("renderShareStatus - the https name address, then the IP address, then the plain one", () => {
  const doc = parseHtml(renderShareStatus(shared));
  assertEquals(
    Array.from(doc.querySelectorAll(".share-url-text")).map((e) => e.textContent),
    [shared.https_name_url, shared.https_url, shared.share_url],
  );
  assert(doc.querySelector(".share-copy-btn"));
  assert(doc.querySelector(".share-disable-btn"));
  assertEquals(shareCopyAddress(shared), shared.https_name_url);
});

Deno.test("renderShareStatus - with no name, the IP address alone, and Copy gives it", () => {
  const s = { ...shared, https_name_url: "" };
  const doc = parseHtml(renderShareStatus(s));
  assertEquals(
    Array.from(doc.querySelectorAll(".share-url-text")).map((e) => e.textContent),
    [s.https_url, s.share_url],
  );
  assertEquals(shareCopyAddress(s), s.https_url);
});

Deno.test("renderShareStatus - an address is text, not markup", () => {
  const doc = parseHtml(renderShareStatus({ ...shared, https_name_url: "<img src=x>" }));
  assertEquals(doc.querySelector("img"), null);
});

// ---------------------------------------------------------------------------
// The server out of reach (issue 17)
// ---------------------------------------------------------------------------

Deno.test("isOwnerHost - only a loopback name is the owner's", () => {
  for (const h of ["localhost", "127.0.0.1", "[::1]"]) assertEquals(isOwnerHost(h), true, h);
  for (const h of ["harvey.local", "192.168.1.5", "harvey"]) assertEquals(isOwnerHost(h), false, h);
});

Deno.test("isUnreachable - no answer is unreachable, an error answer is not", () => {
  assertEquals(isUnreachable(new TypeError("NetworkError when attempting to fetch resource.")), true);
  assertEquals(isUnreachable(new DOMException("timed out", "TimeoutError")), true);
  assertEquals(isUnreachable(new Error("host not allowed")), false);
});

Deno.test("renderOfflineNote - says it is offline and offers Retry", () => {
  const doc = parseHtml(renderOfflineNote());
  assert(doc.querySelector(".offline-note")?.textContent?.includes("Offline"));
  assert(doc.querySelector(".offline-retry-btn"));
});

// ---------------------------------------------------------------------------
// Saved albums and playlists (issue 17)
// ---------------------------------------------------------------------------

const savedAlbum = {
  id: "album:Music/A",
  kind: "album" as const,
  name: "<b>A</b>",
  tracks: [{ ID: "1" } as AudioInfo, { ID: "2" } as AudioInfo],
  size: 3 * 1024 * 1024,
  savedAt: "2026-12-27T00:00:00Z",
};

Deno.test("renderSavedLists - each with its size, a load and a removal, and the total", () => {
  const doc = parseHtml(renderSavedLists([savedAlbum], 3 * 1024 * 1024));
  const head = doc.querySelector(".search-group-label")!.textContent!;
  assert(head.includes("Saved in this browser (1 · "), head);
  assert(head.includes("MB"), head);
  assertEquals(doc.querySelector(".list-item-title")!.textContent, "<b>A</b>");
  assert(doc.querySelector(".list-item-sub")!.textContent!.startsWith("2 tracks · "));
  assertEquals(doc.querySelector("[data-offline-load]")!.getAttribute("data-offline-load"), savedAlbum.id);
  assert(doc.querySelector("[data-offline-remove]"));
  assertEquals(renderSavedLists([], 0), "");
});

Deno.test("renderSaveButton - Save, Saved (which saves again) and progress", () => {
  const button = (state: string) =>
    parseHtml(renderSaveButton("album:x", 'A "x"', state)).querySelector("button")!;
  const fresh = button("");
  assertEquals(fresh.textContent, "⬇ Save");
  assertEquals(fresh.getAttribute("data-offline-save"), "album:x");
  assertEquals(fresh.getAttribute("data-offline-name"), 'A "x"');
  assertEquals(button("saved").textContent, "✓ Saved");
  assertEquals(button("saved").hasAttribute("disabled"), false);
  assertEquals(button("3/12").textContent, "3/12");
  assertEquals(button("3/12").hasAttribute("disabled"), true);
});

Deno.test("renderPlaylistList - a remote listener gets Save on the server's and the browser's playlists", () => {
  const pl = (id: string) => ({ id, name: id, trackCount: 1, created: "" });
  const save = (key: string) => `<button data-offline-save="${key}">s</button>`;
  const doc = parseHtml(renderPlaylistList([pl("s1")], [pl("l1")], false, () => "", save));
  assertEquals(
    Array.from(doc.querySelectorAll("[data-offline-save]")).map((b) => b.getAttribute("data-offline-save")),
    ["local:l1", "playlist:s1"],
  );
});

Deno.test("renderSaveButton - a failed save says so and can be tried again", () => {
  const b = parseHtml(renderSaveButton("album:x", "x", "failed")).querySelector("button")!;
  assertEquals(b.textContent, "⚠ Not saved");
  assertEquals(b.hasAttribute("disabled"), false);
});

// ---------------------------------------------------------------------------
// Offline: only what is saved (issue 17, phase 5)
// ---------------------------------------------------------------------------

const NEEDS_SERVER = [
  '.tab[data-tab="artists"]',
  '.tab[data-tab="genres"]',
  '.tab[data-tab="titles"]',
  '.tab[data-tab="folders"]',
  ".search-bar",
  ".library-panel",
];

Deno.test("applyOfflineView - what needs the server is hidden, and comes back", () => {
  const doc = parseHtml(PLAYER_TEMPLATE);
  const hidden = (sel: string) => doc.querySelector(sel)!.hasAttribute("hidden");
  applyOfflineView(doc as unknown as ParentNode, true);
  for (const sel of NEEDS_SERVER) assertEquals(hidden(sel), true, sel);
  for (const t of ["albums", "playlists", "podcasts"]) assertEquals(hidden(`.tab[data-tab="${t}"]`), false, t);
  for (const sel of [".now-playing", ".queue-panel", ".theme-btn"]) assertEquals(hidden(sel), false, sel);
  applyOfflineView(doc as unknown as ParentNode, false);
  for (const sel of NEEDS_SERVER) assertEquals(hidden(sel), false, sel);
});

Deno.test("STYLES - a hidden tab, search bar or Library panel is not shown", () => {
  assert(/\.tab\[hidden\][^{]*\.search-bar\[hidden\][^{]*\.library-panel\[hidden\]\s*{\s*display:\s*none/.test(PLAYER_TEMPLATE));
});

Deno.test("renderOfflineList - what is saved, or that nothing is", () => {
  assertEquals(renderOfflineList("<p>a</p>", "<p>b</p>"), "<p>a</p><p>b</p>");
  assert(renderOfflineList("", "").includes("Nothing is saved in this browser"));
});

// ---------------------------------------------------------------------------
// Theater and Books tabs
// ---------------------------------------------------------------------------

Deno.test("shelfOf - the top folder decides, on either separator", () => {
  assertEquals(shelfOf("Theater/Far-Flung-Farouk"), "theater");
  assertEquals(shelfOf("Theater"), "theater");
  assertEquals(shelfOf("Books\\Novel"), "books");
  assertEquals(shelfOf("Music/Books/Album"), "");
  assertEquals(shelfOf("Theatre/Play"), "");
});

Deno.test("musicOnly - drops Theater and Books tracks", () => {
  const tracks = ["Music/a.mp3", "Theater/p/b.mp3", "Books/n/c.mp3", "d.mp3"].map((u) => ({
    ...searchTrack(u, []),
    ContentURL: u,
  }));
  assertEquals(musicOnly(tracks).map((t) => t.ContentURL), ["Music/a.mp3", "d.mp3"]);
});

Deno.test("PLAYER_TEMPLATE - Theater and Books tabs start hidden", () => {
  const doc = parseHtml(PLAYER_TEMPLATE);
  for (const t of ["theater", "books"]) {
    assert(doc.querySelector(`.tab[data-tab="${t}"]`)!.hasAttribute("hidden"), t);
  }
});

// ---------------------------------------------------------------------------
// Collapsible folders
// ---------------------------------------------------------------------------

const deepFolders = () =>
  buildFolderTree([
    { path: "Music/Albums/One", name: "One", trackCount: 1 },
    { path: "Music/Seasonal", name: "Seasonal", trackCount: 1 },
  ]).sort((a, b) => a.path.localeCompare(b.path));

Deno.test("shownFolders - top folders start open, deeper ones closed", () => {
  const shown = shownFolders(deepFolders(), new Map());
  assertEquals(shown.map((n) => n.path), ["Music", "Music/Albums", "Music/Seasonal"]);
});

Deno.test("shownFolders - a closed folder hides everything under it", () => {
  const paths = (open: Map<string, boolean>) => shownFolders(deepFolders(), open).map((n) => n.path);
  assertEquals(paths(new Map([["Music/Albums", true]])), [
    "Music",
    "Music/Albums",
    "Music/Albums/One",
    "Music/Seasonal",
  ]);
  // An open child stays hidden while its parent is closed.
  assertEquals(paths(new Map([["Music", false], ["Music/Albums", true]])), ["Music"]);
  assertEquals(folderIsOpen("Music", new Map()), true);
  assertEquals(folderIsOpen("Music/Albums", new Map()), false);
});

Deno.test("saveOpenFolders - what is saved is read back; bad or refused storage is empty", () => {
  let held = "";
  const store = { getItem: () => held, setItem: (_k: string, v: string) => void (held = v) };
  saveOpenFolders(new Map([["Music/Albums", true]]), store);
  assertEquals(readOpenFolders(store), new Map([["Music/Albums", true]]));
  held = "not json";
  assertEquals(readOpenFolders(store), new Map());
  const refused = {
    getItem: () => {
      throw new Error("no");
    },
    setItem: () => {
      throw new Error("no");
    },
  };
  saveOpenFolders(new Map(), refused);
  assertEquals(readOpenFolders(refused), new Map());
});
