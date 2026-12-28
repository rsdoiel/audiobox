import type {
  Agent,
  AlbumEntry,
  AudioInfo,
  CollectionStatus,
  FolderEntry,
  PlaylistInfo,
  PodcastEpisode,
  PodcastShowSummary,
  ShareStatus,
  Subscription,
  PodcastRemoval,
  Shelf,
} from "./audiobox_api.ts";
import { AudioInfoAPI } from "./audiobox_api.ts";
import { CurationController, escapeHtml } from "./audiobox_curate.ts";
import { indexedStore } from "./audiobox_db.ts";
import { type SavedList, SavedLists, type SavedTrack } from "./audiobox_saved.ts";
import { BrowserPlaylists, indexedDBBackend } from "./audiobox_playlists.ts";
import { MediaControls } from "./audiobox_mediasession.ts";
import { PlayLog } from "./audiobox_playlog.ts"; // TEMPORARY
import { NextTrack } from "./audiobox_prefetch.ts";
import { nextTheme, readTheme, saveTheme, type Theme, themeButtonLabel } from "./audiobox_theme.ts";
import {
  indexedEpisodes,
  type SavedEpisode,
  SavedEpisodes,
} from "./audiobox_episodes.ts";

// ---------------------------------------------------------------------------
// Pure utility functions — exported for testing without a DOM environment
// ---------------------------------------------------------------------------

/** formatArtists joins artist names from an Agent array into a comma-separated string.
 *
 * Parameters:
 *   artists (Agent[]) — list of artist agents
 *
 * Returns:
 *   string — comma-joined display names, or "" if the array is empty
 *
 * Example:
 *   formatArtists([{ type: "Person", name: "Glenn Gould" }]) // "Glenn Gould"
 */
export function formatArtists(artists: Agent[]): string {
  if (!artists || artists.length === 0) return "";
  return artists.map((a) => a.name).join(", ");
}

/** formatDuration converts an ISO 8601 duration string to a mm:ss or h:mm:ss display string.
 *
 * Parameters:
 *   iso (string) — ISO 8601 duration, e.g. "PT3M45S" or "PT1H2M3S"
 *
 * Returns:
 *   string — formatted duration, e.g. "3:45" or "1:02:03"; "" if unparseable
 *
 * Example:
 *   formatDuration("PT3M45S") // "3:45"
 */
export function formatDuration(iso: string): string {
  if (!iso) return "";
  const m = iso.match(/PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?/);
  if (!m || (!m[1] && !m[2] && !m[3])) return "";
  const h = parseInt(m[1] ?? "0", 10);
  const min = parseInt(m[2] ?? "0", 10);
  const sec = parseInt(m[3] ?? "0", 10);
  const mm = String(min).padStart(h > 0 ? 2 : 1, "0");
  const ss = String(sec).padStart(2, "0");
  return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
}

/** parseDurationSecs converts an ISO 8601 duration string to a total seconds count.
 *
 * Parameters:
 *   iso (string) — ISO 8601 duration, e.g. "PT3M45S" or "PT1H2M3S"
 *
 * Returns:
 *   number — total seconds; 0 if the string is empty or unparseable
 *
 * Example:
 *   parseDurationSecs("PT3M45S") // 225
 */
export function parseDurationSecs(iso: string): number {
  if (!iso) return 0;
  const m = iso.match(/PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?/);
  if (!m) return 0;
  const h = parseInt(m[1] ?? "0", 10);
  const min = parseInt(m[2] ?? "0", 10);
  const sec = parseInt(m[3] ?? "0", 10);
  return h * 3600 + min * 60 + sec;
}

/** buildBrowseQuery constructs a field-scoped search query for a browse tab selection.
 *
 * Parameters:
 *   tab  (string) — "albums" | "artists" | "genres" | "titles"
 *   item (string) — the selected item label
 *
 * Returns:
 *   string — a query string suitable for AudioInfoAPI.search()
 *
 * Example:
 *   buildBrowseQuery("albums", "Goldberg Variations") // 'album:"Goldberg Variations"'
 */
export function buildBrowseQuery(tab: string, item: string): string {
  const escaped = item.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
  switch (tab) {
    case "albums":
      return `album:"${escaped}"`;
    case "artists":
      return `artist:"${escaped}"`;
    case "genres":
      return `genre:"${escaped}"`;
    case "titles":
      return `title:"${escaped}"`;
    default:
      return item;
  }
}

/** isFieldScopedQuery reports whether every term of a search query is
 * scoped to a known field (album:, artist:, title:, genre:, recording:,
 * recording_of:, name:), matching the server's parseQuery field-alias
 * table — an unrecognised "alias:" prefix is plain text there too, so
 * this must agree or a client-side "is this exact?" decision would
 * disagree with the search actually performed.
 *
 * Parameters:
 *   q (string) — raw search box text
 *
 * Returns:
 *   boolean — true when q starts with a recognised field: prefix
 *
 * Example:
 *   isFieldScopedQuery("artist:Shimabukuro") // true
 *   isFieldScopedQuery("Shimabukuro")        // false
 */
export function isFieldScopedQuery(q: string): boolean {
  return /^\s*(title|name|album|artist|genre|recording_of|recording)\s*:/i.test(
    q,
  );
}

/** Key under searchGroups for the tab-scoped search result set. */
const SEARCH_ALL = "results";

/** addAllBar renders the header above a tab-scoped search result list.
 *
 * Parameters:
 *   count (number) — how many tracks (or albums) Add All will queue
 *   albums (boolean) — true when the list is albums (Add All resolves tracks per album)
 *
 * Returns:
 *   string — HTML for the bar with its Add All button
 *
 * Example:
 *   addAllBar(12, false) // "…12 results…⊕ Add All…"
 */
export function addAllBar(count: number, albums: boolean): string {
  const attr = albums
    ? "data-add-all-albums"
    : `data-group-label="${SEARCH_ALL}"`;
  return `<div class="search-group-header"><span class="search-group-label">${count} ${
    albums ? "albums" : "tracks"
  }</span><button class="drill-add-all-btn" title="Add all to queue" ${attr}>⊕ Add All</button></div>`;
}

/** scopedSearchQuery builds the server query for a search typed on the
 * Artists, Genres or Titles tab: plain text is scoped to that tab's field, while an
 * explicit field:value or /regex/ query passes through unchanged.
 *
 * Parameters:
 *   field ("artist" | "genre" | "title") — the field the active tab lists
 *   text (string) — raw search box text
 *
 * Returns:
 *   string — a query suitable for AudioInfoAPI.search()
 *
 * Example:
 *   scopedSearchQuery("artist", "Gould")       // 'artist:"Gould"'
 *   scopedSearchQuery("artist", "title:Aria")  // "title:Aria"
 */
export function scopedSearchQuery(
  field: "artist" | "genre" | "title",
  text: string,
): string {
  const t = text.trim();
  if (isFieldScopedQuery(t) || /^\/.*\/$/.test(t)) return t;
  return `${field}:"${t.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"`;
}

/** splitGenres splits a genre tag into its genres. ";" and NUL separate
 * values; "/" does not ("R&B/Soul" is one genre). Matches the server's
 * SplitGenres.
 *
 * Parameters:
 *   s (string) — the raw genre tag
 *
 * Returns:
 *   string[] — trimmed, non-empty genres
 *
 * Example:
 *   splitGenres("Rock; Pop") // ["Rock", "Pop"]
 */
export function splitGenres(s: string): string[] {
  return (s ?? "").split(/[;\0]/).map((g) => g.trim()).filter(Boolean);
}

/** searchResultNames turns search hits into the list a tab-scoped search
 * shows: distinct artist names (Artists tab), genres (Genres tab) or
 * titles (Titles tab), in librarian order. Genres that differ only in case
 * are one entry. For plain-text artist searches only names
 * containing the text are kept, since a hit may also credit a co-artist who
 * doesn't match.
 *
 * Parameters:
 *   tab ("artists" | "genres" | "titles") — the active browse tab
 *   tracks (AudioInfo[]) — search results
 *   text (string) — raw search box text
 *
 * Returns:
 *   string[] — distinct names sorted by librarianSortKey
 *
 * Example:
 *   searchResultNames("artists", tracks, "gould") // ["Glenn Gould"]
 */
export function searchResultNames(
  tab: "artists" | "genres" | "titles",
  tracks: AudioInfo[],
  text: string,
): string[] {
  const names = new Set<string>();
  if (tab === "titles") {
    for (const t of tracks) if (t.Name) names.add(t.Name);
  } else if (tab === "genres") {
    const needle = text.trim().toLowerCase();
    const filter = !isFieldScopedQuery(text) && !/^\s*\/.*\/\s*$/.test(text);
    const byKey = new Map<string, string>();
    for (const t of tracks) {
      for (const g of splitGenres(t.Genre ?? "")) {
        const key = g.toLowerCase();
        if (filter && !key.includes(needle)) continue;
        const have = byKey.get(key);
        if (have === undefined || g < have) byKey.set(key, g);
      }
    }
    for (const g of byKey.values()) names.add(g);
  } else {
    const needle = text.trim().toLowerCase();
    const filter = !isFieldScopedQuery(text) && !/^\s*\/.*\/\s*$/.test(text);
    for (const t of tracks) {
      for (const a of t.ByArtist ?? []) {
        if (!a.name) continue;
        if (!filter || a.name.toLowerCase().includes(needle)) names.add(a.name);
      }
    }
  }
  return [...names].sort((a, b) => {
    const ka = librarianSortKey(a), kb = librarianSortKey(b);
    return ka < kb ? -1 : ka > kb ? 1 : a < b ? -1 : a > b ? 1 : 0;
  });
}

/** dirOfContentURL returns the directory portion of a track's ContentURL,
 * matching how the server derives an Album's `dir` (filepath.Dir of the
 * stored content_url) — used to map free-text search results back to the
 * exact album directories they belong to.
 *
 * Parameters:
 *   url (string) — a track's ContentURL, relative or absolute, either separator style
 *
 * Returns:
 *   string — the directory portion, "" when url has no directory component
 *
 * Example:
 *   dirOfContentURL("Travels/01-departure.wav") // "Travels"
 */
export function dirOfContentURL(url: string): string {
  const parts = url.replace(/\\/g, "/").split("/");
  parts.pop();
  return parts.join("/");
}

/** shelfOf says which tab a path relative to the audio folder belongs on, by
 * its top folder, as the server does.
 *
 * Parameters:
 *   path (string) — a ContentURL or an album's dir
 *
 * Returns:
 *   Shelf — "theater", "books", or "" for music
 *
 * Example:
 *   shelfOf("Theater/Far-Flung-Farouk") // "theater"
 */
export function shelfOf(path: string): Shelf {
  const top = path.replace(/\\/g, "/").split("/")[0];
  return top === "Theater" ? "theater" : top === "Books" ? "books" : "";
}

/** musicOnly drops the tracks under Theater/ and Books/, for what is queued or
 * listed from the Artists, Genres and Titles tabs.
 *
 * Parameters:
 *   tracks (AudioInfo[]) — tracks from a search or query
 *
 * Returns:
 *   AudioInfo[] — the music among them
 *
 * Example:
 *   musicOnly(await api.search('title:"Intro"'))
 */
export function musicOnly(tracks: AudioInfo[]): AudioInfo[] {
  return tracks.filter((t) => shelfOf(t.ContentURL ?? "") === "");
}

/** FolderTreeNode is one navigable row of a fully-expanded, indented folder
 * tree built from the flat FolderEntry list returned by GET /api/list/folders.
 */
export interface FolderTreeNode {
  path: string;
  depth: number;
  name: string;
  /** Tracks stored directly in this exact directory (not its subfolders). */
  ownCount: number;
  /** Tracks in this directory plus every subfolder beneath it. */
  totalCount: number;
  hasChildren: boolean;
}

/** buildFolderTree expands the flat FolderEntry list (which only contains
 * directories that directly hold audio files) into a node for every
 * directory AND every ancestor of every directory, at unlimited depth, so a
 * folder nested arbitrarily deep (e.g. "Music/Albums/Artist/Album/Disc-1")
 * gets its own row instead of being silently folded into a shallower
 * ancestor's track count with no way to select it on its own.
 *
 * Parameters:
 *   folders (FolderEntry[]) — flat list as returned by GET /api/list/folders
 *
 * Returns:
 *   FolderTreeNode[] — one node per distinct directory path (leaf or
 *   ancestor), unsorted; sort by `path` for a parent-before-children display
 *   order (safe because "/" sorts before any letter or digit)
 *
 * Example:
 *   const tree = buildFolderTree(await api.listFolders());
 *   tree.sort((a, b) => a.path.localeCompare(b.path));
 */
export function buildFolderTree(folders: FolderEntry[]): FolderTreeNode[] {
  const nodes = new Map<string, FolderTreeNode>();
  const ensure = (path: string, depth: number): FolderTreeNode => {
    let n = nodes.get(path);
    if (!n) {
      n = {
        path,
        depth,
        name: path.split("/").pop() ?? path,
        ownCount: 0,
        totalCount: 0,
        hasChildren: false,
      };
      nodes.set(path, n);
    }
    return n;
  };

  for (const f of folders) {
    const parts = f.path.replace(/\\/g, "/").split("/").filter(Boolean);
    if (parts.length === 0) continue;
    ensure(parts.join("/"), parts.length - 1).ownCount += f.trackCount;
    let acc = "";
    for (let i = 0; i < parts.length; i++) {
      acc = i === 0 ? parts[0] : `${acc}/${parts[i]}`;
      ensure(acc, i).totalCount += f.trackCount;
      if (i > 0) {
        ensure(parts.slice(0, i).join("/"), i - 1).hasChildren = true;
      }
    }
  }

  return [...nodes.values()];
}

/** folderIsOpen says whether a folder shows its sub-folders: what the listener
 * chose, and until then only the top folders are open.
 *
 * Parameters:
 *   path (string)               — a folder path, "/" separated
 *   open (Map<string, boolean>) — the listener's choices
 *
 * Returns:
 *   boolean
 *
 * Example:
 *   folderIsOpen("Music/Albums", new Map()) // false
 */
export function folderIsOpen(path: string, open: Map<string, boolean>): boolean {
  return open.get(path) ?? !path.includes("/");
}

/** shownFolders leaves out the folders that are inside a closed one.
 *
 * Parameters:
 *   tree (FolderTreeNode[])     — from buildFolderTree, in display order
 *   open (Map<string, boolean>) — the listener's choices
 *
 * Returns:
 *   FolderTreeNode[] — the rows to draw
 *
 * Example:
 *   const rows = shownFolders(tree, readOpenFolders());
 */
export function shownFolders(
  tree: FolderTreeNode[],
  open: Map<string, boolean>,
): FolderTreeNode[] {
  return tree.filter((n) => {
    const parts = n.path.split("/");
    return parts.slice(0, -1).every((_, i) => folderIsOpen(parts.slice(0, i + 1).join("/"), open));
  });
}

const OPEN_FOLDERS_KEY = "audiobox.openFolders";

type FolderStore = Pick<Storage, "getItem" | "setItem">;

/** readOpenFolders returns the folders opened or closed in this browser; none
 * when nothing is saved or storage is not available.
 *
 * Example:
 *   const open = readOpenFolders();
 */
export function readOpenFolders(store?: FolderStore): Map<string, boolean> {
  try {
    const s = (store ?? globalThis.localStorage).getItem(OPEN_FOLDERS_KEY);
    return new Map(Object.entries(JSON.parse(s || "{}")) as [string, boolean][]);
  } catch (_e) {
    return new Map();
  }
}

/** saveOpenFolders remembers them; a browser that refuses storage keeps them
 * only until the page is reloaded.
 *
 * Example:
 *   saveOpenFolders(open);
 */
export function saveOpenFolders(open: Map<string, boolean>, store?: FolderStore): void {
  try {
    (store ?? globalThis.localStorage).setItem(
      OPEN_FOLDERS_KEY,
      JSON.stringify(Object.fromEntries(open)),
    );
  } catch (_e) {
    // Kept in memory only.
  }
}

/** librarianSortKey mirrors audiobox.go's librarianSortKey exactly: a
 * leading standalone "The"/"A"/"An" (followed by whitespace and at least one
 * more character) is dropped for comparison purposes only, so "The Dave
 * Matthews Band" sorts — and buckets in the A-Z jump bar — under "D". Must
 * stay in sync with the server so client-side letter bucketing lines up with
 * the server-sorted list order.
 *
 * Parameters:
 *   name (string) — an album, artist, or title
 *
 * Returns:
 *   string — lowercased name with any leading standalone article removed
 *
 * Example:
 *   librarianSortKey("The Dave Matthews Band") // "dave matthews band"
 */
export function librarianSortKey(name: string): string {
  const m = name.match(/^(the|an|a)\s+(\S.*)$/i);
  return (m ? m[2] : name).toLowerCase();
}

/** jumpLetter returns the A-Z jump bar bucket for a name: the uppercased
 * first character of its librarianSortKey, or "#" when that key doesn't
 * start with an ASCII letter.
 *
 * Parameters:
 *   name (string) — an album, artist, or title
 *
 * Returns:
 *   string — a single character, "A"-"Z" or "#"
 *
 * Example:
 *   jumpLetter("The Dave Matthews Band") // "D"
 *   jumpLetter("3 Doors Down")           // "#"
 */
export function jumpLetter(name: string): string {
  const c = librarianSortKey(name).trim().charAt(0).toUpperCase();
  return c >= "A" && c <= "Z" ? c : "#";
}

/** literalJumpLetter returns the uppercased first character of name exactly
 * as written — no article stripped — or "#" when it doesn't start with an
 * ASCII letter. Distinct from jumpLetter (which uses the librarian sort
 * key); used together in jumpLetters so an entry is reachable from either
 * its filed-under letter or its literal first word.
 *
 * Parameters:
 *   name (string) — an album, artist, or title
 *
 * Returns:
 *   string — a single character, "A"-"Z" or "#"
 *
 * Example:
 *   literalJumpLetter("The Dave Matthews Band") // "T"
 */
export function literalJumpLetter(name: string): string {
  const c = name.trim().charAt(0).toUpperCase();
  return c >= "A" && c <= "Z" ? c : "#";
}

/** jumpLetters returns every A-Z jump bar bucket a name should be reachable
 * from: its librarian sort-key letter (jumpLetter) and, when it differs,
 * its literal first-word letter (literalJumpLetter). Covers the case where
 * a user isn't sure whether an entry was filed under its literal first word
 * or under a stripped-article key — e.g. "The Dave Matthews Band" is
 * reachable from both "D" and "T".
 *
 * Parameters:
 *   name (string) — an album, artist, or title
 *
 * Returns:
 *   string[] — one letter, or two when the sorted and literal letters differ
 *
 * Example:
 *   jumpLetters("The Dave Matthews Band") // ["D", "T"]
 *   jumpLetters("Eagles")                 // ["E"]
 */
export function jumpLetters(name: string): string[] {
  const sorted = jumpLetter(name);
  const literal = literalJumpLetter(name);
  return sorted === literal ? [sorted] : [sorted, literal];
}

/** jumpAttrs returns the HTML attributes that tag a list row for the A-Z
 * jump bar: data-jump-letter is the letter the row is filed under (its
 * librarian sort key), and data-jump-alt is its literal first letter, set
 * only when it differs.
 *
 * Parameters:
 *   name (string) — an album, artist, or title
 *
 * Returns:
 *   string — attribute text, e.g. `data-jump-letter="D" data-jump-alt="T"`
 *
 * Example:
 *   jumpAttrs("The Dave Matthews Band") // 'data-jump-letter="D" data-jump-alt="T"'
 */
export function jumpAttrs(name: string): string {
  const [sorted, literal] = jumpLetters(name);
  return `data-jump-letter="${sorted}"` +
    (literal ? ` data-jump-alt="${literal}"` : "");
}

/** findJumpTarget returns the row a jump bar button should scroll to: the
 * first row filed under `letter`, or failing that the first row whose
 * literal first letter is `letter`. Filed-under rows win so "T" lands on
 * Talking Heads, not on "The Alarm" (filed under A).
 *
 * Parameters:
 *   panel (HTMLElement) — the list panel holding the tagged rows
 *   letter (string) — "A"-"Z" or "#"
 *
 * Returns:
 *   HTMLElement | null — the target row, or null if none matches
 *
 * Example:
 *   findJumpTarget(panel, "T") // the first row filed under T
 */
export function findJumpTarget(
  panel: HTMLElement,
  letter: string,
): HTMLElement | null {
  return panel.querySelector<HTMLElement>(`[data-jump-letter="${letter}"]`) ??
    panel.querySelector<HTMLElement>(`[data-jump-alt="${letter}"]`);
}

/** renderJumpBar builds an A-Z (+ "#") jump bar, enabling only the letters
 * present in `letters` — buckets with no matching row in the currently
 * rendered list render disabled rather than as a dead click.
 *
 * Parameters:
 *   letters (Set<string>) — jump letters actually present in the current list
 *
 * Returns:
 *   string — HTML for the jump bar
 *
 * Example:
 *   renderJumpBar(new Set(albums.map(a => jumpLetter(a.displayName))))
 */
export function renderJumpBar(letters: Set<string>): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ#".split("");
  return `<div class="az-bar">` +
    alphabet
      .map((l) =>
        `<button class="az-btn" data-jump-to="${l}"${
          letters.has(l) ? "" : " disabled"
        }>${l}</button>`
      )
      .join("") +
    `</div>`;
}

/** shuffleQueue applies a Fisher-Yates shuffle to a playback queue. When
 * preserveCurrent is true, the track at currentIndex and everything before
 * it (already played) are never moved — only the unplayed tail is shuffled.
 * When preserveCurrent is false (nothing has actually started playing yet —
 * a queue that's merely been built and primed, but never had play() called
 * on it, has no "played history" worth protecting), the entire queue is the
 * shuffle pool, including whatever sits at currentIndex — so building a
 * queue and shuffling it doesn't leave the same track stuck at the front
 * every time. currentIndex itself is left untouched; the caller decides
 * whether/how to re-prime the player from the new order at that index.
 *
 * Parameters:
 *   queue (T[])              — the queue to shuffle
 *   currentIndex (number)    — index of the currently playing/selected track, or -1
 *   preserveCurrent (boolean) — true once playback has actually started for this queue
 *   rng (() => number)       — random source in [0, 1); defaults to Math.random,
 *                               override for deterministic tests
 *
 * Returns:
 *   T[] — the shuffled queue
 *
 * Example:
 *   this.queue = shuffleQueue(this.queue, this.currentIndex, this.hasPlaybackStarted);
 */
export function shuffleQueue<T>(
  queue: T[],
  currentIndex: number,
  preserveCurrent: boolean,
  rng: () => number = Math.random,
): T[] {
  const splitAt = preserveCurrent && currentIndex >= 0 ? currentIndex + 1 : 0;
  const played = queue.slice(0, splitAt);
  const remaining = queue.slice(splitAt);
  for (let i = remaining.length - 1; i > 0; i--) {
    const j = Math.floor(rng() * (i + 1));
    [remaining[i], remaining[j]] = [remaining[j], remaining[i]];
  }
  return [...played, ...remaining];
}

