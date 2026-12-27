// audiobox_db.ts is the browser database a remote listener's playlists, saved
// episodes and saved albums and playlists are kept in, one per server address.

const DB_NAME = "audiobox";
/** 1 had playlists; 2 adds episodes; 3 adds saved lists and their tracks. */
const DB_VERSION = 3;
const STORES = ["playlists", "episodes", "saved", "tracks"];

/** upgradeStores makes the object stores an older database lacks; those it has
 * keep what is in them.
 *
 * Parameters:
 *   db — the database being upgraded
 *
 * Example:
 *   req.onupgradeneeded = () => upgradeStores(req.result);
 */
export function upgradeStores(db: {
  objectStoreNames: { contains(name: string): boolean };
  createObjectStore(name: string, options: { keyPath: string }): unknown;
}): void {
  for (const name of STORES) {
    if (!db.objectStoreNames.contains(name)) {
      db.createObjectStore(name, { keyPath: "id" });
    }
  }
}

let db: Promise<IDBDatabase> | undefined;

/** openDB opens the database on first use, so a browser that refuses storage
 * fails when something is used and not when the player starts. */
function openDB(): Promise<IDBDatabase> {
  return db ??= new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => upgradeStores(req.result);
    req.onsuccess = () => {
      // A newer page asking to upgrade must not be held up by this one.
      req.result.onversionchange = () => {
        req.result.close();
        db = undefined;
      };
      resolve(req.result);
    };
    req.onerror = () => {
      db = undefined;
      reject(req.error);
    };
  });
}

/** StoreBackend is a set of records keyed by their id. */
export interface StoreBackend<T extends { id: string }> {
  all(): Promise<T[]>;
  get(id: string): Promise<T | undefined>;
  put(record: T): Promise<void>;
  delete(id: string): Promise<void>;
}

/** memoryStore keeps records for the life of the page; tests use it. */
export function memoryStore<T extends { id: string }>(): StoreBackend<T> {
  const records = new Map<string, T>();
  return {
    all: () => Promise.resolve([...records.values()]),
    get: (id) => Promise.resolve(records.get(id)),
    put: (r) => {
      records.set(r.id, r);
      return Promise.resolve();
    },
    delete: (id) => {
      records.delete(id);
      return Promise.resolve();
    },
  };
}

/** indexedStore keeps records in one object store of the "audiobox" database.
 *
 * Parameters:
 *   name (string) — "playlists", "episodes", "saved" or "tracks"
 *
 * Returns:
 *   StoreBackend — a change resolves once its transaction has committed
 *
 * Example:
 *   const playlists = indexedStore<BrowserPlaylist>("playlists");
 */
export function indexedStore<T extends { id: string }>(
  name: string,
): StoreBackend<T> {
  const run = async <R>(
    mode: IDBTransactionMode,
    request: (store: IDBObjectStore) => IDBRequest,
  ): Promise<R> => {
    const tx = (await openDB()).transaction(name, mode);
    const req = request(tx.objectStore(name));
    return new Promise<R>((resolve, reject) => {
      tx.oncomplete = () => resolve(req.result as R);
      tx.onabort = tx.onerror = () => reject(tx.error);
    });
  };
  return {
    all: () => run<T[]>("readonly", (s) => s.getAll()),
    get: (id) => run<T | undefined>("readonly", (s) => s.get(id)),
    put: async (r) => {
      await run("readwrite", (s) => s.put(r));
    },
    delete: async (id) => {
      await run("readwrite", (s) => s.delete(id));
    },
  };
}

