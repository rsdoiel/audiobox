// The phone's lock screen and notification controls, through the browser's
// Media Session API. A browser without it is left alone.

/** MediaTrack is what is shown about the track. */
export interface MediaTrack {
  Name?: string;
  ByArtist?: { name: string }[];
  InAlbum?: string;
}

/** MediaPlayerIO is what the controls need from the player. */
export interface MediaPlayerIO {
  /** Length of the track in seconds; NaN until it is known. */
  readonly duration: number;
  /** Seconds played. */
  readonly position: number;
  readonly rate: number;
  play(): void;
  pause(): void;
  previous(): void;
  next(): void;
  seek(seconds: number): void;
}

/** MediaSessionIO is the part of navigator.mediaSession that is used. */
export type MediaSessionIO = Pick<
  MediaSession,
  "metadata" | "playbackState" | "setActionHandler" | "setPositionState"
>;

/** SKIP_SECONDS is the jump when the browser does not name one. */
const SKIP_SECONDS = 10;

/** mediaDetails describes a track for the lock screen.
 *
 * Parameters:
 *   track (MediaTrack) — the track
 *
 * Returns:
 *   MediaMetadataInit — title, artist, album and the audiobox icon
 *
 * Example:
 *   const details = mediaDetails({ Name: "Song", InAlbum: "Disc" });
 */
export function mediaDetails(track: MediaTrack): MediaMetadataInit {
  return {
    title: track.Name || "(untitled)",
    artist: (track.ByArtist ?? []).map((a) => a.name).filter(Boolean).join(
      ", ",
    ),
    album: track.InAlbum ?? "",
    artwork: ["192x192", "512x512"].map((sizes) => ({
      src: `/icon-${sizes.split("x")[0]}.png`,
      sizes,
      type: "image/png",
    })),
  };
}

/** MediaControls keeps the lock screen matched to the player.
 *
 * Example:
 *   const media = new MediaControls(player);
 *   media.track(queue[0]);
 *   media.playing(true);
 */
export class MediaControls {
  constructor(
    private player: MediaPlayerIO,
    private session: MediaSessionIO | undefined = globalThis.navigator
      ?.mediaSession,
    private metadata: (d: MediaMetadataInit) => MediaMetadata = (d) =>
      new MediaMetadata(d),
  ) {
    const jump = (to: number) => {
      if (!isFinite(to)) return;
      const end = isFinite(player.duration) ? player.duration : to;
      player.seek(Math.max(0, Math.min(to, end)));
    };
    const actions: [MediaSessionAction, MediaSessionActionHandler][] = [
      ["play", () => player.play()],
      ["pause", () => player.pause()],
      ["previoustrack", () => player.previous()],
      ["nexttrack", () => player.next()],
      [
        "seekbackward",
        (d) => jump(player.position - (d.seekOffset ?? SKIP_SECONDS)),
      ],
      [
        "seekforward",
        (d) => jump(player.position + (d.seekOffset ?? SKIP_SECONDS)),
      ],
      ["seekto", (d) => jump(d.seekTime ?? NaN)],
    ];
    for (const [action, handler] of actions) {
      try {
        session?.setActionHandler(action, handler);
      } catch (_e) {
        // this browser does not know the action
      }
    }
  }

  /** track names the track now selected; null when there is none. */
  track(track: MediaTrack | null): void {
    if (!this.session) return;
    this.session.metadata = track ? this.metadata(mediaDetails(track)) : null;
    if (!track) this.session.playbackState = "none";
  }

  /** playing says whether the track is playing or paused. */
  playing(playing: boolean): void {
    if (this.session) {
      this.session.playbackState = playing ? "playing" : "paused";
    }
  }

  /** position reports how far into the track the player is. */
  position(): void {
    const { duration, position, rate } = this.player;
    if (!isFinite(duration) || duration <= 0) return;
    try {
      this.session?.setPositionState?.({
        duration,
        position: Math.min(position, duration),
        playbackRate: rate || 1,
      });
    } catch (_e) {
      // the lock screen keeps its last position
    }
  }
}
