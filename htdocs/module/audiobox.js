// audiobox_api.ts
var AudioInfoAPI = class {
  baseUrl;
  constructor(baseUrl = "") {
    this.baseUrl = baseUrl.replace(/\/$/, "");
  }
  async getJSON(path, signal) {
    const resp = await fetch(this.baseUrl + path, signal ? {
      signal
    } : void 0);
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
  }
  async postJSON(path) {
    const resp = await fetch(this.baseUrl + path, {
      method: "POST"
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
  }
  async postBody(path, body) {
    const resp = await fetch(this.baseUrl + path, {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify(body)
    });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(err.error ?? resp.statusText);
    }
    return resp.json();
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
  async status() {
    return this.getJSON("/api/status", AbortSignal.timeout(8e3));
  }
  /** init initialises or upgrades the standard ~/Audio collection on the server.
   *
   * Returns:
   *   Promise<{status: string, audio_dir: string}> — confirmation with audio_dir path
   *
   * Example:
   *   await api.init();
   */
  async init() {
    return this.postJSON("/api/init");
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
  async listAlbums(excludeFolders = [], shelf = "") {
    const params = excludeFolders.length > 0 ? [
      `exclude=${excludeFolders.map(encodeURIComponent).join(",")}`
    ] : [];
    if (shelf) params.push(`shelf=${shelf}`);
    const q = params.length > 0 ? `?${params.join("&")}` : "";
    return this.getJSON(`/api/list/albums${q}`);
  }
  /** listArtists returns all distinct artist names in the collection.
   *
   * Returns:
   *   Promise<string[]> — sorted artist names
   *
   * Example:
   *   const artists = await api.listArtists();
   */
  async listArtists(excludeFolders = []) {
    const q = excludeFolders.length > 0 ? `?exclude=${excludeFolders.map(encodeURIComponent).join(",")}` : "";
    return this.getJSON(`/api/list/artists${q}`);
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
  async listGenres(excludeFolders = []) {
    const q = excludeFolders.length > 0 ? `?exclude=${excludeFolders.map(encodeURIComponent).join(",")}` : "";
    return this.getJSON(`/api/list/genres${q}`);
  }
  /** listTitles returns all distinct recording titles in the collection.
   *
   * Returns:
   *   Promise<string[]> — sorted titles
   *
   * Example:
   *   const titles = await api.listTitles();
   */
  async listTitles(excludeFolders = []) {
    const q = excludeFolders.length > 0 ? `?exclude=${excludeFolders.map(encodeURIComponent).join(",")}` : "";
    return this.getJSON(`/api/list/titles${q}`);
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
  async listFolders() {
    return this.getJSON("/api/list/folders");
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
  async listFolderTracks(dir) {
    return this.getJSON(`/api/list/folder-tracks?dir=${encodeURIComponent(dir)}`);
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
  async listAlbumTracks(dir) {
    return this.getJSON(`/api/list/album-tracks?dir=${encodeURIComponent(dir)}`);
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
  async queryTracks(opts) {
    const params = new URLSearchParams();
    if (opts.artist) params.set("artist", opts.artist);
    if (opts.genre) params.set("genre", opts.genre);
    if (opts.yearFrom) params.set("yearFrom", String(opts.yearFrom));
    if (opts.yearTo) params.set("yearTo", String(opts.yearTo));
    if (opts.excludeFolders && opts.excludeFolders.length > 0) {
      params.set("exclude", opts.excludeFolders.join(","));
    }
    const qs = params.toString();
    return this.getJSON(`/api/tracks${qs ? `?${qs}` : ""}`);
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
  async search(q) {
    return this.getJSON(`/api/search?q=${encodeURIComponent(q)}`);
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
  async show(id) {
    return this.getJSON(`/api/show/${encodeURIComponent(id)}`);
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
  async deleteRecord(id) {
    const resp = await fetch(this.baseUrl + `/api/show/${encodeURIComponent(id)}`, {
      method: "DELETE"
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async startScan() {
    const resp = await fetch(this.baseUrl + "/api/scan", {
      method: "POST"
    });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async scanStatus() {
    return this.getJSON("/api/scan/status");
  }
  /** startSweep initiates an asynchronous sweep to remove stale database records.
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation with started_at timestamp; throws on 409 conflict
   *
   * Example:
   *   const result = await api.startSweep();
   */
  async startSweep() {
    const resp = await fetch(this.baseUrl + "/api/sweep", {
      method: "POST"
    });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async sweepStatus() {
    return this.getJSON("/api/sweep/status");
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
  async shareStatus() {
    return this.getJSON("/api/share/status");
  }
  /** shareAddresses returns the available non-loopback IPv4 addresses on the host.
   *
   * Returns:
   *   Promise<string[]> — list of IPv4 address strings
   *
   * Example:
   *   const addrs = await api.shareAddresses();
   */
  async shareAddresses() {
    return this.getJSON("/api/share/addresses");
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
  async shareOn(address) {
    const resp = await fetch(this.baseUrl + "/api/share/on", {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        address
      })
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async shareOff() {
    return this.postJSON("/api/share/off");
  }
  /** getExcludedFolders returns the list of folder paths currently excluded from browse views.
   *
   * Returns:
   *   Promise<string[]> — excluded folder paths (relative to AudioDir); empty when none are excluded
   *
   * Example:
   *   const excluded = await api.getExcludedFolders();
   */
  async getExcludedFolders() {
    return this.getJSON("/api/excluded-folders");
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
  async setExcludedFolders(excluded) {
    const resp = await fetch(this.baseUrl + "/api/excluded-folders", {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        excluded
      })
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
  }
  /** listPlaylists returns all saved playlists ordered by creation time descending.
   *
   * Returns:
   *   Promise<PlaylistInfo[]> — playlist summaries
   *
   * Example:
   *   const lists = await api.listPlaylists();
   */
  async listPlaylists() {
    return this.getJSON("/api/playlists");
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
  async savePlaylist(name, trackIds) {
    const resp = await fetch(this.baseUrl + "/api/playlists", {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        name,
        trackIds
      })
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async loadPlaylist(id) {
    return this.getJSON(`/api/playlists/${encodeURIComponent(id)}`);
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
  async deletePlaylist(id) {
    const resp = await fetch(this.baseUrl + `/api/playlists/${encodeURIComponent(id)}`, {
      method: "DELETE"
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  opmlExportUrl(id) {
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
  async importPlaylistOPML(file, name) {
    const form = new FormData();
    form.set("file", file);
    if (name) form.set("name", name);
    const resp = await fetch(this.baseUrl + "/api/playlists/import-opml", {
      method: "POST",
      body: form
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  audioUrl(id) {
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
  async shutdown() {
    const resp = await fetch(this.baseUrl + "/api/shutdown", {
      method: "POST"
    });
    if (!resp.ok) {
      return {
        status: "shutting down"
      };
    }
    return resp.json().catch(() => ({
      status: "shutting down"
    }));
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
  async listPodcastSubscriptions() {
    return this.getJSON("/api/podcasts/subscriptions");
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
  async addPodcastSubscription(label, feedURL) {
    const resp = await fetch(this.baseUrl + "/api/podcasts/subscriptions", {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        label,
        feedURL
      })
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async removePodcastSubscription(label) {
    const resp = await fetch(this.baseUrl + `/api/podcasts/subscriptions/${encodeURIComponent(label)}`, {
      method: "DELETE"
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
  }
  /** planPodcastRemoval says what removing a show would delete; it changes
   * nothing.
   */
  async planPodcastRemoval(label) {
    return await this._podcastRemoval(label, "/removal", "GET");
  }
  /** removePodcast unsubscribes and deletes the show's episodes and files,
   * except those marked keep. Confirm first.
   */
  async removePodcast(label) {
    return await this._podcastRemoval(label, "", "DELETE");
  }
  async _podcastRemoval(label, suffix, method) {
    const resp = await fetch(this.baseUrl + `/api/podcasts/shows/${encodeURIComponent(label)}${suffix}`, {
      method
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async startPodcastSync() {
    const resp = await fetch(this.baseUrl + "/api/podcasts/sync", {
      method: "POST"
    });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
  }
  /** podcastSyncStatus returns the current state of the async podcast sync.
   *
   * Returns:
   *   Promise<PodcastSyncStatus> — idle | running | completed | error; completed includes feeds_checked/new_episodes
   *
   * Example:
   *   const s = await api.podcastSyncStatus();
   */
  async podcastSyncStatus() {
    return this.getJSON("/api/podcasts/sync/status");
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
  async downloadPodcastShow(label, count) {
    return this.postShowDownload(label, {
      count
    });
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
  async downloadPodcastShowSince(label, since, until) {
    return this.postShowDownload(label, until ? {
      since,
      until
    } : {
      since
    });
  }
  async postShowDownload(label, body) {
    const resp = await fetch(this.baseUrl + `/api/podcasts/shows/${encodeURIComponent(label)}/download`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify(body)
    });
    if (resp.status !== 202) {
      const err = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(err.error ?? resp.statusText);
    }
    return resp.json();
  }
  /** podcastDownloadStatus returns the state of the async show download.
   *
   * Returns:
   *   Promise<PodcastDownloadStatus> — idle | running (done/total) | completed (requested/downloaded/failed) | error
   *
   * Example:
   *   const s = await api.podcastDownloadStatus();
   */
  async podcastDownloadStatus() {
    return this.getJSON("/api/podcasts/download/status");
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
  async listDuplicates() {
    const rep = await this.getJSON("/api/duplicates");
    return {
      pairs: rep?.pairs ?? [],
      repeats: rep?.repeats ?? []
    };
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
  async compare(a, b) {
    return this.getJSON(`/api/duplicates/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`);
  }
  /** planMerge asks what merging the album drop into the album keep would do.
   * It changes nothing.
   *
   * Example:
   *   const plan = await api.planMerge("Albums/Fondo", "Albums/Fond");
   */
  async planMerge(keep, drop) {
    return this.postBody("/api/merge/plan", {
      keep,
      drop
    });
  }
  /** merge merges the album drop into the album keep (audiobox merge --yes).
   * Read the result's errors: a file that failed is put back and listed there.
   *
   * Example:
   *   const res = await api.merge("Albums/Fondo", "Albums/Fond");
   */
  async merge(keep, drop) {
    return this.postBody("/api/merge", {
      keep,
      drop
    });
  }
  /** planKeep asks what keeping one file of a repeat and setting the other
   * aside would do. It changes nothing.
   *
   * Example:
   *   const plan = await api.planKeep("Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav");
   */
  async planKeep(keep, drop) {
    return this.postBody("/api/merge/track/plan", {
      keep,
      drop
    });
  }
  /** keep keeps one file of a repeat and moves the other to the holding
   * folder (audiobox keep --yes).
   *
   * Example:
   *   const res = await api.keep("Albums/Fond/01 Fafa.wav", "Albums/Fond/01 Fafa(1).wav");
   */
  async keep(keep, drop) {
    return this.postBody("/api/merge/track", {
      keep,
      drop
    });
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
  async listPodcastShows() {
    return this.getJSON("/api/podcasts/shows");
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
  async listPodcastShowEpisodes(label) {
    return this.getJSON(`/api/podcasts/shows/${encodeURIComponent(label)}/episodes`);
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
  async downloadPodcastEpisode(id) {
    return this.postJSON(`/api/podcasts/episodes/${encodeURIComponent(id)}/download`);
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
  async markPodcastEpisodeListened(id) {
    return this.postJSON(`/api/podcasts/episodes/${encodeURIComponent(id)}/listened`);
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
  async markPodcastEpisodeUnlistened(id) {
    return this.postJSON(`/api/podcasts/episodes/${encodeURIComponent(id)}/unlistened`);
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
  async setPodcastEpisodeKeep(id, keep) {
    const resp = await fetch(this.baseUrl + `/api/podcasts/episodes/${encodeURIComponent(id)}/keep`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        keep
      })
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async deletePodcastEpisode(id) {
    const resp = await fetch(this.baseUrl + `/api/podcasts/episodes/${encodeURIComponent(id)}`, {
      method: "DELETE"
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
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
  async migratePodcastEpisode(id, destination) {
    const resp = await fetch(this.baseUrl + `/api/podcasts/episodes/${encodeURIComponent(id)}/migrate`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        destination
      })
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
  }
  /** startPodcastSweep initiates an asynchronous removal of stale listened episodes.
   *
   * Returns:
   *   Promise<ScanStarted> — confirmation with started_at timestamp; throws on 409 conflict
   *
   * Example:
   *   const result = await api.startPodcastSweep();
   */
  async startPodcastSweep() {
    const resp = await fetch(this.baseUrl + "/api/podcasts/sweep", {
      method: "POST"
    });
    if (resp.status !== 202) {
      const body = await resp.json().catch(() => ({
        error: resp.statusText
      }));
      throw new Error(body.error ?? resp.statusText);
    }
    return resp.json();
  }
  /** podcastSweepStatus returns the current state of the async podcast sweep.
   *
   * Returns:
   *   Promise<PodcastSweepStatus> — idle | running | completed | error; completed includes episodes_removed
   *
   * Example:
   *   const s = await api.podcastSweepStatus();
   */
  async podcastSweepStatus() {
    return this.getJSON("/api/podcasts/sweep/status");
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
  podcastEpisodeAudioUrl(id) {
    return `${this.baseUrl}/api/podcasts/episodes/${encodeURIComponent(id)}/audio`;
  }
};

// audiobox_curate.ts
function escapeHtml(s) {
  return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}
function repeatItems(rep) {
  const out = [];
  for (const r of rep.repeats ?? []) {
    const files = r.files ?? [];
    for (let i = 1; i < files.length; i++) {
      out.push({
        album: r.album,
        title: r.title,
        a: files[0],
        b: files[i],
        reasons: r.reasons ?? [],
        // The reasons describe the whole set; with three files the reason may hold for two of them only.
        byteIdentical: files.length === 2 && (r.reasons ?? []).some((x) => x.includes("byte-identical"))
      });
    }
  }
  return out;
}
var plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
var CurationController = class {
  api;
  render;
  onClose;
  onPlay;
  report;
  items;
  mode;
  subject;
  comparison;
  selected;
  plan;
  planning;
  busy;
  loading;
  message;
  messageKind;
  /** Lengths in seconds measured while a file played, by file id. */
  heard;
  /** Counts choices, so a plan that arrives after the choice changed is dropped. */
  ticket;
  constructor(api, render, onClose, onPlay) {
    this.api = api;
    this.render = render;
    this.onClose = onClose;
    this.onPlay = onPlay;
    this.report = {
      pairs: [],
      repeats: []
    };
    this.items = [];
    this.mode = "list";
    this.subject = null;
    this.comparison = null;
    this.selected = null;
    this.plan = null;
    this.planning = false;
    this.busy = false;
    this.loading = false;
    this.message = "";
    this.messageKind = "";
    this.heard = /* @__PURE__ */ new Map();
    this.ticket = 0;
  }
  // ---- actions -------------------------------------------------------------
  /** open loads the report and shows the list. */
  async open() {
    this.resetChoice();
    this.mode = "list";
    this.message = "";
    this.messageKind = "";
    await this.fetchReport();
  }
  /** openPair opens pair i of the report as a side-by-side comparison. */
  async openPair(i) {
    const p = this.report.pairs[i];
    if (!p) return;
    await this.openComparison({
      kind: "pair",
      index: i
    }, p.a.dir, p.b.dir);
  }
  /** openRepeat opens repeat item i (a repeated track that differs) as a comparison of two files. */
  async openRepeat(i) {
    const it = this.items[i];
    if (!it) return;
    await this.openComparison({
      kind: "repeat",
      index: i
    }, it.a, it.b);
  }
  /** choose picks which side to keep and asks for the plan; nothing is chosen
   * until it is called. item names a quick row (a byte-identical repeat) to
   * choose in; without it the choice is in the open comparison.
   */
  async choose(side, item) {
    if (item !== void 0) {
      if (!this.items[item]) return;
      this.subject = {
        kind: "repeat",
        index: item
      };
      this.mode = "list";
    }
    const pair = this.targets();
    if (!pair || this.busy) return;
    if (this.subject?.kind === "pair" && this.report.pairs[this.subject.index].class !== "duplicate") return;
    const ticket = ++this.ticket;
    this.selected = side;
    this.plan = null;
    this.planning = true;
    this.message = "";
    this.messageKind = "";
    this.draw();
    const [keep, drop] = side === "a" ? [
      pair.a,
      pair.b
    ] : [
      pair.b,
      pair.a
    ];
    try {
      const plan = this.subject.kind === "pair" ? await this.api.planMerge(keep, drop) : await this.api.planKeep(keep, drop);
      if (ticket !== this.ticket) return;
      this.plan = plan;
    } catch (e) {
      if (ticket !== this.ticket) return;
      this.message = errorText(e);
      this.messageKind = "error";
    }
    this.planning = false;
    this.draw();
  }
  /** confirm does what the shown plan says. It does nothing without a plan. */
  async confirm() {
    const pair = this.targets();
    if (!pair || !this.plan || !this.selected || this.busy) return;
    const [keep, drop] = this.selected === "a" ? [
      pair.a,
      pair.b
    ] : [
      pair.b,
      pair.a
    ];
    const isPair = this.subject.kind === "pair";
    const keepName = isPair ? this.plan.keep.displayName : keep;
    this.busy = true;
    this.draw();
    let res = null;
    let failure = "";
    try {
      res = isPair ? await this.api.merge(keep, drop) : await this.api.keep(keep, drop);
    } catch (e) {
      failure = errorText(e);
    }
    this.busy = false;
    if (res === null) {
      this.message = failure;
      this.messageKind = "error";
      this.draw();
      return;
    }
    const parts = [];
    if (res.moved > 0) parts.push(`Moved ${plural(res.moved, "file", "files")} into ${keepName}.`);
    parts.push(`Moved ${plural(res.held, "file", "files")} to the holding folder.`);
    if (res.blocked > 0) parts.push(`${plural(res.blocked, "file was", "files were")} left where ${plural(res.blocked, "it is", "they are")}: a file by that name was already there.`);
    if ((res.errors ?? []).length > 0) parts.push(`Not done: ${res.errors.join("; ")}.`);
    this.resetChoice();
    this.mode = "list";
    this.message = parts.join(" ");
    this.messageKind = (res.errors ?? []).length > 0 ? "error" : "ok";
    await this.fetchReport();
  }
  /** back returns from a comparison to the list and forgets the choice. */
  back() {
    this.resetChoice();
    this.mode = "list";
    this.draw();
  }
  /** close leaves the view; the player hides it and shows the page again. */
  close() {
    this.resetChoice();
    this.mode = "list";
    this.onClose();
  }
  /** noteDuration records how long a file turned out to be when it was played,
   * and shows it beside that file in the comparison. A file shorter than its
   * twin is cut short or encoded differently. A length that is not a positive
   * number is ignored.
   */
  noteDuration(id, seconds) {
    if (!id || !Number.isFinite(seconds) || seconds <= 0) return;
    if (this.heard.get(id) === seconds) return;
    this.heard.set(id, seconds);
    if (this.comparison) this.draw();
  }
  /** act is the entry point for the player's delegated click and change
   * handler: action is a data-action value, data the element's data attributes.
   */
  async act(action, data) {
    const n = (v) => v === void 0 || v === "" ? void 0 : parseInt(v, 10);
    switch (action) {
      case "compare-pair":
        return this.openPair(n(data.index) ?? -1);
      case "compare-repeat":
        return this.openRepeat(n(data.index) ?? -1);
      case "choose":
        return this.choose(data.side === "b" ? "b" : "a", n(data.item));
      case "play":
        if (data.id) this.onPlay?.(data.id);
        return;
      case "confirm":
        return this.confirm();
      case "back":
        return this.back();
      case "close":
        return this.close();
    }
  }
  // ---- internals -----------------------------------------------------------
  resetChoice() {
    this.ticket++;
    this.subject = null;
    this.comparison = null;
    this.selected = null;
    this.plan = null;
    this.planning = false;
  }
  async fetchReport() {
    this.loading = true;
    this.draw();
    try {
      this.report = await this.api.listDuplicates();
      this.report = {
        pairs: this.report.pairs ?? [],
        repeats: this.report.repeats ?? []
      };
      this.items = repeatItems(this.report);
    } catch (e) {
      this.message = errorText(e);
      this.messageKind = "error";
    }
    this.loading = false;
    this.draw();
  }
  async openComparison(subject, a, b) {
    this.resetChoice();
    this.subject = subject;
    this.mode = "compare";
    this.message = "";
    this.messageKind = "";
    this.loading = true;
    this.draw();
    try {
      this.comparison = await this.api.compare(a, b);
    } catch (e) {
      this.message = errorText(e);
      this.messageKind = "error";
      this.mode = "list";
      this.subject = null;
    }
    this.loading = false;
    this.draw();
  }
  /** targets are the two things a choice is between: album folders or files. */
  targets() {
    if (!this.subject) return null;
    if (this.subject.kind === "pair") {
      const p = this.report.pairs[this.subject.index];
      return p ? {
        a: p.a.dir,
        b: p.b.dir
      } : null;
    }
    const it = this.items[this.subject.index];
    return it ? {
      a: it.a,
      b: it.b
    } : null;
  }
  draw() {
    this.render(this.mode === "compare" && this.comparison ? this.renderCompare(this.comparison) : this.renderList());
  }
  // ---- HTML ----------------------------------------------------------------
  messageHtml() {
    if (!this.message) return "";
    return `<div class="curate-message ${this.messageKind}">${escapeHtml(this.message)}</div>`;
  }
  renderList() {
    let html = this.messageHtml();
    if (this.loading && this.report.pairs.length === 0 && this.items.length === 0) {
      return html + '<div class="list-empty">Loading\u2026</div>';
    }
    const pairs = this.report.pairs;
    if (pairs.length === 0 && this.items.length === 0) {
      return html + '<div class="list-empty">No duplicate albums found.</div>';
    }
    if (pairs.length > 0) {
      html += `<div class="search-group"><div class="search-group-header"><span class="search-group-label">Album pairs (${pairs.length})</span></div>`;
      pairs.forEach((p, i) => html += this.renderPair(p, i));
      html += "</div>";
    }
    if (this.items.length > 0) {
      html += `<div class="search-group"><div class="search-group-header"><span class="search-group-label">Repeated inside one album (${this.items.length})</span></div>`;
      this.items.forEach((it, i) => html += this.renderRepeat(it, i));
      html += "</div>";
    }
    return html;
  }
  renderPair(p, i) {
    const reasons = (p.reasons ?? []).map((r) => `<div class="list-item-sub">${escapeHtml(r)}</div>`).join("");
    const note = p.class === "duplicate" ? "" : `<div class="list-item-sub">Probably two releases you want both of; merge will not join them.</div>`;
    return `<div class="list-item duplicate-pair"><div class="list-item-main"><div class="list-item-title">${escapeHtml(p.a.displayName)} and ${escapeHtml(p.b.displayName)}</div><div class="list-item-sub">${escapeHtml(p.class)}, score ${p.score}</div>` + reasons + note + `</div><button class="lib-btn" data-action="compare-pair" data-index="${i}">Compare</button></div>`;
  }
  renderRepeat(it, i) {
    const reasons = it.reasons.map((x) => `<div class="list-item-sub">${escapeHtml(x)}</div>`).join("");
    let html = `<div class="list-item duplicate-repeat"><div class="list-item-main"><div class="list-item-title">${escapeHtml(it.album.displayName)}: ${escapeHtml(it.title)}</div>`;
    if (it.byteIdentical) {
      const mine = this.subject?.kind === "repeat" && this.subject.index === i;
      html += reasons + this.radios(it.a, it.b, mine ? this.selected : null, i);
      if (mine) html += this.planBlock();
      html += "</div></div>";
    } else {
      html += `<div class="list-item-sub">${escapeHtml(it.a)}</div><div class="list-item-sub">${escapeHtml(it.b)}</div>` + reasons + `</div><button class="lib-btn" data-action="compare-repeat" data-index="${i}">Compare</button></div>`;
    }
    return html;
  }
  /** radios are the two "keep this one" choices. None is checked unless the
   * author chose it: there is no default.
   */
  radios(aLabel, bLabel, selected, item) {
    const name = item === void 0 ? "curate-keep" : `curate-keep-${item}`;
    const extra = item === void 0 ? "" : ` data-item="${item}"`;
    const one = (side, label) => `<label class="curate-choice"><input type="radio" name="${name}" value="${side}" data-action="choose" data-side="${side}"${extra}${selected === side ? " checked" : ""}> Keep ${escapeHtml(label)}</label>`;
    return `<div class="curate-choices">${one("a", aLabel)}${one("b", bLabel)}</div>`;
  }
  /** planBlock shows the plan (or "planning") and the confirm button. */
  planBlock() {
    let body = "";
    if (this.planning) body = '<div class="list-item-sub">Working out the plan\u2026</div>';
    else if (this.plan) body = this.subject?.kind === "pair" ? this.mergePlanHtml(this.plan) : this.keepPlanHtml(this.plan);
    const label = this.subject?.kind === "pair" ? "Merge" : "Keep this file";
    const ready = this.plan !== null && !this.busy;
    return `<div class="curate-plan">${body}${this.messageHtmlInline()}<button class="lib-btn curate-confirm" data-action="confirm"${ready ? "" : " disabled"}>${this.busy ? "Working\u2026" : label}</button></div>`;
  }
  messageHtmlInline() {
    return this.message && this.mode === "compare" ? this.messageHtml() : "";
  }
  mergePlanHtml(p) {
    const keep = escapeHtml(p.keep.displayName);
    const drop = escapeHtml(p.drop.displayName);
    const line = (s) => `<div class="list-item-sub">${s}</div>`;
    let h = line(`Merge <b>${drop}</b> into <b>${keep}</b>. Files that are not moved go to the holding folder <code>${escapeHtml(p.holding)}</code>.`);
    if (p.namesDiffer) {
      h += `<div class="curate-warn">The folder names differ: the album will be called ${keep} (the one you chose to keep). Check that is the right name.</div>`;
    }
    if ((p.onlyInKeep ?? []).length > 0) h += line(`Only in ${keep} (${drop} lacks them): ${p.onlyInKeep.map(escapeHtml).join(", ")}.`);
    if ((p.onlyInDrop ?? []).length > 0) h += line(`Only in ${drop} (${keep} lacks them): ${p.onlyInDrop.map(escapeHtml).join(", ")}.`);
    h += line(`${plural((p.moves ?? []).length, "file moves", "files move")} into ${keep}; ${plural((p.skips ?? []).length, "file is", "files are")} already there and go to the holding folder; ${(p.blocked ?? []).length} blocked.`);
    if ((p.playlists ?? []).length > 0) {
      h += line(`Playlist entries pointed at the kept tracks: ${p.playlists.map((x) => `${escapeHtml(x.name)} (${x.entries})`).join(", ")}.`);
    }
    return h + line("Nothing is deleted.");
  }
  keepPlanHtml(p) {
    const line = (s) => `<div class="list-item-sub">${s}</div>`;
    let h = line(`Keep <b>${escapeHtml(p.keep.file)}</b> and set aside <b>${escapeHtml(p.drop.file)}</b> (${escapeHtml(p.why)}).`);
    h += line(`The set-aside file moves to <code>${escapeHtml(p.heldAt)}</code>.`);
    if ((p.playlists ?? []).length > 0) {
      h += line(`Playlist entries pointed at the kept file: ${p.playlists.map((x) => `${escapeHtml(x.name)} (${x.entries})`).join(", ")}.`);
    }
    return h + line("Nothing is deleted.");
  }
  cell(files) {
    if (files.length === 0) return '<td class="curate-absent">(not in this album)</td>';
    return "<td>" + files.map((f) => {
      const pos = f.track > 0 ? `${Math.max(f.disc, 1)}-${f.track} ` : "";
      const dur = f.duration ? `, ${escapeHtml(f.duration)}` : "";
      const play = f.id ? `<button class="lib-btn curate-play" data-action="play" data-id="${escapeHtml(f.id)}" title="Play this file">\u25B6</button> ` : "";
      return `<div class="curate-file">${play}${pos}${escapeHtml(f.file.split("/").pop() ?? f.file)}${this.lengthHtml(f.id)}<span class="list-item-sub">${f.size} bytes${dur}, ${escapeHtml(f.checksum ? f.checksum.slice(0, 12) : "no checksum")}</span></div>`;
    }).join("") + "</td>";
  }
  lengthHtml(id) {
    const secs = this.heard.get(id);
    if (secs === void 0) return "";
    const h = Math.floor(secs / 3600);
    const m = Math.floor(secs % 3600 / 60);
    const sec = Math.floor(secs % 60);
    const text = h > 0 ? `${h}:${String(m).padStart(2, "0")}:${String(sec).padStart(2, "0")}` : `${m}:${String(sec).padStart(2, "0")}`;
    return ` <span class="curate-length" title="Length measured while playing">${text}</span>`;
  }
  renderCompare(c) {
    const nameA = escapeHtml(c.a.album.displayName);
    const nameB = escapeHtml(c.b.album.displayName);
    let html = `<div class="curate-head"><button class="lib-btn" data-action="back">\u2190 Back to the list</button><span class="curate-title">${nameA} and ${nameB}</span></div>` + this.messageHtmlOutsidePlan();
    html += (c.reasons ?? []).map((r) => `<div class="list-item-sub">${escapeHtml(r)}</div>`).join("");
    const marks = (m) => (m ?? []).length > 0 ? ` <span class="list-item-sub">(${m.map(escapeHtml).join(", ")})</span>` : "";
    html += `<div class="curate-table-wrap"><table class="curate-table"><thead><tr><th>Recording</th><th>${nameA}${marks(c.a.markers)}<div class="list-item-sub">${c.kind === "files" ? "file" : plural(c.a.tracks, "track", "tracks")}</div></th><th>${nameB}${marks(c.b.markers)}<div class="list-item-sub">${c.kind === "files" ? "file" : plural(c.b.tracks, "track", "tracks")}</div></th></tr></thead><tbody>`;
    for (const r of c.rows ?? []) {
      html += `<tr><td>${escapeHtml(r.title)}${r.artist ? `<div class="list-item-sub">${escapeHtml(r.artist)}</div>` : ""}</td>${this.cell(r.a ?? [])}${this.cell(r.b ?? [])}</tr>`;
    }
    html += "</tbody></table></div>";
    if (c.class !== "duplicate") {
      html += `<div class="list-item-sub">These look like two releases; merge will not join them, so there is nothing to choose.</div>`;
    } else {
      html += this.radios(c.a.album.displayName, c.b.album.displayName, this.selected) + this.planBlock();
    }
    return html;
  }
  messageHtmlOutsidePlan() {
    return this.mode === "compare" ? "" : this.messageHtml();
  }
};
function errorText(e) {
  return e instanceof Error ? e.message : String(e);
}

// audiobox_db.ts
var DB_NAME = "audiobox";
var DB_VERSION = 3;
var STORES = [
  "playlists",
  "episodes",
  "saved",
  "tracks"
];
function upgradeStores(db2) {
  for (const name of STORES) {
    if (!db2.objectStoreNames.contains(name)) {
      db2.createObjectStore(name, {
        keyPath: "id"
      });
    }
  }
}
var db;
function openDB() {
  return db ??= new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => upgradeStores(req.result);
    req.onsuccess = () => {
      req.result.onversionchange = () => {
        req.result.close();
        db = void 0;
      };
      resolve(req.result);
    };
    req.onerror = () => {
      db = void 0;
      reject(req.error);
    };
  });
}
function indexedStore(name) {
  const run = async (mode, request) => {
    const tx = (await openDB()).transaction(name, mode);
    const req = request(tx.objectStore(name));
    return new Promise((resolve, reject) => {
      tx.oncomplete = () => resolve(req.result);
      tx.onabort = tx.onerror = () => reject(tx.error);
    });
  };
  return {
    all: () => run("readonly", (s) => s.getAll()),
    get: (id) => run("readonly", (s) => s.get(id)),
    put: async (r) => {
      await run("readwrite", (s) => s.put(r));
    },
    delete: async (id) => {
      await run("readwrite", (s) => s.delete(id));
    }
  };
}

// audiobox_saved.ts
var SavedLists = class {
  lists;
  tracks;
  now;
  queue;
  constructor(lists, tracks, now = () => /* @__PURE__ */ new Date()) {
    this.lists = lists;
    this.tracks = tracks;
    this.now = now;
    this.queue = Promise.resolve();
  }
  /** list returns the saved lists, newest first. */
  async list() {
    const all = await this.lists.all();
    return all.sort((a, b) => b.savedAt.localeCompare(a.savedAt));
  }
  /** audio returns the stored audio by track id. A browser reads a copy's
   * bytes only when it is played. */
  async audio() {
    return new Map((await this.tracks.all()).map((t) => [
      t.id,
      t.audio
    ]));
  }
  /** size is the bytes of all the stored audio. */
  async size() {
    return (await this.tracks.all()).reduce((sum, t) => sum + t.audio.size, 0);
  }
  /** save stores a list and the audio of its tracks, fetching only what is not
   * already stored. A list saved before is replaced.
   *
   * Parameters:
   *   list       — the id, kind, name and tracks
   *   fetchAudio — gets one track's audio from the server
   *   progress   — told how many of the tracks are stored
   *
   * Returns:
   *   Promise<void> — rejects when a track cannot be had or the browser will
   *                   not keep it, and then nothing of this save is left
   *
   * Example:
   *   await saved.save({ id: "album:A", kind: "album", name: "A", tracks }, get);
   */
  save(list, fetchAudio, progress) {
    return this.inTurn(async () => {
      const wanted = [
        ...new Map(list.tracks.map((t) => [
          t.ID,
          t
        ])).values()
      ];
      if (wanted.length === 0) throw new Error("there are no tracks to save");
      const have = await this.audio();
      let size = 0;
      try {
        progress?.(0, wanted.length);
        for (const [done, t] of wanted.entries()) {
          let audio = have.get(t.ID);
          if (!audio) {
            audio = await fetchAudio(t);
            await this.tracks.put({
              id: t.ID,
              audio
            });
          }
          size += audio.size;
          progress?.(done + 1, wanted.length);
        }
        const stored = await this.audio();
        if (wanted.some((t) => !stored.has(t.ID))) {
          throw new Error("the saved audio was removed while saving");
        }
        await this.lists.put({
          ...list,
          size,
          savedAt: this.now().toISOString()
        });
      } catch (e) {
        await this.dropUnused().catch(() => {
        });
        throw e;
      }
      await this.dropUnused().catch((e) => console.warn("clear saved audio:", String(e)));
    });
  }
  /** remove forgets a list, and the audio no other list holds. */
  remove(id) {
    return this.inTurn(async () => {
      await this.lists.delete(id);
      await this.dropUnused();
    });
  }
  /** sweep removes audio no list holds, which a save cut off by closing the
   * page leaves. */
  sweep() {
    return this.inTurn(() => this.dropUnused());
  }
  inTurn(change) {
    const result = this.queue.then(change);
    this.queue = result.catch(() => {
    });
    return result;
  }
  async dropUnused() {
    const used = new Set((await this.lists.all()).flatMap((l) => l.tracks.map((t) => t.ID)));
    for (const t of await this.tracks.all()) {
      if (!used.has(t.id)) await this.tracks.delete(t.id);
    }
  }
};

// audiobox_playlists.ts
var indexedDBBackend = () => indexedStore("playlists");
function newId() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}
var BrowserPlaylists = class {
  backend;
  now;
  constructor(backend, now = () => /* @__PURE__ */ new Date()) {
    this.backend = backend;
    this.now = now;
  }
  /** list returns the playlists, newest first. */
  async list() {
    const all = await this.backend.all();
    return all.sort((a, b) => b.created.localeCompare(a.created)).map((p) => ({
      id: p.id,
      name: p.name,
      created: p.created,
      trackCount: p.tracks.length
    }));
  }
  /** save stores the tracks, in order, under name and returns the new id. */
  async save(name, tracks) {
    const id = newId();
    await this.backend.put({
      id,
      name,
      created: this.now().toISOString(),
      tracks
    });
    return id;
  }
  /** playable returns the playlists, newest first, whose every track has a
   * copy of its audio here, so they play with no server.
   *
   * Parameters:
   *   has (function) — whether a track's audio is held
   *
   * Returns:
   *   Promise<PlaylistInfo[]> — the playlists; an empty one is left out
   *
   * Example:
   *   await lists.playable((id) => audio.has(id));
   */
  async playable(has) {
    const held = new Set((await this.backend.all()).filter((p) => p.tracks.length > 0 && p.tracks.every((t) => has(t.ID))).map((p) => p.id));
    return (await this.list()).filter((p) => held.has(p.id));
  }
  /** load returns a playlist's tracks; it rejects when there is no such list. */
  async load(id) {
    const p = await this.backend.get(id);
    if (!p) throw new Error("playlist not found in this browser");
    return p.tracks;
  }
  delete(id) {
    return this.backend.delete(id);
  }
};

// audiobox_mediasession.ts
var SKIP_SECONDS = 10;
function mediaDetails(track) {
  return {
    title: track.Name || "(untitled)",
    artist: (track.ByArtist ?? []).map((a) => a.name).filter(Boolean).join(", "),
    album: track.InAlbum ?? "",
    artwork: [
      "192x192",
      "512x512"
    ].map((sizes) => ({
      src: `/icon-${sizes.split("x")[0]}.png`,
      sizes,
      type: "image/png"
    }))
  };
}
var MediaControls = class {
  player;
  session;
  metadata;
  constructor(player, session = globalThis.navigator?.mediaSession, metadata = (d) => new MediaMetadata(d)) {
    this.player = player;
    this.session = session;
    this.metadata = metadata;
    const jump = (to) => {
      if (!isFinite(to)) return;
      const end = isFinite(player.duration) ? player.duration : to;
      player.seek(Math.max(0, Math.min(to, end)));
    };
    const actions = [
      [
        "play",
        () => player.play()
      ],
      [
        "pause",
        () => player.pause()
      ],
      [
        "previoustrack",
        () => player.previous()
      ],
      [
        "nexttrack",
        () => player.next()
      ],
      [
        "seekbackward",
        (d) => jump(player.position - (d.seekOffset ?? SKIP_SECONDS))
      ],
      [
        "seekforward",
        (d) => jump(player.position + (d.seekOffset ?? SKIP_SECONDS))
      ],
      [
        "seekto",
        (d) => jump(d.seekTime ?? NaN)
      ]
    ];
    for (const [action, handler] of actions) {
      try {
        session?.setActionHandler(action, handler);
      } catch (_e) {
      }
    }
  }
  /** track names the track now selected; null when there is none. */
  track(track) {
    if (!this.session) return;
    this.session.metadata = track ? this.metadata(mediaDetails(track)) : null;
    if (!track) this.session.playbackState = "none";
  }
  /** playing says whether the track is playing or paused. */
  playing(playing) {
    if (this.session) {
      this.session.playbackState = playing ? "playing" : "paused";
    }
  }
  /** position reports how far into the track the player is. */
  position() {
    const { duration, position, rate } = this.player;
    if (!isFinite(duration) || duration <= 0) return;
    try {
      this.session?.setPositionState?.({
        duration,
        position: Math.min(position, duration),
        playbackRate: rate || 1
      });
    } catch (_e) {
    }
  }
};

// audiobox_playlog.ts
var PLAYLOG_KEY = "audiobox.playlog";
var PlayLog = class {
  store;
  now;
  max;
  lines;
  constructor(store, now = () => /* @__PURE__ */ new Date(), max = 300) {
    this.store = store;
    this.now = now;
    this.max = max;
    this.lines = [];
    try {
      this.lines = store?.getItem(PLAYLOG_KEY)?.split("\n").filter(Boolean) ?? [];
    } catch (_e) {
    }
  }
  /** add records line with the time of day. */
  add(line) {
    const d = this.now();
    const two = (n) => String(n).padStart(2, "0");
    const time = `${two(d.getHours())}:${two(d.getMinutes())}:${two(d.getSeconds())}.` + String(d.getMilliseconds()).padStart(3, "0");
    this.lines = [
      ...this.lines,
      `${time} ${line}`
    ].slice(-this.max);
    this.save();
  }
  /** text is the whole log, oldest line first. */
  text() {
    return this.lines.join("\n");
  }
  /** clear empties the log. */
  clear() {
    this.lines = [];
    this.save();
  }
  save() {
    try {
      this.store?.setItem(PLAYLOG_KEY, this.text());
    } catch (_e) {
    }
  }
};

// audiobox_prefetch.ts
var browserIO = {
  fetch: async (url, signal) => {
    const resp = await fetch(url, {
      signal
    });
    if (!resp.ok) throw new Error(resp.statusText);
    return resp.blob();
  },
  create: (blob) => URL.createObjectURL(blob),
  revoke: (objectUrl) => URL.revokeObjectURL(objectUrl)
};
var NextTrack = class {
  io;
  /** The track after the current one, and its copy once downloaded. */
  url;
  copy;
  abort;
  /** The track now playing from a copy. */
  playing;
  constructor(io = browserIO) {
    this.io = io;
    this.url = null;
    this.copy = null;
    this.abort = null;
    this.playing = null;
  }
  /** want says which track is next.
   *
   * Parameters:
   *   url   (string|null) — its audio address; null when nothing follows
   *   start (boolean)     — whether a download may begin now
   *
   * Example:
   *   next.want("/api/audio/1234", audio.readyState === 4);
   */
  want(url, start) {
    if (url === this.url) return;
    this.drop();
    if (!url || !start) return;
    this.url = url;
    const abort = this.abort = new AbortController();
    this.io.fetch(url, abort.signal).then((blob) => {
      if (!abort.signal.aborted) this.copy = this.io.create(blob);
    }).catch((e) => {
      if (!abort.signal.aborted) console.warn("pre-fetch:", String(e));
    });
  }
  /** take is called when url is about to play.
   *
   * Returns:
   *   string — the address to give the audio element: the downloaded copy,
   *            or url itself to stream it
   *
   * Example:
   *   audio.src = next.take("/api/audio/1234");
   */
  take(url) {
    if (this.playing?.url === url) return this.playing.copy;
    if (this.playing) this.io.revoke(this.playing.copy);
    this.playing = null;
    if (url !== this.url) return url;
    if (this.copy) {
      this.playing = {
        url,
        copy: this.copy
      };
      this.copy = null;
    }
    this.drop();
    return this.playing?.copy ?? url;
  }
  drop() {
    this.abort?.abort();
    if (this.copy) this.io.revoke(this.copy);
    this.url = this.copy = this.abort = null;
  }
};

// audiobox_theme.ts
var THEME_KEY = "audiobox.theme";
function browserStore() {
  try {
    return globalThis.localStorage;
  } catch (_e) {
    return void 0;
  }
}
function readTheme(store = browserStore()) {
  try {
    return store?.getItem(THEME_KEY) === "dark" ? "dark" : "light";
  } catch (_e) {
    return "light";
  }
}
function saveTheme(theme, store = browserStore()) {
  try {
    store?.setItem(THEME_KEY, theme);
  } catch (_e) {
  }
}
function nextTheme(theme) {
  return theme === "dark" ? "light" : "dark";
}
function themeButtonLabel(theme) {
  return theme === "dark" ? "\u2600 Light" : "\u263E Dark";
}

// audiobox_episodes.ts
var indexedEpisodes = () => indexedStore("episodes");
var SavedEpisodes = class {
  backend;
  now;
  constructor(backend, now = () => /* @__PURE__ */ new Date()) {
    this.backend = backend;
    this.now = now;
  }
  /** list returns the copies, newest first. */
  async list() {
    const all = await this.backend.all();
    return all.sort((a, b) => b.savedAt.localeCompare(a.savedAt));
  }
  /** save stores a copy of the episode; it rejects when the browser will not. */
  save(episode, audio) {
    return this.backend.put({
      id: episode.ID,
      episode,
      audio,
      listened: false,
      savedAt: this.now().toISOString()
    });
  }
  /** setListened marks a copy; it does nothing for an episode not saved. */
  async setListened(id, listened) {
    const rec = await this.backend.get(id);
    if (rec) await this.backend.put({
      ...rec,
      listened
    });
  }
  remove(id) {
    return this.backend.delete(id);
  }
  /** sweep removes every listened copy and returns how many there were. */
  async sweep() {
    const done = (await this.backend.all()).filter((r) => r.listened);
    for (const r of done) await this.backend.delete(r.id);
    return done.length;
  }
};

// audiobox_player.ts
function formatArtists(artists) {
  if (!artists || artists.length === 0) return "";
  return artists.map((a) => a.name).join(", ");
}
function formatDuration(iso) {
  if (!iso) return "";
  const m = iso.match(/PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?/);
  if (!m || !m[1] && !m[2] && !m[3]) return "";
  const h = parseInt(m[1] ?? "0", 10);
  const min = parseInt(m[2] ?? "0", 10);
  const sec = parseInt(m[3] ?? "0", 10);
  const mm = String(min).padStart(h > 0 ? 2 : 1, "0");
  const ss = String(sec).padStart(2, "0");
  return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
}
function parseDurationSecs(iso) {
  if (!iso) return 0;
  const m = iso.match(/PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?/);
  if (!m) return 0;
  const h = parseInt(m[1] ?? "0", 10);
  const min = parseInt(m[2] ?? "0", 10);
  const sec = parseInt(m[3] ?? "0", 10);
  return h * 3600 + min * 60 + sec;
}
function buildBrowseQuery(tab, item) {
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
function isFieldScopedQuery(q) {
  return /^\s*(title|name|album|artist|genre|recording_of|recording)\s*:/i.test(q);
}
var SEARCH_ALL = "results";
function addAllBar(count, albums) {
  const attr = albums ? "data-add-all-albums" : `data-group-label="${SEARCH_ALL}"`;
  return `<div class="search-group-header"><span class="search-group-label">${count} ${albums ? "albums" : "tracks"}</span><button class="drill-add-all-btn" title="Add all to queue" ${attr}>\u2295 Add All</button></div>`;
}
function scopedSearchQuery(field, text) {
  const t = text.trim();
  if (isFieldScopedQuery(t) || /^\/.*\/$/.test(t)) return t;
  return `${field}:"${t.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"`;
}
function splitGenres(s) {
  return (s ?? "").split(/[;\0]/).map((g) => g.trim()).filter(Boolean);
}
function searchResultNames(tab, tracks, text) {
  const names = /* @__PURE__ */ new Set();
  if (tab === "titles") {
    for (const t of tracks) if (t.Name) names.add(t.Name);
  } else if (tab === "genres") {
    const needle = text.trim().toLowerCase();
    const filter = !isFieldScopedQuery(text) && !/^\s*\/.*\/\s*$/.test(text);
    const byKey = /* @__PURE__ */ new Map();
    for (const t of tracks) {
      for (const g of splitGenres(t.Genre ?? "")) {
        const key = g.toLowerCase();
        if (filter && !key.includes(needle)) continue;
        const have = byKey.get(key);
        if (have === void 0 || g < have) byKey.set(key, g);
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
  return [
    ...names
  ].sort((a, b) => {
    const ka = librarianSortKey(a), kb = librarianSortKey(b);
    return ka < kb ? -1 : ka > kb ? 1 : a < b ? -1 : a > b ? 1 : 0;
  });
}
function dirOfContentURL(url) {
  const parts = url.replace(/\\/g, "/").split("/");
  parts.pop();
  return parts.join("/");
}
function shelfOf(path) {
  const top = path.replace(/\\/g, "/").split("/")[0];
  return top === "Theater" ? "theater" : top === "Books" ? "books" : "";
}
function musicOnly(tracks) {
  return tracks.filter((t) => shelfOf(t.ContentURL ?? "") === "");
}
function buildFolderTree(folders) {
  const nodes = /* @__PURE__ */ new Map();
  const ensure = (path, depth) => {
    let n = nodes.get(path);
    if (!n) {
      n = {
        path,
        depth,
        name: path.split("/").pop() ?? path,
        ownCount: 0,
        totalCount: 0,
        hasChildren: false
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
  return [
    ...nodes.values()
  ];
}
function folderIsOpen(path, open) {
  return open.get(path) ?? !path.includes("/");
}
function shownFolders(tree, open) {
  return tree.filter((n) => {
    const parts = n.path.split("/");
    return parts.slice(0, -1).every((_, i) => folderIsOpen(parts.slice(0, i + 1).join("/"), open));
  });
}
var OPEN_FOLDERS_KEY = "audiobox.openFolders";
function readOpenFolders(store) {
  try {
    const s = (store ?? globalThis.localStorage).getItem(OPEN_FOLDERS_KEY);
    return new Map(Object.entries(JSON.parse(s || "{}")));
  } catch (_e) {
    return /* @__PURE__ */ new Map();
  }
}
function saveOpenFolders(open, store) {
  try {
    (store ?? globalThis.localStorage).setItem(OPEN_FOLDERS_KEY, JSON.stringify(Object.fromEntries(open)));
  } catch (_e) {
  }
}
function librarianSortKey(name) {
  const m = name.match(/^(the|an|a)\s+(\S.*)$/i);
  return (m ? m[2] : name).toLowerCase();
}
function jumpLetter(name) {
  const c = librarianSortKey(name).trim().charAt(0).toUpperCase();
  return c >= "A" && c <= "Z" ? c : "#";
}
function literalJumpLetter(name) {
  const c = name.trim().charAt(0).toUpperCase();
  return c >= "A" && c <= "Z" ? c : "#";
}
function jumpLetters(name) {
  const sorted = jumpLetter(name);
  const literal = literalJumpLetter(name);
  return sorted === literal ? [
    sorted
  ] : [
    sorted,
    literal
  ];
}
function jumpAttrs(name) {
  const [sorted, literal] = jumpLetters(name);
  return `data-jump-letter="${sorted}"` + (literal ? ` data-jump-alt="${literal}"` : "");
}
function findJumpTarget(panel, letter) {
  return panel.querySelector(`[data-jump-letter="${letter}"]`) ?? panel.querySelector(`[data-jump-alt="${letter}"]`);
}
function renderJumpBar(letters) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ#".split("");
  return `<div class="az-bar">` + alphabet.map((l) => `<button class="az-btn" data-jump-to="${l}"${letters.has(l) ? "" : " disabled"}>${l}</button>`).join("") + `</div>`;
}
function shuffleQueue(queue, currentIndex, preserveCurrent, rng = Math.random) {
  const splitAt = preserveCurrent && currentIndex >= 0 ? currentIndex + 1 : 0;
  const played = queue.slice(0, splitAt);
  const remaining = queue.slice(splitAt);
  for (let i = remaining.length - 1; i > 0; i--) {
    const j = Math.floor(rng() * (i + 1));
    [remaining[i], remaining[j]] = [
      remaining[j],
      remaining[i]
    ];
  }
  return [
    ...played,
    ...remaining
  ];
}
function podcastEpisodeToTrack(ep) {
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
    SourceType: "podcast"
  };
}
function podcastCatchUpMax(total) {
  return Math.min(Math.max(total, 0), 100);
}
function formatPodcastDate(iso, timeZone) {
  const d = new Date(iso);
  if (!iso || isNaN(d.getTime())) return "";
  const ymd = (tz) => new Intl.DateTimeFormat("en-CA", {
    timeZone: tz,
    year: "numeric",
    month: "2-digit",
    day: "2-digit"
  }).format(d);
  const utc = ymd("UTC");
  const local = ymd(timeZone);
  return local === utc ? utc : `${utc} (${local} local)`;
}
function setStatusKind(el, kind) {
  el.classList.add("lib-status");
  el.classList.toggle("ok", kind === "ok");
  el.classList.toggle("error", kind === "error");
}
function renderPodcastBackBar(label, subLabel, writable = true) {
  const drop = writable ? `<button class="lib-btn podcast-unsubscribe-btn" data-podcast-drop="${escapeHtml(subLabel || label)}" title="Delete this show's episodes, except those marked keep">${subLabel ? "Unsubscribe" : "Delete show"}</button>` : "";
  return `<div class="drill-back-bar"><button class="drill-back-btn" data-podcast-back>\u2190 Back</button><span class="drill-context-label">\u{1F399} ${escapeHtml(label)}</span>` + drop + `</div>`;
}
function podcastRemovalQuestion(p) {
  const head = p.subscribed ? `Unsubscribe from "${p.label}"` : `Delete "${p.label}"`;
  const many = p.delete === 1 ? "episode" : "episodes";
  let q = p.delete > 0 ? `${head} and delete ${p.delete} ${many} and their files? This cannot be undone.` : `${head}?`;
  if (p.kept > 0) q += ` Episodes marked keep are left: ${p.kept}.`;
  return q;
}
function renderPodcastsTab(count, rowsHtml, formHtml) {
  return (formHtml ? `<div class="search-group">${formHtml}</div>` : "") + `<div class="search-group"><div class="search-group-header"><span class="search-group-label">Podcasts (${count})</span></div>` + rowsHtml + `</div>`;
}
function mergePodcastShows(subs, shows) {
  shows = shows ?? [];
  subs = subs ?? [];
  const byFeed = new Map(shows.map((s) => [
    s.feedURL,
    s
  ]));
  const used = /* @__PURE__ */ new Set();
  const rows = [];
  for (const sub of subs) {
    const show = byFeed.get(sub.FeedURL);
    used.add(sub.FeedURL);
    rows.push({
      label: show?.label ?? sub.Label,
      feedURL: sub.FeedURL,
      episodeCount: show?.episodeCount ?? 0,
      lastSyncedAt: show?.lastSyncedAt ?? "",
      lastError: show?.lastError ?? "",
      synced: show !== void 0,
      subLabel: sub.Label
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
      subLabel: ""
    });
  }
  return rows;
}
function formatPodcastSize(n) {
  if (!(n > 0)) return "?";
  if (n < 1e3) return `${n} B`;
  if (n < 1e6) return `${(n / 1e3).toFixed(1)} kB`;
  if (n < 1e9) return `${(n / 1e6).toFixed(1)} MB`;
  return `${(n / 1e9).toFixed(1)} GB`;
}
function podcastDurationText(ep) {
  const d = formatDuration(ep.Duration);
  if (d) return d;
  const t = Math.floor((ep.Length ?? 0) / 8e3);
  if (t <= 0) return "";
  const iso = `PT${Math.floor(t / 3600)}H${Math.floor(t % 3600 / 60)}M${t % 60}S`;
  return "~" + formatDuration(iso);
}
function renderPodcastEpisodeRow(ep, writable = true, saved = false) {
  const id = escapeHtml(ep.ID);
  const sub = [
    podcastDurationText(ep),
    formatPodcastDate(ep.Published),
    formatPodcastSize(ep.Length)
  ].filter(Boolean).join(" \xB7 ");
  const buttons = [];
  if (!writable) {
    if (ep.Status !== "new") {
      buttons.push(`<button class="podcast-ep-btn podcast-queue-btn" title="Add to the play queue" data-podcast-queue="${id}">\u2295 Queue</button>`);
      buttons.push(saved ? `<span class="lib-status ok">\u2713 saved</span>` : `<button class="podcast-ep-btn" title="Keep a copy in this browser" data-podcast-save="${id}">\u2B07 Save</button>`);
    }
  } else if (ep.Status === "new") {
    buttons.push(`<button class="podcast-ep-btn podcast-download-btn" title="Download this episode" data-podcast-download="${id}">\u2B07 Download</button>`);
  } else {
    buttons.push(`<button class="podcast-ep-btn podcast-queue-btn" title="Add to the play queue" data-podcast-queue="${id}">\u2295 Queue</button>`);
    buttons.push(ep.Status === "listened" ? `<button class="podcast-ep-btn" title="Mark unlistened" data-podcast-unlisten="${id}">\u21BA</button>` : `<button class="podcast-ep-btn" title="Mark listened" data-podcast-listen="${id}">\u2713</button>`);
    buttons.push(`<button class="podcast-ep-btn${ep.Keep ? " podcast-keep-on" : ""}" title="${ep.Keep ? "Un-keep" : "Keep (exempt from cleanup)"}" data-podcast-keep="${id}">${ep.Keep ? "\u2605" : "\u2606"}</button>`);
    buttons.push(`<button class="podcast-ep-btn" title="Move to the music library" data-podcast-migrate="${id}">\u21EA</button>`);
  }
  if (writable) {
    buttons.push(`<button class="podcast-ep-remove-btn" title="Delete" data-podcast-delete="${id}">\u2715</button>`);
  }
  return `<div class="list-item"><div class="list-item-main"><div class="list-item-title">${escapeHtml(ep.Title || "(untitled)")}</div>` + (sub ? `<div class="list-item-sub">${escapeHtml(sub)}</div>` : "") + `</div>` + buttons.join("") + `</div>`;
}
function podcastActionMessage(action, ep) {
  const t = `\u201C${ep.Title}\u201D`;
  switch (action) {
    case "download": {
      const size = ep.Length > 0 ? ` (${formatPodcastSize(ep.Length)})` : "";
      return `Downloaded ${t}${size} \u2014 it is now under Downloaded`;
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
function groupPodcastEpisodes(episodes) {
  return [
    {
      title: "Downloaded",
      items: episodes.filter((e) => e.Status === "downloaded")
    },
    {
      title: "New",
      items: episodes.filter((e) => e.Status === "new")
    },
    {
      title: "Listened",
      items: episodes.filter((e) => e.Status === "listened")
    }
  ].filter((g) => g.items.length > 0);
}
function catchUpLabel(published, k, timeZone) {
  return `Newest ${k} \xB7 back to ${formatPodcastDate(published[k - 1] ?? "", timeZone)}`;
}
function renderPodcastCatchUp(published, timeZone) {
  const max = podcastCatchUpMax(published.length);
  if (max < 1) return "";
  const dates = published.slice(0, max);
  const start = Math.min(3, max);
  return `<div class="podcast-catchup"><span class="podcast-catchup-label">${catchUpLabel(dates, start, timeZone)}</span><input type="range" class="podcast-catchup-slider" min="1" max="${max}" value="${start}" data-dates="${dates.join(",")}" /><button class="lib-btn podcast-catchup-btn">Download now</button><span class="lib-status podcast-catchup-status"></span></div>`;
}
var STYLES = `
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
var PLAYER_TEMPLATE = `
<style>${STYLES}</style>

<div class="header">
  <span class="header-title">audiobox <span class="header-version"></span></span>
  <div class="header-actions">
    <button class="theme-btn playlog-btn" title="Playback log (temporary)">Log</button>
    <button class="theme-btn theme-toggle" title="Switch between the light and dark display">\u263E Dark</button>
    <button class="shutdown-btn" title="Shut down the audiobox server">\u23FB Power Off</button>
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
    <button class="ctrl-btn curation-play-btn" title="Play or pause">\u25B6</button>
    <button class="ctrl-btn curation-next-btn" title="Next" disabled>\u23ED</button>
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
    <button class="ctrl-btn prev-btn" title="Previous">\u23EE</button>
    <button class="ctrl-btn play-pause-btn" title="Play">\u25B6</button>
    <button class="ctrl-btn next-btn" title="Next">\u23ED</button>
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
      <button class="shuffle-btn" title="Shuffle remaining tracks" disabled>\u21C4 Shuffle</button>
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
        <button class="lib-btn build-playlist-btn">Build Playlist\u2026</button>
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
function removeOwnerControls(root) {
  const controls = [
    ".scan-btn",
    ".sweep-btn",
    ".podcast-sync-btn",
    ".podcast-sweep-btn",
    ".import-opml-btn",
    ".share-btn",
    ".duplicates-btn",
    ".shutdown-btn"
  ];
  for (const sel of controls) {
    const el = root.querySelector(sel);
    if (!el) continue;
    (el.closest(".library-row") ?? el).remove();
  }
  root.querySelectorAll(".library-group").forEach((group) => {
    if (!group.querySelector(".library-row")) group.remove();
  });
}
function renderPlaylistList(server, local, writable, exportUrl, save = () => "") {
  if (server.length === 0 && local.length === 0) {
    return '<div class="list-empty">No saved playlists</div>';
  }
  const row = (pl, note, buttons) => `<div class="list-item"><div class="list-item-main"><div class="list-item-title">${escapeHtml(pl.name)}</div><div class="list-item-sub">${pl.trackCount} track${pl.trackCount !== 1 ? "s" : ""}${note}</div></div>` + buttons + `</div>`;
  const load = (attr, id) => `<button class="row-add-btn" title="Load playlist into queue" ${attr}="${escapeHtml(id)}">\u25B6</button>`;
  const remove = (attr, id) => `<button class="row-remove-btn" title="Delete playlist" ${attr}="${escapeHtml(id)}">\u2715</button>`;
  return local.map((pl) => row(pl, " \xB7 in this browser", load("data-local-load", pl.id) + remove("data-local-delete", pl.id) + save(`local:${pl.id}`, pl.name))).join("") + server.map((pl) => row(pl, "", load("data-playlist-load", pl.id) + `<a class="row-add-btn" title="Export as OPML" href="${escapeHtml(exportUrl(pl.id))}" download="${escapeHtml(pl.name)}.opml">\u21E9</a>` + (writable ? remove("data-playlist-delete", pl.id) : "") + save(`playlist:${pl.id}`, pl.name))).join("");
}
function renderSavedEpisodes(saved) {
  if (saved.length === 0) return "";
  const size = saved.reduce((sum, r) => sum + r.audio.size, 0);
  const sweepable = saved.some((r) => r.listened);
  const rows = saved.map((r) => {
    const id = escapeHtml(r.id);
    const sub = [
      r.episode.ShowLabel,
      formatPodcastSize(r.audio.size),
      r.listened ? "listened" : ""
    ].filter(Boolean).join(" \xB7 ");
    return `<div class="list-item"><div class="list-item-main"><div class="list-item-title">${escapeHtml(r.episode.Title)}</div><div class="list-item-sub">${escapeHtml(sub)}</div></div><button class="podcast-ep-btn" title="Add to the play queue" data-saved-queue="${id}">\u2295 Queue</button>` + (r.listened ? `<button class="podcast-ep-btn" title="Mark unlistened" data-saved-unlisten="${id}">\u21BA</button>` : `<button class="podcast-ep-btn" title="Mark listened" data-saved-listen="${id}">\u2713</button>`) + `<button class="podcast-ep-remove-btn" title="Remove from this browser" data-saved-remove="${id}">\u2715</button></div>`;
  }).join("");
  return `<div class="search-group"><div class="search-group-header"><span class="search-group-label">Saved in this browser (${saved.length} \xB7 ${formatPodcastSize(size)})</span><button class="lib-btn" title="Remove the listened copies" data-saved-sweep${sweepable ? "" : " disabled"}>Sweep</button></div>` + rows + `</div>`;
}
function getBaseClass() {
  if (typeof HTMLElement !== "undefined") return HTMLElement;
  return class {
  };
}
var _Base = getBaseClass();
var AudioInfoPlayer = class extends _Base {
  static get observedAttributes() {
    return [
      "api-url"
    ];
  }
  api;
  audioEl;
  /** False when the server refuses this listener's changes. */
  writable = true;
  browserPlaylists = new BrowserPlaylists(indexedDBBackend());
  /** A remote listener's copy of the next track. */
  nextTrack = new NextTrack();
  /** A remote listener's saved episodes, and the last list read from them. */
  episodeStore = new SavedEpisodes(indexedEpisodes());
  saved = /* @__PURE__ */ new Map();
  /** A remote listener's saved albums and playlists, what was last read of
   * them, and the saves under way or failed. */
  savedLists = new SavedLists(indexedStore("saved"), indexedStore("tracks"));
  offlineLists = [];
  offlineAudio = /* @__PURE__ */ new Map();
  saving = /* @__PURE__ */ new Map();
  saveFailed = /* @__PURE__ */ new Set();
  saveError = "";
  sweptSaved = false;
  /** True while the server is out of reach, for a listener on another device. */
  offline = false;
  /** The address of the saved copy now in the player. */
  savedUrl = "";
  queue = [];
  currentIndex = -1;
  /** True once playback has actually started (play() called) for the
   * current queue — as opposed to merely being primed/selected. Building a
   * queue primes currentIndex to 0 without playing anything, so shuffle
   * treats that as "nothing played yet" and reshuffles the whole queue
   * rather than pinning whatever happens to be at index 0. Reset whenever
   * a fresh queue starts (see _addToQueue's wasEmpty branch).
   */
  hasPlaybackStarted = false;
  drilldownTracks = [];
  drilldownLabel = "";
  currentBrowseTab = "albums";
  folderCache = null;
  folderOpen = readOpenFolders();
  folderEnabled = /* @__PURE__ */ new Map();
  searchResultsMap = /* @__PURE__ */ new Map();
  searchGroups = /* @__PURE__ */ new Map();
  /** Albums in the current Albums-tab search result, for Add All. */
  searchAlbums = [];
  queueVisible = true;
  libraryVisible = true;
  seekDragging = false;
  scanPollTimer = 0;
  sweepPollTimer = 0;
  podcastSyncPollTimer = 0;
  podcastSweepPollTimer = 0;
  podcastDownloadPollTimer = 0;
  podcastEpisodesMap = /* @__PURE__ */ new Map();
  podcastDrilldownLabel = "";
  /** The open show's label in subscriptions.md; empty when it has no subscription. */
  podcastDrilldownSubLabel = "";
  /** The open curation view's controller; undefined when the view is closed. */
  curation;
  /** Where the file last played from the curation view sits in the queue; -1 for none. */
  auditionIndex = -1;
  auditionId = "";
  curationSeeking = false;
  /** TEMPORARY: see audiobox_playlog.ts. */
  playLog;
  /** The lock screen and notification controls. */
  media;
  constructor() {
    super();
    const shadow = this.attachShadow({
      mode: "open"
    });
    shadow.innerHTML = PLAYER_TEMPLATE;
    this.api = new AudioInfoAPI(this.getAttribute("api-url") ?? "");
    this.audioEl = shadow.querySelector(".audio-el");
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
      previous: () => this.qs(".prev-btn").click(),
      next: () => this.qs(".next-btn").click(),
      seek: (seconds) => {
        audio.currentTime = seconds;
      }
    });
    this.qs(".theme-toggle").addEventListener("click", () => {
      const theme = nextTheme(readTheme());
      saveTheme(theme);
      this._applyTheme(theme);
    });
    this._bindControls();
    this._bindAudio();
    this._bindPlayLog();
  }
  attributeChangedCallback(name, _old, val) {
    if (name === "api-url") {
      this.api = new AudioInfoAPI(val ?? "");
    }
  }
  connectedCallback() {
    if (!isOwnerHost(location.hostname)) {
      globalThis.addEventListener("offline", () => {
        if (!this.offline) this._checkStatus();
      });
      globalThis.addEventListener("online", () => {
        if (!this.offline) return;
        this._checkStatus();
        setTimeout(() => {
          if (this.offline) this._checkStatus();
        }, 5e3);
      });
    }
    this._applyTheme(readTheme());
    this._checkStatus();
  }
  get shadow() {
    return this.shadowRoot;
  }
  qs(sel) {
    return this.shadow.querySelector(sel);
  }
  // ---- light and dark display ----------------------------------------------
  _applyTheme(theme) {
    this.classList.toggle("dark", theme === "dark");
    document.documentElement.classList.toggle("dark", theme === "dark");
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", theme === "dark" ? "#121212" : "#f0f0f0");
    this.qs(".theme-toggle").textContent = themeButtonLabel(theme);
  }
  // ---- startup: status check + init screen --------------------------------
  async _checkStatus() {
    try {
      const s = await this.api.status();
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
        if (this.queue.length === 0) this._initPlayer();
        await this._loadFolderEnabledFromServer();
        if (this.writable) this._initShareStatus();
        this._loadTab(this.currentBrowseTab);
      }
    } catch (e) {
      if (isUnreachable(e) && !isOwnerHost(location.hostname)) {
        await this._goOffline();
      } else {
        this._showOfflineScreen();
      }
    }
  }
  async _goOffline() {
    this.offline = true;
    this.writable = false;
    removeOwnerControls(this.shadow);
    applyOfflineView(this.shadow, true);
    if (![
      "albums",
      "theater",
      "books",
      "playlists",
      "podcasts"
    ].includes(this.currentBrowseTab)) {
      this.currentBrowseTab = "albums";
    }
    await this._readSaved();
    if (this.queue.length === 0) this._initPlayer();
    if (!this.shadow.querySelector(".offline-note")) {
      this.qs(".browse-panel").insertAdjacentHTML("beforebegin", renderOfflineNote());
      this.shadow.querySelector(".offline-retry-btn")?.addEventListener("click", () => this._checkStatus());
    }
    this._loadTab(this.currentBrowseTab);
  }
  _showOfflineScreen() {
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
  _showInitScreen() {
    this._overlayHTML(`
      <div class="screen">
        <h2>Welcome to audiobox</h2>
        <p>Your collection has not been set up yet.<br>
           Click Initialize to create the standard ~/Audio directory layout.</p>
        <button class="screen-btn init-btn">Initialize Collection</button>
      </div>
    `);
    this.shadow.querySelector(".init-btn")?.addEventListener("click", async () => {
      const btn = this.shadow.querySelector(".init-btn");
      btn.disabled = true;
      btn.textContent = "Initializing\u2026";
      try {
        await this.api.init();
        this._clearOverlay();
        this._initPlayer();
        this._loadTab("albums");
      } catch (e) {
        btn.disabled = false;
        btn.textContent = "Initialize Collection";
        const p = this.shadow.querySelector(".screen p");
        p.textContent = `Error: ${String(e)}`;
      }
    });
  }
  _overlayHTML(html) {
    const browsePanel = this.qs(".browse-panel");
    let overlay = this.shadow.querySelector(".overlay");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.className = "overlay";
      browsePanel.parentNode.insertBefore(overlay, browsePanel);
    }
    overlay.innerHTML = html;
    browsePanel.style.display = "none";
  }
  _clearOverlay() {
    this.shadow.querySelector(".overlay")?.remove();
    const browsePanel = this.qs(".browse-panel");
    browsePanel.style.display = "";
  }
  // ---- player init --------------------------------------------------------
  /** _initPlayer resets the now-playing panel to an idle state. */
  _initPlayer() {
    this.media.track(null);
    this.qs(".track-title").textContent = "(No track loaded)";
    this.qs(".track-sub").textContent = "";
    this.qs(".context-info").textContent = "";
    this.qs(".seek-bar").value = "0";
    this.qs(".current-time").textContent = "0:00";
    this.qs(".total-time").textContent = "0:00";
    this._refreshPlayState(false);
  }
  // ---- data loading -------------------------------------------------------
  async _loadTab(tab) {
    this.currentBrowseTab = tab;
    this.shadow.querySelectorAll(".tab").forEach((b) => {
      b.classList.toggle("active", b.dataset.tab === tab);
    });
    this._refreshShelfTabs();
    if (this.offline) {
      await this._loadOfflineTab(tab);
      return;
    }
    this._setListContent('<div class="list-empty">Loading\u2026</div>');
    try {
      const excl = this._getExcludedFolderPaths();
      if (tab === "albums" || tab === "theater" || tab === "books") {
        const shelf = tab === "albums" ? "" : tab;
        const albums = await this.api.listAlbums(excl, shelf);
        this._renderAlbumList(albums, false, this._savedSection(shelf ? `album:${shelf}` : "album"));
      } else if (tab === "folders") {
        const folders = await this.api.listFolders();
        this.folderCache = folders;
        this._renderFolderList(folders);
      } else if (tab === "playlists") {
        const lists = await this.api.listPlaylists();
        const local = this.writable ? [] : await this.browserPlaylists.list().catch((e) => {
          console.warn("list browser playlists:", e);
          return [];
        });
        this._setListContent(this._savedSection("playlist") + renderPlaylistList(lists, local, this.writable, (id) => this.api.opmlExportUrl(id), this.writable ? void 0 : (key, name) => this._saveButton(key, name)));
      } else if (tab === "podcasts") {
        await this._loadPodcastsTab();
      } else {
        const items = tab === "artists" ? await this.api.listArtists(excl) : tab === "genres" ? await this.api.listGenres(excl) : await this.api.listTitles(excl);
        this._renderStringList(items, tab);
      }
    } catch (e) {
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
  async _refreshShelfTabs() {
    for (const shelf of [
      "theater",
      "books"
    ]) {
      const btn = this.shadow.querySelector(`.tab[data-tab="${shelf}"]`);
      try {
        const any = this.offline ? this.offlineLists.some((l) => l.kind === "album" && shelfOf(l.id.slice("album:".length)) === shelf) : (await this.api.listAlbums(this._getExcludedFolderPaths(), shelf)).length > 0;
        btn?.toggleAttribute("hidden", !any);
      } catch (e) {
        console.warn(`list ${shelf}:`, e);
      }
    }
  }
  /** _loadOfflineTab lists what a tab has saved in this browser. */
  async _loadOfflineTab(tab) {
    await this._readSaved();
    this._refreshShelfTabs();
    let playable = [];
    if (tab === "playlists") {
      const saved = new Set(this.offlineLists.map((l) => l.id));
      playable = (await this.browserPlaylists.playable((id) => this.offlineAudio.has(id)).catch((e) => {
        console.warn("list browser playlists:", e);
        return [];
      })).filter((p) => !saved.has(`local:${p.id}`));
    }
    if (tab !== this.currentBrowseTab || !this.offline) return;
    if (tab === "podcasts") {
      this._setPodcastListContent(renderOfflineList(renderSavedEpisodes([
        ...this.saved.values()
      ])));
    } else if (tab === "playlists") {
      this._setListContent(renderOfflineList(this._savedSectionBody("playlist"), playable.length > 0 ? renderPlaylistList([], playable, false, () => "") : ""));
    } else {
      this._setListContent(renderOfflineList(this._savedSectionBody(tab === "theater" || tab === "books" ? `album:${tab}` : "album")));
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
  _runSearch(q) {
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
  async _searchAlbumsTab(q) {
    const trimmed = q.trim();
    if (!trimmed) return;
    this._setListContent('<div class="list-empty">Searching\u2026</div>');
    try {
      let tracks;
      if (isFieldScopedQuery(trimmed)) {
        tracks = await this.api.search(trimmed);
      } else {
        const esc = (s) => s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
        const [byAlbum, byArtist] = await Promise.all([
          this.api.search(`album:"${esc(trimmed)}"`),
          this.api.search(`artist:"${esc(trimmed)}"`)
        ]);
        tracks = [
          ...byAlbum,
          ...byArtist
        ];
      }
      if (tracks.length === 0) {
        this._setListContent('<div class="list-empty">No matching albums</div>');
        return;
      }
      const filtered = await this._albumsMatchingTracks(tracks);
      if (filtered.length === 0) {
        this._setListContent('<div class="list-empty">No matching albums</div>');
        return;
      }
      this.searchAlbums = filtered;
      this._renderAlbumList(filtered, true);
    } catch (e) {
      this._setListContent(`<div class="list-empty">${this._escHtml(String(e))}</div>`);
    }
  }
  /** _searchStringTab replaces the Artists, Genres or Titles list with the
   * artists, genres or titles matching the query, with an Add All button that queues every
   * matching track. Clicking a row drills down exactly as in the browse list.
   */
  async _searchStringTab(tab, q) {
    const trimmed = q.trim();
    if (!trimmed) return;
    this._setListContent('<div class="list-empty">Searching\u2026</div>');
    try {
      const tracks = musicOnly(await this.api.search(scopedSearchQuery(tab === "artists" ? "artist" : tab === "genres" ? "genre" : "title", trimmed)));
      const names = searchResultNames(tab, tracks, trimmed);
      if (names.length === 0) {
        this._setListContent(`<div class="list-empty">No matching ${tab}</div>`);
        return;
      }
      const shown = new Set(names);
      const matched = tab === "artists" ? tracks.filter((t) => (t.ByArtist ?? []).some((a) => shown.has(a.name))) : tab === "genres" ? tracks.filter((t) => splitGenres(t.Genre ?? "").some((g) => shown.has(g))) : tracks;
      this.searchGroups.set(SEARCH_ALL, matched);
      this.searchAlbums = [];
      this._renderStringList(names, tab, matched.length);
    } catch (e) {
      this._setListContent(`<div class="list-empty">${this._escHtml(String(e))}</div>`);
    }
  }
  /** _albumsMatchingTracks resolves a set of tracks (e.g. from a tag-based
   * search) back to the exact AlbumEntry objects they belong to, by matching
   * each track's directory against each album's `dir`. Reused by both
   * _searchAlbumsTab and _drillDownArtistAlbums so "queue this album" always
   * goes through the same exact directory-based resolution as the Albums tab.
   */
  async _albumsMatchingTracks(tracks) {
    const matchedDirs = new Set(tracks.map((t) => dirOfContentURL(t.ContentURL ?? "")));
    const tab = this.currentBrowseTab;
    const albums = await this.api.listAlbums(this._getExcludedFolderPaths(), tab === "theater" || tab === "books" ? tab : "");
    return albums.filter((a) => matchedDirs.has(a.dir));
  }
  /** _drillDownArtistAlbums shows the albums an artist appears on (each with
   * its own "add to queue" button) rather than a flat list of their
   * individual tracks, so a whole album can be queued in one click from the
   * Artists tab. Falls back to a flat track drilldown for tracks that can't
   * be resolved to an album directory (e.g. loose singles at the AudioDir
   * root).
   */
  async _drillDownArtistAlbums(artistName) {
    this._setListContent('<div class="list-empty">Loading\u2026</div>');
    try {
      const esc = (s) => s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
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
      this._setListContent(`<div class="list-empty">${this._escHtml(String(e))}</div>`);
    }
  }
  async _runGroupedSearch(q) {
    if (!q.trim()) return;
    const trimmed = q.trim();
    this._setListContent('<div class="list-empty">Searching\u2026</div>');
    this.searchResultsMap.clear();
    this.searchGroups.clear();
    try {
      const esc = (s) => s.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
      const [albumTracks, artistTracks, titleTracks, anyTracks] = await Promise.all([
        this.api.search(`album:"${esc(trimmed)}"`),
        this.api.search(`artist:"${esc(trimmed)}"`),
        this.api.search(`title:"${esc(trimmed)}"`),
        this.api.search(trimmed)
      ]);
      const seen = /* @__PURE__ */ new Set();
      const dedup = (tracks) => {
        const out = [];
        for (const t of tracks) {
          if (!seen.has(t.ID)) {
            seen.add(t.ID);
            out.push(t);
          }
        }
        return out;
      };
      const groups = [
        {
          label: "Albums",
          tracks: dedup(albumTracks)
        },
        {
          label: "Artists",
          tracks: dedup(artistTracks)
        },
        {
          label: "Titles",
          tracks: dedup(titleTracks)
        },
        {
          label: "Tracks",
          tracks: dedup(anyTracks)
        }
      ].filter((g) => g.tracks.length > 0);
      for (const g of groups) {
        this.searchGroups.set(g.label, g.tracks);
        for (const t of g.tracks) this.searchResultsMap.set(t.ID, t);
      }
      const matchingFolders = this.folderCache ? this.folderCache.filter((f) => f.name.toLowerCase().includes(trimmed.toLowerCase()) || f.path.toLowerCase().includes(trimmed.toLowerCase())) : [];
      if (groups.length === 0 && matchingFolders.length === 0) {
        this._setListContent('<div class="list-empty">No results</div>');
        return;
      }
      const html = [
        ...groups.map((g) => this._renderSearchGroup(g.label, g.tracks)),
        ...matchingFolders.length > 0 ? [
          this._renderFolderSearchGroup(matchingFolders)
        ] : []
      ].join("");
      this._setListContent(html);
    } catch (e) {
      this._setListContent(`<div class="list-empty">${this._escHtml(String(e))}</div>`);
    }
  }
  _renderSearchGroup(label, tracks) {
    const header = `<div class="search-group-header"><span class="search-group-label">${this._escHtml(label)} (${tracks.length})</span><button class="drill-add-all-btn" title="Add all to queue" data-group-label="${this._escAttr(label)}">\u2295 Add All</button></div>`;
    const items = tracks.map((t) => {
      const sub = [
        formatArtists(t.ByArtist),
        t.InAlbum
      ].filter(Boolean).join(" \xB7 ");
      return `<div class="list-item"><div class="list-item-main"><div class="list-item-title">${this._escHtml(t.Name || "(untitled)")}</div>` + (sub ? `<div class="list-item-sub">${this._escHtml(sub)}</div>` : "") + `</div><button class="row-add-btn" title="Add to queue" data-search-track-id="${this._escAttr(t.ID)}">\u2295</button><button class="row-remove-btn" title="Remove from queue" data-remove-track-id="${this._escAttr(t.ID)}">\u2296</button></div>`;
    }).join("");
    return `<div class="search-group">${header}${items}</div>`;
  }
  _renderFolderSearchGroup(folders) {
    const header = `<div class="search-group-header"><span class="search-group-label">Folders (${folders.length})</span></div>`;
    const items = folders.map((f) => `<div class="list-item"><div class="list-item-main"><div class="list-item-title">${this._escHtml(f.name)}</div><div class="list-item-sub">${this._escHtml(f.path)} \xB7 ${f.trackCount} track${f.trackCount !== 1 ? "s" : ""}</div></div><button class="row-add-btn" title="Add to queue" data-add-tab="folders" data-add-item="${this._escAttr(f.path)}">\u2295</button></div>`).join("");
    return `<div class="search-group">${header}${items}</div>`;
  }
  // ---- list rendering -----------------------------------------------------
  _setListContent(html) {
    const panel = this.qs(".list-panel");
    panel.classList.remove("podcast-view");
    panel.innerHTML = html;
  }
  /** _setPodcastListContent is _setListContent for the Podcasts tab and a
   * show's episodes, which get a taller panel so more than two rows show
   * below the sticky catch-up bar.
   */
  _setPodcastListContent(html) {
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
  _renderAlbumList(albums, addAll = false, head = "") {
    if (albums.length === 0) {
      this._setListContent(head + '<div class="list-empty">No items found</div>');
      return;
    }
    const jumpBar = renderJumpBar(new Set(albums.flatMap((a) => jumpLetters(a.displayName))));
    this._setListContent(head + (addAll ? addAllBar(albums.length, true) : "") + jumpBar + albums.map((a) => `<div class="list-item" ${jumpAttrs(a.displayName)} data-browse-tab="albums" data-browse-item="${this._escAttr(a.dir)}" data-browse-label="${this._escAttr(a.displayName)}"><div class="list-item-main"><div class="list-item-title">${this._escHtml(a.displayName)}</div></div><button class="row-add-btn" title="Add to queue" data-add-tab="albums" data-add-item="${this._escAttr(a.dir)}">\u2295</button>` + (this.writable ? "" : this._saveButton(`album:${a.dir}`, a.displayName)) + `</div>`).join(""));
  }
  _renderStringList(items, tab, addAllCount) {
    if (items.length === 0) {
      this._setListContent('<div class="list-empty">No items found</div>');
      return;
    }
    const jumpBar = renderJumpBar(new Set(items.flatMap((item) => jumpLetters(item))));
    this._setListContent((addAllCount === void 0 ? "" : addAllBar(addAllCount, false)) + jumpBar + items.map((item) => `<div class="list-item" ${jumpAttrs(item)} data-browse-tab="${this._escAttr(tab)}" data-browse-item="${this._escAttr(item)}"><div class="list-item-main"><div class="list-item-title">${this._escHtml(item)}</div></div><button class="row-add-btn" title="Add to queue" data-add-tab="${this._escAttr(tab)}" data-add-item="${this._escAttr(item)}">\u2295</button></div>`).join(""));
  }
  /** _renderFolderList renders the full folder tree as a single flat,
   * indented list — one row per directory at every depth (not just the top
   * two levels) — so a folder nested arbitrarily deep can still be selected,
   * toggled, or drilled into directly. See buildFolderTree.
   */
  _renderFolderList(folders) {
    if (folders.length === 0) {
      this._setListContent('<div class="list-empty">No folders found</div>');
      return;
    }
    const tree = buildFolderTree(folders).sort((a, b) => a.path.localeCompare(b.path));
    let html = "";
    for (const node of shownFolders(tree, this.folderOpen)) {
      const selfEnabled = this._isFolderEnabled(node.path);
      const effectiveEnabled = this._isFolderEffectivelyEnabled(node.path);
      const name = this._deslugify(node.name);
      const tCls = selfEnabled ? " on" : "";
      const addDis = effectiveEnabled ? "" : " disabled";
      const rowCls = node.depth > 0 ? " folder-child" : "";
      const indent = node.depth > 0 ? ` style="margin-left: ${node.depth * 1.25}em"` : "";
      const isOpen = folderIsOpen(node.path, this.folderOpen);
      const opener = node.hasChildren ? `<button class="folder-open-btn"${indent} aria-expanded="${isOpen}" title="${isOpen ? "Hide" : "Show"} sub-folders" data-open-folder="${this._escAttr(node.path)}">${isOpen ? "\u25BE" : "\u25B8"}</button>` : `<span class="folder-open-btn"${indent}></span>`;
      html += `<div class="list-item${rowCls}" data-browse-tab="folders" data-browse-item="${this._escAttr(node.path)}">` + opener + `<div class="list-item-main"><div class="list-item-title">${this._escHtml(name)}</div><div class="list-item-sub">${node.totalCount} track${node.totalCount !== 1 ? "s" : ""}` + (node.hasChildren ? ` \xB7 sub-folders` : "") + `</div></div><button class="folder-toggle-btn${tCls}" data-toggle-folder="${this._escAttr(node.path)}">${selfEnabled ? "ON" : "OFF"}</button><button class="row-add-btn"${addDis} title="Add to queue" data-add-tab="folders" data-add-item="${this._escAttr(node.path)}">\u2295</button></div>`;
    }
    this._setListContent(html);
  }
  /** _loadPodcastsTab fetches subscriptions and synced shows in parallel and
   * renders them in the list panel: the Subscribe form, then one row per
   * podcast (each drills down into that show's episodes). Callable directly
   * (e.g. after adding a subscription) as well as from _loadTab.
   */
  async _loadPodcastsTab() {
    try {
      const [subs, shows] = await Promise.all([
        this.api.listPodcastSubscriptions(),
        this.api.listPodcastShows()
      ]);
      const rows = mergePodcastShows(subs, shows);
      this._setPodcastListContent(renderSavedEpisodes([
        ...this.saved.values()
      ]) + renderPodcastsTab(rows.length, this._renderPodcastRows(rows), this.writable ? this._renderPodcastSubscribeForm() : ""));
    } catch (e) {
      if (isUnreachable(e) && !this.writable) {
        await this._goOffline();
        return;
      }
      this._setPodcastListContent(renderSavedEpisodes([
        ...this.saved.values()
      ]) + `<div class="list-empty">${this._escHtml(String(e))}</div>`);
    }
  }
  _renderPodcastSubscribeForm() {
    return `<div class="search-group-header"><span class="search-group-label">Subscribe</span></div><div class="podcast-subscribe-row"><input type="text" class="podcast-subscribe-label" placeholder="Show label" /><input type="url" class="podcast-subscribe-url" placeholder="Feed URL" /><button class="lib-btn podcast-subscribe-btn">Add</button></div><span class="lib-status podcast-subscribe-status"></span>`;
  }
  /** _renderPodcastRows draws one clickable row per podcast; clicking opens
   * its episodes (the data-podcast-show click handler).
   */
  _renderPodcastRows(rows) {
    if (rows.length === 0) {
      return this.writable ? '<div class="list-empty">No podcasts yet \u2014 add a subscription above, then Sync Podcasts (Library panel).</div>' : '<div class="list-empty">No podcasts yet</div>';
    }
    return rows.map((r) => {
      const detail = r.synced ? `${r.episodeCount} episode${r.episodeCount !== 1 ? "s" : ""}` + (r.lastSyncedAt ? ` \xB7 synced ${this._escHtml(formatPodcastDate(r.lastSyncedAt))}` : "") : this.writable ? "not synced yet \u2014 press Sync Podcasts" : "not synced yet";
      return `<div class="list-item podcast-row" data-podcast-show="${this._escAttr(r.label)}" data-podcast-sub="${this._escAttr(r.subLabel)}" title="${this._escAttr(r.feedURL)}"><div class="list-item-main"><div class="list-item-title">${this._escHtml(r.label)}</div><div class="list-item-sub">${detail}` + (r.lastError ? ` \xB7 error: ${this._escHtml(r.lastError)}` : "") + `</div></div><span class="podcast-row-open" aria-hidden="true">\u203A</span></div>`;
    }).join("");
  }
  /** _drillDownPodcastShow fetches a show's episodes and renders them
   * grouped by status (New / Downloaded / Listened) in the list panel.
   */
  async _drillDownPodcastShow(label, subLabel) {
    if (subLabel !== void 0) this.podcastDrilldownSubLabel = subLabel;
    this._setListContent('<div class="list-empty">Loading\u2026</div>');
    try {
      const episodes = await this.api.listPodcastShowEpisodes(label);
      this._showPodcastEpisodes(label, episodes ?? []);
    } catch (e) {
      this._setListContent(`<div class="list-empty">${this._escHtml(String(e))}</div>`);
    }
  }
  _showPodcastEpisodes(label, episodes) {
    this.podcastDrilldownLabel = label;
    this.podcastEpisodesMap.clear();
    for (const ep of episodes) this.podcastEpisodesMap.set(ep.ID, ep);
    const backBar = renderPodcastBackBar(label, this.podcastDrilldownSubLabel, this.writable);
    const groups = groupPodcastEpisodes(episodes);
    if (groups.length === 0) {
      this._setPodcastListContent(backBar + (this.writable ? '<div class="list-empty">No episodes yet \u2014 press Sync Podcasts (Library panel).</div>' : '<div class="list-empty">No episodes yet</div>'));
      return;
    }
    const body = groups.map((g) => `<div class="search-group-header"><span class="search-group-label">${g.title} (${g.items.length})</span></div>` + g.items.map((ep) => this._renderPodcastEpisodeRow(ep)).join("")).join("");
    const dated = episodes.map((e) => e.Published).filter(Boolean).sort().reverse();
    const catchUp = this.writable ? renderPodcastCatchUp(dated) : `<div class="podcast-catchup"><span class="lib-status podcast-catchup-status"></span></div>`;
    this._setPodcastListContent(backBar + catchUp + body);
  }
  _renderPodcastEpisodeRow(ep) {
    return renderPodcastEpisodeRow(ep, this.writable, this.saved.has(ep.ID));
  }
  /** _handlePodcastEpisodeAction dispatches a click on one of an episode
   * row's action buttons (identified by which data-podcast-* attribute is
   * present) to the matching API call, then refreshes the current show's
   * episode list so the row reflects the new state. Queueing is the one
   * action that doesn't change episode state server-side, so it skips the
   * refresh.
   */
  async _handlePodcastEpisodeAction(btn) {
    const d = btn.dataset;
    const id = d.podcastDownload ?? d.podcastQueue ?? d.podcastListen ?? d.podcastUnlisten ?? d.podcastKeep ?? d.podcastMigrate ?? d.podcastSave ?? d.podcastDelete ?? "";
    const before = this.podcastEpisodesMap.get(id);
    if (!before) return;
    const panel = this.qs(".list-panel");
    let action;
    let after = before;
    try {
      if (d.podcastSave !== void 0) {
        await this._saveEpisode(before, btn);
        return;
      } else if (d.podcastDownload !== void 0) {
        action = "download";
        this._setCatchUpStatus(`Downloading \u201C${before.Title}\u201D\u2026`, "");
        btn.setAttribute("disabled", "");
        after = await this.api.downloadPodcastEpisode(id);
      } else if (d.podcastQueue !== void 0) {
        this._addToQueue([
          podcastEpisodeToTrack(before)
        ]);
        this._setCatchUpStatus(podcastActionMessage("queue", before), "ok");
        return;
      } else if (d.podcastListen !== void 0) {
        action = "listen";
        await this.api.markPodcastEpisodeListened(id);
      } else if (d.podcastUnlisten !== void 0) {
        action = "unlisten";
        await this.api.markPodcastEpisodeUnlistened(id);
      } else if (d.podcastKeep !== void 0) {
        action = "keep";
        after = {
          ...before,
          Keep: !before.Keep
        };
        await this.api.setPodcastEpisodeKeep(id, after.Keep);
      } else if (d.podcastMigrate !== void 0) {
        action = "migrate";
        const dest = prompt("Migrate to which folder under your audio library? (e.g. Classical/Lectures)");
        if (dest === null || !dest.trim()) return;
        await this.api.migratePodcastEpisode(id, dest.trim());
      } else if (d.podcastDelete !== void 0) {
        action = "delete";
        if (!confirm("Delete this episode and its downloaded file?")) return;
        await this.api.deletePodcastEpisode(id);
      } else {
        return;
      }
      const scrollTop = panel.scrollTop;
      await this._drillDownPodcastShow(this.podcastDrilldownLabel);
      this.qs(".list-panel").scrollTop = scrollTop;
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
  async _readSaved() {
    try {
      const list = await this.episodeStore.list();
      this.saved = new Map(list.map((r) => [
        r.id,
        r
      ]));
    } catch (e) {
      console.warn("list saved episodes:", String(e));
    }
    await this._readSavedLists();
  }
  async _readSavedLists() {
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
  _saveButton(key, name) {
    const state = this.saving.get(key) ?? (this.saveFailed.has(key) ? "failed" : this.offlineLists.some((l) => l.id === key) ? "saved" : "");
    return renderSaveButton(key, name, state);
  }
  _savedSectionBody(kind) {
    const [of, shelf = ""] = kind.split(":");
    const lists = this.offlineLists.filter((l) => l.kind === of && (of !== "album" || shelfOf(l.id.slice("album:".length)) === shelf));
    const ids = new Set(lists.flatMap((l) => l.tracks.map((t) => t.ID)));
    let size = 0;
    for (const id of ids) size += this.offlineAudio.get(id)?.size ?? 0;
    const error = this.saveError ? `<div class="list-empty"><span class="lib-status error">${escapeHtml(this.saveError)}</span></div>` : "";
    return error + renderSavedLists(lists, size);
  }
  /** _savedSection heads the Albums or Playlists tab of a remote listener. */
  _savedSection(kind) {
    if (this.writable) return "";
    return `<div data-offline-section="${kind}">${this._savedSectionBody(kind)}</div>`;
  }
  /** _refreshSaved redraws the Save buttons and the saved list where they
   * are, leaving the rest of what is listed as it is. */
  _refreshSaved() {
    this.shadow.querySelectorAll("[data-offline-section]").forEach((el) => {
      el.innerHTML = this._savedSectionBody(el.dataset.offlineSection);
    });
    this.shadow.querySelectorAll("[data-offline-save]").forEach((el) => {
      el.outerHTML = this._saveButton(el.dataset.offlineSave, el.dataset.offlineName);
    });
  }
  async _saveList(key, name) {
    if (this.saving.has(key)) return;
    this.saving.set(key, "\u2026");
    this.saveFailed.delete(key);
    this.saveError = "";
    this._refreshSaved();
    const at = key.indexOf(":");
    const from = key.slice(0, at), id = key.slice(at + 1);
    try {
      const tracks = from === "album" ? await this.api.listAlbumTracks(id) : from === "playlist" ? await this.api.loadPlaylist(id) : await this.browserPlaylists.load(id);
      await this.savedLists.save({
        id: key,
        kind: from === "album" ? "album" : "playlist",
        name,
        tracks
      }, async (t) => {
        const resp = await fetch(this.api.audioUrl(t.ID));
        if (!resp.ok) throw new Error(resp.statusText);
        return resp.blob();
      }, (done, total) => {
        this.saving.set(key, `${done}/${total}`);
        this._refreshSaved();
      });
    } catch (e) {
      const why = e instanceof DOMException && e.name === "QuotaExceededError" ? "there is not enough space in this browser" : String(e);
      this.saveFailed.add(key);
      this.saveError = `Could not save \u201C${name}\u201D: ${why}`;
    }
    this.saving.delete(key);
    await this._readSavedLists();
    this._refreshSaved();
    this._prefetchNext();
  }
  async _handleOfflineAction(btn) {
    const d = btn.dataset;
    if (d.offlineSave !== void 0) {
      await this._saveList(d.offlineSave, d.offlineName ?? "");
    } else if (d.offlineLoad !== void 0) {
      const list = this.offlineLists.find((l) => l.id === d.offlineLoad);
      if (list) this._addToQueue(list.tracks);
    } else if (d.offlineRemove !== void 0) {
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
  async _saveEpisode(ep, btn) {
    btn.setAttribute("disabled", "");
    this._setCatchUpStatus(`Saving \u201C${ep.Title}\u201D\u2026`, "");
    try {
      const resp = await fetch(this.api.podcastEpisodeAudioUrl(ep.ID));
      if (!resp.ok) throw new Error(resp.statusText);
      await this.episodeStore.save(ep, await resp.blob());
    } catch (e) {
      btn.removeAttribute("disabled");
      this._setCatchUpStatus(`Could not save \u201C${ep.Title}\u201D: ${String(e)}`, "error");
      return;
    }
    await this._readSaved();
    this._prefetchNext();
    if (btn.isConnected) {
      btn.outerHTML = '<span class="lib-status ok">\u2713 saved</span>';
    }
    this._setCatchUpStatus(`Saved \u201C${ep.Title}\u201D in this browser`, "ok");
  }
  async _setSavedListened(id, listened) {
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
  async _savedChanged() {
    await this._readSaved();
    if (this.offline) {
      if (this.currentBrowseTab === "podcasts") await this._loadOfflineTab("podcasts");
      return;
    }
    if (this.currentBrowseTab === "podcasts" && this.shadow.querySelector("[data-saved-queue], [data-podcast-show]")) {
      await this._loadPodcastsTab();
    }
  }
  async _handleSavedAction(btn) {
    const d = btn.dataset;
    try {
      if (d.savedQueue !== void 0) {
        const rec = this.saved.get(d.savedQueue);
        if (rec) this._addToQueue([
          podcastEpisodeToTrack(rec.episode)
        ]);
      } else if (d.savedListen !== void 0) {
        await this._setSavedListened(d.savedListen, true);
      } else if (d.savedUnlisten !== void 0) {
        await this._setSavedListened(d.savedUnlisten, false);
      } else if (d.savedRemove !== void 0) {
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
  _setCatchUpStatus(text, cls) {
    const el = this.shadow.querySelector(".podcast-catchup-status");
    if (!el) return;
    el.classList.remove("ok", "error");
    if (cls) el.classList.add(cls);
    el.textContent = text;
  }
  /** _startPodcastCatchUp starts the server-side download of the current
   * show's newest N episodes (N from the slider), polls its progress into
   * the status line, and reloads the episode list when it finishes so the
   * new ⊕ buttons appear.
   */
  async _startPodcastCatchUp() {
    const label = this.podcastDrilldownLabel;
    const slider = this.qs(".podcast-catchup-slider");
    const btn = this.qs(".podcast-catchup-btn");
    const dates = (slider.dataset.dates ?? "").split(",");
    const since = dates[parseInt(slider.value, 10) - 1];
    btn.disabled = true;
    this._setCatchUpStatus("Starting\u2026", "");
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
          this._setCatchUpStatus(s.total ? `Downloading ${s.done ?? 0} of ${s.total}\u2026` : "Downloading\u2026", "");
          return;
        }
        clearInterval(this.podcastDownloadPollTimer);
        this.podcastDownloadPollTimer = 0;
        let text = "";
        let cls = "ok";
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
        if (this.podcastDrilldownLabel === label) {
          await this._drillDownPodcastShow(label);
          this._setCatchUpStatus(text, cls);
        }
      } catch (e) {
        console.warn("podcast download poll:", e);
      }
    }, 1e3);
  }
  async _handleAddPodcastSubscription() {
    const labelInput = this.qs(".podcast-subscribe-label");
    const urlInput = this.qs(".podcast-subscribe-url");
    const status = this.qs(".podcast-subscribe-status");
    const setStatus = (text, error) => {
      status.classList.toggle("error", error);
      status.textContent = text;
    };
    const label = labelInput.value.trim();
    const feedURL = urlInput.value.trim();
    if (!label || !feedURL) {
      setStatus("Label and feed URL are both required.", true);
      return;
    }
    setStatus("Adding\u2026", false);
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
  async _handleRemovePodcast(label) {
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
  _showDrilldown(tracks, label) {
    this.drilldownTracks = tracks;
    this.drilldownLabel = label;
    const backBar = `<div class="drill-back-bar"><button class="drill-back-btn">\u2190 Back</button><span class="drill-context-label">${this._escHtml(label)}</span>` + (tracks.length > 0 ? `<button class="drill-add-all-btn">\u2295 Add All</button>` : "") + `</div>`;
    if (tracks.length === 0) {
      this._setListContent(backBar + '<div class="list-empty">No results</div>');
      return;
    }
    const items = tracks.map((t, i) => {
      const sub = [
        formatArtists(t.ByArtist),
        t.InAlbum
      ].filter(Boolean).join(" \xB7 ");
      return `<div class="list-item"><div class="list-item-main"><div class="list-item-title">${this._escHtml(t.Name || "(untitled)")}</div>` + (sub ? `<div class="list-item-sub">${this._escHtml(sub)}</div>` : "") + `</div><button class="row-add-btn" title="Add to queue" data-drilldown-index="${i}">\u2295</button></div>`;
    }).join("");
    this._setListContent(backBar + items);
  }
  /** _drillDownFolder fetches all tracks under a folder path and renders them in the list panel. */
  _drillDownFolder(path) {
    this._setListContent('<div class="list-empty">Loading\u2026</div>');
    const parts = path.replace(/\\/g, "/").split("/").filter(Boolean);
    const label = `\u{1F4C1} ${parts[parts.length - 1] || path}`;
    this.api.listFolderTracks(path).then((tracks) => this._showDrilldown(tracks, label)).catch((err) => this._setListContent(`<div class="list-empty">${this._escHtml(String(err))}</div>`));
  }
  /** _drillDownAlbum fetches all tracks under an album directory and renders them
   * in the list panel. Uses the exact directory rather than a tag-based search so
   * a tag/directory-name mismatch or a similarly-named sibling album never causes
   * wrong or missing tracks.
   */
  _drillDownAlbum(dir, label) {
    this._setListContent('<div class="list-empty">Loading\u2026</div>');
    this.api.listAlbumTracks(dir).then((tracks) => this._showDrilldown(tracks, label)).catch((err) => this._setListContent(`<div class="list-empty">${this._escHtml(String(err))}</div>`));
  }
  /** _drillDown fetches tracks for a browse item and renders them in the list panel. */
  _drillDown(tab, item) {
    this._setListContent('<div class="list-empty">Loading\u2026</div>');
    const q = buildBrowseQuery(tab, item);
    const label = `${tab}: ${item}`;
    this.api.search(q).then((tracks) => this._showDrilldown(musicOnly(tracks), label)).catch((err) => this._setListContent(`<div class="list-empty">${this._escHtml(String(err))}</div>`));
  }
  /** _drillDownGenre lists the tracks of one genre. It asks /api/tracks, a
   * whole-genre match, rather than searching: a search for "Rock" would also
   * return "Alternative Rock".
   */
  _drillDownGenre(genre) {
    this._setListContent('<div class="list-empty">Loading\u2026</div>');
    this.api.queryTracks({
      genre,
      excludeFolders: this._getExcludedFolderPaths()
    }).then((tracks) => this._showDrilldown(musicOnly(tracks), `genres: ${genre}`)).catch((err) => this._setListContent(`<div class="list-empty">${this._escHtml(String(err))}</div>`));
  }
  /** _audioSrcFor resolves the streaming URL for a queue entry: the podcast
   * episode audio endpoint for a podcast track, the regular library audio
   * endpoint for everything else. See podcastEpisodeToTrack/QueueTrack.
   */
  _audioSrcFor(info) {
    const url = this._audioUrlFor(info);
    if (this.writable) return url;
    const streamed = this.nextTrack.take(url);
    const copy = info.SourceType === "podcast" ? this.saved.get(info.ID)?.audio : this.offlineAudio.get(info.ID);
    if (this.savedUrl) URL.revokeObjectURL(this.savedUrl);
    this.savedUrl = copy ? URL.createObjectURL(copy) : "";
    return this.savedUrl || streamed;
  }
  _audioUrlFor(info) {
    return info.SourceType === "podcast" ? this.api.podcastEpisodeAudioUrl(info.ID) : this.api.audioUrl(info.ID);
  }
  /** _prefetchNext keeps a remote listener's copy matched to the queue. A
   * download begins only when the current track has all it needs to play.
   */
  _prefetchNext() {
    if (this.writable) return;
    const next = this.currentIndex < 0 ? void 0 : this.queue[this.currentIndex + 1];
    this.nextTrack.want(next && !(next.SourceType === "podcast" ? this.saved.has(next.ID) : this.offlineAudio.has(next.ID)) ? this._audioUrlFor(next) : null, this.hasPlaybackStarted && this.audioEl.readyState === 4);
  }
  /** _addToQueue appends tracks to the playback queue without starting playback.
   * When the queue was empty the first track is primed in the player but not played.
   *
   * Parameters:
   *   tracks (QueueTrack[]) — tracks to append
   */
  _addToQueue(tracks) {
    if (tracks.length === 0) return;
    const wasEmpty = this.queue.length === 0 && this.currentIndex < 0;
    this.queue = [
      ...this.queue,
      ...tracks
    ];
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
  _shuffleQueue() {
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
  _playIndex(index) {
    if (index < 0 || index >= this.queue.length) return;
    this.currentIndex = index;
    const info = this.queue[index];
    this.audioEl.src = this._audioSrcFor(info);
    this.playLog.add(`track ${index + 1}/${this.queue.length} "${info.Name}" from ${this.audioEl.src.startsWith("blob:") ? "downloaded copy" : "network"}`);
    this.audioEl.play().catch((e) => this.playLog.add(`play() refused: ${e}`));
    this._showNowPlaying(info);
    this._updateQueuePanel();
  }
  _showNowPlaying(info) {
    this.qs(".track-title").textContent = info.Name || "(untitled)";
    const sub = [
      formatArtists(info.ByArtist),
      info.InAlbum
    ].filter(Boolean).join(" \u2014 ");
    this.qs(".track-sub").textContent = sub;
    const parts = (info.ContentURL ?? "").replace(/\\/g, "/").split("/");
    const folder = parts.length >= 2 ? parts[parts.length - 2] : "";
    this.qs(".context-info").textContent = folder ? `\u{1F4C1} ${folder}` : "";
    this._syncCurationBar();
    this.media.track(info);
  }
  _refreshPlayState(playing) {
    this.qs(".play-pause-btn").textContent = playing ? "\u23F8" : "\u25B6";
    this.qs(".prev-btn").disabled = this.currentIndex <= 0;
    this.qs(".next-btn").disabled = this.currentIndex >= this.queue.length - 1;
    this._syncCurationBar();
  }
  _updateQueuePanel() {
    const list = this.qs(".queue-list");
    const title = this.qs(".queue-title");
    const shuffleBtn = this.qs(".shuffle-btn");
    const clearBtn = this.qs(".clear-queue-btn");
    const savePlaylistBtn = this.qs(".save-playlist-btn");
    this._prefetchNext();
    shuffleBtn.disabled = this.queue.length === 0;
    clearBtn.disabled = this.queue.length === 0;
    savePlaylistBtn.disabled = this.queue.length === 0;
    if (this.queue.length === 0) {
      list.innerHTML = '<div class="list-empty">No tracks queued</div>';
      title.textContent = "Queue";
      return;
    }
    const totalSecs = this.queue.reduce((sum, t) => sum + parseDurationSecs(t.Duration), 0);
    const totalStr = totalSecs > 0 ? this._fmtSecs(totalSecs) : "";
    title.textContent = totalStr ? `Queue (${this.queue.length} \xB7 ~${totalStr})` : `Queue (${this.queue.length})`;
    list.innerHTML = this.queue.map((t, i) => {
      const cls = i === this.currentIndex ? " current" : "";
      return `<div class="queue-item${cls}" data-queue-index="${i}"><span class="queue-item-name">${this._escHtml(t.Name || "(untitled)")}</span><button class="queue-remove-btn" data-remove-index="${i}">\xD7</button></div>`;
    }).join("");
  }
  // ---- TEMPORARY playback log ----------------------------------------------
  _bindPlayLog() {
    let store;
    try {
      store = globalThis.localStorage;
    } catch (_e) {
      store = void 0;
    }
    this.playLog = new PlayLog(store);
    const audio = this.audioEl;
    const note = (what) => {
      const b = audio.buffered;
      const to = b?.length ? b.end(b.length - 1).toFixed(1) : "-";
      this.playLog.add(`${what} t=${audio.currentTime?.toFixed(1)} buffered=${to} ready=${audio.readyState} net=${audio.networkState} ${globalThis.document?.visibilityState}` + (audio.error ? ` error=${audio.error.code} ${audio.error.message}` : ""));
    };
    for (const event of [
      "play",
      "playing",
      "pause",
      "ended",
      "stalled",
      "waiting",
      "error",
      "abort"
    ]) {
      audio.addEventListener(event, () => note(event));
    }
    let last = 0;
    audio.addEventListener("timeupdate", () => {
      if (Date.now() - last < 1e4) return;
      last = Date.now();
      note("progress");
    });
    globalThis.document?.addEventListener("visibilitychange", () => note("visibility"));
    globalThis.document?.addEventListener("freeze", () => note("freeze"));
    globalThis.document?.addEventListener("resume", () => note("resume"));
    for (const event of [
      "online",
      "offline",
      "pagehide",
      "pageshow"
    ]) {
      globalThis.addEventListener(event, () => note(event));
    }
    note("player opened");
    const panel = this.qs(".playlog-panel");
    const text = this.qs(".playlog-text");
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
  _bindAudio() {
    this.audioEl.addEventListener("play", () => {
      this.hasPlaybackStarted = true;
      this._refreshPlayState(true);
      this.media.playing(true);
    });
    this.audioEl.addEventListener("pause", () => {
      this._refreshPlayState(false);
      if (this.currentIndex >= 0) this.media.playing(false);
    });
    for (const event of [
      "loadedmetadata",
      "play",
      "pause",
      "seeked",
      "ratechange"
    ]) {
      this.audioEl.addEventListener(event, () => this.media.position());
    }
    for (const event of [
      "playing",
      "canplaythrough"
    ]) {
      this.audioEl.addEventListener(event, () => this._prefetchNext());
    }
    this.audioEl.addEventListener("ended", () => {
      const finished = this.queue[this.currentIndex];
      if (finished?.SourceType === "podcast" && !this.writable) {
        this._setSavedListened(finished.ID, true);
      } else if (finished?.SourceType === "podcast") {
        this.api.markPodcastEpisodeListened(finished.ID).catch((e) => console.warn("mark podcast episode listened:", e));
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
      const pct = this.audioEl.currentTime / this.audioEl.duration * 100;
      this.qs(".seek-bar").value = String(pct);
      this.qs(".current-time").textContent = this._fmtSecs(this.audioEl.currentTime);
      this.qs(".total-time").textContent = this._fmtSecs(this.audioEl.duration);
      this._syncCurationTime();
    });
    this.audioEl.addEventListener("loadedmetadata", () => {
      if (!isNaN(this.audioEl.duration)) {
        this.qs(".total-time").textContent = this._fmtSecs(this.audioEl.duration);
      }
      this._syncCurationTime();
      const cur = this.queue[this.currentIndex];
      if (cur) this.curation?.noteDuration(cur.ID, this.audioEl.duration);
    });
  }
  // ---- UI control binding -------------------------------------------------
  _bindControls() {
    this.shadow.querySelectorAll(".tab").forEach((btn) => {
      btn.addEventListener("click", () => this._loadTab(btn.dataset.tab));
    });
    const searchInput = this.qs(".search-bar input");
    this.qs(".search-btn").addEventListener("click", () => this._runSearch(searchInput.value));
    searchInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        this._runSearch(searchInput.value);
      }
    });
    this.qs(".list-panel").addEventListener("input", (e) => {
      const t = e.target;
      if (t.classList?.contains("podcast-catchup-slider")) {
        const out = this.shadow.querySelector(".podcast-catchup-label");
        const dates = (t.dataset.dates ?? "").split(",");
        if (out) out.textContent = catchUpLabel(dates, parseInt(t.value, 10));
      }
    });
    this.qs(".list-panel").addEventListener("click", (e) => {
      const offlineBtn = e.target.closest("[data-offline-save], [data-offline-load], [data-offline-remove]");
      if (offlineBtn) {
        this._handleOfflineAction(offlineBtn);
        return;
      }
      const savedBtn = e.target.closest("[data-saved-queue], [data-saved-listen], [data-saved-unlisten], [data-saved-remove], [data-saved-sweep]");
      if (savedBtn) {
        this._handleSavedAction(savedBtn);
        return;
      }
      const podcastBtn = e.target.closest("[data-podcast-download], [data-podcast-queue], [data-podcast-listen], [data-podcast-unlisten], [data-podcast-keep], [data-podcast-migrate], [data-podcast-delete], [data-podcast-save]");
      if (podcastBtn) {
        this._handlePodcastEpisodeAction(podcastBtn);
        return;
      }
      if (e.target.closest(".podcast-catchup-btn")) {
        this._startPodcastCatchUp();
        return;
      }
      if (e.target.closest(".podcast-subscribe-btn")) {
        this._handleAddPodcastSubscription();
        return;
      }
      if (e.target.closest("[data-podcast-back]")) {
        this._loadTab("podcasts");
        return;
      }
      const unsubEl = e.target.closest("[data-podcast-drop]");
      if (unsubEl) {
        this._handleRemovePodcast(unsubEl.dataset.podcastDrop ?? "");
        return;
      }
      const showEl = e.target.closest("[data-podcast-show]");
      if (showEl) {
        this._drillDownPodcastShow(showEl.dataset.podcastShow ?? "", showEl.dataset.podcastSub ?? "");
        return;
      }
      const jumpBtn = e.target.closest("[data-jump-to]");
      if (jumpBtn) {
        if (jumpBtn.disabled) return;
        const letter = jumpBtn.dataset.jumpTo;
        const panel = this.qs(".list-panel");
        const target = findJumpTarget(panel, letter);
        if (target) {
          const azBar = panel.querySelector(".az-bar");
          const stickyOffset = azBar?.getBoundingClientRect().height ?? 0;
          let spacer = panel.querySelector(".jump-spacer");
          if (!spacer) {
            spacer = document.createElement("div");
            spacer.className = "jump-spacer";
            panel.appendChild(spacer);
          }
          spacer.style.height = `${panel.clientHeight}px`;
          panel.scrollTop += target.getBoundingClientRect().top - panel.getBoundingClientRect().top - stickyOffset;
        }
        return;
      }
      const openBtn = e.target.closest("[data-open-folder]");
      if (openBtn) {
        const path = openBtn.dataset.openFolder;
        this.folderOpen.set(path, !folderIsOpen(path, this.folderOpen));
        saveOpenFolders(this.folderOpen);
        if (this.folderCache) this._renderFolderList(this.folderCache);
        return;
      }
      const toggleBtn = e.target.closest("[data-toggle-folder]");
      if (toggleBtn) {
        const path = toggleBtn.dataset.toggleFolder;
        this.folderEnabled.set(path, !this._isFolderEnabled(path));
        if (this.writable) {
          this.api.setExcludedFolders(this._getExcludedFolderPaths()).catch((e2) => console.warn("save folder exclusions:", e2));
        }
        if (this.folderCache) this._renderFolderList(this.folderCache);
        this._refreshShelfTabs();
        const activeTab = this.shadow.querySelector(".tab.active");
        const activeTabName = activeTab?.dataset.tab;
        if (activeTabName && activeTabName !== "folders") {
          this._loadTab(activeTabName);
        }
        return;
      }
      const plLoadBtn = e.target.closest("[data-playlist-load]");
      if (plLoadBtn) {
        const id = plLoadBtn.dataset.playlistLoad;
        this.api.loadPlaylist(id).then((tracks) => this._addToQueue(tracks)).catch((err) => console.warn("load playlist:", String(err)));
        return;
      }
      const localLoad = e.target.closest("[data-local-load]");
      if (localLoad) {
        this.browserPlaylists.load(localLoad.dataset.localLoad).then((tracks) => this._addToQueue(tracks)).catch((err) => console.warn("load playlist:", String(err)));
        return;
      }
      const localDelete = e.target.closest("[data-local-delete]");
      if (localDelete) {
        if (!confirm("Delete this playlist?")) return;
        this.browserPlaylists.delete(localDelete.dataset.localDelete).then(() => this._loadTab("playlists")).catch((err) => console.warn("delete playlist:", String(err)));
        return;
      }
      const plDelBtn = e.target.closest("[data-playlist-delete]");
      if (plDelBtn) {
        const id = plDelBtn.dataset.playlistDelete;
        if (!confirm("Delete this playlist?")) return;
        this.api.deletePlaylist(id).then(() => this._loadTab("playlists")).catch((err) => console.warn("delete playlist:", String(err)));
        return;
      }
      const removeBtn = e.target.closest(".row-remove-btn");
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
      const addBtn = e.target.closest(".row-add-btn");
      if (addBtn && !addBtn.disabled) {
        const searchId = addBtn.dataset.searchTrackId;
        if (searchId !== void 0) {
          const track = this.searchResultsMap.get(searchId);
          if (track) this._addToQueue([
            track
          ]);
          return;
        }
        const ddIdx = addBtn.dataset.drilldownIndex;
        if (ddIdx !== void 0) {
          const track = this.drilldownTracks[parseInt(ddIdx, 10)];
          if (track) this._addToQueue([
            track
          ]);
          return;
        }
        const tab = addBtn.dataset.addTab;
        const item = addBtn.dataset.addItem ?? "";
        if (tab === "folders") {
          this.api.listFolderTracks(item).then((tracks) => this._addToQueue(tracks)).catch((err) => console.warn("add folder to queue:", String(err)));
        } else if (tab === "albums") {
          this.api.listAlbumTracks(item).then((tracks) => this._addToQueue(tracks)).catch((err) => console.warn("add album to queue:", String(err)));
        } else if (tab === "genres") {
          this.api.queryTracks({
            genre: item,
            excludeFolders: this._getExcludedFolderPaths()
          }).then((tracks) => this._addToQueue(musicOnly(tracks))).catch((err) => console.warn("add genre to queue:", String(err)));
        } else if (tab) {
          const q = buildBrowseQuery(tab, item);
          this.api.search(q).then((tracks) => this._addToQueue(musicOnly(tracks))).catch((err) => console.warn("add to queue:", String(err)));
        }
        return;
      }
      if (e.target.closest(".drill-back-btn")) {
        this._loadTab(this.currentBrowseTab);
        return;
      }
      const addAllBtn = e.target.closest(".drill-add-all-btn");
      if (addAllBtn) {
        if (addAllBtn.hasAttribute("data-add-all-albums")) {
          Promise.all(this.searchAlbums.map((a) => this.api.listAlbumTracks(a.dir))).then((lists) => this._addToQueue(lists.flat())).catch((err) => console.warn("add albums to queue:", String(err)));
        } else if (addAllBtn.dataset.groupLabel !== void 0) {
          this._addToQueue(this.searchGroups.get(addAllBtn.dataset.groupLabel) ?? []);
        } else {
          this._addToQueue(this.drilldownTracks);
        }
        return;
      }
      const el = e.target.closest(".list-item");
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
    this.qs(".queue-list").addEventListener("click", (e) => {
      const removeBtn = e.target.closest(".queue-remove-btn");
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
      const el = e.target.closest(".queue-item");
      if (el?.dataset.queueIndex !== void 0) {
        this._playIndex(parseInt(el.dataset.queueIndex, 10));
      }
    });
    this.qs(".clear-queue-btn").addEventListener("click", () => {
      this.queue = [];
      this.currentIndex = -1;
      this.audioEl.pause();
      this.audioEl.src = "";
      this._initPlayer();
      this._updateQueuePanel();
    });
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
    const seekBar = this.qs(".seek-bar");
    seekBar.addEventListener("mousedown", () => {
      this.seekDragging = true;
    });
    seekBar.addEventListener("input", () => {
      if (!isNaN(this.audioEl.duration)) {
        this.audioEl.currentTime = parseFloat(seekBar.value) / 100 * this.audioEl.duration;
      }
    });
    seekBar.addEventListener("mouseup", () => {
      this.seekDragging = false;
    });
    const volBar = this.qs(".volume-bar");
    volBar.addEventListener("input", () => {
      this.audioEl.volume = parseFloat(volBar.value);
    });
    const toggleQueueBtn = this.qs(".toggle-queue-btn");
    const queueList = this.qs(".queue-list");
    toggleQueueBtn.addEventListener("click", () => {
      this.queueVisible = !this.queueVisible;
      queueList.style.display = this.queueVisible ? "" : "none";
      toggleQueueBtn.textContent = this.queueVisible ? "Hide" : "Show";
    });
    const toggleLibraryBtn = this.qs(".toggle-library-btn");
    const libraryBody = this.qs(".library-body");
    toggleLibraryBtn.addEventListener("click", () => {
      this.libraryVisible = !this.libraryVisible;
      libraryBody.style.display = this.libraryVisible ? "" : "none";
      toggleLibraryBtn.textContent = this.libraryVisible ? "Hide" : "Show";
    });
    this.qs(".shuffle-btn").addEventListener("click", () => this._shuffleQueue());
    this.qs(".save-playlist-btn").addEventListener("click", () => this._saveQueueAsPlaylist());
    this._bindCuration();
    this.qs(".scan-btn").addEventListener("click", () => this._startScan());
    this.qs(".sweep-btn").addEventListener("click", () => this._startSweep());
    this.qs(".podcast-sync-btn").addEventListener("click", () => this._startPodcastSync());
    this.qs(".podcast-sweep-btn").addEventListener("click", () => this._startPodcastSweep());
    const shareBtn = this.qs(".share-btn");
    const shareStatus = this.qs(".share-status");
    shareBtn.addEventListener("click", async () => {
      shareBtn.disabled = true;
      setStatusKind(shareStatus, "");
      shareStatus.textContent = "Loading\u2026";
      let addresses;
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
    const opmlFileInput = this.qs(".opml-file-input");
    const opmlStatus = this.qs(".opml-import-status");
    this.qs(".import-opml-btn").addEventListener("click", () => opmlFileInput.click());
    opmlFileInput.addEventListener("change", () => this._importPlaylistOPML(opmlFileInput, opmlStatus));
    const buildStatus = this.qs(".build-playlist-status");
    this.qs(".build-playlist-btn").addEventListener("click", () => this._buildPlaylistFromCriteria(buildStatus));
    this.qs(".shutdown-btn").addEventListener("click", () => this._requestShutdown());
  }
  // ---- share actions ------------------------------------------------------
  async _initShareStatus() {
    const shareBtn = this.qs(".share-btn");
    const shareStatus = this.qs(".share-status");
    try {
      const s = await this.api.shareStatus();
      this._applyShareStatus(shareBtn, shareStatus, s);
    } catch (_e) {
    }
  }
  _applyShareStatus(shareBtn, shareStatus, s) {
    if (s.sharing) {
      shareBtn.disabled = true;
      shareBtn.textContent = "Sharing";
      setStatusKind(shareStatus, "ok");
      shareStatus.innerHTML = renderShareStatus(s);
      shareStatus.querySelector(".share-copy-btn")?.addEventListener("click", () => {
        navigator.clipboard?.writeText(shareCopyAddress(s)).catch(() => {
        });
      });
      shareStatus.querySelector(".share-disable-btn")?.addEventListener("click", async () => {
        shareStatus.textContent = "Stopping\u2026";
        try {
          await this.api.shareOff();
          await this._pollShareStatus(shareBtn, shareStatus, false);
        } catch (e) {
          setStatusKind(shareStatus, "error");
          shareStatus.textContent = String(e);
        }
      });
    } else {
      shareBtn.disabled = false;
      shareBtn.textContent = "Share";
      setStatusKind(shareStatus, "");
      shareStatus.innerHTML = "";
    }
  }
  async _enableShare(shareBtn, shareStatus, address) {
    setStatusKind(shareStatus, "");
    shareStatus.textContent = "Starting\u2026";
    try {
      await this.api.shareOn(address);
      await this._pollShareStatus(shareBtn, shareStatus, true);
    } catch (e) {
      shareBtn.disabled = false;
      setStatusKind(shareStatus, "error");
      shareStatus.textContent = String(e);
    }
  }
  _showSharePicker(shareBtn, shareStatus, addresses) {
    const opts = addresses.map((a) => `<option value="${this._escAttr(a)}">${this._escHtml(a)}</option>`).join("");
    setStatusKind(shareStatus, "");
    shareStatus.innerHTML = `<select class="share-addr-select">${opts}</select> <button class="share-confirm-btn lib-btn">Enable</button> <button class="share-cancel-btn lib-btn">Cancel</button>`;
    shareStatus.querySelector(".share-confirm-btn")?.addEventListener("click", async () => {
      const sel = shareStatus.querySelector(".share-addr-select");
      const addr = sel?.value ?? "";
      if (addr) await this._enableShare(shareBtn, shareStatus, addr);
    });
    shareStatus.querySelector(".share-cancel-btn")?.addEventListener("click", () => {
      shareBtn.disabled = false;
      setStatusKind(shareStatus, "");
      shareStatus.innerHTML = "";
    });
  }
  _pollShareStatus(shareBtn, shareStatus, waitFor) {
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
        } catch (_e) {
        }
      }, 1e3);
    });
  }
  // ---- library actions ----------------------------------------------------
  // ---- curation view (audiobox/DS-0005) -------------------------------------
  // A page of its own over the browse, now-playing, queue and library panels,
  // which are hidden, not removed: the audio element is never touched, so what
  // is playing keeps playing. The bar at its foot drives the same player.
  _bindCuration() {
    this.qs(".duplicates-btn").addEventListener("click", () => this._openCuration());
    this.qs(".curation-back-btn").addEventListener("click", () => this._closeCuration());
    this.qs(".curation-play-btn").addEventListener("click", () => this.qs(".play-pause-btn").click());
    this.qs(".curation-next-btn").addEventListener("click", () => this.qs(".next-btn").click());
    const seek = this.qs(".curation-seek");
    for (const ev of [
      "mousedown",
      "touchstart",
      "keydown"
    ]) seek.addEventListener(ev, () => this.curationSeeking = true);
    for (const ev of [
      "mouseup",
      "touchend",
      "keyup",
      "change"
    ]) seek.addEventListener(ev, () => this.curationSeeking = false);
    seek.addEventListener("input", () => {
      if (!isNaN(this.audioEl.duration)) {
        this.audioEl.currentTime = parseFloat(seek.value) / 100 * this.audioEl.duration;
        this._syncCurationTime();
      }
    });
    const body = this.qs(".curation-body");
    body.addEventListener("click", (e) => {
      const el = e.target.closest("[data-action]");
      if (!el || el.type === "radio" || el.disabled) return;
      this.curation?.act(el.dataset.action, {
        ...el.dataset
      });
    });
    body.addEventListener("change", (e) => {
      const el = e.target;
      if (el.type === "radio" && el.dataset.action) this.curation?.act(el.dataset.action, {
        ...el.dataset
      });
    });
  }
  _openCuration() {
    this.curation = new CurationController(this.api, (html) => this._renderCuration(html), () => this._closeCuration(), (id) => this._auditionFile(id));
    this.classList.add("curating");
    this.qs(".curation").hidden = false;
    this._syncCurationBar();
    this.curation.open();
  }
  /** _auditionFile plays one file of a comparison now. It goes in the queue
   * right after the current track and plays; the next file played from the
   * view takes its place, so comparing two files does not fill the queue.
   */
  async _auditionFile(id) {
    let info;
    try {
      info = await this.api.show(id);
    } catch (e) {
      console.warn("audition:", e);
      return;
    }
    const at = this.auditionIndex >= 0 && this.currentIndex === this.auditionIndex && this.queue[this.auditionIndex]?.ID === this.auditionId ? this.auditionIndex : this.currentIndex + 1;
    if (at === this.auditionIndex) this.queue[at] = info;
    else this.queue.splice(at, 0, info);
    this.auditionIndex = at;
    this.auditionId = info.ID;
    this._playIndex(at);
  }
  _closeCuration() {
    this.curation = void 0;
    this.classList.remove("curating");
    this.qs(".curation").hidden = true;
  }
  /** _renderCuration redraws the view in place, keeping the scroll position. */
  _renderCuration(html) {
    const body = this.qs(".curation-body");
    const top = body.scrollTop;
    body.innerHTML = html;
    body.scrollTop = top;
  }
  /** _syncCurationTime shows the playing position in the bar and moves its slider. */
  _syncCurationTime() {
    const d = this.audioEl.duration;
    const known = !isNaN(d) && isFinite(d);
    this.qs(".curation-time").textContent = `${this._fmtSecs(this.audioEl.currentTime)} / ${this._fmtSecs(known ? d : 0)}`;
    if (known && !this.curationSeeking) {
      this.qs(".curation-seek").value = String(this.audioEl.currentTime / d * 100);
    }
  }
  /** _syncCurationBar copies the player's title and play state to the bar. */
  _syncCurationBar() {
    const cur = this.queue[this.currentIndex];
    const file = cur && cur.ID === this.auditionId ? (cur.ContentURL ?? "").split("/").pop() : "";
    this.qs(".curation-title").textContent = this.qs(".track-title").textContent + (file ? ` (${file})` : "");
    this.qs(".curation-play-btn").textContent = this.qs(".play-pause-btn").textContent;
    this.qs(".curation-next-btn").disabled = this.qs(".next-btn").disabled;
  }
  _startScan() {
    const btn = this.qs(".scan-btn");
    const status = this.qs(".scan-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting\u2026";
    this.api.startScan().then((s) => {
      this._pollScan(btn, status, new Date(s.started_at).getTime());
    }).catch((e) => {
      btn.disabled = false;
      setStatusKind(status, "error");
      status.textContent = String(e);
    });
  }
  _pollScan(btn, status, startedAt) {
    if (this.scanPollTimer) clearInterval(this.scanPollTimer);
    this.scanPollTimer = setInterval(async () => {
      try {
        const s = await this.api.scanStatus();
        if (s.status === "completed") {
          clearInterval(this.scanPollTimer);
          btn.disabled = false;
          setStatusKind(status, "ok");
          status.textContent = "Scan complete";
          const activeTab = this.shadow.querySelector(".tab.active");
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
          const elapsed = Math.floor((Date.now() - startedAt) / 1e3);
          status.textContent = `Scanning\u2026 (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("scan poll:", e);
      }
    }, 1500);
  }
  _startSweep() {
    const btn = this.qs(".sweep-btn");
    const status = this.qs(".sweep-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting\u2026";
    this.api.startSweep().then((s) => {
      this._pollSweep(btn, status, new Date(s.started_at).getTime());
    }).catch((e) => {
      btn.disabled = false;
      setStatusKind(status, "error");
      status.textContent = String(e);
    });
  }
  _pollSweep(btn, status, startedAt) {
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
          const elapsed = Math.floor((Date.now() - startedAt) / 1e3);
          status.textContent = `Sweeping\u2026 (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("sweep poll:", e);
      }
    }, 1500);
  }
  _startPodcastSync() {
    const btn = this.qs(".podcast-sync-btn");
    const status = this.qs(".podcast-sync-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting\u2026";
    this.api.startPodcastSync().then((s) => {
      this._pollPodcastSync(btn, status, new Date(s.started_at).getTime());
    }).catch((e) => {
      btn.disabled = false;
      setStatusKind(status, "error");
      status.textContent = String(e);
    });
  }
  _pollPodcastSync(btn, status, startedAt) {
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
          status.textContent = `${n} new episode${n !== 1 ? "s" : ""}, ${d} downloaded, across ${feeds} feed${feeds !== 1 ? "s" : ""}`;
          if (s.feed_errors && Object.keys(s.feed_errors).length > 0) {
            setStatusKind(status, "error");
            status.textContent += ` \u2014 ${Object.keys(s.feed_errors).length} feed(s) had errors: ${Object.values(s.feed_errors)[0]}`;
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
          const elapsed = Math.floor((Date.now() - startedAt) / 1e3);
          status.textContent = `Syncing\u2026 (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("podcast sync poll:", e);
      }
    }, 1500);
  }
  _startPodcastSweep() {
    const btn = this.qs(".podcast-sweep-btn");
    const status = this.qs(".podcast-sweep-status");
    btn.disabled = true;
    setStatusKind(status, "");
    status.textContent = "Starting\u2026";
    this.api.startPodcastSweep().then((s) => {
      this._pollPodcastSweep(btn, status, new Date(s.started_at).getTime());
    }).catch((e) => {
      btn.disabled = false;
      setStatusKind(status, "error");
      status.textContent = String(e);
    });
  }
  _pollPodcastSweep(btn, status, startedAt) {
    if (this.podcastSweepPollTimer) clearInterval(this.podcastSweepPollTimer);
    this.podcastSweepPollTimer = setInterval(async () => {
      try {
        const s = await this.api.podcastSweepStatus();
        if (s.status === "completed") {
          clearInterval(this.podcastSweepPollTimer);
          btn.disabled = false;
          const n = s.episodes_removed ?? 0;
          setStatusKind(status, "ok");
          status.textContent = `${n} stale episode${n !== 1 ? "s" : ""} removed`;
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
          const elapsed = Math.floor((Date.now() - startedAt) / 1e3);
          status.textContent = `Sweeping\u2026 (${elapsed}s)`;
        }
      } catch (e) {
        console.warn("podcast sweep poll:", e);
      }
    }, 1500);
  }
  async _requestShutdown() {
    if (!confirm("Shut down the audiobox server?\n\nThe web UI will no longer be accessible.")) return;
    try {
      await this.api.shutdown();
    } catch (_e) {
    }
    this.shadowRoot.innerHTML = `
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
  _getExcludedFolderPaths() {
    const excluded = [];
    for (const [path, enabled] of this.folderEnabled) {
      if (enabled) continue;
      const slashIdx = path.indexOf("/");
      if (slashIdx !== -1) {
        const root = path.slice(0, slashIdx);
        if (!this._isFolderEnabled(root)) continue;
      }
      excluded.push(path);
    }
    return excluded;
  }
  _isFolderEnabled(path) {
    const v = this.folderEnabled.get(path);
    return v === void 0 ? true : v;
  }
  /** _isFolderEffectivelyEnabled reports whether path AND every ancestor of
   * path is enabled, so a subfolder can never appear addable while an
   * ancestor several levels up has been excluded.
   */
  _isFolderEffectivelyEnabled(path) {
    const parts = path.split("/");
    let acc = "";
    for (const p of parts) {
      acc = acc ? `${acc}/${p}` : p;
      if (!this._isFolderEnabled(acc)) return false;
    }
    return true;
  }
  async _loadFolderEnabledFromServer() {
    try {
      const excluded = await this.api.getExcludedFolders();
      this.folderEnabled.clear();
      for (const path of excluded) {
        this.folderEnabled.set(path, false);
      }
    } catch {
    }
  }
  _deslugify(s) {
    return s.replace(/[-_]+/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
  }
  // ---- playlist actions ---------------------------------------------------
  async _saveQueueAsPlaylist() {
    if (this.queue.length === 0) return;
    const musicTracks = this.queue.filter((t) => t.SourceType !== "podcast");
    if (musicTracks.length === 0) {
      const title2 = this.qs(".queue-title");
      const prev2 = title2.textContent ?? "";
      title2.textContent = "Playlists can't include podcast episodes yet";
      setTimeout(() => {
        title2.textContent = prev2;
      }, 2e3);
      return;
    }
    const name = prompt("Playlist name:");
    if (!name || !name.trim()) return;
    const saveBtn = this.qs(".save-playlist-btn");
    const title = this.qs(".queue-title");
    saveBtn.disabled = true;
    const prev = title.textContent ?? "";
    title.textContent = "Saving\u2026";
    try {
      if (this.writable) {
        await this.api.savePlaylist(name.trim(), musicTracks.map((t) => t.ID));
      } else {
        await this.browserPlaylists.save(name.trim(), musicTracks);
      }
      title.textContent = `Saved as "${name.trim()}"`;
      setTimeout(() => {
        this._updateQueuePanel();
        const activeTab = this.shadow.querySelector(".tab.active");
        if (activeTab?.dataset.tab === "playlists") this._loadTab("playlists");
      }, 1500);
    } catch (e) {
      title.textContent = "Could not save the playlist";
      setTimeout(() => {
        title.textContent = prev;
      }, 2e3);
      console.warn("save playlist:", String(e));
      saveBtn.disabled = false;
    }
  }
  /** _importPlaylistOPML uploads the file selected via the Import Playlist
   * (OPML) file picker, creates a new playlist from it, reports how many
   * tracks matched vs. were skipped, and refreshes the Playlists tab when
   * it's the active one.
   */
  async _importPlaylistOPML(input, status) {
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;
    setStatusKind(status, "");
    status.textContent = "Importing\u2026";
    try {
      const result = await this.api.importPlaylistOPML(file);
      setStatusKind(status, "ok");
      status.textContent = `Imported "${result.name}": ${result.imported} track${result.imported !== 1 ? "s" : ""}` + (result.skipped > 0 ? `, ${result.skipped} not found` : "");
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
  async _buildPlaylistFromCriteria(status) {
    const artist = prompt("Artist name contains (leave blank for any):");
    if (artist === null) return;
    const yearFromStr = prompt("From year, e.g. 1965 (leave blank for no lower bound):");
    if (yearFromStr === null) return;
    const yearToStr = prompt("To year, e.g. 1975 (leave blank for no upper bound):");
    if (yearToStr === null) return;
    const excludeStr = prompt("Exclude folders \u2014 comma-separated paths (leave blank for none):");
    if (excludeStr === null) return;
    const trimmedArtist = artist.trim();
    const excludeFolders = excludeStr.split(",").map((s) => s.trim()).filter(Boolean);
    if (!trimmedArtist && !yearFromStr.trim() && !yearToStr.trim() && excludeFolders.length === 0) {
      setStatusKind(status, "error");
      status.textContent = "No criteria given \u2014 nothing added.";
      return;
    }
    const parseYear = (s) => {
      const t = s.trim();
      if (!t) return void 0;
      const n = parseInt(t, 10);
      return isNaN(n) ? void 0 : n;
    };
    const yearFrom = parseYear(yearFromStr);
    const yearTo = parseYear(yearToStr);
    if (yearFromStr.trim() && yearFrom === void 0 || yearToStr.trim() && yearTo === void 0) {
      setStatusKind(status, "error");
      status.textContent = "Year must be a number.";
      return;
    }
    setStatusKind(status, "");
    status.textContent = "Building\u2026";
    try {
      const tracks = await this.api.queryTracks({
        artist: trimmedArtist || void 0,
        yearFrom,
        yearTo,
        excludeFolders
      });
      if (tracks.length === 0) {
        setStatusKind(status, "");
        status.textContent = "No matching tracks found.";
        return;
      }
      this._addToQueue(tracks);
      setStatusKind(status, "ok");
      status.textContent = `Added ${tracks.length} track${tracks.length !== 1 ? "s" : ""} to the queue.`;
    } catch (e) {
      setStatusKind(status, "error");
      status.textContent = String(e);
    }
  }
  // ---- private helpers ----------------------------------------------------
  _fmtSecs(secs) {
    if (isNaN(secs)) return "0:00";
    const h = Math.floor(secs / 3600);
    const m = Math.floor(secs % 3600 / 60);
    const s = Math.floor(secs % 60);
    const mm = String(m).padStart(h > 0 ? 2 : 1, "0");
    const ss = String(s).padStart(2, "0");
    return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
  }
  _escHtml(s) {
    return escapeHtml(s);
  }
  _escAttr(s) {
    return s.replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }
};
function shareCopyAddress(s) {
  return s.https_name_url || s.https_url;
}
function renderShareStatus(s) {
  const addresses = [
    s.https_name_url,
    s.https_url,
    s.share_url
  ].filter((a) => a).map((a) => `<span class="share-url-text">${escapeHtml(a)}</span>`).join("");
  return `${addresses}<button class="share-copy-btn lib-btn">Copy</button> <button class="share-disable-btn lib-btn">Disable</button>`;
}
function isOwnerHost(hostname) {
  return hostname === "localhost" || hostname === "127.0.0.1" || hostname === "[::1]";
}
function isUnreachable(e) {
  return e instanceof TypeError || e instanceof DOMException && (e.name === "TimeoutError" || e.name === "AbortError");
}
function renderOfflineNote() {
  return `<div class="offline-note">Offline: the server can't be reached. <button class="offline-retry-btn lib-btn">Retry</button></div>`;
}
function renderSaveButton(key, name, state) {
  const [label, title] = state === "" ? [
    "\u2B07 Save",
    "Save in this browser"
  ] : state === "saved" ? [
    "\u2713 Saved",
    "Save again to take up changes"
  ] : state === "failed" ? [
    "\u26A0 Not saved",
    "Try again"
  ] : [
    state,
    "Saving"
  ];
  const busy = ![
    "",
    "saved",
    "failed"
  ].includes(state);
  return `<button class="podcast-ep-btn offline-save-btn" title="${title}" data-offline-save="${escapeHtml(key)}" data-offline-name="${escapeHtml(name)}"${busy ? " disabled" : ""}>${escapeHtml(label)}</button>`;
}
function renderSavedLists(lists, size) {
  if (lists.length === 0) return "";
  const rows = lists.map((l) => {
    const id = escapeHtml(l.id);
    const count = `${l.tracks.length} track${l.tracks.length !== 1 ? "s" : ""}`;
    return `<div class="list-item"><div class="list-item-main"><div class="list-item-title">${escapeHtml(l.name)}</div><div class="list-item-sub">${count} \xB7 ${formatPodcastSize(l.size)}</div></div><button class="podcast-ep-btn" title="Add to the play queue" data-offline-load="${id}">\u2295 Queue</button><button class="podcast-ep-remove-btn" title="Remove from this browser" data-offline-remove="${id}">\u2715</button></div>`;
  }).join("");
  return `<div class="search-group"><div class="search-group-header"><span class="search-group-label">Saved in this browser (${lists.length} \xB7 ${formatPodcastSize(size)})</span></div>` + rows + `</div>`;
}
function applyOfflineView(root, offline) {
  const needsServer = [
    '.tab[data-tab="artists"]',
    '.tab[data-tab="genres"]',
    '.tab[data-tab="titles"]',
    '.tab[data-tab="folders"]',
    ".search-bar",
    ".library-panel"
  ];
  for (const sel of needsServer) {
    const el = root.querySelector(sel);
    if (offline) el?.setAttribute("hidden", "");
    else el?.removeAttribute("hidden");
  }
}
function renderOfflineList(...sections) {
  return sections.join("") || '<div class="list-empty">Nothing is saved in this browser</div>';
}
if (typeof customElements !== "undefined") {
  customElements.define("audiobox-player", AudioInfoPlayer);
}
export {
  AudioInfoPlayer,
  PLAYER_TEMPLATE,
  addAllBar,
  applyOfflineView,
  buildBrowseQuery,
  buildFolderTree,
  catchUpLabel,
  dirOfContentURL,
  findJumpTarget,
  folderIsOpen,
  formatArtists,
  formatDuration,
  formatPodcastDate,
  formatPodcastSize,
  groupPodcastEpisodes,
  isFieldScopedQuery,
  isOwnerHost,
  isUnreachable,
  jumpAttrs,
  jumpLetter,
  jumpLetters,
  librarianSortKey,
  literalJumpLetter,
  mergePodcastShows,
  musicOnly,
  parseDurationSecs,
  podcastActionMessage,
  podcastCatchUpMax,
  podcastDurationText,
  podcastEpisodeToTrack,
  podcastRemovalQuestion,
  readOpenFolders,
  removeOwnerControls,
  renderJumpBar,
  renderOfflineList,
  renderOfflineNote,
  renderPlaylistList,
  renderPodcastBackBar,
  renderPodcastCatchUp,
  renderPodcastEpisodeRow,
  renderPodcastsTab,
  renderSaveButton,
  renderSavedEpisodes,
  renderSavedLists,
  renderShareStatus,
  saveOpenFolders,
  scopedSearchQuery,
  searchResultNames,
  setStatusKind,
  shareCopyAddress,
  shelfOf,
  shownFolders,
  shuffleQueue,
  splitGenres
};