/** QueueTrack is a queue/player entry: either a plain AudioInfo (a music
 * track) or a podcast episode adapted to the same shape by
 * podcastEpisodeToTrack, tagged with SourceType so playback (audio URL
 * resolution, the "ended" side effect, and Save-as-Playlist) can tell them
 * apart without the queue/player code otherwise needing two paths.
 */
export type QueueTrack = AudioInfo & { SourceType?: "podcast" };

/** podcastEpisodeToTrack adapts a PodcastEpisode to the AudioInfo shape the
 * queue and player already work with, so a podcast episode can be queued,
 * played, and displayed through the exact same code as a music track.
 *
 * Parameters:
 *   ep (PodcastEpisode) — the episode to adapt
 *
 * Returns:
 *   QueueTrack — AudioInfo-shaped, with SourceType: "podcast"
 *
 * Example:
 *   this._addToQueue([podcastEpisodeToTrack(episode)]);
 */
export function podcastEpisodeToTrack(ep: PodcastEpisode): QueueTrack {
  return {
    ID: ep.ID,
    Created: ep.Created,
    Updated: ep.Updated,
    SchemaType: "PodcastEpisode",
    Name: ep.Title,
    Description: "",
    ContentURL: ep.ContentURL,
    EncodingFormat: "",
    Duration: ep.Duration,
    DatePublished: ep.Published,
    InLanguage: "",
    Genre: "",
    Identifiers: [],
    ByArtist: [],
    InAlbum: ep.ShowLabel,
    IsrcCode: "",
    RecordingOf: "",
    Checksum: "",
    ChecksumAlgorithm: "",
    SourceType: "podcast",
  };
}

/** podcastCatchUpMax is the largest number the catch-up slider offers for a
 * show: its episode count, capped at 100 (a show can have close to a thousand
 * back-catalog episodes, and a slider that long cannot be set to a number).
 *
 * Parameters:
 *   total (number) — how many episodes the show has
 *
 * Returns:
 *   number — the slider's maximum; 0 when the show has no episodes
 *
 * Example:
 *   podcastCatchUpMax(966); // 100
 */
export function podcastCatchUpMax(total: number): number {
  return Math.min(Math.max(total, 0), 100);
}

/** formatPodcastDate shows when an episode was published as its UTC date,
 * followed by the viewer's local date in parentheses when that is a different
 * day. A show that publishes late in the western Pacific's evening is on
 * another calendar day there than in UTC, and the feed's date is the UTC one.
 *
 * Parameters:
 *   iso      (string) — an RFC 3339 timestamp, as PodcastEpisode.Published
 *   timeZone (string) — IANA zone to treat as local; defaults to the browser's
 *
 * Returns:
 *   string — "2026-12-12", or "2026-12-12 (2026-12-11 local)"; "" if iso is empty or unparseable
 *
 * Example:
 *   formatPodcastDate("2026-12-12T03:00:00Z", "America/Los_Angeles"); // "2026-12-12 (2026-12-11 local)"
 */
