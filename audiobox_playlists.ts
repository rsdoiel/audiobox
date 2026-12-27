// audiobox_playlists.ts keeps a remote listener's own playlists in the browser.
// The server is read only for them, so nothing here talks to it.

import type { AudioInfo, PlaylistInfo } from "./audiobox_api.ts";
import { indexedStore, memoryStore, type StoreBackend } from "./audiobox_db.ts";

/** BrowserPlaylist is one playlist as stored: the tracks are copies, so a list
 * can be shown and loaded without asking the server for each one. */
export interface BrowserPlaylist {
  id: string;
  name: string;
  created: string;
  tracks: AudioInfo[];
}

/** PlaylistBackend is where BrowserPlaylists keeps its records. */
export type PlaylistBackend = StoreBackend<BrowserPlaylist>;

export const memoryBackend = () => memoryStore<BrowserPlaylist>();
export const indexedDBBackend = () => indexedStore<BrowserPlaylist>("playlists");

/** newId returns a random id. crypto.randomUUID is not used: a browser offers
 * it only on https or localhost, and a share is neither. */
function newId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

/** BrowserPlaylists saves, lists, loads and deletes playlists in a backend. */
export class BrowserPlaylists {
  constructor(
    private backend: PlaylistBackend,
    private now: () => Date = () => new Date(),
  ) {}

  /** list returns the playlists, newest first. */
  async list(): Promise<PlaylistInfo[]> {
    const all = await this.backend.all();
    return all
      .sort((a, b) => b.created.localeCompare(a.created))
      .map((p) => ({
        id: p.id,
        name: p.name,
        created: p.created,
        trackCount: p.tracks.length,
      }));
  }

  /** save stores the tracks, in order, under name and returns the new id. */
  async save(name: string, tracks: AudioInfo[]): Promise<string> {
    const id = newId();
    await this.backend.put({
      id,
      name,
      created: this.now().toISOString(),
      tracks,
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
  async playable(has: (id: string) => boolean): Promise<PlaylistInfo[]> {
    const held = new Set(
      (await this.backend.all())
        .filter((p) => p.tracks.length > 0 && p.tracks.every((t) => has(t.ID)))
        .map((p) => p.id),
    );
    return (await this.list()).filter((p) => held.has(p.id));
  }

  /** load returns a playlist's tracks; it rejects when there is no such list. */
  async load(id: string): Promise<AudioInfo[]> {
    const p = await this.backend.get(id);
    if (!p) throw new Error("playlist not found in this browser");
    return p.tracks;
  }

  delete(id: string): Promise<void> {
    return this.backend.delete(id);
  }
}
