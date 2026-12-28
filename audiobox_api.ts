/** Identifier represents a schema.org PropertyValue used to attach persistent IDs to a resource. */
export interface Identifier {
  propertyID: string;
  value: string;
  url?: string;
  name?: string;
}

/** Agent represents a schema.org Person or Organization. */
export interface Agent {
  type: string;
  name: string;
  identifiers?: Identifier[];
}

/** AudioInfo mirrors the Go AudioInfo struct as returned by the JSON API.
 * Field names match the Go struct field names (no json tags on the Go side).
 */
export interface AudioInfo {
  ID: string;
  Created: string;
  Updated: string;
  SchemaType: string;
  Name: string;
  Description: string;
  ContentURL: string;
  EncodingFormat: string;
  Duration: string;
  DatePublished: string;
  InLanguage: string;
  Genre: string;
  Identifiers: Identifier[];
  ByArtist: Agent[];
  InAlbum: string;
  IsrcCode: string;
  RecordingOf: string;
  Checksum: string;
  ChecksumAlgorithm: string;
}

/** Shelf is a top-level folder with its own tab; "" is music, everything else. */
export type Shelf = "" | "theater" | "books";

/** AlbumEntry represents a single album returned by GET /api/list/albums.
 * name is the plain album name used as the search key.
 * displayName is the qualified label shown to the user (may include a
 * parent-directory qualifier when two albums share the same name).
 */
export interface AlbumEntry {
  name: string;
  displayName: string;
  dir: string;
}

/** FolderEntry represents a directory containing audio files, as returned by GET /api/list/folders.
 * path is relative to the collection's AudioDir.
 * name is the deslugified last path component.
 * trackCount is the number of tracks under the folder.
 */
export interface FolderEntry {
  path: string;
  name: string;
  trackCount: number;
}

/** CollectionStatus describes the current state of the audiobox collection. */
export interface CollectionStatus {
  initialized: boolean;
  version: string;
  collection_name: string;
  audio_dir: string;
  track_count: number;
  /** False for a listener on another device, whose changes are refused. */
  writable: boolean;
}

/** ScanStatus describes the current state of an async collection scan or sweep. */
export interface ScanStatus {
  status: "idle" | "running" | "completed" | "error";
  started_at?: string;
  completed_at?: string;
  error?: string;
}

/** SweepStatus extends ScanStatus with a records_removed count. */
export interface SweepStatus extends ScanStatus {
  records_removed?: number;
}

/** ShareStatus describes the current network-sharing state of the server. */
export interface ShareStatus {
  sharing: boolean;
  share_address: string;
  share_url: string;
  /** The HTTPS address by IP address, "" unless shared. */
  https_url: string;
  /** The HTTPS address by computer name, "" with no readable name. */
  https_name_url: string;
}

/** PlaylistInfo describes a saved playlist as returned by GET /api/playlists. */
export interface PlaylistInfo {
  id: string;
  name: string;
  trackCount: number;
  created: string;
}

/** PlaylistImportResult is returned by POST /api/playlists/import-opml. */
export interface PlaylistImportResult {
  id: string;
  name: string;
  trackCount: number;
  imported: number;
  skipped: number;
}

/** ScanStarted is returned when POST /api/scan or POST /api/sweep accepts the request. */
export interface ScanStarted {
  status: string;
  started_at: string;
}

/** Subscription is one entry parsed from Podcasts/subscriptions.md, as
 * returned by GET/POST /api/podcasts/subscriptions.
 */
export interface Subscription {
  Label: string;
  FeedURL: string;
}

/** PodcastEpisode mirrors the Go PodcastEpisode struct. Field names match
 * the Go struct field names (no json tags on the Go side).
 */
export interface PodcastEpisode {
  ID: string;
  FeedURL: string;
  ShowLabel: string;
  GUID: string;
  Title: string;
  Published: string;
  EnclosureURL: string;
  /** The feed's declared size of the audio in bytes; 0 if it gave none. */
  Length: number;
  ContentURL: string;
  Duration: string;
  Status: "new" | "downloaded" | "listened";
  ListenedAt: string;
  Keep: boolean;
  Created: string;
  Updated: string;
}

/** PodcastShowSummary describes one subscribed show, as returned by GET /api/podcasts/shows. */
export interface PodcastShowSummary {
  label: string;
  feedURL: string;
  episodeCount: number;
  lastSyncedAt?: string;
  lastError?: string;
}

/** PodcastSyncStatus extends ScanStatus with the outcome of a podcast sync. */
export interface PodcastSyncStatus extends ScanStatus {
  feeds_checked?: number;
  new_episodes?: number;
  downloaded?: number;
  feed_errors?: Record<string, string>;
}

/** PodcastDownloadStatus extends ScanStatus with the progress and outcome of
 * a "download the newest N episodes of a show" job: done/total while running;
 * requested/downloaded/failed (and one message per failure) once completed. */
export interface PodcastDownloadStatus extends ScanStatus {
  show?: string;
  done?: number;
  total?: number;
  requested?: number;
  downloaded?: number;
  failed?: number;
  errors?: string[];
}

/** PodcastSweepStatus extends ScanStatus with an episodes_removed count. */
export interface PodcastSweepStatus extends ScanStatus {
  episodes_removed?: number;
}

