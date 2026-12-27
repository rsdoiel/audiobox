// audiobox_playlists.ts keeps a remote listener's own playlists in the browser.
// The server is read only for them, so nothing here talks to it.

import type { AudioInfo, PlaylistInfo } from "./audiobox_api.ts";

/** BrowserPlaylist is one playlist as stored: the tracks are copies, so a list
 * can be shown and loaded without asking the server for each one. */
export interface BrowserPlaylist {
  id: string;
  name: string;
  created: string;
  tracks: AudioInfo[];
}

/** PlaylistBackend is where BrowserPlaylists keeps its records. */
export interface PlaylistBackend {
  all(): Promise<BrowserPlaylist[]>;
  get(id: string): Promise<BrowserPlaylist | undefined>;
  put(playlist: BrowserPlaylist): Promise<void>;
  delete(id: string): Promise<void>;
}

/** memoryBackend keeps playlists for the life of the page; tests use it. */
export function memoryBackend(): PlaylistBackend {
  const records = new Map<string, BrowserPlaylist>();
  return {
    all: () => Promise.resolve([...records.values()]),
    get: (id) => Promise.resolve(records.get(id)),
    put: (p) => {
      records.set(p.id, p);
      return Promise.resolve();
    },
    delete: (id) => {
      records.delete(id);
      return Promise.resolve();
    },
  };
}

const DB_NAME = "audiobox";
const DB_VERSION = 1;
const STORE = "playlists";

/** indexedDBBackend keeps playlists in this browser, for this server address.
 * The database is opened on first use, so a browser that refuses storage fails
 * when a playlist is used and not when the player starts.
 *
 * Returns:
 *   PlaylistBackend — backed by the "audiobox" IndexedDB database
 *
 * Example:
 *   const lists = new BrowserPlaylists(indexedDBBackend());
 */
export function indexedDBBackend(): PlaylistBackend {
  let db: Promise<IDBDatabase> | undefined;
  const open = () =>
    db ??= new Promise<IDBDatabase>((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, DB_VERSION);
      req.onupgradeneeded = () => {
        req.result.createObjectStore(STORE, { keyPath: "id" });
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => {
        db = undefined;
        reject(req.error);
      };
    });

  // run does one request and resolves when its transaction has committed.
  const run = async <T>(
    mode: IDBTransactionMode,
    request: (store: IDBObjectStore) => IDBRequest,
  ): Promise<T> => {
    const tx = (await open()).transaction(STORE, mode);
    const req = request(tx.objectStore(STORE));
    return new Promise<T>((resolve, reject) => {
      tx.oncomplete = () => resolve(req.result as T);
      tx.onabort = tx.onerror = () => reject(tx.error);
    });
  };

  return {
    all: () => run<BrowserPlaylist[]>("readonly", (s) => s.getAll()),
    get: (id) => run<BrowserPlaylist | undefined>("readonly", (s) => s.get(id)),
    put: async (p) => {
      await run("readwrite", (s) => s.put(p));
    },
    delete: async (id) => {
      await run("readwrite", (s) => s.delete(id));
    },
  };
}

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
