// audiobox_saved.ts keeps the albums and playlists a remote listener saved in
// the browser, to play them with no server. A track's audio is stored once,
// however many saved lists hold it.

import type { AudioInfo } from "./audiobox_api.ts";
import type { StoreBackend } from "./audiobox_db.ts";

/** SavedList is one saved album or playlist: a snapshot of its tracks. size is
 * the bytes of its audio, shared or not. */
export interface SavedList {
  id: string;
  kind: "album" | "playlist";
  name: string;
  tracks: AudioInfo[];
  size: number;
  savedAt: string;
}

/** SavedTrack is one track's audio, under the track's id. */
export interface SavedTrack {
  id: string;
  audio: Blob;
}

/** SavedLists saves, lists and removes the saved copies. Its changes run one
 * at a time, so clearing up after one never takes another's audio. */
export class SavedLists {
  private queue: Promise<unknown> = Promise.resolve();

  constructor(
    private lists: StoreBackend<SavedList>,
    private tracks: StoreBackend<SavedTrack>,
    private now: () => Date = () => new Date(),
  ) {}

  /** list returns the saved lists, newest first. */
  async list(): Promise<SavedList[]> {
    const all = await this.lists.all();
    return all.sort((a, b) => b.savedAt.localeCompare(a.savedAt));
  }

  /** audio returns the stored audio by track id. A browser reads a copy's
   * bytes only when it is played. */
  async audio(): Promise<Map<string, Blob>> {
    return new Map((await this.tracks.all()).map((t) => [t.id, t.audio]));
  }

  /** size is the bytes of all the stored audio. */
  async size(): Promise<number> {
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
  save(
    list: Pick<SavedList, "id" | "kind" | "name" | "tracks">,
    fetchAudio: (track: AudioInfo) => Promise<Blob>,
    progress?: (done: number, total: number) => void,
  ): Promise<void> {
    return this.inTurn(async () => {
      const wanted = [...new Map(list.tracks.map((t) => [t.ID, t])).values()];
      if (wanted.length === 0) throw new Error("there are no tracks to save");
      const have = await this.audio();
      let size = 0;
      try {
        progress?.(0, wanted.length);
        for (const [done, t] of wanted.entries()) {
          let audio = have.get(t.ID);
          if (!audio) {
            audio = await fetchAudio(t);
            await this.tracks.put({ id: t.ID, audio });
          }
          size += audio.size;
          progress?.(done + 1, wanted.length);
        }
        // Another tab of this player may have cleared up in the meantime.
        const stored = await this.audio();
        if (wanted.some((t) => !stored.has(t.ID))) {
          throw new Error("the saved audio was removed while saving");
        }
        await this.lists.put({ ...list, size, savedAt: this.now().toISOString() });
      } catch (e) {
        await this.dropUnused().catch(() => {});
        throw e;
      }
      // What an earlier save of this list held and this one does not.
      await this.dropUnused().catch((e) => console.warn("clear saved audio:", String(e)));
    });
  }

  /** remove forgets a list, and the audio no other list holds. */
  remove(id: string): Promise<void> {
    return this.inTurn(async () => {
      await this.lists.delete(id);
      await this.dropUnused();
    });
  }

  /** sweep removes audio no list holds, which a save cut off by closing the
   * page leaves. */
  sweep(): Promise<void> {
    return this.inTurn(() => this.dropUnused());
  }

  private inTurn<T>(change: () => Promise<T>): Promise<T> {
    const result = this.queue.then(change);
    this.queue = result.catch(() => {});
    return result;
  }

  private async dropUnused(): Promise<void> {
    const used = new Set((await this.lists.all()).flatMap((l) => l.tracks.map((t) => t.ID)));
    for (const t of await this.tracks.all()) {
      if (!used.has(t.id)) await this.tracks.delete(t.id);
    }
  }
}