/** DuplicatePair is a candidate pair of albums from /api/duplicates. Class is
 * "duplicate" (merge is reasonable) or "release" (probably two releases of one
 * album, both wanted). Score only orders the list.
 */
export interface DuplicatePair {
  a: AlbumEntry;
  b: AlbumEntry;
  class: "duplicate" | "release";
  score: number;
  reasons: string[];
}

/** AlbumRepeat is a recording one album holds more than once. */
export interface AlbumRepeat {
  album: AlbumEntry;
  title: string;
  files: string[];
  reasons: string[];
}

/** DuplicatesReport is the answer of GET /api/duplicates. */
export interface DuplicatesReport {
  pairs: DuplicatePair[];
  repeats: AlbumRepeat[];
}

/** CompareFile is one file of a recording in a comparison. size is bytes on
 * disk (0 when unreadable); duration is empty until a play has set it. There
 * is no bit rate: audiobox does not store one.
 */
export interface CompareFile {
  id: string;
  file: string;
  size: number;
  disc: number;
  track: number;
  title: string;
  artist: string;
  checksum: string;
  duration: string;
}

/** CompareRow is one recording, matched by artist and title; a or b is empty
 * when only the other album has it.
 */
export interface CompareRow {
  title: string;
  artist: string;
  a: CompareFile[];
  b: CompareFile[];
}

/** CompareSide describes one album (or, for kind "files", one file) of a comparison. */
export interface CompareSide {
  album: AlbumEntry;
  tracks: number;
  markers: string[];
}

/** Comparison is the answer of GET /api/duplicates/compare. */
export interface Comparison {
  kind: "albums" | "files";
  a: CompareSide;
  b: CompareSide;
  class: "duplicate" | "release";
  reasons: string[];
  rows: CompareRow[];
}

/** MergePlan is the answer of POST /api/merge/plan: what merging DROP into KEEP would do. */
export interface MergePlan {
  keep: AlbumEntry;
  drop: AlbumEntry;
  class: string;
  moves: unknown[];
  skips: unknown[];
  blocked: unknown[];
  playlists: { id: string; name: string; entries: number }[];
  holding: string;
  namesDiffer: boolean;
  onlyInKeep: string[];
  onlyInDrop: string[];
}

/** KeepPlan is the answer of POST /api/merge/track/plan. */
export interface KeepPlan {
  keep: { id: string; file: string };
  drop: { id: string; file: string };
  why: string;
  heldAt: string;
  holding: string;
  playlists: { id: string; name: string; entries: number }[];
}

/** MergeResult is the answer of POST /api/merge and /api/merge/track. A file
 * that could not be done is put back and named in errors; the status is
 * still 200, so the caller must read errors.
 */
export interface MergeResult {
  moved: number;
  held: number;
  repointed: number;
  blocked: number;
  errors: string[];
  holding: string;
}

/** PodcastRemoval says what removing a show does: how many episodes are
 * deleted and how many, marked keep, stay. */
export interface PodcastRemoval {
  label: string;
  subscribed: boolean;
  delete: number;
  kept: number;
}

/** AudioInfoAPI is a typed fetch wrapper for all audiobox HTTP JSON endpoints.
 *
 * Parameters:
 *   baseUrl (string) — origin of the audiobox server; defaults to "" (same-origin)
 *
 * Example:
 *   const api = new AudioInfoAPI("http://localhost:8010");
 *   const albums = await api.listAlbums();
 */
export class AudioInfoAPI {
  private readonly baseUrl: string;

  constructor(baseUrl = "") {
    this.baseUrl = baseUrl.replace(/\/$/, "");
  }

