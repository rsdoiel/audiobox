// audiobox_prefetch.ts downloads a remote listener's next track whole, so a
// weak network link cannot interrupt it once its turn comes.

/** PrefetchIO is what NextTrack needs from the browser. */
export interface PrefetchIO {
  fetch(url: string, signal: AbortSignal): Promise<Blob>;
  create(blob: Blob): string;
  revoke(objectUrl: string): void;
}

const browserIO: PrefetchIO = {
  fetch: async (url, signal) => {
    const resp = await fetch(url, { signal });
    if (!resp.ok) throw new Error(resp.statusText);
    return resp.blob();
  },
  create: (blob) => URL.createObjectURL(blob),
  revoke: (objectUrl) => URL.revokeObjectURL(objectUrl),
};

/** NextTrack holds at most two copies: the one playing and the one after it. */
export class NextTrack {
  /** The track after the current one, and its copy once downloaded. */
  private url: string | null = null;
  private copy: string | null = null;
  private abort: AbortController | null = null;
  /** The track now playing from a copy. */
  private playing: { url: string; copy: string } | null = null;

  constructor(private io: PrefetchIO = browserIO) {}

  /** want says which track is next.
   *
   * Parameters:
   *   url   (string|null) — its audio address; null when nothing follows
   *   start (boolean)     — whether a download may begin now
   *
   * Example:
   *   next.want("/api/audio/1234", audio.readyState === 4);
   */
  want(url: string | null, start: boolean): void {
    if (url === this.url) return;
    this.drop();
    if (!url || !start) return;
    this.url = url;
    const abort = this.abort = new AbortController();
    this.io.fetch(url, abort.signal).then((blob) => {
      if (!abort.signal.aborted) this.copy = this.io.create(blob);
    }).catch((e) => {
      // url stays set, so the same download is not tried again and again.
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
  take(url: string): string {
    if (this.playing?.url === url) return this.playing.copy;
    if (this.playing) this.io.revoke(this.playing.copy);
    this.playing = null;
    if (url !== this.url) return url;
    if (this.copy) {
      this.playing = { url, copy: this.copy };
      this.copy = null;
    }
    this.drop();
    return this.playing?.copy ?? url;
  }

  private drop(): void {
    this.abort?.abort();
    if (this.copy) this.io.revoke(this.copy);
    this.url = this.copy = this.abort = null;
  }
}
