// audiobox_episodes.ts keeps the podcast episodes a remote listener saved in
// the browser. "Listened" is recorded here; the server is not told.

import type { PodcastEpisode } from "./audiobox_api.ts";
import { indexedStore, memoryStore, type StoreBackend } from "./audiobox_db.ts";

/** SavedEpisode is one copy. The episode's details are stored with it, so it
 * can be listed after the server has forgotten the episode. audio is a handle:
 * a browser reads its bytes only when they are played. */
export interface SavedEpisode {
  id: string;
  episode: PodcastEpisode;
  audio: Blob;
  listened: boolean;
  savedAt: string;
}

export const memoryEpisodes = () => memoryStore<SavedEpisode>();
export const indexedEpisodes = () => indexedStore<SavedEpisode>("episodes");

/** SavedEpisodes saves, lists, marks and sweeps the copies in a backend. */
export class SavedEpisodes {
  constructor(
    private backend: StoreBackend<SavedEpisode>,
    private now: () => Date = () => new Date(),
  ) {}

  /** list returns the copies, newest first. */
  async list(): Promise<SavedEpisode[]> {
    const all = await this.backend.all();
    return all.sort((a, b) => b.savedAt.localeCompare(a.savedAt));
  }

  /** save stores a copy of the episode; it rejects when the browser will not. */
  save(episode: PodcastEpisode, audio: Blob): Promise<void> {
    return this.backend.put({
      id: episode.ID,
      episode,
      audio,
      listened: false,
      savedAt: this.now().toISOString(),
    });
  }

  /** setListened marks a copy; it does nothing for an episode not saved. */
  async setListened(id: string, listened: boolean): Promise<void> {
    const rec = await this.backend.get(id);
    if (rec) await this.backend.put({ ...rec, listened });
  }

  remove(id: string): Promise<void> {
    return this.backend.delete(id);
  }

  /** sweep removes every listened copy and returns how many there were. */
  async sweep(): Promise<number> {
    const done = (await this.backend.all()).filter((r) => r.listened);
    for (const r of done) await this.backend.delete(r.id);
    return done.length;
  }
}