  private async getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
    const resp = await fetch(this.baseUrl + path, signal ? { signal } : undefined);
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<T>;
  }

  private async postJSON<T>(path: string): Promise<T> {
    const resp = await fetch(this.baseUrl + path, { method: "POST" });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<T>;
  }

  private async postBody<T>(path: string, body: unknown): Promise<T> {
    const resp = await fetch(this.baseUrl + path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({ error: resp.statusText })) as { error?: string };
      throw new Error(err.error ?? resp.statusText);
    }
    return resp.json() as Promise<T>;
  }

  /** status returns the current collection status including whether it is initialized.
   *
   * Returns:
   *   Promise<CollectionStatus> — status, version, track count, and audio_dir
   *
   * Example:
   *   const s = await api.status();
   *   if (s.track_count === 0) { ... }
   */
  async status(): Promise<CollectionStatus> {
    // A phone away from its network can wait a long time for no answer.
    return this.getJSON<CollectionStatus>("/api/status", AbortSignal.timeout(8000));
  }

  /** init initialises or upgrades the standard ~/Audio collection on the server.
   *
   * Returns:
   *   Promise<{status: string, audio_dir: string}> — confirmation with audio_dir path
   *
   * Example:
   *   await api.init();
   */
  async init(): Promise<{ status: string; audio_dir: string }> {
    return this.postJSON<{ status: string; audio_dir: string }>("/api/init");
  }

  /** listAlbums returns all album entries in the collection.
   * Each entry has a plain name (used for searching) and a displayName
   * (shown to the user; may include a qualifier when two albums share the same name).
   *
   * Returns:
   *   Promise<AlbumEntry[]> — sorted album entries
   *
   * Example:
   *   const albums = await api.listAlbums();
   *   albums.forEach(a => console.log(a.displayName));
   */
  async listAlbums(
    excludeFolders: string[] = [],
    shelf: Shelf = "",
  ): Promise<AlbumEntry[]> {
    const params = excludeFolders.length > 0
      ? [`exclude=${excludeFolders.map(encodeURIComponent).join(",")}`]
      : [];
    if (shelf) params.push(`shelf=${shelf}`);
    const q = params.length > 0 ? `?${params.join("&")}` : "";
    return this.getJSON<AlbumEntry[]>(`/api/list/albums${q}`);
  }

  /** listArtists returns all distinct artist names in the collection.
   *
   * Returns:
   *   Promise<string[]> — sorted artist names
   *
   * Example:
   *   const artists = await api.listArtists();
   */
  async listArtists(excludeFolders: string[] = []): Promise<string[]> {
    const q = excludeFolders.length > 0
      ? `?exclude=${excludeFolders.map(encodeURIComponent).join(",")}`
      : "";
    return this.getJSON<string[]>(`/api/list/artists${q}`);
  }

  /** listGenres returns all distinct genres in the collection. A tag that
   * lists several genres separated by ";" counts as each of them, and
   * spellings that differ only in case are merged.
   *
   * Parameters:
   *   excludeFolders (string[], optional) — folder paths to leave out
   *
   * Returns:
   *   Promise<string[]> — genres in librarian order
   *
   * Example:
   *   const genres = await api.listGenres();
   */
  async listGenres(excludeFolders: string[] = []): Promise<string[]> {
    const q = excludeFolders.length > 0
      ? `?exclude=${excludeFolders.map(encodeURIComponent).join(",")}`
      : "";
    return this.getJSON<string[]>(`/api/list/genres${q}`);
  }

  /** listTitles returns all distinct recording titles in the collection.
   *
   * Returns:
   *   Promise<string[]> — sorted titles
   *
   * Example:
   *   const titles = await api.listTitles();
   */
  async listTitles(excludeFolders: string[] = []): Promise<string[]> {
    const q = excludeFolders.length > 0
      ? `?exclude=${excludeFolders.map(encodeURIComponent).join(",")}`
      : "";
    return this.getJSON<string[]>(`/api/list/titles${q}`);
  }

  /** listFolders returns all directories that contain audio files, sorted by path.
   * Each entry includes the path (relative to AudioDir), a deslugified name, and a track count.
   *
   * Returns:
   *   Promise<FolderEntry[]> — sorted folder entries
   *
   * Example:
   *   const folders = await api.listFolders();
   *   folders.forEach(f => console.log(f.name, f.trackCount));
   */
  async listFolders(): Promise<FolderEntry[]> {
    return this.getJSON<FolderEntry[]>("/api/list/folders");
  }

  /** listFolderTracks returns all audio files under the given folder path.
   *
   * Parameters:
   *   dir (string) — relative folder path as returned by listFolders(), e.g. "Jazz/Miles-Davis"
   *
   * Returns:
   *   Promise<AudioInfo[]> — tracks in disc/track/name order
   *
   * Example:
   *   const tracks = await api.listFolderTracks("Jazz/Miles-Davis/Kind-Of-Blue");
   */
  async listFolderTracks(dir: string): Promise<AudioInfo[]> {
    return this.getJSON<AudioInfo[]>(
      `/api/list/folder-tracks?dir=${encodeURIComponent(dir)}`,
    );
  }

  /** listAlbumTracks returns all audio files under the given album directory.
   * Resolves by directory, not by tag — use this (rather than search) to load
   * an album's tracks once you already have its Album.dir from listAlbums(),
   * so a tag/directory-name mismatch or a similarly-named sibling album
   * never causes wrong or missing tracks.
   *
   * Parameters:
   *   dir (string) — album directory as returned by listAlbums(), e.g. "Jazz/Kind-Of-Blue"
   *
   * Returns:
   *   Promise<AudioInfo[]> — tracks in disc/track/name order
   *
   * Example:
   *   const albums = await api.listAlbums();
   *   const tracks = await api.listAlbumTracks(albums[0].dir);
   */
  async listAlbumTracks(dir: string): Promise<AudioInfo[]> {
    return this.getJSON<AudioInfo[]>(
      `/api/list/album-tracks?dir=${encodeURIComponent(dir)}`,
    );
  }

  /** queryTracks returns tracks matching the given criteria — used to build
   * a playlist from criteria (artist name, release year range) rather than
   * by manually browsing and queuing tracks one by one. Every field is
   * optional; no filters returns every track.
   *
   * Parameters:
   *   opts.artist         (string, optional)   — case-insensitive substring match against any artist name
   *   opts.genre          (string, optional)   — whole-genre, case-insensitive match against any one genre of the track
   *   opts.yearFrom       (number, optional)   — inclusive lower bound on release year
   *   opts.yearTo         (number, optional)   — inclusive upper bound on release year
   *   opts.excludeFolders (string[], optional) — folder paths to exclude, one-off for this query
   *
   * Returns:
   *   Promise<AudioInfo[]> — matching tracks, sorted by date/artist/album/track order
   *
   * Example:
   *   const tracks = await api.queryTracks({ artist: "eagles", yearFrom: 1965, yearTo: 1975 });
   */
  async queryTracks(opts: {
    artist?: string;
    genre?: string;
    yearFrom?: number;
    yearTo?: number;
    excludeFolders?: string[];
  }): Promise<AudioInfo[]> {
    const params = new URLSearchParams();
    if (opts.artist) params.set("artist", opts.artist);
    if (opts.genre) params.set("genre", opts.genre);
    if (opts.yearFrom) params.set("yearFrom", String(opts.yearFrom));
    if (opts.yearTo) params.set("yearTo", String(opts.yearTo));
    if (opts.excludeFolders && opts.excludeFolders.length > 0) {
      params.set("exclude", opts.excludeFolders.join(","));
    }
    const qs = params.toString();
    return this.getJSON<AudioInfo[]>(`/api/tracks${qs ? `?${qs}` : ""}`);
  }

  /** search queries the collection by title, album, or artist.
   *
   * Parameters:
   *   q (string) — query; supports plain terms, field:value, and /regex/ syntax
   *
   * Returns:
   *   Promise<AudioInfo[]> — matching records
   *
   * Example:
   *   const results = await api.search("artist:Bach");
   */
  async search(q: string): Promise<AudioInfo[]> {
    return this.getJSON<AudioInfo[]>(`/api/search?q=${encodeURIComponent(q)}`);
  }

  /** show returns full metadata for the record identified by UUID.
   *
   * Parameters:
   *   id (string) — UUID of the record
   *
   * Returns:
   *   Promise<AudioInfo> — full metadata record; throws on 404
   *
   * Example:
   *   const info = await api.show("550e8400-e29b-41d4-a716-446655440000");
   */
  async show(id: string): Promise<AudioInfo> {
    return this.getJSON<AudioInfo>(`/api/show/${encodeURIComponent(id)}`);
  }

  /** deleteRecord removes the record with the given UUID from the collection.
   *
   * Parameters:
   *   id (string) — UUID of the record to delete
   *
   * Returns:
   *   Promise<{status: string, id: string}> — confirmation; throws on 404
   *
   * Example:
   *   await api.deleteRecord("550e8400-e29b-41d4-a716-446655440000");
   */
  async deleteRecord(id: string): Promise<{ status: string; id: string }> {
    const resp = await fetch(
      this.baseUrl + `/api/show/${encodeURIComponent(id)}`,
      { method: "DELETE" },
    );
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<{ status: string; id: string }>;
  }

  /** startScan initiates an asynchronous re-scan of the collection's music directory.
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation with started_at timestamp; throws on 409 conflict
   *
   * Example:
   *   const result = await api.startScan();
   *   console.log(result.status); // "started"
   */
  async startScan(): Promise<ScanStarted> {
    const resp = await fetch(this.baseUrl + "/api/scan", { method: "POST" });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<ScanStarted>;
  }

  /** scanStatus returns the current state of the async scan.
   *
   * Returns:
   *   Promise<ScanStatus> — idle | running | completed | error with optional timestamps
   *
   * Example:
   *   const s = await api.scanStatus();
   *   if (s.status === "running") { ... }
   */
  async scanStatus(): Promise<ScanStatus> {
    return this.getJSON<ScanStatus>("/api/scan/status");
  }

  /** startSweep initiates an asynchronous sweep to remove stale database records.
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation with started_at timestamp; throws on 409 conflict
   *
   * Example:
   *   const result = await api.startSweep();
   */
  async startSweep(): Promise<ScanStarted> {
    const resp = await fetch(this.baseUrl + "/api/sweep", { method: "POST" });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<ScanStarted>;
  }

  /** sweepStatus returns the current state of the async sweep.
   *
   * Returns:
   *   Promise<SweepStatus> — idle | running | completed | error; completed includes records_removed
   *
   * Example:
   *   const s = await api.sweepStatus();
   *   if (s.status === "completed") console.log(s.records_removed);
   */
  async sweepStatus(): Promise<SweepStatus> {
    return this.getJSON<SweepStatus>("/api/sweep/status");
  }

  /** shareStatus returns the current network-sharing state of the server.
   *
   * Returns:
   *   Promise<ShareStatus> — {sharing, share_address, share_url}
   *
   * Example:
   *   const s = await api.shareStatus();
   *   if (s.sharing) console.log("Sharing at", s.share_url);
   */
  async shareStatus(): Promise<ShareStatus> {
    return this.getJSON<ShareStatus>("/api/share/status");
  }

  /** shareAddresses returns the available non-loopback IPv4 addresses on the host.
   *
   * Returns:
   *   Promise<string[]> — list of IPv4 address strings
   *
   * Example:
   *   const addrs = await api.shareAddresses();
   */
  async shareAddresses(): Promise<string[]> {
    return this.getJSON<string[]>("/api/share/addresses");
  }

  /** shareOn enables LAN sharing on the given IPv4 address and restarts the listener.
   * The server responds immediately; poll shareStatus() until sharing === true.
   *
   * Parameters:
   *   address (string) — IPv4 address to bind the LAN listener to
   *
   * Returns:
   *   Promise<{status, poll_url}> — "restarting" acknowledgement
   *
   * Example:
   *   const r = await api.shareOn("192.168.1.5");
   */
  async shareOn(
    address: string,
  ): Promise<{ status: string; poll_url: string }> {
    const resp = await fetch(this.baseUrl + "/api/share/on", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ address }),
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<{ status: string; poll_url: string }>;
  }

  /** shareOff disables LAN sharing and restarts the listener on loopback only.
   * The server responds immediately; poll shareStatus() until sharing === false.
   *
   * Returns:
   *   Promise<{status, poll_url}> — "restarting" acknowledgement
   *
   * Example:
   *   const r = await api.shareOff();
   */
  async shareOff(): Promise<{ status: string; poll_url: string }> {
    return this.postJSON<{ status: string; poll_url: string }>(
      "/api/share/off",
    );
  }

  /** getExcludedFolders returns the list of folder paths currently excluded from browse views.
   *
   * Returns:
   *   Promise<string[]> — excluded folder paths (relative to AudioDir); empty when none are excluded
   *
   * Example:
   *   const excluded = await api.getExcludedFolders();
   */
  async getExcludedFolders(): Promise<string[]> {
    return this.getJSON<string[]>("/api/excluded-folders");
  }

  /** setExcludedFolders saves the list of excluded folder paths to the server config.
   * Pass an empty array to clear all exclusions.
   *
   * Parameters:
   *   excluded (string[]) — folder paths to exclude from browse views
   *
   * Returns:
   *   Promise<string[]> — the saved list as confirmed by the server
   *
   * Example:
   *   await api.setExcludedFolders(["Music/Seasonal"]);
   */
  async setExcludedFolders(excluded: string[]): Promise<string[]> {
    const resp = await fetch(this.baseUrl + "/api/excluded-folders", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ excluded }),
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<string[]>;
  }

  /** listPlaylists returns all saved playlists ordered by creation time descending.
   *
   * Returns:
   *   Promise<PlaylistInfo[]> — playlist summaries
   *
   * Example:
   *   const lists = await api.listPlaylists();
   */
  async listPlaylists(): Promise<PlaylistInfo[]> {
    return this.getJSON<PlaylistInfo[]>("/api/playlists");
  }

  /** savePlaylist saves the given track IDs as a named playlist.
   *
   * Parameters:
   *   name     (string)   — display name for the playlist
   *   trackIds (string[]) — ordered list of AudioInfo UUIDs
   *
   * Returns:
   *   Promise<{status, id}> — confirmation with the new playlist UUID
   *
   * Example:
   *   const r = await api.savePlaylist("Morning Mix", queue.map(t => t.ID));
   */
  async savePlaylist(
    name: string,
    trackIds: string[],
  ): Promise<{ status: string; id: string }> {
    const resp = await fetch(this.baseUrl + "/api/playlists", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name, trackIds }),
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<{ status: string; id: string }>;
  }

  /** loadPlaylist returns the ordered tracks for a saved playlist.
   *
   * Parameters:
   *   id (string) — UUID of the playlist
   *
   * Returns:
   *   Promise<AudioInfo[]> — tracks in playlist order; throws on 404
   *
   * Example:
   *   const tracks = await api.loadPlaylist("550e8400-e29b-41d4-a716-446655440000");
   */
  async loadPlaylist(id: string): Promise<AudioInfo[]> {
    return this.getJSON<AudioInfo[]>(
      `/api/playlists/${encodeURIComponent(id)}`,
    );
  }

  /** deletePlaylist removes a playlist from the collection.
   *
   * Parameters:
   *   id (string) — UUID of the playlist to delete
   *
   * Returns:
   *   Promise<{status, id}> — confirmation; throws on 404
   *
   * Example:
   *   await api.deletePlaylist("550e8400-e29b-41d4-a716-446655440000");
   */
  async deletePlaylist(id: string): Promise<{ status: string; id: string }> {
    const resp = await fetch(
      this.baseUrl + `/api/playlists/${encodeURIComponent(id)}`,
      { method: "DELETE" },
    );
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<{ status: string; id: string }>;
  }

  /** opmlExportUrl returns the download URL for a playlist's OPML export.
   * No network request is made; the server sets a Content-Disposition header
   * so navigating to this URL (e.g. via an <a download> element) downloads
   * the file directly.
   *
   * Parameters:
   *   id (string) — UUID of the playlist to export
   *
   * Returns:
   *   string — URL suitable for a download link
   *
   * Example:
   *   link.href = api.opmlExportUrl("550e8400-e29b-41d4-a716-446655440000");
   */
  opmlExportUrl(id: string): string {
    return `${this.baseUrl}/api/playlists/${encodeURIComponent(id)}/opml`;
  }

  /** importPlaylistOPML uploads an OPML file and creates a new playlist from it.
   * Each outline is matched back to a track in this collection by its url
   * attribute (content_url); unmatched entries are counted in the result
   * rather than causing the import to fail.
   *
   * Parameters:
   *   file (File)            — the OPML file to import
   *   name (string, optional) — playlist name override; when omitted, the
   *                             OPML document's own title is used
   *
   * Returns:
   *   Promise<PlaylistImportResult> — the created playlist's id/name and match counts
   *
   * Example:
   *   const result = await api.importPlaylistOPML(file);
   *   console.log(`${result.imported} imported, ${result.skipped} skipped`);
   */
  async importPlaylistOPML(
    file: File,
    name?: string,
  ): Promise<PlaylistImportResult> {
    const form = new FormData();
    form.set("file", file);
    if (name) form.set("name", name);
    const resp = await fetch(this.baseUrl + "/api/playlists/import-opml", {
      method: "POST",
      body: form,
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<PlaylistImportResult>;
  }

  /** audioUrl returns the streaming URL for the audio file with the given UUID.
   * No network request is made.
   *
   * Parameters:
   *   id (string) — UUID of the record
   *
   * Returns:
   *   string — URL suitable for an HTMLAudioElement src attribute
   *
   * Example:
   *   audio.src = api.audioUrl("550e8400-e29b-41d4-a716-446655440000");
   */
  audioUrl(id: string): string {
    return `${this.baseUrl}/api/audio/${encodeURIComponent(id)}`;
  }

  /** shutdown requests the server to gracefully stop.
   *
   * Returns:
   *   Promise<{status: string}> — acknowledgement before the server exits
   *
   * Example:
   *   await api.shutdown();
   */
  async shutdown(): Promise<{ status: string }> {
    const resp = await fetch(this.baseUrl + "/api/shutdown", {
      method: "POST",
    });
    // Server may close the connection before sending a full response; treat any
    // network error here as expected and return a synthetic acknowledgement.
    if (!resp.ok) {
      return { status: "shutting down" };
    }
    return resp.json().catch(() => ({ status: "shutting down" })) as Promise<
      { status: string }
    >;
  }

  // ---- podcasts -----------------------------------------------------------

  /** listPodcastSubscriptions returns every subscription parsed from Podcasts/subscriptions.md.
   *
   * Returns:
   *   Promise<Subscription[]> — subscriptions in file order; empty when none yet
   *
   * Example:
   *   const subs = await api.listPodcastSubscriptions();
   */
  async listPodcastSubscriptions(): Promise<Subscription[]> {
    return this.getJSON<Subscription[]>("/api/podcasts/subscriptions");
  }

  /** addPodcastSubscription appends one subscription to Podcasts/subscriptions.md.
   *
   * Parameters:
   *   label   (string) — display label for the show
   *   feedURL (string) — the feed's URL
   *
   * Returns:
   *   Promise<Subscription[]> — the full subscription list after the add
   *
   * Example:
   *   await api.addPodcastSubscription("Radiolab", "https://feeds.wnyc.org/radiolab");
   */
  async addPodcastSubscription(
    label: string,
    feedURL: string,
  ): Promise<Subscription[]> {
    const resp = await fetch(this.baseUrl + "/api/podcasts/subscriptions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ label, feedURL }),
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<Subscription[]>;
  }

  /** removePodcastSubscription takes one subscription out of
   * Podcasts/subscriptions.md. Episodes already stored are kept.
   *
   * Parameters:
   *   label (string) — the subscription's label, as listed
   *
   * Returns:
   *   Promise<Subscription[]> — the subscriptions that remain
   *
   * Example:
   *   await api.removePodcastSubscription("Tiny Desk Concerts");
   */
  async removePodcastSubscription(label: string): Promise<Subscription[]> {
    const resp = await fetch(
      this.baseUrl + `/api/podcasts/subscriptions/${encodeURIComponent(label)}`,
      { method: "DELETE" },
    );
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<Subscription[]>;
  }

  /** planPodcastRemoval says what removing a show would delete; it changes
   * nothing.
   */
  async planPodcastRemoval(label: string): Promise<PodcastRemoval> {
    return await this._podcastRemoval(label, "/removal", "GET");
  }

  /** removePodcast unsubscribes and deletes the show's episodes and files,
   * except those marked keep. Confirm first.
   */
  async removePodcast(label: string): Promise<PodcastRemoval> {
    return await this._podcastRemoval(label, "", "DELETE");
  }

  private async _podcastRemoval(
    label: string,
    suffix: string,
    method: string,
  ): Promise<PodcastRemoval> {
    const resp = await fetch(
      this.baseUrl + `/api/podcasts/shows/${encodeURIComponent(label)}${suffix}`,
      { method },
    );
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as { error?: string };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<PodcastRemoval>;
  }

  /** startPodcastSync initiates an asynchronous check of every subscribed
   * feed for new episodes and downloads the newest few of each (3 by default;
   * podcastAutoDownload in audio.yaml).
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation with started_at timestamp; throws on 409 conflict
   *
   * Example:
   *   const result = await api.startPodcastSync();
   */
  async startPodcastSync(): Promise<ScanStarted> {
    const resp = await fetch(this.baseUrl + "/api/podcasts/sync", {
      method: "POST",
    });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<ScanStarted>;
  }

  /** podcastSyncStatus returns the current state of the async podcast sync.
   *
   * Returns:
   *   Promise<PodcastSyncStatus> — idle | running | completed | error; completed includes feeds_checked/new_episodes
   *
   * Example:
   *   const s = await api.podcastSyncStatus();
   */
  async podcastSyncStatus(): Promise<PodcastSyncStatus> {
    return this.getJSON<PodcastSyncStatus>("/api/podcasts/sync/status");
  }

  /** downloadPodcastShow starts an asynchronous download of a show's newest
   * count episodes (those not already on disk). Poll podcastDownloadStatus
   * for progress.
   *
   * Parameters:
   *   label (string) — the show label
   *   count (number) — how many of the newest episodes to have downloaded (1..500)
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation; throws with the server's message on 400, 404 or 409 (already running)
   *
   * Example:
   *   await api.downloadPodcastShow("Radiolab", 10);
   */
  async downloadPodcastShow(label: string, count: number): Promise<ScanStarted> {
    return this.postShowDownload(label, { count });
  }

  /** downloadPodcastShowSince starts an asynchronous download of every episode
   * of a show published since a date (and, when given, until another), those
   * not already on disk. Poll podcastDownloadStatus for progress.
   *
   * Parameters:
   *   label (string) — the show label
   *   since (string) — YYYY-MM-DD (a whole day, UTC) or an RFC 3339 timestamp (exact)
   *   until (string) — optional, same forms; a plain date includes that whole day
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation; throws with the server's message on 400, 404 or 409 (already running)
   *
   * Example:
   *   await api.downloadPodcastShowSince("Radiolab", "2026-11-01");
   */
  async downloadPodcastShowSince(
    label: string,
    since: string,
    until?: string,
  ): Promise<ScanStarted> {
    return this.postShowDownload(label, until ? { since, until } : { since });
  }

  private async postShowDownload(
    label: string,
    body: Record<string, unknown>,
  ): Promise<ScanStarted> {
    const resp = await fetch(
      this.baseUrl + `/api/podcasts/shows/${encodeURIComponent(label)}/download`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      },
    );
    if (resp.status !== 202) {
      const err = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as { error?: string };
      throw new Error(err.error ?? resp.statusText);
    }
    return resp.json() as Promise<ScanStarted>;
  }

  /** podcastDownloadStatus returns the state of the async show download.
   *
   * Returns:
   *   Promise<PodcastDownloadStatus> — idle | running (done/total) | completed (requested/downloaded/failed) | error
   *
   * Example:
   *   const s = await api.podcastDownloadStatus();
   */
  async podcastDownloadStatus(): Promise<PodcastDownloadStatus> {
    return this.getJSON<PodcastDownloadStatus>("/api/podcasts/download/status");
  }

  /** listDuplicates returns the candidate duplicate albums and the repeats
   * inside single albums. It only reads; merging is a command-line action.
   *
   * Returns:
   *   Promise<DuplicatesReport> — pairs strongest first, and repeats; both lists are arrays
   *
   * Example:
   *   const rep = await api.listDuplicates();
   *   rep.pairs.forEach(p => console.log(p.class, p.a.dir, p.b.dir));
   */
  async listDuplicates(): Promise<DuplicatesReport> {
    const rep = await this.getJSON<DuplicatesReport>("/api/duplicates");
    return { pairs: rep?.pairs ?? [], repeats: rep?.repeats ?? [] };
  }

  /** compare puts two albums, or two files of one repeat, side by side. It
   * only reads.
   *
   * Parameters:
   *   a, b (string) — album folders (or two file paths) as /api/duplicates prints them
   *
   * Returns:
   *   Promise<Comparison> — one row per recording
   *
   * Example:
   *   const cmp = await api.compare("Albums/Fond", "Albums/Fondo");
   */
  async compare(a: string, b: string): Promise<Comparison> {
    return this.getJSON<Comparison>(
      `/api/duplicates/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`,
    );
  }

  /** planMerge asks what merging the album drop into the album keep would do.
   * It changes nothing.
   *
   * Example:
   *   const plan = await api.planMerge("Albums/Fondo", "Albums/Fond");
   */
  async planMerge(keep: string, drop: string): Promise<MergePlan> {
    return this.postBody<MergePlan>("/api/merge/plan", { keep, drop });
  }

  /** merge merges the album drop into the album keep (audiobox merge --yes).
   * Read the result's errors: a file that failed is put back and listed there.
   *
   * Example:
   *   const res = await api.merge("Albums/Fondo", "Albums/Fond");
   */
  async merge(keep: string, drop: string): Promise<MergeResult> {
    return this.postBody<MergeResult>("/api/merge", { keep, drop });
  }

  /** planKeep asks what keeping one file of a repeat and setting the other
   * aside would do. It changes nothing.
   *
   * Example:
   *   const plan = await api.planKeep("Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav");
   */
  async planKeep(keep: string, drop: string): Promise<KeepPlan> {
    return this.postBody<KeepPlan>("/api/merge/track/plan", { keep, drop });
  }

  /** keep keeps one file of a repeat and moves the other to the holding
   * folder (audiobox keep --yes).
   *
   * Example:
   *   const res = await api.keep("Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav");
   */
  async keep(keep: string, drop: string): Promise<MergeResult> {
    return this.postBody<MergeResult>("/api/merge/track", { keep, drop });
  }

  /** listPodcastShows returns every subscribed show with its episode count
   * and last sync outcome.
   *
   * Returns:
   *   Promise<PodcastShowSummary[]> — one entry per synced feed
   *
   * Example:
   *   const shows = await api.listPodcastShows();
   */
  async listPodcastShows(): Promise<PodcastShowSummary[]> {
    return this.getJSON<PodcastShowSummary[]>("/api/podcasts/shows");
  }

  /** listPodcastShowEpisodes returns every episode stored under a show's label.
   *
   * Parameters:
   *   label (string) — the show label, as returned by listPodcastShows()
   *
   * Returns:
   *   Promise<PodcastEpisode[]> — episodes for that show, newest published first
   *
   * Example:
   *   const episodes = await api.listPodcastShowEpisodes("Marketplace");
   */
  async listPodcastShowEpisodes(label: string): Promise<PodcastEpisode[]> {
    return this.getJSON<PodcastEpisode[]>(
      `/api/podcasts/shows/${encodeURIComponent(label)}/episodes`,
    );
  }

  /** downloadPodcastEpisode fetches an episode's audio and marks it downloaded.
   * Idempotent: calling it again on an already-downloaded episode is a no-op
   * that returns the existing result.
   *
   * Parameters:
   *   id (string) — the episode's id
   *
   * Returns:
   *   Promise<PodcastEpisode> — the episode, updated with its new ContentURL and status
   *
   * Example:
   *   const ep = await api.downloadPodcastEpisode(episodeId);
   */
  async downloadPodcastEpisode(id: string): Promise<PodcastEpisode> {
    return this.postJSON<PodcastEpisode>(
      `/api/podcasts/episodes/${encodeURIComponent(id)}/download`,
    );
  }

  /** markPodcastEpisodeListened marks an episode listened and records the current time.
   *
   * Parameters:
   *   id (string) — the episode's id
   *
   * Returns:
   *   Promise<PodcastEpisode> — the episode after the update
   *
   * Example:
   *   await api.markPodcastEpisodeListened(episodeId);
   */
  async markPodcastEpisodeListened(id: string): Promise<PodcastEpisode> {
    return this.postJSON<PodcastEpisode>(
      `/api/podcasts/episodes/${encodeURIComponent(id)}/listened`,
    );
  }

  /** markPodcastEpisodeUnlistened reverts an episode to downloaded (or new) and clears ListenedAt.
   *
   * Parameters:
   *   id (string) — the episode's id
   *
   * Returns:
   *   Promise<PodcastEpisode> — the episode after the update
   *
   * Example:
   *   await api.markPodcastEpisodeUnlistened(episodeId);
   */
  async markPodcastEpisodeUnlistened(id: string): Promise<PodcastEpisode> {
    return this.postJSON<PodcastEpisode>(
      `/api/podcasts/episodes/${encodeURIComponent(id)}/unlistened`,
    );
  }

  /** setPodcastEpisodeKeep sets or clears an episode's Keep flag, exempting
   * it from the retention sweep regardless of age.
   *
   * Parameters:
   *   id   (string)  — the episode's id
   *   keep (boolean) — true to exempt from the sweep, false to make it sweepable again
   *
   * Returns:
   *   Promise<PodcastEpisode> — the episode after the update
   *
   * Example:
   *   await api.setPodcastEpisodeKeep(episodeId, true);
   */
  async setPodcastEpisodeKeep(
    id: string,
    keep: boolean,
  ): Promise<PodcastEpisode> {
    const resp = await fetch(
      this.baseUrl + `/api/podcasts/episodes/${encodeURIComponent(id)}/keep`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ keep }),
      },
    );
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<PodcastEpisode>;
  }

  /** deletePodcastEpisode removes an episode's row and, if present, its downloaded file.
   *
   * Parameters:
   *   id (string) — the episode's id
   *
   * Returns:
   *   Promise<{status, id}> — confirmation; throws on 404
   *
   * Example:
   *   await api.deletePodcastEpisode(episodeId);
   */
  async deletePodcastEpisode(
    id: string,
  ): Promise<{ status: string; id: string }> {
    const resp = await fetch(
      this.baseUrl + `/api/podcasts/episodes/${encodeURIComponent(id)}`,
      { method: "DELETE" },
    );
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<{ status: string; id: string }>;
  }

  /** migratePodcastEpisode moves an episode's file into destination (relative
   * to AudioDir, created if missing) and records it as a normal library track.
   *
   * Parameters:
   *   id          (string) — the episode's id
   *   destination (string) — destination folder, relative to AudioDir
   *
   * Returns:
   *   Promise<{status, audio_id}> — the new library record's id
   *
   * Example:
   *   const r = await api.migratePodcastEpisode(episodeId, "Classical/Lectures");
   */
  async migratePodcastEpisode(
    id: string,
    destination: string,
  ): Promise<{ status: string; audio_id: string }> {
    const resp = await fetch(
      this.baseUrl + `/api/podcasts/episodes/${encodeURIComponent(id)}/migrate`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ destination }),
      },
    );
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<{ status: string; audio_id: string }>;
  }

  /** startPodcastSweep initiates an asynchronous removal of stale listened episodes.
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation with started_at timestamp; throws on 409 conflict
   *
   * Example:
   *   const result = await api.startPodcastSweep();
   */
  async startPodcastSweep(): Promise<ScanStarted> {
    const resp = await fetch(this.baseUrl + "/api/podcasts/sweep", {
      method: "POST",
    });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText,
      })) as {
        error?: string;
      };
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json() as Promise<ScanStarted>;
  }

  /** podcastSweepStatus returns the current state of the async podcast sweep.
   *
   * Returns:
   *   Promise<PodcastSweepStatus> — idle | running | completed | error; completed includes episodes_removed
   *
   * Example:
   *   const s = await api.podcastSweepStatus();
   */
  async podcastSweepStatus(): Promise<PodcastSweepStatus> {
    return this.getJSON<PodcastSweepStatus>("/api/podcasts/sweep/status");
  }

  /** podcastEpisodeAudioUrl returns the streaming URL for a downloaded episode.
   * No network request is made.
   *
   * Parameters:
   *   id (string) — the episode's id
   *
   * Returns:
   *   string — URL suitable for an HTMLAudioElement src attribute
   *
   * Example:
   *   audio.src = api.podcastEpisodeAudioUrl(episodeId);
   */
  podcastEpisodeAudioUrl(id: string): string {
    return `${this.baseUrl}/api/podcasts/episodes/${
      encodeURIComponent(id)
    }/audio`;
  }
}