export function formatPodcastDate(iso: string, timeZone?: string): string {
  const d = new Date(iso);
  if (!iso || isNaN(d.getTime())) return "";
  const ymd = (tz: string | undefined) =>
    new Intl.DateTimeFormat("en-CA", {
      timeZone: tz,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(d);
  const utc = ymd("UTC");
  const local = ymd(timeZone);
  return local === utc ? utc : `${utc} (${local} local)`;
}

/** setStatusKind sets a status line's colour (ok, error, or neither) and
 * leaves its other classes alone. Assigning className instead drops the class
 * a line is looked up by (podcast-sync-status, say), so the next press of the
 * button that owns it found nothing, left itself disabled, and stayed greyed.
 *
 * Parameters:
 *   el   (element with classList) — the lib-status element
 *   kind ("" | "ok" | "error")   — "" for plain text
 *
 * Example:
 *   setStatusKind(status, "error");
 */
export function setStatusKind(
  el: {
    classList: {
      add(c: string): void;
      toggle(c: string, force?: boolean): unknown;
    };
  },
  kind: "" | "ok" | "error",
): void {
  el.classList.add("lib-status");
  el.classList.toggle("ok", kind === "ok");
  el.classList.toggle("error", kind === "error");
}

/** renderPodcastBackBar draws the bar above an open show: Back, the show's
 * name, and a button that removes the show: Unsubscribe, or Delete show when it has no
 * subscription.
 *
 * Parameters:
 *   label    (string) — the show's name as listed
 *   subLabel (string) — the label in subscriptions.md; "" when the show has no subscription
 *
 * Returns:
 *   string — HTML
 *
 * Example:
 *   const bar = renderPodcastBackBar("Marketplace", "Marketplace");
 */
export function renderPodcastBackBar(
  label: string,
  subLabel: string,
  writable = true,
): string {
  const drop = writable
    ? `<button class="lib-btn podcast-unsubscribe-btn" data-podcast-drop="${
      escapeHtml(subLabel || label)
    }" title="Delete this show's episodes, except those marked keep">` +
      `${subLabel ? "Unsubscribe" : "Delete show"}</button>`
    : "";
  return `<div class="drill-back-bar">` +
    `<button class="drill-back-btn" data-podcast-back>← Back</button>` +
    `<span class="drill-context-label">🎙 ${escapeHtml(label)}</span>` +
    drop +
    `</div>`;
}

/** podcastRemovalQuestion is what the player asks before removing a show. */
export function podcastRemovalQuestion(p: PodcastRemoval): string {
  const head = p.subscribed ? `Unsubscribe from "${p.label}"` : `Delete "${p.label}"`;
  const many = p.delete === 1 ? "episode" : "episodes";
  let q = p.delete > 0
    ? `${head} and delete ${p.delete} ${many} and their files? This cannot be undone.`
    : `${head}?`;
  if (p.kept > 0) q += ` Episodes marked keep are left: ${p.kept}.`;
  return q;
}

/** PodcastRow is one entry in the Podcasts tab: a subscription joined with
 * what a sync has stored for it. */
export interface PodcastRow {
  /** The label episodes are stored under, which opens the show's episode view. */
  label: string;
  feedURL: string;
  episodeCount: number;
  lastSyncedAt: string;
  lastError: string;
  /** False for a subscription no sync has reached yet. */
  synced: boolean;
  /** The label in subscriptions.md, which is what removes the subscription;
   * empty for a stored show that has no subscription. */
  subLabel: string;
}

/** renderPodcastsTab lays out the Podcasts tab: the Subscribe form first, so
 * it is in reach however long the list is, then the list of podcasts.
 */
export function renderPodcastsTab(
  count: number,
  rowsHtml: string,
  formHtml: string,
): string {
  return (
    (formHtml ? `<div class="search-group">${formHtml}</div>` : "") +
    `<div class="search-group">` +
    `<div class="search-group-header"><span class="search-group-label">Podcasts (${count})</span></div>` +
    rowsHtml +
    `</div>`
  );
}

/** mergePodcastShows joins subscriptions (what the person subscribed to) with
 * show summaries (what syncing has found) by feed URL, so the Podcasts tab can
 * list one row per podcast. Subscriptions come first, in file order, then any
 * stored show with no subscription (a manually ingested one).
 *
 * Parameters:
 *   subs  (Subscription[])        — from listPodcastSubscriptions
 *   shows (PodcastShowSummary[])  — from listPodcastShows
 *
 * Returns:
 *   PodcastRow[] — one row per distinct feed
 *
 * Example:
 *   const rows = mergePodcastShows(subs, shows);
 */
export function mergePodcastShows(
  subs: Subscription[],
  shows: PodcastShowSummary[],
): PodcastRow[] {
  // The server answers null, not [], when nothing has been stored.
  shows = shows ?? [];
  subs = subs ?? [];
  const byFeed = new Map(shows.map((s) => [s.feedURL, s]));
  const used = new Set<string>();
  const rows: PodcastRow[] = [];
  for (const sub of subs) {
    const show = byFeed.get(sub.FeedURL);
    used.add(sub.FeedURL);
    rows.push({
      label: show?.label ?? sub.Label,
      feedURL: sub.FeedURL,
      episodeCount: show?.episodeCount ?? 0,
      lastSyncedAt: show?.lastSyncedAt ?? "",
      lastError: show?.lastError ?? "",
      synced: show !== undefined,
      subLabel: sub.Label,
    });
  }
  for (const show of shows) {
    if (used.has(show.feedURL)) continue;
    rows.push({
      label: show.label,
      feedURL: show.feedURL,
      episodeCount: show.episodeCount,
      lastSyncedAt: show.lastSyncedAt ?? "",
      lastError: show.lastError ?? "",
      synced: true,
      subLabel: "",
    });
  }
  return rows;
}

/** formatPodcastSize writes an episode's size for a list row.
 *
 * Parameters:
 *   n (number) — bytes, as PodcastEpisode.Length
 *
 * Returns:
 *   string — "10 B", "12.3 kB", "12.3 MB", "2.5 GB", or "?" when n is 0
 *
 * Example:
 *   formatPodcastSize(12_277_418); // "12.3 MB"
 */
export function formatPodcastSize(n: number): string {
  if (!(n > 0)) return "?";
  if (n < 1e3) return `${n} B`;
  if (n < 1e6) return `${(n / 1e3).toFixed(1)} kB`;
  if (n < 1e9) return `${(n / 1e6).toFixed(1)} MB`;
  return `${(n / 1e9).toFixed(1)} GB`;
}

/** podcastDurationText writes an episode's length: the feed's duration when
 * it has one, otherwise a guess from the size (at 64 kbit/s, typical of
 * spoken word) marked with "~", otherwise "".
 *
 * Parameters:
 *   ep (PodcastEpisode) — the episode
 *
 * Returns:
 *   string — "23:17", "~25:00", or ""
 *
 * Example:
 *   podcastDurationText(ep);
 */
export function podcastDurationText(ep: PodcastEpisode): string {
  const d = formatDuration(ep.Duration);
  if (d) return d;
  const t = Math.floor((ep.Length ?? 0) / 8000);
  if (t <= 0) return "";
  const iso = `PT${Math.floor(t / 3600)}H${Math.floor(t % 3600 / 60)}M${t % 60}S`;
  return "~" + formatDuration(iso);
}

/** renderPodcastEpisodeRow renders one episode of a show's episode view: its
 * title, a line of duration, date and size, and the buttons that fit its
 * state. A new episode offers a labeled Download; a downloaded or listened one
 * offers a labeled Queue (the way to play it alongside music), plus mark
 * listened/unlistened, keep, and move to the library; every row can be deleted.
 *
 * Parameters:
 *   ep (PodcastEpisode) — the episode
 *
 * Returns:
 *   string — HTML for one .list-item row
 *
 * Example:
 *   body += renderPodcastEpisodeRow(episode);
 */
export function renderPodcastEpisodeRow(
  ep: PodcastEpisode,
  writable = true,
  saved = false,
): string {
  const id = escapeHtml(ep.ID);
  const sub = [
    podcastDurationText(ep),
    formatPodcastDate(ep.Published),
    formatPodcastSize(ep.Length),
  ].filter(Boolean).join(" · ");

  const buttons: string[] = [];
  if (!writable) {
    // A remote listener can only queue what the server has already downloaded.
    if (ep.Status !== "new") {
      buttons.push(
        `<button class="podcast-ep-btn podcast-queue-btn" title="Add to the play queue" data-podcast-queue="${id}">⊕ Queue</button>`,
      );
      buttons.push(
        saved
          ? `<span class="lib-status ok">✓ saved</span>`
          : `<button class="podcast-ep-btn" title="Keep a copy in this browser" data-podcast-save="${id}">⬇ Save</button>`,
      );
    }
  } else if (ep.Status === "new") {
    buttons.push(
      `<button class="podcast-ep-btn podcast-download-btn" title="Download this episode" data-podcast-download="${id}">⬇ Download</button>`,
    );
  } else {
    buttons.push(
      `<button class="podcast-ep-btn podcast-queue-btn" title="Add to the play queue" data-podcast-queue="${id}">⊕ Queue</button>`,
    );
    buttons.push(
      ep.Status === "listened"
        ? `<button class="podcast-ep-btn" title="Mark unlistened" data-podcast-unlisten="${id}">↺</button>`
        : `<button class="podcast-ep-btn" title="Mark listened" data-podcast-listen="${id}">✓</button>`,
    );
    buttons.push(
      `<button class="podcast-ep-btn${ep.Keep ? " podcast-keep-on" : ""}" ` +
        `title="${ep.Keep ? "Un-keep" : "Keep (exempt from cleanup)"}" ` +
        `data-podcast-keep="${id}">${ep.Keep ? "★" : "☆"}</button>`,
    );
    buttons.push(
      `<button class="podcast-ep-btn" title="Move to the music library" data-podcast-migrate="${id}">⇪</button>`,
    );
  }
  if (writable) {
    buttons.push(
      `<button class="podcast-ep-remove-btn" title="Delete" data-podcast-delete="${id}">✕</button>`,
    );
  }

  return `<div class="list-item">` +
    `<div class="list-item-main">` +
    `<div class="list-item-title">${escapeHtml(ep.Title || "(untitled)")}</div>` +
    (sub ? `<div class="list-item-sub">${escapeHtml(sub)}</div>` : "") +
    `</div>` +
    buttons.join("") +
    `</div>`;
}

/** PodcastAction names what a click on an episode row's button did. */
export type PodcastAction =
  | "download"
  | "queue"
  | "listen"
  | "unlisten"
  | "keep"
  | "migrate"
  | "delete";

/** podcastActionMessage words what an action just did to an episode, for the
 * status line, so a click is always answered even when the list redraws.
 *
 * Parameters:
 *   action (PodcastAction)  — what was done
 *   ep     (PodcastEpisode) — the episode after the action (Keep as it now is)
 *
 * Returns:
 *   string — for example "Downloaded “Veto Corleone” (7.9 MB) — it is now under Downloaded"
 *
 * Example:
 *   this._setCatchUpStatus(podcastActionMessage("download", ep), "ok");
 */
export function podcastActionMessage(
  action: PodcastAction,
  ep: PodcastEpisode,
): string {
  const t = `“${ep.Title}”`;
  switch (action) {
    case "download": {
      const size = ep.Length > 0 ? ` (${formatPodcastSize(ep.Length)})` : "";
      return `Downloaded ${t}${size} — it is now under Downloaded`;
    }
    case "queue":
      return `Added ${t} to the queue`;
    case "listen":
      return `Marked ${t} listened`;
    case "unlisten":
      return `Marked ${t} unlistened`;
    case "keep":
      return ep.Keep ? `Keeping ${t}` : `No longer keeping ${t}`;
    case "migrate":
      return `Moved ${t} into the library`;
    case "delete":
      return `Deleted ${t}`;
  }
}

/** groupPodcastEpisodes sorts a show's episodes into the groups the episode
 * view shows, playable ones first: Downloaded, then New, then Listened. Empty
 * groups are dropped and the order within a group is kept.
 *
 * Parameters:
 *   episodes (PodcastEpisode[]) — a show's episodes, newest first
 *
 * Returns:
 *   Array<{ title: string; items: PodcastEpisode[] }> — the non-empty groups
 *
 * Example:
 *   groupPodcastEpisodes(episodes).map((g) => g.title); // ["Downloaded", "New"]
 */
export function groupPodcastEpisodes(
  episodes: PodcastEpisode[],
): Array<{ title: string; items: PodcastEpisode[] }> {
  return [
    { title: "Downloaded", items: episodes.filter((e) => e.Status === "downloaded") },
    { title: "New", items: episodes.filter((e) => e.Status === "new") },
    { title: "Listened", items: episodes.filter((e) => e.Status === "listened") },
  ].filter((g) => g.items.length > 0);
}

/** catchUpLabel words what the catch-up slider is set to: the number of
 * newest episodes and the date of the oldest one that reaches.
 *
 * Parameters:
 *   published (string[]) — episodes' Published timestamps, newest first
 *   k         (number)   — the slider position, 1-based
 *   timeZone  (string)   — see formatPodcastDate
 *
 * Returns:
 *   string — for example "Newest 12 · back to 2026-11-03"
 *
 * Example:
 *   catchUpLabel(dates, 12); // "Newest 12 · back to 2026-11-03"
 */
export function catchUpLabel(
  published: string[],
  k: number,
  timeZone?: string,
): string {
  return `Newest ${k} · back to ${formatPodcastDate(published[k - 1] ?? "", timeZone)}`;
}

/** renderPodcastCatchUp renders the "download the newest N episodes" panel
 * shown above a show's episode list: a slider from 1 to podcastCatchUpMax
 * (starting at 3, the sync's own default) whose position is worded as a count
 * and the date it reaches back to, a Download now button and a status line.
 * The slider carries the episodes' dates in data-dates so the date at its
 * position can be sent to the server as "since".
 *
 * Parameters:
 *   published (string[]) — Published timestamps of the show's episodes that have one, newest first
 *   timeZone  (string)   — see formatPodcastDate
 *
 * Returns:
 *   string — HTML, or "" when there are no dated episodes
 *
 * Example:
 *   this._setListContent(backBar + renderPodcastCatchUp(dates) + body);
 */
export function renderPodcastCatchUp(
  published: string[],
  timeZone?: string,
): string {
  const max = podcastCatchUpMax(published.length);
  if (max < 1) return "";
  const dates = published.slice(0, max);
  const start = Math.min(3, max);
  return `<div class="podcast-catchup">` +
    `<span class="podcast-catchup-label">${catchUpLabel(dates, start, timeZone)}</span>` +
    `<input type="range" class="podcast-catchup-slider" min="1" max="${max}" value="${start}" ` +
    `data-dates="${dates.join(",")}" />` +
    `<button class="lib-btn podcast-catchup-btn">Download now</button>` +
    `<span class="lib-status podcast-catchup-status"></span>` +
    `</div>`;
}

// ---------------------------------------------------------------------------
// Shadow DOM template
// ---------------------------------------------------------------------------

const STYLES = `
:host {
  --text: #1a1a1a;
  --page: #f8f8f8;
  --border: #ccc;
  --surface: #fff;
  --text-soft: #555;
  --strong-bg: #333;
  --strong-text: #fff;
  --strong-hover: #555;
  --rule: #ddd;
  --hover: #f0f0f0;
  --ok-text: #1e6b36;
  --text-dim: #888;
  --surface-alt: #fafafa;
  --warn-bg: #fff3cd;
  --warn-line: #e0c36a;
  --ok-bg: #e6f4ea;
  --error-bg: #fdecea;
  --error-text: #c0392b;
  --strong-line: #333;
  --rule-soft: #e8e8e8;
  --accent-text: #1a73e8;
  --accent-line: #4a90d9;
  --rule-faint: #f0f0f0;
  --text-label: #666;
  --accent-bg: #e8f0fe;
  --text-ghost: #aaa;
  --danger-bg: #fde8e8;
  --danger-line: #e74c3c;
  --danger: #e74c3c;
  --accent: #4a90d9;
  --text-off: #ccc;
  --muted-bg: #f5f5f5;
  --text-faint: #999;
  --on-bg: #e8f5e9;
  --on-text: #2e7d32;
  --on-line: #a5d6a7;
  --rule-bar: #e0e0e0;
  --pressed: #e8e8e8;
  --ok-bright: #27ae60;
  --accent-hover: #f0f6ff;
  --keep-bg: #fff8e1;
  --keep-line: #f9a825;
  --keep-text: #f9a825;
  color-scheme: light;
  display: block;
  font-family: system-ui, sans-serif;
  font-size: 14px;
  color: var(--text);
  background: var(--page);
  border: 1px solid var(--border);
  border-radius: 6px;
  overflow: hidden;
  max-width: 680px;
}

:host(.dark) {
  --text: #e6e6e6;
  --page: #1c1c1c;
  --border: #4a4a4a;
  --surface: #242424;
  --text-soft: #bbbbbb;
  --strong-bg: #dddddd;
  --strong-text: #111111;
  --strong-hover: #bbbbbb;
  --rule: #3a3a3a;
  --hover: #303030;
  --ok-text: #81c995;
  --text-dim: #999999;
  --surface-alt: #2a2a2a;
  --warn-bg: #42370f;
  --warn-line: #7a6a2a;
  --ok-bg: #1d3a27;
  --error-bg: #4a2323;
  --error-text: #f28b82;
  --strong-line: #dddddd;
  --rule-soft: #333333;
  --accent-text: #8ab4f8;
  --accent-line: #6ea8ee;
  --rule-faint: #303030;
  --text-label: #aaaaaa;
  --accent-bg: #22344f;
  --text-ghost: #808080;
  --danger-bg: #4a2323;
  --danger-line: #c0564b;
  --danger: #f28b82;
  --accent: #6ea8ee;
  --text-off: #555555;
  --muted-bg: #2c2c2c;
  --text-faint: #888888;
  --on-bg: #1d3a27;
  --on-text: #81c995;
  --on-line: #3f6b45;
  --rule-bar: #383838;
  --pressed: #3a3a3a;
  --ok-bright: #57c785;
  --accent-hover: #1f2b3d;
  --keep-bg: #42370f;
  --keep-line: #b98a1a;
  --keep-text: #fbc02d;
  color-scheme: dark;
}

/* ---- header bar ---- */
.header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  background: #222;
  color: #eee;
}
.header-actions { display: flex; gap: 6px; margin-left: auto; }
.header-title { font-weight: 600; font-size: 15px; }
.header-version { font-weight: 400; font-size: 11px; opacity: 0.7; }
.shutdown-btn, .theme-btn {
  padding: 4px 10px;
  border: 1px solid #555;
  border-radius: 4px;
  background: transparent;
  color: #eee;
  cursor: pointer;
  font-size: 13px;
}
.theme-btn:hover { background: #444; }
.shutdown-btn:hover { background: #c0392b; border-color: #c0392b; }

/* ---- overlay screens (offline / init) ---- */
.screen {
  padding: 32px 24px;
  text-align: center;
  background: var(--surface);
}
.screen h2 { margin: 0 0 12px; font-size: 18px; }
.screen p  { margin: 0 0 16px; color: var(--text-soft); font-size: 13px; }
.screen-btn {
  padding: 8px 20px;
  border: none;
  border-radius: 4px;
  background: var(--strong-bg);
  color: var(--strong-text);
  cursor: pointer;
  font-size: 14px;
}
.screen-btn:hover { background: var(--strong-hover); }
.screen-btn + .screen-btn { margin-left: 8px; }

/* ---- curation view (audiobox/DS-0005): takes the whole page ---- */
:host(.curating) { max-width: none; }
:host(.curating) .browse-panel,
:host(.curating) .now-playing,
:host(.curating) .queue-panel,
:host(.curating) .library-panel { display: none; }
.curation[hidden] { display: none; }
.curation { display: flex; flex-direction: column; min-height: 70vh; max-height: 100vh; background: var(--surface); }
.curation-header { display: flex; align-items: center; justify-content: space-between; padding: 8px 12px; border-bottom: 1px solid var(--rule); }
.curation-heading { font-weight: 600; }
.curation-body { flex: 1 1 auto; overflow: auto; padding: 10px; }
.curation-bar { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; padding: 6px 12px; border-top: 1px solid var(--border); background: var(--hover); }
.curation-seekrow { flex: 1 1 100%; display: flex; align-items: center; gap: 8px; }
.curation-seek { flex: 1; cursor: pointer; }
.curation-time { font-size: 12px; font-variant-numeric: tabular-nums; min-width: 6.5em; }
.curate-length { font-size: 11px; font-weight: 600; color: var(--ok-text); }
.curation-title { flex: 1 1 auto; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.curate-head { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; flex-wrap: wrap; }
.curate-title { font-weight: 600; }
.curate-table-wrap { overflow-x: auto; margin: 8px 0; }
.curate-table { border-collapse: collapse; width: 100%; font-size: 13px; }
.curate-table th, .curate-table td { border: 1px solid var(--rule); padding: 4px 8px; vertical-align: top; text-align: left; }
.curate-play { padding: 1px 6px; margin-right: 4px; }
.curate-absent { color: var(--text-dim); font-style: italic; }
.curate-choices { display: flex; gap: 16px; flex-wrap: wrap; margin: 8px 0; }
.curate-choice { cursor: pointer; }
.curate-plan { margin: 8px 0; padding: 8px; border: 1px solid var(--rule); border-radius: 4px; background: var(--surface-alt); }
.curate-warn { margin: 4px 0; padding: 4px 8px; background: var(--warn-bg); border: 1px solid var(--warn-line); border-radius: 4px; }
.curate-message { margin: 4px 0 8px; padding: 4px 8px; border-radius: 4px; }
.curate-message.ok { background: var(--ok-bg); color: var(--ok-text); }
.curate-message.error { background: var(--error-bg); color: var(--error-text); }
@media (max-width: 520px) { .curate-table th, .curate-table td { padding: 3px 4px; } }

/* ---- browse panel ---- */
.browse-panel { padding: 10px; border-bottom: 1px solid var(--rule); }
.tabs { display: flex; flex-wrap: wrap; gap: 4px; margin-bottom: 8px; }
.tab {
  padding: 5px 12px; border: 1px solid var(--border); border-radius: 4px;
  background: var(--surface); cursor: pointer; font-size: 13px;
}
.tab.active { background: var(--strong-bg); color: var(--strong-text); border-color: var(--strong-line); }
.search-bar { display: flex; gap: 6px; }
.search-bar input {
  flex: 1; padding: 5px 8px; border: 1px solid var(--border);
  border-radius: 4px; font-size: 13px;
}
.search-bar button {
  padding: 5px 10px; border: 1px solid var(--border); border-radius: 4px;
  background: var(--surface); cursor: pointer; font-size: 13px;
}
.list-panel {
  margin-top: 8px; max-height: 200px; overflow-y: auto;
  border: 1px solid var(--rule-soft); border-radius: 4px; background: var(--surface);
}
.list-panel.podcast-view { max-height: 420px; }
.podcast-queue-btn { font-weight: 600; color: var(--accent-text); border-color: var(--accent-line); }
.list-item {
  padding: 6px 10px; cursor: pointer; border-bottom: 1px solid var(--rule-faint);
  display: flex; align-items: center; gap: 6px;
}
.list-item:hover { background: var(--hover); }
.list-item:last-child { border-bottom: none; }
.list-item-main { flex: 1; min-width: 0; }
.list-item-title {
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-size: 13px;
}
.list-item-sub {
  font-size: 11px; color: var(--text-dim); white-space: nowrap;
  overflow: hidden; text-overflow: ellipsis; margin-top: 1px;
}
.row-add-btn, .podcast-ep-btn {
  flex-shrink: 0; padding: 2px 6px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--surface); color: var(--text-label);
  cursor: pointer; font-size: 14px; line-height: 1.2;
  display: inline-block; text-decoration: none; box-sizing: border-box;
}
.row-add-btn:hover, .podcast-ep-btn:hover { background: var(--accent-bg); border-color: var(--accent-line); color: var(--accent-text); }
.row-remove-btn, .podcast-ep-remove-btn {
  flex-shrink: 0; padding: 2px 6px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--surface); color: var(--text-ghost);
  cursor: pointer; font-size: 14px; line-height: 1.2;
}
.row-remove-btn:hover, .podcast-ep-remove-btn:hover { background: var(--danger-bg); border-color: var(--danger-line); color: var(--danger); }
.list-empty { padding: 10px; color: var(--text-dim); text-align: center; font-style: italic; }
.az-bar {
  display: flex; flex-wrap: wrap; gap: 2px; padding: 4px 8px;
  border-bottom: 1px solid var(--rule-soft); background: var(--surface-alt);
  position: sticky; top: 0; z-index: 1;
}
.az-btn {
  flex: 0 0 auto; padding: 1px 4px; min-width: 16px; border: none;
  border-radius: 2px; background: transparent; color: var(--accent);
  cursor: pointer; font-size: 11px; line-height: 1.4;
}
.az-btn:hover { background: var(--accent-bg); }
.az-btn:disabled { color: var(--text-off); cursor: default; }
.az-btn:disabled:hover { background: transparent; }

/* ---- folder tree ---- */
.folder-toggle-btn {
  flex-shrink: 0; padding: 2px 8px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--muted-bg); color: var(--text-faint); cursor: pointer; font-size: 11px;
}
.folder-toggle-btn.on { background: var(--on-bg); color: var(--on-text); border-color: var(--on-line); }
.folder-toggle-btn:hover { opacity: 0.8; }
.folder-child > .list-item-main .list-item-title,
.folder-child > .list-item-main .list-item-sub { padding-left: 18px; }
.folder-child { background: var(--surface-alt); }
.folder-open-btn {
  flex: none; width: 2em; background: none; border: none; color: inherit;
  cursor: pointer; font-size: 14px; padding: 4px 0;
}

/* ---- grouped search results ---- */
.search-group { border-bottom: 1px solid var(--rule-soft); }
.search-group:last-child { border-bottom: none; }
.search-group-header {
  display: flex; align-items: center; gap: 6px;
  padding: 5px 10px; background: var(--hover); border-bottom: 1px solid var(--rule-soft);
}
.search-group-label {
  flex: 1; font-size: 11px; font-weight: 600; text-transform: uppercase; color: var(--text-label);
}

/* ---- drill-down bar ---- */
.drill-back-bar {
  display: flex; align-items: center; gap: 6px; padding: 6px 8px;
  background: var(--hover); border-bottom: 1px solid var(--rule-bar); font-size: 12px;
}
.drill-back-btn {
  padding: 2px 8px; border: 1px solid var(--border); border-radius: 3px;
  background: var(--surface); cursor: pointer; font-size: 12px; flex-shrink: 0;
}
.drill-back-btn:hover { background: var(--pressed); }
.drill-context-label {
  flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-soft);
}
.drill-add-all-btn {
  padding: 2px 8px; border: 1px solid var(--accent-line); border-radius: 3px;
  background: var(--surface); color: var(--accent-text); cursor: pointer; font-size: 12px; flex-shrink: 0;
}
.drill-add-all-btn:hover { background: var(--accent-bg); }

/* ---- now-playing panel ---- */
.now-playing {
  padding: 10px; background: var(--surface); border-bottom: 1px solid var(--rule);
}
.track-title { font-weight: 600; font-size: 15px; }
.track-sub { color: var(--text-soft); font-size: 12px; margin-top: 2px; }
.context-info { font-size: 11px; color: var(--text-dim); margin: 4px 0 6px; }
.controls { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; }
.ctrl-btn {
  padding: 4px 10px; border: 1px solid var(--border); border-radius: 4px;
  background: var(--surface); cursor: pointer; font-size: 16px; line-height: 1;
}
.ctrl-btn:disabled { opacity: 0.4; cursor: default; }
.progress {
  display: flex; align-items: center; gap: 6px;
  margin-bottom: 6px; font-size: 12px; color: var(--text-soft);
}
.seek-bar { flex: 1; cursor: pointer; }
.volume-row { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-soft); }
.volume-bar { width: 80px; cursor: pointer; }

/* ---- queue panel ---- */
.queue-panel { padding: 6px 10px 10px; border-bottom: 1px solid var(--rule); }
.queue-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 4px; }
.queue-title { font-weight: 600; font-size: 12px; text-transform: uppercase; color: var(--text-dim); }
.queue-actions { display: flex; gap: 4px; align-items: center; }
.save-playlist-btn {
  font-size: 11px; padding: 2px 6px; border: 1px solid var(--accent-line);
  border-radius: 3px; background: var(--surface); color: var(--accent-text); cursor: pointer;
}
.save-playlist-btn:disabled { opacity: 0.4; cursor: default; }
.save-playlist-btn:not(:disabled):hover { background: var(--accent-bg); }
.clear-queue-btn {
  font-size: 11px; padding: 2px 6px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--surface); cursor: pointer;
}
.clear-queue-btn:disabled { opacity: 0.4; cursor: default; }
.clear-queue-btn:not(:disabled):hover { background: var(--hover); }
.shuffle-btn {
  font-size: 11px; padding: 2px 6px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--surface); cursor: pointer;
}
.shuffle-btn:disabled { opacity: 0.4; cursor: default; }
.shuffle-btn:not(:disabled):hover { background: var(--hover); }
.toggle-queue-btn {
  font-size: 11px; padding: 2px 6px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--surface); cursor: pointer;
}
.queue-list {
  max-height: 140px; overflow-y: auto;
  border: 1px solid var(--rule-soft); border-radius: 4px; background: var(--surface);
}
.queue-item {
  padding: 5px 10px; cursor: pointer; border-bottom: 1px solid var(--rule-faint);
  font-size: 12px; display: flex; align-items: center; gap: 4px;
}
.queue-item:hover { background: var(--hover); }
.queue-item.current { background: var(--accent-bg); font-weight: 600; }
.queue-item:last-child { border-bottom: none; }
.queue-item-name { flex: 1; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.queue-remove-btn {
  flex-shrink: 0; padding: 0 4px; border: none;
  background: transparent; color: var(--text-ghost); cursor: pointer; font-size: 14px;
}
.queue-remove-btn:hover { color: var(--danger); }

/* ---- library panel ---- */
.library-panel { padding: 8px 10px 10px; }
.library-header {
  display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px;
}
.library-title { font-weight: 600; font-size: 12px; text-transform: uppercase; color: var(--text-dim); }
.toggle-library-btn {
  font-size: 11px; padding: 2px 6px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--surface); cursor: pointer;
}
.library-body { display: flex; flex-wrap: wrap; gap: 10px 16px; align-items: flex-start; }
.library-group { display: flex; flex-direction: column; gap: 6px; min-width: 0; flex: 0 1 150px; }
.library-group:has(.share-url-text) { flex-basis: auto; }
.library-group-title { font-size: 11px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; color: var(--text-label); }
.library-row { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; min-width: 0; }
.library-row .lib-status { overflow-wrap: anywhere; }
.lib-btn {
  padding: 4px 12px; border: 1px solid var(--border); border-radius: 4px;
  background: var(--surface); cursor: pointer; font-size: 12px;
}
.lib-btn:hover { background: var(--hover); }
.lib-btn:disabled { opacity: 0.5; cursor: default; }
.lib-status {
  font-size: 11px; color: var(--text-soft);
}
.lib-status.error { color: var(--error-text); }
.lib-status.ok    { color: var(--ok-bright); }
.tab[hidden], .search-bar[hidden], .library-panel[hidden] { display: none; }
.offline-note { padding: 6px 10px; margin-bottom: 8px; border: 1px solid var(--border); border-radius: 4px; font-size: 13px; color: var(--text-soft); }
.share-url-text { display: block; white-space: nowrap; font-family: monospace; font-size: 11px; color: var(--ok-bright); }
.share-addr-select {
  font-size: 11px; padding: 2px 4px; border: 1px solid var(--border);
  border-radius: 3px; background: var(--surface);
}

/* ---- podcasts ---- */
.podcast-subscribe-row { display: flex; gap: 6px; padding: 8px 10px; }
.podcast-subscribe-label, .podcast-subscribe-url {
  flex: 1; min-width: 0; padding: 4px 6px; border: 1px solid var(--border);
  border-radius: 4px; font-size: 12px;
}
.podcast-subscribe-status { display: block; padding: 0 10px 8px; }
.podcast-row { cursor: pointer; }
.podcast-row:hover { background: var(--accent-hover); }
.podcast-unsubscribe-btn { margin-left: auto; font-size: 12px; }
.podcast-row-open { padding: 0 10px; font-size: 20px; color: var(--accent); }
.podcast-catchup {
  display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 10px;
  /* stays in view while a long episode list scrolls, so its status line is always seen */
  position: sticky; top: 0; z-index: 1; background: var(--surface); border-bottom: 1px solid var(--rule-soft);
}
.podcast-catchup-label { font-size: 13px; }
.podcast-catchup-slider { width: 160px; }
.podcast-ep-btn.podcast-keep-on { background: var(--keep-bg); border-color: var(--keep-line); color: var(--keep-text); }
`;

/** PLAYER_TEMPLATE is the inner HTML injected into the component's shadow root.
 * Exported so tests can parse and assert on the DOM structure without a live component.
 */
export const PLAYER_TEMPLATE = `
<style>${STYLES}</style>

<div class="header">
  <span class="header-title">audiobox <span class="header-version"></span></span>
  <div class="header-actions">
    <button class="theme-btn playlog-btn" title="Playback log (temporary)">Log</button>
    <button class="theme-btn theme-toggle" title="Switch between the light and dark display">☾ Dark</button>
    <button class="shutdown-btn" title="Shut down the audiobox server">⏻ Power Off</button>
  </div>
</div>

<div class="curation" hidden>
  <div class="curation-header">
    <span class="curation-heading">Duplicates</span>
    <button class="lib-btn curation-back-btn">Back to browsing</button>
  </div>
  <div class="curation-body"></div>
  <div class="curation-bar">
    <div class="curation-seekrow">
      <span class="curation-time">0:00 / 0:00</span>
      <input type="range" class="curation-seek" min="0" max="100" value="0" step="0.1" title="Seek: listen through to the end to find a file that is cut short" />
    </div>
    <span class="curation-title">(No track loaded)</span>
    <button class="ctrl-btn curation-play-btn" title="Play or pause">▶</button>
    <button class="ctrl-btn curation-next-btn" title="Next" disabled>⏭</button>
  </div>
</div>

<div class="browse-panel">
  <div class="tabs">
    <button class="tab active" data-tab="albums">Albums</button>
    <button class="tab" data-tab="artists">Artists</button>
    <button class="tab" data-tab="genres">Genres</button>
    <button class="tab" data-tab="titles">Titles</button>
    <button class="tab" data-tab="theater" hidden>Theater</button>
    <button class="tab" data-tab="books" hidden>Books</button>
    <button class="tab" data-tab="folders">Folders</button>
    <button class="tab" data-tab="playlists">Playlists</button>
    <button class="tab" data-tab="podcasts">Podcasts</button>
  </div>
  <div class="search-bar">
    <input type="search" placeholder="Search, or album:Name / artist:Name / title:Name / /regex/"
           title="Plain text searches everywhere. Narrow with album:, artist:, title:, or genre: (quote multi-word values), or use /regex/. On the Albums tab, plain text filters by album or artist name." />
    <button class="search-btn">Search</button>
  </div>
  <div class="list-panel">
    <div class="list-empty">Select a tab to browse</div>
  </div>
</div>

<div class="now-playing">
  <div class="track-title">(No track loaded)</div>
  <div class="track-sub"></div>
  <div class="context-info"></div>
  <div class="controls">
    <button class="ctrl-btn prev-btn" title="Previous">⏮</button>
    <button class="ctrl-btn play-pause-btn" title="Play">▶</button>
    <button class="ctrl-btn next-btn" title="Next">⏭</button>
  </div>
  <div class="progress">
    <span class="current-time">0:00</span>
    <input type="range" class="seek-bar" min="0" max="100" value="0" step="0.1" />
    <span class="total-time">0:00</span>
  </div>
  <div class="volume-row">
    <span>Vol</span>
    <input type="range" class="volume-bar" min="0" max="1" step="0.05" value="1" />
  </div>
  <audio class="audio-el"></audio>
  <div class="playlog-panel" hidden>
    <button class="playlog-copy">Select all</button>
    <button class="playlog-clear">Clear</button>
    <textarea class="playlog-text" readonly rows="14" style="width:100%;font-size:11px"></textarea>
  </div>
</div>

<div class="queue-panel">
  <div class="queue-header">
    <span class="queue-title">Queue</span>
    <div class="queue-actions">
      <button class="save-playlist-btn" disabled>Save as Playlist</button>
      <button class="clear-queue-btn" disabled>Clear</button>
      <button class="shuffle-btn" title="Shuffle remaining tracks" disabled>⇄ Shuffle</button>
      <button class="toggle-queue-btn">Hide</button>
    </div>
  </div>
  <div class="queue-list">
    <div class="list-empty">No tracks queued</div>
  </div>
</div>

<div class="library-panel">
  <div class="library-header">
    <span class="library-title">Library</span>
    <button class="toggle-library-btn">Hide</button>
  </div>
  <div class="library-body">
    <div class="library-group">
      <div class="library-group-title">Collection</div>
      <div class="library-row">
        <button class="lib-btn scan-btn">Scan</button>
        <span class="lib-status scan-status"></span>
      </div>
      <div class="library-row">
        <button class="lib-btn sweep-btn">Sweep</button>
        <span class="lib-status sweep-status"></span>
      </div>
    </div>
    <div class="library-group">
      <div class="library-group-title">Podcasts</div>
      <div class="library-row">
        <button class="lib-btn podcast-sync-btn">Sync Podcasts</button>
        <span class="lib-status podcast-sync-status"></span>
      </div>
      <div class="library-row">
        <button class="lib-btn podcast-sweep-btn">Sweep Podcasts</button>
        <span class="lib-status podcast-sweep-status"></span>
      </div>
    </div>
    <div class="library-group">
      <div class="library-group-title">Playlists</div>
      <div class="library-row">
        <button class="lib-btn import-opml-btn">Import Playlist (OPML)</button>
        <input type="file" class="opml-file-input" accept=".opml,.xml,text/x-opml+xml,application/xml" hidden />
        <span class="lib-status opml-import-status"></span>
      </div>
      <div class="library-row">
        <button class="lib-btn build-playlist-btn">Build Playlist…</button>
        <span class="lib-status build-playlist-status"></span>
      </div>
    </div>
    <div class="library-group">
      <div class="library-group-title">Sharing</div>
      <div class="library-row">
        <button class="lib-btn share-btn">Share</button>
        <span class="lib-status share-status"></span>
      </div>
    </div>
    <div class="library-group">
      <div class="library-group-title">Curate</div>
      <div class="library-row">
        <button class="lib-btn duplicates-btn">Duplicates</button>
        <span class="lib-status duplicates-status"></span>
      </div>
    </div>
  </div>
</div>
`;

// ---------------------------------------------------------------------------
// Remote listener
// ---------------------------------------------------------------------------

/** removeOwnerControls takes out of the player the controls that change
 * something on the server, for a listener the server will refuse.
 *
 * Parameters:
 *   root (ParentNode) — the player's shadow root
 *
 * Example:
 *   if (!status.writable) removeOwnerControls(this.shadowRoot!);
 */
export function removeOwnerControls(root: ParentNode): void {
  const controls = [
    ".scan-btn",
    ".sweep-btn",
    ".podcast-sync-btn",
    ".podcast-sweep-btn",
    ".import-opml-btn",
    ".share-btn",
    ".duplicates-btn",
    ".shutdown-btn",
  ];
  for (const sel of controls) {
    const el = root.querySelector(sel);
    if (!el) continue;
    // A library control goes with its whole row (status line, file input).
    (el.closest(".library-row") ?? el).remove();
  }
  root.querySelectorAll(".library-group").forEach((group) => {
    if (!group.querySelector(".library-row")) group.remove();
  });
}

/** renderPlaylistList draws the Playlists tab: the browser's own playlists,
 * then the server's.
 *
 * Parameters:
 *   server    (PlaylistInfo[]) — playlists saved on the server
 *   local     (PlaylistInfo[]) — playlists kept in this browser
 *   writable  (boolean)        — false for a remote listener, who cannot delete the server's
 *   exportUrl (function)       — the OPML download address of a server playlist
 *   save      (function)       — the Save button for a remote listener's row
 *
 * Returns:
 *   string — HTML
 *
 * Example:
 *   this._setListContent(renderPlaylistList(lists, [], true, (id) => api.opmlExportUrl(id)));
 */
export function renderPlaylistList(
  server: PlaylistInfo[],
  local: PlaylistInfo[],
  writable: boolean,
  exportUrl: (id: string) => string,
  save: (key: string, name: string) => string = () => "",
): string {
  if (server.length === 0 && local.length === 0) {
    return '<div class="list-empty">No saved playlists</div>';
  }
  const row = (pl: PlaylistInfo, note: string, buttons: string) =>
    `<div class="list-item">` +
    `<div class="list-item-main">` +
    `<div class="list-item-title">${escapeHtml(pl.name)}</div>` +
    `<div class="list-item-sub">${pl.trackCount} track${
      pl.trackCount !== 1 ? "s" : ""
    }${note}</div>` +
    `</div>` +
    buttons +
    `</div>`;
  const load = (attr: string, id: string) =>
    `<button class="row-add-btn" title="Load playlist into queue" ${attr}="${
      escapeHtml(id)
    }">▶</button>`;
  const remove = (attr: string, id: string) =>
    `<button class="row-remove-btn" title="Delete playlist" ${attr}="${
      escapeHtml(id)
    }">✕</button>`;

  return local.map((pl) =>
    row(
      pl,
      " · in this browser",
      load("data-local-load", pl.id) + remove("data-local-delete", pl.id) +
        save(`local:${pl.id}`, pl.name),
    )
  ).join("") +
    server.map((pl) =>
      row(
        pl,
        "",
        load("data-playlist-load", pl.id) +
          `<a class="row-add-btn" title="Export as OPML" href="${
            escapeHtml(exportUrl(pl.id))
          }" download="${escapeHtml(pl.name)}.opml">⇩</a>` +
          (writable ? remove("data-playlist-delete", pl.id) : "") +
          save(`playlist:${pl.id}`, pl.name),
      )
    ).join("");
}

/** renderSavedEpisodes draws the Podcasts tab's section for the copies kept
 * in this browser.
 *
 * Parameters:
 *   saved (SavedEpisode[]) — the copies, in the order to show them
 *
 * Returns:
 *   string — HTML, or "" when nothing is saved
 *
 * Example:
 *   html = renderSavedEpisodes(await store.list()) + html;
 */
export function renderSavedEpisodes(saved: SavedEpisode[]): string {
  if (saved.length === 0) return "";
  const size = saved.reduce((sum, r) => sum + r.audio.size, 0);
  const sweepable = saved.some((r) => r.listened);
  const rows = saved.map((r) => {
    const id = escapeHtml(r.id);
    const sub = [
      r.episode.ShowLabel,
      formatPodcastSize(r.audio.size),
      r.listened ? "listened" : "",
    ].filter(Boolean).join(" · ");
    return `<div class="list-item">` +
      `<div class="list-item-main">` +
      `<div class="list-item-title">${escapeHtml(r.episode.Title)}</div>` +
      `<div class="list-item-sub">${escapeHtml(sub)}</div>` +
      `</div>` +
      `<button class="podcast-ep-btn" title="Add to the play queue" data-saved-queue="${id}">⊕ Queue</button>` +
      (r.listened
        ? `<button class="podcast-ep-btn" title="Mark unlistened" data-saved-unlisten="${id}">↺</button>`
        : `<button class="podcast-ep-btn" title="Mark listened" data-saved-listen="${id}">✓</button>`) +
      `<button class="podcast-ep-remove-btn" title="Remove from this browser" data-saved-remove="${id}">✕</button>` +
      `</div>`;
  }).join("");
  return `<div class="search-group">` +
    `<div class="search-group-header">` +
    `<span class="search-group-label">Saved in this browser (${saved.length} · ${
      formatPodcastSize(size)
    })</span>` +
    `<button class="lib-btn" title="Remove the listened copies" data-saved-sweep${
      sweepable ? "" : " disabled"
    }>Sweep</button>` +
    `</div>` +
    rows +
    `</div>`;
}

// ---------------------------------------------------------------------------
// Web Component
// ---------------------------------------------------------------------------

// Deno (no DOM) guard: fall back to a plain class so the module can be
// imported in tests without crashing on `extends HTMLElement`.
function getBaseClass(): typeof HTMLElement {
  if (typeof HTMLElement !== "undefined") return HTMLElement;
  return class {} as unknown as typeof HTMLElement;
}
const _Base = getBaseClass();

/** AudioInfoPlayer is a self-contained web component for browsing and playing an audiobox collection.
 *
 * Attributes:
 *   api-url (string) — base URL of the audiobox server; defaults to "" (same-origin)
 *
 * Usage:
 *   &lt;audiobox-player api-url="http://localhost:8010"&gt;&lt;/audiobox-player&gt;
 *
 * On connect the component checks /api/status. If the service is offline it shows
 * a retry screen. If the collection is not yet initialized it shows a setup screen.
 * Once connected, the component renders a browse panel (Albums / Artists / Titles tabs
 * and a search box), a now-playing panel, a collapsible queue panel, and a library
 * management panel with Scan and Sweep controls.
 */
export class AudioInfoPlayer extends _Base {
  static get observedAttributes(): string[] {
    return ["api-url"];
  }

  private api!: AudioInfoAPI;
  private audioEl!: HTMLAudioElement;
  /** False when the server refuses this listener's changes. */
  private writable = true;
  private browserPlaylists = new BrowserPlaylists(indexedDBBackend());
  /** A remote listener's copy of the next track. */
  private nextTrack = new NextTrack();
  /** A remote listener's saved episodes, and the last list read from them. */
  private episodeStore = new SavedEpisodes(indexedEpisodes());
  private saved = new Map<string, SavedEpisode>();
  /** A remote listener's saved albums and playlists, what was last read of
   * them, and the saves under way or failed. */
  private savedLists = new SavedLists(
    indexedStore<SavedList>("saved"),
    indexedStore<SavedTrack>("tracks"),
  );
  private offlineLists: SavedList[] = [];
  private offlineAudio = new Map<string, Blob>();
  private saving = new Map<string, string>();
  private saveFailed = new Set<string>();
  private saveError = "";
  private sweptSaved = false;
  /** True while the server is out of reach, for a listener on another device. */
  private offline = false;
  /** The address of the saved copy now in the player. */
  private savedUrl = "";
  private queue: QueueTrack[] = [];
  private currentIndex = -1;
  /** True once playback has actually started (play() called) for the
   * current queue — as opposed to merely being primed/selected. Building a
   * queue primes currentIndex to 0 without playing anything, so shuffle
   * treats that as "nothing played yet" and reshuffles the whole queue
   * rather than pinning whatever happens to be at index 0. Reset whenever
   * a fresh queue starts (see _addToQueue's wasEmpty branch).
   */
  private hasPlaybackStarted = false;
  private drilldownTracks: AudioInfo[] = [];
  private drilldownLabel = "";
  private currentBrowseTab = "albums";
  private folderCache: FolderEntry[] | null = null;
  private folderOpen = readOpenFolders();
  private folderEnabled = new Map<string, boolean>();
  private searchResultsMap = new Map<string, AudioInfo>();
  private searchGroups = new Map<string, AudioInfo[]>();
  /** Albums in the current Albums-tab search result, for Add All. */
  private searchAlbums: AlbumEntry[] = [];
  private queueVisible = true;
  private libraryVisible = true;
  private seekDragging = false;
  private scanPollTimer = 0;
  private sweepPollTimer = 0;
  private podcastSyncPollTimer = 0;
  private podcastSweepPollTimer = 0;
  private podcastDownloadPollTimer = 0;
  private podcastEpisodesMap = new Map<string, PodcastEpisode>();
  private podcastDrilldownLabel = "";
  /** The open show's label in subscriptions.md; empty when it has no subscription. */
  private podcastDrilldownSubLabel = "";
  /** The open curation view's controller; undefined when the view is closed. */
  private curation?: CurationController;
  /** Where the file last played from the curation view sits in the queue; -1 for none. */
  private auditionIndex = -1;
  private auditionId = "";
  private curationSeeking = false;
  /** TEMPORARY: see audiobox_playlog.ts. */
  private playLog!: PlayLog;
  /** The lock screen and notification controls. */
  private media: MediaControls;

  constructor() {
    super();
    const shadow = this.attachShadow({ mode: "open" });
    shadow.innerHTML = PLAYER_TEMPLATE;
    this.api = new AudioInfoAPI(this.getAttribute("api-url") ?? "");
    this.audioEl = shadow.querySelector<HTMLAudioElement>(".audio-el")!;
    const audio = this.audioEl;
    this.media = new MediaControls({
      get duration() {
        return audio.duration;
      },
      get position() {
        return audio.currentTime;
      },
      get rate() {
        return audio.playbackRate;
      },
      play: () => {
        audio.play().catch((e) => this.playLog.add(`play() refused: ${e}`));
      },
      pause: () => audio.pause(),
      previous: () => this.qs<HTMLButtonElement>(".prev-btn").click(),
      next: () => this.qs<HTMLButtonElement>(".next-btn").click(),
      seek: (seconds) => {
        audio.currentTime = seconds;
      },
    });
    this.qs(".theme-toggle").addEventListener("click", () => {
      const theme = nextTheme(readTheme());
      saveTheme(theme);
      this._applyTheme(theme);
    });
    this._bindControls();
    this._bindAudio();
    this._bindPlayLog(); // TEMPORARY
  }

  attributeChangedCallback(
    name: string,
    _old: string | null,
    val: string | null,
  ): void {
    if (name === "api-url") {
      this.api = new AudioInfoAPI(val ?? "");
    }
  }

  connectedCallback(): void {
    // A listener's network can go and come while the player is open. The
    // server is asked, since a network with no internet may still reach it.
    if (!isOwnerHost(location.hostname)) {
      globalThis.addEventListener("offline", () => {
        if (!this.offline) this._checkStatus();
      });
      globalThis.addEventListener("online", () => {
        if (!this.offline) return;
        this._checkStatus();
        // The server is not always reachable as soon as the network is.
        setTimeout(() => {
          if (this.offline) this._checkStatus();
        }, 5000);
      });
    }
    this._applyTheme(readTheme());
    this._checkStatus();
  }

  private get shadow(): ShadowRoot {
    return this.shadowRoot!;
  }

  private qs<T extends Element>(sel: string): T {
    return this.shadow.querySelector<T>(sel)!;
  }

  // ---- light and dark display ----------------------------------------------

  private _applyTheme(theme: Theme): void {
    this.classList.toggle("dark", theme === "dark");
    document.documentElement.classList.toggle("dark", theme === "dark");
    document.querySelector('meta[name="theme-color"]')?.setAttribute(
      "content",
      theme === "dark" ? "#121212" : "#f0f0f0",
    );
    this.qs(".theme-toggle").textContent = themeButtonLabel(theme);
  }

  // ---- startup: status check + init screen --------------------------------

  private async _checkStatus(): Promise<void> {
    try {
      const s: CollectionStatus = await this.api.status();
      this.writable = s.writable !== false;
      this.shadow.querySelector(".offline-note")?.remove();
      this.offline = false;
      applyOfflineView(this.shadow, false);
      this.qs(".header-version").textContent = s.version ? `v${s.version}` : "";
      if (!this.writable) {
        removeOwnerControls(this.shadow);
        await this._readSaved();
      }
      if (!s.initialized) {
        this._showInitScreen();
      } else {
        // Coming back from offline, what is queued stays on show.
        if (this.queue.length === 0) this._initPlayer();
        await this._loadFolderEnabledFromServer();
        if (this.writable) this._initShareStatus();
        this._loadTab(this.currentBrowseTab);
      }
    } catch (e) {
      // A listener on another device may have things saved here to play.
      if (isUnreachable(e) && !isOwnerHost(location.hostname)) {
        await this._goOffline();
      } else {
        this._showOfflineScreen();
      }
    }
  }

  private async _goOffline(): Promise<void> {
    this.offline = true;
    this.writable = false;
    removeOwnerControls(this.shadow);
    applyOfflineView(this.shadow, true);
    if (!["albums", "theater", "books", "playlists", "podcasts"].includes(this.currentBrowseTab)) {
      this.currentBrowseTab = "albums";
    }
    await this._readSaved();
    if (this.queue.length === 0) this._initPlayer();
    if (!this.shadow.querySelector(".offline-note")) {
      this.qs(".browse-panel").insertAdjacentHTML("beforebegin", renderOfflineNote());
      this.shadow.querySelector(".offline-retry-btn")?.addEventListener(
        "click",
        () => this._checkStatus(),
      );
    }
    this._loadTab(this.currentBrowseTab);
  }

  private _showOfflineScreen(): void {
    this._overlayHTML(`
      <div class="screen">
        <h2>Service Offline</h2>
        <p>The audiobox server is not reachable.<br>
           Run <code>audiobox</code> in a terminal to start it.</p>
        <button class="screen-btn retry-btn">Retry</button>
      </div>
    `);
    this.shadow.querySelector(".retry-btn")?.addEventListener("click", () => {
      this._clearOverlay();
      this._checkStatus();
    });
  }

  private _showInitScreen(): void {
    this._overlayHTML(`
      <div class="screen">
        <h2>Welcome to audiobox</h2>
        <p>Your collection has not been set up yet.<br>
           Click Initialize to create the standard ~/Audio directory layout.</p>
        <button class="screen-btn init-btn">Initialize Collection</button>
      </div>
    `);
    this.shadow.querySelector(".init-btn")?.addEventListener(
      "click",
      async () => {
        const btn = this.shadow.querySelector<HTMLButtonElement>(".init-btn")!;
        btn.disabled = true;
        btn.textContent = "Initializing…";
        try {
          await this.api.init();
          this._clearOverlay();
          this._initPlayer();
          this._loadTab("albums");
        } catch (e) {
          btn.disabled = false;
          btn.textContent = "Initialize Collection";
          const p = this.shadow.querySelector(".screen p")!;
          p.textContent = `Error: ${String(e)}`;
        }
      },
    );
  }

  private _overlayHTML(html: string): void {
    // Insert overlay after the header, replacing the browse panel temporarily.
    const browsePanel = this.qs<HTMLElement>(".browse-panel");
    let overlay = this.shadow.querySelector<HTMLElement>(".overlay");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.className = "overlay";
      browsePanel.parentNode!.insertBefore(overlay, browsePanel);
    }
    overlay.innerHTML = html;
    browsePanel.style.display = "none";
  }

  private _clearOverlay(): void {
    this.shadow.querySelector(".overlay")?.remove();
    const browsePanel = this.qs<HTMLElement>(".browse-panel");
    browsePanel.style.display = "";
  }

  // ---- player init --------------------------------------------------------

  /** _initPlayer resets the now-playing panel to an idle state. */
  private _initPlayer(): void {
    this.media.track(null);
    this.qs(".track-title").textContent = "(No track loaded)";
    this.qs(".track-sub").textContent = "";
    this.qs(".context-info").textContent = "";
    (this.qs<HTMLInputElement>(".seek-bar")).value = "0";
    this.qs(".current-time").textContent = "0:00";
    this.qs(".total-time").textContent = "0:00";
    this._refreshPlayState(false);
  }

  // ---- data loading -------------------------------------------------------

  private async _loadTab(tab: string): Promise<void> {
    this.currentBrowseTab = tab;
    this.shadow.querySelectorAll<HTMLButtonElement>(".tab").forEach((b) => {
      b.classList.toggle("active", b.dataset.tab === tab);
    });
    this._refreshShelfTabs();
    if (this.offline) {
      await this._loadOfflineTab(tab);
      return;
    }
    this._setListContent('<div class="list-empty">Loading…</div>');
    try {
      const excl = this._getExcludedFolderPaths();
      if (tab === "albums" || tab === "theater" || tab === "books") {
        const shelf = tab === "albums" ? "" : tab;
        const albums = await this.api.listAlbums(excl, shelf);
        this._renderAlbumList(
          albums,
          false,
          this._savedSection(shelf ? `album:${shelf}` : "album"),
        );
      } else if (tab === "folders") {
        const folders = await this.api.listFolders();
        this.folderCache = folders;
        this._renderFolderList(folders);
      } else if (tab === "playlists") {
        const lists = await this.api.listPlaylists();
        // A browser that refuses storage still shows the server's playlists.
        const local = this.writable
          ? []
          : await this.browserPlaylists.list().catch((e) => {
            console.warn("list browser playlists:", e);
            return [];
          });
        this._setListContent(
          this._savedSection("playlist") + renderPlaylistList(
            lists,
            local,
            this.writable,
            (id) => this.api.opmlExportUrl(id),
            this.writable ? undefined : (key, name) => this._saveButton(key, name),
          ),
        );
      } else if (tab === "podcasts") {
        await this._loadPodcastsTab();
      } else {
        const items = tab === "artists"
          ? await this.api.listArtists(excl)
          : tab === "genres"
          ? await this.api.listGenres(excl)
          : await this.api.listTitles(excl);
        this._renderStringList(items, tab);
      }
    } catch (e) {
      // The server has gone since the player started.
      if (isUnreachable(e) && !this.writable) {
        await this._goOffline();
        return;
      }
      this._setListContent(`<div class="list-empty">${this._escHtml(String(e))}</div>`);
    }
  }

  /** _refreshShelfTabs shows the Theater and Books tabs only when they have
   * something to list: albums on the server that are not switched off in
   * Folders, or, with no server, albums saved in this browser. */
  private async _refreshShelfTabs(): Promise<void> {
    for (const shelf of ["theater", "books"] as const) {
      const btn = this.shadow.querySelector(`.tab[data-tab="${shelf}"]`);
      try {
        const any = this.offline
          ? this.offlineLists.some((l) => l.kind === "album" && shelfOf(l.id.slice("album:".length)) === shelf)
          : (await this.api.listAlbums(this._getExcludedFolderPaths(), shelf)).length > 0;
        btn?.toggleAttribute("hidden", !any);
      } catch (e) {
        // The tab being loaded reports a server that has gone.
        console.warn(`list ${shelf}:`, e);
      }
    }
  }

  /** _loadOfflineTab lists what a tab has saved in this browser. */
  private async _loadOfflineTab(tab: string): Promise<void> {
    await this._readSaved();
    this._refreshShelfTabs();
    let playable: PlaylistInfo[] = [];
    if (tab === "playlists") {
      // A playlist made here plays when all of its tracks are held, saved as a
      // list or not; one already under "Saved" is not listed twice.
      const saved = new Set(this.offlineLists.map((l) => l.id));
      playable = (await this.browserPlaylists.playable((id) => this.offlineAudio.has(id)).catch((e) => {
        console.warn("list browser playlists:", e);
        return [];
      })).filter((p) => !saved.has(`local:${p.id}`));
    }
    // The listener may have moved on while the browser was read.
    if (tab !== this.currentBrowseTab || !this.offline) return;
    if (tab === "podcasts") {
      this._setPodcastListContent(renderOfflineList(renderSavedEpisodes([...this.saved.values()])));
    } else if (tab === "playlists") {
      this._setListContent(renderOfflineList(
        this._savedSectionBody("playlist"),
        playable.length > 0 ? renderPlaylistList([], playable, false, () => "") : "",
      ));
    } else {
      this._setListContent(renderOfflineList(
        this._savedSectionBody(tab === "theater" || tab === "books" ? `album:${tab}` : "album"),
      ));
    }
  }

  /** _runSearch dispatches a search-box query to the right handler for the
   * currently active browse tab. On the Albums tab it filters the album list
   * itself (_searchAlbumsTab) so a query like an artist's name — with or
   * without an explicit "artist:" prefix — narrows down to that artist's
   * albums while staying in the Albums browsing view (click/add-to-queue
   * still resolve by exact directory, not by tag). The Artists and Titles
   * tabs list matching artists or titles (_searchStringTab). Every other tab
   * keeps the cross-tab grouped-results search.
   */
  private _runSearch(q: string): void {
    const tab = this.currentBrowseTab;
    if (tab === "albums" || tab === "theater" || tab === "books") {
      this._searchAlbumsTab(q);
    } else if (tab === "artists" || tab === "genres" || tab === "titles") {
      this._searchStringTab(tab, q);
    } else {
      this._runGroupedSearch(q);
    }
  }

  /** _searchAlbumsTab filters the Albums browse list down to albums that
   * match the query by album name or artist name — a bare query (no field
   * prefix) is tried against both album: and artist: so that typing e.g.
   * "Shimabukuro" while browsing Albums finds his albums without requiring
   * the user to know the artist: prefix syntax. An explicit field:value
   * query (album:, artist:, title:, ...) is passed through as-is.
   *
   * Matches are resolved to albums by comparing each result track's
   * directory (dirOfContentURL) against each album's exact `dir` — the same
   * directory-based identity used by listAlbumTracks — so a tag/directory
   * mismatch never causes an album to wrongly appear or disappear here.
   */
  private async _searchAlbumsTab(q: string): Promise<void> {
    const trimmed = q.trim();
    if (!trimmed) return;
    this._setListContent('<div class="list-empty">Searching…</div>');
    try {
      let tracks: AudioInfo[];
      if (isFieldScopedQuery(trimmed)) {
        tracks = await this.api.search(trimmed);
      } else {
        const esc = (s: string) =>
          s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
        const [byAlbum, byArtist] = await Promise.all([
          this.api.search(`album:"${esc(trimmed)}"`),
          this.api.search(`artist:"${esc(trimmed)}"`),
        ]);
        tracks = [...byAlbum, ...byArtist];
      }
      if (tracks.length === 0) {
        this._setListContent(
          '<div class="list-empty">No matching albums</div>',
        );
        return;
      }
      const filtered = await this._albumsMatchingTracks(tracks);
      if (filtered.length === 0) {
        this._setListContent(
          '<div class="list-empty">No matching albums</div>',
        );
        return;
      }
      this.searchAlbums = filtered;
      this._renderAlbumList(filtered, true);
    } catch (e) {
      this._setListContent(
        `<div class="list-empty">${this._escHtml(String(e))}</div>`,
      );
    }
  }

  /** _searchStringTab replaces the Artists, Genres or Titles list with the
   * artists, genres or titles matching the query, with an Add All button that queues every
   * matching track. Clicking a row drills down exactly as in the browse list.
   */
  private async _searchStringTab(
    tab: "artists" | "genres" | "titles",
    q: string,
  ): Promise<void> {
    const trimmed = q.trim();
    if (!trimmed) return;
    this._setListContent('<div class="list-empty">Searching…</div>');
    try {
      const tracks = musicOnly(
        await this.api.search(
          scopedSearchQuery(
            tab === "artists" ? "artist" : tab === "genres" ? "genre" : "title",
            trimmed,
          ),
        ),
      );
      const names = searchResultNames(tab, tracks, trimmed);
      if (names.length === 0) {
        this._setListContent(
          `<div class="list-empty">No matching ${tab}</div>`,
        );
        return;
      }
      const shown = new Set(names);
      const matched = tab === "artists"
        ? tracks.filter((t) =>
          (t.ByArtist ?? []).some((a) => shown.has(a.name))
        )
        : tab === "genres"
        ? tracks.filter((t) =>
          splitGenres(t.Genre ?? "").some((g) => shown.has(g))
        )
        : tracks;
      this.searchGroups.set(SEARCH_ALL, matched);
      this.searchAlbums = [];
      this._renderStringList(names, tab, matched.length);
    } catch (e) {
      this._setListContent(
        `<div class="list-empty">${this._escHtml(String(e))}</div>`,
      );
    }
  }

  /** _albumsMatchingTracks resolves a set of tracks (e.g. from a tag-based
   * search) back to the exact AlbumEntry objects they belong to, by matching
   * each track's directory against each album's `dir`. Reused by both
   * _searchAlbumsTab and _drillDownArtistAlbums so "queue this album" always
   * goes through the same exact directory-based resolution as the Albums tab.
   */
  private async _albumsMatchingTracks(
    tracks: AudioInfo[],
  ): Promise<AlbumEntry[]> {
    const matchedDirs = new Set(
      tracks.map((t) => dirOfContentURL(t.ContentURL ?? "")),
    );
    const tab = this.currentBrowseTab;
    const albums = await this.api.listAlbums(
      this._getExcludedFolderPaths(),
      tab === "theater" || tab === "books" ? tab : "",
    );
    return albums.filter((a) => matchedDirs.has(a.dir));
  }

  /** _drillDownArtistAlbums shows the albums an artist appears on (each with
   * its own "add to queue" button) rather than a flat list of their
   * individual tracks, so a whole album can be queued in one click from the
   * Artists tab. Falls back to a flat track drilldown for tracks that can't
   * be resolved to an album directory (e.g. loose singles at the AudioDir
   * root).
   */
  private async _drillDownArtistAlbums(artistName: string): Promise<void> {
    this._setListContent('<div class="list-empty">Loading…</div>');
    try {
      const esc = (s: string) => s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
      const tracks = musicOnly(await this.api.search(`artist:"${esc(artistName)}"`));
      if (tracks.length === 0) {
        this._setListContent('<div class="list-empty">No albums found</div>');
        return;
      }
      const albums = await this._albumsMatchingTracks(tracks);
      if (albums.length === 0) {
        this._showDrilldown(tracks, `Artist: ${artistName}`);
        return;
      }
      this._renderAlbumList(albums);
    } catch (e) {
      this._setListContent(
        `<div class="list-empty">${this._escHtml(String(e))}</div>`,
      );
    }
  }

  private async _runGroupedSearch(q: string): Promise<void> {
    if (!q.trim()) return;
    const trimmed = q.trim();
    this._setListContent('<div class="list-empty">Searching…</div>');
    this.searchResultsMap.clear();
    this.searchGroups.clear();
    try {
      const esc = (s: string) => s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
      const [albumTracks, artistTracks, titleTracks, anyTracks] = await Promise
        .all([
          this.api.search(`album:"${esc(trimmed)}"`),
          this.api.search(`artist:"${esc(trimmed)}"`),
          this.api.search(`title:"${esc(trimmed)}"`),
          this.api.search(trimmed),
        ]);

      // Deduplicate: each track ID appears only in the first group that claims it.
      const seen = new Set<string>();
      const dedup = (tracks: AudioInfo[]): AudioInfo[] => {
        const out: AudioInfo[] = [];
        for (const t of tracks) {
          if (!seen.has(t.ID)) {
            seen.add(t.ID);
            out.push(t);
          }
        }
        return out;
      };
      const groups: Array<{ label: string; tracks: AudioInfo[] }> = [
        { label: "Albums", tracks: dedup(albumTracks) },
        { label: "Artists", tracks: dedup(artistTracks) },
        { label: "Titles", tracks: dedup(titleTracks) },
        { label: "Tracks", tracks: dedup(anyTracks) },
      ].filter((g) => g.tracks.length > 0);

      for (const g of groups) {
        this.searchGroups.set(g.label, g.tracks);
        for (const t of g.tracks) this.searchResultsMap.set(t.ID, t);
      }

      const matchingFolders = this.folderCache
        ? this.folderCache.filter((f) =>
          f.name.toLowerCase().includes(trimmed.toLowerCase()) ||
          f.path.toLowerCase().includes(trimmed.toLowerCase())
        )
        : [];

      if (groups.length === 0 && matchingFolders.length === 0) {
        this._setListContent('<div class="list-empty">No results</div>');
        return;
      }
      const html = [
        ...groups.map((g) => this._renderSearchGroup(g.label, g.tracks)),
        ...(matchingFolders.length > 0
          ? [this._renderFolderSearchGroup(matchingFolders)]
          : []),
      ].join("");
      this._setListContent(html);
    } catch (e) {
      this._setListContent(
        `<div class="list-empty">${this._escHtml(String(e))}</div>`,
      );
    }
  }

  private _renderSearchGroup(label: string, tracks: AudioInfo[]): string {
    const header = `<div class="search-group-header">` +
      `<span class="search-group-label">${
        this._escHtml(label)
      } (${tracks.length})</span>` +
      `<button class="drill-add-all-btn" title="Add all to queue" data-group-label="${
        this._escAttr(label)
      }">⊕ Add All</button>` +
      `</div>`;
    const items = tracks.map((t) => {
      const sub = [formatArtists(t.ByArtist), t.InAlbum].filter(Boolean).join(
        " · ",
      );
      return (
        `<div class="list-item">` +
        `<div class="list-item-main">` +
        `<div class="list-item-title">${
          this._escHtml(t.Name || "(untitled)")
        }</div>` +
        (sub ? `<div class="list-item-sub">${this._escHtml(sub)}</div>` : "") +
        `</div>` +
        `<button class="row-add-btn" title="Add to queue" data-search-track-id="${
          this._escAttr(t.ID)
        }">⊕</button>` +
        `<button class="row-remove-btn" title="Remove from queue" data-remove-track-id="${
          this._escAttr(t.ID)
        }">⊖</button>` +
        `</div>`
      );
    }).join("");
    return `<div class="search-group">${header}${items}</div>`;
  }

  private _renderFolderSearchGroup(folders: FolderEntry[]): string {
    const header = `<div class="search-group-header">` +
      `<span class="search-group-label">Folders (${folders.length})</span>` +
      `</div>`;
    const items = folders.map((f) =>
      `<div class="list-item">` +
      `<div class="list-item-main">` +
      `<div class="list-item-title">${this._escHtml(f.name)}</div>` +
      `<div class="list-item-sub">${
        this._escHtml(f.path)
      } · ${f.trackCount} track${f.trackCount !== 1 ? "s" : ""}</div>` +
      `</div>` +
      `<button class="row-add-btn" title="Add to queue" data-add-tab="folders" data-add-item="${
        this._escAttr(f.path)
      }">⊕</button>` +
      `</div>`
    ).join("");
    return `<div class="search-group">${header}${items}</div>`;
  }

  // ---- list rendering -----------------------------------------------------

  private _setListContent(html: string): void {
    const panel = this.qs(".list-panel");
    panel.classList.remove("podcast-view"); // podcast views opt back in
    panel.innerHTML = html;
  }

  /** _setPodcastListContent is _setListContent for the Podcasts tab and a
   * show's episodes, which get a taller panel so more than two rows show
   * below the sticky catch-up bar.
   */
  private _setPodcastListContent(html: string): void {
    this._setListContent(html);
    this.qs(".list-panel").classList.add("podcast-view");
  }

  /** _renderAlbumList renders the albums browse list. data-browse-item is set to the
   * album's directory (Album.dir) rather than its name, so drilling down or adding to
   * queue resolves tracks by exact directory (listAlbumTracks) instead of a tag-based
   * search — this avoids mixing tracks from a similarly-named sibling album (e.g.
   * "Travel" vs "Travels with Jack") or missing tracks whose tags disagree with the
   * directory-derived name. The visible text shows displayName; data-browse-label
   * carries it through so the drilldown header reads correctly.
   */
  private _renderAlbumList(albums: AlbumEntry[], addAll = false, head = ""): void {
    if (albums.length === 0) {
      this._setListContent(head + '<div class="list-empty">No items found</div>');
      return;
    }
    const jumpBar = renderJumpBar(
      new Set(albums.flatMap((a) => jumpLetters(a.displayName))),
    );
    this._setListContent(
      head + (addAll ? addAllBar(albums.length, true) : "") + jumpBar +
        albums
          .map(
            (a) =>
              `<div class="list-item" ${
                jumpAttrs(a.displayName)
              } data-browse-tab="albums" data-browse-item="${
                this._escAttr(a.dir)
              }" data-browse-label="${this._escAttr(a.displayName)}">` +
              `<div class="list-item-main"><div class="list-item-title">${
                this._escHtml(a.displayName)
              }</div></div>` +
              `<button class="row-add-btn" title="Add to queue" data-add-tab="albums" data-add-item="${
                this._escAttr(a.dir)
              }">⊕</button>` +
              (this.writable ? "" : this._saveButton(`album:${a.dir}`, a.displayName)) +
              `</div>`,
          )
          .join(""),
    );
  }

  private _renderStringList(
    items: string[],
    tab: string,
    addAllCount?: number,
  ): void {
    if (items.length === 0) {
      this._setListContent('<div class="list-empty">No items found</div>');
      return;
    }
    const jumpBar = renderJumpBar(
      new Set(items.flatMap((item) => jumpLetters(item))),
    );
    this._setListContent(
      (addAllCount === undefined ? "" : addAllBar(addAllCount, false)) +
        jumpBar +
        items
          .map(
            (item) =>
              `<div class="list-item" ${jumpAttrs(item)} data-browse-tab="${
                this._escAttr(tab)
              }" data-browse-item="${this._escAttr(item)}">` +
              `<div class="list-item-main"><div class="list-item-title">${
                this._escHtml(item)
              }</div></div>` +
              `<button class="row-add-btn" title="Add to queue" data-add-tab="${
                this._escAttr(tab)
              }" data-add-item="${this._escAttr(item)}">⊕</button>` +
              `</div>`,
          )
          .join(""),
    );
  }

  /** _renderFolderList renders the full folder tree as a single flat,
   * indented list — one row per directory at every depth (not just the top
   * two levels) — so a folder nested arbitrarily deep can still be selected,
   * toggled, or drilled into directly. See buildFolderTree.
   */
  private _renderFolderList(folders: FolderEntry[]): void {
    if (folders.length === 0) {
      this._setListContent('<div class="list-empty">No folders found</div>');
      return;
    }

    const tree = buildFolderTree(folders).sort((a, b) =>
      a.path.localeCompare(b.path)
    );

    let html = "";
    for (const node of shownFolders(tree, this.folderOpen)) {
      const selfEnabled = this._isFolderEnabled(node.path);
      const effectiveEnabled = this._isFolderEffectivelyEnabled(node.path);
      const name = this._deslugify(node.name);
      const tCls = selfEnabled ? " on" : "";
      const addDis = effectiveEnabled ? "" : " disabled";
      const rowCls = node.depth > 0 ? " folder-child" : "";
      const indent = node.depth > 0
        ? ` style="margin-left: ${node.depth * 1.25}em"`
        : "";
      // A folder with none under it keeps the button's room, so names line up.
      const isOpen = folderIsOpen(node.path, this.folderOpen);
      const opener = node.hasChildren
        ? `<button class="folder-open-btn"${indent} aria-expanded="${isOpen}" ` +
          `title="${isOpen ? "Hide" : "Show"} sub-folders" data-open-folder="${
            this._escAttr(node.path)
          }">${isOpen ? "▾" : "▸"}</button>`
        : `<span class="folder-open-btn"${indent}></span>`;
      html +=
        `<div class="list-item${rowCls}" data-browse-tab="folders" data-browse-item="${
          this._escAttr(node.path)
        }">` +
        opener +
        `<div class="list-item-main">` +
        `<div class="list-item-title">${this._escHtml(name)}</div>` +
        `<div class="list-item-sub">${node.totalCount} track${
          node.totalCount !== 1 ? "s" : ""
        }` +
        (node.hasChildren ? ` · sub-folders` : "") +
        `</div></div>` +
        `<button class="folder-toggle-btn${tCls}" data-toggle-folder="${
          this._escAttr(node.path)
        }">${selfEnabled ? "ON" : "OFF"}</button>` +
        `<button class="row-add-btn"${addDis} title="Add to queue" data-add-tab="folders" data-add-item="${
          this._escAttr(node.path)
        }">⊕</button>` +
        `</div>`;
    }

    this._setListContent(html);
  }

  /** _loadPodcastsTab fetches subscriptions and synced shows in parallel and
   * renders them in the list panel: the Subscribe form, then one row per
   * podcast (each drills down into that show's episodes). Callable directly
   * (e.g. after adding a subscription) as well as from _loadTab.
   */
  private async _loadPodcastsTab(): Promise<void> {
    try {
      const [subs, shows] = await Promise.all([
        this.api.listPodcastSubscriptions(),
        this.api.listPodcastShows(),
      ]);
      const rows = mergePodcastShows(subs, shows);
      this._setPodcastListContent(
        renderSavedEpisodes([...this.saved.values()]) + renderPodcastsTab(
          rows.length,
          this._renderPodcastRows(rows),
          this.writable ? this._renderPodcastSubscribeForm() : "",
        ),
      );
    } catch (e) {
      if (isUnreachable(e) && !this.writable) {
        await this._goOffline();
        return;
      }
      this._setPodcastListContent(
        renderSavedEpisodes([...this.saved.values()]) +
          `<div class="list-empty">${this._escHtml(String(e))}</div>`,
      );
    }
  }

  private _renderPodcastSubscribeForm(): string {
    return (
      `<div class="search-group-header"><span class="search-group-label">Subscribe</span></div>` +
      `<div class="podcast-subscribe-row">` +
      `<input type="text" class="podcast-subscribe-label" placeholder="Show label" />` +
      `<input type="url" class="podcast-subscribe-url" placeholder="Feed URL" />` +
      `<button class="lib-btn podcast-subscribe-btn">Add</button>` +
      `</div>` +
      `<span class="lib-status podcast-subscribe-status"></span>`
    );
  }

  /** _renderPodcastRows draws one clickable row per podcast; clicking opens
   * its episodes (the data-podcast-show click handler).
   */
  private _renderPodcastRows(rows: PodcastRow[]): string {
    if (rows.length === 0) {
      return this.writable
        ? '<div class="list-empty">No podcasts yet — add a subscription above, then Sync Podcasts (Library panel).</div>'
        : '<div class="list-empty">No podcasts yet</div>';
    }
    return rows.map((r) => {
      const detail = r.synced
        ? `${r.episodeCount} episode${r.episodeCount !== 1 ? "s" : ""}` +
          (r.lastSyncedAt
            ? ` · synced ${this._escHtml(formatPodcastDate(r.lastSyncedAt))}`
            : "")
        : this.writable
        ? "not synced yet — press Sync Podcasts"
        : "not synced yet";
      return `<div class="list-item podcast-row" data-podcast-show="${
        this._escAttr(r.label)
      }" data-podcast-sub="${
        this._escAttr(r.subLabel)
      }" title="${this._escAttr(r.feedURL)}">` +
        `<div class="list-item-main">` +
        `<div class="list-item-title">${this._escHtml(r.label)}</div>` +
        `<div class="list-item-sub">${detail}` +
        (r.lastError ? ` · error: ${this._escHtml(r.lastError)}` : "") +
        `</div></div>` +
        `<span class="podcast-row-open" aria-hidden="true">›</span>` +
        `</div>`;
    }).join("");
  }

  /** _drillDownPodcastShow fetches a show's episodes and renders them
   * grouped by status (New / Downloaded / Listened) in the list panel.
   */
  private async _drillDownPodcastShow(
    label: string,
    subLabel?: string,
  ): Promise<void> {
    // A redraw of the open show passes no subLabel and keeps the one it had.
    if (subLabel !== undefined) this.podcastDrilldownSubLabel = subLabel;
    this._setListContent('<div class="list-empty">Loading…</div>');
    try {
      const episodes = await this.api.listPodcastShowEpisodes(label);
      this._showPodcastEpisodes(label, episodes ?? []);
    } catch (e) {
      this._setListContent(
        `<div class="list-empty">${this._escHtml(String(e))}</div>`,
      );
    }
  }

  private _showPodcastEpisodes(
    label: string,
    episodes: PodcastEpisode[],
  ): void {
    this.podcastDrilldownLabel = label;
    this.podcastEpisodesMap.clear();
    for (const ep of episodes) this.podcastEpisodesMap.set(ep.ID, ep);

    const backBar = renderPodcastBackBar(
      label,
      this.podcastDrilldownSubLabel,
      this.writable,
    );

    const groups = groupPodcastEpisodes(episodes);

    if (groups.length === 0) {
      this._setPodcastListContent(
        backBar +
          (this.writable
            ? '<div class="list-empty">No episodes yet — press Sync Podcasts (Library panel).</div>'
            : '<div class="list-empty">No episodes yet</div>'),
      );
      return;
    }

    const body = groups.map((g) =>
      `<div class="search-group-header"><span class="search-group-label">${g.title} (${g.items.length})</span></div>` +
      g.items.map((ep) => this._renderPodcastEpisodeRow(ep)).join("")
    ).join("");

    const dated = episodes.map((e) => e.Published).filter(Boolean)
      .sort().reverse();
    // The catch-up panel carries the view's status line; a remote listener,
    // who has no panel, gets the line alone.
    const catchUp = this.writable
      ? renderPodcastCatchUp(dated)
      : `<div class="podcast-catchup"><span class="lib-status podcast-catchup-status"></span></div>`;
    this._setPodcastListContent(backBar + catchUp + body);
  }

  private _renderPodcastEpisodeRow(ep: PodcastEpisode): string {
    return renderPodcastEpisodeRow(ep, this.writable, this.saved.has(ep.ID));
  }

  /** _handlePodcastEpisodeAction dispatches a click on one of an episode
   * row's action buttons (identified by which data-podcast-* attribute is
   * present) to the matching API call, then refreshes the current show's
   * episode list so the row reflects the new state. Queueing is the one
   * action that doesn't change episode state server-side, so it skips the
   * refresh.
   */
  private async _handlePodcastEpisodeAction(btn: HTMLElement): Promise<void> {
    const d = btn.dataset;
    const id = d.podcastDownload ?? d.podcastQueue ?? d.podcastListen ??
      d.podcastUnlisten ?? d.podcastKeep ?? d.podcastMigrate ?? d.podcastSave ??
      d.podcastDelete ?? "";
    const before = this.podcastEpisodesMap.get(id);
    if (!before) return;
    const panel = this.qs<HTMLElement>(".list-panel");
    let action: PodcastAction;
    let after: PodcastEpisode = before;
    try {
      if (d.podcastSave !== undefined) {
        await this._saveEpisode(before, btn);
        return;
      } else if (d.podcastDownload !== undefined) {
        action = "download";
        this._setCatchUpStatus(`Downloading “${before.Title}”…`, "");
        btn.setAttribute("disabled", "");
        after = await this.api.downloadPodcastEpisode(id);
      } else if (d.podcastQueue !== undefined) {
        this._addToQueue([podcastEpisodeToTrack(before)]);
        this._setCatchUpStatus(podcastActionMessage("queue", before), "ok");
        return;
      } else if (d.podcastListen !== undefined) {
        action = "listen";
        await this.api.markPodcastEpisodeListened(id);
      } else if (d.podcastUnlisten !== undefined) {
        action = "unlisten";
        await this.api.markPodcastEpisodeUnlistened(id);
      } else if (d.podcastKeep !== undefined) {
        action = "keep";
        after = { ...before, Keep: !before.Keep };
        await this.api.setPodcastEpisodeKeep(id, after.Keep);
      } else if (d.podcastMigrate !== undefined) {
        action = "migrate";
        const dest = prompt(
          "Migrate to which folder under your audio library? (e.g. Classical/Lectures)",
        );
        if (dest === null || !dest.trim()) return;
        await this.api.migratePodcastEpisode(id, dest.trim());
      } else if (d.podcastDelete !== undefined) {
        action = "delete";
        if (!confirm("Delete this episode and its downloaded file?")) return;
        await this.api.deletePodcastEpisode(id);
      } else {
        return;
      }
      // Redraw so the row moves to its new group, but stay where the person
      // was in a long list, and say what happened (the redraw clears the line).
      const scrollTop = panel.scrollTop;
      await this._drillDownPodcastShow(this.podcastDrilldownLabel);
      this.qs<HTMLElement>(".list-panel").scrollTop = scrollTop;
      this._setCatchUpStatus(podcastActionMessage(action, after), "ok");
    } catch (e) {
      console.warn("podcast episode action:", String(e));
      btn.removeAttribute("disabled");
      this._setCatchUpStatus(`Failed: ${String(e)}`, "error");
    }
  }

  // ---- episodes kept in the browser ---------------------------------------

  /** _readSaved rereads the saved copies; a browser that refuses storage has
   * none. */
  private async _readSaved(): Promise<void> {
    try {
      const list = await this.episodeStore.list();
      this.saved = new Map(list.map((r) => [r.id, r]));
    } catch (e) {
      console.warn("list saved episodes:", String(e));
    }
    await this._readSavedLists();
  }

  private async _readSavedLists(): Promise<void> {
    try {
      if (!this.sweptSaved) {
        this.sweptSaved = true;
        await this.savedLists.sweep();
      }
      this.offlineLists = await this.savedLists.list();
      this.offlineAudio = await this.savedLists.audio();
    } catch (e) {
      console.warn("list saved music:", String(e));
    }
  }

  // ---- saved albums and playlists -----------------------------------------

  private _saveButton(key: string, name: string): string {
    const state = this.saving.get(key) ??
      (this.saveFailed.has(key)
        ? "failed"
        : this.offlineLists.some((l) => l.id === key)
        ? "saved"
        : "");
    return renderSaveButton(key, name, state);
  }

  private _savedSectionBody(kind: string): string {
    // "album" is music's saved albums; "album:theater" and "album:books" the others.
    const [of, shelf = ""] = kind.split(":");
    const lists = this.offlineLists.filter((l) =>
      l.kind === of && (of !== "album" || shelfOf(l.id.slice("album:".length)) === shelf)
    );
    const ids = new Set(lists.flatMap((l) => l.tracks.map((t) => t.ID)));
    let size = 0;
    for (const id of ids) size += this.offlineAudio.get(id)?.size ?? 0;
    const error = this.saveError
      ? `<div class="list-empty"><span class="lib-status error">${escapeHtml(this.saveError)}</span></div>`
      : "";
    return error + renderSavedLists(lists, size);
  }

  /** _savedSection heads the Albums or Playlists tab of a remote listener. */
  private _savedSection(kind: string): string {
    if (this.writable) return "";
    return `<div data-offline-section="${kind}">${this._savedSectionBody(kind)}</div>`;
  }

  /** _refreshSaved redraws the Save buttons and the saved list where they
   * are, leaving the rest of what is listed as it is. */
  private _refreshSaved(): void {
    this.shadow.querySelectorAll<HTMLElement>("[data-offline-section]").forEach((el) => {
      el.innerHTML = this._savedSectionBody(el.dataset.offlineSection!);
    });
    this.shadow.querySelectorAll<HTMLElement>("[data-offline-save]").forEach((el) => {
      el.outerHTML = this._saveButton(el.dataset.offlineSave!, el.dataset.offlineName!);
    });
  }

  private async _saveList(key: string, name: string): Promise<void> {
    if (this.saving.has(key)) return;
    this.saving.set(key, "…");
    this.saveFailed.delete(key);
    this.saveError = "";
    this._refreshSaved();
    const at = key.indexOf(":");
    const from = key.slice(0, at), id = key.slice(at + 1);
    try {
      const tracks = from === "album"
        ? await this.api.listAlbumTracks(id)
        : from === "playlist"
        ? await this.api.loadPlaylist(id)
        : await this.browserPlaylists.load(id);
      await this.savedLists.save(
        { id: key, kind: from === "album" ? "album" : "playlist", name, tracks },
        async (t) => {
          const resp = await fetch(this.api.audioUrl(t.ID));
          if (!resp.ok) throw new Error(resp.statusText);
          return resp.blob();
        },
        (done, total) => {
          this.saving.set(key, `${done}/${total}`);
          this._refreshSaved();
        },
      );
    } catch (e) {
      const why = e instanceof DOMException && e.name === "QuotaExceededError"
        ? "there is not enough space in this browser"
        : String(e);
      this.saveFailed.add(key);
      this.saveError = `Could not save “${name}”: ${why}`;
    }
    this.saving.delete(key);
    await this._readSavedLists();
    this._refreshSaved();
    this._prefetchNext(); // a queued copy needs no pre-fetch now
  }

  private async _handleOfflineAction(btn: HTMLElement): Promise<void> {
    const d = btn.dataset;
    if (d.offlineSave !== undefined) {
      await this._saveList(d.offlineSave, d.offlineName ?? "");
    } else if (d.offlineLoad !== undefined) {
      const list = this.offlineLists.find((l) => l.id === d.offlineLoad);
      if (list) this._addToQueue(list.tracks);
    } else if (d.offlineRemove !== undefined) {
      if (!confirm("Remove this from this browser?")) return;
      try {
        await this.savedLists.remove(d.offlineRemove);
      } catch (e) {
        this.saveError = `Could not remove it: ${String(e)}`;
      }
      await this._readSavedLists();
      if (this.offline) await this._loadOfflineTab(this.currentBrowseTab);
      else this._refreshSaved();
    }
  }

  private async _saveEpisode(
    ep: PodcastEpisode,
    btn: HTMLElement,
  ): Promise<void> {
    btn.setAttribute("disabled", "");
    this._setCatchUpStatus(`Saving “${ep.Title}”…`, "");
    try {
      const resp = await fetch(this.api.podcastEpisodeAudioUrl(ep.ID));
      if (!resp.ok) throw new Error(resp.statusText);
      await this.episodeStore.save(ep, await resp.blob());
    } catch (e) {
      btn.removeAttribute("disabled");
      this._setCatchUpStatus(`Could not save “${ep.Title}”: ${String(e)}`, "error");
      return;
    }
    await this._readSaved();
    this._prefetchNext(); // a queued copy needs no pre-fetch now
    // The listener may have left the show while the audio was coming.
    if (btn.isConnected) {
      btn.outerHTML = '<span class="lib-status ok">✓ saved</span>';
    }
    this._setCatchUpStatus(`Saved “${ep.Title}” in this browser`, "ok");
  }

  private async _setSavedListened(id: string, listened: boolean): Promise<void> {
    if (!this.saved.has(id)) return;
    try {
      await this.episodeStore.setListened(id, listened);
    } catch (e) {
      console.warn("mark saved episode:", String(e));
    }
    await this._savedChanged();
  }

  /** _savedChanged rereads the copies and redraws the Podcasts tab if its
   * list of shows is what is on screen. */
  private async _savedChanged(): Promise<void> {
    await this._readSaved();
    if (this.offline) {
      if (this.currentBrowseTab === "podcasts") await this._loadOfflineTab("podcasts");
      return;
    }
    if (
      this.currentBrowseTab === "podcasts" &&
      this.shadow.querySelector("[data-saved-queue], [data-podcast-show]")
    ) {
      await this._loadPodcastsTab();
    }
  }

  private async _handleSavedAction(btn: HTMLElement): Promise<void> {
    const d = btn.dataset;
    try {
      if (d.savedQueue !== undefined) {
        const rec = this.saved.get(d.savedQueue);
        if (rec) this._addToQueue([podcastEpisodeToTrack(rec.episode)]);
      } else if (d.savedListen !== undefined) {
        await this._setSavedListened(d.savedListen, true);
      } else if (d.savedUnlisten !== undefined) {
        await this._setSavedListened(d.savedUnlisten, false);
      } else if (d.savedRemove !== undefined) {
        if (!confirm("Remove this episode from this browser?")) return;
        await this.episodeStore.remove(d.savedRemove);
        await this._savedChanged();
      } else {
        await this.episodeStore.sweep();
        await this._savedChanged();
      }
    } catch (e) {
      console.warn("saved episode:", String(e));
    }
  }

  /** _setCatchUpStatus writes the one status line under the show view's
   * catch-up panel; it is where single-episode and batch downloads report.
   */
  private _setCatchUpStatus(text: string, cls: "" | "ok" | "error"): void {
    const el = this.shadow.querySelector<HTMLElement>(".podcast-catchup-status");
    if (!el) return;
    // Toggle, don't overwrite className: the element is found by its
    // podcast-catchup-status class, and losing it makes every later update a no-op.
    el.classList.remove("ok", "error");
    if (cls) el.classList.add(cls);
    el.textContent = text;
  }

  /** _startPodcastCatchUp starts the server-side download of the current
   * show's newest N episodes (N from the slider), polls its progress into
   * the status line, and reloads the episode list when it finishes so the
   * new ⊕ buttons appear.
   */
  private async _startPodcastCatchUp(): Promise<void> {
    const label = this.podcastDrilldownLabel;
    const slider = this.qs<HTMLInputElement>(".podcast-catchup-slider");
    const btn = this.qs<HTMLButtonElement>(".podcast-catchup-btn");
    // The slider position is "the newest k episodes"; the date of the kth is
    // what the server is told, so the CLI's get-since says the same thing.
    const dates = (slider.dataset.dates ?? "").split(",");
    const since = dates[parseInt(slider.value, 10) - 1];
    btn.disabled = true;
    this._setCatchUpStatus("Starting…", "");
    try {
      await this.api.downloadPodcastShowSince(label, since);
    } catch (e) {
      btn.disabled = false;
      this._setCatchUpStatus(String(e), "error");
      return;
    }
    if (this.podcastDownloadPollTimer) {
      clearInterval(this.podcastDownloadPollTimer);
    }
    this.podcastDownloadPollTimer = setInterval(async () => {
      try {
        const s = await this.api.podcastDownloadStatus();
        if (s.status === "running") {
          this._setCatchUpStatus(
            s.total ? `Downloading ${s.done ?? 0} of ${s.total}…` : "Downloading…",
            "",
          );
          return;
        }
        clearInterval(this.podcastDownloadPollTimer);
        this.podcastDownloadPollTimer = 0;
        let text = "";
        let cls: "ok" | "error" = "ok";
        if (s.status === "error") {
          text = `Error: ${s.error ?? "unknown"}`;
          cls = "error";
        } else {
          const n = s.downloaded ?? 0;
          text = `Downloaded ${n} episode${n !== 1 ? "s" : ""}`;
          if (n === 0 && !s.failed) text = "Already downloaded";
          if (s.failed) {
            text += `; ${s.failed} failed (${s.errors?.[0] ?? "unknown error"})`;
            cls = "error";
          }
        }
        // Only repaint if the user is still looking at that show.
        if (this.podcastDrilldownLabel === label) {
          await this._drillDownPodcastShow(label);
          this._setCatchUpStatus(text, cls);
        }
      } catch (e) {
        console.warn("podcast download poll:", e);
      }
    }, 1000) as unknown as number;
  }

  private async _handleAddPodcastSubscription(): Promise<void> {
    const labelInput = this.qs<HTMLInputElement>(".podcast-subscribe-label");
    const urlInput = this.qs<HTMLInputElement>(".podcast-subscribe-url");
    const status = this.qs<HTMLElement>(".podcast-subscribe-status");
    // Toggle the error class; overwriting className would drop
    // podcast-subscribe-status and the next click could not find this line.
    const setStatus = (text: string, error: boolean) => {
      status.classList.toggle("error", error);
      status.textContent = text;
    };
    const label = labelInput.value.trim();
    const feedURL = urlInput.value.trim();
    if (!label || !feedURL) {
      setStatus("Label and feed URL are both required.", true);
      return;
    }
    setStatus("Adding…", false);
    try {
      await this.api.addPodcastSubscription(label, feedURL);
      await this._loadPodcastsTab();
    } catch (e) {
      setStatus(String(e), true);
    }
  }

  /** _handleRemovePodcast asks, with the number of episodes that would be
   * deleted, then removes the show and redraws the Podcasts tab.
   */
  private async _handleRemovePodcast(label: string): Promise<void> {
    if (!label) return;
    try {
      const plan = await this.api.planPodcastRemoval(label);
      if (!confirm(podcastRemovalQuestion(plan))) return;
      await this.api.removePodcast(label);
      await this._loadPodcastsTab();
    } catch (e) {
      alert(`Could not remove the show: ${e}`);
    }
  }

  /** _showDrilldown renders a track list inside the list panel with a back bar.
   * Stores the tracks in drilldownTracks for add-all and per-item add actions.
   * Does NOT modify the queue.
   *
   * Parameters:
   *   tracks (AudioInfo[]) — tracks to display
   *   label  (string)      — descriptive label shown in the back bar
   */
  private _showDrilldown(tracks: AudioInfo[], label: string): void {
    this.drilldownTracks = tracks;
    this.drilldownLabel = label;
    const backBar = `<div class="drill-back-bar">` +
      `<button class="drill-back-btn">← Back</button>` +
      `<span class="drill-context-label">${this._escHtml(label)}</span>` +
      (tracks.length > 0
        ? `<button class="drill-add-all-btn">⊕ Add All</button>`
        : "") +
      `</div>`;
    if (tracks.length === 0) {
      this._setListContent(
        backBar + '<div class="list-empty">No results</div>',
      );
      return;
    }
    const items = tracks
      .map((t, i) => {
        const sub = [formatArtists(t.ByArtist), t.InAlbum].filter(Boolean).join(
          " · ",
        );
        return (
          `<div class="list-item">` +
          `<div class="list-item-main">` +
          `<div class="list-item-title">${
            this._escHtml(t.Name || "(untitled)")
          }</div>` +
          (sub
            ? `<div class="list-item-sub">${this._escHtml(sub)}</div>`
            : "") +
          `</div>` +
          `<button class="row-add-btn" title="Add to queue" data-drilldown-index="${i}">⊕</button>` +
          `</div>`
        );
      })
      .join("");
    this._setListContent(backBar + items);
  }

  /** _drillDownFolder fetches all tracks under a folder path and renders them in the list panel. */
  private _drillDownFolder(path: string): void {
    this._setListContent('<div class="list-empty">Loading…</div>');
    const parts = path.replace(/\\/g, "/").split("/").filter(Boolean);
    const label = `📁 ${parts[parts.length - 1] || path}`;
    this.api.listFolderTracks(path)
      .then((tracks) => this._showDrilldown(tracks, label))
      .catch((err) =>
        this._setListContent(
          `<div class="list-empty">${this._escHtml(String(err))}</div>`,
        )
      );
  }

  /** _drillDownAlbum fetches all tracks under an album directory and renders them
   * in the list panel. Uses the exact directory rather than a tag-based search so
   * a tag/directory-name mismatch or a similarly-named sibling album never causes
   * wrong or missing tracks.
   */
  private _drillDownAlbum(dir: string, label: string): void {
    this._setListContent('<div class="list-empty">Loading…</div>');
    this.api.listAlbumTracks(dir)
      .then((tracks) => this._showDrilldown(tracks, label))
      .catch((err) =>
        this._setListContent(
          `<div class="list-empty">${this._escHtml(String(err))}</div>`,
        )
      );
  }

  /** _drillDown fetches tracks for a browse item and renders them in the list panel. */
  private _drillDown(tab: string, item: string): void {
    this._setListContent('<div class="list-empty">Loading…</div>');
    const q = buildBrowseQuery(tab, item);
    const label = `${tab}: ${item}`;
    this.api.search(q)
      .then((tracks) => this._showDrilldown(musicOnly(tracks), label))
      .catch((err) =>
        this._setListContent(
          `<div class="list-empty">${this._escHtml(String(err))}</div>`,
        )
      );
  }

  /** _drillDownGenre lists the tracks of one genre. It asks /api/tracks, a
   * whole-genre match, rather than searching: a search for "Rock" would also
   * return "Alternative Rock".
   */
  private _drillDownGenre(genre: string): void {
    this._setListContent('<div class="list-empty">Loading…</div>');
    this.api.queryTracks({
      genre,
      excludeFolders: this._getExcludedFolderPaths(),
    })
      .then((tracks) => this._showDrilldown(musicOnly(tracks), `genres: ${genre}`))
      .catch((err) =>
        this._setListContent(
          `<div class="list-empty">${this._escHtml(String(err))}</div>`,
        )
      );
  }

  /** _audioSrcFor resolves the streaming URL for a queue entry: the podcast
   * episode audio endpoint for a podcast track, the regular library audio
   * endpoint for everything else. See podcastEpisodeToTrack/QueueTrack.
   */
  private _audioSrcFor(info: QueueTrack): string {
    const url = this._audioUrlFor(info);
    if (this.writable) return url;
    const streamed = this.nextTrack.take(url);
    const copy = info.SourceType === "podcast"
      ? this.saved.get(info.ID)?.audio
      : this.offlineAudio.get(info.ID);
    if (this.savedUrl) URL.revokeObjectURL(this.savedUrl);
    this.savedUrl = copy ? URL.createObjectURL(copy) : "";
    return this.savedUrl || streamed;
  }

  private _audioUrlFor(info: QueueTrack): string {
    return info.SourceType === "podcast"
      ? this.api.podcastEpisodeAudioUrl(info.ID)
      : this.api.audioUrl(info.ID);
  }

  /** _prefetchNext keeps a remote listener's copy matched to the queue. A
   * download begins only when the current track has all it needs to play.
   */
  private _prefetchNext(): void {
    if (this.writable) return;
    const next = this.currentIndex < 0
      ? undefined
      : this.queue[this.currentIndex + 1];
    this.nextTrack.want(
      next &&
        !(next.SourceType === "podcast" ? this.saved.has(next.ID) : this.offlineAudio.has(next.ID))
        ? this._audioUrlFor(next)
        : null,
      this.hasPlaybackStarted && this.audioEl.readyState === 4,
    );
  }

  /** _addToQueue appends tracks to the playback queue without starting playback.
   * When the queue was empty the first track is primed in the player but not played.
   *
   * Parameters:
   *   tracks (QueueTrack[]) — tracks to append
   */
  private _addToQueue(tracks: QueueTrack[]): void {
    if (tracks.length === 0) return;
    const wasEmpty = this.queue.length === 0 && this.currentIndex < 0;
    this.queue = [...this.queue, ...tracks];
    if (wasEmpty) {
      this.hasPlaybackStarted = false;
      this.currentIndex = 0;
      this.audioEl.src = this._audioSrcFor(this.queue[0]);
      this._showNowPlaying(this.queue[0]);
      this._refreshPlayState(false);
    }
    this._updateQueuePanel();
  }

  /** _shuffleQueue applies a Fisher-Yates shuffle to the queue. Once
   * playback has actually started (hasPlaybackStarted), the currently
   * playing track and everything already played are left in place and only
   * the unplayed tail is shuffled. Before playback has started — a queue
   * that's been built and primed but never played — the entire queue is
   * shuffled, including whatever sits at index 0, and the (possibly new)
   * top track is re-primed as selected but not auto-played.
   */
  private _shuffleQueue(): void {
    const preserveCurrent = this.hasPlaybackStarted;
    this.queue = shuffleQueue(this.queue, this.currentIndex, preserveCurrent);
    if (!preserveCurrent && this.queue.length > 0) {
      this.currentIndex = 0;
      this.audioEl.src = this._audioSrcFor(this.queue[0]);
      this._showNowPlaying(this.queue[0]);
      this._refreshPlayState(false);
    }
    this._updateQueuePanel();
  }

  // ---- playback -----------------------------------------------------------

  private _playIndex(index: number): void {
    if (index < 0 || index >= this.queue.length) return;
    this.currentIndex = index;
    const info = this.queue[index];
    this.audioEl.src = this._audioSrcFor(info);
    this.playLog.add(
      `track ${index + 1}/${this.queue.length} "${info.Name}" from ${
        this.audioEl.src.startsWith("blob:") ? "downloaded copy" : "network"
      }`,
    );
    this.audioEl.play().catch((e) => this.playLog.add(`play() refused: ${e}`));
    this._showNowPlaying(info);
    this._updateQueuePanel();
  }

  private _showNowPlaying(info: AudioInfo): void {
    this.qs(".track-title").textContent = info.Name || "(untitled)";
    const sub = [formatArtists(info.ByArtist), info.InAlbum].filter(Boolean)
      .join(" — ");
    this.qs(".track-sub").textContent = sub;
    const parts = (info.ContentURL ?? "").replace(/\\/g, "/").split("/");
    const folder = parts.length >= 2 ? parts[parts.length - 2] : "";
    this.qs(".context-info").textContent = folder ? `📁 ${folder}` : "";
    this._syncCurationBar();
    this.media.track(info);
  }

  private _refreshPlayState(playing: boolean): void {
    this.qs(".play-pause-btn").textContent = playing ? "⏸" : "▶";
    (this.qs<HTMLButtonElement>(".prev-btn")).disabled = this.currentIndex <= 0;
    (this.qs<HTMLButtonElement>(".next-btn")).disabled =
      this.currentIndex >= this.queue.length - 1;
    this._syncCurationBar();
  }

  private _updateQueuePanel(): void {
    const list = this.qs(".queue-list");
    const title = this.qs(".queue-title");
    const shuffleBtn = this.qs<HTMLButtonElement>(".shuffle-btn");
    const clearBtn = this.qs<HTMLButtonElement>(".clear-queue-btn");
    const savePlaylistBtn = this.qs<HTMLButtonElement>(".save-playlist-btn");
    // Every change to the queue redraws this panel.
    this._prefetchNext();
    shuffleBtn.disabled = this.queue.length === 0;
    clearBtn.disabled = this.queue.length === 0;
    savePlaylistBtn.disabled = this.queue.length === 0;
    if (this.queue.length === 0) {
      list.innerHTML = '<div class="list-empty">No tracks queued</div>';
      title.textContent = "Queue";
      return;
    }
    const totalSecs = this.queue.reduce(
      (sum, t) => sum + parseDurationSecs(t.Duration),
      0,
    );
    const totalStr = totalSecs > 0 ? this._fmtSecs(totalSecs) : "";
    title.textContent = totalStr
      ? `Queue (${this.queue.length} · ~${totalStr})`
      : `Queue (${this.queue.length})`;
    list.innerHTML = this.queue
      .map((t, i) => {
        const cls = i === this.currentIndex ? " current" : "";
        return (
          `<div class="queue-item${cls}" data-queue-index="${i}">` +
          `<span class="queue-item-name">${
            this._escHtml(t.Name || "(untitled)")
          }</span>` +
          `<button class="queue-remove-btn" data-remove-index="${i}">×</button>` +
          `</div>`
        );
      })
      .join("");
  }

  // ---- TEMPORARY playback log ----------------------------------------------

  private _bindPlayLog(): void {
    let store: Storage | undefined;
    try {
      store = globalThis.localStorage;
    } catch (_e) {
      store = undefined;
    }
    this.playLog = new PlayLog(store);
    const audio = this.audioEl;
    const note = (what: string) => {
      const b = audio.buffered;
      const to = b?.length ? b.end(b.length - 1).toFixed(1) : "-";
      this.playLog.add(
        `${what} t=${audio.currentTime?.toFixed(1)} buffered=${to} ready=${audio.readyState} ` +
          `net=${audio.networkState} ${globalThis.document?.visibilityState}` +
          (audio.error ? ` error=${audio.error.code} ${audio.error.message}` : ""),
      );
    };
    for (
      const event of ["play", "playing", "pause", "ended", "stalled", "waiting", "error", "abort"]
    ) {
      audio.addEventListener(event, () => note(event));
    }
    let last = 0;
    audio.addEventListener("timeupdate", () => {
      if (Date.now() - last < 10000) return;
      last = Date.now();
      note("progress");
    });
    globalThis.document?.addEventListener("visibilitychange", () => note("visibility"));
    globalThis.document?.addEventListener("freeze", () => note("freeze"));
    globalThis.document?.addEventListener("resume", () => note("resume"));
    for (const event of ["online", "offline", "pagehide", "pageshow"]) {
      globalThis.addEventListener(event, () => note(event));
    }
    note("player opened");

    const panel = this.qs<HTMLElement>(".playlog-panel");
    const text = this.qs<HTMLTextAreaElement>(".playlog-text");
    this.qs(".playlog-btn").addEventListener("click", () => {
      panel.hidden = !panel.hidden;
      text.value = this.playLog.text();
      text.scrollTop = text.scrollHeight;
    });
    this.qs(".playlog-copy").addEventListener("click", () => text.select());
    this.qs(".playlog-clear").addEventListener("click", () => {
      this.playLog.clear();
      text.value = "";
    });
  }

  // ---- audio event binding ------------------------------------------------

  private _bindAudio(): void {
    this.audioEl.addEventListener("play", () => {
      this.hasPlaybackStarted = true;
      this._refreshPlayState(true);
      this.media.playing(true);
    });
    this.audioEl.addEventListener("pause", () => {
      this._refreshPlayState(false);
      if (this.currentIndex >= 0) this.media.playing(false);
    });
    for (const event of ["loadedmetadata", "play", "pause", "seeked", "ratechange"]) {
      this.audioEl.addEventListener(event, () => this.media.position());
    }
    for (const event of ["playing", "canplaythrough"]) {
      this.audioEl.addEventListener(event, () => this._prefetchNext());
    }
    this.audioEl.addEventListener("ended", () => {
      const finished = this.queue[this.currentIndex];
      if (finished?.SourceType === "podcast" && !this.writable) {
        this._setSavedListened(finished.ID, true);
      } else if (finished?.SourceType === "podcast") {
        this.api.markPodcastEpisodeListened(finished.ID)
          .catch((e) => console.warn("mark podcast episode listened:", e));
      }
      this.queue.splice(this.currentIndex, 1);
      if (this.currentIndex < this.queue.length) {
        this._playIndex(this.currentIndex);
      } else {
        this.currentIndex = -1;
        this._refreshPlayState(false);
        this._initPlayer();
        this._updateQueuePanel();
      }
    });
    this.audioEl.addEventListener("timeupdate", () => {
      if (this.seekDragging || isNaN(this.audioEl.duration)) return;
      const pct = (this.audioEl.currentTime / this.audioEl.duration) * 100;
      (this.qs<HTMLInputElement>(".seek-bar")).value = String(pct);
      this.qs(".current-time").textContent = this._fmtSecs(
        this.audioEl.currentTime,
      );
      this.qs(".total-time").textContent = this._fmtSecs(this.audioEl.duration);
      this._syncCurationTime();
    });
    this.audioEl.addEventListener("loadedmetadata", () => {
      if (!isNaN(this.audioEl.duration)) {
        this.qs(".total-time").textContent = this._fmtSecs(
          this.audioEl.duration,
        );
      }
      this._syncCurationTime();
      const cur = this.queue[this.currentIndex];
      if (cur) this.curation?.noteDuration(cur.ID, this.audioEl.duration);
    });
  }

  // ---- UI control binding -------------------------------------------------

  private _bindControls(): void {
    // Tab buttons
    this.shadow.querySelectorAll<HTMLButtonElement>(".tab").forEach((btn) => {
      btn.addEventListener("click", () => this._loadTab(btn.dataset.tab!));
    });

    // Search
    const searchInput = this.qs<HTMLInputElement>(".search-bar input");
    this.qs(".search-btn").addEventListener(
      "click",
      () => this._runSearch(searchInput.value),
    );
    searchInput.addEventListener("keydown", (e: Event) => {
      if ((e as KeyboardEvent).key === "Enter") {
        this._runSearch(searchInput.value);
      }
    });

    // Catch-up slider: show the chosen number as it moves.
    this.qs(".list-panel").addEventListener("input", (e: Event) => {
      const t = e.target as HTMLInputElement;
      if (t.classList?.contains("podcast-catchup-slider")) {
        const out = this.shadow.querySelector(".podcast-catchup-label");
        const dates = (t.dataset.dates ?? "").split(",");
        if (out) out.textContent = catchUpLabel(dates, parseInt(t.value, 10));
      }
    });

    // Browse/result list clicks (delegated on list-panel)
    this.qs(".list-panel").addEventListener("click", (e: Event) => {
      // Saving, queueing and removing saved albums and playlists.
      const offlineBtn = (e.target as Element).closest<HTMLElement>(
        "[data-offline-save], [data-offline-load], [data-offline-remove]",
      );
      if (offlineBtn) {
        this._handleOfflineAction(offlineBtn);
        return;
      }

      // The copies kept in this browser.
      const savedBtn = (e.target as Element).closest<HTMLElement>(
        "[data-saved-queue], [data-saved-listen], [data-saved-unlisten], " +
          "[data-saved-remove], [data-saved-sweep]",
      );
      if (savedBtn) {
        this._handleSavedAction(savedBtn);
        return;
      }

      // Podcast episode action buttons (download/queue/listen/keep/migrate/delete).
      const podcastBtn = (e.target as Element).closest<HTMLElement>(
        "[data-podcast-download], [data-podcast-queue], [data-podcast-listen], " +
          "[data-podcast-unlisten], [data-podcast-keep], [data-podcast-migrate], [data-podcast-delete], [data-podcast-save]",
      );
      if (podcastBtn) {
        this._handlePodcastEpisodeAction(podcastBtn);
        return;
      }

      // Download now (catch-up) button in a show's episode view.
      if ((e.target as Element).closest(".podcast-catchup-btn")) {
        this._startPodcastCatchUp();
        return;
      }

      // Add Subscription button.
      if ((e.target as Element).closest(".podcast-subscribe-btn")) {
        this._handleAddPodcastSubscription();
        return;
      }

      // Back to the Podcasts tab's Subscriptions/Shows view.
      if ((e.target as Element).closest("[data-podcast-back]")) {
        this._loadTab("podcasts");
        return;
      }

      // Unsubscribe button in an open show's bar.
      const unsubEl = (e.target as Element).closest<HTMLElement>(
        "[data-podcast-drop]",
      );
      if (unsubEl) {
        this._handleRemovePodcast(
          unsubEl.dataset.podcastDrop ?? "",
        );
        return;
      }

      // Show row click → drill down into that show's episodes.
      const showEl = (e.target as Element).closest<HTMLElement>(
        "[data-podcast-show]",
      );
      if (showEl) {
        this._drillDownPodcastShow(
          showEl.dataset.podcastShow ?? "",
          showEl.dataset.podcastSub ?? "",
        );
        return;
      }

      // A-Z jump bar button — scroll the first matching row into view.
      const jumpBtn = (e.target as Element).closest<HTMLButtonElement>(
        "[data-jump-to]",
      );
      if (jumpBtn) {
        if (jumpBtn.disabled) return;
        const letter = jumpBtn.dataset.jumpTo!;
        const panel = this.qs<HTMLElement>(".list-panel");
        const target = findJumpTarget(panel, letter);
        if (target) {
          // The jump bar is sticky, so a plain scrollIntoView would land the
          // target right underneath it. Measure the bar's actual height
          // (it can wrap to two lines in a narrow panel) and offset by that,
          // rather than guessing a fixed margin.
          const azBar = panel.querySelector<HTMLElement>(".az-bar");
          const stickyOffset = azBar?.getBoundingClientRect().height ?? 0;
          // Room below the last row so late letters (U-Z) can reach the top
          // instead of the panel clamping at its maximum scroll. A spacer
          // element, not padding: padding-bottom isn't counted as scrollable
          // space in every browser. A re-render drops it.
          let spacer = panel.querySelector<HTMLElement>(".jump-spacer");
          if (!spacer) {
            spacer = document.createElement("div");
            spacer.className = "jump-spacer";
            panel.appendChild(spacer);
          }
          spacer.style.height = `${panel.clientHeight}px`;
          // Measure against the panel's own box: offsetTop is relative to the
          // nearest positioned ancestor, which is not the (unpositioned) panel.
          panel.scrollTop += target.getBoundingClientRect().top -
            panel.getBoundingClientRect().top - stickyOffset;
        }
        return;
      }

      // Folder toggle button.
      const openBtn = (e.target as Element).closest<HTMLElement>(
        "[data-open-folder]",
      );
      if (openBtn) {
        const path = openBtn.dataset.openFolder!;
        this.folderOpen.set(path, !folderIsOpen(path, this.folderOpen));
        saveOpenFolders(this.folderOpen);
        if (this.folderCache) this._renderFolderList(this.folderCache);
        return;
      }

      const toggleBtn = (e.target as Element).closest<HTMLElement>(
        "[data-toggle-folder]",
      );
      if (toggleBtn) {
        const path = toggleBtn.dataset.toggleFolder!;
        this.folderEnabled.set(path, !this._isFolderEnabled(path));
        // Persist to server (fire-and-forget; log errors only). A remote
        // listener's choice applies to this page only.
        if (this.writable) {
          this.api.setExcludedFolders(this._getExcludedFolderPaths())
            .catch((e) => console.warn("save folder exclusions:", e));
        }
        // Re-render the folder tree immediately.
        if (this.folderCache) this._renderFolderList(this.folderCache);
        this._refreshShelfTabs();
        // Refresh whichever browse tab is active so exclusions take effect.
        const activeTab = this.shadow.querySelector<HTMLButtonElement>(
          ".tab.active",
        );
        const activeTabName = activeTab?.dataset.tab;
        if (activeTabName && activeTabName !== "folders") {
          this._loadTab(activeTabName);
        }
        return;
      }

      // Playlist load button.
      const plLoadBtn = (e.target as Element).closest<HTMLElement>(
        "[data-playlist-load]",
      );
      if (plLoadBtn) {
        const id = plLoadBtn.dataset.playlistLoad!;
        this.api.loadPlaylist(id)
          .then((tracks) => this._addToQueue(tracks))
          .catch((err) => console.warn("load playlist:", String(err)));
        return;
      }

      // The same two for a playlist kept in this browser.
      const localLoad = (e.target as Element).closest<HTMLElement>(
        "[data-local-load]",
      );
      if (localLoad) {
        this.browserPlaylists.load(localLoad.dataset.localLoad!)
          .then((tracks) => this._addToQueue(tracks))
          .catch((err) => console.warn("load playlist:", String(err)));
        return;
      }
      const localDelete = (e.target as Element).closest<HTMLElement>(
        "[data-local-delete]",
      );
      if (localDelete) {
        if (!confirm("Delete this playlist?")) return;
        this.browserPlaylists.delete(localDelete.dataset.localDelete!)
          .then(() => this._loadTab("playlists"))
          .catch((err) => console.warn("delete playlist:", String(err)));
        return;
      }

      // Playlist delete button.
      const plDelBtn = (e.target as Element).closest<HTMLElement>(
        "[data-playlist-delete]",
      );
      if (plDelBtn) {
        const id = plDelBtn.dataset.playlistDelete!;
        if (!confirm("Delete this playlist?")) return;
        this.api.deletePlaylist(id)
          .then(() => this._loadTab("playlists"))
          .catch((err) => console.warn("delete playlist:", String(err)));
        return;
      }

      // ⊖ remove-from-queue button.
      const removeBtn = (e.target as Element).closest<HTMLElement>(
        ".row-remove-btn",
      );
      if (removeBtn) {
        const id = removeBtn.dataset.removeTrackId ?? "";
        const idx = this.queue.findIndex((t) => t.ID === id);
        if (idx !== -1) {
          const wasPlaying = idx === this.currentIndex;
          this.queue.splice(idx, 1);
          if (wasPlaying) {
            this.audioEl.pause();
            this.audioEl.src = "";
            this.currentIndex = -1;
            this._initPlayer();
          } else if (idx < this.currentIndex) {
            this.currentIndex--;
          }
          this._updateQueuePanel();
        }
        return;
      }

      // ⊕ add-to-queue button takes priority over the row click.
      const addBtn = (e.target as Element).closest<HTMLElement>(".row-add-btn");
      if (addBtn && !(addBtn as HTMLButtonElement).disabled) {
        // Search result: track identified by ID stored in the results map.
        const searchId = addBtn.dataset.searchTrackId;
        if (searchId !== undefined) {
          const track = this.searchResultsMap.get(searchId);
          if (track) this._addToQueue([track]);
          return;
        }
        // Drilldown: track identified by index into drilldownTracks.
        const ddIdx = addBtn.dataset.drilldownIndex;
        if (ddIdx !== undefined) {
          const track = this.drilldownTracks[parseInt(ddIdx, 10)];
          if (track) this._addToQueue([track]);
          return;
        }
        const tab = addBtn.dataset.addTab;
        const item = addBtn.dataset.addItem ?? "";
        if (tab === "folders") {
          this.api.listFolderTracks(item)
            .then((tracks) => this._addToQueue(tracks))
            .catch((err) => console.warn("add folder to queue:", String(err)));
        } else if (tab === "albums") {
          this.api.listAlbumTracks(item)
            .then((tracks) => this._addToQueue(tracks))
            .catch((err) => console.warn("add album to queue:", String(err)));
        } else if (tab === "genres") {
          this.api.queryTracks({
            genre: item,
            excludeFolders: this._getExcludedFolderPaths(),
          })
            .then((tracks) => this._addToQueue(musicOnly(tracks)))
            .catch((err) => console.warn("add genre to queue:", String(err)));
        } else if (tab) {
          const q = buildBrowseQuery(tab, item);
          this.api.search(q)
            .then((tracks) => this._addToQueue(musicOnly(tracks)))
            .catch((err) => console.warn("add to queue:", String(err)));
        }
        return;
      }

      // Back button → return to current browse tab.
      if ((e.target as Element).closest(".drill-back-btn")) {
        this._loadTab(this.currentBrowseTab);
        return;
      }

      // Add-all button — search group (has data-group-label) or drilldown.
      const addAllBtn = (e.target as Element).closest<HTMLElement>(
        ".drill-add-all-btn",
      );
      if (addAllBtn) {
        if (addAllBtn.hasAttribute("data-add-all-albums")) {
          // Albums-tab search result: queue every track of every listed album.
          Promise.all(
            this.searchAlbums.map((a) => this.api.listAlbumTracks(a.dir)),
          )
            .then((lists) => this._addToQueue(lists.flat()))
            .catch((err) => console.warn("add albums to queue:", String(err)));
        } else if (addAllBtn.dataset.groupLabel !== undefined) {
          this._addToQueue(
            this.searchGroups.get(addAllBtn.dataset.groupLabel) ?? [],
          );
        } else {
          this._addToQueue(this.drilldownTracks);
        }
        return;
      }

      // Browse row click → drill down into tracks.
      const el = (e.target as Element).closest<HTMLElement>(".list-item");
      if (!el) return;
      if (el.dataset.browseTab) {
        if (el.dataset.browseTab === "folders") {
          this._drillDownFolder(el.dataset.browseItem ?? "");
        } else if (el.dataset.browseTab === "albums") {
          const dir = el.dataset.browseItem ?? "";
          const label = el.dataset.browseLabel ?? dir;
          this._drillDownAlbum(dir, `Album: ${label}`);
        } else if (el.dataset.browseTab === "artists") {
          this._drillDownArtistAlbums(el.dataset.browseItem ?? "");
        } else if (el.dataset.browseTab === "genres") {
          this._drillDownGenre(el.dataset.browseItem ?? "");
        } else {
          this._drillDown(el.dataset.browseTab, el.dataset.browseItem ?? "");
        }
      }
    });

    // Queue clicks (delegated on queue-list)
    this.qs(".queue-list").addEventListener("click", (e: Event) => {
      // Remove button
      const removeBtn = (e.target as Element).closest<HTMLElement>(
        ".queue-remove-btn",
      );
      if (removeBtn) {
        const idx = parseInt(removeBtn.dataset.removeIndex ?? "-1", 10);
        if (idx < 0 || idx >= this.queue.length) return;
        const wasPlaying = idx === this.currentIndex;
        this.queue.splice(idx, 1);
        if (wasPlaying) {
          this.audioEl.pause();
          this.audioEl.src = "";
          this.currentIndex = -1;
          this._initPlayer();
        } else if (idx < this.currentIndex) {
          this.currentIndex--;
        }
        this._updateQueuePanel();
        return;
      }

      // Queue item click → play that track
      const el = (e.target as Element).closest<HTMLElement>(".queue-item");
      if (el?.dataset.queueIndex !== undefined) {
        this._playIndex(parseInt(el.dataset.queueIndex, 10));
      }
    });

    // Clear queue
    this.qs(".clear-queue-btn").addEventListener("click", () => {
      this.queue = [];
      this.currentIndex = -1;
      this.audioEl.pause();
      this.audioEl.src = "";
      this._initPlayer();
      this._updateQueuePanel();
    });

    // Playback buttons
    this.qs(".play-pause-btn").addEventListener("click", () => {
      if (this.audioEl.paused) {
        if (!this.audioEl.src && this.queue.length > 0) this._playIndex(0);
        else this.audioEl.play().catch((e) => this.playLog.add(`play() refused: ${e}`));
      } else {
        this.audioEl.pause();
      }
    });
    this.qs(".prev-btn").addEventListener("click", () => {
      if (this.currentIndex > 0) this._playIndex(this.currentIndex - 1);
    });
    this.qs(".next-btn").addEventListener("click", () => {
      if (this.currentIndex < this.queue.length - 1) {
        this._playIndex(this.currentIndex + 1);
      }
    });

    // Seek bar
    const seekBar = this.qs<HTMLInputElement>(".seek-bar");
    seekBar.addEventListener("mousedown", () => {
      this.seekDragging = true;
    });
    seekBar.addEventListener("input", () => {
      if (!isNaN(this.audioEl.duration)) {
        this.audioEl.currentTime = (parseFloat(seekBar.value) / 100) *
          this.audioEl.duration;
      }
    });
    seekBar.addEventListener("mouseup", () => {
      this.seekDragging = false;
    });

    // Volume
    const volBar = this.qs<HTMLInputElement>(".volume-bar");
    volBar.addEventListener("input", () => {
      this.audioEl.volume = parseFloat(volBar.value);
    });

    // Queue toggle
    const toggleQueueBtn = this.qs<HTMLButtonElement>(".toggle-queue-btn");
    const queueList = this.qs<HTMLElement>(".queue-list");
    toggleQueueBtn.addEventListener("click", () => {
      this.queueVisible = !this.queueVisible;
      queueList.style.display = this.queueVisible ? "" : "none";
      toggleQueueBtn.textContent = this.queueVisible ? "Hide" : "Show";
    });

    // Library toggle
    const toggleLibraryBtn = this.qs<HTMLButtonElement>(".toggle-library-btn");
    const libraryBody = this.qs<HTMLElement>(".library-body");
    toggleLibraryBtn.addEventListener("click", () => {
      this.libraryVisible = !this.libraryVisible;
      libraryBody.style.display = this.libraryVisible ? "" : "none";
      toggleLibraryBtn.textContent = this.libraryVisible ? "Hide" : "Show";
    });

    // Shuffle queue
    this.qs(".shuffle-btn").addEventListener(
      "click",
      () => this._shuffleQueue(),
    );

    // Save queue as playlist
    this.qs(".save-playlist-btn").addEventListener(
      "click",
      () => this._saveQueueAsPlaylist(),
    );

    // Scan / Sweep — capture elements here for the same reason as share.
    this._bindCuration();
    this.qs(".scan-btn").addEventListener("click", () => this._startScan());
    this.qs(".sweep-btn").addEventListener("click", () => this._startSweep());
    this.qs(".podcast-sync-btn").addEventListener(
      "click",
      () => this._startPodcastSync(),
    );
    this.qs(".podcast-sweep-btn").addEventListener(
      "click",
      () => this._startPodcastSweep(),
    );

    // Share — capture elements once so async handlers never re-query a potentially stale DOM.
    const shareBtn = this.qs<HTMLButtonElement>(".share-btn");
    const shareStatus = this.qs<HTMLElement>(".share-status");
    shareBtn.addEventListener("click", async () => {
      shareBtn.disabled = true;
      setStatusKind(shareStatus, "");
      shareStatus.textContent = "Loading…";
      let addresses: string[];
      try {
        addresses = await this.api.shareAddresses();
      } catch (e) {
        shareBtn.disabled = false;
        setStatusKind(shareStatus, "error");
        shareStatus.textContent = String(e);
        return;
      }
      if (addresses.length === 0) {
        shareBtn.disabled = false;
        setStatusKind(shareStatus, "error");
        shareStatus.textContent = "No network interfaces available";
        return;
      }
      if (addresses.length === 1) {
        await this._enableShare(shareBtn, shareStatus, addresses[0]);
      } else {
        shareBtn.disabled = false;
        shareStatus.textContent = "";
        this._showSharePicker(shareBtn, shareStatus, addresses);
      }
    });

    // Import playlist (OPML) — the visible button just opens the hidden file
    // picker; the actual upload happens on the input's change event.
    const opmlFileInput = this.qs<HTMLInputElement>(".opml-file-input");
    const opmlStatus = this.qs<HTMLElement>(".opml-import-status");
    this.qs(".import-opml-btn").addEventListener(
      "click",
      () => opmlFileInput.click(),
    );
    opmlFileInput.addEventListener(
      "change",
      () => this._importPlaylistOPML(opmlFileInput, opmlStatus),
    );

    // Build Playlist… — prompts for criteria, queues matching tracks.
    const buildStatus = this.qs<HTMLElement>(".build-playlist-status");
    this.qs(".build-playlist-btn").addEventListener(
      "click",
      () => this._buildPlaylistFromCriteria(buildStatus),
    );

    // Shutdown
    this.qs(".shutdown-btn").addEventListener(
      "click",
      () => this._requestShutdown(),
    );
  }

  // ---- share actions ------------------------------------------------------

  private async _initShareStatus(): Promise<void> {
    // Capture elements here so _applyShareStatus has stable refs from startup.
    const shareBtn = this.qs<HTMLButtonElement>(".share-btn");
    const shareStatus = this.qs<HTMLElement>(".share-status");
    try {
      const s = await this.api.shareStatus();
      this._applyShareStatus(shareBtn, shareStatus, s);
    } catch (_e) {
      // Server may not support share endpoints — silently skip.
    }
  }

  private _applyShareStatus(
    shareBtn: HTMLButtonElement,
    shareStatus: HTMLElement,
    s: ShareStatus,
  ): void {
    if (s.sharing) {
      shareBtn.disabled = true;
      shareBtn.textContent = "Sharing";
      setStatusKind(shareStatus, "ok");
      shareStatus.innerHTML = renderShareStatus(s);
      shareStatus.querySelector(".share-copy-btn")?.addEventListener(
        "click",
        () => {
          navigator.clipboard?.writeText(shareCopyAddress(s)).catch(() => {});
        },
      );
      shareStatus.querySelector(".share-disable-btn")?.addEventListener(
        "click",
        async () => {
          shareStatus.textContent = "Stopping…";
          try {
            await this.api.shareOff();
            await this._pollShareStatus(shareBtn, shareStatus, false);
          } catch (e) {
            setStatusKind(shareStatus, "error");
            shareStatus.textContent = String(e);
          }
        },
      );
    } else {
      shareBtn.disabled = false;
      shareBtn.textContent = "Share";
      setStatusKind(shareStatus, "");
      shareStatus.innerHTML = "";
    }
  }

  private async _enableShare(
    shareBtn: HTMLButtonElement,
    shareStatus: HTMLElement,
    address: string,
  ): Promise<void> {
    setStatusKind(shareStatus, "");
    shareStatus.textContent = "Starting…";
    try {
      await this.api.shareOn(address);
      await this._pollShareStatus(shareBtn, shareStatus, true);
    } catch (e) {
      shareBtn.disabled = false;
      setStatusKind(shareStatus, "error");
      shareStatus.textContent = String(e);
    }
  }

  private _showSharePicker(
    shareBtn: HTMLButtonElement,
    shareStatus: HTMLElement,
    addresses: string[],
  ): void {
    const opts = addresses
      .map((a) =>
        `<option value="${this._escAttr(a)}">${this._escHtml(a)}</option>`
      )
      .join("");
    setStatusKind(shareStatus, "");
    shareStatus.innerHTML =
      `<select class="share-addr-select">${opts}</select> ` +
      `<button class="share-confirm-btn lib-btn">Enable</button> ` +
      `<button class="share-cancel-btn lib-btn">Cancel</button>`;
    shareStatus.querySelector(".share-confirm-btn")?.addEventListener(
      "click",
      async () => {
        const sel = shareStatus.querySelector<HTMLSelectElement>(
          ".share-addr-select",
        );
        const addr = sel?.value ?? "";
        if (addr) await this._enableShare(shareBtn, shareStatus, addr);
      },
    );
    shareStatus.querySelector(".share-cancel-btn")?.addEventListener(
      "click",
      () => {
        shareBtn.disabled = false;
        setStatusKind(shareStatus, "");
        shareStatus.innerHTML = "";
      },
    );
  }

  private _pollShareStatus(
    shareBtn: HTMLButtonElement,
    shareStatus: HTMLElement,
    waitFor: boolean,
  ): Promise<void> {
    return new Promise((resolve, reject) => {
      let attempts = 0;
      const timer = setInterval(async () => {
        attempts++;
        if (attempts > 30) {
          clearInterval(timer);
          reject(new Error("timed out waiting for share status change"));
          return;
        }
        try {
          const s = await this.api.shareStatus();
          if (s.sharing === waitFor) {
            clearInterval(timer);
            this._applyShareStatus(shareBtn, shareStatus, s);
            resolve();
          }
        } catch (_e) { /* keep polling */ }
      }, 1000) as unknown as number;
    });
  }

  // ---- library actions ----------------------------------------------------

  // ---- curation view (audiobox/DS-0005) -------------------------------------
  // A page of its own over the browse, now-playing, queue and library panels,
  // which are hidden, not removed: the audio element is never touched, so what
  // is playing keeps playing. The bar at its foot drives the same player.

  private _bindCuration(): void {
    this.qs(".duplicates-btn").addEventListener("click", () => this._openCuration());
    this.qs(".curation-back-btn").addEventListener("click", () => this._closeCuration());
    this.qs(".curation-play-btn").addEventListener("click", () => this.qs<HTMLButtonElement>(".play-pause-btn").click());
    this.qs(".curation-next-btn").addEventListener("click", () => this.qs<HTMLButtonElement>(".next-btn").click());
    const seek = this.qs<HTMLInputElement>(".curation-seek");
    for (const ev of ["mousedown", "touchstart", "keydown"]) seek.addEventListener(ev, () => (this.curationSeeking = true));
    for (const ev of ["mouseup", "touchend", "keyup", "change"]) seek.addEventListener(ev, () => (this.curationSeeking = false));
    seek.addEventListener("input", () => {
      if (!isNaN(this.audioEl.duration)) {
        this.audioEl.currentTime = (parseFloat(seek.value) / 100) * this.audioEl.duration;
        this._syncCurationTime();
      }
    });
    const body = this.qs<HTMLElement>(".curation-body");
    body.addEventListener("click", (e: Event) => {
      const el = (e.target as Element).closest<HTMLElement>("[data-action]");
      if (!el || (el as HTMLInputElement).type === "radio" || (el as HTMLButtonElement).disabled) return;
      this.curation?.act(el.dataset.action!, { ...el.dataset });
    });
    body.addEventListener("change", (e: Event) => {
      const el = e.target as HTMLInputElement;
      if (el.type === "radio" && el.dataset.action) this.curation?.act(el.dataset.action, { ...el.dataset });
    });
  }

  private _openCuration(): void {
    this.curation = new CurationController(
      this.api,
      (html) => this._renderCuration(html),
      () => this._closeCuration(),
      (id) => this._auditionFile(id),
    );
    this.classList.add("curating");
    this.qs<HTMLElement>(".curation").hidden = false;
    this._syncCurationBar();
    this.curation.open();
  }

  /** _auditionFile plays one file of a comparison now. It goes in the queue
   * right after the current track and plays; the next file played from the
   * view takes its place, so comparing two files does not fill the queue.
   */
  private async _auditionFile(id: string): Promise<void> {
    let info: AudioInfo;
    try {
      info = await this.api.show(id);
    } catch (e) {
      console.warn("audition:", e);
      return;
    }
    const at = this.auditionIndex >= 0 && this.currentIndex === this.auditionIndex &&
        this.queue[this.auditionIndex]?.ID === this.auditionId
      ? this.auditionIndex
      : this.currentIndex + 1;
    if (at === this.auditionIndex) this.queue[at] = info;
    else this.queue.splice(at, 0, info);
    this.auditionIndex = at;
    this.auditionId = info.ID;
    this._playIndex(at);
  }

  private _closeCuration(): void {
    this.curation = undefined;
    this.classList.remove("curating");
    this.qs<HTMLElement>(".curation").hidden = true;
  }

  /** _renderCuration redraws the view in place, keeping the scroll position. */
  private _renderCuration(html: string): void {
    const body = this.qs<HTMLElement>(".curation-body");
    const top = body.scrollTop;
    body.innerHTML = html;
    body.scrollTop = top;
  }

  /** _syncCurationTime shows the playing position in the bar and moves its slider. */
  private _syncCurationTime(): void {
    const d = this.audioEl.duration;
    const known = !isNaN(d) && isFinite(d);
    this.qs(".curation-time").textContent = `${this._fmtSecs(this.audioEl.currentTime)} / ${this._fmtSecs(known ? d : 0)}`;
    if (known && !this.curationSeeking) {
      this.qs<HTMLInputElement>(".curation-seek").value = String((this.audioEl.currentTime / d) * 100);
    }
  }

  /** _syncCurationBar copies the player's title and play state to the bar. */
  private _syncCurationBar(): void {
    // A file played from a comparison often has the same title as its twin, so the bar adds its file name.
    const cur = this.queue[this.currentIndex];
    const file = cur && cur.ID === this.auditionId ? (cur.ContentURL ?? "").split("/").pop() : "";
    this.qs(".curation-title").textContent = this.qs(".track-title").textContent + (file ? ` (${file})` : "");
    this.qs(".curation-play-btn").textContent = this.qs(".play-pause-btn").textContent;
    this.qs<HTMLButtonElement>(".curation-next-btn").disabled = this.qs<HTMLButtonElement>(".next-btn").disabled;
  }

  private _startScan(): void {
    const btn = this.qs<HTMLButtonElement>(".scan-btn");
    const status = this.qs<HTMLElement>(".scan-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting…";
    this.api.startScan()
      .then((s) => {
        this._pollScan(btn, status, new Date(s.started_at).getTime());
      })
      .catch((e) => {
        btn.disabled = false;
        setStatusKind(status, "error");
        status.textContent = String(e);
      });
  }

  private _pollScan(
    btn: HTMLButtonElement,
    status: HTMLElement,
    startedAt: number,
  ): void {
    if (this.scanPollTimer) clearInterval(this.scanPollTimer);
    this.scanPollTimer = setInterval(async () => {
      try {
        const s = await this.api.scanStatus();
        if (s.status === "completed") {
          clearInterval(this.scanPollTimer);
          btn.disabled = false;
          setStatusKind(status, "ok");
          status.textContent = "Scan complete";
          const activeTab = this.shadow.querySelector<HTMLButtonElement>(
            ".tab.active",
          );
          if (activeTab?.dataset.tab) this._loadTab(activeTab.dataset.tab);
        } else if (s.status === "error") {
          clearInterval(this.scanPollTimer);
          btn.disabled = false;
          setStatusKind(status, "error");
          status.textContent = `Error: ${s.error ?? "unknown"}`;
        } else if (s.status === "idle") {
          clearInterval(this.scanPollTimer);
          btn.disabled = false;
          setStatusKind(status, "");
          status.textContent = "";
        } else {
          const elapsed = Math.floor((Date.now() - startedAt) / 1000);
          status.textContent = `Scanning… (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("scan poll:", e);
      }
    }, 1500) as unknown as number;
  }

  private _startSweep(): void {
    const btn = this.qs<HTMLButtonElement>(".sweep-btn");
    const status = this.qs<HTMLElement>(".sweep-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting…";
    this.api.startSweep()
      .then((s) => {
        this._pollSweep(btn, status, new Date(s.started_at).getTime());
      })
      .catch((e) => {
        btn.disabled = false;
        setStatusKind(status, "error");
        status.textContent = String(e);
      });
  }

  private _pollSweep(
    btn: HTMLButtonElement,
    status: HTMLElement,
    startedAt: number,
  ): void {
    if (this.sweepPollTimer) clearInterval(this.sweepPollTimer);
    this.sweepPollTimer = setInterval(async () => {
      try {
        const s = await this.api.sweepStatus();
        if (s.status === "completed") {
          clearInterval(this.sweepPollTimer);
          btn.disabled = false;
          const n = s.records_removed ?? 0;
          setStatusKind(status, "ok");
          status.textContent = `${n} stale record${n !== 1 ? "s" : ""} removed`;
        } else if (s.status === "error") {
          clearInterval(this.sweepPollTimer);
          btn.disabled = false;
          setStatusKind(status, "error");
          status.textContent = `Error: ${s.error ?? "unknown"}`;
        } else if (s.status === "idle") {
          clearInterval(this.sweepPollTimer);
          btn.disabled = false;
          setStatusKind(status, "");
          status.textContent = "";
        } else {
          const elapsed = Math.floor((Date.now() - startedAt) / 1000);
          status.textContent = `Sweeping… (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("sweep poll:", e);
      }
    }, 1500) as unknown as number;
  }

  private _startPodcastSync(): void {
    const btn = this.qs<HTMLButtonElement>(".podcast-sync-btn");
    const status = this.qs<HTMLElement>(".podcast-sync-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting…";
    this.api.startPodcastSync()
      .then((s) => {
        this._pollPodcastSync(btn, status, new Date(s.started_at).getTime());
      })
      .catch((e) => {
        btn.disabled = false;
        setStatusKind(status, "error");
        status.textContent = String(e);
      });
  }

  private _pollPodcastSync(
    btn: HTMLButtonElement,
    status: HTMLElement,
    startedAt: number,
  ): void {
    if (this.podcastSyncPollTimer) clearInterval(this.podcastSyncPollTimer);
    this.podcastSyncPollTimer = setInterval(async () => {
      try {
        const s = await this.api.podcastSyncStatus();
        if (s.status === "completed") {
          clearInterval(this.podcastSyncPollTimer);
          btn.disabled = false;
          const n = s.new_episodes ?? 0;
          const feeds = s.feeds_checked ?? 0;
          setStatusKind(status, "ok");
          const d = s.downloaded ?? 0;
          status.textContent = `${n} new episode${
            n !== 1 ? "s" : ""
          }, ${d} downloaded, across ${feeds} feed${feeds !== 1 ? "s" : ""}`;
          if (s.feed_errors && Object.keys(s.feed_errors).length > 0) {
            setStatusKind(status, "error");
            status.textContent += ` — ${
              Object.keys(s.feed_errors).length
            } feed(s) had errors: ${Object.values(s.feed_errors)[0]}`;
          }
          if (this.currentBrowseTab === "podcasts") this._loadTab("podcasts");
        } else if (s.status === "error") {
          clearInterval(this.podcastSyncPollTimer);
          btn.disabled = false;
          setStatusKind(status, "error");
          status.textContent = `Error: ${s.error ?? "unknown"}`;
        } else if (s.status === "idle") {
          clearInterval(this.podcastSyncPollTimer);
          btn.disabled = false;
          setStatusKind(status, "");
          status.textContent = "";
        } else {
          const elapsed = Math.floor((Date.now() - startedAt) / 1000);
          status.textContent = `Syncing… (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("podcast sync poll:", e);
      }
    }, 1500) as unknown as number;
  }

  private _startPodcastSweep(): void {
    const btn = this.qs<HTMLButtonElement>(".podcast-sweep-btn");
    const status = this.qs<HTMLElement>(".podcast-sweep-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting…";
    this.api.startPodcastSweep()
      .then((s) => {
        this._pollPodcastSweep(btn, status, new Date(s.started_at).getTime());
      })
      .catch((e) => {
        btn.disabled = false;
        setStatusKind(status, "error");
        status.textContent = String(e);
      });
  }

  private _pollPodcastSweep(
    btn: HTMLButtonElement,
    status: HTMLElement,
    startedAt: number,
  ): void {
    if (this.podcastSweepPollTimer) clearInterval(this.podcastSweepPollTimer);
    this.podcastSweepPollTimer = setInterval(async () => {
      try {
        const s = await this.api.podcastSweepStatus();
        if (s.status === "completed") {
          clearInterval(this.podcastSweepPollTimer);
          btn.disabled = false;
          const n = s.episodes_removed ?? 0;
          setStatusKind(status, "ok");
          status.textContent = `${n} stale episode${
            n !== 1 ? "s" : ""
          } removed`;
        } else if (s.status === "error") {
          clearInterval(this.podcastSweepPollTimer);
          btn.disabled = false;
          setStatusKind(status, "error");
          status.textContent = `Error: ${s.error ?? "unknown"}`;
        } else if (s.status === "idle") {
          clearInterval(this.podcastSweepPollTimer);
          btn.disabled = false;
          setStatusKind(status, "");
          status.textContent = "";
        } else {
          const elapsed = Math.floor((Date.now() - startedAt) / 1000);
          status.textContent = `Sweeping… (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("podcast sweep poll:", e);
      }
    }, 1500) as unknown as number;
  }

  private async _requestShutdown(): Promise<void> {
    if (
      !confirm(
        "Shut down the audiobox server?\n\nThe web UI will no longer be accessible.",
      )
    ) return;
    try {
      await this.api.shutdown();
    } catch (_e) {
      // Connection drop is expected as part of shutdown — ignore.
    }
    // Replace entire shadow content with a shutdown message.
    this.shadowRoot!.innerHTML = `
      <style>
        :host { display: flex; align-items: center; justify-content: center;
                min-height: 200px; font-family: system-ui, sans-serif; }
        .msg { text-align: center; color: #555; }
        .msg h2 { margin: 0 0 8px; font-size: 18px; color: #1a1a1a; }
        .msg p  { margin: 0; font-size: 13px; }
        :host(.dark) .msg, :host(.dark) .msg h2 { color: #e6e6e6; }
      </style>
      <div class="msg">
        <h2>Server is shutting down</h2>
        <p>You can close this tab.</p>
      </div>
    `;
  }

  // ---- folder inclusion helpers -------------------------------------------

  private _getExcludedFolderPaths(): string[] {
    const excluded: string[] = [];
    for (const [path, enabled] of this.folderEnabled) {
      if (enabled) continue;
      // Skip a child path if its root is already excluded (root covers all sub-paths).
      const slashIdx = path.indexOf("/");
      if (slashIdx !== -1) {
        const root = path.slice(0, slashIdx);
        if (!this._isFolderEnabled(root)) continue;
      }
      excluded.push(path);
    }
    return excluded;
  }

  private _isFolderEnabled(path: string): boolean {
    const v = this.folderEnabled.get(path);
    return v === undefined ? true : v;
  }

  /** _isFolderEffectivelyEnabled reports whether path AND every ancestor of
   * path is enabled, so a subfolder can never appear addable while an
   * ancestor several levels up has been excluded.
   */
  private _isFolderEffectivelyEnabled(path: string): boolean {
    const parts = path.split("/");
    let acc = "";
    for (const p of parts) {
      acc = acc ? `${acc}/${p}` : p;
      if (!this._isFolderEnabled(acc)) return false;
    }
    return true;
  }

  private async _loadFolderEnabledFromServer(): Promise<void> {
    try {
      const excluded = await this.api.getExcludedFolders();
      this.folderEnabled.clear();
      for (const path of excluded) {
        this.folderEnabled.set(path, false);
      }
    } catch {
      /* server may not have saved exclusions yet — start with all enabled */
    }
  }

  private _deslugify(s: string): string {
    return s.replace(/[-_]+/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
  }

  // ---- playlist actions ---------------------------------------------------

  private async _saveQueueAsPlaylist(): Promise<void> {
    if (this.queue.length === 0) return;
    // Saved playlists reference audio_files rows; a podcast episode has no
    // such row (it lives in podcast_episodes instead), so it can't be
    // included in a playlist — filter it out rather than let the save fail.
    const musicTracks = this.queue.filter((t) => t.SourceType !== "podcast");
    if (musicTracks.length === 0) {
      const title = this.qs<HTMLElement>(".queue-title");
      const prev = title.textContent ?? "";
      title.textContent = "Playlists can't include podcast episodes yet";
      setTimeout(() => {
        title.textContent = prev;
      }, 2000);
      return;
    }
    const name = prompt("Playlist name:");
    if (!name || !name.trim()) return;
    const saveBtn = this.qs<HTMLButtonElement>(".save-playlist-btn");
    const title = this.qs<HTMLElement>(".queue-title");
    saveBtn.disabled = true;
    const prev = title.textContent ?? "";
    title.textContent = "Saving…";
    try {
      if (this.writable) {
        await this.api.savePlaylist(name.trim(), musicTracks.map((t) => t.ID));
      } else {
        await this.browserPlaylists.save(name.trim(), musicTracks);
      }
      title.textContent = `Saved as "${name.trim()}"`;
      setTimeout(() => {
        this._updateQueuePanel();
        // Refresh playlists tab if it is currently open.
        const activeTab = this.shadow.querySelector<HTMLButtonElement>(
          ".tab.active",
        );
        if (activeTab?.dataset.tab === "playlists") this._loadTab("playlists");
      }, 1500);
    } catch (e) {
      title.textContent = "Could not save the playlist";
      setTimeout(() => {
        title.textContent = prev;
      }, 2000);
      console.warn("save playlist:", String(e));
      saveBtn.disabled = false;
    }
  }

  /** _importPlaylistOPML uploads the file selected via the Import Playlist
   * (OPML) file picker, creates a new playlist from it, reports how many
   * tracks matched vs. were skipped, and refreshes the Playlists tab when
   * it's the active one.
   */
  private async _importPlaylistOPML(
    input: HTMLInputElement,
    status: HTMLElement,
  ): Promise<void> {
    const file = input.files?.[0];
    input.value = ""; // allow re-selecting the same file later
    if (!file) return;
    setStatusKind(status, "");
    status.textContent = "Importing…";
    try {
      const result = await this.api.importPlaylistOPML(file);
      setStatusKind(status, "ok");
      status.textContent =
        `Imported "${result.name}": ${result.imported} track${
          result.imported !== 1 ? "s" : ""
        }` +
        (result.skipped > 0 ? `, ${result.skipped} not found` : "");
      if (this.currentBrowseTab === "playlists") this._loadTab("playlists");
    } catch (e) {
      setStatusKind(status, "error");
      status.textContent = String(e);
    }
  }

  /** _buildPlaylistFromCriteria prompts for artist/year-range/exclude-folder
   * criteria, queries matching tracks, and adds them to the queue so they
   * can be reviewed, reordered, or shuffled before using the existing Save
   * as Playlist button. The exclude-folders criterion here is a one-off
   * list for this build only — separate from, and unaffected by, the
   * persistent Folders-tab browse-exclude toggle.
   */
  private async _buildPlaylistFromCriteria(status: HTMLElement): Promise<void> {
    const artist = prompt("Artist name contains (leave blank for any):");
    if (artist === null) return;
    const yearFromStr = prompt(
      "From year, e.g. 1965 (leave blank for no lower bound):",
    );
    if (yearFromStr === null) return;
    const yearToStr = prompt(
      "To year, e.g. 1975 (leave blank for no upper bound):",
    );
    if (yearToStr === null) return;
    const excludeStr = prompt(
      "Exclude folders — comma-separated paths (leave blank for none):",
    );
    if (excludeStr === null) return;

    const trimmedArtist = artist.trim();
    const excludeFolders = excludeStr.split(",").map((s) => s.trim()).filter(
      Boolean,
    );

    if (
      !trimmedArtist && !yearFromStr.trim() && !yearToStr.trim() &&
      excludeFolders.length === 0
    ) {
      setStatusKind(status, "error");
      status.textContent = "No criteria given — nothing added.";
      return;
    }

    const parseYear = (s: string): number | undefined => {
      const t = s.trim();
      if (!t) return undefined;
      const n = parseInt(t, 10);
      return isNaN(n) ? undefined : n;
    };
    const yearFrom = parseYear(yearFromStr);
    const yearTo = parseYear(yearToStr);
    if (
      (yearFromStr.trim() && yearFrom === undefined) ||
      (yearToStr.trim() && yearTo === undefined)
    ) {
      setStatusKind(status, "error");
      status.textContent = "Year must be a number.";
      return;
    }

    setStatusKind(status, "");
    status.textContent = "Building…";
    try {
      const tracks = await this.api.queryTracks({
        artist: trimmedArtist || undefined,
        yearFrom,
        yearTo,
        excludeFolders,
      });
      if (tracks.length === 0) {
        setStatusKind(status, "");
        status.textContent = "No matching tracks found.";
        return;
      }
      this._addToQueue(tracks);
      setStatusKind(status, "ok");
      status.textContent = `Added ${tracks.length} track${
        tracks.length !== 1 ? "s" : ""
      } to the queue.`;
    } catch (e) {
      setStatusKind(status, "error");
      status.textContent = String(e);
    }
  }

  // ---- private helpers ----------------------------------------------------

  private _fmtSecs(secs: number): string {
    if (isNaN(secs)) return "0:00";
    const h = Math.floor(secs / 3600);
    const m = Math.floor((secs % 3600) / 60);
    const s = Math.floor(secs % 60);
    const mm = String(m).padStart(h > 0 ? 2 : 1, "0");
    const ss = String(s).padStart(2, "0");
    return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
  }

  private _escHtml(s: string): string {
    return escapeHtml(s);
  }

  private _escAttr(s: string): string {
    return s.replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }
}

/** shareCopyAddress is the address Copy gives for a shared server: HTTPS by
 * computer name, or by IP address when there is no name.
 *
 * Parameters:
 *   s (ShareStatus) — the server's sharing state
 *
 * Returns:
 *   string — the address
 *
 * Example:
 *   shareCopyAddress(status); // "https://harvey.local:8443"
 */
export function shareCopyAddress(s: ShareStatus): string {
  return s.https_name_url || s.https_url;
}

/** renderShareStatus is the Sharing panel of a shared server: the HTTPS
 * addresses, the plain one, Copy and Disable.
 *
 * Parameters:
 *   s (ShareStatus) — the server's sharing state
 *
 * Returns:
 *   string — HTML
 *
 * Example:
 *   element.innerHTML = renderShareStatus(status);
 */
export function renderShareStatus(s: ShareStatus): string {
  const addresses = [s.https_name_url, s.https_url, s.share_url]
    .filter((a) => a)
    .map((a) => `<span class="share-url-text">${escapeHtml(a)}</span>`)
    .join("");
  return `${addresses}<button class="share-copy-btn lib-btn">Copy</button> ` +
    `<button class="share-disable-btn lib-btn">Disable</button>`;
}


/** isOwnerHost reports whether a page's host name is this computer's own, so
 * whoever sees it is the owner.
 *
 * Parameters:
 *   hostname (string) — location.hostname
 *
 * Returns:
 *   boolean — true for localhost, 127.0.0.1 and [::1]
 *
 * Example:
 *   isOwnerHost("harvey.local"); // false
 */
export function isOwnerHost(hostname: string): boolean {
  return hostname === "localhost" || hostname === "127.0.0.1" || hostname === "[::1]";
}

/** isUnreachable reports whether a request failed because no answer came, as
 * against the server answering with an error.
 *
 * Parameters:
 *   e (unknown) — what fetch, or the API client, threw
 *
 * Returns:
 *   boolean — true for a network failure or a time out
 *
 * Example:
 *   isUnreachable(new TypeError("NetworkError")); // true
 */
export function isUnreachable(e: unknown): boolean {
  return e instanceof TypeError ||
    (e instanceof DOMException && (e.name === "TimeoutError" || e.name === "AbortError"));
}

/** renderOfflineNote is the line shown over the player while the server is out
 * of reach.
 *
 * Returns:
 *   string — HTML
 *
 * Example:
 *   element.innerHTML = renderOfflineNote();
 */
export function renderOfflineNote(): string {
  return `<div class="offline-note">Offline: the server can't be reached. ` +
    `<button class="offline-retry-btn lib-btn">Retry</button></div>`;
}

/** renderSaveButton is the Save button of an album or a playlist.
 *
 * Parameters:
 *   key   (string) — what to save: "album:DIR", "playlist:ID" or "local:ID"
 *   name  (string) — what it is listed as
 *   state (string) — "" not saved, "saved", "failed", or how far a save has got
 *
 * Returns:
 *   string — HTML
 *
 * Example:
 *   row += renderSaveButton("album:Music/A", "A", "");
 */
export function renderSaveButton(key: string, name: string, state: string): string {
  const [label, title] = state === ""
    ? ["⬇ Save", "Save in this browser"]
    : state === "saved"
    ? ["✓ Saved", "Save again to take up changes"]
    : state === "failed"
    ? ["⚠ Not saved", "Try again"]
    : [state, "Saving"];
  const busy = !["", "saved", "failed"].includes(state);
  return `<button class="podcast-ep-btn offline-save-btn" title="${title}" data-offline-save="${
    escapeHtml(key)
  }" data-offline-name="${escapeHtml(name)}"${busy ? " disabled" : ""}>${escapeHtml(label)}</button>`;
}

/** renderSavedLists draws the saved albums or playlists.
 *
 * Parameters:
 *   lists (SavedList[]) — the lists, in the order to show them
 *   size  (number)      — the bytes their audio takes, shared tracks once
 *
 * Returns:
 *   string — HTML, or "" when nothing is saved
 *
 * Example:
 *   html = renderSavedLists(await saved.list(), await saved.size()) + html;
 */
export function renderSavedLists(lists: SavedList[], size: number): string {
  if (lists.length === 0) return "";
  const rows = lists.map((l) => {
    const id = escapeHtml(l.id);
    const count = `${l.tracks.length} track${l.tracks.length !== 1 ? "s" : ""}`;
    return `<div class="list-item">` +
      `<div class="list-item-main">` +
      `<div class="list-item-title">${escapeHtml(l.name)}</div>` +
      `<div class="list-item-sub">${count} · ${formatPodcastSize(l.size)}</div>` +
      `</div>` +
      `<button class="podcast-ep-btn" title="Add to the play queue" data-offline-load="${id}">⊕ Queue</button>` +
      `<button class="podcast-ep-remove-btn" title="Remove from this browser" data-offline-remove="${id}">✕</button>` +
      `</div>`;
  }).join("");
  return `<div class="search-group">` +
    `<div class="search-group-header"><span class="search-group-label">Saved in this browser (${lists.length} · ${
      formatPodcastSize(size)
    })</span></div>` +
    rows +
    `</div>`;
}

/** applyOfflineView hides what needs the server: the Artists, Genres, Titles
 * and Folders tabs, the search box and the Library panel. With offline false it
 * shows them again.
 *
 * Parameters:
 *   root    (ParentNode) — the player's shadow root
 *   offline (boolean)    — whether the server is out of reach
 *
 * Example:
 *   applyOfflineView(this.shadowRoot!, true);
 */
export function applyOfflineView(root: ParentNode, offline: boolean): void {
  const needsServer = [
    '.tab[data-tab="artists"]',
    '.tab[data-tab="genres"]',
    '.tab[data-tab="titles"]',
    '.tab[data-tab="folders"]',
    ".search-bar",
    ".library-panel",
  ];
  for (const sel of needsServer) {
    const el = root.querySelector(sel);
    if (offline) el?.setAttribute("hidden", "");
    else el?.removeAttribute("hidden");
  }
}

/** renderOfflineList is a tab with no server: its sections of saved things, or
 * that there are none.
 *
 * Parameters:
 *   sections (...string) — HTML, "" for an empty one
 *
 * Returns:
 *   string — HTML
 *
 * Example:
 *   this._setListContent(renderOfflineList(savedAlbums));
 */
export function renderOfflineList(...sections: string[]): string {
  return sections.join("") || '<div class="list-empty">Nothing is saved in this browser</div>';
}

// Register the element only in browser environments.
if (typeof customElements !== "undefined") {
  customElements.define("audiobox-player", AudioInfoPlayer);
}
